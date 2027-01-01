package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"racklore/internal/access"
	"racklore/internal/update"
)

type releaseBody struct {
	Version     string    `json:"version" example:"v1.1.0"`
	PublishedAt time.Time `json:"publishedAt"`
}

type updatesBody struct {
	Auto      bool         `json:"auto" doc:"Täglich von selbst suchen"`
	CheckedAt *time.Time   `json:"checkedAt,omitempty" doc:"Letzte Suche, auch wenn sie gescheitert ist"`
	Error     string       `json:"error" enum:",unversioned,rate_limited,http_status,format,blocked,dns,timeout,refused,certificate,unreachable" doc:"Warum die letzte Suche gescheitert ist"`
	Newer     *releaseBody `json:"newer,omitempty" doc:"Fehlt, wenn keine neuere Version bekannt ist"`
}

type updatesOutput struct{ Body updatesBody }

type aboutOutput struct {
	Body struct {
		Version string       `json:"version" doc:"Laufende Version, \"dev\" bei selbst gebauten"`
		Updates *updatesBody `json:"updates,omitempty" doc:"Nur für Administratoren"`
	}
}

type setUpdatesInput struct {
	Body struct {
		Auto bool `json:"auto"`
	}
}

func toUpdates(st update.Status) updatesBody {
	out := updatesBody{Auto: st.Auto, Error: st.Error}
	if !st.CheckedAt.IsZero() {
		out.CheckedAt = &st.CheckedAt
	}
	if st.Newer != nil {
		out.Newer = &releaseBody{st.Newer.Version, st.Newer.Published}
	}
	return out
}

func (s *Server) registerAbout() {
	secured(s, huma.Operation{OperationID: "about", Method: http.MethodGet, Path: "/about", Tags: []string{"about"}, Summary: "Version und bekannte Updates"},
		func(ctx context.Context, v access.Viewer, _ *struct{}) (*aboutOutput, error) {
			out := &aboutOutput{}
			out.Body.Version = s.version
			if !v.IsAdmin() {
				return out, nil
			}
			st, err := s.updates.Status(ctx, v)
			if err != nil {
				return nil, err
			}
			u := toUpdates(st)
			out.Body.Updates = &u
			return out, nil
		})
	tags := []string{"admin"}
	personal(s, huma.Operation{OperationID: "check-updates", Method: http.MethodPost, Path: "/updates/check", Tags: tags, Summary: "Bei GitHub nach Updates suchen",
		Description: "Höchstens eine Abfrage je Minute, sonst gilt das letzte Ergebnis. Installiert wird nichts."},
		func(ctx context.Context, v access.Viewer, _ *struct{}) (*updatesOutput, error) {
			st, err := s.updates.Check(ctx, v)
			if err != nil {
				return nil, err
			}
			return &updatesOutput{toUpdates(st)}, nil
		})
	personal(s, huma.Operation{OperationID: "set-updates", Method: http.MethodPut, Path: "/updates", Tags: tags, Summary: "Tägliche Suche ein- oder ausschalten"},
		func(ctx context.Context, v access.Viewer, in *setUpdatesInput) (*updatesOutput, error) {
			st, err := s.updates.SetAuto(ctx, v, in.Body.Auto)
			if err != nil {
				return nil, err
			}
			return &updatesOutput{toUpdates(st)}, nil
		})
}
