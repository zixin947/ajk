package safety

import (
	"bytes"
	"context"
	"encoding/binary"
	"golang.org/x/sys/unix"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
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
	procs, e := unix.SysctlKinfoProcSlice("kern.proc.uid", os.Getuid())
	max, e2 := unix.SysctlUint32("kern.argmax")
	if e != nil || len(procs) == 0 {
		procs, e = unix.SysctlKinfoProcSlice("kern.proc.uid", os.Getuid())
	}
	if e2 != nil || max == 0 {
		max, e2 = unix.SysctlUint32("kern.argmax")
	}
	if e != nil || e2 != nil || max == 0 || len(procs) == 0 {
		return false
	}
	buf := make([]byte, max)
	resolver, ok := newArgumentResolver()
	if !ok {
		resolver, ok = newArgumentResolver()
	}
	if !ok {
		return false
	}
	seen := map[string]bool{}
	refresh := func(ctx context.Context, ids []string) bool {
		// Never resolve a replacement's relative arguments against the former
		// process's cwd. Its open files were not in the original snapshot either.
		dirs := map[int]string{}
		paths, _, err := collectSnapshot(ctx, "-p", strings.Join(ids, ","), nil, dirs, false)
		if err != nil {
			return false
		}
		for path := range paths {
			resolved[strings.ToLower(path)] = true
		}
		for _, id := range ids {
			pid, _ := strconv.Atoi(id)
			if dirs[pid] == "" {
				return false
			}
			cwd[pid] = dirs[pid]
		}
		return true
	}
	return argumentSnapshot(ctx, procs, processNow, refresh, func(pid int) syscall.Errno {
		mib := [3]int32{unix.CTL_KERN, 49, int32(pid)}
		n := uintptr(len(buf))
		_, _, errno := syscall.Syscall6(unix.SYS_SYSCTL, uintptr(unsafe.Pointer(&mib[0])), 3, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)), 0, 0)
		if errno != 0 || n > uintptr(len(buf)) {
			clear(buf)
			if errno == 0 {
				return syscall.EIO
			}
			return errno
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
		if !ok {
			return syscall.EINVAL
		}
		return 0
	})
}

func processNow(pid int) (*unix.KinfoProc, error) {
	p, e := unix.SysctlKinfoProc("kern.proc.pid", pid)
	// An empty sysctl response can be reported as EIO. Confirm disappearance.
	if e != nil && unix.Kill(pid, 0) == unix.ESRCH {
		return nil, unix.ESRCH
	}
	return p, e
}

var snapshotBackoff = [...]time.Duration{25 * time.Millisecond, 100 * time.Millisecond, 250 * time.Millisecond, 450 * time.Millisecond}

func snapshotWait(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

var argumentSnapshot = func(ctx context.Context, procs []unix.KinfoProc, lookup func(int) (*unix.KinfoProc, error), refresh func(context.Context, []string) bool, read func(int) syscall.Errno) bool {
	return sampleArguments(ctx, procs, lookup, refresh, read, func() ([]unix.KinfoProc, error) {
		return unix.SysctlKinfoProcSlice("kern.proc.uid", os.Getuid())
	})
}

// Retry just the failed PIDs in shared rounds. Preserve earlier matches,
// and never accept a successful read across another PID replacement.
func sampleArguments(ctx context.Context, procs []unix.KinfoProc, lookup func(int) (*unix.KinfoProc, error), refresh func(context.Context, []string) bool, read func(int) syscall.Errno, relist func() ([]unix.KinfoProc, error)) bool {
	pending := map[int]unix.Timeval{}
	for i := range procs {
		p := &procs[i].Proc
		pid := int(p.P_pid)
		if pid == os.Getpid() || p.P_stat == 5 {
			continue
		}
		if ctx.Err() != nil {
			return false
		}
		if err := read(pid); err != 0 && err != unix.ESRCH {
			pending[pid] = p.P_starttime
		}
	}
	if len(pending) == 0 {
		return ctx.Err() == nil
	}
	// Share one deadline across the retry and the final batch of open files.
	bounded, stop := context.WithTimeout(ctx, occupancyTimeout)
	defer stop()
	retry, cancel := context.WithTimeout(bounded, time.Second)
	defer cancel()
	// New identities need cwd and open files even if their PID did not
	// replace one of the original failures.
	checkRound := func(round context.Context, supplement bool) bool {
		var replaced []string
		next := map[int]unix.Timeval{}
		for pid, start := range pending {
			p, e := lookup(pid)
			if e == unix.ESRCH || e == nil && p != nil && p.Proc.P_stat == 5 {
				delete(pending, pid)
				continue
			}
			if e != nil || p == nil || int(p.Proc.P_pid) != pid {
				continue
			}
			next[pid] = p.Proc.P_starttime
			if supplement || start != next[pid] {
				replaced = append(replaced, strconv.Itoa(pid))
			}
		}
		refreshed := len(replaced) == 0 || refresh(round, replaced)
		for pid, start := range next {
			if round.Err() != nil {
				return false
			}
			if (supplement || start != pending[pid]) && !refreshed {
				continue
			}
			pending[pid] = start
			err := read(pid)
			current, e := lookup(pid)
			if e == unix.ESRCH || e == nil && current != nil && int(current.Proc.P_pid) == pid && (current.Proc.P_stat == 5 || err == 0 && current.Proc.P_starttime == start) {
				delete(pending, pid)
			}
		}
		return round.Err() == nil
	}
	for _, delay := range snapshotBackoff {
		if !snapshotWait(retry, delay) {
			return false
		}
		if !checkRound(retry, false) {
			return false
		}
		if len(pending) == 0 {
			break
		}
	}
	if len(pending) != 0 {
		return false
	}
	// Re-enumerate once after the wait, retaining all previous matches.
	seen := make(map[int32]unix.Timeval, len(procs))
	for i := range procs {
		p := &procs[i].Proc
		if p.P_stat != 5 {
			seen[p.P_pid] = p.P_starttime
		}
	}
	current, e := relist()
	if e != nil || len(current) == 0 {
		return false
	}
	for i := range current {
		p := &current[i].Proc
		start, known := seen[p.P_pid]
		if int(p.P_pid) != os.Getpid() && p.P_stat != 5 && (!known || start != p.P_starttime) {
			pending[int(p.P_pid)] = p.P_starttime
		}
	}
	// Supplement failures get one immediate retry, never a new wait cycle.
	for range 2 {
		if len(pending) == 0 {
			break
		}
		if !checkRound(bounded, true) {
			return false
		}
	}
	return len(pending) == 0 && bounded.Err() == nil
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
