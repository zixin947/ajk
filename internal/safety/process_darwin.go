package safety

import (
	"context"
	"fmt"
	"os"
	"strings"

	"golang.org/x/sys/unix"
)

// Supplement a short-lived snapshot for processes started since collection.
// Enumeration or targeted lookup failure requires a fresh full snapshot.
func processGuard() func(context.Context, *Inspector) bool {
	list := func() ([]unix.KinfoProc, error) { return unix.SysctlKinfoProcSlice("kern.proc.uid", os.Getuid()) }
	procs, err := list()
	if err != nil || len(procs) == 0 {
		return func(context.Context, *Inspector) bool { return false }
	}
	seen := make(map[int32]unix.Timeval, len(procs))
	for _, p := range procs {
		seen[p.Proc.P_pid] = p.Proc.P_starttime
	}
	return func(ctx context.Context, i *Inspector) bool {
		current, e := list()
		if e != nil || len(current) == 0 {
			return false
		}
		var ids []string
		for _, p := range current {
			if start, ok := seen[p.Proc.P_pid]; !ok || start != p.Proc.P_starttime {
				ids = append(ids, fmt.Sprint(p.Proc.P_pid))
				seen[p.Proc.P_pid] = p.Proc.P_starttime
			}
		}
		if len(ids) == 0 {
			return true
		}
		return supplementPaths(ctx, i, ids, readOpenPaths)
	}
}
func supplementPaths(ctx context.Context, i *Inspector, ids []string, read func(context.Context, string, string) (map[string]bool, int, error)) bool {
	extra, denied, err := read(ctx, "-p", strings.Join(ids, ","))
	if err != nil || denied != 0 {
		return false
	}
	for path := range extra {
		i.paths[path] = true
		delete(i.paths, "\x00"+path)
	}
	return true
}
