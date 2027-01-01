// Package social enthält, was Benutzer rund um Einträge tun: kommentieren, merken, beobachten.
package social

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"racklore/internal/access"
	"racklore/internal/node"
	"racklore/internal/problem"
)

const (
	maxComment  = 10_000
	recentLimit = 20
	pageSize    = 50
)

type Comment struct {
	ID        string
	UserID    string // leer, wenn das Konto gelöscht ist
	UserName  string
	Body      string
	CreatedAt time.Time
	EditedAt  time.Time // Nullwert: nie
}

type Notification struct {
	ID        string
	Node      node.Node
	ActorName string
	Event     string
	CreatedAt time.Time
	Read      bool
}

// Marks sagt, wie der Benutzer zu einem Knoten steht.
type Marks struct {
	Favorite  bool
	Watching  bool
	Inherited bool // beobachtet über einen Ordner darüber
}

type Tx interface {
	Node(id string) (node.Node, error)

	Comments(nodeID string) ([]Comment, error)
	// Comment liefert auch den Eintrag, zu dem er gehört.
	Comment(id string) (c Comment, nodeID string, err error)
	SaveComment(nodeID string, c Comment) error
	DeleteComment(id string) error

	Marks(userID, nodeID string) (Marks, error)
	SetFavorite(userID, nodeID string, on bool, at time.Time) error
	SetWatch(userID, nodeID string, on bool) error
	Favorites(userID string) ([]node.Node, error)
	Watched(userID string) ([]node.Node, error)
	// TouchRecent merkt sich den Besuch und behält nur die letzten keep.
	TouchRecent(userID, nodeID string, at time.Time, keep int) error
	Recent(userID string) ([]node.Node, error)

	Notifications(userID string, scopes []string, all bool, limit int) ([]Notification, error)
	UnreadCount(userID string, scopes []string, all bool) (int, error)
	MarkRead(userID, id string, at time.Time) error

	Audit(userID, action, subject string, detail map[string]any) error
}

type Store interface {
	ViewSocial(ctx context.Context, fn func(Tx) error) error
	UpdateSocial(ctx context.Context, fn func(Tx) error) error
}

type Service struct {
	store Store
	now   func() time.Time
}

func NewService(s Store) *Service { return &Service{store: s, now: time.Now} }

func readable(tx Tx, v access.Viewer, id string) (node.Node, error) {
	n, err := tx.Node(id)
	if err != nil {
		return n, err
	}
	if !v.Can(n.ScopeID, access.Read) {
		return n, problem.ErrNotFound
	}
	return n, nil
}

func readableEntry(tx Tx, v access.Viewer, id string) error {
	n, err := readable(tx, v, id)
	if err == nil && n.Kind != node.KindEntry {
		return problem.ErrNotFound
	}
	return err
}

func (s *Service) Comments(ctx context.Context, v access.Viewer, nodeID string) (out []Comment, err error) {
	err = s.store.ViewSocial(ctx, func(tx Tx) error {
		if err := readableEntry(tx, v, nodeID); err != nil {
			return err
		}
		out, err = tx.Comments(nodeID)
		return err
	})
	return out, err
}

func cleanComment(body string) (string, error) {
	body = strings.TrimSpace(strings.ReplaceAll(body, "\r\n", "\n"))
	if body == "" {
		return "", problem.Invalid("body", "required")
	}
	if utf8.RuneCountInString(body) > maxComment {
		return "", problem.Invalid("body", "too_long")
	}
	return body, nil
}

// AddComment steht allen offen, die den Eintrag lesen dürfen.
func (s *Service) AddComment(ctx context.Context, v access.Viewer, nodeID, body string) (c Comment, err error) {
	if body, err = cleanComment(body); err != nil {
		return c, err
	}
	err = s.store.UpdateSocial(ctx, func(tx Tx) error {
		if err := readableEntry(tx, v, nodeID); err != nil {
			return err
		}
		id := uuid.NewV7().String()
		if err := tx.SaveComment(nodeID, Comment{ID: id, UserID: v.UserID(), Body: body, CreatedAt: s.now()}); err != nil {
			return err
		}
		if err := tx.Audit(v.UserID(), "comment.create", nodeID, map[string]any{"comment": id}); err != nil {
			return err
		}
		c, _, err = tx.Comment(id)
		return err
	})
	return c, err
}

