package entrytype

import (
	"math"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"racklore/internal/network"
)

const maxValueLength = 2000

// Value ist ein geprüfter Feldwert. Num ist gesetzt, wenn numerisch sortiert werden kann.
type Value struct {
	Text string
	Num  *float64
}

var (
	// Bewusst eng: javascript:, data: und file: wären als Link gefährlich.
	urlSchemes  = []string{"http", "https", "ssh", "sftp", "ftp", "smb", "nfs", "rdp", "vnc"}
	sizePattern = regexp.MustCompile(`(?i)^(\d+(?:[.,]\d+)?)\s*(b|[kmgtp](?:i?b)?)?$`)
)

// Normalize prüft eine Eingabe und liefert die gespeicherte Form. code ist leer, wenn alles passt.
func (f Field) Normalize(raw string) (v Value, code string) {
	raw = strings.TrimSpace(raw)
	if utf8.RuneCountInString(raw) > maxValueLength {
		return Value{}, "too_long"
	}
	num := func(n float64) *float64 { return &n }

	switch f.Kind {
	case KindText:
		return Value{Text: raw}, ""
	case KindNumber:
		n, err := strconv.ParseFloat(strings.Replace(raw, ",", ".", 1), 64)
		if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
			return Value{}, "invalid_number"
		}
		return Value{Text: strconv.FormatFloat(n, 'f', -1, 64), Num: num(n)}, ""
	case KindSelect:
		if !slices.Contains(f.Options, raw) {
			return Value{}, "invalid_option"
		}
		return Value{Text: raw}, ""
	case KindDate:
		d, err := time.Parse(time.DateOnly, raw)
		if err != nil {
			return Value{}, "invalid_date"
		}
		return Value{Text: raw, Num: num(float64(d.Unix()))}, ""
	case KindURL:
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" || !slices.Contains(urlSchemes, strings.ToLower(u.Scheme)) {
			return Value{}, "invalid_url"
		}
		if _, hasPassword := u.User.Password(); hasPassword {
			return Value{}, "url_with_password"
		}
		return Value{Text: raw}, ""
	case KindSize:
		n, ok := parseSize(raw)
		if !ok {
			return Value{}, "invalid_size"
		}
		return Value{Text: strconv.FormatInt(n, 10), Num: num(float64(n))}, ""
	case KindIP:
		ip, err := network.ParseIP(raw)
		if err != nil {
			return Value{}, "invalid_ip"
		}
		return Value{Text: ip.String()}, ""
	case KindCIDR:
		p, err := netip.ParsePrefix(raw)
		if err != nil {
			return Value{}, "invalid_cidr"
		}
		return Value{Text: p.Masked().String()}, ""
	case KindBool:
		switch raw {
		case "true":
			return Value{Text: raw, Num: num(1)}, ""
		case "false":
			return Value{Text: raw, Num: num(0)}, ""
		}
		return Value{}, "invalid_option"
	case KindRef:
		if _, err := uuid.Parse(raw); err != nil {
			return Value{}, "invalid_ref"
		}
		return Value{Text: raw}, ""
	}
	return Value{}, "invalid_option"
}

// parseSize versteht Bytes und Einheiten: GB rechnet mit 1000, GiB mit 1024.
func parseSize(s string) (int64, bool) {
	m := sizePattern.FindStringSubmatch(s)
	if m == nil {
		return 0, false
	}
	n, err := strconv.ParseFloat(strings.Replace(m[1], ",", ".", 1), 64)
	if err != nil {
		return 0, false
	}
	unit := strings.ToLower(m[2])
	base := 1000.0
	if strings.Contains(unit, "i") {
		base = 1024
	}
	exp := 0
	if unit != "" {
		exp = strings.IndexByte("bkmgtp", unit[0])
	}
	n *= math.Pow(base, float64(exp))
	// Oberhalb von 2^53 wäre der Wert im Browser nicht mehr exakt darstellbar.
	if n > 1<<53 {
		return 0, false
	}
	return int64(math.Round(n)), true
}
