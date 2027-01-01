package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"racklore/internal/config"
	"racklore/internal/notify"
)

func (c *client) rules(node any, role, level string) {
	c.Helper()
	c.do("PUT", fmt.Sprint("/nodes/", node, "/acl"), map[string]any{"rules": []any{map[string]any{"roleId": role, "level": level}}}, 204)
}

func (c *client) attach(query, body string) string {
	c.Helper()
	req := httptest.NewRequest("POST", "/api/v1/files?"+query, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/octet-stream")
	req.AddCookie(c.cookie)
	w := httptest.NewRecorder()
	c.handler.ServeHTTP(w, req)
	if w.Code != 201 {
		c.Fatalf("hochladen: %d %s", w.Code, w.Body)
	}
	var out struct{ File struct{ ID string } }
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		c.Fatal(err)
	}
	return out.File.ID
}

// Die Matrix hält fest, was die neuen Endpunkte bei fehlenden Rechten antworten.
func TestCollaborationAccessMatrix(t *testing.T) {
	c := newClient(t, config.Config{})
	c.setup()
	folder := c.do("POST", "/folders", map[string]any{"parentId": "", "title": "F"}, 201)["id"]
	e := c.do("POST", "/entries", entry(map[string]any{"parentId": folder}), 201)["id"]
	comment := c.do("POST", fmt.Sprint("/entries/", e, "/comments"), map[string]any{"body": "x"}, 201)["id"]
	link := c.do("POST", fmt.Sprint("/entries/", e, "/share-links"), map[string]any{"expiresAt": time.Now().Add(time.Hour)}, 201)["id"]
	gone := c.do("POST", "/entries", entry(map[string]any{"parentId": folder}), 201)["id"]
	c.do("DELETE", fmt.Sprint("/nodes/", gone), nil, 204)
	hook := c.do("POST", "/webhooks", map[string]any{"name": "h", "url": "https://example.org", "events": []string{}, "active": false}, 201)["id"]

	users := map[string]*client{}
	for _, level := range []string{"none", "read", "edit", "manage"} {
		role := c.do("POST", "/roles", map[string]any{"name": level}, 201)["id"].(string)
		users[level] = c.as(level, role)
	}
	rules := []any{}
	for _, r := range c.do("GET", "/roles", nil, 200)["roles"].([]any) {
		role := r.(map[string]any)
		if name := role["name"].(string); users[name] != nil {
			rules = append(rules, map[string]any{"roleId": role["id"], "level": name})
		}
	}
	c.do("PUT", fmt.Sprint("/nodes/", folder, "/acl"), map[string]any{"rules": rules}, 204)

	expires := map[string]any{"expiresAt": time.Now().Add(time.Hour)}
	marks := map[string]any{"favorite": true, "watching": true}
	for _, tt := range []struct {
		method, path             string
		body                     any
		none, read, edit, manage int
	}{
		{"GET", fmt.Sprint("/entries/", e, "/comments"), nil, 404, 200, 200, 200},
		{"POST", fmt.Sprint("/entries/", e, "/comments"), map[string]any{"body": "hi"}, 404, 201, 201, 201},
		{"PUT", fmt.Sprint("/comments/", comment), map[string]any{"body": "fremd"}, 404, 403, 403, 403},
		{"GET", fmt.Sprint("/nodes/", e, "/marks"), nil, 404, 200, 200, 200},
		{"PUT", fmt.Sprint("/nodes/", e, "/marks"), marks, 404, 204, 204, 204},
		{"POST", fmt.Sprint("/entries/", e, "/visit"), nil, 404, 204, 204, 204},
		{"GET", fmt.Sprint("/nodes/", e, "/acl"), nil, 404, 403, 403, 200},
		{"GET", fmt.Sprint("/entries/", e, "/share-links"), nil, 404, 403, 403, 200},
		{"POST", fmt.Sprint("/entries/", e, "/share-links"), expires, 404, 403, 403, 201},
		{"POST", fmt.Sprint("/entries/", folder, "/share-links"), expires, 404, 404, 404, 404},
		{"DELETE", fmt.Sprint("/share-links/", link), nil, 404, 403, 403, 204},
		{"DELETE", fmt.Sprint("/comments/", comment), nil, 404, 403, 403, 204},
		{"DELETE", fmt.Sprint("/trash/nodes/", gone), nil, 404, 404, 403, 204},
		{"GET", "/audit", nil, 403, 403, 403, 403},
		{"GET", "/webhooks", nil, 403, 403, 403, 403},
		{"POST", "/webhooks", map[string]any{"name": "x", "url": "https://example.org", "events": []string{}, "active": true}, 403, 403, 403, 403},
		{"POST", fmt.Sprint("/webhooks/", hook, "/ping"), nil, 403, 403, 403, 403},
		{"GET", fmt.Sprint("/webhooks/", hook, "/deliveries"), nil, 403, 403, 403, 403},
		{"DELETE", fmt.Sprint("/webhooks/", hook), nil, 403, 403, 403, 403},
	} {
		for _, u := range []struct {
			name string
			want int
		}{{"none", tt.none}, {"read", tt.read}, {"edit", tt.edit}, {"manage", tt.manage}} {
			if w := users[u.name].send(tt.method, "/api/v1"+tt.path, tt.body, nil); w.Code != u.want {
				t.Errorf("%s %s als %s: %d statt %d %s", tt.method, tt.path, u.name, w.Code, u.want, w.Body)
			}
		}
	}
	// Entzogene Rechte leeren auch die eigenen Listen.
	c.do("PUT", fmt.Sprint("/nodes/", folder, "/acl"), map[string]any{"rules": []any{}}, 204)
	shelf := users["read"].do("GET", "/me/shelf", nil, 200)
	if len(shelf["favorites"].([]any))+len(shelf["recent"].([]any))+len(shelf["watched"].([]any)) != 0 {
		t.Errorf("%v", shelf)
	}
}

