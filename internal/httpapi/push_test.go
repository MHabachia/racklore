package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"racklore/internal/config"
	"racklore/internal/notify"
)

type pushed struct {
	path   string
	header http.Header
	body   map[string]any
}

func pushServer(t *testing.T, status *atomic.Int32) (string, chan pushed) {
	calls := make(chan pushed, 20)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		var body map[string]any
		if err != nil || json.Unmarshal(raw, &body) != nil {
			t.Errorf("%s %v", raw, err)
		}
		w.WriteHeader(int(status.Load()))
		calls <- pushed{r.URL.Path, r.Header, body}
	}))
	t.Cleanup(srv.Close)
	return srv.URL, calls
}

func next(t *testing.T, calls chan pushed) pushed {
	t.Helper()
	select {
	case p := <-calls:
		return p
	case <-time.After(5 * time.Second):
		t.Fatal("keine meldung")
		return pushed{}
	}
}

func pushClient(t *testing.T) *client {
	c := newClient(t, config.Config{BaseURL: "https://wiki.example.org", OutboundAllow: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}})
	c.setup()
	return c
}

func channel(kind, url string, extra map[string]any) map[string]any {
	h := map[string]any{"name": kind, "url": url, "events": []string{}, "active": true, "kind": kind}
	for k, v := range extra {
		h[k] = v
	}
	return h
}

func TestPushChannels(t *testing.T) {
	var status atomic.Int32
	status.Store(200)
	base, calls := pushServer(t, &status)
	c := pushClient(t)
	const token = "tk_geheim"

	for _, tt := range []struct {
		name string
		body map[string]any
	}{
		{"ntfy ohne Thema", channel("ntfy", base, nil)},
		{"ntfy mit zwei Teilen", channel("ntfy", base+"/a/b", nil)},
		{"Token in der Adresse", channel("gotify", base+"?token=x", map[string]any{"token": token})},
		{"Gotify ohne Token", channel("gotify", base, nil)},
		{"Umbruch im Token", channel("ntfy", base+"/thema", map[string]any{"token": "a\nb"})},
		{"unbekannte Art", channel("fax", base, nil)},
	} {
		if w := c.send("POST", "/api/v1/webhooks", tt.body, nil); w.Code != 422 {
			t.Errorf("%s: %d", tt.name, w.Code)
		}
	}

	ntfy := c.do("POST", "/webhooks", channel("ntfy", base+"/thema", map[string]any{"token": token, "lang": "en"}), 201)
	gotify := c.do("POST", "/webhooks", channel("gotify", base+"/push/", map[string]any{"token": token}), 201)
	if ntfy["hasToken"] != true || ntfy["secret"] != nil {
		t.Fatalf("%v", ntfy)
	}
	for _, path := range []string{"/webhooks", "/audit"} {
		if body := c.send("GET", "/api/v1"+path, nil, nil).Body.String(); strings.Contains(body, token) {
			t.Fatalf("%s verrät das Token", path)
		}
	}

	c.do("POST", fmt.Sprint("/webhooks/", ntfy["id"], "/ping"), nil, 200)
	got := next(t, calls)
	if got.path != "/" || got.header.Get("Authorization") != "Bearer "+token || got.body["topic"] != "thema" || got.body["title"] != "Test message from Racklore" ||
		got.header.Get("X-Racklore-Signature") != "" {
		t.Fatalf("%+v", got)
	}
	c.do("POST", fmt.Sprint("/webhooks/", gotify["id"], "/ping"), nil, 200)
	if got = next(t, calls); got.path != "/push/message" || got.header.Get("X-Gotify-Key") != token || got.body["title"] != "Testmeldung von Racklore" {
		t.Fatalf("%+v", got)
	}

	// Ein gespeichertes Token bleibt beim Ändern erhalten, geht aber nie an einen anderen Server.
	path := fmt.Sprint("/webhooks/", ntfy["id"])
	if kept := c.do("PUT", path, channel("ntfy", base+"/neu", nil), 200); kept["hasToken"] != true || kept["lang"] != "en" {
		t.Fatalf("%v", kept)
	}
	c.do("PUT", path, channel("ntfy", "https://boese.example/neu", nil), 422)
	c.do("PUT", path, channel("ntfy", strings.Replace(base, "http://", "https://", 1)+"/neu", nil), 422)
	if gone := c.do("PUT", path, channel("ntfy", base+"/neu", map[string]any{"token": ""}), 200); gone["hasToken"] != false {
		t.Fatalf("%v", gone)
	}
	if same := c.do("PUT", path, channel("webhook", base+"/neu", nil), 200); same["kind"] != "ntfy" {
		t.Fatalf("die Art steht fest: %v", same)
	}
}

