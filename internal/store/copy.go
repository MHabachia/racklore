package store

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"racklore/internal/search"
)

// tables nennt alle Tabellen in einer Reihenfolge, in der Verweise schon ein Ziel haben. Ringe prüft die Datenbank
// erst am Ende. Der Suchindex fehlt, er unterscheidet sich je Datenbank.
var tables = []string{"users", "roles", "user_roles", "sessions", "acl_scopes", "acl_rules", "nodes", "entry_types", "type_fields", "entries",
	"field_values", "interfaces", "addresses", "ports", "audit_log", "revisions", "drafts", "wiki_links", "node_tags", "library", "settings",
	"blobs", "file_folders", "files", "file_versions", "file_tags", "file_usages", "relations", "graph_positions", "rack_placements",
	"saved_views", "dashboard_items", "identities", "api_tokens", "totp", "recovery_codes", "share_links", "comments", "favorites",
	"recent_views", "watches", "notifications", "webhooks", "webhook_deliveries", "secret_hints", "checks", "check_hours", "check_outages",
	"discovery_sources", "discovery_items", "discovery_values", "discovery_relations",
	"cables", "address_reservations", "conflict_dismissals"}

// export schreibt den Bestand aus PostgreSQL in eine neue SQLite-Datei.
func (db *DB) export(ctx context.Context, target string) (err error) {
	if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("zieldatei %s gibt es schon", target)
	}
	out, err := openSQLite(ctx, target)
	if err != nil {
		return err
	}
	// Erst das Schließen übernimmt alles in die eine Datei.
	defer func() { err = errors.Join(err, out.Close()) }()
	if err := out.Migrate(ctx, slog.New(slog.DiscardHandler)); err != nil {
		return err
	}
	return copyAll(ctx, db, out)
}

// Import ersetzt den gesamten Bestand durch den einer SQLite-Datei. Es gelingt ganz oder gar nicht.
func (db *DB) Import(ctx context.Context, path string) (err error) {
	in, err := openSQLite(ctx, path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, in.Close()) }()
	if err := in.Migrate(ctx, slog.New(slog.DiscardHandler)); err != nil { // die Sicherung kann älter sein
		return err
	}
	return copyAll(ctx, in, db)
}

// Empty meldet, ob noch niemand diese Datenbank benutzt hat.
func (db *DB) Empty(ctx context.Context) (bool, error) {
	var used bool
	err := db.read.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM users) OR EXISTS (SELECT 1 FROM nodes)").Scan(&used)
	return !used, err
}

func copyAll(ctx context.Context, from, to *DB) error {
	return run(ctx, from.read, func(src *tx) error {
		return run(ctx, to.write, func(dst *tx) error {
			if err := dst.clear(); err != nil {
				return err
			}
			for _, table := range tables {
				if err := copyTable(src, dst, table); err != nil {
					return fmt.Errorf("tabelle %s übertragen: %w", table, err)
				}
			}
			return copyIndex(src, dst)
		})
	})
}

// clear entfernt alles, auch die Vorgaben der Migrationen, und stellt die Prüfung der Verweise bis zum Ende zurück.
func (t *tx) clear() error {
	if t.pg {
		if err := t.exec("SET CONSTRAINTS ALL DEFERRED"); err != nil {
			return err
		}
		return t.exec("TRUNCATE search_docs, " + strings.Join(tables, ", "))
	}
	if err := t.exec("PRAGMA defer_foreign_keys = ON"); err != nil {
		return err
	}
	for i := len(tables) - 1; i >= 0; i-- {
		if err := t.exec("DELETE FROM " + tables[i]); err != nil {
			return err
		}
	}
	return nil
}

// has meldet, ob es die Tabelle gibt. Vor einer Migration fehlen im alten Schema womöglich welche.
func (t *tx) has(table string) (found bool, err error) {
	query := "SELECT EXISTS (SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = ?)"
	if t.pg {
		query = "SELECT to_regclass(CAST(? AS TEXT)) IS NOT NULL"
	}
	err = t.QueryRowContext(t.ctx, query, table).Scan(&found)
	return found, err
}

func copyTable(src, dst *tx, table string) error {
	if found, err := src.has(table); err != nil || !found {
		return err
	}
	rows, err := src.QueryContext(src.ctx, "SELECT * FROM "+table)
	if err != nil {
		return err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return err
	}
	insert := "INSERT INTO " + table + " (" + strings.Join(columns, ", ") + ") VALUES (?" + strings.Repeat(", ?", len(columns)-1) + ")"
	insert, _ = adapt(dst.pg, insert, nil)
	stmt, err := dst.PrepareContext(dst.ctx, insert)
	if err != nil {
		return err
	}
	defer stmt.Close()
	values, targets := make([]any, len(columns)), make([]any, len(columns))
	for i := range values {
		targets[i] = &values[i]
	}
	for rows.Next() {
		if err := rows.Scan(targets...); err != nil {
			return err
		}
		_, args := adapt(dst.pg, "", values)
		if _, err := stmt.ExecContext(dst.ctx, args...); err != nil {
			return err
		}
	}
	return rows.Err()
}

func copyIndex(src, dst *tx) error {
	query := "SELECT kind, ref_id, title, tags, fields, body FROM search_docs"
	if !src.pg {
		query = "SELECT d.kind, d.ref_id, f.title, f.tags, f.fields, f.body FROM search_docs d JOIN search_fts f ON f.rowid = d.rowid"
	}
	rows, err := src.QueryContext(src.ctx, query)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var kind, id string
		var d search.Doc
		if err := rows.Scan(&kind, &id, &d.Title, &d.Tags, &d.Fields, &d.Body); err != nil {
			return err
		}
		if err := dst.Index(kind, id, d); err != nil {
			return err
		}
	}
	return rows.Err()
}
