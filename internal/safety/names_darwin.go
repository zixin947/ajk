package safety

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var channel = regexp.MustCompile(`(?i)(?: +(?:- +)?(?:nightly|beta|insiders|preview|canary|dev)| +\((?:nightly|beta|insiders|preview|canary|dev)\))$`)
var qualified = regexp.MustCompile(`^[a-zA-Z_$][a-zA-Z0-9_$]*(\.[a-zA-Z_$][a-zA-Z0-9_$]*)*$`)

func shellName(name string) bool {
	switch strings.ToLower(name) {
	case "bash", "sh", "zsh", "fish", "fish-shell", "dash", "ksh", "tcsh", "csh", "nu":
		return true
	}
	return false
}
func display(name string) string {
	switch strings.ToLower(name) {
	case "claude", "claude-code":
		return "Claude Code"
	case "codex", "codex-cli", "codex-code-mode-host":
		return "Codex"
	case "terminal":
		return "终端"
	case "agy":
		return "Antigravity"
	case "iterm2":
		return "iTerm2"
	case "code":
		return "Visual Studio Code"
	case "chatgpt":
		return "ChatGPT"
	case "gemini":
		return "Gemini"
	case "opencode":
		return "OpenCode"
	case "cursor":
		return "Cursor"
	case "t3":
		return "T3 Code"
	case "cursor-agent":
		return "Cursor"
	}
	return name
}
func agentInstall(path string) string {
	for _, pair := range [][2]string{
		{"/.local/share/claude/versions/", "Claude Code"}, {"/.local/share/cursor-agent/", "Cursor"},
		{"/@openai/codex/", "Codex"}, {"/@anthropic-ai/", "Claude Code"}, {"/.codex/", "Codex"}, {"/gemini-cli/", "Gemini"},
	} {
		if strings.Contains(path, pair[0]) {
			return pair[1]
		}
	}
	return ""
}

// Never use an arbitrary positional argument as a display name.
func script(runtime string, args []string) (string, string) {
	name := ""
	skip := false
	for j, arg := range args {
		if a := agentInstall(arg); a != "" {
			return a, "agent"
		}
		if skip {
			skip = false
			continue
		}
		if strings.HasPrefix(arg, "-") {
			switch arg {
			case "--token", "--key", "--api-key", "--password", "--secret", "-cp", "-classpath", "--class-path", "-e", "-c", "--eval", "--require", "-r", "--loader", "--import":
				skip = true
			}
			continue
		}
		if arg == "" || strings.ContainsAny(arg, "=?#\r\n\\\x1b") || strings.Contains(arg, "://") {
			continue
		}
		base := filepath.Base(arg)
		ext := filepath.Ext(base)
		stem := strings.TrimSuffix(base, ext)
		if class(stem) == "agent" {
			return display(stem), "agent"
		}
		if name != "" {
			continue
		}
		if runtime == "python" && j > 0 && args[j-1] == "-m" && qualified.MatchString(arg) {
			name = arg
			continue
		}
		if runtime == "java" && qualified.MatchString(arg) {
			name = arg[strings.LastIndexByte(arg, '.')+1:]
			continue
		}
		if filepath.IsAbs(arg) {
			if f, e := os.Stat(arg); e != nil || !f.Mode().IsRegular() {
				continue
			}
		} else {
			switch ext {
			case ".js", ".ts", ".mjs", ".cjs", ".py", ".rb", ".jar":
			default:
				continue
			}
		}
		name = stem
		if ext == "" {
			name = base
		}
	}
	return name, ""
}
