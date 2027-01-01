package auth_test

import (
	"errors"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	"racklore/internal/access"
	"racklore/internal/auth"
	"racklore/internal/problem"
)

func viewer(id string, admin bool) access.Viewer {
	return access.NewViewer(id, access.Grants{Admin: admin})
}

func TestAccountsNeedAdmin(t *testing.T) {
	s := newService(t, time.Hour)
	complete(t, s)
	v, ctx := viewer("x", false), t.Context()
	_, list := s.Accounts(ctx, v)
	_, create := s.CreateAccount(ctx, v, auth.NewUser{Username: "eve", Password: password}, []string{"admin"})
	_, role := s.CreateRole(ctx, v, "Neu")
	for name, err := range map[string]error{
		"liste": list, "anlegen": create, "rolle": role,
		"ändern":        s.UpdateAccount(ctx, v, "x", "X", false, []string{"admin"}),
		"passwort":      s.ResetPassword(ctx, v, "x", password),
		"mfa":           s.ResetMFA(ctx, v, "x"),
		"löschen":       s.DeleteAccount(ctx, v, "y"),
		"umbenennen":    s.RenameRole(ctx, v, "x", "y"),
		"rolle löschen": s.DeleteRole(ctx, v, "x"),
	} {
		if !errors.Is(err, problem.ErrForbidden) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestLastAdminIsProtected(t *testing.T) {
	s := newService(t, time.Hour)
	mo := complete(t, s)
	v, ctx := viewer(mo.ID, true), t.Context()
	if err := s.UpdateAccount(ctx, v, mo.ID, "Mo", true, []string{"admin"}); !errors.Is(err, problem.ErrLastAdmin) {
		t.Fatalf("sperren: %v", err)
	}
	if err := s.UpdateAccount(ctx, v, mo.ID, "Mo", false, []string{"editor"}); !errors.Is(err, problem.ErrLastAdmin) {
		t.Fatalf("rolle entziehen: %v", err)
	}
	second, err := s.CreateAccount(ctx, v, auth.NewUser{Username: "eve", Password: password}, []string{"admin"})
	if err != nil {
		t.Fatal(err)
	}
	// Ein gesperrter Admin zählt nicht als Ersatz.
	if err := s.UpdateAccount(ctx, v, second.ID, "Eve", true, []string{"admin"}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateAccount(ctx, v, mo.ID, "Mo", false, nil); !errors.Is(err, problem.ErrLastAdmin) {
		t.Fatalf("gesperrter ersatz: %v", err)
	}
	accounts, err := s.Accounts(ctx, v)
	if err != nil || len(accounts) != 2 || !accounts[0].Disabled || accounts[1].Roles[0] != "admin" {
		t.Fatalf("%+v %v", accounts, err)
	}
}

func TestDisablingEndsSessionsAndTokens(t *testing.T) {
	s := newService(t, time.Hour)
	mo := complete(t, s)
	v, ctx := viewer(mo.ID, true), t.Context()
	eve, err := s.CreateAccount(ctx, v, auth.NewUser{Username: "eve", Password: password}, []string{"editor"})
	if err != nil {
		t.Fatal(err)
	}
	login, err := s.Login(ctx, ip, "eve", password)
	if err != nil {
		t.Fatal(err)
	}
	_, plain, err := s.CreateToken(ctx, eve, "ci", true, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if u, tok, err := s.AuthenticateToken(ctx, plain); err != nil || u.ID != eve.ID || !tok.ReadOnly {
		t.Fatalf("%+v %+v %v", u, tok, err)
	}
	if err := s.UpdateAccount(ctx, v, eve.ID, "Eve", true, []string{"editor"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(ctx, login.Token); !errors.Is(err, problem.ErrNotFound) {
		t.Fatalf("sitzung: %v", err)
	}
	if _, _, err := s.AuthenticateToken(ctx, plain); !errors.Is(err, problem.ErrNotFound) {
		t.Fatalf("token: %v", err)
	}
}

func TestTokens(t *testing.T) {
	s := newService(t, time.Hour)
	mo := complete(t, s)
	ctx := t.Context()
	if _, _, err := s.CreateToken(ctx, mo, "alt", false, time.Now().Add(-time.Minute)); err == nil {
		t.Fatal("ablauf in der vergangenheit muss scheitern")
	}
	tok, plain, err := s.CreateToken(ctx, mo, "kurz", false, time.Now().Add(30*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	if _, _, err := s.AuthenticateToken(ctx, plain); !errors.Is(err, problem.ErrNotFound) {
		t.Fatalf("abgelaufen: %v", err)
	}
	if err := s.DeleteToken(ctx, auth.User{ID: "fremd"}, tok.ID); !errors.Is(err, problem.ErrNotFound) {
		t.Fatalf("fremdes token: %v", err)
	}
	if err := s.DeleteToken(ctx, mo, tok.ID); err != nil {
		t.Fatal(err)
	}
}

func TestMFA(t *testing.T) {
	s := newService(t, time.Hour)
	mo := complete(t, s)
	ctx := t.Context()
	first, err := s.Login(ctx, ip, "mo", password)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.BeginMFA(ctx, mo, "falsch"); err == nil {
		t.Fatal("falsches passwort muss scheitern")
	}
	enrollment, err := s.BeginMFA(ctx, mo, password)
	if err != nil {
		t.Fatal(err)
	}
	// Eine unbestätigte Einrichtung darf niemanden aussperren.
	if l, err := s.Login(ctx, ip, "mo", password); err != nil || l.Token == "" {
		t.Fatalf("%+v %v", l, err)
	}
	code, err := totp.GenerateCode(enrollment.Secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	recovery, err := s.ConfirmMFA(ctx, mo, first.Token, code)
	if err != nil || len(recovery) != 10 {
		t.Fatalf("%v %v", recovery, err)
	}

	l, err := s.Login(ctx, ip, "mo", password)
	if err != nil || l.Token != "" || l.Challenge == "" {
		t.Fatalf("zweiter faktor erwartet: %+v %v", l, err)
	}
	if _, err := s.CompleteMFA(ctx, ip, l.Challenge, code); !errors.Is(err, auth.ErrCode) {
		t.Fatalf("schon benutzter code: %v", err)
	}
	if _, err := s.CompleteMFA(ctx, ip, "erfunden", recovery[0]); !errors.Is(err, auth.ErrChallenge) {
		t.Fatalf("erfundene anmeldung: %v", err)
	}
	if done, err := s.CompleteMFA(ctx, ip, l.Challenge, recovery[0]); err != nil || done.Token == "" {
		t.Fatalf("%+v %v", done, err)
	}
	if _, err := s.CompleteMFA(ctx, ip, l.Challenge, recovery[1]); !errors.Is(err, auth.ErrChallenge) {
		t.Fatalf("anmeldung darf nur einmal gelten: %v", err)
	}
	if status, err := s.MFAStatus(ctx, mo); err != nil || !status.Enabled || status.Recovery != 9 {
		t.Fatalf("%+v %v", status, err)
	}
	if err := s.DisableMFA(ctx, mo, recovery[0]); err == nil {
		t.Fatal("verbrauchter code muss scheitern")
	}
	if err := s.DisableMFA(ctx, mo, recovery[1]); err != nil {
		t.Fatal(err)
	}
	if l, err := s.Login(ctx, ip, "mo", password); err != nil || l.Token == "" {
		t.Fatalf("%+v %v", l, err)
	}
}

func TestMFARateLimit(t *testing.T) {
	s := newService(t, time.Hour)
	mo := complete(t, s)
	ctx := t.Context()
	enrollment, err := s.BeginMFA(ctx, mo, password)
	if err != nil {
		t.Fatal(err)
	}
	code, err := totp.GenerateCode(enrollment.Secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConfirmMFA(ctx, mo, "", code); err != nil {
		t.Fatal(err)
	}
	// Neue Anmeldungen dürfen den Zähler nicht zurücksetzen.
	var limited auth.RateLimitError
	for range 6 {
		l, err := s.Login(ctx, ip, "mo", password)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = s.CompleteMFA(ctx, ip, l.Challenge, "000000"); errors.As(err, &limited) {
			return
		}
	}
	t.Fatal("sperre erwartet")
}
