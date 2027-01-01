package auth_test

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"racklore/internal/auth"
	"racklore/internal/problem"
)

// idp ist ein kleiner OpenID-Connect-Dienst, dessen Antworten Tests gezielt verfälschen können.
type idp struct {
	*httptest.Server
	claims    map[string]any
	userinfo  map[string]any
	challenge string // aus der Anmeldung, wird beim Einlösen geprüft
	key       *rsa.PrivateKey
	signWith  *rsa.PrivateKey
}

func newIDP(t *testing.T) *idp {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p := &idp{key: key, signWith: key}
	b64 := base64.RawURLEncoding.EncodeToString
	reply := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(v); err != nil {
			t.Error(err)
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, map[string]any{"issuer": p.URL, "authorization_endpoint": p.URL + "/authorize", "token_endpoint": p.URL + "/token",
			"jwks_uri": p.URL + "/keys", "userinfo_endpoint": p.URL + "/userinfo", "id_token_signing_alg_values_supported": []string{"RS256"}})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, map[string]any{"keys": []any{map[string]any{"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "1",
			"n": b64(key.N.Bytes()), "e": b64(big.NewInt(int64(key.E)).Bytes())}}})
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, _ *http.Request) { reply(w, p.userinfo) })
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		sum := sha256.Sum256([]byte(r.FormValue("code_verifier")))
		if b64(sum[:]) != p.challenge {
			w.WriteHeader(http.StatusBadRequest)
			reply(w, map[string]any{"error": "invalid_grant"})
			return
		}
		payload, err := json.Marshal(p.claims)
		if err != nil {
			t.Error(err)
		}
		signed := b64([]byte(`{"alg":"RS256","kid":"1"}`)) + "." + b64(payload)
		digest := sha256.Sum256([]byte(signed))
		sig, err := rsa.SignPKCS1v15(rand.Reader, p.signWith, crypto.SHA256, digest[:])
		if err != nil {
			t.Error(err)
		}
		reply(w, map[string]any{"access_token": "a", "token_type": "Bearer", "id_token": signed + "." + b64(sig)})
	})
	p.Server = httptest.NewServer(mux)
	t.Cleanup(p.Close)
	return p
}

