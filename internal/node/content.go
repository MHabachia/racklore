package node

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"racklore/internal/access"
	"racklore/internal/content"
	"racklore/internal/entrytype"
	"racklore/internal/file"
	"racklore/internal/leak"
	"racklore/internal/problem"
	"racklore/internal/search"
)

const (
	// Wer innerhalb dieser Zeit einen Entwurf gesichert hat, gilt als gerade bearbeitend.
	editingWindow = 2 * time.Minute
)

type Revision struct {
	Number    int64
	Title     string
	UserName  string
	CreatedAt time.Time
}

type Draft struct {
	BaseRevision int64
	Content      Content
	UpdatedAt    time.Time
}

// ContentTx sind die Zugriffe rund um Text, Fassungen und Entwürfe.
type ContentTx interface {
	// SaveRevision legt den Schnappschuss an, falls es ihn noch nicht gibt.
	SaveRevision(id string, revision int64, c Content, userID string, at time.Time) error
	Revisions(id string) ([]Revision, error)
	Revision(id string, number int64) (Content, error)

	SaveDraft(userID, id string, d Draft) error
	Draft(userID, id string) (Draft, error)
	DeleteDraft(userID, id string) error
	// Editors nennt andere Benutzer mit einem Entwurf seit dem Zeitpunkt.
	Editors(id, exceptUser string, since time.Time) ([]string, error)

	ReplaceLinks(source string, targets []string) error
	Backlinks(target string) ([]Node, error)
	NodesByID(ids []string) ([]Node, error)
	EntriesByTitle(title string) ([]Node, error)
	// FileAccess liefert problem.ErrNotFound für unbekannte und gelöschte Dateien.
	FileAccess(id string) (file.Access, error)
	ReplaceFileUsages(nodeID string, files []string) error
	SnippetBodies(ids []string) (map[string]string, error)

	Index(kind, id string, doc search.Doc) error
	// AllNodeIDs liefert alle nicht gelöschten Knoten, optional nur eines Typs.
	AllNodeIDs(typeID string) ([]string, error)
	Setting(key string) (string, error)
	SetSetting(key, value string) error
}

// resolveLinks ergänzt fehlende IDs, wenn genau ein sichtbarer Eintrag so heißt, und frischt Titel auf.
func resolveLinks(tx Tx, v access.Viewer, body string) (text string, targets []string, err error) {
	links := content.References(body).Links
	for i := range links {
		l := &links[i]
		var found []Node
		if l.Target != "" {
			found, err = tx.NodesByID([]string{l.Target})
		} else {
			found, err = tx.EntriesByTitle(l.Title)
		}
		if err != nil {
			return "", nil, err
		}
		if l.Target != "" && len(found) == 1 && found[0].Kind == KindEntry {
			targets = append(targets, l.Target) // auch verborgene Ziele behalten ihre Verknüpfung
		}
		found = slices.DeleteFunc(found, func(n Node) bool { return n.Kind != KindEntry || !v.Can(n.ScopeID, access.Read) })
		if len(found) != 1 {
			continue
		}
		if l.Target == "" {
			targets = append(targets, found[0].ID)
		}
		l.Target, l.Title = found[0].ID, found[0].Title
	}
	slices.Sort(targets)
	return content.RewriteLinks(body, links), slices.Compact(targets), nil
}

// afterSave hält Fassungen, Verknüpfungen und Suche in derselben Transaktion aktuell.
func (s *Service) afterSave(tx Tx, v access.Viewer, id string, targets []string) (Entry, error) {
	e, err := tx.Entry(id)
	if err != nil {
		return Entry{}, err
	}
	if err := tx.SaveRevision(id, e.Revision, e.content(), v.UserID(), s.now()); err != nil {
		return Entry{}, err
	}
	if err := tx.ReplaceLinks(id, targets); err != nil {
		return Entry{}, err
	}
	if err := recordFiles(tx, v, id, e.Body); err != nil {
		return Entry{}, err
	}
	if err := tx.DeleteDraft(v.UserID(), id); err != nil {
		return Entry{}, err
	}
	if err := index(tx, id); err != nil {
		return Entry{}, err
	}
	if err := resolve(tx, v, &e); err != nil {
		return Entry{}, err
	}
	return e, nil
}

