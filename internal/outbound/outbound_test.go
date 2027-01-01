package outbound

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
)

func TestAllowed(t *testing.T) {
	g := NewGuard(prefixes("192.168.1.0/24", "169.254.0.0/16", "0.0.0.0/0"))
	closed := NewGuard(nil)
	for _, tt := range []struct {
		ip           string
		open, closed bool
	}{
		{"93.184.216.34", true, true}, {"2606:4700::1111", true, true},
		{"192.168.1.5", true, false}, {"::ffff:192.168.1.5", true, false}, {"127.0.0.1", true, false},
		{"169.254.169.254", false, false}, {"::ffff:169.254.169.254", false, false}, {"0.0.0.0", false, false},
		{"::1", false, false}, {"fd12::1", false, false}, {"fe80::1%eth0", false, false},
		{"64:ff9b::7f00:1", false, false}, {"2002:7f00:1::", false, false}, {"::127.0.0.1", false, false},
	} {
		ip := netip.MustParseAddr(tt.ip)
		if g.Allowed(ip) != tt.open || closed.Allowed(ip) != tt.closed {
			t.Errorf("%s: %v %v", tt.ip, g.Allowed(ip), closed.Allowed(ip))
		}
	}
}

func TestClient(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		http.Redirect(w, r, "/weiter", http.StatusFound)
	}))
	defer srv.Close()
	if _, err := NewGuard(nil).Client(time.Second).Get(srv.URL); !errors.Is(err, ErrBlocked) || hits != 0 {
		t.Fatalf("%v, %d aufrufe", err, hits)
	}
	// Auch ein Name wird erst nach der Auflösung beurteilt.
	if _, err := NewGuard(nil).Client(time.Second).Get("http://localhost:1/"); !errors.Is(err, ErrBlocked) {
		t.Fatalf("%v", err)
	}
	res, err := NewGuard(prefixes("127.0.0.0/8")).Client(time.Second).Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusFound || hits != 1 {
		t.Fatalf("weiterleitung verfolgt: %d, %d aufrufe", res.StatusCode, hits)
	}
}
