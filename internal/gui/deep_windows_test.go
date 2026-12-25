package gui

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/clean"
	"github.com/zixin947/ajk/internal/dupes"
	"github.com/zixin947/ajk/internal/testenv"
)

// twins makes a folder that holds one recording twice, the second one later.
func twins(t *testing.T, root string) (first, second string) {
	t.Helper()
	b := make([]byte, 11<<20)
	rand.Read(b)
	first, second = filepath.Join(root, "original", "a.mp4"), filepath.Join(root, "a.mp4")
	if err := os.MkdirAll(filepath.Dir(first), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(first, b, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(second, b, 0600); err != nil {
		t.Fatal(err)
	}
	return first, second
}

func quoted(s string) string { b, _ := json.Marshal(s); return string(b) }

func picksOf(id string) []dupes.Pick { return []dupes.Pick{{ID: id, Side: "path"}} }

func TestWindowsDeepCheck(t *testing.T) {
	testenv.Home(t)
	root := filepath.Join(t.TempDir(), "p")
	first, second := twins(t, root)
	h, a := newHandler(Options{Version: "test"})
	ask := func(method, path, body string, want int) map[string]any {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Host = "localhost"
		r.Header.Set("Origin", "http://localhost")
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-AJK-Token", a.token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: %d, want %d: %s", path, body, w.Code, want, w.Body)
		}
		var v map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	wait := func() map[string]any {
		t.Helper()
		for range 400 {
			if v := ask("GET", "/api/deep", "", 200); v["status"] != "reading" && v["status"] != "cleaning" {
				return v
			}
			time.Sleep(25 * time.Millisecond)
		}
		t.Fatal("never done")
		return nil
	}
	start := func() map[string]any {
		t.Helper()
		ask("POST", "/api/deep/start", `{"path":`+quoted(root)+`}`, 200)
		return wait()
	}

	// Only this page may ask.
	r := httptest.NewRequest("POST", "/api/deep/start", strings.NewReader(`{"path":`+quoted(root)+`}`))
	r.Host = "localhost"
	w := httptest.NewRecorder()
	if h.ServeHTTP(w, r); w.Code != http.StatusForbidden {
		t.Fatal("without a token:", w.Code)
	}
	if v := ask("GET", "/api/deep", "", 200); v["status"] != "idle" {
		t.Fatal(v)
	}
	ask("POST", "/api/deep/start", `{"path":"p"}`, 400)
	ask("POST", "/api/deep/start", `{"path":`+quoted(root+`\..\p`)+`}`, 400)
	ask("POST", "/api/deep/other", `{}`, 404)
	ask("POST", "/api/deep/start", `{"path":"C:\\Windows"}`, 200)
	if v := wait(); v["status"] != "error" || v["error"] == "" {
		t.Fatal("a system folder:", v)
	}

	v := start()
	units, _ := v["units"].([]any)
	if v["status"] != "done" || len(units) != 1 {
		t.Fatal(v)
	}
	u := units[0].(map[string]any)
	if u["gone"] != "" || u["error"] != "" || u["bytes"] != float64(11<<20) {
		t.Fatal(u)
	}
	id, unit := v["id"].(string), u["id"].(string)
	pick := func(check, unit, side string) string {
		return `{"id":` + quoted(check) + `,"picks":[{"id":` + quoted(unit) + `,"side":` + quoted(side) + `}]}`
	}
	ask("POST", "/api/deep/clean", `{"id":`+quoted(id)+`,"picks":[]}`, 400)
	ask("POST", "/api/deep/clean", pick("old", unit, "path"), 409)
	ask("POST", "/api/deep/clean", pick(id, "unknown", "path"), 409)
	ask("POST", "/api/deep/clean", pick(id, unit, "both"), 409)

	paths, _ := deepOptions()
	release, err := clean.Lock(paths.Paths)
	if err != nil {
		t.Fatal(err)
	}
	ask("POST", "/api/deep/clean", pick(id, unit, "path"), 409)
	release()

	// What stays has changed since, so nothing goes.
	stays := first
	if u["path"] == first {
		stays = second
	}
	f, err := os.OpenFile(stays, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteAt([]byte("changed"), 5); err != nil {
		t.Fatal(err)
	}
	f.Close()
	ask("POST", "/api/deep/clean", pick(id, unit, "path"), 200)
	v = wait()
	u = v["units"].([]any)[0].(map[string]any)
	if run := v["run"].(map[string]any); run["done"] != 1.0 || run["failed"] != 1.0 || run["bytes"] != 0.0 || u["gone"] != "" || u["error"] == "" {
		t.Fatal(v)
	}
	for _, p := range []string{first, second} {
		if _, err := os.Stat(p); err != nil {
			t.Fatal("lost", err)
		}
	}
	if a.cleaning.Load() {
		t.Fatal("still counts as cleaning")
	}

	// A new check forgets the old one, and one that was cancelled shows nothing.
	if v := start(); v["id"] == id || len(v["units"].([]any)) != 0 {
		t.Fatal(v)
	}
	ask("POST", "/api/deep/start", `{"path":`+quoted(root)+`}`, 200)
	if v := ask("POST", "/api/deep/cancel", `{}`, 200); v["status"] != "idle" && v["status"] != "done" {
		t.Fatal(v)
	}
	time.Sleep(200 * time.Millisecond)
	if v := ask("GET", "/api/deep", "", 200); v["status"] == "reading" {
		t.Fatal(v)
	}
}

// The real recycle bin is only used where the machine is thrown away.
func TestWindowsDeepClean(t *testing.T) {
	if os.Getenv("GITHUB_ACTIONS") != "true" {
		t.Skip("real shell integration runs in CI only")
	}
	testenv.Home(t)
	root := filepath.Join(t.TempDir(), "p")
	twins(t, root)
	_, a := newHandler(Options{Version: "test"})
	d := &deep{a: a, view: deepView{Status: "idle"}}
	wait := func() deepView {
		for range 400 {
			d.mu.Lock()
			v := d.snapshot()
			d.mu.Unlock()
			if v.Status != "reading" && v.Status != "cleaning" {
				return v
			}
			time.Sleep(25 * time.Millisecond)
		}
		t.Fatal("never done")
		return deepView{}
	}
	if code, _, msg := d.start(root); code != 0 {
		t.Fatal(msg)
	}
	v := wait()
	if len(v.Units) != 1 {
		t.Fatalf("%+v", v)
	}
	u := v.Units[0]
	if code, _, msg := d.clean(v.ID, picksOf(u.ID)); code != 0 {
		t.Fatal(msg)
	}
	v = wait()
	if v.Units[0].Gone != "path" || v.Units[0].Warning != "" || v.Run.Bytes != 11<<20 {
		t.Fatalf("%+v %+v", v.Units[0], v.Run)
	}
	if _, err := os.Stat(u.Path); !os.IsNotExist(err) {
		t.Fatal("still there")
	}
	if _, err := os.Stat(u.Keep); err != nil {
		t.Fatal("lost", err)
	}
	if code, _, _ := d.clean(v.ID, picksOf(u.ID)); code != 409 {
		t.Fatal("cleaned twice")
	}
}
