// Package outbound baut HTTP-Verbindungen zu Adressen auf, die Benutzer eingetragen haben.
//
// Geprüft wird die tatsächlich angewählte IP unmittelbar vor dem Verbinden. Ein Name, der bei der Prüfung
// harmlos und beim Verbinden intern auflöst, kommt damit nicht durch.
package outbound

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"syscall"
	"time"
)

var ErrBlocked = errors.New("ziel nicht erlaubt; interne Netze müssen in RACKLORE_OUTBOUND_ALLOW stehen")

// never bleibt gesperrt, auch wenn ein erlaubtes Netz die Adresse enthält: Dort liegen Zugangsdaten von Cloud-Servern.
var never = prefixes("169.254.0.0/16", "fe80::/10", "fd00:ec2::254/128", "100.100.100.200/32", "0.0.0.0/8", "::/128", "224.0.0.0/4", "ff00::/8", "255.255.255.255/32")

// internal braucht eine ausdrückliche Erlaubnis. Dazu gehören Netze, die IPv4-Adressen in IPv6 einbetten.
var internal = prefixes("127.0.0.0/8", "::1/128", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "100.64.0.0/10", "fc00::/7",
	"192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
	"64:ff9b::/96", "64:ff9b:1::/48", "2002::/16", "2001::/23", "2001:db8::/32", "::/96", "fec0::/10")

func prefixes(list ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(list))
	for i, s := range list {
		out[i] = netip.MustParsePrefix(s)
	}
	return out
}

func contains(list []netip.Prefix, ip netip.Addr) bool {
	for _, p := range list {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

type Guard struct{ allow []netip.Prefix }

func NewGuard(allow []netip.Prefix) *Guard { return &Guard{allow} }

func (g *Guard) Allowed(ip netip.Addr) bool {
	ip = ip.Unmap().WithZone("")
	switch {
	case !ip.IsValid(), contains(never, ip):
		return false
	case contains(internal, ip):
		return contains(g.allow, ip)
	}
	return true
}

func (g *Guard) control(_ context.Context, _, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return fmt.Errorf("%w: %s", ErrBlocked, address)
	}
	if !g.Allowed(ap.Addr()) {
		return ErrBlocked
	}
	return nil
}

func (g *Guard) dialer() *net.Dialer {
	return &net.Dialer{Timeout: 5 * time.Second, ControlContext: g.control}
}

// Dial baut eine TCP-Verbindung auf.
func (g *Guard) Dial(ctx context.Context, address string) (net.Conn, error) {
	return g.dialer().DialContext(ctx, "tcp", address)
}

// Resolve liefert die erste erlaubte Adresse eines Namens. Der Aufrufer muss genau diese Adresse benutzen.
func (g *Guard) Resolve(ctx context.Context, host string) (netip.Addr, error) {
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return netip.Addr{}, err
	}
	for _, ip := range ips {
		if g.Allowed(ip) {
			return ip.Unmap(), nil
		}
	}
	return netip.Addr{}, ErrBlocked
}

// Reason nennt die Ursache grob, ohne Einzelheiten aus dem Netz preiszugeben.
func Reason(err error) string {
	var (
		timeout interface{ Timeout() bool }
		dns     *net.DNSError
		cert    *tls.CertificateVerificationError
	)
	switch {
	case errors.Is(err, ErrBlocked):
		return "blocked"
	case errors.As(err, &dns) && !dns.IsTimeout:
		return "dns"
	case errors.As(err, &timeout) && timeout.Timeout():
		return "timeout"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "refused"
	case errors.As(err, &cert):
		return "certificate"
	}
	return "unreachable"
}

// Client folgt keinen Weiterleitungen und benutzt keinen Proxy, der die Prüfung umgehen würde.
func (g *Guard) Client(timeout time.Duration) *http.Client {
	dialer := g.dialer()
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{DialContext: dialer.DialContext, TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: timeout,
			MaxIdleConns: 10, IdleConnTimeout: 30 * time.Second, MaxResponseHeaderBytes: 64 << 10, ForceAttemptHTTP2: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// Fingerprint ist der SHA-256-Fingerabdruck eines Zertifikats, klein geschrieben und ohne Trennzeichen.
func Fingerprint(c *x509.Certificate) string {
	sum := sha256.Sum256(c.Raw)
	return hex.EncodeToString(sum[:])
}

// Pinned vertraut genau den Zertifikaten mit diesen Fingerabdrücken, sonst keinem. Das ersetzt die Prüfung über eine
// Zertifizierungsstelle, denn selbst ausgestellte Zertifikate bestehen sie nie.
func (g *Guard) Pinned(timeout time.Duration, fingerprints []string) *http.Client {
	c := g.Client(timeout)
	c.Transport.(*http.Transport).TLSClientConfig = &tls.Config{
		InsecureSkipVerify: true, // VerifyConnection läuft trotzdem, auch bei wiederaufgenommenen Verbindungen
		VerifyConnection: func(s tls.ConnectionState) error {
			if len(s.PeerCertificates) > 0 && slices.Contains(fingerprints, Fingerprint(s.PeerCertificates[0])) {
				return nil
			}
			return &tls.CertificateVerificationError{UnverifiedCertificates: s.PeerCertificates, Err: errors.New("unbekannter fingerabdruck")}
		},
	}
	return c
}

// Certificate holt das Zertifikat eines Servers zum Vergleichen. Außer dem Verbindungsaufbau wird nichts gesendet.
func (g *Guard) Certificate(ctx context.Context, address string) (*x509.Certificate, error) {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	raw, err := g.Dial(ctx, address)
	if err != nil {
		return nil, err
	}
	defer raw.Close()
	conn := tls.Client(raw, &tls.Config{ServerName: host, InsecureSkipVerify: true})
	if err := conn.HandshakeContext(ctx); err != nil {
		return nil, err
	}
	return conn.ConnectionState().PeerCertificates[0], nil
}
