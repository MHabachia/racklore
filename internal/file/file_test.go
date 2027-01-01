package file_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"racklore/internal/access"
	"racklore/internal/blob"
	"racklore/internal/file"
	"racklore/internal/node"
	"racklore/internal/problem"
	"racklore/internal/search"
	"racklore/internal/store"
	"racklore/internal/testdb"
)

type env struct {
	*testing.T
	db    *store.DB
	dir   string
	files *file.Service
	nodes *node.Service
	admin access.Viewer
}

func setup(t *testing.T) env {
	db, dir := testdb.New(t)
	s, err := file.NewService(db, blob.NewLocal(dir), dir, 1000)
	if err != nil {
		t.Fatal(err)
	}
	return env{t, db, dir, s, node.NewService(db), access.NewViewer("", access.Grants{Admin: true})}
}

func (e env) check(err error) {
	e.Helper()
	if err != nil {
		e.Fatal(err)
	}
}

func (e env) expect(err, want error) {
	e.Helper()
	if !errors.Is(err, want) {
		e.Fatalf("erhalten %v, erwartet %v", err, want)
	}
}

// as liefert einen Benutzer mit Leserecht außer in den genannten Bereichen.
func (e env) as(level access.Level, hidden ...string) access.Viewer {
	g := access.Grants{RoleIDs: []string{"r"}, Scopes: []access.Scope{{ID: access.RootScope}}, Rules: []access.Rule{{ScopeID: access.RootScope, RoleID: "r", Level: level}}}
	for _, id := range hidden {
		g.Scopes = append(g.Scopes, access.Scope{ID: id, ParentID: access.RootScope})
		g.Rules = append(g.Rules, access.Rule{ScopeID: id, RoleID: "r", Level: access.None})
	}
	return access.NewViewer("", g)
}

func (e env) upload(u file.Upload, body string) file.Uploaded {
	e.Helper()
	u.Body = strings.NewReader(body)
	out, err := e.files.Upload(e.Context(), e.admin, u)
	e.check(err)
	return out
}

func (e env) entry(title, body string) node.Entry {
	e.Helper()
	n, err := e.nodes.CreateEntry(e.Context(), e.admin, "", "note", node.Content{Title: title, Body: body})
	e.check(err)
	return n
}

// protect gibt dem Eintrag einen eigenen Bereich und liefert dessen ID.
func (e env) protect(id string) string {
	e.Helper()
	e.check(e.nodes.SetRules(e.Context(), e.admin, id, map[string]access.Level{"viewer": access.None}))
	var scope string
	e.check(e.db.ViewFiles(e.Context(), func(tx file.Tx) (err error) { scope, err = tx.EntryScope(id); return err }))
	return scope
}

func (e env) names(v access.Viewer, q file.Query) string {
	e.Helper()
	q.Limit = 50
	list, _, err := e.files.List(e.Context(), v, q)
	e.check(err)
	var out []string
	for _, f := range list {
		out = append(out, f.Name)
	}
	return strings.Join(out, " ")
}

func TestUploadVersionsAndDuplicates(t *testing.T) {
	e := setup(t)
	a := e.upload(file.Upload{Name: "../../a.txt"}, "eins").File
	if a.Name != "a.txt" || a.Version != 1 || a.Size != 4 || a.Category != file.Other {
		t.Fatalf("%+v", a)
	}
	b := e.upload(file.Upload{Name: "b.txt"}, "eins")
	if len(b.Duplicates) != 1 || b.Duplicates[0].ID != a.ID {
		t.Fatalf("%+v", b.Duplicates)
	}
	stored, _ := filepath.Glob(filepath.Join(e.dir, "blobs", "*", "*", "*"))
	if len(stored) != 1 {
		t.Fatalf("gleicher Inhalt mehrfach gespeichert: %v", stored)
	}
	if again := e.upload(file.Upload{FileID: a.ID}, "eins"); !again.Unchanged || again.File.Version != 1 {
		t.Fatalf("%+v", again)
	}
	e.upload(file.Upload{FileID: a.ID}, "zwei")
	restored, err := e.files.RestoreVersion(t.Context(), e.admin, a.ID, 1)
	e.check(err)
	d, err := e.files.Get(t.Context(), e.admin, a.ID)
	e.check(err)
	if restored.Version != 3 || len(d.Versions) != 3 || d.File.SHA256 != a.SHA256 {
		t.Fatalf("%+v", d)
	}
	for number, want := range map[int64]string{0: "eins", 2: "zwei"} {
		c, err := e.files.Open(t.Context(), e.admin, a.ID, number)
		e.check(err)
		data, err := io.ReadAll(c)
		e.check(err)
		c.Close()
		if string(data) != want {
			t.Errorf("Fassung %d: %q", number, data)
		}
	}
}

