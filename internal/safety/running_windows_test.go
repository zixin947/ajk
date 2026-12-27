package safety

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/safety/check"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

// place copies a program or library of the system into a folder.
func place(t *testing.T, from, to string) string {
	t.Helper()
	dir, err := windows.GetSystemDirectory()
	must(t, err)
	b, err := os.ReadFile(filepath.Join(dir, from))
	must(t, err)
	must(t, os.MkdirAll(filepath.Dir(to), 0700))
	must(t, os.WriteFile(to, b, 0700))
	return to
}

// start runs a copy of ping, which waits, and gives back how to end it.
func start(t *testing.T, exe string) (stop func()) {
	t.Helper()
	c := exec.Command(exe, "-n", "60", "127.0.0.1")
	must(t, c.Start())
	over := false
	stop = func() {
		if !over {
			over = true
			_ = c.Process.Kill()
			_ = c.Wait()
			time.Sleep(200 * time.Millisecond) // the file is let go a little later
		}
	}
	t.Cleanup(stop)
	return stop
}

func count(t *testing.T, dir string) (n int) {
	t.Helper()
	must(t, filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			n++
		}
		return err
	}))
	return n
}

// project has dependencies with a program in them, as esbuild is.
func project(t *testing.T) (p Policy, home, exe string, find func() scan.Item) {
	t.Helper()
	home, err := filepath.EvalSymlinks(testenv.Home(t))
	must(t, err)
	root := filepath.Join(home, "code", "app")
	exe = place(t, "ping.exe", filepath.Join(root, "node_modules", "esbuild", "bin", "esbuild.exe"))
	for i := range 20 {
		must(t, os.WriteFile(filepath.Join(root, "node_modules", "esbuild", fmt.Sprint(i, ".js")), []byte("x"), 0600))
	}
	must(t, os.WriteFile(filepath.Join(root, "package.json"), []byte(`{"dependencies":{"esbuild":"1"}}`), 0600))
	must(t, os.WriteFile(filepath.Join(root, "package-lock.json"), []byte("{}"), 0600))
	p = Policy{Home: home, Roots: []string{root}}
	return p, home, exe, func() scan.Item {
		t.Helper()
		r := scan.Run(home, appdir.Config{}, p.Roots)
		if len(r.Items) != 1 {
			t.Fatal(r.Items)
		}
		return r.Items[0]
	}
}

// Windows lets the folder of a running program be renamed. Then everything in it
// went but the program.
func TestWindowsRunningProgram(t *testing.T) {
	p, _, exe, find := project(t)
	item := find()
	before := count(t, item.Path)
	stop := start(t, exe)
	ins := NewInspector(t.Context(), p)
	if got := ins.Inspect(t.Context(), item); got != "正被占用" {
		t.Error("the list says", got)
	}
	if !ins.ProjectBusy(item) {
		t.Error("it would be ticked")
	}
	reject(t, p, item, "正被占用")
	if got := count(t, item.Path); got != before {
		t.Fatal("files left:", got, "of", before)
	}
	stop()
	if got := p.Delete(t.Context(), item); got.Error != "" {
		t.Fatal(got.Error)
	}
	if _, err := os.Lstat(item.Path); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

// A library is loaded by a program that lies elsewhere, so no list of programs
// tells of it.
func TestWindowsLoadedLibrary(t *testing.T) {
	p, _, exe, find := project(t)
	dll := place(t, "version.dll", filepath.Join(filepath.Dir(exe), "native.node"))
	item := find()
	before := count(t, item.Path)
	h, err := windows.LoadLibrary(dll)
	must(t, err)
	reject(t, p, item, "native.node")
	if got := count(t, item.Path); got != before {
		t.Fatal("files left:", got, "of", before)
	}
	must(t, windows.FreeLibrary(h))
	if got := p.Delete(t.Context(), item); got.Error != "" {
		t.Fatal(got.Error)
	}
}

// A program that starts after the last look is noticed once the folder has its
// new name, and gets the old one back.
func TestWindowsStartedMeanwhile(t *testing.T) {
	p, _, exe, find := project(t)
	item := find()
	before, real := count(t, item.Path), inUse
	t.Cleanup(func() { inUse = real })
	looks := 0
	inUse = func(ctx context.Context, dir string) error {
		err := real(ctx, dir)
		if looks++; looks == 1 {
			start(t, exe)
		}
		return err
	}
	item.RestoreProof = item.RecoveryProof()
	// The list of programs would tell of this one already, so it stays empty.
	got := p.applyBatch(t.Context(), item, (*os.Root).RemoveAll, &Batch{policy: p, read: func(context.Context, Policy) *Inspector {
		return &Inspector{Policy: p, paths: map[string]bool{}}
	}}, func(Result) error { return nil })
	if !strings.Contains(got.Error, "正被占用") || got.StagingPath != "" || looks != 2 {
		t.Fatal(got, looks)
	}
	if got := count(t, item.Path); got != before {
		t.Fatal("files left:", got, "of", before)
	}
}

// pnpm gives the same file a name in every project. One that runs elsewhere does
// not keep this name from being deleted.
func TestWindowsRunsUnderAnotherName(t *testing.T) {
	p, home, exe, find := project(t)
	other := filepath.Join(home, "store", "esbuild.exe")
	must(t, os.MkdirAll(filepath.Dir(other), 0700))
	must(t, os.Link(exe, other))
	item := find()
	start(t, other)
	if got := p.Delete(t.Context(), item); got.Error != "" {
		t.Fatal(got.Error)
	}
	if _, err := os.Lstat(item.Path); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

// To look leaves no trace, and what may not be written to is not taken for busy.
func TestWindowsLookingChangesNothing(t *testing.T) {
	dir := t.TempDir()
	exe := place(t, "ping.exe", filepath.Join(dir, "a.exe"))
	locked := place(t, "ping.exe", filepath.Join(dir, "b.exe"))
	old := time.Now().Add(-time.Hour)
	must(t, os.Chtimes(exe, old, old))
	must(t, os.Chmod(locked, 0400))
	t.Cleanup(func() { _ = os.Chmod(locked, 0600) })
	was, err := os.Stat(exe)
	must(t, err)
	if file, err := check.Running(t.Context(), dir); file != "" || err != nil {
		t.Fatal(file, err)
	}
	now, err := os.Stat(exe)
	must(t, err)
	if !now.ModTime().Equal(was.ModTime()) || now.Size() != was.Size() {
		t.Fatal(was.ModTime(), now.ModTime())
	}
}

// git deletes a worktree file by file, so it has to be asked before.
func TestWindowsLoadedInWorktree(t *testing.T) {
	p, wt, _ := tree(t, "[core]\nautocrlf = false\n")
	dll := place(t, "version.dll", filepath.Join(wt, "node_modules", "native", "native.node"))
	write(t, filepath.Join(wt, "node_modules", "native", "index.js"), "x")
	item := listed(t, p, wt)
	if item.Protected != "" {
		t.Fatal(item.Protected)
	}
	before := count(t, wt)
	h, err := windows.LoadLibrary(dll)
	must(t, err)
	reject(t, p, item, "native.node")
	if got := count(t, wt); got != before {
		t.Fatal("files left:", got, "of", before)
	}
	must(t, windows.FreeLibrary(h))
	removed(t, p, item)
}
