package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"

	"racklore/internal/search"
)

// ErrInUse verhindert, dass zwei Server dieselbe Datenbank beschreiben.
var ErrInUse = errors.New("eine andere Racklore-Instanz benutzt diese PostgreSQL-Datenbank")

const (
	minPostgres  = 150000
	startupWait  = 30 * time.Second // beim gemeinsamen Start ist PostgreSQL oft noch nicht bereit
	maxIndexed   = 512 << 10        // ein tsvector fasst höchstens 1 MB
	maxIndexedKV = 64 << 10
)

// pool versteht die Abfragen dieses Pakets unabhängig von der Datenbank. Geschrieben sind sie für SQLite;
// was PostgreSQL anders nennt, übersetzt translate.
type pool struct {
	*sql.DB
	pg      bool
	options *sql.TxOptions
}

func (p *pool) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	query, args = adapt(p.pg, query, args)
	return p.DB.ExecContext(ctx, query, args...)
}

func (p *pool) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	query, args = adapt(p.pg, query, args)
	return p.DB.QueryRowContext(ctx, query, args...)
}

func (t *tx) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	query, args = adapt(t.pg, query, args)
	return t.Tx.ExecContext(ctx, query, args...)
}

func (t *tx) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	query, args = adapt(t.pg, query, args)
	return t.Tx.QueryContext(ctx, query, args...)
}

func (t *tx) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	query, args = adapt(t.pg, query, args)
	return t.Tx.QueryRowContext(ctx, query, args...)
}

func adapt(pg bool, query string, args []any) (string, []any) {
	if !pg {
		return query, args
	}
	out := make([]any, len(args))
	for i, a := range args {
		switch v := a.(type) {
		case bool: // Wahrheitswerte stehen in beiden Datenbanken als 0 und 1
			out[i] = int64(0)
			if v {
				out[i] = int64(1)
			}
		case string: // PostgreSQL kann das Nullzeichen nicht speichern
			out[i] = strings.ReplaceAll(v, "\x00", "\uFFFD")
		default:
			out[i] = a
		}
	}
	return translate(query), out
}

var (
	translated  sync.Map
	placeholder = regexp.MustCompile(`\?(\d*)`)
)

// translate merkt sich Ergebnisse. Die Zahl verschiedener Abfragen ist begrenzt, weil Werte nie darin stehen.
func translate(query string) string {
	if done, ok := translated.Load(query); ok {
		return done.(string)
	}
	n := 0
	out := placeholder.ReplaceAllStringFunc(query, func(p string) string {
		if p != "?" {
			return "$" + p[1:]
		}
		n++
		return "$" + strconv.Itoa(n)
	})
	out = jsonEach.ReplaceAllString(out, "json_array_elements_text(CAST($1 AS json)) AS json_each (value)")
	out = strings.ReplaceAll(out, "r.content ->> 'title'", "CAST(r.content AS json) ->> 'title'")
	translated.Store(query, out)
	return out
}

var jsonEach = regexp.MustCompile(`json_each\((\$\d+)\)`)

// OpenPostgres verbindet sich mit PostgreSQL. Der Datenordner nimmt weiterhin Dateien und Sicherungen auf.
// Die Sperre gegen eine zweite Instanz greift erst beim ersten Schreiben. So kann der Befehl backup neben dem Server lesen.
func OpenPostgres(ctx context.Context, url, dataDir string) (*DB, error) {
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		return nil, errors.New("die adresse der PostgreSQL-datenbank ist ungültig") // die Ursache nennt das Passwort
	}
	if cfg.ConnectTimeout == 0 {
		cfg.ConnectTimeout = 5 * time.Second
	}
	cfg.RuntimeParams["jit"] = "off" // das Übersetzen dauert länger als jede dieser Abfragen
	reading := cfg.Copy()
	reading.RuntimeParams["default_transaction_read_only"] = "on"

	// Die Sperre hängt an der Schreibverbindung: Wer sie nicht bekommt, kann auch nicht schreiben.
	write := stdlib.OpenDB(*cfg, stdlib.OptionAfterConnect(func(ctx context.Context, c *pgx.Conn) error {
		var free bool
		if err := c.QueryRow(ctx, "SELECT pg_try_advisory_lock(hashtextextended('racklore:' || current_schema(), 0))").Scan(&free); err != nil {
			return err
		}
		if !free {
			return ErrInUse
		}
		return nil
	}))
	write.SetMaxOpenConns(1)
	read := stdlib.OpenDB(*reading)
	read.SetMaxOpenConns(max(4, runtime.NumCPU()))
	read.SetMaxIdleConns(4)
	db := &DB{dir: dataDir, pg: true, write: &pool{DB: write, pg: true},
		read: &pool{DB: read, pg: true, options: &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true}}}
	if err := db.connect(ctx); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return db, nil
}

