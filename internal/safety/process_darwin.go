package safety

import (
	"os"

	"golang.org/x/sys/unix"
)

// A newly started process may already be using the next directory.
// If enumeration fails, fall back to a fresh occupancy check per item.
func processGuard() func() bool {
	list := func() ([]unix.KinfoProc, error) { return unix.SysctlKinfoProcSlice("kern.proc.uid", os.Getuid()) }
	procs, err := list()
	if err != nil || len(procs) == 0 {
		return func() bool { return false }
	}
	seen := make(map[int32]unix.Timeval, len(procs))
	for _, p := range procs {
		seen[p.Proc.P_pid] = p.Proc.P_starttime
	}
	return func() bool {
		current, e := list()
		if e != nil || len(current) == 0 {
			return false
		}
		for _, p := range current {
			if start, ok := seen[p.Proc.P_pid]; !ok || start != p.Proc.P_starttime {
				return false
			}
		}
		return true
	}
}
