package scan

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Folders are measured side by side. The answer must be the one a plain walk
// gives, every time.
func TestMeasureMatchesAPlainWalk(t *testing.T) {
	root := sandbox(t)
	for d := range 40 {
		for f := range 12 {
			path := filepath.Join(root, "dist", fmt.Sprintf("a%d", d%7), fmt.Sprintf("b%d", d), fmt.Sprintf("f%d", f))
			mkdir(t, filepath.Dir(path))
			write(t, path, string(make([]byte, d*f)))
		}
	}
	newest := time.Now().Add(-90 * time.Minute).Truncate(time.Second)
	if err := os.Link(filepath.Join(root, "dist", "a1", "b1", "f9"), filepath.Join(root, "dist", "linked")); err != nil {
		t.Skip(err)
	}
	// Two folders each hold a file that protects the item. The first by path
	// is always the one named.
	write(t, filepath.Join(root, "dist", "a2", "b2", "server.key"), "k")
	write(t, filepath.Join(root, "dist", "a5", "b5", ".env"), "k")
	var want int64
	inodes := map[key]bool{}
	if err := filepath.WalkDir(filepath.Join(root, "dist"), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := os.Chtimes(path, newest.Add(-time.Hour), newest.Add(-time.Hour)); err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		k, _, err := linkKey(info, path)
		if k != (key{}) {
			if inodes[k] {
				return err
			}
			inodes[k] = true
		}
		want += info.Size()
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(root, "dist", "a3", "b3", "f3"), newest, newest); err != nil {
		t.Fatal(err)
	}
	for range 25 {
		result := Result{Items: []Item{{Path: filepath.Join(root, "dist"), Kind: Build, Rebuildable: true}}}
		calls := 0
		measure(&result, func(int) { calls++ })
		got := result.Items[0]
		if got.Size.Bytes != want || got.Size.Status != "complete" || !got.LastActivity.Equal(newest) || calls != 1 {
			t.Fatal(got.Size, want, got.LastActivity, newest, calls)
		}
		if got.Protected != "密钥或环境文件" {
			t.Fatal(got.Protected)
		}
	}
}
