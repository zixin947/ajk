//go:build !windows

package trash

import (
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"path/filepath"
	"testing"
)

func TestRestoreExclusive(t *testing.T) {
	h, e := filepath.EvalSymlinks(testenv.Home(t))
	if e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(h, "log")
	if e := os.WriteFile(p, []byte("old"), 0600); e != nil {
		t.Fatal(e)
	}
	src, e := Move(p)
	if e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(p, []byte("new"), 0600); e != nil {
		t.Fatal(e)
	}
	if Restore(src, p) == nil {
		t.Fatal("overwrote file")
	}
	if b, e := os.ReadFile(p); e != nil || string(b) != "new" {
		t.Fatal(e)
	}
	if e := os.Remove(p); e != nil {
		t.Fatal(e)
	}
	if e := Restore(src, p); e != nil {
		t.Fatal(e)
	}
}

func TestRestoreScratch(t *testing.T) {
	h, e := filepath.EvalSymlinks(testenv.Home(t))
	if e != nil {
		t.Fatal(e)
	}
	dir := filepath.Join(h, "scratch")
	if e := os.Mkdir(dir, 0700); e != nil {
		t.Fatal(e)
	}
	src, e := Move(dir)
	if e != nil {
		t.Fatal(e)
	}
	if e := Restore(src, dir); e != nil {
		t.Fatal(e)
	}
}
