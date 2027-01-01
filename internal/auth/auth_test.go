package auth_test

import (
	"errors"
	"net/netip"
	"sync"
	"testing"
	"time"

	"racklore/internal/auth"
	"racklore/internal/problem"
	"racklore/internal/secret"
	"racklore/internal/testdb"
)

const password = "richtig langes passwort"

var ip = netip.MustParseAddr("192.0.2.1")

func newService(t *testing.T, ttl time.Duration) *auth.Service {
	db, _ := testdb.New(t)
	box, err := secret.New(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	s, err := auth.NewService(t.Context(), db, box, ttl)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func complete(t *testing.T, s *auth.Service) auth.User {
	u, err := s.Setup(t.Context(), ip, s.SetupToken(), auth.NewUser{Username: "Mo", Password: password})
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestSetup(t *testing.T) {
	s := newService(t, time.Hour)
	token := s.SetupToken()
	nu := auth.NewUser{Username: "mo", Password: password}
	if _, err := s.Setup(t.Context(), ip, "falsch", nu); !errors.Is(err, auth.ErrSetupToken) {
		t.Fatalf("erhalten %v", err)
	}
	if _, err := s.Setup(t.Context(), ip, token, auth.NewUser{Username: "mo", Password: "kurz"}); err == nil {
		t.Fatal("kurzes Passwort muss scheitern")
	}

	// Zwei gleichzeitige Versuche dürfen nicht zwei Admins erzeugen.
	var wg sync.WaitGroup
	results := make([]error, 2)
	for i, name := range []string{"mo", "eve"} {
		wg.Go(func() {
			_, results[i] = s.Setup(t.Context(), ip, token, auth.NewUser{Username: name, Password: password})
		})
	}
	wg.Wait()
	if (results[0] == nil) == (results[1] == nil) {
		t.Fatalf("genau einer muss gewinnen: %v", results)
	}
	if s.SetupToken() != "" {
		t.Fatal("Setup muss geschlossen sein")
	}
}

func TestLoginAndSession(t *testing.T) {
	s := newService(t, time.Hour)
	if u := complete(t, s); !u.Admin {
		t.Fatal("der erste Benutzer muss Admin sein")
	}
	login, err := s.Login(t.Context(), ip, " MO ", password)
	if err != nil {
		t.Fatal(err)
	}
	u, err := s.Authenticate(t.Context(), login.Token)
	if err != nil || u.Username != "Mo" {
		t.Fatalf("%+v %v", u, err)
	}
	if err := s.Logout(t.Context(), login.Token); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(t.Context(), login.Token); !errors.Is(err, problem.ErrNotFound) {
		t.Fatalf("Sitzung muss beendet sein: %v", err)
	}
}

func TestSessionExpires(t *testing.T) {
	s := newService(t, 30*time.Millisecond)
	complete(t, s)
	login, err := s.Login(t.Context(), ip, "mo", password)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	if _, err := s.Authenticate(t.Context(), login.Token); !errors.Is(err, problem.ErrNotFound) {
		t.Fatalf("erhalten %v", err)
	}
}

func TestLoginRateLimit(t *testing.T) {
	s := newService(t, time.Hour)
	complete(t, s)
	for range 5 {
		if _, err := s.Login(t.Context(), ip, "mo", "falsch"); !errors.Is(err, auth.ErrCredentials) {
			t.Fatalf("erhalten %v", err)
		}
	}
	var limited auth.RateLimitError
	if _, err := s.Login(t.Context(), ip, "mo", password); !errors.As(err, &limited) || limited.RetryAfter <= 0 {
		t.Fatalf("Sperre erwartet, erhalten %v", err)
	}
	// Andere Adressen bleiben frei, sonst könnte jeder den Admin aussperren.
	if _, err := s.Login(t.Context(), netip.MustParseAddr("192.0.2.2"), "mo", password); err != nil {
		t.Fatal(err)
	}
}

func TestChangePasswordEndsOtherSessions(t *testing.T) {
	s := newService(t, time.Hour)
	u := complete(t, s)
	first, err := s.Login(t.Context(), ip, "mo", password)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.Login(t.Context(), ip, "mo", password)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ChangePassword(t.Context(), u, first.Token, "falsch", "noch ein langes passwort", false); err == nil {
		t.Fatal("falsches aktuelles Passwort muss scheitern")
	}
	if err := s.ChangePassword(t.Context(), u, first.Token, password, "noch ein langes passwort", false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(t.Context(), first.Token); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(t.Context(), second.Token); !errors.Is(err, problem.ErrNotFound) {
		t.Fatalf("andere Sitzung muss enden: %v", err)
	}
}
