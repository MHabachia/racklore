package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"racklore/internal/access"
	"racklore/internal/entrytype"
)

type typesOutput struct {
	Body struct {
		Types []entrytype.Type `json:"types" nullable:"false"`
	}
}

type typeOutput struct{ Body entrytype.Type }

type typeBody struct {
	Name   string `json:"name" maxLength:"64"`
	Icon   string `json:"icon" maxLength:"32"`
	Fields []struct {
		ID       string         `json:"id,omitempty" doc:"nur bei bestehenden Feldern"`
		Label    string         `json:"label" maxLength:"64"`
		Kind     entrytype.Kind `json:"kind" enum:"text,number,select,date,url,size,ip,cidr,bool,ref,interfaces,ports"`
		Options  []string       `json:"options,omitempty" maxItems:"100"`
		Required bool           `json:"required"`
	} `json:"fields" nullable:"false" maxItems:"64"`
}

func (b typeBody) toType(id string) entrytype.Type {
	t := entrytype.Type{ID: id, Name: b.Name, Icon: b.Icon}
	for _, f := range b.Fields {
		t.Fields = append(t.Fields, entrytype.Field{ID: f.ID, Label: f.Label, Kind: f.Kind, Options: f.Options, Required: f.Required})
	}
	return t
}

type TypePath struct {
	ID string `path:"id" maxLength:"64"`
}

type createTypeInput struct{ Body typeBody }

type updateTypeInput struct {
	TypePath
	Body typeBody
}

func (s *Server) registerTypes() {
	tags := []string{"types"}
	secured(s, huma.Operation{OperationID: "list-types", Method: http.MethodGet, Path: "/types", Tags: tags,
		Summary: "Alle Eintragstypen mit Feldern"},
		func(ctx context.Context, _ access.Viewer, _ *struct{}) (*typesOutput, error) {
			list, err := s.types.List(ctx)
			out := &typesOutput{}
			out.Body.Types = list
			return out, err
		})
	secured(s, huma.Operation{OperationID: "create-type", Method: http.MethodPost, Path: "/types", Tags: tags,
		Summary: "Eigenen Typ anlegen", DefaultStatus: http.StatusCreated, Errors: []int{403}},
		func(ctx context.Context, v access.Viewer, in *createTypeInput) (*typeOutput, error) {
			t, err := s.types.Create(ctx, v, in.Body.toType(""))
			return &typeOutput{t}, err
		})
	secured(s, huma.Operation{OperationID: "update-type", Method: http.MethodPut, Path: "/types/{id}", Tags: tags,
		Summary: "Eigenen Typ ändern; entfernte Felder verlieren ihre Werte", Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *updateTypeInput) (*typeOutput, error) {
			t, err := s.types.Update(ctx, v, in.Body.toType(in.ID))
			if err != nil {
				return nil, err
			}
			return &typeOutput{t}, s.nodes.ReindexType(ctx, in.ID)
		})
	secured(s, huma.Operation{OperationID: "delete-type", Method: http.MethodDelete, Path: "/types/{id}", Tags: tags,
		Summary: "Unbenutzten eigenen Typ löschen", DefaultStatus: http.StatusNoContent, Errors: []int{403, 404, 409}},
		func(ctx context.Context, v access.Viewer, in *TypePath) (*struct{}, error) {
			return nil, s.types.Delete(ctx, v, in.ID)
		})
}
