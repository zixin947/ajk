package sqlite

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// SQL fragments are constants declared by a plugin. Root and Used project
// only a path and a millisecond timestamp, never a conversation body.
type Source struct {
	Paths            []string
	Root, Used, From string
}
type row struct {
	Root string
	Used int64
}

func (s *Source) query(ctx context.Context, path string, activity, immutable bool) ([]row, error) {
	u := url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro"}
	if immutable {
		u.RawQuery += "&immutable=1"
	}
	run := func(used string) ([]row, error) {
		query := "SELECT root, CASE WHEN min(typeof(t) = 'integer' AND t BETWEEN 946684800000 AND 9999999999999) THEN max(t) ELSE 0 END AS used FROM (SELECT " + s.Root + " AS root, " + used + " AS t FROM " + s.From + ") WHERE length(root) BETWEEN 1 AND 4096 GROUP BY root LIMIT 2049"
		cmd := exec.CommandContext(ctx, "/usr/bin/sqlite3", "-readonly", "-safe", "-init", os.DevNull, "-json", u.String(), query)
		pipe, e := cmd.StdoutPipe()
		if e != nil || cmd.Start() != nil {
			return nil, unavailable
		}
		b, e := io.ReadAll(io.LimitReader(pipe, 1<<20))
		pipe.Close()
		var rows []row
		if cmd.Wait() != nil || e != nil || len(b) >= 1<<20 || len(b) > 0 && json.Unmarshal(b, &rows) != nil {
			return nil, unavailable
		}
		if len(rows) > 2048 {
			return rows[:2048], unavailable
		}
		return rows, nil
	}
	if activity && s.Used != "" {
		rows, e := run(s.Used)
		if e == nil || len(rows) > 0 || ctx.Err() != nil {
			return rows, e
		}
	}
	// Older schemas may still identify the directory. Unknown activity
	// vetoes that project without granting any new discovery rights.
	return run("0")
}

func (s *Source) collect(ctx context.Context, home string, activity bool) (map[string]time.Time, error) {
	seen := map[string]time.Time{}
	var issue error
	real, e := filepath.EvalSymlinks(home)
	if e != nil {
		return nil, unavailable
	}
	for _, file := range s.Paths {
		rows, err := s.read(ctx, filepath.Join(real, file), activity)
		if err != nil && !errors.Is(issue, ErrRecentWAL) {
			issue = err
		}
		for _, r := range rows {
			values := []string{r.Root}
			if strings.HasPrefix(r.Root, "[") && json.Unmarshal([]byte(r.Root), &values) != nil {
				continue
			}
			for _, v := range values {
				if u, e := url.Parse(v); e == nil && u.Scheme == "file" && u.Host == "" {
					v = u.Path
				}
				if !filepath.IsAbs(v) || strings.ContainsAny(v, "\x00\r\n") {
					continue
				}
				v = filepath.Clean(v)
				var at time.Time
				if r.Used > 0 {
					at = time.UnixMilli(r.Used)
				}
				if prev, ok := seen[v]; !ok || at.IsZero() || !prev.IsZero() && at.After(prev) {
					seen[v] = at
				}
			}
		}
	}
	return seen, issue
}

func (s *Source) Projects(ctx context.Context, home string) ([]string, error) {
	seen, e := s.collect(ctx, home, false)
	roots := make([]string, 0, len(seen))
	for path := range seen {
		roots = append(roots, path)
	}
	return roots, e
}
func (s *Source) Activity(ctx context.Context, home string) (map[string]time.Time, error) {
	return s.collect(ctx, home, true)
}