// recordFiles merkt sich verwendete Dateien. Eine Verwendung gibt Lesern des Eintrags Zugriff auf die Datei,
// daher zählt nur, was der Speichernde selbst sehen darf.
func recordFiles(tx Tx, v access.Viewer, id, body string) error {
	files := content.References(body).Files
	slices.Sort(files)
	used := []string{}
	for _, f := range slices.Compact(files) {
		a, err := tx.FileAccess(f)
		if errors.Is(err, problem.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		if a.CanRead(v) {
			used = append(used, f)
		}
	}
	return tx.ReplaceFileUsages(id, used)
}

func (e Entry) content() Content {
	return Content{Title: e.Title, Status: e.Status, Icon: &e.Icon, Body: e.Body, Tags: e.Tags, Fields: e.Fields, Interfaces: e.Interfaces, Ports: e.Ports}
}

// resolve lädt, was der Text nur benennt, soweit es sichtbar ist.
func resolve(tx Tx, v access.Viewer, e *Entry) error {
	refs := content.References(e.Body)
	var err error
	if e.Snippets, err = tx.SnippetBodies(refs.Snippets); err != nil {
		return err
	}
	for _, body := range e.Snippets {
		refs.Links = append(refs.Links, content.References(body).Links...)
	}
	ids := []string{}
	for _, l := range refs.Links {
		if l.Target != "" {
			ids = append(ids, l.Target)
		}
	}
	found, err := tx.NodesByID(ids)
	if err != nil {
		return err
	}
	e.Links = slices.DeleteFunc(found, func(n Node) bool { return n.Kind != KindEntry || !v.Can(n.ScopeID, access.Read) })
	return nil
}

func index(tx Tx, id string) error {
	n, err := tx.Node(id)
	if err != nil {
		return err
	}
	if n.Kind == KindFolder {
		return tx.Index(search.KindFolder, id, search.Doc{Title: n.Title})
	}
	e, err := tx.Entry(id)
	if err != nil {
		return err
	}
	t, err := tx.Type(e.TypeID)
	if err != nil {
		return err
	}
	var values []string
	for _, f := range t.Fields {
		switch f.Kind {
		case entrytype.KindRef, entrytype.KindBool, entrytype.KindSize: // IDs, ja/nein und Bytes sucht niemand
		default:
			if v := e.Fields[f.Key]; v != "" {
				values = append(values, v)
			}
		}
	}
	for _, nic := range e.Interfaces {
		values = append(append(values, nic.Name, nic.MAC), nic.Addresses...)
	}
	for _, p := range e.Ports {
		values = append(values, p.String())
	}
	if err := tx.ReplaceSecretHints(id, leak.Find(e.Body)); err != nil {
		return err
	}
	return tx.Index(search.KindEntry, id, search.Doc{Title: e.Title, Tags: strings.Join(e.Tags, " "),
		Fields: strings.Join(values, "\n"), Body: content.Text(e.Body)})
}

// indexVersion steigt, wenn sich ändert, was in den Suchindex oder zu den vermuteten Zugangsdaten gehört.
const indexVersion = "2"

// SyncIndex baut den Suchindex nach einem Update neu auf, falls nötig.
func (s *Service) SyncIndex(ctx context.Context) (count int, err error) {
	err = s.store.UpdateNodes(ctx, func(tx Tx) error {
		current, err := tx.Setting("search_index")
		if err != nil || current == indexVersion {
			return err
		}
		if count, err = reindex(tx, ""); err != nil {
			return err
		}
		return tx.SetSetting("search_index", indexVersion)
	})
	return count, err
}

// ReindexType ist nach einer Typänderung nötig, weil entfernte Felder ihre Werte verlieren.
func (s *Service) ReindexType(ctx context.Context, typeID string) error {
	return s.store.UpdateNodes(ctx, func(tx Tx) error {
		_, err := reindex(tx, typeID)
		return err
	})
}

func reindex(tx Tx, typeID string) (int, error) {
	ids, err := tx.AllNodeIDs(typeID)
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		if err := index(tx, id); err != nil {
			return 0, err
		}
	}
	return len(ids), nil
}

// Backlinks nennt sichtbare Einträge, die auf id verweisen, und die Zahl der verborgenen.
func (s *Service) Backlinks(ctx context.Context, v access.Viewer, id string) (visible []Node, hidden int, err error) {
	err = s.store.ViewNodes(ctx, func(tx Tx) error {
		if _, err := authorize(tx, v, id, access.Read); err != nil {
			return err
		}
		all, err := tx.Backlinks(id)
		if err != nil {
			return err
		}
		visible = slices.DeleteFunc(slices.Clone(all), func(n Node) bool { return !v.Can(n.ScopeID, access.Read) })
		hidden = len(all) - len(visible)
		return nil
	})
	return visible, hidden, err
}

