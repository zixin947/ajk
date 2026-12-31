package gui

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/clean"
	"github.com/zixin947/ajk/internal/dupes"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"github.com/zixin947/ajk/internal/trash"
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

	paths, _ := dupes.Settings()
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

// What was deleted for good is gone from the list, and nobody is told that it is
// in the bin.
func TestWindowsDeepNote(t *testing.T) {
	why := trash.ErrDestroyed.Error()
	for _, c := range []struct {
		res  safety.Result
		gone bool
		unit deepUnit
		run  deepRun
	}{
		{safety.Result{Mode: scan.Trash, Bytes: 5}, true, deepUnit{Gone: "keep"}, deepRun{Done: 1, Bytes: 5}},
		{safety.Result{Mode: scan.Trash, Error: "x"}, false, deepUnit{Error: "x"}, deepRun{Done: 1, Failed: 1}},
		{safety.Result{Mode: scan.Permanent, Bytes: 5, Error: why}, true, deepUnit{Gone: "keep", Warning: why}, deepRun{Done: 1, Failed: 1}},
		{safety.Result{Mode: "unknown", Bytes: 5, Error: "?"}, true, deepUnit{Gone: "keep", Warning: "?", Unsure: true}, deepRun{Done: 1, Failed: 1}},
	} {
		unit, run := deepUnit{Error: "from an earlier try"}, deepRun{}
		if gone := unit.note(&run, "keep", c.res); gone != c.gone || unit != c.unit || run != c.run {
			t.Errorf("%+v: %v %+v %+v", c.res, gone, unit, run)
		}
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
	d, _ := lists(a)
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

// A place is shown in Explorer when it is on the list and still there, and no
// other one is.
func TestWindowsReveal(t *testing.T) {
	testenv.Home(t)
	root := t.TempDir()
	first, second := twins(t, root)
	big, gone := filepath.Join(root, "big"), filepath.Join(root, "gone")
	if err := os.Mkdir(big, 0700); err != nil {
		t.Fatal(err)
	}
	h, a := newHandler(Options{Version: "test"})
	d, l := lists(a)
	var shown []string
	was := showFile
	showFile = func(path string) error { shown = append(shown, path); return nil }
	defer func() { showFile = was }()
	d.view.Units = []deepUnit{{Unit: &dupes.Unit{ID: "1", Path: second, Keep: first}}, {Unit: &dupes.Unit{ID: "2", Path: gone}}}
	d.view.Places = []dupes.Place{{Path: big}}
	l.view.Units = d.view.Units[:1]
	for _, c := range []struct {
		do   http.HandlerFunc
		path string
		body string
		want int
	}{
		{d.serve, "/api/deep/reveal", second, 200},
		{d.serve, "/api/deep/reveal", first, 200},
		{d.serve, "/api/deep/reveal", big, 200},
		{l.serve, "/api/left/reveal", second, 200},
		{l.serve, "/api/left/reveal", first, 200},
		{d.serve, "/api/deep/reveal", gone, 404},
		{l.serve, "/api/left/reveal", big, 409},
		{d.serve, "/api/deep/reveal", root, 409},
		{d.serve, "/api/deep/reveal", "", 409},
		{d.serve, "/api/deep/reveal", `C:\Windows\System32\cmd.exe`, 409},
	} {
		w := httptest.NewRecorder()
		c.do(w, httptest.NewRequest("POST", c.path, strings.NewReader(`{"path":`+quoted(c.body)+`}`)))
		if w.Code != c.want {
			t.Errorf("%s %q: %d, want %d: %s", c.path, c.body, w.Code, c.want, w.Body)
		}
	}
	if want := []string{second, first, big, second, first}; !slices.Equal(shown, want) {
		t.Errorf("shown %q", shown)
	}
	// The rows of the scan go the same way.
	shown = nil
	showFile = func(path string) error {
		if shown = append(shown, path); !a.mu.TryLock() {
			t.Error("nothing else can be asked for until Explorer is there")
		} else {
			a.mu.Unlock()
		}
		return nil
	}
	a.result = &scan.Result{Items: []scan.Item{{ID: "here", Path: first}, {ID: "gone", Path: gone}}}
	ask := func(id string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/api/reveal", strings.NewReader(`{"id":`+quoted(id)+`}`))
		r.Host = "localhost"
		r.Header.Set("Origin", "http://localhost")
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-AJK-Token", a.token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	for id, want := range map[string]int{"here": 200, "gone": 404, "other": 404} {
		if w := ask(id); w.Code != want {
			t.Errorf("%s: %d, want %d: %s", id, w.Code, want, w.Body)
		}
	}
	if !slices.Equal(shown, []string{first}) {
		t.Errorf("shown %q", shown)
	}
	showFile = func(string) error { return os.ErrPermission }
	if w := ask("here"); w.Code != 500 {
		t.Error("no word of a failure:", w.Code)
	}
	if code, _, _ := d.reveal(first); code != 500 {
		t.Error("no word of a failure:", code)
	}
}

// What the user wants kept for good is not on the list of a page that is opened
// anew either. What went is, as the page counts it.
func TestWindowsLeftProtected(t *testing.T) {
	testenv.Home(t)
	paths, err := appdir.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	_, a := newHandler(Options{Version: "test"})
	_, l := lists(a)
	for _, name := range []string{"kept", "other", "went"} {
		l.view.Units = append(l.view.Units, deepUnit{Unit: &dupes.Unit{ID: name, Path: filepath.Join(root, name, "takes")}})
	}
	l.view.Units[2].Gone = "path"
	list := func() (out []string) {
		w := httptest.NewRecorder()
		l.serve(w, httptest.NewRequest("GET", "/api/left", nil))
		var v deepView
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		for _, u := range v.Units {
			out = append(out, u.ID)
		}
		return out
	}
	if got := list(); len(got) != 3 {
		t.Fatal(got)
	}
	cfg := appdir.Config{Protect: appdir.Protection{Paths: []string{filepath.Join(root, "kept"), filepath.Join(root, "went")}}}
	if err := paths.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if got := list(); !slices.Equal(got, []string{"other", "went"}) {
		t.Errorf("%q", got)
	}
	// Its list is that of a scan.
	w := httptest.NewRecorder()
	l.serve(w, httptest.NewRequest("POST", "/api/left/reveal", strings.NewReader(`{"path":`+quoted(root)+`}`)))
	if w.Code != 409 || !strings.Contains(w.Body.String(), "请重新扫描") {
		t.Error(w.Code, w.Body)
	}
}
