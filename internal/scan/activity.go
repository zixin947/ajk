package scan

import (
	"context"
	"crypto/sha256"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/zixin947/ajk/internal/safety/check"
)

type activity struct {
	projectMarker bool
	visible       bool
	latest, work  time.Time
	bad           bool
	unavailable   bool
}

func (a *activity) add(t time.Time) {
	a.include(t, t)
}

func (a *activity) include(raw, work time.Time) {
	if raw.After(a.latest) {
		a.latest = raw
	}
	if work.After(a.work) {
		a.work = work
	}
}
func (a *activity) git(ctx context.Context, root string) {
	dir := filepath.Join(root, ".git")
	st, e := os.Lstat(dir)
	if os.IsNotExist(e) {
		return
	}
	if e != nil {
		a.bad = true
		return
	}
	if !st.IsDir() {
		if MainUnavailable(root) {
			a.bad = true
			a.unavailable = true
			return
		}
		dir, e = git(ctx, root, "rev-parse", "--absolute-git-dir")
		if e != nil {
			a.bad = true
			return
		}
	}
	for _, name := range []string{"index", "HEAD", "logs/HEAD"} {
		if f, e := os.Lstat(filepath.Join(dir, name)); e == nil && f.Mode().IsRegular() {
			a.add(f.ModTime())
		} else if !os.IsNotExist(e) {
			a.bad = true
		}
	}
}
func (s *scanner) activity() {
	items := s.result.Items
	for _, v := range items {
		if v.Kind == AgentSession && v.Project.Root != "" {
			a := s.times[v.Project.Root]
			a.add(v.LastActivity)
			s.times[v.Project.Root] = a
		}
	}
	// Fold each directory into its ancestors once, independent of the number of projects.
	totals := map[string]activity{}
	for dir, v := range s.times {
		if s.ctx.Err() != nil {
			return
		}
		if v.latest.IsZero() && !v.bad {
			continue
		}
		for d := dir; filepath.Dir(d) != d; d = filepath.Dir(d) {
			a := totals[d]
			a.include(v.latest, v.work)
			a.bad = a.bad || v.bad
			totals[d] = a
		}
	}
	cache := map[string]activity{}
	for j := range items {
		if s.ctx.Err() != nil {
			return
		}
		i := &items[j]
		if i.WorkspaceState != "" {
			continue
		}
		if !i.Kind.BuildLike() && i.Kind != Dependency && i.Kind != Worktree {
			continue
		}
		root := i.Project.Root
		for d := filepath.Dir(i.Path); d != filepath.Dir(d); d = filepath.Dir(d) {
			if _, e := os.Lstat(filepath.Join(d, ".git")); e == nil {
				root = d
				break
			}
			if d == root {
				break
			}
		}
		if i.Kind == Worktree {
			root = i.Path
		}
		i.ActivityRoot = root
		a, ok := cache[root]
		if !ok {
			a = totals[root]
			// Inherit only the container's own activity, never that of siblings.
			for d := filepath.Dir(root); len(s.sessionContainers) > 0 && d != filepath.Dir(d); d = filepath.Dir(d) {
				if s.sessionContainers[d] {
					parent := s.times[d]
					// A parent session still vetoes unattended selection. The
					// picker dates a registered checkout by its own work.
					if runtime.GOOS == "darwin" && root == i.LinkedRoot {
						a.include(parent.latest, time.Time{})
					} else {
						a.include(parent.latest, parent.work)
					}
					a.bad = a.bad || parent.bad
				}
			}
			a.bad = a.bad || !s.visited[root]
			a.git(s.ctx, root)
			if platformActivity != nil {
				platformActivity(s, root, &a)
			}
			cache[root] = a
		}
		if a.unavailable && i.Kind != Worktree && i.Protected == "" {
			i.Protected = "Git 状态未知"
			i.DefaultSelected = false
		}
		if !a.bad && !a.latest.IsZero() {
			i.ProjectActivity = a.latest.UTC().Format(time.RFC3339Nano)
		}
		if notice, block := i.Ownership(s.ctx); block != "" {
			i.Protected = block
			i.DefaultSelected = false
		} else if notice != "" {
			i.Restore = "none"
			i.Notice = notice
		}
		if i.Kind == Dependency {
			i.Restore, i.RestoreCommand, i.RestoreDir = restore(i.Path, root)
		}
		if runtime.GOOS == "darwin" && i.Kind != Worktree && i.ProjectActivity != "" {
			i.projectWork = a.work
			i.filterFinder = !a.latest.Equal(a.work) || !i.LastActivity.Equal(i.outputWork)
			if i.filterFinder || i.InteractiveOnly {
				i.interactiveIdle = true // the picker still applies age, recovery and protection checks
			}
		}
		if i.InteractiveOnly || i.ProjectActivity == "" || time.Since(a.latest) <= 7*24*time.Hour || time.Since(i.LastActivity) <= 7*24*time.Hour || i.Restore == "none" {
			i.DefaultSelected = false
		}
	}
	s.result.Recount()
}
func restoreFiles(path string) ([][2]string, map[string]string, bool) {
	locks := [][2]string{{"package-lock.json", "npm ci"}, {"npm-shrinkwrap.json", "npm ci"}, {"pnpm-lock.yaml", "pnpm install --frozen-lockfile"}, {"yarn.lock", "yarn install --frozen-lockfile"}, {"bun.lock", "bun install --frozen-lockfile"}, {"bun.lockb", "bun install --frozen-lockfile"}}
	manifests := map[string]string{"package.json": "npm install"}
	r, _ := lookupRule(filepath.Base(path))
	py := r.inside
	if py {
		locks = [][2]string{{"uv.lock", "uv sync"}, {"poetry.lock", "poetry install"}, {"pdm.lock", "pdm sync"}, {"Pipfile.lock", "pipenv sync"}}
		manifests = map[string]string{"pyproject.toml": "", "Pipfile": "pipenv install", "setup.py": "pip install .", "environment.yml": "conda env create -f environment.yml", "requirements.txt": "pip install -r requirements.txt"}
	}
	return locks, manifests, py
}
func restore(path, root string) (string, string, string) {
	locks, manifests, py := restoreFiles(path)
	state, cmd, base := "none", "", ""
	local := filepath.Dir(path)
	rel, err := filepath.Rel(root, local)
	if err != nil || !filepath.IsLocal(rel) {
		return "none", "", ""
	}
	// Check parents from the project down before looking up any manifests.
	dir := root
	for _, part := range strings.Split("."+string(filepath.Separator)+rel, string(filepath.Separator)) {
		dir = filepath.Join(dir, part)
		if f, err := os.Lstat(dir); err != nil || !f.IsDir() {
			return "none", "", ""
		}
	}
	if !py && packageManifest(local) == nil {
		return "none", "", ""
	}
	for d := local; contains(root, d); d = filepath.Dir(d) {
		for _, l := range locks {
			if f, e := os.Lstat(filepath.Join(d, l[0])); e == nil && f.Mode().IsRegular() {
				if d == local {
					return "locked", l[1], d
				}
				included, known := workspaceIncludes(d, local, l[0])
				if !known {
					return "none", "", ""
				}
				if included {
					return "locked", l[1], d
				}
			}
		}
		if state == "none" {
			entries, e := os.ReadDir(d)
			if e != nil {
				return "none", "", ""
			}
			for _, f := range entries {
				c, ok := manifests[f.Name()]
				req, _ := filepath.Match("requirements*.txt", f.Name())
				if f.Type().IsRegular() && (ok || py && req) {
					state, cmd, base = "listed", c, d
					break
				}
			}
		}
		if py || state == "none" || d == root || d == filepath.Dir(d) {
			break
		}
	}
	return state, cmd, base
}

