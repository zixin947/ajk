package scan

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

func init() {
	collectStorage = func(s *scanner) {
		home, err := filepath.EvalSymlinks(s.home)
		if err != nil {
			return
		}
		var rows Result
		for _, p := range s.plugins {
			for _, loc := range p.Storage {
				suffixes := []string{""}
				if loc.Kind == "database" {
					suffixes = append(suffixes, "-wal")
				}
				for _, suffix := range suffixes {
					path := filepath.Join(home, loc.Path) + suffix
					if !realDir(filepath.Dir(path)) {
						continue
					}
					st, e := os.Lstat(path)
					if e != nil || !(st.IsDir() && loc.Kind != "database" || st.Mode().IsRegular() && loc.Kind == "database") {
						continue
					}
					note := loc.Note
					if suffix != "" {
						note += "的预写日志"
					}
					rows.Items = append(rows.Items, Item{Kind: AgentStorage, projectLogPrefix: loc.ProjectLogPrefix, StorageKind: loc.Kind, Agent: p.ID, Path: path, ID: fmt.Sprintf("%x", sha256.Sum256([]byte("storage\x00"+path))), DeleteMode: ReportOnly, Protected: "仅显示占用", Notice: note})
				}
			}
		}
		if len(rows.Items) == 0 {
			return
		}
		measureContext(s.ctx, &rows, func(int, int) {})
		s.result.Items = append(s.result.Items, rows.Items...)
		s.result.Recount()
	}
	allocatedSize = func(path string) (int64, error) {
		info, e := os.Lstat(path)
		if e != nil {
			return 0, e
		}
		return info.Sys().(*syscall.Stat_t).Blocks * 512, nil
	}
}
