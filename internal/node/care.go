package node

import (
	"context"
	"slices"
	"time"

	"racklore/internal/access"
	"racklore/internal/leak"
	"racklore/internal/problem"
)

const (
	maxReviewDays = 3650
	day           = 24 * time.Hour
)

// Review sagt, wann ein Eintrag zuletzt geprüft wurde und wann er wieder dran ist.
type Review struct {
	At   time.Time // Nullwert: nie ausdrücklich geprüft
	By   string
	Days *int // nil: Vorgabe, 0: nie erinnern

	Default int
	DueAt   time.Time // Nullwert: keine Erinnerung
}

type Due struct {
	Node
	Since time.Time // letzte Prüfung oder Änderung
}

// Hinted ist ein Eintrag mit vermuteten Zugangsdaten.
type Hinted struct {
	Node
	Count int
}

// CareTx sind die Zugriffe rund um die Pflege von Einträgen.
type CareTx interface {
	MarkReviewed(id, userID string, at time.Time) error
	SetReviewDays(id string, days *int) error
	// Overdue liefert Einträge, deren letzte Prüfung oder Änderung zu lange her ist, die ältesten zuerst.
	Overdue(now time.Time, defaultDays int, scopes []string, all bool, limit int) ([]Due, error)

	// ReplaceSecretHints ersetzt die Funde und behält, was als unbedenklich markiert wurde.
	ReplaceSecretHints(id string, found []leak.Finding) error
	DismissSecretHint(id, fingerprint string) error
	DismissedSecretHints(id string) ([]string, error)
	SecretHints() ([]Hinted, error)
}

func (s *Service) fillReview(e *Entry) {
	r := &e.Review
	r.Default = s.ReviewDays
	days := s.ReviewDays
	if r.Days != nil {
		days = *r.Days
	}
	if e.ID == "" || days == 0 || e.Status == "retired" {
		return
	}
	// Wer einen Eintrag ändert, hat ihn sich angesehen.
	last := e.UpdatedAt
	if r.At.After(last) {
		last = r.At
	}
	r.DueAt = last.Add(time.Duration(days) * day)
}

func (s *Service) MarkReviewed(ctx context.Context, v access.Viewer, id string) error {
	return s.care(ctx, v, id, "entry.review", nil, func(tx Tx) error { return tx.MarkReviewed(id, v.UserID(), s.now()) })
}

// SetReviewDays legt den Abstand fest. nil übernimmt die Vorgabe, 0 schaltet die Erinnerung ab.
func (s *Service) SetReviewDays(ctx context.Context, v access.Viewer, id string, days *int) error {
	if days != nil && (*days < 0 || *days > maxReviewDays) {
		return problem.Invalid("days", "invalid_number")
	}
	return s.care(ctx, v, id, "entry.review_days", map[string]any{"days": days}, func(tx Tx) error { return tx.SetReviewDays(id, days) })
}

func (s *Service) care(ctx context.Context, v access.Viewer, id, action string, detail map[string]any, fn func(Tx) error) error {
	return s.store.UpdateNodes(ctx, func(tx Tx) error {
		n, err := authorize(tx, v, id, access.Edit)
		if err != nil {
			return err
		}
		if n.Kind != KindEntry {
			return problem.ErrNotFound
		}
		if err := fn(tx); err != nil {
			return err
		}
		return tx.Audit(v.UserID(), action, id, detail)
	})
}

func (s *Service) Overdue(ctx context.Context, v access.Viewer, limit int) (out []Due, err error) {
	ids, all := v.ReadableScopes()
	err = s.store.ViewNodes(ctx, func(tx Tx) error {
		out, err = tx.Overdue(s.now(), s.ReviewDays, ids, all, limit)
		return err
	})
	return out, err
}

// Secrets liefert die offenen Funde im Text eines Eintrags. Nur wer ihn ändern darf, soll suchen.
func (s *Service) Secrets(ctx context.Context, v access.Viewer, id, body string) (out []leak.Finding, err error) {
	out = leak.Find(body)
	if len(out) == 0 {
		return out, nil
	}
	err = s.store.ViewNodes(ctx, func(tx Tx) error {
		if _, err := authorize(tx, v, id, access.Edit); err != nil {
			return err
		}
		done, err := tx.DismissedSecretHints(id)
		out = slices.DeleteFunc(out, func(f leak.Finding) bool { return slices.Contains(done, f.Fingerprint) })
		return err
	})
	return out, err
}

func (s *Service) DismissSecret(ctx context.Context, v access.Viewer, id, fingerprint string) error {
	return s.care(ctx, v, id, "entry.secret_dismiss", nil, func(tx Tx) error { return tx.DismissSecretHint(id, fingerprint) })
}

// SecretHints nennt Einträge mit offenen Funden, soweit der Benutzer sie ändern darf.
func (s *Service) SecretHints(ctx context.Context, v access.Viewer) (out []Hinted, err error) {
	err = s.store.ViewNodes(ctx, func(tx Tx) error {
		out, err = tx.SecretHints()
		return err
	})
	return slices.DeleteFunc(out, func(h Hinted) bool { return !v.Can(h.ScopeID, access.Edit) }), err
}
