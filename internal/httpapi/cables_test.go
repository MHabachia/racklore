package httpapi_test

import (
	"fmt"
	"testing"

	"racklore/internal/config"
)

func TestCablesOverHTTP(t *testing.T) {
	c := newClient(t, config.Config{})
	c.setup()
	device := func(title, kind string) string {
		return c.add(map[string]any{"title": title, "typeId": "device", "fields": map[string]string{"device_type": kind}})
	}
	wan, sw := device("WAN", "internet"), device("Switch", "switch")
	host := c.add(map[string]any{"title": "pve"})
	lan := c.add(map[string]any{"title": "LAN", "typeId": "network", "fields": map[string]string{"cidr": "10.0.0.0/24", "vlan_id": "10"}})
	body := func(a, b string) map[string]any {
		return map[string]any{"a": map[string]any{"entryId": a, "port": "1"}, "b": map[string]any{"entryId": b, "port": ""},
			"untagged": 10, "tagged": []int{}, "medium": "copper", "speed": 1000, "label": "blau", "note": ""}
	}
	c.do("POST", "/cables", body(wan, sw), 201)
	id := fmt.Sprint(c.do("POST", "/cables", body(sw, host), 201)["id"])
	if got := firstError(c, c.do("POST", "/cables", body(sw, sw), 422)); got != "b.entryId self_relation" {
		t.Error(got)
	}
	changed := body(sw, host)
	changed["note"] = "Dose 4"
	c.do("PUT", "/cables/"+id, changed, 200)
	own := c.do("GET", "/entries/"+host+"/cables", nil, 200)["cables"].([]any)[0].(map[string]any)
	if own["note"] != "Dose 4" || own["canEdit"] != true || own["peer"].(map[string]any)["title"] != "Switch" {
		t.Error(own)
	}
	top := c.do("GET", "/topology", nil, 200)
	if len(top["stations"].([]any)) != 3 || len(top["links"].([]any)) != 2 || len(top["vlans"].([]any)) != 1 {
		t.Error(top)
	}
	c.do("PUT", "/graph/positions", map[string]any{"root": "topology", "positions": []any{map[string]any{"id": sw, "x": 5, "y": 6}}}, 204)
	path := c.do("GET", "/entries/"+host+"/path", nil, 200)
	if hops := path["hops"].([]any); len(hops) != 3 || path["uncertain"] != false || hops[2].(map[string]any)["cable"].(map[string]any)["id"] != id {
		t.Error(path)
	}
	for _, url := range []string{"/entries/" + sw + "/impact", "/cables/" + id + "/impact"} {
		got := c.do("GET", url, nil, 200)
		if steps := got["steps"].([]any); len(steps) != 1 || steps[0].(map[string]any)["effect"] != "disconnected" || got["cabled"] != true {
			t.Error(url, got)
		}
	}
	if steps := c.do("GET", "/boot-order", nil, 200)["steps"].([]any); len(steps) != 2 {
		t.Error(steps)
	}
	c.do("PUT", "/networks/"+lan+"/reservations/10.0.0.9", map[string]any{"purpose": "Drucker"}, 204)
	if got := c.do("GET", "/networks", nil, 200)["networks"].([]any)[0].(map[string]any)["reservations"].([]any); len(got) != 1 {
		t.Error(got)
	}
	c.do("DELETE", "/networks/"+lan+"/reservations/10.0.0.9", nil, 204)
	c.do("DELETE", "/networks/"+lan+"/reservations/10.0.0.9", nil, 404)
	c.do("DELETE", "/cables/"+id, nil, 204)
	c.do("GET", "/cables/"+id+"/impact", nil, 404)
}
