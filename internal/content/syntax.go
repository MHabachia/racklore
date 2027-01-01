package content

import (
	"bytes"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

var (
	kindWikiLink = ast.NewNodeKind("WikiLink")
	kindSnippet  = ast.NewNodeKind("Snippet")
	kindCallout  = ast.NewNodeKind("Callout")

	uuidPattern = `[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}`
	// In Tabellenzellen steht der Trennstrich maskiert: [[id\|Titel]].
	wikiPattern    = regexp.MustCompile(`^\[\[(?:(` + uuidPattern + `)(\\?\|))?([^\[\]\n]+)\]\]`)
	snippetPattern = regexp.MustCompile(`^\{\{block:(` + uuidPattern + `)\}\}[ \t]*\r?\n?$`)
	calloutPattern = regexp.MustCompile(`(?i)^\[!(note|tip|important|warning|caution)\]\s*$`)
)

type wikiLink struct {
	ast.BaseInline
	Link
	href string // leer: Ziel fehlt oder ist nicht sichtbar
}

func (*wikiLink) Kind() ast.NodeKind              { return kindWikiLink }
func (n *wikiLink) Dump(source []byte, level int) { ast.DumpHelper(n, source, level, nil, nil) }

type snippet struct {
	ast.BaseBlock
	id   string
	html string
}

func (*snippet) Kind() ast.NodeKind              { return kindSnippet }
func (n *snippet) Dump(source []byte, level int) { ast.DumpHelper(n, source, level, nil, nil) }

type callout struct {
	ast.BaseBlock
	kind string
}

func (*callout) Kind() ast.NodeKind              { return kindCallout }
func (n *callout) Dump(source []byte, level int) { ast.DumpHelper(n, source, level, nil, nil) }

type wikiParser struct{}

func (wikiParser) Trigger() []byte { return []byte{'['} }

func (wikiParser) Parse(_ ast.Node, block text.Reader, _ parser.Context) ast.Node {
	line, segment := block.PeekLine()
	m := wikiPattern.FindSubmatch(line)
	if m == nil {
		return nil
	}
	block.Advance(len(m[0]))
	return &wikiLink{Link: Link{Target: string(m[1]), Title: strings.TrimSpace(string(m[3])),
		start: segment.Start, stop: segment.Start + len(m[0]), separator: string(m[2])}}
}

type snippetParser struct{}

func (snippetParser) Trigger() []byte { return []byte{'{'} }

func (snippetParser) Open(_ ast.Node, reader text.Reader, _ parser.Context) (ast.Node, parser.State) {
	line, _ := reader.PeekLine()
	m := snippetPattern.FindSubmatch(line)
	if m == nil {
		return nil, parser.NoChildren
	}
	reader.AdvanceToEOL()
	return &snippet{id: string(m[1])}, parser.NoChildren
}

func (snippetParser) Continue(ast.Node, text.Reader, parser.Context) parser.State {
	return parser.Close
}
func (snippetParser) Close(ast.Node, text.Reader, parser.Context) {}
func (snippetParser) CanInterruptParagraph() bool                 { return true }
func (snippetParser) CanAcceptIndentedLine() bool                 { return false }

// calloutTransformer macht aus "> [!NOTE]" eine Hinweisbox.
type calloutTransformer struct{}

func (calloutTransformer) Transform(doc *ast.Document, reader text.Reader, _ parser.Context) {
	source := reader.Source()
	var quotes []*ast.Blockquote
	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if q, ok := n.(*ast.Blockquote); ok && entering {
			quotes = append(quotes, q)
		}
		return ast.WalkContinue, nil
	})
	for _, q := range quotes {
		p, ok := q.FirstChild().(*ast.Paragraph)
		if !ok || p.Lines().Len() == 0 {
			continue
		}
		first := p.Lines().At(0)
		m := calloutPattern.FindSubmatch(bytes.TrimSpace(first.Value(source)))
		if m == nil {
			continue
		}
		for c := p.FirstChild(); c != nil; c = p.FirstChild() {
			t, ok := c.(*ast.Text)
			if !ok || t.Segment.Start >= first.Stop {
				break
			}
			p.RemoveChild(p, c)
		}
		if p.FirstChild() == nil {
			q.RemoveChild(q, p)
		}
		box := &callout{kind: strings.ToLower(string(m[1]))}
		for c := q.FirstChild(); c != nil; c = q.FirstChild() {
			box.AppendChild(box, c)
		}
		q.Parent().ReplaceChild(q.Parent(), q, box)
	}
}

type nodeRenderer struct{}

func (nodeRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(kindWikiLink, func(w util.BufWriter, _ []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
		if link := n.(*wikiLink); entering {
			title := util.EscapeHTML([]byte(link.Title))
			switch {
			case link.href != "":
				w.WriteString(`<a class="wiki" href="` + link.href + `">`)
				w.Write(title)
				w.WriteString("</a>")
			default:
				w.WriteString(`<span class="wiki-missing">`)
				w.Write(title)
				w.WriteString("</span>")
			}
		}
		return ast.WalkSkipChildren, nil
	})
	reg.Register(kindSnippet, func(w util.BufWriter, _ []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			w.WriteString(`<div class="snippet">` + n.(*snippet).html + "</div>\n")
		}
		return ast.WalkSkipChildren, nil
	})
	reg.Register(kindCallout, func(w util.BufWriter, _ []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			w.WriteString(`<div class="callout ` + n.(*callout).kind + "\">\n")
		} else {
			w.WriteString("</div>\n")
		}
		return ast.WalkContinue, nil
	})
	// Rohes HTML erscheint als Text. Platzhalter wie <host> würden sonst spurlos verschwinden.
	reg.Register(ast.KindRawHTML, func(w util.BufWriter, source []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			writeRaw(w, n.(*ast.RawHTML).Segments.Value(source))
		}
		return ast.WalkSkipChildren, nil
	})
	reg.Register(ast.KindHTMLBlock, func(w util.BufWriter, source []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
		if b := n.(*ast.HTMLBlock); entering {
			raw := b.Lines().Value(source)
			if b.HasClosure() {
				raw = append(raw, b.ClosureLine.Value(source)...)
			}
			if isComment(raw) {
				return ast.WalkSkipChildren, nil
			}
			w.WriteString("<pre><code>")
			writeRaw(w, raw)
			w.WriteString("</code></pre>\n")
		}
		return ast.WalkSkipChildren, nil
	})
}

func isComment(raw []byte) bool { return bytes.HasPrefix(bytes.TrimSpace(raw), []byte("<!--")) }

func writeRaw(w util.BufWriter, raw []byte) {
	if !isComment(raw) {
		w.Write(util.EscapeHTML(raw))
	}
}

type syntax struct{}

func (syntax) Extend(m goldmark.Markdown) {
	m.Parser().AddOptions(
		parser.WithInlineParsers(util.Prioritized(wikiParser{}, 150)), // vor gewöhnlichen Links (200)
		parser.WithBlockParsers(util.Prioritized(snippetParser{}, 150)),
		parser.WithASTTransformers(util.Prioritized(calloutTransformer{}, 100)),
	)
	m.Renderer().AddOptions(renderer.WithNodeRenderers(util.Prioritized(nodeRenderer{}, 100)))
}
