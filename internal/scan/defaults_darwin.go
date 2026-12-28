package scan

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/crew"
)

type activityReport struct {
	seen map[string]time.Time
	err  error
}

// Run after grouping and discovery. New activity cannot contribute a project,
// an agent attribution, a remembered path, or a positive selection.
func macDefaults(s *scanner, c appdir.Config, discover, explicit bool, jobs *crew.Crew) func() {
	anyProduct := false
	for _, i := range s.result.Items {
		if i.Kind.BuildLike() || i.Kind == Dependency {
			anyProduct = true
			break
		}
	}
	if !anyProduct {
		return nil
	}

	remembered := map[string]bool{}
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
						remembered[row.Path] = true
					}
				}
			}
		}
	}
	reports := make([]activityReport, len(s.plugins))
	for j, p := range s.plugins {
		if !discover || p.Activity == nil {
			continue
		}
		jobs.Add(func() {
			ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
			defer cancel()
			seen, err := p.Activity(ctx, home)
			if err == nil {
				err = ctx.Err()
			}
			reports[j] = activityReport{seen, err}
		})
	}
	return func() { s.restrictDefaults(remembered, discover, reports) }
}

func (s *scanner) restrictDefaults(remembered map[string]bool, discover bool, reports []activityReport) {
	// Apply only after the normal activity and eligibility checks. In
	// particular, an old database timestamp cannot fill in missing evidence.
	defer s.result.Recount()
	roots := map[string][]*Item{}
	for j := range s.result.Items {
		i := &s.result.Items[j]
		if !i.Kind.BuildLike() && i.Kind != Dependency {
			continue
		}
		if !discover || i.Agent == "" && len(i.Project.Agents) == 0 && !remembered[i.Project.Root] {
			i.NoRecord = true
			i.DefaultSelected = false
		}
		if discover && i.ActivityRoot != "" {
			k := strings.ToLower(i.ActivityRoot)
			roots[k] = append(roots[k], i)
		}
	}
	if len(roots) == 0 {
		return
	}
	// Match only existing project roots. No stat or directory walks on paths
	// supplied by a session. A container session can veto its children too.
	containers := map[string][]*Item{}
	for _, items := range roots {
		for d := filepath.Dir(items[0].ActivityRoot); len(s.sessionContainers) > 0 && filepath.Dir(d) != d; d = filepath.Dir(d) {
			if s.sessionContainers[d] {
				k := strings.ToLower(d)
				containers[k] = append(containers[k], items...)
			}
		}
	}
	for j, report := range reports {
		if report.err != nil {
			// Unattributable truncation cannot prove any candidate idle.
			s.warn(fmt.Errorf("%s 项目活动读取不完整，未自动勾选", s.plugins[j].ID))
			for _, items := range roots {
				veto(items, time.Time{})
			}
			return
		}
		for path, at := range report.seen {
			path = strings.ToLower(filepath.Clean(path))
			veto(containers[path], at)
			for d := path; filepath.Dir(d) != d; d = filepath.Dir(d) {
				veto(roots[d], at)
			}
		}
	}
}

// Unknown is sticky. Later evidence can only move an existing activity time
// forward, including when automatic cleanup has a longer idle threshold.
func veto(items []*Item, at time.Time) {
	for _, i := range items {
		if at.IsZero() {
			i.ProjectActivity = ""
			i.DefaultSelected = false
			continue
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
