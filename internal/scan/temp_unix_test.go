//go:build !windows

package scan

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTempOwnerAndParent(t *testing.T) {
	if currentOwner(uint32(os.Getuid() + 1)) {
		t.Fatal("foreign uid")
	}
	h := sandbox(t)
	p := filepath.Join(h, "project")
	d := filepath.Join(p, "session")
	mkdir(t, d)
	if !ownedSession(h, d) {
		t.Fatal("owned")
	}
	if e := os.Rename(p, p+"2"); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(p+"2", p); e != nil {
		t.Fatal(e)
	}
	if ownedSession(h, d) {
		t.Fatal("linked parent")
	}
}
