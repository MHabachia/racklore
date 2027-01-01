package leak

import (
	"strings"
	"testing"
	"unicode/utf16"
)

func TestFind(t *testing.T) {
	secret := "Tr0ub4dor" + "&3"
	for text, want := range map[string]string{
		"Passwort: " + secret:                              secret,
		"| Kennwort | `" + secret + "` |":                  secret,
		"**Password:** " + secret:                          secret,
		"DB_PASSWORD=" + secret:                            secret,
		`api_key: "abcdefgh"`:                              "abcdefgh",
		"🔑 Token = abc123def":                              "abc123def",
		"postgres://app:geheim@db:5432/app":                "geheim",
		"key ghp_" + strings.Repeat("a1", 20) + " ende":    "ghp_" + strings.Repeat("a1", 20),
		"-----BEGIN OPENSSH PRIVATE KEY-----":              "-----BEGIN OPENSSH PRIVATE KEY-----",
		"Siehe [Tresor](https://vault.lan)\npwd: hunter22": "hunter22",
	} {
		found := Find(text)
		if len(found) != 1 {
			t.Errorf("%q: %d Funde", text, len(found))
			continue
		}
		f := found[0]
		line := utf16.Encode([]rune(strings.Split(text, "\n")[f.Line-1]))
		if got := string(utf16.Decode(line[f.Start:f.End])); got != want {
			t.Errorf("%q: Stelle %q, erwartet %q", text, got, want)
		}
	}
}

func TestIgnoresPlaceholders(t *testing.T) {
	for _, text := range []string{
		"Passwort: siehe Vaultwarden", "Das Passwort: Liegt im Tresor.", "DB_PASSWORD=${DB_PASSWORD}", "password: <geheim>", "password: ********",
		"password: changeme", "POSTGRES_PASSWORD_FILE=/run/secrets/db", "token: [im Passwortmanager](https://vault.lan/#/x1)", "secret: {{ vault_secret }}",
		"https://example.org:8443/pfad", "Passwort ändern alle 90 Tage", "tokens: true", "| Passwort | |", "http://user:${PASS}@host",
	} {
		if found := Find(text); len(found) > 0 {
			t.Errorf("%q gilt fälschlich als Fund: %+v", text, found)
		}
	}
}

func TestFingerprintSurvivesMoves(t *testing.T) {
	a, b := Find("password=abc123"), Find("neu\n\n  password=abc123\npassword=abc123")
	if len(a) != 1 || len(b) != 1 || a[0].Fingerprint != b[0].Fingerprint || b[0].Line != 3 {
		t.Fatalf("%+v %+v", a, b)
	}
}
