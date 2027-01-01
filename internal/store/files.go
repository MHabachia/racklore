package store

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"racklore/internal/file"
)

func (db *DB) ViewFiles(ctx context.Context, fn func(file.Tx) error) error {
	return run(ctx, db.read, func(t *tx) error { return fn(t) })
}

func (db *DB) UpdateFiles(ctx context.Context, fn func(file.Tx) error) error {
	return run(ctx, db.write, func(t *tx) error { return fn(t) })
}

func (t *tx) FileAccess(id string) (a file.Access, err error) {
	err = t.QueryRowContext(t.ctx, `SELECT CASE WHEN f.entry_id IS NULL THEN 'root' ELSE COALESCE(n.acl_scope_id, '') END
		FROM files f LEFT JOIN nodes n ON n.id = f.entry_id AND n.deleted_at IS NULL
		WHERE f.id = ? AND f.deleted_at IS NULL`, id).Scan(&a.Home)
	if err != nil {
		return a, notFound(err)
	}
	a.Usages, err = collect(t, scanString, `SELECT DISTINCT n.acl_scope_id FROM file_usages u JOIN nodes n ON n.id = u.node_id
		WHERE u.file_id = ? AND n.deleted_at IS NULL`, id)
	return a, err
}

// fileVisible ist dieselbe Regel wie file.Access.CanRead für ganze Listen. Der Ausdruck braucht dreimal die Bereiche.
const fileVisible = `(CASE WHEN f.entry_id IS NULL THEN 'root' IN (SELECT value FROM json_each(?))
		ELSE EXISTS (SELECT 1 FROM nodes hn WHERE hn.id = f.entry_id AND hn.deleted_at IS NULL
			AND hn.acl_scope_id IN (SELECT value FROM json_each(?))) END
	OR EXISTS (SELECT 1 FROM file_usages fu JOIN nodes un ON un.id = fu.node_id WHERE fu.file_id = f.id
		AND un.deleted_at IS NULL AND un.acl_scope_id IN (SELECT value FROM json_each(?))))`

func (t *tx) EntryScope(id string) (scope string, err error) {
	err = t.QueryRowContext(t.ctx, "SELECT acl_scope_id FROM nodes WHERE id = ? AND kind = 'entry' AND deleted_at IS NULL", id).Scan(&scope)
	return scope, notFound(err)
}

const fileSelect = `SELECT f.id, f.name, COALESCE(f.folder_id, ''), COALESCE(f.entry_id, ''), v.mime, v.category, b.size, v.sha256,
		f.version, COALESCE(u.display_name, ''), f.created_at, f.updated_at, v.mime = 'application/pdf' AND v.text = '',
		COALESCE((SELECT string_agg(tag, ',' ORDER BY tag) FROM file_tags WHERE file_id = f.id), '')
	FROM files f JOIN file_versions v ON v.file_id = f.id AND v.version = f.version JOIN blobs b ON b.sha256 = v.sha256
	LEFT JOIN users u ON u.id = f.updated_by WHERE f.deleted_at IS NULL `

func scanFile(r *sql.Rows) (f file.File, err error) {
	var created, updated int64
	var tags string
	err = r.Scan(&f.ID, &f.Name, &f.FolderID, &f.EntryID, &f.MIME, &f.Category, &f.Size, &f.SHA256, &f.Version, &f.UpdatedBy,
		&created, &updated, &f.NeedsText, &tags)
	f.CreatedAt, f.UpdatedAt, f.Tags = time.UnixMilli(created).UTC(), time.UnixMilli(updated).UTC(), []string{}
	if tags != "" { // Schlagworte enthalten nie ein Komma, siehe tag.Clean
		f.Tags = strings.Split(tags, ",")
	}
	return f, err
}

func (t *tx) File(id string) (file.File, error) {
	return one(collect(t, scanFile, fileSelect+"AND f.id = ?", id))
}

func one[T any](list []T, err error) (item T, _ error) {
	if err != nil {
		return item, err
	}
	if len(list) == 0 {
		return item, notFound(sql.ErrNoRows)
	}
	return list[0], nil
}

