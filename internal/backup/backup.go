// Package backup sichert den Datenbestand in ein Archiv und stellt ihn wieder her.
package backup

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"racklore/internal/blob"
	"racklore/internal/store"
)

const (
	formatVersion = 2 // seit 2 mit Dateiinhalten, 1 bleibt lesbar
	manifestName  = "manifest.json"
	lockName      = "racklore.lock"
	blobPrefix    = "blobs/"
	workPattern   = ".backup-"
)

var ErrLocked = errors.New("racklore läuft noch mit diesem Datenordner; zuerst den Container stoppen")

type Manifest struct {
	Format    int       `json:"format"`
	CreatedAt time.Time `json:"createdAt"`
	Schema    int64     `json:"schema"`
	DBSHA256  string    `json:"dbSha256"`
	Missing   []string  `json:"missing,omitempty"` // Inhalte, die schon beim Sichern fehlten
}

// Lock verhindert, dass zwei Prozesse denselben Datenordner benutzen.
// Die Sperre endet mit dem Prozess, auch nach einem Absturz.
func Lock(dataDir string) (release func(), err error) {
	f, err := os.OpenFile(filepath.Join(dataDir, lockName), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("sperrdatei öffnen: %w", err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, ErrLocked
		}
		return nil, fmt.Errorf("datenordner sperren: %w", err)
	}
	return func() { f.Close() }, nil
}

// Create schreibt eine Sicherung nach w. Das ist im laufenden Betrieb möglich. Fehlt ein Dateiinhalt im
// Speicher, wird der Rest trotzdem gesichert und der Inhalt genannt.
func Create(ctx context.Context, db *store.DB, blobs blob.Store, dataDir string, w io.Writer) (missing []string, err error) {
	tmp, err := os.MkdirTemp(dataDir, workPattern)
	if err != nil {
		return nil, fmt.Errorf("arbeitsordner anlegen: %w", err)
	}
	defer os.RemoveAll(tmp)
	copyPath := filepath.Join(tmp, store.DBFile)
	if err := db.Snapshot(ctx, copyPath); err != nil {
		return nil, err
	}
	schema, err := store.CheckFile(ctx, copyPath)
	if err != nil {
		return nil, err
	}
	sums, err := store.FileBlobSums(ctx, copyPath)
	if err != nil {
		return nil, fmt.Errorf("dateiliste lesen: %w", err)
	}
	present := sums[:0:0]
	for _, sum := range sums {
		switch o, err := blobs.Open(ctx, sum); {
		case err == nil:
			present = append(present, sum)
			o.Close()
		case errors.Is(err, blob.ErrMissing):
			missing = append(missing, sum)
		default:
			return nil, err
		}
	}
	sum, err := fileHash(copyPath)
	if err != nil {
		return nil, err
	}
	manifest, err := json.MarshalIndent(Manifest{formatVersion, time.Now().UTC(), schema, sum, missing}, "", "  ")
	if err != nil {
		return nil, err
	}

	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: manifestName, Mode: 0o600, Size: int64(len(manifest)), ModTime: time.Now()}); err != nil {
		return nil, err
	}
	if _, err := tw.Write(manifest); err != nil {
		return nil, err
	}
	f, err := os.Open(copyPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if err := tw.WriteHeader(&tar.Header{Name: store.DBFile, Mode: 0o600, Size: info.Size(), ModTime: info.ModTime()}); err != nil {
		return nil, err
	}
	if _, err := io.Copy(tw, f); err != nil {
		return nil, err
	}
	if err := writeBlobs(ctx, tw, blobs, present); err != nil {
		return nil, err
	}
	return missing, errors.Join(tw.Close(), gz.Close())
}

