package store

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"racklore/internal/search"
)

func (t *tx) Index(kind, id string, d search.Doc) error {
	if t.pg {
		return t.indexPG(kind, id, d)
	}
	if err := t.exec("INSERT INTO search_docs (kind, ref_id) VALUES (?, ?) ON CONFLICT DO NOTHING", kind, id); err != nil {
		return err
	}
	var row int64
	if err := t.QueryRowContext(t.ctx, "SELECT rowid FROM search_docs WHERE kind = ? AND ref_id = ?", kind, id).Scan(&row); err != nil {
		return err
	}
	if err := t.exec("INSERT OR REPLACE INTO search_fts (rowid, title, tags, fields, body) VALUES (?, ?, ?, ?, ?)",
		row, d.Title, d.Tags, d.Fields, d.Body); err != nil {
		return err
	}
	return t.exec("INSERT OR REPLACE INTO search_tri (rowid, title, fields) VALUES (?, ?, ?)", row, d.Title, d.Fields)
}

// matching liefert eine Abfrage aller Treffer in search_docs.
func (t *tx) matching(m search.Match) (query string, args []any) {
	if t.pg {
		return t.matchingPG(m)
	}
	query, args = "SELECT rowid FROM search_fts WHERE search_fts MATCH ?", []any{m.Words}
	if m.Parts != "" {
		query, args = query+" UNION SELECT rowid FROM search_tri WHERE search_tri MATCH ?", append(args, m.Parts)
	}
	return query, args
}

// scored liefert Treffer mit Bewertung, kleiner ist besser.
func (db *DB) scored(m search.Match) (query string, args []any) {
	if db.pg {
		return scoredPG(m)
	}
	// Gewichte: Titel vor Schlagworten vor Feldern vor Text.
	query, args = "SELECT rowid, bm25(search_fts, 12.0, 8.0, 5.0, 1.0) FROM search_fts WHERE search_fts MATCH ?", []any{m.Words}
	if m.Parts != "" {
		query, args = query+" UNION ALL SELECT rowid, bm25(search_tri, 4.0, 2.0) FROM search_tri WHERE search_tri MATCH ?", append(args, m.Parts)
	}
	return query, args
}

const (
	hitStart = "\x02"
	hitStop  = "\x03"
)

func (db *DB) Search(ctx context.Context, q search.Query, m search.Match, scopes []string, all bool) (hits []search.Hit, err error) {
	var sqlText strings.Builder
	var args []any
	arg := func(v any) string { args = append(args, v); return "?" }

	// MATERIALIZED ist nötig: Beim Zusammenfassen mit GROUP BY verlöre bm25 seinen Kontext.
	order := "updated DESC, d.ref_id"
	if m.Words != "" {
		hits, values := db.scored(m)
		sqlText.WriteString("WITH hits (id, score) AS MATERIALIZED (" + hits + "), best AS (SELECT id, MIN(score) AS score FROM hits GROUP BY id) ")
		args = append(args, values...)
		order = "b.score, updated DESC, d.ref_id"
	}
	sqlText.WriteString(`SELECT d.rowid, d.kind, d.ref_id, COALESCE(n.title, f.name), COALESCE(n.slug, ''), COALESCE(e.type_id, ''), COALESCE(e.status, ''),
		COALESCE(n.updated_at, f.updated_at) AS updated FROM `)
	if m.Words != "" {
		sqlText.WriteString("best b JOIN search_docs d ON d.rowid = b.id ")
	} else {
		sqlText.WriteString("search_docs d ")
	}
	sqlText.WriteString(`LEFT JOIN nodes n ON d.kind <> 'file' AND n.id = d.ref_id AND n.deleted_at IS NULL
		LEFT JOIN entries e ON e.node_id = n.id
		LEFT JOIN files f ON d.kind = 'file' AND f.id = d.ref_id AND f.deleted_at IS NULL
		WHERE (n.id IS NOT NULL OR f.id IS NOT NULL)`)
	if !all {
		s := jsonList(scopes)
		sqlText.WriteString(" AND (n.acl_scope_id IN (SELECT value FROM json_each(" + arg(s) + ")) OR (f.id IS NOT NULL AND " + fileVisible + "))")
		args = append(args, s, s, s)
	}
	if q.Kind != "" {
		sqlText.WriteString(" AND d.kind = " + arg(q.Kind))
	}
	if q.Type != "" {
		sqlText.WriteString(" AND e.type_id = " + arg(q.Type))
	}
	if q.Status != "" {
		sqlText.WriteString(" AND e.status = " + arg(q.Status))
	}
	if q.Tag != "" {
		sqlText.WriteString(" AND (EXISTS (SELECT 1 FROM node_tags g WHERE g.node_id = n.id AND g.tag = " + arg(q.Tag) +
			") OR EXISTS (SELECT 1 FROM file_tags g WHERE g.file_id = f.id AND g.tag = " + arg(q.Tag) + "))")
	}
	if q.Folder != "" {
		sqlText.WriteString(` AND COALESCE(n.id, f.entry_id) IN (WITH RECURSIVE sub (id) AS (SELECT id FROM nodes WHERE parent_id = ` + arg(q.Folder) +
			` UNION SELECT c.id FROM nodes c JOIN sub ON c.parent_id = sub.id) SELECT id FROM sub)`)
	}
	sqlText.WriteString(" ORDER BY " + order + " LIMIT " + arg(q.Limit) + " OFFSET " + arg(q.Offset))

	err = run(ctx, db.read, func(t *tx) error {
		if t.pg {
			// Der Planer unterschätzt, wie teuer es ist, die ausgelagerten Wortlisten aller Zeilen zu lesen.
			if err := t.exec("SET LOCAL enable_seqscan = off"); err != nil {
				return err
			}
		}
		type row struct {
			id  int64
			hit search.Hit
		}
		rows, err := collect(t, func(r *sql.Rows) (x row, err error) {
			var at int64
			err = r.Scan(&x.id, &x.hit.Kind, &x.hit.ID, &x.hit.Title, &x.hit.Slug, &x.hit.TypeID, &x.hit.Status, &at)
			x.hit.UpdatedAt, x.hit.Snippet = time.UnixMilli(at).UTC(), []search.Segment{}
			return x, err
		}, sqlText.String(), args...)
		if err != nil {
			return err
		}
		hits = make([]search.Hit, len(rows))
		for i, r := range rows {
			hits[i] = r.hit
			if m.Words == "" {
				continue
			}
			// Ausschnitte nur für die angezeigten Treffer, da sie teuer sind.
			if hits[i].Snippet, err = t.snippet(r.id, m); err != nil {
				return err
			}
		}
		return nil
	})
	return hits, err
}

