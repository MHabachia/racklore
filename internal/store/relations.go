package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"racklore/internal/relation"
	"racklore/internal/view"
)

func (db *DB) ViewRelations(ctx context.Context, fn func(relation.Tx) error) error {
	return run(ctx, db.read, func(t *tx) error { return fn(t) })
}

func (db *DB) UpdateRelations(ctx context.Context, fn func(relation.Tx) error) error {
	return run(ctx, db.write, func(t *tx) error { return fn(t) })
}

const graphColumns = "SELECT n.id, n.title, n.slug, e.type_id, e.status, n.acl_scope_id FROM nodes n JOIN entries e ON e.node_id = n.id WHERE n.deleted_at IS NULL"

func graphTargets(n *relation.Node) []any {
	return []any{&n.ID, &n.Title, &n.Slug, &n.TypeID, &n.Status, &n.ScopeID}
}

func (t *tx) GraphNode(id string) (n relation.Node, err error) {
	err = t.QueryRowContext(t.ctx, graphColumns+" AND n.id = ?", id).Scan(graphTargets(&n)...)
	return n, notFound(err)
}

func (t *tx) GraphNodes() ([]relation.Node, error) {
	nodes, err := collect(t, func(r *sql.Rows) (n relation.Node, err error) {
		n.Tags = []string{}
		err = r.Scan(graphTargets(&n)...)
		return n, err
	}, graphColumns+" ORDER BY n.title, n.id")
	if err != nil {
		return nil, err
	}
	index := make(map[string]int, len(nodes))
	for i, n := range nodes {
		index[n.ID] = i
	}
	type pair struct{ id, tag string }
	tags, err := collect(t, func(r *sql.Rows) (p pair, err error) { err = r.Scan(&p.id, &p.tag); return p, err },
		"SELECT node_id, tag FROM node_tags ORDER BY node_id, tag")
	for _, p := range tags {
		if i, ok := index[p.id]; ok {
			nodes[i].Tags = append(nodes[i].Tags, p.tag)
		}
	}
	return nodes, err
}

const relationColumns = `SELECT r.id, r.source_id, r.target_id, r.type, r.note,
	EXISTS (SELECT 1 FROM discovery_relations x WHERE x.relation_id = r.id) FROM relations r
	JOIN nodes s ON s.id = r.source_id AND s.deleted_at IS NULL JOIN nodes d ON d.id = r.target_id AND d.deleted_at IS NULL`

func (t *tx) Relations() ([]relation.Relation, error) {
	return collect(t, func(r *sql.Rows) (x relation.Relation, err error) {
		err = r.Scan(&x.ID, &x.SourceID, &x.TargetID, &x.Type, &x.Note, &x.Auto)
		return x, err
	}, relationColumns+" ORDER BY r.id")
}

func (t *tx) Relation(id string) (x relation.Relation, err error) {
	err = t.QueryRowContext(t.ctx, relationColumns+" WHERE r.id = ?", id).Scan(&x.ID, &x.SourceID, &x.TargetID, &x.Type, &x.Note, &x.Auto)
	return x, notFound(err)
}

func (t *tx) InsertRelation(r relation.Relation, userID string, at time.Time) (bool, error) {
	res, err := t.ExecContext(t.ctx, `INSERT INTO relations (id, source_id, target_id, type, note, created_by, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`, r.ID, r.SourceID, r.TargetID, r.Type, r.Note, nullable(userID), at.UnixMilli())
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func (t *tx) UpdateNote(id, note string) error {
	return t.exec("UPDATE relations SET note = ? WHERE id = ?", note, id)
}

func (t *tx) DeleteRelation(id string) error { return t.exec("DELETE FROM relations WHERE id = ?", id) }

func (t *tx) Positions(userID, scope string) (map[string]relation.Point, error) {
	type row struct {
		id string
		p  relation.Point
	}
	rows, err := collect(t, func(r *sql.Rows) (x row, err error) { err = r.Scan(&x.id, &x.p.X, &x.p.Y); return x, err },
		"SELECT node_id, x, y FROM graph_positions WHERE user_id = ? AND scope = ?", userID, scope)
	out := make(map[string]relation.Point, len(rows))
	for _, r := range rows {
		out[r.id] = r.p
	}
	return out, err
}

func (t *tx) ReplacePositions(userID, scope string, points map[string]relation.Point) error {
	if err := t.exec("DELETE FROM graph_positions WHERE user_id = ? AND scope = ?", userID, scope); err != nil {
		return err
	}
	for id, p := range points {
		if err := t.exec("INSERT INTO graph_positions (user_id, scope, node_id, x, y) VALUES (?, ?, ?, ?, ?)", userID, scope, id, p.X, p.Y); err != nil {
			return err
		}
	}
	return nil
}

func (db *DB) ViewViews(ctx context.Context, fn func(view.Tx) error) error {
	return run(ctx, db.read, func(t *tx) error { return fn(t) })
}

func (db *DB) UpdateViews(ctx context.Context, fn func(view.Tx) error) error {
	return run(ctx, db.write, func(t *tx) error { return fn(t) })
}

func (t *tx) Views(userID string) ([]view.View, error) {
	return collect(t, func(r *sql.Rows) (w view.View, err error) {
		var data string
		var at int64
		if err = r.Scan(&w.ID, &w.OwnerID, &w.Name, &w.Shared, &data, &at); err != nil {
			return w, err
		}
		w.UpdatedAt = time.UnixMilli(at).UTC()
		return w, json.Unmarshal([]byte(data), &w.Config)
	}, "SELECT id, owner_id, name, shared, config, updated_at FROM saved_views WHERE owner_id = ? OR shared = 1 ORDER BY name, id", userID)
}

func (t *tx) SaveView(w view.View) error {
	data, err := json.Marshal(w.Config)
	if err != nil {
		return err
	}
	return t.exec(`INSERT INTO saved_views (id, owner_id, name, shared, config, updated_at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name, shared = excluded.shared, config = excluded.config, updated_at = excluded.updated_at`,
		w.ID, w.OwnerID, w.Name, w.Shared, string(data), w.UpdatedAt.UnixMilli())
}

func (t *tx) DeleteView(id string) error { return t.exec("DELETE FROM saved_views WHERE id = ?", id) }

func (t *tx) Pinned(userID string) ([]string, error) {
	return collect(t, scanString, "SELECT view_id FROM dashboard_items WHERE user_id = ? ORDER BY position", userID)
}

func (t *tx) ReplacePinned(userID string, ids []string) error {
	if err := t.exec("DELETE FROM dashboard_items WHERE user_id = ?", userID); err != nil {
		return err
	}
	for i, id := range ids {
		if err := t.exec("INSERT INTO dashboard_items (user_id, view_id, position) VALUES (?, ?, ?)", userID, id, i); err != nil {
			return err
		}
	}
	return nil
}
