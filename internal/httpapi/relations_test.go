package httpapi_test

import (
	"fmt"
	"testing"

	"racklore/internal/config"
)

func (c *client) add(extra map[string]any) string {
	c.Helper()
	return c.do("POST", "/entries", entry(extra), 201)["id"].(string)
}

func firstError(c *client, body map[string]any) string {
	c.Helper()
	list, _ := body["errors"].([]any)
	if len(list) == 0 {
		c.Fatalf("keine Fehlerangabe: %v", body)
	}
	e := list[0].(map[string]any)
	return fmt.Sprint(e["location"], " ", e["message"])
}

func TestRelationsAndImpact(t *testing.T) {
	c := newClient(t, config.Config{})
	c.setup()
	host, vm := c.add(nil), c.add(map[string]any{"title": "web", "typeId": "vm"})
	c.add(map[string]any{"title": "allein"})

	relation := map[string]any{"sourceId": vm, "targetId": host, "type": "runs_on"}
	id := c.do("POST", "/relations", relation, 201)["id"]
	if got := firstError(c, c.do("POST", "/relations", relation, 422)); got != "targetId duplicate" {
		t.Error(got)
	}
	if got := firstError(c, c.do("POST", "/relations", map[string]any{"sourceId": vm, "targetId": vm, "type": "runs_on"}, 422)); got != "targetId self_relation" {
		t.Error(got)
	}
	c.do("POST", "/relations", map[string]any{"sourceId": vm, "targetId": host, "type": "erfunden"}, 422)

	if g := c.do("GET", "/graph", nil, 200); len(g["nodes"].([]any)) != 2 || len(g["relations"].([]any)) != 1 {
		t.Errorf("Karte: %v", g)
	}
	if g := c.do("GET", "/graph?isolated=true", nil, 200); len(g["nodes"].([]any)) != 3 {
		t.Errorf("Karte mit Einzelnen: %v", g)
	}
	c.do("GET", "/graph?root=0198f000-0000-7000-8000-000000000000", nil, 404)

	steps := c.do("GET", "/entries/"+host+"/impact", nil, 200)["steps"].([]any)
	if len(steps) != 1 || steps[0].(map[string]any)["effect"] != "outage" || steps[0].(map[string]any)["via"] != host {
		t.Errorf("Auswirkung: %v", steps)
	}

	c.do("PUT", "/graph/positions", map[string]any{"root": "", "positions": []any{map[string]any{"id": host, "x": 12.5, "y": -3}}}, 204)
	for _, n := range c.do("GET", "/graph", nil, 200)["nodes"].([]any) {
		if n := n.(map[string]any); (n["id"] == host) != (n["x"] == 12.5 && n["y"] == -3.0) {
			t.Errorf("Position: %v", n)
		}
	}
	c.do("DELETE", fmt.Sprint("/relations/", id), nil, 204)
	c.do("DELETE", fmt.Sprint("/relations/", id), nil, 404)
}

func TestViewsRacksAndNetworks(t *testing.T) {
	c := newClient(t, config.Config{})
	c.setup()
	nic := func(ip string) []any {
		return []any{map[string]any{"name": "eth0", "mac": "", "addresses": []string{ip}}}
	}
	rack := c.add(map[string]any{"title": "Schrank", "typeId": "rack", "fields": map[string]string{"units": "12"}})
	c.add(map[string]any{"title": "LAN", "typeId": "network", "fields": map[string]string{"cidr": "10.0.0.0/24"}})
	a, b := c.add(map[string]any{"title": "a", "interfaces": nic("10.0.0.5")}), c.add(map[string]any{"title": "b", "status": "offline", "interfaces": nic("10.0.0.5")})

	if got := c.do("GET", "/entries?type=host&sort=title&desc=true&limit=1", nil, 200); got["total"] != 2.0 || got["items"].([]any)[0].(map[string]any)["id"] != b {
		t.Errorf("Liste: %v", got)
	}
	c.do("PUT", "/entries/"+b+"/status", map[string]any{"status": "active"}, 204)
	if got := c.do("GET", "/entries?status=offline", nil, 200); got["total"] != 0.0 {
		t.Errorf("Status: %v", got)
	}
	if got := c.do("GET", "/changes", nil, 200)["changes"].([]any); len(got) != 5 {
		t.Errorf("%d Änderungen, erwartet 4 Anlagen und 1 Statuswechsel", len(got))
	}
	net := c.do("GET", "/networks", nil, 200)["networks"].([]any)[0].(map[string]any)["addresses"].([]any)
	if len(net) != 2 || net[0].(map[string]any)["duplicate"] != true {
		t.Errorf("Netz: %v", net)
	}

	place := func(unit int) map[string]any {
		return map[string]any{"rackId": rack, "unit": unit, "height": 2, "face": "front"}
	}
	c.do("PUT", "/entries/"+a+"/placement", place(1), 204)
	if got := firstError(c, c.do("PUT", "/entries/"+b+"/placement", place(2), 422)); got != "unit occupied" {
		t.Error(got)
	}
	if got := firstError(c, c.do("PUT", "/entries/"+b+"/placement", place(12), 422)); got != "unit outside_rack" {
		t.Error(got)
	}
	if got := c.do("GET", "/racks", nil, 200)["racks"].([]any)[0].(map[string]any); got["units"] != 12.0 || len(got["slots"].([]any)) != 1 {
		t.Errorf("Rack: %v", got)
	}
	c.do("DELETE", "/entries/"+a+"/placement", nil, 204)

	filter := map[string]any{"text": "", "type": "host", "status": "", "tag": "", "folder": "", "field": "", "value": ""}
	v := c.do("POST", "/views", map[string]any{"name": "Hosts", "shared": true, "config": map[string]any{"display": "table", "filter": filter, "sort": "title", "desc": false}}, 201)
	c.do("PUT", "/dashboard", map[string]any{"viewIds": []any{v["id"]}}, 204)
	if got := c.do("GET", "/views", nil, 200); len(got["views"].([]any)) != 1 || len(got["pinned"].([]any)) != 1 {
		t.Errorf("Ansichten: %v", got)
	}
	columns := func(list ...string) map[string]any {
		return map[string]any{"name": "Spalten", "shared": false, "config": map[string]any{"display": "table", "filter": filter, "sort": "title", "desc": false, "columns": list}}
	}
	if got := c.do("POST", "/views", columns("title", "ram"), 201)["config"].(map[string]any)["columns"]; fmt.Sprint(got) != "[title ram]" {
		t.Errorf("Spalten: %v", got)
	}
	c.do("POST", "/views", columns("=1+1"), 422)
	c.do("DELETE", fmt.Sprint("/views/", v["id"]), nil, 204)
	if got := c.do("GET", "/views", nil, 200); len(got["pinned"].([]any)) != 0 {
		t.Errorf("Gelöschte Ansicht bleibt angeheftet: %v", got)
	}
}
