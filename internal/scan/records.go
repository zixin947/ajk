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
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/zixin947/ajk/internal/agent"
)

var deniedRecord = regexp.MustCompile(`(?i)(auth|credential|config|setting|secret|token|passwd|password|keychain|login|cookie|\.env)`)

func IsRecord(i Item) bool { return i.Kind == AgentLog || i.Kind == AgentSession }
func ValidRecord(home string, i Item) bool {
	if !IsRecord(i) || i.DeleteMode != Trash || deniedRecord.MatchString(filepath.Base(i.Path)) {
		return false
	}
	info, e := os.Lstat(i.Path)
	if e != nil || !info.Mode().IsRegular() || time.Since(info.ModTime()) < 10*time.Minute {
		return false
	}
	real, e := filepath.EvalSymlinks(i.Path)
	if e != nil || real != i.Path {
		return false
	}
	home, e = filepath.EvalSymlinks(home)
	if e != nil {
		return false
	}
	for _, p := range agent.All() {
		if p.ID == i.Agent {
			for _, r := range p.Records {
				rel, e := filepath.Rel(filepath.Join(home, r.Dir), real)
				if e == nil && filepath.IsLocal(rel) && regexp.MustCompile(r.Pattern).MatchString(filepath.ToSlash(rel)) && (r.Cwd != nil) == (i.Kind == AgentSession) {
					return true
				}
			}
		}
	}
	return false
}
func RecordReader(f *os.File) (io.Reader, func(), error) {
	if !strings.HasSuffix(f.Name(), ".zst") {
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
	for n := 0; n < 8 && s.Scan(); n++ {
		if cwd, e := r.Cwd(s.Bytes()); e == nil && filepath.IsAbs(cwd) {
			return filepath.Clean(cwd)
		}
	}
	return ""
}
func (s *scanner) records() {
	home, e := filepath.EvalSymlinks(s.home)
	if e != nil {
		s.warn(e)
		return
	}
	for _, p := range s.plugins {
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
			s.result.Roots = append(s.result.Roots, root)
			pattern := regexp.MustCompile(r.Pattern)
			err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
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
				if r.Cwd != nil {
					kind = AgentSession
				}
				cwd := recordProject(path, r)
				name := "未知"
				if cwd != "" {
					name = filepath.Base(cwd)
				}
				item := Item{ID: fmt.Sprintf("%x", sha256.Sum256([]byte(path))), Path: path, Kind: kind, Agent: p.ID, DeleteMode: Trash, Project: Project{Root: cwd, Name: name}}
				if !ValidRecord(home, item) {
					item.Protected = "最近仍有写入或状态未知"
				}
				s.result.Items = append(s.result.Items, item)
				return nil
			})
			if err != nil {
				s.warn(err)
			}
		}
	}
}
