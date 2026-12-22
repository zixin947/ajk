package scan

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"github.com/zixin947/ajk/internal/appdir"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func (s *scanner) tools() {
	home, e := filepath.EvalSymlinks(s.home)
	if e != nil {
		return
	}
	for tool, path := range appdir.ToolCaches(home) {
		info, e := os.Lstat(path)
		if e != nil || !info.IsDir() {
			continue
		}
		real, e := filepath.EvalSymlinks(path)
		if e != nil || real != path {
			continue
		}
		i := Item{Kind: ToolCache, Tool: tool, Path: path, ID: fmt.Sprintf("%x", sha256.Sum256([]byte(path))), Project: Project{Name: "开发工具缓存", Root: home}, Rebuildable: true, DeleteMode: OwnerCommand}
		if tool == "go-mod" {
			i.Notice = "Go 模块缓存清理后需重新下载，离线构建可能失败"
		}
		if tool == "bun" {
			i.Notice = "清理 Bun 全局存储后可能需要重新安装依赖"
		}
		bin, _, _ := strings.Cut(tool, "-")
		if _, e := exec.LookPath(bin); e != nil {
			i.Protected = "找不到所属工具"
		}
		s.result.Items = append(s.result.Items, i)
	}
}

// CacheRemaining uses the same accounting before and after the owner command.
func CacheRemaining(path string) (int64, error) {
	if _, e := os.Lstat(path); os.IsNotExist(e) {
		return 0, nil
	}
	r := Result{Items: []Item{{Kind: ToolCache, Path: path}}}
	measure(&r, func(int) {})
	if r.Items[0].Size.Status != "complete" {
		return 0, errors.New("清理后缓存大小未知")
	}
	return r.Items[0].Size.Estimate(), nil
}
