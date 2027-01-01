package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"racklore/internal/library"
	"racklore/internal/node"
	"racklore/internal/problem"
)

func (t *tx) SaveRevision(id string, revision int64, c node.Content, userID string, at time.Time) error {
	data, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return t.exec(`INSERT INTO revisions (node_id, revision, content, user_id, created_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT DO NOTHING`, id, revision, string(data), nullable(userID), at.UnixMilli())
}

func (t *tx) Revisions(id string) ([]node.Revision, error) {
	return collect(t, func(r *sql.Rows) (x node.Revision, err error) {
		var at int64
		err = r.Scan(&x.Number, &x.Title, &x.UserName, &at)
		x.CreatedAt = time.UnixMilli(at).UTC()
		return x, err
	}, `SELECT r.revision, r.content ->> 'title', COALESCE(u.display_name, ''), r.created_at
		FROM revisions r LEFT JOIN users u ON u.id = r.user_id WHERE r.node_id = ? ORDER BY r.revision DESC`, id)
}

func (t *tx) Revision(id string, number int64) (c node.Content, err error) {
	var data string
	err = t.QueryRowContext(t.ctx, "SELECT content FROM revisions WHERE node_id = ? AND revision = ?", id, number).Scan(&data)
	if err != nil {
		return c, notFound(err)
	}
	err = json.Unmarshal([]byte(data), &c)
	return c, err
}

func (t *tx) SaveDraft(userID, id string, d node.Draft) error {
	data, err := json.Marshal(d.Content)
	if err != nil {
		return err
	}
	return t.exec(`INSERT INTO drafts (user_id, node_id, base_revision, content, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (user_id, node_id) DO UPDATE SET base_revision = excluded.base_revision,
			content = excluded.content, updated_at = excluded.updated_at`,
		userID, id, d.BaseRevision, string(data), d.UpdatedAt.UnixMilli())
}

func (t *tx) Draft(userID, id string) (d node.Draft, err error) {
	var data string
	var at int64
	err = t.QueryRowContext(t.ctx, "SELECT base_revision, content, updated_at FROM drafts WHERE user_id = ? AND node_id = ?",
		userID, id).Scan(&d.BaseRevision, &data, &at)
	if err != nil {
		return d, notFound(err)
	}
	d.UpdatedAt = time.UnixMilli(at).UTC()
	err = json.Unmarshal([]byte(data), &d.Content)
	return d, err
}

func (t *tx) DeleteDraft(userID, id string) error {
	return t.exec("DELETE FROM drafts WHERE user_id = ? AND node_id = ?", userID, id)
}

func (t *tx) Editors(id, exceptUser string, since time.Time) ([]string, error) {
	return collect(t, scanString, `SELECT u.display_name FROM drafts d JOIN users u ON u.id = d.user_id
		WHERE d.node_id = ? AND d.user_id <> ? AND d.updated_at >= ? ORDER BY u.display_name`, id, exceptUser, since.UnixMilli())
}

func (t *tx) ReplaceLinks(source string, targets []string) error {
	if err := t.exec("DELETE FROM wiki_links WHERE source_id = ?", source); err != nil {
		return err
	}
	return t.exec("INSERT INTO wiki_links (source_id, target_id) SELECT CAST(? AS TEXT), value FROM json_each(?)", source, jsonList(targets))
}

func (t *tx) Backlinks(target string) ([]node.Node, error) {
	return collect(t, scanNode, "SELECT "+nodeColumns+nodeFrom+`JOIN wiki_links l ON l.source_id = n.id
		WHERE l.target_id = ? AND n.deleted_at IS NULL ORDER BY n.title, n.id`, target)
}

func (t *tx) NodesByID(ids []string) ([]node.Node, error) {
	if len(ids) == 0 {
		return []node.Node{}, nil
	}
	return collect(t, scanNode, "SELECT "+nodeColumns+nodeFrom+
		"WHERE n.id IN (SELECT value FROM json_each(?)) AND n.deleted_at IS NULL", jsonList(ids))
}

