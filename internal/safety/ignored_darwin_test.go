package safety

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

func TestIgnoredWorktreeContents(t *testing.T) {
	for _, tc := range []struct{ folder, file, reason string }{
		{".tool/node_modules", "pkg/memory.sqlite", "数据库"},
		{"vendor/lib/node_modules", "user-data/Default/Login Data", "浏览器"},
		{"Pods/sub/node_modules", "deploy.js", "最外层"},
		{".tool/.venv", "bin/mine.csv", "数据表"},
		{".tool/coverage", "sub/merge.py", "源码"},
		{"vendor/lib/test-results", "sub/.auth/user.json", "登录"},
	} {
		t.Run(tc.folder, func(t *testing.T) {
			h := testenv.Home(t)
			main := filepath.Join(h, "repo")
			wt := filepath.Join(h, ".fixture/worktrees/topic")
			put := func(path, s string) {
				must(t, os.MkdirAll(filepath.Dir(path), 0700))
				must(t, os.WriteFile(path, []byte(s), 0600))
			}
			git := func(args ...string) {
				t.Helper()
				cmd := exec.Command("git", append([]string{"-C", main, "-c", "user.name=Tester", "-c", "user.email=test@example.org"}, args...)...)
				if b, e := cmd.CombinedOutput(); e != nil {
					t.Fatalf("git: %v %s", e, b)
				}
			}
			put(filepath.Join(main, ".gitignore"), "node_modules/\n.venv/\ncoverage/\ntest-results/\n")
			parent := filepath.Join(main, filepath.Dir(tc.folder))
			put(filepath.Join(parent, "package.json"), "{}")
			put(filepath.Join(parent, "requirements.txt"), "demo")
			git("init", "-b", "main")
			git("add", ".")
			git("commit", "-m", "base")
			git("worktree", "add", "--detach", wt)
			root := filepath.Join(wt, tc.folder)
			switch filepath.Base(root) {
			case ".venv":
				for _, name := range []string{"pyvenv.cfg", "bin/activate", "bin/python"} {
					put(filepath.Join(root, name), "")
				}
			case "node_modules":
				put(filepath.Join(root, "pkg/index.js"), "test")
				manifest := filepath.Join(root, "pkg/package.json")
				put(manifest, `{"name":"pkg","version":"1"}`)
				old := time.Now().Add(-time.Hour)
				must(t, os.Chtimes(manifest, old, old))
			case "coverage":
				put(filepath.Join(root, "lcov.info"), "test")
			case "test-results":
				put(filepath.Join(root, ".last-run.json"), "{}")
			}
			get := func() (scan.Item, Policy) {
				r := scan.RunWithDiscovery(h, appdir.Config{}, []string{filepath.Dir(wt), main}, false)
				for _, i := range r.Items {
					if i.Kind == scan.Worktree && i.Path == wt {
						return i, Policy{Home: h, Roots: r.Roots}
					}
				}
				t.Fatal("missing worktree", r.Warnings)
				return scan.Item{}, Policy{}
			}
			file := filepath.Join(root, tc.file)
			put(file, "keep")
			if item, _ := get(); !strings.Contains(item.Protected, tc.reason) {
				t.Errorf("scan did not protect %s: %q", tc.file, item.Protected)
			}
			must(t, os.Remove(file))
			if filepath.Base(filepath.Dir(file)) == ".auth" {
				must(t, os.Remove(filepath.Dir(file)))
			}
			st, err := os.Stat(root)
			must(t, err)
			i, p := get()
			if i.Protected != "" {
				t.Fatal("clean worktree blocked", i.Protected)
			}
			called := false
			res := p.NewBatch().DeleteRecorded(t.Context(), i, func(Result) error {
				called = true
				put(file, "keep")
				return os.Chtimes(root, st.ModTime(), st.ModTime())
			})
			b, e := os.ReadFile(file)
			if !called || !strings.Contains(res.Error, tc.reason) || res.Bytes != 0 || e != nil || string(b) != "keep" {
				t.Fatalf("late addition lost or wrong rejection: %v %v %v", called, res, e)
			}
		})
	}
}

