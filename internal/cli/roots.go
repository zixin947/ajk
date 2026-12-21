package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
)

func runRoots(args []string, out, errs io.Writer) int {
	if !(len(args) == 1 && args[0] == "list" || len(args) == 2 && (args[0] == "add" || args[0] == "remove") && args[1] != "") {
		fmt.Fprintln(errs, "Usage: ajk roots list | add PATH | remove PATH")
		return 2
	}
	fail := func(err error) int { fmt.Fprintln(errs, err); return 1 }
	paths, err := appdir.Resolve()
	if err != nil {
		return fail(err)
	}
	cfg, err := paths.ReadConfig()
	if err != nil {
		return fail(err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return fail(err)
	}
	if args[0] == "list" {
		roots, warnings := scan.ListRoots(home, cfg)
		for _, w := range warnings {
			fmt.Fprintln(errs, w)
		}
		for _, r := range roots {
			fmt.Fprintf(out, "%s\t%s\n", strings.Join(r.Sources, ", "), r.Path)
		}
		return 0
	}
	path, err := filepath.Abs(args[1])
	if err != nil {
		return fail(err)
	}
	status := "已添加"
	if args[0] == "add" {
		if _, err := scan.ValidateRoot(home, path); err != nil {
			return fail(err)
		}
		if slices.Contains(cfg.Roots, path) {
			fmt.Fprintln(out, "已存在", path)
			return 0
		}
		cfg.Roots = append(cfg.Roots, path)
	} else {
		status = "已移除"
		before := len(cfg.Roots)
		cfg.Roots = slices.DeleteFunc(cfg.Roots, func(r string) bool { return filepath.Clean(r) == path })
		if len(cfg.Roots) == before {
			fmt.Fprintln(out, "不在列表中", path)
			return 0
		}
	}
	if err := paths.SaveConfig(cfg); err != nil {
		return fail(err)
	}
	fmt.Fprintln(out, status, path)
	return 0
}
