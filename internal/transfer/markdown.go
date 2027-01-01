package transfer

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"slices"
	"strings"

	"racklore/internal/access"
	"racklore/internal/content"
	"racklore/internal/entrytype"
	"racklore/internal/node"
	"racklore/internal/problem"
)

const (
	maxZipEntries = 100_000
	maxUnpacked   = 8 << 30 // gezählt wird, was tatsächlich herauskommt
)

var errSkip = errors.New("nicht lesbar")

// Markdown liest ein ZIP mit Markdown-Dateien. Mit dryRun entsteht nur die Übersicht.
func (s *Service) Markdown(ctx context.Context, v access.Viewer, parentID, title string, body io.Reader, dryRun bool) (sum Summary, j Job, err error) {
	// Vor dem Lesen, sonst könnte jeder Angemeldete den Server mit großen Archiven beschäftigen. Das Ziel prüft start.
	if !v.CanSomewhere(access.Edit) {
		return sum, j, problem.ErrForbidden
	}
	f, err := os.CreateTemp(s.tmp, "*.zip")
	if err != nil {
		return sum, j, err
	}
	cleanup := func() {
		if err := errors.Join(f.Close(), os.Remove(f.Name())); err != nil {
			s.log.Warn("importdatei entfernen", "fehler", err)
		}
	}
	size, err := io.Copy(f, io.LimitReader(body, s.files.MaxSize()+1))
	if err == nil && size > s.files.MaxSize() {
		err = problem.ErrTooLarge
	}
	if err != nil {
		cleanup()
		return sum, j, err
	}
	b, sum, err := s.read(ctx, f, size, dryRun)
	if err != nil || dryRun {
		cleanup()
		return sum, j, err
	}
	j, err = s.start(ctx, v, parentID, title, func(context.Context) (*batch, error) { return b, nil }, cleanup)
	if err != nil {
		cleanup()
	}
	return sum, j, err
}

// read wertet das Archiv aus. Die Übersicht entsteht nur bei Bedarf.
func (s *Service) read(ctx context.Context, f io.ReaderAt, size int64, summarize bool) (b *batch, sum Summary, err error) {
	if !s.reading.TryLock() {
		return nil, sum, ErrBusy
	}
	defer s.reading.Unlock()
	if b, err = readMarkdown(ctx, f, size); err != nil || !summarize {
		return b, sum, err
	}
	sum = b.summary()
	sum.Files, err = b.countFiles(ctx)
	return b, sum, err
}

// countFiles zählt, was der Import übernehmen würde.
func (b *batch) countFiles(ctx context.Context) (int, error) {
	seen := map[*asset]bool{}
	for _, d := range b.docs {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		for _, a := range d.files {
			seen[a] = true
		}
		content.RewriteDestinations(d.content.Body, func(ref content.Dest) (content.NewDest, bool) {
			if _, a := b.resolve(d, ref); a != nil {
				seen[a] = true
			}
			return content.NewDest{}, false
		})
	}
	return len(seen), nil
}

type budget struct{ left int64 }

type countedReader struct {
	io.ReadCloser
	b *budget
}

func (c countedReader) Read(p []byte) (int, error) {
	n, err := c.ReadCloser.Read(p)
	if c.b.left -= int64(n); c.b.left < 0 {
		return n, SourceError{"too_large"}
	}
	return n, err
}

