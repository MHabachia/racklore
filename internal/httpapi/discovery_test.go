package httpapi_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"racklore/internal/config"
)

// fakeAPI beantwortet GET-Anfragen aus einer Tabelle, die der Test zwischendurch ändern kann.
type fakeAPI struct {
	*httptest.Server
	mu      sync.Mutex
	answers map[string]string
	header  [2]string
	status  int
}

func (f *fakeAPI) set(path, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answers[path] = body
}

func (f *fakeAPI) fail(status int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status = status
}

func (f *fakeAPI) fingerprint() string {
	sum := sha256.Sum256(f.Certificate().Raw)
	return hex.EncodeToString(sum[:])
}

func newFake(t *testing.T, secure bool, header [2]string, answers map[string]string) *fakeAPI {
	f := &fakeAPI{answers: answers, header: header}
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.Method != http.MethodGet {
			t.Errorf("%s %s: nur lesen erlaubt", r.Method, r.URL)
		}
		body, ok := f.answers[r.URL.Path]
		switch {
		case f.header[0] != "" && r.Header.Get(f.header[0]) != f.header[1]:
			http.Error(w, "geheime einzelheiten", http.StatusUnauthorized)
		case f.status != 0:
			http.Error(w, "geheime einzelheiten", f.status)
		case !ok:
			http.Error(w, "geheime einzelheiten", http.StatusNotFound)
		default:
			w.Write([]byte(body))
		}
	})
	f.Server = httptest.NewUnstartedServer(h)
	f.Config.ErrorLog = log.New(io.Discard, "", 0) // abgelehnte Zertifikate sind hier gewollt
	if secure {
		f.StartTLS()
	} else {
		f.Start()
	}
	t.Cleanup(f.Close)
	return f
}

const (
	pveToken   = "racklore@pve!lesen=11111111-2222-3333-4444-555555555555"
	unifiKey   = "unifi-schluessel"
	siteID     = "88f7af54-98f8-306a-a1c7-c9349722b1f6"
	lanID      = "00000000-0000-4000-8000-000000000001"
	iotID      = "00000000-0000-4000-8000-000000000002"
	gatewayID  = "00000000-0000-4000-8000-00000000000a"
	switchID   = "00000000-0000-4000-8000-00000000000b"
	unifiPaths = "/proxy/network/integration/v1"
)

func proxmox(t *testing.T) *fakeAPI {
	return newFake(t, true, [2]string{"Authorization", "PVEAPIToken=" + pveToken}, map[string]string{
		"/api2/json/version": `{"data":{"version":"9.1.2"}}`,
		"/api2/json/cluster/status": `{"data":[{"type":"cluster","name":"lab","nodes":2},
			{"type":"node","name":"pve-01","ip":"10.0.0.5","online":1},{"type":"node","name":"pve-02","ip":"10.0.0.6","online":0}]}`,
		"/api2/json/cluster/resources": `{"data":[{"type":"node","node":"pve-01"},{"type":"storage","storage":"local"},
			{"type":"qemu","vmid":100,"name":"docker-01","node":"pve-01","status":"running","template":0,"maxcpu":4,"maxmem":8589934592,"maxdisk":0},
			{"type":"lxc","vmid":101,"name":"dns","node":"pve-01","status":"running","maxcpu":1,"maxmem":536870912,"maxdisk":4294967296},
			{"type":"qemu","vmid":102,"name":"vorlage","node":"pve-01","status":"stopped","template":1},
			{"type":"lxc","vmid":103,"name":"archiv","node":"pve-02","status":"unknown"}]}`,
		"/api2/json/nodes/pve-01/qemu/100/config":                       `{"data":{"net0":"virtio=BC:24:11:00:01:00,bridge=vmbr0,tag=20","agent":"1","cipassword":"geheimes-kennwort","description":"geheime notiz"}}`,
		"/api2/json/nodes/pve-01/qemu/100/agent/network-get-interfaces": `{"data":{"result":[{"hardware-address":"bc:24:11:00:01:00","ip-addresses":[{"ip-address":"10.0.0.20"},{"ip-address":"fe80::1"}]},{"hardware-address":"02:42:00:00:00:01","ip-addresses":[{"ip-address":"172.17.0.1"}]}]}}`,
		"/api2/json/nodes/pve-01/lxc/101/config":                        `{"data":{"net0":"name=eth0,bridge=vmbr0,hwaddr=BC:24:11:00:01:01,ip=10.0.0.53/24,type=veth"}}`,
		"/api2/json/nodes/pve-01/lxc/101/interfaces":                    `{"data":[{"name":"eth0","hwaddr":"bc:24:11:00:01:01","inet":"10.0.0.53/24"}]}`,
	})
}

