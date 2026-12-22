package trash

import (
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/zixin947/ajk/internal/testenv"
)

func TestMove(t *testing.T) {
	home := testenv.Home(t)
	if runtime.GOOS == "windows" && os.Getenv("GITHUB_ACTIONS") != "true" {
		t.Skip("real shell integration runs in CI only")
	}
	source := filepath.Join(home, "a b#%.txt")
	if err := os.WriteFile(source, []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	canonical, err := filepath.EvalSymlinks(source)
	if err != nil {
		t.Fatal(err)
	}
	dest, err := Move(source)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(source); !os.IsNotExist(err) {
		t.Fatal("source still exists")
	}
	if runtime.GOOS == "windows" {
		if dest != "recycle-bin" {
			t.Fatal(dest)
		}
		return
	}
	rel, err := filepath.Rel(home, dest)
	if err != nil || !filepath.IsLocal(rel) {
		t.Fatal(dest)
	}
	data, err := os.ReadFile(dest)
	if err != nil || string(data) != "abc" {
		t.Fatal(dest, err)
	}
	if runtime.GOOS == "linux" {
		info := filepath.Join(home, "data", "Trash", "info", filepath.Base(dest)+".trashinfo")
		b, err := os.ReadFile(info)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(string(b), "[Trash Info]\nPath="+(&url.URL{Path: canonical}).EscapedPath()+"\nDeletionDate=") {
			t.Fatal("invalid metadata")
		}
	}
}
