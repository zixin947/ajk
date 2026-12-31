// Package usage builds immutable, metadata-only views of a completed scan.
// Nothing here opens files, changes selections or persists a sample.
package usage

import (
	"cmp"
	"crypto/rand"
	"path/filepath"
	"slices"
	"time"

	"github.com/zixin947/ajk/internal/scan"
)

type Size struct {
	Bytes  int64  `json:"bytes"`
	Status string `json:"status"`
}
type Total struct {
	Size
	Files int `json:"files"`
}

func (t *Total) add(v Total) {
	t.Bytes += v.Bytes
	t.Files += v.Files
	if t.Status == "" {
		t.Status = v.Status
	} else if t.Status != v.Status {
		t.Status = "partial"
	}
}
func (t *Total) finish() {
	if t.Status == "" {
		t.Status = "complete"
	}
}

type Kind struct {
	Largest scan.Largest `json:"largest,omitempty"`
	Size
	Kind string `json:"kind"`
}
type Agent struct {
	Size
	Agent        string `json:"agent"`
	Locations    int    `json:"locations"`
	SessionFiles int    `json:"sessionFiles"`
	Kinds        []Kind `json:"kinds"`
}
type Issue struct {
	Agent string `json:"agent"`
	Code  string `json:"code"`
}
type Summary struct {
	ProjectSearch bool `json:"projectSearch"`
	Size
	Version      int     `json:"version"`
	UsageID      string  `json:"usageId"`
	SessionFiles int     `json:"sessionFiles"`
	Agents       []Agent `json:"agents"`
	Issues       []Issue `json:"issues"`
}
type Location struct {
	Total
	Kind        string  `json:"kind"`
	Path        string  `json:"path"`
	RevealID    *string `json:"revealId"`
	Notice      string  `json:"notice"`
	CacheItemID *string `json:"cacheItemId"`
	BlobState   *string `json:"blobState"`
}
type File struct {
	Size
	Agent       string     `json:"agent"`
	Path        string     `json:"path"`
	InvalidTime bool       `json:"invalidTime,omitempty"`
	ModifiedAt  *time.Time `json:"modifiedAt"`
	Reason      *string    `json:"reason"`
	RevealID    *string    `json:"revealId"`
}
type Project struct {
	Total
	ID             string     `json:"projectId"`
	Root           string     `json:"root"`
	Name           string     `json:"name"`
	Agents         []string   `json:"agents"`
	InvalidTime    bool       `json:"invalidTime,omitempty"`
	LastModifiedAt *time.Time `json:"lastModifiedAt"`
}
type Reason struct {
	Code  string `json:"code"`
	Files int    `json:"files"`
}
type Sessions struct {
	Total
	UndatedFiles int `json:"undatedFiles"`
}
type Unassigned struct {
	Total
	Reasons []Reason `json:"reasons"`
}
type window struct {
	from     *time.Time
	summary  Sessions
	unknown  Unassigned
	projects []Project
	files    map[string][]*File
}
type Index struct {
	Summary       Summary
	scanID        string
	asOf          time.Time
	locations     map[string][]Location
	windows       map[string]*window
	shared        Total
	databases     []*File
	projectIDs    map[string]string
	revealFolders map[string]string
}

