package store

import (
	"database/sql"
	"time"

	"racklore/internal/file"
	"racklore/internal/node"
)

func (t *tx) Trash() ([]node.Trashed, error) {
	return collect(t, func(r *sql.Rows) (x node.Trashed, err error) {
		var created, updated, deleted int64
		err = r.Scan(append(nodeTargets(&x.Node, &created, &updated), &deleted, &x.DeletedBy, &x.Count)...)
		x.CreatedAt, x.UpdatedAt, x.DeletedAt = time.UnixMilli(created).UTC(), time.UnixMilli(updated).UTC(), time.UnixMilli(deleted).UTC()
		return x, err
	}, "SELECT "+nodeColumns+`, n.deleted_at, COALESCE(u.display_name, ''), (SELECT COUNT(*) FROM nodes c WHERE c.deleted_root_id = n.id)`+
		nodeFrom+"LEFT JOIN users u ON u.id = n.updated_by WHERE n.deleted_root_id = n.id ORDER BY n.deleted_at DESC, n.id")
}

func (t *tx) Undelete(rootID string) error {
	// Ans Ende, weil die alte Position inzwischen vergeben sein kann.
	if err := t.exec(`UPDATE nodes SET position = (SELECT COALESCE(MAX(position) + 1, 0) FROM nodes s
		WHERE s.parent_id IS NOT DISTINCT FROM nodes.parent_id AND s.deleted_at IS NULL) WHERE id = ?`, rootID); err != nil {
		return err
	}
	return t.exec("UPDATE nodes SET deleted_at = NULL, deleted_root_id = NULL WHERE deleted_root_id = ?", rootID)
}

const subtreeOfAny = `WITH RECURSIVE sub (id) AS (SELECT CAST(?1 AS TEXT) UNION SELECT c.id FROM nodes c JOIN sub ON c.parent_id = sub.id) `

func (t *tx) Purge(rootID string) error {
	// Ein Anhang, den ein anderer Eintrag verwendet, zieht dorthin um, statt dort eine Lücke zu hinterlassen.
	if err := t.exec(subtreeOfAny+`UPDATE files SET entry_id = (SELECT u.node_id FROM file_usages u WHERE u.file_id = files.id
			AND u.node_id NOT IN (SELECT id FROM sub) ORDER BY u.node_id LIMIT 1)
		WHERE entry_id IN (SELECT id FROM sub) AND deleted_at IS NULL
			AND EXISTS (SELECT 1 FROM file_usages u WHERE u.file_id = files.id AND u.node_id NOT IN (SELECT id FROM sub))`, rootID); err != nil {
		return err
	}
	files, err := collect(t, scanString, subtreeOfAny+"SELECT id FROM files WHERE entry_id IN (SELECT id FROM sub)", rootID)
	if err != nil {
		return err
	}
	for _, id := range files {
		if err := t.PurgeFile(id); err != nil {
			return err
		}
	}
	ids, err := collect(t, scanString, subtreeOfAny+"SELECT id FROM sub", rootID)
	if err != nil {
		return err
	}
	if err := t.unindex("kind <> 'file'", ids); err != nil {
		return err
	}
	// Fremdschlüssel prüft SQLite erst am Ende der Anweisung, der Teilbaum darf also in beliebiger Reihenfolge gehen.
	return t.exec("DELETE FROM nodes WHERE id IN (SELECT value FROM json_each(?))", jsonList(ids))
}

func (t *tx) unindex(kind string, ids []string) error {
	list := jsonList(ids)
	rows := "SELECT rowid FROM search_docs WHERE " + kind + " AND ref_id IN (SELECT value FROM json_each(?))"
	tables := []string{"search_fts", "search_tri", "search_docs"}
	if t.pg {
		tables = tables[2:]
	}
	for _, table := range tables {
		if err := t.exec("DELETE FROM "+table+" WHERE rowid IN ("+rows+")", list); err != nil {
			return err
		}
	}
	return nil
}

func (t *tx) TrashedFiles() ([]file.Trashed, error) {
	return collect(t, func(r *sql.Rows) (x file.Trashed, err error) {
		var at int64
		err = r.Scan(&x.ID, &x.Name, &x.Size, &at, &x.Home)
		x.DeletedAt = time.UnixMilli(at).UTC()
		return x, err
	}, `SELECT f.id, f.name, b.size, f.deleted_at, CASE WHEN f.entry_id IS NULL THEN 'root' ELSE COALESCE(n.acl_scope_id, '') END
		FROM files f JOIN file_versions v ON v.file_id = f.id AND v.version = f.version JOIN blobs b ON b.sha256 = v.sha256
		LEFT JOIN nodes n ON n.id = f.entry_id AND n.deleted_at IS NULL WHERE f.deleted_at IS NOT NULL ORDER BY f.deleted_at DESC, f.id`)
}

func (t *tx) UndeleteFile(id string) error {
	return t.one("UPDATE files SET deleted_at = NULL WHERE id = ? AND deleted_at IS NOT NULL", id)
}

func (t *tx) PurgeFile(id string) error {
	if err := t.unindex("kind = 'file'", []string{id}); err != nil {
		return err
	}
	return t.one("DELETE FROM files WHERE id = ?", id)
}

func (t *tx) OrphanBlobs() ([]string, error) {
	return collect(t, scanString, "SELECT sha256 FROM blobs WHERE NOT EXISTS (SELECT 1 FROM file_versions v WHERE v.sha256 = blobs.sha256)")
}

func (t *tx) ForgetBlob(sum string) error { return t.exec("DELETE FROM blobs WHERE sha256 = ?", sum) }

func (t *tx) IsUsedIn(fileID, nodeID string) (used bool, err error) {
	err = t.QueryRowContext(t.ctx, `SELECT EXISTS (SELECT 1 FROM file_usages u JOIN nodes n ON n.id = u.node_id
		WHERE u.file_id = ? AND u.node_id = ? AND n.deleted_at IS NULL)`, fileID, nodeID).Scan(&used)
	return used, err
}
