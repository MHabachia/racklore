package cable

import (
	"context"

	"racklore/internal/access"
	"racklore/internal/relation"
)

// Outage nennt, was der Ausfall eines Geräts nach sich zieht.
type Outage struct {
	Device Device
	Impact
}

// Report ist alles aus Verkabelung und Beziehungen, was ins Notfall-Handbuch gehört, aus demselben Stand.
type Report struct {
	Boot     BootOrder
	Topology Topology
	Outages  []Outage            // Hosts, Router und Switches nach Titel
	Hosts    map[string][]string // Eintrag → worauf er läuft
	// Concealed: Der Benutzer darf nicht jeden Eintrag sehen.
	Concealed bool
}

func (s *Service) Report(ctx context.Context, v access.Viewer) (out Report, err error) {
	err = s.view(ctx, v, func(tx Tx, p *plant) error {
		out = Report{Boot: p.bootOrder(), Outages: []Outage{}, Hosts: p.hosts, Concealed: p.concealed}
		if out.Topology, err = p.topology(tx, v); err != nil {
			return err
		}
		impact, err := relation.Impacts(tx, v)
		if err != nil {
			return err
		}
		for _, id := range p.order {
			if role := p.roles[id]; role != RoleRouter && role != RoleSwitch && p.devices[id].Node.TypeID != "host" {
				continue
			}
			o := Outage{Device: p.devices[id], Impact: Impact{Impact: impact(id)}}
			p.cutOff(&o.Impact, id, "")
			out.Outages = append(out.Outages, o)
		}
		return nil
	})
	return out, err
}
