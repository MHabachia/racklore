// Package store kapselt den Datenbankzugriff und erfüllt die Schnittstellen der Fachmodule.
package store

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"uuid"

	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite"

	"racklore/internal/problem"
)

//go:embed migrations/sqlite/*.sql migrations/postgres/*.sql
var migrationFiles embed.FS

const DBFile = "racklore.db"

// DB trennt Schreiben und Lesen. Es gibt genau eine Schreibverbindung: SQLite erlaubt nicht mehr, und für PostgreSQL
// gilt so dieselbe Zusage, dass zwischen Prüfen und Schreiben nichts dazwischenkommt.
type DB struct {
	write *pool
	read  *pool
	dir   string
	pg    bool
}

func dsn(path string, extra ...string) string {
	q := append([]string{"_pragma=busy_timeout(5000)", "_pragma=foreign_keys(1)", "_pragma=synchronous(NORMAL)"}, extra...)
	return "file:" + (&url.URL{Path: path}).EscapedPath() + "?" + strings.Join(q, "&")
}

// Open öffnet die SQLite-Datenbank im Datenordner.
func Open(ctx context.Context, dataDir string) (*DB, error) {
	return openSQLite(ctx, filepath.Join(dataDir, DBFile))
}

func openSQLite(ctx context.Context, path string) (*DB, error) {
	write, err := sql.Open("sqlite", dsn(path, "_pragma=journal_mode(WAL)", "_txlock=immediate"))
	if err != nil {
		return nil, fmt.Errorf("datenbank öffnen: %w", err)
	}
	write.SetMaxOpenConns(1)
	if err := write.PingContext(ctx); err != nil {
		write.Close()
		return nil, fmt.Errorf("datenbank %s öffnen: %w", path, err)
	}
	read, err := sql.Open("sqlite", dsn(path, "_pragma=query_only(1)"))
	if err != nil {
		write.Close()
		return nil, fmt.Errorf("datenbank öffnen: %w", err)
	}
	read.SetMaxOpenConns(max(4, runtime.NumCPU()))
	return &DB{write: &pool{DB: write}, read: &pool{DB: read}, dir: filepath.Dir(path)}, nil
}

func (db *DB) Close() error { return errors.Join(db.read.Close(), db.write.Close()) }

func (db *DB) Ping(ctx context.Context) error {
	var one int
	return db.read.QueryRowContext(ctx, "SELECT 1").Scan(&one)
}

// Migrate bringt das Schema auf den aktuellen Stand. Vor Änderungen an einer
// bestehenden Datenbank entsteht eine Kopie, weil Rückmigrationen Daten verlieren können.
func (db *DB) Migrate(ctx context.Context, log *slog.Logger) error {
	folder, dialect := "migrations/sqlite", goose.DialectSQLite3
	if db.pg {
		folder, dialect = "migrations/postgres", goose.DialectPostgres
	}
	files, err := fs.Sub(migrationFiles, folder)
	if err != nil {
		return err
	}
	p, err := goose.NewProvider(dialect, db.write.DB, files)
	if err != nil {
		return fmt.Errorf("migrationen laden: %w", err)
	}
	current, target, err := p.GetVersions(ctx)
	if err != nil {
		return fmt.Errorf("schemaversion lesen: %w", err)
	}
	if current > target {
		return fmt.Errorf("die datenbank (schema %d) ist neuer als dieses programm (schema %d)", current, target)
	}
	if current == target {
		return nil
	}
	if current > 0 {
		dir := filepath.Join(db.dir, "backups")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("sicherungsordner anlegen: %w", err)
		}
		copyPath := filepath.Join(dir, fmt.Sprintf("schema-%d-%s.db", current, time.Now().UTC().Format("20060102T150405Z")))
		if err := db.Snapshot(ctx, copyPath); err != nil {
			return err
		}
		log.Info("datenbank vor der migration gesichert", "datei", copyPath)
	}
	if _, err := p.Up(ctx); err != nil {
		return fmt.Errorf("migration: %w", err)
	}
	log.Info("datenbank migriert", "von", current, "auf", target)
	return nil
}

