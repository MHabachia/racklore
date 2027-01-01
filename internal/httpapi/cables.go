package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"racklore/internal/access"
	"racklore/internal/cable"
)

type DeviceBody struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Slug       string `json:"slug"`
	TypeID     string `json:"typeId"`
	Status     string `json:"status"`
	DeviceType string `json:"deviceType"`
	Icon       string `json:"icon"`
	CanEdit    bool   `json:"canEdit"`
}

func toDevice(v access.Viewer, d cable.Device) DeviceBody {
	return DeviceBody{ID: d.Node.ID, Title: d.Node.Title, Slug: d.Node.Slug, TypeID: d.Node.TypeID, Status: d.Node.Status, DeviceType: d.Kind, Icon: d.Icon,
		CanEdit: v.Can(d.Node.ScopeID, access.Edit)}
}

type CableBody struct {
	cable.Cable
	CanEdit bool `json:"canEdit"`
}

type TopologyLink struct {
	cable.Cable
	Relation bool `json:"relation" doc:"kein Kabel, sondern die Beziehung \"verbunden mit\"; id gehört zur Beziehung"`
	CanEdit  bool `json:"canEdit"`
}

type StationBody struct {
	DeviceBody
	Role   cable.Role `json:"role" enum:",internet,router,switch"`
	Hops   int        `json:"hops" doc:"Abstand vom Internet; -1 ohne Verbindung"`
	VLANs  []int      `json:"vlans" nullable:"false"`
	Hosts  []string   `json:"hosts" nullable:"false" doc:"worauf es läuft"`
	Hidden bool       `json:"hidden" doc:"hat Verbindungen ohne Zugriff"`
	X      *float64   `json:"x,omitempty" doc:"nur bei gespeicherter Anordnung"`
	Y      *float64   `json:"y,omitempty"`
}

type topologyBody struct {
	Stations []StationBody  `json:"stations" nullable:"false"`
	Links    []TopologyLink `json:"links" nullable:"false"`
	VLANs    []cable.VLAN   `json:"vlans" nullable:"false"`
}

type topologyOutput struct{ Body topologyBody }

func toTopology(v access.Viewer, t cable.Topology) topologyBody {
	out := topologyBody{Stations: make([]StationBody, len(t.Stations)), Links: make([]TopologyLink, len(t.Links)), VLANs: t.VLANs}
	byID := make(map[string]cable.Station, len(t.Stations))
	for i, d := range t.Stations {
		byID[d.Node.ID] = d
		b := StationBody{DeviceBody: toDevice(v, d.Device), Role: d.Role, Hops: d.Hops, VLANs: list(d.VLANs), Hosts: list(d.Hosts), Hidden: d.HasHidden}
		if p, ok := t.Positions[d.Node.ID]; ok {
			b.X, b.Y = &p.X, &p.Y
		}
		out.Stations[i] = b
	}
	for i, l := range t.Links {
		out.Links[i] = TopologyLink{Cable: l.Cable, Relation: l.Relation, CanEdit: cable.CanEdit(v, byID[l.A.EntryID].Node, byID[l.B.EntryID].Node)}
	}
	return out
}

type cableInput struct{ Body cable.Spec }

type updateCableInput struct {
	NodePath
	Body cable.Spec
}

type cableOutput struct{ Body CableBody }

type entryCablesOutput struct {
	Body struct {
		Cables []entryCable `json:"cables" nullable:"false"`
	}
}

type entryCable struct {
	CableBody
	Peer DeviceBody `json:"peer" doc:"Gerät am anderen Ende"`
}

type hopBody struct {
	Entry  DeviceBody   `json:"entry"`
	Cable  *cable.Cable `json:"cable,omitempty" doc:"führt von der vorigen Station hierher; fehlt, wenn der Eintrag auf ihr läuft"`
	Guess  bool         `json:"guess" doc:"cable ist die Beziehung \"verbunden mit\", Anschlüsse sind unbekannt"`
	Router *DeviceBody  `json:"router,omitempty" doc:"Router, der auf dieser Station läuft"`
	VLAN   int          `json:"vlan" doc:"0 = keine Angabe"`
}

type pathOutput struct {
	Body struct {
		Hops       []hopBody `json:"hops" nullable:"false" doc:"vom Internet zum Eintrag"`
		Uncertain  bool      `json:"uncertain" doc:"unterwegs fehlen VLAN-Angaben"`
		Reason     string    `json:"reason" enum:",no_internet,no_cable,no_way" doc:"warum kein Weg bekannt ist"`
		Incomplete bool      `json:"incomplete" doc:"Verbindungen ohne Zugriff könnten die Ursache sein"`
	}
}

type bootItemBody struct {
	Entry    DeviceBody `json:"entry"`
	WaitsFor []string   `json:"waitsFor" nullable:"false" doc:"Einträge, die vorher laufen müssen"`
}

type bootStepBody struct {
	Stage    cable.Stage    `json:"stage" enum:"network,storage,hosts,guests,containers"`
	Circular bool           `json:"circular" doc:"diese Einträge warten aufeinander"`
	Items    []bootItemBody `json:"items" nullable:"false"`
}

