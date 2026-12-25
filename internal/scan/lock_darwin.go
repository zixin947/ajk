package scan

import (
	"golang.org/x/sys/unix"
	"regexp"
	"strconv"
)

func init() {
	// Only ESRCH is conclusive. A reused PID, including one with a different
	// start time, is intentionally treated as live.
	pattern := regexp.MustCompile(`^claude (agent|session) .{1,255} \(pid ([1-9][0-9]{0,9})( start .{1,255})?\)$`)
	staleClaudeLock = func(reason string) bool {
		m := pattern.FindStringSubmatch(reason)
		if m == nil {
			return false
		}
		pid, e := strconv.ParseInt(m[2], 10, 32)
		return e == nil && pid > 1 && pid <= 99999 && unix.Kill(int(pid), 0) == unix.ESRCH
	}
}
