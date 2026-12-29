package reminder

import (
	"context"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/clean"
	"github.com/zixin947/ajk/internal/history"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAutoCycle(t *testing.T) {
	for _, real := range []bool{true, false} {
		t.Run(map[bool]string{true: "integration", false: "scheduler"}[real], func(t *testing.T) {
			for _, scenario := range []string{"output", "restart", "source", "protected", "replace", "tamper", "clock", "lock", "cancel", "unconfirmed", "disabled"} {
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
					name := ".turbo"
					if scenario == "output" {
						name = ".pytest_cache"
					}
					d := filepath.Join(root, name)
					src := filepath.Join(root, "package.json")
					must(os.MkdirAll(d, 0700))
					must(os.WriteFile(src, nil, 0600))
					now := time.Now()
					old := now.Add(-720 * time.Hour)
					age := func(f string) { must(os.Chtimes(f, old, old)) }
					if scenario == "output" {
						tag := filepath.Join(d, "CACHEDIR.TAG")
						must(os.WriteFile(tag, []byte("Signature: 8a477f597d28d172789f06886806bc55"), 0600))
						age(tag)
					}
					age(d)
					age(src)
					testenv.Remember(t, "fixture", root)
					var selected []string
					tickAt := func(at time.Time) *Auto {
						var event *Auto
						notify := func(u Update) {
							event = u.Auto
							if scenario != "unconfirmed" && event.Stage == "preview" {
								event.Confirm()
							}
						}
						if real {
							autoTick(t.Context(), at, notify)
						} else {
							// Exercise every scheduler transition even on hosts with restricted /proc.
							// This adapter records decisions only and cannot delete anything.
							cycle(t.Context(), at, notify, func(plan *clean.Plan, _ context.Context, _ appdir.Paths, _ string, r scan.Result, _ map[string]bool, _ bool) error {
								plan.Warnings = []string{"文件归因已达读取上限"}
								plan.Items = append(plan.Items, clean.Choice{Item: scan.Item{Kind: scan.Build, DefaultSelected: true, Rebuildable: true, DeleteMode: scan.Permanent, Size: scan.Size{Status: "complete"}, LastActivity: old}})
								for _, i := range r.Items {
									plan.Items = append(plan.Items, clean.Choice{Item: i})
								}
								return nil
							}, func(plan *clean.Plan, _ context.Context, _ appdir.Paths, _ safety.Policy, _ string) error {
								for _, c := range plan.Items {
									if c.Selected {
										selected = append(selected, c.Path)
									}
								}
								return nil
							})
						}
						return event
					}
					u := tickAt(now)
					if real && u != nil && u.Stage == "skipped" && u.Reason == "复核不完整" {
						ins := safety.NewInspector(t.Context(), safety.Policy{Home: h})
						if ins.Warning == "" {
							t.Fatal("unexpected incomplete scan")
						}
						t.Log(ins.Warning)
						_, err := os.Stat(d)
						must(err)
						if _, err = os.Stat(p.HistoryFile()); !os.IsNotExist(err) {
							t.Fatal("unexpected deletion history")
						}
						return
					}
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
					if scenario == "disabled" || scenario == "cancel" {
						c.Protect.Paths = []string{filepath.Join(h, "other")}
						must(p.SaveConfig(c))
						if tickAt(now.Add(23*time.Hour+time.Minute)) != nil {
							t.Fatal("early rescan")
						}
						state, e := load(p)
						must(e)
						if state.Preview != nil || state.NextRunAt == "" {
							t.Fatal(state)
						}
					}
					next := filepath.Join(root, ".next")
					must(os.Mkdir(next, 0700))
					age(next)
					u = tickAt(now.Add(25 * time.Hour))
					_, e = os.Stat(next)
					must(e)
					_, e = os.Stat(d)
					if !real {
						must(e)
						if scenario == "restart" || scenario == "output" {
							if len(selected) != 1 || filepath.Base(selected[0]) != name {
								t.Fatal(selected)
							}
						} else if len(selected) != 0 {
							t.Fatal(selected)
						}
						return
					}
					if scenario == "restart" || scenario == "output" {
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
		})
	}
}

func TestOwnDistExcluded(t *testing.T) {
	h := testenv.Home(t)
	root := filepath.Join(h, "code", "app")
	if e := os.MkdirAll(filepath.Join(root, "dist"), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(root, "package.json"), []byte("{}"), 0600); e != nil {
		t.Fatal(e)
	}
	old := time.Now().Add(-90 * 24 * time.Hour)
	for _, n := range []string{"package.json", "dist"} {
		if e := os.Chtimes(filepath.Join(root, n), old, old); e != nil {
			t.Fatal(e)
		}
	}
	r := scan.Run(h, appdir.Config{}, []string{root})
	if len(r.Items) != 1 || eligible(r.Items[0], time.Now(), 7) || r.Items[0].Restore != "none" {
		t.Fatal(r.Items)
	}
}

func TestAutoExcludesStorage(t *testing.T) {
	now := time.Now()
	old := now.Add(-90 * 24 * time.Hour)
	if eligible(scan.Item{Kind: scan.AgentStorage, DefaultSelected: true, Rebuildable: true, DeleteMode: scan.Permanent, Size: scan.Size{Status: "complete"}, LastActivity: old, ProjectActivity: stamp(old)}, now, 7) {
		t.Fatal("storage in auto clean")
	}
}

func TestInteractiveCachesNeverEligible(t *testing.T) {
	now := time.Now()
	old := now.Add(-60 * 24 * time.Hour)
	for _, tool := range []string{"cargo-registry-src", "xcode-derived", "npm"} {
		i := scan.Item{Kind: scan.ToolCache, Tool: tool, DefaultSelected: true, Rebuildable: true, DeleteMode: scan.Permanent, Size: scan.Size{Status: "complete"}, ProjectActivity: old.Format(time.RFC3339Nano), LastActivity: old}
		if eligible(i, now, 7) {
			t.Fatal(tool)
		}
	}
}
