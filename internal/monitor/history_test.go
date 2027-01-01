package monitor

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"racklore/internal/outbound"
)

type clock struct {
	*testing.T
	m    *memory
	s    *Service
	now  time.Time
	err  error
	cert *x509.Certificate
}

func newClock(t *testing.T, start time.Time, interval int) *clock {
	c := &clock{T: t, m: &memory{}, now: start}
	c.s = NewService(c.m, outbound.NewGuard(nil), slog.New(slog.DiscardHandler))
	c.s.now = func() time.Time { return c.now }
	c.s.probe = func(context.Context, CheckConfig) (*x509.Certificate, error) { return c.cert, c.err }
	c.save(CheckConfig{Kind: KindPing, Target: "nas", Interval: interval, Enabled: true})
	return c
}

func (c *clock) save(config CheckConfig) {
	c.Helper()
	if err := c.s.Save(c.Context(), admin, "x", config); err != nil {
		c.Fatal(err)
	}
}

// at prüft zu einem Zeitpunkt nach dem Start; ok sagt, ob das Ziel antwortet.
func (c *clock) at(when time.Time, ok bool) {
	c.Helper()
	c.now, c.err = when, nil
	if !ok {
		c.err = probeError("http_status")
	}
	c.m.check.NextAt = when
	if err := c.s.runDue(c.Context()); err != nil {
		c.Fatal(err)
	}
}

func (c *clock) want(hour time.Time, up, down time.Duration) {
	c.Helper()
	if h := c.m.hours[hour]; h.Up != up || h.Down != down {
		c.Errorf("%s: %s erreichbar, %s nicht; erwartet %s und %s", hour.Format(time.DateTime), h.Up, h.Down, up, down)
	}
}

// Ein Ausfall über Mitternacht verteilt sich auf beide Tage und beginnt beim ersten Fehlschlag.
func TestOutageAcrossMidnight(t *testing.T) {
	day := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	h := func(hour, minute int) time.Time {
		return day.Add(time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute)
	}
	c := newClock(t, h(23, 0), 600)
	c.at(h(23, 0), true)
	c.at(h(23, 10), true)
	c.at(h(23, 20), false)
	c.at(h(23, 30), true) // einzelner Aussetzer zählt nicht
	c.at(h(23, 40), false)
	c.at(h(23, 50), false)
	c.at(h(24, 5), false)
	c.at(h(24, 15), true)
	c.at(h(24, 25), true)
	c.want(h(23, 0), 40*time.Minute, 20*time.Minute)
	c.want(h(24, 0), 10*time.Minute, 15*time.Minute)
	if len(c.m.outages) != 1 || !c.m.outages[0].Began.Equal(h(23, 40)) || !c.m.outages[0].Ended.Equal(h(24, 15)) || c.m.outages[0].Reason != "http_status" {
		t.Errorf("%+v", c.m.outages)
	}
	if got := c.m.hours[h(23, 0)]; got.Checks != 6 || got.Failed != 3 {
		t.Errorf("%+v", got)
	}
}

// Lief Racklore nicht, gilt die Zeit als nicht gemessen. Ein Ausfall von vorher dauert an.
func TestGapsAreNotMeasured(t *testing.T) {
	start := time.Date(2026, 12, 31, 8, 0, 0, 0, time.UTC)
	c := newClock(t, start, 300)
	c.at(start, false)
	c.at(start.Add(5*time.Minute), false)
	c.at(start.Add(26*time.Hour), false)
	c.at(start.Add(26*time.Hour+5*time.Minute), true)
	c.want(start, 0, 5*time.Minute)
	c.want(start.Add(26*time.Hour), 0, 5*time.Minute)
	if len(c.m.hours) != 2 || len(c.m.outages) != 1 {
		t.Errorf("%v %v", c.m.hours, c.m.outages)
	}

	// Fehlschlag vor und nach der Lücke: Der Ausfall beginnt erst mit der Bestätigung.
	c.at(start.Add(30*time.Hour), false)
	c.at(start.Add(60*time.Hour), false)
	if last := c.m.outages[len(c.m.outages)-1]; !last.Began.Equal(start.Add(60 * time.Hour)) {
		t.Errorf("%+v", last)
	}
}

