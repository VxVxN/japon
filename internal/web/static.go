package web

import (
	"embed"
	"io/fs"
	"net/http"
)

// staticFS carries the web UI assets shipped inside the binary.
//
//go:embed all:static
var staticFS embed.FS

// Static returns the embedded asset tree rooted at the "static" directory.
func Static() fs.FS {
	sub, err := fs.Sub(staticFS, "static")
	if err != nil {
		panic("web: embedded assets missing: " + err.Error())
	}
	return sub
}

// ServeIndex answers GET / with the embedded index.html and lets the page
// pull its css/js from /static/.
func ServeIndex(w http.ResponseWriter, r *http.Request) {
	data, err := fs.ReadFile(Static(), "index.html")
	if err != nil {
		http.Error(w, "index.html not embedded", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(data)
}

// StaticHandler serves the embedded assets under the given URL prefix
// (e.g. "/static/").
//
// Assets are compiled into the binary and only change on redeploy, so they
// must be served with no-cache validators: without them browsers reuse a
// stale style.css/app.js after an update (users kept seeing the old layout
// that pushed long phrases outside their cards even though the fix was in
// the running binary).
func StaticHandler(prefix string) http.Handler {
	inner := http.StripPrefix(prefix, http.FileServer(http.FS(Static())))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		inner.ServeHTTP(w, r)
	})
}
