package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/netip"
	"time"
	"uuid"

	"racklore/internal/access"
	"racklore/internal/entrytype"
	"racklore/internal/network"
	"racklore/internal/node"
	"racklore/internal/problem"
)

func (db *DB) ViewNodes(ctx context.Context, fn func(node.Tx) error) error {
	return run(ctx, db.read, func(t *tx) error { return fn(t) })
}

func (db *DB) UpdateNodes(ctx context.Context, fn func(node.Tx) error) error {
	return run(ctx, db.write, func(t *tx) error { return fn(t) })
}

const nodeColumns = `n.id, n.kind, COALESCE(n.parent_id, ''), n.title, n.slug, n.acl_scope_id,
	COALESCE(e.type_id, ''), COALESCE(e.status, ''),
	COALESCE(e.icon, ''), COALESCE(dt.v_text, ''), n.created_at, n.updated_at`

const deviceTypeJoin = " LEFT JOIN field_values dt ON dt.node_id = e.node_id AND dt.field_id = e.type_id || '." + entrytype.DeviceTypeKey + "' "

const nodeFrom = " FROM nodes n LEFT JOIN entries e ON e.node_id = n.id" + deviceTypeJoin

func nodeTargets(n *node.Node, created, updated *int64) []any {
	return []any{&n.ID, &n.Kind, &n.ParentID, &n.Title, &n.Slug, &n.ScopeID, &n.TypeID, &n.Status, &n.Icon, &n.DeviceType, created, updated}
}

func scanNode(r *sql.Rows) (n node.Node, err error) {
	var created, updated int64
	err = r.Scan(nodeTargets(&n, &created, &updated)...)
	n.CreatedAt, n.UpdatedAt = time.UnixMilli(created).UTC(), time.UnixMilli(updated).UTC()
	return n, err
}

func (t *tx) Node(id string) (n node.Node, err error) {
	var created, updated int64
	err = t.QueryRowContext(t.ctx, "SELECT "+nodeColumns+nodeFrom+"WHERE n.id = ? AND n.deleted_at IS NULL", id).
		Scan(nodeTargets(&n, &created, &updated)...)
	n.CreatedAt, n.UpdatedAt = time.UnixMilli(created).UTC(), time.UnixMilli(updated).UTC()
	return n, notFound(err)
}

func (t *tx) Nodes(scopeIDs []string, all bool) ([]node.Node, error) {
	query, args := "SELECT "+nodeColumns+nodeFrom+"WHERE n.deleted_at IS NULL", []any{}
	if !all {
		query += " AND n.acl_scope_id IN (SELECT value FROM json_each(?))"
		args = append(args, jsonList(scopeIDs))
	}
	return collect(t, scanNode, query+" ORDER BY n.parent_id, n.position, n.id", args...)
}

func (t *tx) Subtree(id string) ([]node.Node, error) {
	return collect(t, scanNode, `WITH RECURSIVE sub (id) AS (
			SELECT id FROM nodes WHERE id = ? AND deleted_at IS NULL
			UNION
			SELECT c.id FROM nodes c JOIN sub ON c.parent_id = sub.id WHERE c.deleted_at IS NULL
		) SELECT `+nodeColumns+nodeFrom+"JOIN sub ON sub.id = n.id", id)
}

func (t *tx) ChildIDs(parentID string) ([]string, error) {
	return collect(t, scanString,
		"SELECT id FROM nodes WHERE parent_id IS NOT DISTINCT FROM ? AND deleted_at IS NULL ORDER BY position, id", nullable(parentID))
}

func (t *tx) InsertNode(n node.Node, userID string) error {
	return t.exec(`INSERT INTO nodes (id, kind, parent_id, position, title, slug, acl_scope_id, created_by, updated_by, created_at, updated_at)
		VALUES (?1, ?2, ?3, (SELECT COALESCE(MAX(position) + 1, 0) FROM nodes WHERE parent_id IS NOT DISTINCT FROM ?3), ?4, ?5, ?6, ?7, ?8, ?9, ?10)`,
		n.ID, n.Kind, nullable(n.ParentID), n.Title, n.Slug, n.ScopeID, nullable(userID), nullable(userID),
		n.CreatedAt.UnixMilli(), n.UpdatedAt.UnixMilli())
}

func (t *tx) RenameNode(id, title, slug, userID string, at time.Time) error {
	return t.exec("UPDATE nodes SET title = ?, slug = ?, updated_by = ?, updated_at = ? WHERE id = ?",
		title, slug, nullable(userID), at.UnixMilli(), id)
}

