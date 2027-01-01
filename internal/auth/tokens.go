package auth

import (
	"context"
	"crypto/rand"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"racklore/internal/problem"
)

// TokenPrefix macht API-Tokens für Scanner erkennbar, die nach versehentlich veröffentlichten Zugangsdaten suchen.
const TokenPrefix = "rlk_"

const (
	maxTokens     = 50
	touchInterval = 5 * time.Minute // so oft wird "zuletzt benutzt" höchstens geschrieben
)

type APIToken struct {
	ID        string
	UserID    string
	Name      string
	ReadOnly  bool
	CreatedAt time.Time
	ExpiresAt time.Time // Nullwert: unbegrenzt
	LastUsed  time.Time // Nullwert: nie
}

type TokenStore interface {
	InsertAPIToken(ctx context.Context, t APIToken, hash []byte) error
	APITokens(ctx context.Context, userID string) ([]APIToken, error)
	APIToken(ctx context.Context, hash []byte) (APIToken, error)
	TouchAPIToken(ctx context.Context, id string, at time.Time) error
	DeleteAPIToken(ctx context.Context, userID, id string) error
}

// CreateToken liefert das Token im Klartext. Danach ist nur noch sein Hash bekannt.
func (s *Service) CreateToken(ctx context.Context, u User, name string, readOnly bool, expires time.Time) (APIToken, string, error) {
	name = strings.Join(strings.Fields(name), " ")
	now := s.now()
	var bad problem.Validation
	if name == "" {
		bad.Add("name", "required")
	} else if utf8.RuneCountInString(name) > 100 {
		bad.Add("name", "too_long")
	}
	if !expires.IsZero() && !expires.After(now) {
		bad.Add("expiresAt", "in_past")
	}
	if err := bad.Err(); err != nil {
		return APIToken{}, "", err
	}
	existing, err := s.store.APITokens(ctx, u.ID)
	if err != nil {
		return APIToken{}, "", err
	}
	if len(existing) >= maxTokens {
		return APIToken{}, "", problem.Invalid("name", "too_many")
	}
	plain := TokenPrefix + rand.Text()
	t := APIToken{ID: uuid.NewV7().String(), UserID: u.ID, Name: name, ReadOnly: readOnly, CreatedAt: now, ExpiresAt: expires}
	if err := s.store.InsertAPIToken(ctx, t, tokenHash(plain)); err != nil {
		return APIToken{}, "", err
	}
	return t, plain, s.store.AuditAuth(ctx, u.ID, "token.create", t.ID, map[string]any{"name": name, "readOnly": readOnly})
}

func (s *Service) Tokens(ctx context.Context, u User) ([]APIToken, error) {
	return s.store.APITokens(ctx, u.ID)
}

func (s *Service) DeleteToken(ctx context.Context, u User, id string) error {
	if err := s.store.DeleteAPIToken(ctx, u.ID, id); err != nil {
		return err
	}
	return s.store.AuditAuth(ctx, u.ID, "token.delete", id, nil)
}

// AuthenticateToken liefert Benutzer und Token oder problem.ErrNotFound.
func (s *Service) AuthenticateToken(ctx context.Context, plain string) (User, APIToken, error) {
	if !strings.HasPrefix(plain, TokenPrefix) {
		return User{}, APIToken{}, problem.ErrNotFound
	}
	t, err := s.store.APIToken(ctx, tokenHash(plain))
	if err != nil {
		return User{}, APIToken{}, err
	}
	now := s.now()
	if !t.ExpiresAt.IsZero() && !now.Before(t.ExpiresAt) {
		return User{}, APIToken{}, problem.ErrNotFound
	}
	u, err := s.store.UserByID(ctx, t.UserID)
	if err != nil {
		return User{}, APIToken{}, err
	}
	if u.Disabled {
		return User{}, APIToken{}, problem.ErrNotFound
	}
	if now.Sub(t.LastUsed) > touchInterval {
		if err := s.store.TouchAPIToken(ctx, t.ID, now); err != nil {
			return User{}, APIToken{}, err
		}
	}
	return u, t, nil
}