func pages(items string) string {
	var list []json.RawMessage
	json.Unmarshal([]byte("["+items+"]"), &list)
	raw, _ := json.Marshal(map[string]any{"totalCount": len(list), "data": list})
	return string(raw)
}

func unifi(t *testing.T) *fakeAPI {
	site := unifiPaths + "/sites/" + siteID
	lan := `{"id":"` + lanID + `","name":"LAN","enabled":true,"management":"GATEWAY","vlanId":1,"ipv4Configuration":{"hostIpAddress":"10.0.0.1","prefixLength":24,"dhcpConfiguration":{"ipAddressRange":{"start":"10.0.0.100","stop":"10.0.0.200"}}}}`
	iot := `{"id":"` + iotID + `","name":"IoT","enabled":true,"management":"GATEWAY","vlanId":20,"ipv4Configuration":{"hostIpAddress":"10.0.20.1","prefixLength":24}}`
	gateway := `{"id":"` + gatewayID + `","name":"Gateway","model":"UCG Ultra","macAddress":"9c:05:d6:00:00:01","ipAddress":"93.184.216.34","state":"ONLINE","features":["gateway","switching"]}`
	sw := `{"id":"` + switchID + `","name":"Switch Keller","model":"USW 24","macAddress":"9c:05:d6:00:00:02","ipAddress":"10.0.0.2","state":"ONLINE","features":["switching"]}`
	return newFake(t, true, [2]string{"X-API-KEY", unifiKey}, map[string]string{
		unifiPaths + "/info":           `{"applicationVersion":"10.0.160"}`,
		unifiPaths + "/sites":          pages(`{"id":"` + siteID + `","name":"Default","internalReference":"default"}`),
		site + "/networks":             pages(lan + "," + iot),
		site + "/networks/" + lanID:    lan,
		site + "/networks/" + iotID:    iot,
		site + "/devices":              pages(gateway + "," + sw),
		site + "/devices/" + gatewayID: gateway,
		site + "/devices/" + switchID:  `{"id":"` + switchID + `","uplink":{"deviceId":"` + gatewayID + `"}}`,
		site + "/clients": pages(`{"type":"WIRED","name":"Synology NAS","macAddress":"00:11:32:00:00:09","ipAddress":"10.0.0.9","uplinkDeviceId":"` + switchID + `"},
			{"type":"WIRED","name":"docker-01","macAddress":"bc:24:11:00:01:00","ipAddress":"10.0.0.20","uplinkDeviceId":"` + switchID + `"},
			{"type":"WIRELESS","name":"iPhone","macAddress":"00:11:32:00:00:0a","ipAddress":"10.0.0.150"},
			{"type":"WIRED","name":"Gast","macAddress":"00:11:32:00:00:0b","ipAddress":"10.0.0.151","access":{"type":"GUEST"}}`),
	})
}

