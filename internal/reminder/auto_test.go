package reminder

import (
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/clean"
	"github.com/zixin947/ajk/internal/history"
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAutoCycle(t *testing.T) {
	for _, scenario := range []string{"restart", "source", "protected", "replace", "tamper", "clock", "lock", "cancel", "unconfirmed", "disabled"} {
		t.Run(scenario, func(t *testing.T) {
			h := testenv.Home(t)
			p, e := appdir.Resolve()
			if e != nil {
				t.Fatal(e)
			}
			must := func(e error) {
				if e != nil {
					t.Fatal(e)
				}
			}
			c, e := p.ReadConfig()
			must(e)
			if c.Preferences.AutoClean.Enabled {
				t.Fatal("default enabled")
			}
			c.Preferences.AutoClean.Enabled = true
			must(p.SaveConfig(c))
			root := filepath.Join(h, "code", "demo")
			d := filepath.Join(root, "dist")
			src := filepath.Join(root, "package.json")
			must(os.MkdirAll(d, 0700))
			must(os.WriteFile(src, nil, 0600))
			now := time.Now()
			old := now.Add(-720 * time.Hour)
			age := func(f string) { must(os.Chtimes(f, old, old)) }
			age(d)
			age(src)
			tickAt := func(at time.Time) *Auto {
				var event *Auto
				autoTick(t.Context(), at, func(u Update) {
					event = u.Auto
					if scenario != "unconfirmed" && event.Stage == "preview" {
						event.Confirm()
					}
				})
				return event
			}
			u := tickAt(now)
			if scenario == "unconfirmed" {
				if u == nil || u.Stage != "skipped" || u.Reason != "预告未送达" {
					t.Fatal(u)
				}
			} else if u == nil || u.Stage != "preview" {
				t.Fatal(u)
			}
			_, e = os.Stat(d)
			must(e)
			tickAt(now.Add(23 * time.Hour))
			_, e = os.Stat(d)
			must(e)
			switch scenario {
			case "source":
				must(os.WriteFile(src, []byte("new"), 0600))
			case "protected":
				c.Protect.Paths = []string{d}
				must(p.SaveConfig(c))
			case "replace":
				must(os.Rename(d, d+"old"))
				must(os.Mkdir(d, 0700))
				age(d)
			case "tamper":
				must(os.WriteFile(p.AutoFile(), []byte("{}"), 0600))
			case "clock":
				tickAt(now)
			case "lock":
				release, e := clean.Lock(p)
				must(e)
				defer release()
			case "cancel":
				must(Cancel(p))
			case "disabled":
				c.Preferences.AutoClean.Enabled = false
				must(p.SaveConfig(c))
				c.Preferences.AutoClean.Enabled = true
				must(p.SaveConfig(c))
			}
			next := filepath.Join(root, ".next")
			must(os.Mkdir(next, 0700))
			age(next)
			u = tickAt(now.Add(25 * time.Hour))
			_, e = os.Stat(next)
			must(e)
			_, e = os.Stat(d)
			if scenario == "restart" {
				if !os.IsNotExist(e) {
					t.Fatal(u, e)
				}
				runs, e := history.Read(p.HistoryFile())
				must(e)
				if len(runs) != 1 || runs[0].Trigger != "auto" {
					t.Fatal(runs)
				}
			} else {
				must(e)
			}
		})
	}
}
