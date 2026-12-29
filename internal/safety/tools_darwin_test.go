package safety

import (
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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
	if r := (Policy{Home: h}).Delete(t.Context(), i); !r.Skipped || r.Error == "" {
		t.Fatal("busy npx", r)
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

func TestPartialToolCaches(t *testing.T) {
	for _, tool := range []string{"uv", "brew"} {
		d := ".cache/uv"
		if tool == "brew" {
			d = "Library/Caches/Homebrew"
		}
		h, items := toolFixture(t, tool, `case "$*" in
 "cache dir") echo "$HOME/wrong";;
 "cleanup --dry-run") echo "Would remove: /changed (1MB)";;
 *) echo deleted > "$HOME/ran";;
 esac`, map[string]int{d: 1234})
		i := items[tool]
		if i.Size.Bytes != 1234 || i.Size.Estimate() != 0 || i.Notice == "" {
			t.Fatal(i)
		}
		if tool == "brew" && i.DeleteMode != scan.ReportOnly {
			t.Fatal(i)
		}
		i.DeleteMode = scan.OwnerCommand
		i.Protected = ""
		if _, err := owner(t.Context(), h, i); err == nil {
			t.Fatal("accepted unverified cleanup")
		}
		if _, err := os.Stat(filepath.Join(h, "ran")); !os.IsNotExist(err) {
			t.Fatal("ran cleanup")
		}
	}
}

func TestIsolatedUV(t *testing.T) {
	if os.Getenv("AJK_REAL_UV") != "1" {
		t.Skip("optional isolated uv")
	}
	path := os.Getenv("PATH")
	h, _ := toolFixture(t, "", "", map[string]int{".cache/uv/archive-v0/unlinked": 2097152, ".cache/uv/wheels-v5": 5242880})
	t.Setenv("PATH", path)
	t.Setenv("UV_CACHE_DIR", filepath.Join(h, ".cache/uv"))
	r := scan.RunWithDiscovery(h, appdir.Config{}, nil, false)
	if len(r.Items) != 1 {
		t.Fatal(r)
	}
	i := r.Items[0]
	n, err := owner(t.Context(), h, i)
	if err == errUVBusy {
		if left, e := scan.CacheRemaining(i.Path); e != nil || left != 7340032 {
			t.Fatal(left, e)
		}
		t.Skip("uv already active, confirmed no removal")
	}
	must(t, err)
	if i.Size.Estimate() != 0 || n != 2097152 {
		t.Fatal(n, i)
	}
	t.Log(i.Tool, i.Size.Bytes, n)
}

func TestUVBusy(t *testing.T) {
	h, items := toolFixture(t, "uv", `case "$*" in
 "cache dir") echo "$HOME/.cache/uv";;
 *) echo deleted > "$HOME/ran";;
 esac`, map[string]int{".cache/uv": 8})
	data, err := os.ReadFile("/bin/sleep")
	must(t, err)
	exe := filepath.Join(h, "uvx")
	must(t, os.WriteFile(exe, data, 0700))
	cmd := exec.Command(exe, "30")
	must(t, cmd.Start())
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	if _, err := owner(t.Context(), h, items["uv"]); err != errUVBusy {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(h, "ran")); !os.IsNotExist(err) {
		t.Fatal("ran cleanup")
	}
}

func TestMissingNpmReadOnly(t *testing.T) {
	_, items := toolFixture(t, "npm", "", map[string]int{".npm/_cacache": 3, ".npm/_npx": 7})
	for _, key := range []string{"npm", "npx"} {
		if i := items[key]; i.DeleteMode != scan.ReportOnly || i.Protected == "" || i.DefaultSelected {
			t.Fatal(key, i)
		}
	}
}

func TestPrivateNpmLogs(t *testing.T) {
	h, items := toolFixture(t, "npm", `
[ -n "$npm_config_logs_dir" ] && [ -d "$npm_config_logs_dir" ] && [ "$npm_config_logs_dir" != "$HOME/.npm/_logs" ] || exit 4
echo "$npm_config_logs_dir" >> "$HOME/log-paths"
case "$*" in
 "config get cache") echo "$HOME/.npm";;
 "cache --help") echo 'npm cache npx rm';;
 *) exit 1;;
esac`, map[string]int{".npm/_cacache": 900, ".npm/_npx": 300})
	if items["npx"].Protected != "" {
		t.Fatal("help not isolated")
	}
	_, err := owner(t.Context(), h, items["npm"])
	if err == nil || err.Error() != "工具未能清理缓存，请检查版本或占用后重试" {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(h, "log-paths"))
	must(t, err)
	paths := strings.Fields(string(data))
	if len(paths) < 3 {
		t.Fatal("missing help/config/clean")
	}
	for _, p := range paths {
		if _, e := os.Stat(p); !os.IsNotExist(e) {
			t.Fatal("temporary logs left behind")
		}
	}
}

func TestPnpmPinnedPrune(t *testing.T) {
	h, items := toolFixture(t, "pnpm", `
case "$*" in
 "store path") echo "$HOME/Library/pnpm/store/v10";;
 "store prune --config.cache-dir=$XDG_CACHE_HOME/pnpm") exit 0;;
 *) exit 1;;
esac`, map[string]int{"Library/pnpm/store/v10": 900})
	i := items["pnpm-v10"]
	if _, e := owner(t.Context(), h, i); e != nil {
		t.Fatal(e)
	}
	for _, dir := range []string{"dlx", "v12/dlx"} {
		p := filepath.Join(scan.PnpmCache(h), dir)
		if !usesRunner(i, "node "+p+"/task/bin/start.js") || usesRunner(i, "node "+p+"-else/start.js") {
			t.Fatal(dir)
		}
	}
}
