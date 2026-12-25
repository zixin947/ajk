// Package trend stores daily aggregates, never item paths or session bodies.
package trend

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/clean"
	"github.com/zixin947/ajk/internal/history"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/volume"
)

const rules = 6

type Point struct {
	Time  time.Time `json:"time"`
	Bytes int64     `json:"bytes"`
}
type Delta struct {
	Added   int64 `json:"added"`
	Cleaned int64 `json:"cleaned"`
	Net     int64 `json:"net"`
}
type Project struct {
	scan.Project
	Delta
}
type Trend struct {
	Agents []AgentGrowth `json:"agents,omitempty"`
	Since  time.Time     `json:"since"`
	Days   int           `json:"days"`
	Delta
	Projects []Project `json:"projects"`
	Points   []Point   `json:"points"`
}
type sample struct {
	Unread []string `json:",omitempty"`
	Point
	Roots    []string
	Rules    int
	Scope    string
	Kinds    map[scan.Kind]int64
	Records  int64
	Projects map[string]Project
	Free     uint64
}

// recorded says that this system keeps track. The others have not been tried.
var recorded = runtime.GOOS == "darwin"

// sameScope says whether two scans looked at the same part of a project. nil
// where they start from the same folders each time.
var sameScope func(project string, old, now []string) bool

