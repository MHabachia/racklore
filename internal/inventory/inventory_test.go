package inventory_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"racklore/internal/access"
	"racklore/internal/auth"
	"racklore/internal/inventory"
	"racklore/internal/network"
	"racklore/internal/node"
	"racklore/internal/problem"
	"racklore/internal/relation"
	"racklore/internal/store"
	"racklore/internal/testdb"
	"racklore/internal/view"
)

type env struct {
	*testing.T
	db    *store.DB
	nodes *node.Service
	inv   *inventory.Service
	admin access.Viewer
}

func setup(t *testing.T) env {
	db, _ := testdb.New(t)
	e := env{t, db, node.NewService(db), inventory.NewService(db), access.Viewer{}}
	for _, role := range []string{"admin", "editor", "viewer"} {
		e.check(db.InsertUser(t.Context(), auth.User{ID: role, Username: role, DisplayName: role, Hash: "x"}, []string{role}, false, time.Now()))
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

func (e env) as(user string) access.Viewer {
	e.Helper()
	v, err := access.NewService(e.db).Viewer(e.Context(), user)
	e.check(err)
	return v
}

func (e env) entry(parent, typeID string, c node.Content) string {
	e.Helper()
	x, err := e.nodes.CreateEntry(e.Context(), e.admin, parent, typeID, c)
	e.check(err)
	return x.ID
}

func (e env) hide(id string) {
	e.Helper()
	e.check(e.nodes.SetRules(e.Context(), e.admin, id, map[string]access.Level{"editor": access.None, "viewer": access.None}))
}

func (e env) code(err error, code string) {
	e.Helper()
	var v problem.Validation
	if !errors.As(err, &v) || !slices.ContainsFunc(v, func(f problem.FieldError) bool { return f.Code == code }) {
		e.Fatalf("erhalten %v, erwartet %s", err, code)
	}
}

func nic(ips ...string) []network.Interface {
	return []network.Interface{{Name: "eth0", Addresses: ips}}
}

func TestItems(t *testing.T) {
	e := setup(t)
	folder, err := e.nodes.CreateFolder(t.Context(), e.admin, "", "Compute")
	e.check(err)
	e.entry(folder.ID, "host", node.Content{Title: "beta", Status: "active", Tags: []string{"prod"}, Fields: map[string]string{"ram": "8 GB", "os": "Debian 13"}, Interfaces: nic("10.0.0.10")})
	e.entry("", "host", node.Content{Title: "Alpha", Status: "offline", Fields: map[string]string{"ram": "128 GB", "os": "100%_frei"}, Interfaces: nic("10.0.0.9")})
	e.entry("", "note", node.Content{Title: "gamma", Body: "Debian Notizen"})
	secret := e.entry("", "host", node.Content{Title: "secret", Fields: map[string]string{"os": "Debian"}, Interfaces: nic("10.0.0.1")})
	e.hide(secret)
	viewer := e.as("viewer")

	for _, tt := range []struct {
		f    inventory.Filter
		o    inventory.Order
		want string
	}{
		{o: inventory.Order{}, want: "Alpha beta gamma"},
		{o: inventory.Order{By: "title", Desc: true}, want: "gamma beta Alpha"},
		{o: inventory.Order{By: "ram"}, want: "beta Alpha gamma"}, // als Zahl, ohne Wert hinten
		{o: inventory.Order{By: "ram", Desc: true}, want: "Alpha beta gamma"},
		{o: inventory.Order{By: "interfaces"}, want: "Alpha beta gamma"},
		{o: inventory.Order{By: "x' OR 1=1 --"}, want: "Alpha beta gamma"},
		{f: inventory.Filter{Text: "debian"}, want: "beta gamma"},
		{f: inventory.Filter{Type: "host"}, want: "Alpha beta"},
		{f: inventory.Filter{Status: "offline"}, want: "Alpha"},
		{f: inventory.Filter{Tag: "prod"}, want: "beta"},
		{f: inventory.Filter{Folder: folder.ID}, want: "beta"},
		{f: inventory.Filter{Field: "os", Value: "debian"}, want: "beta"},
		{f: inventory.Filter{Field: "os", Value: "%_"}, want: "Alpha"},
	} {
		items, total, err := e.inv.Items(t.Context(), viewer, tt.f, tt.o, inventory.Page{Limit: 50})
		e.check(err)
		names := []string{}
		for _, i := range items {
			names = append(names, i.Title)
		}
		if got := strings.Join(names, " "); got != tt.want || total != len(items) {
			t.Errorf("%+v %+v: %q (%d), erwartet %q", tt.f, tt.o, got, total, tt.want)
		}
	}
	items, total, err := e.inv.Items(t.Context(), viewer, inventory.Filter{}, inventory.Order{}, inventory.Page{Limit: 1, Offset: 1})
	e.check(err)
	if total != 3 || len(items) != 1 || items[0].Fields["ram"] != "8000000000" || items[0].Addresses[0] != "10.0.0.10" || items[0].Tags[0] != "prod" || items[0].CanEdit {
		t.Errorf("%d %+v", total, items)
	}
}

func TestChangesAndStatus(t *testing.T) {
	e := setup(t)
	id := e.entry("", "host", node.Content{Title: "pve", Body: "Text", Tags: []string{"x"}})
	hidden := e.entry("", "host", node.Content{Title: "secret"})
	e.hide(hidden)
	editor, viewer := e.as("editor"), e.as("viewer")
	x, err := e.nodes.SetStatus(t.Context(), editor, id, "maintenance")
	e.check(err)
	if x.Status != "maintenance" || x.Body != "Text" || len(x.Tags) != 1 || x.Revision != 2 {
		t.Errorf("%+v", x)
	}
	if x, err = e.nodes.SetStatus(t.Context(), editor, id, "maintenance"); err != nil || x.Revision != 2 {
		t.Error("gleicher Status erzeugt eine Fassung", x.Revision, err)
	}
	_, err = e.nodes.SetStatus(t.Context(), editor, id, "kaputt")
	e.code(err, "invalid_option")
	if _, err = e.nodes.SetStatus(t.Context(), viewer, id, "active"); !errors.Is(err, problem.ErrForbidden) {
		t.Error(err)
	}
	if _, err = e.nodes.SetStatus(t.Context(), editor, hidden, "active"); !errors.Is(err, problem.ErrNotFound) {
		t.Error(err)
	}
	list, more, err := e.inv.Changes(t.Context(), viewer, inventory.Filter{}, inventory.Page{Limit: 1})
	e.check(err)
	if !more || len(list) != 1 || list[0].Revision != 2 || list[0].UserName != "editor" || list[0].Entry.Title != "pve" {
		t.Errorf("%v %+v", more, list)
	}
	if list, _, err = e.inv.Changes(t.Context(), viewer, inventory.Filter{}, inventory.Page{Limit: 9}); err != nil || len(list) != 2 {
		t.Error(len(list), err)
	}
}

func TestNetworks(t *testing.T) {
	e := setup(t)
	net := func(title, cidr string) string {
		return e.entry("", "network", node.Content{Title: title, Fields: map[string]string{"cidr": cidr, "vlan_id": "10"}})
	}
	net("all", "10.0.0.0/8")
	net("lan", "10.0.10.0/24")
	net("docker-a", "172.17.0.0/16")
	dockerB := net("docker-b", "172.17.0.0/16")
	net("leer", "")
	e.entry("", "host", node.Content{Title: "a", Interfaces: nic("10.0.10.9", "10.0.10.10", "192.168.1.1")})
	e.entry("", "host", node.Content{Title: "b", Interfaces: nic("10.0.10.9", "10.9.0.1")})
	e.entry("", "host", node.Content{Title: "failover", Interfaces: append(nic("10.0.10.20"), nic("10.0.10.20")...)})
	c := e.entry("", "container", node.Content{Title: "c", Interfaces: nic("172.17.0.2")})
	e.entry("", "container", node.Content{Title: "d", Interfaces: nic("172.17.0.2")})
	_, err := relation.NewService(e.db).Create(t.Context(), e.admin, relation.Relation{SourceID: c, TargetID: dockerB, Type: relation.ConnectedTo})
	e.check(err)
	e.hide(e.entry("", "host", node.Content{Title: "secret", Interfaces: nic("10.0.10.10")}))

	r, err := e.inv.Networks(t.Context(), e.as("viewer"))
	e.check(err)
	got := []string{}
	show := func(name string, list []inventory.Address) {
		for _, a := range list {
			got = append(got, fmt.Sprintf("%s %s %s %v", name, a.IP, a.Entry.Title, a.Duplicate))
		}
	}
	for _, n := range r.Networks {
		show(n.Entry.Title, n.Addresses)
	}
	show("-", r.Other)
	want := []string{"all 10.9.0.1 b false", "lan 10.0.10.9 a true", "lan 10.0.10.9 b true", "lan 10.0.10.10 a false",
		"lan 10.0.10.20 failover false", "lan 10.0.10.20 failover false", "docker-a 172.17.0.2 d false", "docker-b 172.17.0.2 c false", "- 192.168.1.1 a false"}
	if !slices.Equal(got, want) || r.Hidden != 1 || len(r.Networks) != 5 {
		t.Errorf("verborgen %d\n%s\nerwartet\n%s", r.Hidden, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestRacks(t *testing.T) {
	e := setup(t)
	rack := e.entry("", "rack", node.Content{Title: "Rack A", Fields: map[string]string{"units": "12"}})
	big := e.entry("", "rack", node.Content{Title: "Rack B"})
	host := func(title string) string { return e.entry("", "host", node.Content{Title: title}) }
	a, b, secret := host("a"), host("b"), host("secret")
	e.hide(secret)
	editor, viewer := e.as("editor"), e.as("viewer")
	place := func(v access.Viewer, id, rack string, unit, height int, face string) error {
		return e.inv.Place(t.Context(), v, id, rack, inventory.Placement{Unit: unit, Height: height, Face: face})
	}
	e.check(place(editor, a, rack, 1, 2, "front"))
	e.code(place(editor, b, rack, 2, 1, "front"), "occupied")
	e.code(place(editor, b, rack, 2, 1, "both"), "occupied")
	e.check(place(editor, b, rack, 2, 1, "rear"))
	e.check(place(editor, b, rack, 3, 1, "both"))
	e.check(place(editor, a, rack, 1, 1, "front")) // eigener Platz zählt nicht als belegt
	e.code(place(editor, a, rack, 12, 2, "front"), "outside_rack")
	e.code(place(editor, a, rack, 0, 1, "front"), "outside_rack")
	e.check(place(editor, a, big, 42, 1, "front")) // ohne Angabe 42 HE
	e.code(place(editor, a, b, 1, 1, "front"), "invalid_ref")
	e.code(place(editor, rack, big, 1, 1, "front"), "rack_in_rack")
	if err := place(viewer, a, rack, 5, 1, "front"); !errors.Is(err, problem.ErrForbidden) {
		t.Error(err)
	}
	if err := place(editor, secret, rack, 5, 1, "front"); !errors.Is(err, problem.ErrNotFound) {
		t.Error(err)
	}
	e.check(place(e.admin, secret, rack, 7, 2, "both"))
	e.code(place(editor, a, rack, 8, 1, "rear"), "occupied")

	racks, err := e.inv.Racks(t.Context(), viewer)
	e.check(err)
	if len(racks) != 2 || racks[0].Units != 12 || racks[1].Units != 42 || len(racks[0].Slots) != 2 {
		t.Fatalf("%+v", racks)
	}
	if s := racks[0].Slots[0]; s.Entry != nil || s.Unit != 7 || s.CanEdit {
		t.Errorf("verborgener Eintrag verraten: %+v", s)
	}
	e.check(e.inv.Unplace(t.Context(), editor, b))
	if racks, _ = e.inv.Racks(t.Context(), viewer); len(racks[0].Slots) != 1 {
		t.Error("nicht entfernt")
	}
}

func TestSavedViews(t *testing.T) {
	e := setup(t)
	views := view.NewService(e.db)
	editor, viewer := e.as("editor"), e.as("viewer")
	w := view.View{Name: " Offline  Hosts ", Config: view.Config{Display: "table", Filter: inventory.Filter{Status: "offline"}}}
	mine, err := views.Save(t.Context(), editor, w)
	e.check(err)
	list, _, err := views.List(t.Context(), viewer)
	if err != nil || len(list) != 0 {
		t.Fatal("private Ansicht sichtbar", list, err)
	}
	e.code(views.Pin(t.Context(), viewer, []string{mine.ID}), "invalid_ref")

	mine.Shared = true
	_, err = views.Save(t.Context(), editor, mine)
	e.check(err)
	list, _, err = views.List(t.Context(), viewer)
	if err != nil || len(list) != 1 || list[0].Mine || list[0].Name != "Offline Hosts" || list[0].Config.Filter.Status != "offline" {
		t.Fatal(list, err)
	}
	e.check(views.Pin(t.Context(), viewer, []string{mine.ID}))
	if _, err := views.Save(t.Context(), viewer, mine); !errors.Is(err, problem.ErrForbidden) {
		t.Error(err)
	}
	if err := views.Delete(t.Context(), viewer, mine.ID); !errors.Is(err, problem.ErrForbidden) {
		t.Error(err)
	}
	w.Shared = true
	if _, err := views.Save(t.Context(), viewer, w); !errors.Is(err, problem.ErrForbidden) {
		t.Error("Leser darf teilen", err)
	}
	mine.Shared = false
	_, err = views.Save(t.Context(), editor, mine)
	e.check(err)
	if _, pinned, err := views.List(t.Context(), viewer); err != nil || len(pinned) != 0 {
		t.Error("wieder private Ansicht noch angeheftet", pinned, err)
	}
	e.check(views.Delete(t.Context(), editor, mine.ID))
	w.Config.Display = "unsinn"
	_, err = views.Save(t.Context(), editor, w)
	e.code(err, "invalid_option")
}
