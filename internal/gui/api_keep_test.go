package gui

import (
	"encoding/json"
	"github.com/zixin947/ajk/internal/agent"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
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

func TestForgetChild(t *testing.T) {
	h := testenv.Home(t)
	a := scanned(h)
	old := a.result
	n := int64(80)
	child := int64(55)
	old.Items[2].Size = scan.Size{Bytes: 100, Freeable: &n}
	old.Items[3].Size = scan.Size{Bytes: 60, Freeable: &child}
	old.TotalBytes = 130
	a.forget(&clean.Plan{Items: []clean.Choice{{Item: old.Items[3], Result: &safety.Result{}}}})
	got := a.result.Items[2].Size
	if got.Bytes != 40 || got.Estimate() != 25 || old.Items[2].Size.Estimate() != 80 || a.result.TotalBytes != 70 || a.result.ReclaimableBytes != 30 {
		t.Fatal(got, a.result.TotalBytes)
	}
	a.result = old
	a.forget(&clean.Plan{Items: []clean.Choice{{Item: old.Items[2], Result: &safety.Result{}}, {Item: old.Items[3], Included: "随 worktree 一起删除"}}})
	if a.result.TotalBytes != 30 || len(a.result.Items) != 3 {
		t.Fatal(a.result)
	}
}

func init() { agent.Register(agent.Plugin{ID: "testtree", HomeRelative: ".testtree"}) }

func TestForgetMatchesRescan(t *testing.T) {
	h := testenv.Home(t)
	root := filepath.Join(h, ".testtree")
	tree := filepath.Join(root, "topic")
	git := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-C", h, "-c", "user.name=Tester", "-c", "user.email=test@example.org"}, args...)...)
		cmd.Env = []string{}
		for _, v := range os.Environ() {
			if !strings.HasPrefix(strings.ToUpper(v), "GIT_") {
				cmd.Env = append(cmd.Env, v)
			}
		}
		cmd.Env = append(cmd.Env, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)
		if b, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("%v %s", e, b)
		}
	}
	git("init", "-b", "main")
	if e := os.WriteFile(filepath.Join(h, "package.json"), []byte("{}"), 0600); e != nil {
		t.Fatal(e)
	}
	git("add", "package.json")
	git("commit", "-m", "base")
	git("worktree", "add", "-b", "topic", tree)
	dist := filepath.Join(tree, "dist")
	if e := os.Mkdir(dist, 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(dist, "a"), []byte("abc"), 0600); e != nil {
		t.Fatal(e)
	}
	paths, e := appdir.Resolve()
	if e != nil {
		t.Fatal(e)
	}
	cfg, e := paths.ReadConfig()
	if e != nil {
		t.Fatal(e)
	}
	run := func() scan.Result { return scan.Run(h, cfg, []string{root}) }
	old := run()
	if len(old.Items) != 2 || old.Items[0].Kind != scan.Worktree {
		t.Fatal(old)
	}
	a := &api{result: &old, scannedAt: now()}
	if e := os.RemoveAll(dist); e != nil {
		t.Fatal(e)
	}
	a.forget(&clean.Plan{Items: []clean.Choice{{Item: old.Items[1], Result: &safety.Result{}}}})
	a.save(paths, cfg)
	b := &api{}
	b.restore()
	fresh := run()
	if len(fresh.Items) != 1 {
		t.Fatal(fresh)
	}
	for _, r := range []*scan.Result{a.result, b.result} {
		if r == nil || len(r.Items) != 1 || r.TotalBytes != fresh.TotalBytes || r.Items[0].Size.Estimate() != fresh.Items[0].Size.Estimate() || r.ReclaimableBytes != fresh.ReclaimableBytes {
			t.Fatal(r, fresh)
		}
	}
}

func TestBranchOnlyPlan(t *testing.T) {
	a := scanned(testenv.Home(t))
	a.result.Branches = []scan.Branch{{ID: "branch", Name: "test/topic", Merged: "yes", Repo: "test"}}
	code, p := post(t, a, "/api/plan", object{"scanId": "S", "branches": []string{"branch"}})
	if code != 200 || len(p["branches"].([]any)) != 1 || len(p["items"].([]any)) != 0 || p["plannedBytes"] != float64(0) {
		t.Fatal(code, p)
	}
	a.stale = true
	if code, _ := post(t, a, "/api/plan", object{"scanId": "S", "branches": []string{"branch"}}); code != 409 {
		t.Fatal(code)
	}
}

func TestAutoSettings(t *testing.T) {
	a := scanned(testenv.Home(t))
	_, s := post(t, a, "/api/state", nil)
	cfg := s["settings"].(object)["autoClean"].(object)
	if cfg["enabled"] != false || cfg["idleDays"] != float64(14) || cfg["intervalDays"] != float64(7) {
		t.Fatal(cfg)
	}
	for _, bad := range []object{{"idleDays": 6}, {"preview": object{}}, {"lastRunAt": "x"}} {
		if code, _ := post(t, a, "/api/settings", object{"autoClean": bad}); code != 400 {
			t.Fatal(code)
		}
	}
	if code, _ := post(t, a, "/api/settings", object{"autoClean": object{"enabled": true}}); code != 200 {
		t.Fatal(code)
	}
}

func TestRecordPlan(t *testing.T) {
	a := scanned(testenv.Home(t))
	for _, k := range []scan.Kind{scan.AgentSession, scan.AgentLog, "agent-storage"} {
		a.result.Items = []scan.Item{{ID: "old", Kind: k, DeleteMode: scan.Trash, DefaultSelected: true, Size: scan.Size{Bytes: 20}}}
		if code, _ := post(t, a, "/api/plan", object{"scanId": "S", "ids": []string{"old"}}); code != 400 {
			t.Error(code)
		}
		a.protect(appdir.Config{})
		i := a.result.Items[0]
		if i.DefaultSelected || i.DeleteMode != scan.ReportOnly || a.result.ReclaimableBytes != 0 {
			t.Fatal(i)
		}
	}
}

func TestForgetStagedWorktree(t *testing.T) {
	a := scanned(testenv.Home(t))
	tree := a.result.Items[2]
	a.result.Inventory = []scan.Occupancy{{Path: filepath.Join(tree.Path, ".verify")}, {Path: tree.Path + "-other"}}
	a.forget(&clean.Plan{Items: []clean.Choice{{Item: tree, Result: &safety.Result{Error: "改回失败", StagingPath: tree.Path + ".probe"}}}})
	if len(a.result.Inventory) != 1 || a.result.Inventory[0].Path != tree.Path+"-other" {
		t.Fatal(a.result.Inventory)
	}
	if len(a.result.Items) != 3 || a.result.TotalBytes != 30 || a.result.ReclaimableBytes != 30 {
		t.Fatal(len(a.result.Items), a.result.TotalBytes, a.result.ReclaimableBytes)
	}
}

func TestWorkspaceReportPlan(t *testing.T) {
	a := scanned(testenv.Home(t))
	for _, state := range []string{"missing-main", "registration-only", "locked"} {
		a.result.Items = []scan.Item{{ID: "stale", Kind: scan.Worktree, WorkspaceState: state, DeleteMode: scan.GitWorktreeRemove, DefaultSelected: true}}
		if code, _ := post(t, a, "/api/plan", object{"scanId": "S", "ids": []string{"stale"}}); code != 400 {
			t.Fatal(state, code)
		}
		a.protect(appdir.Config{})
		if i := a.result.Items[0]; i.DeleteMode != scan.ReportOnly || i.DefaultSelected {
			t.Fatal(i)
		}
	}
}
