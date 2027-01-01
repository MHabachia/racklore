package discovery

import (
	"fmt"
	"slices"
	"strings"

	"racklore/internal/entrytype"
	"racklore/internal/network"
	"racklore/internal/node"
)

const (
	portsKey  = "ports"
	nicPrefix = "nic:" // gefolgt von der MAC; ohne MAC für Adressen, zu denen keine bekannt ist
)

// keeper entscheidet je Angabe, ob die Erkennung sie ändern darf: nur wenn der Eintrag leer ist oder noch genau das
// enthält, was sie selbst zuletzt eingetragen hat. Alles andere hat ein Mensch geschrieben.
type keeper struct {
	known, next map[string]Value
	force       string // diese Angabe wird auf ausdrücklichen Wunsch übernommen
	changed     bool
}

// allow liefert true, wenn der Aufrufer found eintragen soll. Leeres überschreibt nie etwas.
func (k *keeper) allow(key, current, found string) bool {
	old, seen := k.known[key]
	if found == "" {
		if seen {
			k.next[key] = Value{Applied: old.Applied}
		}
		return false
	}
	if current == found {
		k.next[key] = Value{Applied: &found}
		return false
	}
	untouched := old.Applied != nil && *old.Applied == current || old.Applied == nil && current == ""
	if untouched || k.force == key {
		k.next[key] = Value{Applied: &found}
		k.changed = true
		return true
	}
	k.next[key] = Value{Applied: old.Applied, Found: found}
	return false
}

func addresses(list []string) string {
	list = slices.Clone(list)
	slices.Sort(list)
	return strings.Join(list, ", ")
}

func portText(list []network.Port) string {
	list = slices.Clone(list)
	sortPorts(list)
	out := make([]string, len(list))
	for i, p := range list {
		out[i] = fmt.Sprintf("%d/%s", p.TargetPort, p.Proto)
		if p.HostPort != 0 {
			out[i] = fmt.Sprintf("%d:%s", p.HostPort, out[i])
		}
		if p.BindIP != "" {
			out[i] = p.BindIP + ":" + out[i]
		}
	}
	return strings.Join(out, ", ")
}

// merge überträgt w in den Eintrag und liefert den neuen Stand je Angabe. Titel, Text, Schlagworte, Status und Symbol
// kommen nicht vor.
func merge(e *node.Entry, t entrytype.Type, w wanted, known map[string]Value, force string) (next map[string]Value, changed bool) {
	k := &keeper{known: known, next: map[string]Value{}, force: force}
	if e.Fields == nil {
		e.Fields = map[string]string{}
	}
	for _, f := range t.Fields {
		switch f.Kind {
		case entrytype.KindInterfaces:
			mergeNICs(k, e, w.nics)
		case entrytype.KindPorts:
			if k.allow(portsKey, portText(e.Ports), portText(w.ports)) {
				e.Ports = slices.Clone(w.ports)
			}
		default:
			// Eigene oder geänderte Typen können dasselbe Feld anders verstehen.
			v, code := f.Normalize(w.fields[f.Key])
			if w.fields[f.Key] == "" || code != "" {
				v.Text = ""
			}
			if k.allow(f.Key, e.Fields[f.Key], v.Text) {
				e.Fields[f.Key] = v.Text
			}
		}
	}
	return k.next, k.changed
}

func mergeNICs(k *keeper, e *node.Entry, found []network.Interface) {
	e.Interfaces = slices.Clone(e.Interfaces)
	index := func(match func(network.Interface) bool) int { return slices.IndexFunc(e.Interfaces, match) }
	for _, nic := range found {
		key, text := nicPrefix+nic.MAC, addresses(nic.Addresses)
		if nic.MAC == "" {
			mergeBare(k, e, key, nic)
			continue
		}
		at := index(func(x network.Interface) bool { return x.MAC == nic.MAC })
		if at < 0 {
			// Von Hand stand bisher womöglich nur die Adresse da. Dann gehört die MAC dazu.
			at = index(func(x network.Interface) bool {
				return x.MAC == "" && len(x.Addresses) > 0 && !slices.ContainsFunc(x.Addresses, func(ip string) bool { return !slices.Contains(nic.Addresses, ip) })
			})
			if at >= 0 {
				e.Interfaces[at].MAC = nic.MAC
				k.changed = true
			}
		}
		if at >= 0 {
			if k.allow(key, addresses(e.Interfaces[at].Addresses), text) {
				e.Interfaces[at].Addresses = slices.Clone(nic.Addresses)
			}
			continue
		}
		if _, seen := k.known[key]; seen && k.force != key {
			k.next[key] = Value{Applied: k.known[key].Applied, Found: strings.TrimSuffix(nic.MAC+" "+text, " ")} // jemand hat sie entfernt
			continue
		}
		e.Interfaces = append(e.Interfaces, network.Interface{Name: nic.Name, MAC: nic.MAC, Addresses: slices.Clone(nic.Addresses)})
		k.next[key], k.changed = Value{Applied: &text}, true
	}
	// Eine ausgebaute Karte verschwindet, wenn sie noch so dasteht, wie die Erkennung sie eingetragen hat.
	for key, old := range k.known {
		mac, ok := strings.CutPrefix(key, nicPrefix)
		if _, kept := k.next[key]; !ok || kept || mac == "" || old.Applied == nil || len(found) == 0 {
			continue
		}
		if at := index(func(x network.Interface) bool { return x.MAC == mac }); at >= 0 && addresses(e.Interfaces[at].Addresses) == *old.Applied {
			e.Interfaces = slices.Delete(e.Interfaces, at, at+1)
			k.changed = true
		}
	}
}

// mergeBare trägt Adressen ein, zu denen die Quelle keine MAC kennt, etwa die eines Proxmox-Hosts.
func mergeBare(k *keeper, e *node.Entry, key string, nic network.Interface) {
	all, text := ips(e.Interfaces), addresses(nic.Addresses)
	if !slices.ContainsFunc(nic.Addresses, func(ip string) bool { return !slices.Contains(all, ip) }) {
		k.next[key] = Value{Applied: &text}
		return
	}
	last := k.known[key].Applied
	at := -1
	if last != nil {
		at = slices.IndexFunc(e.Interfaces, func(x network.Interface) bool { return addresses(x.Addresses) == *last })
	}
	if at < 0 && k.force == key {
		at = slices.IndexFunc(e.Interfaces, func(x network.Interface) bool { return x.MAC == "" })
	}
	switch {
	case at >= 0:
		e.Interfaces[at].Addresses = slices.Clone(nic.Addresses)
	case len(all) == 0 && last == nil, k.force == key:
		if len(e.Interfaces) == 1 {
			e.Interfaces[0].Addresses = append(slices.Clone(e.Interfaces[0].Addresses), nic.Addresses...)
		} else {
			e.Interfaces = append(e.Interfaces, network.Interface{Name: nic.Name, Addresses: slices.Clone(nic.Addresses)})
		}
	default:
		k.next[key] = Value{Applied: last, Found: text}
		return
	}
	k.next[key], k.changed = Value{Applied: &text}, true
}
