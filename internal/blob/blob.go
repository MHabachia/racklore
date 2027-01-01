// Package blob speichert Dateiinhalte unter ihrer SHA-256-Prüfsumme, lokal oder in S3.
package blob

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
)

var (
	ErrMissing = errors.New("dateiinhalt fehlt im speicher")
	validSum   = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

type Object interface {
	io.ReadSeekCloser
	io.ReaderAt
}

type Store interface {
	// Put übernimmt die Datei unter path; sie existiert danach nicht mehr. Vorhandenes bleibt unverändert.
	Put(ctx context.Context, sum, path string) error
	Open(ctx context.Context, sum string) (Object, error)
	// Delete meldet Erfolg, auch wenn es den Inhalt nicht mehr gibt.
	Delete(ctx context.Context, sum string) error
}

// ValidSum schützt davor, dass etwas anderes als eine Prüfsumme zum Pfad wird.
func ValidSum(sum string) bool { return validSum.MatchString(sum) }

func check(sum string) error {
	if !ValidSum(sum) {
		return fmt.Errorf("ungültige prüfsumme %q", sum)
	}
	return nil
}

type Local struct{ dir string }

func NewLocal(dataDir string) *Local { return &Local{filepath.Join(dataDir, "blobs")} }

func (l *Local) path(sum string) string { return filepath.Join(l.dir, sum[:2], sum[2:4], sum) }

func (l *Local) Put(_ context.Context, sum, path string) error {
	if err := check(sum); err != nil {
		return err
	}
	target := l.path(sum)
	if _, err := os.Stat(target); err == nil {
		return os.Remove(path)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return err
	}
	return os.Rename(path, target)
}

func (l *Local) Delete(_ context.Context, sum string) error {
	if err := check(sum); err != nil {
		return err
	}
	if err := os.Remove(l.path(sum)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (l *Local) Open(_ context.Context, sum string) (Object, error) {
	if err := check(sum); err != nil {
		return nil, err
	}
	f, err := os.Open(l.path(sum))
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrMissing
	}
	if err != nil {
		return nil, err
	}
	return f, nil
}
