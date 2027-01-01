package search

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const (
	excerptChunk = 32 << 10
	excerptWords = 18
	excerptLead  = 4   // Wörter vor der Fundstelle
	excerptEdge  = 100 // Bytes; Base64 und Ähnliches bildet sonst riesige Wörter
)

type token struct {
	start, end int
	text       string // klein geschrieben und ohne Akzente, wie im Index
}

// Excerpt zeigt eine Fundstelle im Text. Die eingebaute Funktion von FTS5 bewertet jede Fundstelle einzeln
// und braucht bei Logdateien, in denen sich Wörter hundertfach wiederholen, mehrere Millisekunden je Treffer.
func Excerpt(text string, words []string) []Segment {
	terms := make([][]token, 0, len(words))
	for _, w := range words {
		if t := tokens(w); len(t) > 0 {
			terms = append(terms, t)
		}
	}
	for len(terms) > 0 && text != "" {
		chunk := text
		if len(chunk) > excerptChunk {
			// An einem Leerzeichen trennen, sonst zerfiele ein Wort. Ganz ohne Leerzeichen am nächsten Zeichen.
			cut := strings.LastIndexAny(chunk[:excerptChunk], " \n\t") + 1
			for cut == 0 || !utf8.RuneStart(text[cut]) {
				cut = max(cut, excerptChunk-1) + 1
			}
			chunk = text[:cut]
		}
		if s := excerptIn(chunk, terms); s != nil {
			return s
		}
		text = text[len(chunk):]
	}
	return []Segment{}
}

// Normalize zerlegt Text wie der Index in klein geschriebene Wörter ohne Akzente, getrennt durch Leerzeichen.
// Was über limit Bytes hinausgeht, entfällt.
func Normalize(text string, limit int) string {
	var b strings.Builder
	for _, t := range tokens(text) {
		if b.Len()+len(t.text)+1 > limit {
			break
		}
		if t.text == "" {
			continue // bestand nur aus Akzenten
		}
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(t.text)
	}
	return b.String()
}

// Fold schreibt klein und entfernt Akzente, lässt den Text sonst unverändert.
func Fold(text string) string { return fold(text) }

// ExcerptPart zeigt den ersten Teiltreffer mitten im Wort.
func ExcerptPart(text string, terms []string) []Segment {
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		folded := fold(line)
		for _, term := range terms {
			term = fold(term)
			at := strings.Index(folded, term)
			if term == "" || at < 0 {
				continue
			}
			if len(folded) != len(line) || len(line) > 4*excerptEdge {
				// Akzente verschieben die Stellen, und lange Zeilen bräuchten einen Ausschnitt.
				return []Segment{{Text: line[:back(line, 4*excerptEdge, 0)]}}
			}
			out := []Segment{}
			for _, s := range []Segment{{line[:at], false}, {line[at : at+len(term)], true}, {line[at+len(term):], false}} {
				if s.Text != "" {
					out = append(out, s)
				}
			}
			return out
		}
	}
	return []Segment{}
}

type span struct{ from, to, term int } // Tokenpositionen, to ausschließlich

func excerptIn(text string, terms [][]token) []Segment {
	toks := tokens(text)
	var found []span
	for i := range toks {
		for n, term := range terms {
			if matches(toks[i:], term) {
				found = append(found, span{i, i + len(term), n})
				break
			}
		}
	}
	if len(found) == 0 {
		return nil
	}
	// Das Fenster mit den meisten verschiedenen Suchwörtern sagt am meisten aus.
	best, most := 0, 0
	for i := range found {
		seen := map[int]bool{}
		for _, f := range found[i:] {
			if f.to > found[i].from+excerptWords-excerptLead {
				break
			}
			seen[f.term] = true
		}
		if len(seen) > most {
			best, most = i, len(seen)
		}
		if most == len(terms) {
			break
		}
	}
	first := max(0, found[best].from-excerptLead)
	last := max(min(len(toks), first+excerptWords), found[best].to)

	out := []Segment{}
	add := func(s string, hit bool) {
		if s != "" {
			out = append(out, Segment{strings.Map(flatten, s), hit})
		}
	}
	at := 0
	if first > 0 {
		// Bis zum Leerzeichen zurück, damit eine IP oder ein Pfad nicht mitten im Wert beginnt.
		at = strings.LastIndexAny(text[:toks[first].start], " \n\t") + 1
	}
	at = max(at, back(text, toks[found[best].from].start, excerptEdge))
	if at > 0 {
		add("…", false)
	}
	for _, f := range found[best:] {
		if f.to > last {
			break
		}
		if toks[f.from].start < at {
			continue // überlappt mit der vorigen Fundstelle
		}
		add(text[at:toks[f.from].start], false)
		at = toks[f.to-1].end
		add(text[toks[f.from].start:min(at, back(text, toks[f.from].start+excerptEdge, 0))], true)
	}
	end := max(at, min(toks[last-1].end, back(text, at+2*excerptEdge, 0)))
	add(text[at:end], false)
	if last < len(toks) || end < toks[last-1].end {
		add("…", false)
	}
	return out
}

func flatten(r rune) rune {
	if r == '\n' || r == '\r' || r == '\t' {
		return ' '
	}
	return r
}

// back liefert die Stelle n Bytes vor at, ohne ein Zeichen zu zerteilen.
func back(s string, at, n int) int {
	i := min(max(0, at-n), len(s))
	for i > 0 && i < len(s) && !utf8.RuneStart(s[i]) {
		i--
	}
	return i
}

// matches vergleicht wie der Index: Das letzte Wort darf unvollständig sein.
func matches(at, term []token) bool {
	if len(at) < len(term) {
		return false
	}
	last := len(term) - 1
	for i, t := range term[:last] {
		if at[i].text != t.text {
			return false
		}
	}
	return strings.HasPrefix(at[last].text, term[last].text)
}

func tokens(s string) []token {
	out := make([]token, 0, len(s)/6)
	start := -1
	for i, r := range s {
		if unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Co, r) {
			if start < 0 {
				start = i
			}
		} else if start >= 0 {
			out = append(out, token{start, i, fold(s[start:i])})
			start = -1
		}
	}
	if start >= 0 {
		out = append(out, token{start, len(s), fold(s[start:])})
	}
	return out
}

func fold(s string) string {
	s = strings.ToLower(s)
	for i := range len(s) {
		if s[i] >= utf8.RuneSelf {
			return strings.Map(func(r rune) rune {
				if unicode.Is(unicode.Mn, r) {
					return -1
				}
				return r
			}, norm.NFD.String(s))
		}
	}
	return s
}
