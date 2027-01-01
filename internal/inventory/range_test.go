package inventory

import "testing"

func TestParseRange(t *testing.T) {
	for in, want := range map[string]string{
		"10.0.0.100-10.0.0.200": "10.0.0.100 10.0.0.200", " 10.0.0.100 – 199 ": "10.0.0.100 10.0.0.199", "10.0.0.1 bis 10.0.0.9": "10.0.0.1 10.0.0.9",
		"10.0.0.1 to 9": "10.0.0.1 10.0.0.9", "": "", "10.0.0.9-10.0.0.1": "", "10.0.0.1-300": "", "10.0.0.1-5-9": "", "fd00::1-fd00::9": "", "aus": "",
	} {
		from, to, ok := parseRange(in)
		if got := from.String() + " " + to.String(); ok != (want != "") || ok && got != want {
			t.Errorf("%q: %v %s", in, ok, got)
		}
	}
}
