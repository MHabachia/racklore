package inventory_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"racklore/internal/access"
	"racklore/internal/cable"
	"racklore/internal/inventory"
	"racklore/internal/network"
	"racklore/internal/node"
	"racklore/internal/problem"
	"racklore/internal/relation"
)

func (e env) runsOn(source, target string) {
	e.Helper()
	_, err := relation.NewService(e.db).Create(e.Context(), e.admin, relation.Relation{SourceID: source, TargetID: target, Type: relation.RunsOn})
	e.check(err)
}

func portText(c inventory.Conflicts) (out []string) {
	for _, p := range c.Ports {
		names := []string{}
		for _, x := range p.Claims {
			names = append(names, x.Entry.Title)
		}
		out = append(out, fmt.Sprintf("%s:%d/%s %s", p.Carrier.Title, p.Port, p.Proto, strings.Join(names, "+")))
	}
	return out
}

func TestPortConflicts(t *testing.T) {
	e := setup(t)
	with := func(typeID, title string, ports ...network.Port) string {
		return e.entry("", typeID, node.Content{Title: title, Ports: ports})
	}
	tcp := func(bind string, host, target int) network.Port {
		return network.Port{BindIP: bind, HostPort: host, TargetPort: target, Proto: "tcp"}
	}
	pve, lxc := with("host", "pve"), with("lxc", "lxc")
	e.runsOn(lxc, pve)
	a, b := with("container", "a", tcp("", 443, 8443), tcp("127.0.0.1", 9000, 9000)), with("container", "b", tcp("0.0.0.0", 443, 443), tcp("10.0.0.1", 9000, 9000))
	e.runsOn(a, pve)
	e.runsOn(b, pve)
	// Derselbe Port im LXC stört nicht, denn der hat eine eigene Adresse.
	inside := with("container", "inside", tcp("", 443, 443))
	e.runsOn(inside, lxc)
	// Ein nicht veröffentlichter Port bleibt im Container.
	hidden := with("container", "hidden", tcp("", 0, 443))
	e.runsOn(hidden, pve)
	// Der Dienst im Container nennt denselben Port noch einmal.
	service := with("service", "web", tcp("", 443, 8443))
	e.runsOn(service, a)
	// UDP und TCP kommen sich nicht in die Quere.
	udp := with("container", "udp", network.Port{HostPort: 443, TargetPort: 443, Proto: "udp"})
	e.runsOn(udp, pve)
	// Ohne Beziehung ist unbekannt, wo der Port belegt ist.
	with("container", "lose", tcp("", 443, 443))

	all, err := e.inv.Conflicts(e.Context(), e.admin, "", false)
	e.check(err)
	if got := portText(all); !slices.Equal(got, []string{"pve:443/tcp a+b+web"}) {
		t.Errorf("%v", got)
	}
	one, err := e.inv.Conflicts(e.Context(), e.admin, inside, false)
	e.check(err)
	if len(one.Ports) != 0 {
		t.Errorf("%v", portText(one))
	}
}

func TestIPConflictsSkipRetired(t *testing.T) {
	e := setup(t)
	at := func(title, status string) string {
		return e.entry("", "host", node.Content{Title: title, Status: status, Interfaces: []network.Interface{{Addresses: []string{"10.0.0.5"}}}})
	}
	at("alt", "retired")
	x := at("neu", "active")
	none, err := e.inv.Conflicts(e.Context(), e.admin, "", false)
	e.check(err)
	if len(none.IPs) != 0 {
		t.Fatalf("%+v", none.IPs)
	}
	at("zweiter", "active")
	c, err := e.inv.Conflicts(e.Context(), e.admin, x, false)
	e.check(err)
	if len(c.IPs) != 1 || c.IPs[0].IP != "10.0.0.5" || len(c.IPs[0].Entries) != 2 {
		t.Fatalf("%+v", c.IPs)
	}
}

// Ein Konflikt mit einem verborgenen Eintrag würde dessen Existenz verraten.
func TestConflictsHideForeignEntries(t *testing.T) {
	e := setup(t)
	folder, err := e.nodes.CreateFolder(e.Context(), e.admin, "", "geheim")
	e.check(err)
	nic := []network.Interface{{Addresses: []string{"10.0.0.5"}}}
	port := []network.Port{{HostPort: 22, TargetPort: 22, Proto: "tcp"}}
	pve := e.entry("", "host", node.Content{Title: "pve", Interfaces: nic})
	open, closed := e.entry("", "container", node.Content{Title: "offen", Ports: port}), e.entry(folder.ID, "container", node.Content{Title: "zu", Ports: port, Interfaces: nic})
	e.runsOn(open, pve)
	e.runsOn(closed, pve)
	e.hide(folder.ID)
	full, err := e.inv.Conflicts(e.Context(), e.admin, "", false)
	e.check(err)
	if len(full.IPs) != 1 || len(full.Ports) != 1 {
		t.Fatalf("%+v", full)
	}
	c, err := e.inv.Conflicts(e.Context(), e.as("viewer"), "", false)
	e.check(err)
	if len(c.IPs) != 0 || len(c.Ports) != 0 {
		t.Fatalf("verrät Verborgenes: %+v", c)
	}
}

