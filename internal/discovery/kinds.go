package discovery

import (
	"cmp"
	"context"
	"encoding/base64"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"racklore/internal/problem"
)

const (
	KindProxmox  = "proxmox"
	KindUnifi    = "unifi"
	KindDocker   = "docker"
	KindOPNsense = "opnsense"
	KindFritz    = "fritzbox"
)

// kind beschreibt eine Art von Quelle. Eine neue Art braucht einen Eintrag in kinds, ihren Wert in der API und ihre Felder
// in der Oberfläche.
type kind struct {
	plainHTTP bool // http ist erlaubt, weil es nichts Geheimes zu übertragen gibt
	cluster   bool // mehrere Adressen, die erste erreichbare zählt
	// token bringt das Zugangstoken in die gespeicherte Form und nennt, was daran nicht stimmt. nil: ohne Zugangsdaten.
	token func(raw string) (clean, code string)
	// config prüft die eigenen Angaben der Art und übernimmt sie nach out. nil: keine.
	config func(in Config, out *Config, bad *problem.Validation)
	auth   func(c *conn, cfg Config, token string)
	read   func(ctx context.Context, c *conn, cfg Config) (*snapshot, error)
	// Rang, wenn mehrere Quellen dasselbe kennen: Die kleinere Zahl gewinnt.
	rank, networkRank int
}

var kinds = map[string]kind{
	KindProxmox: {
		cluster: true,
		token:   cleanProxmoxToken,
		auth:    func(c *conn, _ Config, token string) { c.header.Set("Authorization", "PVEAPIToken="+token) },
		read:    readProxmox,
		rank:    0, networkRank: 2,
	},
	KindUnifi: {
		token:  bareToken,
		config: cleanUnifiConfig,
		auth:   func(c *conn, _ Config, token string) { c.header.Set("X-API-KEY", token) },
		read:   readUnifi,
		rank:   1, networkRank: 0,
	},
	KindDocker: {
		plainHTTP: true,
		config:    cleanDockerConfig,
		read:      readDocker,
		rank:      2, networkRank: 3,
	},
	// Router und Firewall kennen von den Geräten nur Adresse und Namen, genauere Quellen gehen vor.
	KindFritz: {
		token:  password,
		config: cleanFritzConfig,
		auth:   func(c *conn, cfg Config, token string) { c.login = login{cfg.User, token} },
		read:   readFritz,
		rank:   3, networkRank: 4,
	},
	KindOPNsense: {
		token:  bareToken,
		config: cleanOPNsenseConfig,
		auth: func(c *conn, cfg Config, token string) {
			c.header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(cfg.User+":"+token)))
		},
		read: readOPNsense,
		rank: 4, networkRank: 1,
	},
}

var proxmoxToken = regexp.MustCompile(`^[^\s!=]+@[^\s!=]+![^\s!=]+=[!-~]+$`)

func bareToken(raw string) (clean, code string) {
	clean = strings.TrimSpace(raw)
	if len(clean) > maxToken || strings.ContainsFunc(clean, func(r rune) bool { return r <= ' ' || r > '~' }) {
		code = "invalid_token"
	}
	return clean, code
}

// password lässt Leerzeichen und Umlaute stehen, sie können dazugehören.
func password(raw string) (clean, code string) {
	if len(raw) > maxToken || !utf8.ValidString(raw) || strings.ContainsFunc(raw, unicode.IsControl) {
		code = "invalid_token"
	}
	return raw, code
}

func cleanProxmoxToken(raw string) (clean, code string) {
	clean, code = bareToken(strings.TrimPrefix(strings.TrimSpace(raw), "PVEAPIToken=")) // so steht es in der Doku von Proxmox
	if code == "" && !proxmoxToken.MatchString(clean) {
		code = proxmoxTokenProblem(clean)
	}
	return clean, code
}

// proxmoxTokenProblem nennt den Teil, der fehlt. Proxmox zeigt Name und Geheimnis getrennt an, da bleibt leicht einer liegen.
func proxmoxTokenProblem(token string) string {
	id, secret, _ := strings.Cut(token, "=")
	switch user, name := strings.Contains(id, "@"), strings.Contains(id, "!"); {
	case !user && !name && secret == "":
		return "proxmox_token_only_secret"
	case user && !name:
		return "proxmox_token_no_name"
	case user && name && secret == "":
		return "proxmox_token_no_secret"
	}
	return "invalid_proxmox_token"
}

func cleanUnifiConfig(in Config, out *Config, bad *problem.Validation) {
	out.Site = clean(in.Site)
	cleanClients(in, out, bad)
}

func cleanClients(in Config, out *Config, bad *problem.Validation) {
	out.Clients = cmp.Or(in.Clients, ClientsWired)
	if !slices.Contains(clientModes, out.Clients) {
		bad.Add("clients", "invalid_option")
	}
}

func cleanUser(in Config, out *Config, bad *problem.Validation) {
	out.User = strings.TrimSpace(in.User)
	switch {
	case out.User == "":
		bad.Add("user", "required")
	case utf8.RuneCountInString(out.User) > 200, !utf8.ValidString(out.User), strings.ContainsFunc(out.User, unicode.IsControl), strings.ContainsAny(out.User, `:"\`):
		bad.Add("user", "invalid_user") // diese Zeichen haben bei der Anmeldung eine eigene Bedeutung
	}
}

func cleanDockerConfig(in Config, out *Config, bad *problem.Validation) {
	ip, err := netip.ParseAddr(strings.TrimSpace(in.Address))
	if err != nil || !ip.Is4() || ip.IsLoopback() || ip.IsUnspecified() {
		bad.Add("address", "invalid_ip")
		return
	}
	out.Address = ip.String()
}
