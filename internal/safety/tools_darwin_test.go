package safety

import (
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func toolFixture(t *testing.T, bin string, script string, files map[string]int) (string, map[string]scan.Item) {
	t.Helper()
	h, err := filepath.EvalSymlinks(testenv.Home(t))
	must(t, err)
	for path, n := range files {
		d := filepath.Join(h, path)
		must(t, os.MkdirAll(d, 0700))
		must(t, os.WriteFile(filepath.Join(d, "data"), make([]byte, n), 0600))
	}
	if script != "" {
		must(t, os.WriteFile(filepath.Join(h, bin), []byte("#!/bin/sh\n"+script), 0700))
	}
	t.Setenv("PATH", h)
	items := map[string]scan.Item{}
	for _, i := range scan.RunWithDiscovery(h, appdir.Config{}, nil, false).Items {
		if i.DefaultSelected {
			t.Fatal(i)
		}
		items[i.Tool] = i
	}
	return h, items
}
func TestNpmScopes(t *testing.T) {
	for _, base := range []string{".npm", ".t3/caches/npm", ".t3/caches/npm/%40openai%2Fcodex"} {
		h, items := toolFixture(t, "npm", `case "$*" in
 "cache --help") echo 'npm cache npx rm [<key>...]';;
 "config get cache"*) echo "$HOME/wrong";;
 *) echo deleted > "$HOME/ran";;
 esac`, map[string]int{base + "/_cacache": 2097152, base + "/_npx": 5242880})
		if len(items) != 2 {
			t.Fatalf("%s: %v", base, items)
		}
		for _, i := range items {
			want := int64(2097152)
			if filepath.Base(i.Path) == "_npx" {
				want = 5242880
			}
			if i.Size.Bytes != want || i.Protected != "" {
				t.Fatal(i)
			}
			if _, err := owner(t.Context(), h, i); err == nil {
				t.Fatal("accepted wrong path")
			}
		}
		if _, err := os.Stat(filepath.Join(h, "ran")); !os.IsNotExist(err) {
			t.Fatal("ran cleanup")
		}
	}
}
func TestNpxUnavailable(t *testing.T) {
	for _, script := range []string{"", "echo unsupported"} {
		_, items := toolFixture(t, "npm", script, map[string]int{".npm/_npx": 8})
		if i := items["npx"]; i.DeleteMode != scan.ReportOnly || i.Protected == "" {
			t.Fatal(i)
		}
	}
}

func TestNpxRunning(t *testing.T) {
	h, items := toolFixture(t, "npm", `case "$*" in
 "cache --help") echo 'npm cache npx rm';;
 "config get cache") echo "$HOME/.npm";;
 *) echo deleted > "$HOME/ran";;
 esac`, map[string]int{".npm/_npx": 8})
	i := items["npx"]
	c := exec.Command("/bin/sh", "-c", "while :; do /bin/sleep 1; done", filepath.Join(i.Path, "script"))
	must(t, c.Start())
	defer func() { c.Process.Kill(); c.Wait() }()
	if _, err := owner(t.Context(), h, i); err == nil {
		t.Fatal("busy npx")
	}
	if _, err := os.Stat(filepath.Join(h, "ran")); !os.IsNotExist(err) {
		t.Fatal("ran cleanup")
	}
}
func TestIsolatedNpm(t *testing.T) {
	if os.Getenv("AJK_REAL_NPM") != "1" {
		t.Skip("optional isolated npm")
	}
	path := os.Getenv("PATH")
	h, _ := toolFixture(t, "", "", map[string]int{".npm/_cacache": 2097152, ".npm/_npx": 5242880})
	t.Setenv("PATH", path)
	t.Setenv("npm_config_cache", filepath.Join(h, ".npm"))
	r := scan.RunWithDiscovery(h, appdir.Config{}, nil, false)
	if len(r.Items) != 2 {
		t.Fatal(r)
	}
	for _, i := range r.Items {
		n, err := owner(t.Context(), h, i)
		must(t, err)
		if n != i.Size.Bytes {
			t.Fatal(n, i)
		}
		t.Log(i.Tool, i.Size.Bytes, n)
	}
}
