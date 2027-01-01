package discovery

import (
	"cmp"
	"context"
	"regexp"
	"slices"

	"racklore/internal/entrytype"
	"racklore/internal/relation"
)

// Wie etwas angeschlossen ist. Es steht als Notiz an automatischen Beziehungen.
const (
	viaLAN  = "LAN"
	viaWLAN = "WLAN"
	viaPLC  = "Powerline"
)

// viaNote erkennt Notizen dieser Art wieder. Nur sie ersetzt ein späterer Scan, alles andere hat jemand geschrieben.
var viaNote = regexp.MustCompile(`^(` + viaLAN + `|` + viaWLAN + `|` + viaPLC + `)( \d{1,2})?$`)

// fritzVia ordnet die Verbindungsarten der Box, die verlässlichste zuerst.
var fritzVia = []struct{ kind, text string }{{"LAN", viaLAN}, {"WLAN", viaWLAN}, {"PLC", viaPLC}}

var fritzOutlet = regexp.MustCompile(`^LAN:?\s?(\d{1,2})$`)

// fritzMesh ist der Ausschnitt der Mesh-Liste, den Racklore braucht. Die UIDs gelten nur innerhalb einer Abfrage.
type fritzMesh struct {
	Nodes []fritzNode `json:"nodes"`
}

type fritzNode struct {
	UID        string `json:"uid"`
	Model      string `json:"device_model"`
	MAC        string `json:"device_mac_address"`
	Meshed     bool   `json:"is_meshed"`
	Role       string `json:"mesh_role"`
	Interfaces []struct {
		UID   string `json:"uid"`
		Name  string `json:"name"`
		MAC   string `json:"mac_address"`
		Links []struct {
			Type  string `json:"type"`
			State string `json:"state"`
			Node1 string `json:"node_1_uid"`
			Node2 string `json:"node_2_uid"`
			Port1 string `json:"node_interface_1_uid"`
			Port2 string `json:"node_interface_2_uid"`
		} `json:"node_links"`
	} `json:"node_interfaces"`
}

func readFritzMesh(ctx context.Context, c *conn) (m fritzMesh, err error) {
	path, err := fritzPath(ctx, c, "Mesh")
	if err != nil {
		return m, err
	}
	if err = c.get(ctx, path, &m); err == nil && len(m.Nodes) == 0 {
		err = errFormat
	}
	return m, err
}

// gear nennt die MACs der Repeater und weiterer Boxen. Sie tragen das Netz und gehören deshalb immer dazu.
func (m fritzMesh) gear(own string) map[string]bool {
	out := map[string]bool{}
	for _, n := range m.Nodes {
		if n.Meshed && n.UID != own {
			for _, mac := range n.macs() {
				out[mac] = true
			}
		}
	}
	return out
}

func (n fritzNode) macs() (out []string) {
	for _, raw := range append([]string{n.MAC}, n.ports()...) {
		if mac := hardware(raw); mac != "" && mac != "00:00:00:00:00:00" && !slices.Contains(out, mac) {
			out = append(out, mac)
		}
	}
	return out
}

func (n fritzNode) ports() (out []string) {
	for _, i := range n.Interfaces {
		out = append(out, i.MAC)
	}
	return out
}

// box findet die abgefragte Box. Sie muss nicht der Master sein, und ihre MAC nennt sie an anderer Stelle nicht.
func (m fritzMesh) box(model string) string {
	master, same := "", []string{}
	for _, n := range m.Nodes {
		if !n.Meshed {
			continue
		}
		if n.Role == "master" {
			master = n.UID
		}
		if n.Model == model {
			same = append(same, n.UID)
		}
	}
	if len(same) == 1 {
		return same[0]
	}
	return master
}

type fritzUplink struct{ node, via string }

// uplinks sagt je Knoten, woran er hängt. Die Liste kennt keine Richtung und kann Schleifen enthalten. Darum geht es vom
// Master aus Ebene für Ebene nach außen, und nur Geräte im Mesh reichen weiter.
func (m fritzMesh) uplinks(box string) map[string]fritzUplink {
	type hop struct {
		fritzUplink
		rank int
	}
	meshed, port := map[string]bool{}, map[string]string{}
	root := box
	for _, n := range m.Nodes {
		meshed[n.UID] = n.Meshed
		if n.Meshed && n.Role == "master" {
			root = n.UID
		}
		for _, i := range n.Interfaces {
			if p := fritzOutlet.FindStringSubmatch(i.Name); p != nil {
				port[i.UID] = " " + p[1]
			}
		}
	}
	from := map[string][]hop{}
	for _, n := range m.Nodes {
		for _, i := range n.Interfaces {
			for _, l := range i.Links {
				rank := slices.IndexFunc(fritzVia, func(v struct{ kind, text string }) bool { return v.kind == l.Type })
				if l.State != "CONNECTED" || rank < 0 || l.Node1 == l.Node2 {
					continue
				}
				text := fritzVia[rank].text
				add := func(a, b, outlet string) {
					h := hop{fritzUplink{b, text}, rank}
					if text == viaLAN {
						h.via += port[outlet]
					}
					from[a] = append(from[a], h)
				}
				add(l.Node1, l.Node2, l.Port1)
				add(l.Node2, l.Node1, l.Port2)
			}
		}
	}
	out := map[string]fritzUplink{}
	if root == "" {
		return out
	}
	done := map[string]bool{root: true}
	for level := []string{root}; len(level) > 0; {
		type step struct {
			hop
			parent string
		}
		var steps []step
		for _, a := range level {
			for _, h := range from[a] {
				steps = append(steps, step{h, a})
			}
		}
		slices.SortStableFunc(steps, func(a, b step) int { return cmp.Compare(a.rank, b.rank) }) // ein Kabel sagt mehr als Funk
		level = nil
		for _, s := range steps {
			if _, known := meshed[s.node]; !known || done[s.node] {
				continue
			}
			done[s.node] = true
			out[s.node] = fritzUplink{s.parent, s.via}
			if meshed[s.node] {
				level = append(level, s.node)
			}
		}
	}
	return out
}

// connect trägt ein, woran die gefundenen Geräte hängen, und liefert es für die Box selbst. Ohne Angabe gilt der letzte
// bekannte Stand weiter.
func (m fritzMesh) connect(box string, list []Object) (own []Link) {
	index := map[string]int{}
	for i, o := range list {
		for _, mac := range macs(o.NICs) {
			index[mac] = i
		}
	}
	ref, object := map[string]string{}, map[string]int{}
	for _, n := range m.Nodes {
		if n.UID == box {
			ref[n.UID] = fritzBox
			continue
		}
		for _, mac := range n.macs() {
			if i, ok := index[mac]; ok {
				ref[n.UID], object[n.UID] = list[i].Ref, i
				if n.Meshed {
					list[i].Fields[entrytype.DeviceTypeKey] = "access_point"
				}
				break
			}
		}
	}
	up := m.uplinks(box)
	link := func(uid string) []Link {
		u, ok := up[uid]
		for ok && ref[u.node] == "" { // das Gerät dazwischen steht nicht in der Geräteliste
			u.node = up[u.node].node
			ok = u.node != ""
		}
		if !ok {
			return nil
		}
		return []Link{{Type: relation.ConnectedTo, Ref: ref[u.node], Note: u.via}}
	}
	for i := range list {
		list[i].Partial = true
	}
	for uid, i := range object {
		if links := link(uid); links != nil && links[0].Ref != list[i].Ref {
			list[i].Links, list[i].Partial = links, false
		}
	}
	return link(box)
}
