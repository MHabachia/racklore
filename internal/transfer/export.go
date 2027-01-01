package transfer

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"io"
	"mime/multipart"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"racklore/internal/access"
	"racklore/internal/content"
	"racklore/internal/entrytype"
	"racklore/internal/file"
	"racklore/internal/node"
	"racklore/internal/problem"
)

const (
	filesDir   = "_files"
	embedLimit = 20 << 20 // größere Bilder machen eine einzelne HTML-Datei unbenutzbar
	pdfTimeout = 2 * time.Minute
)

var ErrPDF = errors.New("pdf-dienst nicht erreichbar")

type Format string

const (
	Markdown Format = "markdown"
	HTML     Format = "html"
)

// Bundle ist ein vorbereiteter Export. Write darf erst danach mit der Antwort beginnen.
type Bundle struct {
	Name  string
	Write func(ctx context.Context, w io.Writer) error
}

type exporter struct {
	s      *Service
	v      access.Viewer
	format Format
	types  map[string]entrytype.Type
	paths  map[string]string // Eintrags-ID → Pfad im Archiv
	files  map[string]string // Datei-ID → Pfad im Archiv
	queue  []string
}

// Archive packt den Knoten samt Inhalt oder, ohne id, alles Sichtbare in ein ZIP.
func (s *Service) Archive(ctx context.Context, v access.Viewer, id string, format Format) (Bundle, error) {
	x, err := s.exporter(ctx, v, format)
	if err != nil {
		return Bundle{}, err
	}
	nodes, err := s.nodes.Tree(ctx, v)
	if err != nil {
		return Bundle{}, err
	}
	children, name, found := map[string][]node.Node{}, "racklore", id == ""
	for _, n := range nodes {
		children[n.ParentID] = append(children[n.ParentID], n)
		if n.ID == id {
			name, found = n.Slug, true
			if n.Kind == node.KindEntry {
				children = map[string][]node.Node{id: {n}}
				break
			}
		}
	}
	if !found {
		return Bundle{}, problem.ErrNotFound
	}
	var order []string
	var place func(parent, dir string, depth int)
	place = func(parent, dir string, depth int) {
		used := map[string]bool{strings.ToLower(filesDir): true}
		for _, n := range children[parent] {
			base := unique(used, safeName(n.Title), map[bool]string{true: x.ext()}[n.Kind == node.KindEntry])
			if n.Kind == node.KindEntry {
				x.paths[n.ID] = path.Join(dir, base)
				order = append(order, n.ID)
			} else if depth < 100 {
				place(n.ID, path.Join(dir, base), depth+1)
			}
		}
	}
	place(id, "", 0)
	if name == "" {
		name = "export"
	}
	return Bundle{Name: name + ".zip", Write: func(ctx context.Context, w io.Writer) error { return x.archive(ctx, w, order) }}, nil
}

func (s *Service) exporter(ctx context.Context, v access.Viewer, format Format) (*exporter, error) {
	types, err := s.types.List(ctx)
	x := &exporter{s: s, v: v, format: format, types: map[string]entrytype.Type{}, paths: map[string]string{}, files: map[string]string{}}
	for _, t := range types {
		x.types[t.ID] = t
	}
	return x, err
}

func (x *exporter) ext() string {
	if x.format == HTML {
		return ".html"
	}
	return ".md"
}

// safeName macht aus einem Titel einen Dateinamen, den auch Windows annimmt.
func safeName(title string) string {
	name := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '-'
		}
		return r
	}, title)
	if r := []rune(name); len(r) > 80 {
		name = string(r[:80])
	}
	if name = strings.Trim(name, ". "); name == "" {
		return "_"
	}
	switch strings.ToUpper(strings.SplitN(name, ".", 2)[0]) {
	case "CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "COM4", "LPT1", "LPT2", "LPT3":
		name = "_" + name
	}
	return name
}

