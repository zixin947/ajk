package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/zixin947/ajk/internal/agent"
	"github.com/zixin947/ajk/internal/sqlite"
)

// database is where an agent keeps its sessions. Each query gives a folder and
// when it was used. Versions differ in their tables, and one has to match.
type database struct {
	file    string
	queries []string
}

func databases(all ...database) agent.Worked {
	return func(ctx context.Context, home string) (map[string]time.Time, error) {
		found := map[string]time.Time{}
		var issue error
		for _, d := range all {
			paths, err := fs.Glob(os.DirFS(home), d.file)
			if err != nil {
				return nil, err
			}
			for _, name := range paths {
				path := filepath.Join(home, name)
				known := false
				for _, query := range d.queries {
					folders, err := sqlite.Folders(ctx, path, query)
					if errors.Is(err, sqlite.ErrFormat) {
						continue
					}
					known = true
					if err != nil && !errors.Is(err, os.ErrNotExist) {
						issue = err
					}
					for text, used := range folders {
						for _, dir := range places(text) {
							if last, ok := found[dir]; !ok || used.After(last) {
								found[dir] = used
							}
						}
					}
				}
				if !known {
					issue = sqlite.ErrFormat
				}
			}
		}
		return found, issue
	}
}

// places reads a path, a file URI, or a JSON list of these.
func places(text string) []string {
	all := []string{text}
	if strings.HasPrefix(text, "[") && json.Unmarshal([]byte(text), &all) != nil {
		return nil
	}
	var out []string
	for _, v := range all {
		if strings.HasPrefix(v, "file:") {
			u, err := url.Parse(v)
			if err != nil || u.Host != "" {
				continue
			}
			v = strings.TrimPrefix(u.Path, "/")
		}
		// Editors open lists of folders as well.
		if filepath.IsAbs(v) && !strings.HasSuffix(v, ".code-workspace") {
			out = append(out, filepath.Clean(v))
		}
	}
	return out
}

// gemini names a folder for each project, and keeps the path in it.
func gemini(ctx context.Context, home string) (map[string]time.Time, error) {
	root := filepath.Join(home, ".gemini", "tmp")
	projects, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	found := map[string]time.Time{}
	for _, p := range projects {
		if ctx.Err() != nil {
			return found, ctx.Err()
		}
		dir := first(filepath.Join(root, p.Name(), ".project_root"))
		if !filepath.IsAbs(dir) {
			continue
		}
		var used time.Time
		chats, _ := os.ReadDir(filepath.Join(root, p.Name(), "chats"))
		for _, c := range chats {
			if info, err := c.Info(); err == nil && info.ModTime().After(used) {
				used = info.ModTime()
			}
		}
		if dir = filepath.Clean(dir); !used.Before(found[dir]) {
			found[dir] = used
		}
	}
	return found, err
}

// first reads a file that holds nothing but a path.
func first(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 4097))
	if err != nil || len(b) > 4096 {
		return ""
	}
	return strings.TrimSpace(string(b))
}
