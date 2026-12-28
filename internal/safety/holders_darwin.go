package safety

import (
	"bytes"
	"context"
	"encoding/binary"
	"github.com/zixin947/ajk/internal/scan"
	"golang.org/x/sys/unix"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

func occupied(paths map[string]bool, path string) bool {
	if paths[path] {
		return true
	}
	real, e := filepath.EvalSymlinks(path)
	return e == nil && paths[real]
}
func (i *Inspector) Occupied(path string) bool { return occupied(i.paths, path) }
func (i *Inspector) Attach(v *scan.Item) {
	v.Holders = nil
	if v.Kind == scan.AgentCache && v.StorageKind == "blob" {
		v.ProtectBlob()
		return
	}
	if v.WorkspaceState == "locked" {
		v.Unlockable = false
		v.ProgramState = "unknown"
		if i.Occupied(v.Path) {
			v.ProgramState = "running"
		} else if !i.Incomplete() {
			v.ProgramState = "stopped"
			v.Unlockable = v.Protected == "" && v.MayUnlock()
		}
		if !v.Unlockable {
			v.DeleteMode = scan.ReportOnly
		}
		return
	}
	if v.Protected != "正被占用" {
		return
	}
	real, _ := filepath.EvalSymlinks(v.Path)
	ids := map[int]bool{}
	for path, pids := range i.owners {
		if path == v.Path || strings.HasPrefix(path, v.Path+"/") || real != "" && (path == real || strings.HasPrefix(path, real+"/")) {
			for _, pid := range pids {
				ids[pid] = true
			}
		}
	}
	if len(ids) == 0 {
		return
	}
	table := i.processes()
	for pid := range ids {
		v.Holders = append(v.Holders, table.holder(pid, v.Path))
	}
	slices.SortFunc(v.Holders, func(a, b scan.Holder) int { return a.PID - b.PID })
}

// Read only the executable and argv. Never pass the environment or raw arguments outside this function.
func commandInfo(pid int, root string) scan.Holder {
	raw, e := unix.SysctlRaw("kern.procargs2", pid)
	if e != nil || len(raw) < 5 {
		return scan.Holder{Why: "unknown"}
	}
	n := int(binary.NativeEndian.Uint32(raw))
	exe, rest, ok := bytes.Cut(raw[4:], []byte{0})
	if !ok || !filepath.IsAbs(string(exe)) || n < 1 {
		return scan.Holder{Why: "unknown"}
	}
	rest = bytes.TrimLeft(rest, "\x00")
	var args []string
	for j := 0; j < n; j++ {
		arg, tail, ok := bytes.Cut(rest, []byte{0})
		if !ok {
			return scan.Holder{Why: "unknown"}
		}
		rest = tail
		if j > 0 {
			args = append(args, string(arg))
		}
	}
	h := describe(string(exe), args, root)
	if h.App {
		prefix, _, _ := strings.Cut(string(exe), ".app/")
		if display := appName(prefix + ".app"); display != "" {
			h.Name = display
			if h.Why == "" {
				h.Why = class(display)
			}
		}
	}
	return h
}
func class(name string) string {
	switch strings.ToLower(channel.ReplaceAllString(name, "")) {
	case "ajk":
		return "self"
	case "ssh-agent", "doubaoime", "sogouinput", "finder", "spotlight", "windowserver", "dock", "systemuiserver", "loginwindow", "launchd", "kernel_task":
		return "system"
	case "login", "fish-shell", "wezterm-gui-nightly", "warpterminal", "bash", "zsh", "sh", "fish", "ksh", "dash", "tcsh", "csh", "nu", "tmux", "screen", "terminal", "ghostty", "iterm", "iterm2", "alacritty", "kitty", "warp", "wezterm", "wezterm-gui", "hyper":
		return "terminal"
	case "vscodium", "intellij idea ce", "pycharm ce", "datagrip", "rubymine", "phpstorm", "appcode", "nova", "eclipse", "visual studio code", "visual studio code - insiders", "code", "cursor", "windsurf", "zed", "xcode", "intellij idea", "webstorm", "pycharm", "goland", "android studio", "sublime text", "vim", "nvim", "emacs", "textedit", "rider", "rustrover", "clion", "trae":
		return "editor"
	case "cuadriver", "chatgpt", "codex computer use", "chatgpt for chrome", "codex-code-mode-host", "codex-cli", "codex framework", "agy", "claude-code", "orca", "devin", "dsh", "deepseek harness", "kimi", "kimi code", "qoder", "grok", "omp", "zcode", "workbuddy", "minimax", "stepcode", "catpaw", "catpawai", "codex", "claude", "claude code", "t3 code", "t3", "opencode", "gemini", "aider", "copilot", "cursor-agent", "agent", "qwen", "goose", "kiro", "antigravity", "cline", "kilo", "amp", "droid", "openclaw", "pi", "hermes":
		return "agent"
	}
	return ""
}
func describe(exe string, args []string, root string) scan.Holder {
	base := filepath.Base(exe)
	h := scan.Holder{Name: base, Inside: below(root, exe)}
	if prefix, _, ok := strings.Cut(exe, ".app/"); ok && !strings.EqualFold(filepath.Base(prefix), "Python") {
		h.App = true
		h.Name = filepath.Base(prefix)
	}
	h.Why = class(h.Name)
	if h.Why == "" && h.App {
		for _, part := range strings.Split(exe, "/") {
			if strings.HasSuffix(part, ".app") {
				if why := class(strings.TrimSuffix(part, ".app")); why != "" {
					h.Why = why
					break
				}
			}
		}
	}
	if h.Why == "" {
		h.Why = class(base)
	}
	for _, prefix := range []string{"/Library/Apple/", "/Library/Developer/PrivateFrameworks/", "/System/", "/usr/libexec/", "/usr/sbin/", "/sbin/"} {
		if strings.HasPrefix(exe, prefix) && h.Why == "" {
			h.Why = "system"
		}
	}
	if agent := agentInstall(exe); agent != "" && h.Why == "" {
		h.Why = "agent"
		if !h.App {
			h.Name = agent
		}
	}
	if !h.App && h.Why == "" {
		rt := strings.TrimRight(strings.ToLower(base), "0123456789.")
		switch rt {
		case "node", "python", "ruby", "java", "deno", "bun":
			h.Runtime = base
			if name, why := script(rt, args); name != "" {
				h.Name = name
				h.Why = why
			}
		}
	}
	return h
}
func info(pid int) *unix.KinfoProc {
	if pid <= 0 {
		return nil
	}
	p, e := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if e != nil || int(p.Proc.P_pid) != pid || p.Proc.P_stat == 5 {
		return nil
	}
	return p
}
func stamp(p *unix.KinfoProc) string          { return strconv.FormatInt(p.Proc.P_starttime.Nano()/1000, 10) }
func holder(pid int, root string) scan.Holder { return processTable().holder(pid, root) }
func Alive(h scan.Holder) bool                { p := info(h.PID); return p != nil && stamp(p) == h.Started }

// The caller supplies a server-discovered holder, never a client-supplied PID.
func Signal(root string, h scan.Holder, force, subordinate bool) bool {
	paths, _, e := readOpenPaths(context.Background(), "-p", strconv.Itoa(h.PID))
	if e != nil || !occupied(paths, root) {
		return false
	}
	live := holder(h.PID, root)
	if !live.CanStop || live.Started != h.Started || !sameUser(live) {
		return false
	}
	if force {
		return unix.Kill(h.PID, unix.SIGKILL) == nil
	}
	if live.App && !subordinate {
		return terminateApp(h.PID)
	}
	return unix.Kill(h.PID, unix.SIGTERM) == nil
}

func sameUser(h scan.Holder) bool {
	p := info(h.PID)
	return p != nil && int(p.Eproc.Ucred.Uid) == os.Getuid() && stamp(p) == h.Started
}
