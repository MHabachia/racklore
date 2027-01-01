// Package node enthält die Fachlogik für den Baum aus Ordnern und Einträgen.
//
// Jede Methode verlangt einen access.Viewer. Was ein Benutzer nicht lesen darf,
// verhält sich wie nicht vorhanden (ErrNotFound); was er nur lesen darf, liefert
// beim Ändern ErrForbidden.
package node

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
	"uuid"

	"racklore/internal/access"
	"racklore/internal/content"
	"racklore/internal/entrytype"
	"racklore/internal/leak"
	"racklore/internal/network"
	"racklore/internal/problem"
	"racklore/internal/tag"
)

type Kind string

const (
	KindFolder Kind = "folder"
	KindEntry  Kind = "entry"
)

const (
	maxTitle = 200
	maxBody  = 2 << 20
)

// Statuses gilt für alle Typen. Leer bedeutet "ohne Status".
var Statuses = map[string]bool{"": true, "planned": true, "active": true, "maintenance": true, "offline": true, "retired": true}

type Node struct {
	ID       string
	Kind     Kind
	ParentID string // leer = oberste Ebene
	Title    string
	Slug     string
	ScopeID  string
	TypeID   string // nur bei Einträgen
	Status   string // nur bei Einträgen
	Icon     string // eigenes Symbol; leer = nach Geräteart oder Typ
	// DeviceType ist der Wert des Feldes entrytype.DeviceTypeKey, das bei Geräten das Symbol bestimmt.
	DeviceType string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

type Entry struct {
	Node
	Body       string
	Revision   int64
	Fields     map[string]string // Feldschlüssel → gespeicherter Wert
	Interfaces []network.Interface
	Ports      []network.Port
	Tags       []string
	UpdatedBy  string // Anzeigename

	Review Review

	Links    []Node            // sichtbare Ziele der Wiki-Links
	Snippets map[string]string // eingebundene Textbausteine
}

// Content sind die vom Benutzer änderbaren Teile eines Eintrags.
type Content struct {
	Title  string `json:"title"`
	Status string `json:"status"`
	// Icon ist nil, wenn dazu nichts angegeben ist, etwa bei älteren Fassungen. Dann bleibt das Symbol, wie es ist.
	Icon       *string             `json:"icon,omitempty"`
	Body       string              `json:"body"`
	Tags       []string            `json:"tags"`
	Fields     map[string]string   `json:"fields"`
	Interfaces []network.Interface `json:"interfaces"`
	Ports      []network.Port      `json:"ports"`
}

// Tx bündelt die Datenzugriffe innerhalb einer Transaktion. Gelöschte Knoten sind unsichtbar.
type Tx interface {
	Node(id string) (Node, error)
	Entry(id string) (Entry, error)
	Nodes(scopeIDs []string, all bool) ([]Node, error)
	// Subtree liefert den Knoten selbst und alle nicht gelöschten Nachfahren.
	Subtree(id string) ([]Node, error)
	ChildIDs(parentID string) ([]string, error)
	// InsertNode legt den Knoten hinter allen Geschwistern an.
	InsertNode(n Node, userID string) error
	RenameNode(id, title, slug, userID string, at time.Time) error
	PlaceNode(id, parentID string, position int) error
	MarkDeleted(ids []string, rootID, userID string, at time.Time) error

	InsertEntry(id, typeID string) error
	// SaveEntry ersetzt den Inhalt und erhöht die Revision, sofern expected noch stimmt.
	SaveEntry(id string, expected int64, c Content, values map[string]entrytype.Value) (ok bool, err error)
	BumpRevision(id string) error
	Type(id string) (entrytype.Type, error)

	// OwnScope liefert die ID des Scopes, der an genau diesem Knoten hängt, sonst "".
	OwnScope(nodeID string) (string, error)
	InsertScope(id, nodeID, parentID string) error
	DeleteScope(id string) error
	// Rescope hängt im Teilbaum ab rootID alle Knoten und direkt untergeordneten Scopes von from
	// auf to um, auch gelöschte Knoten: Sie sollen nach einer Wiederherstellung richtig geschützt sein.
	Rescope(rootID, from, to string) error
	SetScopeParent(id, parentID string) error
	// ReplaceRules lehnt unbekannte Rollen ab.
	ReplaceRules(scopeID string, rules map[string]access.Level) error
	ScopeRules(scopeID string) (map[string]access.Level, error)
	// ScopeParent liefert "" beim Wurzel-Scope.
	ScopeParent(scopeID string) (string, error)

	Audit(userID, action, subject string, detail map[string]any) error

	ContentTx
	TrashTx
	CareTx
}

type Store interface {
	ViewNodes(ctx context.Context, fn func(Tx) error) error
	UpdateNodes(ctx context.Context, fn func(Tx) error) error
}

type Service struct {
	store Store
	now   func() time.Time
	// ReviewDays ist die Vorgabe, nach wie vielen Tagen ein Eintrag wieder geprüft werden soll. 0 schaltet ab.
	ReviewDays int
}

func NewService(s Store) *Service { return &Service{store: s, now: time.Now} }

// Tree liefert alle sichtbaren Knoten. Ist der Elternordner nicht sichtbar, erscheint
// ein Knoten auf oberster Ebene, ohne die Existenz des Ordners zu verraten.
func (s *Service) Tree(ctx context.Context, v access.Viewer) (nodes []Node, err error) {
	ids, all := v.ReadableScopes()
	err = s.store.ViewNodes(ctx, func(tx Tx) error {
		nodes, err = tx.Nodes(ids, all)
		return err
	})
	if err != nil {
		return nil, err
	}
	if !all {
		visible := make(map[string]bool, len(nodes))
		for _, n := range nodes {
			visible[n.ID] = true
		}
		for i := range nodes {
			if !visible[nodes[i].ParentID] {
				nodes[i].ParentID = ""
			}
		}
	}
	return nodes, nil
}

func (s *Service) Entry(ctx context.Context, v access.Viewer, id string) (e Entry, err error) {
	err = s.store.ViewNodes(ctx, func(tx Tx) error {
		if _, err := authorize(tx, v, id, access.Read); err != nil {
			return err
		}
		if e, err = tx.Entry(id); err != nil {
			return err
		}
		return resolve(tx, v, &e)
	})
	s.fillReview(&e)
	return e, err
}

// Text ist ein Eintrag zum Lesen, mit der Zahl vermuteter Zugangsdaten darin.
type Text struct {
	Entry
	Secrets int
}

// Texts liefert mehrere Einträge in der angegebenen Reihenfolge. Was fehlt oder verborgen ist, wird ausgelassen.
// Anders als beim Bearbeiten erfährt hier auch ein Leser von vermuteten Zugangsdaten: Er ist dabei, sie auszugeben.
func (s *Service) Texts(ctx context.Context, v access.Viewer, ids []string) (out []Text, err error) {
	out = []Text{}
	err = s.store.ViewNodes(ctx, func(tx Tx) error {
		for _, id := range ids {
			_, err := authorize(tx, v, id, access.Read)
			if errors.Is(err, problem.ErrNotFound) {
				continue
			}
			if err != nil {
				return err
			}
			e, err := tx.Entry(id)
			if err != nil {
				return err
			}
			if err := resolve(tx, v, &e); err != nil {
				return err
			}
			// Bausteine gehören zum ausgegebenen Text.
			found := leak.Find(content.ExpandSnippets(e.Body, e.Snippets))
			if len(found) > 0 {
				done, err := tx.DismissedSecretHints(id)
				if err != nil {
					return err
				}
				found = slices.DeleteFunc(found, func(f leak.Finding) bool { return slices.Contains(done, f.Fingerprint) })
			}
			out = append(out, Text{e, len(found)})
		}
		return nil
	})
	return out, err
}

func (s *Service) CreateFolder(ctx context.Context, v access.Viewer, parentID, title string) (n Node, err error) {
	title, err = cleanTitle(title)
	if err != nil {
		return Node{}, err
	}
	err = s.store.UpdateNodes(ctx, func(tx Tx) error {
		n, err = s.insert(tx, v, KindFolder, parentID, title)
		if err != nil {
			return err
		}
		if err := index(tx, n.ID); err != nil {
			return err
		}
		return tx.Audit(v.UserID(), "folder.create", n.ID, map[string]any{"title": title})
	})
	return n, err
}

func (s *Service) CreateEntry(ctx context.Context, v access.Viewer, parentID, typeID string, c Content) (e Entry, err error) {
	if c.Title, err = cleanTitle(c.Title); err != nil {
		return Entry{}, err
	}
	err = s.store.UpdateNodes(ctx, func(tx Tx) error {
		t, err := tx.Type(typeID)
		if err != nil {
			return problem.Invalid("typeId", "invalid_option")
		}
		c, values, err := checkContent(tx, v, t, c, nil)
		if err != nil {
			return err
		}
		var targets []string
		if c.Body, targets, err = resolveLinks(tx, v, c.Body); err != nil {
			return err
		}
		n, err := s.insert(tx, v, KindEntry, parentID, c.Title)
		if err != nil {
			return err
		}
		if err := tx.InsertEntry(n.ID, typeID); err != nil {
			return err
		}
		if _, err := tx.SaveEntry(n.ID, 0, c, values); err != nil {
			return err
		}
		if err := tx.Audit(v.UserID(), "entry.create", n.ID, map[string]any{"title": c.Title, "type": typeID}); err != nil {
			return err
		}
		e, err = s.afterSave(tx, v, n.ID, targets)
		return err
	})
	s.fillReview(&e)
	return e, err
}

// UpdateEntry speichert nur, wenn seit dem Laden niemand sonst gespeichert hat.
func (s *Service) UpdateEntry(ctx context.Context, v access.Viewer, id string, revision int64, c Content) (e Entry, err error) {
	err = s.store.UpdateNodes(ctx, func(tx Tx) error {
		e, err = s.update(tx, v, id, revision, c, "entry.update")
		return err
	})
	s.fillReview(&e)
	return e, err
}

func (s *Service) update(tx Tx, v access.Viewer, id string, revision int64, c Content, action string) (Entry, error) {
	if _, err := authorize(tx, v, id, access.Edit); err != nil {
		return Entry{}, err
	}
	var err error
	if c.Title, err = cleanTitle(c.Title); err != nil {
		return Entry{}, err
	}
	old, err := tx.Entry(id)
	if err != nil {
		return Entry{}, err
	}
	if c.Icon == nil {
		c.Icon = &old.Icon
	}
	t, err := tx.Type(old.TypeID)
	if err != nil {
		return Entry{}, err
	}
	c, values, err := checkContent(tx, v, t, c, old.Fields)
	if err != nil {
		return Entry{}, err
	}
	var targets []string
	if c.Body, targets, err = resolveLinks(tx, v, c.Body); err != nil {
		return Entry{}, err
	}
	// Einträge aus der Zeit vor dem Verlauf haben für ihren Stand noch keine Fassung.
	if err := tx.SaveRevision(id, old.Revision, old.content(), "", old.UpdatedAt); err != nil {
		return Entry{}, err
	}
	ok, err := tx.SaveEntry(id, revision, c, values)
	if err != nil {
		return Entry{}, err
	}
	if !ok {
		return Entry{}, problem.ErrConflict
	}
	if err := tx.RenameNode(id, c.Title, slugify(c.Title), v.UserID(), s.now()); err != nil {
		return Entry{}, err
	}
	if err := tx.Audit(v.UserID(), action, id, map[string]any{"title": c.Title}); err != nil {
		return Entry{}, err
	}
	return s.afterSave(tx, v, id, targets)
}

// Merge ändert einen Eintrag ausgehend von seinem aktuellen Stand, ohne dass jemand dazwischenkommt. Liefert change
// false, bleibt alles, wie es ist. Beobachter und Webhooks erfahren davon nichts, es steht nur im Audit-Log.
func (s *Service) Merge(ctx context.Context, v access.Viewer, id string, change func(*Entry, entrytype.Type) bool) error {
	return s.store.UpdateNodes(ctx, func(tx Tx) error {
		if _, err := authorize(tx, v, id, access.Edit); err != nil {
			return err
		}
		e, err := tx.Entry(id)
		if err != nil {
			return err
		}
		t, err := tx.Type(e.TypeID)
		if err != nil || !change(&e, t) {
			return err
		}
		_, err = s.update(tx, v, id, e.Revision, e.content(), "entry.sync")
		return err
	})
}

// SetStatus ändert nur den Status und erzeugt wie jede Änderung eine neue Fassung.
func (s *Service) SetStatus(ctx context.Context, v access.Viewer, id, status string) (e Entry, err error) {
	err = s.store.UpdateNodes(ctx, func(tx Tx) error {
		if _, err := authorize(tx, v, id, access.Edit); err != nil {
			return err
		}
		if e, err = tx.Entry(id); err != nil || e.Status == status {
			return err
		}
		c := e.content()
		c.Status = status
		e, err = s.update(tx, v, id, e.Revision, c, "entry.status")
		return err
	})
	return e, err
}

func (s *Service) Rename(ctx context.Context, v access.Viewer, id, title string) (n Node, err error) {
	if title, err = cleanTitle(title); err != nil {
		return Node{}, err
	}
	err = s.store.UpdateNodes(ctx, func(tx Tx) error {
		old, err := authorize(tx, v, id, access.Edit)
		if err != nil {
			return err
		}
		if err := tx.RenameNode(id, title, slugify(title), v.UserID(), s.now()); err != nil {
			return err
		}
		if old.Kind == KindEntry {
			// Ein offener Editor würde den neuen Titel sonst stillschweigend überschreiben.
			if err := tx.BumpRevision(id); err != nil {
				return err
			}
			e, err := tx.Entry(id)
			if err != nil {
				return err
			}
			if err := tx.SaveRevision(id, e.Revision, e.content(), v.UserID(), s.now()); err != nil {
				return err
			}
		}
		if err := index(tx, id); err != nil {
			return err
		}
		if err := tx.Audit(v.UserID(), string(old.Kind)+".rename", id, map[string]any{"from": old.Title, "to": title}); err != nil {
			return err
		}
		n, err = tx.Node(id)
		return err
	})
	return n, err
}

// Move verschiebt einen Knoten samt Inhalt vor beforeID oder, wenn leer, ans Ende.
func (s *Service) Move(ctx context.Context, v access.Viewer, id, parentID, beforeID string) error {
	return s.store.UpdateNodes(ctx, func(tx Tx) error {
		n, err := authorize(tx, v, id, access.Edit)
		if err != nil {
			return err
		}
		newScope, err := targetScope(tx, v, parentID)
		if err != nil {
			return err
		}
		subtree, err := tx.Subtree(id)
		if err != nil {
			return err
		}
		for _, d := range subtree {
			if d.ID == parentID {
				return problem.ErrCycle
			}
			// Am neuen Ort erben geschützte Unterelemente andere Regeln. Das darf nur auslösen,
			// wer sie auch einzeln verschieben dürfte.
			if parentID != n.ParentID && !v.Can(d.ScopeID, access.Edit) {
				return problem.ErrForbidden
			}
		}

		siblings, err := tx.ChildIDs(parentID)
		if err != nil {
			return err
		}
		order := make([]string, 0, len(siblings)+1)
		placed := false
		for _, sib := range siblings {
			if sib == beforeID && beforeID != id {
				order, placed = append(order, id), true
			}
			if sib != id {
				order = append(order, sib)
			}
		}
		if !placed {
			if beforeID != "" && beforeID != id {
				return problem.Invalid("beforeId", "invalid_ref")
			}
			order = append(order, id)
		}
		for i, sib := range order {
			if err := tx.PlaceNode(sib, parentID, i); err != nil {
				return err
			}
		}

		if parentID != n.ParentID {
			own, err := tx.OwnScope(id)
			if err != nil {
				return err
			}
			if own != "" {
				err = tx.SetScopeParent(own, newScope)
			} else if n.ScopeID != newScope {
				err = tx.Rescope(id, n.ScopeID, newScope)
			}
			if err != nil {
				return err
			}
		}
		return tx.Audit(v.UserID(), string(n.Kind)+".move", id, map[string]any{"from": n.ParentID, "to": parentID})
	})
}

// Delete legt den Knoten samt Inhalt in den Papierkorb.
func (s *Service) Delete(ctx context.Context, v access.Viewer, id string) error {
	return s.store.UpdateNodes(ctx, func(tx Tx) error {
		n, err := authorize(tx, v, id, access.Edit)
		if err != nil {
			return err
		}
		subtree, err := tx.Subtree(id)
		if err != nil {
			return err
		}
		ids := make([]string, len(subtree))
		for i, d := range subtree {
			// Sonst könnte jemand über den Ordner löschen, was er einzeln nicht ändern darf.
			if !v.Can(d.ScopeID, access.Edit) {
				return problem.ErrForbidden
			}
			ids[i] = d.ID
		}
		if err := tx.MarkDeleted(ids, id, v.UserID(), s.now()); err != nil {
			return err
		}
		return tx.Audit(v.UserID(), string(n.Kind)+".delete", id, map[string]any{"title": n.Title, "count": len(ids)})
	})
}

// SetRules gibt einem Knoten eigene Regeln (Rolle → Stufe). Ohne Regeln erbt er wieder.
func (s *Service) SetRules(ctx context.Context, v access.Viewer, id string, rules map[string]access.Level) error {
	if err := checkRules(rules); err != nil {
		return err
	}
	return s.store.UpdateNodes(ctx, func(tx Tx) error {
		n, err := authorize(tx, v, id, access.Manage)
		if err != nil {
			return err
		}
		own, err := tx.OwnScope(id)
		if err != nil {
			return err
		}
		inherited, err := inheritedScope(tx, n)
		if err != nil {
			return err
		}

		switch {
		case len(rules) == 0 && own != "":
			if err := tx.Rescope(id, own, inherited); err != nil {
				return err
			}
			if err := tx.DeleteScope(own); err != nil {
				return err
			}
		case len(rules) > 0:
			if own == "" {
				own = uuid.NewV7().String()
				if err := tx.InsertScope(own, id, inherited); err != nil {
					return err
				}
				if err := tx.Rescope(id, inherited, own); err != nil {
					return err
				}
			}
			if err := tx.ReplaceRules(own, rules); err != nil {
				return err
			}
		}
		return tx.Audit(v.UserID(), "acl.set", id, map[string]any{"rules": rules})
	})
}

// SetRootRules bestimmt, was ohne eigene Regeln gilt.
func (s *Service) SetRootRules(ctx context.Context, v access.Viewer, rules map[string]access.Level) error {
	if !v.IsAdmin() {
		return problem.ErrForbidden
	}
	if err := checkRules(rules); err != nil {
		return err
	}
	return s.store.UpdateNodes(ctx, func(tx Tx) error {
		if err := tx.ReplaceRules(access.RootScope, rules); err != nil {
			return err
		}
		return tx.Audit(v.UserID(), "acl.set", access.RootScope, map[string]any{"rules": rules})
	})
}

// Rules liefert die eigenen Regeln eines Knotens und die, die er ohne sie erben würde.
func (s *Service) Rules(ctx context.Context, v access.Viewer, id string) (own, inherited map[string]access.Level, err error) {
	err = s.store.ViewNodes(ctx, func(tx Tx) error {
		n, err := authorize(tx, v, id, access.Manage)
		if err != nil {
			return err
		}
		scope, err := tx.OwnScope(id)
		if err != nil {
			return err
		}
		own = map[string]access.Level{}
		if scope != "" {
			if own, err = tx.ScopeRules(scope); err != nil {
				return err
			}
		}
		if scope, err = inheritedScope(tx, n); err != nil {
			return err
		}
		inherited, err = effectiveRules(tx, scope)
		return err
	})
	return own, inherited, err
}

func (s *Service) RootRules(ctx context.Context, v access.Viewer) (rules map[string]access.Level, err error) {
	if !v.IsAdmin() {
		return nil, problem.ErrForbidden
	}
	err = s.store.ViewNodes(ctx, func(tx Tx) error {
		rules, err = tx.ScopeRules(access.RootScope)
		return err
	})
	return rules, err
}

// effectiveRules folgt derselben Regel wie access.NewViewer: Je Rolle gilt die nächstgelegene Angabe.
func effectiveRules(tx Tx, scope string) (map[string]access.Level, error) {
	out, seen := map[string]access.Level{}, map[string]bool{}
	for scope != "" && !seen[scope] {
		seen[scope] = true
		rules, err := tx.ScopeRules(scope)
		if err != nil {
			return nil, err
		}
		for role, level := range rules {
			if _, ok := out[role]; !ok {
				out[role] = level
			}
		}
		if scope, err = tx.ScopeParent(scope); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func inheritedScope(tx Tx, n Node) (string, error) {
	if n.ParentID == "" {
		return access.RootScope, nil
	}
	parent, err := tx.Node(n.ParentID)
	return parent.ScopeID, err
}

func checkRules(rules map[string]access.Level) error {
	for _, level := range rules {
		if level < access.None || level > access.Manage {
			return problem.Invalid("rules", "invalid_option")
		}
	}
	return nil
}

func (s *Service) insert(tx Tx, v access.Viewer, kind Kind, parentID, title string) (Node, error) {
	scope, err := targetScope(tx, v, parentID)
	if err != nil {
		return Node{}, err
	}
	now := s.now()
	n := Node{ID: uuid.NewV7().String(), Kind: kind, ParentID: parentID, Title: title, Slug: slugify(title),
		ScopeID: scope, CreatedAt: now, UpdatedAt: now}
	return n, tx.InsertNode(n, v.UserID())
}

func authorize(tx Tx, v access.Viewer, id string, min access.Level) (Node, error) {
	n, err := tx.Node(id)
	if err != nil {
		return Node{}, err
	}
	if !v.Can(n.ScopeID, access.Read) {
		return Node{}, problem.ErrNotFound
	}
	if !v.Can(n.ScopeID, min) {
		return Node{}, problem.ErrForbidden
	}
	return n, nil
}

// targetScope prüft, ob unter parentID angelegt werden darf, und liefert den dort geltenden Scope.
func targetScope(tx Tx, v access.Viewer, parentID string) (string, error) {
	if parentID == "" {
		if !v.Can(access.RootScope, access.Edit) {
			return "", problem.ErrForbidden
		}
		return access.RootScope, nil
	}
	parent, err := authorize(tx, v, parentID, access.Edit)
	if err != nil {
		return "", err
	}
	if parent.Kind != KindFolder {
		return "", problem.Invalid("parentId", "not_a_folder")
	}
	return parent.ScopeID, nil
}

// checkContent prüft alle Angaben gegen den Typ. previous sind die bisherigen Werte.
func checkContent(tx Tx, v access.Viewer, t entrytype.Type, c Content, previous map[string]string) (Content, map[string]entrytype.Value, error) {
	var bad problem.Validation
	collect := func(err error) error {
		if list, ok := err.(problem.Validation); ok {
			bad = append(bad, list...)
			return nil
		}
		return err
	}

	if !Statuses[c.Status] {
		bad.Add("status", "invalid_option")
	}
	if c.Icon == nil {
		c.Icon = new(string)
	} else if *c.Icon != "" && !entrytype.ValidIcon(*c.Icon) {
		bad.Add("icon", "invalid_option")
	}
	if len(c.Body) > maxBody {
		bad.Add("body", "too_long")
	}
	// Das Nullzeichen ist in Markdown nicht erlaubt und PostgreSQL kann es nicht speichern.
	c.Body = strings.ReplaceAll(strings.ReplaceAll(c.Body, "\r\n", "\n"), "\x00", "\uFFFD")
	c.Tags = tag.Clean(c.Tags, &bad)

	values := map[string]entrytype.Value{}
	known := map[string]bool{}
	for _, f := range t.Fields {
		known[f.Key] = !f.Kind.Structured()
		raw := strings.TrimSpace(c.Fields[f.Key])
		if raw == "" {
			if f.Required {
				bad.Add("fields."+f.Key, "required")
			}
			continue
		}
		if f.Kind.Structured() {
			continue
		}
		value, code := f.Normalize(raw)
		if code != "" {
			bad.Add("fields."+f.Key, code)
			continue
		}
		// Unveränderte Verweise bleiben gültig, auch wenn das Ziel für diesen Benutzer verborgen ist.
		if f.Kind == entrytype.KindRef && value.Text != previous[f.Key] {
			if _, err := authorize(tx, v, value.Text, access.Read); err != nil {
				bad.Add("fields."+f.Key, "invalid_ref")
				continue
			}
		}
		values[f.ID] = value
	}
	for key := range c.Fields {
		if !known[key] {
			bad.Add("fields."+key, "unknown_field")
		}
	}

	var err error
	if c.Interfaces, err = network.NormalizeInterfaces(c.Interfaces); collect(err) != nil {
		return c, nil, err
	}
	if c.Ports, err = network.NormalizePorts(c.Ports); collect(err) != nil {
		return c, nil, err
	}
	if len(c.Interfaces) > 0 && !t.Has(entrytype.KindInterfaces) {
		bad.Add("interfaces", "unknown_field")
	}
	if len(c.Ports) > 0 && !t.Has(entrytype.KindPorts) {
		bad.Add("ports", "unknown_field")
	}
	return c, values, bad.Err()
}

func cleanTitle(title string) (string, error) {
	title = strings.Join(strings.Fields(strings.ReplaceAll(title, "\x00", "")), " ")
	if title == "" {
		return "", problem.Invalid("title", "required")
	}
	if utf8.RuneCountInString(title) > maxTitle {
		return "", problem.Invalid("title", "too_long")
	}
	return title, nil
}

var slugReplacer = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss")

// slugify erzeugt den lesbaren Teil der Adresse. Eindeutig ist nur die ID.
func slugify(title string) string {
	var b strings.Builder
	dash := false
	for _, r := range slugReplacer.Replace(strings.ToLower(title)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			dash = false
		} else {
			dash = true
		}
		if b.Len() > 80 {
			break
		}
	}
	if b.Len() == 0 {
		return "-"
	}
	return b.String()
}
