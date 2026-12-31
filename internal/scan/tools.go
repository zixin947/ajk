package scan

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/quiet"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

func (s *scanner) tools(checkBun bool, sel *Selection) {
	home, e := filepath.EvalSymlinks(s.home)
	if e != nil {
		return
	}
	s.extraTools(home)
	var checked, supported bool
	for tool, path := range appdir.ToolCaches(home) {
		info, e := os.Lstat(path)
		if e != nil || !info.IsDir() {
			continue
		}
		real, e := filepath.EvalSymlinks(path)
		if e != nil || real != path {
			continue
		}
		i := Item{Kind: ToolCache, Tool: tool, Path: path, ID: fmt.Sprintf("%x", sha256.Sum256([]byte(path))), Project: Project{Name: "开发工具缓存", Root: home}, Rebuildable: true, DeleteMode: OwnerCommand}
		if runtime.GOOS == "darwin" && strings.HasPrefix(tool, "pnpm-") {
			i.ExtraPaths = []string{PnpmCache(home)}
		}
		if tool == "go-mod" {
			i.Notice = "Go 模块缓存清理后需重新下载，离线构建可能失败"
		}
		if tool == "bun" {
			i.Notice = "清理 Bun 全局存储后可能需要重新安装依赖"
			if runtime.GOOS == "darwin" && checkBun {
				i.bunRoots = append([]string{}, s.bunRoots...)
				if err := i.checkBun(s.ctx); err != nil {
					i.Protected = err.Error()
				}
			}
		}
		bin, _, _ := strings.Cut(tool, "-")
		if tool == "uv" {
			i.Notice = "仅移除未使用的缓存，实际释放量可能少于总占用，未计入预计释放量"
		}
		if tool == "brew" {
			if sel != nil && !sel.IDs[fmt.Sprintf("%x", sha256.Sum256([]byte(filepath.Join(path, "downloads"))))] {
				continue
			}
			i.brewCache(s.ctx, home)
		} else if bin == "npx" {
			if !checked {
				npm, _ := exec.LookPath("npm")
				supported = NpxSupported(s.ctx, home, npm)
				checked = true
			}
			if !supported {
				i.DeleteMode = ReportOnly
				i.Protected = "npm 不可用或不支持清理 npx 副本"
			}
		} else if p, e := exec.LookPath(bin); e != nil || !filepath.IsAbs(p) {
			if bin == "npm" {
				i.DeleteMode = ReportOnly
			}
			i.Protected = "找不到所属工具"
		}
		s.result.Items = append(s.result.Items, i)
	}
}

// CacheRemaining uses the same accounting before and after the owner command.
func CacheRemaining(path string) (int64, error) {
	if _, e := os.Lstat(path); os.IsNotExist(e) {
		return 0, nil
	}
	r := Result{Items: []Item{{Kind: ToolCache, Path: path}}}
	measure(&r, func(int) {})
	if r.Items[0].Size.Status != "complete" {
		return 0, errors.New("清理后缓存大小未知")
	}
	return r.Items[0].Size.Estimate(), nil
}

// NpxSupported checks the local command grammar without listing package contents.
func NpxSupported(ctx context.Context, home, bin string) bool {
	if !filepath.IsAbs(bin) {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := quiet.Run(exec.CommandContext(ctx, bin, "cache", "--help"))
	cmd.Dir = home
	out, err := quiet.NpmOutput(cmd)
	return err == nil && strings.Contains(string(out), "npm cache npx rm")
}

// InteractiveDefaults is intentionally separate from scan defaults and auto.
func (r *Result) InteractiveDefaults(manual []string) {
	for n, i := range r.Items {
		if runtime.GOOS != "darwin" {
			return
		}
		if i.filterFinder {
			i.LastActivity = i.outputWork
			if i.ProjectActivity != "" {
				i.ProjectActivity = ""
				if !i.projectWork.IsZero() {
					i.ProjectActivity = i.projectWork.UTC().Format(time.RFC3339Nano)
				}
			}
			r.Items[n] = i
		}
		idle := false
		if i.interactiveIdle && i.Protected == "" && i.Size.Status == "complete" && i.Rebuildable && i.Restore != "none" && !i.LastActivity.IsZero() {
			at, e := time.Parse(time.RFC3339Nano, i.ProjectActivity)
			days := 7
			now := time.Now()
			if i.Temporary() {
				now = tempNow()
				days = 1
			}
			if i.NoRecord && !(i.LinkedRoot != "" && i.ActivityRoot == i.LinkedRoot) {
				days = 30
			}
			cutoff := now.Add(-time.Duration(days) * 24 * time.Hour)
			idle = e == nil && at.Unix() > 0 && i.LastActivity.Unix() > 0 && !at.After(cutoff) && !i.LastActivity.After(cutoff)
		}
		// A move can be newer than all the modification times. Withdraw
		// that default, but keep an unchanged safe choice eligible as before.
		if i.filterFinder && i.DefaultSelected && !idle {
			r.Items[n].DefaultSelected = false
			r.ReclaimableBytes -= i.Size.Estimate()
		}
		agent := i.AgentCleanup() && i.StorageKind != "blob" && i.Rebuildable && i.DeleteMode == Permanent && i.Protected == "" && i.Size.Status == "complete"
		if (idle || agent || i.interactiveCache(runtime.GOOS) && !slices.Contains(manual, i.Tool)) && !i.DefaultSelected {
			r.Items[n].DefaultSelected = true
			if idle {
				r.Items[n].InteractiveOnly = true
			}
			r.ReclaimableBytes += i.Size.Estimate()
		}
	}
}

func DefaultTool(name string) bool {
	switch name {
	case "brew", "bun", "npm", "npm-t3", "npm-t3-codex", "npx", "npx-t3", "npx-t3-codex", "pnpm-v3", "pnpm-v10", "pnpm-v11", "yarn", "pip", "go", "go-mod", "uv", "cargo-checkouts", "cargo-registry-cache", "cargo-registry-src", "xcode-derived":
		return true
	default:
		return false
	}
}
func (i Item) interactiveCache(platform string) bool {
	return !i.BunLinked && DefaultTool(i.Tool) && platform == "darwin" && i.Kind == ToolCache && i.Rebuildable && i.Protected == "" && i.Size.Status == "complete" &&
		(i.DeleteMode == OwnerCommand && i.Tool != "brew" || i.DeleteMode == Permanent && (i.DirectCleanup() || i.Tool == "brew" && i.brew != nil))
}

// An old snapshot may lose a tick but never gain one from a settings change.
func (r *Result) ApplyToolPreferences(manual []string, enable bool) {
	if runtime.GOOS != "darwin" {
		return
	}
	for n, i := range r.Items {
		if i.Kind != ToolCache {
			continue
		}
		if slices.Contains(manual, i.Tool) {
			r.Items[n].DefaultSelected = false
		} else if enable && i.interactiveCache(runtime.GOOS) {
			r.Items[n].DefaultSelected = true
		}
	}
	r.Recount()
}
