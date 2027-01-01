package entrytype_test

import (
	"errors"
	"testing"

	"racklore/internal/access"
	"racklore/internal/entrytype"
	"racklore/internal/node"
	"racklore/internal/problem"
	"racklore/internal/testdb"
)

func TestCustomTypeLifecycle(t *testing.T) {
	db, _ := testdb.New(t)
	types, nodes := entrytype.NewService(db), node.NewService(db)
	admin := access.NewViewer("", access.Grants{Admin: true})
	ctx := t.Context()

	created, err := types.Create(ctx, admin, entrytype.Type{Name: "Drucker", Icon: "device", Fields: []entrytype.Field{
		{Label: "Toner", Kind: entrytype.KindSelect, Options: []string{" schwarz ", "schwarz", "farbig"}, Required: true},
		{Label: "Raum", Kind: entrytype.KindText}}})
	if err != nil {
		t.Fatal(err)
	}
	if got := created.Fields[0].Options; len(got) != 2 || got[0] != "schwarz" {
		t.Fatalf("Optionen: %q", got)
	}
	toner, room := created.Fields[0], created.Fields[1]

	if _, err := nodes.CreateEntry(ctx, admin, "", created.ID, node.Content{Title: "x"}); err == nil {
		t.Fatal("Pflichtfeld muss verlangt werden")
	}
	entry, err := nodes.CreateEntry(ctx, admin, "", created.ID, node.Content{Title: "x",
		Fields: map[string]string{toner.Key: "farbig", room.Key: "Keller"}})
	if err != nil {
		t.Fatal(err)
	}

	// Umbenennen und Umsortieren behält Werte, Entfernen löscht sie.
	room.Label = "Standort"
	created.Fields = []entrytype.Field{room}
	if _, err := types.Update(ctx, admin, created); err != nil {
		t.Fatal(err)
	}
	got, err := nodes.Entry(ctx, admin, entry.ID)
	if err != nil || got.Fields[room.Key] != "Keller" || len(got.Fields) != 1 {
		t.Fatalf("%v %v", got.Fields, err)
	}

	room.Kind = entrytype.KindNumber
	created.Fields = []entrytype.Field{room}
	var v problem.Validation
	if _, err := types.Update(ctx, admin, created); !errors.As(err, &v) || v[0].Code != "immutable" {
		t.Fatalf("Feldart darf sich nicht ändern: %v", err)
	}
	if err := types.Delete(ctx, admin, created.ID); !errors.Is(err, problem.ErrInUse) {
		t.Fatalf("erhalten %v", err)
	}
	if err := types.Delete(ctx, admin, "host"); !errors.Is(err, problem.ErrForbidden) {
		t.Fatalf("eingebaute Typen sind geschützt: %v", err)
	}
	if _, err := types.Create(ctx, access.Viewer{}, created); !errors.Is(err, problem.ErrForbidden) {
		t.Fatalf("nur Admins: %v", err)
	}
}
