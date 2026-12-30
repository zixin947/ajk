package scan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/testenv"
)

func TestFinderActivity(t *testing.T) {
	testenv.AgedOutputs(t, &OutputEntryTime)
	for _, tc := range []struct {
		path   string
		recent string
		want   bool
	}{
		// Chtimes can't backdate ctime. Use empty subdirectories for the
		// Finder-only cases and keep freshly copied siblings as controls.
		{"quiet/.DS_Store", "", true},
		{"src/quiet/.localized", "", true},
		{"node_modules/quiet/.DS_Store", "", true},
		{"node_modules/a/quiet/.localized", "", true},
		{".DS_Store", "", false},
		{"src/.localized", "", false},
		{"node_modules/.DS_Store", "", false},
		{"node_modules/a/.localized", "", false},
		{"node_modules/a/.DS_Store", "src/index.ts", false},
		{".DS_Store", "package-lock.json", false},
		{"node_modules/a/.DS_Store", "node_modules/a/index.js", false},
		{"node_modules/a/.DS_Store", "node_modules/a", false},
		{".localized", ".git/HEAD", false},
		{"node_modules/quiet/.DS_Store", "agent", false},
		{"node_modules/quiet/.DS_Store", "unknown", false},
		{"node_modules/a/.DS_Store.bak", "", false},
	} {
		t.Run(tc.path+"-"+tc.recent, func(t *testing.T) {
			h := sandbox(t)
			project := filepath.Join(h, "code", "example")
			mkdir(t, filepath.Dir(filepath.Join(project, tc.path)))
			old := time.Now().Add(-160 * 24 * time.Hour)
			for _, name := range []string{"package.json", "package-lock.json", "src/index.ts", "node_modules/a/package.json", "node_modules/a/index.js"} {
				write(t, filepath.Join(project, name), "{}")
			}
			if err := filepath.Walk(project, func(p string, _ os.FileInfo, err error) error {
				if err != nil {
					return err
				}
				return os.Chtimes(p, old, old)
			}); err != nil {
				t.Fatal(err)
			}
			testenv.Remember(t, "test", project)
			write(t, filepath.Join(project, tc.path), "finder")
			switch tc.recent {
			case "node_modules/a":
				at := time.Now().Add(-time.Minute)
				if err := os.Chtimes(filepath.Join(project, tc.path), at, at); err != nil {
					t.Fatal(err)
				}
			case "", "agent", "unknown":
			default:
				write(t, filepath.Join(project, tc.recent), "{}")
			}
			r := Run(h, appdir.Config{}, []string{project})
			if len(r.Items) != 1 || r.Items[0].DefaultSelected || r.Items[0].NoRecord {
				t.Fatal("raw plan changed", r.Items)
			}
			if tc.recent == "agent" {
				veto([]*Item{&r.Items[0]}, time.Now().Add(-time.Hour))
			}
			if tc.recent == "unknown" {
				veto([]*Item{&r.Items[0]}, time.Time{})
			}
			if tc.recent == "" {
				// Simulate the status-change clock aging past the anti-copy window.
				for _, aged := range []bool{false, true} {
					noRecord := Result{Items: []Item{r.Items[0]}}
					now := time.Now()
					if aged {
						now = now.Add(31 * 24 * time.Hour)
					}
					noRecord.Items[0].markNoRecord(true, now)
					noRecord.InteractiveDefaults(nil)
					if noRecord.Items[0].DefaultSelected != (aged && tc.want) {
						t.Fatalf("unrecorded project aged=%v: %+v", aged, noRecord.Items[0])
					}
				}
			}
			r.InteractiveDefaults(nil)
			i := r.Items[0]
			if i.DefaultSelected != tc.want || tc.want && (!i.InteractiveOnly || !i.LastActivity.Equal(old) || i.ProjectActivity != old.UTC().Format(time.RFC3339Nano)) {
				t.Fatalf("want=%v got=%+v", tc.want, i)
			}
		})
	}
}

func TestFinderTime(t *testing.T) {
	at := time.Now()
	if !finderTime(at, at.Add(-3*time.Second)) || !finderTime(at, at.Add(3*time.Second)) || finderTime(at, at.Add(-4*time.Second)) || finderTime(at, at.Add(4*time.Second)) {
		t.Fatal("unexpected Finder window")
	}
}

