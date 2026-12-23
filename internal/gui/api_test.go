package gui

import (
	"encoding/json"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/clean"
	"github.com/zixin947/ajk/internal/testenv"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAPI(t *testing.T) {
	home := testenv.Home(t)
	handler := Handler(Options{Version: "test"})
	const origin = "http://localhost:8080"
	token := ""
	call := func(path string, v object, status int, override ...string) object {
		t.Helper()
		b, _ := json.Marshal(v)
		method := "POST"
		if v == nil {
			method = "GET"
		}
		r := httptest.NewRequest(method, origin+path, strings.NewReader(string(b)))
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-AJK-Token", token)
		if len(override) > 0 {
			if override[0] == "host" {
				r.Host = override[1]
			} else {
				r.Header.Set(override[0], override[1])
			}
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %d %s", path, w.Code, w.Body.String())
		}
		s := strings.TrimSuffix(strings.TrimPrefix(w.Body.String(), "window.AJK = "), ";")
		var out object
		if json.Unmarshal([]byte(s), &out) != nil {
			t.Fatal(s)
		}
		return out
	}
	call("/api/scan", object{}, 403)
	token = call("/boot.js", nil, 200)["token"].(string)
	call("/api/scan", object{}, 403, "Origin", "https://example.org")
	call("/api/scan", object{}, 403, "Origin", "")
	call("/api/scan", object{}, 403, "host", "example.org")
	call("/api/scan", object{}, 415, "Content-Type", "text/plain")
	root := filepath.Join(home, "repo")
	dist := filepath.Join(root, "dist")
	if e := os.MkdirAll(dist, 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(root, "package.json"), []byte("{}"), 0600); e != nil {
		t.Fatal(e)
	}
	call("/api/settings", object{"theme": "bad"}, 400)
	call("/api/settings", object{"theme": "dark", "language": "en"}, 200)
	call("/api/roots", object{"action": "add", "path": root}, 200)
	for _, action := range []string{"add", "remove"} {
		call("/api/protect", object{"action": action, "path": root}, 200)
	}
	call("/api/reveal", object{"id": root}, 404)
	call("/api/undo", object{}, 400)
	call("/api/clean", object{}, 409)
	wait := func(key string) {
		t.Helper()
		deadline := time.Now().Add(30 * time.Second)
		for time.Now().Before(deadline) {
			s := call("/api/progress", nil, 200)[key].(object)
			if s["status"] == "done" {
				return
			}
			if s["status"] == "error" {
				t.Fatal(s)
			}
			time.Sleep(time.Millisecond * 25)
		}
		t.Fatal("timeout")
	}
	call("/api/scan", object{}, 200)
	wait("scan")
	result := call("/api/state", nil, 200)["result"].(object)
	id := result["items"].([]any)[0].(object)["id"]
	q := object{"scanId": result["scanId"], "ids": []any{id}}
	plan := call("/api/plan", q, 200)
	if plan["planned"] != float64(1) {
		t.Fatal(plan)
	}
	if _, e := os.Stat(dist); e != nil {
		t.Fatal(e)
	}
	body := object{"planId": plan["planId"]}
	paths, err := appdir.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	release, err := clean.Lock(paths)
	if err != nil {
		t.Fatal(err)
	}
	busy := call("/api/clean", body, 409)
	release()
	if busy["code"] != "busy" {
		t.Fatal(busy)
	}
	call("/api/clean", body, 200)
	wait("run")
	call("/api/clean", body, 409)
	if _, e := os.Stat(dist); !os.IsNotExist(e) {
		t.Fatal(e)
	}
	run := call("/api/state", nil, 200)["run"].(object)
	call("/api/history/detail", object{"runId": run["runId"]}, 200)
}
