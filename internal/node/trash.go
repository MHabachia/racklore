package node

import (
	"context"
	"slices"
	"time"

	"racklore/internal/access"
	"racklore/internal/problem"
)

// Trashed ist die Wurzel einer Löschaktion. Ihr Inhalt kommt nur gemeinsam zurück.
type Trashed struct {
	Node
	DeletedAt time.Time
	DeletedBy string // Anzeigename
	Count     int    // gelöschte Knoten einschließlich der Wurzel
}

type TrashTx interface {
	// Trash liefert alle Wurzeln, die jüngste zuerst.
	Trash() ([]Trashed, error)
	Undelete(rootID string) error
	// Purge entfernt den Knoten und alles darunter samt Anhängen endgültig.
	Purge(rootID string) error
}

func (s *Service) Trash(ctx context.Context, v access.Viewer) (out []Trashed, err error) {
	err = s.store.ViewNodes(ctx, func(tx Tx) error {
		all, err := tx.Trash()
		out = slices.DeleteFunc(all, func(t Trashed) bool { return !v.Can(t.ScopeID, access.Edit) })
		return err
	})
	return out, err
}

func trashed(tx Tx, v access.Viewer, id string, min access.Level) (Trashed, error) {
	all, err := tx.Trash()
	if err != nil {
		return Trashed{}, err
	}
	i := slices.IndexFunc(all, func(t Trashed) bool { return t.ID == id })
	if i < 0 || !v.Can(all[i].ScopeID, access.Edit) {
		return Trashed{}, problem.ErrNotFound
	}
	if !v.Can(all[i].ScopeID, min) {
		return Trashed{}, problem.ErrForbidden
	}
	return all[i], nil
}

// Undelete stellt am alten Ort wieder her. Liegt der Ordner darüber selbst im Papierkorb, muss er zuerst zurück:
// An anderer Stelle würden andere Rechte gelten, und Vertrauliches könnte sichtbar werden.
func (s *Service) Undelete(ctx context.Context, v access.Viewer, id string) error {
	return s.store.UpdateNodes(ctx, func(tx Tx) error {
		t, err := trashed(tx, v, id, access.Edit)
		if err != nil {
			return err
		}
		if t.ParentID != "" {
			if _, err := tx.Node(t.ParentID); err == problem.ErrNotFound {
				return problem.ErrParentDeleted
			} else if err != nil {
				return err
			}
		}
		if _, err := targetScope(tx, v, t.ParentID); err != nil {
			return err
		}
		if err := tx.Undelete(id); err != nil {
			return err
		}
		return tx.Audit(v.UserID(), string(t.Kind)+".undelete", id, map[string]any{"title": t.Title})
	})
}

func (s *Service) Purge(ctx context.Context, v access.Viewer, id string) error {
	return s.store.UpdateNodes(ctx, func(tx Tx) error {
		t, err := trashed(tx, v, id, access.Manage)
		if err != nil {
			return err
		}
		return purge(tx, v.UserID(), t)
	})
}

func purge(tx Tx, userID string, t Trashed) error {
	if err := tx.Purge(t.ID); err != nil {
		return err
	}
	return tx.Audit(userID, string(t.Kind)+".purge", t.ID, map[string]any{"title": t.Title, "count": t.Count})
}

// PurgeBefore leert den Papierkorb nach Ablauf der eingestellten Frist.
func (s *Service) PurgeBefore(ctx context.Context, before time.Time) (count int, err error) {
	err = s.store.UpdateNodes(ctx, func(tx Tx) error {
		for {
			all, err := tx.Trash()
			if err != nil {
				return err
			}
			// Nach jedem Schritt neu lesen: Mit einem Ordner verschwinden auch früher darin Gelöschte.
			i := slices.IndexFunc(all, func(t Trashed) bool { return t.DeletedAt.Before(before) })
			if i < 0 {
				return nil
			}
			if err := purge(tx, "", all[i]); err != nil {
				return err
			}
			count++
		}
	})
	return count, err
}
