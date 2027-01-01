package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"racklore/internal/audit"
)

func (db *DB) AuditEntries(ctx context.Context, q audit.Query) (out []audit.Entry, err error) {
	err = run(ctx, db.read, func(t *tx) error {
		out, err = collect(t, func(r *sql.Rows) (e audit.Entry, err error) {
			var at int64
			var detail string
			err = r.Scan(&e.ID, &at, &e.UserName, &e.Action, &e.Subject, &e.Title, &detail)
			e.At, e.Detail = time.UnixMilli(at).UTC(), json.RawMessage(detail)
			return e, err
		}, `SELECT a.id, a.at, COALESCE(u.display_name, ''), a.action, a.subject,
			COALESCE((SELECT title FROM nodes WHERE id = a.subject), (SELECT name FROM files WHERE id = a.subject),
				(SELECT username FROM users WHERE id = a.subject), (SELECT name FROM roles WHERE id = a.subject), ''), a.detail
			FROM audit_log a LEFT JOIN users u ON u.id = a.user_id
			WHERE (?1 = '' OR substr(a.action, 1, length(?1) + 1) = ?1 || '.') AND (?2 = '' OR a.user_id = ?2) AND (?3 = '' OR a.id < ?3)
			ORDER BY a.id DESC LIMIT ?4`, q.Group, q.UserID, q.Before, q.Limit)
		return err
	})
	return out, err
}

func (db *DB) DeleteAuditBefore(ctx context.Context, before time.Time) error {
	_, err := db.write.ExecContext(ctx, "DELETE FROM audit_log WHERE at < ?", before.UnixMilli())
	return err
}
