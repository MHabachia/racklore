package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"racklore/internal/access"
	"racklore/internal/inventory"
	"racklore/internal/leak"
	"racklore/internal/monitor"
	"racklore/internal/node"
	"racklore/internal/transfer"
)

type reviewBody struct {
	At      *time.Time `json:"at,omitempty" doc:"zuletzt ausdrücklich geprüft"`
	By      string     `json:"by"`
	Days    *int       `json:"days,omitempty" doc:"eigener Abstand; fehlt = Vorgabe, 0 = nie erinnern"`
	Default int        `json:"default" doc:"Vorgabe in Tagen, 0 = aus"`
	DueAt   *time.Time `json:"dueAt,omitempty" doc:"fehlt ohne Erinnerung"`
}

func toReview(r node.Review) reviewBody {
	return reviewBody{At: optional(r.At), By: r.By, Days: r.Days, Default: r.Default, DueAt: optional(r.DueAt)}
}

type overdueInput struct {
	Limit int `query:"limit" minimum:"1" maximum:"500" default:"200"`
}

type overdueBody struct {
	Entry NodeBody  `json:"entry"`
	Since time.Time `json:"since" doc:"letzte Prüfung oder Änderung"`
}

type overdueOutput struct {
	Body struct {
		Entries []overdueBody `json:"entries" nullable:"false" doc:"die ältesten zuerst"`
	}
}

type reviewDaysInput struct {
	NodePath
	Body struct {
		Days *int `json:"days,omitempty" minimum:"0" maximum:"3650" doc:"fehlt = Vorgabe, 0 = nie erinnern"`
	}
}

type hintedBody struct {
	Entry NodeBody `json:"entry"`
	Count int      `json:"count"`
}

type hintedOutput struct {
	Body struct {
		Entries []hintedBody `json:"entries" nullable:"false"`
	}
}

type dismissInput struct {
	NodePath
	Fingerprint string `path:"fingerprint" pattern:"^[0-9a-f]{16}$"`
}

type conflictsInput struct {
	Entry     string `query:"entry" maxLength:"64" doc:"nur Konflikte dieses Eintrags"`
	Dismissed bool   `query:"dismissed" doc:"stattdessen die als gewollt markierten"`
}

type conflictInput struct {
	Key string `path:"key" pattern:"^[0-9a-f]{32}$"`
}

type conflictsOutput struct{ Body inventory.Conflicts }

type checkBody struct {
	EntryID   string               `json:"entryId"`
	Title     string               `json:"title"`
	Slug      string               `json:"slug"`
	TypeID    string               `json:"typeId"`
	State     string               `json:"state" enum:"unknown,up,down"`
	Since     time.Time            `json:"since" doc:"seit wann dieser Zustand gilt"`
	CheckedAt *time.Time           `json:"checkedAt,omitempty"`
	LatencyMS int64                `json:"latencyMs"`
	Error     string               `json:"error" doc:"Ursache des letzten Fehlschlags"`
	Kind      string               `json:"kind" enum:"http,tcp,ping"`
	Enabled   bool                 `json:"enabled"`
	Config    *monitor.CheckConfig `json:"config,omitempty" doc:"nur für Administratoren"`

	Uptime      *float64   `json:"uptime,omitempty" doc:"Verfügbarkeit der letzten 30 Tage, 0 bis 1; fehlt ohne Messung"`
	CertExpires *time.Time `json:"certExpires,omitempty" doc:"Ablauf des TLS-Zertifikats"`
	CertWarning bool       `json:"certWarning" doc:"Zertifikat läuft bald ab oder ist abgelaufen"`
}

type checksOutput struct {
	Body struct {
		Checks []checkBody `json:"checks" nullable:"false"`
	}
}

type hourBody struct {
	At        time.Time `json:"at" doc:"Beginn der Stunde"`
	Checks    int       `json:"checks"`
	Failed    int       `json:"failed"`
	LatencyMS int64     `json:"latencyMs" doc:"Mittel der gelungenen Prüfungen"`
	MaxMS     int64     `json:"maxMs"`
	UpS       int64     `json:"upS" doc:"Sekunden erreichbar"`
	DownS     int64     `json:"downS" doc:"Sekunden nicht erreichbar; was zur Stunde fehlt, wurde nicht gemessen"`
}

type checkOutageBody struct {
	Began  time.Time  `json:"began"`
	Ended  *time.Time `json:"ended,omitempty" doc:"fehlt, solange der Ausfall andauert"`
	Reason string     `json:"reason"`
}

type uptimeBody struct {
	Day     *float64 `json:"day,omitempty"`
	Week    *float64 `json:"week,omitempty"`
	Month   *float64 `json:"month,omitempty" doc:"30 Tage"`
	Quarter *float64 `json:"quarter,omitempty" doc:"90 Tage"`
}

