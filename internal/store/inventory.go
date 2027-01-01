package store

import (
	"context"
	"database/sql"
	"net/netip"
	"slices"
	"strings"
	"time"

	"racklore/internal/inventory"
	"racklore/internal/network"
	"racklore/internal/search"
)

func (db *DB) ViewInventory(ctx context.Context, fn func(inventory.Tx) error) error {
	return run(ctx, db.read, func(t *tx) error { return fn(t) })
}

func (db *DB) UpdateInventory(ctx context.Context, fn func(inventory.Tx) error) error {
	return run(ctx, db.write, func(t *tx) error { return fn(t) })
}

// entryFilter baut die Bedingung für nodes n JOIN entries e.
func (t *tx) entryFilter(f inventory.Filter, m search.Match, s inventory.Scopes) (string, []any) {
	where, args := []string{"n.deleted_at IS NULL"}, []any{}
	add := func(cond string, values ...any) { where, args = append(where, cond), append(args, values...) }
	if !s.All {
		add("n.acl_scope_id IN (SELECT value FROM json_each(?))", jsonList(s.IDs))
	}
	if m.Words != "" {
		hits, values := t.matching(m)
		add("n.id IN (SELECT ref_id FROM search_docs WHERE kind = 'entry' AND rowid IN ("+hits+"))", values...)
	}
	if f.Type != "" {
		add("e.type_id = ?", f.Type)
	}
	if f.Status != "" {
		add("e.status = ?", f.Status)
	}
	if f.Tag != "" {
		add("EXISTS (SELECT 1 FROM node_tags g WHERE g.node_id = n.id AND g.tag = ?)", f.Tag)
	}
	if f.Folder != "" {
		add(`n.id IN (WITH RECURSIVE sub (id) AS (SELECT id FROM nodes WHERE parent_id = ?
			UNION SELECT c.id FROM nodes c JOIN sub ON c.parent_id = sub.id) SELECT id FROM sub)`, f.Folder)
	}
	if f.Field != "" && f.Value != "" {
		// instr statt LIKE: Prozentzeichen und Unterstriche im Suchwert haben keine Sonderbedeutung.
		add(`EXISTS (SELECT 1 FROM field_values v JOIN type_fields t ON t.id = v.field_id
			WHERE v.node_id = n.id AND t.key = ? AND instr(lower(v.v_text), lower(?)) > 0)`, f.Field, f.Value)
	}
	return strings.Join(where, " AND "), args
}

func orderBy(o inventory.Order) (sqlText string, args []any) {
	dir := " ASC"
	if o.Desc {
		dir = " DESC"
	}
	switch o.By {
	case "", inventory.SortTitle:
		sqlText = "n.title COLLATE NOCASE" + dir
	case inventory.SortType:
		sqlText = "e.type_id" + dir
	case inventory.SortStatus:
		sqlText = "e.status = '', e.status" + dir
	case inventory.SortUpdated:
		sqlText = "n.updated_at" + dir
	case inventory.SortIP:
		const first = "(SELECT a.ip FROM interfaces i JOIN addresses a ON a.interface_id = i.id WHERE i.node_id = n.id ORDER BY a.ip LIMIT 1)"
		sqlText = first + " IS NULL, " + first + dir
	default:
		value := func(column string) string {
			args = append(args, o.By)
			return "(SELECT v." + column + " FROM field_values v JOIN type_fields t ON t.id = v.field_id WHERE v.node_id = n.id AND t.key = ?)"
		}
		// Einträge ohne Wert stehen immer hinten; Zahlen, Größen und Daten sortieren nach ihrem Zahlenwert.
		sqlText = value("v_text") + " IS NULL, " + value("v_num") + dir + ", " + value("v_text") + " COLLATE NOCASE" + dir
	}
	return sqlText + ", n.title COLLATE NOCASE, n.id", args
}

