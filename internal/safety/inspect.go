package safety

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"strings"
	"time"

	"github.com/zixin947/ajk/internal/agent"
	"github.com/zixin947/ajk/internal/crew"
	"github.com/zixin947/ajk/internal/quiet"
	"github.com/zixin947/ajk/internal/safety/check"
	"github.com/zixin947/ajk/internal/scan"
)

// Inspector shares one process snapshot across all scan candidates.
type Inspector struct {
	holderCache
	owners        map[string][]int
	Items         []scan.Item
	Policy        Policy
	commands      map[string]bool
	paths         map[string]bool
	unknown       bool
	snapshotError error
	Warning       string
}

var occupancyTimeout = 5 * time.Second

func NewProjectInspector(ctx context.Context, p Policy, projects []scan.Item) *Inspector {
	if runtime.GOOS != "darwin" || len(projects) == 0 {
		return NewInspector(ctx, p)
	}
	// ps and lsof are independent snapshots. Overlap their cost and join
	// before any candidate is considered, even if one query failed.
	ready := make(chan map[string]bool, 1)
	dirs := make(chan map[int]string, 1)
	go func() { ready <- projectCommands(ctx, projects, dirs) }()
	cwd := map[int]string{}
	i := newInspector(ctx, p, cwd)
	dirs <- cwd
	i.commands = <-ready
	return i
}

func NewInspector(ctx context.Context, p Policy) *Inspector { return newInspector(ctx, p, nil) }
func newInspector(ctx context.Context, p Policy, cwd map[int]string) *Inspector {
	ctx, cancel := context.WithTimeout(ctx, occupancyTimeout)
	defer cancel()
	owners := map[string][]int{}
	paths, denied, err := snapshotPaths(ctx, owners, cwd)
	snapshotErr := err
	if snapshotErr == nil {
		snapshotErr = ctx.Err()
	}
	i := &Inspector{owners: owners, Policy: p, paths: paths, unknown: snapshotErr != nil, snapshotError: snapshotErr}
	if denied > 0 {
		i.Warning = fmt.Sprintf("有 %d 个进程无法检查占用", denied)
	}
	return i
}

func (i *Inspector) Incomplete() bool { return i.unknown || i.Warning != "" }

// Keep self-open files protected without treating AJK itself as project activity.
func includeSelf(paths, own map[string]bool) {
	for path := range own {
		if !paths[path] {
			paths[path] = true
			paths["\x00"+path] = true
		}
	}
}
func (i *Inspector) ProjectBusy(item scan.Item) bool {
	if !item.Kind.BuildLike() && item.Kind != scan.Dependency {
		return false
	}
	// If a live process's working directory could not be read, it may be this
	// project. Keep the conservative default for project-shaped candidates.
	if i.unknown {
		return true
	}
	root := projectRoot(item)
	if item.Temporary() && (i.commands["alias\x00"+root] || i.commands["\x00"+root]) {
		return true
	}
	return i.commands[root] || i.paths[root] && !i.paths["\x00"+root]
}
func mark(paths map[string]bool, path string) {
	if !filepath.IsAbs(path) {
		return
	}
	for p := filepath.Clean(path); filepath.Dir(p) != p; p = filepath.Dir(p) {
		paths[p] = true
	}
}

// trackedSpec writes a path for git ls-files, and says whether git is to take
// it as it stands. Windows also asks for names that differ in case.
var trackedSpec = func(rel string) (spec, literal string) { return rel, "1" }

