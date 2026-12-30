package scan

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/zixin947/ajk/internal/agent"
	"github.com/zixin947/ajk/internal/safety/check"
)

func init() {
	allocatedBlocks = func(path string, st os.FileInfo) (int64, error) {
		stat := st.Sys().(*syscall.Stat_t)
		// Bulk directory metadata has length but no allocated block count.
		// Only meter sources need a fresh stat, never ordinary build trees.
		if _, bulk := st.(*metadata); bulk {
			var current syscall.Stat_t
			if err := syscall.Lstat(path, &current); err != nil {
				return 0, err
			}
			if current.Dev != stat.Dev || current.Ino != stat.Ino || current.Size != stat.Size {
				return 0, os.ErrInvalid
			}
			stat = &current
		}
		return stat.Blocks * 512, nil
	}
	collectStorage = func(s *scanner) {
		home, err := filepath.EvalSymlinks(s.home)
		if err != nil {
			return
		}
		s.result.Meter.Projects = append([]string{}, s.repos...)
		for dir, a := range s.times {
			if a.projectMarker {
				s.result.Meter.Projects = append(s.result.Meter.Projects, dir)
			}
		}
		// Fixed roots only. No requests to the model server or link traversal.
		for id, dir := range map[string]string{"ollama": ".ollama/models", "lmstudio": ".lmstudio/models"} {
			s.storage(home, id, agent.Storage{Kind: "model", Path: dir})
		}
		for _, p := range s.plugins {
			for _, loc := range p.Storage {
				if s.ctx.Err() != nil {
					return
				}
				s.storage(home, p.ID, loc)
				if p.ID == "cursor" && loc.Kind == "blob" {
					s.interruptedBlobs(home, loc)
				}
			}
		}
	}
	allocatedSize = func(path string) (int64, error) {
		info, e := os.Lstat(path)
		if e != nil {
			return 0, e
		}
		return info.Sys().(*syscall.Stat_t).Blocks * 512, nil
	}
}

// Descend only through actual directories. A missing optional source is
// different from an existing one that could not be safely measured.
func (s *scanner) storage(home, id string, loc agent.Storage) {
	path := filepath.Join(home, loc.Path)
	if loc.Kind == "blob" {
		cacheID := fmt.Sprintf("%x", sha256.Sum256([]byte(path)))
		if _, ok := s.result.Meter.Sources[cacheID]; ok {
			return
		}
	}
	gap := func(p string, e error) { s.result.Meter.gap(id, loc.Kind, p, e) }
	base := filepath.Dir(path)
	children := loc.ChildFile != "" || loc.ChildPrefix != "" || loc.SQLiteDir
	if children {
		base = path
	}
	dir := home
	rel, _ := filepath.Rel(home, base)
	for _, name := range strings.Split(rel, string(filepath.Separator)) {
		dir = filepath.Join(dir, name)
		st, e := os.Lstat(dir)
		if os.IsNotExist(e) {
			return
		}
		if e == nil && st.Mode()&os.ModeSymlink != 0 {
			s.result.Meter.link(id, loc.Kind, path)
			return
		}
		if e != nil || !st.IsDir() {
			gap(path, e)
			return
		}
	}
	add := func(path string) {
		db := loc.Kind == "database"
		suffixes := []string{""}
		if db && !loc.PlainFile {
			suffixes = append(suffixes, "-wal", "-shm", "-journal")
		}
		for _, suffix := range suffixes {
			file := path + suffix
			st, e := os.Lstat(file)
			if os.IsNotExist(e) {
				continue
			}
			if e == nil && st.Mode()&os.ModeSymlink != 0 {
				s.result.Meter.link(id, loc.Kind, file)
				continue
			}
			if e != nil || (db || loc.PlainFile) && !st.Mode().IsRegular() || !(db || loc.PlainFile) && !st.IsDir() {
				gap(file, e)
				continue
			}
			note := loc.Note
			if suffix != "" {
				note += " 旁文件 " + suffix
			}
			i := Item{Kind: AgentStorage, projectLogPrefix: loc.ProjectLogPrefix, StorageKind: loc.Kind, Agent: id, Path: file, ID: fmt.Sprintf("%x", sha256.Sum256([]byte("storage\x00"+file))), DeleteMode: ReportOnly, Protected: "仅显示占用", Notice: note}
			s.result.Meter.put(i.ID, Source{Location: file, File: st.Mode().IsRegular()})
			s.result.Items = append(s.result.Items, i)
		}
	}
	if !children {
		add(path)
		return
	}
	entries, e := os.ReadDir(path)
	if e != nil {
		gap(path, e)
	}
	seen := map[string]bool{}
	for n, d := range entries {
		if s.ctx.Err() != nil {
			return
		}
		if n >= 20000 {
			s.result.Meter.limit(id, loc.Kind, path)
			return
		}
		if loc.SQLiteDir {
			base := check.DatabaseName(d.Name())
			if base != "" && !seen[base] {
				seen[base] = true
				add(filepath.Join(path, base))
			}
			continue
		}
		if !strings.HasPrefix(d.Name(), loc.ChildPrefix) {
			continue
		}
		sub := filepath.Join(path, d.Name())
		if d.Type()&os.ModeSymlink != 0 {
			s.result.Meter.link(id, loc.Kind, sub)
			continue
		}
		if d.IsDir() {
			add(filepath.Join(sub, loc.ChildFile))
		}
	}
}

// Interrupted Cursor deletions are visible alongside the live cache. Their
// storage IDs never become agent-cleanup IDs, even during a partial refresh.
func (s *scanner) interruptedBlobs(home string, loc agent.Storage) {
	base := filepath.Dir(loc.Path)
	parent := filepath.Join(home, base)
	if !realDir(parent) {
		return
	}
	entries, err := os.ReadDir(parent)
	if err != nil {
		s.result.Meter.gap("cursor", "blob", parent, err)
		return
	}
	for _, d := range entries {
		if s.ctx.Err() != nil {
			return
		}
		if !strings.HasPrefix(d.Name(), ".blob_storage.ajk-deleting-") || !staged(d.Name()) {
			continue
		}
		s.storage(home, "cursor", agent.Storage{Kind: "blob", Path: filepath.Join(base, d.Name()), Note: "上次没有清完的 Cursor 临时文件，仅显示占用"})
	}
}