func (t *tx) Items(f inventory.Filter, m search.Match, o inventory.Order, s inventory.Scopes, p inventory.Page) ([]inventory.ListedEntry, int, error) {
	where, args := t.entryFilter(f, m, s)
	const from = " FROM nodes n JOIN entries e ON e.node_id = n.id WHERE "
	var total int
	if err := t.QueryRowContext(t.ctx, "SELECT COUNT(*)"+from+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	order, orderArgs := orderBy(o)
	items, err := collect(t, func(r *sql.Rows) (x inventory.ListedEntry, err error) {
		var at int64
		err = r.Scan(&x.ID, &x.Title, &x.Slug, &x.ParentID, &x.TypeID, &x.Status, &at, &x.ScopeID)
		x.UpdatedAt = time.UnixMilli(at).UTC()
		x.Fields, x.Tags, x.Addresses, x.Ports = map[string]string{}, []string{}, []string{}, []string{}
		return x, err
	}, "SELECT n.id, n.title, n.slug, COALESCE(n.parent_id, ''), e.type_id, e.status, n.updated_at, n.acl_scope_id"+from+where+
		" ORDER BY "+order+" LIMIT ? OFFSET ?", append(append(args, orderArgs...), p.Limit, p.Offset)...)
	if err != nil || len(items) == 0 {
		return items, total, err
	}

	index := make(map[string]*inventory.ListedEntry, len(items))
	ids := make([]string, len(items))
	for i := range items {
		index[items[i].ID], ids[i] = &items[i], items[i].ID
	}
	type pair struct{ id, key, value string }
	each := func(fn func(*inventory.ListedEntry, pair), query string) error {
		rows, err := collect(t, func(r *sql.Rows) (x pair, err error) { err = r.Scan(&x.id, &x.key, &x.value); return x, err }, query, jsonList(ids))
		for _, x := range rows {
			fn(index[x.id], x)
		}
		return err
	}
	const wanted = " IN (SELECT value FROM json_each(?)) "
	if err := each(func(i *inventory.ListedEntry, x pair) { i.Fields[x.key] = x.value },
		"SELECT v.node_id, t.key, v.v_text FROM field_values v JOIN type_fields t ON t.id = v.field_id WHERE v.node_id"+wanted); err != nil {
		return nil, 0, err
	}
	if err := each(func(i *inventory.ListedEntry, x pair) { i.Tags = append(i.Tags, x.value) },
		"SELECT node_id, '', tag FROM node_tags WHERE node_id"+wanted+"ORDER BY tag"); err != nil {
		return nil, 0, err
	}
	if err := each(func(i *inventory.ListedEntry, x pair) {
		if ip, ok := netip.AddrFromSlice([]byte(x.value)); ok {
			i.Addresses = append(i.Addresses, ip.Unmap().String())
		}
	}, "SELECT i.node_id, '', a.ip FROM interfaces i JOIN addresses a ON a.interface_id = i.id WHERE i.node_id"+wanted+"ORDER BY i.position, a.position"); err != nil {
		return nil, 0, err
	}
	type port struct {
		id string
		p  network.Port
	}
	ports, err := collect(t, func(r *sql.Rows) (x port, err error) {
		err = r.Scan(&x.id, &x.p.HostPort, &x.p.TargetPort, &x.p.Proto)
		return x, err
	}, "SELECT node_id, host_port, target_port, proto FROM ports WHERE node_id"+wanted+"ORDER BY position", jsonList(ids))
	for _, x := range ports {
		index[x.id].Ports = append(index[x.id].Ports, x.p.String())
	}
	return items, total, err
}

func (t *tx) MACs() ([]inventory.RawMAC, error) {
	return collect(t, func(r *sql.Rows) (m inventory.RawMAC, err error) {
		err = r.Scan(&m.EntryID, &m.MAC, &m.ScopeID)
		return m, err
	},
		"SELECT i.node_id, i.mac, n.acl_scope_id FROM interfaces i JOIN nodes n ON n.id = i.node_id WHERE i.mac <> '' AND n.deleted_at IS NULL ORDER BY i.node_id, i.position")
}

const refColumns = "n.id, n.title, n.slug, e.type_id, e.status, n.acl_scope_id"

func refTargets(r *inventory.EntryRef) []any {
	return []any{&r.ID, &r.Title, &r.Slug, &r.TypeID, &r.Status, &r.ScopeID}
}

func (t *tx) EntryRef(id string) (x inventory.EntryRef, err error) {
	err = t.QueryRowContext(t.ctx, "SELECT "+refColumns+" FROM nodes n JOIN entries e ON e.node_id = n.id WHERE n.id = ? AND n.deleted_at IS NULL", id).
		Scan(refTargets(&x)...)
	return x, notFound(err)
}

func (t *tx) Changes(f inventory.Filter, m search.Match, s inventory.Scopes, p inventory.Page) ([]inventory.Change, error) {
	where, args := t.entryFilter(f, m, s)
	return collect(t, func(r *sql.Rows) (c inventory.Change, err error) {
		var at int64
		err = r.Scan(append(refTargets(&c.Entry), &at, &c.Revision, &c.UserName)...)
		c.At = time.UnixMilli(at).UTC()
		return c, err
	}, "SELECT "+refColumns+`, r.created_at, r.revision, COALESCE(u.display_name, '')
		FROM revisions r JOIN nodes n ON n.id = r.node_id JOIN entries e ON e.node_id = n.id LEFT JOIN users u ON u.id = r.user_id
		WHERE `+where+" ORDER BY r.created_at DESC, r.node_id, r.revision DESC LIMIT ? OFFSET ?", append(args, p.Limit, p.Offset)...)
}

func (t *tx) Networks() ([]inventory.RawNetwork, error) {
	field := func(key string) string {
		return ", COALESCE((SELECT v_text FROM field_values v WHERE v.node_id = n.id AND v.field_id = 'network." + key + "'), '')"
	}
	nets, err := collect(t, func(r *sql.Rows) (x inventory.RawNetwork, err error) {
		err = r.Scan(append(refTargets(&x.Entry), &x.VLAN, &x.CIDR, &x.Gateway, &x.DHCPRange)...)
		return x, err
	}, "SELECT "+refColumns+field("vlan_id")+field("cidr")+field("gateway")+field("dhcp_range")+
		" FROM nodes n JOIN entries e ON e.node_id = n.id WHERE e.type_id = 'network' AND n.deleted_at IS NULL ORDER BY n.title, n.id")
	if err != nil {
		return nil, err
	}
	index := map[string]*inventory.RawNetwork{}
	for i := range nets {
		index[nets[i].Entry.ID] = &nets[i]
	}
	relations, err := t.Relations()
	for _, r := range relations {
		if n := index[r.TargetID]; n != nil {
			n.Members = append(n.Members, r.SourceID)
		}
		if n := index[r.SourceID]; n != nil {
			n.Members = append(n.Members, r.TargetID)
		}
	}
	return nets, err
}

func (t *tx) Addresses() ([]inventory.RawAddress, error) {
	list, err := collect(t, func(r *sql.Rows) (x inventory.RawAddress, err error) {
		var ip []byte
		err = r.Scan(append(refTargets(&x.Entry), &x.Interface, &ip)...)
		addr, _ := netip.AddrFromSlice(ip) // die Spalte erzwingt 16 Byte
		x.IP = addr.Unmap()
		return x, err
	}, "SELECT "+refColumns+`, i.name, a.ip FROM addresses a JOIN interfaces i ON i.id = a.interface_id
		JOIN nodes n ON n.id = i.node_id JOIN entries e ON e.node_id = n.id WHERE n.deleted_at IS NULL ORDER BY a.ip, n.title, n.id`)
	if err != nil {
		return nil, err
	}
	type applied struct{ id, ips string }
	found, err := collect(t, func(r *sql.Rows) (x applied, err error) { err = r.Scan(&x.id, &x.ips); return x, err },
		"SELECT node_id, applied FROM discovery_values WHERE key LIKE 'nic:%' AND applied IS NOT NULL")
	byNode := map[string][]string{}
	for _, f := range found {
		byNode[f.id] = append(byNode[f.id], strings.Split(f.ips, ", ")...)
	}
	for i, a := range list {
		list[i].Found = slices.Contains(byNode[a.Entry.ID], a.IP.String())
	}
	return list, err
}

func (t *tx) Reservations() ([]inventory.RawReservation, error) {
	return collect(t, func(r *sql.Rows) (x inventory.RawReservation, err error) {
		var ip []byte
		err = r.Scan(&x.NetworkID, &ip, &x.Purpose)
		addr, _ := netip.AddrFromSlice(ip) // die Spalte erzwingt 16 Byte
		x.IP = addr.Unmap()
		return x, err
	}, "SELECT node_id, ip, purpose FROM address_reservations ORDER BY ip")
}

func (t *tx) SaveReservation(r inventory.RawReservation, userID string, at time.Time) error {
	ip := r.IP.As16()
	return t.exec(`INSERT INTO address_reservations (node_id, ip, purpose, created_by, created_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (node_id, ip) DO UPDATE SET purpose = excluded.purpose`, r.NetworkID, ip[:], r.Purpose, nullable(userID), at.UnixMilli())
}

func (t *tx) DeleteReservation(networkID string, addr netip.Addr) (bool, error) {
	ip := addr.As16()
	res, err := t.ExecContext(t.ctx, "DELETE FROM address_reservations WHERE node_id = ? AND ip = ?", networkID, ip[:])
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func (t *tx) Dismissals() ([]inventory.Dismissal, error) {
	return collect(t, func(r *sql.Rows) (x inventory.Dismissal, err error) {
		return x, r.Scan(&x.Conflict, &x.EntryID)
	}, "SELECT conflict, node_id FROM conflict_dismissals")
}

func (t *tx) SaveDismissal(d inventory.Dismissal, userID string, at time.Time) error {
	return t.exec(`INSERT INTO conflict_dismissals (conflict, node_id, dismissed_by, dismissed_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (conflict, node_id) DO NOTHING`, d.Conflict, d.EntryID, nullable(userID), at.UnixMilli())
}

func (t *tx) DeleteDismissals(conflict string) error {
	return t.exec("DELETE FROM conflict_dismissals WHERE conflict = ?", conflict)
}

func (t *tx) Sockets() ([]inventory.RawSocket, error) {
	entry := func(alias string) string {
		return strings.NewReplacer("n.", alias+"n.", "e.", alias+"e.").Replace(refColumns)
	}
	pairs, err := collect(t, func(r *sql.Rows) (x [2]inventory.RawSocket, err error) {
		err = r.Scan(append(append(refTargets(&x[0].Entry), refTargets(&x[0].Peer)...), &x[0].Port, &x[1].Port)...)
		x[1].Entry, x[1].Peer = x[0].Peer, x[0].Entry
		return x, err
	}, "SELECT "+entry("a")+", "+entry("b")+`, c.a_port, c.b_port FROM cables c
		JOIN nodes an ON an.id = c.a_id JOIN entries ae ON ae.node_id = an.id JOIN nodes bn ON bn.id = c.b_id JOIN entries be ON be.node_id = bn.id
		WHERE an.deleted_at IS NULL AND bn.deleted_at IS NULL AND (c.a_port <> '' OR c.b_port <> '') ORDER BY c.id`)
	out := []inventory.RawSocket{}
	for _, p := range pairs {
		for _, s := range p {
			if s.Port != "" {
				out = append(out, s)
			}
		}
	}
	return out, err
}

func (t *tx) Racks() ([]inventory.RawRack, error) {
	return collect(t, func(r *sql.Rows) (x inventory.RawRack, err error) {
		var units float64
		err = r.Scan(append(refTargets(&x.Entry), &units, &x.Location)...)
		x.Units = int(units)
		return x, err
	}, "SELECT "+refColumns+`, COALESCE((SELECT v_num FROM field_values v WHERE v.node_id = n.id AND v.field_id = 'rack.units'), 0),
			COALESCE((SELECT v_text FROM field_values v WHERE v.node_id = n.id AND v.field_id = 'rack.location'), '')
		FROM nodes n JOIN entries e ON e.node_id = n.id WHERE e.type_id = 'rack' AND n.deleted_at IS NULL ORDER BY n.title, n.id`)
}

func (t *tx) Placements() ([]inventory.RawPlacement, error) {
	return collect(t, func(r *sql.Rows) (x inventory.RawPlacement, err error) {
		err = r.Scan(append(refTargets(&x.Entry), &x.RackID, &x.Unit, &x.Height, &x.Face)...)
		return x, err
	}, "SELECT "+refColumns+`, p.rack_id, p.unit, p.height, p.face FROM rack_placements p
		JOIN nodes n ON n.id = p.node_id JOIN entries e ON e.node_id = n.id WHERE n.deleted_at IS NULL ORDER BY p.unit DESC, p.face`)
}

func (t *tx) SavePlacement(nodeID, rackID string, p inventory.Placement) error {
	return t.exec("INSERT INTO rack_placements (node_id, rack_id, unit, height, face) VALUES (?, ?, ?, ?, ?)"+
		" ON CONFLICT (node_id) DO UPDATE SET rack_id = excluded.rack_id, unit = excluded.unit, height = excluded.height, face = excluded.face",
		nodeID, rackID, p.Unit, p.Height, p.Face)
}

func (t *tx) DeletePlacement(nodeID string) error {
	return t.exec("DELETE FROM rack_placements WHERE node_id = ?", nodeID)
}
