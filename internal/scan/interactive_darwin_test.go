package scan

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestInteractiveIdleAndCaches(t *testing.T) {
	for _, days := range []int{29, 30, 45} {
		at := time.Now().Add(-time.Duration(days) * 24 * time.Hour)
		i := Item{Kind: Dependency, NoRecord: true, interactiveIdle: true, Restore: "locked", Rebuildable: true, Size: Size{Bytes: 10, Status: "complete"}, LastActivity: at, ProjectActivity: at.Format(time.RFC3339Nano)}
		r := Result{Items: []Item{i, i, i, i, i}}
		r.Items[1].ProjectActivity = ""
		r.Items[2].LastActivity = time.Now()
		r.Items[3].Protected = "busy"
		r.Items[4].Restore = "none"
		r.InteractiveDefaults(nil)
		for j, v := range r.Items {
			if v.DefaultSelected != (days >= 30 && j == 0) {
				t.Errorf("day %d row %d", days, j)
			}
		}
	}
	for _, kind := range []Kind{AgentCache, AgentVersion, AgentLog, AgentSession, AgentStorage} {
		i := Item{Kind: kind, Rebuildable: true, DeleteMode: Permanent, Size: Size{Status: "complete"}}
		r := Result{Items: []Item{i, i, i}}
		r.Items[1].StorageKind = "blob"
		r.Items[2].Protected = "busy"
		r.InteractiveDefaults(nil)
		for j, v := range r.Items {
			if v.DefaultSelected != (j == 0 && i.AgentCleanup()) {
				t.Fatal(kind, j)
			}
		}
	}
}
func TestHybridNotWebOutput(t *testing.T) {
	p := t.TempDir()
	d := filepath.Join(p, "build")
	if e := os.Mkdir(d, 0700); e != nil {
		t.Fatal(e)
	}
	for _, f := range []string{"package.json", "CMakeLists.txt", "build/CMakeCache.txt"} {
		if e := os.WriteFile(filepath.Join(p, f), []byte("CMAKE_HOME_DIRECTORY:INTERNAL="+p), 0600); e != nil {
			t.Fatal(e)
		}
	}
	i := Item{Kind: Build, Path: d}
	if _, why := i.Ownership(context.Background()); why == "" {
		t.Fatal("accepted native output")
	}
}

func TestPreservedCopyAge(t *testing.T) {
	d := t.TempDir()
	i := Item{ActivityRoot: d, Path: filepath.Join(d, "node_modules")}
	if err := os.Mkdir(i.Path, 0700); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-60 * 24 * time.Hour)
	for _, path := range []string{d, i.Path} {
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	future := time.Now().Add(31 * 24 * time.Hour)
	write(t, filepath.Join(d, ".DS_Store"), "finder")
	if oldLocalProject(i, time.Now()) || !oldLocalProject(i, future) {
		t.Fatal("root without ordinary files must use the target’s own dates")
	}
	marker := filepath.Join(d, "package.json")
	write(t, marker, "{}")
	if err := os.Chtimes(marker, old, old); err != nil {
		t.Fatal(err)
	}
	if oldLocalProject(i, time.Now()) || !oldLocalProject(i, time.Now().Add(31*24*time.Hour)) {
		t.Fatal("preserved directory dates")
	}
}

func TestEmptyRootDirectoryAge(t *testing.T) {
	cutoff := time.Unix(100, 0)
	old, recent, missing := syscall.Timespec{Sec: 99}, syscall.Timespec{Sec: 101}, syscall.Timespec{}
	if !oldDirectory(old, old, cutoff) || oldDirectory(old, recent, cutoff) || oldDirectory(recent, old, cutoff) ||
		oldDirectory(missing, old, cutoff) || oldDirectory(old, missing, cutoff) {
		t.Fatal("both creation and status change must be known and older than the cutoff")
	}
	d := t.TempDir()
	i := Item{ActivityRoot: d, Path: filepath.Join(d, "node_modules")}
	future := time.Now().Add(31 * 24 * time.Hour)
	if oldLocalProject(i, future) {
		t.Fatal("missing target counted as idle")
	}
	if err := os.Symlink(t.TempDir(), i.Path); err != nil {
		t.Fatal(err)
	}
	if oldLocalProject(i, future) {
		t.Fatal("symlink counted as idle")
	}
}
