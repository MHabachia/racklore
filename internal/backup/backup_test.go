package backup_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"racklore/internal/access"
	"racklore/internal/backup"
	"racklore/internal/blob"
	"racklore/internal/file"
	"racklore/internal/node"
	"racklore/internal/store"
	"racklore/internal/testdb"
)

var admin = access.NewViewer("", access.Grants{Admin: true})

func archive(t *testing.T) []byte {
	db, dir := testdb.New(t)
	if _, err := node.NewService(db).CreateFolder(t.Context(), admin, "", "gesichert"); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if _, err := backup.Create(t.Context(), db, blob.NewLocal(dir), dir, &buf); err != nil {
		t.Fatal(err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".backup-*")); len(left) > 0 {
		t.Fatalf("Reste: %v", left)
	}
	return buf.Bytes()
}

func titles(t *testing.T, dir string) string {
	db, err := store.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Migrate(t.Context(), slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	tree, err := node.NewService(db).Tree(t.Context(), admin)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, n := range tree {
		out = append(out, n.Title)
	}
	return strings.Join(out, " ")
}

func TestRoundtripIntoEmptyDir(t *testing.T) {
	dir := t.TempDir()
	if _, err := backup.Restore(t.Context(), dir, blob.NewLocal(dir), nil, bytes.NewReader(archive(t)), false); err != nil {
		t.Fatal(err)
	}
	if got := titles(t, dir); got != "gesichert" {
		t.Fatalf("erhalten %q", got)
	}
}

func TestFileContentsAreIncluded(t *testing.T) {
	db, dir := testdb.New(t)
	blobs := blob.NewLocal(dir)
	files, err := file.NewService(db, blobs, dir, 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{"eins", "zwei"} {
		if _, err := files.Upload(t.Context(), admin, file.Upload{Name: body, Body: strings.NewReader(body)}); err != nil {
			t.Fatal(err)
		}
	}
	// Ein verlorener Inhalt darf die Sicherung des Rests nicht verhindern.
	sum := sha256.Sum256([]byte("zwei"))
	lost := hex.EncodeToString(sum[:])
	if err := os.Remove(filepath.Join(dir, "blobs", lost[:2], lost[2:4], lost)); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	missing, err := backup.Create(t.Context(), db, blobs, dir, &buf)
	if err != nil || len(missing) != 1 || missing[0] != lost {
		t.Fatalf("%v %v", missing, err)
	}

	target := t.TempDir()
	if _, err := backup.Restore(t.Context(), target, blob.NewLocal(target), nil, &buf, false); err != nil {
		t.Fatal(err)
	}
	sum = sha256.Sum256([]byte("eins"))
	o, err := blob.NewLocal(target).Open(t.Context(), hex.EncodeToString(sum[:]))
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
	if data, err := io.ReadAll(o); err != nil || string(data) != "eins" {
		t.Fatalf("%q %v", data, err)
	}
}

func TestBackupBeforeMigration(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(t.Context(), dir) // Schema fehlt noch ganz
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if sums, err := store.FileBlobSums(t.Context(), filepath.Join(dir, "racklore.db")); err != nil || len(sums) != 0 {
		t.Fatalf("%v %v", sums, err)
	}
}

func TestRestoreKeepsPreviousDatabase(t *testing.T) {
	data := archive(t)
	dir := t.TempDir()
	db, err := store.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(t.Context(), slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	if _, err := node.NewService(db).CreateFolder(t.Context(), admin, "", "alt"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if _, err := backup.Restore(t.Context(), dir, blob.NewLocal(dir), nil, bytes.NewReader(data), false); err == nil {
		t.Fatal("ohne --force darf nichts ersetzt werden")
	}
	previous, err := backup.Restore(t.Context(), dir, blob.NewLocal(dir), nil, bytes.NewReader(data), true)
	if err != nil {
		t.Fatal(err)
	}
	if got := titles(t, dir); got != "gesichert" {
		t.Fatalf("erhalten %q", got)
	}
	if _, err := store.CheckFile(t.Context(), previous); err != nil {
		t.Fatalf("alte Datenbank unbrauchbar: %v", err)
	}
}

func TestRestoreRejectsDamagedArchive(t *testing.T) {
	data := archive(t)
	for name, broken := range map[string][]byte{
		"abgeschnitten": data[:len(data)/2],
		"kein Archiv":   []byte("hallo"),
		"leer":          nil,
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if _, err := backup.Restore(t.Context(), dir, blob.NewLocal(dir), nil, bytes.NewReader(broken), false); err == nil {
				t.Fatal("Fehler erwartet")
			}
			if _, err := os.Stat(filepath.Join(dir, store.DBFile)); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("es darf keine Datenbank entstehen")
			}
		})
	}
}

func TestRestoreRefusesWhileRunning(t *testing.T) {
	dir := t.TempDir()
	release, err := backup.Lock(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if _, err := backup.Restore(t.Context(), dir, blob.NewLocal(dir), nil, bytes.NewReader(archive(t)), true); !errors.Is(err, backup.ErrLocked) {
		t.Fatalf("erhalten %v", err)
	}
}