func New(r *scan.Result, scanID string, at time.Time, links bool) *Index {
	x := &Index{
		Summary: Summary{ProjectSearch: true, Version: 1, UsageID: rand.Text(), Agents: []Agent{}, Issues: []Issue{}},
		scanID:  scanID, asOf: at, locations: map[string][]Location{}, projectIDs: map[string]string{}, windows: map[string]*window{},
	}
	for name, days := range map[string]int{"all": 0, "7d": 7, "30d": 30} {
		w := &window{files: map[string][]*File{}, projects: []Project{}, unknown: Unassigned{Reasons: []Reason{}}}
		if days > 0 {
			start := at.Add(-time.Duration(days) * 24 * time.Hour)
			w.from = &start
		}
		x.windows[name] = w
	}
	roots := map[string]bool{}
	type folder struct{ agent, path string }
	parents := map[folder]*scan.Item{}
	x.revealFolders = map[string]string{}
	for _, p := range r.Meter.Projects {
		roots[p] = true
	}
	for j := range r.Items {
		i := &r.Items[j]
		if i.Kind == scan.AgentStorage && !r.Meter.Sources[i.ID].File {
			parents[folder{i.Agent, i.Path}] = i
		}
		if i.Kind == scan.Worktree || i.Kind == scan.Dependency || i.Kind.BuildLike() {
			roots[i.Project.Root] = true
		}
	}
	type key struct{ agent, kind, path string }
	rows := map[key]*Location{}
	issues := map[Issue]bool{}
	for c := range r.Occupancy {
		if c.Code != "" {
			issues[Issue{c.Agent, c.Code}] = true
		}
		k := key{c.Agent, c.Kind, c.Location}
		l := rows[k]
		if l == nil {
			l = &Location{Kind: c.Kind, Path: c.Location}
			rows[k] = l
		}
		v := Total{Size{c.Bytes, c.Status}, c.Files}
		l.add(v)
		i := c.Item
		if c.Kind == "blob" && l.BlobState == nil {
			state := "unverified"
			l.BlobState = &state
		}
		if i == nil {
			switch c.Kind {
			case "database":
				x.shared.add(v)
			case "session":
				for _, w := range x.windows {
					w.summary.add(v)
					w.unknown.add(v)
				}
			}
			continue
		}
		f := &File{Size: v.Size, Agent: i.Agent, Path: i.Path}
		if !i.LastActivity.IsZero() {
			ts := i.LastActivity
			f.ModifiedAt = &ts
		}
		if links && i.ID != "" {
			id := i.ID
			f.RevealID = &id
		}
		if i.Path == c.Location {
			l.RevealID = f.RevealID
			l.Notice = i.Notice
		}
		if c.Kind == "blob" && i.Kind == scan.AgentCache {
			state := i.BlobState
			l.BlobState = &state
			l.CacheItemID = f.RevealID
		}
		switch c.Kind {
		case "database":
			x.shared.add(v)
			x.databases = append(x.databases, f)
		case "session":
			root := cmp.Or(i.Project.Root, r.Meter.Sources[i.ID].DisplayRoot)
			if !filepath.IsAbs(root) || c.Reason == "ambiguous" {
				root = ""
				why := cmp.Or(c.Reason, "no_project")
				f.Reason = &why
			} else {
				for d := root; d != filepath.Dir(d); d = filepath.Dir(d) {
					if roots[d] {
						root = d
						break
					}
				}
			}
			x.addSession(root, f, v)
		}
	}
	for issue := range issues {
		x.Summary.Issues = append(x.Summary.Issues, issue)
	}
	slices.SortFunc(x.Summary.Issues, func(a, b Issue) int { return cmp.Or(cmp.Compare(a.Agent, b.Agent), cmp.Compare(a.Code, b.Code)) })
	for k, l := range rows {
		if k.kind == "model" && l.Bytes == 0 && l.Status == "complete" {
			// Empty roots and a second hard link add no independent model bytes.
			continue
		}
		parent := parents[folder{k.agent, k.path}]
		if k.kind == "other" && l.Files == 0 && l.Bytes == 0 && l.Status == "complete" {
			sessions := rows[key{k.agent, "session", k.path}]
			if sessions != nil && sessions.Status == "complete" || sessions == nil && parent != nil && parent.StorageKind == "session" {
				continue
			}
		}
		if links && k.kind == "session" && l.Files > 0 && l.RevealID == nil && filepath.IsAbs(k.path) {
			// Reuse only the directory ID, never the ID of a file within it.
			// Sources without a separate directory item get a snapshot-local ID.
			id := rand.Text()
			if parent != nil && parent.ID != "" {
				id = parent.ID
			}
			l.RevealID = &id
			x.revealFolders[id] = k.path
		}
		x.locations[k.agent] = append(x.locations[k.agent], *l)
	}
	x.summarize()
	if links {
		type bucket struct{ agent, kind string }
		largest := map[bucket]*scan.Largest{}
		for j := range x.Summary.Agents {
			a := &x.Summary.Agents[j]
			for k := range a.Kinds {
				largest[bucket{a.Agent, a.Kinds[k].Kind}] = &a.Kinds[k].Largest
			}
		}
		for c := range r.Occupancy {
			if l := largest[bucket{c.Agent, c.Kind}]; l != nil && c.Item != nil && c.Kind != "model" {
				for _, f := range c.Item.Largest {
					l.Add(f)
				}
			}
		}
		for _, list := range largest {
			for j := range *list {
				f := &(*list)[j]
				f.RevealID = rand.Text()
				x.revealFolders[f.RevealID] = f.Path
			}
		}
	}
	x.shared.finish()
	sortFiles(x.databases, false)
	for _, w := range x.windows {
		w.finish(x.projectIDs)
	}
	return x
}

