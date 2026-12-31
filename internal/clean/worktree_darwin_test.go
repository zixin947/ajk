package clean

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/history"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

func TestIdleCheckout(t *testing.T) {
	testenv.AgedOutputs(t, &scan.OutputEntryTime)
	for _, mode := range []string{"failedAcquire", "retryUnlock", "sessionData", "nestedTrash", "outsideTrash", ".localized", ".DS_Store", "failedStatus", "changedLock", "missingMeta", "timeout", "raceLock", "raceNote", "peerMeta", "array", "prune", "goneIndex", "emptyTrash", "packed", "trackedExample", "localAuth", "changedExample", "settings", "lateOther", "lateLock", "lateNested", "ignoredOnly", "unpublished", "t3", "root", "flags", "staged", "dirty", "nested", "detached", "recent", "late", "deps", "build", "youngDeps"} {
		t.Run(mode, func(t *testing.T) {
			must := func(e error) {
				t.Helper()
				if e != nil {
					t.Fatal(e)
				}
			}
			h, e := filepath.EvalSymlinks(testenv.Home(t))
			must(e)
			main, wt := filepath.Join(h, "repo"), filepath.Join(h, "topic")
			if mode == "t3" {
				wt = filepath.Join(h, ".t3", "worktrees", "topic")
			}
			git := func(dir string, args ...string) string {
				t.Helper()
				cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=Tester", "-c", "user.email=test@example.invalid", "--no-optional-locks"}, args...)...)
				b, e := cmd.CombinedOutput()
				if e != nil {
					t.Fatal(e, string(b))
				}
				return string(b)
			}
			write := func(dir, name, s string) { must(os.WriteFile(filepath.Join(dir, name), []byte(s), 0600)) }
			git(h, "init", "-b", "main", main)
			write(main, "package.json", "{}")
			must(os.Mkdir(filepath.Join(main, "src"), 0700))
			write(main, "src/file", "x")
			if mode == "trackedExample" || mode == "changedExample" {
				write(main, "src/auth.json", "{}")
			}
			write(main, "package-lock.json", `{"lockfileVersion":3,"packages":{"node_modules/x":{"version":"1"}}}`)
			write(main, "Cargo.toml", "[package]\nname=\"sample\"\n")
			write(main, ".gitignore", ".verify/\nnode_modules/\ntarget/\n")
			if mode == "packed" {
				must(os.Mkdir(filepath.Join(main, "build"), 0700))
				write(main, "build/icon.icns", "resource")
				write(main, ".gitignore", ".DS_Store\n")
			}
			if mode == "peerMeta" {
				write(main, "package-lock.json", `{"lockfileVersion":3,"packages":{"":{"peerDependenciesMeta":{"x":{"optional":false}}}}}`)
			}
			if mode == "array" {
				write(main, "package-lock.json", `{"lockfileVersion":3,"packages":{},"list":[{"dev":false}]}`)
			}
			git(main, "add", ".")
			git(main, "commit", "-qm", "base")
			git(main, "worktree", "add", "-b", "topic", wt)
			if mode == "packed" {
				write(wt, ".DS_Store", "\x00\x00\x00\x01Bud1finder")
				write(wt, "src/.localized", "")
			}
			fake := mode == ".localized" || mode == ".DS_Store"
			if fake {
				write(wt, "src/"+mode, "unique user data")
			}
			if mode == "peerMeta" || mode == "array" {
				b, e := os.ReadFile(filepath.Join(wt, "package-lock.json"))
				must(e)
				write(wt, "package-lock.json", strings.Replace(string(b), "false", "true", 1))
			}
			moved := mode == "nestedTrash" || mode == "outsideTrash"
			indexed := mode == "retryUnlock" || moved || mode == "changedLock" || mode == "missingMeta" || mode == "prune" || mode == "goneIndex" || mode == "emptyTrash"
			if indexed {
				write(wt, "src/file", "staged-only")
				git(wt, "add", ".")
				write(wt, "src/file", "working")
				write(wt, "note", "keep")
				must(os.Mkdir(filepath.Join(wt, ".verify"), 0700))
				write(wt, ".verify/note", "ignored")
			}
			if mode == "localAuth" || mode == "changedExample" {
				write(wt, "src/auth.json", "local")
			}
			if mode == "settings" {
				must(os.Mkdir(filepath.Join(wt, ".claude"), 0700))
				write(wt, ".claude/settings.local.json", "{}")
			}
			if mode == "ignoredOnly" || mode == "lateLock" || mode == "lateNested" {
				must(os.Mkdir(filepath.Join(wt, ".verify"), 0700))
				write(wt, ".verify/output", "result")
			}
			if mode == "unpublished" {
				git(wt, "commit", "--allow-empty", "-qm", "local")
			}
			if mode == "dirty" || mode == "recent" || mode == "detached" || mode == "nested" {
				must(os.Mkdir(filepath.Join(wt, ".verify"), 0700))
			}
			if strings.HasPrefix(mode, "race") || mode == "lateOther" || mode == "flags" || mode == "late" || mode == "staged" {
				write(wt, "package-lock.json", `{"lockfileVersion":3,"packages":{"node_modules/x":{"version":"1","peer":true}}}`)
			}
			if mode == "staged" {
				git(wt, "add", ".")
			}
			if mode == "dirty" || mode == "detached" || mode == "recent" {
				if mode == "detached" {
					git(wt, "checkout", "--detach")
				}
				git(wt, "commit", "--allow-empty", "-qm", "local")
				write(wt, "new", "x")
				write(wt, ".verify/result", "test")
				write(wt, "package.json", "changed")
			}
			if mode == "nested" {
				git(wt, "init", ".verify/child")
			}
			if mode == "build" {
				must(os.Mkdir(filepath.Join(wt, "target"), 0700))
				write(wt, "target/.rustc_info.json", "{}")
			}
			if mode == "deps" || mode == "youngDeps" {
				must(os.Mkdir(filepath.Join(wt, "node_modules"), 0700))
				write(wt, "node_modules/.package-lock.json", "{}")
			}
			if mode == "sessionData" {
				must(os.MkdirAll(filepath.Join(wt, ".codex/sessions"), 0700))
				write(wt, ".codex/sessions/rollout-local.jsonl", "{}")
			}
			before := git(wt, "status", "--porcelain", "--ignored")
			old := time.Now().Add(-9 * 24 * time.Hour)
			if mode == "youngDeps" {
				old = time.Now().Add(-6 * 24 * time.Hour)
			}
			if mode != "recent" {
				for _, d := range []string{wt, filepath.Join(main, ".git/worktrees/topic")} {
					must(filepath.Walk(d, func(p string, _ os.FileInfo, e error) error { must(e); return os.Chtimes(p, old, old) }))
				}
			}
			if mode == "timeout" || mode == "failedStatus" {
				t.Setenv("TEST_MODE", mode)
				real, e := exec.LookPath("git")
				must(e)
				t.Setenv("REAL_GIT", real)
				write(h, "git", `#!/bin/sh
case "$*" in *"status "*) [ "$TEST_MODE" = failedStatus ] && exit 1; if mkdir "$HOME/first" 2>/dev/null;then exec sleep 7;fi;;esac
exec "$REAL_GIT" "$@"`)
				must(os.Chmod(filepath.Join(h, "git"), 0700))
				t.Setenv("PATH", h+":"+os.Getenv("PATH"))
			}
			r := scan.Run(h, appdir.Config{}, []string{main, wt, filepath.Join(wt, "src")})
			r.InteractiveDefaults(nil)
			var tree scan.Item
			for _, i := range r.Items {
				if i.Path == wt {
					tree = i
				}
				if (mode == "deps" || mode == "youngDeps") && i.Kind == scan.Dependency || mode == "build" && i.Kind == scan.Build {
					if i.DefaultSelected != (mode != "youngDeps") || SafeDefault(i) {
						t.Fatal(i.DefaultSelected, i.Protected, i.ProjectActivity, i.NoRecord)
					}
					return
				}
			}
			if tree.Path == "" || mode == "deps" || mode == "youngDeps" || mode == "build" {
				t.Fatal("missing")
			}
			policy := safety.Policy{Home: h, Roots: r.Roots}
			if mode == "sessionData" || mode == "localAuth" || mode == "changedExample" || mode == "settings" || mode == "nested" || mode == "detached" || mode == "recent" {
				if tree.Protected == "" {
					t.Fatal("unprotected")
				}
				return
			}
			if mode == "failedStatus" {
				if !strings.Contains(tree.Protected, "Git 状态命令失败") {
					t.Fatal(tree.Protected)
				}
				return
			}
			if tree.Protected != "" || tree.DefaultSelected {
				t.Fatal(tree.Protected)
			}
			if mode == "lateOther" || mode == "lateLock" || mode == "lateNested" {
				switch mode {
				case "lateOther":
					write(wt, "src/file", "manual")
				case "lateLock":
					git(main, "worktree", "lock", wt)
				case "lateNested":
					git(wt, "init", ".verify/repo")
				}
				if policy.Delete(t.Context(), tree).Error == "" {
					t.Fatal("late change ignored")
				}
				if _, err := os.Stat(wt); err != nil {
					t.Fatal(err)
				}
				return
			}
			if mode == "late" {
				write(wt, "package-lock.json", "{}")
				if policy.Delete(t.Context(), tree).Error == "" {
					t.Fatal("changed lock removed")
				}
				return
			}
			trash := fake || indexed || mode == "peerMeta" || mode == "array" || mode == "ignoredOnly" || mode == "staged" || mode == "dirty"
			if (tree.DeleteMode == scan.Trash) != trash {
				t.Fatal(tree.DeleteMode)
			}
			if mode == "dirty" && (tree.DirtyFiles != 2 || tree.Unpushed != 2 || len(tree.IgnoredPaths) != 1 || tree.IgnoredPaths[0] != ".verify/") {
				t.Fatal(tree.Notice)
			}
			if trash || mode == "flags" || mode == "root" || mode == "t3" {
				unattended := tree
				unattended.Unattended = true
				if policy.Delete(t.Context(), unattended).Error == "" {
					t.Fatal("unattended removal")
				}
			}
			if mode == "failedAcquire" {
				l, err := scan.NewTreeLock(t.Context(), tree)
				must(err)
				real, err := exec.LookPath("git")
				must(err)
				t.Setenv("REAL_GIT", real)
				t.Setenv("MAIN", main)
				t.Setenv("TREE", wt)
				write(h, "git", `#!/bin/sh
case "$*" in
 *"worktree lock "*) "$REAL_GIT" "$@" || exit 2; exit 1;;
 *"worktree unlock "*) "$REAL_GIT" -C "$MAIN" worktree unlock "$TREE"; "$REAL_GIT" -C "$MAIN" worktree lock --reason OTHER "$TREE";;
esac
exec "$REAL_GIT" "$@"`)
				must(os.Chmod(filepath.Join(h, "git"), 0700))
				t.Setenv("PATH", h+":"+os.Getenv("PATH"))
				if err = l.Acquire(t.Context()); err == nil || !strings.Contains(err.Error(), "手动解锁") {
					t.Fatal(err)
				}
				b, err := os.ReadFile(filepath.Join(l.Meta, "locked"))
				must(err)
				if strings.TrimSpace(string(b)) != l.Reason {
					t.Fatal("failed acquire released a lock")
				}
				write(l.Meta, "locked", "OTHER\n")
				if l.Release(t.Context()) == nil {
					t.Fatal("accepted foreign lock")
				}
				b, err = os.ReadFile(filepath.Join(l.Meta, "locked"))
				must(err)
				if string(b) != "OTHER\n" {
					t.Fatal("foreign lock changed")
				}
				return
			}
			if strings.HasPrefix(mode, "race") {
				real, e := exec.LookPath("git")
				must(e)
				t.Setenv("REAL_GIT", real)
				t.Setenv("WT", wt)
				t.Setenv("CASE", mode)
				write(h, "git", `#!/bin/sh
case "$CASE:$*" in raceNote:*"restore --worktree"*|raceLock:*"worktree remove"*) exec "$REAL_GIT" "$@";; esac
case "$*" in
 *"restore --worktree"*|*"worktree remove"*|*".ajk-deleting-"*"status "*)
 dir="$WT"; if [ ! -d "$dir" ];then dir="$2";fi
 if [ "$CASE" = raceLock ];then echo unique >"$dir/package-lock.json";else mkdir -p "$dir/.verify";echo unique >"$dir/.verify/note";fi;;
esac
exec "$REAL_GIT" "$@"`)
				must(os.Chmod(filepath.Join(h, "git"), 0700))
				t.Setenv("PATH", h+":"+os.Getenv("PATH"))
				result := policy.Delete(t.Context(), tree)
				name := "package-lock.json"
				if mode == "raceNote" {
					name = ".verify/note"
				}
				b, e := os.ReadFile(filepath.Join(wt, name))
				if e != nil || string(b) != "unique\n" || result.Error == "" {
					t.Fatal(result, e)
				}
				return
			}
			paths, e := appdir.Resolve()
			must(e)
			p := Plan{Items: []Choice{{Item: tree, Selected: true}}}
			p.RunID = "fixture"
			p.Total()
			original, e := os.Stat(wt)
			must(e)
			must(p.Execute(t.Context(), paths, policy, io.Discard, nil))
			if trash {
				actual, e := os.Stat(p.Items[0].Result.TrashPath)
				must(e)
				if !os.SameFile(original, actual) {
					t.Fatal("directory identity changed")
				}
			}
			if _, e := os.Stat(wt); !os.IsNotExist(e) {
				t.Fatal(p.Items[0].Result)
			}
			if !trash {
				if _, e := os.Stat(filepath.Join(main, ".git/worktrees/topic")); !os.IsNotExist(e) {
					t.Fatal("registration remains")
				}
			}
			if mode == "unpublished" || mode == "dirty" {
				if strings.TrimSpace(git(main, "rev-parse", "refs/heads/topic")) != tree.Head {
					t.Fatal("branch lost")
				}
			}
			if trash {
				if p.TrashBytes == nil || *p.TrashBytes <= 0 || !strings.Contains(git(main, "worktree", "list"), wt) {
					t.Fatal("history or registration")
				}
				meta := filepath.Join(main, ".git/worktrees/topic")
				if indexed {
					if _, e := os.Stat(filepath.Join(meta, "locked")); e != nil {
						t.Fatal(e)
					}
					if mode == "changedLock" || mode == "missingMeta" {
						if mode == "changedLock" {
							write(meta, "locked", "owner\n")
						} else {
							must(os.RemoveAll(meta))
						}
						if _, e := history.Undo(paths.HistoryFile(), p.RunID); e == nil {
							t.Fatal("unexpected undo")
						}
						if mode == "changedLock" {
							b, e := os.ReadFile(filepath.Join(meta, "locked"))
							if e != nil || string(b) != "owner\n" {
								t.Fatal("foreign lock changed")
							}
						}
						return
					}
					if moved {
						dest := p.Items[0].Result.TrashPath
						folder := filepath.Join(filepath.Dir(dest), "archive")
						if mode == "outsideTrash" {
							folder = filepath.Join(h, "elsewhere")
						}
						must(os.Mkdir(folder, 0700))
						other := filepath.Join(folder, "moved")
						must(os.Rename(dest, other))
						scan.Run(h, appdir.Config{}, []string{main})
						if _, e := os.Stat(filepath.Join(meta, "locked")); e != nil {
							t.Fatal("released while moved")
						}
						must(os.Rename(other, dest))
					}
					if mode == "emptyTrash" {
						scan.Run(h, appdir.Config{}, []string{main})
						if _, e := os.Stat(filepath.Join(meta, "locked")); e != nil {
							t.Fatal("released before empty")
						}
						must(os.RemoveAll(p.Items[0].Result.TrashPath))
						scan.Run(h, appdir.Config{}, []string{main})
						if _, e := os.Stat(filepath.Join(meta, "locked")); e != nil {
							t.Fatal("emptying trash must not unlock by path")
						}
						return
					}
					if mode == "goneIndex" {
						must(os.Remove(filepath.Join(meta, "index")))
						if _, e := history.Undo(paths.HistoryFile(), p.RunID); e == nil {
							t.Fatal("false undo")
						}
						return
					}
					git(main, "worktree", "prune", "--expire", "now")
					git(main, "prune", "--expire", "now")
				}
				if _, err := history.Undo(paths.HistoryFile(), p.RunID); err == nil {
					t.Fatal("expected manual unlock")
				}
				runsBefore, err := history.Read(paths.HistoryFile())
				must(err)
				if !runsBefore[0].Undoable || runsBefore[0].UndoneTrashBytes != 0 {
					t.Fatal("missing retry")
				}
				if mode == "retryUnlock" {
					git(main, "worktree", "unlock", wt)
					git(main, "worktree", "lock", "--reason", "OTHER", wt)
					if _, err := history.Undo(paths.HistoryFile(), p.RunID); err == nil {
						t.Fatal("accepted replacement lock")
					}
					b, err := os.ReadFile(filepath.Join(meta, "locked"))
					must(err)
					if strings.TrimSpace(string(b)) != "OTHER" {
						t.Fatal("foreign lock removed")
					}
				}
				git(main, "worktree", "unlock", wt)
				_, e = history.Undo(paths.HistoryFile(), p.RunID)
				if indexed && (git(wt, "show", ":src/file") != "staged-only" || strings.Contains(git(main, "worktree", "list", "--porcelain"), "locked")) {
					t.Fatal("index or lock")
				}
				must(e)
				events, err := history.Detail(paths.HistoryFile(), p.RunID)
				must(err)
				runs, err := history.Read(paths.HistoryFile())
				must(err)
				if len(events) != 1 || !events[0].Undone || len(runs) != 1 || runs[0].UndoneTrashBytes != *p.TrashBytes {
					t.Fatal("missing undo receipt")
				}
				if fake {
					b, e := os.ReadFile(filepath.Join(wt, "src", mode))
					if e != nil || string(b) != "unique user data" {
						t.Fatal("lost user data")
					}
				}
				if git(wt, "status", "--porcelain", "--ignored") != before {
					t.Fatal("status changed")
				}
			}
		})
	}
}