func (db *DB) SchemaVersion(ctx context.Context) (v int64, err error) {
	err = db.read.QueryRowContext(ctx, "SELECT COALESCE(MAX(version_id), 0) FROM goose_db_version WHERE is_applied").Scan(&v)
	return v, err
}

// Snapshot schreibt im laufenden Betrieb eine in sich stimmige Kopie. Sie ist immer eine SQLite-Datei. Sicherungen
// passen dadurch zu beiden Datenbanken und sind zugleich der Weg von der einen zur anderen.
func (db *DB) Snapshot(ctx context.Context, target string) error {
	if db.pg {
		return db.export(ctx, target)
	}
	if _, err := db.write.ExecContext(ctx, "VACUUM INTO ?", target); err != nil {
		return fmt.Errorf("datenbank kopieren: %w", err)
	}
	return nil
}

// Sizes schätzt, wie viel eine Sicherung höchstens braucht: Datenbank und Dateiinhalte in Byte.
func (db *DB) Sizes(ctx context.Context) (database, blobs int64, err error) {
	query := "SELECT (SELECT page_count FROM pragma_page_count()) * (SELECT page_size FROM pragma_page_size())"
	if db.pg {
		query = "SELECT pg_database_size(current_database())"
	}
	err = errors.Join(db.read.QueryRowContext(ctx, query).Scan(&database),
		db.read.QueryRowContext(ctx, "SELECT COALESCE(SUM(size), 0) FROM blobs").Scan(&blobs))
	return database, blobs, err
}

// CheckFile prüft, ob path eine unbeschädigte Racklore-Datenbank ist, und liefert ihre Schemaversion.
func CheckFile(ctx context.Context, path string) (int64, error) {
	conn, err := sql.Open("sqlite", dsn(path, "_pragma=query_only(1)"))
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	var result string
	if err := conn.QueryRowContext(ctx, "PRAGMA integrity_check(1)").Scan(&result); err != nil {
		return 0, fmt.Errorf("integrität prüfen: %w", err)
	}
	if result != "ok" {
		return 0, fmt.Errorf("datenbank beschädigt: %s", result)
	}
	return (&DB{read: &pool{DB: conn}}).SchemaVersion(ctx)
}

// tx erfüllt die Tx-Schnittstellen aller Fachmodule.
type tx struct {
	ctx context.Context
	*sql.Tx
	pg bool
}

func run(ctx context.Context, db *pool, fn func(*tx) error) error {
	t, err := db.BeginTx(ctx, db.options)
	if err != nil {
		return fmt.Errorf("transaktion beginnen: %w", err)
	}
	// Nach erfolgreichem Commit ist Rollback wirkungslos.
	defer t.Rollback()
	if err := fn(&tx{ctx, t, db.pg}); err != nil {
		return err
	}
	if err := t.Commit(); err != nil {
		return fmt.Errorf("transaktion abschließen: %w", err)
	}
	return nil
}

func (t *tx) exec(query string, args ...any) error {
	_, err := t.ExecContext(t.ctx, query, args...)
	return err
}

func (t *tx) Audit(userID, action, subject string, detail map[string]any) error {
	data, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	id, at := uuid.NewV7().String(), time.Now()
	if err := t.exec("INSERT INTO audit_log (id, at, user_id, action, subject, detail) VALUES (?, ?, ?, ?, ?, ?)",
		id, at.UnixMilli(), nullable(userID), action, subject, string(data)); err != nil {
		return err
	}
	return t.publish(id, userID, action, subject, at)
}

// collect liest alle Zeilen einer Abfrage.
func collect[T any](t *tx, scan func(*sql.Rows) (T, error), query string, args ...any) ([]T, error) {
	rows, err := t.QueryContext(t.ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		item, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func scanString(r *sql.Rows) (s string, err error) { err = r.Scan(&s); return s, err }

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return problem.ErrNotFound
	}
	return err
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// jsonList übergibt Listen als einen Parameter, damit große Bäume nicht am
// Parameterlimit scheitern. Gegenstück ist json_each in der Abfrage.
func jsonList(ids []string) string {
	if ids == nil {
		ids = []string{}
	}
	data, _ := json.Marshal(ids) // []string lässt sich immer umwandeln
	return string(data)
}
