package main

import (
	"fmt"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"golang.org/x/sys/unix"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func fixtureFile(t *testing.T, path, body string) {
	t.Helper()
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(path, []byte(body), 0700); e != nil {
		t.Fatal(e)
	}
}
func TestCodexStandalone(t *testing.T) {
	h, _ := filepath.EvalSymlinks(testenv.Home(t))
	p := safety.Policy{Home: h}
	root := filepath.Join(h, ".codex/packages/standalone")
	releases := filepath.Join(root, "releases")
	suffix := "-aarch64-apple-darwin"
	for _, v := range []string{"0.1.0", "0.2.0", "0.3.0"} {
		r := filepath.Join(releases, v+suffix)
		fixtureFile(t, filepath.Join(r, "bin/codex"), "fake")
		fixtureFile(t, filepath.Join(r, "codex-package.json"), fmt.Sprintf(`{"version":"%s","target":"aarch64-apple-darwin","entrypoint":"bin/codex"}`, v))
		if e := os.Symlink("bin/codex", filepath.Join(r, "codex")); e != nil {
			t.Fatal(e)
		}
	}
	current := filepath.Join(root, "current")
	if e := os.Symlink("releases/0.3.0"+suffix, current); e != nil {
		t.Fatal(e)
	}
	identity, e := exec.Command("/usr/bin/stat", "-f", "%d %i %Fc", current).Output()
	if e != nil {
		t.Fatal(e)
	}
	history := filepath.Join(root, "selection-history")
	data := "0.3.0" + suffix + "\n0.1.0" + suffix + "\n" + string(identity)
	fixtureFile(t, history, data)
	lock := filepath.Join(root, "install.lock")
	fixtureFile(t, lock, "")
	rows := func() []scan.Item { return scan.Run(h, appdir.Config{}, nil).Items }
	r := rows()
	if len(r) != 1 || r[0].Version != "0.2.0" || r[0].DefaultSelected {
		t.Fatal(r)
	}
	i := r[0]
	fixtureFile(t, history, data+"changed")
	if len(rows()) != 0 || p.Delete(t.Context(), i).Error == "" {
		t.Fatal("changed selection")
	}
	fixtureFile(t, history, data)
	f, e := os.Open(lock)
	if e != nil {
		t.Fatal(e)
	}
	if e = unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); e != nil {
		t.Fatal(e)
	}
	if got := p.Delete(t.Context(), i); got.Error == "" {
		t.Fatal("active installer")
	}
	f.Close()
	extra := filepath.Join(i.Path, "unexpected")
	if e = os.Symlink("bin/codex", extra); e != nil {
		t.Fatal(e)
	}
	if len(rows()) != 0 {
		t.Fatal("unowned link")
	}
	os.Remove(extra)
	i = rows()[0]
	held, e := os.Open(filepath.Join(i.Path, "bin/codex"))
	if e != nil {
		t.Fatal(e)
	}
	blocked := p.Delete(t.Context(), i)
	held.Close()
	if blocked.Error == "" {
		t.Fatal("in-use release removed")
	}
	if got := p.Delete(t.Context(), i); got.Error != "" {
		t.Fatal(got)
	}
	for _, v := range []string{"0.1.0", "0.3.0"} {
		if _, e := os.Stat(filepath.Join(releases, v+suffix)); e != nil {
			t.Fatal(e)
		}
	}
}
