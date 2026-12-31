// Package history journals clean runs one durable record at a time.
package history

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/safety/check"
	"github.com/zixin947/ajk/internal/scan"
)

// A directory changes mtime on every rename. Its identity does not.
type ParentID struct {
	Device uint64 `json:"device"`
	Inode  uint64 `json:"inode"`
}

const MovedWithFolder = "；该项已随整个文件夹移入废纸篓"

type Event struct {
	Undone         bool               `json:"undone,omitempty"`
	MovedIDs       []string           `json:"movedIds,omitempty"`
	PlannedBytes   *int64             `json:"plannedBytes,omitempty"`
	Unestimated    bool               `json:"unestimated,omitempty"`
	Tool           string             `json:"tool,omitempty"`
	Parent         *ParentID          `json:"parent,omitempty"`
	Settled        string             `json:"settled,omitempty"`
	Pending        bool               `json:"pending,omitempty"`
	ProjectRoot    string             `json:"projectRoot,omitempty"`
	Trigger        string             `json:"trigger,omitempty"`
	Kind           scan.Kind          `json:"kind,omitempty"`
	Repo           string             `json:"repo,omitempty"`
	RestoreDir     string             `json:"restoreDir,omitempty"`
	RestoreCommand string             `json:"restoreCommand"`
	Fingerprint    *check.Fingerprint `json:"fingerprint,omitempty"`
	Main           string             `json:"main,omitempty"`
	Branch         string             `json:"branch,omitempty"`
	Head           string             `json:"head,omitempty"`
	Type           string             `json:"type"`
	RunID          string             `json:"runId"`
	Time           time.Time          `json:"time"`
	ID             string             `json:"id,omitempty"`
	Path           string             `json:"path,omitempty"`
	Result         *safety.Result     `json:"result,omitempty"`
}

type Summary struct {
	UndoneIDs        []string  `json:"undoneIds,omitempty"`
	UndoneTrashBytes int64     `json:"undoneTrashBytes,omitempty"`
	Skipped          int       `json:"skipped,omitempty"`
	Pending          int       `json:"pending,omitempty"`
	Trigger          string    `json:"trigger"`
	Undoable         bool      `json:"undoable"`
	RunID            string    `json:"runId"`
	Time             time.Time `json:"time"`
	Bytes            int64     `json:"bytes"`
	TrashBytes       *int64    `json:"trashBytes,omitempty"`
	Success          int       `json:"success"`
	Failed           int       `json:"failed"`
	Complete         bool      `json:"complete"`
}

func (s *Summary) Count(r safety.Result) {
	// A missing split must stay unknown even after later known results.
	if s.Success == 0 && s.TrashBytes == nil {
		s.TrashBytes = new(int64)
	}
	if r.Skipped {
		s.Skipped++
		return
	}
	if r.Error != "" {
		s.Failed++
	} else {
		s.Success++
		s.Bytes += r.Bytes
		if s.TrashBytes != nil {
			switch {
			case r.Mode == scan.Trash || r.TrashPath != "":
				*s.TrashBytes += r.Bytes
			case r.Mode == scan.Permanent || r.Mode == scan.OwnerCommand || r.Mode == scan.GitWorktreeRemove || r.Mode == scan.BranchDelete:
			default:
				s.TrashBytes = nil
			}
		}
	}
}

type Journal struct {
	f  *os.File
	id string
}

func Start(path, id string) (*Journal, error) { return StartWithTrigger(path, id, "manual") }
func StartWithTrigger(path, id, trigger string) (*Journal, error) {
	j, err := openJournal(path, id)
	if err != nil {
		return nil, err
	}
	if err = j.Write(Event{Type: "run-start", Trigger: trigger}); err != nil {
		return nil, errors.Join(err, j.Close())
	}
	return j, nil
}
func openJournal(path, id string) (*Journal, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return nil, errors.New("历史文件类型异常")
	} else if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	j := &Journal{f, id}
	// Mark a torn tail explicitly so a subsequent run remains readable.
	info, err := f.Stat()
	if err == nil && info.Size() > 0 {
		var last [1]byte
		if _, err = f.ReadAt(last[:], info.Size()-1); err == nil && last[0] != '\n' {
			_, err = f.WriteString("\x1e\n")
		}
	}
	if err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return j, nil
}

func (j *Journal) Close() error { return j.f.Close() }

func (j *Journal) Write(e Event) error {
	e.Settled = ""
	if e.Pending && e.Result != nil && (e.Result.Mode == scan.Permanent || e.Result.Mode == scan.Trash) {
		parent, err := parentID(e.Path)
		if err != nil {
			return fmt.Errorf("无法记录原位置上级目录身份：%w", err)
		}
		e.Parent = &parent
	}
	e.RunID = j.id
	e.Time = time.Now()
	if err := json.NewEncoder(j.f).Encode(e); err != nil {
		return err
	}
	return j.f.Sync()
}

