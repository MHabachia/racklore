package discovery

import (
	"cmp"
	"slices"
	"strings"

	"racklore/internal/network"
)

// Issue ist ein Widerspruch, bei dem Racklore nicht rät. Betroffenes bleibt getrennt.
type Issue struct {
	Code    string   // siehe Konstanten
	Value   string   // MAC, IP oder VLAN, um die es geht
	Items   []string // Namen der gefundenen Objekte
	Entries []string // IDs der betroffenen Einträge
}

const (
	issueSameMAC    = "same_mac"    // zwei Objekte derselben Quelle mit einer MAC
	issueSameIP     = "same_ip"     // eine IP bei Geräten mit verschiedenen MACs
	issueSameVLAN   = "same_vlan"   // eine VLAN-ID mit verschiedenen Subnetzen
	issueKind       = "kind"        // dieselbe Adresse, aber etwas anderes
	issueTwoEntries = "two_entries" // passt zu mehreren Einträgen
	issueOtherHost  = "other_host"  // von Hand steht ein anderer Träger im Eintrag
	issueOtherMAC   = "other_mac"   // ein Eintrag hat die IP, aber eine andere MAC
)

// Woran ein Eintrag erkannt wurde.
const (
	matchedMAC  = "mac"
	matchedVLAN = "vlan"
	matchedIP   = "ip"
	matchedName = "name"
)

// group fasst zusammen, was mehrere Quellen über dasselbe Ding wissen. Das genaueste Objekt steht vorn.
type group struct {
	items  []*Item
	nodes  []string // zugeordnete Einträge, auch gelöschte
	match  *Identity
	reason string
}

func (g *group) main() *Item { return g.items[0] }

func (g *group) ignored() bool {
	return slices.ContainsFunc(g.items, func(i *Item) bool { return i.Ignored })
}

// fleeting: nur Geräte mit wechselnder Adresse, die zu keinem Eintrag gehören.
func (g *group) fleeting() bool {
	return len(g.nodes) == 0 && g.match == nil && !slices.ContainsFunc(g.items, func(i *Item) bool { return !i.Fleeting })
}

var physical = map[string]bool{"host": true, "device": true}
var machines = map[string]bool{"host": true, "device": true, "vm": true, "lxc": true}

// compatible sagt, ob ein Objekt dieser Art zu einem anderen Typ passt.
func compatible(kind string, loose bool, other string) bool {
	return kind == other || physical[kind] && physical[other] || loose && machines[other]
}

func alike(a, b *Item) bool {
	return compatible(a.Kind, a.Loose, b.Kind) || compatible(b.Kind, b.Loose, a.Kind)
}

func rank(i *Item) int {
	r := kinds[i.SourceKind].rank
	if i.Kind == "network" {
		r = kinds[i.SourceKind].networkRank
	}
	if i.Loose {
		r += 10
	}
	if !i.MissingSince.IsZero() {
		r += 100
	}
	return r
}

func macs(nics []network.Interface) (out []string) {
	for _, n := range nics {
		if n.MAC != "" {
			out = append(out, n.MAC)
		}
	}
	return out
}

func ips(nics []network.Interface) (out []string) {
	for _, n := range nics {
		out = append(out, n.Addresses...)
	}
	return out
}

// union ist eine Mengenzerlegung über die Positionen der Objekte.
type union struct {
	items  []*Item
	parent []int
	member map[int][]int
}

func newUnion(items []*Item) *union {
	u := &union{items, make([]int, len(items)), map[int][]int{}}
	for i := range items {
		u.parent[i], u.member[i] = i, []int{i}
	}
	return u
}

func (u *union) root(i int) int {
	for u.parent[i] != i {
		i = u.parent[i]
	}
	return i
}

// join verbindet zwei Gruppen, wenn alles darin zueinander passt.
func (u *union) join(a, b int) bool {
	a, b = u.root(a), u.root(b)
	if a == b {
		return true
	}
	for _, x := range u.member[a] {
		for _, y := range u.member[b] {
			// Eine Maschine mit zwei Netzwerkkarten erscheint in UniFi als zwei lose Geräte, das ist in Ordnung.
			if p, q := u.items[x], u.items[y]; !alike(p, q) || p.SourceID == q.SourceID && !p.Loose && !q.Loose {
				return false
			}
		}
	}
	u.parent[b] = a
	u.member[a] = append(u.member[a], u.member[b]...)
	delete(u.member, b)
	return true
}

func names(items []*Item, list []int) []string {
	out := make([]string, len(list))
	for i, x := range list {
		out[i] = items[x].Name
	}
	return out
}