// Restore prüft das Archiv vollständig, bevor es den Bestand anfasst. Eine vorhandene
// Datenbank wird nur mit force ersetzt und dabei umbenannt, nicht gelöscht. pg ist nil, wenn die Daten in SQLite liegen.
func Restore(ctx context.Context, dataDir string, blobs blob.Store, pg *store.DB, r io.Reader, force bool) (previous string, err error) {
	release, err := Lock(dataDir)
	if err != nil {
		return "", err
	}
	defer release()

	target := filepath.Join(dataDir, store.DBFile)
	_, statErr := os.Stat(target)
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return "", statErr
	}
	exists := statErr == nil
	if pg != nil {
		empty, err := pg.Empty(ctx)
		if err != nil {
			return "", err
		}
		exists = !empty
	}
	if exists && !force {
		return "", errors.New("es gibt bereits Daten; mit --force werden sie aufbewahrt und ersetzt")
	}

	tmp, err := os.MkdirTemp(dataDir, ".restore-")
	if err != nil {
		return "", fmt.Errorf("arbeitsordner anlegen: %w", err)
	}
	defer os.RemoveAll(tmp)
	staged := filepath.Join(tmp, store.DBFile)
	manifest, err := unpack(r, staged, filepath.Join(tmp, "blobs"))
	if err != nil {
		return "", err
	}
	if manifest.Format < 1 || manifest.Format > formatVersion {
		return "", fmt.Errorf("unbekanntes sicherungsformat %d", manifest.Format)
	}
	sum, err := fileHash(staged)
	if err != nil {
		return "", err
	}
	if sum != manifest.DBSHA256 {
		return "", errors.New("prüfsumme stimmt nicht, die sicherung ist beschädigt")
	}
	schema, err := store.CheckFile(ctx, staged)
	if err != nil {
		return "", err
	}
	if schema != manifest.Schema {
		return "", errors.New("schemaversion passt nicht zum manifest")
	}

	// Inhalte vor der Datenbank: Bricht es hier ab, ist der alte Bestand unverändert.
	staging, err := os.ReadDir(filepath.Join(tmp, "blobs"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	for _, e := range staging {
		if err := blobs.Put(ctx, e.Name(), filepath.Join(tmp, "blobs", e.Name())); err != nil {
			return "", fmt.Errorf("dateiinhalt einsetzen: %w", err)
		}
	}

	if pg != nil {
		if exists {
			previous = filepath.Join(dataDir, "racklore-"+time.Now().UTC().Format("20060102T150405Z")+".before-restore.db")
			if err := pg.Snapshot(ctx, previous); err != nil {
				return "", fmt.Errorf("bestehende daten aufbewahren: %w", err)
			}
		}
		if err := pg.Import(ctx, staged); err != nil {
			return previous, fmt.Errorf("daten einspielen: %w", err)
		}
		return previous, nil
	}
	if exists {
		previous = target + ".before-restore-" + time.Now().UTC().Format("20060102T150405Z")
		// -wal kann noch nicht übernommene Änderungen enthalten und gehört deshalb zur alten Datei.
		for _, suffix := range []string{"-wal", "-shm", ""} {
			if err := os.Rename(target+suffix, previous+suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
				return "", fmt.Errorf("bestehende datenbank umbenennen: %w", err)
			}
		}
	}
	if err := os.Rename(staged, target); err != nil {
		return previous, fmt.Errorf("datenbank einsetzen: %w", err)
	}
	return previous, nil
}

// unpack nimmt nur erwartete Dateien an. Aus einem Namen im Archiv wird höchstens eine geprüfte Prüfsumme.
func unpack(r io.Reader, dbPath, blobDir string) (m Manifest, err error) {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return m, fmt.Errorf("sicherung lesen: %w", err)
	}
	tr := tar.NewReader(gz)
	var hasManifest, hasDB bool
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return m, fmt.Errorf("sicherung lesen: %w", err)
		}
		switch {
		case h.Name == manifestName && !hasManifest:
			if err := json.NewDecoder(io.LimitReader(tr, 1<<20)).Decode(&m); err != nil {
				return m, fmt.Errorf("manifest lesen: %w", err)
			}
			hasManifest = true
		case h.Name == store.DBFile && !hasDB:
			f, err := os.OpenFile(dbPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
			if err != nil {
				return m, err
			}
			_, copyErr := io.Copy(f, tr)
			if err := errors.Join(copyErr, f.Sync(), f.Close()); err != nil {
				return m, fmt.Errorf("datenbank entpacken: %w", err)
			}
			hasDB = true
		case strings.HasPrefix(h.Name, blobPrefix) && blob.ValidSum(h.Name[len(blobPrefix):]):
			if err := unpackBlob(tr, blobDir, h.Name[len(blobPrefix):]); err != nil {
				return m, err
			}
		default:
			return m, fmt.Errorf("unerwartete datei in der sicherung: %q", h.Name)
		}
	}
	if !hasManifest || !hasDB {
		return m, errors.New("die sicherung ist unvollständig")
	}
	return m, nil
}

func unpackBlob(r io.Reader, dir, sum string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, sum), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	h := sha256.New()
	_, copyErr := io.Copy(io.MultiWriter(f, h), r)
	if err := errors.Join(copyErr, f.Sync(), f.Close()); err != nil {
		return fmt.Errorf("dateiinhalt entpacken: %w", err)
	}
	if hex.EncodeToString(h.Sum(nil)) != sum {
		return fmt.Errorf("dateiinhalt %s ist beschädigt", sum)
	}
	return nil
}

// writeBlobs hängt alle Dateiinhalte an, die die gesicherte Datenbank nennt.
func writeBlobs(ctx context.Context, tw *tar.Writer, blobs blob.Store, sums []string) error {
	for _, sum := range sums {
		o, err := blobs.Open(ctx, sum)
		if err != nil {
			return err
		}
		size, err := o.Seek(0, io.SeekEnd)
		if err == nil {
			_, err = o.Seek(0, io.SeekStart)
		}
		if err == nil {
			err = tw.WriteHeader(&tar.Header{Name: blobPrefix + sum, Mode: 0o600, Size: size, ModTime: time.Now()})
		}
		if err == nil {
			_, err = io.Copy(tw, o)
		}
		if err := errors.Join(err, o.Close()); err != nil {
			return fmt.Errorf("dateiinhalt %s sichern: %w", sum, err)
		}
	}
	return nil
}

// Verify liest eine Sicherung ganz und vergleicht alle Prüfsummen, ohne etwas zu entpacken.
func Verify(ctx context.Context, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("sicherung lesen: %w", err)
	}
	var m Manifest
	dbSum := ""
	tr := tar.NewReader(gz)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("sicherung lesen: %w", err)
		}
		if h.Name == manifestName {
			if err := json.NewDecoder(io.LimitReader(tr, 1<<20)).Decode(&m); err != nil {
				return fmt.Errorf("manifest lesen: %w", err)
			}
			continue
		}
		hash := sha256.New()
		if _, err := io.Copy(hash, tr); err != nil {
			return fmt.Errorf("%s lesen: %w", h.Name, err)
		}
		sum := hex.EncodeToString(hash.Sum(nil))
		if h.Name == store.DBFile {
			dbSum = sum
		} else if h.Name != blobPrefix+sum {
			return fmt.Errorf("%s ist beschädigt", h.Name)
		}
	}
	// Erst am Ende des Stroms prüft gzip seine eigene Prüfsumme.
	if _, err := io.Copy(io.Discard, gz); err != nil {
		return fmt.Errorf("sicherung lesen: %w", err)
	}
	if dbSum == "" || dbSum != m.DBSHA256 {
		return errors.New("die datenbank in der sicherung ist beschädigt")
	}
	return nil
}

func fileHash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