func (db *DB) connect(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, startupWait)
	defer cancel()
	for {
		var version int
		err := db.read.QueryRowContext(ctx, "SELECT CAST(current_setting('server_version_num') AS integer)").Scan(&version)
		var refused *pgconn.PgError
		switch {
		case err == nil && version < minPostgres:
			return fmt.Errorf("PostgreSQL %d ist zu alt, nötig ist mindestens %d", version/10000, minPostgres/10000)
		case err == nil:
			return nil
		case errors.As(err, &refused) && refused.Code != "57P03": // falsche Zugangsdaten werden durch Warten nicht richtig
			return fmt.Errorf("PostgreSQL lehnt die verbindung ab: %s", refused.Code)
		}
		select {
		case <-ctx.Done():
			return errors.New("PostgreSQL ist nicht erreichbar")
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// Claim nimmt die Sperre jetzt, statt auf das erste Schreiben zu warten.
func (db *DB) Claim(ctx context.Context) error { return db.write.PingContext(ctx) }

func (t *tx) searchTable() string {
	if t.pg {
		return "search_docs"
	}
	return "search_fts"
}

func (t *tx) indexPG(kind, id string, d search.Doc) error {
	fields := search.Normalize(d.Fields, maxIndexedKV)
	const head = `setweight(to_tsvector('simple', CAST(?8 AS TEXT)), 'A') || setweight(to_tsvector('simple', CAST(?9 AS TEXT)), 'B') ||
			setweight(to_tsvector('simple', CAST(?10 AS TEXT)), 'C')`
	return t.exec(`INSERT INTO search_docs (kind, ref_id, title, tags, fields, body, parts, head, words) VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7,
			`+head+`, `+head+` || setweight(to_tsvector('simple', CAST(?11 AS TEXT)), 'D'))
		ON CONFLICT (kind, ref_id) DO UPDATE SET title = excluded.title, tags = excluded.tags, fields = excluded.fields,
			body = excluded.body, parts = excluded.parts, head = excluded.head, words = excluded.words`,
		kind, id, d.Title, d.Tags, d.Fields, d.Body, search.Fold(d.Title+"\n"+d.Fields),
		search.Normalize(d.Title, maxIndexedKV), search.Normalize(d.Tags, maxIndexedKV), fields, search.Normalize(d.Body, maxIndexed))
}

// tsquery baut den Suchausdruck. Die Wörter bestehen nur aus Buchstaben und Ziffern, können also nichts verändern.
func tsquery(terms []string) string {
	var all []string
	for _, term := range terms {
		words := strings.Fields(search.Normalize(term, maxIndexedKV))
		if len(words) == 0 {
			continue
		}
		for i, w := range words {
			words[i] = "'" + w + "'"
		}
		words[len(words)-1] += ":*" // das letzte Wort darf unvollständig sein
		all = append(all, "("+strings.Join(words, " <-> ")+")")
	}
	return strings.Join(all, " & ")
}

// partsPG prüft Teiltreffer mitten im Wort. Die Texte sind kurz, ein eigener Index lohnt sich nicht.
func partsPG(m search.Match) (cond string, args []any) {
	conds := make([]string, len(m.Terms))
	for i, term := range m.Terms {
		conds[i], args = "strpos(parts, ?) > 0", append(args, search.Fold(term))
	}
	return strings.Join(conds, " AND "), args
}

func (t *tx) matchingPG(m search.Match) (query string, args []any) {
	query, args = "SELECT rowid FROM search_docs WHERE words @@ CAST(? AS tsquery)", []any{tsquery(m.Terms)}
	if m.Parts != "" {
		cond, values := partsPG(m)
		query, args = query+" UNION SELECT rowid FROM search_docs WHERE "+cond, append(args, values...)
	}
	return query, args
}

func scoredPG(m search.Match) (query string, args []any) {
	q := tsquery(m.Terms)
	// Dieselbe Rangfolge wie bei SQLite: Titel vor Schlagworten vor Feldern vor Text.
	// Bei sehr vielen Treffern zählt nur der Kopf. Jeden langen Text dafür zu laden, dauerte hunderte Millisekunden.
	query, args = `SELECT rowid, -ts_rank('{0.08, 0.4, 0.65, 1}', CASE WHEN (SELECT COUNT(*) FROM search_docs WHERE words @@ CAST(? AS tsquery)) <= 500
		THEN words ELSE head END, CAST(? AS tsquery)) FROM search_docs WHERE words @@ CAST(? AS tsquery)`, []any{q, q, q}
	if m.Parts != "" {
		cond, values := partsPG(m)
		query, args = query+" UNION ALL SELECT rowid, -0.05 FROM search_docs WHERE "+cond, append(args, values...)
	}
	return query, args
}
