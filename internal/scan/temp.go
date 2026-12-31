package scan

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"time"
)

const tempManualNotice = "没法确认全是安装生成的，手动选中后移入废纸篓"

// Only a live scan can issue this capability. History and UI snapshots
// deliberately lose it and must go through discovery again.
type tempProof struct {
	remaining     int64
	removed       func(*Item, Item)
	root, session string
	digest        [32]byte
	verify        func(context.Context, Item, string) error
}

var tempNow = time.Now
var addTemps func(*scanner, *Selection)

func (i Item) Temporary() bool { return i.StorageKind == "agent-temp" || i.temp != nil }
func (i Item) TempSession() string {
	if i.temp == nil {
		return ""
	}
	return i.temp.session
}
func (i Item) HasTempSnapshot() bool { return i.temp != nil }
func (i Item) SameTemp(j Item) bool {
	return i.temp != nil && j.temp != nil && i.DeleteMode == j.DeleteMode && i.TempKind == j.TempKind && i.temp.digest == j.temp.digest && (i.DeleteMode == Permanent || i.temp.session == j.temp.session)
}
func (i Item) CheckTemp(ctx context.Context, staged string) error {
	if i.TempKind == "" || (i.Path == i.ActivityRoot) != i.TempRemainder() || i.temp == nil || i.temp.verify == nil || i.Unattended || !i.InteractiveOnly || i.ActivityRoot != i.temp.root || i.Kind != Build || i.Rebuildable != (i.DeleteMode == Permanent) {
		return errors.New("临时目录需重新交互确认")
	}
	return i.temp.verify(ctx, i, staged)
}

type tempCall struct {
	creation
	session, agent string
}
type creation struct {
	At, Finished time.Time
	Template     bool
	Printed      bool   `json:",omitempty"`
	Captured     bool   `json:",omitempty"`
	Result       string `json:",omitempty"`
	Mention      bool
	Path         string
	Call         string `json:",omitempty"`
}

type TempContents struct {
	NestedApp    bool  `json:"nestedApp,omitempty"`
	Dependencies int64 `json:"dependencies"`
	Environments int64 `json:"environments"`
	Build        int64 `json:"build"`
	Other        int64 `json:"other"`
	Reports      bool  `json:"reports"`
	Scripts      bool  `json:"scripts"`
	Database     bool  `json:"database"`
	Sensitive    bool  `json:"sensitive"`
	Git          bool  `json:"git"`
}

func (i Item) TempRemainder() bool { return i.Temporary() && i.TempKind == "remainder" }
func (i *Item) TempRemoved(part Item) {
	if i.TempRemainder() && i.temp != nil && i.temp.removed != nil && part.Temporary() {
		i.temp.removed(i, part)
	}
}

func (i Item) PathID() string {
	path := i.Path
	if i.TempRemainder() {
		path = "remainder\x00" + path
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(path)))
}

// MovedBytes uses the verified tree at execution, independent of picker estimates.
func (i Item) MovedBytes() int64 {
	if i.TempRemainder() && i.temp != nil && i.temp.verify != nil {
		return i.temp.remaining
	}
	return i.Size.Estimate()
}
