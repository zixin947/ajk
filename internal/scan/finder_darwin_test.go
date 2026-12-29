package scan

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/testenv"
)

func TestFinderActivity(t *testing.T) {
	for _, tc := range []struct {
		path   string
		recent string
		want   bool
	}{
		{".DS_Store", "", true},
		{"src/.localized", "", true},
		{"node_modules/.DS_Store", "", true},
		{"node_modules/a/.localized", "", true},
		{"node_modules/a/.DS_Store", "src/index.ts", false},
		{".DS_Store", "package-lock.json", false},
		{"node_modules/a/.DS_Store", "node_modules/a/index.js", false},
		{"node_modules/a/.DS_Store", "node_modules/a", false},
		{".localized", ".git/HEAD", false},
		{"node_modules/a/.DS_Store", "agent", false},
		{"node_modules/a/.DS_Store", "unknown", false},
		{"node_modules/a/.DS_Store.bak", "", false},
	} {
		t.Run(tc.path+"-"+tc.recent, func(t *testing.T) {
			h := sandbox(t)
			project := filepath.Join(h, "code", "example")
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
