// Package cable kennt die Verkabelung: welches Kabel in welchem Port steckt, wie ein Eintrag mit dem Internet verbunden
// ist, was beim Ausfall eines Geräts oder Kabels vom Netz getrennt wird und was nach einem Stromausfall zuerst startet.
//
// Verborgene Geräte erscheinen nirgends. Endet ein Weg an einem, heißt es nur, dass er unvollständig ist.
package cable

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"racklore/internal/access"
	"racklore/internal/inventory"
	"racklore/internal/problem"
	"racklore/internal/relation"
)

const (
	maxPort   = 60
	maxLabel  = 100
	maxNote   = 500
	maxTagged = 200
	maxVLAN   = 4094
	maxSpeed  = 1_000_000
)

var media = []string{"", "copper", "fiber", "dac", "wifi"}

// End ist ein Ende eines Kabels. Port ist leer, solange ihn niemand eingetragen hat.
type End struct {
	EntryID string `json:"entryId" format:"uuid"`
	Port    string `json:"port" maxLength:"60"`
}

// Spec ist, was sich an einem Kabel eintragen lässt.
type Spec struct {
	A        End    `json:"a"`
	B        End    `json:"b"`
	Untagged int    `json:"untagged" minimum:"0" maximum:"4094" doc:"VLAN ohne Tag; 0 = keins oder unbekannt"`
	Tagged   []int  `json:"tagged" nullable:"false" doc:"VLANs mit Tag"`
	Medium   string `json:"medium" enum:",copper,fiber,dac,wifi"`
	Speed    int    `json:"speed" minimum:"0" maximum:"1000000" doc:"Mbit/s; 0 = unbekannt"`
	Label    string `json:"label" maxLength:"100" doc:"Farbe oder Beschriftung"`
	Note     string `json:"note" maxLength:"500"`
}

// VLANs liefert alles, was über das Kabel läuft. Leer heißt: nicht bekannt.
func (s Spec) VLANs() []int {
	if s.Untagged == 0 {
		return s.Tagged
	}
	return append([]int{s.Untagged}, s.Tagged...)
}

type Cable struct {
	ID string `json:"id"`
	Spec
}

// Device ist, was ein Eintrag über den Graphen hinaus für den Netzplan mitbringt.
type Device struct {
	Node  relation.Node
	Kind  string // Geräteart, leer ohne Angabe
	Icon  string
	Infra bool // gehört nicht zur Dokumentation
}

type Tx interface {
	relation.Tx
	Devices() ([]Device, error)
	// Cables liefert alle Kabel, deren beide Enden nicht gelöscht sind.
	Cables() ([]Cable, error)
	Cable(id string) (Cable, error)
	InsertCable(c Cable, userID string, at time.Time) error
	UpdateCable(c Cable) error
	DeleteCable(id string) error
	Networks() ([]inventory.RawNetwork, error)
	Addresses() ([]inventory.RawAddress, error)
}

type Store interface {
	ViewCables(ctx context.Context, fn func(Tx) error) error
	UpdateCables(ctx context.Context, fn func(Tx) error) error
}

type Service struct{ store Store }

func NewService(s Store) *Service { return &Service{store: s} }

