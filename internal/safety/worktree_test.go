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
		{"skip-worktree", "被 Git 隐藏"}, {"assume-unchanged", "被 Git 隐藏"}, {"secret", "密钥或环境文件"}, {"lateSecret", ""}, {"sparse", ""}, {"dirty", "未提交"},
		{"untracked", "未跟踪"},
		{"profile", "浏览器"}, {"lateProfile", ""}, {"profileAtIntent", ""},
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
		{"remove", ""}, {"partialRollback", ""},
		{"remote", ""},
		{"detached", ""}, {"squash", ""}, {"squashDetached", "未推送"},
	} {
		if tc.name == "partialRollback" && runtime.GOOS != "darwin" {
			continue
		}
		if (tc.name == "profile" || tc.name == "lateProfile" || tc.name == "profileAtIntent") && runtime.GOOS != "darwin" {
			continue
		}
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
			write(filepath.Join(main, ".gitignore"), "dist/\nnode_modules/\nlocal.db\n.env\n")
			git(main, "add", ".")
			git(main, "commit", "-m", "base")
			git(main, "worktree", "add", "-b", "topic", wt)
			git(main, "worktree", "add", "--detach", other)
			meta := filepath.Join(main, ".git", "worktrees", "topic")
			commit := func() { git(wt, "commit", "--allow-empty", "-m", "new") }
			switch tc.name {
			case "skip-worktree", "assume-unchanged":
				git(wt, "update-index", "--"+tc.name, "package.json")
				write(filepath.Join(wt, "package.json"), "private")
			case "sparse":
				git(wt, "update-index", "--skip-worktree", ".gitignore")
				must(t, os.Remove(filepath.Join(wt, ".gitignore")))
				write(filepath.Join(main, ".git", "info", "exclude"), "node_modules/\n")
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
			case "squash", "squashDetached":
				for _, v := range []string{"one", "two"} {
					write(filepath.Join(wt, v), v)
					git(wt, "add", v)
					git(wt, "commit", "-m", v)
				}
				git(main, "merge", "--squash", "topic")
				git(main, "commit", "-m", "combined")
				if tc.name == "squashDetached" {
					git(wt, "checkout", "--detach")
				}
			case "detached":
				git(wt, "checkout", "--detach")
			}
			dep := filepath.Join(wt, "node_modules")
			if tc.name == "secret" || tc.name == "lateSecret" {
				dep = filepath.Join(wt, "dist")
			}
			must(t, os.Mkdir(dep, 0700))
			write(filepath.Join(dep, ".package-lock.json"), "content")
			profile := filepath.Join(dep, "user-data/Default/Login Data")
			if tc.name == "profile" || tc.name == "lateProfile" || tc.name == "profileAtIntent" {
				must(t, os.MkdirAll(filepath.Dir(profile), 0700))
			}
			if tc.name == "profile" {
				write(profile, "keep")
			}
			if tc.name == "secret" {
				write(filepath.Join(dep, ".env"), "secret")
			}
			r := scan.RunWithDiscovery(home, appdir.Config{}, []string{filepath.Dir(wt), other, main}, false)
			wantCount, wantSize := 2, r.Items[0].Size.Bytes
			if runtime.GOOS == "darwin" {
				if len(r.Items) != 3 || r.Items[2].Path != other || r.Items[2].DefaultSelected || r.Items[2].Agent != "" {
					t.Fatal(r)
				}
				wantSize += r.Items[2].Size.Bytes
				wantCount++
			}
			if len(r.Items) != wantCount || r.Items[0].Path != wt || r.Items[0].Kind != scan.Worktree || r.TotalBytes != wantSize || r.Items[0].DefaultSelected || r.Items[0].Rebuildable {
				t.Fatalf("%+v", r)
			}
			item := r.Items[0]
			if strings.HasPrefix(tc.name, "squash") && item.Merged != "yes" {
				t.Fatal(item.Merged)
			}
			p := Policy{Home: home, Roots: r.Roots}
			if tc.name == "unpushed" && runtime.GOOS == "darwin" {
				unattended := item
				unattended.Unattended = true
				if !item.InteractiveOnly || p.Delete(t.Context(), unattended).Error == "" {
					t.Fatal("unattended removal")
				}
				tc.reason = ""
			}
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
			case "lateProfile":
				write(profile, "keep")
			case "lateSecret":
				write(filepath.Join(dep, ".env"), "secret")
			case "changed":
				write(filepath.Join(wt, "package.json"), "new")
			case "commit":
				commit()
			case "busy", "unknown":
				i := &Inspector{Policy: p, paths: map[string]bool{wt: tc.name == "busy"}}
				if tc.name == "unknown" {
					i.unknown = true
				}
				if i.Inspect(t.Context(), item) == "" {
					t.Fatal("missing process protection")
				}
				return
			}
			isolateWorktreeProcesses(t)
			if tc.name == "profileAtIntent" {
				result := p.NewBatch().DeleteRecorded(t.Context(), item, func(Result) error { write(profile, "keep"); return nil })
				if _, err := os.Stat(profile); err != nil || !strings.Contains(result.Error, "浏览器") {
					t.Fatal(err, result)
				}
				return
			}
			if tc.name == "partialRollback" {
				called := false
				index := git(wt, "write-tree")
				result := p.apply(t.Context(), item, func(root *os.Root, name string) error {
					called = true
					must(t, root.Remove(filepath.Join(name, "package.json")))
					return os.ErrPermission
				})
				if !called || result.Error == "" || git(wt, "write-tree") != index || git(wt, "status", "--porcelain") != "" || !strings.Contains(git(main, "worktree", "list", "--porcelain"), "locked AJK-") || !strings.Contains(result.Error, "手动解锁") {
					t.Fatal(result)
				}
				return
			}
			result := p.Delete(t.Context(), item)
			if tc.name == "lateProfile" {
				if _, err := os.Stat(profile); err != nil || !strings.Contains(result.Error, "浏览器") {
					t.Fatal(err, result)
				}
				return
			}
			if tc.name == "lateSecret" || tc.name == "changed" || tc.name == "commit" {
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

func TestProbeRename(t *testing.T) {
	path := filepath.Join(testenv.Home(t), "wt")
	must(t, os.Mkdir(path, 0700))
	if _, e := probeRename(path, os.Rename); e != nil {
		t.Fatal(e)
	}
	for _, fail := range []int{1, 2} {
		n := 0
		tmp, e := probeRename(path, func(a, b string) error {
			n++
			if n == fail {
				return os.ErrPermission
			}
			return os.Rename(a, b)
		})
		if e == nil || n != fail || fail == 2 && tmp == "" {
			t.Fatal(tmp, e)
		}
	}
}
