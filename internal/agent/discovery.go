package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type Discover func(context.Context, string) ([]string, error)

// Sessions reads only a bounded prefix of regular files. Never return raw
// parser errors: they can contain private values from the session.
func Sessions(relative, prefix string, depth int, decode func([]byte) (string, error)) Discover {
	return sessions(relative, prefix, depth, 2048, decode)
}

type sessionFile struct {
	path     string
	modified time.Time
}

func newest(a, b sessionFile) int {
	if n := b.modified.Compare(a.modified); n != 0 {
		return n
	}
	return strings.Compare(b.path, a.path)
}

func sessions(relative, prefix string, depth, maxFiles int, decode func([]byte) (string, error)) Discover {
	return func(ctx context.Context, home string) ([]string, error) {
		base := filepath.Join(home, relative)
		info, err := os.Lstat(base)
		if os.IsNotExist(err) {
			return nil, nil
		}
		if err != nil || !info.IsDir() {
			return nil, errors.New("invalid session directory")
		}

		// Codex dates sort lexically. Claude filenames carry no timestamp.
		byProject := prefix == ""
		var candidates []sessionFile
		var incomplete, trimmed bool
		entriesLeft := 20000
		var visit func(string, int)
		visit = func(dir string, level int) {
			if ctx.Err() != nil || entriesLeft <= 0 {
				incomplete = true
				return
			}
			f, err := os.Open(dir)
			if err != nil {
				incomplete = true
				return
			}
			batch, err := f.ReadDir(entriesLeft + 1)
			f.Close()
			if err != nil && err != io.EOF {
				incomplete = true
			}
			if len(batch) > entriesLeft {
				batch = batch[:entriesLeft]
				incomplete = true
			}
			entriesLeft -= len(batch)
			slices.SortFunc(batch, func(a, b os.DirEntry) int { return strings.Compare(b.Name(), a.Name()) })
			var local []sessionFile
			for _, entry := range batch {
				if ctx.Err() != nil {
					incomplete = true
					return
				}
				path := filepath.Join(dir, entry.Name())
				if entry.IsDir() && level > 1 {
					visit(path, level-1)
					continue
				}
				if !entry.Type().IsRegular() || !strings.HasPrefix(entry.Name(), prefix) || !strings.HasSuffix(entry.Name(), ".jsonl") {
					continue
				}
				if !byProject {
					candidates = append(candidates, sessionFile{path: path})
					continue
				}
				if level != 1 {
					continue
				}
				meta, err := entry.Info()
				if err != nil {
					incomplete = true
					continue
				}
				local = append(local, sessionFile{path, meta.ModTime()})
			}
			if byProject {
				slices.SortFunc(local, newest)
				if len(local) > 3 {
					local = local[:3]
					trimmed = true
				}
				candidates = append(candidates, local...)
			}
		}
		visit(base, depth)
		if byProject {
			slices.SortFunc(candidates, newest)
		}
		var roots []string
		var warning error
		if incomplete {
			warning = errors.New("会话目录读取不完整或达到遍历上限")
		}
		if trimmed {
			warning = errors.Join(warning, errors.New("部分项目只读取了最近的 3 个会话"))
		}
		remaining := int64(32 << 20)
		invalid := false
		for i, file := range candidates {
			if i >= maxFiles || remaining <= 0 || ctx.Err() != nil {
				warning = errors.Join(warning, fmt.Errorf("达到发现上限，只读取了最近的 %d 个会话", i))
				break
			}
			cwd, err := readPrefix(ctx, file.path, &remaining, decode)
			if err != nil {
				invalid = true
				continue
			}
			if cwd != "" {
				roots = append(roots, cwd)
			}
		}
		if invalid {
			warning = errors.Join(warning, errors.New("unreadable, invalid or oversized session metadata"))
		}
		return roots, warning
	}
}

func readPrefix(ctx context.Context, path string, remaining *int64, decode func([]byte) (string, error)) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	budget := min(*remaining, int64(512<<10))
	r := &io.LimitedReader{R: f, N: budget}
	defer func() { *remaining -= budget - r.N }()
	scanner := bufio.NewScanner(r)
	scanner.Buffer(nil, 512<<10)
	for i := 0; i < 16 && scanner.Scan(); i++ {
		if ctx.Err() != nil || r.N == 0 && !json.Valid(scanner.Bytes()) {
			return "", io.ErrUnexpectedEOF
		}
		cwd, e := decode(scanner.Bytes())
		if e != nil || cwd != "" {
			return cwd, e
		}
	}
	if scanner.Err() != nil || r.N == 0 || r.N == budget {
		return "", io.ErrUnexpectedEOF
	}
	return "", nil
}