// Ein gewollter Konflikt verschwindet, bis sich ein weiterer Eintrag beteiligt.
func TestDismissConflict(t *testing.T) {
	e := setup(t)
	with := func(parent, title string) string {
		return e.entry(parent, "host", node.Content{Title: title, Interfaces: nics("10.0.0.5")})
	}
	first := with("", "a")
	with("", "b")
	list := func(v access.Viewer, entry string, dismissed bool) inventory.Conflicts {
		t.Helper()
		c, err := e.inv.Conflicts(t.Context(), v, entry, dismissed)
		e.check(err)
		return c
	}
	open := list(e.admin, first, false)
	if len(open.IPs) != 1 || open.Hidden != 0 || !open.IPs[0].CanDismiss {
		t.Fatalf("%+v", open)
	}
	key := open.IPs[0].Key

	reader := e.as("viewer")
	if seen := list(reader, "", false); len(seen.IPs) != 1 || seen.IPs[0].CanDismiss {
		t.Fatalf("%+v", seen)
	}
	if err := e.inv.Dismiss(t.Context(), reader, key, true); !errors.Is(err, problem.ErrForbidden) {
		t.Fatalf("nur lesen: %v", err)
	}
	if err := e.inv.Dismiss(t.Context(), e.admin, strings.Repeat("0", 32), true); !errors.Is(err, problem.ErrNotFound) {
		t.Fatalf("unbekannt: %v", err)
	}

	for range 2 { // ein zweiter Klick schadet nicht
		e.check(e.inv.Dismiss(t.Context(), e.admin, key, true))
	}
	if c := list(e.admin, "", false); len(c.IPs) != 0 || c.Hidden != 1 {
		t.Fatalf("noch zu sehen: %+v", c)
	}
	if c := list(e.admin, first, true); len(c.IPs) != 1 || c.IPs[0].Key != key {
		t.Fatalf("nicht in der liste der gewollten: %+v", c)
	}

	with("", "c")
	if c := list(e.admin, "", false); len(c.IPs) != 1 || len(c.IPs[0].Entries) != 3 || c.Hidden != 0 {
		t.Fatalf("ein neuer beteiligter muss auffallen: %+v", c)
	}
	e.check(e.inv.Dismiss(t.Context(), e.admin, key, true))
	e.check(e.inv.Dismiss(t.Context(), e.admin, key, false))
	if c := list(e.admin, "", false); len(c.IPs) != 1 || c.Hidden != 0 {
		t.Fatalf("nicht wieder da: %+v", c)
	}
}

// Jede Art von Konflikt hat eine eigene Kennung und lässt sich einzeln hinnehmen.
func TestDismissEveryKind(t *testing.T) {
	e := setup(t)
	lan := e.entry("", "network", node.Content{Title: "lan", Fields: map[string]string{"cidr": "10.0.0.0/24", "dhcp_range": "10.0.0.100-199"}})
	e.check(e.inv.Reserve(t.Context(), e.admin, lan, "10.0.0.7", "Drucker"))
	host := func(title, ip string) string {
		return e.entry("", "host", node.Content{Title: title, Interfaces: nics(ip)})
	}
	pve, other, dhcp := host("pve", "10.0.0.7"), host("doppelt", "10.0.0.7"), host("dhcp", "10.0.0.120")
	for _, title := range []string{"x", "y"} {
		e.runsOn(e.entry("", "container", node.Content{Title: title, Ports: []network.Port{{HostPort: 80, TargetPort: 80, Proto: "tcp"}}}), pve)
	}
	for _, to := range []string{other, dhcp} {
		_, err := cable.NewService(e.db).Create(t.Context(), e.admin, cable.Spec{A: cable.End{EntryID: pve, Port: "eth0"}, B: cable.End{EntryID: to, Port: "eth0"}})
		e.check(err)
	}
	keys := func(dismissed bool) (out []string, hidden int) {
		c, err := e.inv.Conflicts(t.Context(), e.admin, "", dismissed)
		e.check(err)
		for _, x := range c.IPs {
			out = append(out, x.Key)
		}
		for _, x := range c.Ports {
			out = append(out, x.Key)
		}
		for _, x := range append(c.Reserved, c.DHCP...) {
			out = append(out, x.Key)
		}
		for _, x := range c.Sockets {
			out = append(out, x.Key)
		}
		return out, c.Hidden
	}
	all, _ := keys(false) // doppelte Adresse, Port, zweimal reserviert, DHCP-Bereich, Kabel
	if slices.Sort(all); len(all) != 6 || len(slices.Compact(slices.Clone(all))) != 6 {
		t.Fatalf("%v", all)
	}
	for i, key := range all {
		e.check(e.inv.Dismiss(t.Context(), e.admin, key, true))
		if left, hidden := keys(false); len(left) != 5-i || hidden != i+1 || slices.Contains(left, key) {
			t.Fatalf("nach %d: %v, %d verborgen", i+1, left, hidden)
		}
	}
	if gone, _ := keys(true); len(gone) != 6 {
		t.Fatalf("%v", gone)
	}
}
