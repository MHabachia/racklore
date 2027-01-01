package discovery

import (
	"strings"
	"testing"
)

// Die Werte stehen in RFC 7616, Abschnitt 3.9.1.
func TestDigestAnswer(t *testing.T) {
	const (
		uri    = "/dir/index.html"
		cnonce = "f2/wE4q74E6zIJEtWaHKaf5wv/H5QzzpXusqGemxURZJ"
		common = `realm="http-auth@example.org", qop="auth, auth-int", nonce="7ypf/xlj9XXwfDPEoM4URrv/xwf94BcCAzFZH4GiTo0v", opaque="FQhe/qaU925kfnzjCev0ciny7QMkPqMAFRtzCUYo5tdS"`
	)
	l := login{"Mufasa", "Circle of Life"}
	for name, tt := range map[string]struct{ challenge, response string }{
		"MD5":            {"Digest algorithm=MD5, " + common, "8ca523f5e9506fed4657c9700eebdbec"},
		"ohne Verfahren": {"digest " + common, "8ca523f5e9506fed4657c9700eebdbec"},
		"SHA-256":        {"Digest " + common + ", algorithm=SHA-256", "753927fa0e85d155564e2e272a28d1802ca10daf4496794697cf8db5856cb6c1"},
	} {
		got, err := l.answer([]string{`Basic realm="x"`, tt.challenge}, "GET", uri, cnonce)
		if err != nil || !strings.Contains(got, `response="`+tt.response+`"`) || !strings.Contains(got, `opaque="FQhe/`) || strings.Contains(got, l.password) {
			t.Errorf("%s: %s %v", name, got, err)
		}
	}
	for _, bad := range []string{"", `Basic realm="x"`, `Digest realm="x", qop="auth"`, `Digest realm="x", nonce="y"`, `Digest realm="x", nonce="y", qop="auth", algorithm=MD5-sess`} {
		if _, err := l.answer([]string{bad}, "GET", uri, ""); err != errUnauthorized {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

func TestFritzVersion(t *testing.T) {
	for raw, want := range map[string]string{
		"154.08.02": "8.02", "FRITZBOX UPnP/1.0 AVM FRITZ!Box Fon WLAN 7270 v3 74.04.85": "4.85", "113.07.57": "7.57", "08.60": "8.60",
		"FRITZ!Box 7590": "", "": "",
	} {
		if got, _ := fritzVersion(raw); got != want {
			t.Errorf("%q: %q statt %q", raw, got, want)
		}
	}
}

func TestFleeting(t *testing.T) {
	for mac, want := range map[string]bool{"da:a1:19:00:00:01": true, "02:42:ac:11:00:02": true, "52:54:00:12:34:56": false, "bc:24:11:00:01:00": false, "00:11:32:00:00:09": false} {
		if fleeting(mac) != want {
			t.Errorf("%s: %v", mac, !want)
		}
	}
}
