package safety

import (
	"github.com/zixin947/ajk/internal/scan"
	"golang.org/x/sys/unix"
	"os"
	"sync"
	"time"
)

type holderCache struct {
	once  sync.Once
	table processTree
}

func (c *holderCache) processes() processTree {
	c.once.Do(func() { c.table = processTable() })
	return c.table
}

type processTree struct {
	command  func(int, string) scan.Holder
	byPID    map[int]*unix.KinfoProc
	children map[int][]int
}

func processTable() processTree {
	list, e := unix.SysctlKinfoProcSlice("kern.proc.uid", os.Getuid())
	t := processTree{command: commandInfo, byPID: map[int]*unix.KinfoProc{}, children: map[int][]int{}}
	if e != nil {
		return t
	}
	for n := range list {
		p := &list[n]
		if p.Proc.P_stat == 5 {
			continue
		}
		id, parent := int(p.Proc.P_pid), int(p.Eproc.Ppid)
		t.byPID[id] = p
		t.children[parent] = append(t.children[parent], id)
	}
	return t
}
func (t processTree) parent(pid int) int {
	if p := t.byPID[pid]; p != nil {
		return int(p.Eproc.Ppid)
	}
	return 0
}
func (t processTree) describe(pid int, root string) scan.Holder {
	h := t.command(pid, root)
	if h.Name == "ssh" && t.byPID[pid].Eproc.Tdev != -1 && h.Why == "" {
		h.Why = "terminal"
	}
	if shellName(h.Name) && t.byPID[pid].Eproc.Tdev == -1 && h.Why == "terminal" {
		h.Why = ""
	}
	return h
}
func (t processTree) descendantReason(pid int) string {
	for _, child := range t.children[pid] {
		h := t.describe(child, "")
		if h.Why == "agent" || h.Why == "terminal" && shellName(h.Name) {
			return h.Why
		}
		if why := t.descendantReason(child); why != "" {
			return why
		}
	}
	return ""
}
func (t processTree) holder(pid int, root string) scan.Holder {
	p := t.byPID[pid]
	if pid <= 1 {
		return scan.Holder{PID: pid, Why: "system"}
	}
	if p == nil {
		return scan.Holder{PID: pid, Why: "unknown"}
	}
	if int(p.Eproc.Ucred.Uid) != os.Getuid() {
		return scan.Holder{PID: pid, Why: "other_user"}
	}
	h := t.describe(pid, root)
	h.PID = pid
	h.Started = stamp(p)
	h.Since = time.Unix(0, p.Proc.P_starttime.Nano()).UTC().Format(time.RFC3339Nano)
	h.Orphan = !h.App
	for q := os.Getpid(); q > 1; q = t.parent(q) {
		if q == pid {
			h.Why = "self"
			break
		}
	}
	for q := t.parent(pid); q > 1; q = t.parent(q) {
		if q == os.Getpid() {
			h.Why = "self"
			break
		}
		if t.byPID[q] == nil {
			if h.Why == "" {
				h.Why = "unknown"
			}
			h.Orphan = false
			break
		}
		a := t.describe(q, "")
		if a.App || a.Why == "agent" || a.Why == "terminal" || a.Why == "editor" {
			h.Orphan = false
		}
		if h.StartedBy == "" && !shellName(a.Name) && (a.Why == "agent" || a.Why == "editor" || a.Why == "terminal") {
			h.StartedBy = display(a.Name)
		}
	}
	if (h.Name == "host-daemon" || h.Name == "companion_server") && (h.StartedBy == "ChatGPT" || h.StartedBy == "Codex") {
		h.Why = "agent"
	}
	if p.Proc.P_starttime.Sec <= 0 {
		h.Why = "unknown"
	}
	if h.Why == "" {
		h.Why = t.descendantReason(pid)
	}
	h.CanStop = h.Why == ""
	return h
}

// Blockers records the original ancestry before an exiting parent reparents its children.
func Blockers(group []scan.Holder) (map[int][]scan.Holder, bool) {
	t := processTable()
	members := map[int]scan.Holder{}
	out := map[int][]scan.Holder{}
	for _, h := range group {
		if p := t.byPID[h.PID]; p == nil || stamp(p) != h.Started {
			if Alive(h) {
				return nil, false
			}
			continue
		}
		members[h.PID] = h
	}
	for _, h := range group {
		for q := t.parent(h.PID); q > 1; q = t.parent(q) {
			if parent, ok := members[q]; ok {
				out[h.PID] = append(out[h.PID], parent)
			}
		}
	}
	return out, true
}
