package cable

import (
	"context"
	"slices"

	"racklore/internal/access"
)

// Stage ist ein Abschnitt beim Hochfahren nach einem Stromausfall.
type Stage string

const (
	StageNetwork    Stage = "network"
	StageStorage    Stage = "storage"
	StageHosts      Stage = "hosts"
	StageGuests     Stage = "guests"
	StageContainers Stage = "containers"
)

var stages = []Stage{StageNetwork, StageStorage, StageHosts, StageGuests, StageContainers}

type BootItem struct {
	Device   Device
	WaitsFor []string // was vorher laufen muss
}

type BootStep struct {
	Stage    Stage
	Circular bool // diese Einträge warten aufeinander, keine Reihenfolge kann stimmen
	Items    []BootItem
}

type BootOrder struct {
	Steps []BootStep
	// Incomplete: Mindestens ein Eintrag hängt mit etwas zusammen, das der Benutzer nicht sehen darf.
	Incomplete bool
}

// BootOrder ordnet nach Abhängigkeiten, dann nach Abschnitten und im Netz vom Internet nach innen.
func (s *Service) BootOrder(ctx context.Context, v access.Viewer) (out BootOrder, err error) {
	err = s.view(ctx, v, func(_ Tx, p *plant) error {
		out = p.bootOrder()
		return nil
	})
	return out, err
}

func (p *plant) bootOrder() BootOrder {
	out := BootOrder{Steps: p.bootSteps()}
	for _, step := range out.Steps {
		for _, item := range step.Items {
			out.Incomplete = out.Incomplete || p.partial[item.Device.Node.ID]
		}
	}
	return out
}

func (p *plant) bootSteps() []BootStep {
	// Einen Pool schaltet niemand ein, sondern das Gerät, in dem er steckt.
	starter := func(id string) string {
		if p.devices[id].Node.TypeID == "storage" {
			chain := p.chain(id)
			return chain[len(chain)-1]
		}
		return id
	}
	needs, needed := map[string][]string{}, map[string]bool{}
	for _, r := range p.needs {
		id, other := starter(r.SourceID), starter(r.TargetID)
		if id == other || p.devices[id].Node.TypeID == "network" || slices.Contains(needs[id], other) {
			continue
		}
		needs[id] = append(needs[id], other)
		needed[other] = true
	}
	hops := p.hops()
	rank := map[string]int{} // nur, was in der Reihenfolge vorkommt
	stage := map[string]Stage{}
	for _, id := range p.order {
		st := p.stage(id, needed[id] || len(needs[id]) > 0)
		if st == "" || starter(id) != id {
			continue
		}
		stage[id] = st
		rank[id] = slices.Index(stages, st) * (len(p.order) + 2)
		if st == StageNetwork {
			if n, ok := hops[id]; ok {
				rank[id] += n
			} else {
				rank[id] += len(p.order) + 1
			}
		}
	}

	steps := []BootStep{}
	open := make(map[string]int, len(rank)) // wie viele Voraussetzungen noch fehlen
	dependents := map[string][]string{}
	for id := range rank {
		for _, other := range needs[id] {
			if _, ok := rank[other]; ok {
				open[id]++
				dependents[other] = append(dependents[other], id)
			}
		}
	}
	start := func(ids []string, circular bool) {
		step := BootStep{Stage: stage[ids[0]], Circular: circular, Items: make([]BootItem, len(ids))}
		for i, id := range ids {
			waits := needs[id]
			if waits == nil {
				waits = []string{}
			}
			step.Items[i] = BootItem{p.devices[id], waits}
			delete(rank, id)
		}
		for _, id := range ids {
			for _, d := range dependents[id] {
				open[d]--
			}
		}
		steps = append(steps, step)
	}
	for len(rank) > 0 {
		var ready []string
		for _, id := range p.order {
			at, waiting := rank[id]
			if !waiting || open[id] > 0 {
				continue
			}
			if len(ready) > 0 && at < rank[ready[0]] {
				ready = ready[:0]
			}
			if len(ready) == 0 || at == rank[ready[0]] {
				ready = append(ready, id)
			}
		}
		if len(ready) > 0 {
			start(ready, false)
		} else {
			start(p.circle(rank, needs), true)
		}
	}
	return steps
}

func (p *plant) stage(id string, involved bool) Stage {
	d := p.devices[id]
	switch {
	case p.roles[id] == RoleInternet:
		return ""
	case p.roles[id] != RoleNone:
		return StageNetwork
	case d.Kind == "nas" || d.Node.TypeID == "storage":
		return StageStorage
	}
	switch d.Node.TypeID {
	case "host":
		if slices.ContainsFunc(p.guests[id], func(g string) bool { return p.devices[g].Node.TypeID == "storage" }) {
			return StageStorage
		}
		return StageHosts
	case "vm", "lxc":
		return StageGuests
	case "container", "service":
		return StageContainers
	case "device":
		// Telefone und Drucker dürfen zurückkommen, wann sie wollen.
		if involved {
			return StageHosts
		}
	}
	return ""
}

// circle liefert Einträge, die alle aufeinander und auf nichts anderes warten. Es muss einen solchen Kreis geben:
// Ohne ihn wäre jemand startbereit. Der erste fertige Zusammenhang nach Tarjan hat keine Voraussetzungen außerhalb.
func (p *plant) circle(waiting map[string]int, needs map[string][]string) []string {
	index, low, onStack := map[string]int{}, map[string]int{}, map[string]bool{}
	var stack, found []string
	var visit func(string)
	visit = func(id string) {
		index[id], low[id] = len(index)+1, len(index)+1
		stack, onStack[id] = append(stack, id), true
		for _, other := range needs[id] {
			if _, ok := waiting[other]; !ok || found != nil {
				continue
			}
			if index[other] == 0 {
				visit(other)
				low[id] = min(low[id], low[other])
			} else if onStack[other] {
				low[id] = min(low[id], index[other])
			}
		}
		if found == nil && low[id] == index[id] {
			found = slices.Clone(stack[slices.Index(stack, id):])
		}
	}
	for _, id := range p.order {
		if _, ok := waiting[id]; ok {
			visit(id)
			break
		}
	}
	slices.SortFunc(found, func(a, b string) int { return slices.Index(p.order, a) - slices.Index(p.order, b) })
	return found
}
