package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/netip"
	"time"

	"racklore/internal/discovery"
	"racklore/internal/relation"
)

func (db *DB) ViewDiscovery(ctx context.Context, fn func(discovery.Tx) error) error {
	return run(ctx, db.read, func(t *tx) error { return fn(t) })
}

func (db *DB) UpdateDiscovery(ctx context.Context, fn func(discovery.Tx) error) error {
	return run(ctx, db.write, func(t *tx) error { return fn(t) })
}

func (t *tx) Sources() ([]discovery.Source, error) {
	return collect(t, func(r *sql.Rows) (s discovery.Source, err error) {
		var config, hints string
		var next, created int64
		var scanned, succeeded sql.NullInt64
		if err = r.Scan(&s.ID, &s.Kind, &s.Name, &config, &s.Secret, &s.Interval, &next, &scanned, &succeeded, &s.Error, &s.Fails, &hints, &created, &s.Count); err != nil {
			return s, err
		}
		s.NextAt, s.CreatedAt = time.UnixMilli(next).UTC(), time.UnixMilli(created).UTC()
		s.ScannedAt, s.SucceededAt = fromOptional(scanned), fromOptional(succeeded)
		return s, errors.Join(json.Unmarshal([]byte(config), &s.Config), json.Unmarshal([]byte(hints), &s.Hints))
	}, `SELECT id, kind, name, config, secret, interval_s, next_at, scanned_at, succeeded_at, error, fails, hints, created_at,
		(SELECT COUNT(*) FROM discovery_items i WHERE i.source_id = s.id AND i.missing_since IS NULL)
		FROM discovery_sources s ORDER BY name COLLATE NOCASE, id`)
}

func (t *tx) SaveSource(s discovery.Source) error {
	config, err := json.Marshal(s.Config)
	if err != nil {
		return err
	}
	return t.exec(`INSERT INTO discovery_sources (id, kind, name, config, secret, interval_s, next_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name, config = excluded.config, secret = excluded.secret, interval_s = excluded.interval_s, next_at = excluded.next_at`,
		s.ID, s.Kind, s.Name, string(config), s.Secret, s.Interval, s.NextAt.UnixMilli(), s.CreatedAt.UnixMilli())
}

func (t *tx) DeleteSource(id string) error {
	if err := t.one("DELETE FROM discovery_sources WHERE id = ?", id); err != nil {
		return err
	}
	return t.exec("DELETE FROM discovery_values WHERE node_id NOT IN (SELECT node_id FROM discovery_items WHERE node_id IS NOT NULL)")
}

func (t *tx) RecordScan(s discovery.Source) error {
	hints, err := json.Marshal(append([]discovery.Hint{}, s.Hints...))
	if err != nil {
		return err
	}
	return t.exec("UPDATE discovery_sources SET next_at = ?, scanned_at = ?, succeeded_at = ?, error = ?, fails = ?, hints = ? WHERE id = ?",
		s.NextAt.UnixMilli(), optionalTime(s.ScannedAt), optionalTime(s.SucceededAt), s.Error, s.Fails, string(hints), s.ID)
}

func (t *tx) FoundItems(sourceID string) ([]*discovery.Item, error) {
	return collect(t, func(r *sql.Rows) (*discovery.Item, error) {
		var data string
		var first, last int64
		var missing sql.NullInt64
		i := &discovery.Item{}
		if err := r.Scan(&i.SourceID, &i.SourceKind, &i.SourceName, &data, &i.NodeID, &i.Ignored, &first, &last, &missing); err != nil {
			return nil, err
		}
		i.FirstSeen, i.LastSeen, i.MissingSince = time.UnixMilli(first).UTC(), time.UnixMilli(last).UTC(), fromOptional(missing)
		return i, json.Unmarshal([]byte(data), &i.Object)
	}, `SELECT i.source_id, s.kind, s.name, i.data, COALESCE(i.node_id, ''), i.ignored, i.first_seen, i.last_seen, i.missing_since
		FROM discovery_items i JOIN discovery_sources s ON s.id = i.source_id WHERE CAST(?1 AS TEXT) = '' OR i.source_id = ?1 ORDER BY i.source_id, i.ref`, sourceID)
}

func (t *tx) SaveItem(i *discovery.Item) error {
	data, err := json.Marshal(i.Object)
	if err != nil {
		return err
	}
	return t.exec(`INSERT INTO discovery_items (source_id, ref, data, first_seen, last_seen, missing_since) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (source_id, ref) DO UPDATE SET data = excluded.data, last_seen = excluded.last_seen, missing_since = excluded.missing_since`,
		i.SourceID, i.Ref, string(data), i.FirstSeen.UnixMilli(), i.LastSeen.UnixMilli(), optionalTime(i.MissingSince))
}

func (t *tx) SeenItems(sourceID string, refs []string, at time.Time) error {
	return t.exec("UPDATE discovery_items SET last_seen = ? WHERE source_id = ? AND ref IN (SELECT value FROM json_each(?))", at.UnixMilli(), sourceID, jsonList(refs))
}

func (t *tx) DeleteItems(sourceID string, refs []string) error {
	return t.exec("DELETE FROM discovery_items WHERE source_id = ? AND ref IN (SELECT value FROM json_each(?))", sourceID, jsonList(refs))
}

func (t *tx) AssignItem(sourceID, ref, nodeID string) error {
	return t.one("UPDATE discovery_items SET node_id = ? WHERE source_id = ? AND ref = ?", nullable(nodeID), sourceID, ref)
}

