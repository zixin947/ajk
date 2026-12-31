package reminder

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/clean"
	"github.com/zixin947/ajk/internal/history"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/trend"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

// Confirm must be called by the desktop host after successfully posting the preview.
type Auto struct {
	Stage         string
	Items, Failed int
	Bytes         int64
	RunID, Reason string
	Confirm       func()
}

var running atomic.Bool
var execution sync.Mutex

// PauseExecution excludes destructive work during an application exchange.
// Scanning and preview generation can continue.
func PauseExecution() (resume func(), ok bool) {
	if !execution.TryLock() {
		return nil, false
	}
	return execution.Unlock, true
}

func AutoRunning() bool { return running.Load() }

type entry struct {
	ID    string    `json:"id"`
	Path  string    `json:"path"`
	Kind  scan.Kind `json:"kind"`
	Bytes int64     `json:"bytes"`
}
type preview struct {
	At       time.Time `json:"at"`
	RunAfter time.Time `json:"runAfter"`
	Bytes    int64     `json:"bytes"`
	Items    []entry   `json:"items"`
}
type schedule struct {
	Scope                         string
	Seen                          time.Time
	LastRunAt, NextRunAt, Skipped string
	Preview                       *preview
	Identity                      map[string]string
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }
func digest(v any) string {
	b, _ := json.Marshal(v)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
func key(p appdir.Paths, create bool) ([]byte, error) {
	path := filepath.Join(p.State, "auto.key")
	b, e := os.ReadFile(path)
	if create && os.IsNotExist(e) {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		b = make([]byte, 32)
		rand.Read(b)
		if _, e = f.Write(b); e == nil {
			e = f.Sync()
		}
	}
	if e != nil || len(b) != 32 {
		return nil, errors.New("预告密钥不可用")
	}
	return b, nil
}
func load(p appdir.Paths) (schedule, error) {
	var s schedule
	b, e := os.ReadFile(p.AutoFile())
	invalidated := os.IsNotExist(e)
	if invalidated {
		b, e = os.ReadFile(p.AutoFile() + ".schedule")
	}
	if os.IsNotExist(e) {
		return s, nil
	}
	k, err := key(p, false)
	if e == nil && err == nil && len(b) > 32 {
		mac := hmac.New(sha256.New, k)
		mac.Write(b[32:])
		if hmac.Equal(b[:32], mac.Sum(nil)) && json.Unmarshal(b[32:], &s) == nil {
			if invalidated {
				s.Preview = nil
				s.Identity = nil
				s.Scope = ""
			}
			return s, nil
		}
	}
	return schedule{}, errors.New("自动清理预告损坏")
}
func save(p appdir.Paths, s schedule) error {
	k, e := key(p, true)
	if e != nil {
		return e
	}
	b, e := json.Marshal(s)
	if e != nil {
		return e
	}
	mac := hmac.New(sha256.New, k)
	mac.Write(b)
	f, e := os.CreateTemp(p.State, ".preview-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(append(mac.Sum(nil), b...)); e == nil {
		e = f.Sync()
	}
	if err := f.Close(); err != nil {
		return err
	}
	if e != nil {
		return e
	}
	return os.Rename(f.Name(), p.AutoFile())
}
func Status(p appdir.Paths, c appdir.Config) map[string]any {
	s, e := load(p)
	if s.Scope != digest(c.Scope()) {
		s.Preview = nil
		s.Identity = nil
	}
	if e != nil {
		s.Skipped = e.Error()
	}
	a := c.Preferences.AutoClean
	return map[string]any{"enabled": a.Enabled, "intervalDays": a.IntervalDays, "idleDays": a.IdleDays, "lastRunAt": s.LastRunAt, "nextRunAt": s.NextRunAt, "skipped": s.Skipped, "preview": s.Preview}
}
func Cancel(p appdir.Paths) error {
	unlock, e := clean.Lock(p)
	if e != nil {
		return e
	}
	defer unlock()
	s, e := load(p)
	if e != nil {
		return e
	}
	if s.Preview == nil {
		return errors.New("没有预告")
	}
	s.Preview = nil
	s.Identity = nil
	s.Skipped = "已取消"
	return save(p, s)
}
func eligible(i scan.Item, now time.Time, days int) bool {
	t, e := time.Parse(time.RFC3339Nano, i.ProjectActivity)
	cutoff := now.Add(-time.Duration(days) * 24 * time.Hour)
	return !i.InteractiveOnly && !i.NoRecord && e == nil && i.DefaultSelected && i.Rebuildable && i.DeleteMode == scan.Permanent && i.Protected == "" && i.Size.Status == "complete" && t.Before(cutoff) && !i.LastActivity.IsZero() && i.LastActivity.Before(cutoff) && (i.Kind.BuildLike() || i.Kind == scan.Dependency && (i.Restore == "listed" || i.Restore == "locked"))
}
func identity(i scan.Item) string {
	return digest([]any{i.ID, i.Path, i.Kind, i.Fingerprint, i.LastActivity, i.Size, i.ProjectActivity, i.Restore, i.RestoreProof})
}
func autoTick(ctx context.Context, now time.Time, notify func(Update)) {
	cycle(ctx, now, notify, (*clean.Plan).Prepare, (*clean.Plan).ExecuteAutoLocked)
}

type prepareFunc func(*clean.Plan, context.Context, appdir.Paths, string, scan.Result, map[string]bool, bool) error
type executeFunc func(*clean.Plan, context.Context, appdir.Paths, safety.Policy, string) error

func cycle(ctx context.Context, now time.Time, notify func(Update), prepare prepareFunc, execute executeFunc) {
	emit := func(a *Auto) { notify(Update{Auto: a, Bytes: a.Bytes, Notify: false}) }
	fail := func(reason string) { emit(&Auto{Stage: "skipped", Reason: reason}) }
	p, e := appdir.Resolve()
	if e != nil {
		fail("状态目录不可用")
		return
	}
	c, e := p.ReadConfig()
	if e != nil {
		os.Remove(p.AutoFile())
		fail("设置不可读")
		return
	}
	a := c.Preferences.AutoClean
	if !a.Enabled {
		return
	}
	if !a.Valid() {
		os.Remove(p.AutoFile())
		fail("设置无效")
		return
	}
	gate, e := clean.ScheduleLock(p)
	if e != nil {
		return
	}
	defer gate()
	unlock, e := clean.Lock(p)
	if e != nil {
		if prev, err := load(p); err == nil && prev.Preview != nil && !now.Before(prev.Preview.RunAfter) {
			prev.Preview = nil
			prev.Identity = nil
			prev.Skipped = "正在扫描或清理"
			if save(p, prev) != nil {
				os.Remove(p.AutoFile())
			}
		}
		fail("正在扫描或清理")
		return
	}
	defer unlock()
	s, e := load(p)
	scope := digest(c.Scope())
	next := stamp(now.Add(time.Duration(a.IntervalDays) * 24 * time.Hour))
	skip := func(msg string) {
		s = schedule{Scope: scope, Seen: now, LastRunAt: s.LastRunAt, NextRunAt: next, Skipped: msg}
		if save(p, s) != nil {
			os.Remove(p.AutoFile())
		}
		fail(msg)
	}
	if e != nil {
		skip(e.Error())
		return
	}
	if now.Before(s.Seen) {
		skip("系统时间倒退")
		return
	}
	if s.Scope != "" && s.Scope != scope {
		s.Preview = nil
		s.Identity = nil
	}
	s.Scope = scope
	s.Seen = now
	due, _ := time.Parse(time.RFC3339Nano, s.NextRunAt)
	if s.Preview != nil {
		due = s.Preview.RunAfter
	}
	if s.Preview == nil && notices(p).today(now) {
		return
	}
	if now.Before(due) {
		if save(p, s) != nil {
			skip("状态写入失败")
		}
		return
	}
	home, e := os.UserHomeDir()
	if e != nil {
		skip("家目录未知")
		return
	}
	r := scan.RunBackground(ctx, home, c)
	if ctx.Err() != nil {
		return
	}
	trend.Record(p, r, now, true)
	if !r.ReadableRoot {
		skip("扫描范围不可读")
		return
	}
	var plan clean.Plan
	plan.Summary = history.Summary{RunID: rand.Text()}
	if prepare(&plan, ctx, p, home, r, nil, true) != nil || plan.OccupancyIncomplete {
		skip("复核不完整")
		return
	}
	for _, i := range plan.Protected {
		if i.Protected == "占用状态未知" {
			skip(i.Protected)
			return
		}
	}
	fresh, e := p.ReadConfig()
	if e != nil || fresh.Scope() != c.Scope() {
		skip("设置变化")
		return
	}
	for j := range plan.Items {
		i := &plan.Items[j]
		i.Selected = eligible(i.Item, now, a.IdleDays) && (s.Preview == nil || s.Identity[i.ID] == identity(i.Item))
	}
	plan.Total()
	if s.Preview == nil {
		s.NextRunAt = next
		s.Skipped = ""
		if plan.Planned == 0 {
			skip("没有符合条件的产物")
			return
		}
		var confirmed atomic.Bool
		emit(&Auto{Stage: "preview", Items: plan.Planned, Bytes: plan.PlannedBytes, Confirm: func() { confirmed.Store(true) }})
		if !confirmed.Load() {
			skip("预告未送达")
			return
		}
		n := notices(p)
		n.Last = now
		n.save(p)
		at := time.Now()
		if at.Before(now) {
			at = now
		}
		s.Preview = &preview{At: at, RunAfter: at.Add(24 * time.Hour), Bytes: plan.PlannedBytes}
		s.Identity = map[string]string{}
		for _, i := range plan.Items {
			if i.Selected {
				s.Preview.Items = append(s.Preview.Items, entry{i.ID, i.Path, i.Kind, i.Size.Estimate()})
				s.Identity[i.ID] = identity(i.Item)
			}
		}
		if save(p, s) != nil {
			skip("预告保存失败")
		}
		return
	}
	if plan.Planned == 0 {
		skip("预告项目已变化")
		return
	}
	if !execution.TryLock() {
		return
	}
	defer execution.Unlock()
	// Consume the preview before any destructive action, even if interrupted.
	s.Preview = nil
	s.Identity = nil
	s.LastRunAt = stamp(now)
	s.NextRunAt = next
	if save(p, s) != nil {
		skip("状态写入失败")
		return
	}
	running.Store(true)
	defer running.Store(false)
	Remember(p, c, time.Time{}, 0)
	os.Remove(p.LastScan())
	if e := execute(&plan, ctx, p, safety.Policy{Home: home, Roots: r.Roots}, c.Scope()); e != nil {
		skip("执行中断")
		return
	}
	emit(&Auto{Stage: "done", Items: plan.Success, Failed: plan.Failed, Bytes: plan.Bytes, RunID: plan.RunID})
}
