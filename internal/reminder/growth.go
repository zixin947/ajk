package reminder

import (
	"encoding/json"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/clean"
	"github.com/zixin947/ajk/internal/trend"
	"os"
	"path/filepath"
	"time"
)

// NotifyGrowth reserves no cooldown for denied or failed deliveries.
// A separate file keeps routine disk notices from overwriting agent times.
func NotifyGrowth(p appdir.Paths, now time.Time, rows []trend.AgentGrowth, send func(trend.AgentGrowth) bool) {
	if len(rows) == 0 {
		return
	}
	release, e := clean.GrowthLock(p)
	if e != nil {
		return
	}
	defer release()
	cfg, e := p.ReadConfig()
	if e != nil || !cfg.Preferences.Reminder.Enabled {
		return
	}
	path := filepath.Join(p.State, "agent-notices.json")
	last := map[string]time.Time{}
	b, e := os.ReadFile(path)
	if e == nil {
		if json.Unmarshal(b, &last) != nil || last == nil {
			return
		}
	} else if !os.IsNotExist(e) {
		return
	}
	for _, a := range rows {
		if !a.Spike || a.Agent == "" || now.Sub(last[a.Agent]) < 72*time.Hour {
			continue
		}
		if enabled, ok := cfg.Preferences.Agents[a.Agent]; ok && !enabled {
			continue
		}
		f, e := os.CreateTemp(p.State, ".growth-*")
		if e != nil {
			return
		}
		if send(a) {
			last[a.Agent] = now
			e = json.NewEncoder(f).Encode(last)
			if e == nil {
				e = f.Sync()
			}
			if f.Close() == nil && e == nil {
				e = os.Rename(f.Name(), path)
			}
		} else {
			f.Close()
		}
		os.Remove(f.Name())
		if e != nil {
			return
		}
	}
}
