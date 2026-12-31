package scan

import (
	"context"
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/zixin947/ajk/internal/appdir"
)

// RunPhased publishes the ordinary scan before any temporary tree is opened.
// Neither this API nor its disk cache is used for planning or execution.
func RunPhased(ctx context.Context, home string, c appdir.Config, watch func(Progress), prior map[string]Item, first func(Result)) Result {
	s := newScanner()
	s.preview = first
	if inventoryBases != nil {
		s.inventoryRoots = inventoryBases(home)
	}
	return s.run(ctx, home, c, nil, true, watch, nil, prior)
}

var tempLabels = map[string]string{"uv-wheel": "uv 缓存", "npm-content": "npm 缓存", "pip": "pip 缓存", "cargo": "Cargo 缓存", "mod": "Go 模块缓存", "go": "Go 编译缓存", "rust": "Rust 构建产物", "build": "前端构建产物"}

// TempRows projects only for display. Group identifiers never name a
// filesystem target. Expansion uses the exact server-side snapshot.
func TempRows(items []Item) ([]Item, map[string][]string) {
	rows := make([]Item, 0, len(items))
	groups := map[string]int{}
	members := map[string][]string{}
	for _, v := range items {
		if v.TempRemainder() && v.Protected != "" {
			continue
		}
		if v.TempRemainder() || !v.Temporary() || v.DeleteMode != Permanent && v.TempKind == "" {
			rows = append(rows, v)
			continue
		}
		kind := v.TempKind
		if kind == "" {
			kind = strings.TrimPrefix(v.Notice, "只清理临时目录中的可重建产物 · ")
		}
		label := tempLabels[kind]
		if label == "" || kind == "build" || kind == "rust" {
			v.DisplayName = filepath.Base(filepath.Dir(v.Path)) + " · " + filepath.Base(v.Path)
			v.Project.Name = v.DisplayName
			rows = append(rows, v)
			continue
		}
		key := fmt.Sprintf("%s\x00%s\x00%t\x00%s\x00%s", v.Project.Root, kind, v.DefaultSelected, v.Protected, v.DeleteMode)
		n, ok := groups[key]
		if !ok {
			n = len(rows)
			groups[key] = n
			row := v
			row.ID = fmt.Sprintf("%x", sha256.Sum256([]byte("temp-group\x00"+key)))
			row.DisplayName = label
			row.Project.Name = label
			row.Path = filepath.Dir(v.Path)
			if kind != "uv-wheel" {
				row.Path = v.Path
			}
			row.temp = nil
			row.Size = Size{Status: "complete", Freeable: new(int64)}
			rows = append(rows, row)
		}
		row := &rows[n]
		for !contains(row.Path, v.Path) && filepath.Dir(row.Path) != row.Path {
			row.Path = filepath.Dir(row.Path)
		}
		row.Size.Bytes += v.Size.Bytes
		*row.Size.Freeable += v.Size.Estimate()
		if v.LastActivity.After(row.LastActivity) {
			row.LastActivity = v.LastActivity
		}
		members[row.ID] = append(members[row.ID], v.ID)
		row.Notice = fmt.Sprintf("%s · %d 个已核验分块", label, len(members[row.ID]))
		if v.DeleteMode == Trash {
			row.Notice = fmt.Sprintf("%s · %d 个分块，%s", label, len(members[row.ID]), tempManualNotice)
		}
	}
	for n, row := range rows {
		if ids := members[row.ID]; len(ids) > 0 {
			delete(members, row.ID)
			rows[n].ID = fmt.Sprintf("%x", sha256.Sum256([]byte("temp-members\x00"+strings.Join(ids, "\x00"))))
			members[rows[n].ID] = ids
		}
	}
	return rows, members
}

func ExpandTemps(items []Item, ids map[string]bool) {
	_, groups := TempRows(items)
	for id, children := range groups {
		if ids[id] {
			delete(ids, id)
			for _, child := range children {
				ids[child] = true
			}
		}
	}
}
