package cable

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strconv"

	"racklore/internal/access"
	"racklore/internal/inventory"
	"racklore/internal/relation"
)

const (
	retired = "retired"
	planned = "planned"
)

// Role ist die Aufgabe eines Geräts im Netz.
type Role string

const (
	RoleNone     Role = ""
	RoleInternet Role = "internet"
	RoleRouter   Role = "router" // verbindet VLANs miteinander
	RoleSwitch   Role = "switch" // reicht VLANs unverändert weiter
)

func roleOf(kind string) Role {
	switch kind {
	case "internet":
		return RoleInternet
	case "router", "firewall", "modem":
		return RoleRouter
	case "switch", "access_point":
		return RoleSwitch
	}
	return RoleNone
}

// Link ist ein Kabel oder die Beziehung "verbunden mit", bei der Port und VLANs unbekannt sind.
type Link struct {
	Cable
	Relation bool // ID gehört zu einer Beziehung
}

func (l Link) other(id string) string {
	if l.A.EntryID == id {
		return l.B.EntryID
	}
	return l.A.EntryID
}

// VLAN ist ein Netz, das der Benutzer sehen darf.
type VLAN struct {
	ID      int    `json:"id"`
	EntryID string `json:"entryId"`
	Title   string `json:"title"`
}

// plant ist die sichtbare Verkabelung. Ausgemustertes und Geplantes überträgt nichts und fehlt.
type plant struct {
	devices map[string]Device
	order   []string // nach Titel
	links   map[string]Link
	at      map[string][]string // Eintrag → Links in fester Reihenfolge
	hosts   map[string][]string // Eintrag → worauf er läuft
	guests  map[string][]string
	roles   map[string]Role
	inner   map[string][]string // Gerät → Router, die darauf laufen
	vlans   map[string][]int
	names   []VLAN
	partial map[string]bool // Eintrag hat eine Verbindung, die der Benutzer nicht sehen darf
	needs   []relation.Relation

	concealed bool // mindestens ein Eintrag bleibt dem Benutzer verborgen
	normal    *normal
}

func load(tx Tx, v access.Viewer) (*plant, error) {
	devices, err := tx.Devices()
	if err != nil {
		return nil, err
	}
	p := &plant{devices: map[string]Device{}, links: map[string]Link{}, at: map[string][]string{}, hosts: map[string][]string{}, guests: map[string][]string{},
		roles: map[string]Role{}, inner: map[string][]string{}, vlans: map[string][]int{}, names: []VLAN{}, partial: map[string]bool{}}
	hidden := map[string]bool{}
	for _, d := range devices {
		if d.Node.Status == retired || d.Node.Status == planned {
			continue
		}
		if !v.Can(d.Node.ScopeID, access.Read) {
			hidden[d.Node.ID] = true
			continue
		}
		p.devices[d.Node.ID] = d
		p.order = append(p.order, d.Node.ID)
		p.roles[d.Node.ID] = roleOf(d.Kind)
	}
	p.concealed = len(hidden) > 0
	// known meldet, ob beide Enden sichtbar sind, und merkt sich, wo der Benutzer nicht alles sieht.
	known := func(a, b string) bool {
		_, seesA := p.devices[a]
		_, seesB := p.devices[b]
		if seesA && hidden[b] {
			p.partial[a] = true
		}
		if seesB && hidden[a] {
			p.partial[b] = true
		}
		return seesA && seesB
	}

	cables, err := tx.Cables()
	if err != nil {
		return nil, err
	}
	paired := map[[2]string]bool{}
	pair := func(a, b string) [2]string { return [2]string{min(a, b), max(a, b)} }
	for _, c := range cables {
		if known(c.A.EntryID, c.B.EntryID) {
			paired[pair(c.A.EntryID, c.B.EntryID)] = true
			p.add(Link{Cable: c})
		}
	}
	relations, err := tx.Relations()
	if err != nil {
		return nil, err
	}
	for _, r := range relations {
		switch r.Type {
		case relation.ConnectedTo:
			// "Verbunden mit" einem Netz sagt, wozu ein Gerät gehört, nicht woran es hängt.
			if !known(r.SourceID, r.TargetID) || paired[pair(r.SourceID, r.TargetID)] || !p.devices[r.SourceID].wired() || !p.devices[r.TargetID].wired() {
				continue
			}
			p.add(Link{Relation: true, Cable: Cable{ID: r.ID, Spec: Spec{A: End{EntryID: r.SourceID}, B: End{EntryID: r.TargetID}, Tagged: []int{}, Note: r.Note}}})
		case relation.RunsOn:
			if known(r.SourceID, r.TargetID) {
				p.hosts[r.SourceID] = append(p.hosts[r.SourceID], r.TargetID)
				p.guests[r.TargetID] = append(p.guests[r.TargetID], r.SourceID)
				p.needs = append(p.needs, r)
			}
		case relation.DependsOn:
			if known(r.SourceID, r.TargetID) {
				p.needs = append(p.needs, r)
			}
		}
	}
	return p, p.loadNetworks(tx, v)
}

