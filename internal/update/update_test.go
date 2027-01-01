package update

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"racklore/internal/outbound"
)

func TestCompare(t *testing.T) {
	// Aufsteigend, die Vorabversionen stehen so in der Beschreibung von SemVer.
	order := []string{"v0.1.0-beta.9", "0.1.0-beta.10", "v0.1.0-beta.11", "v0.1.0", "0.1.1", "0.2.0", "0.10.0", "1.0.0-alpha", "1.0.0-alpha.1", "1.0.0-alpha.beta",
		"1.0.0-beta", "1.0.0-beta.2", "1.0.0-beta.11", "1.0.0-rc.1", "1.0.0", "1.0.99999999999999999999999"}
	for i, a := range order {
		for j, b := range order {
			x, ok := parse(a)
			y, valid := parse(b)
			want := max(-1, min(1, i-j))
			if !ok || !valid || x.compare(y) != want {
				t.Errorf("%s gegen %s: %d", a, b, x.compare(y))
			}
		}
	}
	for _, bad := range []string{"", "dev", "test", "v1", "1.0", "01.0.0", "1.0.0-", "1.0.0-a..b", "1.0.0/../x", "1.0.0\n", "1.0.0-" + strings.Repeat("a", 60)} {
		if _, ok := parse(bad); ok {
			t.Errorf("angenommen: %q", bad)
		}
	}
}

type memory struct {
	mu    sync.Mutex
	value string
}

func (m *memory) ReadSetting(context.Context, string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.value, nil
}

func (m *memory) WriteSetting(_ context.Context, _, value string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.value = value
	return nil
}

type github struct {
	*Service
	calls  int
	status int
	body   string
	now    time.Time
}

func fake(t *testing.T, version string) *github {
	g := &github{status: 200, now: time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.calls++
		if r.UserAgent() != "racklore" || strings.Contains(r.URL.String(), "beta") {
			t.Errorf("anfrage verrät zu viel: %s %s", r.UserAgent(), r.URL)
		}
		w.WriteHeader(g.status)
		io.WriteString(w, g.body)
	}))
	t.Cleanup(server.Close)
	g.Service = NewService(&memory{}, outbound.NewGuard([]netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}), version, slog.New(slog.DiscardHandler))
	g.Feed, g.Now = server.URL, func() time.Time { return g.now }
	return g
}

func (g *github) search(t *testing.T) Status {
	t.Helper()
	g.now = g.now.Add(pause)
	st, err := g.check(t.Context(), pause)
	if err != nil {
		t.Fatal(err)
	}
	return g.Service.status(st)
}

// So stand die Liste am 2026-12-31 bei GitHub: nicht nach Version sortiert.
const mixed = `[{"tag_name":"v0.1.0-beta.9","prerelease":true,"published_at":"2026-12-31T16:28:38Z"},{"tag_name":"v0.1.0-beta.11","prerelease":true,"published_at":"2026-12-31T22:43:39Z"},
	{"tag_name":"v0.1.0-beta.10","prerelease":true,"published_at":"2026-12-31T18:01:30Z"},{"tag_name":"v9.0.0","draft":true,"published_at":null},{"tag_name":"https://example.org/9.9.9"}]`

func TestNewer(t *testing.T) {
	stable := strings.Replace(mixed, `{"tag_name":"v9.0.0","draft":true,`, `{"tag_name":"v0.1.0",`, 1)
	for _, tt := range []struct{ version, list, want string }{
		{"v0.1.0-beta.9", mixed, "v0.1.0-beta.11"},
		{"v0.1.0-beta.11", mixed, ""},
		{"v0.1.0-beta.12", mixed, ""},
		{"v0.1.0-beta.11", stable, "v0.1.0"}, // von der Beta zur fertigen Version
		{"v0.0.9", mixed, ""},                // fertige Version: keine Beta anbieten
		{"v0.0.9", stable, "v0.1.0"},
	} {
		g := fake(t, tt.version)
		g.body = tt.list
		st := g.search(t)
		got := ""
		if st.Newer != nil {
			got = st.Newer.Version
		}
		if got != tt.want || st.Error != "" || st.CheckedAt.IsZero() {
			t.Errorf("%s: %q statt %q, %+v", tt.version, got, tt.want, st)
		}
	}
}

func TestFailures(t *testing.T) {
	g := fake(t, "v0.1.0-beta.9")
	g.body = mixed
	g.search(t)
	for _, tt := range []struct {
		status     int
		body, want string
	}{
		{403, "", "rate_limited"}, {429, "", "rate_limited"}, {500, "", "http_status"}, {302, "", "http_status"},
		{200, "<html>", "format"}, {200, "[]", "format"}, {200, `{"message":"x"}`, "format"}, {200, `[{"tag_name":"neu"}]`, "format"},
	} {
		g.status, g.body = tt.status, tt.body
		// Ein Fehlschlag löscht nicht, was schon bekannt ist.
		if st := g.search(t); st.Error != tt.want || st.Newer == nil {
			t.Errorf("%d %q: %+v", tt.status, tt.body, st)
		}
	}
	g.status, g.body = 200, mixed
	if st := g.search(t); st.Error != "" {
		t.Errorf("fehler bleibt stehen: %+v", st)
	}
	g.Feed = "http://10.0.0.1/"
	if st := g.search(t); st.Error != "blocked" {
		t.Errorf("internes netz: %+v", st)
	}

	own := fake(t, "dev")
	if st := own.search(t); st.Error != "unversioned" || own.calls != 0 {
		t.Errorf("selbst gebaut: %+v, %d abfragen", st, own.calls)
	}
}

func TestPauseAndDaily(t *testing.T) {
	g := fake(t, "v0.1.0-beta.9")
	g.body = mixed
	daily := func(want int, what string) {
		t.Helper()
		if err := g.Daily(t.Context()); err != nil || g.calls != want {
			t.Errorf("%s: %d abfragen statt %d, %v", what, g.calls, want, err)
		}
	}
	daily(0, "ab werk aus")
	auto := func(on bool) {
		if _, err := g.change(t.Context(), func(st *state) { st.Auto = on }); err != nil {
			t.Fatal(err)
		}
	}
	auto(true)
	daily(1, "eingeschaltet")
	g.now = g.now.Add(23 * time.Hour)
	daily(1, "am selben tag")
	g.now = g.now.Add(time.Hour)
	daily(2, "am nächsten tag")

	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() { g.check(t.Context(), pause) })
	}
	wg.Wait()
	if g.calls != 2 {
		t.Errorf("trotz pause: %d abfragen", g.calls)
	}
	g.now = g.now.Add(-48 * time.Hour)
	daily(3, "uhr zurückgestellt")
	auto(false)
	g.now = g.now.Add(48 * time.Hour)
	daily(3, "ausgeschaltet")

	stopped, cancel := context.WithCancel(t.Context())
	cancel()
	before := g.store.(*memory).value
	if _, err := g.check(stopped, pause); err == nil || g.store.(*memory).value != before {
		t.Errorf("abgebrochene suche zählt: %v", err)
	}
}
