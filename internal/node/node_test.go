package node_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"racklore/internal/access"
	"racklore/internal/auth"
	"racklore/internal/network"
	"racklore/internal/node"
	"racklore/internal/problem"
	"racklore/internal/store"
	"racklore/internal/testdb"
)

type env struct {
	*testing.T
	db    *store.DB
	nodes *node.Service
	admin access.Viewer
}

func setup(t *testing.T) env {
	db, _ := testdb.New(t)
	e := env{T: t, db: db, nodes: node.NewService(db)}
	for _, role := range []string{"admin", "editor", "viewer"} {
		u := auth.User{ID: role, Username: role, DisplayName: role, Hash: "x"}
		e.check(db.InsertUser(t.Context(), u, []string{role}, false, time.Now()))
	}
	e.admin = e.as("admin")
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

func (e env) invalid(err error, path, code string) {
	e.Helper()
	var v problem.Validation
	if !errors.As(err, &v) || !slices.Contains(v, problem.FieldError{Path: path, Code: code}) {
		e.Fatalf("erhalten %v, erwartet %s: %s", err, path, code)
	}
}

// as berechnet die Rechte neu, so wie es bei jeder Anfrage geschieht.
func (e env) as(user string) access.Viewer {
	e.Helper()
	v, err := access.NewService(e.db).Viewer(context.Background(), user)
	e.check(err)
	return v
}

func (e env) folder(parent, title string) string {
	e.Helper()
	n, err := e.nodes.CreateFolder(e.Context(), e.admin, parent, title)
	e.check(err)
	return n.ID
}

func (e env) entry(parent, title string) string {
	e.Helper()
	n, err := e.nodes.CreateEntry(e.Context(), e.admin, parent, "host", node.Content{Title: title})
	e.check(err)
	return n.ID
}

func (e env) titles(v access.Viewer, parent string) string {
	e.Helper()
	tree, err := e.nodes.Tree(e.Context(), v)
	e.check(err)
	var out []string
	for _, n := range tree {
		if n.ParentID == parent {
			out = append(out, n.Title)
		}
	}
	return strings.Join(out, " ")
}

func TestMoveRejectsCycles(t *testing.T) {
	e := setup(t)
	a := e.folder("", "a")
	b := e.folder(a, "b")
	c := e.folder(b, "c")
	for _, target := range []string{a, b, c} {
		e.expect(e.nodes.Move(t.Context(), e.admin, a, target, ""), problem.ErrCycle)
	}
	e.check(e.nodes.Move(t.Context(), e.admin, c, "", ""))
	e.check(e.nodes.Move(t.Context(), e.admin, a, c, ""))
}

func TestMoveOrder(t *testing.T) {
	e := setup(t)
	a, b, c := e.folder("", "a"), e.folder("", "b"), e.folder("", "c")
	steps := []struct{ id, before, want string }{
		{c, a, "c a b"}, {c, "", "a b c"}, {a, c, "b a c"}, {a, a, "b c a"}, {b, "", "c a b"},
	}
	for _, s := range steps {
		e.check(e.nodes.Move(t.Context(), e.admin, s.id, "", s.before))
		if got := e.titles(e.admin, ""); got != s.want {
			t.Fatalf("erhalten %q, erwartet %q", got, s.want)
		}
	}
	other := e.folder(a, "x")
	e.invalid(e.nodes.Move(t.Context(), e.admin, b, "", other), "beforeId", "invalid_ref")
	e.invalid(e.nodes.Move(t.Context(), e.admin, b, e.entry("", "host"), ""), "parentId", "not_a_folder")
}

func TestRulesHideSubtree(t *testing.T) {
	e := setup(t)
	secret := e.folder("", "geheim")
	host := e.entry(secret, "host")
	open := e.folder(secret, "offen")
	page := e.entry(open, "seite")
	e.check(e.nodes.SetRules(t.Context(), e.admin, secret, map[string]access.Level{"viewer": access.None}))

	if got := e.titles(e.as("viewer"), ""); got != "" {
		t.Fatalf("sichtbar: %q", got)
	}
	_, err := e.nodes.Entry(t.Context(), e.as("viewer"), host)
	e.expect(err, problem.ErrNotFound)
	// Die Regel gilt nur für die Rolle viewer; editor erbt weiter von der Wurzel.
	_, err = e.nodes.Entry(t.Context(), e.as("editor"), host)
	e.check(err)

	// Ein freigegebener Unterordner erscheint oben, ohne den verborgenen Ordner zu verraten.
	e.check(e.nodes.SetRules(t.Context(), e.admin, open, map[string]access.Level{"viewer": access.Read}))
	if got := e.titles(e.as("viewer"), ""); got != "offen" {
		t.Fatalf("oben sichtbar: %q", got)
	}
	_, err = e.nodes.Entry(t.Context(), e.as("viewer"), page)
	e.check(err)

	// Ohne eigene Regeln erbt der Unterordner wieder das Verbot.
	e.check(e.nodes.SetRules(t.Context(), e.admin, open, nil))
	_, err = e.nodes.Entry(t.Context(), e.as("viewer"), page)
	e.expect(err, problem.ErrNotFound)
}

func TestRulesSetAboveExistingScope(t *testing.T) {
	e := setup(t)
	outer := e.folder("", "außen")
	inner := e.folder(outer, "innen")
	page := e.entry(inner, "seite")
	e.check(e.nodes.SetRules(t.Context(), e.admin, inner, map[string]access.Level{"editor": access.Read}))
	e.check(e.nodes.SetRules(t.Context(), e.admin, outer, map[string]access.Level{"viewer": access.None}))
	// innen hat keine Regel für viewer und muss sie jetzt von außen erben.
	_, err := e.nodes.Entry(t.Context(), e.as("viewer"), page)
	e.expect(err, problem.ErrNotFound)
}

func TestMoveChangesInheritedRights(t *testing.T) {
	e := setup(t)
	secret := e.folder("", "geheim")
	e.check(e.nodes.SetRules(t.Context(), e.admin, secret, map[string]access.Level{"viewer": access.None}))
	f := e.folder("", "f")
	page := e.entry(f, "seite")
	shared := e.folder(f, "geteilt")
	sharedPage := e.entry(shared, "geteilte seite")
	e.check(e.nodes.SetRules(t.Context(), e.admin, shared, map[string]access.Level{"viewer": access.Read}))

	e.check(e.nodes.Move(t.Context(), e.admin, f, secret, ""))
	_, err := e.nodes.Entry(t.Context(), e.as("viewer"), page)
	e.expect(err, problem.ErrNotFound)
	_, err = e.nodes.Entry(t.Context(), e.as("viewer"), sharedPage)
	e.check(err)

	e.check(e.nodes.Move(t.Context(), e.admin, f, "", ""))
	_, err = e.nodes.Entry(t.Context(), e.as("viewer"), page)
	e.check(err)
}

func TestRulesWithTrashedChildren(t *testing.T) {
	e := setup(t)
	f := e.folder("", "f")
	gone := e.entry(f, "weg")
	e.check(e.nodes.SetRules(t.Context(), e.admin, f, map[string]access.Level{"viewer": access.None}))
	e.check(e.nodes.Delete(t.Context(), e.admin, gone))
	e.check(e.nodes.SetRules(t.Context(), e.admin, f, nil))
}

func TestViewerCannotWrite(t *testing.T) {
	e := setup(t)
	f := e.folder("", "f")
	id := e.entry(f, "host")
	v := e.as("viewer")
	_, err := e.nodes.CreateFolder(t.Context(), v, f, "x")
	e.expect(err, problem.ErrForbidden)
	_, err = e.nodes.CreateEntry(t.Context(), v, "", "note", node.Content{Title: "x"})
	e.expect(err, problem.ErrForbidden)
	_, err = e.nodes.UpdateEntry(t.Context(), v, id, 1, node.Content{Title: "x"})
	e.expect(err, problem.ErrForbidden)
	_, err = e.nodes.Rename(t.Context(), v, f, "x")
	e.expect(err, problem.ErrForbidden)
	e.expect(e.nodes.Move(t.Context(), v, id, "", ""), problem.ErrForbidden)
	e.expect(e.nodes.Delete(t.Context(), v, id), problem.ErrForbidden)
	e.expect(e.nodes.SetRules(t.Context(), e.as("editor"), f, nil), problem.ErrForbidden)
}

func TestDeleteRespectsProtectedChildren(t *testing.T) {
	e := setup(t)
	f := e.folder("", "f")
	locked := e.entry(f, "geschützt")
	e.check(e.nodes.SetRules(t.Context(), e.admin, locked, map[string]access.Level{"editor": access.Read}))
	e.expect(e.nodes.Delete(t.Context(), e.as("editor"), f), problem.ErrForbidden)
	e.check(e.nodes.Delete(t.Context(), e.admin, f))
	_, err := e.nodes.Entry(t.Context(), e.admin, locked)
	e.expect(err, problem.ErrNotFound)
}

func TestEntryRoundtrip(t *testing.T) {
	e := setup(t)
	want := node.Content{Title: "pve-01", Status: "active", Body: "# Hallo",
		Fields:     map[string]string{"os": "Proxmox VE", "ram": "128 GB"},
		Interfaces: []network.Interface{{Name: "eth0", MAC: "AA-BB-CC-00-11-22", Addresses: []string{"10.0.10.11", "fd00::1", "10.0.10.11"}}},
		Ports:      []network.Port{{HostPort: 8006, TargetPort: 8006, Proto: "tcp"}}}
	created, err := e.nodes.CreateEntry(t.Context(), e.admin, "", "host", want)
	e.check(err)
	got, err := e.nodes.Entry(t.Context(), e.admin, created.ID)
	e.check(err)
	if got.Revision != 1 || got.Slug != "pve-01" || got.Fields["ram"] != "128000000000" || got.Body != want.Body || got.UpdatedBy != "admin" {
		t.Fatalf("%+v", got)
	}
	nic := got.Interfaces[0]
	if nic.MAC != "aa:bb:cc:00:11:22" || !slices.Equal(nic.Addresses, []string{"10.0.10.11", "fd00::1"}) {
		t.Fatalf("%+v", nic)
	}
	if !slices.Equal(got.Ports, want.Ports) {
		t.Fatalf("%+v", got.Ports)
	}
}

func TestIconAndDeviceType(t *testing.T) {
	e := setup(t)
	icon := func(s string) *string { return &s }
	created, err := e.nodes.CreateEntry(t.Context(), e.admin, "", "device", node.Content{Title: "fw", Icon: icon("cloud"),
		Fields: map[string]string{"device_type": "firewall"}})
	e.check(err)
	inTree := func(wantIcon, wantType string) {
		t.Helper()
		tree, err := e.nodes.Tree(t.Context(), e.admin)
		e.check(err)
		if len(tree) != 1 || tree[0].Icon != wantIcon || tree[0].DeviceType != wantType {
			t.Fatalf("erwartet %q/%q: %+v", wantIcon, wantType, tree)
		}
	}
	inTree("cloud", "firewall")

	// Ohne Angabe bleibt das Symbol, etwa wenn ein älteres Skript speichert.
	_, err = e.nodes.UpdateEntry(t.Context(), e.admin, created.ID, 1, node.Content{Title: "fw", Fields: map[string]string{"device_type": "router"}})
	e.check(err)
	inTree("cloud", "router")
	_, err = e.nodes.UpdateEntry(t.Context(), e.admin, created.ID, 2, node.Content{Title: "fw", Icon: icon("")})
	e.check(err)
	inTree("", "")
	_, err = e.nodes.Restore(t.Context(), e.admin, created.ID, 1, 3)
	e.check(err)
	inTree("cloud", "firewall")

	_, err = e.nodes.CreateEntry(t.Context(), e.admin, "", "vm", node.Content{Title: "x", Icon: icon("<svg>")})
	e.invalid(err, "icon", "invalid_option")
	_, err = e.nodes.CreateEntry(t.Context(), e.admin, "", "device", node.Content{Title: "x", Fields: map[string]string{"device_type": "toaster"}})
	e.invalid(err, "fields.device_type", "invalid_option")
	e.check(e.nodes.Delete(t.Context(), e.admin, created.ID))
	trash, err := e.nodes.Trash(t.Context(), e.admin)
	e.check(err)
	if len(trash) != 1 || trash[0].Icon != "cloud" || trash[0].DeviceType != "firewall" {
		t.Fatalf("%+v", trash)
	}
}

func TestUpdateDetectsConflict(t *testing.T) {
	e := setup(t)
	id := e.entry("", "host")
	first, err := e.nodes.UpdateEntry(t.Context(), e.admin, id, 1, node.Content{Title: "host", Body: "eins"})
	e.check(err)
	if first.Revision != 2 {
		t.Fatalf("revision %d", first.Revision)
	}
	_, err = e.nodes.UpdateEntry(t.Context(), e.admin, id, 1, node.Content{Title: "überschrieben", Body: "zwei"})
	e.expect(err, problem.ErrConflict)
	got, err := e.nodes.Entry(t.Context(), e.admin, id)
	e.check(err)
	if got.Body != "eins" || got.Title != "host" {
		t.Fatalf("der abgelehnte Stand wurde teilweise gespeichert: %+v", got)
	}
	_, err = e.nodes.Rename(t.Context(), e.admin, id, "neu")
	e.check(err)
	_, err = e.nodes.UpdateEntry(t.Context(), e.admin, id, 2, node.Content{Title: "host"})
	e.expect(err, problem.ErrConflict)
}

func TestContentValidation(t *testing.T) {
	e := setup(t)
	create := func(typeID string, c node.Content) error {
		_, err := e.nodes.CreateEntry(t.Context(), e.admin, "", typeID, c)
		return err
	}
	e.invalid(create("note", node.Content{Title: "  "}), "title", "required")
	e.invalid(create("gibtsnicht", node.Content{Title: "x"}), "typeId", "invalid_option")
	e.invalid(create("note", node.Content{Title: "x", Status: "kaputt"}), "status", "invalid_option")
	e.invalid(create("note", node.Content{Title: "x", Fields: map[string]string{"os": "y"}}), "fields.os", "unknown_field")
	e.invalid(create("note", node.Content{Title: "x", Ports: []network.Port{{TargetPort: 1, Proto: "tcp"}}}), "ports", "unknown_field")
	e.invalid(create("host", node.Content{Title: "x", Interfaces: []network.Interface{{MAC: "zz"}}}), "interfaces[0].mac", "invalid_mac")
	e.invalid(create("network", node.Content{Title: "x", Fields: map[string]string{"cidr": "10.0.0.0/99"}}), "fields.cidr", "invalid_cidr")
}

func TestNewNodesComeLast(t *testing.T) {
	e := setup(t)
	a, b := e.folder("", "a"), e.folder("", "b")
	e.folder("", "c")
	e.folder("", "d")
	e.check(e.nodes.Delete(t.Context(), e.admin, a))
	e.check(e.nodes.Delete(t.Context(), e.admin, b))
	e.folder("", "neu")
	if got := e.titles(e.admin, ""); got != "c d neu" {
		t.Fatalf("Reihenfolge %q", got)
	}
}

func TestMoveRespectsProtectedChildren(t *testing.T) {
	e := setup(t)
	src, dst := e.folder("", "quelle"), e.folder("", "ziel")
	secret := e.entry(src, "geheim")
	e.check(e.nodes.SetRules(t.Context(), e.admin, secret, map[string]access.Level{"editor": access.None}))
	e.expect(e.nodes.Move(t.Context(), e.as("editor"), src, dst, ""), problem.ErrForbidden)
	// Umsortieren im selben Ordner ändert keine Rechte und bleibt erlaubt.
	e.check(e.nodes.Move(t.Context(), e.as("editor"), src, "", ""))
}
