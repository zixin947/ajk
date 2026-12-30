package safety

import (
	"crypto/sha256"
	"fmt"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/safety/check"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestUnavailableMainChildren(t *testing.T) {
	for _, mode := range []string{"deleted", "parent", "denied", "link"} {
		t.Run(mode, func(t *testing.T) {
			h, e := filepath.EvalSymlinks(testenv.Home(t))
			must(t, e)
			parent := filepath.Join(h, "mains")
			repo := filepath.Join(parent, "main")
			wt := filepath.Join(h, "code", "wt")
			must(t, os.MkdirAll(repo, 0700))
			git := func(args ...string) {
				cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=test", "-c", "user.email=test@example.org"}, args...)...)
				if out, e := cmd.CombinedOutput(); e != nil {
					t.Fatal(e, string(out))
				}
			}
			git("init", "-b", "main")
			git("commit", "--allow-empty", "-m", "base")
			git("worktree", "add", "--detach", wt)
			for _, name := range []string{"node_modules", "dist"} {
				d := filepath.Join(wt, name)
				must(t, os.Mkdir(d, 0700))
				must(t, os.WriteFile(filepath.Join(d, ".package-lock.json"), []byte("12345"), 0600))
			}
			for _, name := range []string{"package.json", "package-lock.json"} {
				must(t, os.WriteFile(filepath.Join(wt, name), []byte("{}"), 0600))
			}
			switch mode {
			case "deleted":
				must(t, os.Rename(repo, repo+"-moved"))
			case "parent":
				must(t, os.Rename(parent, parent+"-offline"))
			case "denied":
				must(t, os.Chmod(parent, 0))
				defer os.Chmod(parent, 0700)
			case "link":
				must(t, os.Rename(filepath.Join(repo, ".git"), filepath.Join(repo, "meta")))
				must(t, os.Symlink("meta", filepath.Join(repo, ".git")))
			}
			if mode != "link" {
				must(t, os.WriteFile(filepath.Join(h, "git"), []byte("#!/bin/sh\necho unexpected > \"$HOME/called\"\nexit 1\n"), 0700))
				t.Setenv("PATH", h+":"+os.Getenv("PATH"))
			}
			r := scan.Run(h, appdir.Config{}, []string{wt})
			inspector := NewInspector(t.Context(), Policy{Home: h, Roots: r.Roots})
			counts := map[scan.Kind]int{}
			want := int64(10)
			for _, i := range r.Items {
				counts[i.Kind]++
				if i.Kind == scan.Worktree {
					if mode != "deleted" || i.WorkspaceState != "missing-main" || i.DeleteMode != scan.ReportOnly || i.DefaultSelected {
						t.Fatal(i)
					}
					want = i.Size.Bytes
					continue
				}
				if mode == "deleted" && i.Protected != "Git 状态未知" {
					t.Error("scan missed protection", i.Path)
				}
				reason := inspector.Inspect(t.Context(), i)
				if i.Size.Bytes != 5 || i.DefaultSelected || mode == "link" && reason != "" || mode != "link" && reason != "Git 状态未知" {
					t.Fatal(i, reason)
				}
			}
			if counts[scan.Dependency] != 1 || counts[scan.Build] != 1 || mode == "deleted" && counts[scan.Worktree] != 1 || r.TotalBytes != want {
				t.Fatal(counts, r.TotalBytes, want)
			}
			if _, e := os.Stat(filepath.Join(h, "called")); !os.IsNotExist(e) {
				t.Fatal("Git ran in unavailable worktree")
			}
		})
	}
}

func TestAgentVersionRollbackOnSwitch(t *testing.T) {
	h, e := filepath.EvalSymlinks(testenv.Home(t))
	must(t, e)
	dir := filepath.Join(h, ".local/share/claude/versions")
	link := filepath.Join(h, ".local/bin/claude")
	must(t, os.MkdirAll(dir, 0700))
	must(t, os.MkdirAll(filepath.Dir(link), 0700))
	for _, v := range []string{"1.0.0", "1.0.1", "1.0.2"} {
		must(t, os.WriteFile(filepath.Join(dir, v), []byte("test"), 0700))
	}
	must(t, os.Symlink(filepath.Join(dir, "1.0.2"), link))
	path := filepath.Join(dir, "1.0.0")
	fp, e := check.Capture(path)
	must(t, e)
	i := scan.Item{ID: fmt.Sprintf("%x", sha256.Sum256([]byte(path))), Kind: scan.AgentVersion, Agent: "claudecode", Path: path, Version: "1.0.0", Fingerprint: fp, Size: scan.Size{Status: "complete"}, DeleteMode: scan.Permanent, Rebuildable: true}
	p := Policy{Home: h}
	b := p.NewBatch()
	b.rename = func(root *os.Root, old, next string) error {
		must(t, root.Rename(old, next))
		must(t, os.Remove(link))
		must(t, os.Symlink(path, link))
		return nil
	}
	result := p.applyBatch(t.Context(), i, (*os.Root).RemoveAll, b, func(Result) error { return nil })
	if !result.Skipped || result.StagingPath != "" {
		t.Fatal(result)
	}
	data, e := os.ReadFile(link)
	must(t, e)
	if string(data) != "test" {
		t.Fatal("active version lost")
	}
}
