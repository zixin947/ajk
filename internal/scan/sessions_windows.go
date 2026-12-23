package scan

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/zixin947/ajk/internal/agent"
	"github.com/zixin947/ajk/internal/crew"
)

const (
	sessionTime = 3 * time.Second
	// A resumed session starts with titles, modes and file snapshots.
	sessionLines = 64
)

// sessionFolders lists where the sessions of an agent ran. The shared
// discovery reads the recent plain ones. Codex packs and archives older ones,
// and on Windows these say as much about where the projects are. The sessions
// come with it.
func (s *scanner) sessionFolders(home string, p agent.Plugin) ([]string, []ran) {
	if s.ctx.Err() != nil {
		return nil, nil
	}
	var folders []string
	var all []ran
	if worked := agent.WorkedBy(p.ID); worked != nil {
		ctx, cancel := context.WithTimeout(s.ctx, sessionTime)
		places, err := worked(ctx, home)
		cancel()
		if err != nil {
			s.warn(fmt.Errorf("%s: 部分会话无法读取，可能漏掉项目：%w", p.ID, err))
		}
		for dir, used := range places {
			folders = append(folders, dir)
			all = append(all, ran{agent: p.ID, cwd: dir, used: used})
		}
	} else if p.ProjectRoots != nil {
		ctx, cancel := context.WithTimeout(s.ctx, sessionTime)
		paths, err := p.ProjectRoots(ctx, home)
		cancel()
		if err != nil {
			s.warn(fmt.Errorf("%s: %w", p.ID, err))
		}
		folders = paths
	}
	type session struct {
		path   string
		record agent.Record
	}
	var sessions []session
	for _, r := range p.Records {
		if r.Cwd == nil {
			continue
		}
		root := filepath.Join(home, r.Dir)
		if !realDir(root) {
			continue
		}
		pattern := regexp.MustCompile(r.Pattern)
		// What cannot be read here is reported when the sessions are listed.
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if s.ctx.Err() != nil {
				return fs.SkipAll
			}
			if err != nil || !d.Type().IsRegular() || deniedRecord.MatchString(d.Name()) {
				return nil
			}
			if rel, err := filepath.Rel(root, path); err == nil && pattern.MatchString(filepath.ToSlash(rel)) {
				sessions = append(sessions, session{path, r})
			}
			return nil
		})
	}
	// Codex names start with the date. The latest are read first.
	slices.Reverse(sessions)
	found := make([]string, len(sessions))
	end := time.Now().Add(sessionTime)
	var late atomic.Int64
	crew.Each(len(sessions), func(n int) {
		if s.ctx.Err() != nil {
			return
		}
		if time.Now().After(end) {
			late.Add(1)
			return
		}
		found[n] = sessionFolder(sessions[n].path, sessions[n].record)
	})
	if n := late.Load(); n > 0 {
		s.warn(fmt.Errorf("%s: 还有 %d 个会话没有读取，可能漏掉较早的项目", p.ID, n))
	}
	for n, folder := range found {
		if folder != "" {
			folders = append(folders, folder)
			all = append(all, ran{path: sessions[n].path, agent: p.ID, cwd: folder})
		}
	}
	slices.Sort(folders)
	return slices.Compact(folders), all
}

// sessionFolder is recordProject for sessions that name their folder late.
func sessionFolder(path string, r agent.Record) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	reader, done, err := RecordReader(f)
	if err != nil {
		return ""
	}
	defer done()
	if strings.HasSuffix(path, ".json") {
		// One document, which may span lines.
		b, err := io.ReadAll(io.LimitReader(reader, 1<<20))
		if err != nil {
			return ""
		}
		if cwd, err := r.Cwd(b); err == nil && filepath.IsAbs(cwd) {
			return filepath.Clean(cwd)
		}
		return ""
	}
	lines := bufio.NewScanner(io.LimitReader(reader, 1<<20))
	lines.Buffer(nil, 1<<20)
	for n := 0; n < sessionLines && lines.Scan(); n++ {
		if cwd, err := r.Cwd(lines.Bytes()); err == nil && filepath.IsAbs(cwd) {
			return filepath.Clean(cwd)
		}
	}
	return ""
}

// completeSessions gives each session the real folder of its project. Agents
// record the folder as it was opened, through a junction or in another case,
// and activity is kept by the real path.
func (s *scanner) completeSessions() {
	type source struct {
		root    string
		pattern *regexp.Regexp
		record  agent.Record
	}
	sources := map[string][]source{}
	for _, p := range s.plugins {
		for _, r := range p.Records {
			if r.Cwd != nil {
				sources[p.ID] = append(sources[p.ID], source{filepath.Join(s.home, r.Dir), regexp.MustCompile(r.Pattern), r})
			}
		}
	}
	real := map[string]string{}
	for n := range s.result.Items {
		i := &s.result.Items[n]
		if s.ctx.Err() != nil {
			return
		}
		if i.Kind != AgentSession {
			continue
		}
		folder := i.Project.Root
		// Some files of an agent only count for their size.
		for _, r := range sources[i.Agent] {
			if folder != "" {
				break
			}
			if rel, err := filepath.Rel(r.root, i.Path); err == nil && r.pattern.MatchString(filepath.ToSlash(rel)) {
				folder = sessionFolder(i.Path, r.record)
			}
		}
		if folder == "" {
			continue
		}
		path, ok := real[folder]
		if !ok {
			path = folder
			if localDrive(folder) {
				if p, err := throughJunctions(folder); err == nil {
					path = p
				}
			}
			real[folder] = path
		}
		i.Project.Root, i.Project.Name = path, filepath.Base(path)
	}
}

// lastWritten says when a session was last written to. An agent may keep what was
// said apart from what it says about the session, and write that only once.
func lastWritten(path string) time.Time {
	latest := time.Time{}
	add := func(info fs.FileInfo, err error) {
		if err == nil && info.Mode().IsRegular() && info.ModTime().After(latest) {
			latest = info.ModTime()
		}
	}
	add(os.Lstat(path))
	name, ok := strings.CutSuffix(filepath.Base(path), ".json")
	if !ok {
		return latest
	}
	// Either the folder is that of the session, or the files share its name.
	own := slices.Contains([]string{"meta", "session", "state", "summary"}, name)
	entries, _ := os.ReadDir(filepath.Dir(path))
	for _, e := range entries {
		if own || strings.HasPrefix(e.Name(), name+".") {
			add(e.Info())
		}
	}
	return latest
}
