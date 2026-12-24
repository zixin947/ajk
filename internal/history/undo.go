package history

import (
	"fmt"
	"github.com/zixin947/ajk/internal/safety/check"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/trash"
	"os"
	"strings"
)

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
func Undo(path, id string) ([]string, error) {
	runs, e := Read(path)
	if e != nil {
		return nil, e
	}
	if id == "" && len(runs) > 0 {
		id = runs[0].RunID
	}
	events, e := Detail(path, id)
	if e != nil {
		return nil, e
	}
	var lines []string
	restored, failed := 0, 0
	for _, v := range events {
		if v.Pending {
			lines = append(lines, fmt.Sprintf("操作未确认，未自动移动：%q 暂存 %q 回收站 %q", v.Path, v.Result.StagingPath, v.Result.TrashPath))
			continue
		}
		if v.Result.Error != "" {
			continue
		}
		switch v.Result.Mode {
		case scan.BranchDelete:
			if err := scan.RestoreBranch(v.Repo, v.Branch, v.Head); err != nil {
				failed++
				lines = append(lines, err.Error())
			} else {
				restored++
				lines = append(lines, "已还原分支 "+v.Branch)
			}
		case scan.GitWorktreeRemove:
			lines = append(lines, fmt.Sprintf("工作树不能撤销，可重建：git -C %s worktree add --detach %s %s", quote(v.Main), quote(v.Path), quote(v.Head)))
		case scan.Trash:
			src := v.Result.TrashPath
			if src != "recycle-bin" {
				if _, err := os.Lstat(src); os.IsNotExist(err) {
					lines = append(lines, "已还原或回收站文件不存在")
					continue
				}
				if v.Fingerprint == nil {
					failed++
					lines = append(lines, "缺少回收站文件指纹，无法核实身份")
					continue
				}
				fp, err := check.Capture(src)
				if err != nil || fp.Device != v.Fingerprint.Device || fp.Inode != v.Fingerprint.Inode || !fp.Modified.Equal(v.Fingerprint.Modified) {
					failed++
					lines = append(lines, "回收站文件已变化")
					continue
				}
			}
			if err := trash.Restore(src, v.Path); err != nil {
				failed++
				lines = append(lines, err.Error())
				continue
			}
			restored++
			lines = append(lines, fmt.Sprintf("已还原 %q", v.Path))
		default:
			lines = append(lines, fmt.Sprintf("永久删除无法撤销 %q", v.Path))
		}
	}
	if restored == 0 || failed > 0 {
		return lines, fmt.Errorf("已还原 %d 项，失败 %d 项，没有其他可还原项", restored, failed)
	}
	return lines, nil
}
