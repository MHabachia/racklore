// Package view verwaltet gespeicherte Ansichten und das persönliche Dashboard.
package view

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"racklore/internal/access"
	"racklore/internal/inventory"
	"racklore/internal/problem"
)

const (
	maxViews  = 200 // je Benutzer
	maxPinned = 24
)

var columnKey = regexp.MustCompile(`^[a-z0-9_]{1,64}$`)

var displays = []string{"tree", "list", "table", "cards", "board", "timeline", "rack", "network", "map"}

type Config struct {
	Display string           `json:"display" enum:"tree,list,table,cards,board,timeline,rack,network,map"`
	Filter  inventory.Filter `json:"filter"`
	Sort    string           `json:"sort" maxLength:"64"`
	Desc    bool             `json:"desc"`
	// Unbekannte Schlüssel stören nicht: Ein Feld kann später gelöscht werden, die Ansicht bleibt benutzbar.
	Columns []string `json:"columns,omitempty" maxItems:"60" doc:"Spalten der Tabelle: type, status, folder, interfaces, ports, tags, updated oder Feldschlüssel; leer: Vorgabe"`
}

type View struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Shared    bool      `json:"shared" doc:"für alle Angemeldeten sichtbar"`
	Mine      bool      `json:"mine"`
	Config    Config    `json:"config"`
	UpdatedAt time.Time `json:"updatedAt"`

	OwnerID string `json:"-"`
}

type Tx interface {
	// Views liefert eigene und geteilte Ansichten.
	Views(userID string) ([]View, error)
	SaveView(v View) error
	DeleteView(id string) error
	Pinned(userID string) ([]string, error)
	ReplacePinned(userID string, ids []string) error
	Audit(userID, action, subject string, detail map[string]any) error
}

type Store interface {
	ViewViews(ctx context.Context, fn func(Tx) error) error
	UpdateViews(ctx context.Context, fn func(Tx) error) error
}

type Service struct{ store Store }

func NewService(s Store) *Service { return &Service{store: s} }

// CanShare: Geteilte Ansichten erscheinen bei allen, daher genügt kein Recht an einem Unterordner.
func CanShare(v access.Viewer) bool { return v.Can(access.RootScope, access.Edit) }

// List liefert die Ansichten und die IDs der angehefteten in ihrer Reihenfolge.
// Eine Ansicht enthält nur Filter. Ihr Inhalt entsteht immer mit den Rechten dessen, der sie öffnet.
func (s *Service) List(ctx context.Context, v access.Viewer) (views []View, pinned []string, err error) {
	err = s.store.ViewViews(ctx, func(tx Tx) error {
		if views, err = visible(tx, v); err != nil {
			return err
		}
		pinned, err = tx.Pinned(v.UserID())
		return err
	})
	// Eine angeheftete fremde Ansicht kann inzwischen wieder privat sein.
	pinned = slices.DeleteFunc(pinned, func(id string) bool { return find(views, id) == nil })
	return views, pinned, err
}

func visible(tx Tx, v access.Viewer) ([]View, error) {
	views, err := tx.Views(v.UserID())
	for i := range views {
		views[i].Mine = views[i].OwnerID == v.UserID()
	}
	return views, err
}

func find(views []View, id string) *View {
	if i := slices.IndexFunc(views, func(x View) bool { return x.ID == id }); i >= 0 {
		return &views[i]
	}
	return nil
}

// Save legt an (ohne ID) oder ändert eine eigene Ansicht.
func (s *Service) Save(ctx context.Context, v access.Viewer, w View) (View, error) {
	var bad problem.Validation
	if w.Name = strings.Join(strings.Fields(w.Name), " "); w.Name == "" {
		bad.Add("name", "required")
	} else if utf8.RuneCountInString(w.Name) > 100 {
		bad.Add("name", "too_long")
	}
	if !slices.Contains(displays, w.Config.Display) {
		bad.Add("config.display", "invalid_option")
	}
	for _, c := range w.Config.Columns {
		if !columnKey.MatchString(c) {
			bad.Add("config.columns", "invalid_option")
			break
		}
	}
	if err := bad.Err(); err != nil {
		return View{}, err
	}
	err := s.store.UpdateViews(ctx, func(tx Tx) error {
		views, err := visible(tx, v)
		if err != nil {
			return err
		}
		wasShared := false
		if w.ID == "" {
			mine := 0
			for _, x := range views {
				if x.Mine {
					mine++
				}
			}
			if mine >= maxViews {
				return problem.Invalid("name", "too_many")
			}
			w.ID = uuid.NewV7().String()
		} else {
			old, err := owned(views, w.ID)
			if err != nil {
				return err
			}
			wasShared = old.Shared
		}
		if w.Shared && !wasShared && !CanShare(v) {
			return problem.ErrForbidden
		}
		w.OwnerID, w.Mine, w.UpdatedAt = v.UserID(), true, time.Now().UTC().Truncate(time.Millisecond)
		if err := tx.SaveView(w); err != nil {
			return err
		}
		return tx.Audit(v.UserID(), "view.save", w.ID, map[string]any{"name": w.Name, "shared": w.Shared})
	})
	return w, err
}

func owned(views []View, id string) (*View, error) {
	x := find(views, id)
	if x == nil {
		return nil, problem.ErrNotFound
	}
	if !x.Mine {
		return nil, problem.ErrForbidden
	}
	return x, nil
}

func (s *Service) Delete(ctx context.Context, v access.Viewer, id string) error {
	return s.store.UpdateViews(ctx, func(tx Tx) error {
		views, err := visible(tx, v)
		if err != nil {
			return err
		}
		x, err := owned(views, id)
		if err != nil {
			return err
		}
		if err := tx.DeleteView(id); err != nil {
			return err
		}
		return tx.Audit(v.UserID(), "view.delete", id, map[string]any{"name": x.Name})
	})
}

// Pin ersetzt das Dashboard des Benutzers.
func (s *Service) Pin(ctx context.Context, v access.Viewer, ids []string) error {
	if len(ids) > maxPinned {
		return problem.Invalid("viewIds", "too_many")
	}
	return s.store.UpdateViews(ctx, func(tx Tx) error {
		views, err := visible(tx, v)
		if err != nil {
			return err
		}
		for i, id := range ids {
			if find(views, id) == nil {
				return problem.Invalid("viewIds", "invalid_ref")
			}
			if slices.Contains(ids[:i], id) {
				return problem.Invalid("viewIds", "duplicate")
			}
		}
		return tx.ReplacePinned(v.UserID(), ids)
	})
}
