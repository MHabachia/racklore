package store

import (
	"context"
	"database/sql"
	"slices"
	"time"

	"racklore/internal/inventory"
	"racklore/internal/leak"
	"racklore/internal/monitor"
	"racklore/internal/node"
	"racklore/internal/problem"
)

func (t *tx) MarkReviewed(id, userID string, at time.Time) error {
	return t.exec("UPDATE entries SET reviewed_at = ?, reviewed_by = ? WHERE node_id = ?", at.UnixMilli(), nullable(userID), id)
}

func (t *tx) SetReviewDays(id string, days *int) error {
	var value any
	if days != nil {
		value = *days
	}
	return t.exec("UPDATE entries SET review_days = ? WHERE node_id = ?", value, id)
}

func (t *tx) review(id string) (r node.Review, err error) {
	var at, days sql.NullInt64
	err = t.QueryRowContext(t.ctx, `SELECT e.reviewed_at, COALESCE(u.display_name, ''), e.review_days
		FROM entries e LEFT JOIN users u ON u.id = e.reviewed_by WHERE e.node_id = ?`, id).Scan(&at, &r.By, &days)
	r.At = fromOptional(at)
	if days.Valid {
		n := int(days.Int64)
		r.Days = &n
	}
	return r, err
}

func (t *tx) Overdue(now time.Time, defaultDays int, scopes []string, all bool, limit int) ([]node.Due, error) {
	const last = "CASE WHEN e.reviewed_at > n.updated_at THEN e.reviewed_at ELSE n.updated_at END"
	query, args := "SELECT "+nodeColumns+", "+last+" AS since"+nodeFrom+
		`WHERE n.kind = 'entry' AND n.deleted_at IS NULL AND e.status <> 'retired' AND COALESCE(e.review_days, CAST(? AS INTEGER)) > 0
		AND `+last+" + CAST(COALESCE(e.review_days, CAST(? AS INTEGER)) AS BIGINT) * 86400000 <= ?", []any{defaultDays, defaultDays, now.UnixMilli()}
	if !all {
		query += " AND n.acl_scope_id IN (SELECT value FROM json_each(?))"
		args = append(args, jsonList(scopes))
	}
	return collect(t, func(r *sql.Rows) (d node.Due, err error) {
		var created, updated, since int64
		err = r.Scan(append(nodeTargets(&d.Node, &created, &updated), &since)...)
		d.CreatedAt, d.UpdatedAt, d.Since = time.UnixMilli(created).UTC(), time.UnixMilli(updated).UTC(), time.UnixMilli(since).UTC()
		return d, err
	}, query+" ORDER BY since, n.id LIMIT ?", append(args, limit)...)
}

func (t *tx) ReplaceSecretHints(id string, found []leak.Finding) error {
	keep := make([]string, len(found))
	for i, f := range found {
		keep[i] = f.Fingerprint
	}
	if err := t.exec("DELETE FROM secret_hints WHERE node_id = ? AND fingerprint NOT IN (SELECT value FROM json_each(?))", id, jsonList(keep)); err != nil {
		return err
	}
	for _, f := range found {
		if err := t.exec(`INSERT INTO secret_hints (node_id, fingerprint, rule, line) VALUES (?, ?, ?, ?)
			ON CONFLICT (node_id, fingerprint) DO UPDATE SET line = excluded.line`, id, f.Fingerprint, f.Rule, f.Line); err != nil {
			return err
		}
	}
	return nil
}

func (t *tx) DismissSecretHint(id, fingerprint string) error {
	// Im Editor kann ein Fund bestätigt werden, bevor der Text gespeichert ist.
	return t.exec(`INSERT INTO secret_hints (node_id, fingerprint, rule, line, dismissed) VALUES (?, ?, '', 0, 1)
		ON CONFLICT (node_id, fingerprint) DO UPDATE SET dismissed = 1`, id, fingerprint)
}

func (t *tx) DismissedSecretHints(id string) ([]string, error) {
	return collect(t, scanString, "SELECT fingerprint FROM secret_hints WHERE node_id = ? AND dismissed = 1", id)
}

func (t *tx) SecretHints() ([]node.Hinted, error) {
	return collect(t, func(r *sql.Rows) (h node.Hinted, err error) {
		var created, updated int64
		err = r.Scan(append(nodeTargets(&h.Node, &created, &updated), &h.Count)...)
		h.CreatedAt, h.UpdatedAt = time.UnixMilli(created).UTC(), time.UnixMilli(updated).UTC()
		return h, err
	}, "SELECT "+nodeColumns+", s.hits"+nodeFrom+`JOIN (SELECT node_id, COUNT(*) AS hits FROM secret_hints WHERE dismissed = 0 GROUP BY node_id) s ON s.node_id = n.id
		WHERE n.deleted_at IS NULL ORDER BY n.title, n.id`)
}

