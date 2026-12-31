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
	return startIn(t, exe, "")
}

func startIn(t *testing.T, exe, dir string) (stop func()) {
	t.Helper()
	c := exec.Command(exe, "-n", "60", "127.0.0.1")
	c.Dir = dir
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

// A server is started from elsewhere and works in the project. What it serves is
// not ticked, and what it stands in may not go.
func TestWindowsWorksInProject(t *testing.T) {
	p, _, _, find := project(t)
	item := find()
	look := func(where string, busy bool, said string) {
		t.Helper()
		ins := NewInspector(t.Context(), p)
		if got := ins.ProjectBusy(item); got != busy {
			t.Errorf("%s: busy %v (process snapshot error: %v)", where, got, ins.snapshotError)
		}
		if got := ins.Inspect(t.Context(), item); got != said {
			t.Errorf("%s: %q (process snapshot error: %v)", where, got, ins.snapshotError)
		}
	}
	root := filepath.Dir(item.Path)
	look("nobody", false, "")
	for dir, said := range map[string]string{root: "", strings.ToUpper(root): "", item.Path: "正被占用", filepath.Join(item.Path, "esbuild"): "正被占用"} {
		stop := startIn(t, "ping.exe", dir)
		look(dir, true, said)
		stop()
	}
	stop := startIn(t, "ping.exe", filepath.Dir(root))
	look("the folder above", false, "")
	stop()
	t.Chdir(root)
	look("AJK itself", false, "")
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

// An executable in a pnpm store can keep its other link from being removed.
func TestWindowsRunsUnderAnotherName(t *testing.T) {
	p, home, exe, find := project(t)
	other := filepath.Join(home, "store", "esbuild.exe")
	must(t, os.MkdirAll(filepath.Dir(other), 0700))
	must(t, os.Link(exe, other))
	item := find()
	before := count(t, item.Path)
	stop := start(t, other)
	waitForUse := func(want bool) {
		t.Helper()
		end := time.Now().Add(5 * time.Second)
		for {
			file, err := check.InUse(t.Context(), item.Path)
			if err == nil && (file != "") == want {
				return
			}
			if time.Now().After(end) {
				t.Fatalf("process use %q, error %v; wanted active=%t", file, err, want)
			}
			time.Sleep(25 * time.Millisecond)
		}
	}
	waitForUse(true)
	reject(t, p, item, "正被占用")
	if got := count(t, item.Path); got != before {
		t.Fatal("files left:", got, "of", before)
	}
	stop()
	waitForUse(false)
	if got := p.Delete(t.Context(), item); got.Error != "" {
		t.Fatal(got.Error)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatal(err)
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

// What is read-only may not be written to by anybody, running or not.
func TestWindowsLoadedReadOnly(t *testing.T) {
	for _, name := range []string{"native.node", "native.dll", "native.bin"} {
		p, _, exe, find := project(t)
		dll := place(t, "version.dll", filepath.Join(filepath.Dir(exe), name))
		must(t, os.Chmod(dll, 0400))
		must(t, os.Chmod(exe, 0400))
		t.Cleanup(func() { _, _ = os.Chmod(dll, 0600), os.Chmod(exe, 0600) })
		item := find()
		before := count(t, item.Path)
		h, err := windows.LoadLibrary(dll)
		must(t, err)
		reject(t, p, item, `正被占用 "esbuild\bin\`+name)
		must(t, windows.FreeLibrary(h))
		stop := start(t, exe)
		if file, err := check.Running(t.Context(), item.Path); file != exe || err != nil {
			t.Error(file, err)
		}
		if got := count(t, item.Path); got != before {
			t.Fatal("files left:", got, "of", before)
		}
		stop()
		if got := p.Delete(t.Context(), item); got.Error != "" {
			t.Fatal(got.Error)
		}
	}
}

// The same with a second name, and with a path most programs cannot use.
func TestWindowsReadOnlyElsewhere(t *testing.T) {
	dir := t.TempDir()
	deep := filepath.Join(dir, "in", strings.Repeat("d", 120), strings.Repeat("e", 120))
	must(t, os.MkdirAll(deep, 0700))
	dll := place(t, "version.dll", filepath.Join(dir, "store", "a.dll"))
	must(t, os.Link(dll, filepath.Join(dir, "in", "a.dll")))
	b, err := os.ReadFile(dll)
	must(t, err)
	far := filepath.Join(deep, "b.dll")
	must(t, os.WriteFile(far, b, 0400))
	must(t, os.Chmod(dll, 0400))
	t.Cleanup(func() { _, _ = os.Chmod(dll, 0600), os.Chmod(far, 0600) })
	h, err := windows.LoadLibrary(dll)
	must(t, err)
	defer func() {
		if h != 0 {
			windows.FreeLibrary(h)
		}
	}()
	look := func(want string) {
		t.Helper()
		if file, err := check.Running(t.Context(), filepath.Join(dir, "in")); file != want || err != nil {
			t.Fatal(file, err)
		}
	}
	look(filepath.Join(dir, "in", "a.dll"))
	must(t, windows.FreeLibrary(h))
	h = 0
	look("")
	k, err := windows.LoadLibrary(`\\?\` + far)
	must(t, err)
	look(far)
	must(t, windows.FreeLibrary(k))
	look("")
}

// git would delete the files up to the one that is open, or all of them when a
// terminal stands in a folder. Delete tries a rename first, which tells of both.
// What is opened after that is noticed right before git starts.
func TestWindowsWorktreeInUse(t *testing.T) {
	p, wt, _ := tree(t, "[core]\nautocrlf = false\n")
	sub := filepath.Join(wt, "node_modules", "native")
	file := filepath.Join(sub, "index.js")
	write(t, file, "x")
	item := listed(t, p, wt)
	if item.Protected != "" {
		t.Fatal(item.Protected)
	}
	before := count(t, wt)
	hold := func(path string) func() {
		name, err := windows.UTF16PtrFromString(path)
		must(t, err)
		h, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
		must(t, err)
		return func() { must(t, windows.CloseHandle(h)) }
	}
	for _, path := range []string{file, sub, wt} { // a folder is held like this by who works in it
		release := hold(path)
		if got, err := check.InUse(t.Context(), wt); got != path || err != nil {
			t.Error(got, err)
		}
		reject(t, p, item, "可能被占用")
		if err := scan.RemoveWorktree(t.Context(), p.Home, item, nil, nil); err == nil || !strings.Contains(err.Error(), "正被占用 \""+path+"\"") {
			t.Error(path, err)
		}
		if got := count(t, wt); got != before {
			t.Fatal("files left:", got, "of", before)
		}
		release()
	}
	removed(t, p, item)
}
