package scan

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/agent"
)

type onHistoryRead struct {
	context.Context
	trigger func()
}

func (c *onHistoryRead) Err() error {
	if c.trigger != nil {
		c.trigger()
		c.trigger = nil
	}
	return c.Context.Err()
}

func TestHistoryIntegrity(t *testing.T) {
	for _, mode := range []string{"mtime", "size", "line"} {
		t.Run(mode, func(t *testing.T) {
			h := sandbox(t)
			path := filepath.Join(h, ".claude/history.jsonl")
			line := "{}\n"
			if mode == "line" {
				line = strings.Repeat("x", 1<<20) + "\n"
			}
			write(t, path, line)
			st, e := os.Stat(path)
			if e != nil {
				t.Fatal(e)
			}
			c := &onHistoryRead{Context: t.Context(), trigger: func() {
				stamp := st.ModTime()
				if mode == "size" {
					if e := os.Truncate(path, 42); e != nil {
						t.Fatal(e)
					}
				}
				if mode == "mtime" {
					stamp = stamp.Add(-time.Hour)
				}
				if e := os.Chtimes(path, stamp, stamp); e != nil {
					t.Fatal(e)
				}
			}}
			if _, e := claudeHistory(c, h); e == nil {
				t.Fatal("incomplete history accepted")
			}
		})
	}
}

func TestScopeVeto(t *testing.T) {
	for _, mode := range []string{"parent", "child", "removed-child", "symlink", "unicode", "volume", "case", "moved", "noRecord"} {
		t.Run(mode, func(t *testing.T) {
			h := sandbox(t)
			parent := filepath.Join(h, "code")
			root := filepath.Join(parent, "cafe\u0301")
			mkdir(t, filepath.Join(root, "src"))
			target := root
			switch mode {
			case "parent":
				target = parent
			case "child":
				target = filepath.Join(root, "src")
			case "removed-child":
				target = filepath.Join(root, "previous-checkout")
			case "symlink":
				target = filepath.Join(h, "alias")
				if e := os.Symlink(root, target); e != nil {
					t.Fatal(e)
				}
			case "unicode":
				target = strings.Replace(root, "cafe\u0301", "café", 1)
			case "volume":
				target = "/System/Volumes/Data" + root
			case "case":
				target = strings.Replace(root, "code", "Code", 1)
			case "moved":
				target = filepath.Join(h, "gone")
			}
			if mode == "volume" || mode == "unicode" || mode == "case" {
				if _, err := os.Stat(target); err != nil {
					t.Skip("no filesystem alias")
				}
			}
			item := Item{Kind: Dependency, ActivityRoot: root, Project: Project{Root: root, Agents: []string{"pi"}}, ProjectActivity: time.Now().Add(-42 * 24 * time.Hour).Format(time.RFC3339), DefaultSelected: true}
			if mode == "noRecord" {
				item.Kind = Worktree
				item.Project.Agents = nil
				item.DefaultSelected = false
			}
			s := scanner{home: h, ctx: t.Context(), plugins: []agent.Plugin{{ID: "opencode"}}, sessionContainers: map[string]bool{parent: true}, result: Result{Items: []Item{item}}}
			s.restrictDefaults(nil, true, []activityReport{{seen: map[string]time.Time{target: time.Now()}}}, sources{Home: h})
			i := s.result.Items[0]
			if i.DefaultSelected != (mode == "moved") || i.NoRecord != (mode == "noRecord") {
				t.Errorf("selected=%v noRecord=%v", i.DefaultSelected, i.NoRecord)
			}
		})
	}
}

func TestAliasInsideOtherProject(t *testing.T) {
	h := sandbox(t)
	a, b := filepath.Join(h, "app"), filepath.Join(h, "other")
	mkdir(t, a)
	mkdir(t, b)
	alias := filepath.Join(a, "link")
	if err := os.Symlink(b, alias); err != nil {
		t.Fatal(err)
	}
	s := scanner{home: h, ctx: t.Context(), plugins: []agent.Plugin{{ID: "copilot"}}}
	for _, root := range []string{a, b} {
		s.result.Items = append(s.result.Items, Item{Kind: Dependency, ActivityRoot: root, Project: Project{Root: root, Agents: []string{"pi"}}, ProjectActivity: time.Now().Add(-40 * 24 * time.Hour).Format(time.RFC3339), DefaultSelected: true})
	}
	s.restrictDefaults(nil, true, []activityReport{{seen: map[string]time.Time{alias: time.Now()}}}, sources{Home: h})
	for _, i := range s.result.Items {
		if i.DefaultSelected {
			t.Error("missed active project", i.ActivityRoot)
		}
	}
}
