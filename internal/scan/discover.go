package scan

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/zixin947/ajk/internal/agent"
	"github.com/zixin947/ajk/internal/appdir"
)

type rule struct {
	markers     []string
	kind        Kind
	rebuildable bool
	inside      bool
}

var node = rule{[]string{"package.json"}, Build, true, false}
var python = rule{[]string{"pyproject.toml", "setup.py"}, Build, true, false}
var rules = map[string]rule{
	"node_modules":  {node.markers, Dependency, true, false},
	".next":         node,
	".turbo":        node,
	"dist":          node,
	"build":         {[]string{"package.json", "build.gradle"}, Build, true, false},
	"target":        {[]string{"Cargo.toml", "pom.xml"}, Build, true, false},
	".venv":         {[]string{"pyvenv.cfg"}, Dependency, true, true},
	"__pycache__":   python,
	".pytest_cache": python,
	".gradle":       {[]string{"build.gradle"}, Build, true, false},
	".dart_tool":    {[]string{"pubspec.yaml"}, Build, true, false},
}

func synced(name string) bool {
	switch strings.ToLower(name) {
	case "icloud", "icloud drive", "mobile documents", "cloudstorage", "onedrive", "dropbox", "google drive", "googledrive":
		return true
	}
	n := strings.ToLower(name)
	return strings.HasPrefix(n, "onedrive - ") || strings.HasPrefix(n, "dropbox (") || strings.HasPrefix(n, "googledrive-")
}

type scanner struct {
	result  Result
	agents  map[string]string
	plugins []agent.Plugin
	visited map[string]bool
}

func (s *scanner) warn(err error) { s.result.Warnings = append(s.result.Warnings, err.Error()) }
func (s *scanner) matches(path string, r rule) bool {
	base := filepath.Dir(path)
	if r.inside {
		base = path
	}
	for _, marker := range r.markers {
		info, err := os.Lstat(filepath.Join(base, marker))
		if err == nil && info.Mode().IsRegular() {
			return true
		}
		if err != nil && !os.IsNotExist(err) {
			s.warn(err)
		}
	}
	return false
}

// Only parse the gitdir pointer. Never invoke Git or traverse its target.
func project(dir string) (string, error) {
	for {
		p := filepath.Join(dir, ".git")
		info, err := os.Lstat(p)
		if err == nil {
			if info.IsDir() {
				return dir, nil
			}
			if !info.Mode().IsRegular() {
				return "", fmt.Errorf("invalid git metadata: %s", p)
			}
			f, err := os.Open(p)
			if err != nil {
				return "", err
			}
			b, err := io.ReadAll(io.LimitReader(f, 8192))
			f.Close()
			if err != nil {
				return "", err
			}
			target, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir: ")
			if !ok || target == "" || len(b) == 8192 {
				return "", fmt.Errorf("invalid gitdir: %s", p)
			}
			if !filepath.IsAbs(target) {
				target = filepath.Join(dir, target)
			}
			parent := filepath.Dir(target)
			if filepath.Base(parent) == "worktrees" && filepath.Base(filepath.Dir(parent)) == ".git" {
				return filepath.Dir(filepath.Dir(parent)), nil
			}
			return dir, nil
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		if filepath.Dir(dir) == dir {
			return "", nil
		}
		dir = filepath.Dir(dir)
	}
}

func (s *scanner) owner(path string) string {
	for dir := path; dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if id := s.agents[dir]; id != "" {
			return id
		}
		for _, p := range s.plugins {
			if p.RepoRelative != "" && strings.HasSuffix(dir, string(filepath.Separator)+filepath.FromSlash(p.RepoRelative)) {
				return p.ID
			}
		}
	}
	return ""
}

