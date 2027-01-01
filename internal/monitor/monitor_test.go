package monitor

import (
	"context"
	"crypto/x509"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"racklore/internal/access"
	"racklore/internal/outbound"
	"racklore/internal/problem"
)

var admin = access.NewViewer("a", access.Grants{Admin: true})

func local(t *testing.T) *outbound.Guard {
	return outbound.NewGuard([]netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")})
}

func TestProbe(t *testing.T) {
	status := http.StatusOK
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) })
	plain, tls := httptest.NewServer(h), httptest.NewTLSServer(h)
	defer plain.Close()
	defer tls.Close()
	closed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	gone := closed.Addr().String()
	closed.Close()

	s := NewService(nil, local(t), slog.New(slog.DiscardHandler))
	host := strings.TrimPrefix(plain.URL, "http://")
	for _, c := range []struct {
		name   string
		config CheckConfig
		status int
		want   string
	}{
		{"http", CheckConfig{Kind: KindHTTP, Target: plain.URL}, 200, ""},
		{"Anmeldung nötig heißt erreichbar", CheckConfig{Kind: KindHTTP, Target: plain.URL}, 401, ""},
		{"Serverfehler", CheckConfig{Kind: KindHTTP, Target: plain.URL}, 503, "http_status"},
		{"unbekanntes Zertifikat", CheckConfig{Kind: KindHTTP, Target: tls.URL}, 200, "certificate"},
		{"Zertifikat übergangen", CheckConfig{Kind: KindHTTP, Target: tls.URL, Insecure: true}, 200, ""},
		{"tcp", CheckConfig{Kind: KindTCP, Target: host}, 200, ""},
		{"tcp zu", CheckConfig{Kind: KindTCP, Target: gone}, 200, "refused"},
	} {
		status = c.status
		if got, _, _ := s.measure(t.Context(), c.config); got != c.want {
			t.Errorf("%s: %q statt %q", c.name, got, c.want)
		}
	}
}

// Ohne Freigabe darf keine Prüfart interne Ziele erreichen, auch nicht über eine Weiterleitung.
func TestProbeIsGuarded(t *testing.T) {
	inner := httptest.NewServer(http.NotFoundHandler())
	defer inner.Close()
	s := NewService(nil, outbound.NewGuard(nil), slog.New(slog.DiscardHandler))
	host := strings.TrimPrefix(inner.URL, "http://")
	for _, c := range []CheckConfig{{Kind: KindHTTP, Target: inner.URL}, {Kind: KindTCP, Target: host}, {Kind: KindPing, Target: "127.0.0.1"},
		{Kind: KindTCP, Target: "169.254.169.254:80"}, {Kind: KindPing, Target: "::1"}} {
		if got, _, _ := s.measure(t.Context(), c); got != "blocked" {
			t.Errorf("%+v: %q", c, got)
		}
	}
	redirect := httptest.NewServer(http.RedirectHandler("http://169.254.169.254/", http.StatusFound))
	defer redirect.Close()
	s = NewService(nil, local(t), slog.New(slog.DiscardHandler))
	// Entweder folgt der Check gar nicht, oder die Sperre greift. Beides ist recht, ein Abruf nicht.
	if got, _, _ := s.measure(t.Context(), CheckConfig{Kind: KindHTTP, Target: redirect.URL}); got != "" && got != "blocked" {
		t.Errorf("Weiterleitung: %q", got)
	}
}

func TestNormalize(t *testing.T) {
	for _, bad := range []CheckConfig{
		{Kind: KindHTTP, Target: "ftp://x", Interval: 60}, {Kind: KindHTTP, Target: "http://a:b@x", Interval: 60}, {Kind: KindHTTP, Target: "file:///etc/passwd", Interval: 60},
		{Kind: KindTCP, Target: "x", Interval: 60}, {Kind: KindTCP, Target: "x:99999", Interval: 60}, {Kind: KindPing, Target: "a b", Interval: 60},
		{Kind: KindPing, Target: "", Interval: 60}, {Kind: KindPing, Target: "x", Interval: 5}, {Kind: "exec", Target: "x", Interval: 60},
	} {
		if err := bad.normalize(); err == nil {
			t.Errorf("%+v wurde angenommen", bad)
		}
	}
	for _, good := range []CheckConfig{{Kind: KindHTTP, Target: "https://nas.lan:5001/x", Interval: 60}, {Kind: KindTCP, Target: "[fd00::1]:22", Interval: 30}, {Kind: KindPing, Target: "10.0.0.1", Interval: 300}} {
		if err := good.normalize(); err != nil {
			t.Errorf("%+v: %v", good, err)
		}
	}
}

type memory struct {
	check   Check
	stale   bool
	events  []string
	hours   map[time.Time]Hour
	outages []Outage
	forgot  int
}

