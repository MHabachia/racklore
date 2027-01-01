package discovery

import (
	"cmp"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"regexp"
	"slices"
	"strings"
)

// login meldet sich nach RFC 7616 an, die Standardbibliothek kennt das nicht. Gegen Mithören schützt dabei nicht das
// alte MD5, sondern HTTPS mit bestätigtem Zertifikat.
type login struct{ user, password string }

var digestParam = regexp.MustCompile(`(\w+)\s*=\s*(?:"((?:[^"\\]|\\.)*)"|([^\s,"]+))`)

// answer beantwortet die Aufforderung eines Servers. Ohne cnonce entsteht eine zufällige.
func (l login) answer(challenges []string, method, uri, cnonce string) (string, error) {
	for _, raw := range challenges {
		scheme, rest, _ := strings.Cut(strings.TrimSpace(raw), " ")
		if !strings.EqualFold(scheme, "Digest") {
			continue
		}
		p := map[string]string{}
		for _, m := range digestParam.FindAllStringSubmatch(rest, -1) {
			p[strings.ToLower(m[1])] = m[2] + m[3]
		}
		var sum func() hash.Hash
		algorithm := cmp.Or(p["algorithm"], "MD5")
		switch strings.ToUpper(algorithm) {
		case "MD5":
			sum = md5.New
		case "SHA-256":
			sum = sha256.New
		}
		modes := strings.FieldsFunc(p["qop"], func(r rune) bool { return r == ',' || r == ' ' })
		if sum == nil || p["nonce"] == "" || !slices.Contains(modes, "auth") {
			continue
		}
		digest := func(parts ...string) string {
			h := sum()
			h.Write([]byte(strings.Join(parts, ":")))
			return hex.EncodeToString(h.Sum(nil))
		}
		if cnonce == "" {
			cnonce = rand.Text()
		}
		const count = "00000001" // jede Aufforderung wird genau einmal beantwortet
		response := digest(digest(l.user, p["realm"], l.password), p["nonce"], count, cnonce, "auth", digest(method, uri))
		out := fmt.Sprintf(`Digest username="%s", realm="%s", uri="%s", algorithm=%s, nonce="%s", nc=%s, cnonce="%s", qop=auth, response="%s"`,
			l.user, p["realm"], uri, algorithm, p["nonce"], count, cnonce, response)
		if opaque, ok := p["opaque"]; ok {
			out += `, opaque="` + opaque + `"`
		}
		return out, nil
	}
	return "", errUnauthorized
}
