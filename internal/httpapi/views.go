package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"racklore/internal/access"
	"racklore/internal/inventory"
	"racklore/internal/view"
)

type FilterQuery struct {
	Text   string `query:"text" maxLength:"200"`
	Type   string `query:"type" maxLength:"64"`
	Status string `query:"status" maxLength:"32"`
	Tag    string `query:"tag" maxLength:"64"`
	Folder string `query:"folder" maxLength:"64" doc:"nur Inhalte unterhalb dieses Ordners"`
	Field  string `query:"field" maxLength:"64" doc:"Feldschlüssel"`
	Value  string `query:"value" maxLength:"200" doc:"Text, den das Feld enthalten muss"`
}

type itemsInput struct {
	FilterQuery
	Sort   string `query:"sort" maxLength:"64" default:"title" doc:"title, type, status, updated, interfaces oder ein Feldschlüssel"`
	Desc   bool   `query:"desc"`
	Limit  int    `query:"limit" default:"100" minimum:"1" maximum:"500"`
	Offset int    `query:"offset" minimum:"0" maximum:"100000"`
}

type itemsOutput struct {
	Body struct {
		Items []inventory.ListedEntry `json:"items" nullable:"false"`
		Total int                     `json:"total"`
	}
}

type changesInput struct {
	FilterQuery
	Limit  int `query:"limit" default:"50" minimum:"1" maximum:"200"`
	Offset int `query:"offset" minimum:"0" maximum:"100000"`
}

type changesOutput struct {
	Body struct {
		Changes []inventory.Change `json:"changes" nullable:"false"`
		More    bool               `json:"more"`
	}
}

type networksOutput struct{ Body inventory.Networks }

// ReservationPath ist exportiert, weil huma Pfadangaben nur in exportierte Felder schreibt.
type ReservationPath struct {
	NodePath
	IP string `path:"ip" maxLength:"64"`
}

type reserveInput struct {
	ReservationPath
	Body struct {
		Purpose string `json:"purpose" maxLength:"200"`
	}
}

type racksOutput struct {
	Body struct {
		Racks []inventory.Rack `json:"racks" nullable:"false"`
	}
}

type placementInput struct {
	NodePath
	Body struct {
		RackID string `json:"rackId" format:"uuid"`
		inventory.Placement
	}
}

type statusInput struct {
	NodePath
	Body struct {
		Status string `json:"status" enum:",planned,active,maintenance,offline,retired"`
	}
}

type ViewBody struct {
	Name   string      `json:"name" maxLength:"200"`
	Shared bool        `json:"shared"`
	Config view.Config `json:"config"`
}

type viewsOutput struct {
	Body struct {
		Views    []view.View `json:"views" nullable:"false"`
		Pinned   []string    `json:"pinned" nullable:"false" doc:"IDs der angehefteten Ansichten in Reihenfolge"`
		CanShare bool        `json:"canShare"`
	}
}

type createViewInput struct{ Body ViewBody }

type updateViewInput struct {
	NodePath
	Body ViewBody
}

type viewOutput struct{ Body view.View }

type dashboardInput struct {
	Body struct {
		ViewIDs []string `json:"viewIds" nullable:"false"`
	}
}

