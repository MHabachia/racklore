package backup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"racklore/internal/access"
	"racklore/internal/blob"
	"racklore/internal/problem"
	"racklore/internal/store"
)

const (
	autoPrefix = "racklore-auto-"
	autoSuffix = ".tar.gz"
	partSuffix = ".partial"
	stampForm  = "20060102T150405Z"
	outcomeKey = "backup.outcome"

	retryAfter = time.Hour
	reserve    = 64 << 20 // so viel bleibt neben der Sicherung mindestens frei
	stale      = 24 * time.Hour
)

var ErrRunning = errors.New("es läuft bereits eine sicherung")

// Codes, mit denen die Oberfläche eine gescheiterte Sicherung erklärt. Einzelheiten stehen nur im Log.
const (
	FailSpace  = "space"
	FailTarget = "target"
	FailVerify = "verify"
	FailOther  = "internal"
)

type failure struct {
	code string
	err  error
}

func (f failure) Error() string { return f.err.Error() }
func (f failure) Unwrap() error { return f.err }

type AutoConfig struct {
	DataDir string
	Dir     string
	Every   time.Duration // 0: nur von Hand
	Keep    int
}

type File struct {
	Name string
	At   time.Time
	Size int64
}

// Outcome ist das Ergebnis des letzten Versuchs. Welche Sicherungen es gibt, sagt allein der Ordner.
type Outcome struct {
	At      time.Time `json:"at"`
	Error   string    `json:"error"`
	Missing int       `json:"missing"` // Dateiinhalte, die schon beim Sichern fehlten
}

type Status struct {
	AutoConfig
	Running    bool
	Overdue    bool // eingeschaltet, aber zu lange nichts gelungen
	SameDevice bool // Ziel und Daten liegen auf demselben Datenträger
	Files      []File
	Last       Outcome
}

// Auto sichert regelmäßig in einen Ordner und räumt dort auf. Fremde Dateien rührt es nicht an.
type Auto struct {
	cfg      AutoConfig
	db       *store.DB
	blobs    blob.Store
	log      *slog.Logger
	onFail   func(ctx context.Context, code string) error
	now      func() time.Time
	free     func(dir string) (uint64, error)
	ctx      context.Context // endet mit dem Server
	started  time.Time
	mu       sync.Mutex
	running  bool
	retryAt  time.Time
	finished sync.WaitGroup
}

func NewAuto(ctx context.Context, cfg AutoConfig, db *store.DB, blobs blob.Store, log *slog.Logger, onFail func(context.Context, string) error) *Auto {
	return &Auto{cfg: cfg, db: db, blobs: blobs, log: log, onFail: onFail, now: time.Now, free: freeSpace, ctx: ctx, started: time.Now()}
}

func (a *Auto) Status(ctx context.Context, v access.Viewer) (s Status, err error) {
	if !v.IsAdmin() {
		return s, problem.ErrForbidden
	}
	s.AutoConfig = a.cfg
	a.mu.Lock()
	s.Running = a.running
	a.mu.Unlock()
	if s.Last, err = a.last(ctx); err != nil {
		return s, err
	}
	if s.Files, err = list(a.cfg.Dir); err != nil {
		// Ein abgehängtes Ziel soll die Seite nicht unbenutzbar machen, sondern dort als Fehler stehen.
		a.log.Warn("sicherungsordner lesen", "fehler", err)
		s.Files, s.Last.Error = []File{}, FailTarget
	}
	s.SameDevice = sameDevice(a.cfg.DataDir, a.cfg.Dir)
	if a.cfg.Every > 0 {
		since := a.started
		if at := a.newest(s.Files); !at.IsZero() {
			since = at
		}
		s.Overdue = a.now().Sub(since) > a.cfg.Every+2*retryAfter
	}
	return s, nil
}

// Start beginnt eine Sicherung im Hintergrund. Sie überdauert die Anfrage, aber nicht den Server.
func (a *Auto) Start(ctx context.Context, v access.Viewer) error {
	if !v.IsAdmin() {
		return problem.ErrForbidden
	}
	if !a.claim() {
		return ErrRunning
	}
	if err := a.db.AuditAuth(ctx, v.UserID(), "backup.start", "", nil); err != nil {
		a.release()
		return err
	}
	a.finished.Go(func() { a.run(a.ctx) })
	return nil
}

// Go startet Run im Hintergrund.
func (a *Auto) Go(every time.Duration) { a.finished.Go(func() { a.Run(every) }) }

