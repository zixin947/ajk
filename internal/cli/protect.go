package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
)

func runProtect(args []string, out, errs io.Writer) int {
	if !(len(args) == 1 && args[0] == "list" || len(args) == 2 && (args[0] == "add" || args[0] == "remove") && args[1] != "") {
		fmt.Fprintln(errs, "Usage: ajk protect list | add PATH | remove PATH")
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
	p := &cfg.Protect
	if args[0] == "list" {
		for _, v := range p.Projects {
			fmt.Fprintln(out, "项目", v)
		}
		for _, v := range p.Paths {
			fmt.Fprintln(out, "路径", v)
		}
		return 0
	}
	path, err := filepath.Abs(args[1])
	if err != nil {
		return fail(err)
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		if args[0] == "add" || !os.IsNotExist(err) {
			return fail(err)
		}
		real = path
	}
	root := ""
	if err == nil {
		root, err = scan.ProjectRoot(real)
		if err != nil {
			return fail(err)
		}
	}
	if args[0] == "add" {
		list := &p.Paths
		if root != "" {
			real = root
			list = &p.Projects
		}
		if !slices.Contains(*list, real) {
			*list = append(*list, real)
		}
	} else {
		matches := func(v string) bool { return v == path || v == real || v == root }
		p.Paths = slices.DeleteFunc(p.Paths, matches)
		p.Projects = slices.DeleteFunc(p.Projects, matches)
	}
	if err := paths.SaveConfig(cfg); err != nil {
		return fail(err)
	}
	fmt.Fprintln(out, args[0], real)
	return 0
}
