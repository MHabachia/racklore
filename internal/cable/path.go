package cable

import (
	"context"
	"slices"

	"racklore/internal/access"
	"racklore/internal/problem"
)

// Hop ist eine Station auf dem Weg vom Internet zu einem Eintrag.
type Hop struct {
	Device Device
	Link   *Link   // führt von der vorigen Station hierher; fehlt am Anfang und bei allem, was auf der vorigen Station läuft
	Router *Device // Router, der auf dieser Station läuft und den Weg weiterführt
	VLAN   int     // 0 = keine Angabe
}

// Gründe, warum kein Weg bekannt ist.
const (
	NoInternet = "no_internet" // kein Gerät der Art "Internetanschluss"
	NoCable    = "no_cable"    // weder der Eintrag noch das, worauf er läuft, ist angeschlossen
	NoWay      = "no_way"      // die Kabel führen nicht bis zum Internet
)

type Path struct {
	Hops       []Hop
	Uncertain  bool   // unterwegs fehlen VLAN-Angaben
	Reason     string // gesetzt, wenn es keinen Weg gibt
	Incomplete bool   // Verbindungen ohne Zugriff könnten die Ursache sein
}

// Path sagt, wie ein Eintrag angeschlossen ist. Was eine Firewall erlaubt, weiß Racklore nicht.
func (s *Service) Path(ctx context.Context, v access.Viewer, id string) (out Path, err error) {
	err = s.view(ctx, v, func(tx Tx, p *plant) error {
		if _, err := readable(tx, v, id); err != nil {
			return err
		}
		if _, ok := p.devices[id]; !ok { // geplant oder ausgemustert
			out = Path{Hops: []Hop{}, Reason: NoCable}
			return nil
		}
		out = p.path(id)
		return nil
	})
	return out, err
}

func (p *plant) path(id string) Path {
	out := Path{Hops: []Hop{}}
	if p.roles[id] == RoleInternet {
		out.Hops = append(out.Hops, Hop{Device: p.devices[id]})
		return out
	}
	if !slices.ContainsFunc(p.order, func(id string) bool { return p.roles[id] == RoleInternet }) {
		out.Reason = NoInternet
		return out
	}
	chain := p.chain(id)
	incomplete := func(reason string) Path {
		out.Reason = reason
		out.Incomplete = slices.ContainsFunc(p.order, func(id string) bool {
			// Nur Netzwerkgeräte und die eigene Kette können den Weg unterbrechen.
			return p.partial[id] && (slices.Contains(chain, id) || p.roles[id] != RoleNone)
		})
		return out
	}
	at, ok := p.attachment(id)
	if !ok {
		return incomplete(NoCable)
	}
	reached := p.spread(false, nil, "")
	end, ok := reached.connected(at)
	if !ok {
		reached, out.Uncertain = p.spread(true, nil, ""), true
		if end, ok = reached.connected(at); !ok {
			out.Uncertain = false
			return incomplete(NoWay)
		}
	}
	for {
		from := reached.from[end]
		hop := Hop{Device: p.devices[end.id], VLAN: end.vlan}
		if r := p.router(end.id, nil); r != "" && r != end.id {
			inner := p.devices[r]
			hop.Router = &inner
		}
		if from.link != "" {
			l := p.links[from.link]
			hop.Link = &l
		}
		out.Hops = append(out.Hops, hop)
		if from.link == "" {
			break
		}
		end = from.from
	}
	slices.Reverse(out.Hops)
	// Am Ziel führt ein Router auf demselben Gerät nirgends mehr hin.
	out.Hops[len(out.Hops)-1].Router = nil
	for _, inner := range p.inside(id, at.machine) {
		out.Hops = append(out.Hops, Hop{Device: p.devices[inner]})
	}
	return out
}

// inside liefert die Einträge zwischen dem angeschlossenen Gerät und dem Ziel, von außen nach innen.
func (p *plant) inside(id, machine string) []string {
	parent, queue := map[string]string{id: ""}, []string{id}
	for i := 0; i < len(queue) && queue[i] != machine; i++ {
		for _, host := range p.hosts[queue[i]] {
			if _, ok := parent[host]; !ok {
				parent[host] = queue[i]
				queue = append(queue, host)
			}
		}
	}
	var out []string
	for at := parent[machine]; at != ""; at = parent[at] {
		out = append(out, at)
	}
	return out
}

// CableImpact ist Impact für ein einzelnes Kabel.
func (s *Service) CableImpact(ctx context.Context, v access.Viewer, id string) (out Impact, err error) {
	err = s.view(ctx, v, func(tx Tx, p *plant) error {
		c, err := tx.Cable(id)
		if err != nil {
			return err
		}
		for _, end := range []string{c.A.EntryID, c.B.EntryID} {
			if _, err := readable(tx, v, end); err != nil {
				return err
			}
		}
		out = newImpact()
		if _, ok := p.links[id]; !ok { // an einem geplanten oder ausgemusterten Gerät
			return problem.ErrNotFound
		}
		p.cutOff(&out, "", id)
		return nil
	})
	return out, err
}