// RecoveryProof binds a choice to the files used to decide how to reinstall.
// Empty means the evidence cannot be trusted.
func (i Item) RecoveryProof() string {
	proof, _ := i.RecoveryEvidence()
	return proof
}

// RecoveryEvidence also explains why an item cannot be offered for confirmation.
func (i Item) RecoveryEvidence() (string, string) {
	return i.recoveryEvidence(i.Path, sha256.New())
}

// RecoveryMatches always uses the original project and environment name.
// Only files inside a renamed dependency move with the staged directory.
func (i Item) RecoveryMatches(current string) bool {
	if i.Kind != Dependency {
		return true
	}
	proof, _ := i.recoveryEvidence(current, sha256.New())
	return i.RestoreProof != "" && proof == i.RestoreProof
}

func (i Item) recoveryEvidence(current string, h hash.Hash) (string, string) {
	state, cmd, base := restore(i.Path, i.ActivityRoot)
	if state != i.Restore || cmd != i.RestoreCommand || base != i.RestoreDir {
		return "", "无法核对恢复依据：清单或锁文件与扫描结果不一致"
	}
	// A manual choice may have no reinstall command. Still bind it to the
	// local evidence so a later change requires a new confirmation.
	if state == "none" {
		base = filepath.Dir(i.Path)
	}
	locks, names, py := restoreFiles(i.Path)
	for _, l := range locks {
		names[l[0]] = ""
	}
	folded := map[string]bool{}
	for name := range names {
		folded[strings.ToLower(name)] = true
	}
	// A directory timestamp can stay the same when a new lockfile appears.
	// Keep the sorted set of possible inputs, including lower-priority locks
	// that don't change the chosen restore command.
	inputs := func(dir string) ([]string, string) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, "无法核对恢复依据：目录不可读或范围异常"
		}
		var files []string
		for _, entry := range entries {
			n := entry.Name()
			low := strings.ToLower(n)
			req, _ := filepath.Match("requirements*.txt", low)
			if !folded[low] && !(py && req) {
				continue
			}
			info, err := entry.Info()
			if err != nil {
				return nil, "无法核对恢复依据：无法读取 " + n
			}
			if !info.Mode().IsRegular() {
				continue
			}
			if info.Size() > evidenceLimit {
				return nil, "无法核对恢复依据：" + n + " 超过 64 MiB"
			}
			files = append(files, n)
		}
		return files, ""
	}
	listed := map[string][]string{}
	var group evidenceGroup
	for dir := filepath.Dir(i.Path); ; dir = filepath.Dir(dir) {
		if !group.directory(dir) {
			return "", "无法核对恢复依据：上级目录不可读或已变化"
		}
		files, reason := inputs(dir)
		if reason != "" {
			return "", reason
		}
		listed[dir] = files
		for _, n := range files {
			path := filepath.Join(dir, n)
			if !group.hashFile(h, path, path) {
				return "", "无法核对恢复依据：" + n + " 不可读或读取期间发生变化"
			}
		}
		if dir == base {
			break
		}
		if dir == filepath.Dir(dir) {
			return "", "无法核对恢复依据：目录不可读或范围异常"
		}
	}
	if py && (!group.directory(current) || !group.hashFile(h, filepath.Join(current, "pyvenv.cfg"), filepath.Join(i.Path, "pyvenv.cfg"))) {
		return "", "无法核对恢复依据：pyvenv.cfg 不可读或已变化"
	}
	proof := fmt.Sprintf("%x", h.Sum(nil))
	if !group.unchanged() {
		return "", "无法核对恢复依据：文件或上级目录在读取期间发生变化"
	}
	for dir, before := range listed {
		after, reason := inputs(dir)
		if reason != "" {
			return "", reason
		}
		if !slices.Equal(before, after) {
			return "", "无法核对恢复依据：清单或锁文件在读取期间发生变化"
		}
	}
	return proof, ""
}

