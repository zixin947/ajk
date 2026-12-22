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

func TestAllLinksInside(t *testing.T) {
	home := testenv.Home(t)
	root := filepath.Join(home, "tree")
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	mkdir(t, a)
	mkdir(t, b)
	file := filepath.Join(a, "one")
	write(t, file, "abc")
	link := func(path string) {
		if err := os.Link(file, path); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want ...int64) {
		r := Result{Items: []Item{{Kind: Worktree, Path: root}, {Kind: Dependency, Path: a}, {Kind: Build, Path: b}}}
		measure(&r, func(int) {})
		var total int64
		for i, item := range r.Items {
			total += item.Size.Bytes
			if item.Size.Estimate() != want[i] {
				t.Fatalf("item %d got %d want %d", i, item.Size.Estimate(), want[i])
			}
		}
		if total != 3 {
			t.Fatal(total)
		}
	}
	link(filepath.Join(a, "two"))
	check(3, 3, 0)
	link(filepath.Join(b, "three"))
	check(3, 0, 0)
	link(filepath.Join(home, "outside"))
	check(0, 0, 0)
}
