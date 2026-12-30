package trend

import (
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/clean"
	"github.com/zixin947/ajk/internal/scan"
)

// Set once by main before starting the CLI or desktop service.
var AppVersion string

type AgentGrowth struct {
	Since       time.Time `json:"since"`
	Agent       string    `json:"agent"`
	Bytes       int64     `json:"bytes"`
	Net         int64     `json:"net"`
	Days        int       `json:"days"`
	Spike       bool      `json:"spike"`
	StorageKind string    `json:"storageKind,omitempty"`
}
type usage struct {
	Allocated  int64
	Bytes      int64
	Kinds      map[string]int64
	Incomplete bool
	Excluded   []string `json:",omitempty"`
}
type observation struct {
	At     time.Time
	Agents map[string]usage
}
type agentSeries struct {
	Scope string
	Rows  []observation
}

func Record(p appdir.Paths, r scan.Result, now time.Time, save bool) *Trend {
	result := projectTrend(p, r, now, save)
	if runtime.GOOS != "darwin" {
		return result
	}
	return withAgents(result, agentChanges(p, r, now, save))
}

// Restore recomputes only project trends. Comparing a cached or partially
// refreshed view against its own latest sample would invent zero growth.
func Restore(p appdir.Paths, r scan.Result, now time.Time, agents []AgentGrowth) *Trend {
	return withAgents(projectTrend(p, r, now, false), agents)
}

func withAgents(result *Trend, agents []AgentGrowth) *Trend {
	if len(agents) == 0 {
		return result
	}
	if result == nil {
		result = &Trend{Projects: []Project{}, Points: []Point{}}
	}
	result.Agents = agents
	return result
}

// Keep sub-day observations separate from the once-per-day project series.
// A missing or incomplete observation breaks that agent's chain.
func agentChanges(p appdir.Paths, r scan.Result, now time.Time, save bool) []AgentGrowth {
	row := observation{At: now, Agents: map[string]usage{}}
	for item := range r.Occupancy {
		if item.Kind == "model" {
			continue
		}
		a := row.Agents[item.Agent]
		if a.Kinds == nil {
			a.Kinds = map[string]int64{}
		}
		if item.Code == "symlink" {
			// A persistent exclusion permits comparison, a change of scope does
			// not. Keep no session directory names in the growth history.
			key := fmt.Sprintf("%x", sha256.Sum256([]byte(item.Kind+"\x00"+item.Location)))
			a.Excluded = append(a.Excluded, key)
			row.Agents[item.Agent] = a
			continue
		}
		if item.Status != "complete" {
			a.Incomplete = true
		}
		a.Bytes += item.Bytes
		n := item.Bytes
		if item.Item != nil && item.Item.Allocated != nil {
			n = *item.Item.Allocated
		}
		a.Allocated += n
		a.Kinds[item.Kind] += item.Bytes
		row.Agents[item.Agent] = a
	}
	for id, a := range row.Agents {
		slices.Sort(a.Excluded)
		a.Excluded = slices.Compact(a.Excluded)
		if len(a.Kinds) == 0 {
			a.Incomplete = true
		}
		row.Agents[id] = a
	}
	file := filepath.Join(p.State, "agent-usage.json")
	if len(row.Agents) == 0 {
		if _, err := os.Stat(file); err != nil {
			return nil
		}
	}
	cfg, err := p.ReadConfig()
	if err != nil {
		return nil
	}
	key, _ := json.Marshal([]any{4, AppVersion, cfg.Roots, cfg.Preferences.Agents, cfg.Preferences.PersonalFolders})
	scope := fmt.Sprintf("%x", sha256.Sum256(key))
	if save {
		release, e := clean.UsageLock(p)
		if e != nil {
			return nil
		}
		defer release()
	}
	var hist agentSeries
	data, err := os.ReadFile(file)
	if err != nil && !os.IsNotExist(err) {
		return nil
	}
	if json.Unmarshal(data, &hist) != nil || hist.Scope != scope {
		hist = agentSeries{Scope: scope}
	}
	rows := hist.Rows
	if len(rows) > 0 && !now.After(rows[len(rows)-1].At) {
		return nil
	}
	var out []AgentGrowth
	for id, current := range row.Agents {
		if current.Incomplete {
			continue
		}
		var chosen AgentGrowth
		for j := len(rows) - 1; j >= 0; j-- {
			prev, ok := rows[j].Agents[id]
			dt := now.Sub(rows[j].At)
			if !ok || prev.Incomplete || !slices.Equal(prev.Excluded, current.Excluded) || dt <= 0 || dt > 24*time.Hour && chosen.Agent != "" {
				break
			}
			delta := current.Bytes - prev.Bytes
			spike := dt <= 24*time.Hour && spikeSize(delta, prev.Bytes) && spikeSize(current.Allocated-prev.Allocated, prev.Allocated)
			if chosen.Spike && !spike {
				continue
			}
			chosen = AgentGrowth{Since: rows[j].At, Agent: id, Bytes: current.Bytes, Net: delta, Days: max(1, int((dt+12*time.Hour)/(24*time.Hour))), Spike: spike}
			var largest int64
			for kind, n := range current.Kinds {
				if diff := n - prev.Kinds[kind]; diff > largest || diff == largest && kind < chosen.StorageKind {
					largest = diff
					chosen.StorageKind = kind
				}
			}
			if dt > 24*time.Hour {
				break
			}
		}
		if chosen.Agent != "" {
			out = append(out, chosen)
		}
	}
	if save {
		// Only the most recent baseline older than a day can still be useful.
		for len(rows) > 1 && now.Sub(rows[1].At) > 24*time.Hour {
			rows = rows[1:]
		}
		hist.Rows = append(rows[max(0, len(rows)-511):], row)
		write(p.State, file, hist)
	}
	slices.SortFunc(out, func(a, b AgentGrowth) int { return cmp.Or(cmp.Compare(b.Net, a.Net), cmp.Compare(a.Agent, b.Agent)) })
	return out
}

func spikeSize(delta, previous int64) bool {
	return delta >= 5<<30 || delta >= 2<<30 && delta >= previous/2+previous%2
}
