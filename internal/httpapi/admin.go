package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"

	"racklore/internal/access"
	"racklore/internal/audit"
	"racklore/internal/content"
	"racklore/internal/notify"
	"racklore/internal/share"
)

type auditInput struct {
	Group  string `query:"group" maxLength:"40" doc:"Teil der Aktion vor dem Punkt, etwa login"`
	User   string `query:"user" maxLength:"64"`
	Before string `query:"before" maxLength:"64" doc:"ID des letzten bekannten Eintrags"`
	Limit  int    `query:"limit" minimum:"1" maximum:"200" default:"100"`
}

type auditBody struct {
	ID      string          `json:"id"`
	At      time.Time       `json:"at"`
	User    string          `json:"user" doc:"leer: System oder gelöschtes Konto"`
	Action  string          `json:"action"`
	Subject string          `json:"subject"`
	Title   string          `json:"title"`
	Detail  json.RawMessage `json:"detail"`
}

type auditOutput struct {
	Body struct {
		Entries []auditBody `json:"entries" nullable:"false"`
		More    bool        `json:"more"`
	}
}

type WebhookFields struct {
	Name   string   `json:"name" maxLength:"200"`
	URL    string   `json:"url" maxLength:"2000"`
	Events []string `json:"events" nullable:"false" maxItems:"50" doc:"leer = alle"`
	Active bool     `json:"active"`
	Kind   string   `json:"kind,omitempty" enum:"webhook,ntfy,gotify" doc:"steht nach dem Anlegen fest; ohne Angabe webhook"`
	Lang   string   `json:"lang,omitempty" enum:"de,en" doc:"Sprache der Texte bei ntfy und Gotify"`
}

type webhookInputBody struct {
	WebhookFields
	Token *string `json:"token,omitempty" maxLength:"500" doc:"Zugangstoken für ntfy oder Gotify, wird nie ausgegeben; ohne Angabe bleibt das bisherige, leer löscht es"`
}

type webhookBody struct {
	ID string `json:"id"`
	WebhookFields
	CreatedAt time.Time `json:"createdAt"`
	HasToken  bool      `json:"hasToken"`
	Secret    string    `json:"secret,omitempty" doc:"nur direkt nach dem Anlegen eines Webhooks"`
}

type webhooksOutput struct {
	Body struct {
		Webhooks []webhookBody `json:"webhooks" nullable:"false"`
		Events   []string      `json:"events" nullable:"false" doc:"alle möglichen Ereignisse"`
	}
}

type webhookOutput struct{ Body webhookBody }

type createWebhookInput struct{ Body webhookInputBody }

type updateWebhookInput struct {
	NodePath
	Body webhookInputBody
}

type deliveryBody struct {
	ID        string    `json:"id"`
	Event     string    `json:"event"`
	State     string    `json:"state" enum:"pending,delivered,failed"`
	Attempts  int       `json:"attempts"`
	Status    int       `json:"status" doc:"HTTP-Status der letzten Antwort, 0 ohne Antwort"`
	Error     string    `json:"error" enum:",blocked,dns,timeout,refused,certificate,unreachable,http_status,inactive,expired"`
	NextAt    time.Time `json:"nextAt"`
	CreatedAt time.Time `json:"createdAt"`
}

type deliveriesOutput struct {
	Body struct {
		Deliveries []deliveryBody `json:"deliveries" nullable:"false"`
	}
}

type deliveryOutput struct{ Body deliveryBody }

type backupFileBody struct {
	Name string    `json:"name"`
	At   time.Time `json:"at"`
	Size int64     `json:"size" doc:"Byte"`
}

type backupsOutput struct {
	Body struct {
		Every      int              `json:"every" doc:"Abstand in Sekunden, 0 = abgeschaltet"`
		Keep       int              `json:"keep"`
		Dir        string           `json:"dir"`
		SameDevice bool             `json:"sameDevice" doc:"Sicherungen liegen auf demselben Datenträger wie die Daten"`
		Running    bool             `json:"running"`
		Overdue    bool             `json:"overdue" doc:"zu lange nichts gelungen"`
		Error      string           `json:"error" enum:",space,target,verify,internal" doc:"Grund, falls der letzte Versuch scheiterte"`
		TriedAt    *time.Time       `json:"triedAt,omitempty"`
		Missing    int              `json:"missing" doc:"Dateiinhalte, die beim letzten Mal schon im Speicher fehlten"`
		Backups    []backupFileBody `json:"backups" nullable:"false" doc:"neueste zuerst"`
	}
}

