package store

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"racklore/internal/auth"
	"racklore/internal/problem"
)

func (db *DB) Accounts(ctx context.Context) (out []auth.Account, err error) {
	err = run(ctx, db.read, func(t *tx) error {
		out, err = collect(t, func(r *sql.Rows) (a auth.Account, err error) {
			var roles, providers string
			var created int64
			if err := r.Scan(&a.ID, &a.Username, &a.DisplayName, &a.Hash, &a.Disabled, &a.Admin, &created, &roles, &providers, &a.MFA); err != nil {
				return a, err
			}
			a.CreatedAt = time.UnixMilli(created).UTC()
			// Beide Listen bestehen aus Kennungen ohne Komma.
			a.Roles, a.Providers = list(roles), list(providers)
			return a, nil
		}, `SELECT u.id, u.username, u.display_name, u.password_hash, u.disabled,
			EXISTS (SELECT 1 FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE ur.user_id = u.id AND r.is_admin = 1),
			u.created_at,
			(SELECT COALESCE(string_agg(role_id, ',' ORDER BY role_id), '') FROM user_roles WHERE user_id = u.id),
			(SELECT COALESCE(string_agg(p.provider, ','), '') FROM (SELECT DISTINCT provider FROM identities WHERE user_id = u.id) AS p),
			EXISTS (SELECT 1 FROM totp WHERE user_id = u.id AND confirmed = 1)
			FROM users u ORDER BY u.username_key`)
		return err
	})
	return out, err
}

func list(joined string) []string {
	if joined == "" {
		return []string{}
	}
	return strings.Split(joined, ",")
}

// setRoles ersetzt die Rollen eines Benutzers.
func (t *tx) setRoles(userID string, roles []string) error {
	if err := t.exec("DELETE FROM user_roles WHERE user_id = ?", userID); err != nil {
		return err
	}
	for _, role := range roles {
		res, err := t.ExecContext(t.ctx, "INSERT INTO user_roles (user_id, role_id) SELECT CAST(? AS TEXT), id FROM roles WHERE id = ? ON CONFLICT DO NOTHING", userID, role)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return problem.Invalid("roles", "invalid_option")
		}
	}
	return nil
}

// requireAdmin verhindert, dass sich eine Installation selbst aussperrt.
func (t *tx) requireAdmin() error {
	var ok bool
	if err := t.QueryRowContext(t.ctx, `SELECT EXISTS (SELECT 1 FROM users u JOIN user_roles ur ON ur.user_id = u.id
		JOIN roles r ON r.id = ur.role_id WHERE r.is_admin = 1 AND u.disabled = 0)`).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return problem.ErrLastAdmin
	}
	return nil
}

func (db *DB) UpdateAccount(ctx context.Context, id, displayName string, disabled bool, roles []string) error {
	return run(ctx, db.write, func(t *tx) error {
		if err := t.one("UPDATE users SET display_name = ?, disabled = ? WHERE id = ?", displayName, disabled, id); err != nil {
			return err
		}
		if err := t.setRoles(id, roles); err != nil {
			return err
		}
		if disabled {
			if err := t.exec("DELETE FROM sessions WHERE user_id = ?", id); err != nil {
				return err
			}
		}
		return t.requireAdmin()
	})
}

func (db *DB) DeleteUser(ctx context.Context, id string) error {
	return run(ctx, db.write, func(t *tx) error {
		if err := t.one("DELETE FROM users WHERE id = ?", id); err != nil {
			return err
		}
		return t.requireAdmin()
	})
}

func (db *DB) Roles(ctx context.Context) (out []auth.Role, err error) {
	err = run(ctx, db.read, func(t *tx) error {
		out, err = collect(t, func(r *sql.Rows) (x auth.Role, err error) {
			err = r.Scan(&x.ID, &x.Name, &x.Admin, &x.Builtin, &x.Users)
			return x, err
		}, `SELECT id, name, is_admin, builtin, (SELECT COUNT(*) FROM user_roles WHERE role_id = roles.id)
			FROM roles ORDER BY is_admin DESC, builtin DESC, name COLLATE NOCASE`)
		return err
	})
	return out, err
}

func (t *tx) roleNameFree(id, name string) error {
	var taken bool
	if err := t.QueryRowContext(t.ctx, "SELECT EXISTS (SELECT 1 FROM roles WHERE lower(name) = lower(?) AND id <> ?)", name, id).Scan(&taken); err != nil {
		return err
	}
	if taken {
		return problem.Invalid("name", "taken")
	}
	return nil
}

func (db *DB) InsertRole(ctx context.Context, r auth.Role) error {
	return run(ctx, db.write, func(t *tx) error {
		if err := t.roleNameFree(r.ID, r.Name); err != nil {
			return err
		}
		return t.exec("INSERT INTO roles (id, name) VALUES (?, ?)", r.ID, r.Name)
	})
}

func (db *DB) RenameRole(ctx context.Context, id, name string) error {
	return run(ctx, db.write, func(t *tx) error {
		if err := t.roleNameFree(id, name); err != nil {
			return err
		}
		return t.one("UPDATE roles SET name = ? WHERE id = ? AND builtin = 0", name, id)
	})
}

// DeleteRole verweigert vergebene Rollen: Ihr Wegfall könnte eine Sperrregel aufheben oder jemanden aussperren.
func (db *DB) DeleteRole(ctx context.Context, id string) error {
	return run(ctx, db.write, func(t *tx) error {
		var used bool
		if err := t.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM user_roles WHERE role_id = ?)", id).Scan(&used); err != nil {
			return err
		}
		if used {
			return problem.ErrInUse
		}
		return t.one("DELETE FROM roles WHERE id = ? AND builtin = 0", id)
	})
}

