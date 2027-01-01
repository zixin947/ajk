package scan

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"github.com/zixin947/ajk/internal/safety/check"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var cargoRegistry = regexp.MustCompile(`^[A-Za-z0-9_.-]+-[a-f0-9]{16}$`)
var crateName = regexp.MustCompile(`^[A-Za-z0-9_-]+-[0-9]+\.[0-9]+\.[0-9]+([-+][A-Za-z0-9.+-]+)?$`)
var checkoutName = regexp.MustCompile(`^[^/]+-[a-f0-9]{16}(-shallow)?$`)
var revisionName = regexp.MustCompile(`^[a-f0-9]{7,64}$`)

func (i *Item) packageRoot() string {
	if i.Kind != ToolCache {
		return ""
	}
	switch i.Tool {
	case "xcode-derived":
		return filepath.Join(i.Path, "SourcePackages/checkouts")
	case "cargo-registry-src", "cargo-checkouts", "cargo-registry-cache":
		return i.Path
	}
	return ""
}

// Package files may have names that would be sensitive outside a verified
// distribution. CheckPackages independently validates the whole boundary.
func (i *Item) EntryReasonAt(path, name string) string {
	if npmCacheEntry != nil && i.Kind == ToolCache && (i.Tool == "npm" || i.Tool == "npm-t3" || i.Tool == "npm-t3-codex") && (name == ".git" || name == "tmp" || strings.HasPrefix(name, "git-clone")) {
		if reason, handled := npmCacheEntry(i.Path, path); handled {
			return reason
		}
	}
	if name == ".git" && i.managedClone(path) {
		return ""
	}
	if root := i.packageRoot(); root != "" && path != root && strings.HasPrefix(path, root+string(filepath.Separator)) {
		return ""
	}
	if reason := i.EntryReason(name); reason != "" || platformEntry == nil {
		return reason
	}
	return platformEntry(i, path)
}

func (i *Item) CheckPackages(ctx context.Context) error {
	return i.CheckPackagesWithProgress(ctx, nil)
}

