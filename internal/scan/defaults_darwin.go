package scan

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/crew"
	"github.com/zixin947/ajk/internal/sqlite"
)

type activityReport struct {
	seen map[string]time.Time
	err  error
}

// Run after grouping and discovery. History can substantiate use of an
// existing project, but cannot add roots, attributions or memory entries.
func macDefaults(s *scanner, c appdir.Config, discover, explicit bool, jobs *crew.Crew) func() {
	anyProduct := false
	for _, i := range s.result.Items {
		if i.Kind.BuildLike() || i.Kind == Dependency || i.Kind == Worktree {
			anyProduct = true
			break
		}
	}
	if !anyProduct {
		return nil
	}

	remembered := map[string][]string{}
	home, e := filepath.EvalSymlinks(s.home)
	if e != nil {
		discover = false
	}
	if explicit && discover {
		// Explicit roots bypass moreRoots. Consult the same history, without adding
		// anything to the walk or trusting an editor as evidence of agent use.
		if paths, err := appdir.Resolve(); err == nil {
			x := sources{Home: home, enabled: c.Preferences.PersonalFolders, skipped: map[string]bool{}}
			for _, row := range priorProjects(paths) {
				if !s.visited[row.Path] || !x.allowed(row.Path) {
					continue
				}
				for _, p := range s.plugins {
					if p.ID == row.Source {
						remembered[row.Path] = addSource(remembered[row.Path], row.Source)
					}
				}
			}
		}
	}
	reports := make([]activityReport, len(s.plugins))
	for j, p := range s.plugins {
		read := p.Activity
		if p.ID == "claudecode" {
			read = claudeHistory
		}
		if !discover || read == nil {
			continue
		}
		jobs.Add(func() {
			ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
			defer cancel()
			seen, err := read(ctx, home)
			if err == nil {
				err = ctx.Err()
			}
			reports[j] = activityReport{seen, err}
		})
	}
	return func() {
		s.restrictDefaults(remembered, discover, reports, sources{Home: home, enabled: c.Preferences.PersonalFolders})
	}
}

