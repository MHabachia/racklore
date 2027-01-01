package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"racklore/internal/access"
	"racklore/internal/cable"
	"racklore/internal/relation"
)

type GraphNode struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Slug    string   `json:"slug"`
	TypeID  string   `json:"typeId"`
	Status  string   `json:"status"`
	Tags    []string `json:"tags" nullable:"false"`
	CanEdit bool     `json:"canEdit"`
	X       *float64 `json:"x,omitempty" doc:"nur bei gespeicherter Anordnung"`
	Y       *float64 `json:"y,omitempty"`
}

type RelationBody struct {
	ID       string        `json:"id"`
	SourceID string        `json:"sourceId"`
	TargetID string        `json:"targetId"`
	Type     relation.Type `json:"type" enum:"runs_on,depends_on,reachable_via,connected_to,backs_up_to,documented_in" doc:"von der Quelle zum Ziel gelesen"`
	Note     string        `json:"note"`
	Auto     bool          `json:"auto" doc:"von der automatischen Erkennung angelegt"`
	CanEdit  bool          `json:"canEdit"`
}

type graphInput struct {
	Root     string `query:"root" maxLength:"64" doc:"Eintrag in der Mitte; leer = alles"`
	Depth    int    `query:"depth" default:"2" minimum:"1" maximum:"6"`
	Isolated bool   `query:"isolated" doc:"auch Einträge ohne Beziehungen"`
}

type graphOutput struct {
	Body struct {
		Nodes     []GraphNode    `json:"nodes" nullable:"false"`
		Relations []RelationBody `json:"relations" nullable:"false"`
		Hidden    int            `json:"hidden" doc:"verbundene Einträge ohne Zugriff"`
	}
}

type createRelationInput struct {
	Body struct {
		SourceID string        `json:"sourceId" format:"uuid"`
		TargetID string        `json:"targetId" format:"uuid"`
		Type     relation.Type `json:"type" enum:"runs_on,depends_on,reachable_via,connected_to,backs_up_to,documented_in"`
		Note     string        `json:"note,omitempty" maxLength:"1000"`
	}
}

type relationOutput struct{ Body RelationBody }

type noteInput struct {
	NodePath
	Body struct {
		Note string `json:"note" maxLength:"1000"`
	}
}

type positionsInput struct {
	Body struct {
		Root      string `json:"root" maxLength:"64" doc:"leer = globale Karte, topology = Netzplan, sonst ein Eintrag"`
		Positions []struct {
			ID string  `json:"id" maxLength:"64"`
			X  float64 `json:"x"`
			Y  float64 `json:"y"`
		} `json:"positions" nullable:"false" doc:"ersetzt die bisherige Anordnung; leer = zurücksetzen"`
	}
}

type ImpactStep struct {
	Entry  GraphNode       `json:"entry"`
	Effect relation.Effect `json:"effect" enum:"outage,unreachable,disconnected,unclear,backup" doc:"disconnected und unclear ergeben sich aus den Kabeln"`
	Via    string          `json:"via" doc:"Eintrag, über den die Störung ankommt; leer beim Ausfall eines Kabels"`
	Type   relation.Type   `json:"type" doc:"leer, wenn die Verkabelung der Grund ist"`
	Depth  int             `json:"depth"`
}

type impactOutput struct {
	Body struct {
		Steps    []ImpactStep `json:"steps" nullable:"false" doc:"möglicherweise betroffene Einträge"`
		Hidden   int          `json:"hidden" doc:"direkt betroffene Einträge ohne Zugriff; was an ihnen hängt, fehlt"`
		Unplaced int          `json:"unplaced" doc:"Einträge ohne eingetragene Anbindung, über die sich nichts sagen lässt"`
		Cabled   bool         `json:"cabled" doc:"false: ohne Internetanschluss und Kabel zählen nur Beziehungen"`
	}
}

func toGraphNode(v access.Viewer, n relation.Node) GraphNode {
	return GraphNode{ID: n.ID, Title: n.Title, Slug: n.Slug, TypeID: n.TypeID, Status: n.Status, Tags: n.Tags, CanEdit: v.Can(n.ScopeID, access.Edit)}
}

