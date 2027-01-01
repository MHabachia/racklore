package backup

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"racklore/internal/access"
	"racklore/internal/blob"
	"racklore/internal/file"
	"racklore/internal/node"
	"racklore/internal/store"
	"racklore/internal/testdb"
)

var admin = access.NewViewer("", access.Grants{Admin: true})

type fixture struct {
	*Auto
	db     *store.DB
	dir    string
	clock  time.Time
	failed []string
}

func newAuto(t *testing.T, every time.Duration, keep int) *fixture {
	db, dir := testdb.New(t)
	f := &fixture{db: db, dir: dir, clock: time.Date(2027, 1, 10, 3, 0, 0, 0, time.UTC)}
	f.Auto = NewAuto(t.Context(), AutoConfig{DataDir: dir, Dir: filepath.Join(dir, "backups"), Every: every, Keep: keep}, db, blob.NewLocal(dir),
		slog.New(slog.DiscardHandler), func(_ context.Context, code string) error { f.failed = append(f.failed, code); return nil })
	f.now, f.started = func() time.Time { return f.clock }, f.clock
	return f
}

func (f *fixture) once(t *testing.T) Status {
	t.Helper()
	if !f.claim() {
		t.Fatal("läuft schon")
	}
	f.run(t.Context())
	s, err := f.Status(t.Context(), admin)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (f *fixture) fill(t *testing.T, title string) {
	t.Helper()
	if _, err := node.NewService(f.db).CreateFolder(t.Context(), admin, "", title); err != nil {
		t.Fatal(err)
	}
}

func TestAutoBackupCanBeRestored(t *testing.T) {
	f := newAuto(t, 24*time.Hour, 7)
	f.fill(t, "gesichert")
	files, err := file.NewService(f.db, blob.NewLocal(f.dir), f.dir, 100)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := files.Upload(t.Context(), admin, file.Upload{Name: "a.txt", Body: strings.NewReader("inhalt")}); err != nil {
		t.Fatal(err)
	}
	s := f.once(t)
	if len(s.Files) != 1 || s.Last.Error != "" || s.Last.Missing != 0 || s.Running || s.Overdue {
		t.Fatalf("%+v", s)
	}
	path := filepath.Join(f.cfg.Dir, s.Files[0].Name)
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("%v %v", info, err)
	}
	in, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	target := t.TempDir()
	if _, err := Restore(t.Context(), target, blob.NewLocal(target), nil, in, false); err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(t.Context(), target)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tree, err := node.NewService(db).Tree(t.Context(), admin)
	if err != nil || len(tree) != 1 || tree[0].Title != "gesichert" {
		t.Fatalf("%v %v", tree, err)
	}
	if left, _ := filepath.Glob(filepath.Join(f.dir, workPattern+"*")); len(left) > 0 {
		t.Fatalf("Reste: %v", left)
	}
}