func (t *tx) EntriesByTitle(title string) ([]node.Node, error) {
	return collect(t, scanNode, "SELECT "+nodeColumns+nodeFrom+
		"WHERE n.title = ? COLLATE NOCASE AND n.kind = 'entry' AND n.deleted_at IS NULL", title)
}

func (t *tx) SnippetBodies(ids []string) (map[string]string, error) {
	out := map[string]string{}
	if len(ids) == 0 {
		return out, nil
	}
	type item struct{ id, body string }
	list, err := collect(t, func(r *sql.Rows) (x item, err error) { err = r.Scan(&x.id, &x.body); return x, err },
		"SELECT id, body FROM library WHERE kind = 'snippet' AND id IN (SELECT value FROM json_each(?))", jsonList(ids))
	for _, x := range list {
		out[x.id] = x.body
	}
	return out, err
}

func (t *tx) AllNodeIDs(typeID string) ([]string, error) {
	return collect(t, scanString, `SELECT n.id FROM nodes n LEFT JOIN entries e ON e.node_id = n.id
		WHERE n.deleted_at IS NULL AND (?1 = '' OR e.type_id = ?1)`, typeID)
}

func (t *tx) Setting(key string) (value string, err error) {
	err = t.QueryRowContext(t.ctx, "SELECT value FROM settings WHERE key = ?", key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return value, err
}

func (t *tx) SetSetting(key, value string) error {
	return t.exec("INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value", key, value)
}

func (db *DB) ReadSetting(ctx context.Context, key string) (value string, err error) {
	err = run(ctx, db.read, func(t *tx) error {
		value, err = t.Setting(key)
		return err
	})
	return value, err
}

func (db *DB) WriteSetting(ctx context.Context, key, value string) error {
	return run(ctx, db.write, func(t *tx) error { return t.SetSetting(key, value) })
}

func (db *DB) LibraryItems(ctx context.Context) (out []library.Text, err error) {
	err = run(ctx, db.read, func(t *tx) error {
		out, err = collect(t, func(r *sql.Rows) (x library.Text, err error) {
			var at int64
			err = r.Scan(&x.ID, &x.Kind, &x.TypeID, &x.Name, &x.Body, &at)
			x.UpdatedAt = time.UnixMilli(at).UTC()
			return x, err
		}, "SELECT id, kind, COALESCE(type_id, ''), name, body, updated_at FROM library ORDER BY name COLLATE NOCASE, id")
		return err
	})
	return out, err
}

func (db *DB) SaveLibraryItem(ctx context.Context, i library.Text, create bool, userID string) error {
	return run(ctx, db.write, func(t *tx) error {
		if i.TypeID != "" {
			if _, err := t.Type(i.TypeID); err != nil {
				return problem.Invalid("typeId", "invalid_option")
			}
		}
		if create {
			if err := t.exec("INSERT INTO library (id, kind, type_id, name, body, updated_at) VALUES (?, ?, ?, ?, ?, ?)",
				i.ID, i.Kind, nullable(i.TypeID), i.Name, i.Body, i.UpdatedAt.UnixMilli()); err != nil {
				return err
			}
			return t.Audit(userID, string(i.Kind)+".create", i.ID, map[string]any{"name": i.Name})
		}
		res, err := t.ExecContext(ctx, "UPDATE library SET type_id = ?, name = ?, body = ?, updated_at = ? WHERE id = ? AND kind = ?",
			nullable(i.TypeID), i.Name, i.Body, i.UpdatedAt.UnixMilli(), i.ID, i.Kind)
		if err := mustAffect(res, err); err != nil {
			return err
		}
		return t.Audit(userID, string(i.Kind)+".update", i.ID, map[string]any{"name": i.Name})
	})
}

func (db *DB) DeleteLibraryItem(ctx context.Context, id, userID string) error {
	return run(ctx, db.write, func(t *tx) error {
		if err := mustAffect(t.ExecContext(ctx, "DELETE FROM library WHERE id = ?", id)); err != nil {
			return err
		}
		return t.Audit(userID, "library.delete", id, nil)
	})
}

func mustAffect(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return problem.ErrNotFound
	}
	return nil
}
