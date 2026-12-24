package scan

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/zixin947/ajk/internal/quiet"
)

func init() { platformGit = windowsGit }

// windowsGit names the settings without which git misjudges a worktree here.
// AJK runs git without the settings of the system and the user, and Git for
// Windows keeps the line endings there.
func windowsGit(ctx context.Context, dir string, args []string) []string {
	// Without it git passes over what lies beyond 260 characters. It then
	// misses files of the user, and stops halfway through removing a worktree.
	options := []string{"-c", "core.longpaths=true"}
	switch {
	case args[0] == "status":
	case len(args) == 3 && args[0] == "worktree" && args[1] == "remove":
		// It looks at the status of the worktree first.
		dir = args[2]
	default:
		return options
	}
	if value := lineEndings(ctx, dir); value != "" {
		options = append(options, "-c", "core.autocrlf="+value)
	}
	return options
}

// lineEndings is the value the user's own git goes by in dir, from whichever
// file sets it. Without an answer files may look changed, which protects them.
func lineEndings(ctx context.Context, dir string) string {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := quiet.Run(exec.CommandContext(ctx, "git", "-C", dir, "config", "--get", "core.autocrlf"))
	for _, v := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(v), "GIT_") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
