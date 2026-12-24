package gui

import (
	"context"
	"net/http"

	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/clean"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
)

func key(h scan.Holder) holderKey { return holderKey{h.PID, h.Started} }
func itemFor(r *scan.Result, id string) *scan.Item {
	if r != nil {
		for n := range r.Items {
			if r.Items[n].ID == id {
				return &r.Items[n]
			}
		}
	}
	return nil
}

// Called with mu held. Keep the reservation even if the client goes away.
func (a *api) holders(w http.ResponseWriter, q request, stop bool, p appdir.Paths, c appdir.Config, home string) {
	if a.holding || a.check != nil || a.scanning != nil || a.cleaning.Load() {
		problem(w, 409, "busy", "正在核对或清理")
		return
	}
	old := a.result
	v := itemFor(old, q.ID)
	if q.ScanID == "" || a.scanID != q.ScanID || v == nil || v.Protected != "正被占用" {
		problem(w, 409, "protected", "请重新扫描")
		return
	}
	unlock, e := clean.Lock(p)
	if e != nil {
		problem(w, 409, "busy", "正在扫描或清理")
		return
	}
	defer unlock()
	a.holding = true
	a.plan = nil
	a.planSerial++
	a.mu.Unlock()
	defer func() { a.mu.Lock(); a.holding = false }()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	refresh := func() (*scan.Result, *scan.Item) {
		cfg, e := p.ReadConfig()
		if e != nil || scope(cfg) != scope(c) {
			return nil, nil
		}
		r, code := review(ctx, p, cfg, home, *old, request{IDs: []string{q.ID}}, true, time.Time{}, func(int, int) {})
		if code != "" {
			return nil, nil
		}
		item := itemFor(&r.result, q.ID)
		if item != nil {
			item.DefaultSelected = false
			r.result.Recount()
		}
		return &r.result, item
	}
	result, item := refresh()
	if item == nil {
		problem(w, 409, "scan_expired", "请重新扫描")
		return
	}
	publish := func() {
		a.mu.Lock()
		a.result = result
		a.rev++
		a.save(p, c)
		a.mu.Unlock()
	}
	if item.Protected != "" && item.Protected != "正被占用" {
		publish()
		problem(w, 409, "protected", "项目受保护")
		return
	}
	current := append([]scan.Holder{}, item.Holders...)
	if !stop {
		publish()
		reply(w, 200, object{"id": q.ID, "holders": current, "protected": item.Protected})
		return
	}
	if item.Protected != "" && len(current) == 0 {
		problem(w, 409, "unknown", "无法确认占用者")
		return
	}
	seen := map[holderKey]bool{}
	for _, k := range q.Holders {
		seen[k] = true
	}
	for _, h := range current {
		if !h.CanStop || !seen[key(h)] {
			publish()
			reply(w, 409, object{"code": "holders_changed", "error": "占用者有变化", "holders": current})
			return
		}
	}
	if q.Force {
		for _, h := range current {
			if a.askedID != q.ID || a.askedScan != q.ScanID || !a.asked[key(h)].After(time.Now()) {
				problem(w, 409, "not_asked", "请先请求正常退出")
				return
			}
		}
	}
	blockers, ok := safety.Blockers(current)
	if !ok {
		problem(w, 409, "unknown", "无法确认进程关系")
		return
	}
	a.askedID, a.askedScan = q.ID, q.ScanID
	a.asked = map[holderKey]time.Time{}
	deadline := time.Now().Add(10 * time.Second)
	pending := map[int]bool{}
	for _, h := range current {
		pending[h.PID] = true
		if !q.Force {
			a.asked[key(h)] = time.Now().Add(2 * time.Minute)
		}
	}
	alive := []scan.Holder{}
	for {
		alive = alive[:0]
		for _, h := range current {
			if !safety.Alive(h) {
				continue
			}
			alive = append(alive, h)
			if !pending[h.PID] || time.Now().After(deadline) {
				continue
			}
			blocked := false
			for _, parent := range blockers[h.PID] {
				if safety.Alive(parent) {
					blocked = true
					break
				}
			}
			if !q.Force && blocked {
				continue
			}
			delete(pending, h.PID)
			safety.Signal(item.Path, h, q.Force, len(blockers[h.PID]) > 0)
		}
		if len(alive) == 0 || time.Now().After(deadline) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if len(current) > 0 {
		result, item = refresh()
	}
	if item == nil {
		problem(w, 409, "scan_expired", "请重新扫描")
		return
	}
	status := "free"
	if len(alive) > 0 {
		status = "alive"
	} else if item.Protected == "正被占用" {
		status = "taken"
	}
	publish()
	reply(w, 200, object{"status": status, "holders": append([]scan.Holder{}, item.Holders...), "alive": alive, "protected": item.Protected})
}
