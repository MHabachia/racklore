package secret

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestBox(t *testing.T) {
	dir := t.TempDir()
	first, err := Load(nil, dir)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, fileName))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("schlüsseldatei: %v %v", info, err)
	}
	sealed := first.Seal("totp:a", []byte("geheim"))
	if bytes.Contains(sealed, []byte("geheim")) {
		t.Fatal("klartext im ergebnis")
	}

	again, err := Load(nil, dir)
	if err != nil {
		t.Fatal(err)
	}
	if plain, err := again.Open("totp:a", sealed); err != nil || string(plain) != "geheim" {
		t.Fatalf("nach neustart: %q %v", plain, err)
	}
	if _, err := again.Open("totp:b", sealed); err == nil {
		t.Fatal("anderer zweck muss scheitern")
	}
	other, err := New(make([]byte, keySize))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.Open("totp:a", sealed); err == nil {
		t.Fatal("anderer schlüssel muss scheitern")
	}
}

func TestDamagedKeyFileIsNotReplaced(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, fileName)
	if err := os.WriteFile(path, []byte("kaputt"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(nil, dir); err == nil {
		t.Fatal("fehler erwartet")
	}
	if raw, _ := os.ReadFile(path); string(raw) != "kaputt" {
		t.Fatal("datei wurde überschrieben")
	}
}
