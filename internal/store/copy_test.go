package store_test

import (
	"bytes"
	"database/sql"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"racklore/internal/access"
	"racklore/internal/auth"
	"racklore/internal/backup"
	"racklore/internal/blob"
	"racklore/internal/entrytype"
	"racklore/internal/network"
	"racklore/internal/node"
	"racklore/internal/relation"
	"racklore/internal/search"
	"racklore/internal/store"
	"racklore/internal/testdb"
)

// Eine neue Tabelle, die in der Übertragung fehlt, ginge beim Sichern von PostgreSQL still verloren.
func TestEveryTableIsCopied(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Migrate(t.Context(), slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	known := store.CopiedTables()
	for name := range counts(t, filepath.Join(dir, store.DBFile)) {
		if !slices.Contains(known, name) {
			t.Errorf("Tabelle %s fehlt in der Übertragung", name)
		}
	}
}

func counts(t *testing.T, path string) map[string]int {
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	rows, err := conn.Query("SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'search_%' AND name NOT LIKE 'sqlite_%' AND name NOT LIKE 'goose%'")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		out[name] = 0
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for name := range out {
		var n int
		if err := conn.QueryRow("SELECT COUNT(*) FROM " + name).Scan(&n); err != nil {
			t.Fatal(err)
		}
		out[name] = n
	}
	return out
}

func postgres(t *testing.T) (*store.DB, string, string) {
	if testdb.PostgresURL() == "" {
		t.Skip("braucht RACKLORE_TEST_POSTGRES")
	}
	url, dir := testdb.Schema(t), t.TempDir()
	db, err := store.OpenPostgres(t.Context(), url, dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := db.Migrate(t.Context(), slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	return db, url, dir
}

// Von SQLite nach PostgreSQL und zurück muss alles erhalten bleiben, auch die Suche.
func TestSwitchDatabase(t *testing.T) {
	pg, _, pgDir := postgres(t)
	admin := access.NewViewer("mo", access.Grants{Admin: true})
	dir := t.TempDir()
	lite, err := store.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer lite.Close()
	if err := lite.Migrate(t.Context(), slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	if err := entrytype.NewService(lite).SyncBuiltins(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := lite.InsertUser(t.Context(), auth.User{ID: "mo", Username: "Mo", DisplayName: "Mo", Hash: "x"}, []string{"admin"}, false, time.Now()); err != nil {
		t.Fatal(err)
	}
	nodes := node.NewService(lite)
	parent, err := nodes.CreateFolder(t.Context(), admin, "", "Außen")
	if err != nil {
		t.Fatal(err)
	}
	folder, err := nodes.CreateFolder(t.Context(), admin, parent.ID, "Innen")
	if err != nil {
		t.Fatal(err)
	}
	host, err := nodes.CreateEntry(t.Context(), admin, folder.ID, "host", node.Content{Title: "Überwachung", Body: "Läuft mit proxmox-backup", Tags: []string{"lab"},
		Interfaces: []network.Interface{{Name: "eth0", Addresses: []string{"10.0.0.5"}}}})
	if err != nil {
		t.Fatal(err)
	}
	vm, err := nodes.CreateEntry(t.Context(), admin, "", "vm", node.Content{Title: "vm"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := relation.NewService(lite).Create(t.Context(), admin, relation.Relation{SourceID: vm.ID, TargetID: host.ID, Type: relation.RunsOn}); err != nil {
		t.Fatal(err)
	}

	restore := func(from *store.DB, fromDir, toDir string, to *store.DB) (previous string) {
		t.Helper()
		var buf bytes.Buffer
		if _, err := backup.Create(t.Context(), from, blob.NewLocal(fromDir), fromDir, &buf); err != nil {
			t.Fatal(err)
		}
		previous, err := backup.Restore(t.Context(), toDir, blob.NewLocal(toDir), to, &buf, false)
		if err != nil {
			t.Fatal(err)
		}
		return previous
	}
	restore(lite, dir, pgDir, pg)
	for _, q := range []string{"uberwachung", "proxmox", "10.0.0.5", "wachung"} {
		hits, _, err := search.NewService(pg).Search(t.Context(), admin, search.Query{Text: q, Limit: 5})
		if err != nil || len(hits) == 0 || hits[0].ID != host.ID {
			t.Errorf("Suche nach %s in PostgreSQL: %+v %v", q, hits, err)
		}
	}
	back := t.TempDir()
	restore(pg, pgDir, back, nil)
	before, after := counts(t, filepath.Join(dir, store.DBFile)), counts(t, filepath.Join(back, store.DBFile))
	if fmt.Sprint(before) != fmt.Sprint(after) {
		t.Errorf("Zeilen vorher  %v\nZeilen nachher %v", before, after)
	}

	// Vorhandenes ersetzt nur --force, und das Alte bleibt als Datei erhalten.
	var buf bytes.Buffer
	if _, err := backup.Create(t.Context(), lite, blob.NewLocal(dir), dir, &buf); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	if _, err := backup.Restore(t.Context(), pgDir, blob.NewLocal(pgDir), pg, bytes.NewReader(data), false); err == nil {
		t.Error("ohne --force ersetzt")
	}
	previous, err := backup.Restore(t.Context(), pgDir, blob.NewLocal(pgDir), pg, bytes.NewReader(data), true)
	if err != nil {
		t.Fatal(err)
	}
	if got := counts(t, previous); got["nodes"] != 4 {
		t.Errorf("aufbewahrt: %v", got)
	}
}

func TestPostgresAllowsOneServer(t *testing.T) {
	db, url, _ := postgres(t)
	second, err := store.OpenPostgres(t.Context(), url, t.TempDir())
	if err != nil {
		t.Fatal(err) // Lesen ist erlaubt, das braucht der Befehl backup
	}
	defer second.Close()
	if err := second.Claim(t.Context()); err == nil || !strings.Contains(err.Error(), store.ErrInUse.Error()) {
		t.Fatalf("zweite Instanz zugelassen: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if err := second.Claim(t.Context()); err != nil {
		t.Fatalf("Sperre bleibt nach dem Ende bestehen: %v", err)
	}
}

func TestPostgresErrorsHidePassword(t *testing.T) {
	for _, url := range []string{"postgres://u:geheim@%zz/x", "postgres://u:geheim@127.0.0.1:x/x"} {
		if _, err := store.OpenPostgres(t.Context(), url, t.TempDir()); err == nil || strings.Contains(err.Error(), "geheim") {
			t.Errorf("%v", err)
		}
	}
}
