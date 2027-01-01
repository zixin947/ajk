package scan

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"github.com/zixin947/ajk/internal/appdir"
)

// ReviewProtection is the single-path form of Protected for one read-only
// review. Resolve the same whitelist junctions once per project, rather than
// walking them again for each candidate. Cleanup must call Protected afresh.
func ReviewProtection(p appdir.Protection, root string) func(string) bool {
	var paths []string
	if len(p.Projects) > 0 {
		root = canonical(root)
	}
	for i, list := range [][]string{p.Paths, p.Projects} {
		for _, path := range list {
			real := canonical(path)
			if i == 1 && strings.EqualFold(real, root) {
				return func(string) bool { return true }
			}
			paths = append(paths, strings.ToLower(path))
			if real != path {
				paths = append(paths, strings.ToLower(real))
			}
		}
	}
	return func(path string) bool {
		path = strings.ToLower(path)
		for _, saved := range paths {
			if contains(saved, path) || contains(path, saved) {
				return true
			}
		}
		return false
	}
}

// LocalProject excludes UNC paths, device paths and mapped network drives
// before any filesystem lookup. The caller must still validate the root.
func LocalProject(path string) bool {
	return filepath.IsAbs(path) && localDrive(path)
}

// ProjectEvidence walks only the selected project. Add the local agent
// records used by Behind without doing an inventory of every other project,
// personal directory and tool cache. These records must never be exported.
func ProjectEvidence(ctx context.Context, home string, c appdir.Config, root string) (Result, error) {
	s := newScanner()
	r := s.run(ctx, home, c, []string{root}, false, nil, nil, nil)
	if ctx.Err() != nil {
		return Result{}, ctx.Err()
	}
	if len(r.Found) != 1 || !r.ReadableRoot {
		return Result{}, errors.New("没有可读取的项目")
	}
	s.records(true)
	s.records(false)
	s.completeSessions()
	// Some agents only record project locations, not individual sessions.
	// Their presence still limits what the leftover rules may suggest.
	for _, p := range s.plugins {
		dirs, _ := s.sessionFolders(s.home, p)
		for _, dir := range dirs {
			if !LocalProject(dir) {
				continue
			}
			real, err := throughJunctions(dir)
			if err == nil && (contains(real, root) || contains(root, real)) {
				r.Found[0].Sources = addSource(r.Found[0].Sources, p.ID)
				break
			}
		}
	}
	r.Items, r.Warnings = s.result.Items, s.result.Warnings
	return r, ctx.Err()
}
