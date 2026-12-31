package history

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/safety/check"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"github.com/zixin947/ajk/internal/trash"
)

func TestUndoReceiptCompatibility(t *testing.T) {
	home, e := filepath.EvalSymlinks(testenv.Home(t))
	mustHistory(t, e)
	path := filepath.Join(home, "history.jsonl")
	receiptFile := path + ".undo.json"
	add := func(id string) {
		src := filepath.Join(home, id)
		mustHistory(t, os.Mkdir(src, 0700))
		fp, e := check.Capture(src)
		mustHistory(t, e)
		dst, e := trash.Move(src)
		mustHistory(t, e)
		j, e := Start(path, id)
		mustHistory(t, e)
		mustHistory(t, j.Write(Event{Type: "item", ID: "same", Path: src, Fingerprint: &fp, Result: &safety.Result{Mode: scan.Trash, TrashPath: dst, Bytes: 10}}))
		mustHistory(t, j.Write(Event{Type: "run-end"}))
		mustHistory(t, j.Close())
	}
	read := func(name string) []byte { b, e := os.ReadFile(name); mustHistory(t, e); return b }
	verify := func(id string, want bool) {
		events, e := Detail(path, id)
		mustHistory(t, e)
		runs, e := Read(path)
		mustHistory(t, e)
		for _, r := range runs {
			if r.RunID == id {
				if len(events) != 1 || events[0].Undone != want || (r.UndoneTrashBytes == 10) != want {
					t.Fatal(id, want, r)
				}
				return
			}
		}
		t.Fatal("missing run")
	}
	add("early")
	early := read(path)
	add("sample")
	before := read(path)
	guard := receiptFile + ".lock"
	for _, dir := range []bool{true, false} {
		if dir {
			mustHistory(t, os.Mkdir(guard, 0700))
		} else {
			mustHistory(t, os.WriteFile(guard, nil, 0000))
		}
		if _, err := Undo(path, "sample"); err == nil {
			t.Fatal("invalid guard accepted")
		}
		if _, err := os.Lstat(filepath.Join(home, "sample")); !os.IsNotExist(err) {
			t.Fatal("moved before obtaining guard")
		}
		mustHistory(t, os.Remove(guard))
	}
	events, err := Detail(path, "sample")
	mustHistory(t, err)
	marker := pendingUnlock(path, events[0])
	mustHistory(t, prepareMarker(marker)) // interruption before the rename
	for attempt := 0; attempt < 2; attempt++ {
		_, err = undoWithRecorder(path, "sample", func(_ receipts, _ string, v Event) error {
			if !canResume(path, v) {
				t.Fatal("marker missing before commit")
			}
			return os.ErrPermission
		})
		if err == nil || !canResume(path, events[0]) {
			t.Fatal("missing repair state", err)
		}
		runs, err := Read(path)
		mustHistory(t, err)
		if !runs[0].Undoable || runs[0].UndoneTrashBytes != 0 {
			t.Fatal("missing retry", runs)
		}
	}
	_, e = Undo(path, "sample")
	if _, err := os.Lstat(marker); !os.IsNotExist(err) {
		t.Fatal("stale marker")
	}
	mustHistory(t, e)
	if !bytes.Equal(before, read(path)) {
		t.Fatal("undo changed the downgrade-compatible journal")
	}
	verify("early", false)
	verify("sample", true)
	original := read(receiptFile)
	mustHistory(t, os.Remove(receiptFile))
	verify("sample", false)
	mustHistory(t, os.WriteFile(receiptFile, []byte("{"), 0600))
	verify("sample", false)
	if _, err := Undo(path, "early"); err == nil {
		t.Fatal("accepted broken receipts")
	}
	if _, err := os.Lstat(filepath.Join(home, "early")); !os.IsNotExist(err) || string(read(receiptFile)) != "{" {
		t.Fatal("restored before checking receipts")
	}
	mustHistory(t, os.WriteFile(receiptFile, original, 0600))
	_, e = Undo(path, "early")
	mustHistory(t, e)
	verify("early", true)
	verify("sample", true)
	mustHistory(t, os.WriteFile(path, early, 0600))
	verify("early", true)
	if bytes.Contains(read(receiptFile), []byte("sample")) {
		t.Fatal("stale receipt")
	}
	mustHistory(t, os.Remove(path))
	_, e = Read(path)
	mustHistory(t, e)
	if _, e = os.Stat(receiptFile); !os.IsNotExist(e) {
		t.Fatal("receipts after history removed")
	}
	add("legacy")
	j, e := openJournal(path, "legacy")
	mustHistory(t, e)
	mustHistory(t, j.Write(Event{Type: "undo", ID: "same"}))
	mustHistory(t, j.Close())
	verify("legacy", true)
}

func TestMalformedReceiptSurvivesWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal")
	file := path + ".undo.json"
	mustHistory(t, os.WriteFile(file, []byte("{"), 0600))
	if err := recordUndo(path, Event{RunID: "run", ID: "item"}); err == nil {
		t.Fatal("overwrote unreadable receipts")
	}
	data, err := os.ReadFile(file)
	mustHistory(t, err)
	if string(data) != "{" {
		t.Fatal("receipt changed")
	}
}
