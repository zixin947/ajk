//go:build darwin || linux

package trash

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
)

func device(path string) (uint64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	return uint64(info.Sys().(*syscall.Stat_t).Dev), nil
}

func destination(path string) (string, string, error) {
	home, err := appdir.HomeTrash()
	if err != nil {
		return "", "", err
	}
	dev, err := device(path)
	if err != nil {
		return "", "", err
	}
	base := home
	for {
		d, err := device(base)
		if os.IsNotExist(err) && filepath.Dir(base) != base {
			base = filepath.Dir(base)
			continue
		}
		if err != nil {
			return "", "", err
		}
		if dev == d {
			return home, path, nil
		}
		break
	}
	top := filepath.Dir(path)
	for {
		d, err := device(top)
		if err != nil {
			return "", "", err
		}
		if d != dev {
			return "", "", errors.New("cannot trash mount root")
		}
		parent := filepath.Dir(top)
		if parent == top {
			break
		}
		d, err = device(parent)
		if err != nil {
			return "", "", err
		}
		if d != dev {
			break
		}
		top = parent
	}
	rel, err := filepath.Rel(top, path)
	return appdir.VolumeTrash(top), rel, err
}

func privateDir(dir string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) || info.Mode().Perm()&0077 != 0 {
		return errors.New("unsafe trash directory")
	}
	return nil
}

func move(path string, before func(string) error) (string, error) {
	return moveWithRename(path, func(src, dst string) error {
		if e := before(dst); e != nil {
			return e
		}
		return os.Rename(src, dst)
	})
}

func moveWithRename(path string, rename func(string, string) error) (string, error) {
	dir, original, err := destination(path)
	if err != nil {
		return "", err
	}
	if rel, e := filepath.Rel(path, dir); e == nil && filepath.IsLocal(rel) {
		return "", errors.New("trash inside source")
	}
	if err := privateDir(dir); err != nil {
		return "", err
	}
	name := rand.Text() + "-" + filepath.Base(path)
	if len(name) > 240 {
		name = rand.Text() + filepath.Ext(path)
		if len(name) > 240 {
			name = rand.Text()
		}
	}
	files := dir
	if runtime.GOOS == "linux" {
		files = filepath.Join(dir, "files")
		info := filepath.Join(dir, "info")
		for _, d := range []string{files, info} {
			if err := privateDir(d); err != nil {
				return "", err
			}
		}
		metadata := filepath.Join(info, name+".trashinfo")
		if err := writeInfo(metadata, original); err != nil {
			return "", err
		}
		defer func() {
			if err != nil {
				os.Remove(metadata)
			}
		}()
	}
	dest := filepath.Join(files, name)
	// EXDEV is terminal. Never fall back to copying.
	err = rename(path, dest)
	if err != nil {
		return "", err
	}
	return dest, nil
}

func writeInfo(path, original string) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".info-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	escaped := (&url.URL{Path: original}).EscapedPath()
	_, err = fmt.Fprintf(f, "[Trash Info]\nPath=%s\nDeletionDate=%s\n", escaped, time.Now().Format("2006-01-02T15:04:05"))
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Link(f.Name(), path)
}

func Restore(src, dst string) error {
	if !filepath.IsAbs(dst) || filepath.Clean(dst) != dst {
		return errors.New("原路径异常")
	}
	parent := filepath.Dir(dst)
	real, e := filepath.EvalSymlinks(parent)
	if e != nil || real != parent {
		return errors.New("原目录不存在或已改变")
	}
	base, _, e := destination(parent)
	if e != nil {
		return e
	}
	files := base
	if runtime.GOOS == "linux" {
		files = filepath.Join(base, "files")
	}
	name := filepath.Base(src)
	if filepath.Dir(src) != files || !regexp.MustCompile(`^[A-Z2-7]{26}[-.]`).MatchString(name) {
		return errors.New("回收站来源异常")
	}
	if info, e := os.Lstat(src); e != nil || (!info.Mode().IsRegular() && !info.IsDir()) {
		return errors.New("回收站文件不可用")
	}
	if e := exclusive(src, dst); e != nil {
		return fmt.Errorf("无法还原，不覆盖已有文件: %w", e)
	}
	if runtime.GOOS == "linux" {
		if err := os.Remove(filepath.Join(base, "info", name+".trashinfo")); err != nil {
			return fmt.Errorf("文件已恢复，但回收站元数据未清除: %w", err)
		}
	}
	return nil
}

// FinishRestore completes a Linux rename interrupted before metadata removal.
// The caller has verified the restored object's fingerprint and stage marker.
func FinishRestore(src, dst string) error {
	if runtime.GOOS != "linux" {
		return nil
	}
	base, original, err := destination(dst)
	if err != nil {
		return err
	}
	name := filepath.Base(src)
	if filepath.Dir(src) != filepath.Join(base, "files") || !regexp.MustCompile(`^[A-Z2-7]{26}[-.]`).MatchString(name) {
		return errors.New("回收站来源异常")
	}
	if _, err = os.Lstat(src); !os.IsNotExist(err) {
		return errors.New("回收站来源异常")
	}
	// XDG_DATA_HOME may itself be a symlink. Anchor below its resolved
	// directory but reject redirections of Trash, info or the metadata file.
	parent, err := filepath.EvalSymlinks(filepath.Dir(base))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	info := filepath.Join(parent, filepath.Base(base), "info", name+".trashinfo")
	st, err := os.Lstat(info)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	real, err := filepath.EvalSymlinks(info)
	if err != nil || real != info || !st.Mode().IsRegular() || st.Size() > 65536 {
		return errors.New("回收站来源异常")
	}
	data, err := os.ReadFile(info)
	if err != nil {
		return err
	}
	prefix := "[Trash Info]\nPath=" + (&url.URL{Path: original}).EscapedPath() + "\nDeletionDate="
	if !strings.HasPrefix(string(data), prefix) {
		return errors.New("回收站来源异常")
	}
	if _, err := time.Parse("2006-01-02T15:04:05", strings.TrimSuffix(strings.TrimPrefix(string(data), prefix), "\n")); err != nil {
		return errors.New("回收站来源异常")
	}
	if err = os.Remove(info); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("文件已恢复，但回收站元数据未清除: %w", err)
	}
	return nil
}