func (t *tx) PlaceNode(id, parentID string, position int) error {
	return t.exec("UPDATE nodes SET parent_id = ?1, position = ?2 WHERE id = ?3 AND (parent_id IS DISTINCT FROM ?1 OR position <> ?2)",
		nullable(parentID), position, id)
}

func (t *tx) MarkDeleted(ids []string, rootID, userID string, at time.Time) error {
	return t.exec(`UPDATE nodes SET deleted_at = ?, deleted_root_id = ?, updated_by = ?
		WHERE id IN (SELECT value FROM json_each(?))`, at.UnixMilli(), rootID, nullable(userID), jsonList(ids))
}

func (t *tx) InsertEntry(id, typeID string) error {
	return t.exec("INSERT INTO entries (node_id, type_id, revision) VALUES (?, ?, 0)", id, typeID)
}

func (t *tx) BumpRevision(id string) error {
	return t.exec("UPDATE entries SET revision = revision + 1 WHERE node_id = ?", id)
}

func (t *tx) SaveEntry(id string, expected int64, c node.Content, values map[string]entrytype.Value) (bool, error) {
	res, err := t.ExecContext(t.ctx,
		"UPDATE entries SET status = ?, icon = ?, body_md = ?, revision = revision + 1 WHERE node_id = ? AND revision = ?",
		c.Status, *c.Icon, c.Body, id, expected)
	if err != nil {
		return false, err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return false, err
	}

	for _, table := range []string{"field_values", "interfaces", "ports", "node_tags"} {
		if err := t.exec("DELETE FROM "+table+" WHERE node_id = ?", id); err != nil {
			return false, err
		}
	}
	for fieldID, v := range values {
		if err := t.exec("INSERT INTO field_values (node_id, field_id, v_text, v_num) VALUES (?, ?, ?, ?)",
			id, fieldID, v.Text, v.Num); err != nil {
			return false, err
		}
	}
	for _, tag := range c.Tags {
		if err := t.exec("INSERT INTO node_tags (node_id, tag) VALUES (?, ?)", id, tag); err != nil {
			return false, err
		}
	}
	for i, nic := range c.Interfaces {
		nicID := uuid.NewV7().String()
		if err := t.exec("INSERT INTO interfaces (id, node_id, name, mac, position) VALUES (?, ?, ?, ?, ?)",
			nicID, id, nic.Name, nic.MAC, i); err != nil {
			return false, err
		}
		for j, raw := range nic.Addresses {
			ip, err := netip.ParseAddr(raw)
			if err != nil {
				return false, fmt.Errorf("adresse %q: %w", raw, err)
			}
			b := ip.As16()
			if err := t.exec("INSERT INTO addresses (interface_id, ip, position) VALUES (?, ?, ?)", nicID, b[:], j); err != nil {
				return false, err
			}
		}
	}
	for i, p := range c.Ports {
		if err := t.exec("INSERT INTO ports (node_id, position, bind_ip, host_port, target_port, proto) VALUES (?, ?, ?, ?, ?, ?)",
			id, i, p.BindIP, p.HostPort, p.TargetPort, p.Proto); err != nil {
			return false, err
		}
	}
	return true, nil
}

func (t *tx) Entry(id string) (e node.Entry, err error) {
	var created, updated int64
	err = t.QueryRowContext(t.ctx, "SELECT "+nodeColumns+`, e.body_md, e.revision, COALESCE(u.display_name, '')
		FROM nodes n JOIN entries e ON e.node_id = n.id`+deviceTypeJoin+`LEFT JOIN users u ON u.id = n.updated_by
		WHERE n.id = ? AND n.deleted_at IS NULL`, id).
		Scan(append(nodeTargets(&e.Node, &created, &updated), &e.Body, &e.Revision, &e.UpdatedBy)...)
	if err != nil {
		return e, notFound(err)
	}
	e.CreatedAt, e.UpdatedAt = time.UnixMilli(created).UTC(), time.UnixMilli(updated).UTC()
	if e.Review, err = t.review(id); err != nil {
		return e, err
	}

	type pair struct{ key, value string }
	pairs, err := collect(t, func(r *sql.Rows) (p pair, err error) { err = r.Scan(&p.key, &p.value); return p, err },
		"SELECT f.key, v.v_text FROM field_values v JOIN type_fields f ON f.id = v.field_id WHERE v.node_id = ?", id)
	if err != nil {
		return e, err
	}
	e.Fields = make(map[string]string, len(pairs))
	for _, p := range pairs {
		e.Fields[p.key] = p.value
	}

	if e.Tags, err = collect(t, scanString, "SELECT tag FROM node_tags WHERE node_id = ? ORDER BY tag", id); err != nil {
		return e, err
	}
	if e.Interfaces, err = t.interfaces(id); err != nil {
		return e, err
	}
	e.Ports, err = collect(t, func(r *sql.Rows) (p network.Port, err error) {
		err = r.Scan(&p.BindIP, &p.HostPort, &p.TargetPort, &p.Proto)
		return p, err
	}, "SELECT bind_ip, host_port, target_port, proto FROM ports WHERE node_id = ? ORDER BY position", id)
	return e, err
}

