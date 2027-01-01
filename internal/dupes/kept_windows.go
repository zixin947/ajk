package dupes

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/history"
)

// When a copy goes, the user is told that the other one stays. By the next look
// it is no longer a copy, and could pass for a leftover. So what was promised is
// kept on disk. It may be moved, renamed or changed later, so its size is noted
// too, and that of each large file in it.
type promise struct {
	Path  string  `json:"path"`
	Bytes int64   `json:"bytes"`
	Files int     `json:"files"`
	Large []int64 `json:"large,omitempty"`
}

// large is a size that hardly two files share by chance.
const large = 64 << 10

type promises struct {
	Copies []promise `json:"copies"`
}

// memory is how many are kept in mind, the latest ones.
const memory = 20000

func promiseFile(p appdir.Paths) string { return filepath.Join(p.State, "kept-copies.json") }

func promised(p appdir.Paths) ([]promise, error) {
	b, err := os.ReadFile(promiseFile(p))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	var kept promises
	if err == nil {
		err = json.Unmarshal(b, &kept)
	}
	if err == nil && kept.Copies == nil {
		err = errors.New("内容不完整")
	}
	if err != nil {
		return nil, fmt.Errorf("读不出答应留下的文件: %w", err)
	}
	return kept.Copies, nil
}

// keepPromises adds some to those on disk.
func keepPromises(p appdir.Paths, more []promise) error {
	kept, err := promised(p)
	if err != nil {
		return err
	}
	for _, m := range more {
		if !slices.ContainsFunc(kept, func(k promise) bool {
			return strings.EqualFold(k.Path, m.Path) && k.Bytes == m.Bytes && k.Files == m.Files && slices.Equal(k.Large, m.Large)
		}) {
			kept = append(kept, m)
		}
	}
	b, err := json.Marshal(promises{append([]promise{}, kept[max(0, len(kept)-memory):]...)})
	if err == nil {
		err = os.MkdirAll(p.State, 0700)
	}
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(p.State, ".kept-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err != nil || e != nil {
		return errors.Join(err, e)
	}
	return os.Rename(f.Name(), promiseFile(p))
}

// promise tells how much is in a place that is to stay.
func (f *finder) promise(path string) promise {
	p := promise{Path: path}
	for _, x := range f.at(strings.ToLower(path)) {
		p.Bytes += x.size
		p.Files++
		if x.size >= large {
			p.Large = append(p.Large, x.size)
		}
	}
	slices.Sort(p.Large)
	p.Large = slices.Compact(p.Large)
	p.Large = p.Large[max(0, len(p.Large)-100):]
	return p
}

// returned lists what was cleaned once and is there again as it was. Somebody took
// it back out of the bin, or from a backup, and will want to keep it.
func (f *finder) returned() (out []string, _ error) {
	err := history.Visit(f.o.Paths.HistoryFile(), func(e history.Event) {
		if e.Type != "item" || e.Kind != Kind && e.Kind != KindLeft || e.Result == nil || e.Result.Error != "" && !Destroyed(*e.Result) {
			return
		}
		low := strings.ToLower(e.Path)
		born := f.born[low]
		if x := f.byLow[low]; x != nil {
			born = x.raw
		}
		if born != 0 && born < e.Time.UnixNano() {
			out = append(out, low)
		}
	})
	if err != nil {
		return nil, fmt.Errorf("读不出清理历史: %w", err)
	}
	return out, nil
}

// bound lists the places in the project that were promised to stay, wherever
// they are now.
func (f *finder) bound() ([]string, error) {
	kept, err := promised(f.o.Paths)
	if err != nil || len(kept) == 0 {
		return nil, err
	}
	type load struct {
		bytes int64
		files int
	}
	loads, parts := map[load]bool{}, map[int64]bool{}
	var out []string
	for _, k := range kept {
		loads[load{k.Bytes, k.Files}] = k.Bytes > 0
		for _, size := range k.Large {
			parts[size] = size >= large
		}
		out = append(out, strings.ToLower(k.Path))
	}
	sums := map[string]load{}
	for _, x := range f.files {
		if loads[load{x.size, 1}] || parts[x.size] {
			out = append(out, x.low)
		}
		f.up(x.low, func(d string) bool {
			s := sums[d]
			sums[d] = load{s.bytes + x.size, s.files + 1}
			return true
		})
	}
	for d, s := range sums {
		if loads[s] {
			out = append(out, d)
		}
	}
	return out, nil
}
