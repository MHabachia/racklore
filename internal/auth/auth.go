// Package auth regelt Ersteinrichtung, Anmeldung und Sitzungen.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
	"uuid"

	"racklore/internal/problem"
	"racklore/internal/secret"
)

var (
	ErrCredentials = errors.New("anmeldung fehlgeschlagen")
	ErrSetupDone   = errors.New("einrichtung bereits abgeschlossen")
	ErrSetupToken  = errors.New("setup-token ungültig")
)

// RateLimitError nennt die Wartezeit bis zum nächsten erlaubten Versuch.
type RateLimitError struct{ RetryAfter time.Duration }

func (e RateLimitError) Error() string { return "zu viele versuche" }

const (
	limitWindow  = 15 * time.Minute
	limitPerUser = 5  // je Adresse und Benutzername
	limitPerIP   = 30 // je Adresse
)

type User struct {
	ID          string
	Username    string
	DisplayName string
	Disabled    bool
	Admin       bool
	Hash        string
}

type Store interface {
	HasUsers(ctx context.Context) (bool, error)
	// InsertUser legt einen Benutzer an. Bei onlyFirst scheitert es mit ErrSetupDone, wenn es schon einen gibt.
	InsertUser(ctx context.Context, u User, roles []string, onlyFirst bool, at time.Time) error
	UserByName(ctx context.Context, key string) (User, error)
	UserByID(ctx context.Context, id string) (User, error)
	// SetPassword ändert das Passwort und beendet alle Sitzungen außer keep. Mit revokeTokens enden auch alle API-Tokens.
	SetPassword(ctx context.Context, userID, hash string, keep []byte, revokeTokens bool) error
	InsertSession(ctx context.Context, hash []byte, userID string, created, expires time.Time) error
	Session(ctx context.Context, hash []byte) (userID string, expires time.Time, err error)
	ExtendSession(ctx context.Context, hash []byte, expires time.Time) error
	DeleteSession(ctx context.Context, hash []byte) error
	DeleteExpiredSessions(ctx context.Context, now time.Time) error
	AuditAuth(ctx context.Context, userID, action, subject string, detail map[string]any) error

	AccountStore
	TokenStore
	TOTPStore
	ExternalStore
}

type Service struct {
	store    Store
	hash     hasher
	limit    *limiter
	ttl      time.Duration
	now      func() time.Time
	box      *secret.Box
	external External

	mu         sync.Mutex
	challenges map[string]challenge
	flows      map[string]flow
	setupToken string // leer, sobald die Einrichtung abgeschlossen ist
	dummyHash  string
}

func NewService(ctx context.Context, s Store, box *secret.Box, ttl time.Duration) (*Service, error) {
	svc := &Service{store: s, box: box, challenges: map[string]challenge{}, flows: map[string]flow{}, hash: newHasher(), ttl: ttl, now: time.Now, limit: newLimiter(limitWindow, time.Now)}
	var err error
	if svc.dummyHash, err = svc.hash.hash(ctx, rand.Text()); err != nil {
		return nil, err
	}
	has, err := s.HasUsers(ctx)
	if err != nil {
		return nil, fmt.Errorf("benutzer prüfen: %w", err)
	}
	if !has {
		svc.setupToken = rand.Text()
	}
	return svc, nil
}

// SetupToken liefert das Token für die Ersteinrichtung oder "", wenn sie abgeschlossen ist.
func (s *Service) SetupToken() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.setupToken
}

type NewUser struct{ Username, DisplayName, Password string }

// Setup legt den ersten Administrator an. Das Token steht nur im Server-Log.
func (s *Service) Setup(ctx context.Context, ip netip.Addr, token string, nu NewUser) (User, error) {
	want := s.SetupToken()
	if want == "" {
		return User{}, ErrSetupDone
	}
	if err := s.throttle("setup|"+ipKey(ip), limitPerIP); err != nil {
		return User{}, err
	}
	if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(token)), []byte(want)) != 1 {
		return User{}, ErrSetupToken
	}
	u, err := s.createUser(ctx, nu, []string{"admin"}, true)
	if err != nil {
		return User{}, err
	}
	s.mu.Lock()
	s.setupToken = ""
	s.mu.Unlock()
	return u, s.store.AuditAuth(ctx, u.ID, "setup.complete", u.ID, map[string]any{"username": u.Username})
}

