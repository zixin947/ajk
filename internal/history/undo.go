package history

import (
	"context"
	"crypto/sha256"
	"fmt"
	"github.com/zixin947/ajk/internal/safety/check"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/trash"
	"os"
	"strings"
)

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }

// Only an interrupted AJK restore may resume. A missing Trash path alone
// does not authorize unlocking a worktree manually moved by the user.
func pendingUnlock(path string, v Event) string {
	if v.Result.TreeLock == nil {
		return fmt.Sprintf("%s.restore-%x", path, sha256.Sum256([]byte(v.RunID+"\x00"+v.ID+"\x00"+v.Time.UTC().String())))
	}
	return fmt.Sprintf("%s.unlock-%x", path, sha256.Sum256([]byte(v.Result.TreeLock.Reason)))
}

func canResume(path string, v Event) bool {
	if v.Fingerprint == nil || (v.Kind == scan.Worktree && v.Result.TreeLock == nil) {
		return false
	}
	st, err := os.Lstat(pendingUnlock(path, v))
	if err != nil || !st.Mode().IsRegular() {
		return false
	}
	fp, err := check.Capture(v.Path)
	return err == nil && fp.Device == v.Fingerprint.Device && fp.Inode == v.Fingerprint.Inode && fp.Modified.Equal(v.Fingerprint.Modified)
}

// The source fingerprint was verified under the receipt lock. A crash before
// the rename may have left this exact event's empty marker behind.
func prepareMarker(name string) error {
	f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if os.IsExist(err) {
		if st, e := os.Lstat(name); e == nil && st.Mode().IsRegular() && st.Size() == 0 {
			return nil
		}
	}
	if err != nil {
		return err
	}
	return f.Close()
}

func Undo(path, id string) ([]string, error) {
	return undoWithRecorder(path, id, receipts.recordLocked)
}

func undoWithRecorder(path, id string, persist func(receipts, string, Event) error) ([]string, error) {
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
	// Reject an unreadable ledger before restoring a branch or moving any directory.
	// Read and Detail above may prune receipts. Never call them under this lock.
	receiptMu.Lock()
	defer receiptMu.Unlock()
	ledger := path + ".undo.json"
	guard, err := lockReceipts(ledger)
	if err != nil {
		return nil, fmt.Errorf("无法锁定撤销记录：%w", err)
	}
	defer guard.Close()
	r, err := readReceipts(ledger)
	if err != nil {
		return nil, fmt.Errorf("无法读取撤销记录：%w", err)
	}
	if r == nil {
		r = receipts{}
	}
	record := func(v Event) error {
		if err := persist(r, ledger, v); err != nil {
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
		if v.Undone || (!v.Time.IsZero() && r[v.RunID][v.ID].Equal(v.Time)) || v.Result.Error != "" || v.Result.Skipped {
			continue
		}
		switch v.Result.Mode {
		case scan.BranchDelete:
			marker := pendingUnlock(path, v)
			st, lookup := os.Lstat(marker)
			resume := lookup == nil
			if resume && (!st.Mode().IsRegular() || st.Size() != 0) {
				return lines, fmt.Errorf("无法准备撤销记录：%w", os.ErrInvalid)
			}
			if resume && !scan.RestoredBranch(v.Repo, v.Branch, v.Head) {
				// The process may have stopped after writing the marker but before update-ref.
				present, known := scan.BranchPresent(context.Background(), v.Repo, v.Branch)
				if present || !known {
					failed++
					lines = append(lines, "分支已变化或受保护")
					continue
				}
				resume = false
			}
			if !resume {
				if err := prepareMarker(marker); err != nil {
					return lines, fmt.Errorf("无法准备撤销记录：%w", err)
				}
				if err := scan.RestoreBranch(v.Repo, v.Branch, v.Head); err != nil {
					_ = os.Remove(marker)
					failed++
					lines = append(lines, err.Error())
					continue
				}
			}
			if err := record(v); err != nil {
				return lines, err
			}
			_ = os.Remove(marker)
			restored++
			lines = append(lines, "已还原分支 "+v.Branch)
		case scan.GitWorktreeRemove:
			lines = append(lines, fmt.Sprintf("工作树不能撤销，可重建：git -C %s worktree add --detach %s %s", quote(v.Main), quote(v.Path), quote(v.Head)))
		case scan.Trash:
			src := v.Result.TrashPath
			moved := false
			if src != "recycle-bin" {
				if _, err := os.Lstat(src); os.IsNotExist(err) {
					// A previous restore may have stopped between rename and unlock.
					if !canResume(path, v) {
						lines = append(lines, "已还原或回收站文件不存在")
						continue
					}
					src, moved = v.Path, true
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
				if lock == nil || lock.Path != v.Path || lock.Main != v.Main || lock.Head != v.Head || lock.Branch != v.Branch || (!moved && lock.Check(context.Background(), src) != nil) {
					failed++
					lines = append(lines, "未还原：工作树登记、锁或索引缺失或已变化")
					continue
				}
			}
			marker := ""
			if src != "recycle-bin" {
				marker = pendingUnlock(path, v)
				if !moved {
					if err := prepareMarker(marker); err != nil {
						return lines, fmt.Errorf("无法准备撤销记录：%w", err)
					}
				}
			}
			if moved {
				if err := trash.FinishRestore(v.Result.TrashPath, v.Path); err != nil {
					failed++
					lines = append(lines, err.Error())
					continue
				}
			} else {
				if err := trash.Restore(src, v.Path); err != nil {
					if marker != "" && !canResume(path, v) {
						_ = os.Remove(marker)
					}
					failed++
					lines = append(lines, err.Error())
					continue
				}
			}
			if v.Kind == scan.Worktree {
				if err := lock.CheckRestored(context.Background()); err != nil {
					failed++
					lines = append(lines, fmt.Sprintf("目录已移回，工作树核验或解锁失败：%v", err))
					continue
				}
			}
			if err := record(v); err != nil {
				return lines, err
			}
			if marker != "" {
				_ = os.Remove(marker)
			}
			if v.Kind == scan.Worktree {
				lock.ForgetTrash()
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
