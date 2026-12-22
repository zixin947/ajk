package safety

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

func openPaths(ctx context.Context) (map[string]bool, int, error) {
	return readOpenPaths(ctx, "-u", fmt.Sprint(os.Getuid()))
}
func readOpenPaths(ctx context.Context, flag, value string) (map[string]bool, int, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/sbin/lsof", "-nP", flag, value, "-Fpn0")
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil {
		return nil, 0, err
	}
	paths := map[string]bool{}
	own := map[string]bool{}
	target := paths
	defer includeSelf(paths, own)
	for _, field := range strings.Split(string(out), "\x00") {
		if pid, ok := strings.CutPrefix(strings.TrimPrefix(field, "\n"), "p"); ok {
			target = paths
			if pid == fmt.Sprint(os.Getpid()) || pid == fmt.Sprint(cmd.Process.Pid) {
				target = own
			}
		}
		if name, ok := strings.CutPrefix(strings.TrimPrefix(field, "\n"), "n"); ok {
			mark(target, name)
		}
	}
	if len(paths) == 0 {
		return nil, 0, fmt.Errorf("empty lsof result")
	}
	return paths, 0, nil
}
