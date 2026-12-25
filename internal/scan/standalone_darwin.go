package scan

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

func init() {
	standaloneTargets = codexReleases
	releaseBoundary = codexBoundary
}

// Use birth time, not the mutable timestamp of the containing directory.
// Finder can update directory times by adding .DS_Store. File ctime still
// detects an edit followed by restoration of the original mtime.
func codexBoundary(root string) (func(fs.DirEntry) bool, error) {
	alias, e := os.Lstat(filepath.Join(root, "codex"))
	if e != nil || alias.Mode()&fs.ModeSymlink == 0 {
		return nil, errors.New("缺少安装链接")
	}
	ts := alias.Sys().(*syscall.Stat_t).Birthtimespec
	if ts.Sec <= 0 {
		return nil, errors.New("无法核实安装时间")
	}
	installed := time.Unix(ts.Sec, ts.Nsec)
	return func(d fs.DirEntry) bool {
		info, e := d.Info()
		if e != nil {
			return false
		}
		st := info.Sys().(*syscall.Stat_t)
		born, changed := st.Birthtimespec, st.Ctimespec
		if born.Sec <= 0 || time.Unix(born.Sec, born.Nsec).After(installed) {
			return false
		}
		return d.IsDir() || changed.Sec > 0 && !time.Unix(changed.Sec, changed.Nsec).After(installed) && !info.ModTime().After(installed)
	}, nil
}

var codexVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(-alpha(\.[0-9]+){0,2}|-beta(\.[0-9]+)?)?$`)

func codexPackage(path, name string, device int32) string {
	var meta struct{ Version, Target, Entrypoint string }
	if !realDir(path) || json.Unmarshal([]byte(pointer(filepath.Join(path, "codex-package.json"))), &meta) != nil || !codexVersion.MatchString(meta.Version) || meta.Version+"-"+meta.Target != name || meta.Entrypoint != "bin/codex" {
		return ""
	}
	switch meta.Target {
	case "aarch64-apple-darwin", "x86_64-apple-darwin", "aarch64-unknown-linux-musl", "x86_64-unknown-linux-musl":
	default:
		return ""
	}
	alias := filepath.Join(path, "codex")
	if dst, e := os.Readlink(alias); e != nil || dst != "bin/codex" || !realDir(filepath.Join(path, "bin")) || !executableFile(filepath.Join(path, "bin/codex")) {
		return ""
	}
	err := filepath.WalkDir(path, func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		st, e := d.Info()
		if e != nil {
			return e
		}
		if st.Sys().(*syscall.Stat_t).Dev != device || p != alias && !st.IsDir() && !st.Mode().IsRegular() {
			return errors.New("未知发行包内容")
		}
		return nil
	})
	if err != nil {
		return ""
	}
	return meta.Version
}
func codexReleases(home, original, stage string) []Item {
	base := filepath.Join(home, ".codex/packages/standalone")
	dir := filepath.Join(base, "releases")
	if !realDir(dir) {
		return nil
	}
	if _, e := os.Lstat(filepath.Join(base, "install.lock.d")); !os.IsNotExist(e) {
		return nil
	}
	var vol unix.Statfs_t
	if unix.Statfs(dir, &vol) != nil || vol.Flags&unix.MNT_LOCAL == 0 {
		return nil
	}
	info, e := os.Lstat(dir)
	if e != nil {
		return nil
	}
	dev := info.Sys().(*syscall.Stat_t).Dev
	link := filepath.Join(base, "current")
	if _, e := os.Readlink(link); e != nil {
		return nil
	}
	target, e := filepath.EvalSymlinks(link)
	if e != nil || filepath.Dir(target) != dir {
		return nil
	}
	parts := strings.Split(pointer(filepath.Join(base, "selection-history")), "\n")
	if len(parts) != 3 || parts[0] != filepath.Base(target) || parts[1] == "" || parts[1] == parts[0] || filepath.Base(parts[1]) != parts[1] || parts[1] == "." || parts[1] == ".." {
		return nil
	}
	cmd := exec.Command("/usr/bin/stat", "-f", "%d %i %Fc", link)
	cmd.Env = []string{"LC_ALL=C"}
	id, e := cmd.Output()
	if e != nil || strings.TrimSpace(string(id)) != parts[2] {
		return nil
	}
	if codexPackage(target, parts[0], dev) == "" || codexPackage(filepath.Join(dir, parts[1]), parts[1], dev) == "" {
		return nil
	}
	entries, e := os.ReadDir(dir)
	if e != nil {
		return nil
	}
	var items []Item
	for _, d := range entries {
		if !d.IsDir() {
			continue
		}
		name := d.Name()
		actual := filepath.Join(dir, name)
		if actual == stage {
			name = filepath.Base(original)
		}
		if name == parts[0] || name == parts[1] || strings.HasPrefix(name, ".") {
			continue
		}
		if v := codexPackage(actual, name, dev); v != "" {
			items = append(items, agentArtifact(home, "codex", filepath.Join(dir, name), v))
		}
	}
	return items
}