func aggregate(r scan.Result, now time.Time) sample {
	roots := slices.Clone(r.Roots)
	slices.Sort(roots)

	s := sample{Unread: slices.Clone(r.Unread), Rules: rules, Roots: slices.Compact(roots), Point: Point{Time: now}, Kinds: map[scan.Kind]int64{}, Projects: map[string]Project{}}
	if runtime.GOOS == "darwin" {
		s.Rules++
	} // npm root totals cannot be compared with split cache scopes.
	trees := map[string]bool{}
	for _, i := range r.Items {
		if i.Kind == scan.Worktree && i.WorkspaceState != "registration-only" && i.WorkspaceState != "missing-main" {
			trees[i.Path] = true
		}
	}
	for _, i := range r.Items {
		if i.WorkspaceState == "registration-only" || i.WorkspaceState == "missing-main" || i.Kind == scan.AgentStorage {
			continue
		}
		if scan.IsRecord(i) {
			s.Records += i.Size.Bytes
			continue
		}
		if !i.Kind.BuildLike() && i.Kind != scan.Dependency && i.Kind != scan.ToolCache && i.Kind != scan.Worktree {
			continue
		}
		nested := false
		for d := filepath.Dir(i.Path); d != filepath.Dir(d); d = filepath.Dir(d) {
			if trees[d] {
				nested = true
				break
			}
		}
		if nested {
			continue
		}
		root := i.Project.Root
		if i.Kind == scan.ToolCache {
			root = "cache"
		}
		if i.Size.Status == "unknown" || i.Size.Status == "partial" {
			s.Unread = append(s.Unread, root)
			continue
		}
		p := s.Projects[root]
		p.Root = root
		if root != "cache" {
			p.Name = i.Project.Name
		}
		for _, a := range append(slices.Clone(i.Project.Agents), i.Agent) {
			if a != "" && !slices.Contains(p.Agents, a) {
				p.Agents = append(p.Agents, a)
			}
		}
		// The same measure the page and the clean-up use: what is shared with
		// other places does not take room of its own.
		size := i.Size.Estimate()
		p.Net += size
		s.Projects[root] = p
		s.Kinds[i.Kind] += size
		s.Bytes += size
	}
	return s
}
func (s sample) incomplete(root string) bool {
	for _, d := range s.Unread {
		if root == "cache" || d == "cache" {
			if root == d {
				return true
			}
			continue
		}
		if rel, e := filepath.Rel(root, d); e == nil && filepath.IsLocal(rel) {
			return true
		}
		if rel, e := filepath.Rel(d, root); e == nil && filepath.IsLocal(rel) {
			return true
		}
	}
	return false
}
func day(t time.Time) string { return t.Local().Format("2006-01-02") }
func projectTrend(p appdir.Paths, r scan.Result, now time.Time, save bool) *Trend {
	if !recorded || len(r.Roots) == 0 {
		return nil
	}
	current := aggregate(r, now)
	cfg, err := p.ReadConfig()
	if err != nil {
		return nil
	}
	settings, _ := json.Marshal([]any{cfg.Roots, cfg.Preferences.Agents})
	current.Scope = string(settings)
	if h, e := os.UserHomeDir(); e == nil {
		if d := volume.Read(h); d != nil {
			current.Free = d.Free
		}
	}
	var release func()
	save = save && r.ReadableRoot
	if save {
		deadline := time.Now().Add(2 * time.Second)
		for {
			unlock, e := clean.UsageLock(p)
			if e == nil {
				release = unlock
				break
			}
			if time.Now().After(deadline) {
				save = false
				break
			}
			time.Sleep(25 * time.Millisecond)
		}
	}
	// Read only after acquiring the lock. On timeout the atomic file is
	// still safe for comparison, but this scan must not replace it.
	path := filepath.Join(p.State, "usage.json")
	var samples []sample
	if b, e := os.ReadFile(path); e == nil {
		if json.Unmarshal(b, &samples) != nil {
			samples = nil
		}
	} else if !os.IsNotExist(e) {
		save = false
	}
	var future []sample
	for _, v := range samples {
		if !v.Time.Before(now) {
			if day(v.Time) == day(now) {
				save = false
			} else {
				future = append(future, v)
			}
		}
	}
	if len(current.Unread) > 0 && slices.ContainsFunc(samples, func(v sample) bool {
		return day(v.Time) == day(now) && v.Scope == current.Scope && v.Rules == current.Rules && len(v.Unread) == 0
	}) {
		save = false
	}
	samples = slices.DeleteFunc(samples, func(v sample) bool {
		return !v.Time.Before(now) || day(v.Time) == day(now) || v.Time.Before(now.AddDate(0, 0, -180))
	})
	samples = append(samples, current)
	samples = samples[max(0, len(samples)-180):]
	if save {
		all := append(samples, future...)
		write(p.State, path, all[max(0, len(all)-180):])
	}
	if release != nil {
		release()
	}
	return compare(samples, p.HistoryFile())
}
func write(dir, path string, v any) {
	if os.MkdirAll(dir, 0700) != nil {
		return
	}
	f, e := os.CreateTemp(dir, ".usage-*")
	if e != nil {
		return
	}
	defer os.Remove(f.Name())
	e = json.NewEncoder(f).Encode(v)
	if e == nil {
		e = f.Sync()
	}
	if f.Close() == nil && e == nil {
		_ = os.Rename(f.Name(), path)
	}
}
func compare(rows []sample, path string) *Trend {
	cur := rows[len(rows)-1]
	for i := len(rows) - 2; i >= 0; i-- {
		if rows[i].Rules != cur.Rules || rows[i].Scope != cur.Scope {
			rows = rows[i+1:]
			break
		}
	}
	old := rows[0]
	for _, s := range rows {
		if cur.Time.Sub(s.Time) >= 7*24*time.Hour {
			old = s
		}
	}
	span := cur.Time.Sub(old.Time)
	if span < 20*time.Hour {
		return nil
	}
	out := &Trend{Since: old.Time, Days: max(1, int((span+12*time.Hour)/(24*time.Hour))), Projects: []Project{}}
	// Keep the plotted totals comparable even when a subtree disappears for one day.
	window := rows[max(0, len(rows)-30):]
	var gaps sample
	for _, v := range window {
		gaps.Unread = append(gaps.Unread, v.Unread...)
	}
	excluded := map[string]bool{}
	for _, v := range window {
		point := v.Point
		for root, p := range v.Projects {
			if _, ok := excluded[root]; !ok {
				excluded[root] = gaps.incomplete(root)
			}
			if excluded[root] {
				point.Bytes -= p.Net
			}
		}
		out.Points = append(out.Points, point)
	}

	projects := cur.Projects
	unknown := map[string]bool{}
	for k, b := range old.Projects {
		if old.incomplete(k) || cur.incomplete(k) || sameScope != nil && k != "cache" && !sameScope(k, old.Roots, cur.Roots) {
			unknown[k] = true
			delete(projects, k)
			continue
		}
		p, ok := projects[k]
		if !ok {
			p.Project = b.Project
		}
		p.Net -= b.Net
		projects[k] = p
	}
	if history.Visit(path, func(e history.Event) {
		if e.Type != "item" || e.Result == nil || e.Result.Error != "" || !e.Time.After(old.Time) || e.Time.After(cur.Time) {
			return
		}
		k := e.ProjectRoot
		if e.Kind == scan.ToolCache {
			k = "cache"
		}
		if k == "" || unknown[k] || old.incomplete(k) || cur.incomplete(k) {
			return
		}
		n := e.Result.Bytes
		p := projects[k]
		p.Root = k
		if k != "cache" && p.Name == "" {
			p.Name = filepath.Base(k)
		}
		p.Cleaned += n
		projects[k] = p

	}) != nil {
		return nil
	}
	for k, p := range projects {
		if old.incomplete(k) || cur.incomplete(k) {
			continue
		}
		if _, ok := old.Projects[k]; !ok && k != "cache" && !slices.ContainsFunc(old.Roots, func(root string) bool { rel, e := filepath.Rel(root, k); return e == nil && filepath.IsLocal(rel) }) && !createdAfter(k, old.Time) {
			continue
		}
		out.Net += p.Net
		out.Cleaned += p.Cleaned
		out.Added += max(0, p.Net+p.Cleaned)
		p.Added = max(0, p.Net+p.Cleaned)
		if p.Added >= 50000000 {
			if p.Agents == nil {
				p.Agents = []string{}
			}
			out.Projects = append(out.Projects, p)
		}
	}
	slices.SortFunc(out.Projects, func(a, b Project) int {
		if a.Added > b.Added {
			return -1
		}
		if a.Added < b.Added {
			return 1
		}
		return 0
	})
	out.Projects = out.Projects[:min(8, len(out.Projects))]
	return out
}
