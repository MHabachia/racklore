package httpapi_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"racklore/internal/config"
)

func TestAbout(t *testing.T) {
	calls := 0
	github := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		io.WriteString(w, `[{"tag_name":"v0.1.0-beta.9","prerelease":true,"published_at":"2026-12-31T16:28:38Z"},{"tag_name":"v0.1.0-beta.12","prerelease":true,"published_at":"2027-01-02T10:00:00Z"}]`)
	}))
	defer github.Close()
	c := newClient(t, config.Config{OutboundAllow: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}})
	c.updates.Feed = github.URL
	c.do("GET", "/about", nil, 401)
	c.setup()

	about := func() map[string]any {
		c.Helper()
		a := c.do("GET", "/about", nil, 200)
		if a["version"] != "v0.1.0-beta.11" {
			c.Errorf("version: %v", a)
		}
		return a["updates"].(map[string]any)
	}
	if u := about(); u["auto"] != false || u["checkedAt"] != nil || u["newer"] != nil || u["error"] != "" || calls != 0 {
		t.Errorf("ab werk: %v, %d abfragen", u, calls)
	}
	for range 2 { // die zweite Suche nutzt das Ergebnis der ersten
		u := c.do("POST", "/updates/check", nil, 200)
		if newer, _ := u["newer"].(map[string]any); newer["version"] != "v0.1.0-beta.12" || newer["publishedAt"] != "2027-01-02T10:00:00Z" || calls != 1 {
			t.Errorf("suche: %v, %d abfragen", u, calls)
		}
	}
	if u := c.do("PUT", "/updates", map[string]any{"auto": true}, 200); u["auto"] != true || u["newer"] == nil {
		t.Errorf("schalter: %v", u)
	}
	if u := about(); u["auto"] != true || u["checkedAt"] == nil || u["newer"] == nil {
		t.Errorf("gespeichert: %v", u)
	}

	eve := c.as("eve", c.do("POST", "/roles", map[string]any{"name": "Familie"}, 201)["id"].(string))
	if a := eve.do("GET", "/about", nil, 200); a["version"] != "v0.1.0-beta.11" || a["updates"] != nil {
		t.Errorf("benutzer: %v", a)
	}
	eve.do("POST", "/updates/check", nil, 403)
	eve.do("PUT", "/updates", map[string]any{"auto": false}, 403)
	if about()["auto"] != true || calls != 1 {
		t.Errorf("ohne recht geändert, %d abfragen", calls)
	}
}
