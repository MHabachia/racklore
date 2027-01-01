package discovery

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"racklore/internal/entrytype"
	"racklore/internal/network"
	"racklore/internal/node"
)

func nic(mac string, ips ...string) network.Interface {
	return network.Interface{MAC: mac, Addresses: append([]string{}, ips...)}
}

const (
	macA = "00:11:32:00:00:01"
	macB = "00:11:32:00:00:02"
)

func item(source, kind, ref, objectKind string, nics ...network.Interface) *Item {
	return &Item{SourceID: source, SourceKind: kind, Object: Object{Ref: ref, Name: ref, Kind: objectKind, Online: true, NICs: nics}}
}

func loose(i *Item) *Item { i.Loose = true; return i }
func off(i *Item) *Item   { i.Online = false; return i }

func shape(groups []*group) (out []string) {
	for _, g := range groups {
		refs := []string{}
		for _, i := range g.items {
			refs = append(refs, i.Ref)
		}
		out = append(out, strings.Join(refs, "+"))
	}
	slices.Sort(out)
	return out
}

func TestCombine(t *testing.T) {
	vlan := func(source, kind, ref, id, cidr string) *Item {
		i := item(source, kind, ref, "network")
		i.Fields = map[string]string{"vlan_id": id, "cidr": cidr}
		return i
	}
	for _, tt := range []struct {
		name   string
		items  []*Item
		groups []string
		issues []string
	}{
		{"gleiche MAC", []*Item{loose(item("u", KindUnifi, "client", "device", nic(macA, "10.0.0.1"))), item("p", KindProxmox, "vm", "vm", nic(macA))}, []string{"vm+client"}, nil},
		{"IP ohne MAC", []*Item{item("p", KindProxmox, "vm", "vm", nic(macA, "10.0.0.1")), loose(item("d", KindDocker, "engine", "host", nic("", "10.0.0.1")))}, []string{"vm+engine"}, nil},
		{"gleiche IP, andere MAC", []*Item{item("p", KindProxmox, "vm", "vm", nic(macA, "10.0.0.1")), loose(item("u", KindUnifi, "client", "device", nic(macB, "10.0.0.1")))}, []string{"client", "vm"}, []string{issueSameIP}},
		{"Adresse weitergegeben", []*Item{off(item("p", KindProxmox, "alt", "vm", nic(macA, "10.0.0.1"))), item("p", KindProxmox, "neu", "vm", nic(macB, "10.0.0.1")), loose(item("d", KindDocker, "engine", "host", nic("", "10.0.0.1")))}, []string{"alt", "neu+engine"}, nil},
		{"MAC doppelt in einer Quelle", []*Item{item("p", KindProxmox, "a", "vm", nic(macA)), item("p", KindProxmox, "b", "vm", nic(macA))}, []string{"a", "b"}, []string{issueSameMAC}},
		{"MAC an Netz und Gerät", []*Item{item("p", KindProxmox, "a", "vm", nic(macA)), item("u", KindUnifi, "b", "device", nic(macA))}, []string{"a", "b"}, []string{issueKind}},
		{"zwei Karten, eine Maschine", []*Item{item("p", KindProxmox, "vm", "vm", nic(macA), nic(macB)), loose(item("u", KindUnifi, "c1", "device", nic(macA))), loose(item("u", KindUnifi, "c2", "device", nic(macB)))}, []string{"vm+c1+c2"}, nil},
		{"gleiches VLAN", []*Item{vlan("a", KindUnifi, "x", "20", "10.0.20.0/24"), vlan("b", KindUnifi, "y", "20", "10.0.20.0/24")}, []string{"x+y"}, nil},
		{"VLAN mit zwei Subnetzen", []*Item{vlan("a", KindUnifi, "x", "20", "10.0.20.0/24"), vlan("b", KindUnifi, "y", "20", "10.9.0.0/24")}, []string{"x", "y"}, []string{issueSameVLAN}},
		{"gleicher Name reicht nicht", []*Item{item("a", KindDocker, "web", "container"), item("b", KindDocker, "web", "container")}, []string{"web", "web"}, nil},
	} {
		groups, issues := combine(tt.items, nil)
		codes := []string{}
		for _, i := range issues {
			codes = append(codes, i.Code)
		}
		if got := shape(groups); !slices.Equal(got, tt.groups) || !slices.Equal(codes, append([]string{}, tt.issues...)) {
			t.Errorf("%s: %v %v", tt.name, got, codes)
		}
	}
}

