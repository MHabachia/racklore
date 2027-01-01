package monitor

import (
	"context"
	"crypto/x509"
	"time"

	"racklore/internal/access"
	"racklore/internal/problem"
)

const (
	keepHours   = 90 * 24 * time.Hour
	keepOutages = 365 * 24 * time.Hour
	maxOutages  = 50
	listed      = 30 * 24 * time.Hour // Zeitraum der Verfügbarkeit in der Übersicht

	certNotice = 14 * 24 * time.Hour
	certShare  = 6 // kurzlebige Zertifikate: erst im letzten Sechstel ihrer Laufzeit warnen
)

// Hour fasst die Prüfungen einer Stunde zusammen.
type Hour struct {
	At         time.Time
	Checks     int
	Failed     int
	LatencySum int64 // Millisekunden, nur gelungene Prüfungen
	LatencyMax int64
	Up, Down   time.Duration // gemessene Zeit; der Rest der Stunde ist unbekannt
}

type Outage struct {
	Began  time.Time
	Ended  time.Time // Nullwert: dauert an
	Reason string
}

// Uptime ist ein Anteil von 0 bis 1 oder nil, wenn nichts gemessen wurde.
type Uptime struct{ Day, Week, Month, Quarter *float64 }

type History struct {
	Hours   []Hour
	Outages []Outage
	Uptime  Uptime
}

func share(up, down time.Duration) *float64 {
	if up+down <= 0 {
		return nil
	}
	x := float64(up) / float64(up+down)
	return &x
}

func uptimeSince(hours []Hour, from time.Time) *float64 {
	var up, down time.Duration
	for _, h := range hours {
		if !h.At.Before(from) {
			up, down = up+h.Up, down+h.Down
		}
	}
	return share(up, down)
}

// History liefert den Verlauf eines lesbaren Eintrags. Ziele stehen nicht darin.
func (s *Service) History(ctx context.Context, v access.Viewer, nodeID string) (h History, err error) {
	now := s.now()
	back := func(d time.Duration) time.Time { return now.Add(-d).Truncate(time.Hour) }
	err = s.store.ViewMonitor(ctx, func(tx Tx) error {
		c, err := tx.Check(nodeID)
		if err != nil {
			return err
		}
		if !v.Can(c.Entry.ScopeID, access.Read) {
			return problem.ErrNotFound
		}
		if h.Hours, err = tx.Hours(nodeID, back(keepHours)); err != nil {
			return err
		}
		h.Outages, err = tx.Outages(nodeID, maxOutages)
		return err
	})
	h.Uptime = Uptime{Day: uptimeSince(h.Hours, back(24*time.Hour)), Week: uptimeSince(h.Hours, back(7*24*time.Hour)),
		Month: uptimeSince(h.Hours, back(listed)), Quarter: uptimeSince(h.Hours, back(keepHours))}
	return h, err
}

// Clean kürzt den Verlauf. Ein andauernder Ausfall bleibt immer stehen.
func (s *Service) Clean(ctx context.Context) error {
	now := s.now()
	return s.store.UpdateMonitor(ctx, func(tx Tx) error {
		return tx.DeleteHistoryBefore(now.Add(-keepHours).Truncate(time.Hour), now.Add(-keepOutages))
	})
}

// gap meldet, ob zwischen zwei Prüfungen zu viel Zeit lag, etwa weil Racklore nicht lief. Dafür gilt kein Ergebnis.
func gap(c Check, now time.Time) bool {
	return c.CheckedAt.IsZero() || !now.After(c.CheckedAt) || now.Sub(c.CheckedAt) > 2*time.Duration(c.Interval)*time.Second+time.Minute
}

// measured verteilt die Zeit seit der vorigen Prüfung und das neue Ergebnis auf Stunden. before ist der Stand davor.
// Ein einzelner Aussetzer zählt als erreichbar, ein bestätigter Ausfall ab dem ersten Fehlschlag.
func measured(before Check, now time.Time, failed bool, latency time.Duration) []Hour {
	last := Hour{At: now.Truncate(time.Hour), Checks: 1}
	if failed {
		last.Failed = 1
	} else {
		last.LatencySum, last.LatencyMax = latency.Milliseconds(), latency.Milliseconds()
	}
	if gap(before, now) {
		return []Hour{last}
	}
	down := before.State == StateDown || before.Fails > 0 && failed
	add := func(h *Hour, d time.Duration) {
		if down {
			h.Down += d
		} else {
			h.Up += d
		}
	}
	var out []Hour
	from := before.CheckedAt
	for from.Before(last.At) {
		h := Hour{At: from.Truncate(time.Hour)}
		next := h.At.Add(time.Hour)
		add(&h, next.Sub(from))
		out, from = append(out, h), next
	}
	add(&last, now.Sub(from))
	return append(out, last)
}

// certificate übernimmt das Ablaufdatum und meldet, ob jetzt erstmals zu warnen ist.
func (c *Check) certificate(cert *x509.Certificate, now time.Time) (warn bool) {
	if cert != nil {
		c.CertExpires = cert.NotAfter
		c.CertWarnAt = cert.NotAfter.Add(-min(certNotice, cert.NotAfter.Sub(cert.NotBefore)/certShare))
	}
	if c.CertExpires.IsZero() || now.Before(c.CertWarnAt) || !c.CertWarned.Before(c.CertExpires) {
		return false
	}
	c.CertWarned = c.CertExpires
	return true
}
