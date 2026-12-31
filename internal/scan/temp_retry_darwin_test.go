package scan_test

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	_ "unsafe"

	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
	"golang.org/x/sys/unix"
)

// Inject only the short-lived process at the final inspection. Keep the
// actual enumeration, argv, cwd, open files and deletion path intact.
//
//go:linkname argumentSnapshot github.com/zixin947/ajk/internal/safety.argumentSnapshot
var argumentSnapshot func(context.Context, []unix.KinfoProc, func(int) (*unix.KinfoProc, error), func(context.Context, []string) bool, func(int) syscall.Errno) bool

func TestWholeTrashProcessDuringRetry(t *testing.T) {
	items, root := scan.WholeFixture(t, "only")
	old := argumentSnapshot
	defer func() { argumentSnapshot = old }()
	cmd := exec.Command("/bin/bash", "-c", `exec -a "$1" /bin/sleep 30`, "service", root)
	cmd.Dir = root
	defer func() {
		if cmd.Process != nil {
			cmd.Process.Kill()
			cmd.Wait()
		}
	}()
	var startErr error
	checks := 0
	policy := safety.Policy{Home: os.Getenv("HOME")}
	result := policy.NewBatch().DeleteRecorded(t.Context(), items[1], func(safety.Result) error {
		argumentSnapshot = func(ctx context.Context, list []unix.KinfoProc, lookup func(int) (*unix.KinfoProc, error), refresh func(context.Context, []string) bool, read func(int) syscall.Errno) bool {
			checks++
			if checks != 2 {
				return old(ctx, list, lookup, refresh, read)
			}
			const gone = 1000000
			var p unix.KinfoProc
			p.Proc.P_pid = gone
			return old(ctx, append(list, p), func(pid int) (*unix.KinfoProc, error) {
				if pid == gone {
					return nil, unix.ESRCH
				}
				return lookup(pid)
			}, refresh, func(pid int) syscall.Errno {
				if pid == gone {
					startErr = cmd.Start()
					return unix.EIO
				}
				return read(pid)
			})
		}
		return nil
	})
	if startErr != nil || cmd.Process == nil || cmd.Process.Signal(syscall.Signal(0)) != nil || result.TrashPath != "" || !strings.Contains(result.Error, "引用") {
		t.Fatal(checks, startErr, result)
	}
	if _, e := os.Stat(root); e != nil {
		t.Fatal(e)
	}
}
