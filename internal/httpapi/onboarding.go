package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"racklore/internal/access"
)

type gettingStartedOutput struct {
	Body struct {
		Shown         bool     `json:"shown" doc:"Auf der Übersicht zeigen; gilt für alle Administratoren"`
		OutboundAllow []string `json:"outboundAllow" nullable:"false" doc:"Interne Netze aus RACKLORE_OUTBOUND_ALLOW"`
		Source        bool     `json:"source" doc:"Eine Quelle wurde schon einmal gelesen"`
		Entries       bool     `json:"entries" doc:"Es gibt Einträge außer Netzen"`
		Network       bool     `json:"network" doc:"Ein Netz hat einen Adressbereich"`
		Backup        bool     `json:"backup" doc:"Die letzte Sicherung ist gelungen und nicht zu alt"`
		SameDevice    bool     `json:"sameDevice" doc:"Sicherungen liegen auf demselben Datenträger wie die Daten"`
		Channel       bool     `json:"channel" doc:"Mindestens ein Ziel für Meldungen ist aktiv"`
	}
}

type showGettingStartedInput struct {
	Body struct {
		Shown bool `json:"shown"`
	}
}

func (s *Server) registerOnboarding() {
	tags := []string{"admin"}

	personal(s, huma.Operation{OperationID: "get-getting-started", Method: http.MethodGet, Path: "/getting-started", Tags: tags, Summary: "Stand der ersten Schritte"},
		func(ctx context.Context, v access.Viewer, _ *struct{}) (*gettingStartedOutput, error) {
			st, err := s.onboarding.State(ctx, v)
			if err != nil {
				return nil, err
			}
			out := &gettingStartedOutput{}
			b := &out.Body
			b.Shown, b.Source, b.Entries, b.Network, b.Backup, b.SameDevice, b.Channel = st.Shown, st.Source, st.Entries, st.Network, st.Backup, st.SameDevice, st.Channel
			b.OutboundAllow = make([]string, len(st.Allowed))
			for i, p := range st.Allowed {
				b.OutboundAllow[i] = p.String()
			}
			return out, nil
		})
	personal(s, huma.Operation{OperationID: "show-getting-started", Method: http.MethodPut, Path: "/getting-started", Tags: tags, Summary: "Erste Schritte ein- oder ausblenden",
		DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, v access.Viewer, in *showGettingStartedInput) (*struct{}, error) {
			return nil, s.onboarding.Show(ctx, v, in.Body.Shown)
		})
}
