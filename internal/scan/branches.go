package scan

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"github.com/zixin947/ajk/internal/appdir"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

type Branch struct {
	ID         string    `json:"id"`
	Repo       string    `json:"repo"`
	Name       string    `json:"name"`
	Agent      string    `json:"agent"`
	Head       string    `json:"head"`
	UpdatedAt  time.Time `json:"updatedAt"`
	Merged     string    `json:"merged"`
	MergedInto string    `json:"mergedInto"`
	Protected  string    `json:"protected"`
}

const BranchDelete DeleteMode = "git-branch-delete"

func defaultName(ctx context.Context, r string) string {
	ref, e := git(ctx, r, "symbolic-ref", "refs/remotes/origin/HEAD")
	if e == nil && strings.HasPrefix(ref, "refs/remotes/origin/") {
		return strings.TrimPrefix(ref, "refs/remotes/origin/")
	}
	for _, n := range []string{"main", "master"} {
		if _, e := git(ctx, r, "show-ref", "--verify", "--quiet", "refs/heads/"+n); e == nil {
			return n
		}
	}
	return ""
}
func merged(ctx context.Context, r, h string) (string, string) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	name := defaultName(ctx, r)
	state := "unknown"
	if name == "" || h == "" {
		return state, name
	}
	for _, prefix := range []string{"refs/heads/", "refs/remotes/origin/"} {
		ref := prefix + name
		base, e := git(ctx, r, "merge-base", h, ref)
		if e != nil {
			var exit *exec.ExitError
			if errors.As(e, &exit) && exit.ExitCode() == 1 {
				state = "no"
			}
			continue
		}
		if base == h {
			return "yes", name
		}
		tip, e := git(ctx, r, "rev-parse", "--verify", ref)
		if e != nil {
			continue
		}
		if base == tip {
			state = "no"
			continue
		}
		// Preserve the original whole-patch proof even for non-linear histories.
		if result := squashed(ctx, r, base, h, tip); result == "yes" {
			return result, name
		} else if result == "no" {
			state = "no"
		}
		if runtime.GOOS == "darwin" {
			if source := linearHistory(ctx, r, base, h, 64); len(source) > 1 && rebased(ctx, r, base, h, tip, source) {
				return "yes", name
			}
		}

	}
	return state, name
}
func (s *scanner) oldBranches(ctx context.Context, r string, c appdir.Config) []Branch {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	args := []string{"for-each-ref", "--format=%(refname)%09%(objectname)%09%(committerdate:iso-strict)%09%(worktreepath)%09%(symref)"}
	for _, p := range s.plugins {
		if p.BranchPrefix != "" {
			args = append(args, "refs/heads/"+p.BranchPrefix)
		}
	}
	if len(args) == 2 {
		return nil
	}
	out, e := git(ctx, r, args...)
	if e != nil || out == "" {
		return nil
	}
	name := defaultName(ctx, r)
	if name == "" {
		return nil
	}
	var result []Branch
	for _, line := range strings.Split(out, "\n") {
		if ctx.Err() != nil {
			break
		}
		f := strings.Split(line, "\t")
		if len(f) != 5 || f[3] != "" || f[4] != "" || !strings.HasPrefix(f[0], "refs/heads/") {
			continue
		}
		n := strings.TrimPrefix(f[0], "refs/heads/")
		if n == name {
			continue
		}
		t, e := time.Parse(time.RFC3339, f[2])
		if e != nil || time.Since(t) < 720*time.Hour {
			continue
		}
		for _, p := range s.plugins {
			if p.BranchPrefix == "" || !strings.HasPrefix(n, p.BranchPrefix) || disabled(c, p.ID) {
				continue
			}
			b := Branch{ID: fmt.Sprintf("%x", sha256.Sum256([]byte(r+"\x00"+n))), Repo: r, Name: n, Agent: p.ID, Head: f[1], UpdatedAt: t}
			b.Merged, b.MergedInto = merged(ctx, r, b.Head)
			if b.Merged != "yes" {
				b.Protected = "未确认合并"
			}
			if Protected(c.Protect, Item{Path: r, Project: Project{Root: r}}) {
				b.Protected = "白名单"
			}
			result = append(result, b)
			break
		}
	}
	return result
}
func (b Branch) Delete(ctx context.Context, c appdir.Config) error {
	if real, e := filepath.EvalSymlinks(b.Repo); e == nil && real == b.Repo && realDir(filepath.Join(real, ".git")) {
		for _, v := range newScanner().oldBranches(ctx, b.Repo, c) {
			if v.ID == b.ID && v.Head == b.Head && v.Name == b.Name && v.Protected == "" && b.Protected == "" {
				_, e := git(ctx, b.Repo, "update-ref", "--no-deref", "-d", "refs/heads/"+b.Name, b.Head)
				return e
			}
		}
	}
	return errors.New("分支已变化或受保护")
}