func TestUploadLimits(t *testing.T) {
	e := setup(t)
	_, err := e.files.Upload(t.Context(), e.admin, file.Upload{Name: "x", Body: strings.NewReader(strings.Repeat("a", 1001))})
	e.expect(err, problem.ErrTooLarge)
	e.upload(file.Upload{Name: "genau"}, strings.Repeat("a", 1000))
	broken := io.MultiReader(strings.NewReader("abc"), failing{})
	if _, err = e.files.Upload(t.Context(), e.admin, file.Upload{Name: "x", Body: broken}); err == nil {
		t.Fatal("abgebrochener Upload angenommen")
	}
	if left, _ := os.ReadDir(filepath.Join(e.dir, "uploads")); len(left) != 0 {
		t.Fatalf("Reste: %v", left)
	}
	if got := e.names(e.admin, file.Query{All: true}); got != "genau" {
		t.Fatal(got)
	}
	_, err = e.files.Upload(t.Context(), e.as(access.Read), file.Upload{Name: "x", Body: failing{}})
	e.expect(err, problem.ErrForbidden) // vor dem Empfang geprüft
}

type failing struct{}

func (failing) Read([]byte) (int, error) { return 0, errors.New("verbindung weg") }

func TestFilesFollowEntryRights(t *testing.T) {
	e := setup(t)
	secret := e.entry("tresor", "")
	f := e.upload(file.Upload{Name: "geheim.txt", EntryID: secret.ID}, "passphrase").File
	scope := e.protect(secret.ID)
	reader, editor := e.as(access.Read, scope), e.as(access.Edit, scope)

	_, err := e.files.Get(t.Context(), reader, f.ID)
	e.expect(err, problem.ErrNotFound)
	_, err = e.files.Open(t.Context(), reader, f.ID, 0)
	e.expect(err, problem.ErrNotFound)
	_, err = e.files.Preview(t.Context(), reader, f.ID, 0)
	e.expect(err, problem.ErrNotFound)
	e.expect(e.files.Delete(t.Context(), editor, f.ID), problem.ErrNotFound)
	_, err = e.files.Upload(t.Context(), editor, file.Upload{Name: "x", EntryID: secret.ID, Body: strings.NewReader("x")})
	e.expect(err, problem.ErrNotFound)
	for _, q := range []file.Query{{All: true}, {Entry: secret.ID}, {All: true, Name: "geheim"}} {
		if got := e.names(reader, q); got != "" {
			t.Errorf("%+v zeigt %q", q, got)
		}
	}
	hits, _, err := search.NewService(e.db).Search(t.Context(), reader, search.Query{Text: "passphrase"})
	e.check(err)
	if len(hits) != 0 {
		t.Errorf("Suche zeigt %+v", hits)
	}
	hits, _, err = search.NewService(e.db).Search(t.Context(), e.admin, search.Query{Text: "passphrase"})
	e.check(err)
	if len(hits) != 1 || hits[0].Kind != search.KindFile || hits[0].ID != f.ID {
		t.Errorf("Admin findet %+v", hits)
	}
	// Ein Upload mit gleichem Inhalt verrät die verborgene Datei nicht.
	up, err := e.files.Upload(t.Context(), editor, file.Upload{Name: "probe.txt", Body: strings.NewReader("passphrase")})
	e.check(err)
	if len(up.Duplicates) != 0 {
		t.Errorf("verborgenes Duplikat genannt: %+v", up.Duplicates)
	}

	// Wer die Datei nicht sehen darf, verschafft sich durch Einbinden keinen Zugriff.
	page := e.entry("seite", "")
	body := "![](/files/" + f.ID + ")"
	_, err = e.nodes.UpdateEntry(t.Context(), editor, page.ID, page.Revision, node.Content{Title: "seite", Body: body})
	e.check(err)
	_, err = e.files.Open(t.Context(), editor, f.ID, 0)
	e.expect(err, problem.ErrNotFound)

	// Bindet jemand mit Zugriff sie ein, sehen sie auch die Leser dieser Seite.
	_, err = e.nodes.UpdateEntry(t.Context(), e.admin, page.ID, page.Revision+1, node.Content{Title: "seite", Body: body})
	e.check(err)
	d, err := e.files.Get(t.Context(), reader, f.ID)
	e.check(err)
	if d.File.EntryID != "" || d.File.CanEdit || len(d.UsedIn) != 1 || d.UsedIn[0] != page.ID {
		t.Errorf("%+v", d)
	}
	if got := e.names(reader, file.Query{Entry: page.ID}); got != "geheim.txt" {
		t.Errorf("Dateien der Seite: %q", got)
	}
	e.check(e.nodes.Delete(t.Context(), e.admin, page.ID))
	_, err = e.files.Open(t.Context(), reader, f.ID, 0)
	e.expect(err, problem.ErrNotFound)
}

