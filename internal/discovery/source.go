package discovery

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"racklore/internal/access"
	"racklore/internal/outbound"
	"racklore/internal/problem"
)

const (
	maxSources      = 50
	maxToken        = 500
	MinInterval     = 300
	maxInterval     = 7 * 24 * 3600
	DefaultInterval = 900

	ClientsNone  = "none"
	ClientsWired = "wired"
	ClientsAll   = "all"
)

var clientModes = []string{ClientsNone, ClientsWired, ClientsAll}

type Config struct {
	URLs []string `json:"urls"` // bei einem Cluster mehrere, die erste erreichbare zählt
	// Fingerprints sind bestätigte Zertifikate. Leer: Das Zertifikat muss von einer bekannten Stelle stammen.
	Fingerprints []string `json:"fingerprints"`
	Site         string   `json:"site,omitempty"`    // nur UniFi
	Clients      string   `json:"clients,omitempty"` // UniFi und FRITZ!Box
	Address      string   `json:"address,omitempty"` // nur Docker: IP des Hosts
	User         string   `json:"user,omitempty"`    // FRITZ!Box: Benutzer, OPNsense: API-Schlüssel
	DHCP         string   `json:"dhcp,omitempty"`    // nur OPNsense: Dienst, der die Namen kennt
}

type Source struct {
	ID          string
	Kind        string
	Name        string
	Config      Config
	Secret      []byte // verschlüsselt
	Interval    int    // Sekunden, 0: nur von Hand
	NextAt      time.Time
	ScannedAt   time.Time // letzter Versuch
	SucceededAt time.Time
	Error       string
	Fails       int
	Hints       []Hint
	CreatedAt   time.Time

	Count   int  // gelesene Objekte
	Running bool // wird gerade gelesen
}

func (s *Service) Sources(ctx context.Context, v access.Viewer) (out []Source, err error) {
	if !v.IsAdmin() {
		return nil, problem.ErrForbidden
	}
	// Erst fragen, dann lesen: Endet ein Scan dazwischen, gälte sonst der alte Stand als sein Ergebnis.
	s.mu.Lock()
	running := maps.Clone(s.running)
	s.mu.Unlock()
	err = s.store.ViewDiscovery(ctx, func(tx Tx) error { out, err = tx.Sources(); return err })
	for i := range out {
		out[i].Running = running[out[i].ID]
	}
	return out, err
}

func find(list []Source, id string) (Source, error) {
	if i := slices.IndexFunc(list, func(x Source) bool { return x.ID == id }); i >= 0 {
		return list[i], nil
	}
	return Source{}, problem.ErrNotFound
}

// SaveSource legt an oder ändert. Ohne token bleibt das bisherige, solange sich kein Server ändert.
func (s *Service) SaveSource(ctx context.Context, v access.Viewer, in Source, token *string) (out Source, err error) {
	if !v.IsAdmin() {
		return out, problem.ErrForbidden
	}
	err = s.store.UpdateDiscovery(ctx, func(tx Tx) error {
		all, err := tx.Sources()
		if err != nil {
			return err
		}
		action := "source.update"
		if in.ID == "" {
			if len(all) >= maxSources {
				return problem.Invalid("name", "too_many")
			}
			action = "source.create"
		}
		if out, _, err = s.prepare(all, in, token); err != nil {
			return err
		}
		out.NextAt = s.now()
		if err := tx.SaveSource(out); err != nil {
			return err
		}
		return tx.Audit(v.UserID(), action, out.ID, map[string]any{"name": out.Name, "kind": out.Kind})
	})
	return out, err
}

