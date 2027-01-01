package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"racklore/internal/access"
	"racklore/internal/audit"
	"racklore/internal/auth"
	"racklore/internal/backup"
	"racklore/internal/blob"
	"racklore/internal/cable"
	"racklore/internal/config"
	"racklore/internal/discovery"
	"racklore/internal/entrytype"
	"racklore/internal/file"
	"racklore/internal/httpapi"
	"racklore/internal/inventory"
	"racklore/internal/library"
	"racklore/internal/monitor"
	"racklore/internal/node"
	"racklore/internal/notify"
	"racklore/internal/onboarding"
	"racklore/internal/outbound"
	"racklore/internal/relation"
	"racklore/internal/search"
	"racklore/internal/secret"
	"racklore/internal/share"
	"racklore/internal/social"
	"racklore/internal/testdb"
	"racklore/internal/transfer"
	"racklore/internal/update"
	"racklore/internal/view"
	"racklore/web"
)

const password = "richtig langes passwort"

type client struct {
	*testing.T
	handler http.Handler
	auth    *auth.Service
	nodes   *node.Service
	files   *file.Service
	hooks   *notify.Service
	dir     string
	cookie  *http.Cookie
	updates *update.Service
}

func newClient(t *testing.T, cfg config.Config) *client {
	db, dir := testdb.New(t)
	box, err := secret.New(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	a, err := auth.NewService(t.Context(), db, box, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	nodes := node.NewService(db)
	files, err := file.NewService(db, blob.NewLocal(dir), dir, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	rights, hooks := access.NewService(db), notify.NewService(db, box, outbound.NewGuard(cfg.OutboundAllow), cfg.BaseURL, slog.New(slog.DiscardHandler))
	guard := outbound.NewGuard(cfg.OutboundAllow)
	moves, err := transfer.NewService(t.Context(), nodes, files, entrytype.NewService(db), rights, relation.NewService(db), guard, dir, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	app := fstest.MapFS{
		"index.html":              {Data: []byte("<html><script>start()</script></html>")},
		"_app/immutable/start.js": {Data: []byte("1")},
	}
	backups := backup.NewAuto(t.Context(), backup.AutoConfig{DataDir: dir, Dir: filepath.Join(dir, "backups"), Every: 24 * time.Hour, Keep: 7}, db, blob.NewLocal(dir),
		slog.New(slog.DiscardHandler), func(context.Context, string) error { return nil })
	t.Cleanup(backups.Wait)
	finder := discovery.NewService(t.Context(), db, nodes, relation.NewService(db), entrytype.NewService(db), box, guard, hooks.Announce, slog.New(slog.DiscardHandler))
	t.Cleanup(finder.Wait)
	updates := update.NewService(db, guard, "v0.1.0-beta.11", slog.New(slog.DiscardHandler))
	updates.Feed = "http://127.0.0.1:1/" // kein Test fragt das echte GitHub
	h, err := httpapi.New(httpapi.Deps{Config: cfg, Version: "v0.1.0-beta.11", Log: slog.New(slog.DiscardHandler), Auth: a,
		Access: rights, Nodes: nodes, Types: entrytype.NewService(db), Library: library.NewService(db), Search: search.NewService(db), Files: files,
		Relations: relation.NewService(db), Cables: cable.NewService(db), Inventory: inventory.NewService(db), Views: view.NewService(db),
		Social: social.NewService(db), Audit: audit.NewService(db), Webhooks: hooks, Shares: share.NewService(db, rights), Transfer: moves, Monitor: monitor.NewService(db, guard, slog.New(slog.DiscardHandler)), Backups: backups, Discovery: finder,
		Onboarding: onboarding.NewService(db, cfg.OutboundAllow, finder, hooks, backups),
		Updates:    updates,
		App:        app, Labels: web.Labels, Ready: db.Ping})
	if err != nil {
		t.Fatal(err)
	}
	return &client{T: t, handler: h, auth: a, nodes: nodes, files: files, hooks: hooks, dir: dir, updates: updates}
}

func (c *client) send(method, path string, body any, header map[string]string) *httptest.ResponseRecorder {
	c.Helper()
	var r io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			c.Fatal(err)
		}
		r = bytes.NewReader(data)
	}
	req := httptest.NewRequest(method, path, r)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	w := httptest.NewRecorder()
	c.handler.ServeHTTP(w, req)
	return w
}

func (c *client) do(method, path string, body any, want int) map[string]any {
	c.Helper()
	w := c.send(method, "/api/v1"+path, body, nil)
	if w.Code != want {
		c.Fatalf("%s %s: %d statt %d: %s", method, path, w.Code, want, w.Body)
	}
	for _, ck := range w.Result().Cookies() {
		c.cookie = ck
	}
	var out map[string]any
	if w.Body.Len() > 0 {
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			c.Fatal(err)
		}
	}
	return out
}

func (c *client) setup() {
	c.Helper()
	c.do("POST", "/setup", map[string]any{"token": c.auth.SetupToken(), "username": "mo", "displayName": "", "password": password}, 200)
}

func entry(extra map[string]any) map[string]any {
	e := map[string]any{"parentId": "", "typeId": "host", "title": "pve", "status": "active", "body": "**hi**",
		"fields": map[string]string{}, "interfaces": []any{}, "ports": []any{}}
	for k, v := range extra {
		e[k] = v
	}
	return e
}

func TestFlow(t *testing.T) {
	c := newClient(t, config.Config{})
	if c.do("GET", "/setup", nil, 200)["needed"] != true {
		t.Fatal("Setup muss offen sein")
	}
	c.setup()
	if c.do("GET", "/setup", nil, 200)["needed"] != false {
		t.Fatal("Setup muss geschlossen sein")
	}
	folder := c.do("POST", "/folders", map[string]any{"parentId": "", "title": "Compute"}, 201)["id"]
	e := c.do("POST", "/entries", entry(map[string]any{"parentId": folder}), 201)
	if e["html"] != "<p><strong>hi</strong></p>\n" || e["title"] != "pve" || e["parentId"] != folder {
		t.Fatalf("%v", e)
	}
	path := fmt.Sprint("/entries/", e["id"])
	update := entry(map[string]any{"revision": 1, "title": "pve-01"})
	delete(update, "parentId")
	delete(update, "typeId")
	if got := c.do("PUT", path, update, 200); got["revision"] != 2.0 || got["title"] != "pve-01" {
		t.Fatalf("%v", got)
	}
	c.do("PUT", path, update, 409)

	bad := c.do("POST", "/entries", entry(map[string]any{"fields": map[string]string{"ram": "viel"}}), 422)
	if first := bad["errors"].([]any)[0].(map[string]any); first["location"] != "fields.ram" || first["message"] != "invalid_size" {
		t.Fatalf("%v", bad)
	}
	c.do("POST", fmt.Sprint("/nodes/", folder, "/move"), map[string]any{"parentId": folder, "beforeId": ""}, 409)
	c.do("DELETE", fmt.Sprint("/nodes/", folder), nil, 204)
	c.do("GET", path, nil, 404)
	c.do("POST", "/auth/logout", nil, 204)
	c.do("GET", "/me", nil, 401)
}

// Alle Endpunkte außer den bewusst öffentlichen verlangen eine Anmeldung.
func TestEverythingElseNeedsLogin(t *testing.T) {
	c := newClient(t, config.Config{})
	open := map[string]bool{"GET /api/v1/setup": true, "POST /api/v1/setup": true, "POST /api/v1/auth/login": true, "POST /api/v1/auth/logout": true, "POST /api/v1/auth/totp": true,
		"GET /api/v1/auth/providers": true, "POST /api/v1/auth/{provider}/start": true,
		"GET /api/v1/share/{token}": true, "GET /api/v1/share/{token}/files/{id}": true}
	w := c.send("GET", "/api/v1/openapi.json", nil, nil)
	var doc struct {
		Paths map[string]map[string]json.RawMessage
	}
	if err := json.Unmarshal(w.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	checked := 0
	for path, methods := range doc.Paths {
		for method := range methods {
			method = strings.ToUpper(method)
			if open[method+" "+path] {
				continue
			}
			url := strings.NewReplacer("{id}", "0198f000-0000-7000-8000-000000000000", "{provider}", "oidc").Replace(path)
			if w := c.send(method, url, nil, nil); w.Code != 401 {
				t.Errorf("%s %s: %d statt 401: %s", method, path, w.Code, w.Body)
			}
			checked++
		}
	}
	if checked < 12 {
		t.Fatalf("nur %d Endpunkte geprüft", checked)
	}
}

func TestCrossOriginIsRejected(t *testing.T) {
	c := newClient(t, config.Config{})
	c.setup()
	body := map[string]any{"parentId": "", "title": "x"}
	for name, h := range map[string]map[string]string{
		"Sec-Fetch-Site": {"Sec-Fetch-Site": "cross-site"},
		"Origin":         {"Origin": "https://evil.example"},
	} {
		if w := c.send("POST", "/api/v1/folders", body, h); w.Code != 403 {
			t.Errorf("%s: %d", name, w.Code)
		}
	}
	if w := c.send("POST", "/api/v1/folders", body, map[string]string{"Origin": "http://example.com"}); w.Code != 201 {
		t.Errorf("gleiche Herkunft: %d %s", w.Code, w.Body)
	}
}

func TestSecureCookieBehindProxy(t *testing.T) {
	login := func(c *client, h map[string]string) *http.Cookie {
		w := c.send("POST", "/api/v1/auth/login", map[string]any{"username": "mo", "password": password}, h)
		if w.Code != 200 {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		return w.Result().Cookies()[0]
	}
	h := map[string]string{"X-Forwarded-Proto": "https"}
	// httptest verbindet von 192.0.2.1.
	trusted := newClient(t, config.Config{TrustedProxies: []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}})
	trusted.setup()
	if ck := login(trusted, h); !ck.Secure || !ck.HttpOnly || ck.SameSite != http.SameSiteLaxMode {
		t.Fatalf("%+v", ck)
	}
	untrusted := newClient(t, config.Config{})
	untrusted.setup()
	if login(untrusted, h).Secure {
		t.Fatal("fremde Angabe darf nicht zählen")
	}
}

// Ein Angreifer darf das Limit nicht durch erfundene Adressen umgehen.
func TestForwardedForCannotBypassRateLimit(t *testing.T) {
	for name, cfg := range map[string]config.Config{
		"ohne Proxy": {},
		"mit Proxy":  {TrustedProxies: []netip.Prefix{netip.MustParsePrefix("192.0.2.1/32")}},
	} {
		t.Run(name, func(t *testing.T) {
			c := newClient(t, cfg)
			var last int
			for i := range 7 {
				last = c.send("POST", "/api/v1/auth/login", map[string]any{"username": "mo", "password": "x"},
					map[string]string{"X-Forwarded-For": fmt.Sprintf("203.0.113.%d, 198.51.100.7", i)}).Code
			}
			if last != 429 {
				t.Fatalf("erhalten %d", last)
			}
		})
	}
}

func TestStatic(t *testing.T) {
	c := newClient(t, config.Config{})
	for path, want := range map[string]int{
		"/": 200, "/e/irgendwas/titel": 200, "/_app/immutable/start.js": 200,
		"/_app/fehlt.js": 404, "/api/v1/fehlt": 404, "/healthz": 200, "/readyz": 200, "/../../etc/passwd": 200,
	} {
		w := c.send("GET", path, nil, nil)
		if w.Code != want {
			t.Errorf("%s: %d statt %d", path, w.Code, want)
		}
		if strings.Contains(w.Body.String(), "root:") {
			t.Errorf("%s verlässt das Verzeichnis", path)
		}
	}
	csp := c.send("GET", "/", nil, nil).Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "'sha256-") || strings.Contains(csp, "unsafe") {
		t.Errorf("CSP: %s", csp)
	}
}
