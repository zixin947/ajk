package safety

import (
	"bytes"
	"context"
	"encoding/binary"
	"golang.org/x/sys/unix"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

func init() { tempArguments = darwinArguments }

// KERN_PROCARGS2 returns argc, executable, padding, argv and then environment.
// Never decode beyond argc, and erase the syscall buffer before reuse.
func visitArguments(buf []byte, visit func(string)) bool {
	if len(buf) < 4 {
		return false
	}
	argc := binary.NativeEndian.Uint32(buf)
	_, rest, ok := bytes.Cut(buf[4:], []byte{0})
	if !ok || argc == 0 {
		return false
	}
	// Darwin pads the executable string to a machine word, measured
	// from the end of argc. Additional zeroes are empty arguments.
	padding := (-(len(buf) - 4 - len(rest))) & 7
	if len(rest) < padding {
		return false
	}
	for _, b := range rest[:padding] {
		if b != 0 {
			return false
		}
	}
	rest = rest[padding:]
	for range argc {
		arg, tail, ok := bytes.Cut(rest, []byte{0})
		if !ok {
			return false
		}
		visit(string(arg))
		rest = tail
	}
	return true
}

func darwinArguments(ctx context.Context, cwd map[int]string, resolved, unknown map[string]bool) bool {
	// A fork/exec or a changing process count can invalidate a snapshot.
	// Retry once, retaining any references already established.
	for range 2 {
		if readArguments(ctx, cwd, resolved, unknown) {
			return true
		}
		if ctx.Err() != nil {
			break
		}
	}
	return false
}

func exited(pid int) bool {
	if unix.Kill(pid, 0) == unix.ESRCH {
		return true
	}
	p, e := unix.SysctlKinfoProc("kern.proc.pid", pid)
	return e == nil && p != nil && p.Proc.P_stat == 5
}

func readArguments(ctx context.Context, cwd map[int]string, resolved, unknown map[string]bool) bool {
	procs, e := unix.SysctlKinfoProcSlice("kern.proc.uid", os.Getuid())
	max, e2 := unix.SysctlUint32("kern.argmax")
	if e != nil || e2 != nil || max == 0 || len(procs) == 0 {
		return false
	}
	buf := make([]byte, max)
	resolver, ok := newArgumentResolver()
	if !ok {
		return false
	}
	seen := map[string]bool{}
	for _, p := range procs {
		pid := int(p.Proc.P_pid)
		if pid == os.Getpid() || p.Proc.P_stat == 5 {
			continue
		} // SZOMB
		if ctx.Err() != nil {
			return false
		}
		mib := [3]int32{unix.CTL_KERN, 49, int32(pid)}
		n := uintptr(len(buf))
		_, _, errno := syscall.Syscall6(unix.SYS_SYSCTL, uintptr(unsafe.Pointer(&mib[0])), 3, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)), 0, 0)
		if errno != 0 || n > uintptr(len(buf)) {
			clear(buf)
			if errno == syscall.ESRCH || exited(pid) {
				continue
			}
			return false
		}
		check := func(arg string) {
			if arg == "" || len(arg) >= unix.PathMax || strings.IndexByte(arg, 0) >= 0 {
				return
			}
			if !filepath.IsAbs(arg) {
				if cwd[pid] == "" {
					unknown["relative:"+strings.ToLower(filepath.Clean(arg))] = true
					return
				}
				arg = cwd[pid] + "/" + arg
			}
			if len(arg) >= unix.PathMax || seen[arg] {
				return
			}
			seen[arg] = true
			resolver.record(arg, resolved, unknown)
		}
		ok := visitArguments(buf[:n], func(arg string) {
			check(arg)
			if strings.HasPrefix(arg, "-") {
				if _, v, found := strings.Cut(arg, "="); found {
					check(v)
				}
			}
		})
		clear(buf[:n])
		if !ok && !exited(pid) {
			return false
		}
	}
	return true
}

// Consult the cached mount table without making a request to remote servers.
// Lstat one component at a time so a link cannot redirect a probe onto a share.
type argumentResolver struct {
	remote map[string]bool
	dirs   map[string]bool
}

func newArgumentResolver() (argumentResolver, bool) {
	r := argumentResolver{map[string]bool{"/network": true, "/net": true}, map[string]bool{}}
	n, e := unix.Getfsstat(nil, unix.MNT_NOWAIT)
	if e != nil || n <= 0 {
		return r, false
	}
	mounts := make([]unix.Statfs_t, n+8)
	n, e = unix.Getfsstat(mounts, unix.MNT_NOWAIT)
	if e != nil || n <= 0 || n >= len(mounts) {
		return r, false
	}
	for _, m := range mounts[:n] {
		if m.Flags&unix.MNT_LOCAL == 0 || unix.ByteSliceToString(m.Fstypename[:]) == "autofs" {
			r.remote[strings.ToLower(unix.ByteSliceToString(m.Mntonname[:]))] = true
		}
	}
	return r, true
}
func (r argumentResolver) record(path string, resolved, uncertain map[string]bool) {
	current := "/"
	links := 0
	for path != "" {
		part, left, _ := strings.Cut(path, "/")
		path = left
		if part == "" || part == "." {
			continue
		}
		if part == ".." {
			current = filepath.Dir(current)
			continue
		}
		next := filepath.Join(current, part)
		if r.remote[strings.ToLower(next)] {
			return
		}
		if r.dirs[next] {
			current = next
			continue
		}
		st, err := os.Lstat(next)
		if err != nil {
			mark(uncertain, strings.ToLower(current))
			return
		}
		if st.Mode()&os.ModeSymlink == 0 {
			if st.IsDir() {
				r.dirs[next] = true
			}
			current = next
			continue
		}
		links++
		target, e := os.Readlink(next)
		if e != nil || links > 40 {
			mark(uncertain, strings.ToLower(current))
			return
		}
		if filepath.IsAbs(target) {
			current = "/"
		}
		path = target + "/" + path
	}
	mark(resolved, strings.ToLower(current))
}
