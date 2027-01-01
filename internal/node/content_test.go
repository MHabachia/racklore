package node_test

import (
	"strings"
	"testing"

	"racklore/internal/access"
	"racklore/internal/library"
	"racklore/internal/node"
	"racklore/internal/problem"
	"racklore/internal/search"
)

func (e env) save(v access.Viewer, id string, c node.Content) node.Entry {
	e.Helper()
	old, err := e.nodes.Entry(e.Context(), v, id)
	e.check(err)
	if c.Title == "" {
		c.Title = old.Title
	}
	out, err := e.nodes.UpdateEntry(e.Context(), v, id, old.Revision, c)
	e.check(err)
	return out
}

func (e env) find(v access.Viewer, q search.Query) string {
	e.Helper()
	hits, _, err := search.NewService(e.db).Search(e.Context(), v, q)
	e.check(err)
	var out []string
	for _, h := range hits {
		out = append(out, h.Title)
	}
	return strings.Join(out, " ")
}

func (e env) hide(id string) {
	e.Helper()
	e.check(e.nodes.SetRules(e.Context(), e.admin, id, map[string]access.Level{"viewer": access.None, "editor": access.None}))
}

func TestWikiLinks(t *testing.T) {
	e := setup(t)
	host, secret, page := e.entry("", "pve-01"), e.entry("", "tresor"), e.entry("", "seite")
	e.hide(secret)

	got := e.save(e.as("editor"), page, node.Content{Body: "[[PVE-01]] [[tresor]] [[" + secret + "|tresor]] [[fehlt]]"})
	want := "[[" + host + "|pve-01]] [[tresor]] [[" + secret + "|tresor]] [[fehlt]]"
	if got.Body != want {
		t.Fatalf("gespeichert: %q", got.Body)
	}
	if len(got.Links) != 1 || got.Links[0].ID != host {
		t.Fatalf("sichtbare Ziele: %+v", got.Links)
	}

	// Umbenennen ändert die Anzeige, ohne dass die Seite neu gespeichert wird.
	_, err := e.nodes.Rename(t.Context(), e.admin, host, "pve-neu")
	e.check(err)
	got, err = e.nodes.Entry(t.Context(), e.admin, page)
	e.check(err)
	if len(got.Links) != 2 {
		t.Fatalf("Admin sieht beide Ziele: %+v", got.Links)
	}

	back, hidden, err := e.nodes.Backlinks(t.Context(), e.admin, host)
	e.check(err)
	if len(back) != 1 || back[0].ID != page || hidden != 0 {
		t.Fatalf("Backlinks %+v %d", back, hidden)
	}
	e.hide(page)
	back, hidden, err = e.nodes.Backlinks(t.Context(), e.as("viewer"), host)
	e.check(err)
	if len(back) != 0 || hidden != 1 {
		t.Fatalf("verborgener Backlink sichtbar: %+v %d", back, hidden)
	}
	_, _, err = e.nodes.Backlinks(t.Context(), e.as("viewer"), secret)
	e.expect(err, problem.ErrNotFound)
}

func TestAmbiguousTitleStaysOpen(t *testing.T) {
	e := setup(t)
	e.entry("", "doppelt")
	e.entry("", "Doppelt")
	if got := e.save(e.admin, e.entry("", "seite"), node.Content{Body: "[[doppelt]]"}); got.Body != "[[doppelt]]" {
		t.Fatal(got.Body)
	}
}

func TestRevisionsAndRestore(t *testing.T) {
	e := setup(t)
	id := e.entry("", "host")
	e.save(e.admin, id, node.Content{Body: "eins", Status: "active", Tags: []string{"Prod", "prod", "a b"}, Fields: map[string]string{"os": "Debian"}})
	e.save(e.admin, id, node.Content{Body: "zwei", Title: "neu"})
	list, err := e.nodes.Revisions(t.Context(), e.as("viewer"), id)
	e.check(err)
	if len(list) != 3 || list[0].Title != "neu" || list[0].UserName != "admin" {
		t.Fatalf("%+v", list)
	}
	_, err = e.nodes.Restore(t.Context(), e.as("viewer"), id, 2, 3)
	e.expect(err, problem.ErrForbidden)
	_, err = e.nodes.Restore(t.Context(), e.admin, id, 2, 2)
	e.expect(err, problem.ErrConflict)
	_, err = e.nodes.Restore(t.Context(), e.admin, id, 99, 3)
	e.expect(err, problem.ErrNotFound)
	got, err := e.nodes.Restore(t.Context(), e.admin, id, 2, 3)
	e.check(err)
	if got.Body != "eins" || got.Title != "host" || got.Status != "active" || got.Fields["os"] != "Debian" ||
		strings.Join(got.Tags, ",") != "a-b,prod" || got.Revision != 4 {
		t.Fatalf("%+v", got)
	}
	e.hide(id)
	_, err = e.nodes.Revisions(t.Context(), e.as("viewer"), id)
	e.expect(err, problem.ErrNotFound)
	_, err = e.nodes.Revision(t.Context(), e.as("viewer"), id, 1)
	e.expect(err, problem.ErrNotFound)
}

