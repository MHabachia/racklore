// Package access entscheidet, was ein Benutzer sehen und ändern darf.
//
// Jeder Knoten im Baum verweist auf genau einen Scope. Ein Scope gehört zu dem
// nächstgelegenen Vorfahren mit eigenen Regeln. Listen, Suche und Graph filtern
// deshalb nur über eine Menge von Scope-IDs, statt den Baum zu durchlaufen.
package access

import (
	"context"
	"fmt"
	"sort"
)

type Level int

const (
	None Level = iota
	Read
	Edit
	Manage
)

// RootScope gilt für alles, was keine eigenen Regeln hat.
const RootScope = "root"

type Scope struct {
	ID       string
	ParentID string // leer beim Wurzel-Scope
}

type Rule struct {
	ScopeID string
	RoleID  string
	Level   Level
}

// Grants sind die Rohdaten, aus denen die Rechte eines Benutzers berechnet werden.
type Grants struct {
	Admin   bool
	RoleIDs []string
	Scopes  []Scope
	Rules   []Rule
}

// Viewer trägt die berechneten Rechte. Der Nullwert darf nichts.
type Viewer struct {
	userID string
	admin  bool
	levels map[string]Level
}

func (v Viewer) UserID() string { return v.userID }
func (v Viewer) IsAdmin() bool  { return v.admin }

func (v Viewer) Level(scopeID string) Level {
	if v.admin {
		return Manage
	}
	return v.levels[scopeID]
}

func (v Viewer) Can(scopeID string, min Level) bool { return v.Level(scopeID) >= min }

// CanSomewhere meldet, ob die Stufe an irgendeiner Stelle gilt. Wo genau, muss der Aufrufer noch prüfen.
func (v Viewer) CanSomewhere(min Level) bool {
	if v.admin {
		return true
	}
	for _, level := range v.levels {
		if level >= min {
			return true
		}
	}
	return false
}

// ReadableScopes liefert die Filtermenge für Abfragen. Bei all=true ist kein Filter nötig.
func (v Viewer) ReadableScopes() (ids []string, all bool) {
	if v.admin {
		return nil, true
	}
	for id, level := range v.levels {
		if level >= Read {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids, false
}

// NewViewer berechnet die Stufe je Scope: Pro Rolle gilt die nächstgelegene Regel
// nach oben, über mehrere Rollen hinweg die höchste Stufe.
func NewViewer(userID string, g Grants) Viewer {
	if g.Admin {
		return Viewer{userID: userID, admin: true}
	}
	parents := make(map[string]string, len(g.Scopes))
	for _, s := range g.Scopes {
		parents[s.ID] = s.ParentID
	}
	type key struct{ scope, role string }
	rules := make(map[key]Level, len(g.Rules))
	for _, r := range g.Rules {
		rules[key{r.ScopeID, r.RoleID}] = r.Level
	}

	levels := make(map[string]Level, len(g.Scopes))
	for _, s := range g.Scopes {
		best := None
		for _, role := range g.RoleIDs {
			// Die Schrittzahl ist begrenzt, damit beschädigte Daten keine Endlosschleife auslösen.
			for id, steps := s.ID, 0; id != "" && steps <= len(g.Scopes); id, steps = parents[id], steps+1 {
				if level, ok := rules[key{id, role}]; ok {
					best = max(best, level)
					break
				}
			}
		}
		levels[s.ID] = best
	}
	return Viewer{userID: userID, levels: levels}
}

type Store interface {
	Grants(ctx context.Context, userID string) (Grants, error)
}

type Service struct{ store Store }

func NewService(s Store) *Service { return &Service{store: s} }

func (s *Service) Viewer(ctx context.Context, userID string) (Viewer, error) {
	g, err := s.store.Grants(ctx, userID)
	if err != nil {
		return Viewer{}, fmt.Errorf("rechte laden: %w", err)
	}
	return NewViewer(userID, g), nil
}
