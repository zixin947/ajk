package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

// Projects whose Codex sessions are all packed or archived, and one whose Claude sessions
// start with many records without a folder, are all found and stay active.
func TestLateAndPackedSessions(t *testing.T) {
	home, err := filepath.EvalSymlinks(testenv.Home(t))
	if err != nil {
		t.Fatal(err)
	}
	put := func(path string, body []byte) {
		t.Helper()
		path = filepath.Join(home, path)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, body, 0600); err != nil {
			t.Fatal(err)
		}
	}
	line := func(v any) []byte {
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return append(data, '\n')
	}
	packed, archived, late := filepath.Join(home, "work", "packed"), filepath.Join(home, "work", "archived"), filepath.Join(home, "work", "late")
	put("work/archived/a", nil)
	put("work/packed/a", nil)
	put("work/late/a", nil)
	enc, err := zstd.NewWriter(nil)
	if err != nil {
		t.Fatal(err)
	}
	const id = "00000000-0000-0000-0000-000000000001"
	put(".codex/sessions/2026/01/01/rollout-2026-01-01T01-01-01-"+id+".jsonl.zst", enc.EncodeAll(line(map[string]any{"type": "session_meta", "payload": map[string]string{"cwd": packed}}), nil))
	put(".codex/archived_sessions/rollout-2026-01-01T01-01-01-"+id+".jsonl", line(map[string]any{"type": "session_meta", "payload": map[string]string{"cwd": archived}}))
	put(".codex/sessions/2026/01/01/rollout-2026-01-01T01-01-02-"+id+".jsonl.zst", []byte("not packed"))
	put(".claude/projects/late/"+id+".jsonl", append([]byte(strings.Repeat(`{"type":"file-history-snapshot"}`+"\n", 18)), line(map[string]string{"cwd": late})...))
	roots, warnings := scan.ListRoots(home, appdir.Config{})
	var got []string
	for _, r := range roots {
		got = append(got, r.Path)
	}
	if !slices.Equal(got, []string{archived, late, packed}) || len(warnings) != 0 {
		t.Error("roots", got, warnings)
	}
	owners := map[string]bool{}
	for _, i := range scan.RunWithDiscovery(home, appdir.Config{}, nil, false).Items {
		owners[i.Agent+" "+i.Project.Root] = true
	}
	if !owners["claudecode "+late] || !owners["codex "+packed] || !owners["codex "+archived] {
		t.Error("sessions belong to", owners)
	}
}
