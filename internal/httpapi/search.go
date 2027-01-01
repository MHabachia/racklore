package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"racklore/internal/access"
	"racklore/internal/search"
)

type searchInput struct {
	Text   string `query:"q" maxLength:"200"`
	Kind   string `query:"kind" enum:"folder,entry,file"`
	Type   string `query:"type" maxLength:"64"`
	Status string `query:"status" maxLength:"32"`
	Tag    string `query:"tag" maxLength:"64"`
	Folder string `query:"folder" maxLength:"64" doc:"nur Inhalte unterhalb dieses Ordners"`
	Limit  int    `query:"limit" default:"30" minimum:"1" maximum:"100"`
	Offset int    `query:"offset" minimum:"0" maximum:"10000"`
}

type searchOutput struct {
	Body struct {
		Hits []search.Hit `json:"hits" nullable:"false"`
		More bool         `json:"more"`
	}
}

type tagsOutput struct {
	Body struct {
		Tags []string `json:"tags" nullable:"false"`
	}
}

func (s *Server) registerSearch() {
	tags := []string{"search"}
	secured(s, huma.Operation{OperationID: "search", Method: http.MethodGet, Path: "/search", Tags: tags,
		Summary: "Volltextsuche; ohne Suchtext die zuletzt geänderten Objekte"},
		func(ctx context.Context, v access.Viewer, in *searchInput) (*searchOutput, error) {
			hits, more, err := s.search.Search(ctx, v, search.Query(*in))
			out := &searchOutput{}
			out.Body.Hits, out.Body.More = hits, more
			return out, err
		})
	secured(s, huma.Operation{OperationID: "list-tags", Method: http.MethodGet, Path: "/tags", Tags: tags,
		Summary: "Alle Schlagworte sichtbarer Einträge"},
		func(ctx context.Context, v access.Viewer, _ *struct{}) (*tagsOutput, error) {
			list, err := s.search.Tags(ctx, v)
			out := &tagsOutput{}
			out.Body.Tags = list
			return out, err
		})
}
