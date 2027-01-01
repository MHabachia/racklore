// Package content wandelt Markdown in bereinigtes HTML um und liest Verweise und Text daraus.
package content

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"

	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

// Link ist ein Verweis der Form [[id|Titel]] oder, ohne bekanntes Ziel, [[Titel]].
type Link struct {
	Target string
	Title  string

	start, stop int
	separator   string
	inTable     bool // dort trennt ein unmaskierter Strich die Spalten
}

// Target beschreibt das sichtbare Ziel eines Verweises.
type Target struct{ Title, Href string }

// Context liefert, was der Text nur benennt. Fehlendes gilt als nicht vorhanden oder nicht sichtbar.
type Context struct {
	Links    map[string]Target // Eintrags-ID → Ziel
	Snippets map[string]string // Baustein-ID → Markdown
	// FileBase ersetzt die Adresse, unter der eingebundene Dateien liegen. Verweise auf Dateien zeigen dann
	// ebenfalls direkt auf den Inhalt, weil es außerhalb der Anwendung keine Dateiseite gibt.
	FileBase string
}

var (
	policy   = newPolicy()
	markdown = goldmark.New(
		goldmark.WithExtensions(extension.GFM, syntax{}),
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
	)
	fileLink = regexp.MustCompile(`^/files/(` + uuidPattern + `)$`)
)

func newPolicy() *bluemonday.Policy {
	p := bluemonday.UGCPolicy()
	p.AllowAttrs("class").Matching(regexp.MustCompile(`^language-[A-Za-z0-9_+#.-]{1,40}$`)).OnElements("code")
	p.AllowAttrs("class").Matching(regexp.MustCompile(`^(snippet|callout (note|tip|important|warning|caution))$`)).OnElements("div")
	p.AllowAttrs("class").Matching(regexp.MustCompile(`^wiki(-missing)?$`)).OnElements("a", "span")
	p.AllowAttrs("type").Matching(regexp.MustCompile(`^checkbox$`)).OnElements("input")
	p.AllowAttrs("checked", "disabled").OnElements("input")
	p.AllowURLSchemes("http", "https", "mailto", "ssh", "sftp", "ftp", "smb", "nfs", "rdp", "vnc")
	p.RequireNoFollowOnLinks(true)
	p.RequireNoReferrerOnFullyQualifiedLinks(true)
	p.AddTargetBlankToFullyQualifiedLinks(true)
	return p
}

func parse(source []byte) ast.Node { return markdown.Parser().Parse(text.NewReader(source)) }

func walk(root ast.Node, visit func(ast.Node)) {
	// Der Rückgabewert ist nur gesetzt, wenn visit einen Fehler lieferte; das kann hier nicht vorkommen.
	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			visit(n)
		}
		return ast.WalkContinue, nil
	})
}

// HTML liefert die bereinigte Ansicht.
func HTML(body string, c Context) (string, error) {
	raw, err := render(body, c, true)
	if err != nil {
		return "", err
	}
	return policy.Sanitize(raw), nil
}

func render(body string, c Context, withSnippets bool) (string, error) {
	source := []byte(body)
	doc := parse(source)
	var failed error
	walk(doc, func(n ast.Node) {
		switch n := n.(type) {
		case *wikiLink:
			if t, ok := c.Links[n.Target]; ok {
				n.Title, n.href = t.Title, t.Href
			}
		case *ast.Image:
			// Im Text steht die Seite der Datei, im Bild wird ihr Inhalt gebraucht.
			if m := fileLink.FindSubmatch(n.Destination); m != nil {
				if c.FileBase == "" {
					n.Destination = []byte("/api/v1/files/" + string(m[1]) + "/content")
				} else {
					n.Destination = []byte(c.FileBase + string(m[1]))
				}
			}
		case *ast.Link:
			if m := fileLink.FindSubmatch(n.Destination); m != nil && c.FileBase != "" {
				n.Destination = []byte(c.FileBase + string(m[1]))
			}
		case *snippet:
			// Bausteine in Bausteinen bleiben ungelöst. Das schließt Endlosschleifen aus.
			if inner, ok := c.Snippets[n.id]; ok && withSnippets && failed == nil {
				n.html, failed = render(inner, c, false)
			}
		}
	})
	if failed != nil {
		return "", failed
	}
	var buf bytes.Buffer
	if err := markdown.Renderer().Render(&buf, source, doc); err != nil {
		return "", fmt.Errorf("markdown umwandeln: %w", err)
	}
	return buf.String(), nil
}

// Refs nennt alles, worauf der Text verweist.
type Refs struct {
	Links    []Link
	Snippets []string
	Files    []string
}

func References(body string) (r Refs) {
	walk(parse([]byte(body)), func(n ast.Node) {
		switch n := n.(type) {
		case *wikiLink:
			l := n.Link
			l.inTable = inTable(n)
			r.Links = append(r.Links, l)
		case *snippet:
			r.Snippets = append(r.Snippets, n.id)
		case *ast.Image:
			if m := fileLink.FindSubmatch(n.Destination); m != nil {
				r.Files = append(r.Files, string(m[1]))
			}
		case *ast.Link:
			if m := fileLink.FindSubmatch(n.Destination); m != nil {
				r.Files = append(r.Files, string(m[1]))
			}
		}
	})
	return r
}

var linkTitle = strings.NewReplacer("[", "(", "]", ")", "|", "/", "\\", "/", "\n", " ")

// RewriteLinks ersetzt die übergebenen Verweise im Text. Codeblöcke bleiben unberührt,
// weil die Fundstellen aus dem Parser stammen. links muss aus References(body) stammen.
func RewriteLinks(body string, links []Link) string {
	var b strings.Builder
	last := 0
	for _, l := range links {
		if l.Target == "" || l.start < last {
			continue
		}
		sep := l.separator
		if l.inTable {
			sep = `\|`
		} else if sep == "" {
			sep = "|"
		}
		b.WriteString(body[last:l.start])
		b.WriteString("[[" + l.Target + sep + linkTitle.Replace(l.Title) + "]]")
		last = l.stop
	}
	b.WriteString(body[last:])
	return b.String()
}

func inTable(n ast.Node) bool {
	for p := n.Parent(); p != nil; p = p.Parent() {
		if p.Kind() == east.KindTableCell {
			return true
		}
	}
	return false
}

// Text liefert den lesbaren Text für die Suche, ohne Auszeichnung und IDs.
func Text(body string) string {
	source := []byte(body)
	var b strings.Builder
	walk(parse(source), func(n ast.Node) {
		if n.Type() == ast.TypeBlock {
			b.WriteByte('\n')
		}
		switch n := n.(type) {
		case *ast.Text:
			b.Write(n.Segment.Value(source))
			if n.SoftLineBreak() || n.HardLineBreak() {
				b.WriteByte(' ')
			}
		case *ast.String:
			b.Write(n.Value)
		case *ast.AutoLink:
			b.Write(n.Label(source))
		case *ast.RawHTML:
			b.Write(n.Segments.Value(source))
		case *ast.CodeBlock, *ast.FencedCodeBlock, *ast.HTMLBlock:
			b.Write(n.Lines().Value(source))
		case *wikiLink:
			b.WriteString(n.Title)
		}
	})
	return strings.TrimSpace(b.String())
}
