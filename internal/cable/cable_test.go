package cable_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"racklore/internal/access"
	"racklore/internal/auth"
	"racklore/internal/cable"
	"racklore/internal/network"
	"racklore/internal/node"
	"racklore/internal/problem"
	"racklore/internal/relation"
	"racklore/internal/testdb"
)

type env struct {
	*testing.T
	nodes  *node.Service
	rel    *relation.Service
	cables *cable.Service
	admin  access.Viewer
	id     map[string]string
	name   map[string]string
	view   func(string) access.Viewer
}

func setup(t testing.TB) env {
	db, _ := testdb.New(t)
	e := env{nodes: node.NewService(db), rel: relation.NewService(db), cables: cable.NewService(db), id: map[string]string{}, name: map[string]string{"": ""}}
	e.T, _ = t.(*testing.T)
	e.view = func(user string) access.Viewer {
		v, err := access.NewService(db).Viewer(t.Context(), user)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, role := range []string{"admin", "editor", "viewer"} {
		if err := db.InsertUser(t.Context(), auth.User{ID: role, Username: role, DisplayName: role, Hash: "x"}, []string{role}, false, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	e.admin = e.view("admin")
	return e
}

func (e env) check(err error) {
	e.Helper()
	if err != nil {
		e.Fatal(err)
	}
}

func (e env) want(got, want string) {
	e.Helper()
	if got != want {
		e.Errorf("erhalten  %s\nerwartet %s", got, want)
	}
}

func (e env) expect(err, want error) {
	e.Helper()
	if !errors.Is(err, want) {
		e.Errorf("erhalten %v, erwartet %v", err, want)
	}
}

// add legt Einträge an, etwa "device/switch sw" oder "vm web 10.0.10.5".
func (e env) add(specs ...string) {
	e.Helper()
	for _, spec := range specs {
		part := strings.Fields(spec)
		typeID, kind, _ := strings.Cut(part[0], "/")
		c := node.Content{Title: part[1], Fields: map[string]string{}}
		if kind != "" {
			c.Fields["device_type"] = kind
		}
		if len(part) > 2 {
			c.Interfaces = []network.Interface{{Name: "eth0", Addresses: part[2:]}}
		}
		x, err := e.nodes.CreateEntry(e.Context(), e.admin, "", typeID, c)
		e.check(err)
		e.id[part[1]], e.name[x.ID] = x.ID, part[1]
	}
}

func (e env) vlan(name string, id int, cidr, gateway string) {
	e.Helper()
	fields := map[string]string{"cidr": cidr, "gateway": gateway}
	if id > 0 {
		fields["vlan_id"] = fmt.Sprint(id)
	}
	x, err := e.nodes.CreateEntry(e.Context(), e.admin, "", "network", node.Content{Title: name, Fields: fields})
	e.check(err)
	e.id[name], e.name[x.ID] = x.ID, name
}

func (e env) hide(name string) {
	e.Helper()
	e.check(e.nodes.SetRules(e.Context(), e.admin, e.id[name], map[string]access.Level{"editor": access.None, "viewer": access.None}))
}

func (e env) link(source string, t relation.Type, target string) {
	e.Helper()
	_, err := e.rel.Create(e.Context(), e.admin, relation.Relation{SourceID: e.id[source], TargetID: e.id[target], Type: t})
	e.check(err)
}

func (e env) spec(a, b string, vlans ...int) cable.Spec {
	return cable.Spec{A: cable.End{EntryID: e.id[a]}, B: cable.End{EntryID: e.id[b]}, Tagged: vlans}
}

func (e env) plug(a, b string, vlans ...int) string {
	e.Helper()
	c, err := e.cables.Create(e.Context(), e.admin, e.spec(a, b, vlans...))
	e.check(err)
	return c.ID
}

func (e env) path(v access.Viewer, name string) string {
	e.Helper()
	p, err := e.cables.Path(e.Context(), v, e.id[name])
	e.check(err)
	out := []string{}
	for _, h := range p.Hops {
		s := h.Device.Node.Title
		if h.VLAN > 0 {
			s += fmt.Sprintf("@%d", h.VLAN)
		}
		if h.Router != nil {
			s += "(" + h.Router.Node.Title + ")"
		}
		out = append(out, s)
	}
	text := strings.Join(out, " ") + p.Reason
	if p.Uncertain {
		text += " ?"
	}
	if p.Incomplete {
		text += " unvollständig"
	}
	return text
}

func (e env) steps(i cable.Impact, err error) string {
	e.Helper()
	e.check(err)
	out := []string{}
	for _, s := range i.Steps {
		out = append(out, fmt.Sprintf("%s:%s<%s", s.Node.Title, s.Effect, e.name[s.Via]))
	}
	return fmt.Sprintf("%s +%d", strings.Join(out, " "), i.Unplaced)
}

func (e env) impact(name string) string {
	e.Helper()
	return e.steps(e.cables.Impact(e.Context(), e.admin, e.id[name]))
}

func (e env) cut(id string) string {
	e.Helper()
	return e.steps(e.cables.CableImpact(e.Context(), e.admin, id))
}

func (e env) boot(v access.Viewer) string {
	e.Helper()
	order, err := e.cables.BootOrder(e.Context(), v)
	e.check(err)
	out := []string{}
	for _, s := range order.Steps {
		names := []string{}
		for _, i := range s.Items {
			names = append(names, i.Device.Node.Title)
		}
		text := string(s.Stage) + ":" + strings.Join(names, ",")
		if s.Circular {
			text += " Kreis"
		}
		out = append(out, text)
	}
	if order.Incomplete {
		out = append(out, "unvollständig")
	}
	return strings.Join(out, " | ")
}

// homelab: Der Switch führt das Netz vor der Firewall (99) und die dahinter.
func homelab(t *testing.T) env {
	e := setup(t)
	e.add("device/internet wan", "device/modem modem", "device/router gw 10.0.10.1 10.0.50.1", "device/switch sw", "host pve 10.0.10.11",
		"host/nas nas 10.0.10.13", "vm web 10.0.50.22", "container app", "vm db 10.0.10.30")
	e.vlan("Server", 10, "10.0.10.0/24", "10.0.10.1")
	e.vlan("DMZ", 50, "10.0.50.0/24", "10.0.50.1")
	e.plug("wan", "modem")
	e.plug("modem", "sw", 99)
	e.plug("sw", "gw", 99)
	e.plug("gw", "sw", 10, 50)
	e.plug("sw", "pve", 10, 50)
	e.plug("sw", "nas", 10)
	e.link("web", relation.RunsOn, "pve")
	e.link("app", relation.RunsOn, "web")
	e.link("db", relation.RunsOn, "pve")
	e.link("db", relation.DependsOn, "nas")
	return e
}

func TestCableRules(t *testing.T) {
	e := setup(t)
	e.add("device/switch sw", "host a", "host b", "host geheim")
	e.hide("geheim")
	viewer, editor := e.view("viewer"), e.view("editor")
	code := func(change func(*cable.Spec), want string) {
		t.Helper()
		s := e.spec("sw", "a")
		change(&s)
		_, err := e.cables.Create(t.Context(), e.admin, s)
		var v problem.Validation
		if !errors.As(err, &v) || v[0].Path+" "+v[0].Code != want {
			t.Errorf("erhalten %v, erwartet %s", err, want)
		}
	}
	code(func(s *cable.Spec) { s.B = s.A }, "b.entryId self_relation")
	code(func(s *cable.Spec) { s.Tagged = []int{0, 5} }, "tagged invalid_number")
	code(func(s *cable.Spec) { s.Tagged = []int{4095} }, "tagged invalid_number")
	code(func(s *cable.Spec) { s.Untagged = -1 }, "untagged invalid_number")
	code(func(s *cable.Spec) { s.Medium = "seil" }, "medium invalid_option")
	code(func(s *cable.Spec) { s.A.Port = strings.Repeat("x", 61) }, "a.port too_long")

	in := e.spec("sw", "a", 30, 10, 20, 10)
	in.Untagged, in.A.Port = 10, "  Port   3 "
	c, err := e.cables.Create(t.Context(), editor, in)
	e.check(err)
	if c.A.Port != "Port 3" || !slices.Equal(c.Tagged, []int{20, 30}) {
		t.Errorf("Bereinigt: %+v", c)
	}
	e.plug("sw", "a") // ein zweites Kabel zum selben Gerät ist erlaubt
	secret := e.plug("sw", "geheim")

	_, err = e.cables.Create(t.Context(), viewer, e.spec("sw", "b"))
	e.expect(err, problem.ErrForbidden)
	_, err = e.cables.Create(t.Context(), editor, e.spec("sw", "geheim"))
	e.expect(err, problem.ErrNotFound)
	_, err = e.cables.Update(t.Context(), editor, c.ID, e.spec("sw", "geheim"))
	e.expect(err, problem.ErrNotFound)
	_, err = e.cables.Update(t.Context(), editor, secret, e.spec("sw", "b"))
	e.expect(err, problem.ErrNotFound)
	e.expect(e.cables.Delete(t.Context(), editor, secret), problem.ErrNotFound)
	e.expect(e.cables.Delete(t.Context(), viewer, c.ID), problem.ErrForbidden)
	_, err = e.cables.CableImpact(t.Context(), editor, secret)
	e.expect(err, problem.ErrNotFound)

	count := func(v access.Viewer) int {
		t.Helper()
		list, err := e.cables.Of(t.Context(), v, e.id["sw"])
		e.check(err)
		return len(list)
	}
	if a, b := count(e.admin), count(viewer); a != 3 || b != 2 {
		t.Errorf("sichtbar: %d und %d", a, b)
	}
	_, err = e.cables.Of(t.Context(), viewer, e.id["geheim"])
	e.expect(err, problem.ErrNotFound)

	moved, err := e.cables.Update(t.Context(), editor, c.ID, e.spec("sw", "b"))
	e.check(err)
	if moved.B.EntryID != e.id["b"] {
		t.Error("nicht umgesteckt")
	}
	e.check(e.cables.Delete(t.Context(), editor, c.ID))
	e.expect(e.cables.Delete(t.Context(), editor, c.ID), problem.ErrNotFound)

	// Im Papierkorb verschwindet das Kabel und kommt mit dem Eintrag zurück.
	e.check(e.nodes.Delete(t.Context(), e.admin, e.id["a"]))
	if n := count(e.admin); n != 1 {
		t.Errorf("%d Kabel trotz Papierkorb", n)
	}
}

func TestPath(t *testing.T) {
	e := homelab(t)
	e.want(e.path(e.admin, "app"), "wan modem sw@99 gw sw@50 pve@50 web app")
	e.want(e.path(e.admin, "nas"), "wan modem sw@99 gw sw@10 nas@10")
	e.want(e.path(e.admin, "wan"), "wan")

	e.add("host lose", "device/switch klein", "host pc")
	e.want(e.path(e.admin, "lose"), "no_cable")
	e.plug("klein", "pc")
	e.want(e.path(e.admin, "pc"), "no_way")
	e.link("klein", relation.ConnectedTo, "sw") // Port und VLAN unbekannt
	e.want(e.path(e.admin, "pc"), "wan modem sw@99 gw sw@10 klein@10 pc@10 ?")

	// Wer den Router nicht sieht, erfährt weder Namen noch einen falschen Umweg.
	e.hide("gw")
	e.want(e.path(e.view("viewer"), "nas"), "no_way unvollständig")
	_, err := e.cables.Path(t.Context(), e.view("viewer"), e.id["gw"])
	e.expect(err, problem.ErrNotFound)
}

func TestPathWithoutInternet(t *testing.T) {
	e := setup(t)
	e.add("device/switch sw", "host a")
	e.plug("sw", "a")
	e.want(e.path(e.admin, "a"), "no_internet")
	i, err := e.cables.Impact(t.Context(), e.admin, e.id["sw"])
	e.check(err)
	if i.Cabled || len(i.Steps) != 0 {
		t.Errorf("Ohne Internet zählen nur Beziehungen: %+v", i)
	}
}

// Eine Firewall in einer VM hat keine Geräteart. Racklore erkennt sie an der Gateway-Adresse.
func TestRouterInVM(t *testing.T) {
	e := setup(t)
	e.add("device/internet wan", "device/switch sw", "host pve", "vm opnsense 10.0.10.1", "host nas 10.0.10.13")
	e.vlan("Server", 10, "10.0.10.0/24", "10.0.10.1")
	e.link("opnsense", relation.RunsOn, "pve")
	e.plug("wan", "sw", 99)
	e.plug("sw", "pve", 99, 10)
	e.plug("sw", "nas", 10)
	e.want(e.path(e.admin, "nas"), "wan sw@99 pve(opnsense) sw@10 nas@10")
	e.want(e.impact("opnsense"), "nas:disconnected<opnsense +0")
	e.want(e.impact("pve"), "opnsense:outage<pve nas:disconnected<pve +0")
	e.want(e.boot(e.admin), "network:sw | hosts:nas,pve | network:opnsense")
}

func TestImpact(t *testing.T) {
	e := homelab(t)
	e.want(e.impact("nas"), "db:outage<nas +0")
	e.want(e.impact("gw"), "nas:disconnected<gw pve:disconnected<gw app:disconnected<pve db:disconnected<pve web:disconnected<pve +0")
	e.add("host lose")
	if got := e.impact("sw"); !strings.HasSuffix(got, "+1") || !strings.Contains(got, "gw:disconnected<sw") || strings.Contains(got, "modem") {
		t.Error(got)
	}
}

func TestImpactKnowsSecondWay(t *testing.T) {
	e := setup(t)
	e.add("device/internet wan", "device/router gw", "device/switch s1", "device/switch s2", "host a", "host b")
	e.plug("wan", "gw")
	first := e.plug("gw", "s1", 10)
	e.plug("gw", "s2", 10)
	e.plug("s1", "s2", 10) // Ring
	e.plug("s1", "a", 10)
	e.plug("s2", "a", 10)
	single := e.plug("s1", "b", 10)
	e.want(e.impact("s1"), "b:disconnected<s1 +0")
	e.want(e.cut(first), " +0")
	e.want(e.cut(single), "b:disconnected< +0")

	// Der zweite Weg hat keine VLAN-Angabe: Ob er trägt, ist offen.
	e.add("device/switch s3", "host c")
	known := e.plug("s1", "s3", 10)
	e.plug("s2", "s3")
	e.plug("s3", "c", 10)
	e.want(e.cut(known), "c:unclear< s3:unclear< +0")
}

func TestBootOrder(t *testing.T) {
	e := homelab(t)
	e.want(e.boot(e.admin), "network:modem | network:sw | network:gw | storage:nas | hosts:pve | guests:db,web | containers:app")

	// Ein Host, der sein Abbild vom NAS lädt, während das NAS als VM auf ihm läuft.
	e.add("vm x", "vm y", "vm z", "device/phone handy")
	e.link("x", relation.DependsOn, "y")
	e.link("y", relation.DependsOn, "x")
	e.link("z", relation.DependsOn, "x")
	if got := e.boot(e.admin); !strings.Contains(got, "guests:x,y Kreis | guests:z") || strings.Contains(got, "handy") {
		t.Error(got)
	}
	e.hide("nas")
	if got := e.boot(e.view("viewer")); !strings.HasSuffix(got, "unvollständig") || strings.Contains(got, "nas") {
		t.Error(got)
	}
}

func TestTopologyHidesNeighbours(t *testing.T) {
	e := homelab(t)
	e.add("host lose", "device/switch lager")
	e.link("nas", relation.ConnectedTo, "sw") // das Kabel gibt es schon
	e.link("nas", relation.ConnectedTo, "Server")
	names := func(v access.Viewer) (string, cable.Topology) {
		t.Helper()
		top, err := e.cables.Topology(t.Context(), v)
		e.check(err)
		out := []string{}
		for _, s := range top.Stations {
			out = append(out, s.Node.Title)
		}
		return strings.Join(out, " "), top
	}
	got, top := names(e.admin)
	e.want(got, "app db gw lager modem nas pve sw wan web")
	if len(top.Links) != 6 || len(top.VLANs) != 2 {
		t.Errorf("%d Verbindungen, %d VLANs", len(top.Links), len(top.VLANs))
	}
	e.check(e.rel.SavePositions(t.Context(), e.view("viewer"), relation.TopologyScope, map[string]relation.Point{e.id["sw"]: {X: 1, Y: 2}, e.id["nas"]: {}}))
	e.hide("nas")
	got, top = names(e.view("viewer"))
	e.want(got, "app db gw lager modem pve sw wan web")
	if _, leaked := top.Positions[e.id["nas"]]; leaked || len(top.Links) != 5 || top.Positions[e.id["sw"]].Y != 2 {
		t.Errorf("%d Verbindungen, Anordnung %v", len(top.Links), top.Positions)
	}
	e.hide("DMZ")
	if _, top = names(e.view("viewer")); len(top.VLANs) != 1 {
		t.Errorf("verborgenes Netz sichtbar: %v", top.VLANs)
	}
}

// Zielwert: 1.000 Geräte und 1.500 Kabel in unter 300 ms.
func BenchmarkLargeNetwork(b *testing.B) {
	e := setup(b)
	must := func(err error) {
		if err != nil {
			b.Fatal(err)
		}
	}
	add := func(typeID, kind string) string {
		x, err := e.nodes.CreateEntry(b.Context(), e.admin, "", typeID, node.Content{Title: "g", Fields: map[string]string{"device_type": kind}})
		must(err)
		return x.ID
	}
	plug := func(x, y string) {
		_, err := e.cables.Create(b.Context(), e.admin, cable.Spec{A: cable.End{EntryID: x}, B: cable.End{EntryID: y}, Tagged: []int{10, 20, 30, 40}})
		must(err)
	}
	wan, gw := add("device", "internet"), add("device", "router")
	plug(wan, gw)
	var switches []string
	for i := range 50 {
		s := add("device", "switch")
		switches = append(switches, s)
		plug(s, gw)
		if i > 0 {
			plug(s, switches[i-1])
		}
	}
	last := ""
	for i := range 948 {
		last = add("host", "server")
		plug(last, switches[i%50])
		if i%2 == 0 {
			plug(last, switches[(i+1)%50])
		}
	}
	b.Run("plan", func(b *testing.B) {
		for b.Loop() {
			_, err := e.cables.Topology(b.Context(), e.admin)
			must(err)
		}
	})
	b.Run("weg", func(b *testing.B) {
		for b.Loop() {
			_, err := e.cables.Path(b.Context(), e.admin, last)
			must(err)
		}
	})
	b.Run("ausfall", func(b *testing.B) {
		for b.Loop() {
			_, err := e.cables.Impact(b.Context(), e.admin, gw)
			must(err)
		}
	})
	b.Run("start", func(b *testing.B) {
		for b.Loop() {
			_, err := e.cables.BootOrder(b.Context(), e.admin)
			must(err)
		}
	})
}
