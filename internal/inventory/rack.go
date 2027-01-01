package inventory

import (
	"context"

	"racklore/internal/access"
	"racklore/internal/problem"
)

const (
	RackType     = "rack"
	defaultUnits = 42
	maxUnits     = 100
)

type Placement struct {
	Unit   int    `json:"unit" minimum:"1" maximum:"100" doc:"unterste belegte Höheneinheit"`
	Height int    `json:"height" minimum:"1" maximum:"100"`
	Face   string `json:"face" enum:"front,rear,both"`
}

func (p Placement) overlaps(o Placement) bool {
	sameFace := p.Face == o.Face || p.Face == "both" || o.Face == "both"
	return sameFace && p.Unit < o.Unit+o.Height && o.Unit < p.Unit+p.Height
}

type Slot struct {
	Placement
	Entry   *EntryRef `json:"entry,omitempty" doc:"fehlt bei Einträgen ohne Zugriff"`
	CanEdit bool      `json:"canEdit"`
}

type Rack struct {
	Entry    EntryRef `json:"entry"`
	Units    int      `json:"units"`
	Location string   `json:"location"`
	Slots    []Slot   `json:"slots" nullable:"false"`
}

type RawRack struct {
	Entry    EntryRef
	Units    int // 0 = nicht angegeben
	Location string
}

type RawPlacement struct {
	RackID string
	Placement
	Entry EntryRef
}

type RackTx interface {
	// EntryRef liefert problem.ErrNotFound für Ordner, Unbekanntes und Gelöschtes.
	EntryRef(id string) (EntryRef, error)
	Racks() ([]RawRack, error)
	Placements() ([]RawPlacement, error)
	SavePlacement(nodeID, rackID string, p Placement) error
	DeletePlacement(nodeID string) error
	Audit(userID, action, subject string, detail map[string]any) error
}

func (s *Service) Racks(ctx context.Context, v access.Viewer) ([]Rack, error) {
	var racks []RawRack
	var placed []RawPlacement
	err := s.store.ViewInventory(ctx, func(tx Tx) (err error) {
		if racks, err = tx.Racks(); err != nil {
			return err
		}
		placed, err = tx.Placements()
		return err
	})
	if err != nil {
		return nil, err
	}
	out := []Rack{}
	index := map[string]int{}
	for _, r := range racks {
		if v.Can(r.Entry.ScopeID, access.Read) {
			index[r.Entry.ID] = len(out)
			out = append(out, Rack{Entry: r.Entry, Units: units(r), Location: r.Location, Slots: []Slot{}})
		}
	}
	for _, p := range placed {
		i, ok := index[p.RackID]
		if !ok {
			continue
		}
		// Der Platz ist auch dann belegt, wenn der Inhalt verborgen ist.
		slot := Slot{Placement: p.Placement}
		if v.Can(p.Entry.ScopeID, access.Read) {
			slot.Entry, slot.CanEdit = &p.Entry, v.Can(p.Entry.ScopeID, access.Edit)
		}
		out[i].Slots = append(out[i].Slots, slot)
	}
	return out, nil
}

func units(r RawRack) int {
	if r.Units < 1 || r.Units > maxUnits {
		return defaultUnits
	}
	return r.Units
}

// Place baut einen Eintrag in ein Rack ein oder versetzt ihn.
func (s *Service) Place(ctx context.Context, v access.Viewer, id, rackID string, p Placement) error {
	return s.store.UpdateInventory(ctx, func(tx Tx) error {
		entry, err := readable(tx, v, id)
		if err != nil {
			return err
		}
		if !v.Can(entry.ScopeID, access.Edit) {
			return problem.ErrForbidden
		}
		target, err := readable(tx, v, rackID)
		if err != nil || target.TypeID != RackType {
			if err != nil && err != problem.ErrNotFound {
				return err
			}
			return problem.Invalid("rackId", "invalid_ref")
		}
		if entry.TypeID == RackType {
			return problem.Invalid("rackId", "rack_in_rack")
		}
		if p.Face != "front" && p.Face != "rear" && p.Face != "both" {
			return problem.Invalid("face", "invalid_option")
		}
		racks, err := tx.Racks()
		if err != nil {
			return err
		}
		size := defaultUnits
		for _, r := range racks {
			if r.Entry.ID == rackID {
				size = units(r)
			}
		}
		if p.Unit < 1 || p.Height < 1 || p.Unit+p.Height-1 > size {
			return problem.Invalid("unit", "outside_rack")
		}
		placed, err := tx.Placements()
		if err != nil {
			return err
		}
		for _, o := range placed {
			if o.RackID == rackID && o.Entry.ID != id && p.overlaps(o.Placement) {
				return problem.Invalid("unit", "occupied")
			}
		}
		if err := tx.SavePlacement(id, rackID, p); err != nil {
			return err
		}
		return tx.Audit(v.UserID(), "rack.place", id, map[string]any{"rack": rackID, "unit": p.Unit, "height": p.Height, "face": p.Face})
	})
}

func (s *Service) Unplace(ctx context.Context, v access.Viewer, id string) error {
	return s.store.UpdateInventory(ctx, func(tx Tx) error {
		entry, err := readable(tx, v, id)
		if err != nil {
			return err
		}
		if !v.Can(entry.ScopeID, access.Edit) {
			return problem.ErrForbidden
		}
		if err := tx.DeletePlacement(id); err != nil {
			return err
		}
		return tx.Audit(v.UserID(), "rack.remove", id, nil)
	})
}
