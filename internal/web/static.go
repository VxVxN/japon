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
func StaticHandler(prefix string) http.Handler {
	return http.StripPrefix(prefix, http.FileServer(http.FS(Static())))
}
