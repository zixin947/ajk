package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/clean"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

func post(t *testing.T, a *api, path string, body object) (int, object) {
	t.Helper()
	raw, _ := json.Marshal(body)
	method := "POST"
	if body == nil {
		method = "GET"
	}
	w := httptest.NewRecorder()
	a.serve(w, httptest.NewRequest(method, path, strings.NewReader(string(raw))))
	var out object
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(w.Body.String())
	}
	return w.Code, out
}

func scanned(home string) *api {
	item := func(id, path string, kind scan.Kind) scan.Item {
		return scan.Item{ID: id, Path: filepath.Join(home, path), Kind: kind, DefaultSelected: kind != scan.Worktree, Size: scan.Size{Bytes: 10, Status: "complete"}, Project: scan.Project{Root: filepath.Join(home, "app"), Name: "app"}}
	}
	return &api{scan: object{"status": "done"}, scanID: "S", result: &scan.Result{Items: []scan.Item{
		item("a", "app/node_modules", scan.Dependency), item("b", "app/dist", scan.Build),
		item("w", "tree/app", scan.Worktree), item("in", "tree/app/dist", scan.Build), item("beside", "tree/app2/dist", scan.Build),
	}}}
}

func ids(a *api) string {
	var out []string
	for _, i := range a.result.Items {
		out = append(out, i.ID)
	}
	return strings.Join(out, ",")
}

func TestLookChangeKeepsScan(t *testing.T) {
	home := testenv.Home(t)
	a := scanned(home)
	for _, body := range []object{{"theme": "dark"}, {"language": "en"}, {"reminder": object{"enabled": false, "intervalHours": 6, "thresholdBytes": 5}}} {
		if code, out := post(t, a, "/api/settings", body); code != 200 || out["result"] == nil {
			t.Fatal(body, code, out)
		}
	}
	if code, out := post(t, a, "/api/settings", object{"agents": []object{{"id": "codex", "enabled": false}}}); code == 200 && out["result"] != nil {
		t.Fatal("an agent switched off must be scanned again")
	}
}

func TestQuietWhileBusy(t *testing.T) {
	home := testenv.Home(t)
	a := scanned(home)
	a.scan["status"] = "running"
	if code, _ := post(t, a, "/api/settings", object{"theme": "dark"}); code != 200 {
		t.Fatal(code)
	}
	for _, path := range []string{"/api/scan", "/api/plan", "/api/clean", "/api/undo", "/api/roots"} {
		if code, out := post(t, a, path, object{"runId": "x"}); code != http.StatusConflict || out["code"] != "busy" {
			t.Fatal(path, code, out)
		}
	}
}

func TestProtectMarksTheList(t *testing.T) {
	home := testenv.Home(t)
	a := scanned(home)
	target := filepath.Join(home, "app", "dist")
	if err := os.MkdirAll(target, 0700); err != nil {
		t.Fatal(err)
	}
	real, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	for n := range a.result.Items {
		rel, _ := filepath.Rel(home, a.result.Items[n].Path)
		a.result.Items[n].Path = filepath.Join(real, rel)
	}
	if code, out := post(t, a, "/api/protect", object{"action": "add", "path": target}); code != 200 {
		t.Fatal(code, out)
	}
	for _, i := range a.result.Items {
		if want := i.ID == "b"; (i.Protected == "白名单") != want || i.DefaultSelected && want {
			t.Fatal(i.ID, i.Protected, i.DefaultSelected)
		}
	}
}

func TestRunKeepsTheRest(t *testing.T) {
	a := scanned(testenv.Home(t))
	done, failed := &safety.Result{}, &safety.Result{Error: "正被占用"}
	a.forget(&clean.Plan{Items: []clean.Choice{{Item: a.result.Items[0], Result: failed}, {Item: a.result.Items[2], Result: done}}})
	if got := ids(a); got != "a,b,beside" {
		t.Fatal(got)
	}
}

func TestDamagedHistoryIsNotFatal(t *testing.T) {
	home := testenv.Home(t)
	paths, err := appdir.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(paths.HistoryFile()), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.HistoryFile(), []byte("not json\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if code, out := post(t, scanned(home), "/api/state", nil); code != 200 || out["historyError"] == "" || out["result"] == nil {
		t.Fatal(code, out)
	}
}

func TestModuleTypes(t *testing.T) {
	testenv.Home(t)
	h := Handler(Options{Version: "test"})
	for path, want := range map[string]string{"/js/main.js": "text/javascript", "/css/app.css": "text/css", "/logo.svg": "image/svg+xml", "/": "text/html"} {
		r := httptest.NewRequest("GET", path, nil)
		r.Host = "localhost"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), want) {
			t.Error(path, w.Code, w.Header().Get("Content-Type"))
		}
	}
}

// slow stands for the webview, which takes a reply on a thread that may be
// waiting for the backend at that moment.
type slow struct {
	*httptest.ResponseRecorder
	a    *api
	free bool
}

func (s *slow) Write(p []byte) (int, error) {
	if s.a.mu.TryLock() {
		s.free = true
		s.a.mu.Unlock()
	}
	return s.ResponseRecorder.Write(p)
}

func TestReplyIsWrittenOutsideTheLock(t *testing.T) {
	a := scanned(testenv.Home(t))
	for _, path := range []string{"/api/state", "/api/progress"} {
		w := &slow{ResponseRecorder: httptest.NewRecorder(), a: a}
		a.serve(w, httptest.NewRequest("GET", path, nil))
		if !w.free || w.Code != 200 {
			t.Fatal(path, w.free, w.Code)
		}
	}
}