func (t *tx) Ports() ([]inventory.RawPort, error) {
	return collect(t, func(r *sql.Rows) (x inventory.RawPort, err error) {
		err = r.Scan(append(refTargets(&x.Entry), &x.BindIP, &x.HostPort, &x.TargetPort, &x.Proto)...)
		return x, err
	}, "SELECT "+refColumns+`, p.bind_ip, p.host_port, p.target_port, p.proto FROM ports p
		JOIN nodes n ON n.id = p.node_id JOIN entries e ON e.node_id = n.id WHERE n.deleted_at IS NULL ORDER BY n.title, n.id, p.position`)
}

func (t *tx) Carriers() ([][2]inventory.EntryRef, error) {
	return collect(t, func(r *sql.Rows) (x [2]inventory.EntryRef, err error) {
		err = r.Scan(append(refTargets(&x[0]), refTargets(&x[1])...)...)
		return x, err
	}, "SELECT "+refColumns+`, d.id, d.title, d.slug, de.type_id, de.status, d.acl_scope_id FROM relations r
		JOIN nodes n ON n.id = r.source_id JOIN entries e ON e.node_id = n.id
		JOIN nodes d ON d.id = r.target_id JOIN entries de ON de.node_id = d.id
		WHERE r.type = 'runs_on' AND n.deleted_at IS NULL AND d.deleted_at IS NULL ORDER BY r.id`)
}

func (db *DB) ViewMonitor(ctx context.Context, fn func(monitor.Tx) error) error {
	return run(ctx, db.read, func(t *tx) error { return fn(t) })
}

func (db *DB) UpdateMonitor(ctx context.Context, fn func(monitor.Tx) error) error {
	return run(ctx, db.write, func(t *tx) error { return fn(t) })
}

func (t *tx) CheckedEntry(id string) (e monitor.Entry, err error) {
	r, err := t.EntryRef(id)
	return monitor.Entry{ID: r.ID, Title: r.Title, Slug: r.Slug, TypeID: r.TypeID, Status: r.Status, ScopeID: r.ScopeID}, err
}

const checkSelect = "SELECT " + refColumns + `, c.kind, c.target, c.interval_s, c.insecure, c.enabled, c.state, c.since, c.checked_at, c.latency_ms, c.error, c.fails, c.next_at,
		c.cert_expires, c.cert_warn_at, c.cert_warned
	FROM checks c JOIN nodes n ON n.id = c.node_id JOIN entries e ON e.node_id = n.id WHERE n.deleted_at IS NULL `

func scanCheck(r *sql.Rows) (c monitor.Check, err error) {
	var since, next int64
	var checked, expires, warnAt, warned sql.NullInt64
	e := &c.Entry
	err = r.Scan(slices.Concat([]any{&e.ID, &e.Title, &e.Slug, &e.TypeID, &e.Status, &e.ScopeID},
		[]any{&c.Kind, &c.Target, &c.Interval, &c.Insecure, &c.Enabled, &c.State, &since, &checked, &c.LatencyMS, &c.Error, &c.Fails, &next, &expires, &warnAt, &warned})...)
	c.Since, c.CheckedAt, c.NextAt = time.UnixMilli(since).UTC(), fromOptional(checked), time.UnixMilli(next).UTC()
	c.CertExpires, c.CertWarnAt, c.CertWarned = fromOptional(expires), fromOptional(warnAt), fromOptional(warned)
	return c, err
}

func (t *tx) Checks() ([]monitor.Check, error) {
	return collect(t, scanCheck, checkSelect+"ORDER BY n.title, n.id")
}

func (t *tx) Check(nodeID string) (monitor.Check, error) {
	list, err := collect(t, scanCheck, checkSelect+"AND c.node_id = ?", nodeID)
	if err != nil {
		return monitor.Check{}, err
	}
	if len(list) == 0 {
		return monitor.Check{}, problem.ErrNotFound
	}
	return list[0], nil
}

func (t *tx) DueChecks(now time.Time, limit int) ([]monitor.Check, error) {
	return collect(t, scanCheck, checkSelect+"AND c.enabled = 1 AND c.next_at <= ? ORDER BY c.next_at, n.id LIMIT ?", now.UnixMilli(), limit)
}

func (t *tx) SaveCheck(c monitor.Check) error {
	return t.exec(`INSERT INTO checks (node_id, kind, target, interval_s, insecure, enabled, state, since, next_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (node_id) DO UPDATE SET kind = excluded.kind, target = excluded.target, interval_s = excluded.interval_s, insecure = excluded.insecure,
			enabled = excluded.enabled, state = excluded.state, since = excluded.since, next_at = excluded.next_at, checked_at = NULL, latency_ms = 0, error = '', fails = 0`,
		c.Entry.ID, c.Kind, c.Target, c.Interval, c.Insecure, c.Enabled, c.State, c.Since.UnixMilli(), c.NextAt.UnixMilli())
}

func (t *tx) DeleteCheck(nodeID string) error {
	return t.one("DELETE FROM checks WHERE node_id = ?", nodeID)
}