func (s *Service) EditComment(ctx context.Context, v access.Viewer, id, body string) (c Comment, err error) {
	if body, err = cleanComment(body); err != nil {
		return c, err
	}
	err = s.store.UpdateSocial(ctx, func(tx Tx) error {
		old, nodeID, err := tx.Comment(id)
		if err != nil {
			return err
		}
		if err := readableEntry(tx, v, nodeID); err != nil {
			return err
		}
		if old.UserID != v.UserID() {
			return problem.ErrForbidden
		}
		old.Body, old.EditedAt = body, s.now()
		if err := tx.SaveComment(nodeID, old); err != nil {
			return err
		}
		if err := tx.Audit(v.UserID(), "comment.update", nodeID, map[string]any{"comment": id}); err != nil {
			return err
		}
		c, _, err = tx.Comment(id)
		return err
	})
	return c, err
}

// DeleteComment dürfen der Verfasser und wer den Eintrag verwaltet.
func (s *Service) DeleteComment(ctx context.Context, v access.Viewer, id string) error {
	return s.store.UpdateSocial(ctx, func(tx Tx) error {
		c, nodeID, err := tx.Comment(id)
		if err != nil {
			return err
		}
		n, err := readable(tx, v, nodeID)
		if err != nil {
			return err
		}
		if c.UserID != v.UserID() && !v.Can(n.ScopeID, access.Manage) {
			return problem.ErrForbidden
		}
		if err := tx.DeleteComment(id); err != nil {
			return err
		}
		return tx.Audit(v.UserID(), "comment.delete", nodeID, map[string]any{"comment": id})
	})
}

func (s *Service) Marks(ctx context.Context, v access.Viewer, nodeID string) (m Marks, err error) {
	err = s.store.ViewSocial(ctx, func(tx Tx) error {
		if _, err := readable(tx, v, nodeID); err != nil {
			return err
		}
		m, err = tx.Marks(v.UserID(), nodeID)
		return err
	})
	return m, err
}

func (s *Service) SetMarks(ctx context.Context, v access.Viewer, nodeID string, favorite, watching bool) error {
	return s.store.UpdateSocial(ctx, func(tx Tx) error {
		if _, err := readable(tx, v, nodeID); err != nil {
			return err
		}
		if err := tx.SetFavorite(v.UserID(), nodeID, favorite, s.now()); err != nil {
			return err
		}
		return tx.SetWatch(v.UserID(), nodeID, watching)
	})
}

// Visit merkt sich, dass der Benutzer den Eintrag geöffnet hat.
func (s *Service) Visit(ctx context.Context, v access.Viewer, nodeID string) error {
	return s.store.UpdateSocial(ctx, func(tx Tx) error {
		if err := readableEntry(tx, v, nodeID); err != nil {
			return err
		}
		return tx.TouchRecent(v.UserID(), nodeID, s.now(), recentLimit)
	})
}

type Shelf struct{ Favorites, Watched, Recent []node.Node }

// Shelf liefert die eigenen Listen ohne das, was inzwischen verborgen ist.
func (s *Service) Shelf(ctx context.Context, v access.Viewer) (out Shelf, err error) {
	err = s.store.ViewSocial(ctx, func(tx Tx) error {
		for _, l := range []struct {
			target *[]node.Node
			load   func(string) ([]node.Node, error)
		}{{&out.Favorites, tx.Favorites}, {&out.Watched, tx.Watched}, {&out.Recent, tx.Recent}} {
			nodes, err := l.load(v.UserID())
			if err != nil {
				return err
			}
			*l.target = slices.DeleteFunc(nodes, func(n node.Node) bool { return !v.Can(n.ScopeID, access.Read) })
		}
		return nil
	})
	return out, err
}

// Notifications prüft die Rechte beim Lesen: Wer sie inzwischen verloren hat, sieht auch alte Hinweise nicht mehr.
func (s *Service) Notifications(ctx context.Context, v access.Viewer) (list []Notification, unread int, err error) {
	scopes, all := v.ReadableScopes()
	err = s.store.ViewSocial(ctx, func(tx Tx) error {
		if list, err = tx.Notifications(v.UserID(), scopes, all, pageSize); err != nil {
			return err
		}
		unread, err = tx.UnreadCount(v.UserID(), scopes, all)
		return err
	})
	return list, unread, err
}

func (s *Service) Unread(ctx context.Context, v access.Viewer) (n int, err error) {
	scopes, all := v.ReadableScopes()
	err = s.store.ViewSocial(ctx, func(tx Tx) error {
		n, err = tx.UnreadCount(v.UserID(), scopes, all)
		return err
	})
	return n, err
}

// MarkRead markiert einen Hinweis oder, ohne id, alle als gelesen.
func (s *Service) MarkRead(ctx context.Context, v access.Viewer, id string) error {
	return s.store.UpdateSocial(ctx, func(tx Tx) error { return tx.MarkRead(v.UserID(), id, s.now()) })
}
