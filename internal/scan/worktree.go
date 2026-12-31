package scan

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/zixin947/ajk/internal/agent"
	"github.com/zixin947/ajk/internal/quiet"
	"github.com/zixin947/ajk/internal/safety/check"
)

type statusRetry struct{}

func git(ctx context.Context, dir string, args ...string) (string, error) {
	return gitInput(ctx, dir, "", args...)
}
func gitInput(ctx context.Context, dir, input string, args ...string) (string, error) {
	return gitInputObjects(ctx, dir, input, "", args...)
}
func gitInputObjects(ctx context.Context, dir, input, objects string, args ...string) (string, error) {
	if MainUnavailable(dir) {
		return "", errors.New("主仓库不可访问")
	}
	removing := len(args) == 3 && args[0] == "worktree" && args[1] == "remove"
	limit := 5 * time.Second
	if args[0] == "status" && ctx.Value(statusRetry{}) != nil {
		limit = 30 * time.Second
	}
	if removing {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		limit = 30 * time.Minute
		ctx = context.WithoutCancel(ctx)
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	options := []string{"-C", dir, "-c", "core.fsmonitor=false", "-c", "core.hooksPath=" + os.DevNull, "-c", "gc.auto=0"}
	if platformGit != nil {
		options = append(options, platformGit(ctx, dir, args)...)
	}
	cmd := quiet.Run(exec.CommandContext(ctx, "git", append(options, args...)...))
	for _, v := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(v), "GIT_") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	if objects != "" {
		cmd.Env = append(cmd.Env, "GIT_ALTERNATE_OBJECT_DIRECTORIES="+objects)
	}
	if args[0] != "check-ignore" {
		cmd.Env = append(cmd.Env, "GIT_LITERAL_PATHSPECS=1")
	}
	cmd.Env = append(cmd.Env, "GIT_ALLOW_PROTOCOL=", "GIT_NO_LAZY_FETCH=1", "GIT_NO_REPLACE_OBJECTS=1", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0")
	if removing {
		detachGit(cmd)
	}
	cmd.Stdin = strings.NewReader(input)
	cmd.WaitDelay = time.Second
	b, err := cmd.Output()
	if err != nil && ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		if e, ok := err.(*exec.ExitError); ok {
			return "", fmt.Errorf("%w: %s", err, e.Stderr)
		}
		return "", err
	}
	return strings.TrimSuffix(string(b), "\n"), nil
}

// Require the reverse pointer as well as the checkout's gitdir pointer.
func registered(home, path string) string {
	for _, p := range agent.All() {
		if p.HomeRelative != "" {
			root, e := filepath.EvalSymlinks(filepath.Join(home, p.HomeRelative))
			if e == nil && root != path && contains(root, path) {
				return p.ID
			}
		}
		if p.RepoRelative != "" && strings.Contains(filepath.ToSlash(path), "/"+p.RepoRelative+"/") {
			return p.ID
		}
	}
	return ""
}

