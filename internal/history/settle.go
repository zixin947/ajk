package history

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/zixin947/ajk/internal/safety/check"
	"github.com/zixin947/ajk/internal/scan"
)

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
	if !filepath.IsAbs(e.Path) {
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
		// A missing parent may be an offline volume.
		if parent, e := os.Lstat(filepath.Dir(e.Path)); e != nil || !parent.IsDir() {
			return ""
		}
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