func (t *tx) snippet(row int64, m search.Match) ([]search.Segment, error) {
	var body, fields string
	if err := t.QueryRowContext(t.ctx, "SELECT body, fields FROM "+t.searchTable()+" WHERE rowid = ?", row).Scan(&body, &fields); err != nil {
		return nil, err
	}
	for _, text := range []string{body, fields} {
		if found := search.Excerpt(text, m.Terms); len(found) > 0 {
			return found, nil
		}
	}
	if m.Parts == "" {
		return []search.Segment{}, nil
	}
	if t.pg {
		return search.ExcerptPart(fields, m.Terms), nil
	}
	// Teiltreffer mitten im Wort kennt nur der Trigram-Index. Dort stehen nur kurze Texte.
	found, err := collect(t, scanString, "SELECT snippet(search_tri, 1, ?, ?, '…', 40) FROM search_tri WHERE search_tri MATCH ? AND rowid = ?",
		hitStart, hitStop, m.Parts, row)
	if err != nil {
		return nil, err
	}
	if len(found) == 1 && strings.Contains(found[0], hitStart) {
		return segments(found[0]), nil
	}
	return []search.Segment{}, nil
}

func segments(s string) []search.Segment {
	out := []search.Segment{}
	for i, part := range strings.Split(s, hitStart) {
		hit, rest, marked := strings.Cut(part, hitStop)
		if i == 0 || !marked {
			hit, rest = "", part
		}
		if hit != "" {
			out = append(out, search.Segment{Text: hit, Hit: true})
		}
		if rest = strings.ReplaceAll(rest, "\n", " "); rest != "" {
			out = append(out, search.Segment{Text: rest})
		}
	}
	return out
}

func (db *DB) Tags(ctx context.Context, scopes []string, all bool) (tags []string, err error) {
	err = run(ctx, db.read, func(t *tx) error {
		nodes, files, args := "SELECT g.tag FROM node_tags g JOIN nodes n ON n.id = g.node_id WHERE n.deleted_at IS NULL",
			"SELECT g.tag FROM file_tags g JOIN files f ON f.id = g.file_id WHERE f.deleted_at IS NULL", []any{}
		if !all {
			s := jsonList(scopes)
			nodes, files, args = nodes+" AND n.acl_scope_id IN (SELECT value FROM json_each(?))", files+" AND "+fileVisible, []any{s, s, s, s}
		}
		tags, err = collect(t, scanString, nodes+" UNION "+files+" ORDER BY 1", args...)
		return err
	})
	return tags, err
}
