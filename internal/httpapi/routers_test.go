package httpapi_test

import (
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const (
	fritzUser     = "racklore"
	fritzPassword = "Käse & Brot "
	fritzSession  = "/devicehostlist.lua?sid=0123456789abcdef"
	fritzMesh     = "/meshlist.lua?sid=0123456789abcdef"
)

type fakeFritz struct {
	fakeAPI
	version string
	hosts   string
	path    string
	mesh    string // leer: Die Box kennt die Liste nicht
	allowed bool
}

func fritzHost(name, mac, ip, link, extra string) string {
	return fmt.Sprintf(`<Item><IPAddress>%s</IPAddress><MACAddress>%s</MACAddress><Active>1</Active><HostName>%s</HostName><InterfaceType>%s</InterfaceType>%s</Item>`, ip, mac, name, link, extra)
}

// meshOf: Ein Repeater hängt per Powerline an der Box, der Laptop per WLAN am Repeater, das NAS wie angegeben.
func meshOf(nas, port string) string {
	return fmt.Sprintf(`{"schema_version":"8.7","nodes":[
		{"uid":"n-1","device_model":"FRITZ!Box 7590","device_mac_address":"DC:15:C8:00:00:00","is_meshed":true,"mesh_role":"master","node_interfaces":[
			{"uid":"ni-1","name":%[2]q,"type":"LAN","mac_address":"DC:15:C8:00:00:00","node_links":[{"uid":"nl-1","type":"LAN","state":"CONNECTED","node_1_uid":"n-1","node_2_uid":"n-2","node_interface_1_uid":"ni-1","node_interface_2_uid":"ni-2"}]}]},
		{"uid":"n-2","device_name":%[1]q,"device_mac_address":"00:11:32:00:00:09","is_meshed":false,"mesh_role":"unknown","node_interfaces":[]},
		{"uid":"n-3","device_model":"FRITZ!Repeater 3000","device_mac_address":"DC:15:C8:00:00:01","is_meshed":true,"mesh_role":"slave","node_interfaces":[
			{"uid":"ni-3","name":"PLC","type":"PLC","mac_address":"DC:15:C8:00:00:01","node_links":[{"uid":"nl-2","type":"PLC","state":"CONNECTED","node_1_uid":"n-1","node_2_uid":"n-3","node_interface_1_uid":"ni-9","node_interface_2_uid":"ni-3"}]},
			{"uid":"ni-4","name":"AP:5G:0","type":"WLAN","mac_address":"DC:15:C8:00:00:02","node_links":[{"uid":"nl-3","type":"WLAN","state":"CONNECTED","node_1_uid":"n-3","node_2_uid":"n-4","node_interface_1_uid":"ni-4","node_interface_2_uid":"ni-5"}]}]},
		{"uid":"n-4","device_mac_address":"3C:22:FB:00:00:02","is_meshed":false,"mesh_role":"unknown","node_interfaces":[]}]}`, nas, port)
}

// fritz verhält sich wie TR-064: Anmeldung mit HTTP-Digest, danach ein Pfad mit Sitzung zur Geräteliste.
func fritz(t *testing.T) *fakeFritz {
	f := &fakeFritz{version: "154.08.02", path: fritzSession, mesh: meshOf("nas", "LAN:2"), allowed: true, hosts: fritzHost("nas", "00:11:32:00:00:09", "10.0.0.9", "Ethernet", "<X_AVM-DE_Port>2</X_AVM-DE_Port>") +
		fritzHost("repeater", "DC:15:C8:00:00:01", "10.0.0.7", "HomePlug", "<X_AVM-DE_Model>FRITZ!Repeater 3000</X_AVM-DE_Model>") +
		fritzHost("laptop", "3C:22:FB:00:00:02", "10.0.0.51", "802.11", "") +
		fritzHost("handy", "DA:A1:19:00:00:03", "10.0.0.52", "802.11", "") +
		fritzHost("gast", "3C:22:FB:00:00:04", "10.0.9.2", "Ethernet", "<X_AVM-DE_Guest>1</X_AVM-DE_Guest>") +
		fritzHost("unterwegs", "3C:22:FB:00:00:05", "10.0.0.201", "Ethernet", "<X_AVM-DE_VPN>1</X_AVM-DE_VPN>") +
		`<Item><IPAddress>10.0.0.60</IPAddress><MACAddress>3C:22:FB:00:00:06</MACAddress><Active>0</Active><HostName>aus</HostName><InterfaceType/></Item>`}
	sum := func(parts ...string) string {
		s := md5.Sum([]byte(strings.Join(parts, ":")))
		return hex.EncodeToString(s[:])
	}
	param := func(header, name string) string {
		if m := regexp.MustCompile(`\b` + name + `="?([^",]*)`).FindStringSubmatch(header); m != nil {
			return m[1]
		}
		return ""
	}
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		switch r.Method + " " + r.URL.RequestURI() {
		case "GET /tr64desc.xml":
			fmt.Fprintf(w, `<?xml version="1.0"?><root xmlns="urn:dslforum-org:device-1-0"><systemVersion><Display>1.01.01</Display></systemVersion><device><friendlyName>FRITZ!Box 7590</friendlyName>
				<modelName>FRITZ!Box 7590</modelName><systemVersion><Display>%s</Display></systemVersion><deviceList><device><modelName>LANDevice</modelName></device></deviceList></device></root>`, f.version)
		case "POST /upnp/control/hosts":
			body, _ := io.ReadAll(r.Body)
			list := "Host"
			if strings.Contains(r.Header.Get("SOAPAction"), "GetMesh") {
				list = "Mesh"
			}
			if action := `urn:dslforum-org:service:Hosts:1#X_AVM-DE_Get` + list + `ListPath`; r.Header.Get("SOAPAction") != `"`+action+`"` || !strings.Contains(string(body), "<u:X_AVM-DE_Get"+list+"ListPath ") {
				t.Errorf("aufruf: %s %s", r.Header.Get("SOAPAction"), body)
			}
			a := r.Header.Get("Authorization")
			want := sum(sum(fritzUser, "HTTPS Access", fritzPassword), "ABC123", param(a, "nc"), param(a, "cnonce"), "auth", sum("POST", "/upnp/control/hosts"))
			if param(a, "username") != fritzUser || param(a, "response") != want {
				w.Header().Set("WWW-Authenticate", `Digest realm="HTTPS Access",nonce="ABC123",algorithm=MD5,qop="auth"`)
				http.Error(w, "geheime einzelheiten", http.StatusUnauthorized)
				return
			}
			if !f.allowed {
				w.WriteHeader(http.StatusInternalServerError)
				io.WriteString(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><s:Fault><detail><UPnPError><errorCode>606</errorCode></UPnPError></detail></s:Fault></s:Body></s:Envelope>`)
				return
			}
			fmt.Fprintf(w, `<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:X_AVM-DE_Get%[1]sListPathResponse xmlns:u="urn:dslforum-org:service:Hosts:1">
				<NewX_AVM-DE_%[1]sListPath>%[2]s</NewX_AVM-DE_%[1]sListPath></u:X_AVM-DE_Get%[1]sListPathResponse></s:Body></s:Envelope>`, list, map[string]string{"Host": f.path, "Mesh": fritzMesh}[list])
		case "GET " + fritzMesh:
			if f.mesh == "" {
				http.NotFound(w, r)
				return
			}
			io.WriteString(w, f.mesh)
		case "GET " + fritzSession:
			if r.Header.Get("Authorization") != "" {
				t.Error("anmeldung an der geräteliste")
			}
			io.WriteString(w, `<?xml version="1.0"?><List>`+f.hosts+`</List>`)
		default:
			t.Errorf("unerwartet: %s %s", r.Method, r.URL)
			http.Error(w, "geheime einzelheiten", http.StatusNotFound)
		}
	})
	f.Server = httptest.NewUnstartedServer(h)
	f.Config.ErrorLog = log.New(io.Discard, "", 0)
	f.StartTLS()
	t.Cleanup(f.Close)
	return f
}

func (f *fakeFritz) source(extra map[string]any) map[string]any {
	b := map[string]any{"user": fritzUser, "token": fritzPassword, "fingerprints": []string{f.fingerprint()}}
	maps.Copy(b, extra)
	return source("fritzbox", f.URL, b)
}

func rows(items string) string { return `{"total":1,"rowCount":1,"current":1,"rows":[` + items + `]}` }

func opnsense(t *testing.T) *fakeAPI {
	auth := "Basic " + base64.StdEncoding.EncodeToString([]byte("schluessel:geheimnis"))
	return newFake(t, true, [2]string{"Authorization", auth}, map[string]string{
		"/api/diagnostics/interface/search_arp": rows(`
			{"mac":"bc:24:11:00:02:01","ip":"10.0.0.1","intf":"igb0","expired":false,"permanent":true,"hostname":""},
			{"mac":"00:11:32:00:00:09","ip":"10.0.0.9","intf":"igb0","expired":false,"permanent":false,"hostname":""},
			{"mac":"00:11:32:00:00:09","ip":"10.0.20.9","intf":"vlan01","expired":false,"permanent":false,"hostname":""},
			{"mac":"bc:24:11:00:01:01","ip":"10.0.0.53","intf":"igb0","expired":false,"permanent":true,"hostname":"dns"},
			{"mac":"3c:22:fb:00:00:02","ip":"10.0.0.51","intf":"igb0","expired":true,"permanent":false,"hostname":"alt"},
			{"mac":"da:a1:19:00:00:03","ip":"10.0.0.52","intf":"igb0","expired":false,"permanent":false,"hostname":"handy"},
			{"mac":"3c:22:fb:00:00:07","ip":"93.184.216.34","intf":"igb1","expired":false,"permanent":false,"hostname":"provider"}`),
		"/api/interfaces/overview/interfaces_info": rows(`
			{"device":"igb0","identifier":"lan","description":"LAN","enabled":true,"macaddr":"bc:24:11:00:02:01","link_type":"static","gateways":[],"vlan_tag":null,"ipv4":[{"ipaddr":"10.0.0.2/24"},{"ipaddr":"10.0.0.1/24","vhid":"1"}],"config":{"password":"geheim"}},
			{"device":"vlan01","identifier":"opt1","description":"IoT","enabled":true,"macaddr":"bc:24:11:00:02:01","link_type":"static","gateways":[],"vlan_tag":"20","ipv4":[{"ipaddr":"10.0.20.1/24"}]},
			{"device":"igb1","identifier":"wan","description":"WAN","enabled":true,"macaddr":"bc:24:11:00:02:02","link_type":"dhcp","gateways":["192.168.178.1"],"vlan_tag":null,"ipv4":[{"ipaddr":"192.168.178.20/24"}]},
			{"device":"lo0","identifier":"lo0","description":"Loopback","enabled":true,"link_type":"static","gateways":[],"vlan_tag":null,"ipv4":[{"ipaddr":"127.0.0.1/8"}]},
			{"device":"igb2","identifier":"","description":"Unassigned Interface","macaddr":"bc:24:11:00:02:03","status":"down"}`),
		"/api/dnsmasq/leases/search": rows(`{"address":"10.0.0.9","hwaddr":"00:11:32:00:00:09","hostname":"nas-keller"},{"address":"10.0.0.53","hwaddr":"bc:24:11:00:01:01","hostname":"*"}`),
	})
}

func opnSource(f *fakeAPI, extra map[string]any) map[string]any {
	b := map[string]any{"user": "schluessel", "token": "geheimnis", "fingerprints": []string{f.fingerprint()}}
	maps.Copy(b, extra)
	return source("opnsense", f.URL, b)
}

func TestFritzbox(t *testing.T) {
	c := finderClient(t)
	f := fritz(t)
	if r := c.do("POST", "/sources/try", f.source(nil), 200); r["error"] != "" || r["version"] != "8.02" {
		t.Fatalf("test: %v", r)
	}
	id := c.addSource(f.source(nil))
	got := c.proposals()
	if !slices.Equal(keys(got), []string{"FRITZ!Box 7590", "nas", "repeater"}) {
		t.Fatalf("nur per kabel: %v", keys(got))
	}
	if box := got["FRITZ!Box 7590"]; box["deviceType"] != "router" || box["typeId"] != "device" {
		t.Errorf("box: %v", box)
	}
	if got["repeater"]["detail"] != "FRITZ!Repeater 3000" || got["nas"]["vendor"] != "Synology" {
		t.Errorf("angaben: %v %v", got["repeater"], got["nas"])
	}
	// Das Kennwort bleibt gespeichert, der Benutzer ist sichtbar.
	all := f.source(map[string]any{"clients": "all"})
	delete(all, "token")
	saved := c.do("PUT", "/sources/"+id, all, 200)
	if saved["user"] != fritzUser || saved["hasToken"] != true || strings.Contains(fmt.Sprint(saved), fritzPassword) {
		t.Errorf("gespeichert: %v", saved)
	}
	c.scan(id)
	if got := keys(c.proposals()); !slices.Equal(got, []string{"FRITZ!Box 7590", "laptop", "nas", "repeater"}) {
		t.Errorf("mit wlan, ohne wechselnde adresse: %v", got)
	}

	try := func(want string, body map[string]any) {
		c.Helper()
		if r := c.do("POST", "/sources/try", body, 200); r["error"] != want {
			c.Errorf("%s: %v", want, r)
		}
	}
	try("unauthorized", f.source(map[string]any{"token": "falsch"}))
	set := func(change func()) { f.mu.Lock(); defer f.mu.Unlock(); change() }
	set(func() { f.allowed = false })
	try("denied", f.source(nil))
	set(func() { f.allowed, f.version = true, "113.06.93" })
	try("too_old", f.source(nil))
	set(func() { f.version = "" }) // unbekannt ist kein Grund abzulehnen
	try("", f.source(nil))
	// Der genannte Pfad darf nie zu einem anderen Server führen.
	for _, path := range []string{"https://example.org/x", "//example.org/x", "@example.org/x", ""} {
		set(func() { f.path = path })
		try("format", f.source(nil))
	}
}

func TestFritzboxInput(t *testing.T) {
	c := finderClient(t)
	valid := func(extra map[string]any) map[string]any {
		b := map[string]any{"user": "racklore", "token": "x"}
		maps.Copy(b, extra)
		return source("fritzbox", "https://192.168.178.1", b)
	}
	if got := c.do("POST", "/sources", valid(nil), 201)["urls"].([]any); got[0] != "https://192.168.178.1:49443" {
		t.Errorf("port: %v", got)
	}
	for field, extra := range map[string]map[string]any{
		"user": {"user": ""}, "urls": {"urls": []string{"http://192.168.178.1:49000"}}, "token": {"token": "a\nb"},
	} {
		if w := c.send("POST", "/api/v1/sources", valid(extra), nil); w.Code != 422 || !strings.Contains(w.Body.String(), field) {
			t.Errorf("%s: %d %s", field, w.Code, w.Body)
		}
	}
	if w := c.send("POST", "/api/v1/sources", valid(map[string]any{"user": `a"b`}), nil); !strings.Contains(w.Body.String(), "invalid_user") {
		t.Errorf("benutzer: %s", w.Body)
	}
}

func TestOPNsense(t *testing.T) {
	c := finderClient(t)
	f := opnsense(t)
	id := c.addSource(opnSource(f, nil))
	got := c.proposals()
	if !slices.Equal(keys(got), []string{"00:11:32:00:00:09", "IoT", "LAN", "OPNsense", "dns"}) {
		t.Fatalf("gefunden: %v", keys(got))
	}
	if x := got["OPNsense"]; x["deviceType"] != "firewall" || fmt.Sprint(x["ips"]) != "[10.0.0.2 10.0.20.1 192.168.178.20]" {
		t.Errorf("firewall: %v", x)
	}
	if x := got["00:11:32:00:00:09"]; fmt.Sprint(x["ips"]) != "[10.0.0.9 10.0.20.9]" {
		t.Errorf("zwei adressen: %v", x)
	}
	results := c.accept(got["LAN"], got["IoT"])
	fields := func(i int) string {
		return fmt.Sprint(c.do("GET", "/entries/"+results[i]["entryId"].(string), nil, 200)["fields"])
	}
	if lan, iot := fields(0), fields(1); !strings.Contains(lan, "10.0.0.0/24") || !strings.Contains(lan, "gateway:10.0.0.1") || !strings.Contains(iot, "vlan_id:20") {
		t.Errorf("netze: %s %s", lan, iot)
	}

	// Mit DHCP kommen die Namen dazu.
	c.do("PUT", "/sources/"+id, opnSource(f, map[string]any{"dhcp": "dnsmasq"}), 200)
	c.scan(id)
	if got := keys(c.proposals()); !slices.Equal(got, []string{"OPNsense", "dns", "nas-keller"}) {
		t.Errorf("namen: %v", got)
	}

	hint := func(body map[string]any) string {
		c.Helper()
		r := c.do("POST", "/sources/try", body, 200)
		return fmt.Sprint(r["error"], r["hints"])
	}
	if got := hint(opnSource(f, map[string]any{"dhcp": "kea"})); !strings.Contains(got, "names_denied") {
		t.Errorf("anderer dhcp-dienst: %s", got)
	}
	if got := hint(opnSource(f, map[string]any{"token": "falsch"})); got != "unauthorized[]" {
		t.Errorf("geheimnis: %s", got)
	}
	f.set("/api/diagnostics/interface/search_arp", `{"status":"ok"}`)
	if got := hint(opnSource(f, nil)); got != "format[]" {
		t.Errorf("andere antwort: %s", got)
	}
	f.fail(403)
	if got := hint(opnSource(f, nil)); got != "denied[]" {
		t.Errorf("rechte: %s", got)
	}
}

// Genügt das Recht nur für die ARP-Tabelle, fehlen die Netze, und eigene Adressen der Firewall bleiben weg.
func TestOPNsenseWithoutOverview(t *testing.T) {
	c := finderClient(t)
	f := opnsense(t)
	inner := f.Config.Handler
	f.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/interfaces/") {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		inner.ServeHTTP(w, r)
	})
	r := c.do("POST", "/sources/try", opnSource(f, nil), 200)
	if r["error"] != "" || !strings.Contains(fmt.Sprint(r["hints"]), "networks_denied") {
		t.Fatalf("test: %v", r)
	}
	c.addSource(opnSource(f, nil))
	if got := keys(c.proposals()); !slices.Equal(got, []string{"00:11:32:00:00:09", "OPNsense"}) {
		t.Errorf("gefunden: %v", got)
	}
}

// Dieselben Geräte aus mehreren Quellen: Proxmox weiß es genauer, die Firewall ergänzt nur.
func TestRoutersMergeWithOthers(t *testing.T) {
	c := finderClient(t)
	pve, f, box := proxmox(t), opnsense(t), fritz(t)
	c.addSource(source("proxmox", pve.URL, map[string]any{"token": pveToken, "fingerprints": []string{pve.fingerprint()}}))
	c.addSource(opnSource(f, nil))
	c.addSource(box.source(map[string]any{"clients": "all"}))
	got := c.proposals()
	if x := got["dns"]; x["typeId"] != "lxc" || len(x["origins"].([]any)) != 2 {
		t.Errorf("dns: %v", x)
	}
	if x := got["nas"]; x == nil || len(x["origins"].([]any)) != 2 {
		t.Errorf("nas: %v", x)
	}
	if got["handy"] != nil {
		t.Error("ein handy mit wechselnder adresse wird vorgeschlagen")
	}
	if issues := c.do("GET", "/discoveries", nil, 200)["issues"].([]any); len(issues) != 0 {
		t.Errorf("widersprüche: %v", issues)
	}
}

// notesOf liefert die Verbindungen als "a - b: Notiz", die Namen sortiert.
func notesOf(c *client) []string {
	c.Helper()
	g, names, out := c.do("GET", "/graph", nil, 200), map[any]string{}, []string{}
	for _, n := range g["nodes"].([]any) {
		names[n.(map[string]any)["id"]] = n.(map[string]any)["title"].(string)
	}
	for _, e := range g["relations"].([]any) {
		if r := e.(map[string]any); r["type"] == "connected_to" {
			ends := []string{names[r["sourceId"]], names[r["targetId"]]}
			slices.Sort(ends)
			out = append(out, fmt.Sprintf("%s - %s: %v", ends[0], ends[1], r["note"]))
		}
	}
	slices.Sort(out)
	return out
}

func TestFritzboxRelations(t *testing.T) {
	c := finderClient(t)
	f := fritz(t)
	set := func(change func()) { f.mu.Lock(); defer f.mu.Unlock(); change() }
	id := c.addSource(f.source(map[string]any{"clients": "all"}))
	got := c.proposals()
	if got["repeater"]["deviceType"] != "access_point" {
		t.Errorf("repeater: %v", got["repeater"])
	}
	c.accept(got["FRITZ!Box 7590"], got["nas"], got["repeater"], got["laptop"])
	want := []string{"FRITZ!Box 7590 - nas: LAN 2", "FRITZ!Box 7590 - repeater: Powerline", "laptop - repeater: WLAN"}
	if got := notesOf(c); !slices.Equal(got, want) {
		t.Fatalf("beziehungen: %v", got)
	}

	// Fällt die Liste aus, bleibt alles stehen und die Quelle sagt es.
	set(func() { f.mesh = "" })
	if s := c.scan(id); s["error"] != "" || !strings.Contains(fmt.Sprint(s["hints"]), "mesh_unreadable") {
		t.Errorf("hinweis: %v", s)
	}
	if got := notesOf(c); !slices.Equal(got, want) {
		t.Errorf("nach ausfall: %v", got)
	}

	// Ein anderer Anschluss wird nachgetragen, eine eigene Notiz bleibt.
	set(func() { f.mesh = meshOf("nas", "LAN:3") })
	c.scan(id)
	if got := notesOf(c); got[0] != "FRITZ!Box 7590 - nas: LAN 3" {
		t.Errorf("umgesteckt: %v", got)
	}
	for _, e := range c.do("GET", "/graph", nil, 200)["relations"].([]any) {
		if r := e.(map[string]any); r["note"] == "LAN 3" {
			c.do("PATCH", "/relations/"+r["id"].(string), map[string]any{"note": "Dose im Flur"}, 204)
		}
	}
	set(func() { f.mesh = meshOf("nas", "LAN:4") })
	c.scan(id)
	if got := notesOf(c); got[0] != "FRITZ!Box 7590 - nas: Dose im Flur" {
		t.Errorf("eigene notiz: %v", got)
	}
}

// UniFi kennt den Switch, an dem das NAS steckt. Die FRITZ!Box dahinter sieht ihn nicht.
func TestUnifiBeatsFritzbox(t *testing.T) {
	c := finderClient(t)
	f, uni := fritz(t), unifi(t)
	c.addSource(f.source(nil))
	c.addSource(source("unifi", uni.URL, map[string]any{"token": unifiKey, "fingerprints": []string{uni.fingerprint()}}))
	got := c.proposals()
	nas := got["Synology NAS"]
	if nas == nil {
		t.Fatalf("gefunden: %v", keys(got))
	}
	c.accept(got["FRITZ!Box 7590"], nas, got["Switch Keller"])
	if got := notesOf(c); !slices.Equal(got, []string{"Switch Keller - Synology NAS: LAN"}) {
		t.Errorf("beziehungen: %v", got)
	}
}