func (x *Index) summarize() {
	var total Total
	for id, locs := range x.locations {
		slices.SortFunc(locs, func(a, b Location) int {
			return cmp.Or(cmp.Compare(b.Bytes, a.Bytes), cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Path, b.Path))
		})
		a := Agent{Agent: id, Locations: len(locs)}
		kinds := map[string]Total{}
		var all Total
		for _, l := range locs {
			all.add(l.Total)
			v := kinds[l.Kind]
			v.add(l.Total)
			kinds[l.Kind] = v
		}
		total.add(all)
		a.Size = all.Size
		a.SessionFiles = kinds["session"].Files
		x.Summary.SessionFiles += a.SessionFiles
		for k, v := range kinds {
			a.Kinds = append(a.Kinds, Kind{Size: v.Size, Kind: k})
		}
		slices.SortFunc(a.Kinds, func(a, b Kind) int { return cmp.Or(cmp.Compare(b.Bytes, a.Bytes), cmp.Compare(a.Kind, b.Kind)) })
		x.Summary.Agents = append(x.Summary.Agents, a)
	}
	total.finish()
	x.Summary.Size = total.Size
	slices.SortFunc(x.Summary.Agents, func(a, b Agent) int { return cmp.Or(cmp.Compare(b.Bytes, a.Bytes), cmp.Compare(a.Agent, b.Agent)) })
}

func (x *Index) addSession(root string, f *File, v Total) {
	id := "unassigned"
	if root != "" {
		if x.projectIDs[root] == "" {
			x.projectIDs[root] = rand.Text()
		}
		id = x.projectIDs[root]
	}
	f.InvalidTime = f.ModifiedAt != nil && f.ModifiedAt.After(x.asOf)
	undated := f.ModifiedAt == nil || f.InvalidTime
	for _, w := range x.windows {
		if undated {
			w.summary.UndatedFiles++
		}
		if w.from != nil && (undated || f.ModifiedAt.Before(*w.from)) {
			continue
		}
		w.summary.add(v)
		if root == "" {
			w.unknown.add(v)
		}
		w.files[id] = append(w.files[id], f)
	}
}

func sortFiles(files []*File, bySize bool) {
	slices.SortFunc(files, func(a, b *File) int {
		if bySize && a.Bytes != b.Bytes {
			return cmp.Compare(b.Bytes, a.Bytes)
		}
		if a.ModifiedAt == nil && b.ModifiedAt != nil {
			return 1
		}
		if a.ModifiedAt != nil && b.ModifiedAt == nil {
			return -1
		}
		if a.ModifiedAt != nil {
			if n := b.ModifiedAt.Compare(*a.ModifiedAt); n != 0 {
				return n
			}
		}
		return cmp.Or(cmp.Compare(a.Agent, b.Agent), cmp.Compare(a.Path, b.Path))
	})
}

func (w *window) finish(ids map[string]string) {
	w.summary.finish()
	w.unknown.finish()
	for group, files := range w.files {
		sortFiles(files, group != "unassigned")
	}
	counts := map[string]int{}
	for _, f := range w.files["unassigned"] {
		counts[*f.Reason]++
	}
	for code, n := range counts {
		w.unknown.Reasons = append(w.unknown.Reasons, Reason{code, n})
	}
	slices.SortFunc(w.unknown.Reasons, func(a, b Reason) int { return cmp.Or(cmp.Compare(b.Files, a.Files), cmp.Compare(a.Code, b.Code)) })
	for root, id := range ids {
		files := w.files[id]
		if len(files) == 0 {
			continue
		}
		p := Project{Root: root, Name: filepath.Base(root), ID: id}
		for _, f := range files {
			p.add(Total{f.Size, 1})
			if f.InvalidTime {
				p.InvalidTime = true
			}
			if !f.InvalidTime && f.ModifiedAt != nil && (p.LastModifiedAt == nil || f.ModifiedAt.After(*p.LastModifiedAt)) {
				p.LastModifiedAt = f.ModifiedAt
			}
			if !slices.Contains(p.Agents, f.Agent) {
				p.Agents = append(p.Agents, f.Agent)
			}
		}
		if p.LastModifiedAt != nil {
			p.InvalidTime = false
		}
		slices.Sort(p.Agents)
		w.projects = append(w.projects, p)
	}
	slices.SortFunc(w.projects, func(a, b Project) int { return cmp.Or(cmp.Compare(b.Bytes, a.Bytes), cmp.Compare(a.Root, b.Root)) })
}

// RevealFolder serves only the current usage snapshot. The ID cannot be
// consumed by plan construction or deletion.
func (x *Index) RevealFolder(id string) string { return x.revealFolders[id] }
