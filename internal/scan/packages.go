package scan

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/zixin947/ajk/internal/safety/check"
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
	if root := i.packageRoot(); root != "" && path != root && strings.HasPrefix(path, root+string(filepath.Separator)) {
		return ""
	}
	return i.EntryReason(name)
}

func (i *Item) CheckPackages(ctx context.Context) error {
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
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	info, err := check.Capture(i.Path)
	if err != nil {
		return err
	}
	if !realDir(root) || !sameVolume(filepath.Dir(i.Path), i.Path) {
		return errors.New("包目录不是本地真实目录")
	}
	var repos []string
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
				repos = append(repos, path)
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
			var mark struct {
				V int `json:"v"`
			}
			if !crateName.MatchString(d.Name()) || !marker(path, "Cargo.toml") || json.Unmarshal([]byte(pointer(ok)), &mark) != nil || mark.V != 1 {
				return errors.New("无法核实 Cargo 包解包标记或清单")
			}
			return nil
		}
		st, e := os.Lstat(ok)
		if !revisionName.MatchString(d.Name()) || e != nil || !st.Mode().IsRegular() || st.Size() != 0 {
			return errors.New("无法核实 Cargo Git 检出标记")
		}
		repos = append(repos, path)
		return nil
	})
	if err != nil {
		return err
	}
	for _, repo := range repos {
		if err := verifyCheckout(ctx, repo, i.Tool == "cargo-checkouts"); err != nil {
			return err
		}
	}
	return nil
}