var oid = regexp.MustCompile("^[a-f0-9]{40}([a-f0-9]{24})?$")

// git disables replacement objects, lazy fetching and network transports.
// Check the exact type before reading the entire object (no tag peeling).
func readableCommit(ctx context.Context, repo, head string) bool {
	kind, err := git(ctx, repo, "cat-file", "-t", head)
	if err != nil || kind != "commit" {
		return false
	}
	_, err = git(ctx, repo, "cat-file", "commit", head)
	return err == nil
}

// A zero old OID alone does not protect a dangling symbolic ref.
// On older Git check loose, symbolic and packed refs separately.
func branchAbsent(ctx context.Context, repo, ref string) bool {
	_, err := git(ctx, repo, "show-ref", "--exists", ref)
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return false
	}
	if exit.ExitCode() == 2 {
		return true
	}
	if exit.ExitCode() != 129 {
		return false
	}
	if _, err = os.Lstat(filepath.Join(repo, ".git", ref)); !os.IsNotExist(err) {
		return false
	}
	for _, args := range [][]string{{"symbolic-ref", "--quiet", "--no-recurse", ref}, {"show-ref", "--verify", "--quiet", ref}} {
		if _, err = git(ctx, repo, args...); !errors.As(err, &exit) || exit.ExitCode() != 1 {
			return false
		}
	}
	return true
}

func RestoreBranch(repo, name, head string) error {
	if !oid.MatchString(head) || !realDir(filepath.Join(repo, ".git")) {
		return errors.New("分支记录无效")
	}
	ctx := context.Background()
	if _, e := git(ctx, repo, "check-ref-format", "refs/heads/"+name); e != nil {
		return e
	}
	if !readableCommit(ctx, repo, head) || !branchAbsent(ctx, repo, "refs/heads/"+name) {
		return errors.New("分支已变化或受保护")
	}
	_, e := git(ctx, repo, "update-ref", "--no-deref", "refs/heads/"+name, head, strings.Repeat("0", len(head)))
	return e
}
func disabled(c appdir.Config, id string) bool { v, ok := c.Preferences.Agents[id]; return ok && !v }

// BranchPresent distinguishes a missing reference from a failed lookup.
// Older Git versions without show-ref --exists leave the result unknown.
func BranchPresent(ctx context.Context, repo, name string) (present, known bool) {
	if ctx.Err() != nil || !filepath.IsAbs(repo) || !realDir(filepath.Join(repo, ".git")) {
		return false, false
	}
	ref := "refs/heads/" + name
	if _, err := git(ctx, repo, "check-ref-format", ref); err != nil {
		return false, false
	}
	_, err := git(ctx, repo, "show-ref", "--exists", ref)
	if err == nil {
		return true, true
	}
	var exit *exec.ExitError
	return false, errors.As(err, &exit) && exit.ExitCode() == 2
}

