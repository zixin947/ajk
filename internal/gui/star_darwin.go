package gui

import (
	"context"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

func init() {
	localStar = &starClient{timeout: 15 * time.Second, fallback: []string{"/opt/homebrew/bin", "/usr/local/bin"}, open: func(url string) error { return exec.Command("/usr/bin/open", url).Run() }}
	putStar = githubStar
}

func githubStar(ctx context.Context, c *starClient) bool {
	bin, err := exec.LookPath("gh")
	if err != nil || !filepath.IsAbs(bin) {
		bin = ""
		for _, dir := range c.fallback {
			if p, e := exec.LookPath(filepath.Join(dir, "gh")); e == nil {
				bin = p
				break
			}
		}
	}
	if bin == "" {
		return false
	}
	cmd := exec.CommandContext(ctx, bin, "api", "--hostname", "github.com", "-X", "PUT", "user/starred/zixin947/ajk")
	cmd.Env = append(cmd.Environ(), "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1", "GH_NO_EXTENSION_UPDATE_NOTIFIER=1", "GH_PAGER=cat", "GIT_TERMINAL_PROMPT=0")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	// Nil streams use the null device. Never capture or log gh diagnostics.
	return cmd.Run() == nil && ctx.Err() == nil
}