type bootBody struct {
	Steps      []bootStepBody `json:"steps" nullable:"false"`
	Incomplete bool           `json:"incomplete" doc:"Zusammenhänge ohne Zugriff fehlen"`
}

type bootOutput struct{ Body bootBody }

func toBoot(v access.Viewer, order cable.BootOrder) bootBody {
	out := bootBody{Steps: make([]bootStepBody, len(order.Steps)), Incomplete: order.Incomplete}
	for i, step := range order.Steps {
		b := bootStepBody{Stage: step.Stage, Circular: step.Circular, Items: make([]bootItemBody, len(step.Items))}
		for j, item := range step.Items {
			b.Items[j] = bootItemBody{toDevice(v, item.Device), item.WaitsFor}
		}
		out.Steps[i] = b
	}
	return out
}

func list[T any](in []T) []T {
	if in == nil {
		return []T{}
	}
	return in
}

func (s *Server) registerCables() {
	tags := []string{"cables"}

	secured(s, huma.Operation{OperationID: "get-topology", Method: http.MethodGet, Path: "/topology", Tags: tags,
		Summary: "Netzplan: verkabelte Geräte und was darauf läuft"},
		func(ctx context.Context, v access.Viewer, _ *struct{}) (*topologyOutput, error) {
			t, err := s.cables.Topology(ctx, v)
			if err != nil {
				return nil, err
			}
			return &topologyOutput{toTopology(v, t)}, nil
		})
	secured(s, huma.Operation{OperationID: "list-entry-cables", Method: http.MethodGet, Path: "/entries/{id}/cables", Tags: tags,
		Summary: "Kabel eines Eintrags", Errors: []int{404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*entryCablesOutput, error) {
			found, err := s.cables.Of(ctx, v, in.ID)
			if err != nil {
				return nil, err
			}
			out := &entryCablesOutput{}
			out.Body.Cables = make([]entryCable, len(found))
			for i, c := range found {
				out.Body.Cables[i] = entryCable{CableBody{c.Cable, c.CanEdit}, toDevice(v, c.Peer)}
			}
			return out, nil
		})
	secured(s, huma.Operation{OperationID: "create-cable", Method: http.MethodPost, Path: "/cables", Tags: tags,
		Summary: "Kabel anlegen", DefaultStatus: http.StatusCreated, Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *cableInput) (*cableOutput, error) {
			c, err := s.cables.Create(ctx, v, in.Body)
			return &cableOutput{CableBody{c, true}}, err
		})
	secured(s, huma.Operation{OperationID: "update-cable", Method: http.MethodPut, Path: "/cables/{id}", Tags: tags,
		Summary: "Kabel ändern oder umstecken", Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *updateCableInput) (*cableOutput, error) {
			c, err := s.cables.Update(ctx, v, in.ID, in.Body)
			return &cableOutput{CableBody{c, true}}, err
		})
	secured(s, huma.Operation{OperationID: "delete-cable", Method: http.MethodDelete, Path: "/cables/{id}", Tags: tags,
		Summary: "Kabel entfernen", DefaultStatus: http.StatusNoContent, Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*struct{}, error) {
			return nil, s.cables.Delete(ctx, v, in.ID)
		})
	secured(s, huma.Operation{OperationID: "get-cable-impact", Method: http.MethodGet, Path: "/cables/{id}/impact", Tags: tags,
		Summary: "Was verliert die Verbindung, wenn dieses Kabel ausfällt?", Errors: []int{404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*impactOutput, error) {
			impact, err := s.cables.CableImpact(ctx, v, in.ID)
			return toImpact(v, impact), err
		})
	secured(s, huma.Operation{OperationID: "get-path", Method: http.MethodGet, Path: "/entries/{id}/path", Tags: tags,
		Summary: "Weg vom Internet zu einem Eintrag, ohne Firewall-Regeln", Errors: []int{404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*pathOutput, error) {
			p, err := s.cables.Path(ctx, v, in.ID)
			if err != nil {
				return nil, err
			}
			out := &pathOutput{}
			out.Body.Uncertain, out.Body.Reason, out.Body.Incomplete = p.Uncertain, p.Reason, p.Incomplete
			out.Body.Hops = make([]hopBody, len(p.Hops))
			for i, h := range p.Hops {
				b := hopBody{Entry: toDevice(v, h.Device), VLAN: h.VLAN}
				if h.Link != nil {
					b.Cable, b.Guess = &h.Link.Cable, h.Link.Relation
				}
				if h.Router != nil {
					r := toDevice(v, *h.Router)
					b.Router = &r
				}
				out.Body.Hops[i] = b
			}
			return out, nil
		})
	secured(s, huma.Operation{OperationID: "get-boot-order", Method: http.MethodGet, Path: "/boot-order", Tags: tags,
		Summary: "Reihenfolge beim Einschalten nach einem Stromausfall"},
		func(ctx context.Context, v access.Viewer, _ *struct{}) (*bootOutput, error) {
			order, err := s.cables.BootOrder(ctx, v)
			if err != nil {
				return nil, err
			}
			return &bootOutput{toBoot(v, order)}, nil
		})
}
