package auth

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"racklore/internal/access"
	"racklore/internal/problem"
)

// Account ist ein Benutzer aus Sicht der Verwaltung.
type Account struct {
	User
	Roles     []string // Rollen-IDs
	Providers []string // verknüpfte externe Anmeldungen
	MFA       bool
	CreatedAt time.Time
}

type Role struct {
	ID      string
	Name    string
	Admin   bool
	Builtin bool
	Users   int
}

// AccountStore sind die Zugriffe der Benutzerverwaltung.
type AccountStore interface {
	Accounts(ctx context.Context) ([]Account, error)
	// UpdateAccount scheitert mit problem.ErrLastAdmin, wenn danach kein aktiver Administrator übrig wäre,
	// und beendet beim Sperren alle Sitzungen.
	UpdateAccount(ctx context.Context, id, displayName string, disabled bool, roles []string) error
	DeleteUser(ctx context.Context, id string) error
	Roles(ctx context.Context) ([]Role, error)
	InsertRole(ctx context.Context, r Role) error
	RenameRole(ctx context.Context, id, name string) error
	DeleteRole(ctx context.Context, id string) error
}

func adminOnly(v access.Viewer) error {
	if !v.IsAdmin() {
		return problem.ErrForbidden
	}
	return nil
}

func (s *Service) Accounts(ctx context.Context, v access.Viewer) ([]Account, error) {
	if err := adminOnly(v); err != nil {
		return nil, err
	}
	return s.store.Accounts(ctx)
}

func (s *Service) CreateAccount(ctx context.Context, v access.Viewer, nu NewUser, roles []string) (User, error) {
	if err := adminOnly(v); err != nil {
		return User{}, err
	}
	u, err := s.createUser(ctx, nu, roles, false)
	if err != nil {
		return User{}, err
	}
	return u, s.store.AuditAuth(ctx, v.UserID(), "user.create", u.ID, map[string]any{"username": u.Username, "roles": roles})
}

func (s *Service) UpdateAccount(ctx context.Context, v access.Viewer, id, displayName string, disabled bool, roles []string) error {
	if err := adminOnly(v); err != nil {
		return err
	}
	displayName = strings.TrimSpace(displayName)
	if displayName == "" {
		return problem.Invalid("displayName", "required")
	}
	if utf8.RuneCountInString(displayName) > 100 {
		return problem.Invalid("displayName", "too_long")
	}
	if err := s.store.UpdateAccount(ctx, id, displayName, disabled, roles); err != nil {
		return err
	}
	return s.store.AuditAuth(ctx, v.UserID(), "user.update", id, map[string]any{"disabled": disabled, "roles": roles})
}

// ResetPassword setzt ein neues Passwort und beendet alle Sitzungen und API-Tokens des Benutzers: Oft ist der Anlass ein fremder Zugriff.
func (s *Service) ResetPassword(ctx context.Context, v access.Viewer, id, password string) error {
	if err := adminOnly(v); err != nil {
		return err
	}
	if _, err := s.store.UserByID(ctx, id); err != nil {
		return err
	}
	if code := checkPassword(password); code != "" {
		return problem.Invalid("password", code)
	}
	hash, err := s.hash.hash(ctx, password)
	if err != nil {
		return err
	}
	if err := s.store.SetPassword(ctx, id, hash, []byte{}, true); err != nil {
		return err
	}
	return s.store.AuditAuth(ctx, v.UserID(), "user.password", id, nil)
}

// ResetMFA hilft, wenn jemand Gerät und Wiederherstellungscodes verloren hat.
func (s *Service) ResetMFA(ctx context.Context, v access.Viewer, id string) error {
	if err := adminOnly(v); err != nil {
		return err
	}
	if err := s.store.DeleteTOTP(ctx, id); err != nil {
		return err
	}
	return s.store.AuditAuth(ctx, v.UserID(), "user.mfa_reset", id, nil)
}

func (s *Service) DeleteAccount(ctx context.Context, v access.Viewer, id string) error {
	if err := adminOnly(v); err != nil {
		return err
	}
	if id == v.UserID() {
		return problem.ErrForbidden
	}
	u, err := s.store.UserByID(ctx, id)
	if err != nil {
		return err
	}
	if err := s.store.DeleteUser(ctx, id); err != nil {
		return err
	}
	return s.store.AuditAuth(ctx, v.UserID(), "user.delete", id, map[string]any{"username": u.Username})
}

// Roles dürfen alle Angemeldeten sehen, die irgendwo Rechte vergeben können; Namen von Rollen sind nicht vertraulich.
func (s *Service) Roles(ctx context.Context, _ access.Viewer) ([]Role, error) {
	return s.store.Roles(ctx)
}

func (s *Service) CreateRole(ctx context.Context, v access.Viewer, name string) (Role, error) {
	if err := adminOnly(v); err != nil {
		return Role{}, err
	}
	name, err := roleName(name)
	if err != nil {
		return Role{}, err
	}
	r := Role{ID: uuid.NewV7().String(), Name: name}
	if err := s.store.InsertRole(ctx, r); err != nil {
		return Role{}, err
	}
	return r, s.store.AuditAuth(ctx, v.UserID(), "role.create", r.ID, map[string]any{"name": name})
}

func (s *Service) RenameRole(ctx context.Context, v access.Viewer, id, name string) error {
	if err := adminOnly(v); err != nil {
		return err
	}
	name, err := roleName(name)
	if err != nil {
		return err
	}
	if err := s.store.RenameRole(ctx, id, name); err != nil {
		return err
	}
	return s.store.AuditAuth(ctx, v.UserID(), "role.rename", id, map[string]any{"name": name})
}

func (s *Service) DeleteRole(ctx context.Context, v access.Viewer, id string) error {
	if err := adminOnly(v); err != nil {
		return err
	}
	if err := s.store.DeleteRole(ctx, id); err != nil {
		return err
	}
	return s.store.AuditAuth(ctx, v.UserID(), "role.delete", id, nil)
}

func roleName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return "", problem.Invalid("name", "required")
	}
	if utf8.RuneCountInString(name) > 60 {
		return "", problem.Invalid("name", "too_long")
	}
	return name, nil
}
