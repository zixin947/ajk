package scan

import (
	"github.com/zixin947/ajk/internal/appdir"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNewSources(t *testing.T) {
	h := sandbox(t)
	for _, name := range []string{"IdeaProjects/one", "loose", "unusual/two", "Documents/secret", "sdk"} {
		p := filepath.Join(h, name)
		write(t, filepath.Join(p, "package.json"), "{}")
		mkdir(t, filepath.Join(p, "node_modules"))
	}
	mkdir(t, filepath.Join(h, "sdk/conda-meta"))
	old := time.Now().Add(-720 * time.Hour)
	filepath.Walk(h, func(p string, _ os.FileInfo, _ error) error { return os.Chtimes(p, old, old) })
	r := Run(h, appdir.Config{}, nil)
	if len(r.Items) != 3 {
		t.Fatal(len(r.Items))
	}
	for _, i := range r.Items {
		if !i.NoRecord || i.DefaultSelected || i.Restore != "listed" {
			t.Fatal(i)
		}
	}
}
func TestEditorMemory(t *testing.T) {
	h, _ := filepath.EvalSymlinks(sandbox(t))
	root := filepath.Join(h, "deep/a/b space")
	write(t, filepath.Join(root, "package.json"), "{}")
	mkdir(t, filepath.Join(root, "node_modules"))
	meta := filepath.Join(h, "Library/Application Support/Code/User/workspaceStorage/a/workspace.json")
	write(t, meta, `{"folder":"`+(&url.URL{Scheme: "file", Path: root}).String()+`"}`)
	r := Run(h, appdir.Config{}, nil)
	if len(r.Items) != 1 || !r.Items[0].NoRecord {
		t.Fatal(r.Found)
	}
	r.Remember()
	os.Remove(meta)
	r = Run(h, appdir.Config{}, nil)
	if len(r.Items) != 1 || !r.Items[0].NoRecord {
		t.Fatal(r.Found)
	}
}
func TestPersonalAndRecent(t *testing.T) {
	h, _ := filepath.EvalSymlinks(sandbox(t))
	d := filepath.Join(h, "Documents/proj")
	write(t, filepath.Join(d, "package.json"), "{}")
	mkdir(t, filepath.Join(d, "node_modules"))
	write(t, filepath.Join(h, "Library/Application Support/JetBrains/IDE/options/recentProjects.xml"), `<root><entry key="$USER_HOME$/Documents/proj"/></root>`)
	r := Run(h, appdir.Config{}, nil)
	if len(r.Items) != 0 || r.Skipped != 1 {
		t.Fatal(r.Found, r.Skipped)
	}
	r = Run(h, appdir.Config{Preferences: appdir.Preferences{PersonalFolders: true}}, nil)
	if len(r.Items) != 1 || !r.Items[0].NoRecord {
		t.Fatal(r.Found)
	}
}
