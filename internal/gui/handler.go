package gui

import (
	"crypto/rand"
	"embed"
	"encoding/json"
	"fmt"
	"github.com/zixin947/ajk/internal/appdir"
	"io/fs"
	"mime"
	"net/http"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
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

type Options struct {
	Version, Shell               string
	AllowedOrigins, AllowedHosts []string
}

// platformAPI answers /api/deep and /api/left where a platform has them, and
// passes /api/clean on once nothing of theirs is in its way. nil elsewhere.
var platformAPI func(*api) http.HandlerFunc

// showFile shows something in the file manager of a platform that needs more than a
// command for it. nil elsewhere.
var showFile func(path string) error

func Handler(o Options) http.Handler {
	h, _ := newHandler(o)
	return h
}

func newHandler(o Options) (http.Handler, *api) {
	if o.Shell == "" {
		o.Shell = "web"
	}
	a := &api{opts: o, token: rand.Text(), scan: object{"status": "idle", "phase": "", "found": 0, "current": "", "error": "", "startedAt": "", "finishedAt": ""}}
	a.restore()
	root, _ := fs.Sub(assets, "assets")
	static := http.FileServerFS(root)
	var own http.HandlerFunc
	if platformAPI != nil {
		own = platformAPI(a)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		if !allowed(r.Host) && !slices.Contains(o.AllowedHosts, r.Host) {
			problem(w, 403, "host", "主机不允许")
			return
		}
		if r.URL.Path == "/boot.js" && r.Method == "GET" {
			paths, e := appdir.Resolve()
			if e != nil {
				problem(w, 500, "config", "配置不可读")
				return
			}
			cfg, e := paths.ReadConfig()
			if e != nil {
				problem(w, 500, "config", "配置不可读")
				return
			}
			b, _ := json.Marshal(object{"token": a.token, "lang": cfg.Preferences.Language, "theme": cfg.Preferences.Theme, "platform": runtime.GOOS, "version": o.Version, "shell": o.Shell})
			w.Header().Set("Content-Type", "application/javascript")
			fmt.Fprintf(w, "window.AJK = %s;", b)
			return
		}
		if r.Method == "POST" {
			origin := r.Header.Get("Origin")
			scheme := "http://"
			if r.TLS != nil {
				scheme = "https://"
			}
			if origin == "" || origin == "null" || origin != scheme+r.Host && !slices.Contains(o.AllowedOrigins, origin) || r.Header.Get("X-AJK-Token") != a.token {
				problem(w, 403, "csrf", "来源或令牌无效")
				return
			}
			typ, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if e != nil || typ != "application/json" {
				problem(w, 415, "media", "只接受 JSON")
				return
			}
		} else if r.Method != "GET" {
			problem(w, 405, "method", "方法不允许")
			return
		}
		if own != nil && (strings.HasPrefix(r.URL.Path+"/", "/api/deep/") || strings.HasPrefix(r.URL.Path+"/", "/api/left/") || r.URL.Path == "/api/clean") {
			own(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			a.serve(w, r)
			return
		}
		if r.Method != "GET" {
			problem(w, 404, "missing", "接口不存在")
			return
		}
		static.ServeHTTP(w, r)
	}), a
}
