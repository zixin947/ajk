package safety

import (
	"context"
	"errors"
	"golang.org/x/sys/unix"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func init() {
	lockCodex = func(path string) (func(), error) {
		base := filepath.Dir(filepath.Dir(path))
		lock := filepath.Join(base, "install.lock")
		fd, err := unix.Open(lock, unix.O_RDWR|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if err != nil {
			return nil, errors.New("无法核对 Codex 安装锁")
		}
		var st unix.Stat_t
		if unix.Fstat(fd, &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFREG || unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB) != nil {
			unix.Close(fd)
			return nil, errors.New("Codex 正在更新或安装锁不可用")
		}
		return func() { unix.Close(fd) }, nil
	}
	codexOccupied = func(ctx context.Context, path string) bool {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		b, e := exec.CommandContext(ctx, "/bin/ps", "-axww", "-o", "uid=,comm=").Output()
		if e != nil || len(b) == 0 {
			return true
		}
		for _, line := range strings.Split(string(b), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 2 || fields[0] == strconv.Itoa(os.Getuid()) {
				continue
			}
			name := strings.ToLower(filepath.Base(fields[len(fields)-1]))
			if strings.HasPrefix(name, "codex") || name == "rg" || name == "bwrap" {
				return true
			}
		}
		out, e := exec.CommandContext(ctx, "/usr/sbin/lsof", "-nP", "-F", "n", "+D", path).CombinedOutput()
		var exit *exec.ExitError
		return len(out) > 0 || !errors.As(e, &exit) || exit.ExitCode() != 1
	}
}
