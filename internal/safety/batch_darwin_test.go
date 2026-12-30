package safety

import (
	"context"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDeletionSnapshotAge(t *testing.T) {
	p, item := fixture(t)
	b := p.NewBatch()
	stale := &Inspector{Policy: p, paths: map[string]bool{item.Path: true}}
	b.inspector = stale
	b.supplement = func(context.Context, *Inspector) bool { return true }
	b.started = time.Now()
	if got, _ := b.occupancy(t.Context(), p); got != stale {
		t.Fatal("fresh snapshot discarded")
	}
	b.started = b.started.Add(-2 * time.Second)
	if got, _ := b.occupancy(t.Context(), p); got == stale {
		t.Fatal("expired snapshot reused")
	}
}

func TestSlowSnapshot(t *testing.T) {
	for _, mode := range []string{"slow", "expired", "busy"} {
		t.Run(mode, func(t *testing.T) {
			p, item := fixture(t)
			b := p.NewBatch()
			reads := 0
			b.read = func(context.Context, Policy) *Inspector {
				reads++
				b.started = b.started.Add(-3 * time.Second)
				return &Inspector{Policy: p, paths: map[string]bool{item.Path: mode == "busy"}}
			}
			if mode != "slow" {
				b.inspector = &Inspector{Policy: p}
				b.started = time.Now()
				b.supplement = func(context.Context, *Inspector) bool { b.started = b.started.Add(-3 * time.Second); return true }
			}
			for n := 1; n <= 2; n++ {
				if n > 1 {
					must(t, os.Mkdir(item.Path, 0700))
					item = scan.Run(p.Home, appdir.Config{}, p.Roots).Items[0]
				}
				r := b.Delete(t.Context(), item)
				if reads != n {
					t.Fatalf("reads %d, result %+v", reads, r)
				}
				if mode == "busy" {
					if r.Error != "正被占用" {
						t.Fatal(r)
					}
					_, err := os.Stat(item.Path)
					must(t, err)
					return
				}
				if r.Error != "" {
					t.Fatal(r)
				}
			}
		})
	}
}
func TestDeniedSupplement(t *testing.T) {
	i := &Inspector{paths: map[string]bool{}}
	if supplementPaths(t.Context(), i, []string{"42"}, func(context.Context, string, string) (map[string]bool, int, error) { return nil, 1, nil }) {
		t.Fatal("incomplete supplement accepted")
	}
}

func TestSiblingRemovalNotActivity(t *testing.T) {
	policy, original := fixture(t)
	root := original.Project.Root
	second := filepath.Join(root, ".next")
	must(t, os.Mkdir(second, 0700))
	must(t, os.WriteFile(filepath.Join(second, "compiled.js"), []byte("demo"), 0600))
	r := scan.RunWithDiscovery(policy.Home, appdir.Config{}, []string{root}, false)
	if len(r.Items) != 2 {
		t.Fatal(r.Items)
	}
	b := policy.NewBatch()
	at := time.Now()
	for _, i := range r.Items {
		i.ReviewedAt = at
		got := b.Delete(t.Context(), i)
		if got.Error != "" || got.Skipped {
			t.Fatal(i.Path, got)
		}
	}
}

func TestReviewedStageClocks(t *testing.T) {
	for _, mode := range []string{"root", "nested", "unlink"} {
		t.Run(mode, func(t *testing.T) {
			p, i := fixture(t)
			sub := filepath.Join(i.Path, "assets")
			must(t, os.Mkdir(sub, 0700))
			file := filepath.Join(sub, "app.js")
			must(t, os.WriteFile(file, []byte("keep"), 0600))
			link := filepath.Join(p.Home, "link")
			must(t, os.Link(file, link))
			r := scan.Run(p.Home, appdir.Config{}, p.Roots)
			i = r.Items[0]
			i.ReviewedAt = time.Now()
			b := p.NewBatch()
			renamed := false
			b.rename = func(parent *os.Root, src, dst string) error {
				must(t, parent.Rename(src, dst))
				renamed = true
				dir := filepath.Join(filepath.Dir(i.Path), dst)
				switch mode {
				case "unlink":
					return os.Remove(link)
				case "nested":
					dir = filepath.Join(dir, "assets")
					st, e := os.Stat(dir)
					must(t, e)
					must(t, os.WriteFile(filepath.Join(dir, ".DS_Store"), nil, 0600))
					must(t, os.Chtimes(filepath.Join(dir, ".DS_Store"), st.ModTime(), st.ModTime()))
					return os.Chtimes(dir, st.ModTime(), st.ModTime())
				}
				f := filepath.Join(dir, ".DS_Store")
				must(t, os.WriteFile(f, nil, 0600))
				return os.Chtimes(f, i.Fingerprint.Modified, i.Fingerprint.Modified)
			}
			got := b.Delete(t.Context(), i)
			if !renamed {
				t.Fatal(got)
			}
			if mode == "unlink" {
				if got.Error != "" || got.Skipped {
					t.Fatal(got)
				}
			} else {
				if !got.Skipped || got.StagingPath != "" {
					t.Fatal(got)
				}
				_, err := os.Stat(file)
				must(t, err)
			}
		})
	}
}