func toImpact(v access.Viewer, in cable.Impact) *impactOutput {
	out := &impactOutput{}
	out.Body.Hidden, out.Body.Unplaced, out.Body.Cabled = in.Hidden, in.Unplaced, in.Cabled
	out.Body.Steps = make([]ImpactStep, len(in.Steps))
	for i, x := range in.Steps {
		out.Body.Steps[i] = ImpactStep{Entry: toGraphNode(v, x.Node), Effect: x.Effect, Via: x.Via, Type: x.Type, Depth: x.Depth}
	}
	return out
}

func (s *Server) registerRelations() {
	tags := []string{"relations"}

	secured(s, huma.Operation{OperationID: "get-graph", Method: http.MethodGet, Path: "/graph", Tags: tags,
		Summary: "Beziehungen als Graph, gesamt oder rund um einen Eintrag", Errors: []int{404}},
		func(ctx context.Context, v access.Viewer, in *graphInput) (*graphOutput, error) {
			g, err := s.relations.Graph(ctx, v, in.Root, in.Depth, in.Isolated)
			if err != nil {
				return nil, err
			}
			out := &graphOutput{}
			out.Body.Hidden = g.Hidden
			out.Body.Nodes = make([]GraphNode, len(g.Nodes))
			byID := make(map[string]relation.Node, len(g.Nodes))
			for i, n := range g.Nodes {
				byID[n.ID] = n
				out.Body.Nodes[i] = toGraphNode(v, n)
				if p, ok := g.Positions[n.ID]; ok {
					out.Body.Nodes[i].X, out.Body.Nodes[i].Y = &p.X, &p.Y
				}
			}
			out.Body.Relations = make([]RelationBody, len(g.Relations))
			for i, r := range g.Relations {
				out.Body.Relations[i] = RelationBody{ID: r.ID, SourceID: r.SourceID, TargetID: r.TargetID, Type: r.Type, Note: r.Note, Auto: r.Auto,
					CanEdit: relation.CanEdit(v, r.Type, byID[r.SourceID], byID[r.TargetID])}
			}
			return out, nil
		})
	secured(s, huma.Operation{OperationID: "save-graph-positions", Method: http.MethodPut, Path: "/graph/positions", Tags: tags,
		Summary: "Eigene Anordnung einer Karte speichern", DefaultStatus: http.StatusNoContent, MaxBodyBytes: 4 << 20, Errors: []int{404}},
		func(ctx context.Context, v access.Viewer, in *positionsInput) (*struct{}, error) {
			points := make(map[string]relation.Point, len(in.Body.Positions))
			for _, p := range in.Body.Positions {
				points[p.ID] = relation.Point{X: p.X, Y: p.Y}
			}
			return nil, s.relations.SavePositions(ctx, v, in.Body.Root, points)
		})
	secured(s, huma.Operation{OperationID: "create-relation", Method: http.MethodPost, Path: "/relations", Tags: tags,
		Summary: "Beziehung anlegen", DefaultStatus: http.StatusCreated, Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *createRelationInput) (*relationOutput, error) {
			r, err := s.relations.Create(ctx, v, relation.Relation{SourceID: in.Body.SourceID, TargetID: in.Body.TargetID, Type: in.Body.Type, Note: in.Body.Note})
			return &relationOutput{RelationBody{ID: r.ID, SourceID: r.SourceID, TargetID: r.TargetID, Type: r.Type, Note: r.Note, Auto: r.Auto, CanEdit: true}}, err
		})
	secured(s, huma.Operation{OperationID: "update-relation", Method: http.MethodPatch, Path: "/relations/{id}", Tags: tags,
		Summary: "Notiz einer Beziehung ändern", DefaultStatus: http.StatusNoContent, Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *noteInput) (*struct{}, error) {
			return nil, s.relations.SetNote(ctx, v, in.ID, in.Body.Note)
		})
	secured(s, huma.Operation{OperationID: "delete-relation", Method: http.MethodDelete, Path: "/relations/{id}", Tags: tags,
		Summary: "Beziehung löschen", DefaultStatus: http.StatusNoContent, Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*struct{}, error) {
			return nil, s.relations.Delete(ctx, v, in.ID)
		})
	secured(s, huma.Operation{OperationID: "get-impact", Method: http.MethodGet, Path: "/entries/{id}/impact", Tags: tags,
		Summary: "Was ist möglicherweise betroffen, wenn dieser Eintrag ausfällt?", Errors: []int{404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*impactOutput, error) {
			impact, err := s.cables.Impact(ctx, v, in.ID)
			return toImpact(v, impact), err
		})
}
