package node_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"racklore/internal/access"
	"racklore/internal/node"
	"racklore/internal/problem"
	"racklore/internal/testdb"
)

func TestReview(t *testing.T) {
	db, _ := testdb.New(t)
	s, admin := node.NewService(db), access.NewViewer("", access.Grants{Admin: true})
	s.ReviewDays = 180
	e, err := s.CreateEntry(t.Context(), admin, "", "host", node.Content{Title: "pve"})
	if err != nil {
		t.Fatal(err)
	}
	if want := e.UpdatedAt.AddDate(0, 0, 180); !e.Review.DueAt.Equal(want) {
		t.Fatalf("%v statt %v", e.Review.DueAt, want)
	}
	overdue := func(want int) {
		t.Helper()
		if list, err := s.Overdue(t.Context(), admin, 10); err != nil || len(list) != want {
			t.Fatalf("%d statt %d fällig, %v", len(list), want, err)
		}
	}
	overdue(0)
	s.SetNow(func() time.Time { return e.UpdatedAt.AddDate(0, 0, 200) })
	overdue(1)
	if list, err := s.Overdue(t.Context(), access.Viewer{}, 10); err != nil || len(list) != 0 {
		t.Fatalf("ohne Leserecht sichtbar: %v %v", list, err)
	}
	set := func(days *int) {
		t.Helper()
		if err := s.SetReviewDays(t.Context(), admin, e.ID, days); err != nil {
			t.Fatal(err)
		}
	}
	never, year := 0, 365
	set(&never)
	overdue(0)
	set(&year)
	overdue(0)
	set(nil)
	overdue(1)
	if err := s.MarkReviewed(t.Context(), admin, e.ID); err != nil {
		t.Fatal(err)
	}
	overdue(0)
	if again, err := s.Entry(t.Context(), admin, e.ID); err != nil || again.Review.At.IsZero() || again.Revision != 1 {
		t.Fatalf("%+v %v", again.Review, err)
	}
	if err := s.MarkReviewed(t.Context(), access.Viewer{}, e.ID); !errors.Is(err, problem.ErrNotFound) {
		t.Fatalf("%v", err)
	}
	bad := -1
	if err := s.SetReviewDays(t.Context(), admin, e.ID, &bad); err == nil {
		t.Fatal("negativ angenommen")
	}
}

func TestSecretHints(t *testing.T) {
	db, _ := testdb.New(t)
	s, admin := node.NewService(db), access.NewViewer("", access.Grants{Admin: true})
	body := "Zugang\n\nPasswort: Xk93-lLq2-Zz81\n"
	e, err := s.CreateEntry(t.Context(), admin, "", "host", node.Content{Title: "pve", Body: body})
	if err != nil {
		t.Fatal(err)
	}
	found, err := s.Secrets(t.Context(), admin, e.ID, body)
	if err != nil || len(found) != 1 || found[0].Line != 3 {
		t.Fatalf("%+v %v", found, err)
	}
	if strings.Contains(found[0].Fingerprint, "Xk93") {
		t.Fatal("der Fund enthält den Wert")
	}
	hints := func(v access.Viewer, want int) {
		t.Helper()
		if list, err := s.SecretHints(t.Context(), v); err != nil || len(list) != want {
			t.Fatalf("%v %v", list, err)
		}
	}
	hints(admin, 1)
	hints(access.Viewer{}, 0)
	if err := s.DismissSecret(t.Context(), admin, e.ID, found[0].Fingerprint); err != nil {
		t.Fatal(err)
	}
	hints(admin, 0)
	// Bestätigt bleibt bestätigt, auch nach dem nächsten Speichern. Ein neuer Wert meldet sich wieder.
	if e, err = s.UpdateEntry(t.Context(), admin, e.ID, e.Revision, node.Content{Title: "pve", Body: body + "\nmehr"}); err != nil {
		t.Fatal(err)
	}
	hints(admin, 0)
	if _, err = s.UpdateEntry(t.Context(), admin, e.ID, e.Revision, node.Content{Title: "pve", Body: "Passwort: Neu7-qqW2-8812"}); err != nil {
		t.Fatal(err)
	}
	hints(admin, 1)
}

func TestNulCharacter(t *testing.T) {
	db, _ := testdb.New(t)
	s, admin := node.NewService(db), access.NewViewer("", access.Grants{Admin: true})
	e, err := s.CreateEntry(t.Context(), admin, "", "host", node.Content{Title: "a\x00b", Body: "x\x00y"})
	if err != nil || e.Title != "ab" || e.Body != "x\uFFFDy" {
		t.Fatalf("%q %q %v", e.Title, e.Body, err)
	}
}
