// Package inventory zeigt den Bestand in Ansichten: Listen, Änderungen, Netze und Racks.
package inventory

import (
	"cmp"
	"context"
	"math"
	"net/netip"
	"slices"
	"time"

	"racklore/internal/access"
	"racklore/internal/problem"
	"racklore/internal/search"
)

// Filter schränkt Einträge ein. Leere Felder filtern nicht.
type Filter struct {
	Text   string `json:"text" maxLength:"200"`
	Type   string `json:"type" maxLength:"64"`
	Status string `json:"status" maxLength:"32"`
	Tag    string `json:"tag" maxLength:"64"`
	Folder string `json:"folder" maxLength:"64" doc:"nur Inhalte unterhalb dieses Ordners"`
	Field  string `json:"field" maxLength:"64" doc:"Feldschlüssel"`
	Value  string `json:"value" maxLength:"200" doc:"Text, den das Feld enthalten muss"`
}

// Sortierschlüssel. Alles andere gilt als Feldschlüssel.
const (
	SortTitle   = "title"
	SortType    = "type"
	SortStatus  = "status"
	SortUpdated = "updated"
	SortIP      = "interfaces"
)

type Order struct {
	By   string
	Desc bool
}

type ListedEntry struct {
	ID        string            `json:"id"`
	Title     string            `json:"title"`
	Slug      string            `json:"slug"`
	ParentID  string            `json:"parentId"`
	TypeID    string            `json:"typeId"`
	Status    string            `json:"status"`
	UpdatedAt time.Time         `json:"updatedAt"`
	Fields    map[string]string `json:"fields" doc:"Feldschlüssel → Wert"`
	Tags      []string          `json:"tags" nullable:"false"`
	Addresses []string          `json:"addresses" nullable:"false"`
	Ports     []string          `json:"ports" nullable:"false"`
	CanEdit   bool              `json:"canEdit"`

	ScopeID string `json:"-"`
}

type Change struct {
	At       time.Time `json:"at"`
	UserName string    `json:"userName"`
	Revision int64     `json:"revision" doc:"1 = angelegt"`
	Entry    EntryRef  `json:"entry"`
}

type EntryRef struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Slug   string `json:"slug"`
	TypeID string `json:"typeId"`
	Status string `json:"status"`

	ScopeID string `json:"-"`
}

// Address ist eine vergebene IP.
type Address struct {
	IP        string   `json:"ip"`
	Interface string   `json:"interface"`
	Entry     EntryRef `json:"entry"`
	Found     bool     `json:"found" doc:"von der automatischen Erkennung eingetragen"`
	Duplicate bool     `json:"duplicate" doc:"im selben Netz mehrfach vergeben"`

	addr netip.Addr
}

type Network struct {
	Entry     EntryRef  `json:"entry"`
	VLAN      string    `json:"vlan"`
	CIDR      string    `json:"cidr"`
	Gateway   string    `json:"gateway"`
	DHCPRange string    `json:"dhcpRange"`
	Addresses []Address `json:"addresses" nullable:"false"`

	Reservations []Reservation `json:"reservations" nullable:"false" doc:"nach Adresse sortiert"`
	CanEdit      bool          `json:"canEdit"`

	prefix netip.Prefix
}

type Networks struct {
	Networks []Network `json:"networks" nullable:"false"`
	Other    []Address `json:"other" nullable:"false" doc:"Adressen außerhalb aller Netze"`
	Hidden   int       `json:"hidden" doc:"Adressen von Einträgen ohne Zugriff"`
}

// Scopes ist die Rechtemenge für Abfragen.
type Scopes struct {
	IDs []string
	All bool
}

type Page struct{ Limit, Offset int }

// Everything ist eine Seite mit allen Treffern, für Ausgaben am Stück.
var Everything = Page{Limit: math.MaxInt32}

// RawMAC ist ungefiltert; die Rechte prüft der Dienst.
type RawMAC struct{ EntryID, MAC, ScopeID string }

// RawAddress und RawNetwork sind ungefiltert; die Rechte prüft der Dienst.
type RawAddress struct {
	IP        netip.Addr
	Interface string
	Entry     EntryRef
	Found     bool // von der automatischen Erkennung eingetragen
}

type RawNetwork struct {
	Entry                          EntryRef
	VLAN, CIDR, Gateway, DHCPRange string
	Members                        []string // Einträge mit einer Beziehung zu diesem Netz
}

type Tx interface {
	Items(f Filter, m search.Match, o Order, s Scopes, p Page) (items []ListedEntry, total int, err error)
	Changes(f Filter, m search.Match, s Scopes, p Page) ([]Change, error)
	Networks() ([]RawNetwork, error)
	Addresses() ([]RawAddress, error)
	MACs() ([]RawMAC, error)
	RackTx
	ReservationTx
	ConflictTx
}

type Store interface {
	ViewInventory(ctx context.Context, fn func(Tx) error) error
	UpdateInventory(ctx context.Context, fn func(Tx) error) error
}

type Service struct{ store Store }

func NewService(s Store) *Service { return &Service{store: s} }

func scopes(v access.Viewer) Scopes {
	ids, all := v.ReadableScopes()
	return Scopes{ids, all}
}

func (s *Service) Items(ctx context.Context, v access.Viewer, f Filter, o Order, p Page) (items []ListedEntry, total int, err error) {
	err = s.store.ViewInventory(ctx, func(tx Tx) error {
		items, total, err = tx.Items(f, search.Compile(f.Text), o, scopes(v), p)
		return err
	})
	for i := range items {
		items[i].CanEdit = v.Can(items[i].ScopeID, access.Edit)
	}
	return items, total, err
}

