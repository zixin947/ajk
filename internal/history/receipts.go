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
	r, _ := readReceipts(path)
	return r
}

func readReceipts(path string) (receipts, error) {
	var r receipts
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, os.ErrInvalid
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, err
	}
	if r == nil {
		return nil, os.ErrInvalid
	}
	return r, nil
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

// Lock a stable sibling: the receipt file itself is atomically replaced.
func lockReceipts(path string) (*os.File, error) {
	name := path + ".lock"
	if st, err := os.Lstat(name); err == nil && !st.Mode().IsRegular() {
		return nil, os.ErrInvalid
	} else if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	f, err := os.OpenFile(name, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := lockReceiptFile(f); err != nil {
		f.Close()
		return nil, err
	}
	st, err := f.Stat()
	current, lookup := os.Lstat(name)
	if err != nil || lookup != nil || !st.Mode().IsRegular() || !os.SameFile(st, current) {
		f.Close()
		return nil, os.ErrInvalid
	}
	return f, nil
}

func recordUndo(path string, e Event) error {
	receiptMu.Lock()
	defer receiptMu.Unlock()
	path += ".undo.json"
	f, err := lockReceipts(path)
	if err != nil {
		return err
	}
	defer f.Close()
	r, err := readReceipts(path)
	if err != nil {
		return err
	}
	if r == nil {
		r = receipts{}
	}
	return r.recordLocked(path, e)
}

func (r receipts) recordLocked(path string, e Event) error {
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
	f, err := lockReceipts(path)
	if err != nil {
		return
	}
	defer f.Close()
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
