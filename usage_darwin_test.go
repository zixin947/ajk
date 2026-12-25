package main

import (
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestUsageDetails(t *testing.T) {
	h, _ := filepath.EvalSymlinks(testenv.Home(t))
	files := []string{".claude/projects/a/00000000-0000-0000-0000-000000000001.jsonl", ".claude/projects/a/subagents/data", ".claude/projects/a/tool-results/data", ".claude/debug/data", ".claude/file-history/data", ".codex/sessions/demo", ".codex/logs_2.sqlite", ".codex/logs_2.sqlite-wal", ".local/share/opencode/snapshot/data", ".local/share/opencode/opencode.db", "Library/Application Support/Cursor/User/globalStorage/state.vscdb", ".gemini/tmp/data"}
	for _, rel := range files {
		p := filepath.Join(h, rel)
		if os.MkdirAll(filepath.Dir(p), 0700) != nil || os.WriteFile(p, []byte("123"), 0600) != nil {
			t.Fatal(p)
		}
	}
	vm := filepath.Join(h, "Library/Application Support/Claude/vm_bundles")
	os.MkdirAll(vm, 0700)
	f, e := os.Create(filepath.Join(vm, "disk"))
	if e != nil {
		t.Fatal(e)
	}
	f.Write([]byte("x"))
	f.Truncate(1 << 30)
	st, _ := f.Stat()
	f.Close()
	allocated := st.Sys().(*syscall.Stat_t).Blocks * 512
	if e := os.Symlink(vm, filepath.Join(h, ".claude/debug/link")); e != nil {
		t.Fatal(e)
	}
	r := scan.Run(h, appdir.Config{}, nil)
	var n int64
	for _, i := range r.Items {
		if i.Kind != "agent-storage" {
			continue
		}
		n += i.Size.Bytes
		if i.DeleteMode != scan.ReportOnly || i.DefaultSelected || i.Size.Status != "complete" || i.Notice == "" {
			t.Fatal(i)
		}
		i.DeleteMode = scan.Permanent
		if (safety.Policy{Home: h}).Delete(t.Context(), i).Error == "" {
			t.Fatal(i)
		}
	}
	if n != int64(len(files)*3)+allocated || n != r.TotalBytes || r.ReclaimableBytes != 0 {
		t.Fatalf("storage=%d total=%d allocated=%d", n, r.TotalBytes, allocated)
	}
}
