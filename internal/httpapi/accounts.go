package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"racklore/internal/access"
	"racklore/internal/auth"
)

type accountBody struct {
	UserBody
	Disabled  bool      `json:"disabled"`
	Roles     []string  `json:"roles" nullable:"false" doc:"Rollen-IDs"`
	Providers []string  `json:"providers" nullable:"false" doc:"verknüpfte externe Anmeldungen"`
	MFA       bool      `json:"mfa"`
	CreatedAt time.Time `json:"createdAt"`
}

type accountsOutput struct {
	Body struct {
		Users []accountBody `json:"users" nullable:"false"`
	}
}

type createUserInput struct {
	Body struct {
		Username    string   `json:"username" maxLength:"64"`
		DisplayName string   `json:"displayName" maxLength:"100"`
		Password    string   `json:"password" maxLength:"256"`
		Roles       []string `json:"roles" nullable:"false" maxItems:"100"`
	}
}

type updateUserInput struct {
	NodePath
	Body struct {
		DisplayName string   `json:"displayName" maxLength:"100"`
		Disabled    bool     `json:"disabled"`
		Roles       []string `json:"roles" nullable:"false" maxItems:"100"`
	}
}

type resetPasswordInput struct {
	NodePath
	Body struct {
		Password string `json:"password" maxLength:"256"`
	}
}

type roleBody struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Admin   bool   `json:"admin" doc:"darf alles"`
	Builtin bool   `json:"builtin"`
	Users   int    `json:"users"`
}

type rolesOutput struct {
	Body struct {
		Roles []roleBody `json:"roles" nullable:"false"`
	}
}

type roleOutput struct{ Body roleBody }

type RoleName struct {
	Name string `json:"name" maxLength:"100"`
}

type createRoleInput struct{ Body RoleName }

type RolePath struct {
	ID string `path:"id" maxLength:"64"`
}

type renameRoleInput struct {
	RolePath
	Body RoleName
}

type tokenBody struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	ReadOnly  bool       `json:"readOnly"`
	CreatedAt time.Time  `json:"createdAt"`
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
	LastUsed  *time.Time `json:"lastUsed,omitempty"`
	Token     string     `json:"token,omitempty" doc:"nur direkt nach dem Anlegen"`
}

type tokensOutput struct {
	Body struct {
		Tokens []tokenBody `json:"tokens" nullable:"false"`
	}
}

type tokenOutput struct{ Body tokenBody }

type createTokenInput struct {
	Body struct {
		Name      string     `json:"name" maxLength:"200"`
		ReadOnly  bool       `json:"readOnly"`
		ExpiresAt *time.Time `json:"expiresAt,omitempty" doc:"ohne Angabe unbegrenzt"`
	}
}

type mfaStatusOutput struct {
	Body struct {
		Enabled  bool `json:"enabled"`
		Recovery int  `json:"recovery" doc:"übrige Wiederherstellungscodes"`
	}
}

type beginMFAInput struct {
	Body struct {
		Password string `json:"password" maxLength:"256"`
	}
}

type beginMFAOutput struct {
	Body struct {
		Secret string `json:"secret"`
		URL    string `json:"url"`
		QR     string `json:"qr" doc:"PNG als data:-Adresse"`
	}
}

type mfaCodeInput struct {
	Body struct {
		Code string `json:"code" maxLength:"40"`
	}
}

type recoveryOutput struct {
	Body struct {
		Codes []string `json:"codes" nullable:"false" doc:"jeder gilt einmal und wird nur jetzt gezeigt"`
	}
}

