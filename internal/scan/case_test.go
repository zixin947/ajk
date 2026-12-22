package scan

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/testenv"
)

// On a disk that ignores case, ~/code and ~/Code are one folder. A project
// inside it, named by an agent's session, must not be found a second time.
func TestCaseInsensitiveRoots(t *testing.T) {
	home, err := filepath.EvalSymlinks(testenv.Home(t))
	if err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(home, "code", "shop")
	if err := os.MkdirAll(filepath.Join(project, "node_modules"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "package.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, "Code")); err != nil {
		t.Skip("this disk tells case apart")
	}
	for _, extra := range []string{project, filepath.Join(home, "CODE", "shop")} {
		got := RunWithDiscovery(home, appdir.Config{Roots: []string{extra}}, nil, false)
		if len(got.Items) != 1 {
			t.Fatalf("%s: %d items in %v", extra, len(got.Items), got.Roots)
		}
		if want := filepath.Join(project, "node_modules"); got.Items[0].Path != want {
			t.Fatalf("got %s, want the name on disk %s", got.Items[0].Path, want)
		}
	}
}
