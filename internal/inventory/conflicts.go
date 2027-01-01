package inventory

import (
	"cmp"
	"context"
	"net/netip"
	"slices"

	"racklore/internal/access"
	"racklore/internal/network"
)

type IPConflict struct {
	Mark
	IP      string     `json:"ip"`
	Network *EntryRef  `json:"network,omitempty" doc:"fehlt außerhalb aller Netze"`
	Entries []EntryRef `json:"entries" nullable:"false"`
}

type PortClaim struct {
	Entry  EntryRef `json:"entry"`
	BindIP string   `json:"bindIp" doc:"leer = alle Adressen"`
}

type PortConflict struct {
	Mark
	Port    int         `json:"port"`
	Proto   string      `json:"proto" enum:"tcp,udp"`
	Carrier EntryRef    `json:"carrier" doc:"wo der Port belegt ist"`
	Claims  []PortClaim `json:"claims" nullable:"false"`
}

// AddressIssue ist eine Adresse, die eigentlich für etwas anderes vorgesehen ist.
type AddressIssue struct {
	Mark
	IP      string   `json:"ip"`
	Network EntryRef `json:"network"`
	Entry   EntryRef `json:"entry"`
	Purpose string   `json:"purpose" doc:"wofür die Adresse reserviert ist"`
}

// SocketConflict ist ein Anschluss, in dem mehr als ein Kabel steckt.
type SocketConflict struct {
	Mark
	Entry EntryRef   `json:"entry"`
	Port  string     `json:"port"`
	Peers []EntryRef `json:"peers" nullable:"false" doc:"die Geräte an den anderen Enden"`
}

type Conflicts struct {
	IPs      []IPConflict     `json:"ips" nullable:"false"`
	Ports    []PortConflict   `json:"ports" nullable:"false"`
	Reserved []AddressIssue   `json:"reserved" nullable:"false" doc:"reservierte Adressen, die jemand benutzt"`
	DHCP     []AddressIssue   `json:"dhcp" nullable:"false" doc:"von Hand eingetragene Adressen im DHCP-Bereich"`
	Sockets  []SocketConflict `json:"sockets" nullable:"false" doc:"Anschlüsse mit mehreren Kabeln"`
	Hidden   int              `json:"hidden" doc:"so viele fehlen, weil jemand sie als gewollt markiert hat"`
}

// RawSocket ist ein benanntes Kabelende.
type RawSocket struct {
	Entry, Peer EntryRef
	Port        string
}

type RawPort struct {
	Entry EntryRef
	network.Port
}

// ConflictTx liefert ungefiltert; die Rechte prüft der Dienst.
type ConflictTx interface {
	Ports() ([]RawPort, error)
	// Carriers liefert Paare aus Eintrag und dem, worauf er läuft.
	Carriers() ([][2]EntryRef, error)
	Sockets() ([]RawSocket, error)
	DismissalTx
}

const retired = "retired"

// Conflicts findet doppelte Adressen und Ports. Mit entryID nur, was diesen Eintrag betrifft, mit dismissed nur, was
// jemand als gewollt markiert hat, sonst nur das Übrige.
// Konflikte mit verborgenen Einträgen fehlen, denn der Hinweis würde sie verraten.
func (s *Service) Conflicts(ctx context.Context, v access.Viewer, entryID string, dismissed bool) (Conflicts, error) {
	all, gone, err := s.allConflicts(ctx, v, entryID)
	if err != nil {
		return all, err
	}
	return all.pick(gone, dismissed), nil
}

func (s *Service) allConflicts(ctx context.Context, v access.Viewer, entryID string) (out Conflicts, gone dismissals, err error) {
	nets, err := s.Networks(ctx, v)
	if err != nil {
		return out, nil, err
	}
	var ports []RawPort
	var carriers [][2]EntryRef
	var sockets []RawSocket
	var marks []Dismissal
	if err := s.store.ViewInventory(ctx, func(tx Tx) (err error) {
		if ports, err = tx.Ports(); err != nil {
			return err
		}
		if carriers, err = tx.Carriers(); err != nil {
			return err
		}
		if marks, err = tx.Dismissals(); err != nil {
			return err
		}
		sockets, err = tx.Sockets()
		return err
	}); err != nil {
		return out, nil, err
	}
	hidden := func(e EntryRef) bool { return !v.Can(e.ScopeID, access.Read) }
	ports = slices.DeleteFunc(ports, func(p RawPort) bool { return hidden(p.Entry) || p.Entry.Status == retired })
	carriers = slices.DeleteFunc(carriers, func(c [2]EntryRef) bool { return hidden(c[0]) || hidden(c[1]) })
	sockets = slices.DeleteFunc(sockets, func(s RawSocket) bool {
		return hidden(s.Entry) || hidden(s.Peer) || s.Entry.Status == retired || s.Peer.Status == retired
	})

	out = Conflicts{IPs: ipConflicts(nets), Ports: portConflicts(ports, carriers), Sockets: socketConflicts(sockets)}
	out.Reserved, out.DHCP = addressIssues(nets)
	if entryID != "" {
		is := func(e EntryRef) bool { return e.ID == entryID }
		out.IPs = slices.DeleteFunc(out.IPs, func(c IPConflict) bool { return !slices.ContainsFunc(c.Entries, is) })
		out.Ports = slices.DeleteFunc(out.Ports, func(c PortConflict) bool {
			return !slices.ContainsFunc(c.Claims, func(p PortClaim) bool { return is(p.Entry) })
		})
		other := func(i AddressIssue) bool { return !is(i.Entry) && !is(i.Network) }
		out.Reserved, out.DHCP = slices.DeleteFunc(out.Reserved, other), slices.DeleteFunc(out.DHCP, other)
		out.Sockets = slices.DeleteFunc(out.Sockets, func(c SocketConflict) bool { return !is(c.Entry) && !slices.ContainsFunc(c.Peers, is) })
	}
	out.sign(v)
	return out, newDismissals(marks), nil
}