func docker(t *testing.T) *fakeAPI {
	return newFake(t, false, [2]string{}, map[string]string{
		"/version":  `{"Version":"29.1.0"}`,
		"/networks": `[{"Name":"bridge","Driver":"bridge"},{"Name":"web_default","Driver":"bridge"}]`,
		"/containers/json": `[{"Id":"a","Names":["/web-app-1"],"Image":"nginx:1.29","State":"running","Created":2,"Command":"start --password=geheim",
				"Labels":{"com.docker.compose.project":"web","com.docker.compose.service":"app","com.docker.compose.container-number":"1","com.docker.compose.depends_on":"db:service_started:false","token":"geheim"},
				"Ports":[{"IP":"0.0.0.0","PrivatePort":80,"PublicPort":8080,"Type":"tcp"},{"IP":"::","PrivatePort":80,"PublicPort":8080,"Type":"tcp"}],
				"NetworkSettings":{"Networks":{"web_default":{}}},"Mounts":[{"Type":"volume","Name":"web_data","Destination":"/data"}]},
			{"Id":"b","Names":["/web-db-1"],"Image":"postgres:18","State":"running","Created":1,"Labels":{"com.docker.compose.project":"web","com.docker.compose.service":"db","com.docker.compose.container-number":"1"},
				"NetworkSettings":{"Networks":{"web_default":{}}}}]`,
	})
}

func source(kind, url string, extra map[string]any) map[string]any {
	b := map[string]any{"name": kind, "kind": kind, "urls": []string{url}, "fingerprints": []string{}, "interval": 0}
	for k, v := range extra {
		b[k] = v
	}
	return b
}

func finderClient(t *testing.T) *client {
	c := newClient(t, config.Config{OutboundAllow: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}})
	c.setup()
	return c
}

// addSource legt eine Quelle an und wartet auf den ersten Scan.
func (c *client) addSource(body map[string]any) string {
	c.Helper()
	id := c.do("POST", "/sources", body, 201)["id"].(string)
	if got := c.scan(id); got["error"] != "" {
		c.Fatalf("scan: %v", got)
	}
	return id
}

