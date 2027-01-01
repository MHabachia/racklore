package httpapi

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"strings"
)

// Das schlanke Image hat keine Typliste des Systems, und Go kennt diese Endungen nicht.
var staticTypes = map[string]string{".webmanifest": "application/manifest+json", ".ico": "image/x-icon"}

var inlineScript = regexp.MustCompile(`(?s)<script>(.*?)</script>`)

// buildCSP erlaubt genau die Inline-Skripte, die der Build in die Startseite schreibt.
func buildCSP(index []byte) string {
	scripts := "script-src 'self'"
	for _, m := range inlineScript.FindAllSubmatch(index, -1) {
		sum := sha256.Sum256(m[1])
		scripts += " 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
	}
	return strings.Join([]string{
		"default-src 'none'", scripts, "style-src 'self'", "img-src 'self' data:", "media-src 'self'", "worker-src 'self'", "font-src 'self'",
		"connect-src 'self'", "manifest-src 'self'", "base-uri 'none'", "form-action 'self'", "frame-ancestors 'none'",
	}, "; ")
}

func readIndex(files fs.FS) ([]byte, error) {
	index, err := fs.ReadFile(files, "index.html")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil // Programm ohne Frontend-Build, etwa in Tests
	}
	return index, err
}

// serveApp liefert Dateien des Builds; alle anderen Pfade beantwortet die Startseite,
// weil die Oberfläche ihre Adressen selbst auflöst.
func (s *Server) serveApp(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if info, err := fs.Stat(s.app, name); err == nil && !info.IsDir() && name != "index.html" {
		if strings.HasPrefix(name, "_app/immutable/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		if t := staticTypes[path.Ext(name)]; t != "" {
			w.Header().Set("Content-Type", t)
		}
		http.ServeFileFS(w, r, s.app, name)
		return
	}
	if strings.HasPrefix(name, "_app/") {
		http.NotFound(w, r)
		return
	}
	if s.index == nil {
		http.Error(w, "Dieses Programm wurde ohne Oberfläche gebaut.", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(s.index)
}
