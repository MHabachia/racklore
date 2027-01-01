package transfer

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"racklore/internal/access"
	"racklore/internal/content"
	"racklore/internal/node"
	"racklore/internal/outbound"
	"racklore/internal/problem"
)

const (
	pageSize    = 100
	maxJSON     = 32 << 20
	maxAttached = 64 << 20 // BookStack liefert Anhänge als Base64 in einem Stück
	maxTries    = 6
)

// BookStack beschreibt den Zugang. Das Token bleibt im Arbeitsspeicher und endet mit dem Import.
type BookStack struct{ URL, TokenID, TokenSecret string }

type bookstack struct {
	client *http.Client
	base   *url.URL
	auth   string
	pace   time.Duration
	next   time.Time
	max    int64
}

func (s *Service) connect(v access.Viewer, in BookStack) (*bookstack, error) {
	if !v.IsAdmin() {
		return nil, problem.ErrForbidden
	}
	base, err := url.Parse(strings.TrimRight(strings.TrimSpace(in.URL), "/"))
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Host == "" || base.User != nil || base.RawQuery != "" {
		return nil, problem.Invalid("url", "invalid_url")
	}
	if in.TokenID == "" || in.TokenSecret == "" || strings.ContainsAny(in.TokenID+in.TokenSecret, "\r\n") {
		return nil, problem.Invalid("tokenSecret", "required")
	}
	return &bookstack{client: s.client, base: base, auth: "Token " + in.TokenID + ":" + in.TokenSecret, pace: s.pace, max: s.files.MaxSize()}, nil
}

// get fragt gedrosselt ab. Alle Anfragen lesen nur, deshalb darf jede wiederholt werden.
func (b *bookstack) get(ctx context.Context, target string, authorized bool) (*http.Response, error) {
	for try := 1; ; try++ {
		if err := sleep(ctx, time.Until(b.next)); err != nil {
			return nil, err
		}
		b.next = time.Now().Add(b.pace)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return nil, SourceError{"unreachable"}
		}
		if authorized {
			req.Header.Set("Authorization", b.auth)
		}
		res, err := b.client.Do(req)
		wait := time.Duration(try) * 2 * time.Second
		switch {
		case ctx.Err() != nil:
			return nil, ctx.Err()
		case errors.Is(err, outbound.ErrBlocked):
			return nil, SourceError{"blocked"}
		case err != nil:
			if try >= 3 {
				return nil, SourceError{"unreachable"}
			}
		case res.StatusCode == http.StatusOK:
			return res, nil
		default:
			res.Body.Close()
			switch {
			case res.StatusCode == http.StatusTooManyRequests && try < maxTries:
				wait = time.Minute
				if n, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil && n >= 0 && n <= 300 {
					wait = time.Duration(n) * time.Second
				}
			case res.StatusCode >= 500 && try < 3:
			case res.StatusCode == http.StatusUnauthorized, res.StatusCode == http.StatusForbidden:
				return nil, SourceError{"credentials"}
			case res.StatusCode >= 300 && res.StatusCode < 400:
				return nil, SourceError{"redirect"}
			case res.StatusCode == http.StatusNotFound:
				return nil, errSkip
			default:
				return nil, SourceError{"unexpected_answer"}
			}
		}
		if err := sleep(ctx, wait); err != nil {
			return nil, err
		}
	}
}

func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func (b *bookstack) read(ctx context.Context, p string, limit int64) ([]byte, error) {
	res, err := b.get(ctx, b.base.String()+"/api/"+p, true)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, SourceError{"unreachable"}
	}
	if int64(len(data)) > limit {
		return nil, errSkip
	}
	return data, nil
}

func fetch[T any](ctx context.Context, b *bookstack, p string, limit int64) (out T, err error) {
	data, err := b.read(ctx, p, limit)
	if err != nil {
		return out, err
	}
	if json.Unmarshal(data, &out) != nil {
		return out, SourceError{"unexpected_answer"}
	}
	return out, nil
}

type listing[T any] struct {
	Data  []T
	Total int
}

func fetchAll[T any](ctx context.Context, b *bookstack, p string) (out []T, err error) {
	for {
		page, err := fetch[listing[T]](ctx, b, fmt.Sprintf("%s?count=%d&offset=%d&sort=+id", p, pageSize, len(out)), maxJSON)
		if err != nil {
			return nil, missing(err)
		}
		out = append(out, page.Data...)
		if len(page.Data) == 0 || len(out) >= page.Total {
			return out, nil
		}
		if len(out) > maxDocs {
			return nil, SourceError{"too_many"}
		}
	}
}

// missing: Fehlt eine Übersicht, ist die Adresse kein BookStack.
func missing(err error) error {
	if errors.Is(err, errSkip) {
		return SourceError{"unexpected_answer"}
	}
	return err
}

type bsTag struct{ Name, Value string }

type bsItem struct {
	ID          int
	Name        string
	Description string
	URL         string
	Type        string
	Draft       bool
	Tags        []bsTag
	Pages       []bsItem
	Contents    []bsItem
	Books       []bsItem
}

