package safety

import (
	"bytes"
	"context"
	"fmt"
	"golang.org/x/sys/unix"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func openPaths(ctx context.Context) (map[string]bool, int, error) {
	return readOpenPaths(ctx, "-u", fmt.Sprint(os.Getuid()))
}
func readOpenPaths(ctx context.Context, flag, value string) (map[string]bool, int, error) {
	return collect(ctx, flag, value, nil, nil)
}
func snapshotPaths(ctx context.Context, owners map[string][]int, cwd map[int]string) (map[string]bool, int, error) {
	return collect(ctx, "-u", fmt.Sprint(os.Getuid()), owners, cwd)
}
func collect(ctx context.Context, flag, value string, owners map[string][]int, cwd map[int]string) (map[string]bool, int, error) {
	ctx, cancel := context.WithTimeout(ctx, occupancyTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/sbin/lsof", "-nP", flag, value, "-Fpfatn0")
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil {
		return nil, 0, err
	}
	paths := map[string]bool{}
	own := map[string]bool{}
	target := paths
	var current int
	var fd, access, kind, exe string
	defer includeSelf(paths, own)
	for _, field := range strings.Split(string(out), "\x00") {
		field = strings.TrimPrefix(field, "\n")
		if len(field) == 0 {
			continue
		}
		switch field[0] {
		case 'p':
			fd, access, kind, exe = "", "", "", ""
		case 'f':
			fd, access, kind = field[1:], "", ""
		case 'a':
			access = field[1:]
		case 't':
			kind = field[1:]
		}
		if pid, ok := strings.CutPrefix(strings.TrimPrefix(field, "\n"), "p"); ok {
			target = paths
			current, _ = strconv.Atoi(pid)
			if pid == fmt.Sprint(os.Getpid()) || pid == fmt.Sprint(cmd.Process.Pid) {
				target = own
			}
		}
		if name, ok := strings.CutPrefix(strings.TrimPrefix(field, "\n"), "n"); ok {
			if access == "r" && (kind == "DIR" || kind == "REG") {
				if exe == "" {
					exe = executable(current)
				}
				if systemReader(exe, fd, access, kind) {
					continue
				}
			}
			if cwd != nil && fd == "cwd" && filepath.IsAbs(name) {
				cwd[current] = name
			}
			mark(target, name)
			if owners != nil && filepath.IsAbs(name) && current != cmd.Process.Pid {
				ids := owners[name]
				if len(ids) == 0 || ids[len(ids)-1] != current {
					owners[name] = append(ids, current)
				}
			}
		}
	}
	if len(paths) == 0 {
		return nil, 0, fmt.Errorf("empty lsof result")
	}
	return paths, 0, nil
}

func executable(pid int) string {
	b, e := unix.SysctlRaw("kern.procargs2", pid)
	if e == nil && len(b) > 4 {
		if name, _, ok := bytes.Cut(b[4:], []byte{0}); ok {
			return string(name)
		}
	}
	return "-"
}
func systemReader(exe, fd, access, kind string) bool {
	if access != "r" || !strings.HasPrefix(exe, "/System/") || filepath.Clean(exe) != exe {
		return false
	}
	if _, e := strconv.ParseUint(fd, 10, 32); e != nil {
		return false
	}
	if kind == "DIR" {
		return true
	}
	switch filepath.Base(exe) {
	case "mds", "mds_stores", "mdworker", "mdworker_shared":
		return kind == "REG"
	}
	return false
}
