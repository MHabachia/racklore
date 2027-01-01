package inventory

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strconv"
	"strings"
	"time"

	"racklore/internal/access"
	"racklore/internal/problem"
)

// Mark macht einen Konflikt ansprechbar, obwohl er nirgends gespeichert ist.
type Mark struct {
	Key        string `json:"key" doc:"Kennung des Konflikts"`
	CanDismiss bool   `json:"canDismiss" doc:"darf als gewollt markiert werden"`

	members []EntryRef
}

// Dismissal hält fest, dass ein Konflikt für einen beteiligten Eintrag gewollt ist.
type Dismissal struct{ Conflict, EntryID string }

type DismissalTx interface {
	Dismissals() ([]Dismissal, error)
	SaveDismissal(d Dismissal, userID string, at time.Time) error
	DeleteDismissals(conflict string) error
}

// dismissals ordnet jedem Konflikt die Einträge zu, für die er gewollt ist.
type dismissals map[string]map[string]bool

func newDismissals(list []Dismissal) dismissals {
	out := dismissals{}
	for _, d := range list {
		if out[d.Conflict] == nil {
			out[d.Conflict] = map[string]bool{}
		}
		out[d.Conflict][d.EntryID] = true
	}
	return out
}

// covers ist erst wahr, wenn alle Beteiligten dabei sind. Ein neuer Beteiligter macht den Konflikt damit wieder sichtbar.
func (d dismissals) covers(m Mark) bool {
	return !slices.ContainsFunc(m.members, func(e EntryRef) bool { return !d[m.Key][e.ID] })
}

// newMark bildet die Kennung aus dem Ort des Konflikts. Wer sich sonst noch beteiligt, ändert sie nicht.
func newMark(v access.Viewer, members []EntryRef, where ...string) Mark {
	sum := sha256.Sum256([]byte(strings.Join(where, "\x00")))
	return Mark{
		Key:        hex.EncodeToString(sum[:16]),
		CanDismiss: !slices.ContainsFunc(members, func(e EntryRef) bool { return !v.Can(e.ScopeID, access.Edit) }),
		members:    members,
	}
}

func (c *Conflicts) sign(v access.Viewer) {
	for i := range c.IPs {
		x := &c.IPs[i]
		network := ""
		if x.Network != nil {
			network = x.Network.ID
		}
		x.Mark = newMark(v, x.Entries, "ip", network, x.IP)
	}
	for i := range c.Ports {
		x := &c.Ports[i]
		members := make([]EntryRef, len(x.Claims))
		for j, claim := range x.Claims {
			members[j] = claim.Entry
		}
		x.Mark = newMark(v, members, "port", x.Carrier.ID, x.Proto, strconv.Itoa(x.Port))
	}
	for i := range c.Reserved {
		x := &c.Reserved[i]
		x.Mark = newMark(v, []EntryRef{x.Entry}, "reserved", x.Network.ID, x.IP, x.Entry.ID, x.Purpose)
	}
	for i := range c.DHCP {
		x := &c.DHCP[i]
		x.Mark = newMark(v, []EntryRef{x.Entry}, "dhcp", x.Network.ID, x.IP, x.Entry.ID)
	}
	for i := range c.Sockets {
		x := &c.Sockets[i]
		x.Mark = newMark(v, append([]EntryRef{x.Entry}, x.Peers...), "socket", x.Entry.ID, strings.ToLower(x.Port))
	}
}

func (c Conflicts) marks() (out []Mark) {
	for _, x := range c.IPs {
		out = append(out, x.Mark)
	}
	for _, x := range c.Ports {
		out = append(out, x.Mark)
	}
	for _, x := range c.Reserved {
		out = append(out, x.Mark)
	}
	for _, x := range c.DHCP {
		out = append(out, x.Mark)
	}
	for _, x := range c.Sockets {
		out = append(out, x.Mark)
	}
	return out
}

func (c Conflicts) pick(gone dismissals, dismissed bool) Conflicts {
	for _, m := range c.marks() {
		if gone.covers(m) {
			c.Hidden++
		}
	}
	drop := func(m Mark) bool { return gone.covers(m) != dismissed }
	c.IPs = slices.DeleteFunc(c.IPs, func(x IPConflict) bool { return drop(x.Mark) })
	c.Ports = slices.DeleteFunc(c.Ports, func(x PortConflict) bool { return drop(x.Mark) })
	c.Reserved = slices.DeleteFunc(c.Reserved, func(x AddressIssue) bool { return drop(x.Mark) })
	c.DHCP = slices.DeleteFunc(c.DHCP, func(x AddressIssue) bool { return drop(x.Mark) })
	c.Sockets = slices.DeleteFunc(c.Sockets, func(x SocketConflict) bool { return drop(x.Mark) })
	return c
}

// Dismiss markiert einen Konflikt als gewollt oder zeigt ihn wieder an. Nötig ist das Recht, alle Beteiligten zu bearbeiten.
func (s *Service) Dismiss(ctx context.Context, v access.Viewer, key string, dismissed bool) error {
	all, _, err := s.allConflicts(ctx, v, "")
	if err != nil {
		return err
	}
	marks := all.marks()
	i := slices.IndexFunc(marks, func(m Mark) bool { return m.Key == key })
	if i < 0 {
		return problem.ErrNotFound
	}
	m := marks[i]
	if !m.CanDismiss {
		return problem.ErrForbidden
	}
	return s.store.UpdateInventory(ctx, func(tx Tx) error {
		action := "conflict.restore"
		if dismissed {
			action = "conflict.dismiss"
			for _, e := range m.members {
				if err := tx.SaveDismissal(Dismissal{key, e.ID}, v.UserID(), time.Now()); err != nil {
					return err
				}
			}
		} else if err := tx.DeleteDismissals(key); err != nil {
			return err
		}
		return tx.Audit(v.UserID(), action, m.members[0].ID, map[string]any{"conflict": key})
	})
}
