package scan

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
)

func init() {
	inventoryBases = func(home string) []string {
		tmp := tempPath(filepath.Clean(os.TempDir()))
		// A sandbox HOME under TMPDIR must not enumerate the host temp area.
		if contains(tmp, home) || contains("/private/tmp", home) {
			return []string{tmp}
		}
		return []string{"/private/tmp", tmp}
	}
	inventory = inventoryMac
	inventoryName = reportName
	holdLocation = heldMac
}
func reportName(path string) bool {
	name := filepath.Base(path)
	switch name {
	case ".tmp", ".verify", "experiments", "verification", "evidence":
		return true
	}
	return strings.HasSuffix(name, "-scratch") || strings.HasPrefix(name, "dist-") || strings.HasSuffix(name, "-artifacts") || strings.HasPrefix(name, "verify") || strings.HasPrefix(name, "maintenance-") || strings.HasPrefix(name, "perf-") || strings.HasPrefix(name, "check-") && filepath.Base(filepath.Dir(path)) == ".cache"
}
func heldMac(home, path string) bool {
	rel, e := filepath.Rel(home, path)
	if e != nil || !filepath.IsLocal(rel) {
		return false
	}
	lower := strings.ToLower(rel)
	if strings.Contains("/"+lower+"/", "/.cache/check-") {
		return true
	}
	if lower == ".t3" || strings.HasPrefix(lower, ".t3/") {
		return true
	}
	for _, part := range strings.Split(lower, "/") {
		if reportName(part) || strings.Contains(part, "-recovered") || strings.Contains(part, "-backup") || strings.HasPrefix(part, "codex-history-repair-") {
			return true
		}
	}
	return false
}

type occupancyCache struct {
	Stamp tempStamp
	Bytes int64
	At    time.Time
}
type inventoryReader struct {
	ctx          context.Context
	cached, next map[string]occupancyCache
}

func (r inventoryReader) measure(paths []string) map[string]Occupancy {
	out := map[string]Occupancy{}
	var pending []string
	for _, path := range paths {
		if strings.ContainsAny(path, "\n\r\t") || !realDir(path) {
			continue
		}
		stamp := stampTemp(path, true)
		if stamp.Inode == 0 {
			continue
		}
		if c, ok := r.cached[path]; ok && c.Stamp == stamp && time.Since(c.At) >= 0 && time.Since(c.At) < 15*time.Minute && c.Bytes >= 0 {
			out[path] = Occupancy{Path: path, Bytes: c.Bytes}
			r.next[path] = c
		} else {
			pending = append(pending, path)
		}
	}
	for len(pending) > 0 && r.ctx.Err() == nil {
		n := min(64, len(pending))
		batch := pending[:n]
		pending = pending[n:]
		wanted := map[string]tempStamp{}
		for _, p := range batch {
			wanted[p] = stampTemp(p, true)
		}
		cmd := exec.CommandContext(r.ctx, "/usr/bin/du", append([]string{"-skx"}, batch...)...)
		data, err := cmd.Output()
		for line := range strings.SplitSeq(string(data), "\n") {
			raw, path, ok := strings.Cut(line, "\t")
			stamp, known := wanted[path]
			size, e := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
			if !ok || !known || e != nil || size < 0 {
				continue
			}
			partial := err != nil || stamp != stampTemp(path, true)
			out[path] = Occupancy{Path: path, Bytes: size * 1024, Partial: partial}
			if !partial {
				r.next[path] = occupancyCache{stamp, size * 1024, time.Now()}
			}
		}
	}
	return out
}

