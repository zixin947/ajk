package scan

import (
	"github.com/zixin947/ajk/internal/agent"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestScratch(t *testing.T) {
	h := sandbox(t)
	p := filepath.Join(h, ".t3/scratch/2026-12-21-demo")
	mkdir(t, p)
	mkdir(t, filepath.Join(p, ".git"))
	s := newScanner()
	s.home = h
	s.plugins = []agent.Plugin{{ID: "t3"}}
	s.temps()
	if len(s.result.Items) != 1 {
		t.Fatal(s.result)
	}
	measure(&s.result, func(int) {})
	i := s.result.Items[0]
	s.result.HideProtectedTemps()
	if len(s.result.Items) != 0 {
		t.Fatal("protected scratch visible")
	}
	if i.Protected == "" || i.DefaultSelected || ValidTemp(h, i) {
		t.Fatal(i)
	}
	i.LastActivity = time.Now().Add(-800 * time.Hour)
	if !ValidTemp(h, i) {
		t.Fatal(i)
	}
	if e := os.Rename(p, p+"2"); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(p+"2", p); e == nil && ValidTemp(h, i) {
		t.Fatal("replaced")
	}
}