func TestTrash(t *testing.T) {
	c := newClient(t, config.Config{})
	c.setup()
	folder := c.do("POST", "/folders", map[string]any{"parentId": "", "title": "F"}, 201)["id"]
	first := c.do("POST", "/entries", entry(map[string]any{"parentId": folder, "title": "eins"}), 201)["id"]
	second := c.do("POST", "/entries", entry(map[string]any{"parentId": folder, "title": "zwei"}), 201)["id"]
	image := c.attach(fmt.Sprint("name=a.txt&entry=", second), "inhalt eins")
	own := c.attach(fmt.Sprint("name=b.txt&entry=", second), "inhalt zwei")
	other := c.do("POST", "/entries", entry(map[string]any{"title": "nutzt a", "body": "[a](/files/" + image + ")"}), 201)["id"]

	c.do("DELETE", fmt.Sprint("/nodes/", first), nil, 204)
	c.do("DELETE", fmt.Sprint("/nodes/", folder), nil, 204)
	nodes := c.do("GET", "/trash", nil, 200)["nodes"].([]any)
	if len(nodes) != 2 || nodes[0].(map[string]any)["count"] != 2.0 {
		t.Fatalf("%v", nodes)
	}
	c.do("POST", fmt.Sprint("/trash/nodes/", first, "/restore"), nil, 409)
	c.do("POST", fmt.Sprint("/trash/nodes/", folder, "/restore"), nil, 204)
	c.do("GET", fmt.Sprint("/entries/", second), nil, 200)
	c.do("GET", fmt.Sprint("/entries/", first), nil, 404) // war schon vorher gelöscht
	c.do("POST", fmt.Sprint("/trash/nodes/", first, "/restore"), nil, 204)

	c.do("DELETE", fmt.Sprint("/nodes/", folder), nil, 204)
	c.do("DELETE", fmt.Sprint("/trash/nodes/", folder), nil, 204)
	if got := c.do("GET", "/trash", nil, 200); len(got["nodes"].([]any)) != 0 {
		t.Fatalf("%v", got)
	}
	if got := c.do("GET", "/files/"+image, nil, 200)["file"].(map[string]any); got["entryId"] != other {
		t.Fatalf("verwendeter anhang muss umziehen: %v", got)
	}
	c.do("GET", "/files/"+own, nil, 404)
	if hits := c.do("GET", "/search?q=zwei", nil, 200)["hits"].([]any); len(hits) != 0 {
		t.Fatalf("%v", hits)
	}

	if n, err := c.files.Sweep(t.Context()); err != nil || n != 1 {
		t.Fatalf("aufräumen: %d %v", n, err)
	}
	left := 0
	if err := filepath.WalkDir(filepath.Join(c.dir, "blobs"), func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			left++
		}
		return err
	}); err != nil || left != 1 {
		t.Fatalf("%d inhalte übrig, %v", left, err)
	}
	c.do("DELETE", "/files/"+image, nil, 204)
	c.do("POST", "/trash/files/"+image+"/restore", nil, 204)
	c.do("GET", "/files/"+image+"/preview", nil, 200)
	if n, err := c.nodes.PurgeBefore(t.Context(), time.Now().Add(-time.Hour)); err != nil || n != 0 {
		t.Fatalf("%d %v", n, err)
	}
}

