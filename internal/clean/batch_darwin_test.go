package clean

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/history"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

func TestBetweenItems(t *testing.T) {
	for _, what := range []string{"exit", "busy", "secret", "tracked", "link", "protect", "journal"} {
		t.Run(what, func(t *testing.T) {
			must := func(e error) {
				t.Helper()
				if e != nil {
					t.Fatal(e)
				}
			}
			h, e := filepath.EvalSymlinks(testenv.Home(t))
			must(e)
			paths, e := appdir.Resolve()
			must(e)
			root := filepath.Join(h, "code")
			for _, n := range []string{"a", "b"} {
				d := filepath.Join(root, n)
				must(os.MkdirAll(filepath.Join(d, "dist/sub"), 0700))
				must(os.WriteFile(filepath.Join(d, "package.json"), []byte("{}"), 0600))
				must(os.WriteFile(filepath.Join(d, "dist/sub/item"), nil, 0600))
				must(exec.Command("git", "init", d).Run())
			}
			r := scan.Run(h, appdir.Config{}, []string{root})
			if len(r.Items) != 2 {
				t.Fatal(r)
			}
			p := Plan{Summary: history.Summary{RunID: "run"}}
			for _, i := range r.Items {
				p.Items = append(p.Items, Choice{Item: i, Selected: true})
			}
			a, b := r.Items[0].Path, r.Items[1].Path
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if what == "journal" {
				must(os.MkdirAll(paths.HistoryFile(), 0700))
			}
			err := p.ExecuteLocked(ctx, paths, safety.Policy{Home: h, Roots: r.Roots}, func(c Choice) {
				if c.Path != a {
					return
				}
				if c.Result.Error != "" {
					t.Fatal(c.Result)
				}
				switch what {
				case "exit":
					cancel()
				case "busy":
					cmd := exec.Command("sleep", "30")
					cmd.Dir = b
					must(cmd.Start())
					t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
				case "secret":
					must(os.WriteFile(filepath.Join(b, "sub/.env"), nil, 0600))
				case "tracked":
					must(exec.Command("git", "-C", b, "add", "-f", "sub/item").Run())
				case "link":
					must(os.Rename(b, b+"-old"))
					must(os.Symlink(b+"-old", b))
				case "protect":
					var cfg appdir.Config
					cfg.Protect.Paths = []string{b}
					must(paths.SaveConfig(cfg))
				}
			})
			if what == "journal" || what == "exit" {
				if err == nil {
					t.Fatal("expected execution to stop")
				}
			} else if err != nil || p.Failed != 1 {
				t.Fatal(err, p.Failed)
			}
			if what == "journal" {
				_, e = os.Stat(a)
				must(e)
			}
			_, e = os.Stat(filepath.Join(b, "sub/item"))
			must(e)
		})
	}
}
