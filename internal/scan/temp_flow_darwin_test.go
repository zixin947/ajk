package scan

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/agent"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/testenv"
)

func tempFlow(t testing.TB, n int, callbacks ...func(Result)) func(*Selection) Result {
	home := testenv.Home(t)
	v, _ := TempFixture(t)
	data, e := os.ReadFile(v.Session)
	mustTemp(t, e)
	folder := filepath.Join(home, ".codex", "sessions")
	mustTemp(t, os.MkdirAll(folder, 0700))
	mustTemp(t, os.WriteFile(filepath.Join(folder, "rollout.jsonl"), data, 0600))
	for k := 0; k < n; k++ {
		mustTemp(t, os.WriteFile(filepath.Join(v.ActivityRoot, fmt.Sprint(k)), nil, 0600))
	}
	old := tempNow
	tempNow = futureTemp
	t.Cleanup(func() { tempNow = old })
	return func(sel *Selection) Result {
		s := newScanner()
		if len(callbacks) > 0 {
			s.preview = callbacks[0]
		}
		s.plugins = []agent.Plugin{{ID: "codex", HomeRelative: ".codex/worktrees", Records: []agent.Record{{Dir: ".codex/sessions", Pattern: `^rollout\.jsonl$`, Cwd: func([]byte) (string, error) { return home, nil }}}}}
		return s.run(t.Context(), home, appdir.Config{}, nil, true, nil, sel, nil)
	}
}

func TestTempFlow(t *testing.T) {
	run := tempFlow(t, 0)
	r := run(nil)
	for _, v := range r.Items {
		if v.Temporary() {
			fresh := run(&Selection{Since: time.Now(), Paths: []string{v.Path, v.Project.Root}, IDs: map[string]bool{v.ID: true}})
			for _, j := range fresh.Items {
				if v.SameTemp(j) {
					return
				}
			}
			t.Fatal("missing selection")
		}
	}
	t.Fatalf("missing result (%d items, %v)", len(r.Items), r.Warnings)
}
func BenchmarkTempFlow(b *testing.B) {
	run := tempFlow(b, 10000)
	run(nil)
	original := addTemps
	b.Cleanup(func() { addTemps = original })
	for _, name := range []string{"without", "with"} {
		b.Run(name, func(b *testing.B) {
			addTemps = original
			if name == "without" {
				addTemps = nil
			}
			for range b.N {
				run(nil)
			}
		})
	}
}

func TestTempPhases(t *testing.T) {
	calls := 0
	run := tempFlow(t, 0, func(partial Result) {
		calls++
		for _, v := range partial.Items {
			if v.Temporary() {
				t.Fatal("temporary work ran before first result")
			}
		}
	})
	for range 2 {
		result := run(nil)
		found := false
		for _, v := range result.Items {
			if v.Temporary() {
				found = true
			}
		}
		if !found {
			t.Fatal("missing second phase")
		}
	}
	if calls != 2 {
		t.Fatal(calls)
	}
}