func (t *tx) RecordCheck(c monitor.Check, due time.Time) (bool, error) {
	res, err := t.ExecContext(t.ctx, `UPDATE checks SET state = ?, since = ?, checked_at = ?, latency_ms = ?, error = ?, fails = ?, next_at = ?,
			cert_expires = ?, cert_warn_at = ?, cert_warned = ?
		WHERE node_id = ? AND kind = ? AND target = ? AND insecure = ? AND enabled = 1 AND next_at = ?`,
		c.State, c.Since.UnixMilli(), c.CheckedAt.UnixMilli(), c.LatencyMS, c.Error, c.Fails, c.NextAt.UnixMilli(),
		optionalTime(c.CertExpires), optionalTime(c.CertWarnAt), optionalTime(c.CertWarned), c.Entry.ID, c.Kind, c.Target, c.Insecure, due.UnixMilli())
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (t *tx) AddHours(nodeID string, hours []monitor.Hour) error {
	for _, h := range hours {
		if err := t.exec(`INSERT INTO check_hours (node_id, hour, checks, failed, latency_sum, latency_max, up_ms, down_ms) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (node_id, hour) DO UPDATE SET checks = check_hours.checks + excluded.checks, failed = check_hours.failed + excluded.failed,
				latency_sum = check_hours.latency_sum + excluded.latency_sum, up_ms = check_hours.up_ms + excluded.up_ms, down_ms = check_hours.down_ms + excluded.down_ms,
				latency_max = CASE WHEN excluded.latency_max > check_hours.latency_max THEN excluded.latency_max ELSE check_hours.latency_max END`,
			nodeID, h.At.UnixMilli(), h.Checks, h.Failed, h.LatencySum, h.LatencyMax, h.Up.Milliseconds(), h.Down.Milliseconds()); err != nil {
			return err
		}
	}
	return nil
}

func (t *tx) OpenOutage(nodeID string, o monitor.Outage) error {
	return t.exec("INSERT INTO check_outages (node_id, began, reason) VALUES (?, ?, ?) ON CONFLICT (node_id, began) DO NOTHING", nodeID, o.Began.UnixMilli(), o.Reason)
}

func (t *tx) CloseOutage(nodeID string, at time.Time) error {
	return t.exec("UPDATE check_outages SET ended = ? WHERE node_id = ? AND ended IS NULL", at.UnixMilli(), nodeID)
}

func (t *tx) ForgetHistory(nodeID string) error {
	for _, query := range []string{"DELETE FROM check_hours WHERE node_id = ?", "DELETE FROM check_outages WHERE node_id = ?",
		"UPDATE checks SET cert_expires = NULL, cert_warn_at = NULL, cert_warned = NULL WHERE node_id = ?"} {
		if err := t.exec(query, nodeID); err != nil {
			return err
		}
	}
	return nil
}

func (t *tx) Hours(nodeID string, from time.Time) ([]monitor.Hour, error) {
	return collect(t, func(r *sql.Rows) (h monitor.Hour, err error) {
		var at, up, down int64
		err = r.Scan(&at, &h.Checks, &h.Failed, &h.LatencySum, &h.LatencyMax, &up, &down)
		h.At, h.Up, h.Down = time.UnixMilli(at).UTC(), time.Duration(up)*time.Millisecond, time.Duration(down)*time.Millisecond
		return h, err
	}, "SELECT hour, checks, failed, latency_sum, latency_max, up_ms, down_ms FROM check_hours WHERE node_id = ? AND hour >= ? ORDER BY hour", nodeID, from.UnixMilli())
}

func (t *tx) Outages(nodeID string, limit int) ([]monitor.Outage, error) {
	return collect(t, func(r *sql.Rows) (o monitor.Outage, err error) {
		var began int64
		var ended sql.NullInt64
		err = r.Scan(&began, &ended, &o.Reason)
		o.Began, o.Ended = time.UnixMilli(began).UTC(), fromOptional(ended)
		return o, err
	}, "SELECT began, ended, reason FROM check_outages WHERE node_id = ? ORDER BY began DESC LIMIT ?", nodeID, limit)
}

func (t *tx) Measured(from time.Time) (map[string]monitor.Hour, error) {
	type row struct {
		id       string
		up, down int64
	}
	// Der Umweg über checks lässt die Datenbank je Check nur den gefragten Zeitraum lesen.
	list, err := collect(t, func(r *sql.Rows) (x row, err error) {
		err = r.Scan(&x.id, &x.up, &x.down)
		return x, err
	}, `SELECT c.node_id, CAST(SUM(h.up_ms) AS BIGINT), CAST(SUM(h.down_ms) AS BIGINT)
		FROM checks c JOIN check_hours h ON h.node_id = c.node_id AND h.hour >= ? GROUP BY c.node_id`, from.UnixMilli())
	out := make(map[string]monitor.Hour, len(list))
	for _, x := range list {
		out[x.id] = monitor.Hour{Up: time.Duration(x.up) * time.Millisecond, Down: time.Duration(x.down) * time.Millisecond}
	}
	return out, err
}

func (t *tx) DeleteHistoryBefore(hours, outages time.Time) error {
	if err := t.exec("DELETE FROM check_hours WHERE hour < ?", hours.UnixMilli()); err != nil {
		return err
	}
	return t.exec("DELETE FROM check_outages WHERE ended < ?", outages.UnixMilli())
}