func TestPushMessages(t *testing.T) {
	var status atomic.Int32
	status.Store(200)
	base, calls := pushServer(t, &status)
	c := pushClient(t)
	hook := c.do("POST", "/webhooks", channel("ntfy", base+"/thema", map[string]any{"events": []string{"entry.create", "backup.failed"}}), 201)["id"]
	run := func() func() {
		ctx, stop := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() { c.hooks.Run(ctx, 10*time.Millisecond); close(done) }()
		return func() { // erst anhalten, wenn die Zustellung vermerkt ist, sonst käme sie noch einmal
			for range 500 {
				if !strings.Contains(c.send("GET", fmt.Sprint("/api/v1/webhooks/", hook, "/deliveries"), nil, nil).Body.String(), "pending") {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			stop()
			<-done
		}
	}

	// Gleichzeitig Fälliges kommt als eine Nachricht.
	for i := range 3 {
		c.do("POST", "/entries", entry(map[string]any{"title": fmt.Sprint("vm-", i)}), 201)
	}
	stop := run()
	got := next(t, calls)
	stop()
	if text := fmt.Sprint(got.body["message"]); got.body["title"] != "Racklore: 3 Meldungen" || !strings.Contains(text, "vm-0: Eintrag angelegt") || !strings.Contains(text, "vm-2") {
		t.Fatalf("%v", got.body)
	}
	if len(calls) != 0 {
		t.Fatal("nur eine Nachricht erwartet")
	}

	id := c.do("POST", "/entries", entry(map[string]any{"title": "einzeln"}), 201)["id"]
	stop = run()
	got = next(t, calls)
	stop()
	if got.body["title"] != "einzeln: Eintrag angelegt" || got.body["click"] != fmt.Sprint("https://wiki.example.org/e/", id) || got.body["priority"] != 3.0 {
		t.Fatalf("%v", got.body)
	}

	if err := c.hooks.Announce(t.Context(), notify.BackupFailed, "space"); err != nil {
		t.Fatal(err)
	}
	stop = run()
	got = next(t, calls)
	stop()
	if got.body["title"] != "Backup gescheitert" || got.body["priority"] != 4.0 || !strings.Contains(fmt.Sprint(got.body["message"]), "Speicherplatz") {
		t.Fatalf("%v", got.body)
	}
}

func TestBackupsAPI(t *testing.T) {
	c := newClient(t, config.Config{})
	c.setup()
	guest := c.as("gast", c.do("POST", "/roles", map[string]any{"name": "gast"}, 201)["id"].(string))
	guest.do("GET", "/backups", nil, 403)
	guest.do("POST", "/backups", nil, 403)

	if s := c.do("GET", "/backups", nil, 200); len(s["backups"].([]any)) != 0 || s["keep"] != 7.0 || s["error"] != "" {
		t.Fatalf("%v", s)
	}
	c.do("POST", "/backups", nil, 202)
	for range 500 {
		if s := c.do("GET", "/backups", nil, 200); s["running"] == false && len(s["backups"].([]any)) == 1 && s["triedAt"] != nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("keine sicherung entstanden")
}
