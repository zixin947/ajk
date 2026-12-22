package main

import (
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLogs(t *testing.T) {
	home := testenv.Home(t)
	dir := filepath.Join(home, ".claude/projects/demo")
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	for _, name := range []string{"auth.json", "config.json", "credentials.jsonl", "token.jsonl", "settings.json", "00000000-0000-0000-0000-000000000001.jsonl"} {
		p := filepath.Join(dir, name)
		if e := os.WriteFile(p, []byte("{}"), 0600); e != nil {
			t.Fatal(e)
		}
		old := time.Now().Add(-31 * 24 * time.Hour)
		if e := os.Chtimes(p, old, old); e != nil {
			t.Fatal(e)
		}
	}
	r := scan.RunWithDiscovery(home, appdir.Config{}, nil, false)
	if len(r.Items) != 1 || r.Items[0].DefaultSelected || r.Items[0].DeleteMode != scan.ReportOnly {
		t.Fatal(r)
	}
	i := r.Items[0]
	p := safety.Policy{Home: home, Roots: r.Roots}
	i.DeleteMode = scan.Trash
	if p.Delete(t.Context(), i).Error == "" {
		t.Fatal("legacy record deleted")
	}
	if e := os.WriteFile(i.Path, []byte("changed"), 0600); e != nil {
		t.Fatal(e)
	}
	if p.Delete(t.Context(), i).Error == "" {
		t.Fatal("deleted active session")
	}
}

func TestScratchArtifactsOnly(t *testing.T) {
	h := testenv.Home(t)
	d := filepath.Join(h, ".t3/scratch/draft")
	if e := os.MkdirAll(filepath.Join(d, "node_modules"), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(d, "package.json"), []byte("{}"), 0600); e != nil {
		t.Fatal(e)
	}
	r := scan.RunWithDiscovery(h, appdir.Config{}, nil, false)
	if len(r.Items) != 1 || r.Items[0].Kind != scan.Dependency {
		t.Fatal(r)
	}
}
