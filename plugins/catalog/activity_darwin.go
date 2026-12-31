package catalog

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/zixin947/ajk/internal/agent"
)

var unknownActivity = errors.New("项目活动未知")

func note(m map[string]time.Time, dir string, at time.Time) error {
	if !filepath.IsAbs(dir) || strings.ContainsAny(dir, "\x00\r\n") {
		return unknownActivity
	}
	dir = filepath.Clean(dir)
	if prev, ok := m[dir]; !ok || at.IsZero() || !prev.IsZero() && at.After(prev) {
		m[dir] = at
	}
	return nil
}

func copilotActivity(ctx context.Context, home string) (map[string]time.Time, error) {
	return sessionActivity(ctx, home, "copilot", ".copilot/session-state")
}
func geminiActivity(ctx context.Context, home string) (map[string]time.Time, error) {
	return sessionActivity(ctx, home, "gemini", ".gemini/tmp")
}
func workBuddyActivity(ctx context.Context, home string) (map[string]time.Time, error) {
	return sessionActivity(ctx, home, "workbuddy", ".workbuddy/projects", ".workbuddy-ai/projects")
}

func sessionActivity(ctx context.Context, home, id string, dirs ...string) (map[string]time.Time, error) {
	seen := map[string]time.Time{}
	entries, headers := 20000, 2048
	var incomplete error
	for _, dir := range dirs {
		root := filepath.Join(home, dir)
		real, e := filepath.EvalSymlinks(root)
		if os.IsNotExist(e) {
			continue
		}
		if e != nil || real != root {
			incomplete = unknownActivity
			continue
		}
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			entries--
			if entries < 0 || ctx.Err() != nil {
				return unknownActivity
			}
			if err != nil {
				if path == root || d != nil && d.IsDir() {
					incomplete = unknownActivity
				}
				return nil
			}
			if path == root {
				if !d.IsDir() {
					return unknownActivity
				}
				return nil
			}
			rel := strings.TrimPrefix(path, root+"/")
			depth := strings.Count(rel, "/")
			if d.IsDir() {
				if id == "copilot" && depth >= 1 || id == "gemini" && (depth > 1 || depth == 1 && d.Name() != "chats") {
					return fs.SkipDir
				}
				if depth > 16 {
					incomplete = unknownActivity
					return fs.SkipDir
				}
				return nil
			}
			switch id {
			case "copilot":
				if depth != 1 || d.Name() != "events.jsonl" {
					return nil
				}
			case "gemini":
				if depth != 2 || !strings.HasPrefix(d.Name(), "session-") || !(strings.HasSuffix(rel, ".json") || strings.HasSuffix(rel, ".jsonl")) {
					return nil
				}
			case "workbuddy":
				if depth == 0 || agent.DeniedRecord.MatchString(d.Name()) || !strings.HasSuffix(rel, ".jsonl") {
					return nil
				}
			}
			headers--
			if headers < 0 {
				return unknownActivity
			}
			var at time.Time
			if d.Type().IsRegular() {
				if st, e := d.Info(); e == nil {
					at = st.ModTime()
				}
			}
			// Keep scanning siblings even when one header is unreadable.
			if id == "gemini" {
				_ = note(seen, geminiRoot(path), at)
			} else if d.Type().IsRegular() {
				if sessionHeader(path, id, at, seen) != nil {
					incomplete = unknownActivity
				}
			}
			return nil
		})
		if err != nil {
			incomplete = err
		}
	}
	return seen, incomplete
}

func geminiRoot(path string) string {
	marker := filepath.Join(filepath.Dir(filepath.Dir(path)), ".project_root")
	st, err := os.Lstat(marker)
	if err != nil || !st.Mode().IsRegular() || st.Size() > 4096 {
		return ""
	}
	file, err := os.Open(marker)
	if err != nil {
		return ""
	}
	defer file.Close()
	b, err := io.ReadAll(io.LimitReader(file, 4097))
	if err != nil || len(b) > 4096 {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func sessionHeader(path, id string, at time.Time, seen map[string]time.Time) error {
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	limit := &io.LimitedReader{R: f, N: (1 << 20) + 1}
	s := bufio.NewScanner(limit)
	s.Buffer(nil, 1<<20)
	for n := 0; s.Scan(); n++ {
		// One lookahead row may identify the project at the limit, but
		// may never establish a usable time.
		if n > 64 {
			return nil
		}
		if n == 64 || limit.N == 0 {
			at = time.Time{}
		}
		legacy, _ := cwd(s.Bytes())
		var event struct {
			Data struct{ Context struct{ Cwd string } }
		}
		if id == "copilot" {
			_ = json.Unmarshal(s.Bytes(), &event)
		}
		dir := event.Data.Context.Cwd
		if dir == "" {
			dir = legacy
		}
		if dir == "" {
			continue
		}
		if legacy != "" && filepath.Clean(dir) != filepath.Clean(legacy) {
			_ = note(seen, legacy, time.Time{})
			at = time.Time{}
		}
		_ = note(seen, dir, at)
		return nil
	}
	return s.Err()
}
