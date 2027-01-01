package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"encoding/json"

	"racklore/internal/config"
)

func (c *client) upload(path, body string) (*httptest.ResponseRecorder, map[string]any) {
	c.Helper()
	req := httptest.NewRequest("POST", "/api/v1"+path, strings.NewReader(body))
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	w := httptest.NewRecorder()
	c.handler.ServeHTTP(w, req)
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		c.Fatalf("%d %s", w.Code, w.Body)
	}
	return w, out
}

func TestFileDelivery(t *testing.T) {
	c := newClient(t, config.Config{})
	c.setup()
	for _, tt := range []struct{ name, body, contentType, disposition string }{
		{"böse.html", "<html><script>alert(1)</script></html>", "text/plain", "attachment"},
		{"bild.svg", `<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`, "image/svg+xml", "attachment"},
		{"getarnt.png", "<html><script>alert(1)</script></html>", "text/plain", "attachment"},
		{"bild.png", "\x89PNG\r\n\x1a\n" + strings.Repeat("a", 2000), "image/png", "inline"},
		{`a"; x=.txt`, "text", "text/plain", "attachment"},
	} {
		w, out := c.upload("/files?name="+url.QueryEscape(tt.name), tt.body)
		if w.Code != http.StatusCreated {
			t.Fatalf("%s: %d %s", tt.name, w.Code, w.Body)
		}
		id := out["file"].(map[string]any)["id"].(string)
		r := c.send("GET", "/api/v1/files/"+id+"/content", nil, map[string]string{"Accept-Encoding": "gzip"})
		h := r.Header()
		if r.Code != 200 || r.Body.String() != tt.body || h.Get("Content-Type") != tt.contentType || !strings.HasPrefix(h.Get("Content-Disposition"), tt.disposition+";") {
			t.Errorf("%s: %d %v", tt.name, r.Code, h)
		}
		if !strings.Contains(h.Get("Content-Security-Policy"), "sandbox") || h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Content-Encoding") != "" {
			t.Errorf("%s: Schutz fehlt: %v", tt.name, h)
		}
		part := c.send("GET", "/api/v1/files/"+id+"/content", nil, map[string]string{"Range": "bytes=1-3", "Accept-Encoding": "gzip"})
		if part.Code != 206 || part.Body.String() != tt.body[1:4] {
			t.Errorf("%s: Teilabruf %d %q", tt.name, part.Code, part.Body)
		}
		if got := c.send("GET", "/api/v1/files/"+id+"/content", nil, map[string]string{"If-None-Match": h.Get("ETag")}); got.Code != 304 {
			t.Errorf("%s: %d statt 304", tt.name, got.Code)
		}
		if got := c.send("GET", "/api/v1/files/"+id+"/content?download=true", nil, nil); !strings.HasPrefix(got.Header().Get("Content-Disposition"), "attachment") {
			t.Errorf("%s: Download %v", tt.name, got.Header())
		}
	}

	if w, _ := c.upload("/files?name=x", strings.Repeat("a", 1<<20+1)); w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("zu groß: %d", w.Code)
	}
	if w, _ := c.upload("/files?name=..", "x"); w.Code != 422 {
		t.Errorf("Name ..: %d", w.Code)
	}
	c.cookie = nil
	if w, _ := c.upload("/files?name=x", "x"); w.Code != 401 {
		t.Errorf("ohne Anmeldung: %d", w.Code)
	}
}

func TestContentEndpoints(t *testing.T) {
	c := newClient(t, config.Config{})
	c.setup()
	e := c.do("POST", "/entries", entry(map[string]any{"tags": []string{"Prod"}}), 201)
	path := "/entries/" + e["id"].(string)
	page := entry(map[string]any{"title": "seite", "typeId": "note", "body": "[[pve]] [[fehlt]]"})
	p := c.do("POST", "/entries", page, 201)
	if html := p["html"].(string); !strings.Contains(html, `href="/e/`+e["id"].(string)+`"`) || !strings.Contains(html, "wiki-missing") {
		t.Errorf("Wiki-Links: %s", html)
	}
	if back := c.do("GET", path+"/backlinks", nil, 200); len(back["nodes"].([]any)) != 1 {
		t.Errorf("%v", back)
	}
	if list := c.do("GET", path+"/revisions", nil, 200)["revisions"].([]any); len(list) != 1 {
		t.Errorf("%v", list)
	}
	draft := entry(map[string]any{"body": "halb"})
	delete(draft, "parentId")
	delete(draft, "typeId")
	c.do("PUT", path+"/draft", map[string]any{"revision": 1, "content": draft}, 200)
	if d := c.do("GET", path+"/draft", nil, 200); d["draft"] == nil {
		t.Errorf("%v", d)
	}
	c.do("DELETE", path+"/draft", nil, 204)
	if s := c.do("GET", "/search?q=pve&tag=prod", nil, 200); len(s["hits"].([]any)) != 1 {
		t.Errorf("%v", s)
	}
	if h := c.do("POST", "/preview", map[string]any{"markdown": "<script>x</script>**a**"}, 200); strings.Contains(h["html"].(string), "<script") {
		t.Errorf("%v", h)
	}
	c.do("POST", "/library", map[string]any{"kind": "snippet", "typeId": "", "name": "a", "body": "b"}, 201)
	if l := c.do("GET", "/library", nil, 200); len(l["items"].([]any)) != 1 {
		t.Errorf("%v", l)
	}
	c.do("GET", "/files/01a2b52a-290c-7303-9259-856b8b94ffff", nil, 404)
}