func Read(path string) ([]Summary, error) { return read(path, nil) }
func Detail(path, id string) ([]Event, error) {
	events := []Event{}
	undone := map[string]bool{}
	pending := map[string]int{}
	_, err := read(path, func(e Event) {
		if e.RunID == id && e.Type == "undo" {
			undone[e.ID] = true
		}
		if e.RunID == id && e.Type == "item" {
			if n, ok := pending[e.ID]; ok && !e.Pending {
				events[n] = e
				delete(pending, e.ID)
				return
			}
			if e.Pending {
				pending[e.ID] = len(events)
			}
			events = append(events, e)
		}
	})
	if err == nil && len(pending) > 0 {
		ctx, cancel := settlementContext()
		defer cancel()
		for _, n := range pending {
			e := &events[n]
			e.Settled = e.settlement(ctx)
			e.Pending = e.Settled == ""
		}
	}
	// Earlier failures are already durable when a later move succeeds.
	// Join them on read without rewriting or recounting the journal.
	moved := map[string]bool{}
	for _, e := range events {
		if !e.Pending && e.Result != nil && e.Result.Error == "" && e.Result.TrashPath != "" {
			for _, id := range e.MovedIDs {
				moved[id] = true
			}
		}
	}
	for n, e := range events {
		events[n].Undone = e.Undone || undone[e.ID]
		if moved[e.ID] && e.Result != nil {
			e.Result.Error += MovedWithFolder
		}
	}
	return events, err
}
func read(path string, visit func(Event)) ([]Summary, error) {
	receiptPath := path + ".undo.json"
	stale := loadReceipts(receiptPath)
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		stale.prune(receiptPath)
		return []Summary{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	reader := bufio.NewReader(f)
	runs := []Summary{}
	index := map[string]int{}
	pending := map[[2]string]Event{}
	type target struct {
		bytes     int64
		available bool
	}
	targets := map[[2]string]target{}
	for n := 1; ; n++ {
		line, err := reader.ReadBytes('\n')
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if len(line) >= 2 && line[len(line)-2] == 0x1e {
			continue
		}
		var e Event
		invalid := func() error { return fmt.Errorf("历史记录第 %d 行损坏", n) }
		if json.Unmarshal(line, &e) != nil || e.RunID == "" || e.Time.IsZero() {
			return nil, invalid()
		}
		e.Settled = ""
		e.Undone = e.Type == "item" && !e.Pending && e.Result != nil && e.Result.Error == "" && !e.Result.Skipped && stale[e.RunID][e.ID].Equal(e.Time)
		if e.Undone {
			delete(stale[e.RunID], e.ID)
			if len(stale[e.RunID]) == 0 {
				delete(stale, e.RunID)
			}
		}
		if visit != nil {
			visit(e)
		}
		i, found := index[e.RunID]
		if e.Type == "run-start" {
			if found {
				return nil, invalid()
			}
			index[e.RunID] = len(runs)
			if e.Trigger == "" {
				e.Trigger = "manual"
			}
			runs = append(runs, Summary{TrashBytes: new(int64), Trigger: e.Trigger, RunID: e.RunID, Time: e.Time})
			continue
		}
		// Accept legacy inline undo events, but never emit new ones.
		// Read its byte count from the original event, never from the receipt.
		key := [2]string{e.RunID, e.ID}
		if found && e.Type == "undo" {
			if v, ok := targets[key]; ok {
				runs[i].UndoneIDs = append(runs[i].UndoneIDs, e.ID)
				runs[i].UndoneTrashBytes += v.bytes
				delete(targets, key)
			}
			continue
		}
		if !found || runs[i].Complete {
			return nil, invalid()
		}
		switch e.Type {
		case "item":
			if e.Result == nil || e.Path == "" || e.ID == "" {
				return nil, invalid()
			}
			if e.Pending {
				if e.Result.Error == "" || pending[key].Pending {
					return nil, invalid()
				}
				pending[key] = e
				runs[i].Pending++
				continue
			}
			if pending[key].Pending {
				delete(pending, key)
				runs[i].Pending--
			}
			runs[i].Count(*e.Result)
			if e.Undone {
				if e.Result.TrashPath != "" {
					runs[i].UndoneIDs = append(runs[i].UndoneIDs, e.ID)
					runs[i].UndoneTrashBytes += e.Result.Bytes
				}
				continue
			}
			if e.Result.Error == "" && !e.Result.Skipped {
				switch {
				case e.Result.Mode == scan.BranchDelete:
					targets[key] = target{available: true}
				case e.Result.TrashPath != "":
					info, err := os.Lstat(e.Result.TrashPath)
					targets[key] = target{bytes: e.Result.Bytes, available: e.Fingerprint != nil && err == nil && (info.Mode().IsRegular() || info.IsDir()) || os.IsNotExist(err) && canResume(path, e)}
				}
			}
		case "run-end":
			if runs[i].Pending != 0 {
				return nil, invalid()
			}
			runs[i].Complete = true
		default:
			return nil, invalid()
		}
	}
	// Detail resolves only its requested run. Raw visitors need no disk probes.
	if visit == nil && len(pending) > 0 {
		ctx, cancel := settlementContext()
		defer cancel()
		for _, e := range pending {
			if e.settlement(ctx) != "" {
				runs[index[e.RunID]].Pending--
			}
		}
	}
	for key, v := range targets {
		if v.available {
			runs[index[key[0]]].Undoable = true
		}
	}
	stale.prune(receiptPath)
	slices.Reverse(runs)
	return runs, nil
}

func Visit(path string, visit func(Event)) error { _, e := read(path, visit); return e }
