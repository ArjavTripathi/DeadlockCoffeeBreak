package api

import (
	"net/http"
	"os"
	"path"
	"strings"
)

// website serves the built frontend. Page addresses such as /leaderboard only
// exist in the browser's router, so they all get index.html.
func website(dir string) http.Handler {
	root := os.DirFS(dir)
	files := http.FileServerFS(root)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/auth/") {
			http.NotFound(w, r)
			return
		}
		if path.Ext(r.URL.Path) == "" {
			http.ServeFileFS(w, r, root, "index.html")
			return
		}
		files.ServeHTTP(w, r)
	})
}