func (s *scanner) restrictDefaults(remembered map[string][]string, discover bool, reports []activityReport, scope sources) {
	// Apply only after the normal activity and eligibility checks. In
	// particular, an old database timestamp cannot fill in missing evidence.
	defer s.result.Recount()
	var history map[string]time.Time
	for j, report := range reports {
		if s.plugins[j].ID == "claudecode" && report.err == nil {
			history = report.seen
		}
	}
	roots := map[string][]*Item{}
	for j := range s.result.Items {
		i := &s.result.Items[j]
		if !i.Kind.BuildLike() && i.Kind != Dependency && i.Kind != Worktree {
			continue
		}
		if !discover || i.Agent == "" && len(i.Project.Agents) == 0 && len(remembered[i.Project.Root]) == 0 && history[i.ActivityRoot].IsZero() {
			i.markNoRecord(discover, time.Now())
		}
		if discover && i.LinkedRoot != "" && i.ActivityRoot == i.LinkedRoot && i.Kind != Worktree && i.NoRecord {
			i.interactiveIdle = true
			i.InteractiveOnly = true
		}
		if i.Kind == Worktree && i.LinkedRoot == "" {
			continue
		}
		if discover && i.ActivityRoot != "" {
			k := strings.ToLower(i.ActivityRoot)
			roots[k] = append(roots[k], i)
		}
	}
	if len(roots) == 0 {
		return
	}
	// A container session can veto only its own children. An alias may
	// veto a scanned project, never grant evidence or extend discovery.
	containers := map[string][]*Item{}
	for _, items := range roots {
		for d := filepath.Dir(items[0].ActivityRoot); len(s.sessionContainers) > 0 && filepath.Dir(d) != d; d = filepath.Dir(d) {
			if s.sessionContainers[d] {
				k := strings.ToLower(d)
				for _, item := range items {
					if item.LinkedRoot != "" && item.LinkedRoot == item.ActivityRoot && item.Kind != Worktree {
						// Keep container vetoes in unattended scans. A separate
						// copy of the local time survives into the picker.
						item.filterFinder = true
						item.interactiveIdle = true
					}
					containers[k] = append(containers[k], item)
				}
			}
		}
	}
	aliases := activityAliases{home: s.home, scope: scope, roots: roots, containers: containers}
	for j, report := range reports {
		limited := errors.Is(report.err, sqlite.ErrLimit)
		if errors.Is(report.err, sqlite.ErrRecentWAL) && (limited || errors.Is(report.err, sqlite.ErrSchema)) {
			// Never extend automated selection when an older scan would veto a
			// truncated database or an unreadable schema.
			for _, items := range roots {
				for _, i := range items {
					i.InteractiveOnly = true
					if i.DefaultSelected {
						i.interactiveIdle = true
						i.DefaultSelected = false
					}
				}
			}
		}
		if limited {
			id := s.plugins[j].ID
			s.warn(fmt.Errorf("%s 只核对了最近 2048 个工作目录", id))
			for _, items := range roots {
				for _, i := range items {
					if i.Agent == id || slices.Contains(i.Project.Agents, id) || slices.Contains(remembered[i.Project.Root], id) {
						if i.DefaultSelected {
							i.interactiveIdle = true
							i.DefaultSelected = false
						}
						i.InteractiveOnly = true
					}
				}
			}
		}
		if report.err != nil && !limited {
			id := s.plugins[j].ID
			all := errors.Is(report.err, sqlite.ErrRecentWAL) && !errors.Is(report.err, sqlite.ErrSchema)
			if all {
				s.warn(fmt.Errorf("%s 近期的 SQLite WAL 无法读取，无法确认哪些项目用过，所有项目均不自动勾选", id))
			} else if errors.Is(report.err, sqlite.ErrSchema) {
				s.warn(fmt.Errorf("%s 数据库格式无法识别，相关项目不自动勾选", id))
			} else {
				s.warn(fmt.Errorf("%s 项目活动读取不完整，相关项目不自动勾选", id))
			}
			for _, items := range roots {
				for _, i := range items {
					if all || i.Agent == id || slices.Contains(i.Project.Agents, id) || slices.Contains(remembered[i.Project.Root], id) {
						veto([]*Item{i}, time.Time{})
					}
				}
			}
		}
		for path, at := range report.seen {
			if report.err != nil && !limited {
				at = time.Time{}
			}
			raw := filepath.Clean(path)
			path = strings.ToLower(raw)
			vetoContainer(containers[path], at)
			for d := path; filepath.Dir(d) != d; d = filepath.Dir(d) {
				veto(roots[d], at)
			}
			// A link below one project can point into another. Preserve the
			// lexical veto and also protect the physical destination.
			if len(roots[path]) == 0 && len(containers[path]) == 0 && !s.visited[raw] && s.ctx.Err() == nil {
				aliases.veto(raw, at)
			}
		}
	}
}

// Unknown is sticky. Later evidence can only move an existing activity time
// forward, including when automatic cleanup has a longer idle threshold.
func veto(items []*Item, at time.Time) {
	for _, i := range items {
		if at.IsZero() {
			i.interactiveIdle = false
			i.ProjectActivity = ""
			i.DefaultSelected = false
			continue
		}
		if i.filterFinder && !i.projectWork.IsZero() && at.After(i.projectWork) {
			i.projectWork = at
		}
		if prev, err := time.Parse(time.RFC3339Nano, i.ProjectActivity); err == nil && at.After(prev) {
			i.ProjectActivity = at.UTC().Format(time.RFC3339Nano)
			if time.Since(at) <= 7*24*time.Hour {
				i.DefaultSelected = false
			}
		}
	}
}

func priorProjects(paths appdir.Paths) []remembered {
	var prior []remembered
	if b, e := os.ReadFile(filepath.Join(paths.State, "projects.json")); e == nil && json.Unmarshal(b, &prior) == nil && len(prior) <= 4096 {
		return prior
	}
	return nil
}

