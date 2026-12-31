package safety

import (
	"context"
	"errors"
	"github.com/zixin947/ajk/internal/scan"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

var errToolBusy = errors.New("正在编译或安装")
var errJobUnknown = errors.New("无法确认是否正在编译或安装")

// BusyTool is deliberately narrow. Unknown status, invalid scope, missing
// evidence and protected content still block selection at the first scan.
func BusyTool(i scan.Item, why string) bool {
	if runtime.GOOS != "darwin" || i.Kind != scan.ToolCache || i.Protected != "" || i.DeleteMode == scan.ReportOnly {
		return false
	}
	return why == errToolBusy.Error() || strings.HasPrefix(i.Tool, "cargo-") && why == "Cargo 正在运行" || i.Tool == "xcode-derived" && why == "Xcode 正在运行"
}

// Global options with a separate argument in pip --help.
var pipValueOptions = []string{
	"--python", "--log", "--keyring-provider", "--proxy", "--retries", "--timeout",
	"--exists-action", "--trusted-host", "--cert", "--client-cert", "--cache-dir",
	"--use-feature", "--use-deprecated",
}

// Match the executable and subcommand, never arbitrary substrings in a
// terminal, an editor or a script's arguments. Do not retain process lines.
func building(tool, line string) bool {
	a := strings.Fields(line)
	if len(a) == 0 {
		return false
	}
	base := func(s string) string { return strings.ToLower(filepath.Base(s)) }
	exe := base(a[0])
	a = a[1:]
	if tool == "brew" {
		// The launcher can appear as a shell script or as Ruby's brew.rb.
		if slices.Contains([]string{"ruby", "bash", "sh", "zsh"}, exe) {
			for len(a) > 0 && strings.HasPrefix(a[0], "-") {
				if a[0] == "-c" || a[0] == "-e" {
					return false
				}
				if (a[0] == "-I" || a[0] == "-r") && len(a) > 1 {
					a = a[1:]
				}
				a = a[1:]
			}
			if len(a) == 0 {
				return false
			}
			exe = base(a[0])
			a = a[1:]
		}
		if exe != "brew" && exe != "brew.rb" && exe != "brew.sh" {
			return false
		}
		for len(a) > 0 && slices.Contains([]string{"-v", "--verbose", "--debug", "-d", "--quiet", "-q"}, a[0]) {
			a = a[1:]
		}
		return len(a) > 0 && slices.Contains([]string{"install", "reinstall", "upgrade", "fetch", "download", "update", "bundle", "cleanup", "cask"}, a[0])
	}
	if exe == "node" || strings.HasPrefix(exe, "python") {
		for len(a) > 0 && strings.HasPrefix(a[0], "-") {
			arg := a[0]
			a = a[1:]
			if arg == "-m" || arg == "--" {
				break
			}
			switch arg {
			case "-e", "--eval", "-c", "-p", "--print":
				return false
			case "-r", "--require", "--import", "--loader", "-X", "-W":
				if len(a) > 0 {
					a = a[1:]
				}
			}
		}
		if len(a) == 0 {
			return false
		}
		exe = base(a[0])
		a = a[1:]
	}
	normalize := func(name string) string {
		for _, ext := range []string{".js", ".cjs", ".mjs"} {
			name = strings.TrimSuffix(name, ext)
		}
		return strings.TrimSuffix(name, "-cli")
	}
	exe = normalize(exe)
	if exe == "corepack" && len(a) > 0 {
		exe = normalize(base(a[0]))
		a = a[1:]
	}
	switch exe {
	case "pn", "pnpm-native":
		exe = "pnpm"
	case "pnx", "pnpx":
		return strings.HasPrefix(tool, "pnpm-")
	}
	family, _, _ := strings.Cut(tool, "-")
	if family == "npx" {
		family = "npm"
	}
	if exe == "npx" {
		return tool == "npx" || strings.HasPrefix(tool, "npx-") || tool == "npm" && len(a) > 0 && strings.HasPrefix(a[0], "create-")
	}
	if family == "go" && slices.Contains([]string{"compile", "link", "cgo", "asm", "vet"}, exe) && strings.Contains(line, "/pkg/tool/") {
		return true
	}
	if family == "pip" && strings.HasPrefix(exe, "pip3") {
		exe = "pip"
	}
	if family == "uv" && exe == "uvx" || family == "bun" && exe == "bunx" {
		return true
	}
	if family != exe {
		return false
	}
	for len(a) > 0 && strings.HasPrefix(a[0], "-") {
		hasValue := slices.Contains([]string{"-C", "--dir", "--cwd", "--prefix", "--cache", "--filter", "-F", "--filter-prod", "--registry", "--userconfig", "--store-dir", "--config-dir", "--location", "--loglevel"}, a[0])
		if family == "pip" {
			hasValue = slices.Contains(pipValueOptions, a[0])
		} else if family == "npm" && (a[0] == "-w" || a[0] == "--workspace") {
			hasValue = true
		}
		if len(a) > 1 && hasValue {
			a = a[1:]
		}
		a = a[1:]
	}
	if len(a) == 0 {
		return exe == "yarn" || exe == "pnpm"
	}
	switch family {
	case "go":
		if a[0] == "mod" || a[0] == "work" {
			return len(a) > 1 && slices.Contains([]string{"download", "tidy", "vendor", "sync", "verify", "why"}, a[1])
		}
		return slices.Contains([]string{"build", "list", "test", "install", "run", "get", "generate", "vet", "clean"}, a[0])
	case "uv":
		if a[0] == "pip" || a[0] == "tool" || a[0] == "python" {
			a = a[1:]
		}
		return len(a) > 0 && slices.Contains([]string{"sync", "run", "build", "install", "lock", "add", "remove", "upgrade", "compile", "uninstall"}, a[0])
	case "pip":
		return slices.Contains([]string{"install", "download", "wheel"}, a[0])
	case "npm", "pnpm", "bun", "yarn":
		if family == "pnpm" && (a[0] == "import" || a[0] == "deploy") {
			return true
		}
		if family == "npm" && (slices.Contains([]string{"init", "install-test", "it", "un"}, a[0]) || a[0] == "audit" && slices.Contains(a[1:], "fix")) {
			return true
		}
		if a[0] == "cache" || a[0] == "store" {
			return len(a) > 1 && slices.Contains([]string{"add", "clean", "prune", "rm", "verify"}, a[1])
		}
		return slices.Contains([]string{"install", "i", "ci", "create", "add", "remove", "uninstall", "update", "upgrade", "rebuild", "dlx", "fetch", "pack", "prune", "build", "x"}, a[0]) || a[0] == "run" && len(a) > 1 && a[1] == "build"
	}
	return false
}

var toolProcesses = func(ctx context.Context) ([]byte, error) {
	return exec.CommandContext(ctx, "/bin/ps", "-axww", "-o", "command=").Output()
}

func toolJob(ctx context.Context, i scan.Item) error {
	if runtime.GOOS != "darwin" || i.Kind != scan.ToolCache || i.DeleteMode != scan.OwnerCommand && i.Tool != "brew" {
		return nil
	}
	c, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	b, e := toolProcesses(c)
	if e != nil || len(b) == 0 {
		return errJobUnknown
	}
	for _, line := range strings.Split(string(b), "\n") {
		if building(i.Tool, line) || usesRunner(i, line) {
			return errToolBusy
		}
	}
	return nil
}