func (s *scanner) visit(dir string, depth int) {
	if s.visited[dir] {
		return
	}
	if depth > 16 {
		s.warn(fmt.Errorf("depth limit: %s", dir))
		return
	}
	s.visited[dir] = true
	entries, err := os.ReadDir(dir)
	if err != nil {
		s.warn(err)
		return
	}
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || synced(name) || name == "vendor" || name == "Pods" {
			continue
		}
		path := filepath.Join(dir, name)
		if r, known := rules[name]; known && s.matches(path, r) {
			root, err := project(dir)
			if err != nil {
				s.warn(err)
			}
			if root == "" {
				root = dir
			}
			item := Item{
				ID:   fmt.Sprintf("%x", sha256.Sum256([]byte(path))),
				Path: path, Project: Project{root, filepath.Base(root)},
				Agent: s.owner(path), Kind: r.kind,
				Rebuildable: r.rebuildable, DeleteMode: Permanent,
			}
			if err != nil {
				item.Protected = "unknown project"
			}
			s.result.Items = append(s.result.Items, item)
			continue
		}
		if strings.HasPrefix(name, ".") {
			for _, p := range s.plugins {
				if p.RepoRelative != "" && filepath.Dir(filepath.FromSlash(p.RepoRelative)) == name {
					wt := filepath.Join(dir, p.RepoRelative)
					info, err := os.Lstat(wt)
					if err == nil && info.IsDir() {
						s.visit(wt, depth+2)
					} else if err != nil && !os.IsNotExist(err) {
						s.warn(err)
					}
				}
			}
			continue
		}
		s.visit(path, depth+1)
	}
}

func excluded(root string) bool {
	for p := root; filepath.Dir(p) != p; p = filepath.Dir(p) {
		name := filepath.Base(p)
		if name == "vendor" || name == "Pods" || synced(name) {
			return true
		}
	}
	return false
}

// Explicit roots may be aliases. Below the resolved root we never follow links.
func (s *scanner) resolveRoot(root string) (string, error) {
	if excluded(root) {
		return "", nil
	}
	real, err := filepath.EvalSymlinks(root)
	if err != nil || excluded(real) {
		return "", err
	}
	for p := real; filepath.Dir(p) != p; p = filepath.Dir(p) {
		if r, ok := rules[filepath.Base(p)]; ok && s.matches(p, r) {
			return "", nil
		}
	}
	return real, nil
}

func Run(home string, config appdir.Config, roots []string) Result {
	s := scanner{result: Result{Schema: 1, Items: []Item{}, Warnings: []string{}}, agents: map[string]string{}, plugins: agent.All(), visited: map[string]bool{}}
	defaults := appdir.ScanRoots(home)
	for _, p := range s.plugins {
		if p.HomeRelative != "" {
			dir := filepath.Join(home, p.HomeRelative)
			if real, err := filepath.EvalSymlinks(dir); err == nil && !excluded(dir) {
				s.agents[real] = p.ID
			}
			defaults = append(defaults, dir)
			s.agents[dir] = p.ID
		}
	}
	optional := 0
	if len(roots) == 0 {
		optional = len(defaults)
		roots = append(defaults, config.Roots...)
	}
	var seen []os.FileInfo
	for i, root := range roots {
		abs, err := filepath.Abs(root)
		if err != nil {
			s.warn(err)
			continue
		}
		abs, err = s.resolveRoot(abs)
		if err != nil && !(i < optional && os.IsNotExist(err)) {
			s.warn(err)
		}
		if abs == "" {
			continue
		}
		info, err := os.Lstat(abs)
		if err != nil {
			s.warn(err)
			continue
		}
		if !info.IsDir() {
			s.warn(fmt.Errorf("not a directory: %s", abs))
			continue
		}
		duplicate := false
		for _, prev := range seen {
			if os.SameFile(info, prev) {
				duplicate = true
				break
			}
		}
		if !duplicate {
			seen = append(seen, info)
			s.visit(abs, 0)
		}
	}
	items := s.result.Items
	sort.Slice(items, func(i, j int) bool {
		if items[i].Project.Root != items[j].Project.Root {
			return items[i].Project.Root < items[j].Project.Root
		}
		return items[i].Path < items[j].Path
	})
	measure(&s.result)
	return s.result
}
