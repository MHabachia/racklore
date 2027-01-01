package httpapi_test

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"racklore/internal/config"
)

// handbookSetup legt ein kleines Netz an. Alles mit "geheim" im Titel liegt in einem Ordner, den Betrachter nicht sehen.
func handbookSetup(t *testing.T) (admin, viewer *client, id map[string]string) {
	c := newClient(t, config.Config{BaseURL: "https://wiki.example"})
	c.setup()
	folder := fmt.Sprint(c.do("POST", "/folders", map[string]any{"parentId": "", "title": "geheim"}, 201)["id"])
	id = map[string]string{}
	add := func(title, typeID string, extra map[string]any) {
		body := map[string]any{"title": title, "typeId": typeID, "fields": map[string]string{}}
		if strings.Contains(title, "geheim") {
			body["parentId"] = folder
		}
		for k, v := range extra {
			body[k] = v
		}
		id[title] = c.add(body)
	}
	kind := func(k string) map[string]any { return map[string]any{"fields": map[string]string{"device_type": k}} }
	nic := func(ip string, last int, fields map[string]string) map[string]any {
		return map[string]any{"fields": fields, "interfaces": []any{map[string]any{"name": "eth0", "mac": fmt.Sprintf("02:00:00:00:00:%02x", last), "addresses": []string{ip}}}}
	}
	add("wan", "device", kind("internet"))
	add("switch", "device", kind("switch"))
	add("geheim-switch", "device", kind("switch"))
	add("pve", "host", nic("10.0.0.2", 2, map[string]string{"serial": "SN-PVE", "os": "Debian"}))
	add("geheim-host", "host", nic("10.0.0.3", 3, map[string]string{"serial": "SN-GEHEIM"}))
	add("web", "vm", nic("10.0.0.10", 10, map[string]string{}))
	add("geheim-vm", "vm", nic("10.0.0.11", 11, map[string]string{}))
	add("alt", "host", map[string]any{"status": "retired"})
	add("lan", "network", map[string]any{"fields": map[string]string{"cidr": "10.0.0.0/24", "vlan_id": "10"}})
	add("rack", "rack", map[string]any{"fields": map[string]string{"location": "Keller", "units": "12"}})
	add("Stromausfall", "runbook", map[string]any{"body": "# Los\n\nZuerst [[" + id["pve"] + "|pve]], dann [[" + id["geheim-host"] + "|Name]].\n\npassword: hunter2-hunter2\n"})
	add("geheim-runbook", "runbook", map[string]any{"body": "streng geheim-text"})
	add("Notiz", "note", map[string]any{"tags": []string{"notfall"}, "body": "Zählerkasten"})
	add("geheim-notiz", "note", map[string]any{"tags": []string{"notfall"}, "body": "x"})

	for _, r := range [][2]string{{"web", "pve"}, {"geheim-vm", "pve"}} {
		c.do("POST", "/relations", map[string]any{"sourceId": id[r[0]], "targetId": id[r[1]], "type": "runs_on"}, 201)
	}
	for _, x := range [][2]string{{"wan", "switch"}, {"switch", "pve"}, {"switch", "geheim-switch"}, {"geheim-switch", "geheim-host"}} {
		c.do("POST", "/cables", map[string]any{"a": map[string]any{"entryId": id[x[0]], "port": "1"}, "b": map[string]any{"entryId": id[x[1]], "port": ""},
			"untagged": 0, "tagged": []int{}, "medium": "", "speed": 0, "label": "", "note": "Kabel " + x[1]}, 201)
	}
	for i, title := range []string{"pve", "geheim-host"} {
		c.do("PUT", "/entries/"+id[title]+"/placement", map[string]any{"rackId": id["rack"], "unit": 1 + i, "height": 1, "face": "front"}, 204)
	}
	c.do("PUT", "/networks/"+id["lan"]+"/reservations/10.0.0.50", map[string]any{"purpose": "Drucker"}, 204)
	viewer = c.as("leser", "viewer")
	c.rules(folder, "viewer", "none")
	return c, viewer, id
}

func titles(list any, path ...string) string {
	var out []string
	for _, x := range list.([]any) {
		m := x.(map[string]any)
		for _, p := range path {
			m = m[p].(map[string]any)
		}
		out = append(out, fmt.Sprint(m["title"]))
	}
	return strings.Join(out, " ")
}