func (i *Item) markNoRecord(discover bool, now time.Time) {
	i.interactiveIdle = discover && (i.DefaultSelected || i.interactiveIdle) && i.Kind != Worktree && oldLocalProject(*i, now)
	i.NoRecord = true
	i.DefaultSelected = false
}

// APFS can backdate both mtime and birthtime when an archive is extracted
// or a project copied with preserved timestamps. Check metadata changes too,
// only for the 30-day interactive fallback without an agent record.
func oldLocalProject(i Item, now time.Time) bool {
	cutoff := now.Add(-30 * 24 * time.Hour)
	old, hasFiles := false, false
	entries, err := os.ReadDir(i.ActivityRoot)
	if err != nil {
		return false
	}
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			return false
		}
		if !info.Mode().IsRegular() || finderFile(e) {
			continue
		}
		hasFiles = true
		s := info.Sys().(*syscall.Stat_t)
		if s.Ctimespec.Sec > 0 && !time.Unix(s.Ctimespec.Sec, s.Ctimespec.Nsec).After(cutoff) {
			old = true
		}
	}
	if hasFiles {
		return old
	}
	// With no root file to date the project, check this target alone.
	info, err := os.Lstat(i.Path)
	if err != nil || !info.IsDir() {
		return false
	}
	s := info.Sys().(*syscall.Stat_t)
	return oldDirectory(s.Birthtimespec, s.Ctimespec, cutoff)
}

func oldDirectory(birth, change syscall.Timespec, cutoff time.Time) bool {
	return birth.Sec > 0 && change.Sec > 0 &&
		time.Unix(birth.Sec, birth.Nsec).Before(cutoff) &&
		time.Unix(change.Sec, change.Nsec).Before(cutoff)
}

// Finder may rewrite its file long after creating it. The same timestamp
// must explain the directory change and, when applicable, pass review.
func finderWrite(dir time.Time, file os.FileInfo, reviewed time.Time) bool {
	matches := func(at time.Time) bool {
		return finderTime(dir, at) && (!dir.After(reviewed) || at.After(reviewed))
	}
	if matches(file.ModTime()) {
		return true
	}
	st, ok := file.Sys().(*syscall.Stat_t)
	if !ok || st == nil || st.Birthtimespec.Sec <= 0 {
		return false
	}
	return matches(time.Unix(st.Birthtimespec.Sec, st.Birthtimespec.Nsec))
}

func changeTime(info os.FileInfo) time.Time {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || st == nil || st.Ctimespec.Sec <= 0 {
		return time.Now()
	}
	return time.Unix(st.Ctimespec.Sec, st.Ctimespec.Nsec)
}

func outputTime(info os.FileInfo) time.Time {
	if !info.IsDir() {
		st, _ := info.Sys().(*syscall.Stat_t)
		if !info.Mode().IsRegular() || st != nil && st.Nlink > 1 || finderFile(fs.FileInfoToDirEntry(info)) {
			return info.ModTime()
		}
	}
	if at := changeTime(info); at.After(info.ModTime()) {
		return at
	}
	return info.ModTime()
}

func folderActivity(entries []os.DirEntry, dir, reviewed time.Time, source bool) (time.Time, bool) {
	var newest time.Time
	matched := false
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			return time.Now(), false
		}
		changed := changeTime(info)
		if finderFile(e) {
			matched = matched || finderWrite(dir, info, reviewed) || !source && finderTime(dir, changed)
			continue
		}
		if source && info.IsDir() && finderTime(changed, info.ModTime()) {
			continue
		}
		if changed.After(newest) {
			newest = changed
		}
	}
	if matched {
		return newest, true
	}
	return dir, false
}

func vetoContainer(items []*Item, at time.Time) {
	for _, i := range items {
		local := i.projectWork
		veto([]*Item{i}, at)
		if i.LinkedRoot != "" && i.LinkedRoot == i.ActivityRoot {
			i.projectWork = local
		}
	}
}