var usernamePattern = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N}._@-]{0,63}$`)

func (s *Service) createUser(ctx context.Context, nu NewUser, roles []string, onlyFirst bool) (User, error) {
	var bad problem.Validation
	nu.Username, nu.DisplayName = strings.TrimSpace(nu.Username), strings.TrimSpace(nu.DisplayName)
	if !usernamePattern.MatchString(nu.Username) {
		bad.Add("username", "invalid_username")
	}
	if nu.DisplayName == "" {
		nu.DisplayName = nu.Username
	}
	if utf8.RuneCountInString(nu.DisplayName) > 100 {
		bad.Add("displayName", "too_long")
	}
	if code := checkPassword(nu.Password); code != "" {
		bad.Add("password", code)
	}
	if err := bad.Err(); err != nil {
		return User{}, err
	}
	hash, err := s.hash.hash(ctx, nu.Password)
	if err != nil {
		return User{}, err
	}
	u := User{ID: uuid.NewV7().String(), Username: nu.Username, DisplayName: nu.DisplayName, Hash: hash}
	if err := s.store.InsertUser(ctx, u, roles, onlyFirst, s.now()); err != nil {
		return User{}, err
	}
	return s.store.UserByID(ctx, u.ID)
}

func checkPassword(p string) string {
	switch n := utf8.RuneCountInString(p); {
	case n < 12:
		return "password_too_short"
	case n > 256:
		return "too_long"
	}
	return ""
}

// Login ist das Ergebnis einer Anmeldung: entweder eine Sitzung oder die Aufforderung zum zweiten Faktor.
type Login struct {
	User      User
	Token     string
	Expires   time.Time
	Challenge string
}

// Login prüft Benutzername und Passwort.
func (s *Service) Login(ctx context.Context, ip netip.Addr, username, password string) (Login, error) {
	name := UsernameKey(username)
	userKey := "login|" + ipKey(ip) + "|" + name
	if err := s.throttle("login|"+ipKey(ip), limitPerIP); err != nil {
		return Login{}, err
	}
	if err := s.throttle(userKey, limitPerUser); err != nil {
		return Login{}, err
	}
	u, err := s.store.UserByName(ctx, name)
	if err != nil && !errors.Is(err, problem.ErrNotFound) {
		return Login{}, err
	}
	hash := u.Hash
	if hash == "" {
		// Gleicher Aufwand für unbekannte Namen, sonst verriete die Antwortzeit, welche existieren.
		hash = s.dummyHash
	}
	ok, err := s.hash.verify(ctx, password, hash)
	if err != nil {
		return Login{}, err
	}
	method := "local"
	if !ok || u.ID == "" || u.Hash == "" || u.Disabled {
		u, method = User{ID: u.ID}, ProviderLDAP
		if err := s.loginLDAP(ctx, username, password, &u); err != nil {
			return Login{}, err
		}
		ok = u.Username != ""
	}
	if !ok {
		// Der eingegebene Name wird nicht protokolliert: Manchmal steht dort versehentlich ein Passwort.
		if err := s.store.AuditAuth(ctx, u.ID, "login.failed", u.ID, map[string]any{"ip": ip.String()}); err != nil {
			return Login{}, err
		}
		return Login{}, ErrCredentials
	}
	s.limit.reset(userKey)
	return s.afterPassword(ctx, ip, u, method)
}

// loginLDAP ersetzt u nur bei Erfolg. Falsche Zugangsdaten sind kein Fehler.
func (s *Service) loginLDAP(ctx context.Context, username, password string, u *User) error {
	if s.external.LDAP == nil {
		return nil
	}
	id, err := s.external.LDAP.Verify(ctx, username, password)
	if errors.Is(err, ErrCredentials) {
		return nil
	}
	if err != nil {
		return s.providerFailed(ProviderLDAP, err)
	}
	found, err := s.loginExternal(ctx, id)
	if errors.Is(err, ErrCredentials) {
		return nil
	}
	if err != nil {
		return err
	}
	*u = found
	return nil
}

// afterPassword verlangt den zweiten Faktor, falls eingerichtet.
func (s *Service) afterPassword(ctx context.Context, ip netip.Addr, u User, method string) (Login, error) {
	mfa, err := s.MFAStatus(ctx, u)
	if err != nil {
		return Login{}, err
	}
	if mfa.Enabled {
		return Login{Challenge: s.newChallenge(u.ID)}, nil
	}
	return s.startSession(ctx, ip, u, method)
}

func (s *Service) startSession(ctx context.Context, ip netip.Addr, u User, method string) (Login, error) {
	token, now := rand.Text(), s.now()
	l := Login{User: u, Token: token, Expires: now.Add(s.ttl)}
	if err := s.store.InsertSession(ctx, tokenHash(token), u.ID, now, l.Expires); err != nil {
		return Login{}, err
	}
	return l, s.store.AuditAuth(ctx, u.ID, "login.success", u.ID, map[string]any{"ip": ip.String(), "method": method})
}

// Authenticate liefert den Benutzer zu einem Sitzungstoken oder problem.ErrNotFound.
func (s *Service) Authenticate(ctx context.Context, token string) (User, error) {
	hash, now := tokenHash(token), s.now()
	userID, expires, err := s.store.Session(ctx, hash)
	if err != nil {
		return User{}, err
	}
	if !now.Before(expires) {
		return User{}, problem.ErrNotFound
	}
	u, err := s.store.UserByID(ctx, userID)
	if err != nil {
		return User{}, err
	}
	if u.Disabled {
		return User{}, problem.ErrNotFound
	}
	return u, nil
}

// Renew verlängert eine Sitzung, wenn mehr als die halbe Laufzeit verstrichen ist.
func (s *Service) Renew(ctx context.Context, token string) (expires time.Time, renewed bool, err error) {
	hash, now := tokenHash(token), s.now()
	_, expires, err = s.store.Session(ctx, hash)
	if err != nil || expires.Sub(now) > s.ttl/2 {
		return expires, false, err
	}
	expires = now.Add(s.ttl)
	return expires, true, s.store.ExtendSession(ctx, hash, expires)
}

func (s *Service) Logout(ctx context.Context, token string) error {
	return s.store.DeleteSession(ctx, tokenHash(token))
}

// ChangePassword beendet alle anderen Sitzungen. API-Tokens laufen nur auf Wunsch ab, sonst bräche ein Routinewechsel Automatisierungen ab.
func (s *Service) ChangePassword(ctx context.Context, u User, token, current, next string, revokeTokens bool) error {
	if err := s.confirmPassword(ctx, u, "current", current); err != nil {
		return err
	}
	if code := checkPassword(next); code != "" {
		return problem.Invalid("next", code)
	}
	hash, err := s.hash.hash(ctx, next)
	if err != nil {
		return err
	}
	if err := s.store.SetPassword(ctx, u.ID, hash, tokenHash(token), revokeTokens); err != nil {
		return err
	}
	return s.store.AuditAuth(ctx, u.ID, "password.change", u.ID, map[string]any{"tokensRevoked": revokeTokens})
}

// confirmPassword prüft das eigene Passwort vor heiklen Änderungen. Konten ohne lokales Passwort
// verwalten Passwort und zweiten Faktor bei ihrem Anmeldedienst.
func (s *Service) confirmPassword(ctx context.Context, u User, field, password string) error {
	if u.Hash == "" {
		return problem.ErrForbidden
	}
	key := "password|" + u.ID
	if err := s.throttle(key, limitPerUser); err != nil {
		return err
	}
	ok, err := s.hash.verify(ctx, password, u.Hash)
	if err != nil {
		return err
	}
	if !ok {
		return problem.Invalid(field, "wrong_password")
	}
	s.limit.reset(key)
	return nil
}

func (s *Service) DeleteExpired(ctx context.Context) error {
	return s.store.DeleteExpiredSessions(ctx, s.now())
}

func (s *Service) throttle(key string, limit int) error {
	if ok, retry := s.limit.allow(key, limit); !ok {
		return RateLimitError{RetryAfter: retry}
	}
	return nil
}

// UsernameKey ist die Form, in der Namen verglichen werden.
func UsernameKey(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

func tokenHash(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// ipKey fasst IPv6 zu /64 zusammen, da ein Anschluss meist ein ganzes Netz besitzt.
func ipKey(ip netip.Addr) string {
	if ip.Is6() && !ip.Is4In6() {
		if p, err := ip.Prefix(64); err == nil {
			return p.String()
		}
	}
	return ip.Unmap().String()
}