func optional(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func toToken(t auth.APIToken, plain string) tokenBody {
	return tokenBody{ID: t.ID, Name: t.Name, ReadOnly: t.ReadOnly, CreatedAt: t.CreatedAt,
		ExpiresAt: optional(t.ExpiresAt), LastUsed: optional(t.LastUsed), Token: plain}
}

func (s *Server) registerAccounts() {
	admin, me := []string{"admin"}, []string{"me"}

	personal(s, huma.Operation{OperationID: "list-users", Method: http.MethodGet, Path: "/users", Tags: admin, Summary: "Benutzer auflisten"},
		func(ctx context.Context, v access.Viewer, _ *struct{}) (*accountsOutput, error) {
			accounts, err := s.auth.Accounts(ctx, v)
			if err != nil {
				return nil, err
			}
			out := &accountsOutput{}
			out.Body.Users = make([]accountBody, len(accounts))
			for i, a := range accounts {
				out.Body.Users[i] = accountBody{UserBody: toUser(a.User), Disabled: a.Disabled, Roles: a.Roles,
					Providers: a.Providers, MFA: a.MFA, CreatedAt: a.CreatedAt}
			}
			return out, nil
		})
	personal(s, huma.Operation{OperationID: "create-user", Method: http.MethodPost, Path: "/users", Tags: admin, Summary: "Benutzer anlegen",
		DefaultStatus: http.StatusCreated},
		func(ctx context.Context, v access.Viewer, in *createUserInput) (*userOutput, error) {
			b := in.Body
			u, err := s.auth.CreateAccount(ctx, v, auth.NewUser{Username: b.Username, DisplayName: b.DisplayName, Password: b.Password}, b.Roles)
			return &userOutput{toUser(u)}, err
		})
	personal(s, huma.Operation{OperationID: "update-user", Method: http.MethodPut, Path: "/users/{id}", Tags: admin,
		Summary: "Name, Rollen und Sperre ändern; 409, wenn kein Administrator übrig bliebe", DefaultStatus: http.StatusNoContent, Errors: []int{404, 409}},
		func(ctx context.Context, v access.Viewer, in *updateUserInput) (*struct{}, error) {
			return nil, s.auth.UpdateAccount(ctx, v, in.ID, in.Body.DisplayName, in.Body.Disabled, in.Body.Roles)
		})
	personal(s, huma.Operation{OperationID: "delete-user", Method: http.MethodDelete, Path: "/users/{id}", Tags: admin,
		Summary: "Benutzer endgültig löschen, Inhalte bleiben", DefaultStatus: http.StatusNoContent, Errors: []int{404, 409}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*struct{}, error) {
			return nil, s.auth.DeleteAccount(ctx, v, in.ID)
		})
	personal(s, huma.Operation{OperationID: "reset-user-password", Method: http.MethodPost, Path: "/users/{id}/password", Tags: admin,
		Summary: "Neues Passwort setzen, alle Sitzungen und API-Tokens beenden", DefaultStatus: http.StatusNoContent, Errors: []int{404}},
		func(ctx context.Context, v access.Viewer, in *resetPasswordInput) (*struct{}, error) {
			return nil, s.auth.ResetPassword(ctx, v, in.ID, in.Body.Password)
		})
	personal(s, huma.Operation{OperationID: "reset-user-mfa", Method: http.MethodDelete, Path: "/users/{id}/totp", Tags: admin,
		Summary: "Zweiten Faktor entfernen", DefaultStatus: http.StatusNoContent, Errors: []int{404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*struct{}, error) {
			return nil, s.auth.ResetMFA(ctx, v, in.ID)
		})

	secured(s, huma.Operation{OperationID: "list-roles", Method: http.MethodGet, Path: "/roles", Tags: admin, Summary: "Rollen auflisten"},
		func(ctx context.Context, v access.Viewer, _ *struct{}) (*rolesOutput, error) {
			roles, err := s.auth.Roles(ctx, v)
			if err != nil {
				return nil, err
			}
			out := &rolesOutput{}
			out.Body.Roles = make([]roleBody, len(roles))
			for i, r := range roles {
				out.Body.Roles[i] = roleBody(r)
			}
			return out, nil
		})
	personal(s, huma.Operation{OperationID: "create-role", Method: http.MethodPost, Path: "/roles", Tags: admin, Summary: "Rolle anlegen",
		DefaultStatus: http.StatusCreated},
		func(ctx context.Context, v access.Viewer, in *createRoleInput) (*roleOutput, error) {
			r, err := s.auth.CreateRole(ctx, v, in.Body.Name)
			return &roleOutput{roleBody(r)}, err
		})
	personal(s, huma.Operation{OperationID: "rename-role", Method: http.MethodPut, Path: "/roles/{id}", Tags: admin, Summary: "Rolle umbenennen",
		DefaultStatus: http.StatusNoContent, Errors: []int{404}},
		func(ctx context.Context, v access.Viewer, in *renameRoleInput) (*struct{}, error) {
			return nil, s.auth.RenameRole(ctx, v, in.ID, in.Body.Name)
		})
	personal(s, huma.Operation{OperationID: "delete-role", Method: http.MethodDelete, Path: "/roles/{id}", Tags: admin,
		Summary: "Nicht vergebene Rolle löschen", DefaultStatus: http.StatusNoContent, Errors: []int{404, 409}},
		func(ctx context.Context, v access.Viewer, in *RolePath) (*struct{}, error) {
			return nil, s.auth.DeleteRole(ctx, v, in.ID)
		})

	personal(s, huma.Operation{OperationID: "list-tokens", Method: http.MethodGet, Path: "/tokens", Tags: me, Summary: "Eigene API-Tokens"},
		func(ctx context.Context, _ access.Viewer, _ *struct{}) (*tokensOutput, error) {
			tokens, err := s.auth.Tokens(ctx, *requestFrom(ctx).user)
			if err != nil {
				return nil, err
			}
			out := &tokensOutput{}
			out.Body.Tokens = make([]tokenBody, len(tokens))
			for i, t := range tokens {
				out.Body.Tokens[i] = toToken(t, "")
			}
			return out, nil
		})
	personal(s, huma.Operation{OperationID: "create-token", Method: http.MethodPost, Path: "/tokens", Tags: me,
		Summary: "API-Token mit den eigenen Rechten anlegen", DefaultStatus: http.StatusCreated},
		func(ctx context.Context, _ access.Viewer, in *createTokenInput) (*tokenOutput, error) {
			var expires time.Time
			if in.Body.ExpiresAt != nil {
				expires = *in.Body.ExpiresAt
			}
			t, plain, err := s.auth.CreateToken(ctx, *requestFrom(ctx).user, in.Body.Name, in.Body.ReadOnly, expires)
			return &tokenOutput{toToken(t, plain)}, err
		})
	personal(s, huma.Operation{OperationID: "delete-token", Method: http.MethodDelete, Path: "/tokens/{id}", Tags: me, Summary: "API-Token widerrufen",
		DefaultStatus: http.StatusNoContent, Errors: []int{404}},
		func(ctx context.Context, _ access.Viewer, in *NodePath) (*struct{}, error) {
			return nil, s.auth.DeleteToken(ctx, *requestFrom(ctx).user, in.ID)
		})

	personal(s, huma.Operation{OperationID: "get-mfa", Method: http.MethodGet, Path: "/me/totp", Tags: me, Summary: "Stand des zweiten Faktors"},
		func(ctx context.Context, _ access.Viewer, _ *struct{}) (*mfaStatusOutput, error) {
			status, err := s.auth.MFAStatus(ctx, *requestFrom(ctx).user)
			out := &mfaStatusOutput{}
			out.Body.Enabled, out.Body.Recovery = status.Enabled, status.Recovery
			return out, err
		})
	personal(s, huma.Operation{OperationID: "begin-mfa", Method: http.MethodPost, Path: "/me/totp", Tags: me,
		Summary: "Zweiten Faktor vorbereiten", Errors: []int{409, 429}},
		func(ctx context.Context, _ access.Viewer, in *beginMFAInput) (*beginMFAOutput, error) {
			e, err := s.auth.BeginMFA(ctx, *requestFrom(ctx).user, in.Body.Password)
			out := &beginMFAOutput{}
			out.Body.Secret, out.Body.URL, out.Body.QR = e.Secret, e.URL, e.QR
			return out, err
		})
	personal(s, huma.Operation{OperationID: "confirm-mfa", Method: http.MethodPost, Path: "/me/totp/confirm", Tags: me,
		Summary: "Zweiten Faktor einschalten", Errors: []int{404, 409, 429}},
		func(ctx context.Context, _ access.Viewer, in *mfaCodeInput) (*recoveryOutput, error) {
			info := requestFrom(ctx)
			codes, err := s.auth.ConfirmMFA(ctx, *info.user, info.token, in.Body.Code)
			out := &recoveryOutput{}
			out.Body.Codes = codes
			return out, err
		})
	personal(s, huma.Operation{OperationID: "disable-mfa", Method: http.MethodPost, Path: "/me/totp/disable", Tags: me,
		Summary: "Zweiten Faktor ausschalten", DefaultStatus: http.StatusNoContent, Errors: []int{429}},
		func(ctx context.Context, _ access.Viewer, in *mfaCodeInput) (*struct{}, error) {
			return nil, s.auth.DisableMFA(ctx, *requestFrom(ctx).user, in.Body.Code)
		})
}