func (d Device) wired() bool { return d.Infra && d.Node.TypeID != "network" }

func (p *plant) add(l Link) {
	p.links[l.ID] = l
	p.at[l.A.EntryID] = append(p.at[l.A.EntryID], l.ID)
	p.at[l.B.EntryID] = append(p.at[l.B.EntryID], l.ID)
}

// loadNetworks ordnet Einträgen ihre VLANs zu und erkennt Router an der Gateway-Adresse, etwa eine Firewall in einer VM.
func (p *plant) loadNetworks(tx Tx, v access.Viewer) error {
	nets, err := tx.Networks()
	if err != nil {
		return err
	}
	nets = slices.DeleteFunc(nets, func(n inventory.RawNetwork) bool {
		return !v.Can(n.Entry.ScopeID, access.Read) || n.Entry.Status == retired
	})
	addresses, err := tx.Addresses()
	if err != nil {
		return err
	}
	addresses = slices.DeleteFunc(addresses, func(a inventory.RawAddress) bool { _, ok := p.devices[a.Entry.ID]; return !ok })

	number := map[string]int{}
	for _, n := range nets {
		if id, err := strconv.Atoi(n.VLAN); err == nil && id > 0 && id <= maxVLAN {
			number[n.Entry.ID] = id
			p.names = append(p.names, VLAN{ID: id, EntryID: n.Entry.ID, Title: n.Entry.Title})
		}
	}
	slices.SortStableFunc(p.names, func(a, b VLAN) int { return cmp.Compare(a.ID, b.ID) })
	joins := func(entry string, vlan int) {
		if _, ok := p.devices[entry]; ok && vlan > 0 && !slices.Contains(p.vlans[entry], vlan) {
			p.vlans[entry] = append(p.vlans[entry], vlan)
		}
	}
	for _, n := range nets {
		for _, id := range n.Members {
			joins(id, number[n.Entry.ID])
		}
	}
	for _, n := range inventory.Allocate(nets, addresses).Networks {
		for _, a := range n.Addresses {
			joins(a.Entry.ID, number[n.Entry.ID])
			if a.IP == n.Gateway && p.roles[a.Entry.ID] != RoleInternet {
				p.roles[a.Entry.ID] = RoleRouter
			}
		}
	}
	for _, id := range p.order {
		slices.Sort(p.vlans[id])
		if p.roles[id] != RoleRouter {
			continue
		}
		for _, host := range p.chain(id) {
			p.inner[host] = append(p.inner[host], id)
		}
	}
	return nil
}

// chain liefert den Eintrag und alles, worauf er läuft, von innen nach außen.
func (p *plant) chain(id string) []string {
	out := []string{id}
	for i := 0; i < len(out); i++ {
		for _, host := range p.hosts[out[i]] {
			if !slices.Contains(out, host) {
				out = append(out, host)
			}
		}
	}
	return out
}

