package httpapi_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	"racklore/internal/config"
)

// as liefert einen zweiten, eigenständig angemeldeten Client mit den genannten Rollen.
func (c *client) as(name string, roles ...string) *client {
	c.Helper()
	c.do("POST", "/users", map[string]any{"username": name, "displayName": "", "password": password, "roles": roles}, 201)
	other := *c
	other.cookie = nil
	other.do("POST", "/auth/login", map[string]any{"username": name, "password": password}, 200)
	return &other
}

func (c *client) bearer(method, path, token string, body any) int {
	c.Helper()
	return c.send(method, "/api/v1"+path, body, map[string]string{"Authorization": "Bearer " + token}).Code
}

func TestAPITokens(t *testing.T) {
	c := newClient(t, config.Config{})
	c.setup()
	read := c.do("POST", "/tokens", map[string]any{"name": "lesen", "readOnly": true}, 201)["token"].(string)
	full := c.do("POST", "/tokens", map[string]any{"name": "alles", "readOnly": false}, 201)
	write := full["token"].(string)
	c.cookie = nil

	folder := map[string]any{"parentId": "", "title": "x"}
	for _, tt := range []struct {
		method, path, token string
		body                any
		want                int
	}{
		{"GET", "/tree", read, nil, 200},
		{"POST", "/folders", read, folder, 403},
		{"POST", "/folders", write, folder, 201},
		{"GET", "/tree", "rlk_erfunden", nil, 401},
		{"POST", "/tokens", write, map[string]any{"name": "mehr", "readOnly": false}, 403},
		{"GET", "/users", write, nil, 403},
		{"PUT", "/acl", write, map[string]any{"rules": []any{}}, 403},
	} {
		if got := c.bearer(tt.method, tt.path, tt.token, tt.body); got != tt.want {
			t.Errorf("%s %s: %d statt %d", tt.method, tt.path, got, tt.want)
		}
	}
	c.do("POST", "/auth/login", map[string]any{"username": "mo", "password": password}, 200)
	// Ein ungültiges Token darf nicht auf das Cookie zurückfallen.
	if got := c.bearer("GET", "/tree", "rlk_erfunden", nil); got != 401 {
		t.Errorf("rückfall auf cookie: %d", got)
	}
	c.do("DELETE", fmt.Sprint("/tokens/", full["id"]), nil, 204)
	if got := c.bearer("GET", "/tree", write, nil); got != 401 {
		t.Errorf("widerrufen: %d", got)
	}
}

func TestLoginWithSecondFactor(t *testing.T) {
	c := newClient(t, config.Config{})
	c.setup()
	begin := c.do("POST", "/me/totp", map[string]any{"password": password}, 200)
	code, err := totp.GenerateCode(begin["secret"].(string), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	codes := c.do("POST", "/me/totp/confirm", map[string]any{"code": code}, 200)["codes"].([]any)
	c.cookie = nil
	w := c.send("POST", "/api/v1/auth/login", map[string]any{"username": "mo", "password": password}, nil)
	if w.Code != http.StatusOK || len(w.Result().Cookies()) != 0 {
		t.Fatalf("ohne zweiten faktor darf es kein cookie geben: %d %v", w.Code, w.Result().Cookies())
	}
	challenge := c.do("POST", "/auth/login", map[string]any{"username": "mo", "password": password}, 200)["challenge"]
	c.do("GET", "/me", nil, 401)
	c.do("POST", "/auth/totp", map[string]any{"challenge": challenge, "code": "000000"}, 401)
	c.do("POST", "/auth/totp", map[string]any{"challenge": challenge, "code": codes[0]}, 200)
	c.do("GET", "/me", nil, 200)
}

func TestAccessRules(t *testing.T) {
	c := newClient(t, config.Config{})
	c.setup()
	role := c.do("POST", "/roles", map[string]any{"name": "Familie"}, 201)["id"].(string)
	eve := c.as("eve", role)
	folder := c.do("POST", "/folders", map[string]any{"parentId": "", "title": "Privat"}, 201)["id"]
	e := c.do("POST", "/entries", entry(map[string]any{"parentId": folder}), 201)["id"]
	path, acl := fmt.Sprint("/entries/", e), fmt.Sprint("/nodes/", folder, "/acl")
	rule := func(level string) map[string]any {
		return map[string]any{"rules": []any{map[string]any{"roleId": role, "level": level}}}
	}

	eve.do("GET", path, nil, 404)
	c.do("PUT", acl, rule("read"), 204)
	eve.do("GET", path, nil, 200)
	eve.do("DELETE", fmt.Sprint("/nodes/", e), nil, 403)
	eve.do("GET", acl, nil, 403)
	eve.do("PUT", acl, rule("manage"), 403)
	eve.do("GET", "/users", nil, 403)
	eve.do("GET", "/acl", nil, 403)

	c.do("PUT", acl, rule("manage"), 204)
	if got := eve.do("GET", fmt.Sprint("/nodes/", e, "/acl"), nil, 200); len(got["inherited"].([]any)) != 3 {
		t.Fatalf("geerbt: %v", got)
	}
	c.do("PUT", acl, map[string]any{"rules": []any{map[string]any{"roleId": "fehlt", "level": "read"}}}, 422)
	c.do("DELETE", "/roles/"+role, nil, 409)
	c.do("PUT", acl, map[string]any{"rules": []any{}}, 204)
	eve.do("GET", path, nil, 404)
}

// Nach einem Zurücksetzen darf kein früherer Zugang mehr gelten. Beim eigenen Wechsel entscheidet der Benutzer.
func TestPasswordChangeRevokesTokens(t *testing.T) {
	c := newClient(t, config.Config{})
	c.setup()
	role := c.do("POST", "/roles", map[string]any{"name": "Gast"}, 201)["id"].(string)
	eve := c.as("eve", role)
	create := func() string {
		return eve.do("POST", "/tokens", map[string]any{"name": "x", "readOnly": true}, 201)["token"].(string)
	}
	valid := func(token string) int {
		other := *c
		other.cookie = nil
		return other.bearer("GET", "/me", token, nil)
	}
	const second, third = "ein zweites passwort", "ein drittes passwort"
	token := create()
	eve.do("POST", "/me/password", map[string]any{"current": password, "next": second}, 204)
	if got := valid(token); got != 200 {
		t.Errorf("ohne auswahl: %d", got)
	}
	eve.do("POST", "/me/password", map[string]any{"current": second, "next": third, "revokeTokens": true}, 204)
	if got := valid(token); got != 401 {
		t.Errorf("mit auswahl: %d", got)
	}
	token = create()
	c.do("POST", fmt.Sprint("/users/", eve.do("GET", "/me", nil, 200)["id"], "/password"), map[string]any{"password": second}, 204)
	if got := valid(token); got != 401 {
		t.Errorf("zurückgesetzt: %d", got)
	}
}
