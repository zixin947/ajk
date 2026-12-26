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

// listed asks git for the files it has in a repository.
func listed(ctx context.Context, repo string) ([]string, bool) {
	names, ok := ask(ctx, "-C", repo, "-c", "core.fsmonitor=false", "ls-files", "-z")
	if ok {
		return names, true
	}
	// One that belongs to another account is only opened if the user said so.
	args := []string{"-C", repo, "-c", "core.fsmonitor=false"}
	for _, from := range []string{"--system", "--global"} {
		trusted, _ := ask(ctx, "config", from, "--includes", "-z", "--get-all", "safe.directory")
		for _, folder := range trusted {
			args = append(args, "-c", "safe.directory="+folder)
		}
	}
	if len(args) == 4 {
		return nil, false
	}
	return ask(ctx, append(args, "ls-files", "-z")...)
}

// ask runs git, which answers with a list. It looks at no settings of the user
// unless they are what is asked for, as these may start programs.
func ask(ctx context.Context, args ...string) ([]string, bool) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := quiet.Run(exec.CommandContext(ctx, "git", args...))
	for _, v := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(v), "GIT_") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_OPTIONAL_LOCKS=0")
	if args[0] != "config" {
		cmd.Env = append(cmd.Env, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)
	}
	cmd.Env = append(cmd.Env, gitEnv...)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.WaitDelay = time.Second
	if cmd.Run() != nil {
		return nil, false
	}
	return strings.Split(strings.TrimSuffix(out.String(), "\x00"), "\x00"), true
}

var gitEnv []string // more for git, in tests
