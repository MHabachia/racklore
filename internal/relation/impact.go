package relation

import (
	"context"
	"slices"

	"racklore/internal/access"
)

type Effect string

const (
	Outage      Effect = "outage"      // fällt mit aus
	Unreachable Effect = "unreachable" // läuft, ist aber nicht erreichbar
	Backup      Effect = "backup"      // verliert sein Sicherungsziel
	// Die beiden folgenden ergeben sich nur aus der Verkabelung, siehe Paket cable.
	Disconnected Effect = "disconnected" // läuft, ist aber vom Netz getrennt
	Unclear      Effect = "unclear"      // zu wenig über die Verkabelung bekannt
)

// Step ist ein möglicherweise betroffener Eintrag. Via ist der Eintrag, über den ihn die Störung erreicht.
type Step struct {
	Node   Node
	Effect Effect
	Via    string
	Type   Type
	Depth  int
}

type Impact struct {
	Steps  []Step // nach Schwere, dann Entfernung; Via steht immer weiter vorn oder ist der Ausgangspunkt
	Hidden int    // direkt betroffene Einträge ohne Leserecht; was daran hängt, bleibt unberücksichtigt
}

// Impact beantwortet, was nach den Beziehungen möglicherweise betroffen ist, wenn der Eintrag ausfällt.
// Redundanz ("fällt nur aus, wenn beide ausfallen") kennen Beziehungen nicht.
func (s *Service) Impact(ctx context.Context, v access.Viewer, id string) (out Impact, err error) {
	err = s.store.ViewRelations(ctx, func(tx Tx) (err error) {
		out, err = ImpactIn(tx, v, id)
		return err
	})
	return out, err
}

// ImpactIn ist Impact innerhalb einer laufenden Transaktion.
func ImpactIn(tx Tx, v access.Viewer, id string) (Impact, error) {
	if _, err := readable(tx, v, id); err != nil {
		return Impact{}, err
	}
	impact, err := Impacts(tx, v)
	if err != nil {
		return Impact{}, err
	}
	return impact(id), nil
}

// Impacts lädt die Beziehungen einmal und berechnet danach beliebig viele Ausfälle. Die Funktion gilt nur für
// Einträge, die der Benutzer lesen darf.
func Impacts(tx Tx, v access.Viewer) (func(id string) Impact, error) {
	g, err := load(tx, v)
	if err != nil {
		return nil, err
	}
	incoming := map[string][]Relation{}
	for _, r := range g.relations {
		incoming[r.TargetID] = append(incoming[r.TargetID], r)
	}
	return func(id string) Impact { return g.impact(id, incoming) }, nil
}

func (g network) impact(root string, incoming map[string][]Relation) Impact {
	out := Impact{Steps: []Step{}}
	depth := map[string]int{root: 0}
	hidden := map[string]bool{}

	// follow breitet eine Wirkung von den Startpunkten rückwärts über die genannten Beziehungen aus.
	follow := func(queue []string, effect Effect, spread bool, types ...Type) (reached []string) {
		for ; len(queue) > 0; queue = queue[1:] {
			at := queue[0]
			for _, r := range incoming[at] {
				if !slices.Contains(types, r.Type) {
					continue
				}
				if !g.visible[r.SourceID] {
					hidden[r.SourceID] = true
					continue
				}
				if _, known := depth[r.SourceID]; known {
					continue
				}
				depth[r.SourceID] = depth[at] + 1
				out.Steps = append(out.Steps, Step{Node: g.nodes[r.SourceID], Effect: effect, Via: at, Type: r.Type, Depth: depth[at] + 1})
				reached = append(reached, r.SourceID)
				if spread {
					queue = append(queue, r.SourceID)
				}
			}
		}
		return reached
	}

	// Von schwer nach leicht, damit jeder Eintrag seine stärkste Wirkung erhält.
	down := append([]string{root}, follow([]string{root}, Outage, true, RunsOn, DependsOn)...)
	first := follow(down, Unreachable, false, ReachableVia)
	unreachable := append(first, follow(first, Unreachable, true, RunsOn, DependsOn, ReachableVia)...)
	follow(append(down, unreachable...), Backup, false, BacksUpTo)
	out.Hidden = len(hidden)
	return out
}