func gitStatus(ctx context.Context, path string) string {
	const unknown = "Git 状态未知"
	for repo := filepath.Dir(path); ; repo = filepath.Dir(repo) {
		_, err := os.Lstat(filepath.Join(repo, ".git"))
		if os.IsNotExist(err) {
			if filepath.Dir(repo) == repo {
				return ""
			}
			continue
		}
		if err != nil {
			return unknown
		}
		if scan.MainUnavailable(repo) {
			return unknown
		}
		rel, err := filepath.Rel(repo, path)
		if err != nil {
			return unknown
		}
		ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		spec, literal := trackedSpec(filepath.ToSlash(rel))
		cmd := quiet.Run(exec.CommandContext(ctx, "git", "-C", repo, "-c", "core.fsmonitor=false", "ls-files", "-z", "--", spec))
		for _, v := range os.Environ() {
			if !strings.HasPrefix(strings.ToUpper(v), "GIT_") {
				cmd.Env = append(cmd.Env, v)
			}
		}
		cmd.Env = append(cmd.Env, "GIT_LITERAL_PATHSPECS="+literal, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_OPTIONAL_LOCKS=0")
		var found anyOutput
		cmd.Stdout = &found
		cmd.WaitDelay = time.Second
		if cmd.Run() != nil {
			return unknown
		}
		if found {
			return "Git 跟踪文件"
		}
		return ""
	}
}

type anyOutput bool

func (a *anyOutput) Write(b []byte) (int, error) {
	if len(b) > 0 {
		*a = true
	}
	return len(b), nil
}

// Inspect uses the content checks recorded by the scan's size walk.
// Delete always repeats those checks against the current filesystem.
func (i *Inspector) Inspect(ctx context.Context, item scan.Item) string {
	if ctx.Err() != nil {
		return "占用状态未知"
	}
	if scan.HeldItem(i.Policy.Home, item) {
		return "应用数据、验证或恢复目录，保留"
	}
	if item.WorkspaceState != "" && (!item.MayUnlock() || i.Incomplete()) {
		if item.Protected != "" {
			return item.Protected
		}
		return "只读工作区"
	}
	if item.Temporary() {
		if why := i.TempBusy(item); why != "" {
			return why
		}
		if err := item.CheckTemp(ctx, ""); err != nil {
			return err.Error()
		}
		return ""
	}
	if !item.OutputValidContext(ctx) {
		return "产物依据已变化"
	}
	if notice, block := item.Ownership(ctx); block != "" {
		return block
	} else if notice != "" && (item.DefaultSelected || item.StrictOccupancy) {
		return notice
	}
	if item.StrictOccupancy && i.ProjectBusy(item) {
		return "项目正在使用"
	}
	if item.DeleteMode == scan.ReportOnly && (item.Kind == scan.ToolCache || item.DirectCleanup()) && item.Protected != "" {
		return item.Protected
	}
	if item.Kind == scan.AgentFile || item.DeleteMode == scan.ReportOnly {
		return "仅报告项不可删除"
	}
	if scan.IsRecord(item) {
		return "会话和日志只显示占用"
	}
	if item.Kind == scan.Worktree {
		if item.Unattended && (item.InteractiveOnly || item.DeleteMode == scan.Trash) {
			return "仅允许手动确认工作树"
		}
		reasons := []string{}
		if item.Protected != "" {
			reasons = append(reasons, item.Protected)
		}
		if err := i.Policy.validateItem(item); err != nil {
			reasons = append(reasons, err.Error())
		}
		if err := verify(item); err != nil {
			reasons = append(reasons, err.Error())
		}
		if i.unknown || ctx.Err() != nil {
			reasons = append(reasons, "占用状态未知")
		}
		if i.paths[item.Path] {
			reasons = append(reasons, "正被占用")
		}
		for _, child := range i.Items {
			if (child.Kind.BuildLike() || child.Kind == scan.Dependency) && below(item.Path, child.Path) {
				if scan.TrackedBuild(ctx, item, child) {
					continue
				}
				if reason := i.Inspect(ctx, child); reason != "" && !strings.Contains(strings.Join(reasons, "；"), reason) {
					reasons = append(reasons, "内部产物："+reason)
				}
			}
		}
		if item.Size.Status != "complete" {
			reasons = append(reasons, "统计不完整")
		}
		return strings.Join(reasons, "；")
	}
	if item.Protected != "" {
		return item.Protected
	}
	if item.Size.Status != "complete" {
		return "大小未知或不完整"
	}
	if item.Kind == scan.ToolCache && !item.DirectCleanup() {
		if !item.BrewDownloads(i.Policy.Home) && !cacheValid(i.Policy.Home, item) {
			return "缓存路径异常"
		}
	} else if err := i.Policy.validateItem(item); err != nil {
		return err.Error()
	}
	if err := verify(item); err != nil {
		return err.Error()
	}
	if item.StorageKind == "blob" && i.Incomplete() {
		return "占用状态未知"
	}
	// A running tool must not mask another independent refusal. In the
	// picker only a confirmed job can be shown as a temporary pause.
	job := agentProcess(ctx, item)
	if job != "" && !BusyTool(item, job) {
		return job
	}
	if reason := gitStatus(ctx, item.Path); reason != "" {
		return reason
	}
	partialAllowed := item.Kind == scan.ToolCache && !item.DirectCleanup() || !item.StrictOccupancy && item.DeleteMode == scan.Permanent && item.Rebuildable && (item.Kind.BuildLike() || item.Kind == scan.Dependency)
	if i.unknown || ctx.Err() != nil || (i.Warning != "" && !partialAllowed) {
		return "占用状态未知"
	}
	path, err := filepath.EvalSymlinks(item.Path)
	if err != nil {
		return "路径未知"
	}
	if item.Kind == scan.ToolCache && runtime.GOOS == "darwin" {
		if job != "" {
			return job
		}
		if err := toolJob(ctx, item); err != nil {
			return err.Error()
		}
		if item.Tool == "uv" {
			if err := uvJob(ctx); err != nil {
				return err.Error()
			}
		}
	}
	if i.paths[path] || i.paths[item.Path] {
		// lsof marks the ancestors of open files too. A live download
		// (including curl writing a .incomplete) is a temporary skip.
		if item.BrewDownloads(i.Policy.Home) {
			return errToolBusy.Error()
		}
		return "正被占用"
	}
	return ""
}

// InspectAll checks many items side by side. An Inspector is only read from
// once it is made, so each answer is the one Inspect would give alone.
func (i *Inspector) InspectAll(ctx context.Context, items []scan.Item) []string {
	reasons := make([]string, len(items))
	crew.Each(len(items), func(n int) { reasons[n] = i.Inspect(ctx, items[n]) })
	return reasons
}

func verify(item scan.Item) error { return verifyRoot(item, false) }

// Renaming into staging updates only the outer directory's ctime.
func verifyRoot(item scan.Item, staged bool) error {
	fp, err := check.Capture(item.Path)
	if err != nil {
		return err
	}
	info, err := os.Lstat(item.Path)
	if err != nil {
		return err
	}
	if !info.IsDir() && !(item.Kind == scan.AgentVersion && item.Agent == "claudecode" && info.Mode().IsRegular()) {
		return errors.New("不是目录")
	}
	if fp != item.Fingerprint || !staged && item.ChangedAfterReview(info) {
		return errors.New("扫描后有改动，请重新扫描")
	}
	return nil
}

const projectChanged = "确认后项目有改动或无法复查"

func inspectTree(ctx context.Context, item scan.Item) error {
	if item.Temporary() {
		return item.CheckTemp(ctx, "")
	}
	if e := item.CheckPackages(ctx); e != nil {
		return e
	}
	checkRoot := item.ChecksRootFiles()
	personal := item.PersonalFiles()
	err := filepath.WalkDir(item.Path, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if item.Kind == scan.Worktree && path == filepath.Join(item.Path, ".git") {
			return nil
		}
		if !item.ReviewedAt.IsZero() && path != item.Path {
			info, e := d.Info()
			if e != nil || item.ChangedAfterReview(info) {
				return errors.New(projectChanged)
			}
		}
		if item.Tool == "xcode-derived" {
			info, e := d.Info()
			if e != nil || time.Since(info.ModTime()) < 7*24*time.Hour {
				return errors.New("Xcode 构建数据最近七天有变化")
			}
		}
		if checkRoot && personal == nil && filepath.Dir(path) == item.Path {
			if reason := item.RootFileReason(d); reason != "" {
				return errors.New(reason)
			}
		}
		if reason := item.ContentReason(path, d, personal); reason != "" {
			return errors.New(reason)
		}
		if d.IsDir() {
			fp, err := check.Capture(path)
			if err != nil {
				return err
			}
			if fp.Device != item.Fingerprint.Device {
				return errors.New("拒绝跨设备目录")
			}
		}
		return nil
	})
	if err == nil && personal != nil {
		if reason := personal.Finish(ctx); reason != "" {
			return errors.New(reason)
		}
	}
	return err
}

