package transfer

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"racklore/internal/access"
	"racklore/internal/auth"
	"racklore/internal/blob"
	"racklore/internal/entrytype"
	"racklore/internal/file"
	"racklore/internal/network"
	"racklore/internal/node"
	"racklore/internal/outbound"
	"racklore/internal/problem"
	"racklore/internal/relation"
	"racklore/internal/store"
	"racklore/internal/testdb"
)

type fixture struct {
	*testing.T
	s     *Service
	admin access.Viewer
	db    *store.DB
}

func setup(t *testing.T) *fixture {
	db, dir := testdb.New(t)
	types := entrytype.NewService(db)
	if err := types.SyncBuiltins(t.Context()); err != nil {
		t.Fatal(err)
	}
	files, err := file.NewService(db, blob.NewLocal(dir), dir, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	rights := access.NewService(db)
	s, err := NewService(t.Context(), node.NewService(db), files, types, rights, relation.NewService(db),
		outbound.NewGuard([]netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}), dir, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	s.pace = 0
	v, err := rights.Viewer(t.Context(), newUser(t, db, "admin"))
	if err != nil {
		t.Fatal(err)
	}
	return &fixture{T: t, s: s, admin: v, db: db}
}

func newUser(t *testing.T, db *store.DB, role string) string {
	t.Helper()
	if err := db.InsertUser(t.Context(), auth.User{ID: "u-" + role, Username: role}, []string{role}, false, time.Now()); err != nil {
		t.Fatal(err)
	}
	return "u-" + role
}

func archive(t *testing.T, files map[string]string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, body := range files {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, body); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func (f *fixture) wait() Job {
	f.Helper()
	for range 1000 {
		j, err := f.s.Status(f.admin)
		if err != nil {
			f.Fatal(err)
		}
		if j.State != "running" {
			return j
		}
		time.Sleep(5 * time.Millisecond)
	}
	f.Fatal("import hängt")
	return Job{}
}

// entries liefert alle Einträge unterhalb von root mit ihrem Pfad.
func (f *fixture) entries(root string) map[string]node.Entry {
	f.Helper()
	tree, err := f.s.nodes.Tree(f.Context(), f.admin)
	if err != nil {
		f.Fatal(err)
	}
	byID := map[string]node.Node{}
	for _, n := range tree {
		byID[n.ID] = n
	}
	out := map[string]node.Entry{}
	for _, n := range tree {
		p := n.Title
		up := n.ParentID
		for ; up != root && up != ""; up = byID[up].ParentID {
			p = byID[up].Title + "/" + p
		}
		if up != root || n.Kind != node.KindEntry {
			continue
		}
		if out[p], err = f.s.nodes.Entry(f.Context(), f.admin, n.ID); err != nil {
			f.Fatal(err)
		}
	}
	return out
}

func (f *fixture) importZip(data []byte) Job {
	f.Helper()
	if _, _, err := f.s.Markdown(f.Context(), f.admin, "", "Import", bytes.NewReader(data), false); err != nil {
		f.Fatal(err)
	}
	j := f.wait()
	if j.State != "done" || j.Warnings == nil {
		f.Fatalf("%+v", j)
	}
	return j
}

func TestMarkdownImport(t *testing.T) {
	f := setup(t)
	data := archive(t, map[string]string{
		"vault/index.md":             "# Start\n\n[Proxmox](infra/pve.md) [[Backup Plan|so]] ![[bild.png]] [weg](fehlt.md)\n",
		"vault/infra/pve.md":         "---\ntitle: 'Mein PVE'\ntags: [Proxmox, zwei]\nstatus: active\ncustom: x\n---\nText [zurück](../index.md)\n",
		"vault/infra/Backup Plan.md": "---\ntags:\n  - a\n  - b\n---\nPlan ![b](../img/bild.png)",
		"vault/img/bild.png":         "\x89PNG\r\n\x1a\n",
		"vault/img/ungenutzt.bin":    "x",
		"vault/.obsidian/app.json":   "{}",
		"../../../vault/x":           "y",
	})
	data = bytes.Clone(data)
	sum, _, err := f.s.Markdown(t.Context(), f.admin, "", "", bytes.NewReader(data), true)
	if err != nil || sum.Entries != 3 || sum.Files != 1 || sum.Folders != 1 {
		t.Fatalf("%+v %v", sum, err)
	}
	if !slices.Contains(sum.Warnings, Warning{"file_unused", "img/ungenutzt.bin"}) {
		t.Errorf("%v", sum.Warnings)
	}
	if tree, err := f.s.nodes.Tree(t.Context(), f.admin); err != nil || len(tree) != 0 {
		t.Fatal("die prüfung darf nichts anlegen")
	}

	got := f.entries(f.importZip(data).FolderID)
	start, pve, plan := got["Start"], got["infra/Mein PVE"], got["infra/Backup Plan"]
	if start.ID == "" || pve.ID == "" || plan.ID == "" {
		t.Fatalf("%v", got)
	}
	for _, want := range []string{"[[" + pve.ID + "|Mein PVE]]", "[[" + plan.ID + "|Backup Plan]]", "![bild.png](/files/", "[weg](fehlt.md)"} {
		if !strings.Contains(start.Body, want) {
			t.Errorf("%q fehlt in %s", want, start.Body)
		}
	}
	if pve.Status != "active" || !slices.Equal(pve.Tags, []string{"proxmox", "zwei"}) || !strings.Contains(pve.Body, "custom: x") {
		t.Errorf("%+v", pve)
	}
	if !slices.Equal(plan.Tags, []string{"a", "b"}) || !strings.Contains(plan.Body, "/files/") {
		t.Errorf("%+v", plan)
	}

	for want, bad := range map[string][]byte{"not_a_zip": []byte("kein zip"), "no_markdown": archive(t, map[string]string{"a.txt": "x"})} {
		var source SourceError
		if _, _, err := f.s.Markdown(t.Context(), f.admin, "", "x", bytes.NewReader(bad), false); !errors.As(err, &source) || source.Code != want {
			t.Errorf("%s: %v", want, err)
		}
	}
}

func TestMissingImages(t *testing.T) {
	f := setup(t)
	data := archive(t, map[string]string{"a.md": "![x](weg.png) ![[auch weg.png]] ![](https://example.org/x.png) [Text](fehlt.md)"})
	sum, _, err := f.s.Markdown(t.Context(), f.admin, "", "x", bytes.NewReader(data), true)
	if err != nil {
		t.Fatal(err)
	}
	if want := []Warning{{"file_missing", "auch weg.png"}, {"file_missing", "weg.png"}}; !slices.Equal(sum.Warnings, want) {
		t.Errorf("%v", sum.Warnings)
	}
}

// Was der Export schreibt, muss der Import ohne Verlust lesen.
func TestRoundTrip(t *testing.T) {
	f := setup(t)
	ctx := t.Context()
	folder, err := f.s.nodes.CreateFolder(ctx, f.admin, "", "Netz: A/B")
	if err != nil {
		t.Fatal(err)
	}
	target, err := f.s.nodes.CreateEntry(ctx, f.admin, "", "note", node.Content{Title: "Ziel (1)", Body: "z"})
	if err != nil {
		t.Fatal(err)
	}
	up, err := f.s.files.Upload(ctx, f.admin, file.Upload{Name: "plan #1.txt", EntryID: target.ID, Body: strings.NewReader("dateiinhalt")})
	if err != nil {
		t.Fatal(err)
	}
	icon := "cloud"
	host := node.Content{Title: "pve", Status: "active", Icon: &icon, Tags: []string{"x"}, Fields: map[string]string{"os": "Debian: 13", "ram": "64 GB"},
		Interfaces: []network.Interface{{Name: "eth0", MAC: "aa:bb:cc:dd:ee:ff", Addresses: []string{"192.168.1.5"}}},
		Ports:      []network.Port{{HostPort: 8006, TargetPort: 8006, Proto: "tcp"}},
		Body:       "---\n[[" + target.ID + "|Ziel (1)]] [d](/files/" + up.File.ID + ") `[[code]]` <host>\n"}
	if _, err := f.s.nodes.CreateEntry(ctx, f.admin, folder.ID, "host", host); err != nil {
		t.Fatal(err)
	}
	before := f.entries("")

	b, err := f.s.Archive(ctx, f.admin, "", Markdown)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := b.Write(ctx, &out); err != nil {
		t.Fatal(err)
	}
	job := f.importZip(out.Bytes())
	if len(job.Warnings) != 0 {
		t.Errorf("%v", job.Warnings)
	}
	after := f.entries(job.FolderID)
	old, got := before["Netz: A/B/pve"], after["Netz- A-B/pve"]
	if got.TypeID != "host" || got.Icon != "cloud" || got.Status != old.Status || !slices.Equal(got.Tags, old.Tags) || fmt.Sprint(got.Fields, got.Interfaces, got.Ports) != fmt.Sprint(old.Fields, old.Interfaces, old.Ports) {
		t.Errorf("%+v\nstatt\n%+v", got, old)
	}
	copied := after["Ziel (1)"]
	files, _, err := f.s.files.List(ctx, f.admin, file.Query{All: true, Entry: copied.ID, Limit: 10})
	if err != nil || len(files) != 1 {
		t.Fatalf("%v %v", files, err)
	}
	want := strings.NewReplacer(target.ID, copied.ID, up.File.ID, files[0].ID).Replace(old.Body)
	if got.Body != want {
		t.Errorf("%s\nstatt\n%s", got.Body, want)
	}

	page, err := f.s.Archive(ctx, f.admin, "", HTML)
	if err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := page.Write(ctx, &out); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	r, err := z.Open("Netz- A-B/pve.html")
	if err != nil {
		t.Fatal(err)
	}
	html, err := io.ReadAll(r)
	if err != nil || !strings.Contains(string(html), "../Ziel") || !strings.Contains(string(html), "Debian: 13") || strings.Contains(string(html), "<host>") {
		t.Errorf("%s %v", html, err)
	}
}

func TestExportHidesForeign(t *testing.T) {
	f := setup(t)
	ctx := t.Context()
	secret, err := f.s.nodes.CreateEntry(ctx, f.admin, "", "note", node.Content{Title: "Geheim", Body: "streng"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.nodes.CreateEntry(ctx, f.admin, "", "note", node.Content{Title: "Offen", Body: "o"}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.nodes.SetRules(ctx, f.admin, secret.ID, map[string]access.Level{"editor": access.None}); err != nil {
		t.Fatal(err)
	}
	eve, err := f.s.rights.Viewer(ctx, newUser(t, f.db, "editor"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := f.s.Archive(ctx, eve, "", Markdown)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := b.Write(ctx, &out); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil || len(z.File) != 1 || z.File[0].Name != "Offen.md" {
		t.Fatalf("%v %v", z.File, err)
	}
	if _, err := f.s.Archive(ctx, eve, secret.ID, HTML); !errors.Is(err, problem.ErrNotFound) {
		t.Error(err)
	}
	if _, err := f.s.Single(ctx, eve, secret.ID, HTML); !errors.Is(err, problem.ErrNotFound) {
		t.Error(err)
	}
	if _, err := f.s.BookStackPreview(ctx, eve, BookStack{URL: "http://127.0.0.1", TokenID: "a", TokenSecret: "b"}); !errors.Is(err, problem.ErrForbidden) {
		t.Error(err)
	}
}

// Die Antworten folgen den Beispielen unter dev/api/responses im Quelltext von BookStack.
func TestBookStackImport(t *testing.T) {
	limited := false
	var srv *httptest.Server
	mux := http.NewServeMux()
	reply := func(path string, body func() any) {
		mux.HandleFunc("GET /wiki/api/"+path, func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Token id:geheim" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if path == "books/1" && !limited {
				limited = true
				w.Header().Set("Retry-After", "0")
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			if text, ok := body().(string); ok {
				io.WriteString(w, text)
			} else if err := json.NewEncoder(w).Encode(body()); err != nil {
				t.Error(err)
			}
		})
	}
	type m = map[string]any
	list := func(items ...any) func() any { return func() any { return m{"data": items, "total": len(items)} } }
	reply("shelves", list(m{"id": 7, "name": "Regal"}))
	reply("shelves/7", func() any { return m{"id": 7, "name": "Regal", "books": []m{{"id": 1, "name": "Buch"}}} })
	reply("books", list(m{"id": 1, "name": "Buch"}, m{"id": 2, "name": "Lose"}))
	reply("chapters", list(m{"id": 3}))
	reply("pages", list(m{"id": 10}, m{"id": 11}))
	reply("books/1", func() any {
		return m{"id": 1, "name": "Buch", "description": "Über *alles*", "tags": []m{{"name": "Art", "value": "Doku"}}, "contents": []m{
			{"id": 3, "type": "chapter", "name": "Kapitel", "pages": []m{{"id": 10, "name": "Eins", "url": srv.URL + "/wiki/books/buch/page/eins"}}},
			{"id": 11, "type": "page", "name": "Zwei", "url": srv.URL + "/wiki/books/buch/page/zwei"},
			{"id": 12, "type": "page", "name": "Entwurf", "draft": true}}}
	})
	reply("books/2", func() any { return m{"id": 2, "name": "Lose", "contents": []m{}} })
	reply("pages/10", func() any {
		return m{"name": "Eins", "markdown": "[zu zwei](" + srv.URL + "/wiki/books/buch/page/zwei#x)\r\n\r\n[![b](" + srv.URL + "/wiki/uploads/images/gallery/2020-04/scaled-1680-/b.png)](" + srv.URL + "/wiki/uploads/images/gallery/2020-04/b.png) [a](" + srv.URL + "/wiki/attachments/5)"}
	})
	reply("pages/11", func() any {
		return m{"name": "Zwei", "markdown": "", "html": "<p>x</p>", "tags": []m{{"name": "nur", "value": ""}}}
	})
	reply("pages/11/export/markdown", func() any { return "# Zwei\n\nWYSIWYG [perm](" + srv.URL + "/wiki/link/10)" })
	reply("attachments", list(m{"id": 5, "name": "notiz", "extension": "txt", "uploaded_to": 11}, m{"id": 6, "name": "Web", "external": true, "uploaded_to": 11}))
	reply("attachments/5", func() any { return m{"id": 5, "content": "aGFsbG8="} })
	reply("attachments/6", func() any { return m{"id": 6, "name": "Web", "external": true, "content": "https://example.org/x"} })
	reply("image-gallery/url/data", func() any { return "\x89PNG\r\n\x1a\n" })
	srv = httptest.NewServer(mux)
	defer srv.Close()

	f := setup(t)
	in := BookStack{URL: srv.URL + "/wiki/", TokenID: "id", TokenSecret: "geheim"}
	sum, err := f.s.BookStackPreview(t.Context(), f.admin, in)
	if err != nil || sum.Folders != 4 || sum.Entries != 2 || sum.Files != 2 {
		t.Fatalf("%+v %v", sum, err)
	}
	var source SourceError
	if _, err := f.s.BookStackPreview(t.Context(), f.admin, BookStack{URL: srv.URL + "/wiki", TokenID: "id", TokenSecret: "falsch"}); !errors.As(err, &source) || source.Code != "credentials" {
		t.Fatal(err)
	}
	if _, err := f.s.BookStackImport(t.Context(), f.admin, in, "", "BookStack"); err != nil {
		t.Fatal(err)
	}
	job := f.wait()
	if job.State != "done" || !limited || !slices.Equal(job.Warnings, []Warning{{"draft_skipped", "Entwurf"}}) {
		t.Fatalf("%+v", job)
	}
	got := f.entries(job.FolderID)
	one, two, about := got["Regal/Buch/Kapitel/Eins"], got["Regal/Buch/Zwei"], got["Regal/Buch/Buch"]
	if !strings.HasPrefix(one.Body, "[["+two.ID+"|Zwei]]\n\n[![b](/files/") || strings.Contains(one.Body, srv.URL) {
		t.Error(one.Body)
	}
	if two.Body != "WYSIWYG [["+one.ID+"|Eins]]\n\n- [Web](<https://example.org/x>)\n" || !slices.Equal(two.Tags, []string{"nur"}) {
		t.Errorf("%q %v", two.Body, two.Tags)
	}
	if about.Body != `Über \*alles\*` || !slices.Equal(about.Tags, []string{"art:doku"}) {
		t.Errorf("%q %v", about.Body, about.Tags)
	}
	if n := one.Body[strings.Index(one.Body, "/files/")+7:][:36]; strings.Count(one.Body, n) != 2 {
		t.Error("verkleinertes bild und original sind dieselbe datei")
	}
	if tree, err := f.s.nodes.Tree(t.Context(), f.admin); err != nil || len(tree) != 8 {
		t.Errorf("%d knoten, %v", len(tree), err)
	}

	// Scheitert der Import, bleibt nichts Halbes zurück.
	in.TokenSecret = "falsch"
	if _, err := f.s.BookStackImport(t.Context(), f.admin, in, "", "zweiter"); err != nil {
		t.Fatal(err)
	}
	if job = f.wait(); job.State != "failed" || job.Error != "credentials" {
		t.Fatalf("%+v", job)
	}
	if tree, err := f.s.nodes.Tree(t.Context(), f.admin); err != nil || len(tree) != 8 {
		t.Errorf("%d knoten, %v", len(tree), err)
	}
}

// Ein kleines Archiv kann ausgepackt riesig sein. Es darf weder den Speicher füllen noch jedem offenstehen.
func TestMarkdownLimits(t *testing.T) {
	f := setup(t)
	page := strings.Repeat("a", maxDocBytes-1)
	files := map[string]string{}
	for i := range maxText/maxDocBytes + 1 {
		files[fmt.Sprintf("%d.md", i)] = page
	}
	data := archive(t, files)
	var source SourceError
	if _, _, err := f.s.Markdown(t.Context(), f.admin, "", "x", bytes.NewReader(data), true); !errors.As(err, &source) || source.Code != "too_large" {
		t.Errorf("zu viel text: %v", err)
	}

	small := archive(t, map[string]string{"a.md": "x"})
	var nobody access.Viewer
	for _, dryRun := range []bool{true, false} {
		if _, _, err := f.s.Markdown(t.Context(), nobody, "", "x", bytes.NewReader(small), dryRun); !errors.Is(err, problem.ErrForbidden) {
			t.Errorf("ohne rechte: %v", err)
		}
	}
	f.s.reading.Lock()
	_, _, err := f.s.Markdown(t.Context(), f.admin, "", "x", bytes.NewReader(small), true)
	f.s.reading.Unlock()
	if !errors.Is(err, ErrBusy) {
		t.Errorf("zweites archiv zugleich: %v", err)
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := f.s.Markdown(canceled, f.admin, "", "x", bytes.NewReader(small), true); !errors.Is(err, context.Canceled) {
		t.Errorf("abgebrochen: %v", err)
	}
}