func (s *Service) Revisions(ctx context.Context, v access.Viewer, id string) (out []Revision, err error) {
	err = s.store.ViewNodes(ctx, func(tx Tx) error {
		if _, err := authorize(tx, v, id, access.Read); err != nil {
			return err
		}
		out, err = tx.Revisions(id)
		return err
	})
	return out, err
}

func (s *Service) Revision(ctx context.Context, v access.Viewer, id string, number int64) (c Content, err error) {
	err = s.store.ViewNodes(ctx, func(tx Tx) error {
		if _, err := authorize(tx, v, id, access.Read); err != nil {
			return err
		}
		c, err = tx.Revision(id, number)
		return err
	})
	return c, err
}

// Restore speichert eine alte Fassung als neue. Der Verlauf bleibt vollständig.
func (s *Service) Restore(ctx context.Context, v access.Viewer, id string, number, revision int64) (e Entry, err error) {
	err = s.store.UpdateNodes(ctx, func(tx Tx) error {
		n, err := authorize(tx, v, id, access.Edit)
		if err != nil {
			return err
		}
		c, err := tx.Revision(id, number)
		if err != nil {
			return err
		}
		t, err := tx.Type(n.TypeID)
		if err != nil {
			return err
		}
		// Inzwischen entfernte Felder des Typs lassen sich nicht zurückholen.
		for key := range c.Fields {
			if !slices.ContainsFunc(t.Fields, func(f entrytype.Field) bool { return f.Key == key }) {
				delete(c.Fields, key)
			}
		}
		if !t.Has(entrytype.KindInterfaces) {
			c.Interfaces = nil
		}
		if !t.Has(entrytype.KindPorts) {
			c.Ports = nil
		}
		e, err = s.update(tx, v, id, revision, c, "entry.restore")
		return err
	})
	s.fillReview(&e)
	return e, err
}

// SaveDraft sichert einen Zwischenstand und nennt andere, die gerade am selben Eintrag arbeiten.
func (s *Service) SaveDraft(ctx context.Context, v access.Viewer, id string, base int64, c Content) (editors []string, err error) {
	if len(c.Body) > maxBody || utf8.RuneCountInString(c.Title) > 2*maxTitle {
		return nil, problem.Invalid("body", "too_long")
	}
	err = s.store.UpdateNodes(ctx, func(tx Tx) error {
		if _, err := authorize(tx, v, id, access.Edit); err != nil {
			return err
		}
		if err := tx.SaveDraft(v.UserID(), id, Draft{BaseRevision: base, Content: c, UpdatedAt: s.now()}); err != nil {
			return err
		}
		editors, err = tx.Editors(id, v.UserID(), s.now().Add(-editingWindow))
		return err
	})
	return editors, err
}

// Draft liefert den eigenen Entwurf; ok ist false, wenn es keinen gibt.
func (s *Service) Draft(ctx context.Context, v access.Viewer, id string) (d Draft, editors []string, ok bool, err error) {
	err = s.store.ViewNodes(ctx, func(tx Tx) error {
		if _, err := authorize(tx, v, id, access.Edit); err != nil {
			return err
		}
		if editors, err = tx.Editors(id, v.UserID(), s.now().Add(-editingWindow)); err != nil {
			return err
		}
		d, err = tx.Draft(v.UserID(), id)
		if err == problem.ErrNotFound {
			return nil
		}
		ok = err == nil
		return err
	})
	return d, editors, ok, err
}

func (s *Service) DeleteDraft(ctx context.Context, v access.Viewer, id string) error {
	return s.store.UpdateNodes(ctx, func(tx Tx) error {
		if _, err := authorize(tx, v, id, access.Read); err != nil {
			return err
		}
		return tx.DeleteDraft(v.UserID(), id)
	})
}

// Resolve löst Verweise eines noch nicht gespeicherten Textes auf.
func (s *Service) Resolve(ctx context.Context, v access.Viewer, body string) (links []Node, snippets map[string]string, err error) {
	if len(body) > maxBody {
		return nil, nil, problem.Invalid("markdown", "too_long")
	}
	e := Entry{Body: body}
	err = s.store.ViewNodes(ctx, func(tx Tx) error { return resolve(tx, v, &e) })
	return e.Links, e.Snippets, err
}
