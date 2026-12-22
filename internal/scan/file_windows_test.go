package scan

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unsafe"
)

// Listing a folder must give the answer that opening each file gives.
func TestListedLinksMatchOpening(t *testing.T) {
	root := sandbox(t)
	if n := unsafe.Sizeof(fileStat{}); n != 72 {
		t.Fatal("FILE_STAT_INFORMATION size", n)
	}
	long := filepath.Join(root, strings.Repeat("长", 100), strings.Repeat("b", 100), strings.Repeat("c", 100))
	mkdir(t, long)
	for _, dir := range []string{root, long} {
		for _, name := range []string{"plain", "名字 with space", "first"} {
			write(t, filepath.Join(dir, name), "x")
		}
		if err := os.Link(filepath.Join(dir, "first"), filepath.Join(dir, "second")); err != nil {
			t.Fatal(err)
		}
		entries, err := readLinks(dir)
		if err != nil {
			t.Fatal(err)
		}
		files, linked := 0, 0
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			files++
			info, err := e.Info()
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := info.(*linkedFile); !ok {
				t.Errorf("%q was not answered by name", e.Name())
			}
			path := filepath.Join(dir, e.Name())
			k, n, err := linkKey(info, path)
			wantKey, wantN, wantErr := linkKey(nil, path)
			if k != wantKey || n != wantN || err != nil || wantErr != nil {
				t.Errorf("%q: got %v %d %v, want %v %d %v", path, k, n, err, wantKey, wantN, wantErr)
			}
			if n == 2 {
				linked++
			}
		}
		if files != 4 || linked != 2 {
			t.Fatal(files, linked)
		}
	}
}

func TestUnreadableFileStaysIncomplete(t *testing.T) {
	root := sandbox(t)
	dist := filepath.Join(root, "dist")
	mkdir(t, dist)
	path := filepath.Join(dist, "private")
	write(t, path, "x")
	// S-1-1-0 is Everyone, whatever the system language.
	if out, err := exec.Command("icacls", path, "/deny", "*S-1-1-0:(RD)").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	t.Cleanup(func() { exec.Command("icacls", path, "/remove:d", "*S-1-1-0").Run() })
	result := Result{Items: []Item{{Path: dist, Kind: Build, Rebuildable: true}}}
	measure(&result, func(int) {})
	if got := result.Items[0]; got.Size.Status == "complete" || got.DefaultSelected {
		t.Fatal(got)
	}
}