// router liefert den ersten laufenden Router in oder auf diesem Gerät.
func (p *plant) router(id string, down map[string]bool) string {
	for _, r := range p.inner[id] {
		if !down[r] {
			return r
		}
	}
	return ""
}

// attachment ist das Gerät, dessen Kabel einen Eintrag versorgt, und das VLAN, das dort ankommen muss (0 = beliebig).
type attachment struct {
	machine string
	vlan    int
}

func (p *plant) attachment(id string) (attachment, bool) {
	vlan, seen := 0, false
	for _, machine := range p.chain(id) {
		if list := p.vlans[machine]; !seen && len(list) > 0 {
			seen = true
			if len(list) == 1 {
				vlan = list[0]
			}
		}
		if len(p.at[machine]) > 0 {
			return attachment{machine, vlan}, true
		}
	}
	return attachment{}, false
}

// spot ist ein Gerät, das in einem VLAN erreicht wurde. VLAN 0 steht für jedes.
type spot struct {
	id   string
	vlan int
}

type arrival struct {
	from spot
	link string
}

type flood struct {
	from   map[spot]arrival
	lowest map[string]int // Gerät → kleinstes VLAN, in dem es erreicht wurde
}

// connected liefert, wo die Anbindung ankommt.
func (f flood) connected(a attachment) (spot, bool) {
	at := spot{a.machine, 0}
	if _, ok := f.from[at]; ok {
		return at, true
	}
	if a.vlan != 0 {
		at.vlan = a.vlan
		_, ok := f.from[at]
		return at, ok
	}
	vlan, ok := f.lowest[a.machine]
	return spot{a.machine, vlan}, ok
}

// spread folgt den Kabeln vom Internet nach innen. Switches behalten das VLAN, nur Router wechseln es: Ein Switch kann
// das Netz vor und hinter der Firewall zugleich führen, der kürzeste Weg wäre dann falsch.
// Mit guess gilt ein Kabel ohne VLAN-Angabe an einem Switch als durchlässig.
func (p *plant) spread(guess bool, down map[string]bool, downLink string) flood {
	reached := flood{map[spot]arrival{}, map[string]int{}}
	var queue []spot
	arrive := func(to spot, from arrival) {
		if down[to.id] {
			return
		}
		router := p.router(to.id, down) != ""
		if router || p.roles[to.id] == RoleInternet {
			to.vlan = 0
		}
		if _, ok := reached.from[to]; ok {
			return
		}
		reached.from[to] = from
		if vlan, ok := reached.lowest[to.id]; !ok || to.vlan < vlan {
			reached.lowest[to.id] = to.vlan
		}
		if router || p.roles[to.id] == RoleInternet || p.roles[to.id] == RoleSwitch {
			queue = append(queue, to)
		}
	}
	for _, id := range p.order {
		if p.roles[id] == RoleInternet {
			arrive(spot{id, 0}, arrival{})
		}
	}
	for i := 0; i < len(queue); i++ {
		at := queue[i]
		for _, id := range p.at[at.id] {
			l := p.links[id]
			if id == downLink {
				continue
			}
			next, vlans := l.other(at.id), l.VLANs()
			if len(vlans) == 0 {
				if guess || p.roles[at.id] != RoleSwitch && p.roles[next] != RoleSwitch {
					arrive(spot{next, at.vlan}, arrival{at, id})
				}
				continue
			}
			for _, vlan := range vlans {
				if at.vlan == 0 || at.vlan == vlan {
					arrive(spot{next, vlan}, arrival{at, id})
				}
			}
		}
	}
	return reached
}

// hops liefert den Abstand jedes Geräts vom Internet, ohne auf VLANs zu achten.
func (p *plant) hops() map[string]int {
	out, queue := map[string]int{}, []string{}
	for _, id := range p.order {
		if p.roles[id] == RoleInternet {
			out[id] = 0
			queue = append(queue, id)
		}
	}
	for i := 0; i < len(queue); i++ {
		id := queue[i]
		if p.roles[id] == RoleNone && p.router(id, nil) == "" {
			continue
		}
		for _, l := range p.at[id] {
			next := p.links[l].other(id)
			if _, ok := out[next]; !ok {
				out[next] = out[id] + 1
				queue = append(queue, next)
			}
		}
	}
	return out
}

