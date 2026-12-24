package scan

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type activity struct {
	visible bool
	latest  time.Time
	bad     bool
}

func (a *activity) add(t time.Time) {
	if t.After(a.latest) {
		a.latest = t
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
			a.add(v.latest)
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
					a.add(parent.latest)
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
		if i.ProjectActivity == "" || time.Since(a.latest) <= 7*24*time.Hour || time.Since(i.LastActivity) <= 7*24*time.Hour || i.Restore == "none" {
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
	return i.recoveryEvidence(i.Path)
}

// RecoveryMatches always uses the original project and environment name.
// Only files inside a renamed dependency move with the staged directory.
func (i Item) RecoveryMatches(current string) bool {
	if i.Kind != Dependency {
		return true
	}
	proof, _ := i.recoveryEvidence(current)
	return i.RestoreProof != "" && proof == i.RestoreProof
}

func (i Item) recoveryEvidence(current string) (string, string) {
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
	h := sha256.New()
	for dir := filepath.Dir(i.Path); ; dir = filepath.Dir(dir) {
		entries, e := os.ReadDir(dir)
		if e != nil {
			return "", "无法核对恢复依据：目录不可读或范围异常"
		}
		for _, entry := range entries {
			n := entry.Name()
			known := folded[strings.ToLower(n)]
			req, _ := filepath.Match("requirements*.txt", strings.ToLower(n))
			if !known && !(py && req) {
				continue
			}
			info, err := entry.Info()
			if err != nil {
				return "", "无法核对恢复依据：无法读取 " + n
			}
			if !info.Mode().IsRegular() {
				continue
			}
			if info.Size() > evidenceLimit {
				return "", "无法核对恢复依据：" + n + " 超过 64 MiB"
			}
			path := filepath.Join(dir, n)
			if !hashEvidence(h, path, path) {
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
	if py && !hashEvidence(h, filepath.Join(current, "pyvenv.cfg"), filepath.Join(i.Path, "pyvenv.cfg")) {
		return "", "无法核对恢复依据：pyvenv.cfg 不可读或已变化"
	}
	return fmt.Sprintf("%x", h.Sum(nil)), ""
}

const evidenceLimit = 64 << 20

func hashEvidence(h io.Writer, path, original string) bool {
	st, e := os.Lstat(path)
	if e != nil || !st.Mode().IsRegular() || st.Size() > evidenceLimit {
		return false
	}
	f, e := os.Open(path)
	if e != nil {
		return false
	}
	defer f.Close()
	before, e := f.Stat()
	if e != nil || !os.SameFile(st, before) {
		return false
	}
	fmt.Fprintf(h, "%q:%d:", original, st.Size())
	n, e := io.Copy(h, io.LimitReader(f, evidenceLimit+1))
	if e != nil || n != st.Size() {
		return false
	}
	after, e := os.Lstat(path)
	return e == nil && os.SameFile(st, after) && st.ModTime() == after.ModTime() && n == after.Size()
}
