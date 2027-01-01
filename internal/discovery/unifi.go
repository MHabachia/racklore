package discovery

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"uuid"

	"racklore/internal/entrytype"
	"racklore/internal/network"
	"racklore/internal/relation"
)

const (
	unifiBase     = "/proxy/network/integration/v1"
	unifiPage     = 200
	unifiMinMajor = 10 // ältere Versionen nennen keine Netze
)

type unifiSite struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Internal string `json:"internalReference"`
}

type unifiNetwork struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Enabled    *bool  `json:"enabled"`
	Management string `json:"management"`
	VLAN       int    `json:"vlanId"`
	DeviceID   string `json:"deviceId"`
	IPv4       struct {
		Host   string `json:"hostIpAddress"`
		Prefix int    `json:"prefixLength"`
		DHCP   struct {
			Range struct {
				Start string `json:"start"`
				Stop  string `json:"stop"`
			} `json:"ipAddressRange"`
		} `json:"dhcpConfiguration"`
	} `json:"ipv4Configuration"`
}

type unifiDevice struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Model    string   `json:"model"`
	MAC      string   `json:"macAddress"`
	IP       string   `json:"ipAddress"`
	State    string   `json:"state"`
	Features []string `json:"features"`
}

type unifiClient struct {
	Type   string `json:"type"`
	Name   string `json:"name"`
	MAC    string `json:"macAddress"`
	IP     string `json:"ipAddress"`
	Uplink string `json:"uplinkDeviceId"`
	Access struct {
		Type string `json:"type"`
	} `json:"access"`
}

// readUnifi liest einen Standort eines UniFi-Gateways: Netze, UniFi-Geräte und verbundene Geräte.
func readUnifi(ctx context.Context, c *conn, cfg Config) (*snapshot, error) {
	c.base += unifiBase
	var info struct {
		Version string `json:"applicationVersion"`
	}
	if err := c.get(ctx, "/info", &info); err != nil {
		return nil, err
	}
	snap := &snapshot{version: clean(info.Version)}
	major, _, _ := strings.Cut(info.Version, ".")
	if n, err := strconv.Atoi(major); err == nil && n < unifiMinMajor {
		return nil, errTooOld
	}
	site, err := unifiFindSite(ctx, c, cfg.Site)
	if err != nil {
		return nil, err
	}
	unreadable := 0
	networks, skipped, err := unifiList(ctx, c, site+"/networks", func(n unifiNetwork) bool { return isID(n.ID) && n.Name != "" })
	if err != nil {
		return nil, err
	}
	unreadable += skipped
	networks = slices.DeleteFunc(networks, func(n unifiNetwork) bool { return n.Enabled != nil && !*n.Enabled })
	failures := make([]error, len(networks))
	each(len(networks), func(i int) {
		list := networks[i]
		failures[i] = c.get(ctx, site+"/networks/"+list.ID, &networks[i])
		networks[i].ID, networks[i].Name = list.ID, list.Name
	})
	for _, err := range failures {
		if err != nil {
			return nil, err // ohne die Netze fehlten auch die Adressen des Gateways
		}
	}
	devices, skipped, err := unifiList(ctx, c, site+"/devices", func(d unifiDevice) bool { return isID(d.ID) && hardware(d.MAC) != "" })
	if err != nil {
		return nil, err
	}
	unreadable += skipped
	var clients []unifiClient
	if cfg.Clients != ClientsNone {
		if clients, skipped, err = unifiList(ctx, c, site+"/clients", func(c unifiClient) bool { return c.Type != "" }); err != nil {
			return nil, err
		}
		unreadable += skipped
	}
	snap.hint("unreadable", unreadable)

	for _, n := range networks {
		snap.objects = append(snap.objects, unifiNet(n))
	}
	objects := make([]Object, len(devices))
	var failed atomic.Int64
	each(len(devices), func(i int) {
		d := devices[i]
		objects[i] = unifiGear(d, networks)
		var more struct {
			Uplink struct {
				ID string `json:"deviceId"`
			} `json:"uplink"`
		}
		if err := c.get(ctx, site+"/devices/"+d.ID, &more); err != nil {
			objects[i].Partial = true
			failed.Add(1)
		} else if more.Uplink.ID != "" && more.Uplink.ID != d.ID {
			objects[i].Links = []Link{{Type: relation.ConnectedTo, Ref: "device:" + more.Uplink.ID}}
		}
	})
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	snap.hint("uplink_unreadable", int(failed.Load()))
	snap.objects = append(snap.objects, objects...)
	seen := map[string]bool{}
	for _, x := range clients {
		mac := hardware(x.MAC)
		wanted := x.Type == "WIRED" || x.Type == "WIRELESS" && cfg.Clients == ClientsAll
		if !wanted || mac == "" || seen[mac] || x.Access.Type == "GUEST" { // Gäste und VPN gehören nicht zum Homelab
			continue
		}
		seen[mac] = true
		o := Object{Ref: "client:" + mac, Kind: "device", Name: cmp.Or(clean(x.Name), mac), Online: true, Loose: true, Away: true,
			NICs: []network.Interface{{MAC: mac, Addresses: privateIP(x.IP)}}}
		if x.Uplink != "" {
			via := viaLAN
			if x.Type == "WIRELESS" {
				via = viaWLAN
			}
			o.Links = []Link{{Type: relation.ConnectedTo, Ref: "device:" + x.Uplink, Note: via}}
		}
		snap.objects = append(snap.objects, o)
	}
	return snap, nil
}

