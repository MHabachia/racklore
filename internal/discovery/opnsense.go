package discovery

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strconv"

	"racklore/internal/entrytype"
	"racklore/internal/network"
	"racklore/internal/problem"
)

const (
	dhcpKea     = "kea"
	dhcpDnsmasq = "dnsmasq"
)

var dhcpPaths = map[string]string{dhcpKea: "/api/kea/leases4/search", dhcpDnsmasq: "/api/dnsmasq/leases/search"}

type opnInterface struct {
	ID       string            `json:"identifier"` // leer: nicht zugewiesen
	Name     string            `json:"description"`
	Enabled  bool              `json:"enabled"`
	MAC      string            `json:"macaddr"`
	LinkType string            `json:"link_type"`
	Gateways []json.RawMessage `json:"gateways"`
	VLAN     any               `json:"vlan_tag"` // Zahl, Text oder null
	IPv4     []struct {
		Address string `json:"ipaddr"` // mit Präfixlänge
		Shared  any    `json:"vhid"`   // gesetzt: gemeinsame Adresse mehrerer Firewalls
	} `json:"ipv4"`
}

type opnNeighbour struct {
	MAC       string `json:"mac"`
	IP        string `json:"ip"`
	Name      string `json:"hostname"`
	Permanent bool   `json:"permanent"`
	Expired   bool   `json:"expired"`
}

type opnLease struct {
	MAC  string `json:"hwaddr"`
	Name string `json:"hostname"`
}

func cleanOPNsenseConfig(in Config, out *Config, bad *problem.Validation) {
	cleanUser(in, out, bad)
	if out.DHCP = in.DHCP; out.DHCP != "" && dhcpPaths[out.DHCP] == "" {
		bad.Add("dhcp", "invalid_option")
	}
}

// readOPNsense liest Netze und Nachbarn. Felder und Pfade stammen aus dem Quelltext von OPNsense 26.7.
func readOPNsense(ctx context.Context, c *conn, cfg Config) (*snapshot, error) {
	snap := &snapshot{}
	unreadable := 0
	neighbours, skipped, err := opnRows(ctx, c, "/api/diagnostics/interface/search_arp", func(n opnNeighbour) bool { return hardware(n.MAC) != "" })
	if err != nil {
		return nil, err
	}
	unreadable += skipped
	interfaces, skipped, err := opnRows(ctx, c, "/api/interfaces/overview/interfaces_info", func(opnInterface) bool { return true })
	overview := !errors.Is(err, errDenied)
	if err != nil && overview {
		return nil, err
	}
	unreadable += skipped
	names := map[string]string{}
	if cfg.DHCP != "" {
		leases, _, err := opnRows(ctx, c, dhcpPaths[cfg.DHCP], func(l opnLease) bool { return true })
		switch {
		case errors.Is(err, errDenied), errors.Is(err, errNotFound):
			snap.hint("names_denied", 1)
		case err != nil:
			return nil, err
		}
		for _, l := range leases {
			if mac := hardware(l.MAC); mac != "" && l.Name != "*" { // so schreibt Dnsmasq "ohne Namen"
				names[mac] = cmp.Or(names[mac], l.Name)
			}
		}
	}
	if !overview {
		snap.hint("networks_denied", 1)
	}
	snap.hint("unreadable", unreadable)

	firewall := Object{Ref: "firewall", Kind: "device", Name: "OPNsense", Online: true, Loose: true, // läuft womöglich als VM
		Fields: map[string]string{entrytype.DeviceTypeKey: "firewall"}, NICs: []network.Interface{}}
	own := map[string]bool{}
	for _, x := range interfaces {
		mac := hardware(x.MAC)
		if mac == "" || mac == "00:00:00:00:00:00" {
			continue
		}
		own[mac] = true
		if x.ID == "" || !x.Enabled {
			continue
		}
		// VLANs teilen sich die MAC ihrer Karte.
		i := slices.IndexFunc(firewall.NICs, func(n network.Interface) bool { return n.MAC == mac })
		if i < 0 {
			i = len(firewall.NICs)
			firewall.NICs = append(firewall.NICs, network.Interface{Name: x.Name, MAC: mac, Addresses: []string{}})
		}
		for _, ip := range x.IPv4 {
			if ip.Shared == nil {
				firewall.NICs[i].Addresses = append(firewall.NICs[i].Addresses, privateIP(ip.Address)...)
			}
		}
	}
	snap.objects = append(snap.objects, firewall)
	for _, x := range interfaces {
		if o, ok := opnNetwork(x); ok {
			snap.objects = append(snap.objects, o)
		}
	}
	n := newNeighbours()
	for _, x := range neighbours {
		mac := hardware(x.MAC)
		// Eigene Adressen stehen als dauerhaft in der Liste, von Hand eingetragene Geräte allerdings auch.
		if x.Expired || own[mac] || x.Permanent && !overview {
			continue
		}
		n.add(mac, x.IP, cmp.Or(names[mac], x.Name), "")
	}
	snap.objects = append(snap.objects, n.list...)
	return snap, nil
}

// opnNetwork macht aus einer Schnittstelle ein Netz. Wo ein Gateway steht, geht es zum Anbieter oder zum nächsten
// Router: Dieses Netz gehört nicht der Firewall.
func opnNetwork(x opnInterface) (o Object, ok bool) {
	if x.ID == "" || !x.Enabled || x.LinkType != "static" || len(x.Gateways) > 0 {
		return o, false
	}
	var gateway netip.Prefix
	shared := false
	for _, a := range x.IPv4 {
		p, err := netip.ParsePrefix(a.Address)
		if err != nil || !p.Addr().Is4() || !p.Addr().IsPrivate() || p.Bits() > 30 {
			continue
		}
		// Teilen sich zwei Firewalls eine Adresse, ist sie das Gateway der Geräte.
		if !gateway.IsValid() || a.Shared != nil && !shared && gateway.Masked() == p.Masked() {
			gateway, shared = p, a.Shared != nil
		}
	}
	if !gateway.IsValid() {
		return o, false
	}
	o = Object{Ref: "network:" + x.ID, Kind: "network", Name: cmp.Or(clean(x.Name), x.ID), Online: true,
		Fields: map[string]string{"cidr": gateway.Masked().String(), "gateway": gateway.Addr().String()}}
	if x.VLAN != nil {
		if id, err := strconv.Atoi(fmt.Sprint(x.VLAN)); err == nil && id >= 1 && id <= 4094 {
			o.Fields["vlan_id"] = strconv.Itoa(id)
		}
	}
	return o, true
}

func opnRows[T any](ctx context.Context, c *conn, path string, valid func(T) bool) ([]T, int, error) {
	var page struct {
		Rows *[]json.RawMessage `json:"rows"`
	}
	if err := c.get(ctx, path, &page); err != nil {
		return nil, 0, err
	}
	if page.Rows == nil {
		return nil, 0, errFormat
	}
	return decode(*page.Rows, valid)
}
