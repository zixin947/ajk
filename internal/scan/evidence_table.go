//go:build windows || darwin

package scan

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/crew"
)

var prepareRecords func(*scanner)
var recordFolders func(string, []byte) []string

func init() { platformWrites = (*scanner).tableWrites }

const (
	tableFormat = 2
	// A line can hold a whole file. Longer ones are passed over.
	lineLimit = 32 << 20
	tailSize  = 4096
)

// One scan starts no more records after this much text, and the next scan
// goes on from there.
var readLimit int64 = 2 << 30

// writeTable remembers which files the agents' records name, so that a record
// is read in full once and later only where it grew. It saves reading and
// nothing else: every scan looks at the disk and asks git again.
type writeTable struct {
	background bool
	progress   func(int, int)
	Format     int `json:"format"`
	// Another build may understand more kinds of records, and starts over.
	Program string                 `json:"program"`
	Records map[string]recordTable `json:"records"`
}

var readActions func(*scanner, writeTable, []Item)
var parseTemp func(*recordTable, string, []byte)

var parseActions func(string, []byte) []action

type recordTable struct {
	DeferredTemp bool       `json:"deferredTemp,omitempty"`
	Creations    []creation `json:"creations,omitempty"`
	Commands     []action   `json:"commands,omitempty"`
	Size         int64      `json:"size"`
	Modified     time.Time  `json:"modified"`
	// Read ends the last whole line, and Tail is the hash of what is before it.
	Read  int64        `json:"read"`
	Tail  string       `json:"tail"`
	Files []agentWrite `json:"files"`
	// Started is the earliest time among the first lines. A session forked
	// from another one opens with its own time, and the older history follows.
	Started time.Time `json:"started"`
	// Ended is the last time a Codex record gives. Packing a record sets its
	// file back to when the session began.
	Ended time.Time `json:"ended"`
	lines int
	// Folders holds the full paths files were written or changed in.
	Folders []string `json:"folders"`
}
type agentWrite struct {
	Name string    `json:"name"`
	At   time.Time `json:"at"`
}

// namesFiles says that the records of an agent are understood well enough to
// tell which files it wrote. The others are not worth reading in full.
func namesFiles(owner string) bool { return owner == "claudecode" || owner == "codex" }

