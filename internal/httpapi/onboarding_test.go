package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"racklore/internal/config"
)

// Jeder Haken entsteht erst, wenn der Schritt wirklich erledigt ist, und verschwindet, wenn es nicht mehr stimmt.
func TestGettingStarted(t *testing.T) {
	docker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/version":
			w.Write([]byte(`{"Version":"29.1.0"}`))
		case "/networks", "/containers/json":
			w.Write([]byte(`[]`))
		default:
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	defer docker.Close()

	c := newClient(t, config.Config{OutboundAllow: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}})
	c.setup()
	expect := func(step string, want ...string) {
		t.Helper()
		got := c.do("GET", "/getting-started", nil, 200)
		on := map[string]bool{}
		for _, k := range want {
			on[k] = true
		}
		for _, k := range []string{"shown", "source", "entries", "network", "backup", "channel"} {
			if got[k] != on[k] {
				t.Errorf("%s: %s ist %v, erwartet %v", step, k, got[k], on[k])
			}
		}
	}
	eventually := func(field string) {
		t.Helper()
		for deadline := time.Now().Add(10 * time.Second); c.do("GET", "/getting-started", nil, 200)[field] != true; time.Sleep(20 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("%s wurde nicht erledigt", field)
			}
		}
	}

	expect("frisch eingerichtet", "shown")
	if allow := c.do("GET", "/getting-started", nil, 200)["outboundAllow"].([]any); len(allow) != 1 || allow[0] != "127.0.0.0/8" {
		t.Fatalf("%v", allow)
	}

	c.do("POST", "/entries", entry(map[string]any{"typeId": "network", "title": "Ohne Bereich"}), 201)
	expect("netz ohne adressbereich", "shown")
	lan := c.do("POST", "/entries", entry(map[string]any{"typeId": "network", "title": "LAN", "fields": map[string]string{"cidr": "10.0.0.0/24"}}), 201)["id"].(string)
	expect("netz mit adressbereich", "shown", "network")
	c.do("DELETE", "/nodes/"+lan, nil, 204)
	expect("netz im papierkorb", "shown")
	c.do("POST", "/entries", entry(nil), 201)
	expect("erster eintrag", "shown", "entries")

	source := c.do("POST", "/sources", map[string]any{"kind": "docker", "name": "Docker", "urls": []string{docker.URL}, "fingerprints": []string{}, "address": "10.0.0.5", "interval": 0}, 201)["id"].(string)
	expect("quelle noch nicht gelesen", "shown", "entries")
	c.do("POST", "/sources/"+source+"/scan", nil, 202)
	eventually("source")

	hook := map[string]any{"name": "Handy", "url": "https://ntfy.example.org/thema", "events": []string{}, "active": false, "kind": "ntfy", "lang": "de"}
	id := c.do("POST", "/webhooks", hook, 201)["id"].(string)
	expect("ziel ausgeschaltet", "shown", "entries", "source")
	hook["active"] = true
	c.do("PUT", "/webhooks/"+id, hook, 200)
	expect("ziel aktiv", "shown", "entries", "source", "channel")

	c.do("POST", "/backups", nil, 202)
	eventually("backup")

	c.do("PUT", "/getting-started", map[string]any{"shown": false}, 204)
	expect("ausgeblendet", "entries", "source", "channel", "backup")
	c.do("PUT", "/getting-started", map[string]any{"shown": true}, 204)
	expect("zurückgeholt", "shown", "entries", "source", "channel", "backup")
}

// Welche Netze freigegeben sind, geht nur Administratoren etwas an.
func TestGettingStartedAccess(t *testing.T) {
	c := newClient(t, config.Config{})
	c.do("GET", "/getting-started", nil, 401)
	c.setup()
	role := c.do("POST", "/roles", map[string]any{"name": "Familie"}, 201)["id"].(string)
	eve := c.as("eve", role)
	eve.do("GET", "/getting-started", nil, 403)
	eve.do("PUT", "/getting-started", map[string]any{"shown": false}, 403)
	if c.do("GET", "/getting-started", nil, 200)["shown"] != true {
		t.Fatal("ausgeblendet ohne Recht dazu")
	}
}
