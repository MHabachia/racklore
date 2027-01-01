package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"racklore/internal/cable"
)

func (db *DB) ViewCables(ctx context.Context, fn func(cable.Tx) error) error {
	return run(ctx, db.read, func(t *tx) error { return fn(t) })
}

func (db *DB) UpdateCables(ctx context.Context, fn func(cable.Tx) error) error {
	return run(ctx, db.write, func(t *tx) error { return fn(t) })
}

func (t *tx) Devices() ([]cable.Device, error) {
	return collect(t, func(r *sql.Rows) (d cable.Device, err error) {
		d.Node.Tags = []string{}
		err = r.Scan(append(graphTargets(&d.Node), &d.Kind, &d.Icon, &d.Infra)...)
		return d, err
	}, `SELECT n.id, n.title, n.slug, e.type_id, e.status, n.acl_scope_id,
			COALESCE((SELECT v.v_text FROM field_values v JOIN type_fields f ON f.id = v.field_id WHERE v.node_id = n.id AND f.key = 'device_type'), ''),
			e.icon, y.category <> 'doc'
		FROM nodes n JOIN entries e ON e.node_id = n.id JOIN entry_types y ON y.id = e.type_id
		WHERE n.deleted_at IS NULL ORDER BY n.title, n.id`)
}

const cableColumns = `SELECT c.id, c.a_id, c.a_port, c.b_id, c.b_port, c.untagged, c.tagged, c.medium, c.speed, c.label, c.note FROM cables c
	JOIN nodes a ON a.id = c.a_id AND a.deleted_at IS NULL JOIN nodes b ON b.id = c.b_id AND b.deleted_at IS NULL`

func scanCable(scan func(...any) error) (c cable.Cable, err error) {
	var tagged string
	if err := scan(&c.ID, &c.A.EntryID, &c.A.Port, &c.B.EntryID, &c.B.Port, &c.Untagged, &tagged, &c.Medium, &c.Speed, &c.Label, &c.Note); err != nil {
		return c, err
	}
	return c, json.Unmarshal([]byte(tagged), &c.Tagged)
}

func (t *tx) Cables() ([]cable.Cable, error) {
	return collect(t, func(r *sql.Rows) (cable.Cable, error) { return scanCable(r.Scan) }, cableColumns+" ORDER BY c.id")
}

func (t *tx) Cable(id string) (cable.Cable, error) {
	c, err := scanCable(t.QueryRowContext(t.ctx, cableColumns+" WHERE c.id = ?", id).Scan)
	return c, notFound(err)
}

func (t *tx) InsertCable(c cable.Cable, userID string, at time.Time) error {
	tagged, err := json.Marshal(c.Tagged)
	if err != nil {
		return err
	}
	return t.exec(`INSERT INTO cables (id, a_id, a_port, b_id, b_port, untagged, tagged, medium, speed, label, note, created_by, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, c.ID, c.A.EntryID, c.A.Port, c.B.EntryID, c.B.Port, c.Untagged, string(tagged),
		c.Medium, c.Speed, c.Label, c.Note, nullable(userID), at.UnixMilli())
}

func (t *tx) UpdateCable(c cable.Cable) error {
	tagged, err := json.Marshal(c.Tagged)
	if err != nil {
		return err
	}
	return t.exec(`UPDATE cables SET a_id = ?, a_port = ?, b_id = ?, b_port = ?, untagged = ?, tagged = ?, medium = ?, speed = ?, label = ?, note = ? WHERE id = ?`,
		c.A.EntryID, c.A.Port, c.B.EntryID, c.B.Port, c.Untagged, string(tagged), c.Medium, c.Speed, c.Label, c.Note, c.ID)
}

func (t *tx) DeleteCable(id string) error { return t.exec("DELETE FROM cables WHERE id = ?", id) }
