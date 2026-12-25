package scan

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMissingNeedsLocalParent(t *testing.T) {
	h, _ := filepath.EvalSymlinks(t.TempDir())
	if !missingLocal(h, filepath.Join(h, "gone")) || missingLocal(h, filepath.Join(h, "offline", "repo")) || missingLocal(h, "/Volumes/Offline/main") {
		t.Fatal("unverified absence")
	}
	if e := os.Symlink(h, filepath.Join(h, "alias")); e != nil {
		t.Fatal(e)
	}
	if missingLocal(h, filepath.Join(h, "alias", "gone")) {
		t.Fatal("symlink")
	}
}