type historyOutput struct {
	Body struct {
		Hours   []hourBody        `json:"hours" nullable:"false" doc:"nur Stunden mit Messung, älteste zuerst"`
		Outages []checkOutageBody `json:"outages" nullable:"false" doc:"neueste zuerst, höchstens 50"`
		Uptime  uptimeBody        `json:"uptime" doc:"Anteile von 0 bis 1; sie fehlen ohne Messung"`
	}
}

type checkInput struct {
	NodePath
	Body monitor.CheckConfig
}

type tryCheckInput struct{ Body monitor.CheckConfig }

type tryCheckOutput struct {
	Body struct {
		Error     string `json:"error" doc:"leer = erreichbar"`
		LatencyMS int64  `json:"latencyMs"`
	}
}

type composeInput struct {
	DryRun bool `query:"dryRun" doc:"nur prüfen und auflisten"`
	Body   transfer.Compose
}

func (s *Server) registerHomelab() {
	entries, checks := []string{"entries"}, []string{"checks"}

	secured(s, huma.Operation{OperationID: "review-entry", Method: http.MethodPost, Path: "/entries/{id}/review", Tags: entries,
		Summary: "Als geprüft markieren", DefaultStatus: http.StatusNoContent, Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*struct{}, error) {
			return nil, s.nodes.MarkReviewed(ctx, v, in.ID)
		})
	secured(s, huma.Operation{OperationID: "set-review-days", Method: http.MethodPut, Path: "/entries/{id}/review", Tags: entries,
		Summary: "Abstand der Prüfungen festlegen", DefaultStatus: http.StatusNoContent, Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *reviewDaysInput) (*struct{}, error) {
			return nil, s.nodes.SetReviewDays(ctx, v, in.ID, in.Body.Days)
		})
	secured(s, huma.Operation{OperationID: "list-overdue", Method: http.MethodGet, Path: "/overdue", Tags: checks,
		Summary: "Einträge, die lange niemand geprüft hat"},
		func(ctx context.Context, v access.Viewer, in *overdueInput) (*overdueOutput, error) {
			list, err := s.nodes.Overdue(ctx, v, in.Limit)
			out := &overdueOutput{}
			out.Body.Entries = make([]overdueBody, len(list))
			for i, d := range list {
				out.Body.Entries[i] = overdueBody{toNode(v, d.Node), d.Since}
			}
			return out, err
		})

	secured(s, huma.Operation{OperationID: "list-secret-hints", Method: http.MethodGet, Path: "/secret-hints", Tags: checks,
		Summary: "Änderbare Einträge mit vermuteten Zugangsdaten"},
		func(ctx context.Context, v access.Viewer, _ *struct{}) (*hintedOutput, error) {
			list, err := s.nodes.SecretHints(ctx, v)
			out := &hintedOutput{}
			out.Body.Entries = make([]hintedBody, len(list))
			for i, h := range list {
				out.Body.Entries[i] = hintedBody{toNode(v, h.Node), h.Count}
			}
			return out, err
		})
	secured(s, huma.Operation{OperationID: "dismiss-secret-hint", Method: http.MethodDelete, Path: "/entries/{id}/secret-hints/{fingerprint}", Tags: entries,
		Summary: "Fund als unbedenklich markieren", DefaultStatus: http.StatusNoContent, Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *dismissInput) (*struct{}, error) {
			return nil, s.nodes.DismissSecret(ctx, v, in.ID, in.Fingerprint)
		})

	secured(s, huma.Operation{OperationID: "list-conflicts", Method: http.MethodGet, Path: "/conflicts", Tags: checks,
		Summary: "Doppelte IPs und Port-Konflikte"},
		func(ctx context.Context, v access.Viewer, in *conflictsInput) (*conflictsOutput, error) {
			c, err := s.inventory.Conflicts(ctx, v, in.Entry, in.Dismissed)
			return &conflictsOutput{c}, err
		})
	secured(s, huma.Operation{OperationID: "dismiss-conflict", Method: http.MethodPut, Path: "/conflicts/{key}/dismissal", Tags: checks,
		Summary: "Konflikt als gewollt markieren", DefaultStatus: http.StatusNoContent, Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *conflictInput) (*struct{}, error) {
			return nil, s.inventory.Dismiss(ctx, v, in.Key, true)
		})
	secured(s, huma.Operation{OperationID: "restore-conflict", Method: http.MethodDelete, Path: "/conflicts/{key}/dismissal", Tags: checks,
		Summary: "Als gewollt markierten Konflikt wieder anzeigen", DefaultStatus: http.StatusNoContent, Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *conflictInput) (*struct{}, error) {
			return nil, s.inventory.Dismiss(ctx, v, in.Key, false)
		})

	secured(s, huma.Operation{OperationID: "list-checks", Method: http.MethodGet, Path: "/checks", Tags: checks,
		Summary: "Erreichbarkeit überwachter Einträge"},
		func(ctx context.Context, v access.Viewer, _ *struct{}) (*checksOutput, error) {
			list, err := s.monitor.List(ctx, v)
			out := &checksOutput{}
			out.Body.Checks = make([]checkBody, len(list))
			for i, c := range list {
				b := checkBody{EntryID: c.Entry.ID, Title: c.Entry.Title, Slug: c.Entry.Slug, TypeID: c.Entry.TypeID, State: c.State, Since: c.Since,
					CheckedAt: optional(c.CheckedAt), LatencyMS: c.LatencyMS, Error: c.Error, Kind: c.Kind, Enabled: c.Enabled,
					Uptime: c.Uptime, CertExpires: optional(c.CertExpires), CertWarning: !c.CertExpires.IsZero() && !time.Now().Before(c.CertWarnAt)}
				if v.IsAdmin() {
					b.Config = &c.CheckConfig
				}
				out.Body.Checks[i] = b
			}
			return out, err
		})
	secured(s, huma.Operation{OperationID: "get-check-history", Method: http.MethodGet, Path: "/entries/{id}/check/history", Tags: checks,
		Summary: "Verlauf eines Status-Checks über 90 Tage", Errors: []int{404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*historyOutput, error) {
			h, err := s.monitor.History(ctx, v, in.ID)
			out := &historyOutput{}
			out.Body.Hours, out.Body.Outages = make([]hourBody, len(h.Hours)), make([]checkOutageBody, len(h.Outages))
			for i, x := range h.Hours {
				out.Body.Hours[i] = hourBody{At: x.At, Checks: x.Checks, Failed: x.Failed, LatencyMS: x.LatencySum / int64(max(1, x.Checks-x.Failed)), MaxMS: x.LatencyMax,
					UpS: int64(x.Up.Seconds()), DownS: int64(x.Down.Seconds())}
			}
			for i, x := range h.Outages {
				out.Body.Outages[i] = checkOutageBody{Began: x.Began, Ended: optional(x.Ended), Reason: x.Reason}
			}
			out.Body.Uptime = uptimeBody(h.Uptime)
			return out, err
		})
	secured(s, huma.Operation{OperationID: "save-check", Method: http.MethodPut, Path: "/entries/{id}/check", Tags: checks,
		Summary: "Status-Check einrichten (nur Administratoren)", DefaultStatus: http.StatusNoContent, Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *checkInput) (*struct{}, error) {
			return nil, s.monitor.Save(ctx, v, in.ID, in.Body)
		})
	secured(s, huma.Operation{OperationID: "delete-check", Method: http.MethodDelete, Path: "/entries/{id}/check", Tags: checks,
		Summary: "Status-Check entfernen (nur Administratoren)", DefaultStatus: http.StatusNoContent, Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*struct{}, error) {
			return nil, s.monitor.Delete(ctx, v, in.ID)
		})
	secured(s, huma.Operation{OperationID: "try-check", Method: http.MethodPost, Path: "/checks/try", Tags: checks,
		Summary: "Ziel einmal prüfen, ohne zu speichern (nur Administratoren)", Errors: []int{403}},
		func(ctx context.Context, v access.Viewer, in *tryCheckInput) (*tryCheckOutput, error) {
			reason, latency, err := s.monitor.Try(ctx, v, in.Body)
			out := &tryCheckOutput{}
			out.Body.Error, out.Body.LatencyMS = reason, latency.Milliseconds()
			return out, err
		})

	secured(s, huma.Operation{OperationID: "import-compose", Method: http.MethodPost, Path: "/import/compose", Tags: []string{"import"},
		Summary: "docker-compose.yml als Einträge mit Beziehungen anlegen", MaxBodyBytes: 4 << 20, Errors: []int{403, 404, 409}},
		func(ctx context.Context, v access.Viewer, in *composeInput) (*importMarkdownOutput, error) {
			sum, job, err := s.transfer.Compose(ctx, v, in.Body, in.DryRun)
			if err != nil {
				return nil, err
			}
			out := &importMarkdownOutput{}
			if in.DryRun {
				out.Body.Summary = &sum
			} else {
				out.Body.Job = &job
			}
			return out, nil
		})
}

func (s *Server) secretHints(ctx context.Context, v access.Viewer, e node.Node, body string) ([]leak.Finding, error) {
	if !v.Can(e.ScopeID, access.Edit) {
		return []leak.Finding{}, nil
	}
	return s.nodes.Secrets(ctx, v, e.ID, body)
}
