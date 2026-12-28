package scan

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/zixin947/ajk/internal/agent"
)

func TestSessionExclusions(t *testing.T) {
	h := sandbox(t)
	for _, dir := range []string{"Library/Mobile Documents/com~apple~CloudDocs", "Library/CloudStorage/Box", "Desktop", "Documents", "Downloads"} {
		t.Run(dir, func(t *testing.T) {
			target := filepath.Join(h, dir, "repo")
			write(t, filepath.Join(target, "package.json"), "{}")
			alias := filepath.Join(h, "link-"+filepath.Base(dir))
			if e := os.Symlink(filepath.Dir(target), alias); e != nil {
				t.Fatal(e)
			}
			outer := alias + "-two"
			if e := os.Symlink(filepath.Base(alias), outer); e != nil {
				t.Fatal(e)
			}
			want := !excluded(target)
			if !want {
				// Even an absent destination must be rejected before a lookup.
				if _, err := ValidateRoot(h, filepath.Join(outer, "absent")); err != errProtected {
					t.Errorf("probed excluded alias before rejecting it: %v", err)
				}
			}
			original := aliasLstat
			defer func() { aliasLstat = original }()
			aliasLstat = func(p string) (os.FileInfo, error) {
				if !want && excluded(p) {
					t.Errorf("visited excluded path %q", p)
				}
				return original(p)
			}
			for _, cwd := range []string{target, filepath.Join(outer, "repo")} {
				s := newScanner()
				s.home = h
				s.plugins = []agent.Plugin{{ID: "sample", Records: []agent.Record{{Dir: ".sample", Pattern: "^file$", Cwd: func([]byte) (string, error) { return cwd, nil }}}}}
				write(t, filepath.Join(h, ".sample/file"), "{}")
				s.records(false)
				if len(s.result.Items) != 1 || (s.result.Items[0].Project.Root != "") != want {
					t.Errorf("record %q: %+v", cwd, s.result.Items)
				}
				if _, err := ValidateRoot(h, cwd); (err == nil) != want {
					t.Errorf("root %q: %v", cwd, err)
				}
			}
		})
	}
}