func TestFinderOnlyHasNoIdleEvidence(t *testing.T) {
	h := sandbox(t)
	root := filepath.Join(h, "code/demo")
	write(t, filepath.Join(root, "package.json"), "{}")
	write(t, filepath.Join(root, ".turbo/.DS_Store"), "view")
	old := time.Now().Add(-180 * 24 * time.Hour)
	for _, name := range []string{"package.json", ".turbo", ".turbo/.DS_Store"} {
		if err := os.Chtimes(filepath.Join(root, name), old, old); err != nil {
			t.Fatal(err)
		}
	}
	testenv.Remember(t, "test", root)
	r := Run(h, appdir.Config{}, []string{root})
	if len(r.Items) != 1 || !r.Items[0].DefaultSelected {
		t.Fatal("raw clock changed", r.Items)
	}
	r.InteractiveDefaults(nil)
	if r.Items[0].DefaultSelected || r.ReclaimableBytes != 0 {
		t.Fatal("Finder metadata alone cannot establish age")
	}
}

func TestFinderRewrite(t *testing.T) {
	testenv.AgedOutputs(t, &OutputEntryTime)
	for _, name := range []string{".DS_Store", ".localized"} {
		t.Run(name, func(t *testing.T) {
			h := sandbox(t)
			project := filepath.Join(h, "code", "example")
			root := filepath.Join(project, "node_modules/quiet")
			mkdir(t, root)
			for _, file := range []string{"package.json", "package-lock.json", "node_modules/pkg/index.js"} {
				write(t, filepath.Join(project, file), "{}")
			}
			old := time.Now().Add(-160 * 24 * time.Hour)
			if err := filepath.Walk(project, func(path string, _ os.FileInfo, err error) error {
				if err != nil {
					return err
				}
				return os.Chtimes(path, old, old)
			}); err != nil {
				t.Fatal(err)
			}
			testenv.Remember(t, "test", project)
			finder := filepath.Join(root, name)
			write(t, finder, "created")
			info, err := os.Stat(root)
			if err != nil {
				t.Fatal(err)
			}
			// Simulate a second write without sleeping or touching the directory.
			write(t, finder, "updated")
			later := info.ModTime().Add(27 * time.Second)
			if err := os.Chtimes(finder, later, later); err != nil {
				t.Fatal(err)
			}
			check := func(want bool) {
				t.Helper()
				r := Run(h, appdir.Config{}, []string{project})
				if len(r.Items) != 1 || r.Items[0].DefaultSelected {
					t.Fatal("unattended selection changed")
				}
				r.InteractiveDefaults(nil)
				if got := r.Items[0].DefaultSelected; got != want {
					t.Errorf("interactive default = %v, want %v", got, want)
				}
			}
			check(true)
			i := Item{Path: root, Kind: Dependency, ReviewedAt: info.ModTime().Add(-time.Minute)}
			if !i.finderDirectoryChange(root, info) {
				t.Error("missed creation after review")
			}
			// The birth time matches the directory but predates confirmation.
			// The later write must not be used to authorize that match.
			i.ReviewedAt = info.ModTime().Add(time.Second)
			setDir := func(at time.Time) os.FileInfo {
				if err := os.Chtimes(root, at, at); err != nil {
					t.Fatal(err)
				}
				st, err := os.Stat(root)
				if err != nil {
					t.Fatal(err)
				}
				return st
			}
			real := filepath.Join(root, "new.js")
			write(t, real, "new")
			at := info.ModTime().Add(10 * time.Second)
			if err := os.Chtimes(real, at, at); err != nil {
				t.Fatal(err)
			}
			changed, err := os.Stat(real)
			if err != nil || !i.ChangedAfterReview(changed) {
				t.Fatal("real file missed after review", err)
			}
			if i.finderDirectoryChange(root, setDir(info.ModTime().Add(2*time.Second))) {
				t.Error("pre-review creation hid a real change")
			}
			if i.finderDirectoryChange(root, setDir(info.ModTime().Add(10*time.Second))) {
				t.Error("unrelated directory change ignored")
			}
			check(false)
		})
	}
}

func TestFinderBirthFallback(t *testing.T) {
	file := &metadata{}
	at := time.Unix(1000, 0)
	file.stat.Mtimespec.Sec = at.Unix()
	if !finderWrite(at, file, time.Time{}) || finderWrite(time.Unix(1, 0), file, time.Time{}) {
		t.Fatal("missing birth time must leave only the modification time")
	}
	file.stat.Birthtimespec.Sec = at.Unix() - 27
	if !finderWrite(at, file, at.Add(-time.Second)) || !finderWrite(at.Add(-27*time.Second), file, at.Add(-28*time.Second)) {
		t.Fatal("expected either matching timestamp after review")
	}
}

