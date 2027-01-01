// Package leak findet vermutliche Zugangsdaten in Texten. Es warnt lieber einmal zu wenig als bei jeder zweiten Seite.
package leak

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf16"
)

const (
	RulePrivateKey = "private_key"
	RuleToken      = "token"
	RuleURL        = "url_password"
	RulePassword   = "password"

	maxFindings = 50
	maxLine     = 4000 // längere Zeilen sind eingebettete Daten, keine Notizen
)

// Finding nennt die Stelle, nie den Wert. Start und End zählen UTF-16-Einheiten in der Zeile, wie der Browser.
type Finding struct {
	Fingerprint string `json:"fingerprint" doc:"bleibt gleich, wenn der Text wandert"`
	Rule        string `json:"rule" enum:"private_key,token,url_password,password"`
	Line        int    `json:"line" doc:"ab 1"`
	Start       int    `json:"start"`
	End         int    `json:"end"`
}

var (
	privateKey = regexp.MustCompile(`-----BEGIN (?:[A-Z0-9]+ )*PRIVATE KEY(?: BLOCK)?-----`)
	// Formate, die Dienste an einem festen Anfang erkennbar machen.
	tokens = regexp.MustCompile(`\b(?:(?:AKIA|ASIA)[0-9A-Z]{16}|gh[pousr]_[0-9A-Za-z]{36,}|github_pat_[0-9A-Za-z_]{40,}|glpat-[0-9A-Za-z_\-]{20,}|xox[abprs]-[0-9A-Za-z\-]{10,}|sk-[0-9A-Za-z_\-]{20,}|tskey-[0-9A-Za-z\-]{16,}|eyJ[0-9A-Za-z_\-]{10,}\.eyJ[0-9A-Za-z_\-]{10,}\.[0-9A-Za-z_\-]{10,})`)
	inURL  = regexp.MustCompile(`\b[a-z][a-z0-9+.\-]*://[^\s/:@"'<>]+:([^\s/@"'<>]+)@`)
	// Name, Trenner (auch Tabellenspalte) und Wert.
	named = regexp.MustCompile(`(?i)(?:passwor[dt]|passwd|kennwort|passphrase|pwd|secret|token|api[_\- ]?key|access[_\- ]?key|private[_\- ]?key|psk)[a-z0-9_]*[*_"'` + "`" + `]*\s*(?:[:=|]|=>)\s*[*_]{0,2}\s*("[^"]*"|'[^']*'|` + "`[^`]*`" + `|[^\s|,;]+)`)
)

// Find durchsucht den Text zeilenweise. Jeder Wert erscheint nur einmal.
func Find(text string) []Finding {
	out, seen := []Finding{}, map[string]bool{}
	for number := 1; text != "" && len(out) < maxFindings; number++ {
		line, rest, _ := strings.Cut(text, "\n")
		text = rest
		if len(line) > maxLine {
			continue
		}
		taken := [][2]int{}
		add := func(rule string, from, to int) {
			for _, t := range taken {
				if from < t[1] && to > t[0] {
					return
				}
			}
			taken = append(taken, [2]int{from, to})
			sum := sha256.Sum256([]byte(rule + "\x00" + line[from:to]))
			id := hex.EncodeToString(sum[:8])
			if !seen[id] {
				seen[id] = true
				start := units(line[:from])
				out = append(out, Finding{id, rule, number, start, start + units(line[from:to])})
			}
		}
		for _, m := range privateKey.FindAllStringIndex(line, -1) {
			add(RulePrivateKey, m[0], m[1])
		}
		for _, m := range tokens.FindAllStringIndex(line, -1) {
			add(RuleToken, m[0], m[1])
		}
		for _, m := range inURL.FindAllStringSubmatchIndex(line, -1) {
			if !placeholder(line[m[2]:m[3]]) {
				add(RuleURL, m[2], m[3])
			}
		}
		for _, m := range named.FindAllStringSubmatchIndex(line, -1) {
			from, to, quoted := m[2], m[3], false
			if strings.ContainsRune("\"'`", rune(line[from])) && to-from >= 2 && line[to-1] == line[from] {
				from, to, quoted = from+1, to-1, true
			}
			to = from + len(strings.TrimRight(line[from:to], "*_.)"))
			if value := line[from:to]; !placeholder(value) && plausible(value, quoted) {
				add(RulePassword, from, to)
			}
		}
	}
	return out
}

func units(s string) (n int) {
	for _, r := range s {
		n += max(1, utf16.RuneLen(r))
	}
	return n
}

var dummies = regexp.MustCompile(`(?i)^(?:change[_\-]?me.*|example.*|beispiel.*|your[_\-].*|dein[_\-].*|x+|\*+|•+|\.+|-+|true|false|null|none|nil|yes|no|ja|nein|undefined|string|password|passwort|secret|token)$`)

// placeholder erkennt Verweise und Platzhalter wie ${DB_PASSWORD}, <geheim>, {{ vault }} oder /run/secrets/db.
func placeholder(v string) bool {
	return v == "" || strings.ContainsAny(v[:1], "$<{[(/%!&") || strings.Contains(v, "://") || strings.Contains(v, "${") || dummies.MatchString(v)
}

// plausible trennt Werte von gewöhnlichem Text wie "Passwort: siehe Tresor".
func plausible(v string, quoted bool) bool {
	if len(v) < 4 || strings.ContainsAny(v, " \t") && !quoted {
		return false
	}
	var digit, lower, upper, other bool
	for i, r := range v {
		switch {
		case unicode.IsDigit(r):
			digit = true
		case unicode.IsLower(r):
			lower = true
		case unicode.IsUpper(r):
			upper = upper || i > 0 // Großschreibung am Wortanfang sagt nichts
		default:
			other = true
		}
	}
	if quoted && !strings.Contains(v, " ") {
		return true
	}
	return digit && (lower || upper || other || len(v) >= 6) || lower && upper || other && len(v) >= 8 && !strings.ContainsAny(v, " ")
}