func (p Policy) validateItem(i scan.Item) error {
	if scan.HeldItem(p.Home, i) {
		return errors.New("应用数据、验证或恢复目录，保留")
	}
	if i.Temporary() {
		return i.CheckTemp(context.Background(), "")
	}
	if i.DirectCleanup() {
		if !scan.AgentAllowed(p.Home, i, "") {
			return errors.New("程序版本、入口或缓存目录已变化")
		}
		// Only the exact independently derived direct caches can be inside Library.
		if i.Kind == scan.ToolCache || i.Kind == scan.AgentCache && i.Agent != "opencode" {
			return nil
		}
		return (Policy{Home: p.Home, Roots: []string{filepath.Dir(i.Path)}}).Validate(i.Path)
	}
	if agent.Private(p.Home, i.Path) && (i.LinkedRoot == "" || !(i.Kind == scan.Worktree && i.Path == i.LinkedRoot || below(i.LinkedRoot, i.Path))) {
		return errors.New("Agent 数据目录")
	}
	if i.LinkedRoot != "" {
		if !scan.Linked(p.Home, i.LinkedMain, i.LinkedRoot) {
			return errors.New("工作树身份未知")
		}
		for _, root := range p.Roots {
			if root == i.LinkedMain || below(root, i.LinkedMain) {
				// Discovery via the main repository can authorize individual
				// outputs, never the entire external checkout.
				if below(i.LinkedRoot, i.Path) {
					p.Roots = append(p.Roots[:len(p.Roots):len(p.Roots)], i.LinkedRoot)
				}
				break
			}
		}
	}
	if i.Kind == scan.Worktree && !i.Unattended && scan.Linked(p.Home, i.Project.Root, i.Path) {
		return p.validate(i.Path, true)
	}
	return p.Validate(i.Path)
}

