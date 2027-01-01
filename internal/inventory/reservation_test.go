package inventory_test

import (
	"fmt"
	"strings"
	"testing"

	"racklore/internal/cable"
	"racklore/internal/inventory"
	"racklore/internal/network"
	"racklore/internal/node"
	"racklore/internal/problem"
)

func nics(ips ...string) []network.Interface {
	return []network.Interface{{Name: "eth0", Addresses: ips}}
}

func TestReservations(t *testing.T) {
	e := setup(t)
	lan := e.entry("", "network", node.Content{Title: "LAN", Fields: map[string]string{"cidr": "10.0.0.0/24", "dhcp_range": "10.0.0.100-199"}})
	open := e.entry("", "network", node.Content{Title: "Ohne Subnetz"})
	host := e.entry("", "host", node.Content{Title: "a", Interfaces: nics("10.0.0.5", "10.0.0.150")})
	reserve := func(user, net, ip, purpose string) error {
		return e.inv.Reserve(t.Context(), e.as(user), net, ip, purpose)
	}
	e.code(reserve("editor", lan, "10.0.1.5", "x"), "outside_network")
	e.code(reserve("editor", open, "10.0.1.5", "x"), "outside_network")
	e.code(reserve("editor", lan, "quatsch", "x"), "invalid_ip")
	e.code(reserve("editor", lan, "10.0.0.9", "  "), "required")
	if err := reserve("viewer", lan, "10.0.0.9", "x"); err != problem.ErrForbidden {
		t.Error(err)
	}
	if err := reserve("editor", host, "10.0.0.9", "x"); err != problem.ErrNotFound {
		t.Error("kein Netz:", err)
	}
	e.check(reserve("editor", lan, "10.0.0.30", "Drucker"))
	e.check(reserve("editor", lan, "10.0.0.30", " neuer   Drucker "))
	e.check(reserve("editor", lan, "10.0.0.5", "NAS"))

	nets, err := e.inv.Networks(t.Context(), e.as("viewer"))
	e.check(err)
	for _, n := range nets.Networks {
		if n.CanEdit {
			t.Error("Leser dürfen nichts reservieren")
		}
		if n.Entry.ID == lan && fmt.Sprintf("%d %s %s", len(n.Reservations), n.Reservations[0].IP, n.Reservations[1].Purpose) != "2 10.0.0.5 neuer Drucker" {
			t.Errorf("%+v", n.Reservations)
		}
	}
	issues := func() string {
		c, err := e.inv.Conflicts(t.Context(), e.admin, "", false)
		e.check(err)
		text := func(list []inventory.AddressIssue) string {
			out := []string{}
			for _, i := range list {
				out = append(out, i.IP+i.Purpose)
			}
			return strings.Join(out, ",")
		}
		return text(c.Reserved) + " / " + text(c.DHCP)
	}
	if got := issues(); got != "10.0.0.5NAS / 10.0.0.150" {
		t.Error(got)
	}
	c, err := e.inv.Conflicts(t.Context(), e.admin, open, false)
	e.check(err)
	if len(c.Reserved)+len(c.DHCP) != 0 {
		t.Error("fremder Eintrag:", c)
	}
	e.check(e.inv.Release(t.Context(), e.as("editor"), lan, "10.0.0.5"))
	if err := e.inv.Release(t.Context(), e.as("editor"), lan, "10.0.0.5"); err != problem.ErrNotFound {
		t.Error(err)
	}
	e.hide(lan)
	if err := reserve("editor", lan, "10.0.0.9", "x"); err != problem.ErrNotFound {
		t.Error("verborgenes Netz:", err)
	}
}

func TestSocketConflicts(t *testing.T) {
	e := setup(t)
	cables := cable.NewService(e.db)
	id := map[string]string{}
	for _, name := range []string{"sw", "a", "b", "c"} {
		id[name] = e.entry("", "device", node.Content{Title: name})
	}
	plug := func(port, to, toPort string) {
		_, err := cables.Create(t.Context(), e.admin, cable.Spec{A: cable.End{EntryID: id["sw"], Port: port}, B: cable.End{EntryID: id[to], Port: toPort}})
		e.check(err)
	}
	plug("Port 1", "a", "eth0")
	plug("port 1", "b", "eth0")
	plug("Port 2", "c", "")
	plug("", "c", "") // ohne Angabe ist nichts doppelt
	got := func(user string) string {
		c, err := e.inv.Conflicts(t.Context(), e.as(user), "", false)
		e.check(err)
		out := ""
		for _, s := range c.Sockets {
			out += s.Entry.Title + " " + s.Port
			for _, p := range s.Peers {
				out += " " + p.Title
			}
		}
		return out
	}
	if s := got("viewer"); s != "sw Port 1 a b" {
		t.Error(s)
	}
	e.hide(id["b"])
	if s := got("viewer"); s != "" {
		t.Error("verrät ein verborgenes Gerät:", s)
	}
}
