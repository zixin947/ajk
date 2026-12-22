package safety

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

var procEntries = func() ([]os.DirEntry, error) { return os.ReadDir("/proc") }
var readProcess = processPaths

func restrictedProc(r io.Reader) bool {
	scanner := bufio.NewScanner(r)
	found := false
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 4 || fields[1] != "/proc" || fields[2] != "proc" {
			continue
		}
		found = true
		for _, opt := range strings.Split(fields[3], ",") {
			if strings.HasPrefix(opt, "hidepid=") && opt != "hidepid=0" && opt != "hidepid=off" {
				return true
			}
		}
	}
	return !found || scanner.Err() != nil
}

func gone(err error) bool { return errors.Is(err, syscall.ENOENT) || errors.Is(err, syscall.ESRCH) }

func openPaths(ctx context.Context) (map[string]bool, int, error) {
	mounts, err := os.Open("/proc/self/mounts")
	if err != nil {
		return nil, 0, err
	}
	defer mounts.Close()
	unknown := errors.New("insufficient process visibility")
	if restrictedProc(mounts) {
		return nil, 0, unknown
	}
	entries, err := procEntries()
	if err != nil {
		return nil, 0, err
	}
	paths := map[string]bool{}
	own := map[string]bool{}
	defer includeSelf(paths, own)
	total, denied := 0, 0
	other := false
	for _, entry := range entries {
		if ctx.Err() != nil {
			return nil, denied, ctx.Err()
		}
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		info, err := entry.Info()
		if gone(err) {
			continue
		}
		if err != nil {
			return nil, denied, err
		}
		if pid != os.Getpid() {
			other = true
		}
		if info.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) {
			continue
		}
		target := paths
		if pid == os.Getpid() {
			target = own
		}
		err = readProcess(ctx, filepath.Join("/proc", entry.Name()), target)
		switch {
		case gone(err):
			continue
		case errors.Is(err, syscall.EACCES) || errors.Is(err, syscall.EPERM):
			denied++
		case err != nil:
			return nil, denied, err
		}
		total++
	}
	if !other || total == 0 || denied*2 > total {
		return paths, denied, unknown
	}
	return paths, denied, nil
}

func processPaths(ctx context.Context, base string, paths map[string]bool) error {
	cwd, err := os.Readlink(filepath.Join(base, "cwd"))
	if err != nil {
		return err
	}
	mark(paths, cwd)
	fds, err := os.ReadDir(filepath.Join(base, "fd"))
	if err != nil {
		return err
	}
	for _, fd := range fds {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		path, err := os.Readlink(filepath.Join(base, "fd", fd.Name()))
		// A descriptor may close while the process remains alive.
		if gone(err) {
			continue
		}
		if err != nil {
			return err
		}
		mark(paths, path)
	}
	return nil
}
