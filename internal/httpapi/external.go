package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"

	"racklore/internal/access"
	"racklore/internal/auth"
	"racklore/internal/problem"
)

const (
	flowCookie     = "racklore_flow"
	flowCookiePath = prefix + "/auth/"
	samlACS        = prefix + "/auth/saml/acs"
	maxSAMLForm    = 2 << 20
)

type providersOutput struct {
	Body struct {
		OIDC string `json:"oidc" doc:"Beschriftung, leer = ausgeschaltet"`
		SAML string `json:"saml" doc:"Beschriftung, leer = ausgeschaltet"`
		LDAP bool   `json:"ldap" doc:"Anmeldung mit demselben Formular"`
	}
}

type startInput struct {
	Provider string `path:"provider" enum:"oidc,saml"`
	Body     struct {
		Next string `json:"next,omitempty" maxLength:"2000" doc:"Pfad nach der Anmeldung"`
	}
}

type linkInput struct {
	Provider string `path:"provider" enum:"oidc,saml"`
}

type startOutput struct {
	SetCookie http.Cookie `header:"Set-Cookie"`
	Body      struct {
		URL string `json:"url" doc:"dorthin muss der Browser wechseln"`
	}
}

type identitiesOutput struct {
	Body struct {
		Providers []string `json:"providers" nullable:"false"`
	}
}

type unlinkInput struct {
	Provider string `path:"provider" enum:"oidc,saml,ldap"`
}

