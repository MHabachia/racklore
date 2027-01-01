// Package monitor prüft, ob Dienste erreichbar sind. Ziele legen nur Administratoren fest; angewählt wird
// ausschließlich über outbound, damit sich niemand durch das interne Netz tasten kann.
package monitor

import (
	"context"
	"crypto/x509"
	"errors"
	"log/slog"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"racklore/internal/access"
	"racklore/internal/outbound"
	"racklore/internal/problem"
)

const (
	KindHTTP = "http"
	KindTCP  = "tcp"
	KindPing = "ping"

	StateUnknown = "unknown"
	StateUp      = "up"
	StateDown    = "down"

	MinInterval = 30
	MaxInterval = 86_400

	timeout   = 10 * time.Second
	batch     = 64
	parallel  = 16
	failsDown = 2 // ein einzelner Aussetzer gilt noch nicht als Ausfall
)

// CheckConfig ist der Teil, den ein Administrator einträgt.
type CheckConfig struct {
	Kind     string `json:"kind" enum:"http,tcp,ping"`
	Target   string `json:"target" maxLength:"2000" doc:"http: Adresse; tcp: Name:Port; ping: Name oder IP"`
	Interval int    `json:"interval" minimum:"30" maximum:"86400" doc:"Sekunden"`
	Insecure bool   `json:"insecure" doc:"Zertifikat nicht prüfen, etwa bei selbst signierten"`
	Enabled  bool   `json:"enabled"`
}

type Result struct {
	State     string
	Since     time.Time
	CheckedAt time.Time // Nullwert: noch nie
	LatencyMS int64
	Error     string
	Fails     int
}

type Entry struct {
	ID, Title, Slug, TypeID, Status, ScopeID string
}

type Check struct {
	Entry Entry
	CheckConfig
	Result
	NextAt time.Time

	// Nullwerte: kein Zertifikat gesehen
	CertExpires time.Time
	CertWarnAt  time.Time // ab dann wird gewarnt
	CertWarned  time.Time // Ablauf, vor dem schon gewarnt wurde

	Uptime *float64 // letzte 30 Tage, nur in List
}

type Tx interface {
	// CheckedEntry liefert problem.ErrNotFound, wenn es keinen solchen Eintrag gibt.
	CheckedEntry(id string) (Entry, error)
	// Checks liefert alle Prüfungen nicht gelöschter Einträge.
	Checks() ([]Check, error)
	Check(nodeID string) (Check, error)
	DueChecks(now time.Time, limit int) ([]Check, error)
	SaveCheck(c Check) error
	DeleteCheck(nodeID string) error
	// RecordCheck speichert nur, wenn der Check seit dem Laden unverändert ist. due ist sein bisheriger Termin.
	RecordCheck(c Check, due time.Time) (ok bool, err error)
	// AddHours zählt zu vorhandenen Stunden hinzu.
	AddHours(nodeID string, hours []Hour) error
	OpenOutage(nodeID string, o Outage) error
	CloseOutage(nodeID string, at time.Time) error
	// ForgetHistory entfernt Verlauf und Zertifikatsdaten, nicht den Check.
	ForgetHistory(nodeID string) error
	Hours(nodeID string, from time.Time) ([]Hour, error)
	Outages(nodeID string, limit int) ([]Outage, error)
	// Measured summiert die gemessene Zeit je Eintrag.
	Measured(from time.Time) (map[string]Hour, error)
	DeleteHistoryBefore(hours, outages time.Time) error
	Audit(userID, action, subject string, detail map[string]any) error
}

type Store interface {
	ViewMonitor(ctx context.Context, fn func(Tx) error) error
	UpdateMonitor(ctx context.Context, fn func(Tx) error) error
}

type Service struct {
	store Store
	probe func(context.Context, CheckConfig) (*x509.Certificate, error)
	log   *slog.Logger
	now   func() time.Time
}

func NewService(s Store, guard *outbound.Guard, log *slog.Logger) *Service {
	return &Service{store: s, probe: newProber(guard).probe, log: log, now: time.Now}
}

// List liefert den Stand aller lesbaren Einträge. Ziele und Einstellungen sehen nur Administratoren.
func (s *Service) List(ctx context.Context, v access.Viewer) (out []Check, err error) {
	out = []Check{}
	err = s.store.ViewMonitor(ctx, func(tx Tx) error {
		all, err := tx.Checks()
		if err != nil {
			return err
		}
		times, err := tx.Measured(s.now().Add(-listed).Truncate(time.Hour))
		for _, c := range all {
			if !v.Can(c.Entry.ScopeID, access.Read) {
				continue
			}
			if !v.IsAdmin() {
				c.Target = ""
			}
			t := times[c.Entry.ID]
			c.Uptime = share(t.Up, t.Down)
			out = append(out, c)
		}
		return err
	})
	return out, err
}

func (s *Service) Save(ctx context.Context, v access.Viewer, nodeID string, c CheckConfig) error {
	if !v.IsAdmin() {
		return problem.ErrForbidden
	}
	if err := c.normalize(); err != nil {
		return err
	}
	return s.store.UpdateMonitor(ctx, func(tx Tx) error {
		e, err := tx.CheckedEntry(nodeID)
		if err != nil {
			return err
		}
		old, err := tx.Check(nodeID)
		if err != nil && !errors.Is(err, problem.ErrNotFound) {
			return err
		}
		now := s.now()
		if old.Kind != c.Kind || old.Target != c.Target {
			err = tx.ForgetHistory(nodeID) // gehört zu einem anderen Ziel
		} else {
			err = tx.CloseOutage(nodeID, now) // der Zustand beginnt neu
		}
		if err != nil {
			return err
		}
		if err := tx.SaveCheck(Check{Entry: e, CheckConfig: c, Result: Result{State: StateUnknown, Since: now}, NextAt: now}); err != nil {
			return err
		}
		// Das Ziel bleibt draußen: Adressen können Zugangsparameter enthalten.
		return tx.Audit(v.UserID(), "check.save", nodeID, map[string]any{"kind": c.Kind, "enabled": c.Enabled})
	})
}