func (t *tx) Files(q file.Query, scopes []string, all bool) ([]file.File, error) {
	where, args := "", []any{}
	and := func(cond string, values ...any) { where, args = where+" AND "+cond, append(args, values...) }
	if !all {
		s := jsonList(scopes)
		and(fileVisible, s, s, s)
	}
	switch {
	case q.Entry != "":
		and("(f.entry_id = ? OR EXISTS (SELECT 1 FROM file_usages x WHERE x.file_id = f.id AND x.node_id = ?))", q.Entry, q.Entry)
	case !q.All:
		and("f.folder_id IS NOT DISTINCT FROM ? AND f.entry_id IS NULL", nullable(q.Folder))
	}
	if q.Category != "" {
		and("v.category = ?", q.Category)
	}
	if q.Tag != "" {
		and("EXISTS (SELECT 1 FROM file_tags g WHERE g.file_id = f.id AND g.tag = ?)", q.Tag)
	}
	if q.Name != "" {
		and("instr(lower(f.name), lower(?)) > 0", q.Name)
	}
	order := " ORDER BY f.name COLLATE NOCASE, f.id"
	if q.All {
		order = " ORDER BY f.updated_at DESC, f.id"
	}
	return collect(t, scanFile, fileSelect+where+order+" LIMIT ? OFFSET ?", append(args, q.Limit, q.Offset)...)
}

func (t *tx) InsertFile(f file.File, userID string) error {
	return t.exec(`INSERT INTO files (id, folder_id, entry_id, name, version, updated_by, created_at, updated_at) VALUES (?, ?, ?, ?, 0, ?, ?, ?)`,
		f.ID, nullable(f.FolderID), nullable(f.EntryID), f.Name, nullable(userID), f.CreatedAt.UnixMilli(), f.UpdatedAt.UnixMilli())
}

func (t *tx) AddVersion(fileID string, v file.Version, userID string) error {
	at := v.CreatedAt.UnixMilli()
	if err := t.exec("INSERT INTO blobs (sha256, size, created_at) VALUES (?, ?, ?) ON CONFLICT DO NOTHING", v.SHA256, v.Size, at); err != nil {
		return err
	}
	if err := t.exec("INSERT INTO file_versions (file_id, version, sha256, mime, category, text, user_id, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
		fileID, v.Number, v.SHA256, v.MIME, v.Category, v.Text, nullable(userID), at); err != nil {
		return err
	}
	return t.exec("UPDATE files SET version = ?, updated_by = ?, updated_at = ? WHERE id = ?", v.Number, nullable(userID), at, fileID)
}

func (t *tx) UpdateFile(f file.File, userID string) error {
	if err := t.exec("UPDATE files SET name = ?, folder_id = ?, entry_id = ?, updated_by = ?, updated_at = ? WHERE id = ?",
		f.Name, nullable(f.FolderID), nullable(f.EntryID), nullable(userID), f.UpdatedAt.UnixMilli(), f.ID); err != nil {
		return err
	}
	if err := t.exec("DELETE FROM file_tags WHERE file_id = ?", f.ID); err != nil {
		return err
	}
	return t.exec("INSERT INTO file_tags (file_id, tag) SELECT CAST(? AS TEXT), value FROM json_each(?)", f.ID, jsonList(f.Tags))
}

func (t *tx) MarkFileDeleted(id string, at time.Time) error {
	return t.exec("UPDATE files SET deleted_at = ? WHERE id = ?", at.UnixMilli(), id)
}

func scanFileVersion(r *sql.Rows) (v file.Version, err error) {
	var at int64
	err = r.Scan(&v.Number, &v.SHA256, &v.Size, &v.MIME, &v.Category, &v.Text, &v.UserName, &at)
	v.CreatedAt = time.UnixMilli(at).UTC()
	return v, err
}

const fileVersionFrom = `, COALESCE(u.display_name, ''), v.created_at FROM file_versions v JOIN blobs b ON b.sha256 = v.sha256
	LEFT JOIN users u ON u.id = v.user_id WHERE v.file_id = ? `