func TestFinderMovedFiles(t *testing.T) {
	for _, name := range []string{"src", "node_modules", "node_modules/pkg", "dist", "dist/assets"} {
		t.Run(name, func(t *testing.T) {
			h := sandbox(t)
			project := filepath.Join(h, "code", "example")
			for _, file := range []string{"package.json", "package-lock.json", "src/main.js", "node_modules/pkg/index.js", "dist/assets/index.js"} {
				write(t, filepath.Join(project, file), "{}")
			}
			dir := filepath.Join(project, name)
			old := time.Now().Add(-160 * 24 * time.Hour)
			if err := filepath.Walk(project, func(p string, _ os.FileInfo, err error) error {
				if err != nil {
					return err
				}
				return os.Chtimes(p, old, old)
			}); err != nil {
				t.Fatal(err)
			}
			testenv.Remember(t, "test", project)
			src := filepath.Join(h, "note.txt")
			write(t, src, "keep")
			if err := os.Chtimes(src, old, old); err != nil {
				t.Fatal(err)
			}
			i := Item{Path: dir, Kind: Build, ReviewedAt: time.Now().Add(-time.Second)}
			if err := os.Rename(src, filepath.Join(dir, "note.txt")); err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(dir, ".DS_Store"), "finder")
			info, err := os.Stat(dir)
			if err != nil {
				t.Fatal(err)
			}
			if i.finderDirectoryChange(dir, info) {
				t.Error("Finder hid a moved file at execution")
			}
			r := Run(h, appdir.Config{}, []string{project})
			r.InteractiveDefaults(nil)
			if len(r.Items) != 2 {
				t.Fatal(r.Items)
			}
			for _, v := range r.Items {
				if name == "src" || strings.HasPrefix(name, filepath.Base(v.Path)) {
					if v.DefaultSelected || !v.LastActivity.After(old) && v.ProjectActivity == old.UTC().Format(time.RFC3339Nano) {
						t.Error("missing status change for", name, v.Path)
					}
				}
			}
		})
	}
}

func TestOutputDirectoryClock(t *testing.T) {
	for _, both := range []bool{false, true} {
		root := filepath.Join(sandbox(t), "dist")
		child := filepath.Join(root, "archive")
		mkdir(t, child)
		old := time.Now().Add(-45 * 24 * time.Hour)
		if both {
			write(t, filepath.Join(child, ".DS_Store"), "")
			write(t, filepath.Join(root, ".DS_Store"), "")
		} else {
			for _, p := range []string{child, root} {
				if err := os.Chtimes(p, old, old); err != nil {
					t.Fatal(err)
				}
			}
		}
		r := Result{Items: []Item{{Kind: Build, Path: root}}}
		measure(&r, func(int) {})
		if !r.Items[0].outputWork.After(old) {
			t.Errorf("lost directory ctime, both=%v", both)
		}
	}
}

func TestOutputInPlace(t *testing.T) {
	root := sandbox(t)
	file := filepath.Join(root, "app.js")
	write(t, file, "old")
	old := time.Now().Add(-45 * 24 * time.Hour)
	item := Item{Kind: Build, Path: root, ReviewedAt: time.Now().Add(-time.Second)}
	write(t, file, "new")
	if err := os.Chtimes(file, old, old); err != nil {
		t.Fatal(err)
	}
	for _, count := range []int{1, 2} {
		if count == 2 {
			if err := os.Link(file, filepath.Join(root, "other")); err != nil {
				t.Fatal(err)
			}
		}
		for _, read := range []func(string) ([]os.DirEntry, error){bulkRead, os.ReadDir} {
			entries, e := read(root)
			if e != nil {
				t.Fatal(e)
			}
			for _, d := range entries {
				if d.Name() != "app.js" {
					continue
				}
				info, e := d.Info()
				if e != nil {
					t.Fatal(e)
				}
				part := tally{item: &item, shared: links{}}
				part.entry(file, d, 1)
				if part.work.After(item.ReviewedAt) != (count == 1) || item.ChangedAfterReview(info) != (count == 1) {
					t.Errorf("links=%d scan=%v review=%v", count, part.work, item.ChangedAfterReview(info))
				}
			}
		}
	}
}