func TestDrafts(t *testing.T) {
	e := setup(t)
	id := e.entry("", "host")
	editors, err := e.nodes.SaveDraft(t.Context(), e.admin, id, 1, node.Content{Title: "h", Body: "halb"})
	e.check(err)
	if len(editors) != 0 {
		t.Fatal(editors)
	}
	editors, err = e.nodes.SaveDraft(t.Context(), e.as("editor"), id, 1, node.Content{Title: "h", Body: "fremd"})
	e.check(err)
	if len(editors) != 1 || editors[0] != "admin" {
		t.Fatal(editors)
	}
	d, _, ok, err := e.nodes.Draft(t.Context(), e.admin, id)
	e.check(err)
	if !ok || d.Content.Body != "halb" {
		t.Fatalf("%v %+v", ok, d)
	}
	_, err = e.nodes.SaveDraft(t.Context(), e.as("viewer"), id, 1, node.Content{})
	e.expect(err, problem.ErrForbidden)

	e.save(e.admin, id, node.Content{Body: "fertig"})
	_, _, ok, err = e.nodes.Draft(t.Context(), e.admin, id)
	e.check(err)
	_, _, other, err := e.nodes.Draft(t.Context(), e.as("editor"), id)
	e.check(err)
	if ok || !other {
		t.Fatal("Speichern entfernt nur den eigenen Entwurf")
	}
}

func TestSearch(t *testing.T) {
	e := setup(t)
	lab := e.folder("", "Labor")
	id := e.entry(lab, "proxmox-01")
	e.save(e.admin, id, node.Content{Body: "Die Lüftersteuerung läuft über `ipmitool`.", Status: "active", Tags: []string{"kritisch"},
		Fields: map[string]string{"os": "Debian 13"}})
	secret := e.entry("", "tresor")
	e.save(e.admin, secret, node.Content{Body: "Lüftersteuerung geheim", Tags: []string{"geheim"}})
	e.hide(secret)

	for _, tt := range []struct {
		q    search.Query
		want string
	}{
		{search.Query{Text: "luftersteuerung"}, "proxmox-01"}, // ohne Umlaut
		{search.Query{Text: "lüfter ipmi"}, "proxmox-01"},     // Wortanfänge
		{search.Query{Text: "roxm"}, "proxmox-01"},            // mitten im Namen
		{search.Query{Text: "debian"}, "proxmox-01"},
		{search.Query{Text: "pr"}, "proxmox-01"}, // zu kurz für Teiltreffer
		{search.Query{Text: "kritisch"}, "proxmox-01"},
		{search.Query{Text: "tresor"}, ""},
		{search.Query{Text: "geheim"}, ""},
		{search.Query{Text: `"`}, ""},
		{search.Query{Text: `title:x OR ( NEAR * -^"`}, ""},
		{search.Query{Text: "proxmox", Status: "offline"}, ""},
		{search.Query{Text: "proxmox", Status: "active", Type: "host", Tag: "kritisch", Folder: lab}, "proxmox-01"},
		{search.Query{Kind: "entry"}, "proxmox-01"},
		{search.Query{Kind: "folder"}, "Labor"},
	} {
		if got := e.find(e.as("viewer"), tt.q); got != tt.want {
			t.Errorf("%+v: %q statt %q", tt.q, got, tt.want)
		}
	}
	tags, err := search.NewService(e.db).Tags(t.Context(), e.as("viewer"))
	e.check(err)
	if strings.Join(tags, " ") != "kritisch" {
		t.Errorf("Schlagworte %v", tags)
	}

	e.save(e.admin, id, node.Content{Body: "anders"})
	if got := e.find(e.admin, search.Query{Text: "ipmitool"}); got != "" {
		t.Errorf("alter Text gefunden: %q", got)
	}
	e.check(e.nodes.Delete(t.Context(), e.admin, id))
	if got := e.find(e.admin, search.Query{Text: "proxmox"}); got != "" {
		t.Errorf("gelöscht, aber gefunden: %q", got)
	}
}

func TestSearchSnippetAndIndexSync(t *testing.T) {
	e := setup(t)
	id := e.entry("", "host")
	e.save(e.admin, id, node.Content{Body: "vorher <b>Netzteil</b> nachher"})
	count, err := e.nodes.SyncIndex(t.Context())
	e.check(err)
	again, err := e.nodes.SyncIndex(t.Context())
	e.check(err)
	if count != 1 || again != 0 {
		t.Fatalf("Index %d, danach %d", count, again)
	}
	hits, more, err := search.NewService(e.db).Search(t.Context(), e.admin, search.Query{Text: "netzteil", Limit: 1})
	e.check(err)
	if len(hits) != 1 || more {
		t.Fatalf("%+v %v", hits, more)
	}
	marked := ""
	for _, s := range hits[0].Snippet {
		if s.Hit {
			marked += s.Text
		}
	}
	if marked != "Netzteil" {
		t.Fatalf("%+v", hits[0].Snippet)
	}
}

func TestLibrary(t *testing.T) {
	e := setup(t)
	lib := library.NewService(e.db)
	item, err := lib.Save(t.Context(), e.as("editor"), library.Text{Kind: library.Snippet, Name: "Hinweis", Body: "**neu starten**"})
	e.check(err)
	_, err = lib.Save(t.Context(), e.as("viewer"), library.Text{Kind: library.Snippet, Name: "x"})
	e.expect(err, problem.ErrForbidden)
	_, err = lib.Save(t.Context(), e.admin, library.Text{Kind: library.Template, Name: "x", TypeID: "gibtsnicht"})
	e.invalid(err, "typeId", "invalid_option")
	got := e.save(e.admin, e.entry("", "seite"), node.Content{Body: "{{block:" + item.ID + "}}"})
	if got.Snippets[item.ID] != "**neu starten**" {
		t.Fatalf("%+v", got.Snippets)
	}
	e.check(lib.Delete(t.Context(), e.admin, item.ID))
	e.expect(lib.Delete(t.Context(), e.admin, item.ID), problem.ErrNotFound)
}
