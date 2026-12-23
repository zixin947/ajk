package main

import (
	"encoding/json"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrivateCatalog(t *testing.T) {
	h, e := filepath.EvalSymlinks(testenv.Home(t))
	if e != nil {
		t.Fatal(e)
	}
	put := func(n, s string) {
		p := filepath.Join(h, n)
		if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(p, []byte(s), 0600); e != nil {
			t.Fatal(e)
		}
	}
	for _, d := range []string{".hermes", ".openclaw", ".dsh", "external"} {
		put(d+"/package.json", "{}")
		put(d+"/node_modules/x", "x")
		put(".cursor/chats/test/"+d+"/meta.json", `{"cwd":"`+filepath.Join(h, d)+`","message":"never-persist"}`)
	}
	r := scan.Run(h, appdir.Config{}, nil)
	seen := 0
	for _, i := range r.Items {
		if scan.IsRecord(i) {
			if i.DeleteMode != scan.ReportOnly || i.DefaultSelected {
				t.Fatal(i)
			}
			continue
		}
		if i.Path != filepath.Join(h, "external/node_modules") {
			t.Fatal(i)
		}
		seen++
	}
	b, _ := json.Marshal(r)
	if seen != 1 || strings.Contains(string(b), "never-persist") {
		t.Fatal("discovery or privacy failure")
	}
}
func TestPrivateTrees(t *testing.T) {
	h, e := filepath.EvalSymlinks(testenv.Home(t))
	if e != nil {
		t.Fatal(e)
	}
	repo := filepath.Join(h, "code")
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	git := func(args ...string) {
		must(exec.Command("git", append([]string{"-C", repo, "-c", "user.name=test", "-c", "user.email=test@example.org"}, args...)...).Run())
	}
	must(os.Mkdir(repo, 0700))
	git("init", "-b", "main")
	must(os.WriteFile(filepath.Join(repo, "package.json"), nil, 0600))
	git("add", ".")
	git("commit", "-m", "init")
	want := map[string]string{}
	for agent, dir := range map[string]string{"cursor": ".cursor/worktrees", "opencode": ".local/share/opencode/worktree", "antigravity": ".gemini/antigravity/worktrees", "droid": ".factory/worktrees"} {
		tree := filepath.Join(h, dir, agent)
		git("worktree", "add", "--detach", tree)
		dep := filepath.Join(tree, "node_modules")
		must(os.Mkdir(dep, 0700))
		want[tree] = agent
		want[dep] = agent
	}
	// An agent's own folder, or one that holds it, stays out even when Git calls it a worktree.
	for _, dir := range []string{".dsh", ".sankuai"} {
		git("worktree", "add", "--detach", filepath.Join(h, dir))
		must(os.Mkdir(filepath.Join(h, dir, "node_modules"), 0700))
	}
	for _, dir := range []string{".cursor/extensions/x", ".cursor/worktrees/fake", ".cursor/worktrees/ordinary"} {
		p := filepath.Join(h, dir)
		must(os.MkdirAll(filepath.Join(p, "node_modules"), 0700))
		must(os.WriteFile(filepath.Join(p, "package.json"), nil, 0600))
		if strings.HasSuffix(dir, "fake") {
			must(os.WriteFile(filepath.Join(p, ".git"), []byte("gitdir: "+repo+"/.git/worktrees/cursor"), 0600))
		}
	}
	for _, i := range scan.Run(h, appdir.Config{}, nil).Items {
		if want[i.Path] == "" || i.Agent != want[i.Path] || i.LinkedRoot == "" {
			t.Fatal(i)
		}
		delete(want, i.Path)
	}
	if len(want) > 0 {
		t.Fatal(len(want))
	}
}
