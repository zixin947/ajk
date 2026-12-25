package scan

import (
	"context"
	"github.com/zixin947/ajk/internal/appdir"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
)

func TestRebasedCommits(t *testing.T) {
	for _, mode := range []string{"all", "mainmerge", "squash-main", "squash-topic", "missing", "changed", "merge", "empty", "limit"} {
		t.Run(mode, func(t *testing.T) {
			h, _ := filepath.EvalSymlinks(sandbox(t))
			g := func(args ...string) string {
				t.Helper()
				c := exec.Command("git", append([]string{"-C", h, "-c", "user.name=test", "-c", "user.email=test@example.org"}, args...)...)
				c.Env = append(os.Environ(), "GIT_AUTHOR_DATE=1999-01-01T00:00:00Z", "GIT_COMMITTER_DATE=1999-01-01T00:00:00Z")
				b, e := c.CombinedOutput()
				if e != nil {
					t.Fatal(e, string(b))
				}
				return strings.TrimSpace(string(b))
			}
			g("init", "-b", "main")
			g("commit", "--allow-empty", "-m", "base")
			add := func(n, v string) string {
				write(t, filepath.Join(h, n), v+"\n")
				g("add", n)
				g("commit", "-m", n)
				return g("rev-parse", "HEAD")
			}
			g("switch", "-c", "test/topic")
			a := add("a", "first")
			if mode == "merge" {
				g("switch", "-c", "side")
			}
			b := add("b", "second")
			if mode == "merge" {
				g("switch", "test/topic")
				g("merge", "--no-ff", "side", "-m", "merge")
			}
			if mode == "empty" {
				g("commit", "--allow-empty", "-m", "empty")
			}
			if mode == "limit" {
				for range 63 {
					g("commit", "--allow-empty", "-m", "extra")
				}
			}
			head := g("rev-parse", "HEAD")
			g("switch", "main")
			add("unrelated", "base")
			if mode == "mainmerge" || mode == "squash-main" {
				g("switch", "-c", "other")
				add("other", "test")
				g("switch", "main")
				g("merge", "--no-ff", "other", "-m", "other")
			}
			if mode == "squash-topic" {
				g("switch", "test/topic")
				g("merge", "--no-ff", "main", "-m", "sync")
				head = g("rev-parse", "HEAD")
				g("switch", "main")
			}
			if strings.HasPrefix(mode, "squash-") {
				g("merge", "--squash", "test/topic")
				g("commit", "-m", "squashed")
			} else {
				g("cherry-pick", a)
				if mode == "changed" {
					add("b", "sec ond")
				} else if mode != "missing" {
					g("cherry-pick", b)
				}
			}
			// Keep the synthetic commits older than the test clock's 2000 epoch.
			// Exercise the real Git proof without charging host scheduling time.
			synctest.Test(t, func(t *testing.T) {
				got, _ := merged(t.Context(), h, head)
				if (got == "yes") != (mode == "all" || mode == "mainmerge" || strings.HasPrefix(mode, "squash-")) {
					t.Fatal(mode, got)
				}
				if mode == "all" {
					ctx, cancel := context.WithCancel(t.Context())
					cancel()
					if v, _ := merged(ctx, h, head); v == "yes" {
						t.Fatal("cancelled")
					}
					branches := newScanner().oldBranches(t.Context(), h, appdir.Config{})
					if len(branches) != 1 || branches[0].Protected != "" || branches[0].Merged != "yes" {
						t.Fatal(branches)
					}
				}
			})
		})
	}
}
