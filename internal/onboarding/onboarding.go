// Package onboarding sagt, was nach der Einrichtung noch zu tun ist. Jeder Haken folgt aus dem tatsächlichen Stand.
package onboarding

import (
	"context"
	"net/netip"
	"slices"

	"racklore/internal/access"
	"racklore/internal/backup"
	"racklore/internal/discovery"
	"racklore/internal/notify"
	"racklore/internal/problem"
)

// Ohne Eintrag stammt die Installation aus der Zeit vor den ersten Schritten und bekommt sie nicht ungefragt zu sehen.
const (
	settingKey = "onboarding"
	open       = "open"
	hidden     = "hidden"
)

type Store interface {
	ReadSetting(ctx context.Context, key string) (string, error)
	WriteSetting(ctx context.Context, key, value string) error
	// Filled sagt, ob es Einträge außer Netzen gibt und ob ein Netz einen Adressbereich hat.
	Filled(ctx context.Context) (entries, network bool, err error)
}

type (
	Sources interface {
		Sources(context.Context, access.Viewer) ([]discovery.Source, error)
	}
	Channels interface {
		List(context.Context, access.Viewer) ([]notify.Webhook, error)
	}
	Backups interface {
		Status(context.Context, access.Viewer) (backup.Status, error)
	}
)

type State struct {
	Shown      bool
	Allowed    []netip.Prefix // interne Netze, die Racklore erreichen darf
	Source     bool           // eine Quelle wurde schon einmal gelesen
	Entries    bool           // es gibt Einträge außer Netzen
	Network    bool           // ein Netz hat einen Adressbereich
	Backup     bool           // die letzte Sicherung ist gelungen und nicht zu alt
	SameDevice bool           // Sicherungen liegen auf demselben Datenträger wie die Daten
	Channel    bool           // mindestens ein Ziel für Meldungen ist aktiv
}

type Service struct {
	store    Store
	allowed  []netip.Prefix
	sources  Sources
	channels Channels
	backups  Backups
}

func NewService(store Store, allowed []netip.Prefix, sources Sources, channels Channels, backups Backups) *Service {
	return &Service{store, allowed, sources, channels, backups}
}

// Begin zeigt die ersten Schritte nach einer neuen Einrichtung.
func (s *Service) Begin(ctx context.Context) error {
	return s.store.WriteSetting(ctx, settingKey, open)
}

// Show blendet die ersten Schritte für alle Administratoren ein oder aus.
func (s *Service) Show(ctx context.Context, v access.Viewer, on bool) error {
	if !v.IsAdmin() {
		return problem.ErrForbidden
	}
	if on {
		return s.store.WriteSetting(ctx, settingKey, open)
	}
	return s.store.WriteSetting(ctx, settingKey, hidden)
}

func (s *Service) State(ctx context.Context, v access.Viewer) (State, error) {
	if !v.IsAdmin() {
		return State{}, problem.ErrForbidden
	}
	setting, err := s.store.ReadSetting(ctx, settingKey)
	if err != nil {
		return State{}, err
	}
	sources, err := s.sources.Sources(ctx, v)
	if err != nil {
		return State{}, err
	}
	channels, err := s.channels.List(ctx, v)
	if err != nil {
		return State{}, err
	}
	saved, err := s.backups.Status(ctx, v)
	if err != nil {
		return State{}, err
	}
	st := State{
		Shown:      setting == open,
		Allowed:    s.allowed,
		Source:     slices.ContainsFunc(sources, func(x discovery.Source) bool { return !x.SucceededAt.IsZero() }),
		Backup:     len(saved.Files) > 0 && saved.Last.Error == "" && !saved.Overdue,
		SameDevice: saved.SameDevice,
		Channel:    slices.ContainsFunc(channels, func(w notify.Webhook) bool { return w.Active }),
	}
	st.Entries, st.Network, err = s.store.Filled(ctx)
	return st, err
}
