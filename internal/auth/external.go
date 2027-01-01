package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"racklore/internal/problem"
)

const (
	ProviderOIDC = "oidc"
	ProviderLDAP = "ldap"
	ProviderSAML = "saml"
)

var (
	ErrProvider       = errors.New("anmeldedienst nicht erreichbar oder falsch eingerichtet")
	ErrFlow           = errors.New("anmeldung über den dienst abgelaufen oder ungültig")
	ErrAccountExists  = errors.New("ein anderes konto trägt diesen namen")
	ErrNoAccount      = errors.New("für diese anmeldung gibt es kein konto")
	ErrAlreadyLinked  = errors.New("bereits mit einem anderen konto verknüpft")
	ErrLastCredential = errors.New("letzte anmeldemöglichkeit")
)

// Identity ist das Ergebnis einer erfolgreichen Prüfung durch einen externen Dienst.
type Identity struct {
	Provider    string
	Subject     string // unveränderliche Kennung beim Dienst, nie der Anzeigename
	Username    string
	DisplayName string
	Groups      []string
}

type External struct {
	OIDC *OIDC
	LDAP *LDAP
	SAML *SAML

	GroupRoles  map[string]string // Gruppe beim Dienst → Rollenname
	DefaultRole string            // Rollenname für neue Konten, leer = keine Rolle
	AllowSignup bool              // unbekannte Benutzer automatisch anlegen
	Log         *slog.Logger
}

type ExternalStore interface {
	IdentityUser(ctx context.Context, provider, subject string) (User, error)
	// InsertExternalUser scheitert mit ErrAccountExists, wenn der Name vergeben ist.
	InsertExternalUser(ctx context.Context, u User, id Identity, roles []string, at time.Time) error
	LinkIdentity(ctx context.Context, userID string, id Identity, at time.Time) error
	// UnlinkIdentity scheitert mit ErrLastCredential, wenn danach keine Anmeldung mehr möglich wäre.
	UnlinkIdentity(ctx context.Context, userID, provider string) error
	Identities(ctx context.Context, userID string) ([]string, error)
	// SyncRoles gleicht nur die verwalteten Rollen ab. Der letzte Administrator behält seine Rolle.
	SyncRoles(ctx context.Context, userID string, managed, granted []string) error
}

// UseExternal schaltet externe Anmeldungen ein. Es muss vor der ersten Anfrage aufgerufen werden.
func (s *Service) UseExternal(e External) { s.external = e }

func (s *Service) External() External { return s.external }

// loginExternal ordnet eine geprüfte Identität einem Konto zu. Ein gleichnamiges Konto wird nie übernommen:
// Sonst könnte sich jeder, der beim Dienst einen Namen frei wählen darf, als Administrator anmelden.
func (s *Service) loginExternal(ctx context.Context, id Identity) (User, error) {
	u, err := s.store.IdentityUser(ctx, id.Provider, id.Subject)
	if errors.Is(err, problem.ErrNotFound) {
		if u, err = s.signup(ctx, id); err != nil {
			return User{}, err
		}
	} else if err != nil {
		return User{}, err
	}
	if u.Disabled {
		return User{}, ErrCredentials
	}
	if len(s.external.GroupRoles) > 0 {
		if err := s.syncRoles(ctx, u, id.Groups); err != nil {
			return User{}, err
		}
		return s.store.UserByID(ctx, u.ID)
	}
	return u, nil
}

func (s *Service) signup(ctx context.Context, id Identity) (User, error) {
	if !s.external.AllowSignup || s.SetupToken() != "" {
		return User{}, ErrNoAccount
	}
	name := strings.TrimSpace(id.Username)
	if !usernamePattern.MatchString(name) {
		s.external.Log.Warn("externe anmeldung ohne brauchbaren benutzernamen", "dienst", id.Provider)
		return User{}, ErrNoAccount
	}
	display := strings.TrimSpace(id.DisplayName)
	if display == "" || utf8.RuneCountInString(display) > 100 {
		display = name
	}
	var roles []string
	if s.external.DefaultRole != "" {
		var err error
		if roles, err = s.roleIDs(ctx, []string{s.external.DefaultRole}); err != nil {
			return User{}, err
		}
	}
	u := User{ID: uuid.NewV7().String(), Username: name, DisplayName: display}
	if err := s.store.InsertExternalUser(ctx, u, id, roles, s.now()); err != nil {
		return User{}, err
	}
	if err := s.store.AuditAuth(ctx, u.ID, "user.signup", u.ID, map[string]any{"username": name, "provider": id.Provider}); err != nil {
		return User{}, err
	}
	return s.store.UserByID(ctx, u.ID)
}

