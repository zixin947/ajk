package cli

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestInteractiveCacheDefaults(t *testing.T) {
	f := setupClean(t)
	h := filepath.Dir(f.root)
	dir := filepath.Join(h, ".npm", "_cacache")
	mustClean(t, os.MkdirAll(dir, 0700))
	file := filepath.Join(dir, "data")
	mustClean(t, os.WriteFile(file, []byte("fixture"), 0600))
	mustClean(t, os.WriteFile(filepath.Join(h, "npm"), []byte(`#!/bin/sh
case "$*" in
 "config get cache") echo "$HOME/.npm";;
 "cache clean --force --cache $HOME/.npm") /bin/rm "$HOME/.npm/_cacache/data";;
 *) exit 1;;
esac
`), 0700))
	t.Setenv("PATH", h+":"+os.Getenv("PATH"))
	run := func(input string, args ...string) string {
		var out, errs strings.Builder
		if code := runClean(args, strings.NewReader(input), input != "", &out, &errs); code != 0 {
			t.Fatalf("%d %s %s", code, out.String(), errs.String())
		}
		return out.String()
	}
	for _, args := range [][]string{{"--safe", "--yes"}, {"--yes"}} {
		run("", args...)
		f.exists(file, true)
	}
	if out := run("n\n\n"); !strings.Contains(out, "[x] tool-cache") || !strings.Contains(out, "计划清理 0 项") {
		t.Fatal(out)
	}
	f.exists(file, true)
	if out := run("n\na\n\nyes\n"); !strings.Contains(out, "成功 1") {
		t.Fatal(out)
	}
	f.exists(file, false)
}

func TestBusyInteractiveCache(t *testing.T) {
	f := setupClean(t)
	h := filepath.Dir(f.root)
	dir := filepath.Join(h, "Library/Caches/pip")
	mustClean(t, os.MkdirAll(dir, 0700))
	file := filepath.Join(dir, "fixture")
	mustClean(t, os.WriteFile(file, []byte("data"), 0600))
	mustClean(t, os.WriteFile(filepath.Join(h, "pip"), []byte("#!/bin/sh\ntouch ran\nexit 1\n"), 0700))
	t.Setenv("PATH", h+":"+os.Getenv("PATH"))
	mustClean(t, os.WriteFile(filepath.Join(h, "install"), []byte("echo ready; read -r stop\n"), 0600))
	cmd := exec.CommandContext(t.Context(), "/bin/sh", "install")
	cmd.Args[0] = "pip"
	cmd.Dir = h
	in, err := cmd.StdinPipe()
	mustClean(t, err)
	out, err := cmd.StdoutPipe()
	mustClean(t, err)
	mustClean(t, cmd.Start())
	defer func() { in.Close(); cmd.Wait() }()
	if !bufio.NewScanner(out).Scan() {
		t.Fatal("fixture not running")
	}
	var text strings.Builder
	if code := runClean(nil, strings.NewReader("\nyes\n"), true, &text, &text); code != 0 {
		t.Fatal(code, text.String())
	}
	for _, want := range []string{"[x] tool-cache pip", "这次跳过（少腾 4.0 B）", "计划清理 0 项"} {
		if !strings.Contains(text.String(), want) {
			t.Fatal(want, text.String())
		}
	}
	f.exists(file, true)
	f.exists(filepath.Join(h, "ran"), false)
}