func (t *tx) FileVersions(id string) ([]file.Version, error) {
	// Der ausgelesene Text kann groß sein und wird in der Liste nicht gebraucht.
	return collect(t, scanFileVersion, "SELECT v.version, v.sha256, b.size, v.mime, v.category, ''"+fileVersionFrom+"ORDER BY v.version DESC", id)
}

func (t *tx) FileVersion(id string, number int64) (file.Version, error) {
	return one(collect(t, scanFileVersion, "SELECT v.version, v.sha256, b.size, v.mime, v.category, v.text"+fileVersionFrom+"AND v.version = ?", id, number))
}

func (t *tx) SetFileText(id string, number int64, text string) error {
	return t.exec("UPDATE file_versions SET text = ? WHERE file_id = ? AND version = ?", text, id, number)
}

func (t *tx) FilesWithContent(sum string) ([]file.File, error) {
	return collect(t, scanFile, fileSelect+"AND v.sha256 = ? ORDER BY f.created_at, f.id LIMIT 20", sum)
}

func (t *tx) FileUsages(id string) ([]file.Usage, error) {
	return collect(t, func(r *sql.Rows) (u file.Usage, err error) { err = r.Scan(&u.NodeID, &u.ScopeID); return u, err },
		`SELECT n.id, n.acl_scope_id FROM file_usages u JOIN nodes n ON n.id = u.node_id
		WHERE u.file_id = ? AND n.deleted_at IS NULL ORDER BY n.title, n.id`, id)
}

func (t *tx) ReplaceFileUsages(nodeID string, files []string) error {
	if err := t.exec("DELETE FROM file_usages WHERE node_id = ?", nodeID); err != nil {
		return err
	}
	return t.exec("INSERT INTO file_usages (file_id, node_id) SELECT value, CAST(? AS TEXT) FROM json_each(?)", nodeID, jsonList(files))
}

func (t *tx) FileFolders() ([]file.Folder, error) {
	return collect(t, func(r *sql.Rows) (f file.Folder, err error) {
		err = r.Scan(&f.ID, &f.ParentID, &f.Title)
		return f, err
	},
		"SELECT id, COALESCE(parent_id, ''), title FROM file_folders ORDER BY title COLLATE NOCASE, id")
}

func (t *tx) SaveFileFolder(f file.Folder, at time.Time) error {
	return t.exec(`INSERT INTO file_folders (id, parent_id, title, created_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET parent_id = excluded.parent_id, title = excluded.title`,
		f.ID, nullable(f.ParentID), f.Title, at.UnixMilli())
}

func (t *tx) FileFolderInUse(id string) (used bool, err error) {
	err = t.QueryRowContext(t.ctx, `SELECT EXISTS (SELECT 1 FROM file_folders WHERE parent_id = ?1)
		OR EXISTS (SELECT 1 FROM files WHERE folder_id = ?1 AND deleted_at IS NULL)`, id).Scan(&used)
	return used, err
}

func (t *tx) DeleteFileFolder(id string) error {
	// Dateien im Papierkorb verlieren ihren Ort und kämen in die oberste Ebene zurück.
	if err := t.exec("UPDATE files SET folder_id = NULL WHERE folder_id = ?", id); err != nil {
		return err
	}
	return mustAffect(t.ExecContext(t.ctx, "DELETE FROM file_folders WHERE id = ?", id))
}

// FileBlobSums liest aus einer Datenbankkopie, welche Dateiinhalte zu ihr gehören.
func FileBlobSums(ctx context.Context, path string) (sums []string, err error) {
	conn, err := sql.Open("sqlite", dsn(path, "_pragma=query_only(1)"))
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	err = run(ctx, &pool{DB: conn}, func(t *tx) error {
		// Nach einem Update lässt sich auch sichern, bevor der Server die Datenbank umgestellt hat.
		var known bool
		if err := t.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'file_versions')").Scan(&known); err != nil || !known {
			return err
		}
		sums, err = collect(t, scanString, "SELECT DISTINCT sha256 FROM file_versions ORDER BY sha256")
		return err
	})
	return sums, err
}
