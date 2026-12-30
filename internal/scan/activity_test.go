package scan

import (
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestActiveProject(t *testing.T) {
	h := sandbox(t)
	mkdir(t, filepath.Join(h, ".git"))
	write(t, filepath.Join(h, "pnpm-lock.yaml"), "importers:\n  app: {}")

	write(t, filepath.Join(h, "app/package.json"), "{}")
	d := filepath.Join(h, "app/node_modules")
	mkdir(t, d)
	old := time.Now().Add(-200 * time.Hour)
	if e := os.Chtimes(d, old, old); e != nil {
		t.Fatal(e)
	}
	i := scanRoot(h).Items[0]
	if i.Restore != "locked" || i.RestoreCommand != "pnpm install --frozen-lockfile" || i.ProjectActivity == "" {
		t.Fatal(i)
	}
	if i.DefaultSelected {
		t.Fatal("active project")
	}
}
func TestRestoreState(t *testing.T) {
	h := sandbox(t)
	v := filepath.Join(h, ".venv")
	for _, x := range []struct{ name, want string }{{"", "none"}, {"requirements-dev.txt", "listed"}, {"uv.lock", "locked"}} {
		if x.name != "" {
			write(t, filepath.Join(h, x.name), "")
		}
		if got, _, _ := restore(v, h); got != x.want {
			t.Fatal(got)
		}
	}
}

func TestIncompleteProjectDoesNotExcludeSibling(t *testing.T) {
	h := sandbox(t)
	old := time.Now().Add(-720 * time.Hour)
	for _, n := range []string{"bad", "good"} {
		root := filepath.Join(h, n)
		mkdir(t, filepath.Join(root, ".next"))
		write(t, filepath.Join(root, "package.json"), "{}")
		for _, file := range []string{".next", "package.json"} {
			if err := os.Chtimes(filepath.Join(root, file), old, old); err != nil {
				t.Fatal(err)
			}
		}
	}
	// Exceed the traversal limit to simulate an unreadable subtree even as root.
	deep := filepath.Join(h, "bad")
	for range 18 {
		deep = filepath.Join(deep, "dir")
	}
	mkdir(t, deep)
	testenv.Remember(t, "test", filepath.Join(h, "good"))
	r := scanRoot(h)
	if len(r.Items) != 2 || len(r.Warnings) == 0 || !r.ReadableRoot {
		t.Fatal(r)
	}
	for _, item := range r.Items {
		good := filepath.Base(filepath.Dir(item.Path)) == "good"
		if item.DefaultSelected != good || (item.ProjectActivity != "") != good {
			t.Fatal(item)
		}
	}
}

func TestWorkspaceRestore(t *testing.T) {
	for _, tc := range []struct {
		name, manifest, yaml string
		locked               bool
	}{
		{"independent", "{}", "", false},
		{"broken", "{", "", false},
		{"array", `{"workspaces":["./packages/*"]}`, "", true},
		{"object", `{"workspaces":{"packages":["**/ui"]}}`, "", true},
		{"exclude", `{"workspaces":["packages/**","!./packages/ui"]}`, "", false},
		{"other", `{"workspaces":["web/*"]}`, "", false},
		{"pnpm", "{}", "importers:\n  packages/ui:\n", true},
		{"two docs", "{}", "importers:\n  .: {}\n---\nimporters:\n  'packages/ui': {}", true},
		{"quoted", "{}", "importers:\n  \"packages/ui\": {}", true},
		{"prefix", "{}", "importers:\n  packages/uikit: {}", false},
		{"outside", "{}", "importers:\n    packages/ui:\npackages:\n  packages/ui:", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := sandbox(t)
			d := filepath.Join(h, "packages/ui")
			write(t, filepath.Join(d, "package.json"), "{}")
			write(t, filepath.Join(h, "package.json"), tc.manifest)
			lock := "package-lock.json"
			if tc.yaml != "" {
				lock = "pnpm-lock.yaml"
			}
			write(t, filepath.Join(h, lock), tc.yaml)
			state, cmd, dir := restore(filepath.Join(d, "node_modules"), h)
			if tc.locked {
				if state != "locked" || dir != h {
					t.Fatal(state, cmd, dir)
				}
			} else if state != "listed" || dir != d || cmd != "npm install" {
				t.Fatal(state, cmd, dir)
			}
		})
	}
}