type bsPage struct {
	Name     string
	Markdown string
	HTML     string
	Tags     []bsTag
}

type bsAttachment struct {
	ID         int
	Name       string
	Extension  string
	UploadedTo int `json:"uploaded_to"`
	External   bool
	Content    string
}

// BookStackPreview zählt nur. Mehr würde bei großen Beständen Minuten dauern.
func (s *Service) BookStackPreview(ctx context.Context, v access.Viewer, in BookStack) (sum Summary, err error) {
	b, err := s.connect(v, in)
	if err != nil {
		return sum, err
	}
	b.pace = 0 // wenige Anfragen, jemand wartet
	sum.Sample, sum.Warnings = []string{}, []Warning{}
	for _, l := range []struct {
		path   string
		target *int
	}{{"shelves", &sum.Folders}, {"books", &sum.Folders}, {"chapters", &sum.Folders}, {"pages", &sum.Entries}, {"attachments", &sum.Files}} {
		page, err := fetch[listing[bsItem]](ctx, b, l.path+"?count=100&sort=+name", maxJSON)
		if err != nil {
			return sum, missing(err)
		}
		*l.target += page.Total
		if l.path == "books" {
			for _, book := range page.Data {
				sum.Sample = append(sum.Sample, book.Name)
			}
		}
	}
	return sum, nil
}

func (s *Service) BookStackImport(ctx context.Context, v access.Viewer, in BookStack, parentID, title string) (Job, error) {
	b, err := s.connect(v, in)
	if err != nil {
		return Job{}, err
	}
	return s.start(ctx, v, parentID, title, b.plan, func() {})
}

func tags(list []bsTag) (out []string) {
	for _, t := range list {
		if t.Value != "" {
			t.Name += ":" + t.Value
		}
		out = append(out, t.Name)
	}
	return out
}

func (b *bookstack) plan(ctx context.Context) (*batch, error) {
	out := &batch{close: func() {}}
	attachments, err := fetchAll[bsAttachment](ctx, b, "attachments")
	if err != nil {
		return nil, err
	}
	byPage, byID := map[int][]*asset{}, map[int]*asset{}
	links := map[int][]int{} // Seite → Anhänge, die nur ein Verweis sind
	for _, a := range attachments {
		if a.External {
			links[a.UploadedTo] = append(links[a.UploadedTo], a.ID)
			continue
		}
		name := a.Name
		if a.Extension != "" && !strings.EqualFold(strings.TrimPrefix(path.Ext(name), "."), a.Extension) {
			name += "." + a.Extension
		}
		file := &asset{name: name, open: func(ctx context.Context) (io.ReadCloser, error) {
			full, err := fetch[bsAttachment](ctx, b, "attachments/"+strconv.Itoa(a.ID), min(maxAttached, b.max)*4/3+1<<20)
			if err != nil {
				return nil, err
			}
			return io.NopCloser(base64.NewDecoder(base64.StdEncoding, strings.NewReader(full.Content))), nil
		}}
		byPage[a.UploadedTo], byID[a.ID] = append(byPage[a.UploadedTo], file), file
	}

	books, err := fetchAll[bsItem](ctx, b, "books")
	if err != nil {
		return nil, err
	}
	shelves, err := fetchAll[bsItem](ctx, b, "shelves")
	if err != nil {
		return nil, err
	}
	pages := map[string]*doc{}
	addFolder := func(title string, parent *folder) *folder {
		f := &folder{title: title, parent: parent}
		out.folders = append(out.folders, f)
		return f
	}
	// Ordner haben hier keinen eigenen Text. Beschreibung und Tags wandern in eine Notiz.
	describe := func(item bsItem, f *folder) {
		if strings.TrimSpace(item.Description) != "" || len(item.Tags) > 0 {
			out.docs = append(out.docs, &doc{folder: f, where: item.Name, typeID: "note",
				content: node.Content{Title: item.Name, Body: escapeText(item.Description), Tags: tags(item.Tags)}})
		}
	}
	addPage := func(p bsItem, f *folder) {
		if p.Draft {
			out.add("draft_skipped", p.Name)
			return
		}
		d := &doc{folder: f, where: p.Name, typeID: "note", content: node.Content{Title: p.Name}, files: byPage[p.ID]}
		d.load = func(ctx context.Context) error { return b.loadPage(ctx, d, p.ID, links[p.ID]) }
		out.docs = append(out.docs, d)
		pages["/link/"+strconv.Itoa(p.ID)] = d
		if u, err := url.Parse(p.URL); err == nil && p.URL != "" {
			pages[strings.TrimPrefix(u.Path, b.base.Path)] = d
		}
	}
	placed := map[int]bool{}
	addBook := func(id int, parent *folder) error {
		if placed[id] {
			return nil // ein Buch kann in mehreren Regalen stehen, hier hat es genau einen Ort
		}
		placed[id] = true
		book, err := fetch[bsItem](ctx, b, "books/"+strconv.Itoa(id), maxJSON)
		if errors.Is(err, errSkip) {
			return nil // währenddessen gelöscht
		}
		if err != nil {
			return err
		}
		f := addFolder(book.Name, parent)
		describe(book, f)
		for _, item := range book.Contents {
			if item.Type != "chapter" {
				addPage(item, f)
				continue
			}
			chapter := addFolder(item.Name, f)
			for _, p := range item.Pages {
				addPage(p, chapter)
			}
		}
		if len(out.docs) > maxDocs {
			return SourceError{"too_many"}
		}
		return nil
	}
	for _, item := range shelves {
		shelf, err := fetch[bsItem](ctx, b, "shelves/"+strconv.Itoa(item.ID), maxJSON)
		if errors.Is(err, errSkip) {
			continue
		}
		if err != nil {
			return nil, err
		}
		f := addFolder(shelf.Name, nil)
		describe(shelf, f)
		for _, book := range shelf.Books {
			if err := addBook(book.ID, f); err != nil {
				return nil, err
			}
		}
	}
	for _, book := range books {
		if err := addBook(book.ID, nil); err != nil {
			return nil, err
		}
	}

	images := map[string]*asset{}
	out.resolve = func(_ *doc, ref content.Dest) (*doc, *asset) {
		p, ok := b.local(ref.URL)
		if ref.Wiki || !ok {
			return nil, nil
		}
		if d := pages[p]; d != nil {
			return d, nil
		}
		if rest, ok := strings.CutPrefix(p, "/attachments/"); ok {
			id, err := strconv.Atoi(rest)
			if err != nil {
				return nil, nil
			}
			return nil, byID[id]
		}
		if !strings.HasPrefix(p, "/uploads/images/") {
			return nil, nil
		}
		p = scaled.ReplaceAllString(p, "/") // das Original statt der verkleinerten Fassung
		if images[p] == nil {
			images[p] = &asset{name: path.Base(p), open: func(ctx context.Context) (io.ReadCloser, error) { return b.image(ctx, p) }}
		}
		return nil, images[p]
	}
	return out, nil
}

