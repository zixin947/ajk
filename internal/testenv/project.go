package testenv

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// Remember gives a positive selection fixture the same expired-session
// evidence that a previous complete scan would have left on macOS.
func Remember(t testing.TB, agent string, dirs ...string) {
	t.Helper()
	if runtime.GOOS != "darwin" {
		return
	}
	type row struct {
		Path, Source string
		Seen         time.Time
	}
	var rows []row
	for _, d := range dirs {
		real, err := filepath.EvalSymlinks(d)
		if err != nil {
			t.Fatal(err)
		}
		rows = append(rows, row{real, agent, time.Now().Add(-45 * 24 * time.Hour)})
	}
	b, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(os.Getenv("XDG_STATE_HOME"), "ajk")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "projects.json"), b, 0600); err != nil {
		t.Fatal(err)
	}
}

// AgedDirectories models the old directory ctime that Chtimes cannot set.
// Only use in serial picker tests. Sibling ctimes and deletion checks stay real.
func AgedDirectories(t testing.TB, clock *func(os.FileInfo) time.Time) {
	original := *clock
	*clock = os.FileInfo.ModTime
	t.Cleanup(func() { *clock = original })
}