const evidenceLimit = 64 << 20

// Keep the identity from the opened handle, not a second lookup of its name.
type evidenceEntry struct {
	path string
	info os.FileInfo
}
type evidenceGroup []evidenceEntry

func (e evidenceEntry) matches(now os.FileInfo) bool {
	return e.info.Mode() == now.Mode() && e.info.Size() == now.Size() && e.info.ModTime().Equal(now.ModTime()) && os.SameFile(e.info, now)
}

func (g evidenceGroup) unchanged() bool {
	for _, entry := range g {
		now, err := os.Lstat(entry.path)
		if err != nil || !entry.matches(now) {
			return false
		}
	}
	return true
}

func (g *evidenceGroup) directory(path string) bool {
	st, err := os.Lstat(path)
	if err != nil || !st.IsDir() {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	info, err := f.Stat()
	if f.Close() != nil || err != nil || !info.IsDir() || !os.SameFile(st, info) {
		return false
	}
	*g = append(*g, evidenceEntry{path, info})
	return true
}

func (g *evidenceGroup) hashFile(h io.Writer, path, original string) bool {
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > evidenceLimit {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil {
		return false
	}
	entry := evidenceEntry{path, opened}
	if !entry.matches(st) {
		return false
	}
	fmt.Fprintf(h, "%q:%d:", original, opened.Size())
	n, err := io.Copy(h, io.LimitReader(f, evidenceLimit+1))
	if err != nil || n != opened.Size() {
		return false
	}
	after, err := f.Stat()
	if err != nil || !entry.matches(after) {
		return false
	}
	atPath, err := os.Lstat(path)
	if err != nil || !entry.matches(atPath) {
		return false
	}
	*g = append(*g, entry)
	return true
}

// ProjectUnchanged checks source files and Git activity at the last move.
// inspectTree checks the selected output itself. A directory timestamp
// produced by an earlier removal in this batch is not external activity.
func (i Item) ProjectUnchanged(ctx context.Context, afterRemoval map[string]time.Time) bool {
	root := i.ActivityRoot
	if root == "" {
		root = i.Project.Root
	}
	if !filepath.IsAbs(root) || root == filepath.Dir(root) || !contains(root, i.Path) || root == i.Path {
		return false
	}
	var a activity
	a.git(ctx, root)
	if a.bad || a.latest.After(i.ReviewedAt) {
		return false
	}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if d.IsDir() {
			if path != root {
				name := d.Name()
				if path == i.Path || name == ".git" || name == "vendor" || name == "Pods" || staged(name) || check.Synced(name) {
					return filepath.SkipDir
				}
				if _, output := lookupRule(name); output && !contains(path, i.Path) {
					return filepath.SkipDir
				}
			}
			info, e := d.Info()
			if e != nil || !info.ModTime().Equal(afterRemoval[path]) && i.sourceChanged(path, info) {
				return os.ErrInvalid
			}
			return localDirectory(path)
		}
		if path == root {
			return os.ErrInvalid
		}
		if d.Type().IsRegular() {
			f, e := d.Info()
			if e != nil || i.sourceChanged(path, f) {
				return os.ErrInvalid
			}
		}
		return nil
	})
	return err == nil
}

