// Package testdb stellt Tests eine frisch migrierte Datenbank bereit.
package testdb

import (
	"context"
	"crypto/rand"
	"database/sql"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"racklore/internal/entrytype"
	"racklore/internal/store"
)

// PostgresURL ist gesetzt, wenn die Tests gegen PostgreSQL statt SQLite laufen sollen.
func PostgresURL() string { return os.Getenv("RACKLORE_TEST_POSTGRES") }

// New liefert eine leere Datenbank mit allen mitgelieferten Typen und ihren Datenordner.
func New(t testing.TB) (*store.DB, string) {
	t.Helper()
	dir := t.TempDir()
	var db *store.DB
	var err error
	if PostgresURL() == "" {
		db, err = store.Open(t.Context(), dir)
	} else {
		db, err = store.OpenPostgres(t.Context(), Schema(t), dir)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := db.Migrate(t.Context(), slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	if err := entrytype.NewService(db).SyncBuiltins(t.Context()); err != nil {
		t.Fatal(err)
	}
	return db, dir
}

// Schema legt für einen Test ein eigenes Schema an und liefert die Adresse dazu.
func Schema(t testing.TB) string {
	t.Helper()
	admin, err := sql.Open("pgx", PostgresURL())
	if err != nil {
		t.Fatal(err)
	}
	name := "test_" + strings.ToLower(rand.Text())
	if _, err := admin.ExecContext(t.Context(), "CREATE SCHEMA "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.ExecContext(context.Background(), "DROP SCHEMA "+name+" CASCADE"); err != nil {
			t.Error(err)
		}
		admin.Close()
	})
	u, err := url.Parse(PostgresURL())
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", name)
	u.RawQuery = q.Encode()
	return u.String()
}
