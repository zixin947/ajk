package safety

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

// A result saved into bin after the scan does not change the folder's own
// time. The files are compared with the build's list again before deleting.
func TestBuildOutputIsCheckedAgain(t *testing.T) {
	home, err := filepath.EvalSymlinks(testenv.Home(t))
	must(t, err)
	root := filepath.Join(home, "code", "app")
	out, obj := filepath.Join(root, "bin", "Debug"), filepath.Join(root, "obj", "Debug")
	must(t, os.MkdirAll(out, 0700))
	must(t, os.MkdirAll(obj, 0700))
	exe, saved := filepath.Join(out, "app.exe"), filepath.Join(out, "result.json")
	must(t, os.WriteFile(filepath.Join(root, "app.csproj"), nil, 0600))
	must(t, os.WriteFile(exe, nil, 0600))
	must(t, os.WriteFile(filepath.Join(obj, "app.csproj.FileListAbsolute.txt"), []byte(exe), 0600))
	r := scan.Run(home, appdir.Config{}, []string{filepath.Dir(root)})
	p := Policy{Home: home, Roots: r.Roots}
	if len(r.Items) != 2 || r.Items[0].Path != filepath.Dir(out) {
		t.Fatal(r.Items)
	}
	must(t, os.WriteFile(saved, nil, 0600))
	if got := p.Delete(t.Context(), r.Items[0]); got.Error == "" {
		t.Fatal("deleted with a file no build made")
	}
	must(t, os.Remove(saved))
	if got := p.Delete(t.Context(), r.Items[0]); got.Error != "" {
		t.Fatal(got.Error)
	}
	if _, err := os.Stat(filepath.Join(root, "app.csproj")); err != nil {
		t.Fatal(err)
	}
}
