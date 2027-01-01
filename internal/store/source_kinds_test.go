package store_test

import (
	"log/slog"
	"testing"

	"racklore/internal/access"
	"racklore/internal/node"
	"racklore/internal/testdb"
)

// Schema 12 ersetzt die Spalte mit der Art einer Quelle. Quellen, Funde und Zuordnungen müssen das überstehen.
func TestSourceKindsMigration(t *testing.T) {
	db, _ := testdb.New(t)
	exec := func(query string, args ...any) {
		t.Helper()
		if err := db.Exec(t.Context(), query, args...); err != nil {
			t.Fatal(err)
		}
	}
	text := func(query string) string {
		t.Helper()
		out, err := db.Text(t.Context(), query)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	source := func(id, kind string) error {
		return db.Exec(t.Context(), `INSERT INTO discovery_sources (id, kind, name, config, secret, interval_s, next_at, hints, created_at)
			VALUES (?, ?, ?, '{"urls":[]}', ?, 900, 5, '[{"code":"x"}]', 7)`, id, kind, "Quelle "+id, []byte{1, 2, 3})
	}
	entry, err := node.NewService(db).CreateEntry(t.Context(), access.NewViewer("", access.Grants{Admin: true}), "", "host", node.Content{Title: "pve"})
	if err != nil {
		t.Fatal(err)
	}

	if err := db.MigrateDown(t.Context(), 11); err != nil {
		t.Fatal(err)
	}
	if source("x", "opnsense") == nil {
		t.Fatal("schema 11 dürfte keine neue Art annehmen")
	}
	for id, kind := range map[string]string{"p": "proxmox", "u": "unifi", "d": "docker"} {
		if err := source(id, kind); err != nil {
			t.Fatal(err)
		}
		exec("INSERT INTO discovery_items (source_id, ref, data, node_id, first_seen, last_seen) VALUES (?, 'a', '{}', ?, 1, 2)", id, entry.ID)
	}
	exec("INSERT INTO discovery_values (node_id, key, applied) VALUES (?, 'f', 'v')", entry.ID)
	exec("INSERT INTO discovery_relations (source_node, target_node, type, origin) VALUES (?, ?, 'runs_on', 'p')", entry.ID, entry.ID)

	const state = `SELECT CAST((SELECT COUNT(*) FROM discovery_sources WHERE (id, kind, name) IN (('p', 'proxmox', 'Quelle p'), ('u', 'unifi', 'Quelle u'), ('d', 'docker', 'Quelle d'))
			AND interval_s = 900 AND next_at = 5 AND created_at = 7 AND length(secret) = 3 AND hints <> '[]') AS TEXT)
		|| '/' || CAST((SELECT COUNT(*) FROM discovery_items WHERE node_id IS NOT NULL) AS TEXT)
		|| '/' || CAST((SELECT COUNT(*) FROM discovery_values) AS TEXT) || '/' || CAST((SELECT COUNT(*) FROM discovery_relations) AS TEXT)`
	const want = "3/3/1/1"
	if got := text(state); got != want {
		t.Fatalf("vorher: %s", got)
	}
	if err := db.Migrate(t.Context(), slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	if got := text(state); got != want {
		t.Fatalf("nach dem update: %s", got)
	}
	if err := source("x", "opnsense"); err != nil {
		t.Fatalf("neue art: %v", err)
	}
	exec("INSERT INTO discovery_items (source_id, ref, data, first_seen, last_seen) VALUES ('x', 'a', '{}', 1, 2)")

	// Zurück geht nur ohne Quellen der neuen Arten, der Rest bleibt.
	if err := db.MigrateDown(t.Context(), 11); err != nil {
		t.Fatal(err)
	}
	if got := text(state); got != want {
		t.Fatalf("nach dem rückweg: %s", got)
	}
	if source("x", "opnsense") == nil {
		t.Fatal("die prüfung fehlt nach dem rückweg")
	}
	// Das Löschen einer Quelle nimmt ihre Funde weiterhin mit.
	exec("DELETE FROM discovery_sources WHERE id = 'u'")
	if got := text("SELECT CAST(COUNT(*) AS TEXT) FROM discovery_items"); got != "2" {
		t.Fatalf("funde nach dem löschen: %s", got)
	}
}
