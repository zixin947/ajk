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
	cmd := exec.CommandContext(ctx, "/usr/sbin/lsof", "-nP", "-u", fmt.Sprint(os.Getuid()), "-Fn0")
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil {
		return nil, 0, err
	}
	paths := map[string]bool{}
	for _, field := range strings.Split(string(out), "\x00") {
		if name, ok := strings.CutPrefix(strings.TrimPrefix(field, "\n"), "n"); ok {
			mark(paths, name)
		}
	}
	if len(paths) == 0 {
		return nil, 0, fmt.Errorf("empty lsof result")
	}
	return paths, 0, nil
}