func (s *Server) registerExternal(r chi.Router) {
	tags, me := []string{"auth"}, []string{"me"}
	public(s, huma.Operation{OperationID: "list-providers", Method: http.MethodGet, Path: "/auth/providers", Tags: tags, Summary: "Verfügbare Anmeldedienste"},
		func(context.Context, *struct{}) (*providersOutput, error) {
			out, e := &providersOutput{}, s.auth.External()
			if e.OIDC != nil {
				out.Body.OIDC = e.OIDC.Name()
			}
			if e.SAML != nil {
				out.Body.SAML = e.SAML.Name()
			}
			out.Body.LDAP = e.LDAP != nil
			return out, nil
		})
	public(s, huma.Operation{OperationID: "start-login", Method: http.MethodPost, Path: "/auth/{provider}/start", Tags: tags,
		Summary: "Anmeldung bei einem Dienst beginnen", Errors: []int{404, 429, 502}},
		func(ctx context.Context, in *startInput) (*startOutput, error) {
			return s.start(ctx, in.Provider, in.Body.Next, "")
		})

	personal(s, huma.Operation{OperationID: "list-identities", Method: http.MethodGet, Path: "/me/identities", Tags: me, Summary: "Verknüpfte Anmeldedienste"},
		func(ctx context.Context, _ access.Viewer, _ *struct{}) (*identitiesOutput, error) {
			list, err := s.auth.Identities(ctx, *requestFrom(ctx).user)
			out := &identitiesOutput{}
			out.Body.Providers = list
			return out, err
		})
	personal(s, huma.Operation{OperationID: "link-identity", Method: http.MethodPost, Path: "/me/identities/{provider}/start", Tags: me,
		Summary: "Eigenes Konto mit einem Dienst verknüpfen", Errors: []int{404, 429, 502}},
		func(ctx context.Context, _ access.Viewer, in *linkInput) (*startOutput, error) {
			return s.start(ctx, in.Provider, "/account", requestFrom(ctx).user.ID)
		})
	personal(s, huma.Operation{OperationID: "link-ldap", Method: http.MethodPost, Path: "/me/identities/ldap", Tags: me,
		Summary: "Eigenes Konto mit LDAP verknüpfen", DefaultStatus: http.StatusNoContent, Errors: []int{404, 409, 429, 502}},
		func(ctx context.Context, _ access.Viewer, in *loginInput) (*struct{}, error) {
			info := requestFrom(ctx)
			return nil, s.auth.LinkLDAP(ctx, info.ip, *info.user, in.Body.Username, in.Body.Password)
		})
	personal(s, huma.Operation{OperationID: "unlink-identity", Method: http.MethodDelete, Path: "/me/identities/{provider}", Tags: me,
		Summary: "Verknüpfung lösen", DefaultStatus: http.StatusNoContent, Errors: []int{404, 409}},
		func(ctx context.Context, _ access.Viewer, in *unlinkInput) (*struct{}, error) {
			return nil, s.auth.Unlink(ctx, *requestFrom(ctx).user, in.Provider)
		})

	// Diese Adressen ruft der Browser auf dem Rückweg vom Dienst auf. Sie antworten mit Weiterleitungen statt JSON.
	r.Get(prefix+"/auth/oidc/callback", func(w http.ResponseWriter, r *http.Request) {
		s.finishExternal(w, r, func(ctx context.Context, info request, browser string) (auth.Finished, error) {
			return s.auth.FinishOIDC(ctx, info.ip, browser, r.URL.Query())
		})
	})
	r.Post(samlACS, func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxSAMLForm)
		s.finishExternal(w, r, func(ctx context.Context, info request, browser string) (auth.Finished, error) {
			if err := r.ParseForm(); err != nil {
				return auth.Finished{}, auth.ErrFlow
			}
			return s.auth.FinishSAML(ctx, info.ip, browser, r)
		})
	})
	r.Get(prefix+"/auth/saml/metadata", func(w http.ResponseWriter, _ *http.Request) {
		provider := s.auth.External().SAML
		if provider == nil {
			writeProblem(w, http.StatusNotFound)
			return
		}
		data, err := provider.Metadata()
		if err != nil {
			s.log.Error("saml-metadaten", "fehler", err)
			writeProblem(w, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/samlmetadata+xml")
		w.Write(data)
	})
}

func (s *Server) start(ctx context.Context, provider, next, linkUser string) (*startOutput, error) {
	info := requestFrom(ctx)
	started, err := s.auth.Start(ctx, info.ip, provider, next, linkUser)
	if err != nil {
		return nil, err
	}
	out := &startOutput{SetCookie: http.Cookie{Name: flowCookie, Value: started.Browser, Path: flowCookiePath, Expires: started.Expires,
		HttpOnly: true, Secure: info.secure, SameSite: http.SameSiteLaxMode}}
	if provider == auth.ProviderSAML {
		// SAML antwortet mit einem Formular von einer fremden Seite. Nur so kommt das Cookie mit.
		out.SetCookie.SameSite, out.SetCookie.Secure = http.SameSiteNoneMode, true
	}
	out.Body.URL = started.URL
	return out, nil
}

// externalErrors sind die Meldungen, die die Oberfläche kennt. Alles andere heißt "internal".
var externalErrors = map[error]string{
	auth.ErrFlow: "flow_expired", auth.ErrProvider: "provider", auth.ErrCredentials: "credentials", auth.ErrAccountExists: "account_exists",
	auth.ErrNoAccount: "no_account", auth.ErrAlreadyLinked: "already_linked", problem.ErrNotFound: "provider",
}

func (s *Server) finishExternal(w http.ResponseWriter, r *http.Request, finish func(context.Context, request, string) (auth.Finished, error)) {
	info := requestFrom(r.Context())
	browser := ""
	if c, err := r.Cookie(flowCookie); err == nil {
		browser = c.Value
	}
	http.SetCookie(w, &http.Cookie{Name: flowCookie, Path: flowCookiePath, MaxAge: -1, Expires: time.Unix(1, 0), HttpOnly: true, Secure: info.secure})
	done, err := finish(r.Context(), info, browser)
	if err != nil {
		code := "internal"
		for known, name := range externalErrors {
			if errors.Is(err, known) {
				code = name
			}
		}
		if code == "internal" {
			s.log.Error("externe anmeldung", "fehler", err)
		}
		page := "/login"
		if info.user != nil {
			page = "/account"
		}
		http.Redirect(w, r, page+"?error="+url.QueryEscape(code), http.StatusSeeOther)
		return
	}
	if done.Login.Token != "" {
		http.SetCookie(w, newCookie(info, done.Login.Token, done.Login.Expires))
	}
	http.Redirect(w, r, done.Next, http.StatusSeeOther)
}
