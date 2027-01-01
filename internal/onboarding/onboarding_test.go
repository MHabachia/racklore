package onboarding_test

import (
	"context"
	"testing"

	"racklore/internal/access"
	"racklore/internal/backup"
	"racklore/internal/discovery"
	"racklore/internal/notify"
	"racklore/internal/onboarding"
	"racklore/internal/testdb"
)

type nothing struct{}

func (nothing) Sources(context.Context, access.Viewer) ([]discovery.Source, error) { return nil, nil }
func (nothing) List(context.Context, access.Viewer) ([]notify.Webhook, error)      { return nil, nil }
func (nothing) Status(context.Context, access.Viewer) (backup.Status, error) {
	return backup.Status{}, nil
}

// Wer von einer älteren Version kommt, hat Racklore längst eingerichtet.
func TestExistingInstallationStaysQuiet(t *testing.T) {
	db, _ := testdb.New(t)
	s := onboarding.NewService(db, nil, nothing{}, nothing{}, nothing{})
	admin := access.NewViewer("", access.Grants{Admin: true})
	shown := func(want bool) {
		t.Helper()
		st, err := s.State(t.Context(), admin)
		if err != nil || st.Shown != want {
			t.Fatalf("shown = %v, %v", st.Shown, err)
		}
	}
	shown(false)
	if err := s.Show(t.Context(), admin, true); err != nil {
		t.Fatal(err)
	}
	shown(true)
}
