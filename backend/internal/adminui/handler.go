package adminui

import (
	"embed"
	"io"
	"io/fs"
	"net/http"
)

//go:embed admin.html admin.css admin.js
var assets embed.FS

func New() http.Handler {
	files, err := fs.Sub(assets, ".")
	if err != nil {
		panic(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /admin", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		serveAsset(w, files, "admin.html")
	})
	mux.HandleFunc("GET /admin.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		serveAsset(w, files, "admin.css")
	})
	mux.HandleFunc("GET /admin.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		serveAsset(w, files, "admin.js")
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		mux.ServeHTTP(w, r)
	})
}

func serveAsset(w http.ResponseWriter, assets fs.FS, name string) {
	file, err := assets.Open(name)
	if err != nil {
		http.Error(w, "asset not found", http.StatusNotFound)
		return
	}
	defer file.Close()
	content, err := io.ReadAll(file)
	if err != nil {
		http.Error(w, "asset unavailable", http.StatusInternalServerError)
		return
	}
	_, _ = w.Write(content)
}
