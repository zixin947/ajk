package scan

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/agent"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/crew"
)

// Exercise the real preference wiring. Recording both operations distinguishes
// not visiting a directory from visiting and discarding the result.
func TestAliasScopeBeforeAccess(t *testing.T) {
	for _, tc := range []struct {
		name, folder              string
		indirect, enabled, active bool
	}{
		{"desktop", "Desktop", false, false, false}, {"documents", "Documents", false, false, false}, {"downloads", "downloads", false, false, false},
		{"cloud", "OneDrive", false, true, false}, {"library", "Library", false, false, false}, {"hidden", ".private", false, false, false},
		{"link", "Documents", true, false, false}, {"link-cloud", "Dropbox", true, true, false}, {"outside", "outside", true, true, false},
		{"enabled", "Documents", true, true, true}, {"allowed", "source", true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := sandbox(t)
			project := filepath.Join(h, "code/app")
			mkdir(t, project)
			dir := filepath.Join(h, tc.folder)
			if tc.folder == "outside" {
				dir = t.TempDir()
			}
			mkdir(t, dir)
			link := func(target, path string) {
				if err := os.Symlink(target, path); err != nil {
					t.Fatal(err)
				}
			}
			link(project, filepath.Join(dir, "app"))
			history := filepath.Join(dir, "app")
			if tc.indirect {
				mkdir(t, filepath.Join(h, "links"))
				target, err := filepath.Rel(filepath.Join(h, "links"), dir)
				if err != nil {
					t.Fatal(err)
				}
				link(target, filepath.Join(h, "links/middle"))
				link("links/middle", filepath.Join(h, "alias"))
				history = filepath.Join(h, "alias/app")
			}
			observed := false
			prior, read := aliasLstat, aliasReadlink
			defer func() { aliasLstat, aliasReadlink = prior, read }()
			trace := func(p string) {
				observed = true
				if !tc.active && contains(dir, p) {
					t.Errorf("visited excluded path %q", p)
				}
				if tc.indirect && strings.HasPrefix(p, filepath.Join(h, "alias")+"/") {
					t.Error("accessed through an unresolved link", p)
				}
			}
			aliasLstat = func(p string) (os.FileInfo, error) { trace(p); return prior(p) }
			aliasReadlink = func(p string) (string, error) { trace(p); return read(p) }
			selected := selectionWithHistory(t, h, project, history, tc.enabled)
			if selected == tc.active || tc.active && !observed {
				t.Errorf("selected=%t, accessed=%t", selected, observed)
			}
		})
	}
}

func selectionWithHistory(t *testing.T, h, project, history string, enabled bool) bool {
	t.Helper()
	s := newScanner()
	s.ctx = t.Context()
	s.home = h
	s.plugins = []agent.Plugin{{ID: "probe", Activity: func(context.Context, string) (map[string]time.Time, error) {
		return map[string]time.Time{history: time.Now()}, nil
	}}}
	s.result.Items = []Item{{Kind: Dependency, ActivityRoot: project, Project: Project{Root: project, Agents: []string{"probe"}}, DefaultSelected: true, ProjectActivity: time.Now().Add(-45 * 24 * time.Hour).Format(time.RFC3339)}}
	jobs := crew.New()
	apply := macDefaults(s, appdir.Config{Preferences: appdir.Preferences{PersonalFolders: enabled}}, true, false, jobs)
	jobs.RunContext(t.Context(), 1)
	apply()
	return s.result.Items[0].DefaultSelected
}

func TestAliasLinkedHome(t *testing.T) {
	h := sandbox(t)
	physical := filepath.Join(h, "actual")
	linked := filepath.Join(h, "alias")
	root := filepath.Join(physical, "code/app")
	mkdir(t, root)
	if err := os.Symlink(physical, linked); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("code/app", filepath.Join(physical, "recent")); err != nil {
		t.Fatal(err)
	}
	for _, home := range []string{physical, linked} {
		if selectionWithHistory(t, linked, root, filepath.Join(home, "recent"), false) {
			t.Error("missed active project through", home)
		}
	}
}

func TestAliasChainLimitsAndContainer(t *testing.T) {
	h := sandbox(t)
	dir := filepath.Join(h, "group")
	root := filepath.Join(dir, "project")
	mkdir(t, filepath.Join(root, "sub"))
	for _, link := range [][2]string{{"group", "parent"}, {"group/project/sub", "nested"}, {"loop", "loop"}} {
		if err := os.Symlink(link[0], filepath.Join(h, link[1])); err != nil {
			t.Fatal(err)
		}
	}
	old := aliasReadlink
	defer func() { aliasReadlink = old }()
	reads := 0
	aliasReadlink = func(p string) (string, error) {
		reads++
		if reads > 40 {
			t.Fatal("unbounded links")
		}
		return old(p)
	}
	for _, name := range []string{"parent", "nested", "loop"} {
		i := &Item{ActivityRoot: root, DefaultSelected: true}
		a := activityAliases{home: h, scope: sources{Home: h}, roots: map[string][]*Item{root: {i}}, containers: map[string][]*Item{strings.ToLower(dir): {i}}}
		reads = 0
		a.veto(filepath.Join(h, name), time.Time{})
		if i.DefaultSelected != (name == "loop") || reads == 0 {
			t.Error(name, reads)
		}
	}
}
func TestExplicitAliasAccess(t *testing.T) {
	for _, parent := range []string{"Documents", ".private", "Library"} {
		t.Run(parent, func(t *testing.T) {
			h := sandbox(t)
			dir := filepath.Join(h, parent)
			project := filepath.Join(dir, "cafe\u0301")
			sibling := filepath.Join(dir, "cafe-other")
			mkdir(t, filepath.Join(project, "src"))
			mkdir(t, sibling)
			alias := filepath.Join(h, "shortcut")
			if err := os.Symlink(project, alias); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(sibling, filepath.Join(project, "exit")); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(sibling, filepath.Join(h, "elsewhere")); err != nil {
				t.Fatal(err)
			}
			prev, read := aliasLstat, aliasReadlink
			defer func() { aliasLstat, aliasReadlink = prev, read }()
			trace := func(path string) {
				if contains(sibling, path) || strings.HasPrefix(path, filepath.Join(project, "exit")+"/") || excluded(path) {
					t.Errorf("accessed %s", path)
				}
			}
			aliasLstat = func(path string) (os.FileInfo, error) { trace(path); return prev(path) }
			aliasReadlink = func(path string) (string, error) { trace(path); return read(path) }
			for _, history := range []string{alias, filepath.Join(alias, "src"), filepath.Join(dir, "café", "src"), "/System/Volumes/Data" + project} {
				if selectionWithHistory(t, h, project, history, false) {
					t.Errorf("missed history %s", history)
				}
			}
			for _, path := range []string{sibling, filepath.Join(h, "elsewhere"), filepath.Join(project, "exit", "x"), filepath.Join(project, "Dropbox", "x")} {
				a := activityAliases{home: h, scope: sources{Home: h}, roots: map[string][]*Item{strings.ToLower(project): {{ActivityRoot: project}}}}
				if ids := a.chain(path); len(ids) != 0 {
					t.Error("scope widened", path)
				}
			}
		})
	}
}
