package httpapi

import (
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestServeAppTypes(t *testing.T) {
	s := &Server{index: []byte("<html>"), app: fstest.MapFS{
		"favicon.ico": {Data: []byte("x")}, "manifest.webmanifest": {Data: []byte("{}")}, "favicon.svg": {Data: []byte("<svg/>")},
	}}
	for path, want := range map[string]string{
		"/favicon.ico": "image/x-icon", "/manifest.webmanifest": "application/manifest+json",
		"/favicon.svg": "image/svg+xml", "/fehlt.ico": "text/html; charset=utf-8",
	} {
		w := httptest.NewRecorder()
		s.serveApp(w, httptest.NewRequest("GET", path, nil))
		if got := w.Header().Get("Content-Type"); w.Code != 200 || got != want {
			t.Errorf("%s: %d %q statt %q", path, w.Code, got, want)
		}
	}
}
