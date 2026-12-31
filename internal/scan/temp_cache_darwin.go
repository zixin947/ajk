package scan

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
)

type tempHintKey struct{}
type tempHints map[string]tempSummaryPart

type tempStamp struct {
	Inode   uint64
	Changed int64
}
type tempSummary struct {
	Root, Session      tempStamp
	Activity, Measured time.Time
	Parts              []tempSummaryPart
}
type tempSummaryPart struct {
	Contents    *TempContents
	Path, Kind  string
	Digest      [32]byte
	Stamp       tempStamp
	Last        time.Time
	Bytes, Free int64
	Manual      bool
}

func stampTemp(path string, dir bool) tempStamp {
	st, e := os.Lstat(path)
	if e != nil || st.IsDir() != dir || !dir && !st.Mode().IsRegular() {
		return tempStamp{}
	}
	stat := st.Sys().(*syscall.Stat_t)
	if stat.Uid != uint32(os.Getuid()) {
		return tempStamp{}
	}
	return tempStamp{stat.Ino, stat.Ctimespec.Nano()}
}

// Directory ctime is not a recursive change token. This short-lived hint
// may miss an in-place descendant edit. It cannot authorize a deletion.
func displayTemps(ctx context.Context, v Item, sessions map[string]tempRecord) []Item {
	paths, e := appdir.Resolve()
	if e != nil {
		return tempItems(ctx, v, tempNow, sessions)
	}
	dir := filepath.Join(paths.Cache, "temp-display-v10")
	file := filepath.Join(dir, fmt.Sprintf("%x.json", sha256.Sum256([]byte(v.Path+"\x00"+v.Session))))
	current := tempSummary{Root: stampTemp(v.Path, true), Session: stampTemp(v.Session, false), Activity: v.LastActivity, Measured: tempNow()}
	if current.Root.Inode == 0 || v.Session != "" && current.Session.Inode == 0 {
		return nil
	}
	hints := tempHints{}
	if b, e := os.ReadFile(file); e == nil {
		var prior tempSummary
		if json.Unmarshal(b, &prior) == nil && prior.Root == current.Root && prior.Session == current.Session && prior.Activity.Equal(current.Activity) && !current.Measured.Before(prior.Measured) && current.Measured.Sub(prior.Measured) < 15*time.Minute {
			for _, part := range prior.Parts {
				hints[part.Path] = part
			}
			items := make([]Item, 0, len(prior.Parts))
			for _, p := range prior.Parts {
				if ctx.Err() != nil {
					return nil
				}
				whole := p.Kind == "remainder" && p.Manual && p.Contents != nil && p.Path == v.Path
				if !whole && (p.Manual && v.Session == "" || p.Path == v.Path) || p.Kind == "" || !contains(v.Path, p.Path) || p.Stamp.Inode == 0 || p.Stamp != stampTemp(p.Path, true) || p.Bytes < 0 || p.Free < 0 || p.Free > p.Bytes {
					break
				}
				i := v
				i.ActivityRoot = v.Path
				i.Path = p.Path
				i.Kind = Build
				i.StorageKind = "agent-temp"
				i.TempKind = p.Kind
				i.StrictOccupancy = true
				i.InteractiveOnly = true
				i.ID = i.PathID()
				i.LastActivity = p.Last
				i.ProjectActivity = p.Last.UTC().Format(time.RFC3339Nano)
				i.Size = Size{Bytes: p.Bytes, Freeable: &p.Free, Status: "complete"}
				i.DeleteMode = Trash

				if whole {
					i.TempContents = p.Contents
					i.DisplayName = "整个目录的其余部分 · " + filepath.Base(i.Path)
					i.Notice = p.Contents.remainderNotice()

				} else if p.Manual {
					i.Notice = tempManualNotice
				} else {
					i.DeleteMode = Permanent
					i.Rebuildable = true
					i.interactiveIdle = true
					i.Notice = "临时产物，确认时重新核验"
				}
				i.temp = &tempProof{root: v.Path, session: v.Session, digest: p.Digest}
				items = append(items, i)
			}
			if len(items) == len(prior.Parts) {
				return items
			}
		}
	}
	items := tempItems(context.WithValue(ctx, tempHintKey{}, hints), v, tempNow, sessions)
	for _, i := range items {
		i.temp.verify = nil
	}
	if len(items) == 0 || ctx.Err() != nil {
		return items
	}
	for _, i := range items {
		current.Parts = append(current.Parts, tempSummaryPart{i.TempContents, i.Path, i.TempKind, i.temp.digest, stampTemp(i.Path, true), i.LastActivity, i.Size.Bytes, i.Size.Estimate(), i.DeleteMode == Trash})
	}
	if os.MkdirAll(dir, 0700) == nil {
		if f, err := os.CreateTemp(dir, ".pending-"); err == nil {
			defer os.Remove(f.Name())
			err = json.NewEncoder(f).Encode(current)
			if f.Close() == nil && err == nil {
				_ = os.Rename(f.Name(), file)
			}
		}
	}
	return items
}
