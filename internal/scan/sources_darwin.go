package scan

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/zixin947/ajk/internal/agent"
	"github.com/zixin947/ajk/internal/appdir"
)

var personal = []string{"Desktop", "Documents", "Downloads"}
var common = strings.Fields("repos repositories git workspaces work sites source coding playground development develop go/src IdeaProjects PycharmProjects WebstormProjects GolandProjects CLionProjects RustroverProjects PhpstormProjects RubymineProjects RiderProjects DataGripProjects AndroidStudioProjects StudioProjects")

type remembered struct {
	Path, Source string
	Seen         time.Time
}
type sources struct {
	Home    string
	old     map[string]bool
	skipped map[string]bool
	enabled bool
	memory  map[string]remembered
}

func init() {
	extraRoots = moreRoots
	skipSDK = sdk
}
func personalName(home, p string) string {
	rel, e := filepath.Rel(home, p)
	if e != nil {
		return ""
	}
	first, _, _ := strings.Cut(rel, "/")
	for _, n := range personal {
		if strings.EqualFold(n, first) {
			return n
		}
	}
	return ""
}
func sdk(d string) bool {
	switch strings.ToLower(filepath.Base(d)) {
	case "flutter":
		return marker(d, "bin/flutter") && marker(d, "packages/flutter/pubspec.yaml")
	case "google-cloud-sdk":
		return marker(d, "bin/gcloud")
	case "emsdk":
		return marker(d, "emsdk.py")
	case "depot_tools":
		return marker(d, "gclient")
	case "vcpkg":
		return marker(d, ".vcpkg-root", "bootstrap-vcpkg.sh")
	}
	return false
}
func software(d string) bool {
	f, e := os.Lstat(filepath.Join(d, "conda-meta"))
	return e == nil && f.IsDir() || sdk(d) || marker(d, "bin/flutter") && marker(d, "packages/flutter/pubspec.yaml")
}
func limited(d string, n int) []os.DirEntry {
	f, e := os.Open(d)
	if e != nil {
		return nil
	}
	defer f.Close()
	list, _ := f.ReadDir(n)
	return list
}
func directory(e os.DirEntry) bool {
	n := e.Name()
	_, artifact := lookupRule(n)
	return e.IsDir() && !strings.HasPrefix(n, ".") && !artifact && !excluded(n) && !slices.Contains([]string{"library", "desktop", "documents", "downloads", "movies", "music", "pictures", "public", "applications", "vendor", "pods", "coverage", "test-results", "playwright-report"}, strings.ToLower(n))
}
func evidenceDir(d string, nested bool) bool {
	if software(d) {
		return false
	}
	entries := limited(d, 300)
	for _, e := range entries {
		n := e.Name()
		if n == ".git" && (e.IsDir() || e.Type().IsRegular()) {
			return true
		}
		if !e.Type().IsRegular() {
			continue
		}
		switch n {
		case "package.json", "Cargo.toml", "pyproject.toml", "setup.py", "requirements.txt", "pom.xml", "build.gradle", "build.gradle.kts", "pubspec.yaml", "Package.swift", "go.mod":
			return true
		}
		if strings.HasSuffix(n, ".sln") || strings.HasSuffix(n, ".csproj") {
			return true
		}
	}
	if nested {
		for _, e := range entries {
			if directory(e) && evidenceDir(filepath.Join(d, e.Name()), false) {
				return true
			}
		}
	}
	return false
}
func (s *sources) allowed(p string) bool {
	if !filepath.IsAbs(p) || p == s.Home || !contains(s.Home, p) || excluded(p) {
		return false
	}
	if !s.enabled && personalName(s.Home, p) != "" {
		s.skipped[p] = true
		return false
	}
	rel, _ := filepath.Rel(s.Home, p)
	dir := s.Home
	for _, part := range strings.Split(rel, "/") {
		if strings.HasPrefix(part, ".") || strings.EqualFold(part, "Library") {
			return false
		}
		dir = filepath.Join(dir, part)
		f, e := os.Lstat(dir)
		if e != nil || !f.IsDir() || software(dir) {
			return false
		}
	}
	return true
}
func moreRoots(s *scanner, home string, c appdir.Config, candidates map[string][]string, add func(string, string, bool)) {
	home, _ = filepath.EvalSymlinks(home)
	x := &sources{home, map[string]bool{}, map[string]bool{}, c.Preferences.PersonalFolders, map[string]remembered{}}
	for p := range candidates {
		x.old[p] = true
	}
	now := time.Now().UTC()
	for p, ids := range s.projects {
		for _, id := range ids {
			x.memory[p+"\x00"+id] = remembered{p, id, now}
		}
	}
	paths, err := appdir.Resolve()
	if err == nil {
		var prior []remembered
		if b, e := os.ReadFile(filepath.Join(paths.State, "projects.json")); e == nil && json.Unmarshal(b, &prior) == nil && len(prior) <= 4096 {
			for _, r := range prior {
				k := r.Path + "\x00" + r.Source
				if _, ok := x.memory[k]; ok || !contains(home, r.Path) || !filepath.IsAbs(r.Path) {
					continue
				}
				editor := strings.HasPrefix(r.Source, "editor:")
				active := editor || slices.ContainsFunc(s.plugins, func(p agent.Plugin) bool { return p.ID == r.Source })
				if !active || !x.enabled && personalName(home, r.Path) != "" {
					if active {
						x.skipped[r.Path] = true
					}
					x.memory[k] = r
					continue
				}
				if !x.allowed(r.Path) {
					if now.Sub(r.Seen) < 180*24*time.Hour {
						x.memory[k] = r
					}
					continue
				}
				x.memory[k] = r
				if editor && !evidenceDir(r.Path, false) {
					continue
				}
				add(r.Path, "以前见过", false)
				if !editor && candidates[Spelled(r.Path)] != nil {
					s.projects[Spelled(r.Path)] = addSource(s.projects[Spelled(r.Path)], r.Source)
				}
			}
		}
	}
	for _, n := range common {
		d := filepath.Join(home, n)
		if x.allowed(d) {
			add(d, "家目录", false)
		}
	}
	for _, entry := range limited(home, 500) {
		if s.ctx.Err() != nil {
			return
		}
		if !directory(entry) {
			continue
		}
		d := filepath.Join(home, entry.Name())
		if candidates[d] == nil && evidenceDir(d, true) {
			add(d, "家目录", false)
		}
	}
	if x.enabled {
		for _, name := range personal {
			d := filepath.Join(home, name)
			if f, e := os.Lstat(d); e == nil && !f.IsDir() {
				continue
			}
			f, e := os.Open(d)
			if e == nil {
				_, e = f.ReadDir(1)
				f.Close()
			}
			if errors.Is(e, os.ErrPermission) {
				s.result.Denied = append(s.result.Denied, name)
				s.result.Unread = append(s.result.Unread, d)
				continue
			}
			if e == nil || e == io.EOF {
				add(d, "桌面、文稿和下载", false)
			}
		}
	}
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	x.editors(ctx, s, func(dir, label string) {
		if !x.allowed(dir) || !evidenceDir(dir, false) {
			return
		}
		add(dir, label, false)
		if candidates[Spelled(dir)] != nil {
			id := "editor:" + label
			x.memory[dir+"\x00"+id] = remembered{dir, id, now}
		}
	})
	for path := range x.skipped {
		for root := range candidates {
			if contains(root, path) {
				delete(x.skipped, path)
				break
			}
		}
	}
	s.result.Skipped = len(x.skipped)
	s.newSource = func(path string) bool {
		for d := path; filepath.Dir(d) != d; d = filepath.Dir(d) {
			if x.old[d] {
				return false
			}
		}
		return true
	}
	s.result.finishSources = func(r *Result) {
		for j := range r.Items {
			i := &r.Items[j]
			if i.Kind != Worktree && !i.Kind.BuildLike() && i.Kind != Dependency {
				continue
			}
			if s.newSource(i.Path) && i.Agent == "" && len(i.Project.Agents) == 0 {
				i.NoRecord = true
				i.DefaultSelected = false
			}
		}
		r.Recount()
	}
	if err == nil {
		s.result.persist = func() {
			list := make([]remembered, 0, len(x.memory))
			for _, row := range x.memory {
				list = append(list, row)
			}
			slices.SortFunc(list, func(a, b remembered) int { return b.Seen.Compare(a.Seen) })
			atomicState(paths.State, "projects.json", list[:min(len(list), 4096)])
		}
	}
}
func atomicState(dir, name string, v any) {
	if os.MkdirAll(dir, 0700) != nil {
		return
	}
	f, e := os.CreateTemp(dir, ".record-*")
	if e != nil {
		return
	}
	defer os.Remove(f.Name())
	e = json.NewEncoder(f).Encode(v)
	if e == nil {
		e = f.Sync()
	}
	if f.Close() == nil && e == nil {
		os.Rename(f.Name(), filepath.Join(dir, name))
	}
}
func localURL(raw string) string {
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "file" || u.Host != "" && u.Host != "localhost" || u.User != nil || !filepath.IsAbs(u.Path) {
		return ""
	}
	return filepath.Clean(u.Path)
}
func editorMetadata(path string, dst any) bool {
	f, e := os.Lstat(path)
	if e != nil || !f.Mode().IsRegular() || f.Size() > 1<<20 {
		return false
	}
	b, e := os.ReadFile(path)
	return e == nil && json.Unmarshal(b, dst) == nil
}
func (x *sources) editors(ctx context.Context, s *scanner, visit func(string, string)) {
	base := filepath.Join(x.Home, "Library/Application Support")
	bad := false
	defer func() {
		if bad {
			s.warn(errors.New("部分编辑器记录格式无法识别"))
		}
	}()
	for _, app := range []string{"Code", "Code - Insiders", "VSCodium", "Cursor", "Windsurf", "Trae", "Trae CN", "Kiro", "Antigravity"} {
		root := filepath.Join(base, app, "User/workspaceStorage")
		if ctx.Err() != nil || !realDir(root) {
			continue
		}
		label := strings.Replace(app, "Code", "VS Code", 1)
		left := 2048
		for _, sub := range limited(root, 2048) {
			if ctx.Err() != nil || left <= 0 {
				break
			}
			if !sub.IsDir() {
				continue
			}
			var meta struct{ Folder, Workspace string }
			path := filepath.Join(root, sub.Name(), "workspace.json")
			if !editorMetadata(path, &meta) {
				if _, e := os.Lstat(path); e == nil {
					bad = true
				}
				continue
			}
			if meta.Folder != "" {
				if d := localURL(meta.Folder); d != "" {
					visit(d, label)
					left--
				}
				continue
			}
			file := localURL(meta.Workspace)
			if file == "" || !x.allowed(filepath.Dir(file)) || !strings.HasSuffix(file, ".code-workspace") {
				continue
			}
			var ws struct{ Folders []struct{ Path, URI string } }
			if !editorMetadata(file, &ws) {
				bad = true
				continue
			}
			for _, entry := range ws.Folders {
				if left <= 0 || ctx.Err() != nil {
					break
				}
				p := entry.Path
				if p == "" {
					p = localURL(entry.URI)
					if p == "" {
						continue
					}
				} else if !filepath.IsAbs(p) {
					p = filepath.Join(filepath.Dir(file), p)
				}
				visit(filepath.Clean(p), label)
				left--
			}
		}
	}
	for _, app := range []string{"JetBrains", "Google"} {
		root := filepath.Join(base, app)
		if ctx.Err() != nil || !realDir(root) {
			continue
		}
		left := 2048
		for _, sub := range limited(root, 2048) {
			if ctx.Err() != nil || left <= 0 {
				break
			}
			if !sub.IsDir() || app == "Google" && !strings.HasPrefix(sub.Name(), "AndroidStudio") {
				continue
			}
			dir := filepath.Join(root, sub.Name(), "options")
			if !realDir(dir) {
				continue
			}
			file := filepath.Join(dir, "recentProjects.xml")
			if !marker(dir, "recentProjects.xml") {
				continue
			}
			f, e := os.Open(file)
			if e != nil {
				continue
			}
			decoder := xml.NewDecoder(io.LimitReader(f, 1<<20))
			for left > 0 && ctx.Err() == nil {
				token, e := decoder.Token()
				if e != nil {
					if e != io.EOF {
						bad = true
					}
					break
				}
				start, ok := token.(xml.StartElement)
				if !ok {
					continue
				}
				for _, a := range start.Attr {
					if a.Name.Local != "key" && a.Name.Local != "value" {
						continue
					}
					p := strings.ReplaceAll(a.Value, "$USER_HOME$", x.Home)
					if !filepath.IsAbs(p) {
						continue
					}
					label := app
					if app == "Google" {
						label = "Android Studio"
					}
					visit(filepath.Clean(p), label)
					left--
				}
			}
			f.Close()
		}
	}
}
