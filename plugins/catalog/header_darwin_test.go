package catalog

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestUnreadableSessionHeader(t *testing.T) {
	h, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(h, "sessions/demo/events.jsonl")
	if e = os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(p, bytes.Repeat([]byte("x"), 1<<20+1), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = sessionActivity(t.Context(), h, "copilot", "sessions"); e == nil {
		t.Error("scanner error ignored")
	}
	if e = os.Chmod(p, 0); e != nil {
		t.Fatal(e)
	}
	if os.Geteuid() != 0 {
		if _, e = sessionActivity(t.Context(), h, "copilot", "sessions"); e == nil {
			t.Error("open error ignored")
		}
	}
}