func TestHandbook(t *testing.T) {
	c, viewer, id := handbookSetup(t)
	all := c.do("GET", "/handbook?tag=notfall&identifiers=true", nil, 200)
	for _, tt := range []struct{ chapter, got, want string }{
		{"Geräte", titles(all["devices"]), "geheim-host geheim-switch pve switch wan"},
		{"Dienste", titles(all["services"]), "geheim-vm web"},
		{"Ausfälle", titles(all["outages"], "entry"), "geheim-host geheim-switch pve switch"},
		{"Anleitungen", titles(all["guides"]), "geheim-notiz geheim-runbook Notiz Stromausfall"},
	} {
		if tt.got != tt.want {
			t.Errorf("%s: %s", tt.chapter, tt.got)
		}
	}
	if all["incomplete"] != false {
		t.Error("Verwalter sehen alles")
	}
	pve := all["devices"].([]any)[2].(map[string]any)
	if got := fmt.Sprintln(pve["macs"], pve["fields"].(map[string]any)["serial"], pve["place"].(map[string]any)["rack"], pve["place"].(map[string]any)["location"]); got != "[02:00:00:00:00:02] SN-PVE rack Keller\n" {
		t.Error(got)
	}
	if web := all["services"].([]any)[1].(map[string]any); fmt.Sprint(web["hosts"]) != "["+id["pve"]+"]" {
		t.Error(web)
	}
	for _, o := range all["outages"].([]any) {
		o := o.(map[string]any)
		entry := o["entry"].(map[string]any)["id"].(string)
		single := c.do("GET", "/entries/"+entry+"/impact", nil, 200)
		if a, b := titles(single["steps"], "entry"), titles(o["steps"]); a != b || a == "" && entry != id["geheim-host"] {
			t.Errorf("Ausfall einzeln %q, im Handbuch %q", a, b)
		}
	}

	// Betrachter: In keinem Kapitel darf etwas Verborgenes stehen.
	seen := viewer.do("GET", "/handbook?tag=notfall&identifiers=true", nil, 200)
	for _, tt := range []struct{ chapter, got, want string }{
		{"Geräte", titles(seen["devices"]), "pve switch wan"},
		{"Dienste", titles(seen["services"]), "web"},
		{"Ausfälle", titles(seen["outages"], "entry"), "pve switch"},
		{"Anleitungen", titles(seen["guides"]), "Notiz Stromausfall"},
		{"Netzplan", titles(seen["topology"].(map[string]any)["stations"]), "pve switch wan web"},
	} {
		if tt.got != tt.want {
			t.Errorf("%s: %s", tt.chapter, tt.got)
		}
	}
	if seen["incomplete"] != true || seen["networks"].(map[string]any)["hidden"] != 2.0 {
		t.Error("fehlender Hinweis auf Verborgenes")
	}
	raw, _ := json.Marshal(seen)
	for title, hidden := range id {
		if strings.Contains(title, "geheim") && title != "geheim-host" && strings.Contains(string(raw), hidden) {
			t.Errorf("%s ist über die ID erkennbar", title)
		}
	}
	// "geheim-host" hat der Verfasser selbst in den sichtbaren Text von "Stromausfall" geschrieben.
	for _, secret := range []string{"geheim-switch", "geheim-vm", "geheim-runbook", "geheim-notiz", "geheim-text", "SN-GEHEIM", "10.0.0.3", "10.0.0.11", "02:00:00:00:00:03", "02:00:00:00:00:0b", "Kabel geheim"} {
		if strings.Contains(string(raw), secret) {
			t.Errorf("%q ist sichtbar", secret)
		}
	}
}

func TestHandbookDefaults(t *testing.T) {
	c, viewer, id := handbookSetup(t)
	got := c.do("GET", "/handbook", nil, 200)
	raw, _ := json.Marshal(got)
	if strings.Contains(string(raw), "SN-PVE") || strings.Contains(string(raw), "02:00:00") {
		t.Error("Seriennummern und MAC-Adressen nur auf Wunsch")
	}
	if g := titles(got["guides"]); g != "geheim-runbook Stromausfall" {
		t.Error(g)
	}
	// Auch wer nur lesen darf, wird vor Zugangsdaten im Ausdruck gewarnt.
	guide := viewer.do("GET", "/handbook", nil, 200)["guides"].([]any)[0].(map[string]any)
	if guide["secrets"] != 1.0 {
		t.Error(guide["secrets"])
	}
	if md := guide["markdown"].(string); !strings.Contains(md, "[pve](https://wiki.example/e/"+id["pve"]+")") {
		t.Error(md)
	}
	if html := guide["html"].(string); !strings.Contains(html, `class="wiki-missing"`) {
		t.Error(html)
	}
	hints := c.do("GET", "/entries/"+id["Stromausfall"], nil, 200)["secrets"].([]any)
	c.do("DELETE", "/entries/"+id["Stromausfall"]+"/secret-hints/"+hints[0].(map[string]any)["fingerprint"].(string), nil, 204)
	guide = viewer.do("GET", "/handbook", nil, 200)["guides"].([]any)[0].(map[string]any)
	if guide["secrets"] != 0.0 {
		t.Error("als unbedenklich Markiertes warnt nicht mehr")
	}
	c.cookie = nil
	c.do("GET", "/handbook", nil, 401)
	c.do("GET", "/entries.csv", nil, 401)
}

func TestEntriesCSV(t *testing.T) {
	c, viewer, _ := handbookSetup(t)
	read := func(who *client, query string) [][]string {
		w := who.send("GET", "/api/v1/entries.csv?"+query, nil, nil)
		if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Disposition"), ".csv") {
			t.Fatal(w.Code, w.Header())
		}
		r := csv.NewReader(strings.NewReader(strings.TrimPrefix(w.Body.String(), "\ufeff")))
		r.Comma = ';'
		rows, err := r.ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	if got := read(c, "type=host&sort=title&desc=true"); len(got) != 4 || got[1][0] != "pve" || got[1][7] != "Debian" || got[2][3] != "geheim" {
		t.Error(got)
	}
	if got := read(viewer, ""); len(got) != 10 || strings.Contains(fmt.Sprint(got), "geheim") {
		t.Error(len(got), got)
	}
	// Alle Treffer, nicht nur eine Seite.
	for i := range 510 {
		c.add(map[string]any{"title": fmt.Sprintf("n%03d", i), "typeId": "note", "fields": map[string]string{}})
	}
	if got := read(c, "type=note&language=en"); len(got) != 513 || got[0][0] != "Title" {
		t.Error(len(got), got[0])
	}
	if text := c.send("GET", "/api/v1/entries.csv?columns=status,tags&language=de", nil, nil).Body.String(); !strings.HasPrefix(text, "\ufeffTitel;Status;Schlagworte\r\n") {
		t.Errorf("Spaltenauswahl: %.80s", text)
	}
	c.do("GET", "/entries.csv?separator=pipe", nil, 422)
}