var scaled = regexp.MustCompile(`/(?:scaled|thumbs)-[0-9-]+/`)

// local liefert den Pfad innerhalb von BookStack, wenn die Adresse dorthin zeigt.
func (b *bookstack) local(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || (u.Host != "" && !strings.EqualFold(u.Host, b.base.Host)) || !strings.HasPrefix(u.Path, "/") {
		return "", false
	}
	p, ok := strings.CutPrefix(path.Clean(u.Path), b.base.Path)
	return p, ok && strings.HasPrefix(p, "/")
}

func (b *bookstack) image(ctx context.Context, p string) (io.ReadCloser, error) {
	source := b.base.Scheme + "://" + b.base.Host + (&url.URL{Path: b.base.Path + p}).EscapedPath()
	res, err := b.get(ctx, b.base.String()+"/api/image-gallery/url/data?url="+url.QueryEscape(source), true)
	if errors.Is(err, errSkip) || errors.Is(err, ErrBadSource) {
		// Ältere Versionen kennen diesen Weg nicht. Dort sind Bilder ab Werk öffentlich.
		res, err = b.get(ctx, source, false)
	}
	if err != nil {
		return nil, err
	}
	return res.Body, nil
}

func (b *bookstack) loadPage(ctx context.Context, d *doc, id int, links []int) error {
	p, err := fetch[bsPage](ctx, b, "pages/"+strconv.Itoa(id), maxJSON)
	if err != nil {
		return err
	}
	body := p.Markdown
	if strings.TrimSpace(body) == "" && p.HTML != "" {
		// BookStack wandelt Seiten aus seinem visuellen Editor selbst um.
		data, err := b.read(ctx, "pages/"+strconv.Itoa(id)+"/export/markdown", maxJSON)
		if err != nil {
			return err
		}
		body = strings.TrimPrefix(string(bytes.ToValidUTF8(data, nil)), "# "+p.Name+"\n\n")
	}
	for i, id := range links {
		a, err := fetch[bsAttachment](ctx, b, "attachments/"+strconv.Itoa(id), maxJSON)
		if errors.Is(err, errSkip) {
			continue
		}
		if err != nil {
			return err
		}
		if i == 0 {
			body += "\n\n"
		}
		body += "- [" + escapeText(a.Name) + "](<" + strings.NewReplacer("<", "%3C", ">", "%3E", "\n", "").Replace(a.Content) + ">)\n"
	}
	d.content.Title, d.content.Tags, d.content.Body = p.Name, tags(p.Tags), strings.ToValidUTF8(body, "")
	return nil
}

var markdownText = strings.NewReplacer(`\`, `\\`, "*", `\*`, "_", `\_`, "`", "\\`", "[", `\[`, "]", `\]`, "<", `\<`, "#", `\#`)

func escapeText(s string) string { return markdownText.Replace(s) }
