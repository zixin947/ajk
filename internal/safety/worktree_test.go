package safety

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/zixin947/ajk/internal/agent"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

func init() { agent.Register(agent.Plugin{ID: "fixture", HomeRelative: ".fixture/worktrees"}) }

func TestWorktree(t *testing.T) {
	for _, tc := range []struct{ name, reason string }{
		{"dirty", "未提交"},
		{"untracked", "未跟踪"},
		{"unpushed", "未推送"},
		{"locked", "锁定"},
		{"ignored", "local.db"},
		{"merge", "MERGE_HEAD"},
		{"rebase", "rebase-merge"},
		{"cherry", "CHERRY_PICK_HEAD"},
		{"bisect", "BISECT_START"},
		{"module", "子模块"},
		{"changed", ""},
		{"commit", ""},
		{"busy", ""},
		{"unknown", ""},
		{"remove", ""},
		{"remote", ""},
		{"detached", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home, e := filepath.EvalSymlinks(testenv.Home(t))
			must(t, e)
			main := filepath.Join(home, "main")
			wt := filepath.Join(home, ".fixture", "worktrees", "topic")
			other := filepath.Join(home, "elsewhere")
			git := func(dir string, args ...string) string {
				cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=Tester", "-c", "user.email=test@example.org"}, args...)...)
				cmd.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "SYSTEMROOT=" + os.Getenv("SYSTEMROOT"), "USERPROFILE=" + home, "TEMP=" + home, "TMP=" + home}
				b, e := cmd.CombinedOutput()
				if e != nil {
					t.Fatalf("%v %s", e, b)
				}
				return strings.TrimSpace(string(b))
			}
			write := func(path, s string) { must(t, os.WriteFile(path, []byte(s), 0600)) }
			git(home, "init", "-b", "main", main)
			write(filepath.Join(main, "package.json"), "{}")
			write(filepath.Join(main, ".gitignore"), "node_modules/\nlocal.db\n.env\n")
			git(main, "add", ".")
			git(main, "commit", "-m", "base")
			git(main, "worktree", "add", "-b", "topic", wt)
			git(main, "worktree", "add", "--detach", other)
			meta := filepath.Join(main, ".git", "worktrees", "topic")
			commit := func() { git(wt, "commit", "--allow-empty", "-m", "new") }
			switch tc.name {
			case "dirty":
				write(filepath.Join(wt, "package.json"), "changed")
			case "untracked":
				write(filepath.Join(wt, "new"), "new")
			case "unpushed":
				commit()
			case "locked":
				git(main, "worktree", "lock", wt)
			case "ignored":
				write(filepath.Join(wt, "local.db"), "x")
				write(filepath.Join(wt, ".env"), "x")
				git(main, "worktree", "lock", wt)
			case "merge", "cherry", "bisect":
				write(filepath.Join(meta, tc.reason), git(wt, "rev-parse", "HEAD")+"\n")
			case "rebase":
				must(t, os.Mkdir(filepath.Join(meta, tc.reason), 0700))
			case "module":
				git(wt, "update-index", "--add", "--cacheinfo", "160000,"+git(wt, "rev-parse", "HEAD")+",module")
			case "remote":
				commit()
				bare := filepath.Join(home, "bare")
				git(home, "init", "--bare", bare)
				git(main, "remote", "add", "origin", bare)
				git(wt, "push", "origin", "topic")
				git(wt, "checkout", "--detach")
			case "detached":
				git(wt, "checkout", "--detach")
			}
			dep := filepath.Join(wt, "node_modules")
			must(t, os.Mkdir(dep, 0700))
			write(filepath.Join(dep, "lib"), "content")
			r := scan.RunWithDiscovery(home, appdir.Config{}, []string{filepath.Dir(wt), other, main}, false)
			if len(r.Items) != 2 || r.Items[0].Path != wt || r.Items[0].Kind != scan.Worktree || r.TotalBytes != r.Items[0].Size.Bytes || r.Items[0].DefaultSelected || r.Items[0].Rebuildable {
				t.Fatalf("%+v", r)
			}
			item := r.Items[0]
			p := Policy{Home: home, Roots: r.Roots}
			if tc.reason != "" {
				if !strings.Contains(item.Protected, tc.reason) || tc.name == "ignored" && (!strings.Contains(item.Protected, "锁定") || !strings.Contains(item.Protected, ".env")) {
					t.Fatal(item.Protected)
				}
				return
			}
			if item.Protected != "" {
				t.Fatal(item.Protected)
			}
			switch tc.name {
			case "changed":
				write(filepath.Join(wt, "package.json"), "new")
			case "commit":
				commit()
			case "busy", "unknown":
				i := &Inspector{Policy: p, paths: map[string]bool{wt: tc.name == "busy"}}
				if tc.name == "unknown" {
					i.Warning = "partial"
				}
				if i.Inspect(t.Context(), item) == "" {
					t.Fatal("missing process protection")
				}
				return
			}
			isolateWorktreeProcesses(t)
			result := p.Delete(t.Context(), item)
			if runtime.GOOS == "windows" {
				if !strings.Contains(result.Error, "占用状态未知") {
					t.Fatal(result)
				}
				return
			}
			if tc.name == "changed" || tc.name == "commit" {
				if result.Error == "" {
					t.Fatal("deleted changed worktree")
				}
				return
			}
			if result.Error != "" {
				t.Fatal(result.Error)
			}
			if _, e := os.Stat(wt); !os.IsNotExist(e) {
				t.Fatal(e)
			}
			git(main, "show-ref", "--verify", "refs/heads/topic")
			git(other, "status", "--short")
		})
	}
}
