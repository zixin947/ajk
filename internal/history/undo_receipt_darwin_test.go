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
	receipts := path + ".undo.json"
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
	_, e = Undo(path, "sample")
	mustHistory(t, e)
	if !bytes.Equal(before, read(path)) {
		t.Fatal("undo changed the downgrade-compatible journal")
	}
	verify("early", false)
	verify("sample", true)
	original := read(receipts)
	mustHistory(t, os.Remove(receipts))
	verify("sample", false)
	mustHistory(t, os.WriteFile(receipts, []byte("{"), 0600))
	verify("sample", false)
	if _, err := Undo(path, "early"); err == nil {
		t.Fatal("accepted broken receipts")
	}
	if _, err := os.Lstat(filepath.Join(home, "early")); !os.IsNotExist(err) || string(read(receipts)) != "{" {
		t.Fatal("restored before checking receipts")
	}
	mustHistory(t, os.WriteFile(receipts, original, 0600))
	_, e = Undo(path, "early")
	mustHistory(t, e)
	verify("early", true)
	verify("sample", true)
	mustHistory(t, os.WriteFile(path, early, 0600))
	verify("early", true)
	if bytes.Contains(read(receipts), []byte("sample")) {
		t.Fatal("stale receipt")
	}
	mustHistory(t, os.Remove(path))
	_, e = Read(path)
	mustHistory(t, e)
	if _, e = os.Stat(receipts); !os.IsNotExist(e) {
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
