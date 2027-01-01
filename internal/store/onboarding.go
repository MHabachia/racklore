package store

import "context"

func (db *DB) Filled(ctx context.Context) (entries, network bool, err error) {
	err = run(ctx, db.read, func(t *tx) error {
		return t.QueryRowContext(ctx, `SELECT
			EXISTS (SELECT 1 FROM entries e JOIN nodes n ON n.id = e.node_id WHERE n.deleted_at IS NULL AND e.type_id <> 'network'),
			EXISTS (SELECT 1 FROM field_values v JOIN nodes n ON n.id = v.node_id WHERE n.deleted_at IS NULL AND v.field_id = 'network.cidr' AND v.v_text <> '')`).
			Scan(&entries, &network)
	})
	return entries, network, err
}