type shareLinkBody struct {
	ID        string    `json:"id"`
	CreatedBy string    `json:"createdBy"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
	Token     string    `json:"token,omitempty" doc:"nur direkt nach dem Anlegen; die Seite liegt unter /s/{token}"`
}

type shareLinksOutput struct {
	Body struct {
		Links []shareLinkBody `json:"links" nullable:"false"`
	}
}

type shareLinkOutput struct{ Body shareLinkBody }

type createShareInput struct {
	NodePath
	Body struct {
		ExpiresAt time.Time `json:"expiresAt" doc:"höchstens ein Jahr entfernt"`
	}
}

type SharePath struct {
	Token string `path:"token" maxLength:"64"`
}

type sharedPageOutput struct {
	Robots string `header:"X-Robots-Tag"`
	Body   struct {
		Title     string    `json:"title"`
		HTML      string    `json:"html" doc:"serverseitig bereinigt"`
		UpdatedAt time.Time `json:"updatedAt"`
	}
}

type sharedFileInput struct {
	SharePath
	ID string `path:"id" format:"uuid"`
}

func toWebhook(w notify.Webhook, plain string) webhookBody {
	return webhookBody{ID: w.ID, WebhookFields: WebhookFields{Name: w.Name, URL: w.URL, Events: orEmpty(w.Events), Active: w.Active, Kind: w.Kind, Lang: w.Lang},
		CreatedAt: w.CreatedAt, HasToken: w.Push() && len(w.Secret) > 0, Secret: plain}
}

func toDelivery(d notify.Delivery) deliveryBody {
	return deliveryBody{ID: d.ID, Event: d.Event, State: d.State, Attempts: d.Attempts, Status: d.Status, Error: d.Error, NextAt: d.NextAt, CreatedAt: d.CreatedAt}
}

func toShare(l share.Link, token string) shareLinkBody {
	return shareLinkBody{ID: l.ID, CreatedBy: l.UserName, CreatedAt: l.CreatedAt, ExpiresAt: l.ExpiresAt, Token: token}
}

func (s *Server) registerAdmin() {
	admin, shares := []string{"admin"}, []string{"share"}

	secured(s, huma.Operation{OperationID: "list-audit", Method: http.MethodGet, Path: "/audit", Tags: admin, Summary: "Audit-Log, neueste zuerst", Errors: []int{403}},
		func(ctx context.Context, v access.Viewer, in *auditInput) (*auditOutput, error) {
			list, more, err := s.audit.List(ctx, v, audit.Query{Group: in.Group, UserID: in.User, Before: in.Before, Limit: in.Limit})
			out := &auditOutput{}
			out.Body.More, out.Body.Entries = more, make([]auditBody, len(list))
			for i, e := range list {
				out.Body.Entries[i] = auditBody{e.ID, e.At, e.UserName, e.Action, e.Subject, e.Title, e.Detail}
			}
			return out, err
		})

	personal(s, huma.Operation{OperationID: "list-webhooks", Method: http.MethodGet, Path: "/webhooks", Tags: admin, Summary: "Webhooks auflisten"},
		func(ctx context.Context, v access.Viewer, _ *struct{}) (*webhooksOutput, error) {
			list, err := s.hooks.List(ctx, v)
			out := &webhooksOutput{}
			out.Body.Events, out.Body.Webhooks = notify.Events, make([]webhookBody, len(list))
			for i, w := range list {
				out.Body.Webhooks[i] = toWebhook(w, "")
			}
			return out, err
		})
	save := func(ctx context.Context, v access.Viewer, id string, f webhookInputBody) (*webhookOutput, error) {
		w, plain, err := s.hooks.Save(ctx, v, notify.Webhook{ID: id, Name: f.Name, URL: f.URL, Events: f.Events, Active: f.Active, Kind: f.Kind, Lang: f.Lang}, f.Token)
		return &webhookOutput{toWebhook(w, plain)}, err
	}
	personal(s, huma.Operation{OperationID: "create-webhook", Method: http.MethodPost, Path: "/webhooks", Tags: admin, Summary: "Webhook anlegen",
		DefaultStatus: http.StatusCreated},
		func(ctx context.Context, v access.Viewer, in *createWebhookInput) (*webhookOutput, error) {
			return save(ctx, v, "", in.Body)
		})
	personal(s, huma.Operation{OperationID: "update-webhook", Method: http.MethodPut, Path: "/webhooks/{id}", Tags: admin, Summary: "Webhook ändern", Errors: []int{404}},
		func(ctx context.Context, v access.Viewer, in *updateWebhookInput) (*webhookOutput, error) {
			return save(ctx, v, in.ID, in.Body)
		})
	personal(s, huma.Operation{OperationID: "delete-webhook", Method: http.MethodDelete, Path: "/webhooks/{id}", Tags: admin, Summary: "Webhook löschen",
		DefaultStatus: http.StatusNoContent, Errors: []int{404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*struct{}, error) {
			return nil, s.hooks.Delete(ctx, v, in.ID)
		})
	personal(s, huma.Operation{OperationID: "ping-webhook", Method: http.MethodPost, Path: "/webhooks/{id}/ping", Tags: admin, Summary: "Testmeldung senden", Errors: []int{404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*deliveryOutput, error) {
			d, err := s.hooks.Ping(ctx, v, in.ID)
			return &deliveryOutput{toDelivery(d)}, err
		})
	personal(s, huma.Operation{OperationID: "list-deliveries", Method: http.MethodGet, Path: "/webhooks/{id}/deliveries", Tags: admin, Summary: "Letzte Zustellungen"},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*deliveriesOutput, error) {
			list, err := s.hooks.Deliveries(ctx, v, in.ID)
			out := &deliveriesOutput{}
			out.Body.Deliveries = make([]deliveryBody, len(list))
			for i, d := range list {
				out.Body.Deliveries[i] = toDelivery(d)
			}
			return out, err
		})

	personal(s, huma.Operation{OperationID: "list-backups", Method: http.MethodGet, Path: "/backups", Tags: admin, Summary: "Stand der automatischen Sicherungen"},
		func(ctx context.Context, v access.Viewer, _ *struct{}) (*backupsOutput, error) {
			st, err := s.backups.Status(ctx, v)
			out := &backupsOutput{}
			b := &out.Body
			b.Every, b.Keep, b.Dir, b.SameDevice = int(st.Every.Seconds()), st.Keep, st.Dir, st.SameDevice
			b.Running, b.Overdue, b.Error, b.Missing = st.Running, st.Overdue, st.Last.Error, st.Last.Missing
			if !st.Last.At.IsZero() {
				b.TriedAt = &st.Last.At
			}
			b.Backups = make([]backupFileBody, len(st.Files))
			for i, f := range st.Files {
				b.Backups[i] = backupFileBody(f)
			}
			return out, err
		})
	personal(s, huma.Operation{OperationID: "start-backup", Method: http.MethodPost, Path: "/backups", Tags: admin, Summary: "Jetzt sichern, im Hintergrund",
		DefaultStatus: http.StatusAccepted, Errors: []int{409}},
		func(ctx context.Context, v access.Viewer, _ *struct{}) (*struct{}, error) {
			return nil, s.backups.Start(ctx, v)
		})

	secured(s, huma.Operation{OperationID: "list-share-links", Method: http.MethodGet, Path: "/entries/{id}/share-links", Tags: shares,
		Summary: "Freigabelinks eines Eintrags", Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*shareLinksOutput, error) {
			list, err := s.shares.List(ctx, v, in.ID)
			out := &shareLinksOutput{}
			out.Body.Links = make([]shareLinkBody, len(list))
			for i, l := range list {
				out.Body.Links[i] = toShare(l, "")
			}
			return out, err
		})
	secured(s, huma.Operation{OperationID: "create-share-link", Method: http.MethodPost, Path: "/entries/{id}/share-links", Tags: shares,
		Summary: "Seite öffentlich freigeben", DefaultStatus: http.StatusCreated, Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *createShareInput) (*shareLinkOutput, error) {
			l, token, err := s.shares.Create(ctx, v, in.ID, in.Body.ExpiresAt)
			return &shareLinkOutput{toShare(l, token)}, err
		})
	secured(s, huma.Operation{OperationID: "delete-share-link", Method: http.MethodDelete, Path: "/share-links/{id}", Tags: shares,
		Summary: "Freigabe beenden", DefaultStatus: http.StatusNoContent, Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*struct{}, error) {
			return nil, s.shares.Delete(ctx, v, in.ID)
		})

	public(s, huma.Operation{OperationID: "get-shared-page", Method: http.MethodGet, Path: "/share/{token}", Tags: shares,
		Summary: "Freigegebene Seite ohne Anmeldung lesen", Errors: []int{404}},
		func(ctx context.Context, in *SharePath) (*sharedPageOutput, error) {
			id, v, err := s.shares.Resolve(ctx, in.Token)
			if err != nil {
				return nil, err
			}
			e, err := s.nodes.Entry(ctx, v, id)
			if err != nil {
				return nil, err
			}
			// Ohne Linkziele: Verknüpfte Einträge erscheinen nur mit dem Titel, der im Text steht.
			html, err := content.HTML(e.Body, content.Context{Snippets: e.Snippets, FileBase: prefix + "/share/" + in.Token + "/files/"})
			out := &sharedPageOutput{Robots: "noindex"}
			out.Body.Title, out.Body.HTML, out.Body.UpdatedAt = e.Title, html, e.UpdatedAt
			return out, err
		})
	public(s, huma.Operation{OperationID: "get-shared-file", Method: http.MethodGet, Path: "/share/{token}/files/{id}", Tags: shares,
		Summary: "In der freigegebenen Seite eingebundene Datei", Errors: []int{404}},
		func(ctx context.Context, in *sharedFileInput) (*huma.StreamResponse, error) {
			nodeID, _, err := s.shares.Resolve(ctx, in.Token)
			if err != nil {
				return nil, err
			}
			c, err := s.files.OpenShared(ctx, nodeID, in.ID)
			if err != nil {
				return nil, err
			}
			return &huma.StreamResponse{Body: func(hc huma.Context) {
				defer c.Close()
				r, w := humachi.Unwrap(hc)
				w.Header().Set("X-Robots-Tag", "noindex")
				s.deliver(w, r, c, false)
			}}, nil
		})
}