func (s *Service) syncRoles(ctx context.Context, u User, groups []string) error {
	var managed, granted []string
	for group, role := range s.external.GroupRoles {
		managed = append(managed, role)
		if slices.Contains(groups, group) {
			granted = append(granted, role)
		}
	}
	managedIDs, err := s.roleIDs(ctx, managed)
	if err != nil {
		return err
	}
	grantedIDs, err := s.roleIDs(ctx, granted)
	if err != nil {
		return err
	}
	return s.store.SyncRoles(ctx, u.ID, managedIDs, grantedIDs)
}

// roleIDs übersetzt die Namen aus der Konfiguration. Unbekannte vergeben nichts und stehen im Protokoll.
func (s *Service) roleIDs(ctx context.Context, names []string) ([]string, error) {
	roles, err := s.store.Roles(ctx)
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for _, name := range names {
		i := slices.IndexFunc(roles, func(r Role) bool { return strings.EqualFold(r.Name, name) })
		if i < 0 {
			s.external.Log.Warn("konfigurierte rolle gibt es nicht", "rolle", name)
			continue
		}
		ids = append(ids, roles[i].ID)
	}
	return ids, nil
}

func (s *Service) Identities(ctx context.Context, u User) ([]string, error) {
	return s.store.Identities(ctx, u.ID)
}

func (s *Service) Unlink(ctx context.Context, u User, provider string) error {
	if err := s.store.UnlinkIdentity(ctx, u.ID, provider); err != nil {
		return err
	}
	return s.store.AuditAuth(ctx, u.ID, "identity.unlink", u.ID, map[string]any{"provider": provider})
}

func (s *Service) link(ctx context.Context, userID string, id Identity) error {
	if err := s.store.LinkIdentity(ctx, userID, id, s.now()); err != nil {
		return err
	}
	return s.store.AuditAuth(ctx, userID, "identity.link", userID, map[string]any{"provider": id.Provider})
}

// LinkLDAP verknüpft das eigene Konto nach Prüfung der LDAP-Zugangsdaten.
func (s *Service) LinkLDAP(ctx context.Context, ip netip.Addr, u User, username, password string) error {
	if s.external.LDAP == nil {
		return problem.ErrNotFound
	}
	if err := s.throttle("login|"+ipKey(ip)+"|"+UsernameKey(username), limitPerUser); err != nil {
		return err
	}
	id, err := s.external.LDAP.Verify(ctx, username, password)
	if errors.Is(err, ErrCredentials) {
		return problem.Invalid("password", "wrong_password")
	}
	if err != nil {
		return s.providerFailed(ProviderLDAP, err)
	}
	return s.link(ctx, u.ID, id)
}

func (s *Service) providerFailed(provider string, err error) error {
	s.external.Log.Error("externe anmeldung fehlgeschlagen", "dienst", provider, "fehler", err)
	return ErrProvider
}

const (
	flowTTL  = 10 * time.Minute
	maxFlows = 10_000
)

// flow ist eine begonnene Anmeldung bei einem Dienst mit Weiterleitung. Sie gilt genau einmal
// und nur in dem Browser, der sie begonnen hat.
type flow struct {
	provider string
	browser  string // Inhalt des Cookies
	next     string
	linkUser string // gesetzt: verknüpfen statt anmelden
	nonce    string
	verifier string
	request  string // SAML-Anfrage-ID
	expires  time.Time
}

// Started sagt dem Browser, wohin es geht und welches Cookie ihn wiedererkennt.
type Started struct {
	URL     string
	Browser string
	Expires time.Time
}