func TestMatchEntries(t *testing.T) {
	vm := func() *Item { return item("p", KindProxmox, "dns", "vm", nic(macA, "10.0.0.1")) }
	for _, tt := range []struct {
		name    string
		item    *Item
		entries []Identity
		match   string
		reason  string
		issue   string
	}{
		{"MAC vor IP", vm(), []Identity{{ID: "1", TypeID: "vm", IPs: []string{"10.0.0.1"}}, {ID: "2", TypeID: "vm", MACs: []string{macA}}}, "2", matchedMAC, ""},
		{"nur IP", vm(), []Identity{{ID: "1", TypeID: "vm", IPs: []string{"10.0.0.1"}}}, "1", matchedIP, ""},
		{"IP mit fremder MAC", vm(), []Identity{{ID: "1", TypeID: "vm", MACs: []string{macB}, IPs: []string{"10.0.0.1"}}}, "", "", issueOtherMAC},
		{"zwei Einträge", vm(), []Identity{{ID: "1", TypeID: "vm", MACs: []string{macA}}, {ID: "2", TypeID: "vm", MACs: []string{macA}}}, "", "", issueTwoEntries},
		{"Name", vm(), []Identity{{ID: "1", TypeID: "vm", Title: "DNS"}}, "1", matchedName, ""},
		{"Name nicht eindeutig", vm(), []Identity{{ID: "1", TypeID: "vm", Title: "DNS"}, {ID: "2", TypeID: "vm", Title: "dns"}}, "", "", ""},
		{"Name mit anderer MAC", vm(), []Identity{{ID: "1", TypeID: "vm", Title: "dns", MACs: []string{macB}}}, "", "", ""},
		{"falscher Typ", vm(), []Identity{{ID: "1", TypeID: "service", IPs: []string{"10.0.0.1"}}}, "", "", ""},
	} {
		groups, issues := combine([]*Item{tt.item}, tt.entries)
		match, issue := "", ""
		if groups[0].match != nil {
			match = groups[0].match.ID
		}
		if len(issues) > 0 {
			issue = issues[0].Code
		}
		if match != tt.match || groups[0].reason != tt.reason || issue != tt.issue {
			t.Errorf("%s: %q %q %q", tt.name, match, groups[0].reason, issue)
		}
	}
}