func program() string {
	if runtime.GOOS == "darwin" {
		return "mac-records-17"
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	info, err := os.Stat(exe)
	if err != nil {
		return ""
	}
	return fmt.Sprint(info.Size(), "-", info.ModTime().UnixNano())
}

func tableFile(p appdir.Paths) string { return filepath.Join(p.Cache, "agent-writes.json") }

// loadTable starts empty whenever the table is missing or in doubt.
func loadTable(p appdir.Paths) writeTable {
	empty := writeTable{Format: tableFormat, Program: program(), Records: map[string]recordTable{}}
	b, err := os.ReadFile(tableFile(p))
	var t writeTable
	if err != nil || json.Unmarshal(b, &t) != nil || t.Format != empty.Format || t.Program == "" || t.Program != empty.Program || t.Records == nil {
		return empty
	}
	return t
}

// save may fail. The next scan then reads the records again.
func (t writeTable) save(p appdir.Paths) error {
	if err := os.MkdirAll(p.Cache, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(p.Cache, ".writes-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(t)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), tableFile(p))
}

// update brings the table up to date with the records. It returns how much
// text it read and how many records had to wait for the next scan.
func (t *writeTable) update(ctx context.Context, records []Item) (read int64, waiting int) {
	var total, late atomic.Int64
	var done atomic.Int64
	fresh := make([]recordTable, len(records))
	crew.Each(len(records), func(n int) {
		if t.progress != nil {
			defer func() { t.progress(int(done.Add(1)), len(records)) }()
		}
		r := records[n]
		old, known := t.Records[r.Path]
		fresh[n] = old
		upgrade := old.DeferredTemp && !t.background
		if upgrade {
			old, known = recordTable{}, false
		}
		info, err := os.Lstat(r.Path)
		if err != nil || known && info.Size() == old.Size && info.ModTime().Equal(old.Modified) {
			return
		}
		if ctx.Err() != nil || runtime.GOOS == "windows" && total.Load() >= readLimit {
			late.Add(1)
			return
		}
		next, size, err := readRecordMode(ctx, r, old, t.background)
		if upgrade && (err != nil || ctx.Err() != nil) {
			late.Add(1)
			total.Add(size)
			return
		}
		if runtime.GOOS == "darwin" && ctx.Err() != nil && next.Read > old.Read {
			late.Add(1)
			next.Size = -1
			fresh[n] = next
			total.Add(size)
			return
		}
		if ctx.Err() != nil {
			late.Add(1)
			return
		}
		total.Add(size)
		if err != nil {
			// Keep what is known, and try again next time.
			next.Size = -1
			next.Read = 0
			for _, w := range old.Files {
				next.add(w)
			}
			for _, folder := range old.Folders {
				next.addFolder(folder)
			}
			if next.Started.IsZero() {
				next.Started = old.Started
			}
			if old.Ended.After(next.Ended) {
				next.Ended = old.Ended
			}
		}
		fresh[n] = next
	})
	for n, r := range records {
		t.Records[r.Path] = fresh[n]
	}
	return total.Load(), int(late.Load())
}

func (r *recordTable) add(w agentWrite) {
	n := slices.IndexFunc(r.Files, func(f agentWrite) bool { return f.Name == w.Name })
	if n < 0 {
		r.Files = append(r.Files, w)
	} else if w.At.Before(r.Files[n].At) {
		r.Files[n].At = w.At
	}
}

func readRecord(ctx context.Context, record Item, old recordTable) (recordTable, int64, error) {
	return readRecordMode(ctx, record, old, false)
}
func readRecordMode(ctx context.Context, record Item, old recordTable, background bool) (recordTable, int64, error) {
	f, err := os.Open(record.Path)
	if err != nil {
		return recordTable{}, 0, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return recordTable{}, 0, err
	}
	next := recordTable{Size: info.Size(), Modified: info.ModTime(), DeferredTemp: background}
	packed := strings.HasSuffix(record.Path, ".zst")
	// Records are only ever added to. One that shrank or differs is read anew.
	// An unterminated last line was parsed but is not in Read. Rebuild
	// rather than applying it twice when the newline arrives.
	if !packed && (len(old.Creations) == 0 || old.Size < 0 || old.Read == old.Size) && old.Read > 0 && old.Read <= info.Size() && tail(f, old.Read) == old.Tail {
		next.Read = old.Read
		next.Creations = slices.Clone(old.Creations)
		next.Commands = slices.Clone(old.Commands)
		next.Files = slices.Clone(old.Files)
		next.Started, next.Ended = old.Started, old.Ended
		next.Folders = slices.Clone(old.Folders)
	}
	if _, err = f.Seek(next.Read, io.SeekStart); err != nil {
		return recordTable{}, 0, err
	}
	reader, done, err := RecordReader(f)
	if err != nil {
		return recordTable{}, 0, err
	}
	defer done()
	start, pos := next.Read, next.Read
	lines := bufio.NewReaderSize(reader, 256<<10)
	var line []byte
	for long := false; ; {
		part, e := lines.ReadSlice('\n')
		pos += int64(len(part))
		if long = long || len(line)+len(part) > lineLimit; !long {
			line = append(line, part...)
		}
		if ctx.Err() != nil {
			if !packed && runtime.GOOS == "darwin" {
				next.Tail = tail(f, next.Read)
			}
			return next, pos - start, ctx.Err()
		}
		if e == bufio.ErrBufferFull {
			continue
		}
		if !long {
			next.parse(record.Agent, line)
		}
		line, long = line[:0], false
		if e == io.EOF {
			break
		}
		if e != nil {
			return next, pos - start, e
		}
		next.Read = pos
	}
	if !packed {
		next.Tail = tail(f, next.Read)
	}
	return next, pos - start, nil
}

func tail(f *os.File, end int64) string {
	b := make([]byte, min(end, tailSize))
	if _, err := f.ReadAt(b, end-int64(len(b))); err != nil {
		return "unknown"
	}
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

func (r *recordTable) addFolder(folder string) {
	if !slices.Contains(r.Folders, folder) {
		r.Folders = append(r.Folders, folder)
	}
}

// last is when the session was last added to.
func (r recordTable) last() time.Time {
	if r.Ended.After(r.Modified) {
		return r.Ended
	}
	return r.Modified
}

func (r *recordTable) parse(owner string, line []byte) {
	if parseTemp != nil && !r.DeferredTemp {
		parseTemp(r, owner, line)
	}
	if parseActions != nil {
		r.Commands = append(r.Commands, parseActions(owner, line)...)
	}
	if rest, ok := bytes.CutPrefix(line, []byte(`{"timestamp":"`)); ok {
		text, _, _ := bytes.Cut(rest[:min(len(rest), 64)], []byte(`"`))
		if t, err := time.Parse(time.RFC3339, string(text)); err == nil && t.After(r.Ended) {
			r.Ended = t
		}
	}
	if r.lines++; r.lines <= 64 {
		var event struct{ Timestamp time.Time }
		if json.Unmarshal(line, &event) == nil && !event.Timestamp.IsZero() && (r.Started.IsZero() || event.Timestamp.Before(r.Started)) {
			r.Started = event.Timestamp
		}
	}
	if recordFolders != nil && (bytes.Contains(line, []byte("apply_patch")) || bytes.Contains(line, []byte("Edit")) || bytes.Contains(line, []byte("Write"))) {
		for _, folder := range recordFolders(owner, line) {
			r.addFolder(folder)
		}
	}
	if !bytes.Contains(line, []byte("Write")) && !bytes.Contains(line, []byte("apply_patch")) {
		return
	}
	var event evidence
	if json.Unmarshal(line, &event) != nil || event.Timestamp.IsZero() {
		return
	}
	for _, name := range event.writes(owner) {
		if name != "" {
			r.add(agentWrite{name, event.Timestamp})
		}
	}
}

// place is a named file as one record sees it.
type place struct{ cwd, name string }
type target struct{ path, rel string }

func (s *scanner) tableWrites() map[string]Item {
	if prepareRecords != nil {
		prepareRecords(s)
	}
	seen := map[string]Item{}
	// Half a list of sessions would drop the others from the table.
	if s.ctx.Err() != nil {
		return seen
	}
	folders := map[string]string{}
	kept := map[string]bool{}
	var records []Item
	for _, r := range s.result.Items {
		if r.Kind != AgentSession {
			continue
		}
		kept[r.Path] = true
		if r.Project.Root == "" || !namesFiles(r.Agent) {
			continue
		}
		cwd, ok := folders[r.Project.Root]
		if !ok {
			real, err := filepath.EvalSymlinks(r.Project.Root)
			if err == nil && slices.ContainsFunc(s.result.Roots, func(root string) bool { return contains(root, real) }) {
				cwd = real
			}
			folders[r.Project.Root] = cwd
		}
		if cwd != "" || runtime.GOOS == "darwin" {
			records = append(records, r)
		}
	}
	if len(records) == 0 {
		return seen
	}
	paths, err := appdir.Resolve()
	if err != nil {
		s.warn(err)
		return seen
	}
	table := loadTable(paths)
	if runtime.GOOS == "darwin" && s.watch != nil {
		table.progress = func(n, total int) {
			s.tell(Progress{Phase: "records", Done: n, Total: total, Current: "正在读取 Agent 记录"})
		}
	}
	before := len(table.Records)
	for path := range table.Records {
		if !kept[path] {
			delete(table.Records, path)
		}
	}
	ctx := s.ctx
	if runtime.GOOS == "darwin" {
		times := make(map[string]time.Time, len(records))
		for _, r := range records {
			if f, e := os.Lstat(r.Path); e == nil {
				times[r.Path] = f.ModTime()
			}
		}
		slices.SortStableFunc(records, func(a, b Item) int { return times[b.Path].Compare(times[a.Path]) })
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
	}
	table.background = s.background
	read, waiting := table.update(ctx, records)
	if waiting > 0 {
		s.warn(fmt.Errorf("还有 %d 个会话没有读完，再次扫描会继续", waiting))
	}
	if read > 0 || before != len(table.Records) {
		_ = table.save(paths)
	}

	if s.ctx.Err() != nil {
		return seen
	}
	if readActions != nil {
		readActions(s, table, records)
	}
	// Look at each named file once, however many records name it.
	places := map[place]target{}
	var names []place
	for _, r := range records {
		if folders[r.Project.Root] == "" {
			continue
		}
		for _, w := range table.Records[r.Path].Files {
			p := recordPlace(folders[r.Project.Root], r.Project.Root, w.Name)
			if _, ok := places[p]; !ok {
				places[p] = target{}
				names = append(names, p)
			}
		}
	}
	targets := make([]target, len(names))
	crew.Each(len(names), func(n int) { targets[n] = locate(names[n]) })
	ask := map[string][]string{}
	for n, p := range names {
		places[p] = targets[n]
		if targets[n].rel != "" {
			ask[p.cwd] = append(ask[p.cwd], targets[n].rel)
		}
	}
	var cwds []string
	for cwd, files := range ask {
		slices.Sort(files)
		ask[cwd] = slices.Compact(files)
		cwds = append(cwds, cwd)
	}
	answers := make([]map[string]bool, len(cwds))
	crew.Each(len(cwds), func(n int) { answers[n] = untracked(s.ctx, cwds[n], ask[cwds[n]]) })
	reported := map[string]map[string]bool{}
	for n, cwd := range cwds {
		reported[cwd] = answers[n]
	}
	for _, r := range records {
		cwd := folders[r.Project.Root]
		if folders[r.Project.Root] == "" {
			continue
		}
		for _, w := range table.Records[r.Path].Files {
			t := places[recordPlace(cwd, r.Project.Root, w.Name)]
			if t.rel == "" || !reported[cwd][t.rel] {
				continue
			}
			if prev, ok := seen[t.path]; ok && !w.At.Before(*prev.CreatedAt) {
				continue
			}
			seen[t.path] = Item{Path: t.path, ID: fmt.Sprintf("%x", sha256.Sum256([]byte(t.path))), Agent: r.Agent, Project: r.Project, Kind: AgentFile, DeleteMode: ReportOnly, Protected: "Agent 写入证据，仅报告", Session: filepath.Base(r.Path), CreatedAt: &w.At}
		}
	}
	return seen
}

// A record may use the original spelling (for example /var instead of
// /private/var). Resolve relative to the canonical folder before containment.
func recordPlace(cwd, raw, name string) place {
	if runtime.GOOS == "darwin" && cwd != raw && filepath.IsAbs(name) && contains(raw, name) {
		rel, _ := filepath.Rel(raw, name)
		name = filepath.Join(cwd, rel)
	}
	return place{cwd, name}
}

// locate finds a regular file inside the record's folder, or nothing.
func locate(p place) target {
	name := p.name
	if !filepath.IsAbs(name) {
		name = filepath.Join(p.cwd, name)
	}
	if runtime.GOOS == "darwin" && !contains(p.cwd, name) {
		return target{}
	}
	if _, err := os.Lstat(name); err != nil {
		return target{}
	}
	path, err := filepath.EvalSymlinks(name)
	if err != nil || !contains(p.cwd, path) {
		return target{}
	}
	if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
		return target{}
	}
	rel, err := filepath.Rel(p.cwd, path)
	if err != nil {
		return target{}
	}
	return target{path, filepath.ToSlash(rel)}
}