// Run sichert, sobald die letzte gelungene Sicherung zu alt ist. So wird auch nach einer Auszeit nachgeholt.
func (a *Auto) Run(every time.Duration) {
	a.sweep()
	if a.cfg.Every == 0 {
		return
	}
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		if a.due() && a.claim() {
			a.run(a.ctx)
		}
		select {
		case <-a.ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// Wait wartet auf laufende Sicherungen, damit sie beim Beenden ihre Reste wegräumen können.
func (a *Auto) Wait() { a.finished.Wait() }

func (a *Auto) claim() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.running {
		return false
	}
	a.running = true
	return true
}

func (a *Auto) release() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.running = false
}

func (a *Auto) due() bool {
	a.mu.Lock()
	wait := a.now().Before(a.retryAt)
	a.mu.Unlock()
	if wait {
		return false
	}
	if empty, err := a.db.Empty(a.ctx); err != nil || empty {
		return false // vor der Ersteinrichtung gibt es nichts zu sichern
	}
	files, err := list(a.cfg.Dir)
	if err != nil {
		return true // run stellt den Fehler fest und meldet ihn
	}
	return a.now().Sub(a.newest(files)) >= a.cfg.Every
}

// newest übergeht Sicherungen aus der Zukunft. Nach einer falsch gehenden Uhr bliebe sonst jede weitere aus.
func (a *Auto) newest(files []File) time.Time {
	limit := a.now().Add(time.Minute)
	for _, f := range files {
		if f.At.Before(limit) {
			return f.At
		}
	}
	return time.Time{}
}

// run gehört dem, der vorher claim gewonnen hat.
func (a *Auto) run(ctx context.Context) {
	defer a.release()
	start := a.now()
	name, missing, err := a.create(ctx, start)
	if ctx.Err() != nil {
		return // beim Beenden abgebrochen, das ist kein Fehlschlag
	}
	outcome := Outcome{At: a.now().UTC(), Missing: missing}
	if err != nil {
		outcome.Error = FailOther
		var known failure
		if errors.As(err, &known) {
			outcome.Error = known.code
		} else if errors.Is(err, syscall.ENOSPC) {
			outcome.Error = FailSpace
		}
		a.mu.Lock()
		a.retryAt = a.now().Add(retryAfter)
		a.mu.Unlock()
		a.log.Error("sicherung gescheitert", "grund", outcome.Error, "fehler", err)
	} else {
		a.mu.Lock()
		a.retryAt = time.Time{}
		a.mu.Unlock()
		a.log.Info("sicherung geschrieben", "datei", name, "ms", a.now().Sub(start).Milliseconds())
		if missing > 0 {
			a.log.Warn("dateiinhalte fehlen im speicher und damit in der sicherung", "anzahl", missing)
		}
		if err := a.prune(); err != nil {
			a.log.Warn("alte sicherungen löschen", "fehler", err)
		}
	}
	before, err := a.last(ctx)
	if err == nil {
		err = a.remember(ctx, outcome)
	}
	// Nur der erste Fehlschlag in Folge meldet sich, sonst käme jede Stunde dieselbe Nachricht.
	if err == nil && outcome.Error != "" && before.Error == "" {
		err = a.onFail(ctx, outcome.Error)
	}
	if err != nil && ctx.Err() == nil {
		a.log.Error("ergebnis der sicherung vermerken", "fehler", err)
	}
}

func (a *Auto) create(ctx context.Context, at time.Time) (name string, missing int, err error) {
	if err := os.MkdirAll(a.cfg.Dir, 0o700); err != nil {
		return "", 0, failure{FailTarget, err}
	}
	if err := a.checkSpace(ctx); err != nil {
		return "", 0, err
	}
	name = autoPrefix + at.UTC().Format(stampForm) + autoSuffix
	target := filepath.Join(a.cfg.Dir, name)
	part := target + partSuffix
	f, err := os.OpenFile(part, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", 0, failure{FailTarget, err}
	}
	defer os.Remove(part) // nach dem Umbenennen gibt es sie nicht mehr
	lost, err := Create(ctx, a.db, a.blobs, a.cfg.DataDir, f)
	if err := errors.Join(err, f.Sync(), f.Close()); err != nil {
		return "", 0, err
	}
	if err := Verify(ctx, part); err != nil {
		return "", 0, failure{FailVerify, err}
	}
	if err := os.Rename(part, target); err != nil {
		return "", 0, failure{FailTarget, err}
	}
	return name, len(lost), nil
}

