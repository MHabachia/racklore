// Package update fragt GitHub nach neueren Versionen: auf Knopfdruck, täglich nur auf Wunsch. Installiert wird nichts.
package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"racklore/internal/access"
	"racklore/internal/outbound"
	"racklore/internal/problem"
)

const (
	settingKey = "updates"
	// Die Reihenfolge der Liste folgt nicht den Versionen, und „latest“ kennt keine Vorabversionen. Deshalb die ganze Seite.
	feed     = "https://api.github.com/repos/MHabachia/racklore/releases?per_page=100"
	maxBytes = 8 << 20
	timeout  = 15 * time.Second
	pause    = time.Minute // GitHub erlaubt 60 Abfragen je Stunde und Anschluss
	daily    = 24 * time.Hour
)

// Fehler, die nicht von der Verbindung kommen. Die übrigen nennt outbound.Reason.
var (
	errUnversioned = errors.New("unversioned")
	errLimited     = errors.New("rate_limited")
	errStatus      = errors.New("http_status")
	errFormat      = errors.New("format")
)

type Store interface {
	ReadSetting(ctx context.Context, key string) (string, error)
	WriteSetting(ctx context.Context, key, value string) error
}

type Release struct {
	Version   string    `json:"version"`
	Published time.Time `json:"published"`
}

// state liegt als JSON in den Einstellungen.
type state struct {
	Auto      bool      `json:"auto"`
	CheckedAt time.Time `json:"checkedAt,omitzero"`
	Error     string    `json:"error,omitempty"`
	Latest    Release   `json:"latest,omitzero"` // höchste passende Version bei der letzten gelungenen Suche
}

type Status struct {
	Auto      bool
	CheckedAt time.Time // auch nach einem Fehlschlag, null ohne Suche
	Error     string
	Newer     *Release // nil, wenn nichts Neueres bekannt ist
}

type Service struct {
	// Feed ist die Adresse der Liste. Nur Tests ändern sie.
	Feed    string
	Now     func() time.Time
	version string
	store   Store
	client  *http.Client
	log     *slog.Logger

	checking sync.Mutex // immer nur eine Suche
	saving   sync.Mutex // Lesen und Schreiben der Einstellung gehören zusammen
}

func NewService(store Store, guard *outbound.Guard, version string, log *slog.Logger) *Service {
	return &Service{Feed: feed, Now: time.Now, version: version, store: store, client: guard.Client(timeout), log: log}
}

func (s *Service) Status(ctx context.Context, v access.Viewer) (Status, error) {
	if !v.IsAdmin() {
		return Status{}, problem.ErrForbidden
	}
	st, err := s.read(ctx)
	return s.status(st), err
}

// SetAuto schaltet die tägliche Suche ein oder aus.
func (s *Service) SetAuto(ctx context.Context, v access.Viewer, on bool) (Status, error) {
	if !v.IsAdmin() {
		return Status{}, problem.ErrForbidden
	}
	st, err := s.change(ctx, func(st *state) { st.Auto = on })
	return s.status(st), err
}

// Check sucht jetzt. Kurz nach der letzten Suche gilt deren Ergebnis weiter.
func (s *Service) Check(ctx context.Context, v access.Viewer) (Status, error) {
	if !v.IsAdmin() {
		return Status{}, problem.ErrForbidden
	}
	st, err := s.check(ctx, pause)
	return s.status(st), err
}

// Daily sucht höchstens einmal am Tag und nur, wenn es eingeschaltet ist.
func (s *Service) Daily(ctx context.Context) error {
	st, err := s.read(ctx)
	if err != nil || !st.Auto {
		return err
	}
	_, err = s.check(ctx, daily)
	return err
}

func (s *Service) check(ctx context.Context, wait time.Duration) (state, error) {
	s.checking.Lock()
	defer s.checking.Unlock()
	st, err := s.read(ctx)
	if err != nil {
		return st, err
	}
	// Liegt die letzte Suche in der Zukunft, wurde die Uhr gestellt.
	if age := s.Now().Sub(st.CheckedAt); age >= 0 && age < wait {
		return st, nil
	}
	latest, failure := s.fetch(ctx)
	if ctx.Err() != nil {
		return st, ctx.Err() // abgebrochen, der Versuch zählt nicht
	}
	if failure != nil {
		s.log.WarnContext(ctx, "nach updates suchen", "fehler", failure)
	}
	return s.change(ctx, func(st *state) {
		st.CheckedAt, st.Error = s.Now().UTC(), ""
		if failure != nil {
			st.Error = reason(failure)
			return // was schon gefunden wurde, bleibt gültig
		}
		st.Latest = latest
	})
}

// fetch liefert die höchste Version, die zu dieser Installation passt. Wer eine fertige Version benutzt, bekommt keine Vorabversion.
func (s *Service) fetch(ctx context.Context) (Release, error) {
	current, ok := parse(s.version)
	if !ok {
		return Release{}, errUnversioned
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.Feed, nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "racklore") // verlangt GitHub; die Version bleibt hier
	res, err := s.client.Do(req)
	if err != nil {
		return Release{}, err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusForbidden, http.StatusTooManyRequests:
		return Release{}, errLimited
	default:
		return Release{}, fmt.Errorf("%w: %d", errStatus, res.StatusCode)
	}
	var list []struct {
		Tag        string    `json:"tag_name"`
		Draft      bool      `json:"draft"`
		Prerelease bool      `json:"prerelease"`
		Published  time.Time `json:"published_at"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxBytes)).Decode(&list); err != nil {
		return Release{}, fmt.Errorf("%w: %w", errFormat, err)
	}
	var (
		best   Release
		top    number
		usable bool
	)
	for _, r := range list {
		n, ok := parse(r.Tag)
		if !ok || r.Draft {
			continue
		}
		usable = true
		if (r.Prerelease || len(n.pre) > 0) && len(current.pre) == 0 {
			continue
		}
		if best.Version == "" || n.compare(top) > 0 {
			best, top = Release{r.Tag, r.Published}, n
		}
	}
	if !usable {
		return Release{}, errFormat
	}
	return best, nil
}

func reason(err error) string {
	for _, known := range []error{errUnversioned, errLimited, errStatus, errFormat} {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	return outbound.Reason(err)
}

// status vergleicht mit der laufenden Version. So verschwindet der Hinweis nach einem Update ohne neue Suche.
func (s *Service) status(st state) Status {
	out := Status{Auto: st.Auto, CheckedAt: st.CheckedAt, Error: st.Error}
	current, ok := parse(s.version)
	if latest, valid := parse(st.Latest.Version); ok && valid && latest.compare(current) > 0 {
		out.Newer = &st.Latest
	}
	return out
}

func (s *Service) read(ctx context.Context) (state, error) {
	var st state
	raw, err := s.store.ReadSetting(ctx, settingKey)
	if err != nil || raw == "" {
		return st, err
	}
	if err := json.Unmarshal([]byte(raw), &st); err != nil {
		return state{}, fmt.Errorf("einstellung %s lesen: %w", settingKey, err)
	}
	return st, nil
}

func (s *Service) change(ctx context.Context, edit func(*state)) (state, error) {
	s.saving.Lock()
	defer s.saving.Unlock()
	st, err := s.read(ctx)
	if err != nil {
		return st, err
	}
	edit(&st)
	raw, err := json.Marshal(st)
	if err != nil {
		return st, err
	}
	return st, s.store.WriteSetting(ctx, settingKey, string(raw))
}
