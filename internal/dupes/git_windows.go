package dupes

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/zixin947/ajk/internal/quiet"
)

// tracked marks what git has. Committed twice, it was meant to be there twice.
// Where git gives no answer, nothing goes.
func (f *finder) tracked() {
	repos := f.repos
	for d := filepath.Dir(f.root); ; d = filepath.Dir(d) {
		if _, err := os.Lstat(filepath.Join(d, ".git")); !os.IsNotExist(err) {
			repos = append(repos, d)
			break
		}
		if filepath.Dir(d) == d {
			break
		}
	}
	for _, repo := range repos {
		names, ok := listed(f.ctx, repo)
		if !ok {
			f.warnings = append(f.warnings, "Git 没有给出答案，这个仓库里的文件都没有列出: "+repo)
			low := strings.ToLower(repo)
			for _, x := range f.files {
				x.held = x.held || under(low, x.low) || under(low, f.lroot)
			}
			continue
		}
		for _, n := range names {
			if x := f.byLow[strings.ToLower(filepath.Join(repo, filepath.FromSlash(n)))]; x != nil {
				x.held = true
			}
		}
	}
}

func listed(ctx context.Context, repo string) ([]string, bool) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := quiet.Run(exec.CommandContext(ctx, "git", "-C", repo, "-c", "core.fsmonitor=false", "ls-files", "-z"))
	for _, v := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(v), "GIT_") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_OPTIONAL_LOCKS=0")
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.WaitDelay = time.Second
	if cmd.Run() != nil {
		return nil, false
	}
	return strings.Split(strings.TrimSuffix(out.String(), "\x00"), "\x00"), true
}
