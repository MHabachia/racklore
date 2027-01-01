package store_test

import (
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"racklore/internal/access"
	"racklore/internal/monitor"
	"racklore/internal/node"
	"racklore/internal/problem"
	"racklore/internal/store"
	"racklore/internal/testdb"
)

func checkedHost(t *testing.T, db *store.DB, title string) string {
	t.Helper()
	e, err := node.NewService(db).CreateEntry(t.Context(), access.NewViewer("", access.Grants{Admin: true}), "", "host", node.Content{Title: title})
	if err != nil {
		t.Fatal(err)
	}
	update(t, db, func(tx monitor.Tx) error {
		return tx.SaveCheck(monitor.Check{Entry: monitor.Entry{ID: e.ID}, CheckConfig: monitor.CheckConfig{Kind: monitor.KindPing, Target: title, Interval: 60, Enabled: true},
			Result: monitor.Result{State: monitor.StateUnknown, Since: time.Now()}, NextAt: time.UnixMilli(1000)})
	})
	return e.ID
}

func update(t *testing.T, db *store.DB, fn func(monitor.Tx) error) {
	t.Helper()
	if err := db.UpdateMonitor(t.Context(), fn); err != nil {
		t.Fatal(err)
	}
}

func TestCheckHistory(t *testing.T) {
	db, _ := testdb.New(t)
	id, other := checkedHost(t, db, "nas"), checkedHost(t, db, "pve")
	hour := time.Date(2026, 12, 31, 8, 0, 0, 0, time.UTC)
	part := monitor.Hour{At: hour, Checks: 2, Failed: 1, LatencySum: 30, LatencyMax: 30, Up: 20 * time.Minute, Down: 10 * time.Minute}
	update(t, db, func(tx monitor.Tx) error {
		old := part
		old.At = hour.Add(-48 * time.Hour)
		more := monitor.Hour{At: hour, Checks: 1, LatencySum: 10, LatencyMax: 10, Up: time.Minute}
		return errors.Join(tx.AddHours(id, []monitor.Hour{old, part}), tx.AddHours(id, []monitor.Hour{more}), tx.AddHours(other, []monitor.Hour{more}),
			tx.OpenOutage(id, monitor.Outage{Began: hour.Add(-400 * 24 * time.Hour), Reason: "alt"}), tx.CloseOutage(id, hour.Add(-399*24*time.Hour)),
			tx.OpenOutage(id, monitor.Outage{Began: hour.Add(-300 * time.Hour), Reason: "timeout"}))
	})
	update(t, db, func(tx monitor.Tx) error {
		hours, err := tx.Hours(id, hour)
		if want := (monitor.Hour{At: hour, Checks: 3, Failed: 1, LatencySum: 40, LatencyMax: 30, Up: 21 * time.Minute, Down: 10 * time.Minute}); err != nil || len(hours) != 1 || hours[0] != want {
			t.Errorf("%+v %v", hours, err)
		}
		sums, err := tx.Measured(hour.Add(-72 * time.Hour))
		if err != nil || len(sums) != 2 || sums[id].Up != 41*time.Minute || sums[id].Down != 20*time.Minute || sums[other].Up != time.Minute {
			t.Errorf("%+v %v", sums, err)
		}
		// Aufräumen: Abgeschlossenes geht, ein andauernder Ausfall bleibt.
		if err := tx.DeleteHistoryBefore(hour, hour); err != nil {
			return err
		}
		outages, err := tx.Outages(id, 10)
		if err != nil || len(outages) != 1 || outages[0].Reason != "timeout" || !outages[0].Ended.IsZero() {
			t.Errorf("%+v %v", outages, err)
		}
		if hours, err = tx.Hours(id, time.UnixMilli(0)); len(hours) != 1 {
			t.Errorf("%+v", hours)
		}
		return err
	})
	update(t, db, func(tx monitor.Tx) error {
		c, err := tx.Check(id)
		if err != nil {
			return err
		}
		due := c.NextAt
		c.CheckedAt, c.NextAt, c.CertExpires, c.CertWarnAt, c.CertWarned = hour, hour, hour, hour, hour
		if ok, err := tx.RecordCheck(c, due.Add(time.Second)); ok || err != nil {
			t.Errorf("veraltetes Ergebnis angenommen: %v", err)
		}
		if ok, err := tx.RecordCheck(c, due); !ok || err != nil {
			t.Errorf("nicht gespeichert: %v", err)
		}
		if c, err = tx.Check(id); err != nil || !c.CertExpires.Equal(hour) || !c.CertWarnAt.Equal(hour) || !c.CertWarned.Equal(hour) {
			t.Errorf("%+v %v", c, err)
		}
		if err := tx.ForgetHistory(id); err != nil {
			return err
		}
		if c, err = tx.Check(id); err != nil || !c.CertExpires.IsZero() {
			t.Errorf("%+v %v", c, err)
		}
		return tx.DeleteCheck(other) // nimmt seinen Verlauf mit
	})
	update(t, db, func(tx monitor.Tx) error {
		for _, x := range []string{id, other} {
			if hours, err := tx.Hours(x, time.UnixMilli(0)); err != nil || len(hours) != 0 {
				t.Errorf("%+v %v", hours, err)
			}
		}
		if _, err := tx.Check(other); !errors.Is(err, problem.ErrNotFound) {
			t.Error(err)
		}
		return nil
	})
}

// Messung mit 100 Checks und vollen 90 Tagen, Ergebnisse stehen in docs/sicherheit.md.
func TestCheckHistorySpeed(t *testing.T) {
	if os.Getenv("RACKLORE_SCALE") == "" {
		t.Skip("nur mit RACKLORE_SCALE")
	}
	db, _ := testdb.New(t)
	before, _, err := db.Sizes(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Truncate(time.Hour)
	var id string
	for i := range 100 {
		id = checkedHost(t, db, fmt.Sprintf("host-%03d", i))
		hours := make([]monitor.Hour, 90*24)
		for h := range hours {
			hours[h] = monitor.Hour{At: now.Add(-time.Duration(h) * time.Hour), Checks: 120, LatencySum: 12_345, LatencyMax: 340, Up: time.Hour}
		}
		update(t, db, func(tx monitor.Tx) error { return tx.AddHours(id, hours) })
	}
	after, _, err := db.Sizes(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	s, admin := monitor.NewService(db, nil, nil), access.NewViewer("", access.Grants{Admin: true})
	measure := func(name string, limit time.Duration, fn func() error) {
		var worst time.Duration
		for range 20 {
			start := time.Now()
			if err := fn(); err != nil {
				t.Fatal(err)
			}
			worst = max(worst, time.Since(start))
		}
		t.Logf("%s: höchstens %s", name, worst)
		if worst > limit {
			t.Errorf("%s dauert zu lange: %s", name, worst)
		}
	}
	t.Logf("Verlauf belegt %.1f MB", float64(after-before)/1e6)
	measure("Liste", 200*time.Millisecond, func() error { _, err := s.List(t.Context(), admin); return err })
	measure("Verlauf", 100*time.Millisecond, func() error { _, err := s.History(t.Context(), admin, id); return err })
	measure("Aufräumen", time.Second, func() error { return s.Clean(t.Context()) })
}