func readMarkdown(ctx context.Context, r io.ReaderAt, size int64) (*batch, error) {
	archive, err := zip.NewReader(r, size)
	if err != nil {
		return nil, SourceError{"not_a_zip"}
	}
	if len(archive.File) > maxZipEntries {
		return nil, SourceError{"too_many"}
	}
	limit := &budget{maxUnpacked}
	open := func(f *zip.File) (io.ReadCloser, error) {
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		return countedReader{rc, limit}, nil
	}

	files := map[string]*zip.File{}
	names := []string{}
	for _, f := range archive.File {
		// Die Namen werden nie zu Pfaden auf der Platte, nur zu Ordnertiteln.
		name := strings.TrimPrefix(path.Clean("/"+strings.ReplaceAll(strings.ToValidUTF8(f.Name, "_"), `\`, "/")), "/")
		if f.FileInfo().IsDir() || name == "" || hidden(name) || files[name] != nil {
			continue
		}
		files[name] = f
		names = append(names, name)
	}
	slices.Sort(names)
	prefix := commonFolder(names)

	b := &batch{close: func() {}}
	folders, docs, assets := map[string]*folder{}, map[string]*doc{}, map[string]*asset{}
	var ensure func(dir string) *folder
	ensure = func(dir string) *folder {
		if dir == "." || dir == "" {
			return nil
		}
		if f := folders[dir]; f != nil {
			return f
		}
		f := &folder{title: path.Base(dir), parent: ensure(path.Dir(dir))}
		folders[dir] = f
		b.folders = append(b.folders, f)
		return f
	}
	total := 0
	for _, full := range names {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name, f := strings.TrimPrefix(full, prefix), files[full]
		if !isMarkdown(name) {
			assets[name] = &asset{name: path.Base(name), open: func(context.Context) (io.ReadCloser, error) { return open(f) }}
			continue
		}
		if len(b.docs) >= maxDocs {
			return nil, SourceError{"too_many"}
		}
		rc, err := open(f)
		if err != nil {
			b.add("page_failed", name)
			continue
		}
		raw, err := io.ReadAll(io.LimitReader(rc, maxDocBytes+1))
		rc.Close()
		if errors.Is(err, ErrBadSource) {
			return nil, err
		}
		if err != nil {
			b.add("page_failed", name)
			continue
		}
		if len(raw) > maxDocBytes {
			b.add("too_long", name)
			continue
		}
		if total += len(raw); total > maxText {
			return nil, SourceError{"too_large"}
		}
		d := &doc{folder: ensure(path.Dir(name)), where: name}
		m, text := parseMeta(strings.ReplaceAll(strings.ToValidUTF8(strings.TrimPrefix(string(raw), "\ufeff"), "\ufffd"), "\r\n", "\n"))
		title, text := titleOf(m.Title, text, name)
		d.typeID = m.Type
		if d.typeID == "" {
			d.typeID = "note"
		}
		d.content = node.Content{Title: title, Body: text, Status: m.Status, Icon: &m.Icon, Tags: m.Tags, Fields: m.Fields, Interfaces: m.Interfaces, Ports: m.Ports}
		for _, ref := range m.Files {
			d.files = append(d.files, &asset{name: ref}) // unten ersetzt, sobald alle Dateien bekannt sind
		}
		docs[name] = d
		b.docs = append(b.docs, d)
	}
	if len(b.docs) == 0 {
		return nil, SourceError{"no_markdown"}
	}

	byName := map[string]string{} // Obsidian nennt oft nur den Dateinamen
	for _, full := range names {
		name := strings.TrimPrefix(full, prefix)
		for _, key := range []string{path.Base(name), strings.TrimSuffix(path.Base(name), path.Ext(name))} {
			if key = strings.ToLower(key); byName[key] == "" {
				byName[key] = name
			}
		}
	}
	find := func(d *doc, dest string) string {
		if u, err := url.PathUnescape(dest); err == nil {
			dest = u
		}
		for _, p := range []string{path.Join(path.Dir(d.where), dest), path.Clean(strings.TrimPrefix(dest, "/"))} {
			for _, candidate := range []string{p, p + ".md", path.Join(p, "index.md"), path.Join(p, "README.md")} {
				if docs[candidate] != nil || assets[candidate] != nil {
					return candidate
				}
			}
		}
		return ""
	}
	b.resolve = func(d *doc, ref content.Dest) (*doc, *asset) {
		dest, _, _ := strings.Cut(ref.URL, "#")
		if dest == "" || external(dest) {
			return nil, nil
		}
		name := find(d, strings.TrimSpace(dest))
		if name == "" && ref.Wiki {
			name = byName[strings.ToLower(path.Base(strings.TrimSpace(dest)))]
		}
		return docs[name], assets[name]
	}

	used := map[*asset]bool{}
	for _, d := range b.docs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for i, a := range d.files {
			if name := find(d, a.name); assets[name] != nil {
				d.files[i] = assets[name]
			} else {
				b.add("file_missing", a.name)
				d.files[i] = nil
			}
		}
		d.files = slices.DeleteFunc(d.files, func(a *asset) bool { return a == nil })
		for _, a := range d.files {
			used[a] = true
		}
		content.RewriteDestinations(d.content.Body, func(ref content.Dest) (content.NewDest, bool) {
			target, a := b.resolve(d, ref)
			used[a] = true
			if ref.Image && target == nil && a == nil && !external(ref.URL) {
				b.add("file_missing", ref.URL)
			}
			return content.NewDest{}, false
		})
	}
	for _, full := range names {
		if name := strings.TrimPrefix(full, prefix); assets[name] != nil && !used[assets[name]] {
			b.add("file_unused", name)
		}
	}
	return b, nil
}

// external erkennt Ziele, die nicht im Archiv liegen können.
func external(dest string) bool {
	return strings.Contains(dest, "://") || strings.HasPrefix(dest, "//") || strings.HasPrefix(dest, "mailto:") || strings.HasPrefix(dest, "data:")
}

func isMarkdown(name string) bool {
	ext := strings.ToLower(path.Ext(name))
	return ext == ".md" || ext == ".markdown"
}

func hidden(name string) bool {
	return slices.ContainsFunc(strings.Split(name, "/"), func(p string) bool { return strings.HasPrefix(p, ".") || p == "__MACOSX" })
}

// commonFolder findet den Ordner, in dem alles liegt. Er bekäme sonst eine überflüssige Ebene.
func commonFolder(names []string) string {
	if len(names) == 0 {
		return ""
	}
	first, _, ok := strings.Cut(names[0], "/")
	if !ok || slices.ContainsFunc(names, func(n string) bool { return !strings.HasPrefix(n, first+"/") }) {
		return ""
	}
	return first + "/"
}

func titleOf(title, body, name string) (string, string) {
	body = strings.TrimLeft(body, "\n")
	if title == "" {
		if rest, ok := strings.CutPrefix(body, "# "); ok {
			line, after, _ := strings.Cut(rest, "\n")
			if line = strings.TrimSpace(strings.TrimRight(content.Text(line), "# \n")); line != "" {
				return line, strings.TrimLeft(after, "\n")
			}
		}
		title = strings.TrimSuffix(path.Base(name), path.Ext(name))
		if l := strings.ToLower(title); (l == "index" || l == "readme") && path.Dir(name) != "." {
			title = path.Base(path.Dir(name))
		}
	}
	return title, body
}

// parseMeta liest den Kopf zwischen zwei Zeilen aus "---". Verstanden werden die eigenen Angaben sowie Titel und
// Tags in der üblichen Schreibweise. Steht mehr darin, bleibt der Kopf als Codeblock erhalten.
func parseMeta(text string) (m meta, body string) {
	rest, ok := strings.CutPrefix(text, "---\n")
	if !ok {
		return m, text
	}
	head, body, ok := strings.Cut("\n"+rest, "\n---\n")
	if !ok {
		if head, ok = strings.CutSuffix("\n"+rest, "\n---"); !ok {
			return m, text
		}
	}
	complete, list := true, ""
	for line := range strings.Lines(head) {
		line = strings.TrimRight(line, " \n")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if item, ok := strings.CutPrefix(strings.TrimSpace(line), "- "); ok && list == "tags" {
			m.Tags = append(m.Tags, unquote(item))
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		value = strings.TrimSpace(value)
		list = strings.ToLower(key)
		if !ok || strings.HasPrefix(line, " ") {
			complete = false
			continue
		}
		var err error
		switch list {
		case "title":
			m.Title = unquote(value)
		case "type":
			if m.Type = unquote(value); !isTypeID(m.Type) {
				m.Type, complete = "", false
			}
		case "status":
			if m.Status = unquote(value); !node.Statuses[m.Status] {
				m.Status, complete = "", false
			}
		case "icon":
			if m.Icon = unquote(value); !entrytype.ValidIcon(m.Icon) {
				m.Icon, complete = "", false
			}
		case "tags":
			m.Tags = append(m.Tags, tagList(value)...)
		case "fields":
			err = json.Unmarshal([]byte(value), &m.Fields)
		case "interfaces":
			err = json.Unmarshal([]byte(value), &m.Interfaces)
		case "ports":
			err = json.Unmarshal([]byte(value), &m.Ports)
		case "files":
			err = json.Unmarshal([]byte(value), &m.Files)
		default:
			complete = false
		}
		complete = complete && err == nil
	}
	if !complete {
		body = "```yaml\n" + strings.Trim(head, "\n") + "\n```\n\n" + body
	}
	return m, body
}

func isTypeID(id string) bool {
	return id != "" && len(id) <= 64 && !strings.ContainsFunc(id, func(r rune) bool {
		return !(r == '-' || r == '_' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	})
}

func unquote(s string) string {
	s = strings.TrimSpace(s)
	var out string
	if strings.HasPrefix(s, `"`) && json.Unmarshal([]byte(s), &out) == nil {
		return out
	}
	if len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'' {
		return strings.ReplaceAll(s[1:len(s)-1], "''", "'")
	}
	return s
}

func tagList(value string) (out []string) {
	var tags []string
	if json.Unmarshal([]byte(value), &tags) == nil {
		return tags
	}
	for t := range strings.SplitSeq(strings.Trim(value, "[]"), ",") {
		if t = unquote(t); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func (m meta) write(w *bytes.Buffer) error {
	w.WriteString("---\n")
	for _, l := range []struct {
		key   string
		value any
		skip  bool
	}{{"title", m.Title, false}, {"type", m.Type, false}, {"status", m.Status, m.Status == ""}, {"icon", m.Icon, m.Icon == ""}, {"tags", m.Tags, len(m.Tags) == 0},
		{"fields", m.Fields, len(m.Fields) == 0}, {"interfaces", m.Interfaces, len(m.Interfaces) == 0},
		{"ports", m.Ports, len(m.Ports) == 0}, {"files", m.Files, len(m.Files) == 0}} {
		if l.skip {
			continue
		}
		data, err := json.Marshal(l.value)
		if err != nil {
			return fmt.Errorf("kopf schreiben: %w", err)
		}
		fmt.Fprintf(w, "%s: %s\n", l.key, data)
	}
	w.WriteString("---\n\n")
	return nil
}