func (s *Service) Delete(ctx context.Context, v access.Viewer, nodeID string) error {
	if !v.IsAdmin() {
		return problem.ErrForbidden
	}
	return s.store.UpdateMonitor(ctx, func(tx Tx) error {
		if err := tx.DeleteCheck(nodeID); err != nil {
			return err
		}
		return tx.Audit(v.UserID(), "check.delete", nodeID, nil)
	})
}

// Try prüft einmal, ohne etwas zu speichern. Leer bedeutet erreichbar.
func (s *Service) Try(ctx context.Context, v access.Viewer, c CheckConfig) (reason string, latency time.Duration, err error) {
	if !v.IsAdmin() {
		return "", 0, problem.ErrForbidden
	}
	if err := c.normalize(); err != nil {
		return "", 0, err
	}
	reason, latency, _ = s.measure(ctx, c)
	return reason, latency, nil
}

func (c *CheckConfig) normalize() error {
	var bad problem.Validation
	c.Target = strings.TrimSpace(c.Target)
	switch c.Kind {
	case KindHTTP:
		u, err := url.Parse(c.Target)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
			bad.Add("target", "invalid_url")
		}
	case KindTCP:
		host, port, err := net.SplitHostPort(c.Target)
		n, perr := strconv.Atoi(port)
		if err != nil || !validHost(host) || perr != nil || n < 1 || n > 65535 {
			bad.Add("target", "invalid_host_port")
		}
	case KindPing:
		if !validHost(c.Target) {
			bad.Add("target", "invalid_host")
		}
	default:
		bad.Add("kind", "invalid_option")
	}
	if len(c.Target) > 2000 {
		bad.Add("target", "too_long")
	}
	if c.Interval < MinInterval || c.Interval > MaxInterval {
		bad.Add("interval", "invalid_number")
	}
	if c.Kind != KindHTTP {
		c.Insecure = false
	}
	return bad.Err()
}

func validHost(h string) bool {
	return h != "" && len(h) <= 253 && !strings.ContainsAny(h, " \t\r\n/@?#[]")
}

func (s *Service) measure(ctx context.Context, c CheckConfig) (reason string, latency time.Duration, cert *x509.Certificate) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	start := time.Now()
	cert, err := s.probe(ctx, c)
	latency = time.Since(start)
	var known probeError
	switch {
	case err == nil:
		return "", latency, cert
	case errors.As(err, &known):
		return string(known), latency, cert
	}
	return outbound.Reason(err), latency, cert
}

// Run prüft fällige Ziele, bis ctx endet.
func (s *Service) Run(ctx context.Context, every time.Duration) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		if err := s.runDue(ctx); err != nil && ctx.Err() == nil {
			s.log.Error("status prüfen", "fehler", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (s *Service) runDue(ctx context.Context) error {
	var due []Check
	err := s.store.ViewMonitor(ctx, func(tx Tx) (err error) {
		due, err = tx.DueChecks(s.now(), batch)
		return err
	})
	if err != nil {
		return err
	}
	slots, results := make(chan struct{}, parallel), make([]error, len(due))
	var wg sync.WaitGroup
	for i, c := range due {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			reason, latency, cert := s.measure(ctx, c.CheckConfig)
			if ctx.Err() == nil { // beim Beenden abgebrochene Versuche zählen nicht
				results[i] = s.record(ctx, c, reason, latency, cert)
			}
		})
	}
	wg.Wait()
	return errors.Join(results...)
}

func (s *Service) record(ctx context.Context, c Check, reason string, latency time.Duration, cert *x509.Certificate) error {
	now, before := s.now(), c
	c.CheckedAt, c.NextAt = now, now.Add(time.Duration(c.Interval)*time.Second)
	c.LatencyMS, c.Error = latency.Milliseconds(), reason
	if reason == "" {
		c.State, c.Fails = StateUp, 0
	} else if c.Fails++; c.Fails >= failsDown {
		c.State = StateDown
	} else {
		c.NextAt = now.Add(MinInterval * time.Second) // bald nachsehen, ob es nur ein Aussetzer war
	}
	changed := c.State != before.State
	if changed {
		c.Since = now
		if c.State == StateDown && !gap(before, now) {
			c.Since = before.CheckedAt // der erste Fehlschlag, nicht erst die Bestätigung
		}
	}
	warn := c.certificate(cert, now)
	return s.store.UpdateMonitor(ctx, func(tx Tx) error {
		ok, err := tx.RecordCheck(c, before.NextAt)
		if err != nil || !ok {
			return err
		}
		if err := tx.AddHours(c.Entry.ID, measured(before, now, reason != "", latency)); err != nil {
			return err
		}
		if changed && c.State == StateDown {
			err = tx.OpenOutage(c.Entry.ID, Outage{Began: c.Since, Reason: reason})
		} else if changed && before.State == StateDown {
			err = tx.CloseOutage(c.Entry.ID, now)
		}
		if err != nil {
			return err
		}
		if warn {
			if err := tx.Audit("", "check.certificate", c.Entry.ID, map[string]any{"expires": c.CertExpires.UTC()}); err != nil {
				return err
			}
		}
		if !changed || before.State == StateUnknown && c.State == StateUp {
			return nil
		}
		return tx.Audit("", "check."+c.State, c.Entry.ID, map[string]any{"reason": reason})
	})
}
