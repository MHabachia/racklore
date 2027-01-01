package httpapi_test

import (
	"fmt"
	"strings"
	"testing"

	"racklore/internal/config"
)

func TestHomelabEndpoints(t *testing.T) {
	c := newClient(t, config.Config{PasswordManagerURL: "https://vault.lan"})
	c.setup()
	e := c.do("POST", "/entries", entry(map[string]any{"body": "Passwort: Xk93-lLq2-Zz81"}), 201)
	id := fmt.Sprint(e["id"])
	secrets := e["secrets"].([]any)
	if len(secrets) != 1 {
		t.Fatalf("%v", e["secrets"])
	}
	c.do("DELETE", "/entries/"+id+"/secret-hints/"+fmt.Sprint(secrets[0].(map[string]any)["fingerprint"]), nil, 204)
	if left := c.do("GET", "/entries/"+id, nil, 200)["secrets"].([]any); len(left) != 0 {
		t.Fatalf("%v", left)
	}
	c.do("POST", "/entries/"+id+"/review", nil, 204)
	c.do("PUT", "/entries/"+id+"/review", map[string]any{"days": 30}, 204)
	if r := c.do("GET", "/entries/"+id, nil, 200)["review"].(map[string]any); r["days"] != 30.0 || r["at"] == nil || r["dueAt"] == nil {
		t.Fatalf("%v", r)
	}

	check := map[string]any{"kind": "tcp", "target": "127.0.0.1:1", "interval": 60, "insecure": false, "enabled": true}
	if got := c.do("POST", "/checks/try", check, 200); got["error"] != "blocked" {
		t.Fatalf("Loopback ohne Freigabe: %v", got)
	}
	c.do("PUT", "/entries/"+id+"/check", check, 204)
	list := c.do("GET", "/checks", nil, 200)["checks"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["config"] == nil {
		t.Fatalf("%v", list)
	}
	if got := c.do("GET", "/entries/"+id+"/check/history", nil, 200); len(got["hours"].([]any)) != 0 || len(got["outages"].([]any)) != 0 || len(got["uptime"].(map[string]any)) != 0 {
		t.Fatalf("Verlauf ohne Messung: %v", got)
	}
	check["target"] = "kein port"
	c.do("PUT", "/entries/"+id+"/check", check, 422)
	c.do("DELETE", "/entries/"+id+"/check", nil, 204)
	c.do("GET", "/entries/"+id+"/check/history", nil, 404)

	if f := c.do("GET", "/features", nil, 200); f["passwordManager"] != "https://vault.lan" {
		t.Fatalf("%v", f)
	}
	for _, path := range []string{"/conflicts", "/conflicts?entry=" + id, "/overdue", "/secret-hints"} {
		c.do("GET", path, nil, 200)
	}

	compose := map[string]any{"content": "services: {web: {image: nginx}}", "parentId": "", "title": "", "hostId": id, "locale": "de"}
	sum := c.do("POST", "/import/compose?dryRun=true", compose, 200)["summary"].(map[string]any)
	if sum["entries"] != 1.0 || sum["links"] != 1.0 {
		t.Fatalf("%v", sum)
	}
	compose["content"] = "kein: compose"
	c.do("POST", "/import/compose?dryRun=true", compose, 422)
}

// Lesende sehen, ob etwas erreichbar ist, aber weder Ziele noch Verdachtsfälle. Verborgenes bleibt ganz weg.
func TestHomelabAccessMatrix(t *testing.T) {
	c := newClient(t, config.Config{})
	c.setup()
	role := c.do("POST", "/roles", map[string]any{"name": "Familie"}, 201)["id"].(string)
	eve := c.as("eve", role)
	folder := c.do("POST", "/folders", map[string]any{"parentId": "", "title": "Privat"}, 201)["id"]
	id := fmt.Sprint(c.do("POST", "/entries", entry(map[string]any{"parentId": folder, "body": "Passwort: Xk93-lLq2-Zz81"}), 201)["id"])
	check := map[string]any{"kind": "tcp", "target": "nas.lan:22", "interval": 60, "insecure": false, "enabled": true}
	c.do("PUT", "/entries/"+id+"/check", check, 204)
	hint := "/entries/" + id + "/secret-hints/0123456789abcdef"
	compose := map[string]any{"content": "services: {web: {image: nginx}}", "parentId": folder, "title": "x", "hostId": "", "locale": "de"}

	eve.do("POST", "/entries/"+id+"/review", nil, 404)
	eve.do("DELETE", hint, nil, 404)
	if n := len(eve.do("GET", "/checks", nil, 200)["checks"].([]any)); n != 0 {
		t.Errorf("%d verborgene Checks sichtbar", n)
	}
	eve.do("GET", "/entries/"+id+"/check/history", nil, 404)

	c.rules(folder, role, "read")
	list := eve.do("GET", "/checks", nil, 200)["checks"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["config"] != nil {
		t.Errorf("Ziel sichtbar: %v", list)
	}
	if text := fmt.Sprint(eve.do("GET", "/entries/"+id+"/check/history", nil, 200)); strings.Contains(text, "nas.lan") {
		t.Errorf("Ziel im Verlauf: %s", text)
	}
	if got := eve.do("GET", "/entries/"+id, nil, 200)["secrets"].([]any); len(got) != 0 {
		t.Errorf("Verdacht ohne Schreibrecht sichtbar: %v", got)
	}
	if got := eve.do("GET", "/secret-hints", nil, 200)["entries"].([]any); len(got) != 0 {
		t.Errorf("%v", got)
	}
	eve.do("POST", "/entries/"+id+"/review", nil, 403)
	eve.do("PUT", "/entries/"+id+"/review", map[string]any{"days": 1}, 403)
	eve.do("DELETE", hint, nil, 403)
	eve.do("POST", "/import/compose", compose, 403)

	c.rules(folder, role, "edit")
	eve.do("POST", "/entries/"+id+"/review", nil, 204)
	eve.do("PUT", "/entries/"+id+"/check", check, 403)
	eve.do("DELETE", "/entries/"+id+"/check", nil, 403)
	eve.do("POST", "/checks/try", check, 403)
}

func TestConflictDismissal(t *testing.T) {
	c := newClient(t, config.Config{})
	c.setup()
	for _, title := range []string{"a", "b"} {
		c.do("POST", "/entries", entry(map[string]any{"title": title,
			"interfaces": []any{map[string]any{"name": "eth0", "mac": "", "addresses": []string{"10.0.0.5"}}}}), 201)
	}
	first := c.do("GET", "/conflicts", nil, 200)["ips"].([]any)[0].(map[string]any)
	path := fmt.Sprint("/conflicts/", first["key"], "/dismissal")
	c.do("PUT", path, nil, 204)
	if got := c.do("GET", "/conflicts", nil, 200); len(got["ips"].([]any)) != 0 || got["hidden"] != 1.0 {
		t.Fatalf("%v", got)
	}
	if got := c.do("GET", "/conflicts?dismissed=true", nil, 200); len(got["ips"].([]any)) != 1 {
		t.Fatalf("%v", got)
	}
	c.do("DELETE", path, nil, 204)
	if got := c.do("GET", "/conflicts", nil, 200); len(got["ips"].([]any)) != 1 {
		t.Fatalf("%v", got)
	}
	c.do("PUT", "/conflicts/"+strings.Repeat("0", 32)+"/dismissal", nil, 404)
}
