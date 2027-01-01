package scan

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
)

func junction(t *testing.T, link, target string) {
	t.Helper()
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
}

// moved makes ~/code a junction to a folder with one idle project, and returns
// the home, the project's real folder and its folder below the junction.
func moved(t *testing.T) (home, real, linked string) {
	t.Helper()
	home, err := filepath.EvalSymlinks(sandbox(t))
	if err != nil {
		t.Fatal(err)
	}
	real = filepath.Join(home, "elsewhere", "app")
	write(t, filepath.Join(real, "package.json"), "{}")
	write(t, filepath.Join(real, "package-lock.json"), "{}")
	write(t, filepath.Join(real, "node_modules", "a.js"), "x")
	old := time.Now().Add(-720 * time.Hour)
	for _, name := range []string{"package.json", "package-lock.json", "node_modules/a.js", "node_modules"} {
		if err := os.Chtimes(filepath.Join(real, name), old, old); err != nil {
			t.Fatal(err)
		}
	}
	junction(t, filepath.Join(home, "code"), filepath.Dir(real))
	return home, real, filepath.Join(home, "code", "app")
}

func only(t *testing.T, r Result, path string) Item {
	t.Helper()
	var found []Item
	for _, i := range r.Items {
		if !IsRecord(i) {
			found = append(found, i)
		}
	}
	if len(found) != 1 || found[0].Path != path || len(r.Warnings) != 0 {
		t.Fatalf("want only %s, got %+v, warnings %q", path, found, r.Warnings)
	}
	return found[0]
}

func TestJunctionRoot(t *testing.T) {
	home, real, linked := moved(t)
	if !PathUsesJunction(linked) || PathUsesJunction(real) {
		t.Fatalf("junction detection: linked=%t real=%t", PathUsesJunction(linked), PathUsesJunction(real))
	}
	want := filepath.Join(real, "node_modules")
	// Below the root a junction is still not followed.
	junction(t, filepath.Join(real, "loop"), filepath.Dir(real))
	if !only(t, RunWithDiscovery(home, appdir.Config{}, nil, false), want).DefaultSelected {
		t.Error("an idle project behind a junction is an ordinary project")
	}
	only(t, RunWithDiscovery(home, appdir.Config{Roots: []string{linked, real}}, nil, false), want)
	for _, root := range []string{filepath.Dir(linked), linked} {
		only(t, Run(home, appdir.Config{}, []string{root}), want)
	}
}

// Where a junction leads decides, not what it is called.
func TestJunctionIntoProtectedFolder(t *testing.T) {
	home, real, _ := moved(t)
	for n, dir := range []string{"AppData/Local/app", "OneDrive/app", "vendor/app"} {
		target := filepath.Join(home, filepath.FromSlash(dir))
		mkdir(t, target)
		link := filepath.Join(filepath.Dir(real), "link"+string(rune('a'+n)))
		junction(t, link, target)
		if got, err := ValidateRoot(home, link); err == nil {
			t.Errorf("%s leads to %s", link, got)
		}
	}
}

// Agents on Windows record the folder by the name it was opened with.
func TestSessionBehindJunctionKeepsProjectActive(t *testing.T) {
	home, real, linked := moved(t)
	withAgents(t)
	write(t, filepath.Join(real, "made.txt"), "x")
	old := time.Now().Add(-720 * time.Hour)
	if err := os.Chtimes(filepath.Join(real, "made.txt"), old, old); err != nil {
		t.Fatal(err)
	}
	write(t, session(home, 1), meta(t, linked))
	write(t, session(home, 2), meta(t, strings.ToLower(real)))
	r := RunWithDiscovery(home, appdir.Config{}, nil, false)
	if only(t, r, filepath.Join(real, "node_modules")).DefaultSelected {
		t.Error("a project with a session of today was selected")
	}
	for _, i := range r.Items {
		if i.Kind == AgentSession && i.Project.Root != real {
			t.Errorf("session belongs to %s, want %s", i.Project.Root, real)
		}
	}
}

func TestProtectionBehindJunction(t *testing.T) {
	home, real, linked := moved(t)
	for name, p := range map[string]appdir.Protection{
		"path": {Paths: []string{linked}}, "root": {Paths: []string{filepath.Dir(linked)}}, "project": {Projects: []string{linked}},
	} {
		item := only(t, Run(home, appdir.Config{Protect: p}, []string{filepath.Dir(real)}), filepath.Join(real, "node_modules"))
		if item.Protected == "" || item.DefaultSelected {
			t.Errorf("%s: protected by its junction, got %q", name, item.Protected)
		}
		root := filepath.Dir(real)
		guard := ReviewProtection(p, root)
		for _, path := range []string{root, real, linked, item.Path, real + "-other"} {
			if guard(path) != Protected(p, Item{Path: path, Project: Project{Root: root}}) {
				t.Errorf("%s: review protection differs for %s", name, path)
			}
		}
	}
}

// A whole user folder can live on another drive.
func TestHomeBehindJunction(t *testing.T) {
	home, real, _ := moved(t)
	withAgents(t)
	mkdir(t, filepath.Join(home, ".ssh", "app"))
	write(t, session(home, 1), meta(t, real))
	alias := home + "-alias"
	junction(t, alias, home)
	t.Cleanup(func() { os.Remove(alias) })
	r := RunWithDiscovery(alias, appdir.Config{}, nil, false)
	only(t, r, filepath.Join(real, "node_modules"))
	if len(r.Items) != 2 {
		t.Error("the session was not found", r.Items)
	}
	for _, base := range []string{alias, home} {
		if got, err := ValidateRoot(alias, filepath.Join(base, ".ssh", "app")); err == nil {
			t.Error("private folder accepted as", got)
		}
	}
}

func TestMissingRootIsNotExist(t *testing.T) {
	home, _, linked := moved(t)
	for _, path := range []string{filepath.Join(home, "none"), filepath.Join(linked, "none")} {
		if _, err := throughJunctions(path); !os.IsNotExist(err) {
			t.Error(path, err)
		}
	}
}
