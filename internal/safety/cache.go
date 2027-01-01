package safety

import (
	"context"
	"errors"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/quiet"
	"github.com/zixin947/ajk/internal/scan"

	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// samePath compares what a tool reports with the folder found on the disk.
var samePath = func(a, b string) bool { return a == b }

// Windows distinguishes a failed query from a different cache directory.
var cacheQueryError error

func cacheValid(home string, i scan.Item) bool {
	h, e := filepath.EvalSymlinks(home)
	if e != nil {
		return false
	}
	real, e := filepath.EvalSymlinks(i.Path)
	return i.Tool != "brew" && e == nil && real == i.Path && i.DeleteMode == scan.OwnerCommand && i.Kind == scan.ToolCache && appdir.ToolCaches(h)[i.Tool] == real
}
func owner(ctx context.Context, home string, i scan.Item) (int64, error) {
	if !cacheValid(home, i) {
		return 0, errors.New("缓存位置异常")
	}
	tool, _, _ := strings.Cut(i.Tool, "-")
	npx := tool == "npx"
	if npx {
		tool = "npm"
	}
	root := i.Path
	if tool == "npm" {
		root = filepath.Dir(root)
	}
	args := map[string]string{"npm": "config get cache", "pnpm": "store path", "bun": "pm cache", "yarn": "cache dir", "pip": "cache dir", "go": "env GOCACHE"}
	clean := map[string]string{"npm": "cache clean --force", "pnpm": "store prune", "bun": "pm cache rm", "yarn": "cache clean", "pip": "cache purge", "go": "clean -cache"}
	if tool == "uv" {
		args[tool] = "cache dir"
		clean[tool] = "cache prune"
	}
	if npx {
		clean[tool] = "cache npx rm --force"
	}
	if i.Tool == "go-mod" {
		args[tool] = "env GOMODCACHE"
		clean[tool] = "clean -modcache"
	}
	bin, err := exec.LookPath(tool)
	if err != nil || !filepath.IsAbs(bin) {
		return 0, errors.New("工具不可用")
	}
	run := func(args string, timeout time.Duration) (string, error) {
		c, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		argv := strings.Fields(args)
		if tool == "npm" && (strings.Contains(i.Tool, "-t3") || strings.HasPrefix(args, "cache ")) {
			argv = append(argv, "--cache", root)
		}
		if runtime.GOOS == "darwin" && tool == "pnpm" && args == "store prune" {
			argv = append(argv, "--config.cache-dir="+scan.PnpmCache(home))
		}
		if tool == "uv" && args == "cache prune" {
			argv = append(argv, "--offline", "--cache-dir", root)
		}
		cmd := quiet.Run(exec.CommandContext(c, bin, argv...))
		cmd.Dir = home
		cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local", "GOPROXY=off", "COREPACK_ENABLE_NETWORK=0", "npm_config_offline=true", "npm_config_update_notifier=false", "PIP_NO_INDEX=1", "PIP_DISABLE_PIP_VERSION_CHECK=1", "YARN_ENABLE_NETWORK=0")
		var b []byte
		var e error
		if tool == "npm" {
			b, e = quiet.NpmOutput(cmd)
		} else {
			b, e = cmd.Output()
		}
		return strings.TrimSpace(string(b)), e
	}
	target, e := run(args[tool], 10*time.Second)
	if e != nil && cacheQueryError != nil {
		return 0, cacheQueryError
	}
	if e != nil || !filepath.IsAbs(target) || !samePath(filepath.Clean(target), root) {
		return 0, errors.New("工具报告的缓存路径不匹配")
	}
	if npx && !scan.NpxSupported(ctx, home, bin) {
		return 0, errors.New("不支持 npx 清理命令")
	}
	if npx && cacheProcessBusy(ctx, i.Path) {
		return 0, errNpxBusy
	}
	before := i.Size.Estimate()
	if tool == "uv" || len(i.ExtraPaths) > 0 {
		before, e = scan.CacheRemaining(i.Path)
		if e != nil {
			return 0, e
		}
		if tool == "uv" {
			if err := uvJob(ctx); err != nil {
				return 0, errUVBusy
			}
		}
	}
	if tool == "pnpm" && runtime.GOOS == "darwin" {
		paths, e := appdir.Resolve()
		if e != nil {
			return 0, e
		}
		cfg, e := paths.ReadConfig()
		if e != nil {
			return 0, e
		}
		if why := i.CheckScope(home, cfg.Protect); why != "" {
			return 0, errors.New(why)
		}
	}
	// The tool's directory query can take several seconds. Reject files
	// added while it was running before asking Go to remove the whole tree.
	if runtime.GOOS == "darwin" && i.Tool == "go-mod" {
		if e := inspectTree(ctx, i); e != nil {
			return 0, e
		}
	}
	if err := i.RecheckBun(ctx); err != nil {
		return 0, err
	}
	if e := toolJob(ctx, i); e != nil {
		return 0, e
	}
	if err := verify(i); err != nil {
		return 0, err
	}
	if _, err := run(clean[tool], 30*time.Minute); err != nil {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		return 0, errors.New("工具未能清理缓存，请检查版本或占用后重试")
	}
	left, err := scan.CacheRemaining(i.Path)
	if err != nil {
		return 0, err
	}
	return max(0, before-left), nil
}

// A node process can keep running a script after closing its source file.
func cacheProcessBusy(ctx context.Context, path string) bool {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/bin/ps", "-axww", "-o", "command=").Output()
	// macOS also exposes /private/tmp and /private/var without /private.
	commands := string(out)
	return err != nil || len(out) == 0 || mentionsMacPath(strings.ToLower(strings.ReplaceAll(commands, "\n", " ")), strings.ToLower(path))
}

var errNpxBusy = errors.New("npx 副本正在使用或占用状态未知")
var errUVBusy = errors.New("uv 正在运行或占用状态未知")

func uvJob(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/bin/ps", "-axww", "-o", "comm=").Output()
	if err != nil || len(out) == 0 {
		return errUVBusy
	}
	for _, line := range strings.Split(string(out), "\n") {
		switch filepath.Base(strings.TrimSpace(line)) {
		case "uv", "uvx":
			return errToolBusy
		}
	}
	return nil
}
