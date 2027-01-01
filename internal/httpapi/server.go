// Package httpapi übersetzt zwischen HTTP und den Fachmodulen. Fachlogik gehört nicht hierher.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"

	"racklore/internal/access"
	"racklore/internal/audit"
	"racklore/internal/auth"
	"racklore/internal/backup"
	"racklore/internal/cable"
	"racklore/internal/config"
	"racklore/internal/discovery"
	"racklore/internal/entrytype"
	"racklore/internal/file"
	"racklore/internal/inventory"
	"racklore/internal/library"
	"racklore/internal/monitor"
	"racklore/internal/node"
	"racklore/internal/notify"
	"racklore/internal/onboarding"
	"racklore/internal/problem"
	"racklore/internal/relation"
	"racklore/internal/search"
	"racklore/internal/share"
	"racklore/internal/social"
	"racklore/internal/transfer"
	"racklore/internal/update"
	"racklore/internal/view"
)

const prefix = "/api/v1"

type Deps struct {
	Config     config.Config
	Version    string
	Log        *slog.Logger
	Auth       *auth.Service
	Access     *access.Service
	Nodes      *node.Service
	Types      *entrytype.Service
	Library    *library.Service
	Files      *file.Service
	Search     *search.Service
	Relations  *relation.Service
	Cables     *cable.Service
	Inventory  *inventory.Service
	Views      *view.Service
	Social     *social.Service
	Audit      *audit.Service
	Webhooks   *notify.Service
	Shares     *share.Service
	Transfer   *transfer.Service
	Monitor    *monitor.Service
	Backups    *backup.Auto
	Discovery  *discovery.Service
	Onboarding *onboarding.Service
	Updates    *update.Service
	App        fs.FS
	// Labels liefert die Beschriftungen der Oberfläche für "de" oder "en".
	Labels func(language string) (map[string]string, error)
	Ready  func(context.Context) error
}

type Server struct {
	cfg        config.Config
	log        *slog.Logger
	auth       *auth.Service
	access     *access.Service
	nodes      *node.Service
	types      *entrytype.Service
	library    *library.Service
	files      *file.Service
	search     *search.Service
	relations  *relation.Service
	cables     *cable.Service
	inventory  *inventory.Service
	views      *view.Service
	social     *social.Service
	audit      *audit.Service
	hooks      *notify.Service
	shares     *share.Service
	transfer   *transfer.Service
	monitor    *monitor.Service
	backups    *backup.Auto
	discovery  *discovery.Service
	onboarding *onboarding.Service
	updates    *update.Service
	version    string
	ready      func(context.Context) error
	app        fs.FS
	labels     func(string) (map[string]string, error)
	index      []byte
	csp        string
	api        huma.API
	router     chi.Router
}

func New(d Deps) (*Server, error) {
	index, err := readIndex(d.App)
	if err != nil {
		return nil, err
	}
	s := &Server{cfg: d.Config, log: d.Log, auth: d.Auth, access: d.Access, nodes: d.Nodes, types: d.Types,
		library: d.Library, search: d.Search, ready: d.Ready, files: d.Files,
		relations: d.Relations, cables: d.Cables, inventory: d.Inventory, views: d.Views,
		social: d.Social, audit: d.Audit, hooks: d.Webhooks, shares: d.Shares, transfer: d.Transfer, monitor: d.Monitor, backups: d.Backups, discovery: d.Discovery, onboarding: d.Onboarding, updates: d.Updates, version: d.Version, app: d.App, labels: d.Labels, index: index, csp: buildCSP(index)}

	csrf := http.NewCrossOriginProtection()
	if d.Config.BaseURL != "" {
		if err := csrf.AddTrustedOrigin(d.Config.BaseURL); err != nil {
			return nil, err
		}
	}
	// Der Anmeldedienst schickt den Browser mit einem Formular zurück. Statt der Herkunft schützt hier
	// die einmalige, an den Browser gebundene Anfrage.
	csrf.AddInsecureBypassPattern("POST " + samlACS)
	csrf.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeProblem(w, http.StatusForbidden)
	}))

	r := chi.NewRouter()
	r.Use(s.identify, s.logRequests, s.securityHeaders, compress, csrf.Handler)
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok\n")) })
	r.Get("/readyz", s.handleReady)
	r.Get("/api/docs", http.RedirectHandler("/api-docs", http.StatusFound).ServeHTTP)
	r.Handle("/api/*", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { writeProblem(w, http.StatusNotFound) }))
	r.NotFound(s.serveApp)

	cfg := huma.DefaultConfig("Racklore", d.Version)
	cfg.OpenAPIPath = prefix + "/openapi"
	cfg.DocsPath = "" // Die mitgelieferten Doku-Seiten laden Skripte von fremden Servern.
	cfg.SchemasPath = ""
	cfg.CreateHooks = nil // kein "$schema" in jeder Antwort
	cfg.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		"session": {Type: "apiKey", In: "cookie", Name: sessionCookie},
		"token":   {Type: "http", Scheme: "bearer"},
	}
	r.Group(func(r chi.Router) {
		r.Use(s.authenticate)
		s.api = humachi.New(r, cfg)
		s.registerAuth()
		s.registerAccounts()
		s.registerAccess()
		s.registerExternal(r)
		s.registerSocial()
		s.registerAdmin()
		s.registerTransfer()
		s.registerTypes()
		s.registerNodes()
		s.registerContent()
		s.registerSearch()
		s.registerFiles()
		s.registerRelations()
		s.registerCables()
		s.registerViews()
		s.registerHandbook()
		s.registerHomelab()
		s.registerDiscovery()
		s.registerOnboarding()
		s.registerAbout()
	})
	s.router = r
	return s, nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.router.ServeHTTP(w, r) }

