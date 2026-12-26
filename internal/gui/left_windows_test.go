package gui

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/agent"
	"github.com/zixin947/ajk/internal/dupes"
	"github.com/zixin947/ajk/internal/testenv"
)

func init() {
	cwd := func(line []byte) (string, error) {
		var r struct{ Cwd string }
		err := json.Unmarshal(line, &r)
		return r.Cwd, err
	}
	agent.Register(agent.Plugin{ID: "claudecode", Private: []string{".claude"}, Records: []agent.Record{{Dir: ".claude/projects", Pattern: `^[^/]+/` + agent.UUID + `\.jsonl$`, Cwd: cwd}}, ProjectRoots: agent.Sessions(".claude/projects", "", 2, cwd)})
}

func TestWindowsLeftovers(t *testing.T) {
	root := testenv.Left(t, testenv.Home(t))
	zip := filepath.Join(root, `temp\sdk.zip`)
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
	wait := func(path string) map[string]any {
		t.Helper()
		for range 800 {
			v := ask("GET", path, "", 200)
			state := v
			if s, ok := v["scan"].(map[string]any); ok {
				state = s
			}
			if s := state["status"]; s != "reading" && s != "cleaning" && s != "running" {
				return v
			}
			time.Sleep(25 * time.Millisecond)
		}
		t.Fatal("never done")
		return nil
	}
	if v := ask("GET", "/api/left", "", 200); v["status"] != "idle" {
		t.Fatal("before a scan:", v)
	}
	ask("POST", "/api/scan", "{}", 200)
	wait("/api/progress")
	if v := ask("GET", "/api/left", "", 200); v["status"] != "reading" && v["status"] != "done" {
		t.Fatal(v)
	}
	v := wait("/api/left")
	units, _ := v["units"].([]any)
	if v["status"] != "done" || len(units) != 1 {
		t.Fatal(v)
	}
	u := units[0].(map[string]any)
	if u["why"] != "left" || u["path"] != filepath.Dir(zip) || u["root"] != root || u["bytes"] != 40e6 || u["gone"] != "" || len(u["signs"].([]any)) < 2 {
		t.Fatal(u)
	}
	id := v["id"].(string)
	if v := ask("GET", "/api/left", "", 200); v["id"] != id || v["status"] != "done" {
		t.Fatal("the same scan is looked at twice:", v)
	}
	pick := func(id, unit string) string {
		return `{"id":` + quoted(id) + `,"picks":[{"id":` + quoted(unit) + `,"side":"path"}]}`
	}
	unit := u["id"].(string)
	ask("POST", "/api/left/clean", `{"id":`+quoted(id)+`,"picks":[]}`, 400)
	ask("POST", "/api/left/clean", pick("old", unit), 409)
	ask("POST", "/api/left/clean", pick(id, "unknown"), 409)
	ask("POST", "/api/left/clean", strings.Replace(pick(id, unit), `"path"`, `"keep"`, 1), 409)
	ask("POST", "/api/left/start", `{}`, 404)
	ask("POST", "/api/left/clean", `{`, 400)

	// Somebody used it since, so it is left alone.
	f, err := os.OpenFile(zip, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteAt([]byte("changed"), 5)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	ask("POST", "/api/left/clean", pick(id, unit), 200)
	v = wait("/api/left")
	u = v["units"].([]any)[0].(map[string]any)
	if u["gone"] != "" || u["error"] != "检查后有改动" || v["run"].(map[string]any)["failed"] != 1.0 {
		t.Fatal(v)
	}
	if _, err := os.Stat(zip); err != nil {
		t.Fatal("lost", err)
	}

	// The next scan is looked at anew, and now it is in use.
	ask("POST", "/api/scan", "{}", 200)
	wait("/api/progress")
	if v := wait("/api/left"); v["id"] == id || v["status"] != "done" || len(v["units"].([]any)) != 0 {
		t.Fatal(v)
	}
	// An error stays until the user asks for another look.
	_, l := lists(a)
	id = ""
	for n, c := range []struct {
		before string
		again  bool
		anew   bool
	}{{"idle", false, true}, {"done", true, false}, {"error", false, false}, {"error", true, true}, {"cleaning", true, false}} {
		l.mu.Lock()
		l.view.Status = c.before
		l.mu.Unlock()
		l.follow(c.again)
		l.mu.Lock()
		anew := l.view.ID != id
		id = l.view.ID
		l.mu.Unlock()
		if anew != c.anew {
			t.Fatal(n, c, anew)
		}
		for range 800 {
			l.mu.Lock()
			reading := l.view.Status == "reading"
			l.mu.Unlock()
			if !reading {
				break
			}
			time.Sleep(25 * time.Millisecond)
		}
	}
	ask("GET", "/api/left?again", "", 200)
	// What a list from an earlier day says is not worth a look.
	before := ask("GET", "/api/left", "", 200)["id"]
	a.mu.Lock()
	a.stale, a.scanID = true, "earlier"
	a.mu.Unlock()
	if v := ask("GET", "/api/left", "", 200); v["id"] != before || v["status"] != "done" {
		t.Fatal(v)
	}
}

// What one list dealt with is gone from the other, and what was to stay instead
// is not offered there either.
func TestWindowsListsTellEachOther(t *testing.T) {
	testenv.Home(t)
	unit := func(id, path, keep string) *dupes.Unit { return &dupes.Unit{ID: id, Path: path, Keep: keep} }
	report := func() *dupes.Report {
		return &dupes.Report{Units: []*dupes.Unit{
			unit("gone", `J:\p\temp\A`, ""),
			unit("inside", `J:\p\temp\a\in`, ""),
			unit("holds", `J:\p\temp`, ""),
			unit("relies", `J:\p\x`, `J:\p\temp\a\x`),
			unit("stays", `J:\p\first`, ""),
			unit("beside", `J:\p\temp\ab`, ""),
			unit("shares", `J:\p\y`, `J:\p\first`),
		}}
	}
	ids := func(d *deep) (list []string) {
		for _, u := range d.view.Units {
			list = append(list, u.ID)
		}
		if len(list) != len(d.report.Units) {
			t.Errorf("shows %q and has %d", list, len(d.report.Units))
		}
		return list
	}
	d := &deep{}
	d.show(report())
	if got := ids(d); len(got) != 7 {
		t.Fatal(got)
	}
	d.view.Units[5].Error = "kept"
	d.forget([]string{`j:\p\temp\a`}, []string{`J:\p\first`})
	if got := ids(d); !slices.Equal(got, []string{"beside", "shares"}) || d.view.Units[0].Error != "kept" {
		t.Error(got, d.view.Units)
	}
	// Told while a look was on its way.
	d.went, d.view.Units = nil, nil
	d.show(report())
	if got := ids(d); !slices.Equal(got, []string{"gone", "inside", "holds", "relies", "beside", "shares"}) {
		t.Error(got)
	}
	// Both ways.
	one, two := lists(nil)
	one.show(report())
	two.show(report())
	one.other.forget([]string{`J:\p\temp`}, nil)
	two.other.forget([]string{`J:\p\y`}, []string{`J:\p\first`})
	if a, b := ids(one), ids(&two.deep); !slices.Equal(a, []string{"gone", "inside", "holds", "relies", "beside"}) || !slices.Equal(b, []string{"stays", "shares"}) {
		t.Error(a, b)
	}
	// Told before there is a list.
	early := &deep{}
	early.forget([]string{`J:\p`}, nil)
	early.show(report())
	if got := ids(early); len(got) != 0 {
		t.Error(got)
	}
}