// begin startet die Anmeldung und spielt die Zustimmung des Benutzers beim Dienst durch.
func (p *idp) begin(t *testing.T, s *auth.Service, subject, username, linkUser string) (auth.Started, url.Values) {
	t.Helper()
	started, err := s.Start(t.Context(), ip, auth.ProviderOIDC, "/map?x=1", linkUser)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(started.URL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if q.Get("code_challenge_method") != "S256" || q.Get("nonce") == "" {
		t.Fatalf("PKCE und nonce erwartet: %s", started.URL)
	}
	p.challenge = q.Get("code_challenge")
	p.claims = map[string]any{"iss": p.URL, "aud": "racklore", "sub": subject, "nonce": q.Get("nonce"), "preferred_username": username,
		"name": "Eve Beispiel", "groups": []string{"homelab"}, "iat": time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix()}
	return started, url.Values{"state": {q.Get("state")}, "code": {"c"}}
}

func newExternal(t *testing.T, p *idp, change func(*auth.External)) (*auth.Service, auth.User) {
	s := newService(t, time.Hour)
	mo := complete(t, s)
	e := auth.External{AllowSignup: true, DefaultRole: "Viewer", Log: slog.New(slog.DiscardHandler),
		OIDC: auth.NewOIDC(auth.OIDCConfig{Issuer: p.URL, ClientID: "racklore", RedirectURL: "http://localhost/cb", Scopes: []string{"openid"}, GroupsClaim: "groups"})}
	if change != nil {
		change(&e)
	}
	s.UseExternal(e)
	return s, mo
}

func TestOIDCLogin(t *testing.T) {
	p := newIDP(t)
	s, mo := newExternal(t, p, func(e *auth.External) { e.GroupRoles = map[string]string{"homelab": "Editor", "chefs": "Admin"} })
	started, back := p.begin(t, s, "sub-1", "eve", "")
	done, err := s.FinishOIDC(t.Context(), ip, started.Browser, back)
	if err != nil || done.Next != "/map?x=1" || done.Login.User.Username != "eve" || done.Login.User.Admin {
		t.Fatalf("%+v %v", done, err)
	}
	if _, err := s.FinishOIDC(t.Context(), ip, started.Browser, back); !errors.Is(err, auth.ErrFlow) {
		t.Fatalf("zweites einlösen: %v", err)
	}
	roles := func() []string {
		accounts, err := s.Accounts(t.Context(), viewer(mo.ID, true))
		if err != nil {
			t.Fatal(err)
		}
		return accounts[0].Roles
	}
	if got := roles(); len(got) != 2 { // Viewer als Standard, Editor aus der Gruppe
		t.Fatalf("%v", got)
	}
	// Beim nächsten Mal ist die Gruppe weg, die von Hand oder als Standard vergebene Rolle bleibt.
	started, back = p.begin(t, s, "sub-1", "neuer-name", "")
	p.claims["groups"] = []string{}
	if done, err = s.FinishOIDC(t.Context(), ip, started.Browser, back); err != nil || done.Login.User.Username != "eve" {
		t.Fatalf("%+v %v", done, err)
	}
	if got := roles(); len(got) != 1 || got[0] != "viewer" {
		t.Fatalf("%v", got)
	}
}

func TestOIDCNeverTakesOverAccounts(t *testing.T) {
	p := newIDP(t)
	s, mo := newExternal(t, p, nil)
	started, back := p.begin(t, s, "fremd", "MO", "")
	if _, err := s.FinishOIDC(t.Context(), ip, started.Browser, back); !errors.Is(err, auth.ErrAccountExists) {
		t.Fatalf("gleichnamiges konto: %v", err)
	}
	started, back = p.begin(t, s, "eigen", "egal", mo.ID)
	if done, err := s.FinishOIDC(t.Context(), ip, started.Browser, back); err != nil || done.Login.Token != "" {
		t.Fatalf("verknüpfen: %+v %v", done, err)
	}
	started, back = p.begin(t, s, "eigen", "egal", "")
	if done, err := s.FinishOIDC(t.Context(), ip, started.Browser, back); err != nil || done.Login.User.ID != mo.ID {
		t.Fatalf("nach dem verknüpfen: %+v %v", done, err)
	}
	if err := s.Unlink(t.Context(), mo, auth.ProviderOIDC); err != nil {
		t.Fatal(err)
	}
	if err := s.Unlink(t.Context(), mo, auth.ProviderOIDC); !errors.Is(err, problem.ErrNotFound) {
		t.Fatalf("%v", err)
	}
}

func TestOIDCRejectsForgedAnswers(t *testing.T) {
	p := newIDP(t)
	s, _ := newExternal(t, p, nil)
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	for name, tt := range map[string]struct {
		change func(browser *string, back url.Values)
		want   error
	}{
		"anderer browser":    {func(b *string, _ url.Values) { *b = "fremd" }, auth.ErrFlow},
		"ohne cookie":        {func(b *string, _ url.Values) { *b = "" }, auth.ErrFlow},
		"falscher state":     {func(_ *string, q url.Values) { q.Set("state", "x") }, auth.ErrFlow},
		"abgelehnt":          {func(_ *string, q url.Values) { q.Set("error", "access_denied") }, auth.ErrCredentials},
		"falsche nonce":      {func(*string, url.Values) { p.claims["nonce"] = "x" }, auth.ErrProvider},
		"andere anwendung":   {func(*string, url.Values) { p.claims["aud"] = "andere" }, auth.ErrProvider},
		"anderer aussteller": {func(*string, url.Values) { p.claims["iss"] = "https://evil.example" }, auth.ErrProvider},
		"abgelaufen":         {func(*string, url.Values) { p.claims["exp"] = time.Now().Add(-time.Hour).Unix() }, auth.ErrProvider},
		"fremde signatur":    {func(*string, url.Values) { p.signWith = other }, auth.ErrProvider},
		"falscher verifier":  {func(*string, url.Values) { p.challenge = "x" }, auth.ErrProvider},
		"fremdes userinfo": {func(*string, url.Values) {
			delete(p.claims, "groups")
			p.userinfo = map[string]any{"sub": "jemand-anderes", "groups": []string{"chefs"}}
		}, auth.ErrProvider},
	} {
		t.Run(name, func(t *testing.T) {
			p.signWith = p.key
			started, back := p.begin(t, s, "sub", "eve", "")
			browser := started.Browser
			tt.change(&browser, back)
			if done, err := s.FinishOIDC(t.Context(), ip, browser, back); !errors.Is(err, tt.want) || done.Login.Token != "" {
				t.Fatalf("%+v %v", done, err)
			}
		})
	}
}

func TestSignupCanBeClosed(t *testing.T) {
	p := newIDP(t)
	s, _ := newExternal(t, p, func(e *auth.External) { e.AllowSignup = false })
	started, back := p.begin(t, s, "sub", "eve", "")
	if _, err := s.FinishOIDC(t.Context(), ip, started.Browser, back); !errors.Is(err, auth.ErrNoAccount) {
		t.Fatalf("%v", err)
	}
}

func TestLocalPath(t *testing.T) {
	for in, want := range map[string]string{"/map?x=1": "/map?x=1", "": "/", "//evil.example": "/", "/\\evil.example": "/", "https://evil.example": "/", "javascript:x": "/"} {
		if got := auth.LocalPath(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}
