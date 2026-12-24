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
	"time"
)

func (i *Inspector) Occupied(path string) bool { return i.paths[path] }
func (i *Inspector) Attach(v *scan.Item) {
	v.Holders = nil
	if v.Protected != "正被占用" {
		return
	}
	ids := map[int]bool{}
	for path, pids := range i.owners {
		if path == v.Path || strings.HasPrefix(path, v.Path+"/") {
			for _, pid := range pids {
				ids[pid] = true
			}
		}
	}
	for pid := range ids {
		v.Holders = append(v.Holders, holder(pid, v.Path))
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
	for j := 0; j < n && j < 8; j++ {
		arg, tail, ok := bytes.Cut(rest, []byte{0})
		if !ok {
			break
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
	switch strings.ToLower(name) {
	case "ajk":
		return "self"
	case "finder", "spotlight", "windowserver", "dock", "systemuiserver", "loginwindow", "launchd", "kernel_task":
		return "system"
	case "login", "fish-shell", "wezterm-gui-nightly", "warpterminal", "bash", "zsh", "sh", "fish", "ksh", "dash", "tcsh", "csh", "nu", "tmux", "screen", "terminal", "ghostty", "iterm", "iterm2", "alacritty", "kitty", "warp", "wezterm", "wezterm-gui", "hyper":
		return "terminal"
	case "vscodium", "intellij idea ce", "pycharm ce", "datagrip", "rubymine", "phpstorm", "appcode", "nova", "eclipse", "visual studio code", "visual studio code - insiders", "code", "cursor", "windsurf", "zed", "xcode", "intellij idea", "webstorm", "pycharm", "goland", "android studio", "sublime text", "vim", "nvim", "emacs", "textedit", "rider", "rustrover", "clion", "trae":
		return "editor"
	case "orca", "devin", "dsh", "deepseek harness", "kimi", "kimi code", "qoder", "grok", "omp", "zcode", "workbuddy", "minimax", "stepcode", "catpaw", "catpawai", "codex", "claude", "claude code", "t3 code", "t3", "opencode", "gemini", "aider", "copilot", "cursor-agent", "agent", "qwen", "goose", "kiro", "antigravity", "cline", "kilo", "amp", "droid", "openclaw", "pi", "hermes":
		return "agent"
	}
	return ""
}
func describe(exe string, args []string, root string) scan.Holder {
	base := filepath.Base(exe)
	h := scan.Holder{Name: base, Inside: below(root, exe)}
	if prefix, _, ok := strings.Cut(exe, ".app/"); ok {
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
	for _, prefix := range []string{"/System/", "/usr/libexec/", "/usr/sbin/", "/sbin/"} {
		if strings.HasPrefix(exe, prefix) && h.Why == "" {
			h.Why = "system"
		}
	}
	if !h.App && h.Why == "" {
		switch strings.TrimRight(base, "0123456789.") {
		case "node", "python", "ruby", "java", "deno", "bun":
			h.Runtime = base
			for _, arg := range args {
				if (arg == "run" && (base == "bun" || base == "deno")) || (arg == "-jar" && base == "java") || arg == "--" {
					continue
				}
				if strings.HasPrefix(arg, "-") || arg == "" || strings.ContainsAny(arg, "=?#\r\n") {
					break
				}
				name := filepath.Base(arg)
				if strings.Contains(arg, "://") || strings.ContainsAny(name, "\\\x1b") {
					break
				}
				if !strings.Contains(arg, "/") && !slices.Contains([]string{".js", ".ts", ".mjs", ".cjs", ".py", ".rb", ".jar"}, filepath.Ext(name)) && class(name) == "" && name != "vite" {
					break
				}
				h.Name = name
				if ext := filepath.Ext(name); ext == ".js" || ext == ".mjs" || ext == ".cjs" || ext == ".py" {
					h.Name = strings.TrimSuffix(name, ext)
				}
				h.Why = class(h.Name)
				for _, part := range strings.Split(arg, "/") {
					if (part == "claude-code" || part == "gemini-cli" || part == "@anthropic-ai") && h.Name == "cli" {
						h.Why = "agent"
					}
				}
				break
			}
			if h.Name == base {
				h.Why = "unknown"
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
func stamp(p *unix.KinfoProc) string { return strconv.FormatInt(p.Proc.P_starttime.Nano()/1000, 10) }
func holder(pid int, root string) scan.Holder {
	p := info(pid)
	if p == nil {
		return scan.Holder{PID: pid, Why: "unknown"}
	}
	h := commandInfo(pid, root)
	h.PID = pid
	h.Started = stamp(p)
	h.Since = time.Unix(0, p.Proc.P_starttime.Nano()).UTC().Format(time.RFC3339Nano)
	h.Orphan = p.Eproc.Ppid == 1 && !h.App
	switch {
	case pid <= 1:
		h.Why = "system"
	case int(p.Eproc.Ucred.Uid) != os.Getuid():
		h.Why = "other_user"
	case pid == os.Getpid():
		h.Why = "self"
	default:
		for q := info(os.Getpid()); q != nil && q.Eproc.Ppid > 1; q = info(int(q.Eproc.Ppid)) {
			if int(q.Eproc.Ppid) == pid {
				h.Why = "self"
				break
			}
		}
		for parent := int(p.Eproc.Ppid); parent > 1; {
			if parent == os.Getpid() {
				h.Why = "self"
				break
			}
			q := info(parent)
			if q == nil {
				h.Why = "unknown"
				break
			}
			if h.StartedBy == "" {
				a := commandInfo(parent, root)
				switch a.Why {
				case "editor", "agent", "terminal":
					h.StartedBy = a.Name
				}
			}
			parent = int(q.Eproc.Ppid)
		}
	}
	if p.Proc.P_starttime.Sec <= 0 {
		h.Why = "unknown"
	}
	h.CanStop = h.Why == ""
	return h
}
func Alive(h scan.Holder) bool { p := info(h.PID); return p != nil && stamp(p) == h.Started }
func Depth(h scan.Holder) int {
	d := 0
	for p := info(h.PID); p != nil && p.Eproc.Ppid > 1; p = info(int(p.Eproc.Ppid)) {
		d++
	}
	return d
}

// The caller supplies a server-discovered holder, never a client-supplied PID.
func Signal(root string, h scan.Holder, force bool) bool {
	paths, _, e := readOpenPaths(context.Background(), "-p", strconv.Itoa(h.PID))
	if e != nil || !paths[root] {
		return false
	}
	live := holder(h.PID, root)
	if !live.CanStop || live.Started != h.Started || !sameUser(live) {
		return false
	}
	if force {
		return unix.Kill(h.PID, unix.SIGKILL) == nil
	}
	if live.App {
		return terminateApp(h.PID)
	}
	return unix.Kill(h.PID, unix.SIGTERM) == nil
}

func sameUser(h scan.Holder) bool {
	p := info(h.PID)
	return p != nil && int(p.Eproc.Ucred.Uid) == os.Getuid() && stamp(p) == h.Started
}
