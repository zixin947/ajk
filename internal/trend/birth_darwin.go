package trend

import (
	"syscall"
	"time"
)

func createdAfter(path string, baseline time.Time) bool {
	var st syscall.Stat_t
	return syscall.Lstat(path, &st) == nil && st.Mode&syscall.S_IFMT == syscall.S_IFDIR && time.Unix(st.Birthtimespec.Sec, st.Birthtimespec.Nsec).After(baseline)
}
