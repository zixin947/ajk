package gui

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/zixin947/ajk/internal/agent"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/clean"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func init() {
	agent.Register(agent.Plugin{ID: "fixture", BranchPrefix: "fixture/", Records: []agent.Record{{Dir: "sessions", Pattern: "^(new|group[0-9]+)$", Cwd: func(b []byte) (string, error) { return string(b), nil }}}})
}
func mustV(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func repoGit(t *testing.T, d string, args ...string) {
	c := exec.Command("git", append([]string{"-C", d, "-c", "user.name=test", "-c", "user.email=test@example.org"}, args...)...)
	c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_DATE=2000-01-01T00:00:00Z", "GIT_COMMITTER_DATE=2000-01-01T00:00:00Z")
	if b, e := c.CombinedOutput(); e != nil {
		t.Fatal(e, string(b))
	}
}
func cachedV(t *testing.T) (*api, string, object) {
	testenv.AgedDirectories(t, &scan.OutputDirectoryTime)
	h, e := filepath.EvalSymlinks(testenv.Home(t))
	mustV(t, e)
	d := filepath.Join(h, "code/demo")
	old := time.Now().Add(-720 * time.Hour)
	for _, name := range []string{"package.json", "package-lock.json", "node_modules/a/b/c"} {
		p := filepath.Join(d, name)
		mustV(t, os.MkdirAll(filepath.Dir(p), 0700))
		mustV(t, os.WriteFile(p, []byte("{}"), 0600))
	}
	mustV(t, os.WriteFile(filepath.Join(d, "node_modules/a/package.json"), []byte(`{"name":"a","version":"1"}`), 0600))
	mustV(t, filepath.Walk(d, func(p string, _ os.FileInfo, e error) error {
		if e != nil {
			return e
		}
		return os.Chtimes(p, old, old)
	}))
	paths, e := appdir.Resolve()
	mustV(t, e)
	cfg, e := paths.ReadConfig()
	mustV(t, e)
	testenv.Remember(t, "fixture", d)
	r := scan.Run(h, cfg, nil)
	if len(r.Items) != 1 || !r.Items[0].DefaultSelected {
		t.Fatal(r)
	}
	a := api{result: &r, scannedAt: now()}
	a.save(paths, cfg)
	_, b := newHandler(Options{})
	return b, d, object{"scanId": b.scanID, "ids": []string{r.Items[0].ID}}
}
func TestRecheck(t *testing.T) {
	for _, op := range []string{"same", "source", "commit", "session", "deep", "gone", "link", "tracked", "manifest", "lock", "allow", "busy", "outside", "documents", "type", "id", "roots", "old", "manual"} {
		t.Run(op, func(t *testing.T) {
			a, d, q := cachedV(t)
			dir := filepath.Join(d, "node_modules")
			i := &a.result.Items[0]
			h := filepath.Dir(filepath.Dir(d))
			switch op {
			case "old":
				a.stale = false
				a.scannedAt = time.Now().Add(-11 * time.Minute).Format(time.RFC3339)
				fallthrough
			case "manual", "source":
				i.DefaultSelected = op != "manual"
				mustV(t, os.WriteFile(filepath.Join(d, "main.js"), nil, 0600))
			case "commit", "tracked":
				repoGit(t, d, "init", "-b", "main")
				repoGit(t, d, "add", "package.json")
				repoGit(t, d, "commit", "-m", "base")
				if op == "tracked" {
					repoGit(t, d, "add", "-f", "node_modules/a/b/c")
				}
			case "session":
				mustV(t, os.Mkdir(filepath.Join(h, "sessions"), 0700))
				mustV(t, os.WriteFile(filepath.Join(h, "sessions/new"), []byte(d), 0600))
			case "deep":
				mustV(t, os.WriteFile(filepath.Join(dir, "a/b/c"), []byte("new"), 0600))
			case "gone", "link":
				mustV(t, os.Rename(dir, dir+"old"))
				if op == "link" {
					mustV(t, os.Symlink(dir+"old", dir))
				}
			case "manifest":
				mustV(t, os.Remove(filepath.Join(d, "package.json")))
			case "lock":
				mustV(t, os.Remove(filepath.Join(d, "package-lock.json")))
			case "allow":
				p, e := appdir.Resolve()
				mustV(t, e)
				c, e := p.ReadConfig()
				mustV(t, e)
				c.Protect.Paths = []string{dir}
				mustV(t, p.SaveConfig(c))
			case "busy":
				c := exec.Command("sleep", "30")
				c.Dir = d
				mustV(t, c.Start())
				defer func() { c.Process.Kill(); c.Wait() }()
			case "outside", "documents", "roots":
				i.Path = filepath.Join(h, "Documents")
				if op != "documents" {
					i.Path = filepath.Join(h, "other/node_modules")
				}
				a.result.Roots = []string{h}
			case "type":
				i.Kind = scan.Worktree
			case "id":
				i.ID = "bad"
				q["ids"] = []string{"bad"}
			}
			code, r := post(t, a, "/api/plan", q)
			if code != 200 && !(code == 409 && (op == "outside" || op == "documents" || op == "type" || op == "roots" || op == "id")) {
				t.Fatal(code, r)
			}
			if code == 200 {
				want := float64(0)
				if op == "same" || op == "manual" {
					want = 1
				}
				if r["planned"] != want || r["changed"] == nil {
					t.Fatal(r)
				}
			}
		})
	}
}

func TestCheckedTree(t *testing.T) {
	for _, op := range []string{"dirty", "unpublished", "branch", "secret", "treeType"} {
		t.Run(op, func(t *testing.T) {
			h, e := filepath.EvalSymlinks(testenv.Home(t))
			mustV(t, e)
			d := filepath.Join(h, "code/demo")
			mustV(t, os.MkdirAll(d, 0700))
			repoGit(t, d, "init", "-b", "main")
			mustV(t, os.WriteFile(filepath.Join(d, "package.json"), []byte("{}"), 0600))
			repoGit(t, d, "add", ".")
			repoGit(t, d, "commit", "-m", "base")
			repoGit(t, d, "branch", "fixture/old")
			wt := filepath.Join(h, ".testtree/topic")
			repoGit(t, d, "worktree", "add", "-b", "topic", wt)
			if op == "secret" {
				mustV(t, os.Mkdir(filepath.Join(d, "dist"), 0700))
			}
			r := scan.Run(h, appdir.Config{}, nil)
			a := &api{result: &r, scanID: "S", stale: true, scannedAt: now()}
			q := object{"scanId": "S"}
			for n, i := range r.Items {
				if i.Kind == scan.Worktree && op != "secret" || op == "secret" && i.Kind == scan.Build {
					q["ids"] = []string{i.ID}
					if op == "treeType" {
						r.Items[n].Kind = scan.Dependency
					}
				}
			}
			switch op {
			case "secret":
				mustV(t, os.WriteFile(filepath.Join(d, "dist/.env"), nil, 0600))
			case "dirty":
				mustV(t, os.WriteFile(filepath.Join(wt, "file"), nil, 0600))
			case "unpublished":
				repoGit(t, wt, "commit", "--allow-empty", "-m", "local")
			case "branch":
				repoGit(t, d, "commit", "--allow-empty", "-m", "new")
				repoGit(t, d, "branch", "-f", "fixture/old", "main")
				delete(q, "ids")
				q["branches"] = []string{r.Branches[0].ID}
			}
			code, b := post(t, a, "/api/plan", q)
			if code == 409 && op == "treeType" {
				return
			}
			if code != 200 || b["planned"] != float64(0) {
				t.Fatal(code, b)
			}
		})
	}
}

func init() {
	agent.Register(agent.Plugin{ID: "barrier", ProjectRoots: func(ctx context.Context, h string) ([]string, error) {
		if _, err := os.Stat(filepath.Join(h, "block")); err == nil {
			<-ctx.Done()
		}
		return nil, nil
	}})
}
func TestCheckConcurrency(t *testing.T) {
	a, _, q := cachedV(t)
	p, e := appdir.Resolve()
	mustV(t, e)
	h, _ := os.UserHomeDir()
	cfg, e := p.ReadConfig()
	mustV(t, e)
	block := filepath.Join(h, "block")
	mustV(t, os.WriteFile(block, nil, 0600))
	a.mu.Lock()
	a.begin(p, cfg, h)
	job := a.scanning
	a.mu.Unlock()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	send := func(ctx context.Context) chan int {
		ch := make(chan int, 1)
		buf, _ := json.Marshal(q)
		go func() {
			w := httptest.NewRecorder()
			a.serve(w, httptest.NewRequestWithContext(ctx, "POST", "/api/plan", bytes.NewReader(buf)))
			ch <- w.Code
		}()
		return ch
	}
	first := send(t.Context())
	select {
	case <-job.done:
	case <-time.After(time.Second):
		t.Fatal("scan not cancelled")
	}
	deadline := time.Now().Add(time.Second)
	for {
		a.mu.Lock()
		checking := a.check != nil
		a.mu.Unlock()
		if checking {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no check")
		}
		time.Sleep(time.Millisecond)
	}
	start := time.Now()
	_, out := post(t, a, "/api/progress", nil)
	if time.Since(start) > 100*time.Millisecond || out["check"] == nil || out["scan"].(object)["status"] != "idle" {
		t.Fatal(out)
	}
	for _, route := range []string{"/api/scan", "/api/clean"} {
		if code, b := post(t, a, route, object{}); code != 409 || b["code"] != "busy" {
			t.Fatal(code, b)
		}
	}
	second := send(ctx)
	if <-first != 409 {
		t.Fatal("not superseded")
	}
	cancel()
	if <-second != 409 || a.plan != nil || a.check != nil {
		t.Fatal("cancelled plan published")
	}
	release, e := clean.Lock(p)
	mustV(t, e)
	release()
}
func TestRemainingSnapshot(t *testing.T) {
	a, d, q := cachedV(t)
	stamp := a.scannedAt
	mustV(t, os.WriteFile(filepath.Join(filepath.Dir(filepath.Dir(d)), "block"), nil, 0600))
	extra := a.result.Items[0]
	extra.Path = filepath.Join(d, "dist")
	extra.ID = fmt.Sprintf("%x", sha256.Sum256([]byte(extra.Path)))
	extra.Kind = scan.Build
	a.result.Items = append(a.result.Items, extra)
	code, b := post(t, a, "/api/plan", q)
	if code != 200 || b["planned"] != float64(1) {
		t.Fatal(code, b)
	}
	p, e := appdir.Resolve()
	mustV(t, e)
	cfg, e := p.ReadConfig()
	mustV(t, e)
	a.mu.Lock()
	a.begin(p, cfg, filepath.Dir(filepath.Dir(d)))
	a.mu.Unlock()
	code, b = post(t, a, "/api/clean", object{"planId": b["planId"]})
	if code != 200 {
		t.Fatal(code, b)
	}
	if b["run"].(object)["strainBefore"] != b["disk"].(object)["strain"] {
		t.Fatal("strainBefore")
	}
	if b["run"].(object)["freeBefore"].(float64) != b["disk"].(object)["free"].(float64) {
		t.Fatal("freeBefore")
	}
	limit := time.Now().Add(8 * time.Second)
	for a.cleaning.Load() && time.Now().Before(limit) {
		time.Sleep(10 * time.Millisecond)
	}
	_, next := newHandler(Options{})
	if next.result == nil || len(next.result.Items) != 1 || next.result.Items[0].ID != extra.ID || next.scannedAt != stamp || !next.stale {
		t.Fatal(next.result)
	}
}
func TestForgedRoots(t *testing.T) {
	a, d, q := cachedV(t)
	h := filepath.Dir(filepath.Dir(d))
	outside := filepath.Join(h, "Documents/not-scanned")
	mustV(t, os.MkdirAll(filepath.Join(outside, "dist"), 0700))
	mustV(t, os.WriteFile(filepath.Join(outside, "package.json"), []byte("{}"), 0600))
	v := &a.result.Items[0]
	v.Path = filepath.Join(outside, "dist")
	v.ID = fmt.Sprintf("%x", sha256.Sum256([]byte(v.Path)))
	v.Kind = scan.Build
	a.result.Roots = []string{h}
	q["ids"] = []string{v.ID}
	code, b := post(t, a, "/api/plan", q)
	if code != 200 || b["planned"] != float64(0) || len(b["changed"].([]any)) != 1 {
		t.Fatal(code, b)
	}
}

func TestManualBuildReview(t *testing.T) {
	h, e := filepath.EvalSymlinks(testenv.Home(t))
	mustV(t, e)
	p, e := appdir.Resolve()
	mustV(t, e)
	root := filepath.Join(h, "code/demo")
	mustV(t, os.MkdirAll(filepath.Join(root, "dist"), 0700))
	mustV(t, os.WriteFile(filepath.Join(root, "package.json"), []byte("{}"), 0600))
	c, e := p.ReadConfig()
	mustV(t, e)
	r := scan.Run(h, c, nil)
	i := r.Items[0]
	q := request{IDs: []string{i.ID}}
	check := func() *reviewed {
		got, code := review(t.Context(), p, c, h, r, q, true, time.Now(), func(int, int) {})
		if code != "" {
			t.Fatal(code)
		}
		return got
	}
	if len(check().plan.Items) != 1 {
		t.Fatal("manual choice lost")
	}
	r.Items[0].DefaultSelected = true
	got := check()
	if len(got.changed) != 1 || got.changed[0].Reason != "不在 Git 仓库里，可能有你自己放的文件" {
		t.Fatal(got.changed)
	}
}

// A fresh scan is not walked again only to confirm. The check that comes
// before any cleaning still sees that git no longer ignores the folder.
func TestFreshBuildReview(t *testing.T) {
	h, e := filepath.EvalSymlinks(testenv.Home(t))
	mustV(t, e)
	p, e := appdir.Resolve()
	mustV(t, e)
	root := filepath.Join(h, "code/demo")
	mustV(t, os.MkdirAll(filepath.Join(root, "dist"), 0700))
	mustV(t, os.WriteFile(filepath.Join(root, "package.json"), []byte("{}"), 0600))
	mustV(t, exec.Command("git", "init", "-q", root).Run())
	ignore := filepath.Join(root, ".gitignore")
	mustV(t, os.WriteFile(ignore, []byte("dist\n"), 0600))
	c, e := p.ReadConfig()
	mustV(t, e)
	r := scan.Run(h, c, nil)
	r.Items[0].DefaultSelected = true
	for _, want := range []string{"", "没有被 Git 忽略，可能有你自己放的文件"} {
		got, code := review(t.Context(), p, c, h, r, request{IDs: []string{r.Items[0].ID}}, false, time.Now(), func(int, int) { t.Error("walked again") })
		if code != "" || (len(got.plan.Items) == 1) != (want == "") {
			t.Fatal(code, got)
		}
		if want != "" && (len(got.plan.Protected) != 1 || got.plan.Protected[0].Protected != want) {
			t.Fatal(got.plan.Protected)
		}
		mustV(t, os.WriteFile(ignore, nil, 0600))
	}
}

func TestLooseReview(t *testing.T) {
	for _, mode := range []string{"elsewhere", "session"} {
		t.Run(mode, func(t *testing.T) {
			h, e := filepath.EvalSymlinks(testenv.Home(t))
			mustV(t, e)
			d := filepath.Join(h, "code/demo")
			put := func(path, body string) {
				mustV(t, os.MkdirAll(filepath.Dir(path), 0700))
				mustV(t, os.WriteFile(path, []byte(body), 0600))
			}
			for _, n := range []string{"README", "web/package.json", "web/package-lock.json", "web/node_modules/pkg/index.js", "api/main.py"} {
				put(filepath.Join(d, n), "{}")
			}
			put(filepath.Join(d, "web/node_modules/pkg/package.json"), `{"name":"pkg","version":"1"}`)
			old := time.Now().Add(-720 * time.Hour)
			mustV(t, filepath.Walk(d, func(p string, _ os.FileInfo, e error) error {
				if e != nil {
					return e
				}
				return os.Chtimes(p, old, old)
			}))
			paths, e := appdir.Resolve()
			mustV(t, e)
			c, e := paths.ReadConfig()
			mustV(t, e)
			testenv.Remember(t, "fixture", d)
			r := scan.Run(h, c, nil)
			i := r.Items[0]
			if !i.DefaultSelected {
				t.Fatal(i)
			}
			(&api{result: &r, scannedAt: now()}).save(paths, c)
			_, a := newHandler(Options{})
			if mode == "session" {
				mustV(t, os.Symlink(d, filepath.Join(h, "alias")))
				put(filepath.Join(h, "sessions/new"), filepath.Join(h, "alias"))
			} else {
				put(filepath.Join(d, "api/main.py"), "changed")
			}
			code, out := post(t, a, "/api/plan", object{"scanId": a.scanID, "ids": []string{i.ID}})
			if code != 200 || out["planned"] != float64(0) {
				t.Fatal(code, out)
			}
		})
	}
}

func TestSessionContainer(t *testing.T) {
	for _, mode := range []string{"idle", "active", "single", "readme"} {
		t.Run(mode, func(t *testing.T) {
			h, e := filepath.EvalSymlinks(testenv.Home(t))
			mustV(t, e)
			root := filepath.Join(h, "my work")
			cfg := appdir.Config{Roots: []string{root}}
			old := time.Now().Add(-50 * 24 * time.Hour)
			put := func(p, data string) {
				mustV(t, os.MkdirAll(filepath.Dir(p), 0700))
				mustV(t, os.WriteFile(p, []byte(data), 0600))
				mustV(t, os.Chtimes(p, old, old))
			}
			for j, n := range []string{"one", "two", "three"} {
				d := filepath.Join(root, n)
				put(filepath.Join(d, "package.json"), "{}")
				put(filepath.Join(d, "node_modules/.package-lock.json"), "")
				mustV(t, os.Chtimes(filepath.Join(d, "node_modules"), old, old))
				if j == 0 || mode != "single" {
					put(filepath.Join(h, "sessions", fmt.Sprintf("group%d", j)), d)
				}
			}
			if mode == "readme" {
				put(filepath.Join(root, "README"), "")
			}
			parent := filepath.Join(h, "sessions/group3")
			put(parent, root)
			if mode == "active" {
				mustV(t, os.Chtimes(parent, time.Now(), time.Now()))
			}
			r := scan.Run(h, cfg, nil)
			count := 0
			for _, i := range r.Items {
				if i.Kind != scan.Dependency {
					continue
				}
				count++
				want := filepath.Dir(i.Path)
				if mode == "single" || mode == "readme" {
					want = root
				}
				if i.Project.Root != want || i.DefaultSelected != (mode != "active") {
					t.Fatal(mode, i)
				}
				sel := &scan.Selection{Paths: []string{i.Path, want}, Projects: []string{want}, IDs: map[string]bool{i.ID: true}}
				partial := scan.RunContext(t.Context(), h, cfg, nil, sel)
				found := false
				for _, v := range partial.Items {
					if v.ID == i.ID {
						found = true
						if v.Project.Root != want || v.DefaultSelected != i.DefaultSelected {
							t.Fatal("partial", v)
						}
					}
				}
				if !found {
					t.Fatal("missing")
				}
			}
			if count != 3 {
				t.Fatal(count)
			}
		})
	}
}

func TestProjectRangeReason(t *testing.T) {
	old := scan.Item{Project: scan.Project{Root: "demo"}}
	changed := scan.Item{Project: scan.Project{Root: "web"}, ProjectActivity: "new"}
	if got := reason(old, changed); got != "项目范围在上次扫描后有变化" {
		t.Fatal(got)
	}
}