func (t *tx) IgnoreItem(sourceID, ref string, ignored bool) error {
	return t.one("UPDATE discovery_items SET ignored = ? WHERE source_id = ? AND ref = ?", ignored, sourceID, ref)
}

func (t *tx) Identities() ([]discovery.Identity, error) {
	const field = "COALESCE((SELECT v.v_text FROM field_values v WHERE v.node_id = n.id AND v.field_id = "
	list, err := collect(t, func(r *sql.Rows) (e discovery.Identity, err error) {
		err = r.Scan(&e.ID, &e.ParentID, &e.Title, &e.Slug, &e.TypeID, &e.VLAN, &e.CIDR)
		return e, err
	}, "SELECT n.id, COALESCE(n.parent_id, ''), n.title, n.slug, e.type_id, "+field+"'network.vlan_id'), ''), "+field+`'network.cidr'), '')
		FROM nodes n JOIN entries e ON e.node_id = n.id WHERE n.deleted_at IS NULL ORDER BY n.id`)
	if err != nil {
		return nil, err
	}
	index := make(map[string]int, len(list))
	for i, e := range list {
		index[e.ID] = i
	}
	type row struct {
		node, mac string
		ip        []byte
	}
	rows, err := collect(t, func(r *sql.Rows) (x row, err error) { err = r.Scan(&x.node, &x.mac, &x.ip); return x, err },
		"SELECT i.node_id, i.mac, a.ip FROM interfaces i LEFT JOIN addresses a ON a.interface_id = i.id ORDER BY i.node_id, i.position, a.position")
	for _, x := range rows {
		i, ok := index[x.node]
		if !ok {
			continue
		}
		e := &list[i]
		if x.mac != "" && (len(e.MACs) == 0 || e.MACs[len(e.MACs)-1] != x.mac) {
			e.MACs = append(e.MACs, x.mac)
		}
		if ip, ok := netip.AddrFromSlice(x.ip); ok {
			e.IPs = append(e.IPs, ip.Unmap().String())
		}
	}
	return list, err
}

func (t *tx) Values(nodeID string) (map[string]discovery.Value, error) {
	type row struct {
		key string
		v   discovery.Value
	}
	rows, err := collect(t, func(r *sql.Rows) (x row, err error) {
		var applied sql.NullString
		if err = r.Scan(&x.key, &applied, &x.v.Found); applied.Valid {
			x.v.Applied = &applied.String
		}
		return x, err
	}, "SELECT key, applied, found FROM discovery_values WHERE node_id = ?", nodeID)
	out := make(map[string]discovery.Value, len(rows))
	for _, x := range rows {
		out[x.key] = x.v
	}
	return out, err
}

func (t *tx) Deviations() (map[string]map[string]string, error) {
	rows, err := collect(t, func(r *sql.Rows) (x [3]string, err error) { err = r.Scan(&x[0], &x[1], &x[2]); return x, err },
		"SELECT node_id, key, found FROM discovery_values WHERE found <> ''")
	out := map[string]map[string]string{}
	for _, x := range rows {
		if out[x[0]] == nil {
			out[x[0]] = map[string]string{}
		}
		out[x[0]][x[1]] = x[2]
	}
	return out, err
}

func (t *tx) ReplaceValues(nodeID string, values map[string]discovery.Value) error {
	if err := t.exec("DELETE FROM discovery_values WHERE node_id = ?", nodeID); err != nil {
		return err
	}
	for key, v := range values {
		var applied any
		if v.Applied != nil {
			applied = *v.Applied
		}
		if err := t.exec("INSERT INTO discovery_values (node_id, key, applied, found) VALUES (?, ?, ?, ?)", nodeID, key, applied, v.Found); err != nil {
			return err
		}
	}
	return nil
}

func (t *tx) RelationKeys() (map[relation.Relation]string, error) {
	list, err := collect(t, func(r *sql.Rows) (x relation.Relation, err error) {
		err = r.Scan(&x.ID, &x.SourceID, &x.TargetID, &x.Type)
		return x, err
	}, "SELECT id, source_id, target_id, type FROM relations")
	out := make(map[relation.Relation]string, len(list))
	for _, r := range list {
		id := r.ID
		r.ID = ""
		out[r] = id
	}
	return out, err
}

func (t *tx) AutoRelations() ([]discovery.AutoRelation, error) {
	return collect(t, func(r *sql.Rows) (a discovery.AutoRelation, err error) {
		err = r.Scan(&a.Source, &a.Target, &a.Type, &a.Origin, &a.RelationID, &a.Note)
		return a, err
	}, `SELECT d.source_node, d.target_node, d.type, d.origin, COALESCE(d.relation_id, ''), COALESCE(r.note, '')
		FROM discovery_relations d LEFT JOIN relations r ON r.id = d.relation_id`)
}

func (t *tx) SaveAutoRelation(a discovery.AutoRelation) error {
	return t.exec("INSERT INTO discovery_relations (source_node, target_node, type, origin, relation_id) VALUES (?, ?, ?, ?, ?)",
		a.Source, a.Target, a.Type, a.Origin, nullable(a.RelationID))
}

func (t *tx) DeleteAutoRelation(a discovery.AutoRelation) error {
	return t.exec("DELETE FROM discovery_relations WHERE source_node = ? AND target_node = ? AND type = ?", a.Source, a.Target, a.Type)
}
