// Package transfer liest fremde Bestände ein und gibt den eigenen in offenen Formaten aus.
package transfer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
	"uuid"

	"racklore/internal/access"
	"racklore/internal/content"
	"racklore/internal/entrytype"
	"racklore/internal/file"
	"racklore/internal/network"
	"racklore/internal/node"
	"racklore/internal/outbound"
	"racklore/internal/problem"
	"racklore/internal/relation"
)

const (
	maxDocs     = 20_000
	maxDocBytes = 2 << 20   // wie im Editor
	maxText     = 256 << 20 // alle Texte eines Imports zusammen, sie liegen dabei im Speicher
	maxWarnings = 200
)

var (
	ErrBusy      = errors.New("es läuft bereits ein import")
	ErrBadSource = errors.New("quelle nicht lesbar")
)

// SourceError nennt den Grund, warum eine Quelle nicht gelesen werden konnte.
type SourceError struct{ Code string }

func (e SourceError) Error() string { return "quelle: " + e.Code }
func (e SourceError) Unwrap() error { return ErrBadSource }

// Warning beschreibt etwas, das nicht vollständig übernommen wird. Code ist stabil.
type Warning struct {
	Code    string `json:"code" enum:"too_long,fields_dropped,file_missing,file_failed,file_unused,page_failed,draft_skipped,variable_missing,reference_skipped,port_skipped,relation_failed"`
	Subject string `json:"subject"`
}

type Summary struct {
	Folders  int       `json:"folders"`
	Entries  int       `json:"entries"`
	Files    int       `json:"files"`
	Sample   []string  `json:"sample" nullable:"false" doc:"die ersten Einträge mit Pfad"`
	Title    string    `json:"title" doc:"vorgeschlagener Name, nur bei Compose"`
	Plan     []Planned `json:"plan" nullable:"false" doc:"nur bei Compose"`
	Links    int       `json:"links" doc:"Beziehungen"`
	Warnings []Warning `json:"warnings" nullable:"false"`
}

