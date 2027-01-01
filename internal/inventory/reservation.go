package inventory

import (
	"context"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"racklore/internal/access"
	"racklore/internal/network"
	"racklore/internal/problem"
)

const maxPurpose = 200

// Reservation hält eine Adresse für später frei.
type Reservation struct {
	IP      string `json:"ip"`
	Purpose string `json:"purpose"`

	addr netip.Addr
}

type RawReservation struct {
	NetworkID string
	IP        netip.Addr
	Purpose   string
}

type ReservationTx interface {
	EntryRef(id string) (EntryRef, error)
	// Reservations liefert ungefiltert, nach Adresse sortiert.
	Reservations() ([]RawReservation, error)
	SaveReservation(r RawReservation, userID string, at time.Time) error
	DeleteReservation(networkID string, ip netip.Addr) (found bool, err error)
}

// editable liefert das Netz, wenn der Benutzer es ändern darf.
func editable(tx Tx, v access.Viewer, id string) (RawNetwork, error) {
	ref, err := readable(tx, v, id)
	if err != nil {
		return RawNetwork{}, err
	}
	if !v.Can(ref.ScopeID, access.Edit) {
		return RawNetwork{}, problem.ErrForbidden
	}
	nets, err := tx.Networks()
	if err != nil {
		return RawNetwork{}, err
	}
	i := slices.IndexFunc(nets, func(n RawNetwork) bool { return n.Entry.ID == id })
	if i < 0 {
		return RawNetwork{}, problem.ErrNotFound
	}
	return nets[i], nil
}

func (s *Service) Reserve(ctx context.Context, v access.Viewer, networkID, ip, purpose string) error {
	purpose = strings.Join(strings.Fields(purpose), " ")
	switch {
	case purpose == "":
		return problem.Invalid("purpose", "required")
	case utf8.RuneCountInString(purpose) > maxPurpose:
		return problem.Invalid("purpose", "too_long")
	}
	addr, err := network.ParseIP(ip)
	if err != nil {
		return problem.Invalid("ip", "invalid_ip")
	}
	return s.store.UpdateInventory(ctx, func(tx Tx) error {
		n, err := editable(tx, v, networkID)
		if err != nil {
			return err
		}
		if p, err := netip.ParsePrefix(n.CIDR); err != nil || !p.Contains(addr) {
			return problem.Invalid("ip", "outside_network")
		}
		if err := tx.SaveReservation(RawReservation{networkID, addr, purpose}, v.UserID(), time.Now()); err != nil {
			return err
		}
		return tx.Audit(v.UserID(), "address.reserve", networkID, map[string]any{"ip": addr.String(), "purpose": purpose})
	})
}

func (s *Service) Release(ctx context.Context, v access.Viewer, networkID, ip string) error {
	addr, err := network.ParseIP(ip)
	if err != nil {
		return problem.ErrNotFound
	}
	return s.store.UpdateInventory(ctx, func(tx Tx) error {
		if _, err := editable(tx, v, networkID); err != nil {
			return err
		}
		found, err := tx.DeleteReservation(networkID, addr)
		if err != nil {
			return err
		}
		if !found {
			return problem.ErrNotFound
		}
		return tx.Audit(v.UserID(), "address.release", networkID, map[string]any{"ip": addr.String()})
	})
}

var rangeSeparator = regexp.MustCompile(`\s*(?:-|–|\bbis\b|\bto\b)\s*`)

// parseRange liest "10.0.10.100-10.0.10.199" oder "10.0.10.100-199". Gegenstück in der Oberfläche ist lib/network.ts.
func parseRange(s string) (from, to netip.Addr, ok bool) {
	parts := rangeSeparator.Split(strings.TrimSpace(s), -1)
	if len(parts) != 2 {
		return from, to, false
	}
	from, err := netip.ParseAddr(parts[0])
	if err != nil || !from.Is4() {
		return from, to, false
	}
	if to, err = netip.ParseAddr(parts[1]); err != nil {
		last, err := strconv.ParseUint(parts[1], 10, 8)
		if err != nil {
			return from, to, false
		}
		b := from.As4()
		b[3] = byte(last)
		to = netip.AddrFrom4(b)
	}
	return from, to, to.Is4() && !to.Less(from)
}

// addressIssues findet benutzte Reservierungen und feste Adressen im DHCP-Bereich. Was die Erkennung eingetragen hat,
// kann eine vergebene Adresse sein und zählt deshalb nicht als fest.
func addressIssues(nets Networks) (reserved, dhcp []AddressIssue) {
	reserved, dhcp = []AddressIssue{}, []AddressIssue{}
	for _, n := range nets.Networks {
		from, to, hasRange := parseRange(n.DHCPRange)
		for _, a := range n.Addresses {
			if a.Entry.Status == retired {
				continue
			}
			issue := AddressIssue{IP: a.IP, Network: n.Entry, Entry: a.Entry}
			if i := slices.IndexFunc(n.Reservations, func(r Reservation) bool { return r.addr == a.addr }); i >= 0 {
				issue.Purpose = n.Reservations[i].Purpose
				reserved = append(reserved, issue)
			} else if hasRange && !a.Found && !a.addr.Less(from) && !to.Less(a.addr) {
				dhcp = append(dhcp, issue)
			}
		}
	}
	return reserved, dhcp
}

func socketConflicts(sockets []RawSocket) []SocketConflict {
	type key struct{ entry, port string }
	at := map[key]int{}
	all := []SocketConflict{}
	for _, s := range sockets {
		k := key{s.Entry.ID, strings.ToLower(s.Port)}
		i, ok := at[k]
		if !ok {
			i = len(all)
			at[k] = i
			all = append(all, SocketConflict{Entry: s.Entry, Port: s.Port, Peers: []EntryRef{}})
		}
		all[i].Peers = append(all[i].Peers, s.Peer)
	}
	return slices.DeleteFunc(all, func(c SocketConflict) bool { return len(c.Peers) < 2 })
}
