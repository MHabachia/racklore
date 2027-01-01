package content

import (
	"regexp"
	"strings"

	"github.com/yuin/goldmark/ast"
)

// Dest ist ein Verweis in fremdem Markdown: [Text](Ziel), ![Text](Ziel) oder [[Ziel|Text]].
type Dest struct {
	URL   string
	Text  string
	Image bool
	Wiki  bool
}

// NewDest ersetzt ihn. Ist EntryID gesetzt, entsteht nach Möglichkeit ein Wiki-Link mit Title.
type NewDest struct {
	URL     string
	EntryID string
	Title   string
}

const destPattern = `(<[^<>\n]+>|(?:[^()\s<>]|\([^()\s]*\))+)`

var (
	simpleLink = regexp.MustCompile(`(!?)\[([^\[\]\n]*)\]\(\s*` + destPattern + `(\s+(?:"[^"\n]*"|'[^'\n]*'))?\s*\)`)
	linkTail   = regexp.MustCompile(`\]\(\s*` + destPattern + `((?:\s+(?:"[^"\n]*"|'[^'\n]*'))?\s*\))`)
	linkDef    = regexp.MustCompile(`(?m)^( {0,3}\[[^\[\]\n]+\]:[ \t]*)` + destPattern)
	foreignRef = regexp.MustCompile(`(!?)\[\[([^\[\]\n|]+?)(?:\\?\|([^\[\]\n]*))?\]\]`)
)

// RewriteDestinations ersetzt Verweise, für die fn ein neues Ziel nennt. Code bleibt unberührt.
func RewriteDestinations(body string, fn func(Dest) (NewDest, bool)) string {
	// Spätere Durchgänge sollen nicht erneut anfassen, was frühere geschrieben haben.
	written, ask := map[string]bool{}, fn
	fn = func(d Dest) (NewDest, bool) {
		if written[d.URL] {
			return NewDest{}, false
		}
		n, ok := ask(d)
		if ok {
			written[n.URL], written[n.EntryID], written["/e/"+n.EntryID] = true, true, true
		}
		return n, ok
	}
	// Maskiert, weil der Strich in Tabellen sonst die Zelle teilt. Außerhalb wird er am Ende wieder schlicht.
	wiki := func(n NewDest) string { return "[[" + n.EntryID + `\|` + linkTitle.Replace(n.Title) + "]]" }
	plain := func(n NewDest) string {
		if n.EntryID != "" {
			return "/e/" + n.EntryID
		}
		return n.URL
	}
	body = replaceOutsideCode(body, foreignRef, func(m []string) (string, bool) {
		n, ok := fn(Dest{URL: m[2], Text: m[3], Image: m[1] != "", Wiki: true})
		if !ok {
			return "", false
		}
		if n.EntryID != "" {
			return wiki(n), true
		}
		text := m[3]
		if text == "" {
			text = m[2]
		}
		return m[1] + "[" + text + "](" + n.URL + ")", true
	})
	body = replaceOutsideCode(body, simpleLink, func(m []string) (string, bool) {
		n, ok := fn(Dest{URL: strings.Trim(m[3], "<>"), Text: m[2], Image: m[1] != ""})
		switch {
		case !ok:
			return "", false
		case n.EntryID != "" && m[1] == "":
			return wiki(n), true
		}
		return m[1] + "[" + m[2] + "](" + plain(n) + m[4] + ")", true
	})
	// Übrig sind Verweise um ein Bild herum und Verweise über eine Definition.
	body = replaceOutsideCode(body, linkTail, func(m []string) (string, bool) {
		n, ok := fn(Dest{URL: strings.Trim(m[1], "<>")})
		return "](" + plain(n) + m[2], ok
	})
	body = replaceOutsideCode(body, linkDef, func(m []string) (string, bool) {
		n, ok := fn(Dest{URL: strings.Trim(m[2], "<>")})
		return m[1] + plain(n), ok
	})
	var links []Link
	for _, l := range References(body).Links {
		if written[l.Target] && !l.inTable {
			l.separator = "|"
			links = append(links, l)
		}
	}
	return RewriteLinks(body, links)
}

func replaceOutsideCode(body string, re *regexp.Regexp, fn func(m []string) (string, bool)) string {
	if !strings.Contains(body, "[") && !strings.Contains(body, "]") {
		return body // alle Muster brauchen eine Klammer, und die Suche ist bei langen Texten teuer
	}
	found := re.FindAllStringSubmatchIndex(body, -1)
	if len(found) == 0 {
		return body
	}
	code := codeRanges(body)
	var b strings.Builder
	last := 0
	for _, idx := range found {
		for len(code) > 0 && code[0][1] <= idx[0] {
			code = code[1:]
		}
		if len(code) > 0 && code[0][0] < idx[1] {
			continue
		}
		m := make([]string, len(idx)/2)
		for i := range m {
			if idx[2*i] >= 0 {
				m[i] = body[idx[2*i]:idx[2*i+1]]
			}
		}
		if repl, ok := fn(m); ok {
			b.WriteString(body[last:idx[0]] + repl)
			last = idx[1]
		}
	}
	b.WriteString(body[last:])
	return b.String()
}

// codeRanges nennt die Stellen mit Code in der Reihenfolge des Textes.
func codeRanges(body string) (out [][2]int) {
	walk(parse([]byte(body)), func(n ast.Node) {
		switch n := n.(type) {
		case *ast.FencedCodeBlock, *ast.CodeBlock, *ast.HTMLBlock:
			for i := range n.Lines().Len() {
				out = append(out, [2]int{n.Lines().At(i).Start, n.Lines().At(i).Stop})
			}
		case *ast.CodeSpan:
			for c := n.FirstChild(); c != nil; c = c.NextSibling() {
				if t, ok := c.(*ast.Text); ok {
					out = append(out, [2]int{t.Segment.Start, t.Segment.Stop})
				}
			}
		}
	})
	return out
}

var (
	ownLink    = regexp.MustCompile(`^(` + uuidPattern + `)$`)
	ownEntry   = regexp.MustCompile(`^/e/(` + uuidPattern + `)(?:/[^/]*)?$`)
	ownSnippet = regexp.MustCompile(`(?m)^\{\{block:(` + uuidPattern + `)\}\}[ \t]*$`)
)

// EntryID und FileID erkennen Ziele innerhalb der Anwendung.
func (d Dest) EntryID() string {
	re := ownEntry
	if d.Wiki {
		re = ownLink
	}
	if m := re.FindStringSubmatch(d.URL); m != nil {
		return m[1]
	}
	return ""
}

func (d Dest) FileID() string {
	if m := fileLink.FindStringSubmatch(d.URL); m != nil {
		return m[1]
	}
	return ""
}

// ExpandSnippets setzt Bausteine ein, damit der Text ohne die Anwendung vollständig ist.
func ExpandSnippets(body string, snippets map[string]string) string {
	return replaceOutsideCode(body, ownSnippet, func(m []string) (string, bool) {
		text, ok := snippets[m[1]]
		return strings.TrimRight(text, "\n"), ok
	})
}
