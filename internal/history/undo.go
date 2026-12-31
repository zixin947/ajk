package history

import (
	"context"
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
	if len(events) == 0 {
		return nil, fmt.Errorf("没有可还原项")
	}
	if st, err := os.Lstat(path); err != nil || !st.Mode().IsRegular() {
		return nil, fmt.Errorf("历史文件类型异常")
	}
	record := func(v Event) error {
		if err := recordUndo(path, v); err != nil {
			return fmt.Errorf("已还原但无法记录撤销状态：%w", err)
		}
		return nil
	}
	restored, failed := 0, 0
	for _, v := range events {
		if v.Pending {
			lines = append(lines, fmt.Sprintf("操作未确认，未自动移动：%q 暂存 %q 回收站 %q", v.Path, v.Result.StagingPath, v.Result.TrashPath))
			continue
		}
		if v.Undone || v.Result.Error != "" || v.Result.Skipped {
			continue
		}
		switch v.Result.Mode {
		case scan.BranchDelete:
			if err := scan.RestoreBranch(v.Repo, v.Branch, v.Head); err != nil {
				failed++
				lines = append(lines, err.Error())
			} else {
				if err := record(v); err != nil {
					return lines, err
				}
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
			lock := v.Result.TreeLock
			if v.Kind == scan.Worktree {
				if lock == nil || lock.Path != v.Path || lock.Main != v.Main || lock.Head != v.Head || lock.Branch != v.Branch || lock.Check(context.Background(), src) != nil {
					failed++
					lines = append(lines, "未还原：工作树登记、锁或索引缺失或已变化")
					continue
				}
			}
			if err := trash.Restore(src, v.Path); err != nil {
				failed++
				lines = append(lines, err.Error())
				continue
			}
			if v.Kind == scan.Worktree {
				ctx := context.Background()
				if lock.Check(ctx, v.Path) != nil || lock.Release(ctx) != nil {
					failed++
					lines = append(lines, "目录已移回，工作树核验或解锁失败")
					continue
				}
				lock.ForgetTrash()
			}
			if err := record(v); err != nil {
				return lines, err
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