// one führt eine Änderung aus, die genau eine vorhandene Zeile treffen muss.
func (t *tx) one(query string, args ...any) error {
	res, err := t.ExecContext(t.ctx, query, args...)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return problem.ErrNotFound
	}
	return nil
}

func optionalTime(at time.Time) any {
	if at.IsZero() {
		return nil
	}
	return at.UnixMilli()
}

func fromOptional(ms sql.NullInt64) time.Time {
	if !ms.Valid {
		return time.Time{}
	}
	return time.UnixMilli(ms.Int64).UTC()
}

const tokenColumns = "SELECT id, user_id, name, read_only, created_at, expires_at, last_used_at FROM api_tokens "

func scanToken(scan func(...any) error) (x auth.APIToken, err error) {
	var created int64
	var expires, used sql.NullInt64
	err = scan(&x.ID, &x.UserID, &x.Name, &x.ReadOnly, &created, &expires, &used)
	x.CreatedAt, x.ExpiresAt, x.LastUsed = time.UnixMilli(created).UTC(), fromOptional(expires), fromOptional(used)
	return x, err
}

func (db *DB) InsertAPIToken(ctx context.Context, a auth.APIToken, hash []byte) error {
	_, err := db.write.ExecContext(ctx, `INSERT INTO api_tokens (id, user_id, name, token_hash, read_only, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, a.ID, a.UserID, a.Name, hash, a.ReadOnly, a.CreatedAt.UnixMilli(), optionalTime(a.ExpiresAt))
	return err
}

func (db *DB) APITokens(ctx context.Context, userID string) (out []auth.APIToken, err error) {
	err = run(ctx, db.read, func(t *tx) error {
		out, err = collect(t, func(r *sql.Rows) (auth.APIToken, error) { return scanToken(r.Scan) },
			tokenColumns+"WHERE user_id = ? ORDER BY created_at DESC, id", userID)
		return err
	})
	return out, err
}

func (db *DB) APIToken(ctx context.Context, hash []byte) (auth.APIToken, error) {
	x, err := scanToken(db.read.QueryRowContext(ctx, tokenColumns+"WHERE token_hash = ?", hash).Scan)
	return x, notFound(err)
}

func (db *DB) TouchAPIToken(ctx context.Context, id string, at time.Time) error {
	_, err := db.write.ExecContext(ctx, "UPDATE api_tokens SET last_used_at = ? WHERE id = ?", at.UnixMilli(), id)
	return err
}

func (db *DB) DeleteAPIToken(ctx context.Context, userID, id string) error {
	return run(ctx, db.write, func(t *tx) error {
		return t.one("DELETE FROM api_tokens WHERE id = ? AND user_id = ?", id, userID)
	})
}

func (db *DB) TOTP(ctx context.Context, userID string) (x auth.TOTP, err error) {
	err = db.read.QueryRowContext(ctx, "SELECT secret, confirmed FROM totp WHERE user_id = ?", userID).Scan(&x.Secret, &x.Confirmed)
	return x, notFound(err)
}

func (db *DB) SaveTOTP(ctx context.Context, userID string, secret []byte, at time.Time) error {
	return run(ctx, db.write, func(t *tx) error {
		res, err := t.ExecContext(ctx, `INSERT INTO totp (user_id, secret, created_at) VALUES (?1, ?2, ?3)
			ON CONFLICT (user_id) DO UPDATE SET secret = ?2, created_at = ?3 WHERE totp.confirmed = 0`, userID, secret, at.UnixMilli())
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return problem.ErrConflict
		}
		return nil
	})
}

func (db *DB) ConfirmTOTP(ctx context.Context, userID string, step int64, recovery [][]byte, keep []byte) error {
	return run(ctx, db.write, func(t *tx) error {
		if err := t.one("UPDATE totp SET confirmed = 1, last_step = ? WHERE user_id = ? AND confirmed = 0", step, userID); err != nil {
			return err
		}
		if err := t.exec("DELETE FROM recovery_codes WHERE user_id = ?", userID); err != nil {
			return err
		}
		for _, hash := range recovery {
			if err := t.exec("INSERT INTO recovery_codes (user_id, code_hash) VALUES (?, ?)", userID, hash); err != nil {
				return err
			}
		}
		return t.exec("DELETE FROM sessions WHERE user_id = ? AND token_hash <> ?", userID, keep)
	})
}

func (db *DB) changed(ctx context.Context, query string, args ...any) (bool, error) {
	res, err := db.write.ExecContext(ctx, query, args...)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (db *DB) UseTOTPStep(ctx context.Context, userID string, step int64) (bool, error) {
	return db.changed(ctx, "UPDATE totp SET last_step = ?1 WHERE user_id = ?2 AND confirmed = 1 AND last_step < ?1", step, userID)
}

func (db *DB) UseRecoveryCode(ctx context.Context, userID string, hash []byte) (bool, error) {
	return db.changed(ctx, "DELETE FROM recovery_codes WHERE user_id = ? AND code_hash = ?", userID, hash)
}

func (db *DB) RecoveryCodesLeft(ctx context.Context, userID string) (n int, err error) {
	err = db.read.QueryRowContext(ctx, "SELECT COUNT(*) FROM recovery_codes WHERE user_id = ?", userID).Scan(&n)
	return n, err
}

func (db *DB) DeleteTOTP(ctx context.Context, userID string) error {
	return run(ctx, db.write, func(t *tx) error {
		if err := t.exec("DELETE FROM recovery_codes WHERE user_id = ?", userID); err != nil {
			return err
		}
		return t.exec("DELETE FROM totp WHERE user_id = ?", userID)
	})
}
