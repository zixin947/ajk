package scan

import (
	"github.com/zixin947/ajk/internal/agent"
	"os"
	"path/filepath"
	"testing"
)

func TestModelFilesOnce(t *testing.T) {
	h, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	a, b := filepath.Join(h, ".ollama/models/a"), filepath.Join(h, ".lmstudio/models/b")
	for _, p := range []string{a, b} {
		if e = os.MkdirAll(filepath.Dir(p), 0700); e != nil {
			t.Fatal(e)
		}
		if !agent.Private(h, p) {
			t.Fatal("not protected")
		}
	}
	if e = os.WriteFile(a, []byte("123456"), 0600); e != nil {
		t.Fatal(e)
	}
	if e = os.Link(a, b); e != nil {
		t.Fatal(e)
	}
	if e = os.Symlink(h, filepath.Join(h, ".ollama/models/outside")); e != nil {
		t.Fatal(e)
	}
	s := newScanner()
	s.ctx = t.Context()
	s.home = h
	collectStorage(s)
	measure(&s.result, func(int) {})
	if len(s.result.Items) != 2 || s.result.TotalBytes != 6 || s.result.ReclaimableBytes != 0 {
		t.Fatal(s.result)
	}
	for _, i := range s.result.Items {
		if i.DeleteMode != ReportOnly || i.StorageKind != "model" {
			t.Fatal(i)
		}
	}
}
