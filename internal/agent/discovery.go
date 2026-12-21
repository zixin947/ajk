package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type Discover func(context.Context, string) ([]string, error)

// Sessions reads only a bounded prefix of regular files. Never return raw
// parser errors: they can contain private values from the session.
func Sessions(relative, prefix string, depth int, decode func([]byte) (string, error)) Discover {
	return func(ctx context.Context, home string) ([]string, error) {
		base := filepath.Join(home, relative)
		var roots []string
		var warning error
		remaining := int64(32 << 20)
		files, entries := 0, 0
		limit := errors.New("session discovery limit reached")
		var visit func(string, int) error
		visit = func(dir string, level int) error {
			f, err := os.Open(dir)
			if err != nil {
				return err
			}
			defer f.Close()
			for {
				batch, err := f.ReadDir(64)
				for _, entry := range batch {
					entries++
					if entries > 20000 || ctx.Err() != nil {
						return limit
					}
					path := filepath.Join(dir, entry.Name())
					if entry.IsDir() && level > 1 {
						if e := visit(path, level-1); e != nil {
							if e == limit {
								return e
							}
							warning = errors.New("unreadable session directory")
						}
						continue
					}
					if !entry.Type().IsRegular() || (prefix == "" && level != 1) || !strings.HasPrefix(entry.Name(), prefix) || !strings.HasSuffix(entry.Name(), ".jsonl") {
						continue
					}
					files++
					if files > 2048 || remaining <= 0 {
						return limit
					}
					cwd, e := readPrefix(ctx, path, &remaining, decode)
					if e != nil {
						warning = errors.New("unreadable, invalid or oversized session metadata")
						continue
					}
					if cwd != "" {
						roots = append(roots, cwd)
					}
				}
				if err == io.EOF {
					return nil
				}
				if err != nil {
					return err
				}
			}
		}
		info, err := os.Lstat(base)
		if os.IsNotExist(err) {
			return nil, nil
		}
		if err != nil || !info.IsDir() {
			return nil, errors.New("invalid session directory")
		}
		if err := visit(base, depth); err != nil {
			warning = errors.New("session discovery incomplete or limited")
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
