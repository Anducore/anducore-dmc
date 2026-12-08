package httpapi

import (
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

func withWebUI(apiHandler http.Handler, webRoot string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
			apiHandler.ServeHTTP(w, r)
			return
		}
		serveWebUI(w, r, webRoot)
	})
}

func serveWebUI(w http.ResponseWriter, r *http.Request, webRoot string) {
	if webRoot == "" {
		http.Error(w, "interface web não configurada", http.StatusServiceUnavailable)
		return
	}
	cleanPath := path.Clean("/" + r.URL.Path)
	candidate := filepath.Join(webRoot, filepath.FromSlash(strings.TrimPrefix(cleanPath, "/")))
	if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
		http.ServeFile(w, r, candidate)
		return
	}
	index := filepath.Join(webRoot, "index.html")
	if _, err := os.Stat(index); err != nil {
		http.Error(w, "interface web não encontrada", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, index)
}
