// Package update handles managed CLI and macOS app updates.
package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"

	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
)

func managed(exe, home string) bool {
	expected := appdir.LocalCLI(home)
	real, e := filepath.EvalSymlinks(expected)
	if e != nil || exe != real || filepath.Dir(real) != filepath.Dir(expected) {
		return false
	}
	marker, e := os.ReadFile(exe + ".install")
	return e == nil && string(marker) == "ajk-local-v1\n"
}
func Run(current string, out io.Writer) error {
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	home, e := os.UserHomeDir()
	if e != nil {
		return e
	}
	home, e = filepath.EvalSymlinks(home)
	if e != nil {
		return e
	}
	if !managed(exe, home) {
		return errors.New("非安装脚本管理的程序，请使用原包管理器或安装渠道更新")
	}
	var tag string
	_, e = fetch(origin+releases+"latest", &tag, 0, nil, 30*time.Second)
	if e != nil {
		return e
	}
	if tag == "" || version.MatchString(current) && !newer(tag, current) {
		fmt.Fprintln(out, "已经是最新版", current)
		return nil
	}
	if e = update(exe, files(tag, nil)); e == nil {
		fmt.Fprintln(out, "已更新到", tag)
	}
	return e
}

func update(exe string, download func(string, int64) ([]byte, error)) error {
	name := "ajk-" + runtime.GOOS + "-" + runtime.GOARCH + ".tar.gz"
	sums, e := download("SHA256SUMS", 64<<10)
	if e != nil {
		return e
	}
	hash, e := digest(sums, name)
	if e != nil {
		return e
	}
	data, e := download(name, 128<<20)
	if e != nil {
		return e
	}
	return replace(exe, data, hash)
}
func digest(sums []byte, name string) (string, error) {
	digest := ""
	for _, line := range strings.Split(string(sums), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[1] == name {
			if digest != "" {
				return "", errors.New("校验记录重复")
			}
			digest = fields[0]
		}
	}
	if digest == "" {
		return "", errors.New("最新版本没有这个平台的安装包")
	}
	if len(digest) != 64 {
		return "", errors.New("平台校验值格式错误")
	}
	return digest, nil
}
func replace(exe string, data []byte, digest string) error {
	if fmt.Sprintf("%x", sha256.Sum256(data)) != digest {
		return errors.New("SHA256 校验失败")
	}
	gz, e := gzip.NewReader(bytes.NewReader(data))
	if e != nil {
		return e
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	header, e := tr.Next()
	if e != nil {
		return e
	}
	if header.Name != filepath.Base(exe) || header.Typeflag != tar.TypeReg || header.Size <= 0 || header.Size > 256<<20 {
		return errors.New("压缩包内容异常")
	}
	f, e := os.CreateTemp(filepath.Dir(exe), ".ajk-update-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = io.Copy(f, tr)
	if e == nil {
		e = f.Chmod(0755)
	}
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	if _, e = tr.Next(); e != io.EOF {
		return errors.New("压缩包包含额外文件")
	}
	return os.Rename(f.Name(), exe)
}
