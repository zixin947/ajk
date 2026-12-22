package safety

import (
	"context"
	"errors"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func cacheValid(home string, i scan.Item) bool {
	h, e := filepath.EvalSymlinks(home)
	if e != nil {
		return false
	}
	real, e := filepath.EvalSymlinks(i.Path)
	return e == nil && real == i.Path && i.DeleteMode == scan.OwnerCommand && i.Kind == scan.ToolCache && appdir.ToolCaches(h)[i.Tool] == real
}
func owner(ctx context.Context, home string, i scan.Item) (int64, error) {
	if !cacheValid(home, i) {
		return 0, errors.New("缓存位置异常")
	}
	tool, _, _ := strings.Cut(i.Tool, "-")
	args := map[string]string{"npm": "config get cache", "pnpm": "store path", "bun": "pm cache", "yarn": "cache dir", "pip": "cache dir", "go": "env GOCACHE"}
	clean := map[string]string{"npm": "cache clean --force", "pnpm": "store prune", "bun": "pm cache rm", "yarn": "cache clean", "pip": "cache purge", "go": "clean -cache"}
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
		cmd := exec.CommandContext(c, bin, strings.Fields(args)...)
		cmd.Dir = home
		cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local", "GOPROXY=off", "COREPACK_ENABLE_NETWORK=0", "npm_config_offline=true", "npm_config_logs_max=0", "npm_config_update_notifier=false", "PIP_NO_INDEX=1", "PIP_DISABLE_PIP_VERSION_CHECK=1", "YARN_ENABLE_NETWORK=0")
		b, e := cmd.Output()
		return strings.TrimSpace(string(b)), e
	}
	target, e := run(args[tool], 10*time.Second)
	if e != nil || !filepath.IsAbs(target) || filepath.Clean(target) != i.Path {
		return 0, errors.New("工具报告的缓存路径不匹配")
	}
	if err := verify(i); err != nil {
		return 0, err
	}
	if _, err := run(clean[tool], 30*time.Minute); err != nil {
		return 0, err
	}
	var left int64
	err = filepath.WalkDir(i.Path, func(path string, d fs.DirEntry, e error) error {
		if os.IsNotExist(e) && path == i.Path {
			return nil
		}
		if e != nil {
			return e
		}
		if d.Type().IsRegular() {
			f, e := d.Info()
			if e != nil {
				return e
			}
			left += f.Size()
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return max(0, i.Size.Bytes-left), nil
}
