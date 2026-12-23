package scan

import (
	"github.com/zixin947/ajk/internal/appdir"
	"os"
	"path/filepath"
	"slices"
)

// groupLoose runs after discovery, before filtering the items for a review.
// Only visited ancestors can become project roots. Session paths never
// authorize a walk.
func (s *scanner) groupLoose() {
	home, _ := filepath.EvalSymlinks(s.home)
	shared := map[string]bool{home: true}
	for _, p := range append(appdir.ScanRoots(home), filepath.Join(home, "Desktop"), filepath.Join(home, "Documents"), filepath.Join(home, "Downloads"), filepath.Join(home, ".t3/scratch")) {
		shared[Spelled(p)] = true
	}
	dirs := map[string]int{}
	for _, repo := range s.repos {
		dirs[filepath.Dir(repo)]++
	}
	// A targeted review may not have descended into sibling repositories.
	if s.routes != nil {
		for d := range s.visited {
			if !s.times[d].visible && len(s.projects[d]) == 0 {
				continue
			}
			entries, _ := os.ReadDir(d)
			dirs[d] = 0
			for _, e := range entries {
				if e.IsDir() {
					if _, err := os.Lstat(filepath.Join(d, e.Name(), ".git")); err == nil {
						dirs[d]++
					}
				}
			}
		}
	}
	// Count distinct child paths using session metadata, even for siblings
	// omitted by a targeted review. Never use these paths to expand the walk.
	children := map[string]string{}
	multiple := map[string]bool{}
	note := func(cwd string) {
		for d := cwd; d != filepath.Dir(d); d = filepath.Dir(d) {
			parent := filepath.Dir(d)
			if first := children[parent]; first != "" && first != d {
				multiple[parent] = true
			}
			children[parent] = d
		}
	}
	for d := range s.projects {
		note(d)
	}
	resolved := map[string]string{}
	for k, v := range s.result.Items {
		if v.Kind != AgentSession || v.Project.Root == "" {
			continue
		}
		raw := v.Project.Root
		cwd, ok := resolved[raw]
		if !ok {
			cwd = raw
			if !s.visited[cwd] {
				if real, err := filepath.EvalSymlinks(raw); err == nil {
					cwd = Spelled(real)
				}
			}
			resolved[raw] = cwd
			if _, err := os.Stat(cwd); err == nil {
				note(cwd)
			}
		}
		s.result.Items[k].Project.Root = cwd
		s.result.Items[k].Project.Name = filepath.Base(cwd)
		if s.visited[cwd] {
			s.projects[cwd] = addSource(s.projects[cwd], v.Agent)
		}
	}
	s.sessionContainers = map[string]bool{}
	for d := range multiple {
		if !shared[d] && dirs[d] < 2 && !s.times[d].visible && len(s.projects[d]) > 0 {
			shared[d] = true
			s.sessionContainers[d] = true
		}
	}
	agents := map[string][]string{}
	for cwd, ids := range s.projects {
		for d := cwd; d != filepath.Dir(d); d = filepath.Dir(d) {
			for _, id := range ids {
				agents[d] = addSource(agents[d], id)
			}
			if _, e := os.Lstat(filepath.Join(d, ".git")); !os.IsNotExist(e) {
				break
			}
		}
	}
	cache := map[string]string{}
	for k := range s.result.Items {
		i := &s.result.Items[k]
		if !i.Kind.BuildLike() && i.Kind != Dependency {
			continue
		}
		dir := filepath.Dir(i.Path)
		if i.Project.Root != dir {
			continue
		}
		root := cache[dir]
		if root == "" {
			root = dir
			for d := dir; s.visited[d] && d != filepath.Dir(d); d = filepath.Dir(d) {
				if _, err := os.Lstat(filepath.Join(d, ".git")); !os.IsNotExist(err) {
					break
				}
				if !shared[d] && dirs[d] < 2 && (s.times[d].visible || len(s.projects[d]) > 0) {
					root = d
				}
			}
			cache[dir] = root
		}
		i.Project.Root = root
		i.Project.Name = filepath.Base(root)
		if ids := agents[root]; len(ids) > 0 {
			slices.Sort(ids)
			i.Project.Agents = ids
		}
	}
}
