//go:build !windows

package scan

import (
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"path/filepath"
	"testing"
)

func TestLongRemoval(t *testing.T) {
	home := testenv.Home(t)
	if err := os.WriteFile(filepath.Join(home, "git"), []byte("#!/bin/sh\nexec /bin/sleep 6\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", home)
	if _, err := git(t.Context(), home, "worktree", "remove", "fixture"); err != nil {
		t.Fatal(err)
	}
}
