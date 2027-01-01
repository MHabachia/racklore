// Package secret verschlüsselt Geheimnisse, die der Server im Klartext braucht und deshalb nicht hashen kann.
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	keySize  = 32
	fileName = "secret.key"
)

type Box struct{ aead cipher.AEAD }

func New(key []byte) (*Box, error) {
	if len(key) != keySize {
		return nil, fmt.Errorf("schlüssel muss %d byte lang sein", keySize)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead}, nil
}

// ParseKey liest einen Base64-Schlüssel, wie ihn "openssl rand -base64 32" erzeugt.
func ParseKey(s string) ([]byte, error) {
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(s))
	if err != nil || len(key) != keySize {
		return nil, errors.New("32 zufällige byte in base64 erwartet, etwa aus: openssl rand -base64 32")
	}
	return key, nil
}

// Load nimmt den angegebenen Schlüssel oder den im Datenordner, der beim ersten Start entsteht.
func Load(key []byte, dataDir string) (*Box, error) {
	if key != nil {
		return New(key)
	}
	path := filepath.Join(dataDir, fileName)
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return create(path)
	}
	if err != nil {
		return nil, fmt.Errorf("schlüsseldatei lesen: %w", err)
	}
	if key, err = ParseKey(string(raw)); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return New(key)
}

func create(path string) (box *Box, err error) {
	key := make([]byte, keySize)
	rand.Read(key) // liefert seit Go 1.24 nie einen Fehler
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, fmt.Errorf("schlüsseldatei anlegen: %w", err)
	}
	_, werr := f.WriteString(base64.StdEncoding.EncodeToString(key) + "\n")
	if err := errors.Join(werr, f.Sync(), f.Close()); err != nil {
		os.Remove(path) // eine halbe Schlüsseldatei würde jeden weiteren Start verhindern
		return nil, fmt.Errorf("schlüsseldatei schreiben: %w", err)
	}
	return New(key)
}

// Seal bindet den Inhalt an purpose, damit ein Wert nicht an anderer Stelle untergeschoben werden kann.
func (b *Box) Seal(purpose string, plain []byte) []byte {
	return b.aead.Seal(nil, nil, plain, []byte(purpose))
}

func (b *Box) Open(purpose string, sealed []byte) ([]byte, error) {
	plain, err := b.aead.Open(nil, nil, sealed, []byte(purpose))
	if err != nil {
		return nil, errors.New("geheimnis nicht lesbar: der schlüssel passt nicht zur datenbank")
	}
	return plain, nil
}
