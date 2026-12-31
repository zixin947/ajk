package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

func TestScan(t *testing.T) {
	home := testenv.Home(t)
	paths, err := appdir.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	var args = []string{"scan", "--json"}
	for _, name := range []string{"a", "b", "c"} {
		dir := filepath.Join(home, "nested", "deep", name)
		if err := os.MkdirAll(filepath.Join(dir, "dist"), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
		if name == "c" {
			if err := paths.SaveConfig(appdir.Config{Roots: []string{dir}}); err != nil {
				t.Fatal(err)
			}
		} else {
			args = append(args, "--root", dir)
		}
	}
	for _, count := range []int{2, 1} {
		var out bytes.Buffer
		var result scan.Result
		if run("dev", args, &out, &out) != 0 || json.Unmarshal(out.Bytes(), &result) != nil || result.Schema != 1 || len(result.Items) != count {
			t.Fatal(out.String())
		}
		args = args[:2]
	}
	if err := os.WriteFile(paths.ConfigFile(), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if run("dev", args, &out, &out) == 0 {
		t.Fatal("invalid config accepted")
	}
}

func TestScanFormat(t *testing.T) {
	testenv.Home(t)
	for n, want := range map[int64]string{1200: "1.2 KB", 1500000: "1.5 MB", 1157220910: "1.2 GB"} {
		if got := formatSize(n); got != want {
			t.Errorf("%s != %s", got, want)
		}
	}
	for d, want := range map[time.Duration]string{3 * 24 * time.Hour: "3 天前", 5 * time.Hour: "5 小时前", time.Minute: "1 分钟前", 0: "刚刚"} {
		if got := formatAge(d); got != want {
			t.Errorf("%s != %s", got, want)
		}
	}
}

func TestRoots(t *testing.T) {
	home := testenv.Home(t)
	path := filepath.Join(home, "manual-root")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	invoke := func(want int, args ...string) string {
		t.Helper()
		var b bytes.Buffer
		if code := run("dev", args, &b, &b); code != want {
			t.Fatalf("%v: %d %s", args, code, b.String())
		}
		return b.String()
	}
	paths, err := appdir.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(paths.Config, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.ConfigFile(), []byte(`{"future":42}`), 0600); err != nil {
		t.Fatal(err)
	}
	invoke(1, "roots", "add", home)
	check := func(action, want string) {
		t.Helper()
		if got := invoke(0, "roots", action, path); got != want+" "+path+"\n" {
			t.Fatalf("got %q, want %s", got, want)
		}
	}
	check("add", "已添加")
	check("add", "已存在")
	if got := invoke(0, "roots", "list"); !strings.Contains(got, "用户添加") || strings.Count(got, "\n") != 1 {
		t.Fatal(got)
	}
	invoke(0, "scan", "--no-agent-roots", "--json")
	check("remove", "已移除")
	check("remove", "不在列表中")
	data, err := os.ReadFile(paths.ConfigFile())
	if err != nil || !bytes.Contains(data, []byte(`"future":42`)) {
		t.Fatal(err, string(data))
	}
	if got := invoke(0, "roots", "list"); got != "" {
		t.Fatal(got)
	}
}

func TestScanInteractivePreview(t *testing.T) {
	home := testenv.Home(t)
	dir := filepath.Join(home, "project")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if run("dev", []string{"scan", "--json", "--interactive-defaults", "--root", dir}, &out, &out) != 0 || !json.Valid(out.Bytes()) {
		t.Fatal(out.String())
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatal(err)
	}
}