func ipConflicts(nets Networks) []IPConflict {
	out := []IPConflict{}
	collect := func(in *EntryRef, list []Address) {
		for i := 0; i < len(list); {
			j := i + 1
			for j < len(list) && list[j].addr == list[i].addr {
				j++
			}
			c := IPConflict{IP: list[i].IP, Network: in, Entries: []EntryRef{}}
			for _, a := range list[i:j] {
				if a.Duplicate && !slices.Contains(c.Entries, a.Entry) {
					c.Entries = append(c.Entries, a.Entry)
				}
			}
			if len(c.Entries) > 1 {
				out = append(out, c)
			}
			i = j
		}
	}
	for i := range nets.Networks {
		collect(&nets.Networks[i].Entry, nets.Networks[i].Addresses)
	}
	collect(nil, nets.Other)
	return out
}

// ownStack sind Typen mit eigenem Netzwerk. Ihre Ports belegen nichts auf dem, worauf sie laufen.
var ownStack = map[string]bool{"host": true, "vm": true, "lxc": true, "device": true}

func portConflicts(ports []RawPort, carriers [][2]EntryRef) []PortConflict {
	refs, runsOn := map[string]EntryRef{}, map[string][]string{}
	for _, c := range carriers {
		refs[c[0].ID], refs[c[1].ID] = c[0], c[1]
		runsOn[c[0].ID] = append(runsOn[c[0].ID], c[1].ID)
	}
	for _, p := range ports {
		refs[p.Entry.ID] = p.Entry
	}
	// places nennt, auf welchen Maschinen ein Eintrag Ports belegt und ob der Weg durch einen Container führt.
	type place struct {
		id        string
		contained bool
	}
	places := func(id string) (out []place) {
		seen := map[place]bool{}
		var walk func(place)
		walk = func(p place) {
			if seen[p] {
				return // auch Kreise enden hier
			}
			seen[p] = true
			e := refs[p.id]
			if ownStack[e.TypeID] || len(runsOn[p.id]) == 0 {
				out = append(out, p)
				return
			}
			for _, next := range runsOn[p.id] {
				walk(place{next, p.contained || e.TypeID == "container"})
			}
		}
		walk(place{id: id})
		return out
	}
	// above enthält alles, worauf ein Eintrag mittelbar läuft. Ein Dienst und sein Container nennen oft denselben Port.
	above := func(id string) map[string]bool {
		out := map[string]bool{}
		var walk func(string)
		walk = func(id string) {
			for _, next := range runsOn[id] {
				if !out[next] {
					out[next] = true
					walk(next)
				}
			}
		}
		walk(id)
		return out
	}

	type key struct {
		carrier string
		port    int
		proto   string
	}
	claims := map[key][]PortClaim{}
	for _, p := range ports {
		for _, at := range places(p.Entry.ID) {
			port := p.HostPort
			if port == 0 && !at.contained {
				port = p.TargetPort // ohne Container dazwischen lauscht der Dienst selbst auf diesem Port
			}
			claim := PortClaim{Entry: p.Entry, BindIP: p.BindIP}
			if k := (key{at.id, port, p.Proto}); port != 0 && !slices.Contains(claims[k], claim) {
				claims[k] = append(claims[k], claim)
			}
		}
	}

	out := []PortConflict{}
	for k, list := range claims {
		if len(list) < 2 {
			continue
		}
		c := PortConflict{Port: k.port, Proto: k.proto, Carrier: refs[k.carrier], Claims: []PortClaim{}}
		for i, a := range list {
			parents := above(a.Entry.ID)
			if slices.ContainsFunc(list, func(b PortClaim) bool {
				return b.Entry.ID != a.Entry.ID && bindOverlap(a.BindIP, b.BindIP) && !parents[b.Entry.ID] && !above(b.Entry.ID)[a.Entry.ID]
			}) {
				c.Claims = append(c.Claims, list[i])
			}
		}
		if len(c.Claims) > 0 {
			slices.SortFunc(c.Claims, func(a, b PortClaim) int {
				return cmp.Or(cmp.Compare(a.Entry.Title, b.Entry.Title), cmp.Compare(a.Entry.ID, b.Entry.ID), cmp.Compare(a.BindIP, b.BindIP))
			})
			out = append(out, c)
		}
	}
	slices.SortFunc(out, func(a, b PortConflict) int {
		return cmp.Or(cmp.Compare(a.Carrier.Title, b.Carrier.Title), cmp.Compare(a.Carrier.ID, b.Carrier.ID), cmp.Compare(a.Port, b.Port), cmp.Compare(a.Proto, b.Proto))
	})
	return out
}

// bindOverlap: 0.0.0.0 steht für alle IPv4-Adressen, :: üblicherweise für alle beider Familien.
func bindOverlap(a, b string) bool {
	if a == b || a == "" || b == "" || a == "::" || b == "::" {
		return true
	}
	x, errA := netip.ParseAddr(a)
	y, errB := netip.ParseAddr(b)
	if errA != nil || errB != nil {
		return false
	}
	return x.Is4() && y.Is4() && (x.IsUnspecified() || y.IsUnspecified())
}
