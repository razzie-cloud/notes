package web

import (
	"io/fs"
	"net/http"
	"strings"
)

func ServeStatic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	if r.URL.Path == "/static/diagram-render.html" {
		// Only this opaque document accepts generated inline styles. It cannot
		// access cookies/storage, fetch data, submit forms, or navigate its parent.
		w.Header().Set("Content-Security-Policy", "sandbox allow-scripts; default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'none'; connect-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'self'")
	}
	name := strings.TrimPrefix(r.URL.Path, "/static/")
	if !fs.ValidPath(name) {
		http.NotFound(w, r)
		return
	}
	info, err := fs.Stat(Static, name)
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	if r.Header.Get("Range") == "" && r.URL.RawQuery == "" && !r.URL.ForceQuery {
		w.Header().Set("Cache-Control", "public, max-age=60, s-maxage=300")
	}
	http.ServeFileFS(w, r, Static, name)
}
