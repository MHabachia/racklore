package discovery

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"racklore/internal/network"
)

type meshLink struct{ a, b, kind, state string } // Enden als "Knoten/Schnittstelle"

func mesh(t *testing.T, nodes []string, links ...meshLink) (m fritzMesh) {
	t.Helper()
	out := []string{}
	for i, n := range nodes { // "Name rolle"
		name, role, meshed := strings.Cut(n, " ")
		ports := map[string][]string{}
		for _, l := range links {
			a, _, _ := strings.Cut(l.a, "/")
			b, _, _ := strings.Cut(l.b, "/")
			raw := fmt.Sprintf(`{"type":%q,"state":%q,"node_1_uid":%q,"node_2_uid":%q,"node_interface_1_uid":%q,"node_interface_2_uid":%q}`, l.kind, l.state, a, b, l.a, l.b)
			for _, end := range []string{l.a, l.b} {
				if strings.HasPrefix(end, name+"/") {
					ports[end] = append(ports[end], raw)
				}
			}
		}
		list := []string{}
		for uid, l := range ports {
			list = append(list, fmt.Sprintf(`{"uid":%q,"name":%q,"mac_address":"00:00:00:00:00:00","node_links":[%s]}`, uid, strings.TrimPrefix(uid, name+"/"), strings.Join(l, ",")))
		}
		slices.Sort(list)
		out = append(out, fmt.Sprintf(`{"uid":%q,"device_model":%q,"device_mac_address":"00:11:32:00:00:%02X","is_meshed":%t,"mesh_role":%q,"node_interfaces":[%s]}`,
			name, "Modell "+name, i+1, meshed, role, strings.Join(list, ",")))
	}
	if err := json.Unmarshal([]byte(`{"schema_version":"8.7","nodes":[`+strings.Join(out, ",")+`]}`), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestFritzMesh(t *testing.T) {
	const on, off = "CONNECTED", "DISCONNECTED"
	nodes := []string{"box master", "rep slave", "nas", "tv", "alt", "plc slave", "fern slave"}
	m := mesh(t, nodes,
		meshLink{"box/LAN:2", "nas/eth0", "LAN", on},
		meshLink{"rep/UPLINK:5G:0", "box/AP:5G:0", "WLAN", on}, // die Richtung ist beliebig
		meshLink{"box/LAN:1", "rep/LAN:1", "LAN", on},          // Kabel und Funk zugleich: Das Kabel zählt
		meshLink{"rep/AP:2G:0", "tv/wlan0", "WLAN", on},
		meshLink{"box/LAN:3", "tv/eth0", "LAN", off},
		meshLink{"box/LAN:4", "alt/eth0", "LAN", off},
		meshLink{"box/LAN:4", "plc/LAN:1", "LAN", on},
		meshLink{"plc/PLC", "fern/PLC", "PLC", on},
		meshLink{"fern/PLC", "plc/PLC", "PLC", on},
	)
	show := func(box string, skip ...string) string {
		list := []Object{}
		for i, n := range nodes {
			name, _, _ := strings.Cut(n, " ")
			if name != box && !slices.Contains(skip, name) {
				list = append(list, Object{Ref: name, Fields: map[string]string{}, NICs: []network.Interface{{MAC: fmt.Sprintf("00:11:32:00:00:%02x", i+1)}}})
			}
		}
		out := []string{}
		for _, l := range m.connect(box, list) {
			out = append(out, "SELBST>"+l.Ref+" "+l.Note)
		}
		for _, o := range list {
			if len(o.Links) != 1 {
				if !o.Partial {
					t.Errorf("%s: ohne angabe muss der letzte stand gelten", o.Ref)
				}
				continue
			}
			out = append(out, o.Ref+">"+o.Links[0].Ref+" "+o.Links[0].Note)
		}
		return strings.Join(out, ", ")
	}
	// Wird der Repeater abgefragt, steht der Master in der Geräteliste, und der Repeater hängt an ihm.
	for _, x := range []struct{ name, got, want string }{
		{"alles", show("box"), "rep>box LAN 1, nas>box LAN 2, tv>rep WLAN, plc>box LAN 4, fern>plc Powerline"},
		{"repeater fehlt", show("box", "rep"), "nas>box LAN 2, tv>box WLAN, plc>box LAN 4, fern>plc Powerline"},
		{"abgefragt ist der repeater", show("rep"), "SELBST>box LAN 1, nas>box LAN 2, tv>box WLAN, plc>box LAN 4, fern>plc Powerline"},
	} {
		if x.got != x.want {
			t.Errorf("%s:\n%s\n%s", x.name, x.got, x.want)
		}
	}
	if m.box("Modell rep") != "rep" || m.box("anderes") != "box" || (fritzMesh{}).box("x") != "" {
		t.Error("die abgefragte box wird nicht erkannt")
	}
	if g := m.gear("box"); !g["00:11:32:00:00:02"] || g["00:11:32:00:00:01"] || g["00:11:32:00:00:03"] || g["00:00:00:00:00:00"] {
		t.Errorf("zum netz gehört: %v", g)
	}
}

// FRITZ!OS 7.00 nennt noch keine Rollen. Dann ist die abgefragte Box der Anfang.
func TestFritzMeshWithoutRoles(t *testing.T) {
	m := mesh(t, []string{"box master", "nas"}, meshLink{"box/LAN:2", "nas/eth0", "LAN", "CONNECTED"})
	m.Nodes[0].Role = ""
	if up := m.uplinks(m.box("Modell box")); up["nas"] != (fritzUplink{"box", "LAN 2"}) {
		t.Errorf("%v", up)
	}
}

func TestViaNote(t *testing.T) {
	for note, want := range map[string]bool{"LAN": true, "LAN 2": true, "WLAN": true, "Powerline": true, "LAN im Keller": false, "": false, "WLAN 5 GHz": false} {
		if viaNote.MatchString(note) != want {
			t.Errorf("%q", note)
		}
	}
}