// Planned ist ein Eintrag, den der Import anlegen würde.
type Planned struct {
	TypeID string `json:"typeId"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

type Job struct {
	ID       string    `json:"id"`
	State    string    `json:"state" enum:"running,done,failed,canceled"`
	Error    string    `json:"error" doc:"Fehlercode bei failed"`
	Done     int       `json:"done"`
	Total    int       `json:"total"`
	FolderID string    `json:"folderId" doc:"Ordner mit dem Ergebnis"`
	Warnings []Warning `json:"warnings" nullable:"false"`
}

type job struct {
	Job
	userID string
	cancel context.CancelFunc
}

type Service struct {
	ctx    context.Context // endet mit dem Server und bricht laufende Importe ab
	nodes  *node.Service
	files  *file.Service
	types  *entrytype.Service
	rights *access.Service
	links  *relation.Service
	client *http.Client
	pace   time.Duration // Abstand zwischen Anfragen an BookStack
	tmp    string
	log    *slog.Logger

	reading sync.Mutex // Auswerten kostet viel Speicher und Rechenzeit, deshalb immer nur ein Archiv

	mu  sync.Mutex
	job *job // der letzte Import; ältere interessieren nicht
}

func NewService(ctx context.Context, nodes *node.Service, files *file.Service, types *entrytype.Service, rights *access.Service, links *relation.Service,
	guard *outbound.Guard, dataDir string, log *slog.Logger) (*Service, error) {
	tmp := filepath.Join(dataDir, "imports")
	if err := os.RemoveAll(tmp); err != nil {
		return nil, fmt.Errorf("arbeitsordner leeren: %w", err)
	}
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		return nil, fmt.Errorf("arbeitsordner anlegen: %w", err)
	}
	return &Service{ctx: ctx, nodes: nodes, files: files, types: types, rights: rights, links: links, client: guard.Client(time.Minute),
		pace: 400 * time.Millisecond, tmp: tmp, log: log}, nil // 150 je Minute, BookStack erlaubt ab Werk 180
}

// asset ist eine Datei, die erst beim ersten Gebrauch geladen wird.
type asset struct {
	name string
	open func(context.Context) (io.ReadCloser, error)
	id   string
	bad  bool
}

type folder struct {
	title  string
	parent *folder
	id     string
}

type doc struct {
	folder  *folder
	where   string // für Hinweise
	typeID  string
	content node.Content
	files   []*asset // Anhänge, auch wenn der Text sie nicht nennt
	id      string
	detail  string // für die Übersicht
	// load holt den Text erst beim Einlesen, etwa über das Netz.
	load func(context.Context) error
}

// batch ist ein vollständig geplanter Import.
type batch struct {
	folders []*folder // Eltern vor Kindern
	docs    []*doc
	links   []link
	planned bool // die Übersicht nennt jeden Eintrag einzeln
	resolve func(*doc, content.Dest) (*doc, *asset)
	warn    []Warning
	close   func()
}

func (b *batch) add(code, subject string) {
	if len(b.warn) < maxWarnings {
		b.warn = append(b.warn, Warning{code, subject})
	}
}

// start prüft das Ziel und lässt den Import im Hintergrund laufen.
func (s *Service) start(ctx context.Context, v access.Viewer, parentID, title string, plan func(context.Context) (*batch, error), cleanup func()) (Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.job != nil && s.job.State == "running" {
		return Job{}, ErrBusy
	}
	root, err := s.nodes.CreateFolder(ctx, v, parentID, title) // prüft auch die Rechte
	if err != nil {
		return Job{}, err
	}
	run, cancel := context.WithCancel(s.ctx)
	j := &job{Job: Job{ID: uuid.NewV7().String(), State: "running", FolderID: root.ID, Warnings: []Warning{}}, userID: v.UserID(), cancel: cancel}
	s.job = j
	go func() {
		defer cancel()
		defer cleanup()
		err := s.run(run, j, v, root.ID, plan)
		if err != nil {
			// Halbe Importe wären schwer zu entwirren. Sie landen im Papierkorb.
			if derr := s.nodes.Delete(context.WithoutCancel(run), v, root.ID); derr != nil {
				s.log.Error("abgebrochenen import wegräumen", "fehler", derr)
			}
		}
		s.finish(j, err)
	}()
	return snapshot(j), nil
}

func snapshot(j *job) Job {
	out := j.Job
	out.Warnings = slices.Clone(j.Warnings)
	return out
}

func (s *Service) finish(j *job, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var source SourceError
	switch {
	case err == nil:
		j.State = "done"
		return
	case errors.Is(err, context.Canceled):
		j.State = "canceled"
	case errors.As(err, &source):
		j.State, j.Error = "failed", source.Code
	case errors.Is(err, problem.ErrStorageFull):
		j.State, j.Error = "failed", "storage_full"
	case errors.Is(err, problem.ErrForbidden), errors.Is(err, problem.ErrNotFound):
		j.State, j.Error = "failed", "forbidden"
	default:
		j.State, j.Error = "failed", "internal"
		s.log.Error("import", "fehler", err)
	}
	j.FolderID = ""
}

func (s *Service) Status(v access.Viewer) (Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.job == nil || s.job.userID != v.UserID() {
		return Job{}, problem.ErrNotFound
	}
	return snapshot(s.job), nil
}

func (s *Service) Cancel(v access.Viewer) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.job == nil || s.job.userID != v.UserID() {
		return problem.ErrNotFound
	}
	s.job.cancel()
	return nil
}

func (s *Service) run(ctx context.Context, j *job, v access.Viewer, rootID string, plan func(context.Context) (*batch, error)) error {
	b, err := plan(ctx)
	if err != nil {
		return err
	}
	defer b.close()
	progress := func(done int) {
		s.mu.Lock()
		defer s.mu.Unlock()
		j.Done, j.Total, j.Warnings = done, 2*len(b.docs), append([]Warning{}, b.warn...)
	}
	for _, f := range b.folders {
		parent := rootID
		if f.parent != nil {
			parent = f.parent.id
		}
		n, err := s.nodes.CreateFolder(ctx, v, parent, clip(f.title))
		if err != nil {
			return err
		}
		f.id = n.ID
	}
	// Erst alle anlegen, dann die Texte: Verweise brauchen die IDs ihrer Ziele.
	kept := b.docs[:0:0]
	for i, d := range b.docs {
		progress(i)
		if v, err = s.rights.Viewer(ctx, j.userID); err != nil { // Rechte können sich währenddessen ändern
			return err
		}
		ok, err := s.create(ctx, v, b, d, rootID)
		if err != nil {
			return err
		}
		if ok {
			kept = append(kept, d)
		}
	}
	skipped := len(b.docs) - len(kept)
	// Anhänge zuerst, damit sie beim richtigen Eintrag landen und nicht beim ersten, der sie erwähnt.
	for _, d := range kept {
		for _, a := range d.files {
			if err := s.store(ctx, v, b, d, a); err != nil {
				return err
			}
		}
	}
	for i, d := range kept {
		progress(len(b.docs) + skipped + i)
		if v, err = s.rights.Viewer(ctx, j.userID); err != nil {
			return err
		}
		if err := s.fill(ctx, v, b, d); err != nil {
			return err
		}
	}
	if err := s.relate(ctx, v, b); err != nil {
		return err
	}
	progress(2 * len(b.docs))
	return nil
}

// relate legt die geplanten Beziehungen an. Eine einzelne, die nicht geht, soll den Import nicht kosten.
func (s *Service) relate(ctx context.Context, v access.Viewer, b *batch) error {
	for _, l := range b.links {
		target := l.target
		if l.to != nil {
			target = l.to.id
		}
		if l.from.id == "" || target == "" {
			continue // der Eintrag selbst fehlt und steht schon in den Hinweisen
		}
		note := l.note
		if r := []rune(note); len(r) > 500 {
			note = string(r[:499]) + "…"
		}
		_, err := s.links.Create(ctx, v, relation.Relation{SourceID: l.from.id, TargetID: target, Type: l.kind, Note: note})
		var invalid problem.Validation
		if errors.As(err, &invalid) || errors.Is(err, problem.ErrNotFound) || errors.Is(err, problem.ErrForbidden) {
			b.add("relation_failed", l.from.where)
			continue
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func noReferences(*doc, content.Dest) (*doc, *asset) { return nil, nil }

func (s *Service) create(ctx context.Context, v access.Viewer, b *batch, d *doc, rootID string) (bool, error) {
	if d.load != nil {
		if err := d.load(ctx); errors.Is(err, errSkip) {
			b.add("page_failed", d.where)
			return false, nil
		} else if err != nil {
			return false, err
		}
	}
	if len(d.content.Body) > maxDocBytes {
		b.add("too_long", d.where)
		return false, nil
	}
	parent := rootID
	if d.folder != nil {
		parent = d.folder.id
	}
	c := d.content
	c.Title, c.Body = clip(c.Title), ""
	e, err := s.nodes.CreateEntry(ctx, v, parent, d.typeID, c)
	var invalid problem.Validation
	if errors.As(err, &invalid) {
		// Angaben, die hier nicht passen, sollen nicht den ganzen Eintrag kosten.
		b.add("fields_dropped", d.where)
		d.content.Fields, d.content.Interfaces, d.content.Ports, d.content.Status = nil, nil, nil, ""
		d.content.Icon = nil
		d.content.Tags = usableTags(d.content.Tags)
		c = d.content
		c.Title, c.Body = clip(c.Title), ""
		if e, err = s.nodes.CreateEntry(ctx, v, parent, d.typeID, c); errors.As(err, &invalid) {
			e, err = s.nodes.CreateEntry(ctx, v, parent, "note", c)
		}
	}
	d.id = e.ID
	return true, err
}

func (s *Service) fill(ctx context.Context, v access.Viewer, b *batch, d *doc) error {
	var failed error
	body := content.RewriteDestinations(d.content.Body, func(ref content.Dest) (content.NewDest, bool) {
		target, a := b.resolve(d, ref)
		switch {
		case failed != nil:
			return content.NewDest{}, false
		case target != nil && target.id != "":
			return content.NewDest{EntryID: target.id, Title: clip(target.content.Title)}, true
		case a != nil:
			if failed = s.store(ctx, v, b, d, a); failed != nil || a.bad {
				return content.NewDest{}, false
			}
			return content.NewDest{URL: "/files/" + a.id}, true
		}
		return content.NewDest{}, false
	})
	if failed != nil {
		return failed
	}
	if body == "" {
		return nil
	}
	c := d.content
	c.Title, c.Body = clip(c.Title), body
	_, err := s.nodes.UpdateEntry(ctx, v, d.id, 1, c)
	var invalid problem.Validation
	if errors.As(err, &invalid) {
		b.add("too_long", d.where) // erst die neuen Verweise haben den Text über die Grenze gebracht
		return nil
	}
	return err
}

// store lädt eine Datei hoch und ordnet sie dem ersten Eintrag zu, der sie verwendet.
func (s *Service) store(ctx context.Context, v access.Viewer, b *batch, d *doc, a *asset) error {
	if a.id != "" || a.bad {
		return nil
	}
	r, err := a.open(ctx)
	if err == nil {
		defer r.Close()
		var up file.Uploaded
		if up, err = s.files.Upload(ctx, v, file.Upload{Name: a.name, EntryID: d.id, Body: r}); err == nil {
			a.id = up.File.ID
			return nil
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, problem.ErrStorageFull) || errors.Is(err, problem.ErrForbidden) {
		return err
	}
	a.bad = true
	b.add("file_failed", a.name)
	return nil
}

// clip kürzt Titel auf die erlaubte Länge und ersetzt leere.
func clip(title string) string {
	r := []rune(title)
	if len(r) > 200 {
		r = append(r[:199], '…')
	}
	if len(r) == 0 {
		return "?"
	}
	return string(r)
}

func usableTags(tags []string) []string {
	tags = slices.DeleteFunc(slices.Clone(tags), func(t string) bool { return len([]rune(t)) > 50 })
	return tags[:min(len(tags), 32)]
}

func (b *batch) summary() Summary {
	out := Summary{Folders: len(b.folders), Entries: len(b.docs), Sample: []string{}, Plan: []Planned{}, Links: len(b.links), Warnings: append([]Warning{}, b.warn...)}
	for _, d := range b.docs[:min(len(b.docs), 100)] {
		out.Sample = append(out.Sample, d.where)
	}
	if b.planned {
		for _, d := range b.docs {
			out.Plan = append(out.Plan, Planned{d.typeID, d.content.Title, d.detail})
		}
	}
	return out
}

// meta ist der Kopf einer exportierten Datei. JSON-Werte sind zugleich gültiges YAML, deshalb können ihn auch
// andere Programme lesen.
type meta struct {
	Title      string
	Type       string
	Status     string
	Icon       string
	Tags       []string
	Fields     map[string]string
	Interfaces []network.Interface
	Ports      []network.Port
	Files      []string
}
