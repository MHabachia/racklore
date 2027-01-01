// Package file verwaltet Anhänge: Hochladen, Ablage, Fassungen, Vorschau und Rechte.
package file

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"
	"uuid"

	"racklore/internal/access"
	"racklore/internal/blob"
	"racklore/internal/problem"
	"racklore/internal/search"
	"racklore/internal/tag"
)

const maxName = 200

type File struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	FolderID  string    `json:"folderId" doc:"leer in der obersten Ebene oder bei Dateien eines Eintrags"`
	EntryID   string    `json:"entryId" doc:"gesetzt, wenn die Datei zu einem Eintrag gehört"`
	MIME      string    `json:"mime"`
	Category  string    `json:"category" enum:"image,pdf,office,config,script,log,archive,media,diagram,other"`
	View      string    `json:"view" enum:"image,pdf,audio,video,markdown,table,text,archive,none"`
	Size      int64     `json:"size"`
	SHA256    string    `json:"sha256"`
	Version   int64     `json:"version"`
	Tags      []string  `json:"tags" nullable:"false"`
	UpdatedBy string    `json:"updatedBy"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	CanEdit   bool      `json:"canEdit"`
	NeedsText bool      `json:"needsText" doc:"PDF ohne ausgelesenen Text; die Oberfläche reicht ihn nach"`
}

type Version struct {
	Number    int64     `json:"number"`
	SHA256    string    `json:"sha256"`
	Size      int64     `json:"size"`
	MIME      string    `json:"mime"`
	Category  string    `json:"-"`
	Text      string    `json:"-"`
	UserName  string    `json:"userName"`
	CreatedAt time.Time `json:"createdAt"`
}

type Folder struct {
	ID       string `json:"id"`
	ParentID string `json:"parentId"`
	Title    string `json:"title"`
}

type Usage struct {
	NodeID  string
	ScopeID string
}

// Access nennt die Bereiche, über die eine Datei erreichbar ist.
type Access struct {
	Home   string   // Bereich der Ablage oder des Eintrags; leer, wenn der Eintrag im Papierkorb liegt
	Usages []string // Bereiche der Einträge, die sie verwenden
}

func (a Access) CanRead(v access.Viewer) bool {
	return v.Can(a.Home, access.Read) || slices.ContainsFunc(a.Usages, func(s string) bool { return v.Can(s, access.Read) })
}

func (a Access) CanEdit(v access.Viewer) bool { return v.Can(a.Home, access.Edit) }

type Query struct {
	Folder   string // Ordner-ID, "" für die oberste Ebene
	All      bool   // Ordner nicht beachten
	Entry    string // Dateien, die zu diesem Eintrag gehören oder darin verwendet werden
	Category string
	Tag      string
	Name     string
	Limit    int
	Offset   int
}

// Tx sind die Datenzugriffe innerhalb einer Transaktion. Gelöschte Dateien gelten als nicht vorhanden.
type Tx interface {
	FileAccess(id string) (Access, error)
	// EntryScope liefert problem.ErrNotFound, wenn id kein vorhandener Eintrag ist.
	EntryScope(id string) (string, error)

	File(id string) (File, error)
	Files(q Query, scopes []string, all bool) ([]File, error)
	InsertFile(f File, userID string) error
	// AddVersion legt die Fassung an und macht sie zur aktuellen.
	AddVersion(fileID string, v Version, userID string) error
	UpdateFile(f File, userID string) error
	MarkFileDeleted(id string, at time.Time) error
	FileVersions(id string) ([]Version, error)
	FileVersion(id string, number int64) (Version, error)
	SetFileText(id string, number int64, text string) error
	FilesWithContent(sum string) ([]File, error)
	FileUsages(id string) ([]Usage, error)

	FileFolders() ([]Folder, error)
	SaveFileFolder(f Folder, at time.Time) error
	DeleteFileFolder(id string) error
	FileFolderInUse(id string) (bool, error)

	TrashTx

	Index(kind, id string, doc search.Doc) error
	Audit(userID, action, subject string, detail map[string]any) error
}

type Store interface {
	ViewFiles(ctx context.Context, fn func(Tx) error) error
	UpdateFiles(ctx context.Context, fn func(Tx) error) error
}

type Service struct {
	store    Store
	blobs    blob.Store
	tmp      string
	maxSize  int64
	now      func() time.Time
	gate     sync.RWMutex  // Uploads teilen ihn sich, das Aufräumen braucht ihn allein
	previews chan struct{} // begrenzt gleichzeitige Auswertungen, die viel Rechenzeit brauchen können
}

// NewService räumt Reste abgebrochener Uploads weg. Der Arbeitsordner liegt neben den Daten, weil
// /tmp im Container Arbeitsspeicher ist.
func NewService(s Store, blobs blob.Store, dataDir string, maxSize int64) (*Service, error) {
	tmp := filepath.Join(dataDir, "uploads")
	if err := os.RemoveAll(tmp); err != nil {
		return nil, fmt.Errorf("arbeitsordner leeren: %w", err)
	}
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		return nil, fmt.Errorf("arbeitsordner anlegen: %w", err)
	}
	return &Service{store: s, blobs: blobs, tmp: tmp, maxSize: maxSize, now: time.Now, previews: make(chan struct{}, 2)}, nil
}

func (s *Service) MaxSize() int64 { return s.maxSize }

type Upload struct {
	Name     string
	FolderID string
	EntryID  string
	FileID   string // gesetzt: neue Fassung dieser Datei
	Body     io.Reader
}

type Uploaded struct {
	File       File
	Duplicates []File // sichtbare Dateien mit gleichem Inhalt
	Unchanged  bool   // neue Fassung wäre mit der aktuellen identisch
}

// Upload prüft die Rechte vor dem Empfang und danach in der Transaktion erneut.
func (s *Service) Upload(ctx context.Context, v access.Viewer, u Upload) (out Uploaded, err error) {
	name := cleanName(u.Name)
	if name == "" && u.FileID == "" {
		return out, problem.Invalid("name", "required")
	}
	if utf8.RuneCountInString(name) > maxName {
		return out, problem.Invalid("name", "too_long")
	}
	if err := s.store.ViewFiles(ctx, func(tx Tx) error { return mayUpload(tx, v, u) }); err != nil {
		return out, err
	}

	stored, err := s.receive(ctx, name, u.Body)
	if err != nil {
		return out, err
	}
	s.gate.RLock()
	defer s.gate.RUnlock()
	defer os.Remove(stored.path) // Put hat die Datei im Erfolgsfall schon übernommen
	if err := s.blobs.Put(ctx, stored.SHA256, stored.path); err != nil {
		return out, storageError(err)
	}

	err = s.store.UpdateFiles(ctx, func(tx Tx) error {
		if err := mayUpload(tx, v, u); err != nil {
			return err
		}
		id := u.FileID
		if id == "" {
			id = uuid.NewV7().String()
			f := File{ID: id, Name: name, FolderID: u.FolderID, EntryID: u.EntryID, CreatedAt: s.now(), UpdatedAt: s.now()}
			if err := tx.InsertFile(f, v.UserID()); err != nil {
				return err
			}
		} else {
			current, err := tx.File(id)
			if err != nil {
				return err
			}
			if current.SHA256 == stored.SHA256 {
				out.Unchanged = true
				out.File, err = present(tx, v, id)
				return err
			}
			stored.Number = current.Version
		}
		stored.Number++
		stored.CreatedAt = s.now()
		if err := tx.AddVersion(id, stored.Version, v.UserID()); err != nil {
			return err
		}
		if err := index(tx, id); err != nil {
			return err
		}
		if err := tx.Audit(v.UserID(), "file.upload", id, map[string]any{"name": name, "version": stored.Number, "size": stored.Size}); err != nil {
			return err
		}
		if out.Duplicates, err = duplicates(tx, v, stored.SHA256, id); err != nil {
			return err
		}
		out.File, err = present(tx, v, id)
		return err
	})
	return out, err
}

func mayUpload(tx Tx, v access.Viewer, u Upload) error {
	switch {
	case u.FileID != "":
		_, err := authorize(tx, v, u.FileID, access.Edit)
		return err
	case u.EntryID != "":
		return mayPlace(tx, v, "", u.EntryID)
	}
	return mayPlace(tx, v, u.FolderID, "")
}

// mayPlace prüft das Ziel einer Datei.
func mayPlace(tx Tx, v access.Viewer, folderID, entryID string) error {
	if entryID != "" {
		if folderID != "" {
			return problem.Invalid("folderId", "invalid_option")
		}
		scope, err := tx.EntryScope(entryID)
		if err != nil {
			return err
		}
		return level(v, scope, access.Edit)
	}
	if err := level(v, access.RootScope, access.Edit); err != nil {
		return err
	}
	return folderExists(tx, folderID, "folderId")
}

func level(v access.Viewer, scope string, min access.Level) error {
	switch {
	case v.Can(scope, min):
		return nil
	case v.Can(scope, access.Read):
		return problem.ErrForbidden
	}
	return problem.ErrNotFound
}

func folderExists(tx Tx, id, field string) error {
	if id == "" {
		return nil
	}
	folders, err := tx.FileFolders()
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(folders, func(f Folder) bool { return f.ID == id }) {
		return problem.Invalid(field, "invalid_ref")
	}
	return nil
}

type received struct {
	Version
	path string
}

func (s *Service) receive(ctx context.Context, name string, body io.Reader) (r received, err error) {
	f, err := os.CreateTemp(s.tmp, "")
	if err != nil {
		return r, storageError(err)
	}
	defer f.Close()
	defer func() {
		if err != nil {
			os.Remove(f.Name())
		}
	}()
	sum := sha256.New()
	size, err := io.Copy(io.MultiWriter(f, sum), io.LimitReader(body, s.maxSize+1))
	if err != nil {
		return r, storageError(err)
	}
	if size > s.maxSize {
		return r, problem.ErrTooLarge
	}
	if err := f.Sync(); err != nil {
		return r, storageError(err)
	}
	head := make([]byte, min(size, headSize))
	if _, err := f.ReadAt(head, 0); err != nil && !errors.Is(err, io.EOF) {
		return r, err
	}
	d := Detect(name, head)
	r.path = f.Name()
	r.Version = Version{SHA256: hex.EncodeToString(sum.Sum(nil)), Size: size, MIME: d.MIME, Category: d.Category}
	s.previews <- struct{}{}
	defer func() { <-s.previews }()
	r.Text = extractText(ctx, d, f, size)
	return r, nil
}

func storageError(err error) error {
	if errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT) {
		return problem.ErrStorageFull
	}
	return err
}

// cleanName behält nur den Dateinamen. Er dient der Anzeige und wird nie zum Pfad.
func cleanName(name string) string {
	name = path.Base(strings.ReplaceAll(strings.ToValidUTF8(name, ""), `\`, "/"))
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) { // Schreibrichtungszeichen können Endungen vortäuschen
			return -1
		}
		return r
	}, name))
	if name == "." || name == ".." || name == "/" {
		return ""
	}
	return name
}

// authorize unterscheidet "unsichtbar" von "nur lesbar".
func authorize(tx Tx, v access.Viewer, id string, min access.Level) (Access, error) {
	a, err := tx.FileAccess(id)
	if err != nil {
		return a, err
	}
	switch {
	case min <= access.Read && a.CanRead(v), min > access.Read && a.CanEdit(v):
		return a, nil
	case a.CanRead(v):
		return a, problem.ErrForbidden
	}
	return a, problem.ErrNotFound
}

func present(tx Tx, v access.Viewer, id string) (File, error) {
	a, err := authorize(tx, v, id, access.Read)
	if err != nil {
		return File{}, err
	}
	f, err := tx.File(id)
	if err != nil {
		return File{}, err
	}
	return decorate(f, a, v), nil
}

func decorate(f File, a Access, v access.Viewer) File {
	f.View = View(f.Name, f.MIME, f.Category)
	f.CanEdit = a.CanEdit(v)
	f.NeedsText = f.NeedsText && f.CanEdit
	if !v.Can(a.Home, access.Read) {
		f.EntryID, f.FolderID = "", "" // nur über eine Verwendung sichtbar: der Ort bleibt verborgen
	}
	return f
}

func duplicates(tx Tx, v access.Viewer, sum, except string) ([]File, error) {
	found, err := tx.FilesWithContent(sum)
	if err != nil {
		return nil, err
	}
	out := []File{}
	for _, f := range found {
		a, err := tx.FileAccess(f.ID)
		if err != nil {
			return nil, err
		}
		if f.ID != except && a.CanRead(v) {
			out = append(out, decorate(f, a, v))
		}
	}
	return out, nil
}

func index(tx Tx, id string) error {
	f, err := tx.File(id)
	if err != nil {
		return err
	}
	current, err := tx.FileVersion(id, f.Version)
	if err != nil {
		return err
	}
	return tx.Index(search.KindFile, id, search.Doc{Title: f.Name, Tags: strings.Join(f.Tags, " "), Body: current.Text})
}

type Details struct {
	File       File
	Versions   []Version
	Duplicates []File
	UsedIn     []string // IDs sichtbarer Einträge
	Hidden     int      // weitere Verwendungen ohne Zugriff
}

func (s *Service) Get(ctx context.Context, v access.Viewer, id string) (d Details, err error) {
	err = s.store.ViewFiles(ctx, func(tx Tx) error {
		if d.File, err = present(tx, v, id); err != nil {
			return err
		}
		if d.Versions, err = tx.FileVersions(id); err != nil {
			return err
		}
		if d.Duplicates, err = duplicates(tx, v, d.File.SHA256, id); err != nil {
			return err
		}
		usages, err := tx.FileUsages(id)
		d.UsedIn = []string{}
		for _, u := range usages {
			if v.Can(u.ScopeID, access.Read) {
				d.UsedIn = append(d.UsedIn, u.NodeID)
			} else {
				d.Hidden++
			}
		}
		return err
	})
	return d, err
}

func (s *Service) List(ctx context.Context, v access.Viewer, q Query) (files []File, more bool, err error) {
	limit := q.Limit
	q.Limit++
	scopes, all := v.ReadableScopes()
	err = s.store.ViewFiles(ctx, func(tx Tx) error {
		found, err := tx.Files(q, scopes, all)
		if err != nil {
			return err
		}
		if len(found) > limit {
			found, more = found[:limit], true
		}
		files = make([]File, len(found))
		for i, f := range found {
			a, err := tx.FileAccess(f.ID)
			if err != nil {
				return err
			}
			files[i] = decorate(f, a, v)
		}
		return nil
	})
	return files, more, err
}

type Change struct {
	Name     string
	FolderID string
	EntryID  string
	Tags     []string
}

// Update ändert Name, Schlagworte und Ort. Wer eine Datei aus einem Eintrag in die Ablage
// verschiebt, braucht an beiden Stellen Schreibrecht.
func (s *Service) Update(ctx context.Context, v access.Viewer, id string, c Change) (out File, err error) {
	c.Name = cleanName(c.Name)
	if c.Name == "" {
		return out, problem.Invalid("name", "required")
	}
	if utf8.RuneCountInString(c.Name) > maxName {
		return out, problem.Invalid("name", "too_long")
	}
	var bad problem.Validation
	tags := tag.Clean(c.Tags, &bad)
	if err := bad.Err(); err != nil {
		return out, err
	}
	err = s.store.UpdateFiles(ctx, func(tx Tx) error {
		if _, err := authorize(tx, v, id, access.Edit); err != nil {
			return err
		}
		f, err := tx.File(id)
		if err != nil {
			return err
		}
		if f.FolderID != c.FolderID || f.EntryID != c.EntryID {
			if err := mayPlace(tx, v, c.FolderID, c.EntryID); err != nil {
				return err
			}
		}
		f.Name, f.FolderID, f.EntryID, f.Tags, f.UpdatedAt = c.Name, c.FolderID, c.EntryID, tags, s.now()
		if err := tx.UpdateFile(f, v.UserID()); err != nil {
			return err
		}
		if err := index(tx, id); err != nil {
			return err
		}
		if err := tx.Audit(v.UserID(), "file.update", id, map[string]any{"name": c.Name}); err != nil {
			return err
		}
		out, err = present(tx, v, id)
		return err
	})
	return out, err
}

func (s *Service) Delete(ctx context.Context, v access.Viewer, id string) error {
	return s.store.UpdateFiles(ctx, func(tx Tx) error {
		if _, err := authorize(tx, v, id, access.Edit); err != nil {
			return err
		}
		if err := tx.MarkFileDeleted(id, s.now()); err != nil {
			return err
		}
		return tx.Audit(v.UserID(), "file.delete", id, nil)
	})
}

// RestoreVersion macht eine alte Fassung zur neuesten. Der Inhalt wird dabei nicht kopiert.
func (s *Service) RestoreVersion(ctx context.Context, v access.Viewer, id string, number int64) (out File, err error) {
	err = s.store.UpdateFiles(ctx, func(tx Tx) error {
		if _, err := authorize(tx, v, id, access.Edit); err != nil {
			return err
		}
		f, err := tx.File(id)
		if err != nil {
			return err
		}
		old, err := tx.FileVersion(id, number)
		if err != nil {
			return err
		}
		if old.SHA256 != f.SHA256 {
			old.Number, old.CreatedAt = f.Version+1, s.now()
			if err := tx.AddVersion(id, old, v.UserID()); err != nil {
				return err
			}
			if err := index(tx, id); err != nil {
				return err
			}
			if err := tx.Audit(v.UserID(), "file.restore", id, map[string]any{"version": number}); err != nil {
				return err
			}
		}
		out, err = present(tx, v, id)
		return err
	})
	return out, err
}

// SetText nimmt Text an, den der Browser aus einem PDF gelesen hat. Er dient nur der Suche.
func (s *Service) SetText(ctx context.Context, v access.Viewer, id string, number int64, text string) error {
	text = strings.ReplaceAll(strings.ToValidUTF8(text, ""), "\x00", "")
	if len(text) > maxIndexText {
		text = strings.ToValidUTF8(text[:maxIndexText], "")
	}
	if text == "" {
		text = " " // ausgelesen, aber ohne Text, etwa ein Scan: nicht erneut versuchen
	}
	return s.store.UpdateFiles(ctx, func(tx Tx) error {
		if _, err := authorize(tx, v, id, access.Edit); err != nil {
			return err
		}
		current, err := tx.FileVersion(id, number)
		if err != nil {
			return err
		}
		if current.MIME != "application/pdf" {
			return problem.Invalid("text", "invalid_option")
		}
		if err := tx.SetFileText(id, number, text); err != nil {
			return err
		}
		return index(tx, id)
	})
}

type Content struct {
	blob.Object
	Name     string
	Version  Version
	Modified time.Time
}

// Open liefert den Inhalt; number 0 steht für die aktuelle Fassung.
func (s *Service) Open(ctx context.Context, v access.Viewer, id string, number int64) (c Content, err error) {
	return s.open(ctx, id, number, func(tx Tx) (File, error) { return present(tx, v, id) })
}

func (s *Service) open(ctx context.Context, id string, number int64, load func(Tx) (File, error)) (c Content, err error) {
	err = s.store.ViewFiles(ctx, func(tx Tx) error {
		f, err := load(tx)
		if err != nil {
			return err
		}
		if number == 0 {
			number = f.Version
		}
		c.Name = f.Name
		c.Version, err = tx.FileVersion(id, number)
		return err
	})
	if err != nil {
		return c, err
	}
	c.Object, err = s.blobs.Open(ctx, c.Version.SHA256)
	if err != nil {
		return c, fmt.Errorf("datei %s: %w", id, err)
	}
	return c, nil
}

func (s *Service) Preview(ctx context.Context, v access.Viewer, id string, number int64) (Preview, error) {
	c, err := s.Open(ctx, v, id, number)
	if err != nil {
		return Preview{}, err
	}
	defer c.Close()
	select {
	case s.previews <- struct{}{}:
		defer func() { <-s.previews }()
	case <-ctx.Done():
		return Preview{}, ctx.Err()
	}
	return buildPreview(ctx, c.Name, Detected{c.Version.MIME, c.Version.Category}, c, c.Version.Size)
}

func (s *Service) Folders(ctx context.Context, v access.Viewer) (out []Folder, err error) {
	if !v.Can(access.RootScope, access.Read) {
		return []Folder{}, nil
	}
	err = s.store.ViewFiles(ctx, func(tx Tx) error {
		out, err = tx.FileFolders()
		return err
	})
	return out, err
}

func (s *Service) SaveFolder(ctx context.Context, v access.Viewer, f Folder) (Folder, error) {
	f.Title = strings.TrimSpace(f.Title)
	if f.Title == "" {
		return f, problem.Invalid("title", "required")
	}
	if utf8.RuneCountInString(f.Title) > maxName {
		return f, problem.Invalid("title", "too_long")
	}
	err := s.store.UpdateFiles(ctx, func(tx Tx) error {
		if err := level(v, access.RootScope, access.Edit); err != nil {
			return err
		}
		if err := folderExists(tx, f.ParentID, "parentId"); err != nil {
			return err
		}
		folders, err := tx.FileFolders()
		if err != nil {
			return err
		}
		if f.ID == "" {
			f.ID = uuid.NewV7().String()
		} else {
			parents := map[string]string{}
			for _, x := range folders {
				parents[x.ID] = x.ParentID
			}
			if _, ok := parents[f.ID]; !ok {
				return problem.ErrNotFound
			}
			for at := f.ParentID; at != ""; at = parents[at] {
				if at == f.ID {
					return problem.ErrCycle
				}
			}
		}
		if err := tx.SaveFileFolder(f, s.now()); err != nil {
			return err
		}
		return tx.Audit(v.UserID(), "file_folder.save", f.ID, map[string]any{"title": f.Title})
	})
	return f, err
}

// DeleteFolder löscht nur leere Ordner. So verschwindet nie unbemerkt ein ganzer Bestand.
func (s *Service) DeleteFolder(ctx context.Context, v access.Viewer, id string) error {
	return s.store.UpdateFiles(ctx, func(tx Tx) error {
		if err := level(v, access.RootScope, access.Edit); err != nil {
			return err
		}
		used, err := tx.FileFolderInUse(id)
		if err != nil {
			return err
		}
		if used {
			return problem.ErrNotEmpty
		}
		if err := tx.DeleteFileFolder(id); err != nil {
			return err
		}
		return tx.Audit(v.UserID(), "file_folder.delete", id, nil)
	})
}