func TestDueFollowsLastSuccess(t *testing.T) {
	f := newAuto(t, 24*time.Hour, 7)
	if f.due() {
		t.Fatal("eine leere Instanz wird nicht gesichert")
	}
	f.fill(t, "a")
	if !f.due() {
		t.Fatal("ohne Sicherung ist sie fällig")
	}
	f.once(t)
	for _, tt := range []struct {
		later time.Duration
		want  bool
	}{{23 * time.Hour, false}, {time.Hour, true}, {240 * time.Hour, true}} {
		if f.clock = f.clock.Add(tt.later); f.due() != tt.want {
			t.Fatalf("nach weiteren %v: %v", tt.later, !tt.want)
		}
	}
	// Eine Sicherung aus der Zukunft darf die nächsten nicht aufhalten.
	future := filepath.Join(f.cfg.Dir, autoPrefix+"20990101T000000Z"+autoSuffix)
	if err := os.WriteFile(future, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if !f.due() {
		t.Fatal("durch falsche Uhrzeit blockiert")
	}
}

func TestFailureIsReportedOnceAndDeletesNothing(t *testing.T) {
	f := newAuto(t, 24*time.Hour, 1)
	f.fill(t, "a")
	good := f.once(t).Files[0].Name

	f.clock = f.clock.Add(48 * time.Hour)
	f.free = func(string) (uint64, error) { return 1 << 20, nil }
	s := f.once(t)
	if s.Last.Error != FailSpace || !s.Overdue || len(s.Files) != 1 || s.Files[0].Name != good {
		t.Fatalf("%+v", s)
	}
	if f.due() {
		t.Fatal("der nächste Versuch kommt erst nach einer Pause")
	}
	f.clock = f.clock.Add(retryAfter)
	if !f.due() {
		t.Fatal("nach der Pause wieder fällig")
	}
	f.once(t)
	if !slices.Equal(f.failed, []string{FailSpace}) {
		t.Fatalf("genau eine Meldung erwartet: %v", f.failed)
	}

	f.free = freeSpace
	f.clock = f.clock.Add(retryAfter)
	if s := f.once(t); s.Last.Error != "" || s.Overdue || len(s.Files) != 1 || s.Files[0].Name == good {
		t.Fatalf("%+v", s)
	}
	f.free = func(string) (uint64, error) { return 0, nil }
	f.once(t)
	if len(f.failed) != 2 {
		t.Fatalf("nach einem Erfolg wird wieder gemeldet: %v", f.failed)
	}
}

func TestUnwritableTarget(t *testing.T) {
	f := newAuto(t, 24*time.Hour, 7)
	f.fill(t, "a")
	f.cfg.Dir = filepath.Join(f.dir, "datei")
	if err := os.WriteFile(f.cfg.Dir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if s := f.once(t); s.Last.Error != FailTarget || len(f.failed) != 1 {
		t.Fatalf("%+v", s)
	}
}

func TestStopLeavesNoPartialFile(t *testing.T) {
	f := newAuto(t, 24*time.Hour, 7)
	f.fill(t, "a")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	f.claim()
	f.run(ctx)
	if left, _ := filepath.Glob(filepath.Join(f.cfg.Dir, "*")); len(left) != 0 || len(f.failed) != 0 {
		t.Fatalf("%v %v", left, f.failed)
	}
}

func TestPruneKeepsForeignFilesAndOlderDays(t *testing.T) {
	f := newAuto(t, 24*time.Hour, 4)
	if err := os.MkdirAll(f.cfg.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	touch := func(names ...string) {
		for _, n := range names {
			if err := os.WriteFile(filepath.Join(f.cfg.Dir, n), nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	stamp := func(s string) string { return autoPrefix + s + autoSuffix }
	foreign := []string{"schema-6-20270101T000000Z.db", "racklore-auto-wichtig.tar.gz", "racklore-backup.tar.gz", "notizen.txt"}
	touch(foreign...)
	touch(stamp("20270101T030000Z"), stamp("20270102T030000Z"), stamp("20270103T030000Z"),
		stamp("20270103T100000Z"), stamp("20270103T100500Z"), stamp("20270103T101000Z"))
	if err := f.prune(); err != nil {
		t.Fatal(err)
	}
	files, err := list(f.cfg.Dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, x := range files {
		got = append(got, x.Name)
	}
	want := []string{stamp("20270103T101000Z"), stamp("20270103T030000Z"), stamp("20270102T030000Z"), stamp("20270101T030000Z")}
	if !slices.Equal(got, want) {
		t.Fatalf("%v", got)
	}
	for _, n := range foreign {
		if _, err := os.Stat(filepath.Join(f.cfg.Dir, n)); err != nil {
			t.Error(err)
		}
	}
	touch(stamp("20270104T030000Z"), stamp("20270105T030000Z")) // danach geht wieder die älteste
	if err := f.prune(); err != nil {
		t.Fatal(err)
	}
	if files, _ = list(f.cfg.Dir); len(files) != 4 || files[0].Name != stamp("20270105T030000Z") {
		t.Fatalf("%v", files)
	}
}

func TestVerifyFindsDamage(t *testing.T) {
	f := newAuto(t, 24*time.Hour, 7)
	f.fill(t, "a")
	path := filepath.Join(f.cfg.Dir, f.once(t).Files[0].Name)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	unpack := func(raw []byte) string {
		gz, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			return err.Error()
		}
		out, err := io.ReadAll(gz)
		return fmt.Sprintf("%x %v", sha256.Sum256(out), err)
	}
	// Manche Bits ändern am entpackten Inhalt nichts, etwa die Herkunft einer Folge von Nullen. Das ist kein Schaden.
	flipped := slices.Clone(data)
	at := len(flipped) / 2
	for flipped[at] ^= 0xff; unpack(flipped) == unpack(data); flipped[at] ^= 0xff {
		flipped[at] ^= 0xff
		at++
	}
	for name, bad := range map[string][]byte{"abgeschnitten": data[:len(data)-20], "verändert": flipped, "leer": {}} {
		if err := os.WriteFile(path, bad, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := Verify(t.Context(), path); err == nil {
			t.Errorf("%s nicht bemerkt", name)
		}
	}
}

func TestSweepRemovesOnlyOldLeftovers(t *testing.T) {
	f := newAuto(t, 24*time.Hour, 7)
	part := filepath.Join(f.cfg.Dir, autoPrefix+"20270101T030000Z"+autoSuffix+partSuffix)
	old, young := filepath.Join(f.dir, workPattern+"alt"), filepath.Join(f.dir, workPattern+"jung")
	if err := errors.Join(os.MkdirAll(f.cfg.Dir, 0o700), os.WriteFile(part, nil, 0o600), os.Mkdir(old, 0o700), os.Mkdir(young, 0o700),
		os.Chtimes(old, f.clock.Add(-48*time.Hour), f.clock.Add(-48*time.Hour)), os.Chtimes(young, f.clock, f.clock)); err != nil {
		t.Fatal(err)
	}
	f.sweep()
	for path, want := range map[string]bool{part: false, old: false, young: true} {
		if _, err := os.Stat(path); (err == nil) != want {
			t.Errorf("%s: %v", filepath.Base(path), err)
		}
	}
}
