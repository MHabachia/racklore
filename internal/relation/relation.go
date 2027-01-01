// Package relation verknüpft Einträge über typisierte Beziehungen und wertet sie als Graph aus.
//
// Verborgene Einträge erscheinen nirgends mit Namen oder ID, nur als Anzahl.
package relation

import (
	"context"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"racklore/internal/access"
	"racklore/internal/problem"
)

type Type string

// Gelesen wird immer von der Quelle zum Ziel: "Quelle läuft auf Ziel".
const (
	RunsOn       Type = "runs_on"
	DependsOn    Type = "depends_on"
	ReachableVia Type = "reachable_via"
	ConnectedTo  Type = "connected_to"
	BacksUpTo    Type = "backs_up_to"
	DocumentedIn Type = "documented_in"
)

var Types = []Type{RunsOn, DependsOn, ReachableVia, ConnectedTo, BacksUpTo, DocumentedIn}

// symmetric gilt für Beziehungen ohne Richtung.
func (t Type) symmetric() bool { return t == ConnectedTo }

const (
	maxNote  = 500
	MaxDepth = 6
	maxMoved = 20_000
	maxCoord = 1e7
)

type Node struct {
	ID, Title, Slug, TypeID, Status, ScopeID string
	Tags                                     []string
}

type Relation struct {
	ID, SourceID, TargetID string
	Type                   Type
	Note                   string
	Auto                   bool // von der Erkennung angelegt
}

type Point struct{ X, Y float64 }

// TopologyScope ist der Ort der Anordnung des Netzplans, neben "" für die globale Karte und Eintrags-IDs.
const TopologyScope = "topology"

type Graph struct {
	Nodes     []Node
	Relations []Relation
	Positions map[string]Point
	Hidden    int // verborgene Nachbarn der gezeigten Einträge
}

type Tx interface {
	// GraphNode liefert problem.ErrNotFound, wenn es keinen solchen Eintrag gibt.
	GraphNode(id string) (Node, error)
	// GraphNodes liefert alle nicht gelöschten Einträge, auch verborgene.
	GraphNodes() ([]Node, error)
	// Relations liefert alle Beziehungen, deren beide Enden nicht gelöscht sind.
	Relations() ([]Relation, error)
	Relation(id string) (Relation, error)
	// InsertRelation liefert ok=false, wenn es die Beziehung schon gibt.
	InsertRelation(r Relation, userID string, at time.Time) (ok bool, err error)
	UpdateNote(id, note string) error
	DeleteRelation(id string) error

	Positions(userID, scope string) (map[string]Point, error)
	ReplacePositions(userID, scope string, points map[string]Point) error
	Audit(userID, action, subject string, detail map[string]any) error
}

type Store interface {
	ViewRelations(ctx context.Context, fn func(Tx) error) error
	UpdateRelations(ctx context.Context, fn func(Tx) error) error
}

type Service struct{ store Store }

func NewService(s Store) *Service { return &Service{store: s} }

// CanEdit: Eine Beziehung gehört zur Quelle; ohne Richtung genügt das Recht an einem der beiden Enden.
func CanEdit(v access.Viewer, t Type, source, target Node) bool {
	return v.Can(source.ScopeID, access.Edit) || t.symmetric() && v.Can(target.ScopeID, access.Edit)
}

func readable(tx Tx, v access.Viewer, id string) (Node, error) {
	n, err := tx.GraphNode(id)
	if err == nil && !v.Can(n.ScopeID, access.Read) {
		return Node{}, problem.ErrNotFound
	}
	return n, err
}

func (s *Service) Create(ctx context.Context, v access.Viewer, r Relation) (Relation, error) {
	if !slices.Contains(Types, r.Type) {
		return Relation{}, problem.Invalid("type", "invalid_option")
	}
	if r.SourceID == r.TargetID {
		return Relation{}, problem.Invalid("targetId", "self_relation")
	}
	if r.Type.symmetric() && r.SourceID > r.TargetID {
		r.SourceID, r.TargetID = r.TargetID, r.SourceID // sonst gäbe es dieselbe Verbindung zweimal
	}
	var err error
	if r.Note, err = cleanNote(r.Note); err != nil {
		return Relation{}, err
	}
	r.ID = uuid.NewV7().String()
	return r, s.store.UpdateRelations(ctx, func(tx Tx) error {
		source, err := readable(tx, v, r.SourceID)
		if err != nil {
			return err
		}
		target, err := readable(tx, v, r.TargetID)
		if err != nil {
			return err
		}
		if !CanEdit(v, r.Type, source, target) {
			return problem.ErrForbidden
		}
		ok, err := tx.InsertRelation(r, v.UserID(), time.Now())
		if err != nil {
			return err
		}
		if !ok {
			return problem.Invalid("targetId", "duplicate")
		}
		return tx.Audit(v.UserID(), "relation.create", r.SourceID, map[string]any{"type": r.Type, "target": r.TargetID})
	})
}

func (s *Service) SetNote(ctx context.Context, v access.Viewer, id, note string) error {
	note, err := cleanNote(note)
	if err != nil {
		return err
	}
	return s.change(ctx, v, id, func(tx Tx, r Relation) error {
		if err := tx.UpdateNote(id, note); err != nil {
			return err
		}
		return tx.Audit(v.UserID(), "relation.note", r.SourceID, map[string]any{"type": r.Type, "target": r.TargetID})
	})
}

