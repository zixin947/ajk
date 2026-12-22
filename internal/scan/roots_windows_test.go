package scan

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
)

// D:\dev and D:\tmp are ordinary folders on Windows.
func TestWindowsUnsafe(t *testing.T) {
	const home = `C:\Users\x`
	for _, path := range []string{`C:\`, `D:\`, `C:\Users`, `D:\Users`, `C:\Windows`, `D:\windows\app`, `C:\Program Files\app`, `C:\Program Files (x86)`, `C:\ProgramData\app`, `D:\$RECYCLE.BIN\app`, `C:\Users\x`, `C:\Users\x\AppData\Local\app`, `c:\users\X\.ssh`, `D:\OneDrive\app`} {
		if !windowsUnsafe(home, path) {
			t.Errorf("%s must be refused", path)
		}
	}
	for _, path := range []string{`D:\dev`, `D:\dev\app`, `D:\tmp\app`, `D:\bin\app`, `D:\run\app`, `D:\library\app`, `D:\applications\app`, `D:\system\app`, `D:\var\app`, `D:\opt`, `D:\mnt`, `D:\home`, `D:\root\app`, `J:\项目`, `C:\dev\app`, `C:\Users\x\dev\app`, `C:\Users\y\app`} {
		if windowsUnsafe(home, path) {
			t.Errorf("%s must be allowed", path)
		}
	}
}

// Where agents worked decides. The folders a Mac keeps projects in are tried
// only while no project is known.
func TestWindowsRootsFollowProjects(t *testing.T) {
	home, err := filepath.EvalSymlinks(sandbox(t))
	if err != nil {
		t.Fatal(err)
	}
	withAgents(t)
	usual, worked, added := filepath.Join(home, "code"), filepath.Join(home, "disk", "worked"), filepath.Join(home, "disk", "added")
	for _, dir := range []string{usual, filepath.Join(worked, "sub"), added} {
		mkdir(t, dir)
	}
	check := func(name string, c appdir.Config, explicit []string, discover bool, want ...string) {
		t.Helper()
		s := newScanner()
		s.home = home
		var got []string
		for _, r := range s.roots(home, c, explicit, discover) {
			got = append(got, r.Path)
		}
		if !slices.Equal(got, want) || len(s.result.Warnings) != 0 {
			t.Errorf("%s: got %q, want %q, warnings %q", name, got, want, s.result.Warnings)
		}
	}
	both := appdir.Config{Roots: []string{added}}
	check("nothing known", appdir.Config{}, nil, true, usual)
	check("added", both, nil, true, added)
	// Gone, on a drive that is not there, on the network, or not a project.
	for n, cwd := range []string{filepath.Join(home, "gone"), `Q:\gone\app`, `\\localhost\none\app`, home, `C:\`, `C:\Windows`} {
		write(t, session(home, 10+n), meta(t, cwd))
	}
	start := time.Now()
	check("no project left", appdir.Config{}, nil, true, usual)
	if spent := time.Since(start); spent > 2*time.Second {
		t.Error("a missing drive held up the scan for", spent)
	}
	write(t, session(home, 1), meta(t, filepath.Join(worked, "sub")))
	write(t, session(home, 2), meta(t, worked))
	check("worked in", appdir.Config{}, nil, true, worked)
	check("both", both, nil, true, added, worked)
	check("sessions off", both, nil, false, added)
	check("--root", both, []string{usual}, true, usual)
}
