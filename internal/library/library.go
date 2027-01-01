// Package library verwaltet Vorlagen je Eintragstyp und wiederverwendbare Textbausteine.
package library

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"racklore/internal/access"
	"racklore/internal/problem"
)

type Kind string

const (
	Template Kind = "template"
	Snippet  Kind = "snippet"

	maxBody = 256 << 10
)

type Text struct {
	ID        string    `json:"id"`
	Kind      Kind      `json:"kind" enum:"template,snippet"`
	TypeID    string    `json:"typeId" doc:"nur bei Vorlagen"`
	Name      string    `json:"name"`
	Body      string    `json:"body" doc:"Markdown"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type Store interface {
	LibraryItems(ctx context.Context) ([]Text, error)
	// SaveLibraryItem liefert problem.ErrNotFound, wenn ein zu ändernder Baustein fehlt.
	SaveLibraryItem(ctx context.Context, i Text, create bool, userID string) error
	DeleteLibraryItem(ctx context.Context, id, userID string) error
}

type Service struct{ store Store }

func NewService(s Store) *Service { return &Service{store: s} }

// List ist für alle Angemeldeten sichtbar, weil Bausteine in beliebigen Einträgen stehen können.
func (s *Service) List(ctx context.Context) ([]Text, error) { return s.store.LibraryItems(ctx) }

// Save legt an (ohne ID) oder ändert. Bausteine wirken überall, deshalb genügt kein Recht an einem Unterordner.
func (s *Service) Save(ctx context.Context, v access.Viewer, i Text) (Text, error) {
	if !CanEdit(v) {
		return Text{}, problem.ErrForbidden
	}
	var bad problem.Validation
	if i.Name = strings.Join(strings.Fields(i.Name), " "); i.Name == "" {
		bad.Add("name", "required")
	} else if utf8.RuneCountInString(i.Name) > 100 {
		bad.Add("name", "too_long")
	}
	if i.Body = strings.ReplaceAll(i.Body, "\r\n", "\n"); len(i.Body) > maxBody {
		bad.Add("body", "too_long")
	}
	if i.Kind != Template && i.Kind != Snippet {
		bad.Add("kind", "invalid_option")
	}
	if (i.Kind == Template) != (i.TypeID != "") {
		bad.Add("typeId", "invalid_option")
	}
	if err := bad.Err(); err != nil {
		return Text{}, err
	}
	create := i.ID == ""
	if create {
		i.ID = uuid.NewV7().String()
	}
	i.UpdatedAt = time.Now().UTC().Truncate(time.Millisecond)
	return i, s.store.SaveLibraryItem(ctx, i, create, v.UserID())
}

func (s *Service) Delete(ctx context.Context, v access.Viewer, id string) error {
	if !CanEdit(v) {
		return problem.ErrForbidden
	}
	return s.store.DeleteLibraryItem(ctx, id, v.UserID())
}

func CanEdit(v access.Viewer) bool { return v.Can(access.RootScope, access.Edit) }