func (s *Service) view(ctx context.Context, v access.Viewer, fn func(Tx, *plant) error) error {
	return s.store.ViewCables(ctx, func(tx Tx) error {
		p, err := load(tx, v)
		if err != nil {
			return err
		}
		return fn(tx, p)
	})
}

// Station ist ein Gerät im Netzplan.
type Station struct {
	Device
	Role      Role
	Hops      int // Abstand vom Internet, -1 ohne Verbindung
	VLANs     []int
	Hosts     []string // worauf es läuft
	HasHidden bool     // hat Verbindungen, die der Benutzer nicht sehen darf
}

type Topology struct {
	Stations  []Station
	Links     []Link
	VLANs     []VLAN
	Positions map[string]relation.Point
}

// Topology liefert alles, was verkabelt ist, was darauf läuft, und Netzwerkgeräte ohne Kabel.
func (s *Service) Topology(ctx context.Context, v access.Viewer) (out Topology, err error) {
	err = s.view(ctx, v, func(tx Tx, p *plant) error {
		out, err = p.topology(tx, v)
		return err
	})
	return out, err
}

func (p *plant) topology(tx Tx, v access.Viewer) (Topology, error) {
	include := map[string]bool{}
	var add func(string)
	add = func(id string) {
		if include[id] {
			return
		}
		include[id] = true
		for _, guest := range p.guests[id] {
			add(guest)
		}
	}
	for _, id := range p.order {
		if len(p.at[id]) > 0 || p.roles[id] != RoleNone {
			for _, machine := range p.chain(id) {
				add(machine)
			}
		}
	}
	hops := p.hops()
	out := Topology{Stations: []Station{}, Links: []Link{}, VLANs: p.names}
	for _, id := range p.order {
		if !include[id] {
			continue
		}
		st := Station{Device: p.devices[id], Role: p.roles[id], Hops: -1, VLANs: p.vlans[id], Hosts: p.hosts[id], HasHidden: p.partial[id]}
		if n, ok := hops[id]; ok {
			st.Hops = n
		}
		out.Stations = append(out.Stations, st)
	}
	for _, id := range slices.Sorted(maps.Keys(p.links)) {
		out.Links = append(out.Links, p.links[id])
	}
	var err error
	out.Positions, err = tx.Positions(v.UserID(), relation.TopologyScope)
	maps.DeleteFunc(out.Positions, func(id string, _ relation.Point) bool { return !include[id] })
	return out, err
}

// Connection ist eine Verbindung eines Eintrags mit dem Gerät am anderen Ende.
type Connection struct {
	Link
	Peer    Device
	CanEdit bool
}

// Of liefert die Kabel eines Eintrags. Anders als im Netzplan gehören auch ausgemusterte Geräte dazu.
func (s *Service) Of(ctx context.Context, v access.Viewer, id string) (out []Connection, err error) {
	out = []Connection{}
	err = s.store.ViewCables(ctx, func(tx Tx) error {
		self, err := readable(tx, v, id)
		if err != nil {
			return err
		}
		devices, err := tx.Devices()
		if err != nil {
			return err
		}
		byID := make(map[string]Device, len(devices))
		for _, d := range devices {
			byID[d.Node.ID] = d
		}
		cables, err := tx.Cables()
		if err != nil {
			return err
		}
		for _, c := range cables {
			if c.A.EntryID != id && c.B.EntryID != id {
				continue
			}
			l := Link{Cable: c}
			if peer := byID[l.other(id)]; v.Can(peer.Node.ScopeID, access.Read) {
				out = append(out, Connection{l, peer, CanEdit(v, self, peer.Node)})
			}
		}
		return nil
	})
	return out, err
}