// Keep the complete commit list, including empty commits. A merge, a
// truncated walk, or a range not rooted at base cannot prove a rebase.
func linearHistory(ctx context.Context, repo, base, tip string, limit int) []string {
	out, err := git(ctx, repo, "rev-list", "--parents", fmt.Sprintf("--max-count=%d", limit+1), tip, "^"+base)
	if err != nil {
		return nil
	}
	var ids []string
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) != 2 || f[0] != tip || len(ids) >= limit {
			return nil
		}
		ids = append(ids, tip)
		tip = f[1]
	}
	if tip != base {
		return nil
	}
	return ids
}

// Compare full commits, not just the paths touched on the topic branch.
// Each matching patch consumes a distinct non-merge target commit.
func rebased(ctx context.Context, repo, base, head, tip string, source []string) bool {
	patches := func(to string, ids []string) []string {
		log, err := git(ctx, repo, "log", "--no-merges", "-1001", "--no-show-signature", "--no-renames", "--no-ext-diff", "--no-textconv", "--binary", "--format=commit %H", "-p", base+".."+to, "--")
		if err != nil || len(log) > 16<<20 || strings.Count("\n"+log, "\ncommit ") > 1000 {
			return nil
		}
		out, err := gitInput(ctx, repo, log+"\n", "patch-id", "--verbatim")
		if err != nil {
			return nil
		}
		var result []string
		for _, line := range strings.Split(out, "\n") {
			f := strings.Fields(line)
			if len(f) != 2 || !oid.MatchString(f[1]) || ids != nil && (len(result) >= len(ids) || f[1] != ids[len(result)]) {
				return nil
			}
			result = append(result, f[0])
		}
		if ids != nil && len(result) != len(ids) {
			return nil
		}
		return result
	}
	want := patches(head, source)
	if len(want) == 0 {
		return false
	}
	available := map[string]int{}
	for _, id := range patches(tip, nil) {
		available[id]++
	}
	for _, id := range want {
		if available[id] == 0 {
			return false
		}
		available[id]--
	}
	return ctx.Err() == nil
}

func squashed(ctx context.Context, r, base, h, tip string) string {
	files, e := git(ctx, r, "diff", "--no-renames", "--no-ext-diff", "--no-textconv", "--name-only", "-z", base, h)
	if e != nil || files == "" || len(files) > 128<<10 || strings.Count(files, "\x00") > 4096 {
		return "unknown"
	}
	paths := strings.Split(strings.TrimSuffix(files, "\x00"), "\x00")
	diff, e := git(ctx, r, "diff", "--no-renames", "--no-ext-diff", "--no-textconv", "--binary", base, h)
	if e != nil || diff == "" || len(diff) > 8<<20 {
		return "unknown"
	}
	id, e := gitInput(ctx, r, diff+"\n", "patch-id", "--stable")
	if e != nil || len(strings.Fields(id)) != 2 {
		return "unknown"
	}
	args := []string{"log", "--no-show-signature", "--no-renames", "--no-ext-diff", "--no-textconv", "--binary", "--format=commit %H", "-p", "-1001", base + ".." + tip, "--"}
	log, e := git(ctx, r, append(args, paths...)...)
	if e != nil || len(log) > 16<<20 || strings.Count("\n"+log, "\ncommit ") > 1000 {
		return "unknown"
	}
	ids, e := gitInput(ctx, r, log+"\n", "patch-id", "--stable")
	if e != nil {
		return "unknown"
	}
	for _, line := range strings.Split(ids, "\n") {
		if strings.HasPrefix(line, strings.Fields(id)[0]+" ") {
			return "yes"
		}
	}
	return "no"
}

// RestoredBranch verifies the exact direct reference without changing it.
func RestoredBranch(repo, name, head string) bool {
	if !oid.MatchString(head) || !realDir(filepath.Join(repo, ".git")) {
		return false
	}
	ctx := context.Background()
	ref := "refs/heads/" + name
	if _, err := git(ctx, repo, "check-ref-format", ref); err != nil {
		return false
	}
	out, err := git(ctx, repo, "for-each-ref", "--format=%(refname) %(objectname) %(symref)", ref)
	return err == nil && out == ref+" "+head+" " && readableCommit(ctx, repo, head)
}