// isID schützt die Pfade der weiteren Anfragen vor dem, was der Server als ID ausgibt.
func isID(s string) bool { _, err := uuid.Parse(s); return err == nil && len(s) == 36 }

func hardware(raw string) string {
	mac, err := net.ParseMAC(raw)
	if err != nil || len(mac) != 6 {
		return ""
	}
	return mac.String()
}

func unifiList[T any](ctx context.Context, c *conn, path string, valid func(T) bool) ([]T, int, error) {
	var all []json.RawMessage
	for {
		var page struct {
			Total *int              `json:"totalCount"`
			Data  []json.RawMessage `json:"data"`
		}
		if err := c.get(ctx, fmt.Sprintf("%s?offset=%d&limit=%d", path, len(all), unifiPage), &page); err != nil {
			return nil, 0, err
		}
		if page.Total == nil {
			return nil, 0, errFormat
		}
		all = append(all, page.Data...)
		if len(page.Data) == 0 || len(all) >= *page.Total {
			return decode(all, valid)
		}
		if len(all) >= maxObjects {
			return nil, 0, errTooLarge
		}
	}
}

// unifiFindSite: Die VLAN-IDs mehrerer Standorte kämen sich in die Quere, deshalb steht eine Quelle für genau einen.
func unifiFindSite(ctx context.Context, c *conn, name string) (string, error) {
	sites, _, err := unifiList(ctx, c, "/sites", func(s unifiSite) bool { return isID(s.ID) })
	if err != nil {
		return "", err
	}
	if name != "" {
		sites = slices.DeleteFunc(sites, func(s unifiSite) bool {
			return !strings.EqualFold(s.Name, name) && !strings.EqualFold(s.Internal, name)
		})
	}
	switch len(sites) {
	case 0:
		return "", errNoSite
	case 1:
		return "/sites/" + sites[0].ID, nil
	}
	return "", errManySites
}

func unifiNet(n unifiNetwork) Object {
	o := Object{Ref: "network:" + n.ID, Kind: "network", Name: n.Name, Online: true, Fields: map[string]string{}}
	if n.VLAN >= 1 && n.VLAN <= 4094 {
		o.Fields["vlan_id"] = strconv.Itoa(n.VLAN)
	}
	if ip, err := netip.ParseAddr(n.IPv4.Host); err == nil && ip.Is4() {
		if p, err := ip.Prefix(n.IPv4.Prefix); err == nil && n.IPv4.Prefix > 0 {
			o.Fields["cidr"], o.Fields["gateway"] = p.String(), ip.String()
			from, errA := netip.ParseAddr(n.IPv4.DHCP.Range.Start)
			to, errB := netip.ParseAddr(n.IPv4.DHCP.Range.Stop)
			if errA == nil && errB == nil {
				o.Fields["dhcp_range"] = from.String() + " - " + to.String()
			}
		}
	}
	return o
}

func unifiGear(d unifiDevice, networks []unifiNetwork) Object {
	gateway := slices.Contains(d.Features, "gateway")
	addresses := []string{}
	// Als eigene Adresse nennt ein Gateway womöglich die öffentliche. Erkennbar ist es an denen seiner Netze.
	for _, n := range networks {
		if n.Management == "GATEWAY" && gateway || n.DeviceID == d.ID {
			addresses = append(addresses, privateIP(n.IPv4.Host)...)
		}
	}
	for _, ip := range privateIP(d.IP) {
		if !slices.Contains(addresses, ip) {
			addresses = append(addresses, ip)
		}
	}
	o := Object{Ref: "device:" + d.ID, Kind: "device", Name: cmp.Or(clean(d.Name), clean(d.Model), "UniFi"),
		Online: d.State != "OFFLINE" && d.State != "CONNECTION_INTERRUPTED",
		Fields: map[string]string{"model": d.Model}, NICs: []network.Interface{{MAC: hardware(d.MAC), Addresses: addresses}}}
	switch {
	case gateway:
		o.Fields[entrytype.DeviceTypeKey] = "router"
	case slices.Contains(d.Features, "accessPoint"):
		o.Fields[entrytype.DeviceTypeKey] = "access_point"
	case slices.Contains(d.Features, "switching"):
		o.Fields[entrytype.DeviceTypeKey] = "switch"
	}
	return o
}

// privateIP: Öffentliche Adressen sind personenbezogen und für die Dokumentation nutzlos.
func privateIP(raw string) []string {
	if ip, ok := usableIP(raw); ok && ip.IsPrivate() {
		return []string{ip.String()}
	}
	return []string{}
}
