package discovery

import (
	"cmp"
	"slices"
	"strings"

	"racklore/internal/network"
)

// neighbours sammelt Geräte, von denen ein Router nur Adresse und Namen kennt.
type neighbours struct {
	list  []Object
	index map[string]int
}

func newNeighbours() *neighbours { return &neighbours{index: map[string]int{}} }

// add meldet, ob die MAC lesbar war. Geräte ohne private Adresse bleiben weg.
func (n *neighbours) add(rawMAC, rawIP, name, model string) bool {
	mac := hardware(rawMAC)
	if mac == "" || mac == "00:00:00:00:00:00" {
		return false
	}
	addresses := privateIP(rawIP)
	if len(addresses) == 0 {
		return true
	}
	i, known := n.index[mac]
	if !known {
		i = len(n.list)
		n.index[mac] = i
		n.list = append(n.list, Object{Ref: "client:" + mac, Kind: "device", Name: mac, Online: true, Loose: true, Away: true, Fleeting: fleeting(mac),
			Fields: map[string]string{}, NICs: []network.Interface{{MAC: mac, Addresses: []string{}}}})
	}
	o := &n.list[i]
	if o.Name == mac {
		o.Name = cmp.Or(clean(name), mac)
	}
	if model != "" {
		o.Fields["model"] = model
	}
	if !slices.Contains(o.NICs[0].Addresses, addresses[0]) {
		o.NICs[0].Addresses = append(o.NICs[0].Addresses, addresses[0])
	}
	return true
}

// fleeting erkennt selbst vergebene MACs. Handys wechseln sie und erschienen sonst als immer neue Geräte. VMs unter
// libvirt benutzen einen festen Bereich davon und behalten ihre.
func fleeting(mac string) bool {
	return strings.ContainsRune("2367abef", rune(mac[1])) && !strings.HasPrefix(mac, "52:54:00:")
}