// OpenAPI liefert die Beschreibung der Schnittstelle als JSON.
func (s *Server) OpenAPI() ([]byte, error) { return json.MarshalIndent(s.api.OpenAPI(), "", "  ") }

func (s *Server) handleReady(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.ready(ctx); err != nil {
		s.log.Error("nicht bereit", "fehler", err)
		http.Error(w, "nicht bereit", http.StatusServiceUnavailable)
		return
	}
	w.Write([]byte("ok\n"))
}

// public registriert einen Endpunkt ohne Anmeldung.
func public[I, O any](s *Server, op huma.Operation, fn func(context.Context, *I) (*O, error)) {
	op.Path = prefix + op.Path
	huma.Register(s.api, op, func(ctx context.Context, in *I) (*O, error) {
		out, err := fn(ctx, in)
		return out, s.translate(ctx, err)
	})
}

const sessionOnly = "sessionOnly"

// personal registriert einen Endpunkt, der Konten oder Zugangsdaten betrifft. API-Tokens erreichen ihn nicht:
// Ein entwendetes Token soll sich nicht selbst verlängern oder Rechte ausweiten können.
func personal[I, O any](s *Server, op huma.Operation, fn func(context.Context, access.Viewer, *I) (*O, error)) {
	op.Metadata = map[string]any{sessionOnly: true}
	op.Errors = append(op.Errors, http.StatusForbidden)
	secured(s, op, fn)
}

// secured registriert einen Endpunkt, der eine Anmeldung verlangt. Handler erhalten
// den Viewer als Parameter und können die Rechteprüfung so nicht übersehen.
func secured[I, O any](s *Server, op huma.Operation, fn func(context.Context, access.Viewer, *I) (*O, error)) {
	op.Security = []map[string][]string{{"session": {}}, {"token": {}}}
	if op.Metadata[sessionOnly] == true {
		op.Security = op.Security[:1]
	}
	op.Errors = append(op.Errors, http.StatusUnauthorized)
	// Die Anmeldung wird vor dem Einlesen des Inhalts geprüft.
	op.Middlewares = append(op.Middlewares, func(ctx huma.Context, next func(huma.Context)) {
		info, status, code := requestFrom(ctx.Context()), 0, ""
		switch {
		case info.user == nil:
			status, code = http.StatusUnauthorized, "login_required"
		case info.api != nil && op.Metadata[sessionOnly] == true:
			status, code = http.StatusForbidden, "session_required"
		case info.api != nil && info.api.ReadOnly && op.Method != http.MethodGet:
			status, code = http.StatusForbidden, "token_read_only"
		}
		if status == 0 {
			next(ctx)
			return
		}
		if err := huma.WriteErr(s.api, ctx, status, code); err != nil {
			s.log.Warn("antwort schreiben", "fehler", err)
		}
	})
	public(s, op, func(ctx context.Context, in *I) (*O, error) {
		v, err := s.access.Viewer(ctx, requestFrom(ctx).user.ID)
		if err != nil {
			return nil, err
		}
		return fn(ctx, v, in)
	})
}