func (s *Service) Delete(ctx context.Context, v access.Viewer, id string) error {
	return s.change(ctx, v, id, func(tx Tx, r Relation) error {
		if err := tx.DeleteRelation(id); err != nil {
			return err
		}
		return tx.Audit(v.UserID(), "relation.delete", r.SourceID, map[string]any{"type": r.Type, "target": r.TargetID})
	})
}

func (s *Service) change(ctx context.Context, v access.Viewer, id string, fn func(Tx, Relation) error) error {
	return s.store.UpdateRelations(ctx, func(tx Tx) error {
		r, err := tx.Relation(id)
		if err != nil {
			return err
		}
		source, err := readable(tx, v, r.SourceID)
		if err != nil {
			return err
		}
		target, err := readable(tx, v, r.TargetID)
		if err != nil {
			return err
		}
		if !CanEdit(v, r.Type, source, target) {
			return problem.ErrForbidden
		}
		return fn(tx, r)
	})
}

func cleanNote(note string) (string, error) {
	note = strings.Join(strings.Fields(note), " ")
	if utf8.RuneCountInString(note) > maxNote {
		return "", problem.Invalid("note", "too_long")
	}
	return note, nil
}

// network ist der gesamte Graph mit der Sicht eines Benutzers.
type network struct {
	nodes     map[string]Node
	order     []string // wie von der Datenbank geliefert
	visible   map[string]bool
	relations []Relation
}

func load(tx Tx, v access.Viewer) (network, error) {
	all, err := tx.GraphNodes()
	if err != nil {
		return network{}, err
	}
	g := network{nodes: make(map[string]Node, len(all)), visible: make(map[string]bool, len(all))}
	for _, n := range all {
		g.nodes[n.ID], g.visible[n.ID] = n, v.Can(n.ScopeID, access.Read)
		g.order = append(g.order, n.ID)
	}
	g.relations, err = tx.Relations()
	return g, err
}

// Graph liefert alles Sichtbare oder, mit root, die Umgebung eines Eintrags bis zur Tiefe depth.
// Einträge ohne sichtbare Beziehung fehlen in der globalen Karte, sofern isolated nicht gesetzt ist.
func (s *Service) Graph(ctx context.Context, v access.Viewer, root string, depth int, isolated bool) (out Graph, err error) {
	depth = min(max(depth, 1), MaxDepth)
	err = s.store.ViewRelations(ctx, func(tx Tx) error {
		if root != "" {
			if _, err := readable(tx, v, root); err != nil {
				return err
			}
		}
		g, err := load(tx, v)
		if err != nil {
			return err
		}
		out = g.around(root, depth, isolated)
		out.Positions, err = tx.Positions(v.UserID(), root)
		if err != nil {
			return err
		}
		for id := range out.Positions {
			if !g.visible[id] {
				delete(out.Positions, id)
			}
		}
		return nil
	})
	return out, err
}

func (g network) around(root string, depth int, isolated bool) Graph {
	neighbours := map[string][]string{}
	for _, r := range g.relations {
		neighbours[r.SourceID] = append(neighbours[r.SourceID], r.TargetID)
		neighbours[r.TargetID] = append(neighbours[r.TargetID], r.SourceID)
	}
	include := map[string]bool{}
	if root == "" {
		for id, visible := range g.visible {
			include[id] = visible && (isolated || slices.ContainsFunc(neighbours[id], func(n string) bool { return g.visible[n] }))
		}
	} else {
		include[root] = true
		for frontier := []string{root}; depth > 0 && len(frontier) > 0; depth-- {
			var next []string
			for _, id := range frontier {
				for _, n := range neighbours[id] {
					// Der Weg endet an verborgenen Einträgen, sonst ließen sich Zusammenhänge dahinter erschließen.
					if g.visible[n] && !include[n] {
						include[n] = true
						next = append(next, n)
					}
				}
			}
			frontier = next
		}
	}

	out := Graph{Nodes: []Node{}, Relations: []Relation{}}
	hidden := map[string]bool{}
	for _, id := range g.order {
		if !include[id] {
			continue
		}
		out.Nodes = append(out.Nodes, g.nodes[id])
		for _, n := range neighbours[id] {
			if !g.visible[n] {
				hidden[n] = true
			}
		}
	}
	out.Hidden = len(hidden)
	for _, r := range g.relations {
		if include[r.SourceID] && include[r.TargetID] {
			out.Relations = append(out.Relations, r)
		}
	}
	return out
}

// SavePositions ersetzt die eigene Anordnung einer Karte. Eine leere Liste setzt sie zurück.
func (s *Service) SavePositions(ctx context.Context, v access.Viewer, root string, points map[string]Point) error {
	if len(points) > maxMoved {
		return problem.Invalid("positions", "too_many")
	}
	for _, p := range points {
		if math.IsNaN(p.X+p.Y) || math.Abs(p.X) > maxCoord || math.Abs(p.Y) > maxCoord {
			return problem.Invalid("positions", "invalid_number")
		}
	}
	return s.store.UpdateRelations(ctx, func(tx Tx) error {
		if root != "" && root != TopologyScope {
			if _, err := readable(tx, v, root); err != nil {
				return err
			}
		}
		// Unbekannte und verborgene Einträge werden still übergangen: Sie können seit dem Laden gelöscht sein.
		all, err := tx.GraphNodes()
		if err != nil {
			return err
		}
		keep := make(map[string]Point, len(points))
		for _, n := range all {
			if p, ok := points[n.ID]; ok && v.Can(n.ScopeID, access.Read) {
				keep[n.ID] = p
			}
		}
		return tx.ReplacePositions(v.UserID(), root, keep)
	})
}
