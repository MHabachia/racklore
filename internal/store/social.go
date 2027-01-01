package store

import (
	"context"
	"database/sql"
	"time"

	"racklore/internal/node"
	"racklore/internal/social"
)

func (db *DB) ViewSocial(ctx context.Context, fn func(social.Tx) error) error {
	return run(ctx, db.read, func(t *tx) error { return fn(t) })
}

func (db *DB) UpdateSocial(ctx context.Context, fn func(social.Tx) error) error {
	return run(ctx, db.write, func(t *tx) error { return fn(t) })
}

const commentSelect = `SELECT c.id, COALESCE(c.user_id, ''), COALESCE(u.display_name, ''), c.body, c.created_at, c.edited_at, c.node_id
	FROM comments c LEFT JOIN users u ON u.id = c.user_id WHERE `

type commentRow struct {
	social.Comment
	nodeID string
}

func scanComment(r *sql.Rows) (c commentRow, err error) {
	var created int64
	var edited sql.NullInt64
	err = r.Scan(&c.ID, &c.UserID, &c.UserName, &c.Body, &created, &edited, &c.nodeID)
	c.CreatedAt, c.EditedAt = time.UnixMilli(created).UTC(), fromOptional(edited)
	return c, err
}

func (t *tx) Comments(nodeID string) ([]social.Comment, error) {
	rows, err := collect(t, scanComment, commentSelect+"c.node_id = ? ORDER BY c.created_at, c.id", nodeID)
	out := make([]social.Comment, len(rows))
	for i, r := range rows {
		out[i] = r.Comment
	}
	return out, err
}

func (t *tx) Comment(id string) (social.Comment, string, error) {
	c, err := one(collect(t, scanComment, commentSelect+"c.id = ?", id))
	return c.Comment, c.nodeID, err
}

func (t *tx) SaveComment(nodeID string, c social.Comment) error {
	return t.exec(`INSERT INTO comments (id, node_id, user_id, body, created_at, edited_at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET body = excluded.body, edited_at = excluded.edited_at`,
		c.ID, nodeID, nullable(c.UserID), c.Body, c.CreatedAt.UnixMilli(), optionalTime(c.EditedAt))
}

func (t *tx) DeleteComment(id string) error { return t.one("DELETE FROM comments WHERE id = ?", id) }

// ancestors enthält den Knoten selbst und alle Ordner darüber.
const ancestors = `WITH RECURSIVE up (id, parent_id) AS (SELECT id, parent_id FROM nodes WHERE id = ?1
	UNION SELECT p.id, p.parent_id FROM nodes p JOIN up ON p.id = up.parent_id) `

func (t *tx) Marks(userID, nodeID string) (m social.Marks, err error) {
	err = t.QueryRowContext(t.ctx, ancestors+`SELECT EXISTS (SELECT 1 FROM favorites WHERE user_id = ?2 AND node_id = ?1),
		EXISTS (SELECT 1 FROM watches WHERE user_id = ?2 AND node_id = ?1),
		EXISTS (SELECT 1 FROM watches WHERE user_id = ?2 AND node_id IN (SELECT id FROM up WHERE id <> ?1))`, nodeID, userID).
		Scan(&m.Favorite, &m.Watching, &m.Inherited)
	return m, err
}

func (t *tx) SetFavorite(userID, nodeID string, on bool, at time.Time) error {
	if !on {
		return t.exec("DELETE FROM favorites WHERE user_id = ? AND node_id = ?", userID, nodeID)
	}
	return t.exec("INSERT INTO favorites (user_id, node_id, created_at) VALUES (?, ?, ?) ON CONFLICT DO NOTHING", userID, nodeID, at.UnixMilli())
}

func (t *tx) SetWatch(userID, nodeID string, on bool) error {
	if !on {
		return t.exec("DELETE FROM watches WHERE user_id = ? AND node_id = ?", userID, nodeID)
	}
	return t.exec("INSERT INTO watches (user_id, node_id) VALUES (?, ?) ON CONFLICT DO NOTHING", userID, nodeID)
}

func (t *tx) marked(join, order, userID string) ([]node.Node, error) {
	return collect(t, scanNode, "SELECT "+nodeColumns+nodeFrom+"JOIN "+join+" m ON m.node_id = n.id WHERE m.user_id = ? AND n.deleted_at IS NULL ORDER BY "+order, userID)
}

func (t *tx) Favorites(userID string) ([]node.Node, error) {
	return t.marked("favorites", "n.title COLLATE NOCASE, n.id", userID)
}

func (t *tx) Watched(userID string) ([]node.Node, error) {
	return t.marked("watches", "n.title COLLATE NOCASE, n.id", userID)
}

func (t *tx) Recent(userID string) ([]node.Node, error) {
	return t.marked("recent_views", "m.viewed_at DESC, n.id", userID)
}

func (t *tx) TouchRecent(userID, nodeID string, at time.Time, keep int) error {
	if err := t.exec(`INSERT INTO recent_views (user_id, node_id, viewed_at) VALUES (?, ?, ?)
		ON CONFLICT (user_id, node_id) DO UPDATE SET viewed_at = excluded.viewed_at`, userID, nodeID, at.UnixMilli()); err != nil {
		return err
	}
	return t.exec(`DELETE FROM recent_views WHERE user_id = ?1 AND node_id NOT IN
		(SELECT node_id FROM recent_views WHERE user_id = ?1 ORDER BY viewed_at DESC LIMIT ?2)`, userID, keep)
}

const notificationVisible = " AND (CAST(? AS INTEGER) = 1 OR n.acl_scope_id IN (SELECT value FROM json_each(?)))"

func (t *tx) Notifications(userID string, scopes []string, all bool, limit int) ([]social.Notification, error) {
	return collect(t, func(r *sql.Rows) (x social.Notification, err error) {
		var created, updated, at int64
		err = r.Scan(append(nodeTargets(&x.Node, &created, &updated), &x.ID, &x.ActorName, &x.Event, &at, &x.Read)...)
		x.CreatedAt = time.UnixMilli(at).UTC()
		return x, err
	}, "SELECT "+nodeColumns+", x.id, COALESCE(u.display_name, ''), x.event, x.created_at, x.read_at IS NOT NULL"+nodeFrom+
		`JOIN notifications x ON x.node_id = n.id LEFT JOIN users u ON u.id = x.actor_id
		WHERE x.user_id = ?`+notificationVisible+" ORDER BY x.created_at DESC, x.id DESC LIMIT ?", userID, all, jsonList(scopes), limit)
}

func (t *tx) UnreadCount(userID string, scopes []string, all bool) (n int, err error) {
	err = t.QueryRowContext(t.ctx, "SELECT COUNT(*) FROM notifications x JOIN nodes n ON n.id = x.node_id WHERE x.user_id = ? AND x.read_at IS NULL"+
		notificationVisible, userID, all, jsonList(scopes)).Scan(&n)
	return n, err
}

func (t *tx) MarkRead(userID, id string, at time.Time) error {
	return t.exec("UPDATE notifications SET read_at = ?1 WHERE user_id = ?2 AND read_at IS NULL AND (?3 = '' OR id = ?3)", at.UnixMilli(), userID, id)
}
