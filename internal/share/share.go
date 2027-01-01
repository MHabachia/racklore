// Package share gibt einzelne Seiten über einen Link mit Ablaufdatum öffentlich frei.
package share

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"time"
	"uuid"

	"racklore/internal/access"
	"racklore/internal/node"
	"racklore/internal/problem"
)

const maxAge = 366 * 24 * time.Hour

type Link struct {
	ID        string
	NodeID    string
	Title     string
	UserID    string
	UserName  string
	CreatedAt time.Time
	ExpiresAt time.Time
}

type Tx interface {
	Node(id string) (node.Node, error)
	ShareLinks(nodeID string) ([]Link, error)
	ShareLink(id string) (Link, error)
	InsertShareLink(l Link, hash []byte) error
	DeleteShareLink(id string) error
	Audit(userID, action, subject string, detail map[string]any) error
}

type Store interface {
	ViewShares(ctx context.Context, fn func(Tx) error) error
	UpdateShares(ctx context.Context, fn func(Tx) error) error
	ShareLinkByHash(ctx context.Context, hash []byte) (Link, error)
	// ActiveUser ist false für gesperrte und gelöschte Benutzer.
	ActiveUser(ctx context.Context, id string) (bool, error)
	DeleteExpiredShareLinks(ctx context.Context, now time.Time) error
}

type Service struct {
	store  Store
	access *access.Service
	now    func() time.Time
}

func NewService(s Store, a *access.Service) *Service {
	return &Service{store: s, access: a, now: time.Now}
}

func hash(token string) []byte {
	h := sha256.Sum256([]byte("share|" + token))
	return h[:]
}

func manage(tx Tx, v access.Viewer, nodeID string) error {
	n, err := tx.Node(nodeID)
	if err != nil {
		return err
	}
	switch {
	case !v.Can(n.ScopeID, access.Read) || n.Kind != node.KindEntry:
		return problem.ErrNotFound
	case !v.Can(n.ScopeID, access.Manage):
		return problem.ErrForbidden
	}
	return nil
}

func (s *Service) List(ctx context.Context, v access.Viewer, nodeID string) (out []Link, err error) {
	err = s.store.ViewShares(ctx, func(tx Tx) error {
		if err := manage(tx, v, nodeID); err != nil {
			return err
		}
		out, err = tx.ShareLinks(nodeID)
		return err
	})
	return out, err
}

// Create liefert das Token im Klartext. Danach ist nur noch sein Hash bekannt.
func (s *Service) Create(ctx context.Context, v access.Viewer, nodeID string, expires time.Time) (l Link, token string, err error) {
	now := s.now()
	if !expires.After(now) {
		return l, "", problem.Invalid("expiresAt", "in_past")
	}
	if expires.Sub(now) > maxAge {
		return l, "", problem.Invalid("expiresAt", "too_long")
	}
	token = rand.Text()
	err = s.store.UpdateShares(ctx, func(tx Tx) error {
		if err := manage(tx, v, nodeID); err != nil {
			return err
		}
		id := uuid.NewV7().String()
		if err := tx.InsertShareLink(Link{ID: id, NodeID: nodeID, UserID: v.UserID(), CreatedAt: now, ExpiresAt: expires}, hash(token)); err != nil {
			return err
		}
		if err := tx.Audit(v.UserID(), "share.create", nodeID, map[string]any{"link": id, "expiresAt": expires.UTC()}); err != nil {
			return err
		}
		l, err = tx.ShareLink(id)
		return err
	})
	if err != nil {
		return Link{}, "", err
	}
	return l, token, nil
}

func (s *Service) Delete(ctx context.Context, v access.Viewer, id string) error {
	return s.store.UpdateShares(ctx, func(tx Tx) error {
		l, err := tx.ShareLink(id)
		if err != nil {
			return err
		}
		if err := manage(tx, v, l.NodeID); err != nil {
			return err
		}
		if err := tx.DeleteShareLink(id); err != nil {
			return err
		}
		return tx.Audit(v.UserID(), "share.delete", l.NodeID, map[string]any{"link": id})
	})
}

// Resolve liefert den freigegebenen Eintrag und die Rechte dessen, der ihn freigegeben hat.
// Verliert diese Person ihr Recht oder ihr Konto, endet damit auch die Freigabe.
func (s *Service) Resolve(ctx context.Context, token string) (nodeID string, v access.Viewer, err error) {
	l, err := s.store.ShareLinkByHash(ctx, hash(token))
	if err != nil {
		return "", v, err
	}
	if !s.now().Before(l.ExpiresAt) {
		return "", v, problem.ErrNotFound
	}
	active, err := s.store.ActiveUser(ctx, l.UserID)
	if err != nil {
		return "", v, err
	}
	if !active {
		return "", v, problem.ErrNotFound
	}
	if v, err = s.access.Viewer(ctx, l.UserID); err != nil {
		return "", v, err
	}
	err = s.store.ViewShares(ctx, func(tx Tx) error { return manage(tx, v, l.NodeID) })
	if errors.Is(err, problem.ErrForbidden) {
		err = problem.ErrNotFound
	}
	return l.NodeID, v, err
}

func (s *Service) Clean(ctx context.Context) error {
	return s.store.DeleteExpiredShareLinks(ctx, s.now())
}
