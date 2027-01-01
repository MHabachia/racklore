package store

import (
	"context"
	"io/fs"

	"github.com/pressly/goose/v3"
)

// CopiedTables macht die Liste für Tests sichtbar.
func CopiedTables() []string { return tables }

// MigrateDown geht auf eine ältere Schemaversion zurück.
func (db *DB) MigrateDown(ctx context.Context, version int64) error {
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
		return err
	}
	_, err = p.DownTo(ctx, version)
	return err
}

func (db *DB) Exec(ctx context.Context, query string, args ...any) error {
	_, err := db.write.ExecContext(ctx, query, args...)
	return err
}

func (db *DB) Text(ctx context.Context, query string, args ...any) (out string, err error) {
	err = db.write.QueryRowContext(ctx, query, args...).Scan(&out)
	return out, err
}