// combine ordnet alle Objekte einander und den Einträgen zu. MAC und VLAN-ID zählen vor der IP.
func combine(items []*Item, entries []Identity) (groups []*group, issues []Issue) {
	u := newUnion(items)
	byMAC, byIP, byVLAN := map[string][]int{}, map[string][]int{}, map[string][]int{}
	for i, x := range items {
		for _, m := range macs(x.NICs) {
			byMAC[m] = append(byMAC[m], i)
		}
		for _, ip := range ips(x.NICs) {
			byIP[ip] = append(byIP[ip], i)
		}
		if v := x.Fields["vlan_id"]; v != "" && x.Kind == "network" {
			byVLAN[v] = append(byVLAN[v], i)
		}
	}
	for _, mac := range sorted(byMAC) {
		list := byMAC[mac]
		for k, i := range list {
			for _, j := range list[:k] {
				if items[i].SourceID == items[j].SourceID {
					issues = append(issues, Issue{Code: issueSameMAC, Value: mac, Items: names(items, []int{j, i})})
				} else if !u.join(j, i) {
					issues = append(issues, Issue{Code: issueKind, Value: mac, Items: names(items, []int{j, i})})
				}
			}
		}
	}
	for _, vlan := range sorted(byVLAN) {
		list := byVLAN[vlan]
		for k, i := range list {
			for _, j := range list[:k] {
				a, b := items[j].Fields["cidr"], items[i].Fields["cidr"]
				if items[i].SourceID == items[j].SourceID || a != "" && b != "" && a != b || !u.join(j, i) {
					issues = append(issues, Issue{Code: issueSameVLAN, Value: vlan, Items: names(items, []int{j, i})})
				}
			}
		}
	}
	for _, ip := range sorted(byIP) {
		var known, bare []int // je Gruppe mit MAC ein Vertreter; Objekte ohne jede MAC
		for _, i := range byIP[ip] {
			if len(macs(items[i].NICs)) == 0 {
				bare = append(bare, i)
			} else if !slices.ContainsFunc(known, func(k int) bool { return u.root(k) == u.root(i) }) {
				known = append(known, i)
			}
		}
		if online := slices.DeleteFunc(slices.Clone(known), func(i int) bool { return !items[i].Online }); len(online) > 1 {
			issues = append(issues, Issue{Code: issueSameIP, Value: ip, Items: names(items, online)})
			continue
		} else if len(online) == 1 {
			known = online // die Adresse eines ausgeschalteten Geräts kann längst vergeben sein
		}
		if len(known) > 1 {
			continue
		}
		for _, i := range bare {
			if len(known) == 0 {
				known = []int{i}
			} else if !u.join(known[0], i) {
				issues = append(issues, Issue{Code: issueKind, Value: ip, Items: names(items, []int{known[0], i})})
			}
		}
	}

	for i := range items {
		if u.root(i) != i {
			continue
		}
		g := &group{}
		for _, k := range u.member[i] {
			g.items = append(g.items, items[k])
		}
		slices.SortStableFunc(g.items, func(a, b *Item) int { return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(a.key(), b.key())) })
		for _, x := range g.items {
			if x.NodeID != "" && !slices.Contains(g.nodes, x.NodeID) {
				g.nodes = append(g.nodes, x.NodeID)
			}
		}
		groups = append(groups, g)
	}
	return groups, append(issues, matchEntries(groups, entries)...)
}

func sorted(m map[string][]int) []string {
	out := []string{}
	for key, list := range m {
		if len(list) > 1 {
			out = append(out, key)
		}
	}
	slices.Sort(out)
	return out
}

