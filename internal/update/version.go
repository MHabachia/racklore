package update

import (
	"cmp"
	"regexp"
	"strings"
)

// Aufbau nach semver.org, ohne Build-Angaben: Damit veröffentlicht Racklore nicht.
var pattern = regexp.MustCompile(`^v?(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?$`)

type number struct {
	core [3]string
	pre  []string // leer bei fertigen Versionen
}

func parse(s string) (number, bool) {
	m := pattern.FindStringSubmatch(s)
	if m == nil || len(s) > 50 {
		return number{}, false
	}
	n := number{core: [3]string(m[1:4])}
	if m[4] != "" {
		n.pre = strings.Split(m[4], ".")
	}
	return n, true
}

func (a number) compare(b number) int {
	for i := range a.core {
		if c := digits(a.core[i], b.core[i]); c != 0 {
			return c
		}
	}
	if len(a.pre) == 0 || len(b.pre) == 0 {
		return cmp.Compare(len(b.pre), len(a.pre)) // fertig steht über jeder Vorabversion
	}
	for i := range min(len(a.pre), len(b.pre)) {
		if c := identifier(a.pre[i], b.pre[i]); c != 0 {
			return c
		}
	}
	return cmp.Compare(len(a.pre), len(b.pre))
}

// identifier vergleicht einen Teil der Vorabversion. Zahlen zählen als Zahlen, sonst stünde Beta 9 über Beta 11.
func identifier(a, b string) int {
	switch x, y := numeric(a), numeric(b); {
	case x && y:
		return digits(a, b)
	case x:
		return -1
	case y:
		return 1
	}
	return strings.Compare(a, b)
}

func numeric(s string) bool { return strings.Trim(s, "0123456789") == "" }

// digits vergleicht Zahlen beliebiger Länge.
func digits(a, b string) int {
	a, b = strings.TrimLeft(a, "0"), strings.TrimLeft(b, "0")
	return cmp.Or(cmp.Compare(len(a), len(b)), strings.Compare(a, b))
}