func TestWatchingAndNotifications(t *testing.T) {
	c := newClient(t, config.Config{})
	c.setup()
	eve := c.as("eve", "editor")
	folder := c.do("POST", "/folders", map[string]any{"parentId": "", "title": "F"}, 201)["id"]
	eve.do("PUT", fmt.Sprint("/nodes/", folder, "/marks"), map[string]any{"favorite": false, "watching": true}, 204)
	e := c.do("POST", "/entries", entry(map[string]any{"parentId": folder}), 201)["id"]
	for range 3 {
		c.do("POST", fmt.Sprint("/entries/", e, "/comments"), map[string]any{"body": "hallo"}, 201)
	}
	eve.do("POST", fmt.Sprint("/entries/", e, "/comments"), map[string]any{"body": "eigenes meldet nichts"}, 201)
	got := eve.do("GET", "/me/notifications", nil, 200)
	if got["unread"] != 2.0 { // einmal angelegt, einmal kommentiert
		t.Fatalf("%v", got)
	}
	if c.do("GET", "/me/notifications/unread", nil, 200)["unread"] != 0.0 {
		t.Fatal("wer nichts beobachtet, erhält nichts")
	}
	c.rules(folder, "editor", "none")
	if got := eve.do("GET", "/me/notifications", nil, 200); got["unread"] != 0.0 || len(got["notifications"].([]any)) != 0 {
		t.Fatalf("nach entzug: %v", got)
	}
	c.rules(folder, "editor", "read")
	eve.do("POST", "/me/notifications/read", map[string]any{"id": ""}, 204)
	if eve.do("GET", "/me/notifications/unread", nil, 200)["unread"] != 0.0 {
		t.Fatal("alles gelesen")
	}
}

func TestShareLinks(t *testing.T) {
	c := newClient(t, config.Config{})
	c.setup()
	image, secret := c.attach("name=bild.txt", "eingebunden"), c.attach("name=geheim.txt", "nicht eingebunden")
	hidden := c.do("POST", "/entries", entry(map[string]any{"title": "Neuer Geheimtitel"}), 201)["id"]
	e := c.do("POST", "/entries", entry(map[string]any{"title": "Seite", "body": fmt.Sprintf("[datei](/files/%s) <script>x</script> [[%s|alter Titel]]", image, hidden)}), 201)["id"]
	links := fmt.Sprint("/entries/", e, "/share-links")
	c.do("POST", links, map[string]any{"expiresAt": time.Now().Add(-time.Hour)}, 422)
	c.do("POST", links, map[string]any{"expiresAt": time.Now().AddDate(3, 0, 0)}, 422)
	link := c.do("POST", links, map[string]any{"expiresAt": time.Now().Add(time.Hour)}, 201)
	path := fmt.Sprint("/share/", link["token"])

	guest := *c
	guest.cookie = nil
	html := guest.do("GET", path, nil, 200)["html"].(string)
	if !strings.Contains(html, "/api/v1"+path+"/files/"+image) || strings.Contains(html, "<script") || strings.Contains(html, "/e/") {
		t.Fatal(html)
	}
	if w := guest.send("GET", "/api/v1"+path+"/files/"+image, nil, nil); w.Code != 200 || w.Body.String() != "eingebunden" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	guest.do("GET", path+"/files/"+secret, nil, 404)
	guest.do("GET", "/share/erfunden", nil, 404)
	guest.do("GET", fmt.Sprint("/entries/", e), nil, 401)

	c.do("DELETE", fmt.Sprint("/share-links/", link["id"]), nil, 204)
	guest.do("GET", path, nil, 404)

	// Verliert die freigebende Person ihr Recht, endet die Freigabe.
	eve := c.as("eve", "editor")
	c.rules(e, "editor", "manage")
	path = fmt.Sprint("/share/", eve.do("POST", links, map[string]any{"expiresAt": time.Now().Add(time.Hour)}, 201)["token"])
	guest.do("GET", path, nil, 200)
	c.rules(e, "editor", "edit")
	guest.do("GET", path, nil, 404)
	c.rules(e, "editor", "manage")
	guest.do("GET", path, nil, 200)
	c.do("DELETE", fmt.Sprint("/nodes/", e), nil, 204)
	guest.do("GET", path, nil, 404)
}