// unique vergleicht ohne Groß- und Kleinschreibung, weil viele Dateisysteme das auch tun.
func unique(used map[string]bool, base, ext string) string {
	name := base + ext
	for i := 2; used[strings.ToLower(name)]; i++ {
		name = base + " (" + strconv.Itoa(i) + ")" + ext
	}
	used[strings.ToLower(name)] = true
	return name
}

func (x *exporter) archive(ctx context.Context, w io.Writer, order []string) error {
	z := zip.NewWriter(w)
	for _, id := range order {
		e, err := x.s.nodes.Entry(ctx, x.v, id)
		if errors.Is(err, problem.ErrNotFound) {
			continue // währenddessen gelöscht oder entzogen
		}
		if err != nil {
			return err
		}
		data, err := x.render(ctx, e)
		if err != nil {
			return err
		}
		f, err := z.CreateHeader(&zip.FileHeader{Name: x.paths[id], Method: zip.Deflate, Modified: e.UpdatedAt})
		if err != nil {
			return err
		}
		if _, err := f.Write(data); err != nil {
			return err
		}
	}
	for _, id := range x.queue {
		if err := x.copyFile(ctx, z, id); err != nil {
			return err
		}
	}
	return z.Close()
}

func (x *exporter) copyFile(ctx context.Context, z *zip.Writer, id string) error {
	c, err := x.s.files.Open(ctx, x.v, id, 0)
	if errors.Is(err, problem.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	defer c.Close()
	f, err := z.CreateHeader(&zip.FileHeader{Name: x.files[id], Method: zip.Deflate, Modified: c.Version.CreatedAt})
	if err != nil {
		return err
	}
	_, err = io.Copy(f, c)
	return err
}

// file merkt die Datei für das Archiv vor und nennt ihren Pfad dort. Leer heißt: nicht sichtbar.
func (x *exporter) file(ctx context.Context, id string) (string, error) {
	if p, ok := x.files[id]; ok {
		return p, nil
	}
	d, err := x.s.files.Get(ctx, x.v, id)
	if errors.Is(err, problem.ErrNotFound) {
		x.files[id] = ""
		return "", nil
	}
	if err != nil {
		return "", err
	}
	x.files[id] = path.Join(filesDir, id[len(id)-12:]+"-"+safeName(d.File.Name))
	x.queue = append(x.queue, id)
	return x.files[id], nil
}

// attached nennt die Dateien, die zum Eintrag gehören. Bloß verwendete stehen schon im Text.
func (x *exporter) attached(ctx context.Context, id string) ([]file.File, error) {
	var out []file.File
	for offset := 0; ; {
		list, more, err := x.s.files.List(ctx, x.v, file.Query{All: true, Entry: id, Limit: 200, Offset: offset})
		if err != nil {
			return nil, err
		}
		for _, f := range list {
			if f.EntryID == id {
				out = append(out, f)
			}
		}
		if offset += len(list); !more {
			return out, nil
		}
	}
}

func (x *exporter) render(ctx context.Context, e node.Entry) ([]byte, error) {
	up := strings.Repeat("../", strings.Count(x.paths[e.ID], "/"))
	files, err := x.attached(ctx, e.ID)
	if err != nil {
		return nil, err
	}
	var failed error
	titles := map[string]string{}
	for _, n := range e.Links {
		titles[n.ID] = n.Title
	}
	body := content.RewriteDestinations(content.ExpandSnippets(e.Body, e.Snippets), func(d content.Dest) (content.NewDest, bool) {
		if id := d.EntryID(); id != "" {
			title := titles[id]
			if title == "" {
				title = d.Text
			}
			if x.paths[id] == "" {
				return content.NewDest{URL: "#", Title: title}, !d.Wiki
			}
			return content.NewDest{URL: escapePath(up + x.paths[id])}, true
		}
		if id := d.FileID(); id != "" {
			p, err := x.file(ctx, id)
			if err != nil {
				failed = err
			}
			return content.NewDest{URL: escapePath(up + p)}, p != ""
		}
		return content.NewDest{}, false
	})
	if failed != nil {
		return nil, failed
	}
	var paths []string
	for _, f := range files {
		p, err := x.file(ctx, f.ID)
		if err != nil {
			return nil, err
		}
		if p != "" {
			paths = append(paths, up+p)
		}
	}
	if x.format == HTML {
		text, err := content.HTML(body, content.Context{})
		if err != nil {
			return nil, err
		}
		return x.page(e, text, paths), nil
	}
	var b bytes.Buffer
	m := meta{Title: e.Title, Type: e.TypeID, Status: e.Status, Icon: e.Icon, Tags: e.Tags, Fields: e.Fields, Interfaces: e.Interfaces, Ports: e.Ports, Files: paths}
	if err := m.write(&b); err != nil {
		return nil, err
	}
	b.WriteString(body)
	if !strings.HasSuffix(body, "\n") {
		b.WriteByte('\n')
	}
	return b.Bytes(), nil
}

func escapePath(p string) string {
	parts := strings.Split(p, "/")
	for i, s := range parts {
		parts[i] = strings.NewReplacer("%", "%25", " ", "%20", "(", "%28", ")", "%29", "#", "%23", "?", "%3F", "[", "%5B", "]", "%5D").Replace(s)
	}
	return strings.Join(parts, "/")
}

const pageStyle = `body{font:16px/1.6 system-ui,sans-serif;color:#1b2430;max-width:48rem;margin:2rem auto;padding:0 1rem}
h1,h2,h3{line-height:1.25}table{border-collapse:collapse}th,td{border:1px solid #b8c2cc;padding:.3rem .6rem;text-align:left;vertical-align:top}
pre{background:#f1f4f7;padding:.8rem;overflow:auto;white-space:pre-wrap}code{font-family:ui-monospace,monospace;font-size:.9em}
img{max-width:100%}.callout{border-left:4px solid #4a7fa8;padding:.2rem 1rem;margin:1rem 0;background:#f1f4f7}
@media print{body{margin:0;max-width:none}pre,table,img{break-inside:avoid}}`

// page baut eine eigenständige Seite. body ist bereits bereinigt, alles andere wird hier maskiert.
func (x *exporter) page(e node.Entry, body string, files []string) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width">`+
		`<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src 'self' data: file:; style-src 'unsafe-inline'">`+
		"<title>%s</title><style>%s</style></head><body>\n<h1>%[1]s</h1>\n", html.EscapeString(e.Title), pageStyle)
	rows := [][2]string{}
	if e.Status != "" {
		rows = append(rows, [2]string{"Status", e.Status})
	}
	for _, f := range x.types[e.TypeID].Fields {
		if value := e.Fields[f.Key]; value != "" && f.Kind != entrytype.KindRef { // IDs sagen außerhalb nichts
			rows = append(rows, [2]string{f.Label, value})
		}
	}
	for _, i := range e.Interfaces {
		rows = append(rows, [2]string{"Interface " + i.Name, strings.TrimSpace(i.MAC + " " + strings.Join(i.Addresses, " "))})
	}
	for _, p := range e.Ports {
		rows = append(rows, [2]string{"Port", p.String()})
	}
	if len(e.Tags) > 0 {
		rows = append(rows, [2]string{"Tags", strings.Join(e.Tags, ", ")})
	}
	if len(rows) > 0 {
		b.WriteString("<table>\n")
		for _, r := range rows {
			fmt.Fprintf(&b, "<tr><th>%s</th><td>%s</td></tr>\n", html.EscapeString(r[0]), html.EscapeString(r[1]))
		}
		b.WriteString("</table>\n")
	}
	b.WriteString(body)
	if len(files) > 0 {
		b.WriteString("<ul>\n")
		for _, f := range files {
			fmt.Fprintf(&b, "<li><a href=\"%s\">%s</a></li>\n", html.EscapeString(escapePath(f)), html.EscapeString(path.Base(f)))
		}
		b.WriteString("</ul>\n")
	}
	b.WriteString("</body></html>\n")
	return b.Bytes()
}