// Finder updates a folder and its metadata file in separate writes. Match
// only siblings, and never use this tolerance for regular project files.
func finderTime(dir, file time.Time) bool {
	return !dir.IsZero() && !file.IsZero() && dir.Sub(file).Abs() <= 3*time.Second
}

// finderDirectoryChange only applies to a reviewed interactive default.
// Callers must independently verify the directory's identity.
func (i *Item) finderDirectoryChange(path string, info os.FileInfo) bool {
	if runtime.GOOS != "darwin" || i.ReviewedAt.IsZero() || !info.IsDir() || !(i.Kind.BuildLike() || i.Kind == Dependency) {
		return false
	}
	if localDirectory(path) != nil {
		return false
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return false
	}
	at, matched := folderActivity(entries, info.ModTime(), i.ReviewedAt, true)
	return matched && !at.After(i.ReviewedAt)
}

// Always use live metadata during review, including after staging.
func (i Item) ChangedAfterReview(info os.FileInfo) bool {
	return !i.ReviewedAt.IsZero() && outputTime(info).After(i.ReviewedAt)
}

func (i *Item) sourceChanged(path string, info os.FileInfo) bool {
	if !info.ModTime().After(i.ReviewedAt) {
		return false
	}
	if runtime.GOOS == "darwin" && !i.ReviewedAt.IsZero() && (i.Kind.BuildLike() || i.Kind == Dependency) && finderFile(fs.FileInfoToDirEntry(info)) {
		return false
	}
	return !i.finderDirectoryChange(path, info)
}
