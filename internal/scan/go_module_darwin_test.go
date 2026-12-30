package scan

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestGoModuleFileReason(t *testing.T) {
	root := sandbox(t)
	for _, tc := range []struct {
		rel   string
		mode  os.FileMode
		block bool
	}{
		{"example.test/one@v1.0.0/main.go", 0444, false},
		{"example.test/one@v1.0.0/photos/personal.pdf", 0644, true},
		{"example.test/one@v1.0.0/local/settings.json", 0464, true},
		{"example.test/one@v1.0.0/log/test.log", 0446, true},
		{"example.test/!lib/sub/v2@v2.1.0-beta+incompatible/example.go", 0600, true},
		{"example.test/one@v1.0.0/.DS_Store", 0600, false},
		{"example.test/one@v1.0.0/generated", os.ModeDir | 0755, false},
		{"example.test/one@v1.0.0/cache/new.txt", 0600, true},
		{"notes.go", 0444, true}, {".DS_Store", 0600, false}, {"example.test/.localized", 0600, false},
		{"example.test/pkg/main.go", 0644, true},
		{"example.test/one@vendor/data.json", 0644, true},
		{"example.test/tag@v1.0.0", 0644, true},
		{"cache/download/example.test/one/@v/v1.0.0.zip", 0644, false},
		{"cache/vcs/example@v1.0.0/file", 0600, false},
	} {
		t.Run(tc.rel, func(t *testing.T) {
			p := filepath.Join(root, tc.rel)
			if tc.mode.IsDir() {
				mkdir(t, p)
			} else {
				write(t, p, "test")
			}
			if err := os.Chmod(p, tc.mode.Perm()); err != nil {
				t.Fatal(err)
			}
			for _, read := range []func(string) ([]os.DirEntry, error){os.ReadDir, bulkRead} {
				entries, err := read(filepath.Dir(p))
				if err != nil {
					t.Fatal(err)
				}
				found := false
				for _, d := range entries {
					if d.Name() != filepath.Base(p) {
						continue
					}
					found = true
					if got := GoModuleFileReason(root, p, d); (got != "") != tc.block {
						t.Errorf("mode %o, blocked=%t: %q", tc.mode, tc.block, got)
					}
				}
				if !found {
					t.Fatal("entry missing")
				}
			}
		})
	}
}

type unreadableModuleEntry struct{ os.DirEntry }

func (unreadableModuleEntry) Info() (os.FileInfo, error) { return nil, os.ErrPermission }

func TestGoModuleFileReasonUnavailable(t *testing.T) {
	root := sandbox(t)
	p := filepath.Join(root, "example.test/one@v1.0.0/local")
	write(t, p, "mine")
	info, err := os.Lstat(p)
	if err != nil {
		t.Fatal(err)
	}
	d := unreadableModuleEntry{fs.FileInfoToDirEntry(info)}
	if GoModuleFileReason(root, p, d) == "" || GoModuleFileReason(root+"-other", p, d) != "" {
		t.Fatal("an unreadable module entry must block only its own cache")
	}
}
