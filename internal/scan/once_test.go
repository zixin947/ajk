package scan

import (
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestSingleWalk(t *testing.T) {
	home := testenv.Home(t)
	root := filepath.Join(home, "wt")
	child := filepath.Join(root, "dist")
	if e := os.MkdirAll(child, 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(child, ".env"), []byte("123"), 0600); e != nil {
		t.Fatal(e)
	}
	old := readFolder
	defer func() { readFolder = old }()
	var count atomic.Int32
	readFolder = func(path string) ([]os.DirEntry, error) {
		if path == child {
			count.Add(1)
		}
		return old(path)
	}
	r := Result{Items: []Item{{Path: root, Kind: Worktree}, {Path: child, Kind: Build}}}
	measure(&r, func(int) {})
	if count.Load() != 1 || r.TotalBytes != 3 || r.Items[1].Size.Bytes != 3 || r.Items[1].Protected == "" || r.Items[0].Protected != "" || r.Items[0].LastActivity.Before(r.Items[1].LastActivity) {
		t.Fatal(count.Load(), r)
	}
}
