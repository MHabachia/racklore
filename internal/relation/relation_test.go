package relation_test

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"racklore/internal/access"
	"racklore/internal/auth"
	"racklore/internal/node"
	"racklore/internal/problem"
	"racklore/internal/relation"
	"racklore/internal/testdb"
)

type env struct {
	*testing.T
	nodes         *node.Service
	rel           *relation.Service
	admin, viewer access.Viewer
	id            map[string]string
	view          func(string) access.Viewer
}

// setup legt die genannten Einträge an. Namen mit ! sind nur für Admins sichtbar.
func setup(t *testing.T, names ...string) env {
	db, _ := testdb.New(t)
	e := env{T: t, nodes: node.NewService(db), rel: relation.NewService(db), id: map[string]string{}}
	e.view = func(user string) access.Viewer {
		v, err := access.NewService(db).Viewer(t.Context(), user)
		e.check(err)
		return v
	}
	for _, role := range []string{"admin", "editor", "viewer"} {
		e.check(db.InsertUser(t.Context(), auth.User{ID: role, Username: role, DisplayName: role, Hash: "x"}, []string{role}, false, time.Now()))
	}
	e.admin = e.view("admin")
	for _, name := range names {
		x, err := e.nodes.CreateEntry(t.Context(), e.admin, "", "host", node.Content{Title: name})
		e.check(err)
		e.id[name] = x.ID
		if strings.HasPrefix(name, "!") {
			e.check(e.nodes.SetRules(t.Context(), e.admin, x.ID, map[string]access.Level{"editor": access.None, "viewer": access.None}))
		}
	}
	e.viewer = e.view("viewer")
	return e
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

func (e env) link(source string, t relation.Type, target string) string {
	e.Helper()
	r, err := e.rel.Create(e.Context(), e.admin, relation.Relation{SourceID: e.id[source], TargetID: e.id[target], Type: t})
	e.check(err)
	return r.ID
}

func (e env) graph(v access.Viewer, root string, depth int) (string, relation.Graph) {
	e.Helper()
	g, err := e.rel.Graph(e.Context(), v, e.id[root], depth, false)
	e.check(err)
	names := []string{}
	for _, n := range g.Nodes {
		names = append(names, n.Title)
	}
	return strings.Join(names, " "), g
}

func (e env) impact(v access.Viewer, root string) string {
	e.Helper()
	r, err := e.rel.Impact(e.Context(), v, e.id[root])
	e.check(err)
	names := map[string]string{}
	for name, id := range e.id {
		names[id] = name
	}
	out := []string{}
	for _, s := range r.Steps {
		out = append(out, fmt.Sprintf("%s:%s<%s", s.Node.Title, s.Effect, names[s.Via]))
	}
	slices.Sort(out)
	return fmt.Sprintf("%s +%d", strings.Join(out, " "), r.Hidden)
}

func TestRules(t *testing.T) {
	e := setup(t, "a", "b", "!c")
	add := func(v access.Viewer, s, d string, k relation.Type) error {
		_, err := e.rel.Create(t.Context(), v, relation.Relation{SourceID: e.id[s], TargetID: e.id[d], Type: k})
		return err
	}
	invalid := func(err error) {
		t.Helper()
		var v problem.Validation
		if !errors.As(err, &v) {
			t.Fatalf("erhalten %v", err)
		}
	}
	id := e.link("a", relation.RunsOn, "b")
	invalid(add(e.admin, "a", "b", relation.RunsOn))
	invalid(add(e.admin, "a", "a", relation.RunsOn))
	invalid(add(e.admin, "a", "b", "erfunden"))
	e.link("a", relation.DependsOn, "b") // andere Art ist erlaubt
	e.link("b", relation.ConnectedTo, "a")
	invalid(add(e.admin, "a", "b", relation.ConnectedTo)) // ohne Richtung gibt es sie schon

	e.expect(add(e.viewer, "b", "a", relation.RunsOn), problem.ErrForbidden)
	e.expect(e.rel.Delete(t.Context(), e.viewer, id), problem.ErrForbidden)
	editor := e.view("editor")
	e.expect(add(editor, "a", "!c", relation.RunsOn), problem.ErrNotFound)
	e.expect(add(editor, "!c", "a", relation.RunsOn), problem.ErrNotFound)
	hidden := e.link("a", relation.RunsOn, "!c")
	e.expect(e.rel.Delete(t.Context(), editor, hidden), problem.ErrNotFound)
	e.expect(e.rel.SetNote(t.Context(), editor, hidden, "x"), problem.ErrNotFound)

	e.check(e.rel.SetNote(t.Context(), editor, id, "  im   Regal "))
	_, g := e.graph(e.admin, "a", 1)
	if i := slices.IndexFunc(g.Relations, func(r relation.Relation) bool { return r.ID == id }); g.Relations[i].Note != "im Regal" {
		t.Error(g.Relations[i])
	}
	e.check(e.rel.Delete(t.Context(), editor, id))
	e.expect(e.rel.Delete(t.Context(), editor, id), problem.ErrNotFound)
}

func TestGraphHidesWhatIsForbidden(t *testing.T) {
	e := setup(t, "a", "b", "c", "d", "!x", "solo")
	e.link("a", relation.RunsOn, "b")
	e.link("b", relation.DependsOn, "c")
	e.link("c", relation.RunsOn, "!x")
	e.link("!x", relation.RunsOn, "d")

	for _, tt := range []struct {
		v      access.Viewer
		root   string
		depth  int
		want   string
		hidden int
	}{
		{e.admin, "", 1, "!x a b c d", 0}, {e.viewer, "", 1, "a b c", 1},
		{e.admin, "a", 1, "a b", 0}, {e.admin, "a", 6, "!x a b c d", 0},
		{e.viewer, "a", 2, "a b c", 1}, {e.viewer, "a", 6, "a b c", 1}, {e.viewer, "solo", 3, "solo", 0},
	} {
		names, g := e.graph(tt.v, tt.root, tt.depth)
		if names != tt.want || g.Hidden != tt.hidden {
			t.Errorf("%s/%d: %q +%d, erwartet %q +%d", tt.root, tt.depth, names, g.Hidden, tt.want, tt.hidden)
		}
		for _, r := range g.Relations {
			if tt.v.UserID() == "viewer" && (r.SourceID == e.id["!x"] || r.TargetID == e.id["!x"]) {
				t.Error("Beziehung zu verborgenem Eintrag geliefert")
			}
		}
	}
	_, err := e.rel.Graph(t.Context(), e.viewer, e.id["!x"], 1, false)
	e.expect(err, problem.ErrNotFound)
	_, err = e.rel.Impact(t.Context(), e.viewer, e.id["!x"])
	e.expect(err, problem.ErrNotFound)

	e.check(e.nodes.Delete(t.Context(), e.admin, e.id["b"]))
	if names, _ := e.graph(e.viewer, "", 1); names != "" {
		t.Errorf("gelöschter Eintrag wirkt noch: %q", names)
	}
}

func TestImpact(t *testing.T) {
	e := setup(t, "host", "vm", "db", "app", "proxy", "site", "nas", "laptop", "doc", "!geheim", "dahinter")
	e.link("vm", relation.RunsOn, "host")
	e.link("db", relation.RunsOn, "vm")
	e.link("app", relation.DependsOn, "db")
	e.link("proxy", relation.RunsOn, "host")
	e.link("site", relation.ReachableVia, "proxy")
	e.link("laptop", relation.BacksUpTo, "nas")
	e.link("nas", relation.ReachableVia, "site")
	e.link("app", relation.ReachableVia, "proxy") // fällt ohnehin aus, die schwerere Wirkung zählt
	e.link("doc", relation.DocumentedIn, "host")
	e.link("host", relation.DependsOn, "app") // Kreis
	e.link("!geheim", relation.RunsOn, "host")
	e.link("dahinter", relation.RunsOn, "!geheim")

	common := "app:outage<db db:outage<vm laptop:backup<nas nas:unreachable<site proxy:outage<host site:unreachable<proxy vm:outage<host"
	if got, want := e.impact(e.viewer, "host"), common+" +1"; got != want {
		t.Errorf("Betrachter:\n%s\n%s", got, want)
	}
	if got, want := e.impact(e.admin, "host"), "!geheim:outage<host app:outage<db dahinter:outage<!geheim"+strings.TrimPrefix(common, "app:outage<db")+" +0"; got != want {
		t.Errorf("Admin:\n%s\n%s", got, want)
	}
	if got := e.impact(e.viewer, "laptop"); got != " +0" {
		t.Error(got)
	}
}

func TestPositionsArePersonal(t *testing.T) {
	e := setup(t, "a", "b", "!x")
	e.link("a", relation.RunsOn, "b")
	points := map[string]relation.Point{e.id["a"]: {X: 1.5, Y: -2}, e.id["!x"]: {X: 9}, "unbekannt": {}}
	e.check(e.rel.SavePositions(t.Context(), e.viewer, "", points))
	if _, g := e.graph(e.viewer, "", 1); len(g.Positions) != 1 || g.Positions[e.id["a"]] != (relation.Point{X: 1.5, Y: -2}) {
		t.Error(g.Positions)
	}
	if _, g := e.graph(e.admin, "", 1); len(g.Positions) != 0 {
		t.Error("fremde Anordnung sichtbar")
	}
	if _, g := e.graph(e.viewer, "a", 1); len(g.Positions) != 0 {
		t.Error("Anordnung gilt in der falschen Karte")
	}
	if e.rel.SavePositions(t.Context(), e.viewer, "", map[string]relation.Point{e.id["a"]: {X: math.Inf(1)}}) == nil {
		t.Error("unendlich angenommen")
	}
	e.expect(e.rel.SavePositions(t.Context(), e.viewer, e.id["!x"], nil), problem.ErrNotFound)
	e.check(e.rel.SavePositions(t.Context(), e.viewer, "", nil))
	if _, g := e.graph(e.viewer, "", 1); len(g.Positions) != 0 {
		t.Error("nicht zurückgesetzt")
	}
}