func TestMoveBetweenEntryAndStore(t *testing.T) {
	e := setup(t)
	secret := e.entry("tresor", "")
	f := e.upload(file.Upload{Name: "a.txt", EntryID: secret.ID}, "x").File
	scope := e.protect(secret.ID)
	open := e.upload(file.Upload{Name: "b.txt"}, "y").File
	_, err := e.files.Update(t.Context(), e.as(access.Edit, scope), open.ID, file.Change{Name: "b.txt", EntryID: secret.ID})
	e.expect(err, problem.ErrNotFound)
	moved, err := e.files.Update(t.Context(), e.admin, f.ID, file.Change{Name: "neu.txt", Tags: []string{"Wichtig", "wichtig"}})
	e.check(err)
	if moved.EntryID != "" || strings.Join(moved.Tags, " ") != "wichtig" {
		t.Fatalf("%+v", moved)
	}
	if got := e.names(e.as(access.Read, scope), file.Query{Tag: "wichtig", All: true}); got != "neu.txt" {
		t.Fatal(got)
	}
}

func TestFolders(t *testing.T) {
	e := setup(t)
	save := func(f file.Folder) file.Folder {
		t.Helper()
		out, err := e.files.SaveFolder(t.Context(), e.admin, f)
		e.check(err)
		return out
	}
	a := save(file.Folder{Title: "a"})
	b := save(file.Folder{Title: "b", ParentID: a.ID})
	a.ParentID = b.ID
	_, err := e.files.SaveFolder(t.Context(), e.admin, a)
	e.expect(err, problem.ErrCycle)
	f := e.upload(file.Upload{Name: "x", FolderID: b.ID}, "x").File
	if got := e.names(e.admin, file.Query{Folder: b.ID}) + e.names(e.admin, file.Query{}); got != "x" {
		t.Fatal(got)
	}
	e.expect(e.files.DeleteFolder(t.Context(), e.admin, a.ID), problem.ErrNotEmpty)
	e.expect(e.files.DeleteFolder(t.Context(), e.admin, b.ID), problem.ErrNotEmpty)
	e.expect(e.files.DeleteFolder(t.Context(), e.as(access.Read), b.ID), problem.ErrForbidden)
	e.check(e.files.Delete(t.Context(), e.admin, f.ID))
	e.check(e.files.DeleteFolder(t.Context(), e.admin, b.ID))
}

func TestPDFText(t *testing.T) {
	e := setup(t)
	f := e.upload(file.Upload{Name: "a.pdf"}, "%PDF-1.7").File
	if !f.NeedsText {
		t.Fatal("PDF braucht Text aus dem Browser")
	}
	e.check(e.files.SetText(t.Context(), e.admin, f.ID, 1, "Garantiekarte"))
	hits, _, err := search.NewService(e.db).Search(t.Context(), e.admin, search.Query{Text: "garantie"})
	e.check(err)
	if len(hits) != 1 {
		t.Fatalf("%+v", hits)
	}
	e.expect(e.files.SetText(t.Context(), e.as(access.Read), f.ID, 1, "x"), problem.ErrForbidden)
	other := e.upload(file.Upload{Name: "a.txt"}, "x").File
	if err := e.files.SetText(t.Context(), e.admin, other.ID, 1, "x"); err == nil {
		t.Fatal("nur für PDFs")
	}
}

func TestLocalStoreRejectsPaths(t *testing.T) {
	l := blob.NewLocal(t.TempDir())
	for _, sum := range []string{"", "../../etc/passwd", strings.Repeat("a", 63), strings.Repeat("A", 64), strings.Repeat("a", 62) + "/.."} {
		if _, err := l.Open(t.Context(), sum); err == nil || errors.Is(err, blob.ErrMissing) {
			t.Errorf("%q angenommen: %v", sum, err)
		}
	}
}