func TestMerge(t *testing.T) {
	typ := entrytype.Type{Fields: []entrytype.Field{{Key: "cpu", Kind: entrytype.KindNumber}, {Key: "nics", Kind: entrytype.KindInterfaces}, {Key: "ports", Kind: entrytype.KindPorts}}}
	text := func(s string) *string { return &s }
	w := func(cpu string, nics ...network.Interface) wanted {
		return wanted{fields: map[string]string{"cpu": cpu, "unbekannt": "x"}, nics: nics}
	}

	for _, tt := range []struct {
		name    string
		current string
		known   *string
		found   string
		want    string
		differs bool
	}{
		{"leer wird gefüllt", "", nil, "4", "4", false},
		{"eigener Wert bleibt", "8", nil, "4", "8", true},
		{"unverändert folgt", "4", text("4"), "6", "6", false},
		{"von Hand geändert", "8", text("4"), "6", "8", true},
		{"bewusst geleert", "", text("4"), "6", "", true},
		{"Quelle schweigt", "4", text("4"), "", "4", false},
		{"von Hand angeglichen", "6", text("4"), "6", "6", false},
	} {
		e := node.Entry{Fields: map[string]string{}}
		if tt.current != "" {
			e.Fields["cpu"] = tt.current
		}
		known := map[string]Value{}
		if tt.known != nil {
			known["cpu"] = Value{Applied: tt.known}
		}
		next, _ := merge(&e, typ, w(tt.found), known, "")
		if e.Fields["cpu"] != tt.want || (next["cpu"].Found != "") != tt.differs || e.Fields["unbekannt"] != "" {
			t.Errorf("%s: %v %+v", tt.name, e.Fields, next)
		}
		if again, changed := merge(&e, typ, w(tt.found), next, ""); changed || !maps.EqualFunc(again, next, sameValue) {
			t.Errorf("%s: zweiter Lauf ändert noch etwas", tt.name)
		}
	}

	// Adressen: Namen der Karten bleiben, die MAC wird ergänzt, eine ausgebaute Karte verschwindet, eine fremde nicht.
	e := node.Entry{Interfaces: []network.Interface{{Name: "lan", Addresses: []string{"10.0.0.1"}}, {Name: "eigen", MAC: "02:00:00:00:00:09"}}}
	known, _ := merge(&e, typ, w("", nic(macA, "10.0.0.1"), nic(macB, "10.0.1.1")), nil, "")
	if len(e.Interfaces) != 3 || e.Interfaces[0].Name != "lan" || e.Interfaces[0].MAC != macA {
		t.Fatalf("karten: %+v", e.Interfaces)
	}
	known, _ = merge(&e, typ, w("", nic(macA, "10.0.0.7")), known, "")
	if len(e.Interfaces) != 2 || e.Interfaces[0].Addresses[0] != "10.0.0.7" || e.Interfaces[1].Name != "eigen" {
		t.Fatalf("nach ausbau: %+v", e.Interfaces)
	}
	// Wer eine Karte löscht, bekommt sie nicht zurück, nur einen Hinweis.
	e.Interfaces = e.Interfaces[1:]
	next, changed := merge(&e, typ, w("", nic(macA, "10.0.0.7")), known, "")
	if changed || next[nicPrefix+macA].Found == "" {
		t.Errorf("gelöschte karte: %v %+v", changed, next)
	}
	if _, changed = merge(&e, typ, w("", nic(macA, "10.0.0.7")), next, nicPrefix+macA); !changed || len(e.Interfaces) != 2 {
		t.Errorf("nicht übernommen: %+v", e.Interfaces)
	}

	// Ein Host nennt nur seine Adresse. Sie kommt zu keiner Karte, die jemand schon beschrieben hat.
	e = node.Entry{}
	known, _ = merge(&e, typ, w("", nic("", "10.0.0.5")), nil, "")
	known, _ = merge(&e, typ, w("", nic("", "10.0.0.6")), known, "")
	if len(e.Interfaces) != 1 || e.Interfaces[0].Addresses[0] != "10.0.0.6" {
		t.Errorf("host: %+v", e.Interfaces)
	}
	e.Interfaces[0].Addresses[0] = "10.0.0.99"
	if next, changed = merge(&e, typ, w("", nic("", "10.0.0.6")), known, ""); changed || next[nicPrefix].Found != "10.0.0.6" {
		t.Errorf("host von hand: %v %+v", changed, next)
	}
}

func TestDeviceType(t *testing.T) {
	for _, tt := range [][4]string{
		{"device", "Brother_Scanner-PC", "", "printer"}, {"device", "Nintendo Switch", "", "console"}, {"device", "Switch Keller", "", "switch"},
		{"device", "Handy von Jo", "", "phone"}, {"device", "Unbekannt", "Synology", "nas"}, {"device", "Capella", "", ""}, {"device", "Kamera-Einfahrt", "", "camera"},
		{"host", "pve-01", "", "server"}, {"host", "nas", "", "nas"}, {"host", "drucker", "", "server"}, {"vm", "nas", "", ""},
	} {
		if got := deviceType(tt[0], tt[1], tt[2], nil); got != tt[3] {
			t.Errorf("%v: %q", tt, got)
		}
	}
	if vendorOf(macA) != "Synology" || vendorOf("02:11:32:00:00:01") != "" || vendorOf("") != "" {
		t.Errorf("hersteller: %q", vendorOf(macA))
	}
	// Jede Geräteart, die hier geraten werden kann, muss es als Auswahl geben.
	known := []string{}
	for _, b := range entrytype.Builtins() {
		for _, f := range b.Fields {
			if b.ID == "device" && f.Key == entrytype.DeviceTypeKey {
				known = f.Options
			}
		}
	}
	for _, x := range byName {
		if !slices.Contains(known, x.kind) {
			t.Errorf("unbekannt: %s", x.kind)
		}
	}
	for v, kind := range byVendor {
		if !slices.Contains(known, kind) || !slices.Contains(slices.Collect(maps.Values(vendorPrefixes())), v) {
			t.Errorf("unbekannt: %s %s", v, kind)
		}
	}
}

func TestClean(t *testing.T) {
	if got := clean("  a\x00\u202eb\n\tc  " + strings.Repeat("ü", 300)); !strings.HasPrefix(got, "ab c ü") || len([]rune(got)) != maxText {
		t.Errorf("%q", got)
	}
}