func (s *Server) registerViews() {
	tags := []string{"views"}

	secured(s, huma.Operation{OperationID: "list-entries", Method: http.MethodGet, Path: "/entries", Tags: []string{"entries"},
		Summary: "Einträge filtern und sortieren"},
		func(ctx context.Context, v access.Viewer, in *itemsInput) (*itemsOutput, error) {
			items, total, err := s.inventory.Items(ctx, v, inventory.Filter(in.FilterQuery), inventory.Order{By: in.Sort, Desc: in.Desc},
				inventory.Page{Limit: in.Limit, Offset: in.Offset})
			out := &itemsOutput{}
			out.Body.Items, out.Body.Total = items, total
			return out, err
		})
	secured(s, huma.Operation{OperationID: "list-changes", Method: http.MethodGet, Path: "/changes", Tags: tags,
		Summary: "Gespeicherte Fassungen aller Einträge, neueste zuerst"},
		func(ctx context.Context, v access.Viewer, in *changesInput) (*changesOutput, error) {
			list, more, err := s.inventory.Changes(ctx, v, inventory.Filter(in.FilterQuery), inventory.Page{Limit: in.Limit, Offset: in.Offset})
			out := &changesOutput{}
			out.Body.Changes, out.Body.More = list, more
			return out, err
		})
	secured(s, huma.Operation{OperationID: "set-status", Method: http.MethodPut, Path: "/entries/{id}/status", Tags: []string{"entries"},
		Summary: "Nur den Status ändern", DefaultStatus: http.StatusNoContent, Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *statusInput) (*struct{}, error) {
			_, err := s.nodes.SetStatus(ctx, v, in.ID, in.Body.Status)
			return nil, err
		})
	secured(s, huma.Operation{OperationID: "list-networks", Method: http.MethodGet, Path: "/networks", Tags: tags,
		Summary: "Netze mit vergebenen Adressen"},
		func(ctx context.Context, v access.Viewer, _ *struct{}) (*networksOutput, error) {
			n, err := s.inventory.Networks(ctx, v)
			return &networksOutput{n}, err
		})
	secured(s, huma.Operation{OperationID: "reserve-address", Method: http.MethodPut, Path: "/networks/{id}/reservations/{ip}", Tags: tags,
		Summary: "Adresse freihalten oder ihren Zweck ändern", DefaultStatus: http.StatusNoContent, Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *reserveInput) (*struct{}, error) {
			return nil, s.inventory.Reserve(ctx, v, in.ID, in.IP, in.Body.Purpose)
		})
	secured(s, huma.Operation{OperationID: "release-address", Method: http.MethodDelete, Path: "/networks/{id}/reservations/{ip}", Tags: tags,
		Summary: "Reservierung aufheben", DefaultStatus: http.StatusNoContent, Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *ReservationPath) (*struct{}, error) {
			return nil, s.inventory.Release(ctx, v, in.ID, in.IP)
		})
	secured(s, huma.Operation{OperationID: "list-racks", Method: http.MethodGet, Path: "/racks", Tags: tags,
		Summary: "Racks mit belegten Höheneinheiten"},
		func(ctx context.Context, v access.Viewer, _ *struct{}) (*racksOutput, error) {
			list, err := s.inventory.Racks(ctx, v)
			out := &racksOutput{}
			out.Body.Racks = list
			return out, err
		})
	secured(s, huma.Operation{OperationID: "place-in-rack", Method: http.MethodPut, Path: "/entries/{id}/placement", Tags: tags,
		Summary: "In ein Rack einbauen oder versetzen", DefaultStatus: http.StatusNoContent, Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *placementInput) (*struct{}, error) {
			return nil, s.inventory.Place(ctx, v, in.ID, in.Body.RackID, in.Body.Placement)
		})
	secured(s, huma.Operation{OperationID: "remove-from-rack", Method: http.MethodDelete, Path: "/entries/{id}/placement", Tags: tags,
		Summary: "Aus dem Rack nehmen", DefaultStatus: http.StatusNoContent, Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*struct{}, error) {
			return nil, s.inventory.Unplace(ctx, v, in.ID)
		})

	secured(s, huma.Operation{OperationID: "list-views", Method: http.MethodGet, Path: "/views", Tags: tags,
		Summary: "Eigene und geteilte Ansichten"},
		func(ctx context.Context, v access.Viewer, _ *struct{}) (*viewsOutput, error) {
			views, pinned, err := s.views.List(ctx, v)
			out := &viewsOutput{}
			out.Body.Views, out.Body.Pinned, out.Body.CanShare = views, pinned, view.CanShare(v)
			return out, err
		})
	secured(s, huma.Operation{OperationID: "create-view", Method: http.MethodPost, Path: "/views", Tags: tags,
		Summary: "Ansicht speichern", DefaultStatus: http.StatusCreated, Errors: []int{403}},
		func(ctx context.Context, v access.Viewer, in *createViewInput) (*viewOutput, error) {
			w, err := s.views.Save(ctx, v, view.View{Name: in.Body.Name, Shared: in.Body.Shared, Config: in.Body.Config})
			return &viewOutput{w}, err
		})
	secured(s, huma.Operation{OperationID: "update-view", Method: http.MethodPut, Path: "/views/{id}", Tags: tags,
		Summary: "Eigene Ansicht ändern", Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *updateViewInput) (*viewOutput, error) {
			w, err := s.views.Save(ctx, v, view.View{ID: in.ID, Name: in.Body.Name, Shared: in.Body.Shared, Config: in.Body.Config})
			return &viewOutput{w}, err
		})
	secured(s, huma.Operation{OperationID: "delete-view", Method: http.MethodDelete, Path: "/views/{id}", Tags: tags,
		Summary: "Eigene Ansicht löschen", DefaultStatus: http.StatusNoContent, Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*struct{}, error) {
			return nil, s.views.Delete(ctx, v, in.ID)
		})
	secured(s, huma.Operation{OperationID: "save-dashboard", Method: http.MethodPut, Path: "/dashboard", Tags: tags,
		Summary: "Angeheftete Ansichten festlegen", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, v access.Viewer, in *dashboardInput) (*struct{}, error) {
			return nil, s.views.Pin(ctx, v, in.Body.ViewIDs)
		})
}
