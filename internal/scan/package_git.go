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
	return verifyPinnedCheckout(ctx, repo, cargo, "")
}
func verifyPinnedCheckout(ctx context.Context, repo string, cargo bool, cache string) error {
	uv, npm := cache == "uv", cache == "npm"
	unknown := errors.New("无法核实包的 Git 检出状态")
	dirty := errors.New("包检出有未提交改动或额外文件")
	meta := filepath.Join(repo, ".git")
	if !realDir(meta) || !marker(meta, "HEAD") || !marker(meta, "index") {
		return unknown
	}
	for _, name := range []string{"index.lock", "MERGE_HEAD", "rebase-apply", "rebase-merge", "CHERRY_PICK_HEAD", "BISECT_START", "sequencer", "REVERT_HEAD", "commondir", "worktrees", "info/grafts", "shallow"} {
		if name == "shallow" && npm && marker(meta, name) {
			shallow, err := git(ctx, repo, "rev-parse", "--is-shallow-repository")
			if err == nil && shallow == "true" {
				continue
			}
		}
		if _, e := os.Lstat(filepath.Join(meta, name)); !os.IsNotExist(e) {
			return unknown
		}
	}
	objects, ok := swiftObjects(repo, cargo)
	if !ok {
		return unknown
	}
	run := func(args ...string) (string, error) { return gitInputObjects(ctx, repo, "", objects, args...) }
	top, e := run("rev-parse", "--show-toplevel")
	if e != nil || top != repo {
		return unknown
	}
	head, e := run("rev-parse", "--verify", "HEAD^{commit}")
	if e != nil || !oid.MatchString(head) || cargo && !strings.HasPrefix(head, filepath.Base(repo)) {
		return unknown
	}
	// The Cargo path pins this commit. Other branches must not contain unique work.
	args := []string{"rev-list", "--max-count=1", "--all", "--not", "--remotes"}
	if npm {
		// A previous local commit may only survive in a reflog.
		args = []string{"rev-list", "--max-count=1", "--reflog", "--all", "--not", "--remotes"}
		mirror, valid := npmRefs(ctx, repo, head)
		if !valid {
			return unknown
		}
		if mirror {
			args = append(args, "--branches", "--tags")
		}
	} else if cargo || uv {
		args = append(args, head)
	} else {
		args = append(args, "--not", head)
	}
	local, e := run(args...)
	if e != nil || local != "" {
		return errors.New("检出含本地提交或缺少远端跟踪依据")
	}
	tree, e := run("ls-tree", "-rz", "--full-tree", head)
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
	index, e := run("ls-files", "--stage", "-v", "-z")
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
		if uv && rel == ".ok" && tracked[rel] == "" && emptyMarker(path) {
			return nil
		}
		if cargo && rel == ".cargo-ok" {
			return nil
		}
		st, e := d.Info()
		if e != nil || !st.Mode().IsRegular() || strings.ContainsAny(rel, "\r\n") || strings.HasPrefix(rel, "\"") {
			return unknown
		}
		attrs := tracked[rel]
		if attrs == "" && finderFile(d) {
			return nil
		}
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
	hashes, e := gitInputObjects(ctx, repo, input.String(), objects, "hash-object", "--no-filters", "--stdin-paths")
	if e != nil || hashes != strings.Join(want, "\n") {
		return dirty
	}
	return nil
}

// SwiftPM uses shared clones. Only trust a sibling mirror in the same
// DerivedData project. After staging Git's absolute alternate points to
// the old path, so supply the verified temporary location to this child only.
func swiftObjects(repo string, cargo bool) (string, bool) {
	file := filepath.Join(repo, ".git/objects/info/alternates")
	if _, err := os.Lstat(file); os.IsNotExist(err) {
		return "", true
	}
	if cargo {
		return "", false
	}
	raw := pointer(file)
	if !filepath.IsAbs(raw) || filepath.Clean(raw) != raw || strings.ContainsAny(raw, ":\r\n") || filepath.Base(raw) != "objects" {
		return "", false
	}
	project := filepath.Dir(filepath.Dir(filepath.Dir(repo)))
	original := project
	if name, _, ok := strings.Cut(filepath.Base(project), ".ajk-deleting-"); ok && strings.HasPrefix(name, ".") {
		original = filepath.Join(filepath.Dir(project), strings.TrimPrefix(name, "."))
		if _, err := os.Lstat(original); !os.IsNotExist(err) {
			return "", false
		}
	}
	if filepath.Dir(filepath.Dir(raw)) != filepath.Join(original, "SourcePackages/repositories") {
		return "", false
	}
	mirror := filepath.Join(project, "SourcePackages/repositories", filepath.Base(filepath.Dir(raw)))
	objects := filepath.Join(mirror, "objects")
	if !realDir(objects) || !sameVolume(repo, objects) || !marker(mirror, "HEAD") {
		return "", false
	}
	for _, path := range []string{"info/alternates", "info/http-alternates"} {
		if _, e := os.Lstat(filepath.Join(objects, path)); !os.IsNotExist(e) {
			return "", false
		}
	}
	return objects, true
}
