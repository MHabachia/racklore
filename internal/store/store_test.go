package store

import (
	"io/fs"
	"log/slog"
	"testing"

	"github.com/pressly/goose/v3"

	"racklore/internal/access"
	"racklore/internal/entrytype"
	"racklore/internal/node"
)

// Jede Migration muss sich zurücknehmen und erneut anwenden lassen.
func TestMigrationsUpDownUp(t *testing.T) {
	db, err := Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	log := slog.New(slog.DiscardHandler)
	if err := db.Migrate(t.Context(), log); err != nil {
		t.Fatal(err)
	}
	files, err := fs.Sub(migrationFiles, "migrations/sqlite")
	if err != nil {
		t.Fatal(err)
	}
	p, err := goose.NewProvider(goose.DialectSQLite3, db.write.DB, files)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.DownTo(t.Context(), 0); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := db.write.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'goose%' AND name NOT LIKE 'sqlite%'").Scan(&left); err != nil || left != 0 {
		t.Fatalf("%d Tabellen übrig, %v", left, err)
	}
	if err := db.Migrate(t.Context(), log); err != nil {
		t.Fatal(err)
	}
}

func TestReadPoolCannotWrite(t *testing.T) {
	db, err := Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.read.Exec("CREATE TABLE x (y)"); err == nil {
		t.Fatal("die Leseverbindung darf nicht schreiben")
	}
	var on int
	if err := db.write.QueryRow("PRAGMA foreign_keys").Scan(&on); err != nil || on != 1 {
		t.Fatalf("Fremdschlüssel aus: %d %v", on, err)
	}
}

// Ein Update von der vorigen Version muss vorhandene Einträge unverändert übernehmen.
func TestMigrationKeepsEntries(t *testing.T) {
	db, err := Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	log := slog.New(slog.DiscardHandler)
	if err := db.Migrate(t.Context(), log); err != nil {
		t.Fatal(err)
	}
	if err := entrytype.NewService(db).SyncBuiltins(t.Context()); err != nil {
		t.Fatal(err)
	}
	admin, nodes := access.NewViewer("", access.Grants{Admin: true}), node.NewService(db)
	before, err := nodes.CreateEntry(t.Context(), admin, "", "host", node.Content{Title: "pve", Body: "Passwort: Xk93-lLq2-Zz81"})
	if err != nil {
		t.Fatal(err)
	}
	files, err := fs.Sub(migrationFiles, "migrations/sqlite")
	if err != nil {
		t.Fatal(err)
	}
	p, err := goose.NewProvider(goose.DialectSQLite3, db.write.DB, files)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.DownTo(t.Context(), 5); err != nil {
		t.Fatal(err)
	}
	if _, err := db.write.Exec("UPDATE settings SET value = '1' WHERE value = '2'"); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(t.Context(), log); err != nil {
		t.Fatal(err)
	}
	if _, err := nodes.SyncIndex(t.Context()); err != nil {
		t.Fatal(err)
	}
	after, err := nodes.Entry(t.Context(), admin, before.ID)
	if err != nil || after.Title != before.Title || after.Body != before.Body {
		t.Fatalf("%+v %v", after, err)
	}
	// Alte Seiten werden beim ersten Start nach dem Update durchsucht.
	if hints, err := nodes.SecretHints(t.Context(), admin); err != nil || len(hints) != 1 {
		t.Fatalf("%v %v", hints, err)
	}
}