// matchEntries sucht zu noch nicht zugeordneten Gruppen einen bestehenden Eintrag.
func matchEntries(groups []*group, entries []Identity) (issues []Issue) {
	byMAC, byIP, byVLAN, byName := map[string][]int{}, map[string][]int{}, map[string][]int{}, map[string][]int{}
	for i, e := range entries {
		for _, m := range e.MACs {
			byMAC[m] = append(byMAC[m], i)
		}
		for _, ip := range e.IPs {
			byIP[ip] = append(byIP[ip], i)
		}
		if e.TypeID == "network" && e.VLAN != "" {
			byVLAN[e.VLAN] = append(byVLAN[e.VLAN], i)
		}
		byName[e.TypeID+"|"+strings.ToLower(e.Title)] = append(byName[e.TypeID+"|"+strings.ToLower(e.Title)], i)
	}
	linked := map[string]bool{}
	for _, g := range groups {
		for _, id := range g.nodes {
			linked[id] = true
		}
	}
	for _, g := range groups {
		if len(g.nodes) > 1 {
			issues = append(issues, Issue{Code: issueTwoEntries, Items: []string{g.main().Name}, Entries: g.nodes})
		}
		if len(g.nodes) > 0 {
			continue
		}
		m := g.main()
		var ownMACs, ownIPs []string
		for _, x := range g.items {
			ownMACs, ownIPs = append(ownMACs, macs(x.NICs)...), append(ownIPs, ips(x.NICs)...)
		}
		lookup := func(index map[string][]int, keys []string, accept func(Identity) bool) (found []int) {
			for _, key := range keys {
				for _, i := range index[key] {
					if !slices.Contains(found, i) && compatible(m.Kind, m.Loose, entries[i].TypeID) && accept(entries[i]) {
						found = append(found, i)
					}
				}
			}
			return found
		}
		any := func(Identity) bool { return true }
		take := func(found []int, why string) bool {
			switch {
			case len(found) == 1:
				g.match, g.reason = &entries[found[0]], why
			case len(found) > 1:
				ids := make([]string, len(found))
				for i, x := range found {
					ids[i] = entries[x].ID
				}
				issues = append(issues, Issue{Code: issueTwoEntries, Items: []string{m.Name}, Entries: ids})
			}
			return len(found) > 0
		}
		if take(lookup(byMAC, ownMACs, any), matchedMAC) {
			continue
		}
		if vlan := m.Fields["vlan_id"]; vlan != "" && take(lookup(byVLAN, []string{vlan}, func(e Identity) bool {
			return e.CIDR == "" || m.Fields["cidr"] == "" || e.CIDR == m.Fields["cidr"]
		}), matchedVLAN) {
			continue
		}
		foreign := func(e Identity) bool { return len(ownMACs) > 0 && len(e.MACs) > 0 }
		if take(lookup(byIP, ownIPs, func(e Identity) bool { return !foreign(e) }), matchedIP) {
			continue
		}
		if other := lookup(byIP, ownIPs, foreign); len(other) > 0 && m.Online {
			issues = append(issues, Issue{Code: issueOtherMAC, Value: entries[other[0]].IPs[0], Items: []string{m.Name}, Entries: []string{entries[other[0]].ID}})
		}
		// Der Name allein ist ein schwacher Hinweis und zählt nur, wenn er eindeutig und der Eintrag noch frei ist.
		if same := byName[m.Kind+"|"+strings.ToLower(m.Name)]; len(same) == 1 && !linked[entries[same[0]].ID] && !(len(ownMACs) > 0 && len(entries[same[0]].MACs) > 0) {
			take(same, matchedName)
		}
	}
	return issues
}

// wanted ist, was die Quellen zusammen über einen Eintrag sagen.
type wanted struct {
	fields map[string]string
	nics   []network.Interface
	ports  []network.Port
}

func (g *group) wanted() wanted { return want(g.items) }

// want erwartet das genaueste Objekt vorn. Jede Angabe kommt von dem ersten, das sie kennt.
func want(items []*Item) wanted {
	w := wanted{fields: map[string]string{}}
	var bare []network.Interface
	for _, x := range items {
		for key, value := range x.Fields {
			if w.fields[key] == "" {
				w.fields[key] = value
			}
		}
		if len(w.ports) == 0 {
			w.ports = x.Ports
		}
		for _, nic := range x.NICs {
			if nic.MAC == "" {
				bare = append(bare, nic)
				continue
			}
			i := slices.IndexFunc(w.nics, func(n network.Interface) bool { return n.MAC == nic.MAC })
			if i < 0 {
				w.nics = append(w.nics, network.Interface{Name: nic.Name, MAC: nic.MAC, Addresses: slices.Clone(nic.Addresses)})
			} else if len(w.nics[i].Addresses) == 0 {
				w.nics[i].Addresses = slices.Clone(nic.Addresses)
			}
		}
	}
	for _, nic := range bare {
		left := slices.DeleteFunc(slices.Clone(nic.Addresses), func(ip string) bool { return slices.Contains(ips(w.nics), ip) })
		if len(left) == 0 {
			continue
		}
		if i := slices.IndexFunc(w.nics, func(n network.Interface) bool { return n.MAC != "" }); i >= 0 && len(ips(w.nics)) == 0 {
			w.nics[i].Addresses = left
		} else if i := slices.IndexFunc(w.nics, func(n network.Interface) bool { return n.MAC == "" }); i >= 0 {
			w.nics[i].Addresses = append(w.nics[i].Addresses, left...)
		} else {
			w.nics = append(w.nics, network.Interface{Name: nic.Name, Addresses: left})
		}
	}
	return w
}

// guess ergänzt, was sich nur vermuten lässt. Es zählt allein beim Anlegen.
func (g *group) guess() (kind, maker string) {
	w := g.wanted()
	maker = vendor(w.nics)
	return deviceType(g.main().Kind, g.main().Name, maker, w.fields), maker
}
