package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"racklore/internal/access"
	"racklore/internal/auth"
)

type UserBody struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Admin       bool   `json:"admin"`
	Local       bool   `json:"local" doc:"hat ein lokales Passwort"`
}

type userOutput struct{ Body UserBody }

type loginResult struct {
	User      *UserBody `json:"user,omitempty"`
	Challenge string    `json:"challenge,omitempty" doc:"zweiter Faktor nötig, weiter mit /auth/totp"`
}

type sessionOutput struct {
	SetCookie []http.Cookie `header:"Set-Cookie"`
	Body      loginResult
}

type codeInput struct {
	Body struct {
		Challenge string `json:"challenge" maxLength:"64"`
		Code      string `json:"code" maxLength:"40" doc:"Code der App oder Wiederherstellungscode"`
	}
}

type cookieOutput struct {
	SetCookie http.Cookie `header:"Set-Cookie"`
}

type setupStatus struct {
	Body struct {
		Needed bool `json:"needed"`
	}
}

type setupInput struct {
	Body struct {
		Token       string `json:"token" maxLength:"64" doc:"steht beim ersten Start im Server-Log"`
		Username    string `json:"username" maxLength:"64"`
		DisplayName string `json:"displayName" maxLength:"100"`
		Password    string `json:"password" maxLength:"256"`
	}
}

type loginInput struct {
	Body struct {
		Username string `json:"username" maxLength:"64"`
		Password string `json:"password" maxLength:"256"`
	}
}

type passwordInput struct {
	Body struct {
		Current      string `json:"current" maxLength:"256"`
		Next         string `json:"next" maxLength:"256"`
		RevokeTokens bool   `json:"revokeTokens,omitempty" doc:"auch alle eigenen API-Tokens widerrufen"`
	}
}

func toUser(u auth.User) UserBody {
	return UserBody{ID: u.ID, Username: u.Username, DisplayName: u.DisplayName, Admin: u.Admin, Local: u.Hash != ""}
}

func (s *Server) registerAuth() {
	public(s, huma.Operation{OperationID: "get-setup", Method: http.MethodGet, Path: "/setup", Tags: []string{"auth"},
		Summary: "Ist die Ersteinrichtung offen?"},
		func(context.Context, *struct{}) (*setupStatus, error) {
			out := &setupStatus{}
			out.Body.Needed = s.auth.SetupToken() != ""
			return out, nil
		})

	public(s, huma.Operation{OperationID: "complete-setup", Method: http.MethodPost, Path: "/setup", Tags: []string{"auth"},
		Summary: "Ersten Administrator anlegen und anmelden", Errors: []int{403, 409, 429}},
		func(ctx context.Context, in *setupInput) (*sessionOutput, error) {
			b := in.Body
			if _, err := s.auth.Setup(ctx, requestFrom(ctx).ip, b.Token,
				auth.NewUser{Username: b.Username, DisplayName: b.DisplayName, Password: b.Password}); err != nil {
				return nil, err
			}
			// Das Konto steht schon. An der Karte auf der Übersicht soll die Einrichtung nicht mehr scheitern.
			if err := s.onboarding.Begin(ctx); err != nil {
				s.log.Error("erste schritte lassen sich nicht einblenden", "fehler", err)
			}
			return s.login(ctx, b.Username, b.Password)
		})

	public(s, huma.Operation{OperationID: "login", Method: http.MethodPost, Path: "/auth/login", Tags: []string{"auth"},
		Summary: "Anmelden", Errors: []int{401, 429}},
		func(ctx context.Context, in *loginInput) (*sessionOutput, error) {
			return s.login(ctx, in.Body.Username, in.Body.Password)
		})

	public(s, huma.Operation{OperationID: "complete-login", Method: http.MethodPost, Path: "/auth/totp", Tags: []string{"auth"},
		Summary: "Anmeldung mit zweitem Faktor abschließen", Errors: []int{401, 429}},
		func(ctx context.Context, in *codeInput) (*sessionOutput, error) {
			info := requestFrom(ctx)
			l, err := s.auth.CompleteMFA(ctx, info.ip, in.Body.Challenge, in.Body.Code)
			return toSession(info, l), err
		})

	public(s, huma.Operation{OperationID: "logout", Method: http.MethodPost, Path: "/auth/logout", Tags: []string{"auth"},
		Summary: "Abmelden", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, _ *struct{}) (*cookieOutput, error) {
			info := requestFrom(ctx)
			if info.token != "" {
				if err := s.auth.Logout(ctx, info.token); err != nil {
					return nil, err
				}
			}
			return &cookieOutput{*newCookie(info, "", time.Unix(1, 0))}, nil
		})

	secured(s, huma.Operation{OperationID: "get-me", Method: http.MethodGet, Path: "/me", Tags: []string{"auth"},
		Summary: "Angemeldeter Benutzer"},
		func(ctx context.Context, _ access.Viewer, _ *struct{}) (*userOutput, error) {
			return &userOutput{toUser(*requestFrom(ctx).user)}, nil
		})

	personal(s, huma.Operation{OperationID: "change-password", Method: http.MethodPost, Path: "/me/password", Tags: []string{"auth"},
		Summary: "Eigenes Passwort ändern und andere Sitzungen beenden", DefaultStatus: http.StatusNoContent, Errors: []int{429}},
		func(ctx context.Context, _ access.Viewer, in *passwordInput) (*struct{}, error) {
			info := requestFrom(ctx)
			return nil, s.auth.ChangePassword(ctx, *info.user, info.token, in.Body.Current, in.Body.Next, in.Body.RevokeTokens)
		})
}

func (s *Server) login(ctx context.Context, username, password string) (*sessionOutput, error) {
	info := requestFrom(ctx)
	l, err := s.auth.Login(ctx, info.ip, username, password)
	return toSession(info, l), err
}

func toSession(info request, l auth.Login) *sessionOutput {
	if l.Challenge != "" {
		return &sessionOutput{Body: loginResult{Challenge: l.Challenge}}
	}
	u := toUser(l.User)
	return &sessionOutput{SetCookie: []http.Cookie{*newCookie(info, l.Token, l.Expires)}, Body: loginResult{User: &u}}
}