// prepare prüft die Angaben und ergänzt sie um das Gespeicherte. plain ist das Zugangstoken im Klartext.
func (s *Service) prepare(all []Source, in Source, token *string) (out Source, plain string, err error) {
	var old Source
	if in.ID != "" {
		if old, err = find(all, in.ID); err != nil {
			return in, "", err
		}
		in.Kind = old.Kind
	}
	var bad problem.Validation
	kind, ok := kinds[in.Kind]
	if !ok {
		return in, "", problem.Invalid("kind", "invalid_option")
	}
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	if in.Name == "" {
		bad.Add("name", "required")
	} else if utf8.RuneCountInString(in.Name) > 100 {
		bad.Add("name", "too_long")
	}
	if in.Interval != 0 && (in.Interval < MinInterval || in.Interval > maxInterval) {
		bad.Add("interval", "invalid_number")
	}
	in.Config = cleanConfig(kind, in.Config, &bad)

	if in.ID == "" {
		out = Source{ID: uuid.NewV7().String(), CreatedAt: s.now(), Secret: []byte{}, Hints: []Hint{}}
	} else {
		out = old
	}
	if kind.token != nil {
		switch {
		case token != nil && strings.TrimSpace(*token) != "":
			var code string
			plain, code = kind.token(*token)
			if code != "" {
				bad.Add("token", code)
			}
			out.Secret = s.box.Seal(purpose(out.ID), []byte(plain))
		case len(old.Secret) == 0 || !knownHosts(old.Config.URLs, in.Config.URLs):
			bad.Add("token", "required") // ein gespeichertes Token geht nie an einen anderen Server
		default:
			raw, err := s.box.Open(purpose(old.ID), old.Secret)
			if err != nil {
				bad.Add("token", "unreadable")
			}
			plain = string(raw)
		}
	}
	out.Kind, out.Name, out.Config, out.Interval = in.Kind, in.Name, in.Config, in.Interval
	return out, plain, bad.Err()
}

func purpose(id string) string { return "source:" + id }

func cleanConfig(kind kind, c Config, bad *problem.Validation) Config {
	out := Config{URLs: []string{}, Fingerprints: []string{}}
	for _, raw := range c.URLs {
		if raw = strings.TrimRight(strings.TrimSpace(raw), "/"); raw == "" {
			continue
		}
		u, err := url.Parse(raw)
		plain := kind.plainHTTP && err == nil && u.Scheme == "http"
		if err != nil || len(raw) > 500 || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.Scheme != "https" && !plain {
			code := "invalid_url"
			if err == nil && u.Scheme == "http" {
				code = "https_required"
			}
			bad.Add("urls", code)
			break
		}
		out.URLs = append(out.URLs, raw)
	}
	switch {
	case len(out.URLs) == 0 && len(*bad) == 0:
		bad.Add("urls", "required")
	case len(out.URLs) > 32, len(out.URLs) > 1 && !kind.cluster:
		bad.Add("urls", "too_many")
	}
	for _, f := range c.Fingerprints {
		f = strings.ToLower(strings.NewReplacer(":", "", " ", "").Replace(f))
		if len(f) != 64 || strings.Trim(f, "0123456789abcdef") != "" || len(out.Fingerprints) >= 32 {
			bad.Add("fingerprints", "invalid_option")
			break
		}
		out.Fingerprints = append(out.Fingerprints, f)
	}
	if kind.config != nil {
		kind.config(c, &out, bad)
	}
	return out
}

func knownHosts(old, new []string) bool {
	known := map[string]bool{}
	for _, raw := range old {
		if u, err := url.Parse(raw); err == nil {
			known[strings.ToLower(u.Host)] = true
		}
	}
	for _, raw := range new {
		if u, err := url.Parse(raw); err != nil || !known[strings.ToLower(u.Host)] {
			return false
		}
	}
	return true
}

func (s *Service) DeleteSource(ctx context.Context, v access.Viewer, id string) error {
	if !v.IsAdmin() {
		return problem.ErrForbidden
	}
	s.apply.Lock() // nicht mitten in einem Abgleich
	defer s.apply.Unlock()
	return s.store.UpdateDiscovery(ctx, func(tx Tx) error {
		if err := tx.DeleteSource(id); err != nil {
			return err
		}
		return tx.Audit(v.UserID(), "source.delete", id, nil)
	})
}

// Certificate gehört zu einem Server, dessen Zertifikat erst jemand bestätigen muss.
type Certificate struct {
	URL         string
	Fingerprint string
	Subject     string
	Issuer      string
	NotAfter    time.Time
}

// Trial ist das Ergebnis eines Verbindungstests.
type Trial struct {
	Error        string // leer: gelungen
	Version      string
	Count        int
	Hints        []Hint
	Certificates []Certificate
}