// checkSpace rechnet mit dem ungünstigsten Fall, dass sich nichts verkleinern lässt.
func (a *Auto) checkSpace(ctx context.Context) error {
	db, blobs, err := a.db.Sizes(ctx)
	if err != nil {
		return err
	}
	needs := map[string]uint64{a.cfg.Dir: uint64(db + blobs + reserve), a.cfg.DataDir: uint64(db + reserve)}
	if sameDevice(a.cfg.DataDir, a.cfg.Dir) {
		needs = map[string]uint64{a.cfg.Dir: uint64(2*db + blobs + reserve)}
	}
	for dir, need := range needs {
		free, err := a.free(dir)
		if err != nil {
			return failure{FailTarget, err}
		}
		if free < need {
			return failure{FailSpace, fmt.Errorf("in %s sind %d MB frei, gebraucht werden bis zu %d MB", dir, free>>20, need>>20)}
		}
	}
	return nil
}

// prune hält die Anzahl ein. Dicht aufeinander folgende Sicherungen gehen zuerst, damit mehrere von Hand
// gestartete nicht die älteren Tage verdrängen. Die neueste bleibt immer.
func (a *Auto) prune() error {
	files, err := list(a.cfg.Dir)
	if err != nil {
		return err
	}
	for len(files) > a.cfg.Keep {
		drop := len(files) - 1
		for i := 1; i < len(files)-1; i++ {
			if files[i].At.Sub(files[i+1].At) < a.cfg.Every/2 {
				drop = i
				break
			}
		}
		if err := os.Remove(filepath.Join(a.cfg.Dir, files[drop].Name)); err != nil {
			return err
		}
		files = slices.Delete(files, drop, drop+1)
	}
	return nil
}

// sweep entfernt, was ein harter Abbruch hinterlassen hat. Junge Arbeitsordner können dem Befehl "backup" gehören.
func (a *Auto) sweep() {
	parts, _ := filepath.Glob(filepath.Join(a.cfg.Dir, autoPrefix+"*"+autoSuffix+partSuffix))
	for _, p := range parts {
		if err := os.Remove(p); err != nil {
			a.log.Warn("unfertige sicherung löschen", "fehler", err)
		}
	}
	dirs, _ := filepath.Glob(filepath.Join(a.cfg.DataDir, workPattern+"*"))
	for _, d := range dirs {
		if info, err := os.Stat(d); err != nil || a.now().Sub(info.ModTime()) < stale {
			continue
		}
		if err := os.RemoveAll(d); err != nil {
			a.log.Warn("alten arbeitsordner löschen", "fehler", err)
		}
	}
}

func (a *Auto) last(ctx context.Context) (o Outcome, err error) {
	raw, err := a.db.ReadSetting(ctx, outcomeKey)
	if err != nil || raw == "" {
		return o, err
	}
	return o, json.Unmarshal([]byte(raw), &o)
}

func (a *Auto) remember(ctx context.Context, o Outcome) error {
	raw, err := json.Marshal(o)
	if err != nil {
		return err
	}
	return a.db.WriteSetting(ctx, outcomeKey, string(raw))
}

// list nennt die eigenen Sicherungen, die neueste zuerst. Ein fehlender Ordner ist leer.
func list(dir string) ([]File, error) {
	out := []File{}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		stamp, ok := strings.CutPrefix(e.Name(), autoPrefix)
		if !ok || !e.Type().IsRegular() {
			continue
		}
		if stamp, ok = strings.CutSuffix(stamp, autoSuffix); !ok {
			continue
		}
		at, err := time.Parse(stampForm, stamp)
		if err != nil {
			continue
		}
		info, err := e.Info()
		if errors.Is(err, fs.ErrNotExist) {
			continue // gerade aufgeräumt
		}
		if err != nil {
			return nil, err
		}
		out = append(out, File{e.Name(), at, info.Size()})
	}
	slices.SortFunc(out, func(a, b File) int { return b.At.Compare(a.At) })
	return out, nil
}

func freeSpace(dir string) (uint64, error) {
	var s syscall.Statfs_t
	if err := syscall.Statfs(dir, &s); err != nil {
		return 0, fmt.Errorf("freien platz in %s bestimmen: %w", dir, err)
	}
	return uint64(s.Bavail) * uint64(s.Bsize), nil
}

// sameDevice gilt im Zweifel als wahr, dann warnt die Oberfläche.
func sameDevice(a, b string) bool {
	var x, y syscall.Stat_t
	if syscall.Stat(a, &x) != nil || syscall.Stat(b, &y) != nil {
		return true
	}
	return x.Dev == y.Dev
}
