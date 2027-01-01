package monitor

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"syscall"
	"time"

	"racklore/internal/outbound"
)

// probeError ist eine Ursache, die outbound nicht kennt.
type probeError string

func (e probeError) Error() string { return string(e) }

const (
	errStatus     probeError = "http_status"
	errPingDenied probeError = "ping_denied"
)

type prober struct {
	guard            *outbound.Guard
	strict, insecure *http.Client
}

func newProber(g *outbound.Guard) *prober {
	p := &prober{guard: g, strict: g.Client(timeout), insecure: g.Client(timeout)}
	for _, c := range []*http.Client{p.strict, p.insecure} {
		c.Transport.(*http.Transport).DisableKeepAlives = true // jede Prüfung soll wirklich verbinden
	}
	// Nur für Ziele, bei denen ein Administrator es ausdrücklich eingeschaltet hat. Übertragen wird nichts Geheimes.
	p.insecure.Transport.(*http.Transport).TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	return p
}

func (p *prober) probe(ctx context.Context, c CheckConfig) (*x509.Certificate, error) {
	switch c.Kind {
	case KindHTTP:
		return p.http(ctx, c)
	case KindTCP:
		conn, err := p.guard.Dial(ctx, c.Target)
		if err != nil {
			return nil, err
		}
		return nil, conn.Close()
	case KindPing:
		ip, err := p.guard.Resolve(ctx, c.Target)
		if err != nil {
			return nil, err
		}
		return nil, ping(ctx, ip)
	}
	return nil, fmt.Errorf("unbekannte prüfung %q", c.Kind)
}

// http liefert auch bei Fehlern das Zertifikat des Ziels, sofern es eines gezeigt hat.
func (p *prober) http(ctx context.Context, c CheckConfig) (*x509.Certificate, error) {
	client := p.strict
	if c.Insecure {
		client = p.insecure
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Racklore")
	res, err := client.Do(req)
	if err != nil {
		// Auch ein abgelehntes Zertifikat nennt sein Ablaufdatum.
		var bad *tls.CertificateVerificationError
		if errors.As(err, &bad) {
			return leaf(bad.UnverifiedCertificates), err
		}
		return nil, err
	}
	defer res.Body.Close()
	var cert *x509.Certificate
	if res.TLS != nil {
		cert = leaf(res.TLS.PeerCertificates)
	}
	if _, err := io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10)); err != nil {
		return cert, err
	}
	// Eine Anmeldeseite oder Weiterleitung zeigt, dass der Dienst lebt.
	if res.StatusCode < 400 || res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden {
		return cert, nil
	}
	return cert, errStatus
}

func leaf(chain []*x509.Certificate) *x509.Certificate {
	if len(chain) == 0 {
		return nil
	}
	return chain[0]
}

// ping benutzt die ICMP-Sockets des Kernels, die ohne Root-Rechte auskommen. Der Kernel setzt Kennung und Prüfsumme
// und stellt nur Antworten auf die eigene Anfrage zu.
func ping(ctx context.Context, ip netip.Addr) error {
	family, proto, request, reply := syscall.AF_INET, syscall.IPPROTO_ICMP, byte(8), byte(0)
	if ip.Is6() {
		family, proto, request, reply = syscall.AF_INET6, syscall.IPPROTO_ICMPV6, 128, 129
	}
	fd, err := syscall.Socket(family, syscall.SOCK_DGRAM, proto)
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			return errPingDenied
		}
		return fmt.Errorf("icmp-socket: %w", err)
	}
	f := os.NewFile(uintptr(fd), "icmp")
	conn, err := net.FilePacketConn(f)
	if err := errors.Join(err, f.Close()); err != nil { // conn arbeitet mit einer eigenen Kopie
		return fmt.Errorf("icmp-socket: %w", err)
	}
	defer conn.Close()

	target := net.UDPAddrFromAddrPort(netip.AddrPortFrom(ip, 0))
	buf := make([]byte, 1500)
	for seq := uint16(1); ; seq++ {
		msg := make([]byte, 16)
		msg[0] = request
		binary.BigEndian.PutUint16(msg[6:], seq)
		binary.BigEndian.PutUint16(msg[2:], checksum(msg))
		if _, err := conn.WriteTo(msg, target); err != nil {
			return err
		}
		wait := time.Now().Add(2 * time.Second)
		if limit, ok := ctx.Deadline(); ok && limit.Before(wait) {
			wait = limit
		}
		if err := conn.SetReadDeadline(wait); err != nil {
			return err
		}
		n, _, err := conn.ReadFrom(buf)
		if err == nil && n >= 8 && buf[0] == reply {
			return nil
		}
		// Ein einzelnes Paket darf verloren gehen.
		if err != nil && !errors.Is(err, os.ErrDeadlineExceeded) || seq == 3 || ctx.Err() != nil {
			return errors.Join(err, ctx.Err(), os.ErrDeadlineExceeded)
		}
	}
}

func checksum(b []byte) uint16 {
	var sum uint32
	for i := 0; i+1 < len(b); i += 2 {
		sum += uint32(binary.BigEndian.Uint16(b[i:]))
	}
	for sum > 0xffff {
		sum = sum>>16 + sum&0xffff
	}
	return ^uint16(sum)
}
