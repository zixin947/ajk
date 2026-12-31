package history

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Keep the journal readable by releases that reject events after run-end.
// Bind each ID pair to the original event time, even after a journal reset.
type receipts map[string]map[string]time.Time

var receiptMu sync.Mutex

func loadReceipts(path string) receipts {
	var r receipts
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &r) != nil {
		return nil
	}
	return r
}

func (r receipts) save(path string) error {
	if len(r) == 0 {
		err := os.Remove(path)
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".undo-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = json.NewEncoder(f).Encode(r); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

func recordUndo(path string, e Event) error {
	receiptMu.Lock()
	defer receiptMu.Unlock()
	path += ".undo.json"
	r := loadReceipts(path)
	if r == nil {
		r = receipts{}
	}
	if r[e.RunID] == nil {
		r[e.RunID] = map[string]time.Time{}
	}
	r[e.RunID][e.ID] = e.Time
	return r.save(path)
}

// The journal can be removed or trimmed outside the application. Reconcile
// only after a successful read, preserving receipts added during that read.
func (stale receipts) prune(path string) {
	if len(stale) == 0 {
		return
	}
	receiptMu.Lock()
	defer receiptMu.Unlock()
	r := loadReceipts(path)
	if len(r) == 0 {
		return
	}
	for run, items := range stale {
		for id, at := range items {
			if r[run][id].Equal(at) {
				delete(r[run], id)
			}
		}
		if len(r[run]) == 0 {
			delete(r, run)
		}
	}
	_ = r.save(path)
}
