// Package network beschreibt Schnittstellen, Adressen und Ports von Einträgen.
package network

import (
	"fmt"
	"net"
	"net/netip"
	"strings"
	"unicode/utf8"

	"racklore/internal/problem"
)

const (
	maxInterfaces = 64
	maxAddresses  = 64
	maxPorts      = 512
)

type Interface struct {
	Name      string   `json:"name" maxLength:"64"`
	MAC       string   `json:"mac" maxLength:"64"`
	Addresses []string `json:"addresses" nullable:"false" doc:"IPv4 oder IPv6 ohne Präfixlänge"`
}

type Port struct {
	BindIP     string `json:"bindIp" maxLength:"64" doc:"leer = alle Adressen"`
	HostPort   int    `json:"hostPort" minimum:"0" maximum:"65535" doc:"0 = nicht veröffentlicht"`
	TargetPort int    `json:"targetPort" minimum:"1" maximum:"65535"`
	Proto      string `json:"proto" enum:"tcp,udp"`
}

func (p Port) String() string {
	port := p.HostPort
	if port == 0 {
		port = p.TargetPort
	}
	return fmt.Sprintf("%d/%s", port, p.Proto)
}

// ParseIP liefert die normalisierte Adresse ohne IPv4-in-IPv6-Verpackung.
func ParseIP(s string) (netip.Addr, error) {
	a, err := netip.ParseAddr(strings.TrimSpace(s))
	if err != nil {
		return netip.Addr{}, err
	}
	if a.Zone() != "" {
		return netip.Addr{}, fmt.Errorf("adresse mit zone: %q", s)
	}
	return a.Unmap(), nil
}

func NormalizeInterfaces(in []Interface) ([]Interface, error) {
	var bad problem.Validation
	if len(in) > maxInterfaces {
		return nil, problem.Invalid("interfaces", "too_many")
	}
	out := make([]Interface, 0, len(in))
	for i, nic := range in {
		path := fmt.Sprintf("interfaces[%d]", i)
		n := Interface{Name: strings.TrimSpace(nic.Name), Addresses: []string{}}
		if utf8.RuneCountInString(n.Name) > 64 {
			bad.Add(path+".name", "too_long")
		}
		if mac := strings.TrimSpace(nic.MAC); mac != "" {
			hw, err := net.ParseMAC(mac)
			if err != nil || len(hw) != 6 {
				bad.Add(path+".mac", "invalid_mac")
			} else {
				n.MAC = hw.String()
			}
		}
		if len(nic.Addresses) > maxAddresses {
			bad.Add(path+".addresses", "too_many")
			continue
		}
		seen := map[netip.Addr]bool{}
		for j, raw := range nic.Addresses {
			if strings.TrimSpace(raw) == "" {
				continue
			}
			ip, err := ParseIP(raw)
			if err != nil {
				bad.Add(fmt.Sprintf("%s.addresses[%d]", path, j), "invalid_ip")
				continue
			}
			if !seen[ip] {
				seen[ip] = true
				n.Addresses = append(n.Addresses, ip.String())
			}
		}
		if n.Name == "" && n.MAC == "" && len(n.Addresses) == 0 {
			continue
		}
		out = append(out, n)
	}
	return out, bad.Err()
}

func NormalizePorts(in []Port) ([]Port, error) {
	var bad problem.Validation
	if len(in) > maxPorts {
		return nil, problem.Invalid("ports", "too_many")
	}
	out := make([]Port, 0, len(in))
	for i, p := range in {
		path := fmt.Sprintf("ports[%d]", i)
		if p.BindIP = strings.TrimSpace(p.BindIP); p.BindIP != "" {
			ip, err := ParseIP(p.BindIP)
			if err != nil {
				bad.Add(path+".bindIp", "invalid_ip")
			} else {
				p.BindIP = ip.String()
			}
		}
		if p.HostPort < 0 || p.HostPort > 65535 {
			bad.Add(path+".hostPort", "invalid_port")
		}
		if p.TargetPort < 1 || p.TargetPort > 65535 {
			bad.Add(path+".targetPort", "invalid_port")
		}
		if p.Proto != "tcp" && p.Proto != "udp" {
			bad.Add(path+".proto", "invalid_option")
		}
		out = append(out, p)
	}
	return out, bad.Err()
}
