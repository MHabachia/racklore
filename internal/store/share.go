package store

import (
	"context"
	"database/sql"
	"time"

	"racklore/internal/share"
)

func (db *DB) ViewShares(ctx context.Context, fn func(share.Tx) error) error {
	return run(ctx, db.read, func(t *tx) error { return fn(t) })
}

func (db *DB) UpdateShares(ctx context.Context, fn func(share.Tx) error) error {
	return run(ctx, db.write, func(t *tx) error { return fn(t) })
}

const shareSelect = `SELECT s.id, s.node_id, n.title, s.created_by, u.display_name, s.created_at, s.expires_at
	FROM share_links s JOIN nodes n ON n.id = s.node_id JOIN users u ON u.id = s.created_by WHERE `

func scanShare(r *sql.Rows) (l share.Link, err error) {
	var created, expires int64
	err = r.Scan(&l.ID, &l.NodeID, &l.Title, &l.UserID, &l.UserName, &created, &expires)
	l.CreatedAt, l.ExpiresAt = time.UnixMilli(created).UTC(), time.UnixMilli(expires).UTC()
	return l, err
}

func (t *tx) ShareLinks(nodeID string) ([]share.Link, error) {
	return collect(t, scanShare, shareSelect+"s.node_id = ? ORDER BY s.created_at DESC, s.id", nodeID)
}

func (t *tx) ShareLink(id string) (share.Link, error) {
	return one(collect(t, scanShare, shareSelect+"s.id = ?", id))
}

func (t *tx) InsertShareLink(l share.Link, hash []byte) error {
	return t.exec("INSERT INTO share_links (id, node_id, token_hash, created_by, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?)",
		l.ID, l.NodeID, hash, l.UserID, l.CreatedAt.UnixMilli(), l.ExpiresAt.UnixMilli())
}

func (t *tx) DeleteShareLink(id string) error {
	return t.one("DELETE FROM share_links WHERE id = ?", id)
}

func (db *DB) ShareLinkByHash(ctx context.Context, hash []byte) (l share.Link, err error) {
	err = run(ctx, db.read, func(t *tx) error {
		l, err = one(collect(t, scanShare, shareSelect+"s.token_hash = ?", hash))
		return err
	})
	return l, err
}

func (db *DB) ActiveUser(ctx context.Context, id string) (ok bool, err error) {
	err = db.read.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM users WHERE id = ? AND disabled = 0)", id).Scan(&ok)
	return ok, err
}

func (db *DB) DeleteExpiredShareLinks(ctx context.Context, now time.Time) error {
	_, err := db.write.ExecContext(ctx, "DELETE FROM share_links WHERE expires_at <= ?", now.UnixMilli())
	return err
}
