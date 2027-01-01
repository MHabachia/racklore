package cable

import (
	"cmp"
	"context"
	"slices"

	"racklore/internal/access"
	"racklore/internal/relation"
)

// Impact ergänzt die Folgen aus den Beziehungen um die aus der Verkabelung.
type Impact struct {
	relation.Impact
	// Unplaced zählt Einträge, deren Anbindung nicht eingetragen ist. Über sie lässt sich nichts sagen.
	Unplaced int
	// Cabled ist falsch, solange Internetanschluss oder Kabel fehlen. Dann beruht alles nur auf Beziehungen.
	Cabled bool
}

func newImpact() Impact { return Impact{Impact: relation.Impact{Steps: []relation.Step{}}} }

// Impact beantwortet, was möglicherweise betroffen ist, wenn ein Eintrag ausfällt. Zweite Wege im Netz zählen,
// zweite Hosts oder Server nicht.
func (s *Service) Impact(ctx context.Context, v access.Viewer, id string) (out Impact, err error) {
	err = s.view(ctx, v, func(tx Tx, p *plant) error {
		base, err := relation.ImpactIn(tx, v, id)
		if err != nil {
			return err
		}
		out = Impact{Impact: base}
		p.cutOff(&out, id, "")
		return nil
	})
	return out, err
}

// normal ist der Zustand ohne Ausfall. Für viele Ausfälle nacheinander genügt es, ihn einmal zu berechnen.
type normal struct {
	online bool // es gibt Kabel und einen Internetanschluss
	placed []placed
}

// placed ist ein Eintrag, von dem man eine Anbindung erwartet.
type placed struct {
	id string
	attachment
	known   bool // Anbindung ist eingetragen und führt möglicherweise zum Internet
	certain bool // sie führt sicher dorthin
}

func (p *plant) usual() *normal {
	if p.normal != nil {
		return p.normal
	}
	certain, possible := p.spread(false, nil, ""), p.spread(true, nil, "")
	p.normal = &normal{online: len(possible.from) > 0 && len(p.links) > 0}
	if !p.normal.online {
		return p.normal
	}
	for _, id := range p.order {
		if !p.connectable(id) {
			continue
		}
		x := placed{id: id}
		if x.attachment, x.known = p.attachment(id); x.known {
			_, x.known = possible.connected(x.attachment)
			_, x.certain = certain.connected(x.attachment)
		}
		p.normal.placed = append(p.normal.placed, x)
	}
	return p.normal
}

// connectable sind Einträge, von denen man eine Anbindung erwartet.
func (p *plant) connectable(id string) bool {
	switch p.devices[id].Node.TypeID {
	case "host", "vm", "lxc", "container", "device", "service":
		return p.roles[id] != RoleInternet
	case "network", "domain", "storage", "rack":
		return false
	}
	return len(p.at[id]) > 0
}

// cutOff ergänzt, was ohne root und alles schon Ausgefallene oder ohne ein Kabel vom Internet getrennt ist.
func (p *plant) cutOff(out *Impact, root, link string) {
	before := p.usual()
	if !before.online {
		return
	}
	out.Cabled = true
	down, listed := map[string]bool{}, map[string]relation.Effect{}
	if root != "" {
		down[root] = true
	}
	for _, s := range out.Steps {
		listed[s.Node.ID] = s.Effect
		if s.Effect == relation.Outage {
			down[s.Node.ID] = true
		}
	}
	// Ohne Router oder Switch dazwischen behalten alle anderen ihre Verbindung.
	spreads := link != ""
	transit := func(id string) bool { return p.roles[id] != RoleNone || p.router(id, nil) != "" }
	for id := range down {
		spreads = spreads || transit(id)
	}
	if !spreads {
		return
	}
	afterCertain, afterPossible := p.spread(false, down, link), p.spread(true, down, link)

	found := map[string]relation.Effect{}
	machines := map[string]string{}
	for _, x := range before.placed {
		if down[x.id] || listed[x.id] == relation.Unreachable {
			continue
		}
		if !x.known {
			out.Unplaced++
			continue
		}
		machines[x.id] = x.machine
		_, still := afterPossible.connected(x.attachment)
		_, sure := afterCertain.connected(x.attachment)
		switch {
		case !still:
			found[x.id] = relation.Disconnected
		case x.certain && !sure:
			found[x.id] = relation.Unclear
		}
	}
	// Getrennt zu sein wiegt schwerer, als das Sicherungsziel zu verlieren. An Letzterem hängt kein weiterer Schritt.
	backups := []relation.Step{}
	kept := slices.DeleteFunc(out.Steps, func(s relation.Step) bool {
		if s.Effect == relation.Backup && found[s.Node.ID] != relation.Disconnected {
			backups = append(backups, s)
		}
		return s.Effect == relation.Backup
	})
	var cut []relation.Step
	for _, id := range p.order {
		effect, ok := found[id]
		if !ok || effect == relation.Unclear && listed[id] == relation.Backup {
			continue
		}
		step := relation.Step{Node: p.devices[id].Node, Effect: effect, Via: root, Depth: 1}
		if m := machines[id]; m != id && found[m] == effect {
			step.Via, step.Type, step.Depth = m, relation.RunsOn, 2
		}
		cut = append(cut, step)
	}
	rank := func(e relation.Effect) int {
		if e == relation.Disconnected {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(cut, func(a, b relation.Step) int {
		return cmp.Or(cmp.Compare(rank(a.Effect), rank(b.Effect)), cmp.Compare(a.Depth, b.Depth))
	})
	out.Steps = append(append(kept, cut...), backups...)
}