// Try liest einmal, ohne etwas zu speichern.
func (s *Service) Try(ctx context.Context, v access.Viewer, in Source, token *string) (t Trial, err error) {
	if !v.IsAdmin() {
		return t, problem.ErrForbidden
	}
	var all []Source
	if err := s.store.ViewDiscovery(ctx, func(tx Tx) error { all, err = tx.Sources(); return err }); err != nil {
		return t, err
	}
	src, plain, err := s.prepare(all, in, token)
	if err != nil {
		return t, err
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	t = Trial{Hints: []Hint{}, Certificates: []Certificate{}}
	snap, err := s.collect(ctx, src, plain)
	if err != nil {
		if t.Error = reason(err); t.Error == "certificate" {
			t.Certificates = s.certificates(ctx, src.Config)
		}
		s.log.InfoContext(ctx, "quelle testen", "art", src.Kind, "fehler", err)
		return t, nil
	}
	t.Version, t.Count, t.Hints = snap.version, len(snap.objects), append(t.Hints, snap.hints...)
	return t, nil
}

func (s *Service) certificates(ctx context.Context, c Config) []Certificate {
	out := []Certificate{}
	for _, raw := range c.URLs {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" {
			continue
		}
		cert, err := s.guard.Certificate(ctx, net.JoinHostPort(u.Hostname(), cmp.Or(u.Port(), "443")))
		if err != nil {
			continue // dieser Server antwortet nicht, die anderen lassen sich trotzdem bestätigen
		}
		if f := outbound.Fingerprint(cert); !slices.Contains(c.Fingerprints, f) {
			out = append(out, Certificate{raw, f, clean(cert.Subject.String()), clean(cert.Issuer.String()), cert.NotAfter})
		}
	}
	return out
}

// failure ist eine Ursache, die outbound nicht kennt. Der Text ist zugleich der Schlüssel für die Übersetzung.
type failure string

func (f failure) Error() string { return string(f) }

const (
	errUnauthorized failure = "unauthorized"
	errDenied       failure = "denied"
	errNotFound     failure = "not_found"
	errStatus       failure = "http_status"
	errFormat       failure = "format"
	errTooLarge     failure = "too_large"
	errTooOld       failure = "too_old"
	errNoSite       failure = "no_site"
	errManySites    failure = "many_sites"
	errSecret       failure = "secret"
)

func reason(err error) string {
	var f failure
	if errors.As(err, &f) {
		return string(f)
	}
	return outbound.Reason(err)
}

func (s *Service) collect(ctx context.Context, src Source, token string) (*snapshot, error) {
	c := newConn(s.guard, src.Config)
	defer c.client.CloseIdleConnections()
	kind, ok := kinds[src.Kind]
	if !ok {
		return nil, fmt.Errorf("unbekannte art %q", src.Kind)
	}
	if kind.auth != nil {
		kind.auth(c, src.Config, token)
	}
	snap, err := kind.read(ctx, c, src.Config)
	if err != nil {
		return nil, err
	}
	if len(snap.objects) > maxObjects {
		return nil, errTooLarge
	}
	for i := range snap.objects {
		tidy(&snap.objects[i])
	}
	return snap, nil
}

// Go liest fällige Quellen im Hintergrund, bis der Server endet.
func (s *Service) Go(every time.Duration) { s.wg.Go(func() { s.run(every) }) }

func (s *Service) run(every time.Duration) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		if err := s.startDue(); err != nil && s.ctx.Err() == nil {
			s.log.Error("fällige quellen lesen", "fehler", err)
		}
		select {
		case <-s.ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// Wait wartet auf laufende Scans. Danach greift die Erkennung nicht mehr auf die Datenbank zu.
func (s *Service) Wait() { s.wg.Wait() }

func (s *Service) startDue() error {
	var all []Source
	err := s.store.ViewDiscovery(s.ctx, func(tx Tx) (err error) { all, err = tx.Sources(); return err })
	for _, src := range all {
		if src.Interval > 0 && !src.NextAt.After(s.now()) {
			s.start(src.ID)
		}
	}
	return err
}

// Scan liest eine Quelle sofort, im Hintergrund.
func (s *Service) Scan(ctx context.Context, v access.Viewer, id string) error {
	if !v.IsAdmin() {
		return problem.ErrForbidden
	}
	return s.store.ViewDiscovery(ctx, func(tx Tx) error {
		all, err := tx.Sources()
		if err != nil {
			return err
		}
		if _, err = find(all, id); err == nil {
			s.start(id)
		}
		return err
	})
}

func (s *Service) start(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running[id] || s.ctx.Err() != nil {
		return
	}
	s.running[id] = true
	s.wg.Go(func() {
		defer func() {
			s.mu.Lock()
			delete(s.running, id)
			s.mu.Unlock()
		}()
		if err := s.scan(s.ctx, id); err != nil && s.ctx.Err() == nil {
			s.log.Error("quelle lesen", "quelle", id, "fehler", err)
		}
	})
}
