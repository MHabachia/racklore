package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"
	"uuid"

	"racklore/internal/notify"
)

// publish läuft in der Transaktion der Änderung: Hinweise und Meldungen entstehen genau dann, wenn sie gilt.
func (t *tx) publish(auditID, userID, action, subject string, at time.Time) error {
	if !slices.Contains(notify.Events, action) {
		return nil
	}
	watchers, err := collect(t, scanString, ancestors+`SELECT DISTINCT user_id FROM watches WHERE node_id IN (SELECT id FROM up) AND user_id <> ?2`, subject, userID)
	if err != nil {
		return err
	}
	for _, watcher := range watchers {
		// Wer mehrmals hintereinander speichert, erzeugt nur einen ungelesenen Hinweis.
		res, err := t.ExecContext(t.ctx, `UPDATE notifications SET created_at = ? WHERE user_id = ? AND node_id = ? AND event = ? AND actor_id IS NOT DISTINCT FROM ? AND read_at IS NULL`,
			at.UnixMilli(), watcher, subject, action, nullable(userID))
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n > 0 {
			continue
		}
		if err := t.exec("INSERT INTO notifications (id, user_id, node_id, actor_id, event, created_at) VALUES (?, ?, ?, ?, ?, ?)",
			uuid.NewV7().String(), watcher, subject, nullable(userID), action, at.UnixMilli()); err != nil {
			return err
		}
	}

	hooks, err := collect(t, scanWebhook, webhookSelect+"WHERE active = 1")
	if err != nil || len(hooks) == 0 {
		return err
	}
	p := notify.Payload{ID: auditID, Event: action, At: at.UTC(), Node: &notify.Node{ID: subject}}
	if err := t.QueryRowContext(t.ctx, `SELECT n.kind, n.title, COALESCE(e.type_id, ''), COALESCE(e.status, ''),
		COALESCE((SELECT display_name FROM users WHERE id = ?), '') FROM nodes n LEFT JOIN entries e ON e.node_id = n.id WHERE n.id = ?`, userID, subject).
		Scan(&p.Node.Kind, &p.Node.Title, &p.Node.TypeID, &p.Node.Status, &p.Actor); err != nil {
		return err
	}
	body, err := json.Marshal(p)
	if err != nil {
		return err
	}
	for _, h := range hooks {
		if !h.Wants(action, p.Node.Status) {
			continue
		}
		if err := t.insertDelivery(notify.Delivery{ID: uuid.NewV7().String(), WebhookID: h.ID, Event: action, Payload: string(body),
			State: "pending", NextAt: at, CreatedAt: at}); err != nil {
			return err
		}
	}
	return nil
}

const webhookSelect = "SELECT id, kind, lang, name, url, events, secret, active, created_at FROM webhooks "

func scanWebhook(r *sql.Rows) (w notify.Webhook, err error) {
	var events string
	var created int64
	err = errors.Join(r.Scan(&w.ID, &w.Kind, &w.Lang, &w.Name, &w.URL, &events, &w.Secret, &w.Active, &created), json.Unmarshal([]byte(events), &w.Events))
	w.CreatedAt = time.UnixMilli(created).UTC()
	return w, err
}

func (db *DB) Webhooks(ctx context.Context) (out []notify.Webhook, err error) {
	err = run(ctx, db.read, func(t *tx) error {
		out, err = collect(t, scanWebhook, webhookSelect+"ORDER BY name COLLATE NOCASE, id")
		return err
	})
	return out, err
}

func (db *DB) SaveWebhook(ctx context.Context, w notify.Webhook) error {
	return run(ctx, db.write, func(t *tx) error {
		return t.exec(`INSERT INTO webhooks (id, kind, lang, name, url, events, secret, active, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (id) DO UPDATE SET name = excluded.name, url = excluded.url, events = excluded.events, lang = excluded.lang, secret = excluded.secret, active = excluded.active`,
			w.ID, w.Kind, w.Lang, w.Name, w.URL, jsonList(w.Events), w.Secret, w.Active, w.CreatedAt.UnixMilli())
	})
}

func (db *DB) DeleteWebhook(ctx context.Context, id string) error {
	return run(ctx, db.write, func(t *tx) error { return t.one("DELETE FROM webhooks WHERE id = ?", id) })
}

const deliverySelect = "SELECT id, webhook_id, event, payload, state, attempts, next_at, status, error, created_at FROM webhook_deliveries "

func scanDelivery(r *sql.Rows) (d notify.Delivery, err error) {
	var next, created int64
	err = r.Scan(&d.ID, &d.WebhookID, &d.Event, &d.Payload, &d.State, &d.Attempts, &next, &d.Status, &d.Error, &created)
	d.NextAt, d.CreatedAt = time.UnixMilli(next).UTC(), time.UnixMilli(created).UTC()
	return d, err
}

func (db *DB) deliveries(ctx context.Context, where string, args ...any) (out []notify.Delivery, err error) {
	err = run(ctx, db.read, func(t *tx) error {
		out, err = collect(t, scanDelivery, deliverySelect+where, args...)
		return err
	})
	return out, err
}

func (db *DB) Deliveries(ctx context.Context, webhookID string, limit int) ([]notify.Delivery, error) {
	return db.deliveries(ctx, "WHERE webhook_id = ? ORDER BY created_at DESC, id DESC LIMIT ?", webhookID, limit)
}

func (db *DB) DueDeliveries(ctx context.Context, now time.Time, limit int) ([]notify.Delivery, error) {
	return db.deliveries(ctx, "WHERE state = 'pending' AND next_at <= ? ORDER BY next_at, id LIMIT ?", now.UnixMilli(), limit)
}

func (t *tx) insertDelivery(d notify.Delivery) error {
	return t.exec("INSERT INTO webhook_deliveries (id, webhook_id, event, payload, state, attempts, next_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
		d.ID, d.WebhookID, d.Event, d.Payload, d.State, d.Attempts, d.NextAt.UnixMilli(), d.CreatedAt.UnixMilli())
}

func (db *DB) InsertDelivery(ctx context.Context, d notify.Delivery) error {
	return run(ctx, db.write, func(t *tx) error { return t.insertDelivery(d) })
}

func (db *DB) UpdateDelivery(ctx context.Context, d notify.Delivery) error {
	_, err := db.write.ExecContext(ctx, "UPDATE webhook_deliveries SET state = ?, attempts = ?, next_at = ?, status = ?, error = ? WHERE id = ?",
		d.State, d.Attempts, d.NextAt.UnixMilli(), d.Status, d.Error, d.ID)
	return err
}

func (db *DB) DeleteDeliveriesBefore(ctx context.Context, before time.Time) error {
	return run(ctx, db.write, func(t *tx) error {
		if err := t.exec("DELETE FROM webhook_deliveries WHERE state <> 'pending' AND created_at < ?", before.UnixMilli()); err != nil {
			return err
		}
		return t.exec("DELETE FROM notifications WHERE read_at < ?", before.UnixMilli())
	})
}
