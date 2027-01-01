package store

import (
	"context"
	"errors"
	"slices"
	"time"

	"racklore/internal/auth"
	"racklore/internal/problem"
)

func (db *DB) IdentityUser(ctx context.Context, provider, subject string) (u auth.User, err error) {
	err = db.read.QueryRowContext(ctx, userQuery+"id = (SELECT user_id FROM identities WHERE provider = ? AND subject = ?)", provider, subject).
		Scan(&u.ID, &u.Username, &u.DisplayName, &u.Hash, &u.Disabled, &u.Admin)
	return u, notFound(err)
}

func (t *tx) insertIdentity(userID string, id auth.Identity, at time.Time) error {
	return t.exec("INSERT INTO identities (provider, subject, user_id, created_at) VALUES (?, ?, ?, ?)", id.Provider, id.Subject, userID, at.UnixMilli())
}

func (db *DB) InsertExternalUser(ctx context.Context, u auth.User, id auth.Identity, roles []string, at time.Time) error {
	return run(ctx, db.write, func(t *tx) error {
		var taken bool
		if err := t.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM users WHERE username_key = ?)", auth.UsernameKey(u.Username)).Scan(&taken); err != nil {
			return err
		}
		if taken {
			return auth.ErrAccountExists
		}
		if err := t.exec("INSERT INTO users (id, username, username_key, display_name, password_hash, created_at) VALUES (?, ?, ?, ?, '', ?)",
			u.ID, u.Username, auth.UsernameKey(u.Username), u.DisplayName, at.UnixMilli()); err != nil {
			return err
		}
		if err := t.insertIdentity(u.ID, id, at); err != nil {
			return err
		}
		return t.setRoles(u.ID, roles)
	})
}

func (db *DB) LinkIdentity(ctx context.Context, userID string, id auth.Identity, at time.Time) error {
	return run(ctx, db.write, func(t *tx) error {
		owners, err := collect(t, scanString, "SELECT user_id FROM identities WHERE provider = ? AND subject = ?", id.Provider, id.Subject)
		if err != nil {
			return err
		}
		if len(owners) > 0 {
			if owners[0] == userID {
				return nil
			}
			return auth.ErrAlreadyLinked
		}
		// Je Dienst eine Verknüpfung: Eine neue ersetzt die alte.
		if err := t.exec("DELETE FROM identities WHERE provider = ? AND user_id = ?", id.Provider, userID); err != nil {
			return err
		}
		return t.insertIdentity(userID, id, at)
	})
}

func (db *DB) Identities(ctx context.Context, userID string) (out []string, err error) {
	err = run(ctx, db.read, func(t *tx) error {
		out, err = collect(t, scanString, "SELECT provider FROM identities WHERE user_id = ? ORDER BY provider", userID)
		return err
	})
	return out, err
}

func (db *DB) UnlinkIdentity(ctx context.Context, userID, provider string) error {
	return run(ctx, db.write, func(t *tx) error {
		if err := t.one("DELETE FROM identities WHERE user_id = ? AND provider = ?", userID, provider); err != nil {
			return err
		}
		var ok bool
		if err := t.QueryRowContext(ctx, `SELECT password_hash <> '' OR EXISTS (SELECT 1 FROM identities WHERE user_id = users.id)
			FROM users WHERE id = ?`, userID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return auth.ErrLastCredential
		}
		return nil
	})
}

func (db *DB) SyncRoles(ctx context.Context, userID string, managed, granted []string) error {
	return run(ctx, db.write, func(t *tx) error {
		current, err := collect(t, scanString, "SELECT role_id FROM user_roles WHERE user_id = ?", userID)
		if err != nil {
			return err
		}
		want := slices.Clone(granted)
		for _, role := range current {
			if !slices.Contains(managed, role) {
				want = append(want, role)
			}
		}
		if err := t.setRoles(userID, want); err != nil {
			return err
		}
		if err := t.requireAdmin(); !errors.Is(err, problem.ErrLastAdmin) {
			return err
		}
		return t.setRoles(userID, append(want, current...))
	})
}