func TestTrashLateFile(t *testing.T) {
	h := testenv.Home(t)
	dir := filepath.Join(h, "code", "sample")
	root := filepath.Join(dir, "node_modules")
	file := filepath.Join(root, "pkg", "login.json")
	must(t, os.MkdirAll(filepath.Dir(file), 0700))
	must(t, os.WriteFile(filepath.Join(dir, "package.json"), []byte("{}"), 0600))
	r := scan.Run(h, appdir.Config{}, []string{dir})
	if len(r.Items) != 1 {
		t.Fatal("missing dependency")
	}
	i := r.Items[0]
	i.DeleteMode = scan.Trash
	i.RestoreProof = i.RecoveryProof()
	p := Policy{Home: h, Roots: r.Roots}
	called := false
	result := p.NewBatch().DeleteRecorded(t.Context(), i, func(Result) error {
		called = true
		return os.WriteFile(file, []byte("keep"), 0600)
	})
	b, e := os.ReadFile(file)
	if !called || !strings.Contains(result.Error, "登录") || e != nil || string(b) != "keep" {
		t.Fatal("missed final trash check", result, e)
	}
}

func TestTrackedCopyOnlySurvivesStandaloneCleanup(t *testing.T) {
	h := testenv.Home(t)
	repo, tree := filepath.Join(h, "repo"), filepath.Join(h, "trees", "topic")
	put := func(path, text string) {
		must(t, os.MkdirAll(filepath.Dir(path), 0700))
		must(t, os.WriteFile(path, []byte(text), 0600))
	}
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=test", "-c", "user.email=test@example.org"}, args...)...)
		if data, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(data))
		}
	}
	put(filepath.Join(repo, ".gitignore"), "dist/\n")
	put(filepath.Join(repo, "package.json"), "{}")
	put(filepath.Join(repo, "public/guide.pdf"), "original")
	put(filepath.Join(repo, "public/logo.png"), "logo")
	git("init", "-b", "main")
	git("add", "-A")
	git("commit", "-m", "icons")
	git("worktree", "add", "--detach", tree)
	dist := filepath.Join(tree, "dist")
	put(filepath.Join(dist, "logo.png"), "logo")
	read := func() (scan.Item, scan.Item, Policy) {
		t.Helper()
		r := scan.RunWithDiscovery(h, appdir.Config{}, []string{repo, tree}, false)
		var child, parent scan.Item
		for _, i := range r.Items {
			if i.Path == dist {
				child = i
			}
			if i.Path == tree && i.Kind == scan.Worktree {
				parent = i
			}
		}
		if child.Path == "" || parent.Path == "" {
			t.Fatal(r.Items, r.Warnings)
		}
		return child, parent, Policy{Home: h, Roots: r.Roots}
	}
	child, parent, _ := read()
	if child.Protected != "" || parent.Protected != "" {
		t.Fatal("ordinary logo blocked cleanup", child.Protected, parent.Protected)
	}
	put(filepath.Join(dist, "guide.pdf"), "original")
	child, parent, policy := read()
	if child.Protected != "" || !strings.Contains(parent.Protected, "影音") {
		t.Fatal(child.Protected, parent.Protected)
	}
	if reason := scan.CheckWorktree(t.Context(), h, &parent); !strings.Contains(reason, "影音") {
		t.Fatalf("preflight: %q", reason)
	}
	git("-C", tree, "rm", "--cached", "public/guide.pdf")
	if got := policy.Delete(t.Context(), child); !strings.Contains(got.Error, "影音") {
		t.Fatalf("accepted an untracked original after scanning: %+v", got)
	}
	git("-C", tree, "add", "public/guide.pdf")
	if got := policy.Delete(t.Context(), child); got.Error != "" {
		t.Fatal(got)
	}
	if data, err := os.ReadFile(filepath.Join(tree, "public/guide.pdf")); err != nil || string(data) != "original" {
		t.Fatal("lost tracked original")
	}
	put(filepath.Join(dist, "guide.pdf"), "unique")
	put(filepath.Join(tree, "public/untracked.pdf"), "unique")
	child, _, _ = read()
	if child.Protected == "" {
		t.Error("untracked worktree file counted as a retained copy")
	}
}
