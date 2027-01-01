package discovery

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"

	"racklore/internal/network"
	"racklore/internal/relation"
)

// number versteht Zahlen, Wahrheitswerte und Zahlen als Text. Proxmox benutzt je nach Stelle alle drei.
type number float64

func (n *number) UnmarshalJSON(raw []byte) error {
	switch text := strings.Trim(string(raw), `"`); text {
	case "true":
		*n = 1
	case "false", "null", "":
		*n = 0
	default:
		f, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return errFormat
		}
		*n = number(f)
	}
	return nil
}

type pveNode struct {
	Type   string  `json:"type"`
	Name   string  `json:"name"`
	IP     string  `json:"ip"`
	Online *number `json:"online"`
}

type pveGuest struct {
	Type     string `json:"type"`
	VMID     number `json:"vmid"`
	Name     string `json:"name"`
	Node     string `json:"node"`
	Status   string `json:"status"`
	Template number `json:"template"`
	CPU      number `json:"maxcpu"`
	Memory   number `json:"maxmem"`
	Disk     number `json:"maxdisk"`
}

func (g pveGuest) path() string {
	return fmt.Sprintf("/nodes/%s/%s/%d", url.PathEscape(g.Node), g.Type, int(g.VMID))
}

type pveInterface struct {
	MAC       string `json:"hardware-address"`
	HWAddr    string `json:"hwaddr"`
	Inet      string `json:"inet"`
	Addresses []struct {
		IP string `json:"ip-address"`
	} `json:"ip-addresses"`
}

var (
	pveCard  = regexp.MustCompile(`^net\d+$`)
	pveMAC   = regexp.MustCompile(`(?i)(?:^|[=,])([0-9a-f]{2}(?::[0-9a-f]{2}){5})(?:,|$)`)
	pveTag   = regexp.MustCompile(`(?:^|,)tag=(\d+)(?:,|$)`)
	pveIP    = regexp.MustCompile(`(?:^|,)ip=([\d./]+)(?:,|$)`)
	pveAgent = regexp.MustCompile(`^(?:enabled=)?1(?:,|$)`)
)

func pveGet[T any](ctx context.Context, c *conn, path string) (T, error) {
	var answer struct {
		Data T `json:"data"`
	}
	err := c.get(ctx, "/api2/json"+path, &answer)
	return answer.Data, err
}

// readProxmox liest einen einzelnen Host oder einen ganzen Cluster.
func readProxmox(ctx context.Context, c *conn, cfg Config) (*snapshot, error) {
	var state []json.RawMessage
	var err error
	for _, c.base = range cfg.URLs {
		// Antwortet ein Host des Clusters nicht, kann ihn der nächste vertreten. Eine Ablehnung gilt für alle.
		if state, err = pveGet[[]json.RawMessage](ctx, c, "/cluster/status"); err == nil || errors.As(err, new(failure)) {
			break
		}
	}
	if err != nil {
		return nil, err
	}
	nodes, _, err := decode(state, func(n pveNode) bool { return n.Type == "node" && n.Name != "" })
	if err != nil {
		return nil, err
	}
	version, err := pveGet[struct {
		Version string `json:"version"`
	}](ctx, c, "/version")
	if err != nil {
		return nil, err
	}
	resources, err := pveGet[[]json.RawMessage](ctx, c, "/cluster/resources")
	if err != nil {
		return nil, err
	}
	var guests []pveGuest
	unreadable := 0
	for _, raw := range resources {
		var g pveGuest
		var kind struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(raw, &kind) != nil || kind.Type != "qemu" && kind.Type != "lxc" {
			continue // Speicher, Hosts und Netze
		}
		if json.Unmarshal(raw, &g) != nil || g.VMID < 1 || g.Node == "" {
			unreadable++
			continue
		}
		if g.Template == 0 {
			guests = append(guests, g)
		}
	}

	snap := &snapshot{version: clean(version.Version)}
	if len(guests) == 0 && unreadable == 0 {
		snap.hint("no_guests", 1)
	}
	snap.hint("unreadable", unreadable)
	offline := map[string]bool{}
	for _, n := range nodes {
		online := n.Online == nil || *n.Online != 0
		offline[n.Name] = !online
		o := Object{Ref: "host:" + n.Name, Kind: "host", Name: n.Name, Online: online}
		ip, ok := usableIP(n.IP)
		if !ok && len(nodes) == 1 { // mit falscher /etc/hosts nennt der Host 127.0.0.1
			if u, err := url.Parse(c.base); err == nil {
				ip, ok = usableIP(u.Hostname())
			}
		}
		if ok {
			o.NICs = []network.Interface{{Addresses: []string{ip.String()}}}
		}
		snap.objects = append(snap.objects, o)
	}

	objects := make([]Object, len(guests))
	var denied, failed atomic.Int64
	each(len(guests), func(i int) {
		g := guests[i]
		o := &objects[i]
		*o = Object{Ref: fmt.Sprintf("guest:%d", int(g.VMID)), Kind: "vm", Name: cmp.Or(g.Name, fmt.Sprintf("VM %d", int(g.VMID))),
			Online: g.Status == "running", Fields: map[string]string{}, Links: []Link{{Type: relation.RunsOn, Ref: "host:" + g.Node}}}
		if g.Type == "lxc" {
			o.Kind = "lxc"
		}
		for key, value := range map[string]number{"cpu": g.CPU, "ram": g.Memory, "disk": g.Disk} {
			if value > 0 {
				o.Fields[key] = strconv.FormatFloat(float64(value), 'f', -1, 64)
			}
		}
		if offline[g.Node] {
			o.Online, o.Partial = false, true
			return
		}
		cards, agent, err := pveCards(ctx, c, g)
		if err != nil {
			o.Partial = true
			failed.Add(1)
			return
		}
		o.NICs = cards
		if g.Status != "running" || g.Type == "qemu" && !agent {
			return
		}
		live, err := pveAddresses(ctx, c, g)
		if errors.Is(err, errDenied) {
			denied.Add(1)
		}
		assignAddresses(o.NICs, live) // ohne Antwort bleiben die fest eingetragenen Adressen
	})
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	snap.hint("agent_denied", int(denied.Load()))
	snap.hint("guest_unreadable", int(failed.Load()))
	snap.objects = append(snap.objects, objects...)
	return snap, nil
}