var tempPrefix = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9]*`)

func inventoryMac(s *scanner) {
	p, e := appdir.Resolve()
	if e != nil {
		return
	}
	r := inventoryReader{s.ctx, map[string]occupancyCache{}, map[string]occupancyCache{}}
	cache := filepath.Join(p.Cache, "occupancy-v1.json")
	if data, e := os.ReadFile(cache); e == nil {
		_ = json.Unmarshal(data, &r.cached)
	}
	allowed := func(path string) bool {
		name := personalName(s.home, path)
		if name == "" {
			return true
		}
		return s.personalEnabled && !slices.Contains(s.result.Denied, name) && slices.Contains(s.result.Roots, filepath.Join(s.home, name))
	}
	targets := map[string]string{}
	add := func(d, project string) {
		if allowed(d) && realDir(d) {
			targets[d] = project
		}
	}
	for _, d := range s.reports {
		add(d, filepath.Base(filepath.Dir(d)))
	}
	children := func(dir string, visit func(string)) {
		if !allowed(dir) || !realDir(dir) {
			return
		}
		entries, _ := os.ReadDir(dir)
		for _, d := range entries {
			if d.IsDir() && !strings.HasSuffix(d.Name(), ".vmwarevm") && !strings.HasSuffix(d.Name(), ".pvm") {
				visit(filepath.Join(dir, d.Name()))
			}
		}
	}
	for _, name := range []string{"scratch", "worktrees"} {
		add(filepath.Join(s.home, ".t3", name), "T3")
	}
	children(filepath.Join(s.home, "Library/Application Support/Orca"), func(path string) {
		if reportName(strings.ToLower(path)) {
			add(path, "Orca")
		}
	})
	for _, agent := range []string{".dsh", ".codex"} {
		children(filepath.Join(s.home, agent), func(d string) {
			if filepath.Base(d) == "experiments" || filepath.Base(d) == "worktrees" {
				children(d, func(path string) { add(path, filepath.Base(path)) })
			} else if reportName(strings.ToLower(d)) {
				add(d, strings.TrimPrefix(agent, "."))
			}
		})
	}
	children(filepath.Join(s.home, "orca/workspaces"), func(group string) { children(group, func(path string) { add(path, filepath.Base(group)) }) })
	var explore func(string, int, string)
	explore = func(dir string, depth int, project string) {
		if depth == 0 || s.ctx.Err() != nil {
			return
		}
		if marker(dir, "package.json", "go.mod", "Cargo.toml", "pyproject.toml") || realDir(filepath.Join(dir, ".git")) {
			project = filepath.Base(dir)
		}
		children(dir, func(d string) {
			name := strings.ToLower(filepath.Base(d))
			if name == ".git" || name == "node_modules" || name == "vendor" || name == "library" || strings.HasSuffix(name, ".app") {
				return
			}
			if reportName(strings.ToLower(d)) {
				add(d, project)
				return
			}
			if strings.HasPrefix(name, ".") && name != ".cache" {
				return
			}
			explore(d, depth-1, project)
		})
	}
	children(s.home, func(d string) {
		name := strings.ToLower(filepath.Base(d))
		if personalName(s.home, d) != "" || name == "code" || strings.HasPrefix(name, "code ") || strings.HasSuffix(name, "-report") || name == "projects" {
			children(d, func(sub string) {
				if reportName(strings.ToLower(sub)) {
					add(sub, filepath.Base(d))
					return
				}
				explore(sub, 5, filepath.Base(sub))
			})
		}
	})
	for _, v := range s.result.Items {
		if v.Kind == Worktree || v.Kind.BuildLike() || v.Kind == Dependency {
			if v.Kind == Worktree {
				children(v.Path, func(d string) {
					if reportName(strings.ToLower(d)) {
						add(d, v.Project.Name)
					}
				})
			}
			children(filepath.Join(v.Project.Root, ".cache"), func(d string) {
				if reportName(strings.ToLower(d)) {
					add(d, v.Project.Name)
				}
			})
		}
	}
	var dirs []string
	for dir := range targets {
		dirs = append(dirs, dir)
	}
	slices.Sort(dirs)
	for d, row := range r.measure(dirs) {
		if row.Bytes < 10<<20 && !strings.Contains(strings.ToLower(d), "verify") && !strings.HasPrefix(filepath.Base(d), "check-") {
			continue
		}
		row.Project = targets[d]
		row.Reason = "测试、构建或恢复目录，可能含用户文件，仅统计占用"
		if row.Project == "T3" || row.Project == "Orca" || row.Project == "dsh" {
			row.Reason = "应用数据或备份，保留"
		}
		if filepath.Base(filepath.Dir(d)) == "worktrees" || filepath.Base(filepath.Dir(filepath.Dir(d))) == "workspaces" {
			row.Reason = "工作区整体占用，清理权限按独立产物判断"
		}
		s.result.Inventory = append(s.result.Inventory, row)
	}
	dirs = nil
	for _, base := range s.inventoryRoots {
		children(base, func(d string) {
			name := filepath.Base(d)
			if contains(d, p.Cache) || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "com.") {
				return
			}
			info, e := os.Lstat(d)
			if e != nil || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) {
				return
			}
			dirs = append(dirs, d)
		})
	}
	slices.Sort(dirs)
	groups := map[string]*Occupancy{}
	for path, row := range r.measure(slices.Compact(dirs)) {
		prefix := strings.ToLower(tempPrefix.FindString(filepath.Base(path)))
		if prefix == "" {
			prefix = "其他"
		}
		g := groups[prefix]
		if g == nil {
			g = &Occupancy{Project: prefix, Reason: "仅按名称归类，不能证明归属或整目录可删除；已核验分块另列"}
			groups[prefix] = g
		}
		g.Bytes += row.Bytes
		g.Partial = g.Partial || row.Partial
		g.Members = append(g.Members, row)
	}
	for _, g := range groups {
		if g.Bytes >= 1<<20 || len(g.Members) >= 10 {
			slices.SortFunc(g.Members, func(a, b Occupancy) int { return strings.Compare(a.Path, b.Path) })
			g.Project = fmt.Sprintf("%s 临时目录，%d 个", g.Project, len(g.Members))
			s.result.Inventory = append(s.result.Inventory, *g)
		}
	}
	slices.SortFunc(s.result.Inventory, func(a, b Occupancy) int { return strings.Compare(a.Project+a.Path, b.Project+b.Path) })
	if s.ctx.Err() == nil && os.MkdirAll(p.Cache, 0700) == nil {
		if f, e := os.CreateTemp(p.Cache, ".inventory-"); e == nil {
			defer os.Remove(f.Name())
			e = json.NewEncoder(f).Encode(r.next)
			if f.Close() == nil && e == nil {
				_ = os.Rename(f.Name(), cache)
			}
		}
	}
}