func (m *memory) Check(string) (Check, error) {
	if m.check.Kind == "" {
		return Check{}, problem.ErrNotFound
	}
	return m.check, nil
}
func (m *memory) AddHours(_ string, hours []Hour) error {
	if m.hours == nil {
		m.hours = map[time.Time]Hour{}
	}
	for _, h := range hours {
		x := m.hours[h.At]
		m.hours[h.At] = Hour{At: h.At, Checks: x.Checks + h.Checks, Failed: x.Failed + h.Failed, Up: x.Up + h.Up, Down: x.Down + h.Down}
	}
	return nil
}
func (m *memory) OpenOutage(_ string, o Outage) error { m.outages = append(m.outages, o); return nil }
func (m *memory) CloseOutage(_ string, at time.Time) error {
	if n := len(m.outages); n > 0 && m.outages[n-1].Ended.IsZero() {
		m.outages[n-1].Ended = at
	}
	return nil
}
func (m *memory) ForgetHistory(string) error {
	m.hours, m.outages = nil, nil
	m.forgot++
	return nil
}
func (m *memory) Hours(string, time.Time) ([]Hour, error)     { return nil, nil }
func (m *memory) Outages(string, int) ([]Outage, error)       { return m.outages, nil }
func (m *memory) Measured(time.Time) (map[string]Hour, error) { return nil, nil }
func (m *memory) DeleteHistoryBefore(_, _ time.Time) error    { return nil }

func (m *memory) ViewMonitor(_ context.Context, fn func(Tx) error) error   { return fn(m) }
func (m *memory) UpdateMonitor(_ context.Context, fn func(Tx) error) error { return fn(m) }
func (m *memory) CheckedEntry(string) (Entry, error)                       { return m.check.Entry, nil }
func (m *memory) Checks() ([]Check, error)                                 { return []Check{m.check}, nil }
func (m *memory) SaveCheck(c Check) error                                  { m.check = c; return nil }
func (m *memory) DeleteCheck(string) error                                 { return nil }
func (m *memory) DueChecks(now time.Time, _ int) ([]Check, error) {
	if m.check.NextAt.After(now) {
		return nil, nil
	}
	return []Check{m.check}, nil
}
func (m *memory) RecordCheck(c Check, _ time.Time) (bool, error) {
	if !m.stale {
		m.check = c
	}
	return !m.stale, nil
}
func (m *memory) Audit(_, action, _ string, _ map[string]any) error {
	m.events = append(m.events, action)
	return nil
}

func TestStates(t *testing.T) {
	m := &memory{}
	s := NewService(m, outbound.NewGuard(nil), slog.New(slog.DiscardHandler))
	now := time.Unix(1_000_000, 0)
	s.now = func() time.Time { return now }
	var result error
	s.probe = func(context.Context, CheckConfig) (*x509.Certificate, error) { return nil, result }
	if err := s.Save(t.Context(), admin, "x", CheckConfig{Kind: KindPing, Target: "nas", Interval: 300, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	step := func(err error, want string) {
		t.Helper()
		result = err
		if err := s.runDue(t.Context()); err != nil {
			t.Fatal(err)
		}
		if m.check.State != want {
			t.Fatalf("%s statt %s", m.check.State, want)
		}
		now = now.Add(5 * time.Minute)
	}
	down := probeError("http_status")
	step(nil, StateUp)
	step(down, StateUp) // ein Aussetzer
	step(nil, StateUp)
	step(down, StateUp)
	step(down, StateDown)
	step(down, StateDown)
	step(nil, StateUp)
	if got := strings.Join(m.events, " "); got != "check.save check.down check.up" {
		t.Errorf("Meldungen: %s", got)
	}

	// Wurde das Ziel während der Prüfung geändert, zählt das alte Ergebnis nicht.
	m.stale, m.events = true, nil
	step(down, StateUp)
	step(down, StateUp)
	if len(m.events) > 0 {
		t.Errorf("%v", m.events)
	}
}

func TestOnlyAdmins(t *testing.T) {
	m := &memory{check: Check{Entry: Entry{ScopeID: "s"}, CheckConfig: CheckConfig{Target: "geheim"}}}
	s := NewService(m, outbound.NewGuard(nil), slog.New(slog.DiscardHandler))
	nobody := access.Viewer{}
	c := CheckConfig{Kind: KindPing, Target: "x", Interval: 60}
	_, _, tried := s.Try(t.Context(), nobody, c)
	for _, err := range []error{s.Save(t.Context(), nobody, "x", c), s.Delete(t.Context(), nobody, "x"), tried} {
		if !errors.Is(err, problem.ErrForbidden) {
			t.Errorf("%v", err)
		}
	}
	if list, err := s.List(t.Context(), nobody); err != nil || len(list) != 0 {
		t.Errorf("%v %v", list, err)
	}
}