// Single liefert einen Eintrag als einzelne Datei. Bei HTML stecken die Bilder darin.
func (s *Service) Single(ctx context.Context, v access.Viewer, id string, format Format) (Bundle, error) {
	e, err := s.nodes.Entry(ctx, v, id)
	if err != nil {
		return Bundle{}, err
	}
	x, err := s.exporter(ctx, v, format)
	if err != nil {
		return Bundle{}, err
	}
	var data []byte
	if format == Markdown {
		x.paths[id] = "x"
		if data, err = x.render(ctx, e); err == nil && len(x.queue) > 0 {
			return s.Archive(ctx, v, id, format) // ohne die Dateien wäre der Text unvollständig
		}
	} else {
		data, err = x.standalone(ctx, e)
	}
	if err != nil {
		return Bundle{}, err
	}
	name := e.Slug
	if name == "" {
		name = "export"
	}
	return Bundle{Name: name + x.ext(), Write: func(_ context.Context, w io.Writer) error {
		_, err := w.Write(data)
		return err
	}}, nil
}

func (x *exporter) standalone(ctx context.Context, e node.Entry) ([]byte, error) {
	const base = "racklore-file:"
	text, err := content.HTML(e.Body, content.Context{Snippets: e.Snippets, FileBase: "/" + base})
	if err != nil {
		return nil, err
	}
	refs := content.References(content.ExpandSnippets(e.Body, e.Snippets)).Files
	slices.Sort(refs)
	for _, id := range slices.Compact(refs) {
		data, err := x.embed(ctx, id)
		if err != nil {
			return nil, err
		}
		text = strings.ReplaceAll(text, `src="/`+base+id+`"`, `src="`+data+`"`)
		text = strings.ReplaceAll(text, `href="/`+base+id+`"`, `href="#"`)
	}
	return x.page(e, text, nil), nil
}