func (s Spec) clean() (Spec, error) {
	var bad problem.Validation
	text := func(path, value string, limit int) string {
		value = strings.Join(strings.Fields(value), " ")
		if utf8.RuneCountInString(value) > limit {
			bad.Add(path, "too_long")
		}
		return value
	}
	s.A.Port, s.B.Port = text("a.port", s.A.Port, maxPort), text("b.port", s.B.Port, maxPort)
	s.Label, s.Note = text("label", s.Label, maxLabel), text("note", s.Note, maxNote)
	if s.A.EntryID == s.B.EntryID {
		bad.Add("b.entryId", "self_relation")
	}
	if !slices.Contains(media, s.Medium) {
		bad.Add("medium", "invalid_option")
	}
	if s.Speed < 0 || s.Speed > maxSpeed {
		bad.Add("speed", "invalid_number")
	}
	if s.Untagged < 0 || s.Untagged > maxVLAN {
		bad.Add("untagged", "invalid_number")
	}
	s.Tagged = slices.Clone(s.Tagged)
	slices.Sort(s.Tagged)
	s.Tagged = slices.DeleteFunc(slices.Compact(s.Tagged), func(id int) bool { return s.Untagged != 0 && id == s.Untagged })
	switch {
	case len(s.Tagged) > maxTagged:
		bad.Add("tagged", "too_many")
	case len(s.Tagged) == 0:
		s.Tagged = []int{}
	case s.Tagged[0] < 1 || s.Tagged[len(s.Tagged)-1] > maxVLAN:
		bad.Add("tagged", "invalid_number")
	}
	return s, bad.Err()
}

// CanEdit: Ein Kabel gehört beiden Enden, deshalb genügt das Recht an einem.
func CanEdit(v access.Viewer, a, b relation.Node) bool {
	return v.Can(a.ScopeID, access.Edit) || v.Can(b.ScopeID, access.Edit)
}

func readable(tx Tx, v access.Viewer, id string) (relation.Node, error) {
	n, err := tx.GraphNode(id)
	if err == nil && !v.Can(n.ScopeID, access.Read) {
		return relation.Node{}, problem.ErrNotFound
	}
	return n, err
}

// allowed prüft, ob der Benutzer beide Enden sehen und eines davon ändern darf.
func allowed(tx Tx, v access.Viewer, s Spec) error {
	a, err := readable(tx, v, s.A.EntryID)
	if err != nil {
		return err
	}
	b, err := readable(tx, v, s.B.EntryID)
	if err != nil {
		return err
	}
	if !CanEdit(v, a, b) {
		return problem.ErrForbidden
	}
	return nil
}

func detail(s Spec) map[string]any {
	return map[string]any{"port": s.A.Port, "target": s.B.EntryID, "targetPort": s.B.Port}
}

func (s *Service) Create(ctx context.Context, v access.Viewer, in Spec) (Cable, error) {
	in, err := in.clean()
	if err != nil {
		return Cable{}, err
	}
	c := Cable{ID: uuid.NewV7().String(), Spec: in}
	return c, s.store.UpdateCables(ctx, func(tx Tx) error {
		if err := allowed(tx, v, in); err != nil {
			return err
		}
		if err := tx.InsertCable(c, v.UserID(), time.Now()); err != nil {
			return err
		}
		return tx.Audit(v.UserID(), "cable.create", in.A.EntryID, detail(in))
	})
}

func (s *Service) Update(ctx context.Context, v access.Viewer, id string, in Spec) (Cable, error) {
	in, err := in.clean()
	if err != nil {
		return Cable{}, err
	}
	c := Cable{ID: id, Spec: in}
	return c, s.store.UpdateCables(ctx, func(tx Tx) error {
		old, err := tx.Cable(id)
		if err != nil {
			return err
		}
		// Auch die neuen Enden zählen, sonst ließe sich ein Kabel an fremde Geräte umstecken.
		if err := allowed(tx, v, old.Spec); err != nil {
			return err
		}
		if err := allowed(tx, v, in); err != nil {
			return err
		}
		if err := tx.UpdateCable(c); err != nil {
			return err
		}
		return tx.Audit(v.UserID(), "cable.update", in.A.EntryID, detail(in))
	})
}

func (s *Service) Delete(ctx context.Context, v access.Viewer, id string) error {
	return s.store.UpdateCables(ctx, func(tx Tx) error {
		c, err := tx.Cable(id)
		if err != nil {
			return err
		}
		if err := allowed(tx, v, c.Spec); err != nil {
			return err
		}
		if err := tx.DeleteCable(id); err != nil {
			return err
		}
		return tx.Audit(v.UserID(), "cable.delete", c.A.EntryID, detail(c.Spec))
	})
}