// MACs liefert die Hardware-Adressen je Eintrag.
func (s *Service) MACs(ctx context.Context, v access.Viewer) (map[string][]string, error) {
	out := map[string][]string{}
	err := s.store.ViewInventory(ctx, func(tx Tx) error {
		all, err := tx.MACs()
		for _, m := range all {
			if v.Can(m.ScopeID, access.Read) {
				out[m.EntryID] = append(out[m.EntryID], m.MAC)
			}
		}
		return err
	})
	return out, err
}

// Changes liefert gespeicherte Fassungen, die neueste zuerst.
func (s *Service) Changes(ctx context.Context, v access.Viewer, f Filter, p Page) (out []Change, more bool, err error) {
	limit := p.Limit
	p.Limit++ // eine mehr verrät, ob es weitergeht
	err = s.store.ViewInventory(ctx, func(tx Tx) error {
		out, err = tx.Changes(f, search.Compile(f.Text), scopes(v), p)
		return err
	})
	if len(out) > limit {
		return out[:limit], true, err
	}
	return out, false, err
}

// Networks ordnet jede Adresse genau einem Netz zu.
func (s *Service) Networks(ctx context.Context, v access.Viewer) (Networks, error) {
	var nets []RawNetwork
	var addresses []RawAddress
	var reserved []RawReservation
	err := s.store.ViewInventory(ctx, func(tx Tx) (err error) {
		if nets, err = tx.Networks(); err != nil {
			return err
		}
		if addresses, err = tx.Addresses(); err != nil {
			return err
		}
		reserved, err = tx.Reservations()
		return err
	})
	if err != nil {
		return Networks{}, err
	}
	nets = slices.DeleteFunc(nets, func(n RawNetwork) bool { return !v.Can(n.Entry.ScopeID, access.Read) })
	all := len(addresses)
	addresses = slices.DeleteFunc(addresses, func(a RawAddress) bool { return !v.Can(a.Entry.ScopeID, access.Read) })
	byNet := map[string][]Reservation{}
	for _, r := range reserved {
		byNet[r.NetworkID] = append(byNet[r.NetworkID], Reservation{IP: r.IP.String(), Purpose: r.Purpose, addr: r.IP})
	}
	out := Allocate(nets, addresses)
	out.Hidden = all - len(addresses)
	for i := range out.Networks {
		n := &out.Networks[i]
		n.CanEdit = v.Can(n.Entry.ScopeID, access.Edit)
		n.Reservations = append(n.Reservations, byNet[n.Entry.ID]...)
	}
	return out, nil
}

// Allocate ordnet Adressen dem kleinsten passenden Netz zu.
func Allocate(nets []RawNetwork, addresses []RawAddress) Networks {
	out := Networks{Networks: make([]Network, len(nets)), Other: []Address{}}
	members := make([]map[string]bool, len(nets))
	for i, n := range nets {
		out.Networks[i] = Network{Entry: n.Entry, VLAN: n.VLAN, CIDR: n.CIDR, Gateway: n.Gateway, DHCPRange: n.DHCPRange, Addresses: []Address{}, Reservations: []Reservation{}}
		// Ohne gültiges Subnetz bleibt der ungültige Nullwert, der keine Adresse enthält.
		if p, err := netip.ParsePrefix(n.CIDR); err == nil {
			out.Networks[i].prefix = p
		}
		members[i] = map[string]bool{}
		for _, id := range n.Members {
			members[i][id] = true
		}
	}
	for _, a := range addresses {
		best := -1
		for i := range out.Networks {
			p := out.Networks[i].prefix
			if !p.Contains(a.IP) {
				continue
			}
			// Das kleinste passende Netz gewinnt. Bei gleichen Subnetzen, etwa in zwei Docker-Hosts,
			// entscheidet eine Beziehung zwischen Eintrag und Netz.
			if best < 0 || p.Bits() > out.Networks[best].prefix.Bits() ||
				p.Bits() == out.Networks[best].prefix.Bits() && members[i][a.Entry.ID] && !members[best][a.Entry.ID] {
				best = i
			}
		}
		item := Address{IP: a.IP.String(), Interface: a.Interface, Entry: a.Entry, Found: a.Found, addr: a.IP}
		if best < 0 {
			out.Other = append(out.Other, item)
		} else {
			out.Networks[best].Addresses = append(out.Networks[best].Addresses, item)
		}
	}
	finish(out.Other)
	for i := range out.Networks {
		finish(out.Networks[i].Addresses)
	}
	slices.SortStableFunc(out.Networks, func(a, b Network) int {
		return cmp.Or(a.prefix.Addr().Compare(b.prefix.Addr()), cmp.Compare(a.prefix.Bits(), b.prefix.Bits()), cmp.Compare(a.Entry.Title, b.Entry.Title))
	})
	return out
}

func finish(list []Address) {
	slices.SortStableFunc(list, func(a, b Address) int { return a.addr.Compare(b.addr) })
	owners := map[netip.Addr]string{}
	shared := map[netip.Addr]bool{}
	for _, a := range list {
		if a.Entry.Status == retired {
			continue // Ausgemustertes belegt keine Adresse mehr
		}
		// Zwei Schnittstellen desselben Eintrags mit einer Adresse sind ein Failover, kein Konflikt.
		if owner, ok := owners[a.addr]; ok && owner != a.Entry.ID {
			shared[a.addr] = true
		}
		owners[a.addr] = a.Entry.ID
	}
	for i := range list {
		list[i].Duplicate = shared[list[i].addr] && list[i].Entry.Status != retired
	}
}

func readable(tx Tx, v access.Viewer, id string) (EntryRef, error) {
	r, err := tx.EntryRef(id)
	if err == nil && !v.Can(r.ScopeID, access.Read) {
		return EntryRef{}, problem.ErrNotFound
	}
	return r, err
}
