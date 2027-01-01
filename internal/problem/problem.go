// Package problem enthält die Fehlerarten, die alle Fachmodule teilen.
package problem

import (
	"errors"
	"strings"
)

var (
	ErrNotFound      = errors.New("nicht gefunden")
	ErrForbidden     = errors.New("nicht erlaubt")
	ErrConflict      = errors.New("zwischenzeitlich geändert")
	ErrInUse         = errors.New("wird noch verwendet")
	ErrLastAdmin     = errors.New("danach gäbe es keinen aktiven Administrator")
	ErrTooLarge      = errors.New("zu groß")
	ErrStorageFull   = errors.New("speicher voll")
	ErrNotEmpty      = errors.New("ordner ist nicht leer")
	ErrParentDeleted = errors.New("der Ordner darüber liegt im Papierkorb")
	ErrCycle         = errors.New("ein Ordner kann nicht in sich selbst verschoben werden")
)

// FieldError beschreibt eine ungültige Eingabe. Code ist stabil und wird in der Oberfläche übersetzt.
type FieldError struct {
	Path string
	Code string
}

type Validation []FieldError

func (v Validation) Error() string {
	parts := make([]string, len(v))
	for i, f := range v {
		parts[i] = f.Path + ": " + f.Code
	}
	return "ungültige eingabe: " + strings.Join(parts, ", ")
}

func (v *Validation) Add(path, code string) { *v = append(*v, FieldError{path, code}) }

// Err liefert nil, wenn nichts beanstandet wurde.
func (v Validation) Err() error {
	if len(v) == 0 {
		return nil
	}
	return v
}

func Invalid(path, code string) error { return Validation{{path, code}} }
