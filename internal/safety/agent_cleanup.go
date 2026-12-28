package safety

import (
	"context"
	"errors"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

var lockCodex func(string) (func(), error)
var codexOccupied func(context.Context, string) bool

var blobRunning = func(ctx context.Context) string { return desktopProcess(ctx, "Cursor") }

func agentProcess(ctx context.Context, i scan.Item) string {
	if i.StorageKind == "blob" && i.Kind == scan.AgentCache {
		return blobRunning(ctx)
	}
	if i.Kind == scan.AgentVersion {
		if i.Agent == "codex" && codexOccupied != nil {
			if _, e := os.Lstat(i.Path); !os.IsNotExist(e) && codexOccupied(ctx, i.Path) {
				return "Codex 发行包正在使用或占用未知"
			}
		}
		// Interpreters can close a script while the process continues to use it.
		c, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		out, e := exec.CommandContext(c, "/bin/ps", "-axww", "-o", "command=").Output()
		if e != nil || len(out) == 0 {
			return "旧版本占用状态未知"
		}
		if strings.Contains(string(out), strings.TrimPrefix(i.Path, "/private/")) {
			return "旧版本正在使用"
		}
		return ""
	}
	if !i.DirectCleanup() {
		return ""
	}
	label := map[string]string{"claudecode": "Claude", "codex": "Codex", "cursor": "Cursor", "opencode": "OpenCode"}[i.Agent]
	if i.Tool == "xcode-derived" {
		label = "Xcode"
	} else if strings.HasPrefix(i.Tool, "cargo-") {
		label = "Cargo"
	}
	return desktopProcess(ctx, label)
}
func desktopProcess(ctx context.Context, label string) string {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	for _, field := range []string{"comm=", "command="} {
		out, e := exec.CommandContext(ctx, "/bin/ps", "-axww", "-o", field).Output()
		if e != nil || len(out) == 0 {
			return label + " 运行状态未知"
		}
		for _, line := range strings.Split(string(out), "\n") {
			line = strings.TrimSpace(line)
			if field == "command=" {
				argv := strings.Fields(line)
				if len(argv) == 0 {
					continue
				}
				line = argv[0]
				if len(argv) > 1 && (filepath.Base(line) == "node" || filepath.Base(line) == "bun") {
					line = argv[1]
				}
			}
			if matchesProcess(line, label) {
				return label + " 正在运行"
			}
		}
	}
	return ""
}
func agentRecheck(ctx context.Context, home string, item scan.Item, stage string) error {
	original := item
	if !scan.AgentAllowed(home, item, stage) {
		return errors.New("程序版本、入口或缓存目录已变化")
	}
	paths, e := appdir.Resolve()
	if e != nil {
		return e
	}
	cfg, e := paths.ReadConfig()
	if e != nil {
		return e
	}
	if enable, ok := cfg.Preferences.Agents[item.Agent]; ok && !enable {
		return errors.New("Agent 已停用")
	}
	if scan.Protected(cfg.Protect, item) {
		return errors.New("白名单")
	}
	if reason := agentProcess(ctx, item); reason != "" {
		return errors.New(reason)
	}
	if stage != "" {
		if _, e := os.Lstat(item.Path); !os.IsNotExist(e) {
			return errors.New("原位置已重新生成")
		}
		ins := NewInspector(ctx, Policy{Home: home})
		if ins.Incomplete() || ins.Occupied(stage) || ins.Occupied(item.Path) {
			return errors.New("暂存项被占用或占用未知")
		}
		item.Path = stage
	}
	if e := inspectTree(ctx, item); e != nil {
		return e
	}
	if stage != "" {
		if reason := agentProcess(ctx, original); reason != "" {
			return errors.New(reason)
		}
		if original.StorageKind == "blob" {
			if _, err := os.Lstat(original.Path); !os.IsNotExist(err) {
				return errors.New("原位置已重新生成")
			}
		}
		if !scan.AgentAllowed(home, original, stage) {
			return errors.New("暂存期间程序版本或缓存位置变化")
		}
		if item.Kind == scan.AgentVersion {
			if reason := agentProcess(ctx, item); reason != "" {
				return errors.New(reason)
			}
		}
	}
	return verify(item)
}

func matchesProcess(line, label string) bool {
	name := filepath.Base(line)
	if label == "Cargo" {
		return name == "cargo" || name == "rustc" || name == "rust-analyzer" || strings.HasPrefix(name, "cargo-")
	}
	if label == "Xcode" && (name == "xcodebuild" || name == "XCBBuildService") {
		return true
	}
	if label == "OpenCode" {
		name = strings.ToLower(name)
		return name == "opencode" || name == "opencode.app" || strings.HasPrefix(name, "opencode-")
	}
	return name == label || strings.HasPrefix(name, label+" Helper") || strings.Contains(line, "/"+label+".app/Contents/")
}

// InspectBlobs is for read-only observations without a full plan inspector.
func InspectBlobs(ctx context.Context, home string, r *scan.Result) {
	for n := range r.Items {
		i := &r.Items[n]
		if i.Kind != scan.AgentCache || i.StorageKind != "blob" {
			continue
		}
		inspector := NewInspector(ctx, Policy{Home: home})
		i.Protected = inspector.Inspect(ctx, *i)
		inspector.Attach(i)
	}
}