func TestWorkspaceBoundaries(t *testing.T) {
	h := sandbox(t)
	d := filepath.Join(h, "web")
	write(t, filepath.Join(d, "package.json"), "{}")
	write(t, filepath.Join(h, "package-lock.json"), "{}")
	m := filepath.Join(h, "package.json")
	check := func(root string) {
		t.Helper()
		if state, _, base := restore(filepath.Join(d, "node_modules"), root); state != "listed" || base != d {
			t.Fatal(state, base)
		}
	}
	write(t, m, `{"workspaces":["*"]}`)
	check(d)
	if err := os.Truncate(m, (1<<20)+1); err != nil {
		t.Fatal(err)
	}
	check(h)
	if err := os.Remove(m); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(h, "other")
	write(t, other, `{"workspaces":["*"]}`)
	if os.Symlink(other, m) == nil {
		check(h)
	}
	write(t, filepath.Join(d, "package-lock.json"), "{}")
	if state, _, base := restore(filepath.Join(d, "node_modules"), h); state != "locked" || base != d {
		t.Fatal(state, base)
	}
}

func TestRestoreThroughLink(t *testing.T) {
	h := sandbox(t)
	write(t, filepath.Join(h, "real", "web", "package-lock.json"), "{}")
	if err := os.Symlink(filepath.Join(h, "real"), filepath.Join(h, "alias")); err != nil {
		t.Skip(err)
	}
	if state, _, _ := restore(filepath.Join(h, "alias", "web", "node_modules"), h); state != "none" {
		t.Fatal(state)
	}
}

func TestImporterLimits(t *testing.T) {
	h := sandbox(t)
	name := filepath.Join(h, "lock")
	write(t, name, "importers:\n  app: {}\n")
	link := filepath.Join(h, "alias")
	if os.Symlink(name, link) == nil && pnpmImporter(link, "app") {
		t.Fatal("followed symlink")
	}
	if err := os.Truncate(name, (64<<20)+1); err != nil {
		t.Fatal(err)
	}
	if pnpmImporter(name, "app") || pnpmImporter(h, "app") {
		t.Fatal("accepted oversized lock or directory")
	}
}

func TestManifestEvidence(t *testing.T) {
	for _, tc := range []struct{ local, parent, want string }{
		{"", "", "none"}, {"{", "", "none"}, {"[]", "", "none"}, {"null", "", "none"}, {"\ufeff{}", "", "listed"},
		{"{}", `{"Workspaces":["*"]}`, "listed"}, {"{}", `{"workspaces":{"Packages":["*"]}}`, "listed"},
		{"{}", `{"workspaces":["*","!packages/{ui,shared}"]}`, "none"},
	} {
		h := sandbox(t)
		d := h
		if tc.parent != "" {
			write(t, filepath.Join(h, "package.json"), tc.parent)
			write(t, filepath.Join(h, "package-lock.json"), "{}")
			d = filepath.Join(h, "web")
		}
		write(t, filepath.Join(d, "package.json"), tc.local)
		check := func() {
			if got, _, _ := restore(filepath.Join(d, "node_modules"), h); got != tc.want {
				t.Errorf("%v: %s", tc, got)
			}
		}
		check()
		if tc.parent == "" && tc.want == "none" {
			write(t, filepath.Join(d, "package-lock.json"), "{}")
			check()
		}
	}
}

func TestLargeLocalManifestWithLock(t *testing.T) {
	h := sandbox(t)
	write(t, filepath.Join(h, "package-lock.json"), "{}")
	write(t, filepath.Join(h, "package.json"), "{}"+strings.Repeat(" ", 1<<20))
	if got, _, _ := restore(filepath.Join(h, "node_modules"), h); got != "none" {
		t.Fatal(got)
	}
}
