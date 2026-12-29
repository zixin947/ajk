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