func identity(ctx context.Context, path string) (string, string) {
	dot := filepath.Join(path, ".git")
	fi, e := os.Lstat(dot)
	if e != nil || !fi.Mode().IsRegular() {
		return "", ""
	}
	main, e := project(path)
	if e != nil || main == "" || main == path {
		return "", ""
	}
	if runtime.GOOS == "darwin" && !realDir(filepath.Join(main, ".git")) {
		return "", ""
	}
	meta, e := git(ctx, path, "rev-parse", "--absolute-git-dir")
	if e != nil {
		return "", ""
	}
	meta = filepath.Clean(meta)
	if filepath.Dir(meta) != filepath.Join(main, ".git", "worktrees") {
		return "", ""
	}
	for _, dir := range []string{filepath.Join(main, ".git"), filepath.Dir(meta), meta} {
		if info, e := os.Lstat(dir); e != nil || !info.IsDir() {
			return "", ""
		}
	}
	back, e := os.ReadFile(filepath.Join(meta, "gitdir"))
	if e != nil {
		return "", ""
	}
	b := strings.TrimSuffix(string(back), "\n")
	if !filepath.IsAbs(b) {
		b = filepath.Join(meta, b)
	}
	info, e := os.Stat(b)
	if e != nil || !os.SameFile(info, fi) {
		return "", ""
	}
	common, e := git(ctx, path, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if e != nil || filepath.Clean(common) != filepath.Join(main, ".git") {
		return "", ""
	}
	return main, meta
}

func (s *scanner) worktree(path string) {
	owner := registered(s.home, path)
	if owner == "" {
		main, e := project(path)
		if e == nil && main != "" && main != path && Linked(s.home, main, path) {
			s.addTree(path, main, "")
		}
		return
	}
	main, _ := identity(s.ctx, path)
	if main == "" {
		return
	}
	s.addTree(path, main, owner)
}
func (s *scanner) addTree(path, main, owner string) {
	s.add(Item{Path: path, ID: fmt.Sprintf("%x", sha256.Sum256([]byte(path))), Kind: Worktree, Agent: owner, Project: Project{Root: main, Name: filepath.Base(main), Agents: append([]string{}, s.projects[main]...)}, DeleteMode: GitWorktreeRemove})
}

func ignoredArtifact(ctx context.Context, root, name string, found map[string]Item) bool {
	rel := filepath.FromSlash(strings.TrimSuffix(name, "/"))
	if !filepath.IsLocal(rel) {
		return false
	}
	path := filepath.Join(root, rel)
	matched := false
	for path != root {
		if _, ok := found[path]; ok {
			return true
		}
		info, e := os.Lstat(path)
		if e != nil || info.Mode()&os.ModeSymlink != 0 {
			return false
		}
		if info.IsDir() {
			kind, ok := outputContext(ctx, path)
			if !ok {
				if r, known := lookupRule(filepath.Base(path)); known && (&scanner{}).matches(path, r) {
					kind, ok = r.kind, true
				}
			}
			if ok {
				if runtime.GOOS != "darwin" {
					return true
				}
				found[path] = Item{Path: path, Kind: kind}
				matched = true
			}
		}
		path = filepath.Dir(path)
	}
	return matched
}

// Git's ignored paths, not project discovery, determine which artifacts must
// pass inspection. A completed size walk in the same scan is reusable. A
// standalone pre-removal check always has an empty cache and walks all roots.
func checkIgnoredContents(ctx context.Context, found map[string]Item, measured map[string]Item, snapshot *Result) string {
	if len(found) == 0 {
		return ""
	}
	var missing Result
	for path, item := range found {
		if prior, ok := measured[path]; ok && prior.Kind == item.Kind {
			if prior.Size.Status != "complete" {
				return "内部产物统计不完整"
			}
			if prior.worktreeReason != "" {
				return "内部产物：" + prior.worktreeReason
			}
			if prior.Protected != "" {
				return "内部产物：" + prior.Protected
			}
			continue
		}
		if !realDir(path) {
			return "内部产物路径已变化"
		}
		missing.Items = append(missing.Items, item)
	}
	if len(missing.Items) == 0 {
		return ""
	}
	slices.SortFunc(missing.Items, func(a, b Item) int { return strings.Compare(a.Path, b.Path) })
	measureContext(ctx, &missing, func(int, int) {})
	for _, item := range missing.Items {
		if ctx.Err() != nil || item.Size.Status != "complete" {
			return "内部产物统计不完整"
		}
		if item.worktreeReason != "" {
			return "内部产物：" + item.worktreeReason
		}
		if item.Protected != "" {
			return "内部产物：" + item.Protected
		}
		if _, reason := item.Ownership(ctx); reason != "" {
			return "内部产物：" + reason
		}
	}
	if snapshot != nil {
		snapshot.WorktreeArtifacts = append(snapshot.WorktreeArtifacts, missing.Items...)
	}
	return ""
}

func reachable(ctx context.Context, main, head string) bool {
	if head == "" {
		return false
	}
	refs, e := git(ctx, main, "for-each-ref", "--contains="+head, "--format=%(refname)", "refs/remotes/")
	if e != nil {
		return false
	}
	if refs != "" {
		return true
	}
	// Only accept a known default branch. Never infer it from the current checkout.
	ref, e := git(ctx, main, "symbolic-ref", "refs/remotes/origin/HEAD")
	if e == nil {
		if !strings.HasPrefix(ref, "refs/remotes/origin/") {
			return false
		}
		ref = "refs/heads/" + strings.TrimPrefix(ref, "refs/remotes/origin/")
	} else {
		ref = "refs/heads/main"
		if _, e = git(ctx, main, "show-ref", "--verify", "--quiet", ref); e != nil {
			var exit *exec.ExitError
			if !errors.As(e, &exit) || exit.ExitCode() != 1 {
				return false
			}
			ref = "refs/heads/master"
		}
	}
	_, e = git(ctx, main, "merge-base", "--is-ancestor", head, ref)
	return e == nil
}

func CheckWorktree(ctx context.Context, home string, item *Item) string {
	found := map[string]Item{}
	if reason := checkWorktree(ctx, home, item, found); reason != "" {
		return reason
	}
	return checkIgnoredContents(ctx, found, nil, nil)
}

func checkWorktree(ctx context.Context, home string, item *Item, found map[string]Item) string {
	path := item.Path
	main, meta := identity(ctx, path)
	if main == "" || main != item.Project.Root || (item.Agent == "" && !Linked(home, main, path)) || (registered(home, path) != item.Agent && !(item.LinkedRoot == path && agent.PrivateOwner(home, path) == item.Agent && Linked(home, main, path))) {
		return "工作树身份未知"
	}
	return checkGit(ctx, item, main, meta, found, "")
}
func checkGit(ctx context.Context, item *Item, main, meta string, found map[string]Item, ownLock string) string {
	path := item.Path
	var reasons []string
	add := func(reason string) { reasons = append(reasons, reason) }
	head, e := git(ctx, path, "rev-parse", "--verify", "HEAD^{commit}")
	branch, be := git(ctx, path, "rev-parse", "--abbrev-ref", "HEAD")
	if e != nil || be != nil || head == "" {
		add("HEAD 未知")
	}
	if item.Head != "" && (head != item.Head || branch != item.Branch) {
		add("扫描后 HEAD 或分支变化")
	}
	item.Head = head
	item.Branch = branch
	item.Merged, item.MergedInto = merged(ctx, main, head)
	item.DirtyFiles, item.Unpushed, item.IgnoredPaths, item.npmLocks = 0, 0, nil, nil
	unsafeHead := !reachable(ctx, main, head) && !(be == nil && branch != "" && branch != "HEAD" && item.Merged == "yes")
	branchRetained := false
	if runtime.GOOS == "darwin" {
		if !item.Unattended && branch != "" && branch != "HEAD" {
			ref, err := git(ctx, path, "symbolic-ref", "-q", "HEAD")
			if err == nil && strings.HasPrefix(ref, "refs/heads/") {
				tip, err := git(ctx, main, "show-ref", "--verify", "--hash", ref)
				branchRetained = err == nil && tip == head
			}
		}
		count, err := git(ctx, path, "rev-list", "--count", head, "--not", "--remotes")
		n, parse := strconv.Atoi(count)
		if err != nil || parse != nil {
			add("未推送状态未知")
		} else {
			item.Unpushed = n
		}
	}
	for _, name := range []string{"locked", "MERGE_HEAD", "rebase-apply", "rebase-merge", "CHERRY_PICK_HEAD", "BISECT_START", "sequencer", "REVERT_HEAD"} {
		if _, err := os.Lstat(filepath.Join(meta, name)); err == nil {
			if name == "locked" {
				if ownLock != "" && pointer(filepath.Join(meta, "locked")) == ownLock {
					continue
				}

				if runtime.GOOS == "darwin" {
					item.WorkspaceState = "locked"
					item.ProgramState = "unknown"
					item.lockPath = filepath.Join(meta, name)
					item.lockIdentity, _ = check.Capture(item.lockPath)
					item.LockReason = lockText(item.lockPath)
				}
				if !item.MayUnlock() {
					add("工作树已锁定")
				}
			} else {
				add("Git 操作进行中 " + name)
			}
		} else if !os.IsNotExist(err) {
			add(name + " 状态未知")
		}
	}
	flags, err := git(ctx, path, "ls-files", "-v", "-z")
	if err != nil {
		add("隐藏文件状态未知")
	} else {
		for _, entry := range strings.Split(flags, "\x00") {
			if len(entry) < 3 || !(entry[0] == 'S' || entry[0] >= 'a' && entry[0] <= 'z') {
				continue
			}
			if _, err := os.Lstat(filepath.Join(path, entry[2:])); err == nil {
				add("存在被 Git 隐藏的本地文件")
				break
			} else if !os.IsNotExist(err) {
				add("隐藏文件状态未知")
				break
			}
		}
	}
	files, e := git(ctx, path, "ls-files", "--stage", "-z")
	if e != nil {
		add("子模块状态未知")
	} else {
		for _, entry := range strings.Split(files, "\x00") {
			if strings.HasPrefix(entry, "160000 ") {
				add("包含子模块")
				break
			}
		}
	}
	status, e := git(ctx, path, "status", "--porcelain=v2", "-z", "--ignored=matching", "--untracked-files=all", "--ignore-submodules=none", "--no-renames")
	if e != nil {
		if errors.Is(e, context.DeadlineExceeded) {
			add("Git 状态查询超时")
		} else {
			add("Git 状态命令失败")
		}
	} else {
		var local []string
		for _, line := range strings.Split(status, "\x00") {
			if line == "" {
				continue
			}
			if runtime.GOOS == "darwin" && !item.Unattended && (strings.HasPrefix(line, "! ") || strings.HasPrefix(line, "? ")) && finderMetadata(path, line[2:]) {
				item.InteractiveOnly = true
				continue
			}
			if name, ok := strings.CutPrefix(line, "! "); ok {
				var rebuildable bool
				if platformIgnored != nil {
					rebuildable = platformIgnored(ctx, path, name)
				} else {
					rebuildable = ignoredArtifact(ctx, path, name, found)
				}
				if !rebuildable {
					item.IgnoredPaths = append(item.IgnoredPaths, name)
					local = append(local, "忽略的非产物 "+strconv.Quote(name))
				}
			} else {
				if runtime.GOOS == "darwin" && !item.Unattended {
					if name := npmFlags(ctx, path, line); name != "" {
						item.npmLocks = append(item.npmLocks, name)
						continue
					}
				}
				item.DirtyFiles++
			}
		}
		if item.DirtyFiles > 0 {
			local = append(local, "存在未提交或未跟踪改动")
		}
		if len(local) > 0 && runtime.GOOS == "darwin" && !item.Unattended && item.WorkspaceState == "" && len(reasons) == 0 && (branchRetained || branch == "HEAD" && item.Unpushed == 0) {
			item.DeleteMode = Trash
			item.InteractiveOnly = true
			item.Notice = fmt.Sprintf("整棵工作树移入废纸篓，保留 Git 登记。未提交或未跟踪 %d 个文件，未推送 %d 个提交，忽略路径 %q", item.DirtyFiles, item.Unpushed, item.IgnoredPaths)
			return ""
		}
		reasons = append(reasons, local...)
	}
	if unsafeHead {
		if branchRetained && item.WorkspaceState == "" {
			item.InteractiveOnly = true
			item.Notice = fmt.Sprintf("保留本地分支，未推送 %d 个提交", item.Unpushed)
		} else {
			add("未推送或合并状态未知")
		}
	}
	return strings.Join(reasons, "；")
}

func RemoveWorktree(ctx context.Context, home string, item Item, free func() error, isolate func(Item) error) error {
	original := item
	if item.WorkspaceState != "" && !item.Unlockable || item.Head == "" || item.Kind != Worktree || item.DeleteMode != GitWorktreeRemove {
		return fmt.Errorf("工作树身份未知")
	}
	if reason := CheckWorktree(ctx, home, &item); reason != "" {
		return fmt.Errorf("%s", reason)
	}
	if item.DeleteMode != GitWorktreeRemove {
		return errors.New("工作树有新增改动")
	}
	if fp, err := check.Capture(item.Path); err != nil || fp != item.Fingerprint {
		return fmt.Errorf("扫描后有改动")
	}
	if item.WorkspaceState == "locked" {
		if !original.Unlockable || original.lockPath != item.lockPath || original.lockIdentity != item.lockIdentity || original.LockReason != item.LockReason {
			return errors.New("工作树锁已变化")
		}
		return removeLocked(ctx, home, original, free, isolate)
	}
	if runtime.GOOS == "darwin" {
		return isolate(item)
	}
	remove := func() error {
		_, err := git(ctx, item.Project.Root, "worktree", "remove", item.Path)
		return err
	}
	var err error
	if platformRemove != nil {
		err = platformRemove(ctx, item.Path, remove)
	} else {
		err = remove()
	}
	if err != nil {
		return fmt.Errorf("%w，可能已部分删除，主仓库 %q，工作树 %q，分支 %q，HEAD %s", err, item.Project.Root, item.Path, item.Branch, item.Head)
	}
	return nil
}

var staleClaudeLock func(string) bool

// Check the original bytes, not a sanitized or truncated display string.
func (i Item) MayUnlock() bool {
	if staleClaudeLock == nil || i.WorkspaceState != "locked" || i.Agent != "claudecode" || i.Kind != Worktree || i.DeleteMode != GitWorktreeRemove || !strings.HasPrefix(i.Path, filepath.Join(i.Project.Root, ".claude/worktrees")+string(filepath.Separator)) {
		return false
	}
	lock := i.lockPath
	fp, e := check.Capture(lock)
	if e != nil || fp != i.lockIdentity || pointer(lock) != i.LockReason || !staleClaudeLock(i.LockReason) {
		return false
	}
	st, e := os.Lstat(lock)
	return e == nil && st.Mode().IsRegular() && st.Size() == int64(len(i.LockReason)+1)
}

func removeLocked(ctx context.Context, home string, item Item, free func() error, isolate func(Item) error) (err error) {
	if free == nil || !item.Unlockable || !item.MayUnlock() {
		return errors.New("锁状态已变化")
	}
	if err = free(); err != nil {
		return err
	}
	if !item.MayUnlock() {
		return errors.New("锁状态已变化")
	}
	if _, err = git(ctx, item.Project.Root, "worktree", "unlock", item.Path); err != nil {
		return err
	}
	defer func() {
		if err == nil {
			return
		}
		if _, e := git(context.WithoutCancel(ctx), item.Project.Root, "worktree", "lock", "--reason", item.LockReason, item.Path); e != nil {
			err = fmt.Errorf("%w；恢复工作树锁失败：%v", err, e)
		}
	}()
	item.WorkspaceState = ""
	item.Unlockable = false
	if err = free(); err != nil {
		return err
	}
	return RemoveWorktree(ctx, home, item, nil, isolate)
}

// TrackedBuild exempts a clean, entirely tracked packaging directory only
// when its enclosing checkout is being removed.
func TrackedBuild(ctx context.Context, tree, child Item) bool {
	if runtime.GOOS != "darwin" || tree.Unattended || tree.Kind != Worktree || child.Kind != Build || child.Protected != "含打包资源" || child.Size.Status != "complete" || !contains(tree.Path, child.Path) {
		return false
	}
	rel, e := filepath.Rel(tree.Path, child.Path)
	if e != nil || !filepath.IsLocal(rel) {
		return false
	}
	files, e := git(ctx, tree.Path, "ls-files", "-z", "--", rel)
	if e != nil || files == "" {
		return false
	}
	status, e := git(ctx, tree.Path, "status", "--porcelain=v2", "--ignored=matching", "--untracked-files=all", "-z", "--", rel)
	if e != nil {
		return false
	}
	for _, line := range strings.Split(status, "\x00") {
		if line != "" && (!(strings.HasPrefix(line, "! ") || strings.HasPrefix(line, "? ")) || !finderMetadata(tree.Path, line[2:])) {
			return false
		}
	}
	return true
}

func finderMetadata(root, name string) bool {
	if !filepath.IsLocal(name) || filepath.Base(name) != ".DS_Store" && filepath.Base(name) != ".localized" {
		return false
	}
	path := filepath.Join(root, name)
	st, e := os.Lstat(path)
	if e != nil || !st.Mode().IsRegular() {
		return false
	}
	if filepath.Base(name) == ".localized" {
		return st.Size() == 0
	}
	f, e := os.Open(path)
	if e != nil {
		return false
	}
	defer f.Close()
	opened, e := f.Stat()
	if e != nil || !os.SameFile(st, opened) {
		return false
	}
	var header [8]byte
	_, e = io.ReadFull(f, header[:])
	return e == nil && string(header[:]) == "\x00\x00\x00\x01Bud1"
}