// pveCards liest die Netzwerkkarten. Die Einstellungen eines Gasts enthalten auch Passwörter und Skripte. Davon wird
// nichts übernommen.
func pveCards(ctx context.Context, c *conn, g pveGuest) (cards []network.Interface, agent bool, err error) {
	config, err := pveGet[map[string]json.RawMessage](ctx, c, g.path()+"/config")
	if err != nil {
		return nil, false, err
	}
	text := func(key string) string {
		var s string
		if json.Unmarshal(config[key], &s) != nil {
			return strings.Trim(string(config[key]), `"`) // die Agent-Einstellung kann eine Zahl sein
		}
		return s
	}
	for key := range config {
		if !pveCard.MatchString(key) {
			continue
		}
		value := text(key)
		mac := pveMAC.FindStringSubmatch(value)
		if mac == nil {
			continue
		}
		nic := network.Interface{Name: key, MAC: strings.ToLower(mac[1]), Addresses: []string{}}
		fixed := value
		if g.Type == "qemu" {
			fixed = text("ipconfig" + strings.TrimPrefix(key, "net"))
		}
		if m := pveIP.FindStringSubmatch(fixed); m != nil {
			if ip, ok := usableIP(m[1]); ok {
				nic.Addresses = append(nic.Addresses, ip.String())
			}
		}
		cards = append(cards, nic)
	}
	slices.SortFunc(cards, func(a, b network.Interface) int {
		return cmp.Or(cmp.Compare(len(a.Name), len(b.Name)), cmp.Compare(a.Name, b.Name))
	})
	return cards, pveAgent.MatchString(text("agent")), nil
}

func pveAddresses(ctx context.Context, c *conn, g pveGuest) (list []pveInterface, err error) {
	if g.Type == "lxc" {
		return pveGet[[]pveInterface](ctx, c, g.path()+"/interfaces")
	}
	answer, err := pveGet[struct {
		Result []pveInterface `json:"result"`
	}](ctx, c, g.path()+"/agent/network-get-interfaces")
	return answer.Result, err
}

// assignAddresses übernimmt nur Adressen der Karten, die Proxmox dem Gast gegeben hat. Netze darin, etwa von Docker,
// benutzen auf vielen Maschinen dieselben Adressen.
func assignAddresses(cards []network.Interface, live []pveInterface) {
	for i := range cards {
		found := []string{}
		for _, l := range live {
			if strings.ToLower(cmp.Or(l.MAC, l.HWAddr)) != cards[i].MAC {
				continue
			}
			raw := []string{l.Inet}
			for _, a := range l.Addresses {
				raw = append(raw, a.IP)
			}
			for _, r := range raw {
				if ip, ok := usableIP(r); ok && !slices.Contains(found, ip.String()) {
					found = append(found, ip.String())
				}
			}
		}
		if len(found) > 0 {
			cards[i].Addresses = found
		}
	}
}
