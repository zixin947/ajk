package scan

import (
	"bufio"
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/klauspost/compress/zstd"
	"github.com/zixin947/ajk/internal/agent"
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
func recordProject(path string, r agent.Record) string {
	if r.Cwd == nil {
		return ""
	}
	f, e := os.Open(path)
	if e != nil {
		return ""
	}
	defer f.Close()
	reader, close, e := RecordReader(f)
	if e != nil {
		return ""
	}
	defer close()
	s := bufio.NewScanner(io.LimitReader(reader, 1<<20))
	s.Buffer(nil, 1<<20)
	for n := 0; n < 64 && s.Scan(); n++ {
		if cwd, e := r.Cwd(s.Bytes()); e == nil && filepath.IsAbs(cwd) {
			return filepath.Clean(cwd)
		}
	}
	return ""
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
			real, e := filepath.EvalSymlinks(root)
			if os.IsNotExist(e) {
				continue
			}
			if e != nil || real != root {
				s.warn(fmt.Errorf("%s 日志目录不可用", p.ID))
				continue
			}

			pattern := regexp.MustCompile(r.Pattern)
			err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
				if catalog {
					left--
					if left < 0 {
						if left == -1 {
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
					return err
				}
				if !d.Type().IsRegular() || deniedRecord.MatchString(d.Name()) {
					return nil
				}
				rel, e := filepath.Rel(root, path)
				if e != nil || !pattern.MatchString(filepath.ToSlash(rel)) {
					return nil
				}
				kind := AgentLog
				if r.Cwd != nil || r.Session {
					kind = AgentSession
				}
				cwd := ""
				if !catalog || headers > 0 {
					cwd = recordProject(path, r)
					if r.Cwd != nil {
						headers--
					}
				}
				name := "未知"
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
				s.result.Items = append(s.result.Items, item)
				return nil
			})
			if err != nil {
				s.warn(err)
			}
		}
	}
}