func TestLongIntervalsFillEveryHour(t *testing.T) {
	start := time.Date(2026, 12, 31, 8, 30, 0, 0, time.UTC)
	c := newClock(t, start, 86_400)
	c.at(start, true)
	c.at(start.Add(24*time.Hour), true)
	var sum time.Duration
	for _, h := range c.m.hours {
		sum += h.Up
	}
	if len(c.m.hours) != 25 || sum != 24*time.Hour {
		t.Errorf("%d Stunden, %s", len(c.m.hours), sum)
	}
}

func TestSaveKeepsOrForgetsHistory(t *testing.T) {
	start := time.Date(2026, 12, 31, 8, 0, 0, 0, time.UTC)
	c := newClock(t, start, 300)
	c.at(start, false)
	c.at(start.Add(5*time.Minute), false)
	forgot := c.m.forgot
	c.save(CheckConfig{Kind: KindPing, Target: "nas", Interval: 60, Enabled: true})
	if c.m.forgot != forgot || len(c.m.outages) != 1 || c.m.outages[0].Ended.IsZero() {
		t.Errorf("Abstand geändert: %+v", c.m)
	}
	c.save(CheckConfig{Kind: KindPing, Target: "nas2", Interval: 60, Enabled: true})
	if c.m.forgot != forgot+1 || len(c.m.hours) != 0 {
		t.Errorf("Ziel geändert: %+v", c.m)
	}
}

func issue(t *testing.T, from, to time.Time) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: from, NotAfter: to, IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}}
	raw, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{raw}, PrivateKey: key}
}

// Das Ablaufdatum kommt auch von Zertifikaten, denen die Prüfung nicht traut oder die abgelaufen sind.
func TestProbeReadsCertificate(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	for name, end := range map[string]time.Time{"gültig": now.Add(90 * 24 * time.Hour), "abgelaufen": now.Add(-time.Hour)} {
		srv := httptest.NewUnstartedServer(http.NotFoundHandler())
		srv.Config.ErrorLog = slog.NewLogLogger(slog.DiscardHandler, slog.LevelInfo)
		srv.TLS = &tls.Config{Certificates: []tls.Certificate{issue(t, now.Add(-48*time.Hour), end)}}
		srv.StartTLS()
		s := NewService(nil, local(t), slog.New(slog.DiscardHandler))
		for insecure, want := range map[bool]string{false: "certificate", true: "http_status"} {
			reason, _, cert := s.measure(t.Context(), CheckConfig{Kind: KindHTTP, Target: srv.URL, Insecure: insecure})
			if reason != want || cert == nil || !cert.NotAfter.Equal(end) {
				t.Errorf("%s, ungeprüft=%v: %q %v", name, insecure, reason, cert)
			}
		}
		srv.Close()
	}
	plain := httptest.NewServer(http.NotFoundHandler())
	defer plain.Close()
	if _, _, cert := NewService(nil, local(t), slog.New(slog.DiscardHandler)).measure(t.Context(), CheckConfig{Kind: KindHTTP, Target: plain.URL}); cert != nil {
		t.Error("ohne TLS kein Zertifikat")
	}
}

func TestCertificateWarnings(t *testing.T) {
	start := time.Date(2026, 12, 31, 8, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	warnings := func(m *memory) int { return strings.Count(strings.Join(m.events, " "), "check.certificate") }
	c := newClock(t, start, 300)
	step := func(after time.Duration, want int) {
		t.Helper()
		c.at(start.Add(after), true)
		if got := warnings(c.m); got != want {
			t.Fatalf("nach %s: %d Warnungen statt %d", after, got, want)
		}
	}
	c.cert = &x509.Certificate{NotBefore: start, NotAfter: start.Add(90 * day)}
	step(0, 0)
	step(75*day, 0)
	step(76*day, 1)
	step(77*day, 1) // nur einmal
	c.cert = nil    // Verbindung kam nicht zustande: die alten Daten gelten weiter
	step(78*day, 1)
	c.cert = &x509.Certificate{NotBefore: start.Add(78 * day), NotAfter: start.Add(168 * day)}
	step(79*day, 1)
	step(160*day, 2)

	// Zertifikate, die nur Stunden gelten, dürfen nicht dauernd warnen.
	c = newClock(t, start, 300)
	c.cert = &x509.Certificate{NotBefore: start, NotAfter: start.Add(12 * time.Hour)}
	step(0, 0)
	step(8*time.Hour, 0)
	step(11*time.Hour, 1)
}