func (x *exporter) embed(ctx context.Context, id string) (string, error) {
	c, err := x.s.files.Open(ctx, x.v, id, 0)
	if errors.Is(err, problem.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer c.Close()
	// Delivery lässt nur Formate zu, die der Browser ohne Skripte darstellt.
	mime, inline := file.Delivery(c.Version.MIME)
	if !inline || !strings.HasPrefix(mime, "image/") || c.Version.Size > embedLimit {
		return "", nil
	}
	data, err := io.ReadAll(io.LimitReader(c, embedLimit))
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data), err
}

// PDF lässt einen Gotenberg-Dienst die HTML-Fassung drucken. Die Adresse stammt aus der Konfiguration.
func (s *Service) PDF(ctx context.Context, v access.Viewer, id, gotenberg string) (Bundle, error) {
	page, err := s.Single(ctx, v, id, HTML)
	if err != nil {
		return Bundle{}, err
	}
	var form bytes.Buffer
	m := multipart.NewWriter(&form)
	part, err := m.CreateFormFile("files", "index.html")
	if err != nil {
		return Bundle{}, err
	}
	if err := errors.Join(page.Write(ctx, part), m.Close()); err != nil {
		return Bundle{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, pdfTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(gotenberg, "/")+"/forms/chromium/convert/html", &form)
	if err != nil {
		return Bundle{}, err
	}
	req.Header.Set("Content-Type", m.FormDataContentType())
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		s.log.Error("pdf erzeugen", "fehler", err)
		return Bundle{}, ErrPDF
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 200<<20))
	if err != nil || res.StatusCode != http.StatusOK || !bytes.HasPrefix(data, []byte("%PDF-")) {
		s.log.Error("pdf erzeugen", "status", res.StatusCode, "fehler", err)
		return Bundle{}, ErrPDF
	}
	return Bundle{Name: strings.TrimSuffix(page.Name, ".html") + ".pdf", Write: func(_ context.Context, w io.Writer) error {
		_, err := w.Write(data)
		return err
	}}, nil
}
