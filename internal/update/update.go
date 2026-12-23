// Package update updates only binaries enrolled by the user-local installer.
package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
)

const base = "https://github.com/zixin947/ajk/releases/latest/download/"

func managed(exe, home string) bool {
	expected := appdir.LocalCLI(home)
	real, e := filepath.EvalSymlinks(expected)
	if e != nil || exe != real || filepath.Dir(real) != filepath.Dir(expected) {
		return false
	}
	marker, e := os.ReadFile(exe + ".install")
	return e == nil && string(marker) == "ajk-local-v1\n"
}
func download(name string, limit int64) ([]byte, error) {
	client := http.Client{Timeout: 2 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 8 || r.URL.Scheme != "https" || !(r.URL.Hostname() == "github.com" || strings.HasSuffix(r.URL.Hostname(), ".githubusercontent.com")) {
			return errors.New("拒绝下载重定向")
		}
		return nil
	}}
	resp, e := client.Get(base + name)
	if e != nil {
		return nil, e
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("下载失败 %d", resp.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if int64(len(b)) > limit {
		return nil, errors.New("更新文件过大")
	}
	return b, e
}
func Run() error {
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
	return update(exe, download)
}

func update(exe string, download func(string, int64) ([]byte, error)) error {
	name := "ajk-" + runtime.GOOS + "-" + runtime.GOARCH + ".tar.gz"
	sums, e := download("SHA256SUMS", 64<<10)
	if e != nil {
		return e
	}
	digest := ""
	for _, line := range strings.Split(string(sums), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[1] == name {
			if digest != "" {
				return errors.New("校验记录重复")
			}
			digest = fields[0]
		}
	}
	if digest == "" {
		return errors.New("最新版本没有这个平台的安装包")
	}
	if len(digest) != 64 {
		return errors.New("平台校验值格式错误")
	}
	data, e := download(name, 128<<20)
	if e != nil {
		return e
	}
	return replace(exe, data, digest)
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
