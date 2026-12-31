package safety

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestArgumentSnapshotRetry(t *testing.T) {
	for _, tc := range []struct {
		name  string
		ok    bool
		reads int
	}{
		{"exit", true, 1}, {"zombie", true, 1}, {"recovered", true, 2}, {"persistent", false, 5}, {"reused", true, 2}, {"unknown", false, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var list [2]unix.KinfoProc
			for i := range list {
				list[i].Proc.P_pid = int32(1000000 + i)
				list[i].Proc.P_starttime.Sec = 1
			}
			reads := map[int]int{}
			refreshed, matched := false, false
			lookup := func(pid int) (*unix.KinfoProc, error) {
				if pid != 1000000 {
					t.Fatal("retried successful PID")
				}
				p := list[0]
				switch tc.name {
				case "exit":
					return nil, unix.ESRCH
				case "zombie":
					p.Proc.P_stat = 5
				case "reused":
					p.Proc.P_starttime.Usec++
				case "unknown":
					return nil, unix.EIO
				}
				return &p, nil
			}
			refresh := func(_ context.Context, ids []string) bool {
				if tc.name != "reused" || len(ids) != 1 || ids[0] != "1000000" {
					t.Fatal(ids)
				}
				refreshed = true
				return true
			}
			read := func(pid int) syscall.Errno {
				reads[pid]++
				if pid == 1000001 {
					return 0
				}
				if reads[pid] == 1 || tc.name == "persistent" {
					return unix.EIO
				}
				if tc.name == "reused" && !refreshed {
					t.Fatal("stale working directory")
				}
				matched = true
				return 0
			}
			ok := sampleArguments(t.Context(), list[:], lookup, refresh, read, func() ([]unix.KinfoProc, error) { return list[:], nil })
			if ok != tc.ok || reads[1000000] != tc.reads || reads[1000001] != 1 || matched != (tc.name == "reused" || tc.name == "recovered") {
				t.Fatal(ok, reads, matched)
			}
		})
	}
}

func TestArgumentRetrySharedBudget(t *testing.T) {
	list := make([]unix.KinfoProc, 128)
	for j := range list {
		list[j].Proc.P_pid = int32(1000000 + j)
	}
	calls := 0
	ok := sampleArguments(t.Context(), list, func(pid int) (*unix.KinfoProc, error) { return &list[pid-1000000], nil }, nil, func(int) syscall.Errno {
		calls++
		if calls <= len(list) {
			return unix.EIO
		}
		return 0
	}, func() ([]unix.KinfoProc, error) { return list, nil })
	if !ok || calls != 2*len(list) {
		t.Fatal(ok, calls)
	}
}

func TestLsofSnapshotRetry(t *testing.T) {
	calls := 0
	out, pid, e := readLsof(t.Context(), func() ([]byte, int, error) {
		calls++
		if calls == 1 {
			return []byte("partial"), 10, syscall.EIO
		}
		return []byte("complete"), 11, nil
	})
	if e != nil || string(out) != "complete" || pid != 11 || calls != 2 {
		t.Fatal(e, calls, pid)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	_, _, e = readLsof(ctx, func() ([]byte, int, error) { return nil, 0, syscall.EIO })
	if !errors.Is(e, context.DeadlineExceeded) {
		t.Fatal(e)
	}
	calls = 0
	_, _, e = readLsof(t.Context(), func() ([]byte, int, error) { calls++; return nil, 0, syscall.EACCES })
	if !errors.Is(e, syscall.EACCES) || calls != 1 {
		t.Fatal(e, calls)
	}
}

func TestPostWaitProcessDelta(t *testing.T) {
	for _, mode := range []string{"noWait", "new", "reused", "readRetry", "readFailed", "cwdRetry", "cwdFailed", "listFailed"} {
		t.Run(mode, func(t *testing.T) {
			var original [2]unix.KinfoProc
			for i := range original {
				original[i].Proc.P_pid = int32(1000000 + i)
				original[i].Proc.P_starttime.Sec = 1
			}
			late := original[1]
			late.Proc.P_starttime.Sec++
			if mode != "reused" {
				late.Proc.P_pid++
			}
			lists, files, args := 0, 0, 0
			ok := sampleArguments(t.Context(), original[:], func(pid int) (*unix.KinfoProc, error) {
				if pid == 1000000 {
					return nil, unix.ESRCH
				}
				if pid != int(late.Proc.P_pid) {
					t.Fatal("unrelated PID")
				}
				return &late, nil
			}, func(_ context.Context, ids []string) bool {
				files++
				if len(ids) != 1 || ids[0] != strconv.Itoa(int(late.Proc.P_pid)) {
					t.Fatal(ids)
				}
				return mode != "cwdFailed" && (mode != "cwdRetry" || files > 1)
			}, func(pid int) syscall.Errno {
				if lists == 0 {
					if pid == 1000000 && mode != "noWait" {
						return unix.EIO
					}
					return 0
				}
				args++
				if files == 0 || pid != int(late.Proc.P_pid) {
					t.Fatal("missing refresh")
				}
				if mode == "readFailed" || mode == "readRetry" && args == 1 {
					return unix.EIO
				}
				return 0
			}, func() ([]unix.KinfoProc, error) {
				lists++
				if mode == "listFailed" {
					return nil, unix.EIO
				}
				return []unix.KinfoProc{original[0], late}, nil
			})
			wantLists, wantFiles, wantArgs := 1, 1, 1
			switch mode {
			case "noWait":
				wantLists, wantFiles, wantArgs = 0, 0, 0
			case "readRetry", "readFailed":
				wantFiles, wantArgs = 2, 2
			case "cwdRetry":
				wantFiles = 2
			case "cwdFailed":
				wantFiles, wantArgs = 2, 0
			case "listFailed":
				wantFiles, wantArgs = 0, 0
			}
			if lists != wantLists || files != wantFiles || args != wantArgs || ok == strings.HasSuffix(mode, "Failed") {
				t.Fatal(ok, lists, files, args)
			}
		})
	}
}
