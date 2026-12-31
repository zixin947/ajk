package history

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
)

func BenchmarkRead200(b *testing.B) {
	path := filepath.Join(b.TempDir(), "runs.jsonl")
	f, err := os.Create(path)
	if err != nil {
		b.Fatal(err)
	}
	enc := json.NewEncoder(f)
	for n := range 200 {
		e := Event{Time: time.Now(), RunID: strconv.Itoa(n), Type: "run-start"}
		if err := enc.Encode(e); err != nil {
			b.Fatal(err)
		}
		for k := range 10 {
			mode := scan.Permanent
			if k%3 == 0 {
				mode = scan.Trash
			}
			item := Event{Type: "item", RunID: e.RunID, Time: e.Time, ID: strconv.Itoa(k), Path: "project/cache", Result: &safety.Result{Mode: mode, Bytes: 8192}}
			if err := enc.Encode(item); err != nil {
				b.Fatal(err)
			}
		}
		e.Type = "run-end"
		if err := enc.Encode(e); err != nil {
			b.Fatal(err)
		}
	}
	if err := f.Close(); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for range b.N {
		if runs, e := Read(path); e != nil || len(runs) != 200 {
			b.Fatal(e)
		}
	}
}

func TestReadTrashBytes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history")
	for _, mode := range []scan.DeleteMode{scan.Permanent, scan.Trash, ""} {
		j, e := Start(path, "run-"+string(mode))
		mustHistory(t, e)
		for _, r := range []safety.Result{{Mode: mode, Bytes: 10}, {Mode: scan.Trash, Skipped: true, Bytes: 100}, {Mode: scan.Trash, Error: "failed", Bytes: 100}, {Mode: scan.Permanent, Bytes: 3}} {
			mustHistory(t, j.Write(Event{Type: "item", Path: "old", ID: "item", Result: &r}))
		}
		mustHistory(t, j.Write(Event{Type: "run-end"}))
		mustHistory(t, j.Close())
	}
	runs, e := Read(path)
	mustHistory(t, e)
	for n, want := range []any{nil, float64(10), float64(0)} {
		row := historyJSON(t, runs[n])
		got, exists := row["trashBytes"]
		if got != want || exists != (want != nil) || runs[n].Bytes != 13 {
			t.Fatal(row)
		}
	}
	var s Summary
	s.Count(safety.Result{TrashPath: "legacy", Bytes: 9})
	if s.TrashBytes == nil || *s.TrashBytes != 9 {
		t.Fatal(s)
	}
}