// translate bildet Fachfehler auf HTTP ab. Unerwartete Fehler stehen nur im Log.
func (s *Server) translate(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	var (
		status     huma.StatusError
		validation problem.Validation
		limited    auth.RateLimitError
	)
	switch {
	case errors.As(err, &status):
		return err
	case errors.As(err, &validation):
		details := make([]error, len(validation))
		for i, f := range validation {
			details[i] = &huma.ErrorDetail{Location: f.Path, Message: f.Code}
		}
		return huma.Error422UnprocessableEntity("validation", details...)
	case errors.As(err, &limited):
		return huma.ErrorWithHeaders(huma.Error429TooManyRequests("rate_limited"),
			http.Header{"Retry-After": {strconv.Itoa(int(limited.RetryAfter.Seconds()) + 1)}})
	case errors.Is(err, problem.ErrNotFound):
		return huma.Error404NotFound("not_found")
	case errors.Is(err, problem.ErrForbidden):
		return huma.Error403Forbidden("forbidden")
	case errors.Is(err, problem.ErrConflict):
		return huma.Error409Conflict("revision_conflict")
	case errors.Is(err, problem.ErrLastAdmin):
		return huma.Error409Conflict("last_admin")
	case errors.Is(err, problem.ErrInUse):
		return huma.Error409Conflict("in_use")
	case errors.Is(err, problem.ErrTooLarge):
		return huma.NewError(http.StatusRequestEntityTooLarge, "too_large")
	case errors.Is(err, problem.ErrStorageFull):
		s.log.ErrorContext(ctx, "speicher voll", "fehler", err)
		return huma.NewError(http.StatusInsufficientStorage, "storage_full")
	case errors.Is(err, problem.ErrNotEmpty):
		return huma.Error409Conflict("not_empty")
	case errors.As(err, new(transfer.SourceError)):
		var source transfer.SourceError
		errors.As(err, &source)
		return huma.Error422UnprocessableEntity("source_" + source.Code)
	case errors.Is(err, transfer.ErrBusy):
		return huma.Error409Conflict("import_running")
	case errors.Is(err, backup.ErrRunning):
		return huma.Error409Conflict("backup_running")
	case errors.Is(err, transfer.ErrPDF):
		return huma.NewError(http.StatusBadGateway, "pdf_failed")
	case errors.Is(err, problem.ErrParentDeleted):
		return huma.Error409Conflict("parent_deleted")
	case errors.Is(err, problem.ErrCycle):
		return huma.Error409Conflict("cycle")
	case errors.Is(err, auth.ErrCredentials):
		return huma.Error401Unauthorized("credentials")
	case errors.Is(err, auth.ErrChallenge):
		return huma.Error401Unauthorized("challenge_expired")
	case errors.Is(err, auth.ErrCode):
		return huma.Error401Unauthorized("wrong_code")
	case errors.Is(err, auth.ErrProvider):
		return huma.Error502BadGateway("provider")
	case errors.Is(err, auth.ErrAccountExists):
		return huma.Error409Conflict("account_exists")
	case errors.Is(err, auth.ErrAlreadyLinked):
		return huma.Error409Conflict("already_linked")
	case errors.Is(err, auth.ErrLastCredential):
		return huma.Error409Conflict("last_credential")
	case errors.Is(err, auth.ErrNoAccount):
		return huma.Error403Forbidden("no_account")
	case errors.Is(err, auth.ErrSetupToken):
		return huma.Error403Forbidden("setup_token")
	case errors.Is(err, auth.ErrSetupDone):
		return huma.Error409Conflict("setup_done")
	case errors.Is(err, context.Canceled):
		return huma.NewError(499, "canceled")
	}
	s.log.ErrorContext(ctx, "anfrage fehlgeschlagen", "fehler", err)
	return huma.Error500InternalServerError("internal")
}

func writeProblem(w http.ResponseWriter, status int) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(huma.ErrorModel{Status: status, Title: http.StatusText(status)})
}