func (i *Item) CheckPackagesWithProgress(ctx context.Context, progress func(int, int)) error {
	if i.packageRoot() == "" && !i.AgentCleanup() {
		return nil
	}
	limit := 30 * time.Second
	if i.Tool == "cargo-registry-src" {
		// Include fixed per-entry overhead on large trees of tiny files.
		limit = 90*time.Second + time.Duration(min(max(i.Size.Bytes, 0)/(32<<20), 1710))*time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	if err := i.checkLayout(ctx); err != nil {
		return err
	}
	root := i.packageRoot()
	if root == "" {
		return nil
	}
	swift := i.Tool == "xcode-derived"
	if swift {
		for _, dir := range []string{filepath.Dir(root), root} {
			st, e := os.Lstat(dir)
			if os.IsNotExist(e) {
				return nil
			}
			if e != nil || !st.IsDir() || !sameVolume(i.Path, dir) {
				return errors.New("无法确认 Swift 包目录")
			}
		}
	}
	info, err := check.Capture(i.Path)
	if err != nil {
		return err
	}
	if !realDir(root) || !sameVolume(filepath.Dir(i.Path), i.Path) {
		return errors.New("包目录不是本地真实目录")
	}
	var repos, packages []string
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return errors.New("包目录含符号链接")
		}
		fp, e := check.Capture(path)
		if e != nil || fp.Device != info.Device {
			return errors.New("包目录跨设备或含非普通文件")
		}
		if root == path {
			return nil
		}
		if err := i.packageEntry(root, path, d); err != nil {
			return err
		}
		if i.Tool == "cargo-registry-src" && d.IsDir() && filepath.Dir(filepath.Dir(path)) == root {
			packages = append(packages, path)
			return filepath.SkipDir
		}
		if d.IsDir() && i.checkoutRoot(root, path) {
			repos = append(repos, path)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(packages) > 0 && progress != nil {
		progress(0, len(packages))
	}
	for n, pkg := range packages {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := checkCrate(ctx, root, pkg, info.Device); err != nil {
			return err
		}
		if progress != nil {
			progress(n+1, len(packages))
		}
	}
	for _, repo := range repos {
		err := verifyCheckout(ctx, repo, i.Tool == "cargo-checkouts")
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// Cargo's unpack_package recreates older extractions. Only recognize the
// documented historical forms, never a failed read or an unknown version.
func cargoSourceMark(path string) bool {
	st, e := os.Lstat(path)
	if e != nil || !st.Mode().IsRegular() || st.Size() > 8192 {
		return false
	}
	f, e := os.Open(path)
	if e != nil {
		return false
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, 8193))
	if e != nil || int64(len(b)) != st.Size() {
		return false
	}
	if len(b) == 0 || string(b) == "ok" {
		return true
	}
	var m struct {
		V uint32 `json:"v"`
	}
	return json.Unmarshal(b, &m) == nil && m.V == 1
}

// Published Cargo manifests normally have a normalized [package] table.
// Reject unfamiliar syntax rather than interpreting arbitrary TOML.
func cargoManifest(dir string) bool {
	if !marker(dir, "Cargo.toml") {
		return false
	}
	f, e := os.Open(filepath.Join(dir, "Cargo.toml"))
	if e != nil {
		return false
	}
	defer f.Close()
	s := bufio.NewScanner(io.LimitReader(f, 64<<10))
	var name, version string
	inPackage := false
	for s.Scan() {
		l := strings.TrimSpace(s.Text())
		if strings.HasPrefix(l, "[") {
			if inPackage {
				break
			}
			inPackage = l == "[package]"
		}
		if !inPackage {
			continue
		}
		k, v, ok := strings.Cut(l, "=")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		k = strings.TrimSpace(k)
		if k != "name" && k != "version" {
			continue
		}
		if len(v) < 3 || v[0] != v[len(v)-1] || v[0] != '"' && v[0] != '\'' {
			return false
		}
		if k == "name" {
			name = v[1 : len(v)-1]
		} else {
			version = v[1 : len(v)-1]
		}
		if name != "" && version != "" {
			return name+"-"+version == filepath.Base(dir)
		}
	}
	return false
}

// The size walk already visits every entry. Share its metadata and leave Git
// object and worktree reads to confirmation and both deletion checks.
func (i *Item) checkoutRoot(root, path string) bool {
	depth := strings.Count(strings.TrimPrefix(path, root), string(filepath.Separator))
	return i.Tool == "xcode-derived" && depth == 1 || i.Tool == "cargo-checkouts" && depth == 2
}
func checkoutStructure(path string) error {
	meta := filepath.Join(path, ".git")
	if !realDir(meta) || !marker(meta, "HEAD") || !marker(meta, "index") {
		return errors.New("无法核实包的 Git 检出状态")
	}
	return nil
}
func (i *Item) packageEntry(root, path string, d fs.DirEntry) error {
	if finderFile(d) {
		return nil
	}
	swift := i.Tool == "xcode-derived"
	rel := strings.TrimPrefix(path, root+string(filepath.Separator))
	parts := strings.SplitN(filepath.ToSlash(rel), "/", 4)
	if check.Synced(d.Name()) {
		return errors.New("同步盘")
	}
	if swift {
		if len(parts) == 1 {
			if !d.IsDir() || d.Name() == ".git" {
				return errors.New("Swift 检出目录含额外内容")
			}
			return checkoutStructure(path)
		}
		if strings.EqualFold(d.Name(), ".git") && (d.Name() != ".git" || len(parts) != 2 || !d.IsDir()) {
			return errors.New("嵌套 Git 仓库")
		}
		return nil
	}
	if len(parts) == 1 {
		valid := cargoRegistry.MatchString(d.Name())
		if i.Tool == "cargo-checkouts" {
			valid = checkoutName.MatchString(d.Name())
		}
		if !d.IsDir() || !valid {
			return errors.New("Cargo 缓存外层含未知文件或目录")
		}
		return nil
	}
	if i.Tool == "cargo-registry-cache" {
		if len(parts) != 2 || d.IsDir() || !strings.HasSuffix(d.Name(), ".crate") || !crateName.MatchString(strings.TrimSuffix(d.Name(), ".crate")) {
			return errors.New("Cargo 下载缓存含非 crate 文件")
		}
		return nil
	}
	if strings.EqualFold(d.Name(), ".git") {
		if d.Name() != ".git" || i.Tool != "cargo-checkouts" || len(parts) != 3 || !d.IsDir() {
			return errors.New("嵌套 Git 仓库")
		}
	}
	if len(parts) != 2 {
		return nil
	}
	if !d.IsDir() {
		return errors.New("Cargo 包目录外有额外文件")
	}
	ok := filepath.Join(path, ".cargo-ok")
	if i.Tool == "cargo-registry-src" {
		if !crateName.MatchString(d.Name()) || !cargoSourceMark(ok) || !cargoManifest(path) {
			return errors.New("无法核实 Cargo 包解包标记或清单")
		}
		return nil
	}
	st, e := os.Lstat(ok)
	if !revisionName.MatchString(d.Name()) || e != nil || !st.Mode().IsRegular() || st.Size() != 0 {
		return errors.New("无法核实 Cargo Git 检出标记")
	}
	return checkoutStructure(path)
}
func (i *Item) scanPackageEntry(path string, d fs.DirEntry, depth int) string {
	root := i.packageRoot()
	if root == "" {
		return ""
	}
	if i.Tool == "xcode-derived" {
		if path == root || path == filepath.Dir(root) {
			if !d.IsDir() || !sameVolume(i.Path, path) {
				return "无法确认 Swift 包目录"
			}
			return ""
		}
		if !strings.HasPrefix(path, root+string(filepath.Separator)) {
			return ""
		}
	}
	if d.Type()&fs.ModeSymlink != 0 {
		return "包目录含符号链接"
	}
	if !d.IsDir() && !d.Type().IsRegular() {
		return "包目录含非普通文件"
	}
	if d.IsDir() && !sameVolume(i.Path, path) {
		return "包目录跨设备"
	}
	// Within a source package only exceptional entries need inspection.
	if i.Tool == "cargo-registry-src" && depth > 2 && !strings.EqualFold(d.Name(), ".git") {
		if check.Synced(d.Name()) {
			return "同步盘"
		}
		return ""
	}
	if err := i.packageEntry(root, path, d); err != nil {
		return err.Error()
	}
	return ""
}