// Start beginnt eine Anmeldung oder, mit linkUser, eine Verknüpfung.
func (s *Service) Start(ctx context.Context, ip netip.Addr, provider, next, linkUser string) (Started, error) {
	if err := s.throttle("flow|"+ipKey(ip), limitPerIP); err != nil {
		return Started{}, err
	}
	f := flow{provider: provider, browser: rand.Text(), next: LocalPath(next), linkUser: linkUser, expires: s.now().Add(flowTTL)}
	state := rand.Text()
	var target string
	var err error
	switch {
	case provider == ProviderOIDC && s.external.OIDC != nil:
		f.nonce = rand.Text()
		target, f.verifier, err = s.external.OIDC.start(ctx, state, f.nonce)
	case provider == ProviderSAML && s.external.SAML != nil:
		target, f.request, err = s.external.SAML.start(ctx, state)
	default:
		return Started{}, problem.ErrNotFound
	}
	if err != nil {
		return Started{}, s.providerFailed(provider, err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, old := range s.flows {
		if !s.now().Before(old.expires) || len(s.flows) >= maxFlows {
			delete(s.flows, k)
		}
	}
	s.flows[state] = f
	return Started{URL: target, Browser: f.browser, Expires: f.expires}, nil
}

// takeFlow verbraucht die Anmeldung, auch wenn sie danach scheitert.
func (s *Service) takeFlow(provider, state, browser string) (flow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.flows[state]
	if !ok || f.provider != provider || browser == "" || subtle.ConstantTimeCompare([]byte(f.browser), []byte(browser)) != 1 {
		return flow{}, ErrFlow
	}
	delete(s.flows, state)
	if !s.now().Before(f.expires) {
		return flow{}, ErrFlow
	}
	return f, nil
}

// Finished ist das Ende einer Weiterleitungsanmeldung. Beim Verknüpfen bleibt Login leer.
type Finished struct {
	Login Login
	Next  string
}

func (s *Service) FinishOIDC(ctx context.Context, ip netip.Addr, browser string, q url.Values) (Finished, error) {
	f, err := s.takeFlow(ProviderOIDC, q.Get("state"), browser)
	if err != nil {
		return Finished{}, err
	}
	if q.Get("error") != "" {
		return Finished{}, ErrCredentials // beim Dienst abgebrochen oder abgelehnt
	}
	id, err := s.external.OIDC.finish(ctx, q.Get("code"), f.nonce, f.verifier)
	if err != nil {
		return Finished{}, s.providerFailed(ProviderOIDC, err)
	}
	return s.finish(ctx, ip, f, id)
}

func (s *Service) FinishSAML(ctx context.Context, ip netip.Addr, browser string, r *http.Request) (Finished, error) {
	if s.external.SAML == nil {
		return Finished{}, problem.ErrNotFound
	}
	f, err := s.takeFlow(ProviderSAML, r.PostForm.Get("RelayState"), browser)
	if err != nil {
		return Finished{}, err
	}
	id, err := s.external.SAML.finish(ctx, r, f.request)
	if err != nil {
		return Finished{}, s.providerFailed(ProviderSAML, err)
	}
	return s.finish(ctx, ip, f, id)
}

func (s *Service) finish(ctx context.Context, ip netip.Addr, f flow, id Identity) (Finished, error) {
	if f.linkUser != "" {
		return Finished{Next: f.next}, s.link(ctx, f.linkUser, id)
	}
	u, err := s.loginExternal(ctx, id)
	if err != nil {
		return Finished{}, err
	}
	// Der zweite Faktor ist hier Sache des Dienstes.
	l, err := s.startSession(ctx, ip, u, id.Provider)
	return Finished{Login: l, Next: f.next}, err
}

// LocalPath lässt nur Pfade dieser Anwendung zu, damit niemand über einen präparierten Link nach außen gerät.
func LocalPath(p string) string {
	u, err := url.Parse(p)
	if err != nil || u.IsAbs() || u.Host != "" || !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.ContainsAny(p, "\\\r\n\t") {
		return "/"
	}
	return p
}
