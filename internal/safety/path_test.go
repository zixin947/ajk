package safety

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/zixin947/ajk/internal/testenv"
)

func TestProtectedRoots(t *testing.T) {
	home := testenv.Home(t)
	root := filepath.Join(home, "projects")
	registered := filepath.Join(root, "agent")
	must(t, os.MkdirAll(registered, 0700))
	policy := Policy{home, []string{home, root, registered}}
	for _, dir := range []string{"Library", ".ssh", ".gnupg", ".aws", ".config", "AppData", "Documents", "Desktop", "Downloads", "Developer"} {
		path := filepath.Join(home, dir)
		must(t, os.MkdirAll(filepath.Join(path, "child"), 0700))
		if policy.Validate(path) == nil {
			t.Fatal(path)
		}
		childErr := policy.Validate(filepath.Join(path, "child"))
		switch dir {
		case "Documents", "Desktop", "Downloads", "Developer":
			must(t, childErr)
		default:
			if childErr == nil {
				t.Fatal("protected subtree accepted", dir)
			}
		}
	}
	for _, path := range []string{home, filepath.Dir(home), root, registered, root + "\x00", "", root + string(filepath.Separator)} {
		if policy.Validate(path) == nil {
			t.Fatal(path)
		}
	}
	volume := filepath.VolumeName(home) + string(filepath.Separator)
	for _, dir := range systemRoots[runtime.GOOS] {
		if !protected(home, filepath.Join(volume, dir)) {
			t.Fatal(dir)
		}
	}
}

func TestEscape(t *testing.T) {
	p, _ := fixture(t)
	outside := filepath.Join(p.Home, "repo-other")
	must(t, os.MkdirAll(filepath.Join(outside, "child"), 0700))
	if p.Validate(filepath.Join(outside, "child")) == nil {
		t.Fatal("prefix collision")
	}
	alias := filepath.Join(p.Roots[0], "alias")
	if err := os.Symlink(outside, alias); err != nil {
		t.Skip(err)
	}
	if p.Validate(filepath.Join(alias, "child")) == nil {
		t.Fatal("escaped root")
	}
}

func corpus(t testing.TB) []string {
	t.Helper()
	data, err := os.ReadFile("testdata/dangerous_paths.txt")
	if err != nil {
		t.Fatal(err)
	}
	paths := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(paths) < 60 {
		t.Fatal("insufficient seeds")
	}
	return paths
}
func TestDangerousPaths(t *testing.T) {
	home := testenv.Home(t)
	p := Policy{home, []string{home}}
	for _, path := range corpus(t) {
		if p.Validate(path) == nil {
			t.Errorf("accepted %q", path)
		}
	}
}
func FuzzValidate(f *testing.F) {
	home := testenv.Home(f)
	for _, path := range corpus(f) {
		f.Add(path)
	}
	f.Add("dist")
	f.Add("a\x00b")
	mustDir := filepath.Join(home, "dist")
	if err := os.Mkdir(mustDir, 0700); err != nil {
		f.Fatal(err)
	}
	policy := Policy{home, []string{home}}
	f.Fuzz(func(t *testing.T, s string) {
		path := home + string(filepath.Separator) + s
		if policy.Validate(path) == nil && (!clean(path) || !below(home, path) || protected(home, path)) {
			t.Fatalf("accepted %q", path)
		}
	})
}