func (t *tx) interfaces(nodeID string) ([]network.Interface, error) {
	type row struct {
		id, name, mac string
		ip            []byte
	}
	rows, err := collect(t, func(r *sql.Rows) (x row, err error) { err = r.Scan(&x.id, &x.name, &x.mac, &x.ip); return x, err },
		`SELECT i.id, i.name, i.mac, a.ip FROM interfaces i LEFT JOIN addresses a ON a.interface_id = i.id
		 WHERE i.node_id = ? ORDER BY i.position, a.position`, nodeID)
	if err != nil {
		return nil, err
	}
	out, last := []network.Interface{}, ""
	for _, r := range rows {
		if r.id != last {
			out, last = append(out, network.Interface{Name: r.name, MAC: r.mac, Addresses: []string{}}), r.id
		}
		if ip, ok := netip.AddrFromSlice(r.ip); ok {
			nic := &out[len(out)-1]
			nic.Addresses = append(nic.Addresses, ip.Unmap().String())
		}
	}
	return out, nil
}

func (t *tx) OwnScope(nodeID string) (string, error) {
	ids, err := collect(t, scanString, "SELECT id FROM acl_scopes WHERE node_id = ?", nodeID)
	if err != nil || len(ids) == 0 {
		return "", err
	}
	return ids[0], nil
}

func (t *tx) InsertScope(id, nodeID, parentID string) error {
	return t.exec("INSERT INTO acl_scopes (id, node_id, parent_id) VALUES (?, ?, ?)", id, nodeID, parentID)
}

func (t *tx) DeleteScope(id string) error { return t.exec("DELETE FROM acl_scopes WHERE id = ?", id) }

func (t *tx) SetScopeParent(id, parentID string) error {
	return t.exec("UPDATE acl_scopes SET parent_id = ? WHERE id = ?", parentID, id)
}

func (t *tx) Rescope(rootID, from, to string) error {
	const subtree = `WITH RECURSIVE sub (id) AS (
		SELECT CAST(?1 AS TEXT) UNION SELECT c.id FROM nodes c JOIN sub ON c.parent_id = sub.id
	) `
	if err := t.exec(subtree+"UPDATE nodes SET acl_scope_id = ?3 WHERE acl_scope_id = ?2 AND id IN (SELECT id FROM sub)",
		rootID, from, to); err != nil {
		return err
	}
	return t.exec(subtree+"UPDATE acl_scopes SET parent_id = ?3 WHERE parent_id = ?2 AND id <> ?3 AND node_id IN (SELECT id FROM sub)",
		rootID, from, to)
}

func (t *tx) ReplaceRules(scopeID string, rules map[string]access.Level) error {
	if err := t.exec("DELETE FROM acl_rules WHERE scope_id = ?", scopeID); err != nil {
		return err
	}
	for role, level := range rules {
		err := t.one("INSERT INTO acl_rules (scope_id, role_id, level) SELECT CAST(? AS TEXT), id, CAST(? AS INTEGER) FROM roles WHERE id = ?", scopeID, level, role)
		if errors.Is(err, problem.ErrNotFound) {
			return problem.Invalid("rules", "invalid_option")
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (t *tx) ScopeRules(scopeID string) (map[string]access.Level, error) {
	rules, err := collect(t, func(r *sql.Rows) (x access.Rule, err error) { err = r.Scan(&x.RoleID, &x.Level); return x, err },
		"SELECT role_id, level FROM acl_rules WHERE scope_id = ?", scopeID)
	out := make(map[string]access.Level, len(rules))
	for _, r := range rules {
		out[r.RoleID] = r.Level
	}
	return out, err
}

func (t *tx) ScopeParent(scopeID string) (parent string, err error) {
	err = t.QueryRowContext(t.ctx, "SELECT COALESCE(parent_id, '') FROM acl_scopes WHERE id = ?", scopeID).Scan(&parent)
	return parent, notFound(err)
}