func inspectRootFiles(ctx context.Context, item scan.Item) error {
	entries, err := os.ReadDir(item.Path)
	if err != nil {
		return err
	}
	for _, d := range entries {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if reason := item.RootFileReason(d); reason != "" {
			return errors.New(reason)
		}
	}
	return ctx.Err()
}

// TempBusy checks occupancy on a freshly measured tree. Execution also
// revalidates the proof and every selected file through Inspect.
func (i *Inspector) TempBusy(item scan.Item) string {
	if item.Protected != "" {
		return item.Protected
	}
	if i.unknown {
		return "未能完成打开文件和工作目录检查，暂不清理"
	}
	if i.Warning != "" {
		return i.Warning
	}
	if i.commands[""] {
		return "未能读取进程命令行，暂不清理"
	}
	if i.paths[item.TempSession()] {
		return "创建该目录的会话记录正在使用"
	}
	if i.paths[item.Path] || i.paths[item.ActivityRoot] && !i.paths["\x00"+item.ActivityRoot] {
		return "临时目录内有打开的文件或进程工作目录"
	}
	if i.commands["\x00"+item.ActivityRoot] {
		return "未能解析指向临时目录的进程参数，暂不清理"
	}
	if i.commands[item.ActivityRoot] || i.commands["alias\x00"+item.ActivityRoot] {
		return "运行中的进程命令行引用了临时目录"
	}
	// The staged remover holds its parent open. Only this process's
	// parent handle is expected, never an open report or other sibling.
	for path := range i.owners {
		if strings.HasPrefix(path, item.ActivityRoot+string(filepath.Separator)) && path != filepath.Dir(item.Path) {
			return "临时目录正在使用"
		}
	}
	return ""
}

// InspectDisplay is only for the result just measured. Planning and
// execution use InspectAll and Inspect to repeat the full verification.
func (i *Inspector) InspectDisplay(ctx context.Context, items []scan.Item) []string {
	reasons := make([]string, len(items))
	crew.Each(len(items), func(n int) {
		if items[n].Temporary() {
			reasons[n] = i.TempBusy(items[n])
		} else {
			reasons[n] = i.Inspect(ctx, items[n])
		}
	})
	return reasons
}
