package main

import (
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func installFixture(t *testing.T, agent string) (string, string, string) {
	t.Helper()
	home, _ := filepath.EvalSymlinks(testenv.Home(t))
	versions := []string{"2.1.9", "2.1.10", "2.1.11"}
	sub := "claude"
	names := []string{"claude"}
	if agent == "cursor" {
		sub = "cursor-agent"
		versions = []string{"2026.10.01-aaa1111", "2026.10.02-bbb2222", "2026.10.03-ccc3333"}
		names = []string{"agent", "cursor-agent"}
	}
	root := filepath.Join(home, ".local/share", sub, "versions")
	bin := filepath.Join(home, ".local/bin")
	if e := os.MkdirAll(bin, 0700); e != nil {
		t.Fatal(e)
	}
	var target string
	for _, v := range versions {
		target = filepath.Join(root, v)
		if agent == "cursor" {
			target = filepath.Join(target, "cursor-agent")
		}
		if os.MkdirAll(filepath.Dir(target), 0700) != nil || os.WriteFile(target, []byte("test"), 0700) != nil {
			t.Fatal(target)
		}
	}
	if e := os.Symlink(target, filepath.Join(bin, "active")); e != nil {
		t.Fatal(e)
	}
	for _, name := range names {
		if e := os.Symlink("active", filepath.Join(bin, name)); e != nil {
			t.Fatal(e)
		}
	}
	return home, filepath.Join(root, versions[0]), target
}
func TestAgentOldVersions(t *testing.T) {
	for _, a := range []string{"claudecode", "cursor"} {
		t.Run(a, func(t *testing.T) {
			h, old, active := installFixture(t, a)
			scanAll := func() []scan.Item { return scan.Run(h, appdir.Config{}, nil).Items }
			r := scanAll()
			if len(r) != 1 || r[0].Kind != "agent-version" || r[0].Path != old || r[0].DefaultSelected || a == "claudecode" && r[0].Protected != "" || r[0].Size.Bytes != 4 {
				t.Fatal(r)
			}
			p := safety.Policy{Home: h}
			pending := filepath.Join(filepath.Dir(old), ".tmp-updating")
			if e := os.Mkdir(pending, 0700); e != nil {
				t.Fatal(e)
			}
			if len(scanAll()) != 0 || p.Delete(t.Context(), r[0]).Error == "" {
				t.Fatal("updating")
			}
			if e := os.Remove(pending); e != nil {
				t.Fatal(e)
			}
			link := filepath.Join(h, ".local/bin/active")
			if e := os.Remove(link); e != nil {
				t.Fatal(e)
			}
			if len(scanAll()) != 0 || p.Delete(t.Context(), r[0]).Error == "" {
				t.Fatal("broken link")
			}
			if e := os.Symlink(active, link); e != nil {
				t.Fatal(e)
			}
			held := old
			if a == "cursor" {
				held = filepath.Join(old, "cursor-agent")
			}
			f, e := os.Open(held)
			if e != nil {
				t.Fatal(e)
			}
			blocked := p.Delete(t.Context(), r[0])
			f.Close()
			if blocked.Error == "" {
				t.Fatal("open version removed")
			}
			if a == "cursor" {
				if r[0].DeleteMode != scan.ReportOnly || r[0].Protected == "" {
					t.Fatal("expected read-only version")
				}
				fixtureFile(t, filepath.Join(old, "my-notes.txt"), "personal")
				forged := scanAll()[0]
				forged.DeleteMode = scan.Permanent
				forged.Protected = ""
				if p.Delete(t.Context(), forged).Error == "" {
					t.Fatal("manual override")
				}
				return
			}
			if got := p.Delete(t.Context(), r[0]); got.Error != "" || got.Bytes != 4 {
				t.Fatal(got)
			}
			if _, e := os.Stat(active); e != nil {
				t.Fatal(e)
			}
			if _, e := os.Stat(old); !os.IsNotExist(e) {
				t.Fatal("old version remains")
			}
		})
	}
}
func TestOpenCodeCache(t *testing.T) {
	h, _ := filepath.EvalSymlinks(testenv.Home(t))
	cache := filepath.Join(h, ".cache/opencode")
	path := filepath.Join(cache, "node_modules")
	if e := os.MkdirAll(path, 0700); e != nil {
		t.Fatal(e)
	}
	for _, n := range []string{"version", "package.json", "node_modules/.package-lock.json"} {
		if e := os.WriteFile(filepath.Join(cache, n), []byte("ok"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	r := scan.Run(h, appdir.Config{}, nil)
	if len(r.Items) != 1 || r.Items[0].Kind != "agent-cache" || r.Items[0].DefaultSelected {
		t.Fatal(r)
	}
	i := r.Items[0]
	p := safety.Policy{Home: h}
	db := filepath.Join(path, "db.sqlite-wal")
	if e := os.WriteFile(db, []byte("keep"), 0600); e != nil {
		t.Fatal(e)
	}
	if p.Delete(t.Context(), scan.Run(h, appdir.Config{}, nil).Items[0]).Error == "" {
		t.Fatal("database removed")
	}
	if e := os.Remove(db); e != nil {
		t.Fatal(e)
	}
	i = scan.Run(h, appdir.Config{}, nil).Items[0]
	cmd := exec.Command("/bin/sleep", "90")
	cmd.Args[0] = filepath.Join(h, "opencode")
	if e := cmd.Start(); e != nil {
		t.Fatal(e)
	}
	got := p.Delete(t.Context(), i)
	cmd.Process.Kill()
	cmd.Wait()
	if !got.Skipped || got.Error == "" {
		t.Fatal(got)
	}
	if got := p.Delete(t.Context(), i); got.Error != "" {
		t.Fatal(got)
	}
	if _, e := os.Stat(filepath.Join(cache, "package.json")); e != nil {
		t.Fatal(e)
	}
}