func TestWebhooks(t *testing.T) {
	type call struct {
		header http.Header
		body   string
	}
	calls := make(chan call, 10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		calls <- call{r.Header, string(body)}
	}))
	defer srv.Close()

	blocked := newClient(t, config.Config{})
	blocked.setup()
	hook := map[string]any{"name": "h", "url": srv.URL, "events": []string{"entry.create"}, "active": true}
	id := blocked.do("POST", "/webhooks", hook, 201)["id"]
	if got := blocked.do("POST", fmt.Sprint("/webhooks/", id, "/ping"), nil, 200); got["error"] != "blocked" || len(calls) != 0 {
		t.Fatalf("internes ziel muss gesperrt sein: %v", got)
	}

	c := newClient(t, config.Config{OutboundAllow: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}})
	c.setup()
	c.do("POST", "/webhooks", map[string]any{"name": "h", "url": "file:///etc/passwd", "events": []string{"x"}, "active": true}, 422)
	created := c.do("POST", "/webhooks", hook, 201)
	secret := created["secret"].(string)
	list := c.send("GET", "/api/v1/webhooks", nil, nil).Body.String()
	if strings.Contains(list, secret) {
		t.Fatal("das geheimnis darf nur einmal erscheinen")
	}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	c.do("POST", "/folders", map[string]any{"parentId": "", "title": "nicht abonniert"}, 201)
	c.do("POST", "/entries", entry(nil), 201)
	go c.hooks.Run(ctx, 10*time.Millisecond)
	select {
	case got := <-calls:
		var p notify.Payload
		if err := json.Unmarshal([]byte(got.body), &p); err != nil || p.Event != "entry.create" || p.Node.Title != "pve" || p.Actor != "mo" {
			t.Fatalf("%s %v", got.body, err)
		}
		if want := notify.Sign(secret, got.header.Get("X-Racklore-Timestamp"), got.body); got.header.Get("X-Racklore-Signature") != want {
			t.Fatal("signatur passt nicht")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("keine meldung")
	}
	for range 100 {
		list := c.do("GET", fmt.Sprint("/webhooks/", created["id"], "/deliveries"), nil, 200)["deliveries"].([]any)
		if len(list) == 1 && list[0].(map[string]any)["state"] == "delivered" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("zustellung nicht vermerkt")
}

func TestAuditLog(t *testing.T) {
	c := newClient(t, config.Config{})
	c.setup()
	for i := range 5 {
		c.do("POST", "/folders", map[string]any{"parentId": "", "title": fmt.Sprint(i)}, 201)
	}
	page := c.do("GET", "/audit?group=folder&limit=2", nil, 200)
	entries := page["entries"].([]any)
	if len(entries) != 2 || page["more"] != true || entries[0].(map[string]any)["title"] != "4" {
		t.Fatalf("%v", page)
	}
	next := c.do("GET", fmt.Sprint("/audit?group=folder&limit=10&before=", entries[1].(map[string]any)["id"]), nil, 200)
	if len(next["entries"].([]any)) != 3 || next["more"] != false {
		t.Fatalf("%v", next)
	}
}
