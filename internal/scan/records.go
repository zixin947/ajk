package scan

import (
	"bufio"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/klauspost/compress/zstd"
	"github.com/zixin947/ajk/internal/agent"
	"github.com/zixin947/ajk/internal/safety/check"
)

var deniedRecord = agent.DeniedRecord

func IsRecord(i Item) bool {
	return i.Kind == AgentStorage || i.Kind == AgentLog || i.Kind == AgentSession
}
func RecordReader(f *os.File) (io.Reader, func(), error) {
	if !strings.HasSuffix(f.Name(), ".zst") && !strings.HasSuffix(f.Name(), ".zstd") {
		return f, func() {}, nil
	}
	d, e := zstd.NewReader(f, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(32<<20))
	if e != nil {
		return nil, nil, e
	}
	return d, d.Close, nil
}
func recordProject(path string, r agent.Record, copilot bool, display *string) (string, string) {
	if r.Cwd == nil {
		return "", "unsupported"
	}
	f, e := os.Open(path)
	if e != nil {
		return "", "unreadable"
	}
	defer f.Close()
	reader, close, e := RecordReader(f)
	if e != nil {
		return "", "unreadable"
	}
	defer close()
	lr := &io.LimitedReader{R: reader, N: 1 << 20}
	s := bufio.NewScanner(lr)
	s.Buffer(nil, 1<<20)
	n := 0
	for ; n < 64 && s.Scan(); n++ {
		cwd, err := r.Cwd(s.Bytes())
		// Reuse the same bounded header as the activity veto. Supplemental
		// evidence must never be passed back to discovery or project attribution.
		if copilot && *display == "" {
			var event struct {
				Data struct{ Context struct{ Cwd string } }
			}
			if json.Unmarshal(s.Bytes(), &event) == nil && filepath.IsAbs(event.Data.Context.Cwd) {
				*display = filepath.Clean(event.Data.Context.Cwd)
			}
		}
		if err == nil && filepath.IsAbs(cwd) {
			if *display != "" && *display != filepath.Clean(cwd) {
				return filepath.Clean(cwd), "ambiguous"
			}
			return filepath.Clean(cwd), ""
		}
	}
	if lr.N == 0 || n == 64 {
		return "", "header_limit"
	}
	if s.Err() != nil {
		return "", "unreadable"
	}
	return "", "no_project"
}
func (s *scanner) records(catalog bool) {
	blocked := make(map[string]bool)
	home, e := filepath.EvalSymlinks(s.home)
	if e != nil {
		s.warn(e)
		return
	}
	for _, p := range s.plugins {
		if p.DiscoverRecords != catalog {
			continue
		}
		left := 20000
		headers := 2048
		for _, r := range p.Records {
			root := filepath.Join(home, r.Dir)
			kind := AgentLog
			if r.Cwd != nil || r.Session {
				kind = AgentSession
			}
			category := (Item{Kind: kind, Agent: p.ID}).UsageKind()
			if runtime.GOOS == "darwin" && linkedSource(home, r.Dir) {
				s.result.Meter.link(p.ID, category, root)
				continue
			}
			real, e := filepath.EvalSymlinks(root)
			if os.IsNotExist(e) {
				continue
			}
			if e != nil || real != root {
				s.result.Meter.gap(p.ID, category, root, e)
				s.warn(fmt.Errorf("%s 日志目录不可用", p.ID))
				continue
			}

			pattern := regexp.MustCompile(r.Pattern)
			err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
				if catalog {
					left--
					if left < 0 {
						if left == -1 {
							s.result.Meter.limit(p.ID, category, root)
							s.warn(fmt.Errorf("%s 记录数量超过上限", p.ID))
						}
						return fs.SkipAll
					}
					if d != nil && d.IsDir() && path != root && !strings.Contains(r.Pattern, "/") {
						return fs.SkipDir
					}
				}
				if s.ctx.Err() != nil {
					return fs.SkipAll
				}
				if err != nil {
					if runtime.GOOS != "darwin" {
						return err
					}
					s.result.Meter.gap(p.ID, category, root, err)
					s.warn(fmt.Errorf("%s 部分记录不可读，已跳过", p.ID))
					// WalkDir already skips the contents of a directory it could not read.
					// SkipDir on a failed file would also skip all its remaining siblings.
					return nil
				}
				if !d.Type().IsRegular() || deniedRecord.MatchString(d.Name()) {
					return nil
				}
				rel, e := filepath.Rel(root, path)
				if e != nil {
					return nil
				}
				if !pattern.MatchString(filepath.ToSlash(rel)) {
					// Per-conversation SQLite files represent one session. Count sidecars
					// separately without inventing additional sessions or shared databases.
					if runtime.GOOS == "darwin" && r.Session && category == "session" {
						base := check.DatabaseName(rel)
						if base != "" && base != rel && pattern.MatchString(filepath.ToSlash(base)) {
							id := fmt.Sprintf("%x", sha256.Sum256([]byte("storage\x00"+path)))
							s.result.Items = append(s.result.Items, Item{ID: id, Kind: AgentStorage, Agent: p.ID, StorageKind: "other", Path: path, DeleteMode: ReportOnly, Protected: "仅显示占用"})
							s.result.Meter.put(id, Source{Location: root, File: true})
						}
					}
					return nil
				}
				var display string
				cwd, reason := "", "header_limit"
				if !catalog || headers > 0 {
					cwd, reason = recordProject(path, r, p.ID == "copilot" && runtime.GOOS == "darwin", &display)
					if display != "" && reason != "ambiguous" {
						reason = ""
					}
					if r.Cwd != nil {
						headers--
					}
				}
				name := "未知"
				// Nested WorkBuddy records were activity-only before they
				// became visible in usage. Do not turn them into new scan
				// roots, remembered projects or default-selection evidence.
				if runtime.GOOS == "darwin" && p.ID == "workbuddy" && filepath.Dir(rel) != "." {
					display, cwd = cwd, ""
				}
				if cwd != "" && excludedSession != nil {
					skip, ok := blocked[cwd]
					if !ok {
						skip = excludedSession(cwd)
						blocked[cwd] = skip
					}
					if skip {
						cwd = ""
					}
				}
				if cwd != "" {
					name = filepath.Base(cwd)
				}
				item := Item{ID: fmt.Sprintf("%x", sha256.Sum256([]byte(path))), Path: path, Kind: kind, Agent: p.ID, DeleteMode: ReportOnly, Project: Project{Root: cwd, Name: name}}
				if runtime.GOOS == "darwin" {
					loc := root
					if category == "database" {
						loc = path
					}
					s.result.Meter.put(item.ID, Source{File: true, Location: loc, Reason: reason, DisplayRoot: display})
				}
				s.result.Items = append(s.result.Items, item)
				return nil
			})
			if err != nil {
				s.result.Meter.gap(p.ID, category, root, err)
				s.warn(err)
			}
		}
	}
}

func linkedSource(home, rel string) bool {
	dir := home
	for _, part := range strings.Split(rel, "/") {
		dir = filepath.Join(dir, part)
		st, err := os.Lstat(dir)
		if err != nil {
			return false
		}
		if st.Mode()&os.ModeSymlink != 0 {
			return true
		}
	}
	return false
}
