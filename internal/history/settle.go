package history

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/zixin947/ajk/internal/safety/check"
	"github.com/zixin947/ajk/internal/scan"
)

func parentID(path string) (ParentID, error) {
	dir := filepath.Dir(path)
	info, err := os.Lstat(dir)
	if err != nil {
		return ParentID{}, err
	}
	if !info.IsDir() {
		return ParentID{}, errors.New("上级路径不是目录")
	}
	fp, err := check.Capture(dir)
	if err != nil {
		return ParentID{}, err
	}
	return ParentID{Device: fp.Device, Inode: fp.Inode}, nil
}

// Only unmatched intents reach this check. A location is evidence, never
// authorization to move a file. Failed lookups leave the intent pending.
func (e Event) settlement(ctx context.Context) string {
	r := e.Result
	switch r.Mode {
	case scan.OwnerCommand:
		return "cache"
	case scan.BranchDelete:
		present, known := scan.BranchPresent(ctx, e.Repo, e.Branch)
		if !known {
			return ""
		}
		if present {
			return "untouched"
		}
		return "gone"
	case scan.Permanent, scan.Trash:
	default:
		return ""
	}
	if !filepath.IsAbs(e.Path) || e.Parent == nil {
		return ""
	}
	parent, err := parentID(e.Path)
	if err != nil || parent != *e.Parent {
		return ""
	}
	dst := r.StagingPath
	if r.Mode == scan.Trash {
		dst = r.TrashPath
	}
	recycle := r.Mode == scan.Trash && dst == "recycle-bin"
	if !recycle {
		if !filepath.IsAbs(dst) {
			return ""
		}
		if _, err := os.Lstat(dst); !os.IsNotExist(err) {
			return ""
		}
	}
	fp, err := check.Capture(e.Path)
	if os.IsNotExist(err) && !recycle {
		return "gone"
	}
	if err != nil {
		// Capture rejects links and special files. An intent for a directory
		// cannot refer to either. Never follow a replacement link.
		if st, e := os.Lstat(e.Path); e == nil && !st.IsDir() && !st.Mode().IsRegular() {
			return "replaced"
		}
		return ""
	}
	if e.Fingerprint == nil {
		return ""
	}
	old := e.Fingerprint
	// Display identity only. Undo still verifies the modification time.
	if fp.Device == old.Device && fp.Inode == old.Inode {
		return "untouched"
	}
	return "replaced"
}

// Bound the combined Git wait for a single history response.
func settlementContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), time.Second)
}
