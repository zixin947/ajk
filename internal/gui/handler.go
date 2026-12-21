package gui

import (
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"
	"regexp"
	"strconv"
)

//go:embed assets
var assets embed.FS

var localHost = regexp.MustCompile(`^(?:localhost|127\.0\.0\.1|\[::1\])(?::([0-9]+))?$`)

func allowed(host string) bool {
	match := localHost.FindStringSubmatch(host)
	if match == nil {
		return false
	}
	if match[1] == "" {
		return true
	}
	_, err := strconv.ParseUint(match[1], 10, 16)
	return err == nil
}

func Handler(version string) http.Handler {
	root, err := fs.Sub(assets, "assets")
	if err != nil {
		panic(err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(root))
	// Future POST endpoints must also verify a random CSRF token.
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"version": version})
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !allowed(r.Host) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		mux.ServeHTTP(w, r)
	})
}
