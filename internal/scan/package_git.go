package scan

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Read-only plumbing only. No status/diff conversion, external filters,
// hooks or textconv. Compare HEAD, index, executable bits and raw bytes;
// even ignored or assume-unchanged working files must be accounted for.
func verifyCheckout(ctx context.Context, repo string, cargo bool) error {
	unknown := errors.New("无法核实包的 Git 检出状态")
	dirty := errors.New("包检出有未提交改动或额外文件")
	meta := filepath.Join(repo, ".git")
	if !realDir(meta) || !marker(meta, "HEAD") || !marker(meta, "index") {
		return unknown
	}
	for _, name := range []string{"index.lock", "MERGE_HEAD", "rebase-apply", "rebase-merge", "CHERRY_PICK_HEAD", "BISECT_START", "sequencer", "REVERT_HEAD", "commondir", "worktrees", "objects/info/alternates", "info/grafts", "shallow"} {
		if _, e := os.Lstat(filepath.Join(meta, name)); !os.IsNotExist(e) {
			return unknown
		}
	}
	top, e := git(ctx, repo, "rev-parse", "--show-toplevel")
	if e != nil || top != repo {
		return unknown
	}
	head, e := git(ctx, repo, "rev-parse", "--verify", "HEAD^{commit}")
	if e != nil || !oid.MatchString(head) || cargo && !strings.HasPrefix(head, filepath.Base(repo)) {
		return unknown
	}
	// The Cargo path pins this commit. Other branches must not contain unique work.
	args := []string{"rev-list", "--max-count=1", "--all", "--not", "--remotes"}
	if cargo {
		args = append(args, head)
	} else {
		args = append(args, "--not", head)
	}
	local, e := git(ctx, repo, args...)
	if e != nil || local != "" {
		return errors.New("检出含本地提交或缺少远端跟踪依据")
	}
	tree, e := git(ctx, repo, "ls-tree", "-rz", "--full-tree", head)
	if e != nil {
		return unknown
	}
	tracked := map[string]string{}
	for _, line := range strings.Split(strings.TrimSuffix(tree, "\x00"), "\x00") {
		if line == "" {
			continue
		}
		attrs, path, ok := strings.Cut(line, "\t")
		f := strings.Fields(attrs)
		if !ok || len(f) != 3 || f[1] != "blob" || f[0] != "100644" && f[0] != "100755" || !oid.MatchString(f[2]) {
			return unknown
		}
		tracked[path] = f[0] + " " + f[2]
	}
	index, e := git(ctx, repo, "ls-files", "--stage", "-v", "-z")
	if e != nil {
		return unknown
	}
	count := 0
	for _, line := range strings.Split(strings.TrimSuffix(index, "\x00"), "\x00") {
		if line == "" {
			continue
		}
		attrs, path, ok := strings.Cut(line, "\t")
		if !ok || tracked[path] == "" || attrs != "H "+tracked[path]+" 0" {
			return dirty
		}
		count++
	}
	if count != len(tracked) {
		return dirty
	}
	var input strings.Builder
	var want []string
	e = filepath.WalkDir(repo, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if path == meta {
			return fs.SkipDir
		}
		if d.IsDir() {
			return nil
		}
		rel := filepath.ToSlash(strings.TrimPrefix(path, repo+string(filepath.Separator)))
		if cargo && rel == ".cargo-ok" {
			return nil
		}
		st, e := d.Info()
		if e != nil || !st.Mode().IsRegular() || strings.ContainsAny(rel, "\r\n") || strings.HasPrefix(rel, "\"") {
			return unknown
		}
		attrs := tracked[rel]
		if attrs == "" || strings.HasPrefix(attrs, "100755") != (st.Mode().Perm()&0100 != 0) {
			return dirty
		}
		input.WriteString(rel + "\n")
		want = append(want, attrs[7:])
		delete(tracked, rel)
		return nil
	})
	if e != nil {
		return e
	}
	if len(tracked) != 0 {
		return dirty
	}
	hashes, e := gitInput(ctx, repo, input.String(), "hash-object", "--no-filters", "--stdin-paths")
	if e != nil || hashes != strings.Join(want, "\n") {
		return dirty
	}
	return nil
}
