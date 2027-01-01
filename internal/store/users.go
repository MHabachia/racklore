package store

import (
	"context"
	"database/sql"
	"time"

	"racklore/internal/access"
	"racklore/internal/auth"
	"racklore/internal/problem"
)

func (db *DB) Grants(ctx context.Context, userID string) (g access.Grants, err error) {
	err = run(ctx, db.read, func(t *tx) error {
		roles, err := collect(t, func(r *sql.Rows) (x struct {
			id    string
			admin bool
		}, err error) {
			err = r.Scan(&x.id, &x.admin)
			return x, err
		}, "SELECT r.id, r.is_admin FROM roles r JOIN user_roles ur ON ur.role_id = r.id WHERE ur.user_id = ?", userID)
		if err != nil {
			return err
		}
		for _, r := range roles {
			g.RoleIDs = append(g.RoleIDs, r.id)
			g.Admin = g.Admin || r.admin
		}
		if g.Admin {
			return nil
		}
		if g.Scopes, err = collect(t, func(r *sql.Rows) (s access.Scope, err error) {
			err = r.Scan(&s.ID, &s.ParentID)
			return s, err
		}, "SELECT id, COALESCE(parent_id, '') FROM acl_scopes"); err != nil {
			return err
		}
		g.Rules, err = collect(t, func(r *sql.Rows) (x access.Rule, err error) {
			err = r.Scan(&x.ScopeID, &x.RoleID, &x.Level)
			return x, err
		}, "SELECT scope_id, role_id, level FROM acl_rules WHERE role_id IN (SELECT value FROM json_each(?))", jsonList(g.RoleIDs))
		return err
	})
	return g, err
}

func (db *DB) HasUsers(ctx context.Context) (has bool, err error) {
	err = db.read.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM users)").Scan(&has)
	return has, err
}

func (db *DB) InsertUser(ctx context.Context, u auth.User, roles []string, onlyFirst bool, at time.Time) error {
	return run(ctx, db.write, func(t *tx) error {
		var any, taken bool
		if err := t.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM users), EXISTS (SELECT 1 FROM users WHERE username_key = ?)",
			auth.UsernameKey(u.Username)).Scan(&any, &taken); err != nil {
			return err
		}
		if onlyFirst && any {
			return auth.ErrSetupDone
		}
		if taken {
			return problem.Invalid("username", "taken")
		}
		if err := t.exec(`INSERT INTO users (id, username, username_key, display_name, password_hash, created_at)
			VALUES (?, ?, ?, ?, ?, ?)`,
			u.ID, u.Username, auth.UsernameKey(u.Username), u.DisplayName, u.Hash, at.UnixMilli()); err != nil {
			return err
		}
		return t.setRoles(u.ID, roles)
	})
}

const userQuery = `SELECT id, username, display_name, password_hash, disabled,
	EXISTS (SELECT 1 FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE ur.user_id = users.id AND r.is_admin = 1)
	FROM users WHERE `

func (db *DB) user(ctx context.Context, where string, arg string) (u auth.User, err error) {
	err = db.read.QueryRowContext(ctx, userQuery+where, arg).
		Scan(&u.ID, &u.Username, &u.DisplayName, &u.Hash, &u.Disabled, &u.Admin)
	return u, notFound(err)
}

func (db *DB) UserByName(ctx context.Context, key string) (auth.User, error) {
	return db.user(ctx, "username_key = ?", key)
}

func (db *DB) UserByID(ctx context.Context, id string) (auth.User, error) {
	return db.user(ctx, "id = ?", id)
}

func (db *DB) SetPassword(ctx context.Context, userID, hash string, keep []byte, revokeTokens bool) error {
	return run(ctx, db.write, func(t *tx) error {
		if err := t.exec("UPDATE users SET password_hash = ? WHERE id = ?", hash, userID); err != nil {
			return err
		}
		if revokeTokens {
			if err := t.exec("DELETE FROM api_tokens WHERE user_id = ?", userID); err != nil {
				return err
			}
		}
		return t.exec("DELETE FROM sessions WHERE user_id = ? AND token_hash <> ?", userID, keep)
	})
}

func (db *DB) InsertSession(ctx context.Context, hash []byte, userID string, created, expires time.Time) error {
	_, err := db.write.ExecContext(ctx, "INSERT INTO sessions (token_hash, user_id, created_at, expires_at) VALUES (?, ?, ?, ?)",
		hash, userID, created.UnixMilli(), expires.UnixMilli())
	return err
}

func (db *DB) Session(ctx context.Context, hash []byte) (userID string, expires time.Time, err error) {
	var ms int64
	err = db.read.QueryRowContext(ctx, "SELECT user_id, expires_at FROM sessions WHERE token_hash = ?", hash).Scan(&userID, &ms)
	return userID, time.UnixMilli(ms), notFound(err)
}

func (db *DB) ExtendSession(ctx context.Context, hash []byte, expires time.Time) error {
	_, err := db.write.ExecContext(ctx, "UPDATE sessions SET expires_at = ? WHERE token_hash = ?", expires.UnixMilli(), hash)
	return err
}

func (db *DB) DeleteSession(ctx context.Context, hash []byte) error {
	_, err := db.write.ExecContext(ctx, "DELETE FROM sessions WHERE token_hash = ?", hash)
	return err
}

func (db *DB) DeleteExpiredSessions(ctx context.Context, now time.Time) error {
	_, err := db.write.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at <= ?", now.UnixMilli())
	return err
}

func (db *DB) AuditAuth(ctx context.Context, userID, action, subject string, detail map[string]any) error {
	return run(ctx, db.write, func(t *tx) error { return t.Audit(userID, action, subject, detail) })
}
