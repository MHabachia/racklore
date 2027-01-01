// Package search beantwortet Volltextanfragen über alles, was ein Benutzer sehen darf.
package search

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"racklore/internal/access"
)

const (
	KindFolder = "folder"
	KindEntry  = "entry"
	KindFile   = "file"

	maxWords = 12
	maxLimit = 100
)

// Doc ist der durchsuchbare Inhalt eines Objekts.
type Doc struct {
	Title  string
	Tags   string
	Fields string // technische Werte, auch für Teiltreffer
	Body   string
}

type Query struct {
	Text   string
	Kind   string
	Type   string
	Status string
	Tag    string
	Folder string // nur Inhalte unterhalb dieses Ordners
	Limit  int
	Offset int
}

type Segment struct {
	Text string `json:"text"`
	Hit  bool   `json:"hit"`
}

type Hit struct {
	Kind      string    `json:"kind" enum:"folder,entry,file"`
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Slug      string    `json:"slug"`
	TypeID    string    `json:"typeId"`
	Status    string    `json:"status"`
	UpdatedAt time.Time `json:"updatedAt"`
	Snippet   []Segment `json:"snippet" nullable:"false" doc:"Fundstelle, leer bei Treffern nur im Titel"`
}

// Match sind die fertigen Ausdrücke für die beiden Indizes. Leer bedeutet: nicht abfragen.
type Match struct {
	Words, Parts string
	Terms        []string // die einzelnen Wörter, für den Textausschnitt
}

type Store interface {
	Search(ctx context.Context, q Query, m Match, scopes []string, all bool) ([]Hit, error)
	Tags(ctx context.Context, scopes []string, all bool) ([]string, error)
}

type Service struct{ store Store }

func NewService(s Store) *Service { return &Service{store: s} }

func (s *Service) Search(ctx context.Context, v access.Viewer, q Query) (hits []Hit, more bool, err error) {
	if q.Limit <= 0 || q.Limit > maxLimit {
		q.Limit = maxLimit
	}
	limit := q.Limit
	q.Limit++ // ein Treffer mehr verrät, ob es weitergeht
	scopes, all := v.ReadableScopes()
	hits, err = s.store.Search(ctx, q, Compile(q.Text), scopes, all)
	if len(hits) > limit {
		return hits[:limit], true, err
	}
	return hits, false, err
}

// Tags liefert alle Schlagworte sichtbarer Einträge.
func (s *Service) Tags(ctx context.Context, v access.Viewer) ([]string, error) {
	scopes, all := v.ReadableScopes()
	return s.store.Tags(ctx, scopes, all)
}

// Compile setzt jedes Wort in Anführungszeichen. Damit hat keine Eingabe eine Bedeutung als FTS5-Syntax.
func Compile(text string) Match {
	words := strings.Fields(strings.Map(func(r rune) rune {
		if r < 32 || r == utf8.RuneError {
			return ' '
		}
		return r
	}, text))
	words = words[:min(len(words), maxWords)]
	var full, parts []string
	partial := len(words) > 0
	for _, w := range words {
		quoted := `"` + strings.ReplaceAll(w, `"`, `""`) + `"`
		full = append(full, quoted+"*")
		if utf8.RuneCountInString(w) < 3 {
			partial = false // der Trigram-Index kennt keine kürzeren Teile
		}
		parts = append(parts, quoted)
	}
	m := Match{Words: strings.Join(full, " "), Terms: words}
	if partial {
		m.Parts = strings.Join(parts, " ")
	}
	return m
}