func (c *client) scan(id string) map[string]any {
	c.Helper()
	c.do("POST", "/sources/"+id+"/scan", nil, 202)
	for range 500 {
		for _, x := range c.do("GET", "/sources", nil, 200)["sources"].([]any) {
			if s := x.(map[string]any); s["id"] == id && s["running"] == false {
				return s
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	c.Fatal("scan wird nicht fertig")
	return nil
}

func (c *client) proposals() map[string]map[string]any {
	c.Helper()
	out := map[string]map[string]any{}
	for _, x := range c.do("GET", "/discoveries", nil, 200)["proposals"].([]any) {
		p := x.(map[string]any)
		out[p["title"].(string)] = p
	}
	return out
}

func (c *client) accept(list ...map[string]any) []map[string]any {
	c.Helper()
	items := []map[string]any{}
	for _, p := range list {
		items = append(items, map[string]any{"key": p["key"], "title": p["title"], "typeId": p["typeId"], "deviceType": p["deviceType"], "parentId": p["parentId"]})
	}
	out := []map[string]any{}
	for _, r := range c.do("POST", "/discoveries/accept", map[string]any{"items": items}, 200)["results"].([]any) {
		out = append(out, r.(map[string]any))
	}
	return out
}

func keys[V any](m map[string]V) []string {
	out := []string{}
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func relationsOf(c *client) []string {
	c.Helper()
	g := c.do("GET", "/graph", nil, 200)
	names := map[string]string{}
	for _, n := range g["nodes"].([]any) {
		names[n.(map[string]any)["id"].(string)] = n.(map[string]any)["title"].(string)
	}
	out := []string{}
	for _, e := range g["relations"].([]any) {
		r := e.(map[string]any)
		out = append(out, names[r["sourceId"].(string)]+" "+r["type"].(string)+" "+names[r["targetId"].(string)])
	}
	slices.Sort(out)
	return out
}

func TestDiscoveryFindsAndMerges(t *testing.T) {
	c := finderClient(t)
	pve, uni, dock := proxmox(t), unifi(t), docker(t)
	c.addSource(source("proxmox", pve.URL, map[string]any{"token": pveToken, "fingerprints": []string{pve.fingerprint()}}))
	c.addSource(source("unifi", uni.URL, map[string]any{"token": unifiKey, "fingerprints": []string{uni.fingerprint()}}))
	c.addSource(source("docker", dock.URL, map[string]any{"address": "10.0.0.20"}))

	// Die VM steht in allen drei Quellen und erscheint einmal; Vorlage, Gast und WLAN-Gerät gar nicht.
	found := c.proposals()
	want := []string{"Gateway", "IoT", "LAN", "Switch Keller", "Synology NAS", "archiv", "dns", "docker-01", "pve-01", "pve-02", "web-app-1", "web-db-1", "web_data", "web_default"}
	if got := keys(found); !slices.Equal(got, want) {
		t.Fatalf("gefunden: %v", got)
	}
	vm := found["docker-01"]
	if vm["typeId"] != "vm" || len(vm["origins"].([]any)) != 3 || vm["on"] != "pve-01" || vm["ips"].([]any)[0] != "10.0.0.20" {
		t.Fatalf("vm: %v", vm)
	}
	for title, kind := range map[string]string{"Gateway": "router", "Switch Keller": "switch", "Synology NAS": "nas", "pve-01": "server"} {
		if found[title]["deviceType"] != kind {
			t.Errorf("%s: %v statt %s", title, found[title]["deviceType"], kind)
		}
	}
	if ips := found["Gateway"]["ips"].([]any); len(ips) != 2 || slices.Contains(ips, any("93.184.216.34")) {
		t.Errorf("gateway: %v", ips)
	}

	all := []map[string]any{}
	for _, title := range want {
		all = append(all, found[title])
	}
	for _, r := range c.accept(all...) {
		if r["error"] != "" {
			t.Errorf("übernehmen: %v", r)
		}
	}
	if left := c.proposals(); len(left) != 0 {
		t.Errorf("übrig: %v", keys(left))
	}
	rel := relationsOf(c)
	for _, r := range []string{"docker-01 runs_on pve-01", "dns runs_on pve-01", "archiv runs_on pve-02", "web-app-1 runs_on docker-01", "web-db-1 runs_on docker-01",
		"web-app-1 depends_on web-db-1", "web-app-1 depends_on web_data"} {
		if !slices.Contains(rel, r) {
			t.Errorf("%s fehlt in %v", r, rel)
		}
	}
	for _, r := range rel { // verbunden ist der Host, nicht die VM darauf
		if strings.Contains(r, "docker-01 connected_to Switch") || strings.Contains(r, "Switch Keller connected_to docker-01") {
			t.Errorf("überflüssig: %s", r)
		}
	}
	if raw := c.send("GET", "/api/v1/discoveries", nil, nil).Body.String() + c.send("GET", "/api/v1/sources", nil, nil).Body.String(); strings.Contains(raw, "geheim") || strings.Contains(raw, unifiKey) || strings.Contains(raw, "555555") {
		t.Error("geheimes in der ausgabe")
	}
}

func TestDiscoveryKeepsWhatPeopleWrote(t *testing.T) {
	c := finderClient(t)
	pve := proxmox(t)
	id := c.addSource(source("proxmox", pve.URL, map[string]any{"token": pveToken, "fingerprints": []string{pve.fingerprint()}}))
	found := c.proposals()
	res := c.accept(found["pve-01"], found["dns"])
	host, dns := res[0]["entryId"].(string), res[1]["entryId"].(string)
	entry := func() map[string]any { return c.do("GET", "/entries/"+dns, nil, 200) }
	if e := entry(); e["fields"].(map[string]any)["ram"] != "536870912" || e["status"] != "active" {
		t.Fatalf("angelegt: %v", e)
	}
	before := entry()["revision"]
	c.scan(id)
	if entry()["revision"] != before {
		t.Error("scan ohne änderung schreibt")
	}

	// Speicher von Hand geändert, IP und CPU nicht: Nur der Speicher bleibt.
	e := entry()
	body := map[string]any{"revision": e["revision"], "title": "Mein DNS", "body": "Notiz", "status": "maintenance", "tags": []string{"wichtig"}, "ports": e["ports"], "interfaces": e["interfaces"]}
	fields := e["fields"].(map[string]any)
	fields["ram"] = "1073741824"
	body["fields"] = fields
	c.do("PUT", "/entries/"+dns, body, 200)
	pve.set("/api2/json/cluster/resources", `{"data":[{"type":"lxc","vmid":101,"name":"dns-neu","node":"pve-01","status":"running","maxcpu":2,"maxmem":268435456,"maxdisk":4294967296}]}`)
	pve.set("/api2/json/nodes/pve-01/lxc/101/interfaces", `{"data":[{"name":"eth0","hwaddr":"bc:24:11:00:01:01","inet":"10.0.0.54/24"}]}`)
	c.scan(id)
	e = entry()
	fields = e["fields"].(map[string]any)
	address := e["interfaces"].([]any)[0].(map[string]any)["addresses"].([]any)[0]
	if fields["cpu"] != "2" || address != "10.0.0.54" || fields["ram"] != "1073741824" {
		t.Errorf("nach änderung: %v %v", fields, address)
	}
	if e["title"] != "Mein DNS" || e["body"] != "Notiz" || e["status"] != "maintenance" || len(e["tags"].([]any)) != 1 {
		t.Errorf("fremdes geändert: %v", e)
	}
	st := c.do("GET", "/entries/"+dns+"/discovery", nil, 200)
	dev := st["deviations"].([]any)
	if len(dev) != 1 || dev[0].(map[string]any)["key"] != "ram" || dev[0].(map[string]any)["found"] != "268435456" {
		t.Fatalf("abweichungen: %v", dev)
	}
	c.do("POST", "/entries/"+dns+"/discovery/adopt", map[string]any{"key": "ram"}, 204)
	if e = entry(); e["fields"].(map[string]any)["ram"] != "268435456" {
		t.Errorf("nicht übernommen: %v", e["fields"])
	}

	// Eine von Hand gelöschte Beziehung kommt nicht wieder.
	if got := relationsOf(c); !slices.Equal(got, []string{"Mein DNS runs_on pve-01"}) {
		t.Fatalf("beziehungen: %v", got)
	}
	rel := c.do("GET", "/graph", nil, 200)["relations"].([]any)[0].(map[string]any)
	if rel["auto"] != true {
		t.Errorf("nicht gekennzeichnet: %v", rel)
	}
	c.do("DELETE", "/relations/"+rel["id"].(string), nil, 204)
	c.scan(id)
	if got := relationsOf(c); len(got) != 0 {
		t.Errorf("wieder da: %v", got)
	}

	// Verschwundenes wird gemeldet, aber nie gelöscht. Ein gescheiterter Scan zählt nicht.
	pve.fail(http.StatusInternalServerError)
	if s := c.scan(id); s["error"] != "http_status" {
		t.Errorf("fehler: %v", s)
	}
	if m := c.do("GET", "/discoveries", nil, 200)["missing"].([]any); len(m) != 0 {
		t.Errorf("nach fehler verschwunden: %v", m)
	}
	pve.fail(0)
	pve.set("/api2/json/cluster/resources", `{"data":[]}`)
	if s := c.scan(id); len(s["hints"].([]any)) != 1 {
		t.Errorf("hinweis fehlt: %v", s)
	}
	if m := c.do("GET", "/discoveries", nil, 200)["missing"].([]any); len(m) != 1 || m[0].(map[string]any)["entry"].(map[string]any)["id"] != dns {
		t.Errorf("verschwunden: %v", m)
	}
	entry()

	// Quelle löschen lässt alles stehen.
	c.do("DELETE", "/sources/"+id, nil, 204)
	entry()
	c.do("GET", "/entries/"+host, nil, 200)
	if o := c.do("GET", "/entries/"+dns+"/discovery", nil, 200)["origins"].([]any); len(o) != 0 {
		t.Errorf("herkunft: %v", o)
	}
}

func TestDiscoveryLinksExistingEntries(t *testing.T) {
	c := finderClient(t)
	mine := c.do("POST", "/entries", map[string]any{"typeId": "lxc", "title": "Pi-hole", "body": "", "parentId": "", "status": "", "fields": map[string]any{}, "tags": []string{}, "ports": []any{},
		"interfaces": []any{map[string]any{"name": "", "mac": "", "addresses": []string{"10.0.0.53"}}}}, 201)["id"].(string)
	pve := proxmox(t)
	id := c.addSource(source("proxmox", pve.URL, map[string]any{"token": pveToken, "fingerprints": []string{pve.fingerprint()}}))
	p := c.proposals()["dns"]
	match, _ := p["match"].(map[string]any)
	if match["id"] != mine || p["reason"] != "ip" {
		t.Fatalf("nicht erkannt: %v", p)
	}
	c.do("POST", "/discoveries/accept", map[string]any{"items": []any{map[string]any{"key": p["key"], "entryId": mine}}}, 200)
	e := c.do("GET", "/entries/"+mine, nil, 200)
	nics := e["interfaces"].([]any)
	if e["title"] != "Pi-hole" || len(nics) != 1 || nics[0].(map[string]any)["mac"] != "bc:24:11:00:01:01" || e["fields"].(map[string]any)["cpu"] != "1" {
		t.Errorf("verknüpft: %v", e)
	}

	// Ignoriertes bleibt auch nach weiteren Scans ausgeblendet und lässt sich zurückholen.
	key := c.proposals()["archiv"]["key"]
	c.do("POST", "/discoveries/ignore", map[string]any{"keys": []any{key}, "ignored": true}, 204)
	c.scan(id)
	if c.proposals()["archiv"]["ignored"] != true {
		t.Error("nicht mehr ignoriert")
	}
	c.do("POST", "/discoveries/ignore", map[string]any{"keys": []any{key}, "ignored": false}, 204)
	if c.proposals()["archiv"]["ignored"] != false {
		t.Error("nicht zurückgeholt")
	}
	c.do("DELETE", "/entries/"+mine+"/discovery", nil, 204)
	if _, ok := c.proposals()["dns"]; !ok {
		t.Error("nach dem Lösen nicht wieder im Eingang")
	}
	bad := c.do("POST", "/discoveries/accept", map[string]any{"items": []any{map[string]any{"key": "gibt|es nicht", "title": "x", "typeId": "vm"},
		map[string]any{"key": key, "title": "x", "typeId": "network"}}}, 200)["results"].([]any)
	if bad[0].(map[string]any)["error"] != "not_found" || bad[1].(map[string]any)["error"] != "invalid_option" {
		t.Errorf("fehler je fund: %v", bad)
	}
}

// Gemeldet wird Neues erst nach dem ersten Scan und ein Ausfall erst beim zweiten Mal, dann nur einmal.
func TestDiscoveryAnnounces(t *testing.T) {
	c := finderClient(t)
	hook := c.do("POST", "/webhooks", map[string]any{"name": "x", "url": "http://127.0.0.1:9/", "events": []string{"discovery.new", "source.failed"}, "active": true, "kind": "webhook", "lang": "de"}, 201)["id"].(string)
	sent := func() (out []string) {
		for _, d := range c.do("GET", "/webhooks/"+hook+"/deliveries", nil, 200)["deliveries"].([]any) {
			out = append(out, d.(map[string]any)["event"].(string))
		}
		slices.Sort(out)
		return out
	}
	pve := proxmox(t)
	id := c.addSource(source("proxmox", pve.URL, map[string]any{"token": pveToken, "interval": 900, "fingerprints": []string{pve.fingerprint()}}))
	c.scan(id)
	if got := sent(); len(got) != 0 {
		t.Fatalf("ohne neues gemeldet: %v", got)
	}
	pve.set("/api2/json/cluster/resources", `{"data":[{"type":"lxc","vmid":101,"name":"dns","node":"pve-01","status":"running"},{"type":"lxc","vmid":109,"name":"neu","node":"pve-01","status":"running"}]}`)
	c.scan(id)
	if got := sent(); !slices.Equal(got, []string{"discovery.new"}) {
		t.Fatalf("neues: %v", got)
	}
	pve.fail(http.StatusInternalServerError)
	c.scan(id)
	if got := sent(); len(got) != 1 {
		t.Fatalf("einzelner aussetzer gemeldet: %v", got)
	}
	c.scan(id)
	c.scan(id)
	if got := sent(); !slices.Equal(got, []string{"discovery.new", "source.failed"}) {
		t.Fatalf("ausfall: %v", got)
	}
}

// Etwas läuft nur an einem Ort: Steht von Hand ein anderer Host im Eintrag, gilt der, und der Widerspruch wird gemeldet.
func TestDiscoveryReportsOtherHost(t *testing.T) {
	c := finderClient(t)
	add := func(typeID, title string) string {
		return c.do("POST", "/entries", map[string]any{"typeId": typeID, "title": title, "body": "", "parentId": "", "status": "", "fields": map[string]any{}, "tags": []string{}, "ports": []any{}, "interfaces": []any{}}, 201)["id"].(string)
	}
	mine, old := add("lxc", "dns"), add("host", "alter-host")
	rel := c.do("POST", "/relations", map[string]any{"sourceId": mine, "targetId": old, "type": "runs_on", "note": ""}, 201)["id"].(string)
	pve := proxmox(t)
	id := c.addSource(source("proxmox", pve.URL, map[string]any{"token": pveToken, "fingerprints": []string{pve.fingerprint()}}))
	found := c.proposals()
	c.accept(found["pve-01"])
	c.do("POST", "/discoveries/accept", map[string]any{"items": []any{map[string]any{"key": found["dns"]["key"], "entryId": mine}}}, 200)
	if got := relationsOf(c); !slices.Equal(got, []string{"dns runs_on alter-host"}) {
		t.Fatalf("beziehungen: %v", got)
	}
	issues := c.do("GET", "/discoveries", nil, 200)["issues"].([]any)
	if len(issues) != 1 || issues[0].(map[string]any)["code"] != "other_host" || issues[0].(map[string]any)["value"] != "pve-01" || len(issues[0].(map[string]any)["entries"].([]any)) != 2 {
		t.Fatalf("widerspruch: %v", issues)
	}
	c.do("DELETE", "/relations/"+rel, nil, 204)
	c.scan(id)
	if got := relationsOf(c); !slices.Equal(got, []string{"dns runs_on pve-01"}) {
		t.Errorf("nach korrektur: %v", got)
	}
	if left := c.do("GET", "/discoveries", nil, 200)["issues"].([]any); len(left) != 0 {
		t.Errorf("noch gemeldet: %v", left)
	}
}

func TestDiscoverySourceSafety(t *testing.T) {
	c := finderClient(t)
	pve, other := proxmox(t), proxmox(t)
	good := source("proxmox", pve.URL, map[string]any{"token": pveToken, "fingerprints": []string{pve.fingerprint()}})

	try := func(body map[string]any) map[string]any { c.Helper(); return c.do("POST", "/sources/try", body, 200) }
	if r := try(good); r["error"] != "" || r["version"] != "9.1.2" {
		t.Errorf("test: %v", r)
	}
	r := try(source("proxmox", pve.URL, map[string]any{"token": pveToken}))
	if certs := r["certificates"].([]any); r["error"] != "certificate" || len(certs) != 1 || certs[0].(map[string]any)["fingerprint"] != pve.fingerprint() {
		t.Errorf("zertifikat: %v", r)
	}
	if r := try(source("proxmox", pve.URL, map[string]any{"token": pveToken, "fingerprints": []string{strings.Repeat("ab", 32)}})); r["error"] != "certificate" {
		t.Errorf("falscher fingerabdruck: %v", r)
	}
	if r := try(source("proxmox", pve.URL, map[string]any{"token": "a@pve!b=falsch", "fingerprints": []string{pve.fingerprint()}})); r["error"] != "unauthorized" || strings.Contains(c.send("GET", "/api/v1/sources", nil, nil).Body.String(), "einzelheiten") {
		t.Errorf("token: %v", r)
	}
	if r := try(source("docker", "http://192.0.2.1:2375", map[string]any{"address": "10.0.0.5"})); r["error"] != "blocked" {
		t.Errorf("nicht freigegeben: %v", r)
	}
	for name, body := range map[string]map[string]any{
		"ohne https":        source("proxmox", strings.Replace(pve.URL, "https", "http", 1), map[string]any{"token": pveToken}),
		"ohne token":        source("proxmox", pve.URL, nil),
		"token unbrauchbar": source("proxmox", pve.URL, map[string]any{"token": "nur-das-geheimnis"}),
		"zugang in adresse": source("docker", "http://a:b@127.0.0.1", map[string]any{"address": "10.0.0.5"}),
		"pfad in adresse":   source("docker", "http://127.0.0.1/x", map[string]any{"address": "10.0.0.5"}),
		"docker ohne host":  source("docker", "http://127.0.0.1", nil),
		"zu kurzer abstand": source("docker", "http://127.0.0.1", map[string]any{"address": "10.0.0.5", "interval": 10}),
		"falscher abdruck":  source("proxmox", pve.URL, map[string]any{"token": pveToken, "fingerprints": []string{"xyz"}}),
	} {
		if w := c.send("POST", "/api/v1/sources", body, nil); w.Code != 422 {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}

	// Das gespeicherte Token geht nie an einen anderen Server, auch nicht beim Testen.
	id := c.do("POST", "/sources", good, 201)["id"].(string)
	moved := source("proxmox", other.URL, map[string]any{"fingerprints": []string{other.fingerprint()}})
	c.do("PUT", "/sources/"+id, moved, 422)
	moved["id"] = id
	c.do("POST", "/sources/try", moved, 422)
	delete(good, "token")
	good["name"] = "Cluster"
	if s := c.do("PUT", "/sources/"+id, good, 200); s["name"] != "Cluster" || s["hasToken"] != true || s["token"] != nil {
		t.Errorf("umbenannt: %v", s)
	}

	// Kaputte Antworten dürfen nicht wie "alles verschwunden" aussehen.
	for _, body := range []string{`{"data":[{"type":"qemu","vmid":"x"`, `<html>`} {
		pve.set("/api2/json/cluster/resources", body)
		if s := c.scan(id); s["error"] != "format" {
			t.Errorf("%s: %v", body, s["error"])
		}
	}
	pve.set("/api2/json/cluster/resources", `{"data":"`+strings.Repeat("x", 21<<20)+`"}`)
	if s := c.scan(id); s["error"] != "too_large" {
		t.Errorf("riesig: %v", s["error"])
	}
}

// Proxmox zeigt Name und Geheimnis getrennt an. Die Meldung sagt, welcher Teil fehlt.
func TestProxmoxTokenHelp(t *testing.T) {
	c := finderClient(t)
	pve := proxmox(t)
	secret := strings.SplitN(pveToken, "=", 2)[1]
	input := func(token string) map[string]any {
		return source("proxmox", pve.URL, map[string]any{"token": token, "fingerprints": []string{pve.fingerprint()}})
	}
	for token, want := range map[string]string{
		secret:                           "proxmox_token_only_secret",
		"PVEAPIToken=" + secret:          "proxmox_token_only_secret",
		"racklore@pve=" + secret:         "proxmox_token_no_name",
		"racklore@pve":                   "proxmox_token_no_name",
		"racklore@pve!lesen":             "proxmox_token_no_secret",
		"racklore@pve!lesen=":            "proxmox_token_no_secret",
		"lesen=" + secret:                "invalid_proxmox_token",
		"racklore!lesen=" + secret:       "invalid_proxmox_token",
		"racklore@pve!lesen = " + secret: "invalid_token",
	} {
		w := c.send("POST", "/api/v1/sources/try", input(token), nil)
		if w.Code != 422 || !strings.Contains(w.Body.String(), `"message":"`+want+`"`) {
			t.Errorf("%s: %d %s", want, w.Code, w.Body)
		}
		if strings.Contains(w.Body.String(), secret) {
			t.Errorf("%s: geheimnis in der antwort", want)
		}
	}
	for _, token := range []string{pveToken, "PVEAPIToken=" + pveToken, "  " + pveToken + "\n"} {
		if r := c.do("POST", "/sources/try", input(token), 200); r["error"] != "" {
			t.Errorf("gültiges token abgelehnt: %v", r["error"])
		}
	}
}
