package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zixin947/ajk/internal/appdir"
)

func TestBrewInteractiveOnly(t *testing.T) {
	f := setupClean(t)
	h := filepath.Dir(f.root)
	root := appdir.ToolCaches(h)["brew"]
	t.Setenv("HOMEBREW_CACHE", root)
	t.Setenv("PATH", h+":"+os.Getenv("PATH"))
	mustClean(t, os.WriteFile(filepath.Join(h, "brew"), []byte("#!/bin/sh\ntest \"$*\" = --cache || exit 1\necho \"$HOMEBREW_CACHE\"\n"), 0700))
	file := filepath.Join(root, "downloads", strings.Repeat("a", 64)+"--demo.tar.gz")
	mustClean(t, os.MkdirAll(filepath.Dir(file), 0700))
	mustClean(t, os.WriteFile(file, []byte("demo"), 0600))
	run := func(input string, args ...string) string {
		var out strings.Builder
		if code := runClean(args, strings.NewReader(input), input != "", &out, &out); code != 0 {
			t.Fatal(code, out.String())
		}
		return out.String()
	}
	for _, args := range [][]string{{"--yes"}, {"--safe", "--yes"}, {"--dry-run"}} {
		if out := run("", args...); strings.Contains(out, "[x] tool-cache brew") {
			t.Fatal(out)
		}
		f.exists(file, true)
	}
	cfg, err := f.paths.ReadConfig()
	mustClean(t, err)
	cfg.Preferences.ManualTools = []string{"brew"}
	mustClean(t, f.paths.SaveConfig(cfg))
	if out := run("\n"); !strings.Contains(out, "[ ] tool-cache brew") {
		t.Fatal(out)
	}
	cfg.Preferences.ManualTools = nil
	mustClean(t, f.paths.SaveConfig(cfg))
	if out := run("\nno\n"); !strings.Contains(out, "[x] tool-cache brew") || !strings.Contains(out, "需要时会重新下载") {
		t.Fatal(out)
	}
	f.exists(file, true)
	if out := run("\nyes\n"); !strings.Contains(out, "成功 1") {
		t.Fatal(out)
	}
	f.exists(file, false)
	f.exists(filepath.Dir(file), true)
}
