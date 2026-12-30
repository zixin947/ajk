package scan

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// History is not a discovery source. Never pass JSON, prompt text or decoder
// errors into results, logs or remembered projects.
func claudeHistory(ctx context.Context, home string) (map[string]time.Time, error) {
	const maxBytes = 32 << 20
	const maxLine = 1 << 20
	incomplete := errors.New("历史记录读取不完整")
	path := filepath.Join(home, ".claude/history.jsonl")
	real, err := filepath.EvalSymlinks(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil || real != path {
		return nil, incomplete
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxBytes {
		return nil, incomplete
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, incomplete
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !os.SameFile(info, st) || info.Size() != st.Size() {
		return nil, incomplete
	}
	reader := bufio.NewReaderSize(io.LimitReader(f, info.Size()), maxLine)
	seen := map[string]time.Time{}
	var readErr error
	for n := 0; ; n++ {
		if ctx.Err() != nil || n >= 100000 {
			return seen, incomplete
		}
		line, err := reader.ReadSlice('\n')
		if err == io.EOF && len(line) == 0 {
			break
		}
		if err != nil && err != io.EOF {
			return seen, incomplete
		}
		var record struct {
			Project   string `json:"project"`
			Timestamp int64  `json:"timestamp"`
		}
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		parseErr := json.Unmarshal(line, &record)
		if parseErr != nil {
			readErr = incomplete
		}
		if !filepath.IsAbs(record.Project) || len(record.Project) > 4096 || strings.ContainsAny(record.Project, "\x00\r\n") {
			continue
		}
		root := filepath.Clean(record.Project)
		var at time.Time
		if parseErr == nil && record.Timestamp >= 946684800000 && record.Timestamp <= 9999999999999 {
			at = time.UnixMilli(record.Timestamp)
		}
		if prev, ok := seen[root]; !ok || at.IsZero() || !prev.IsZero() && at.After(prev) {
			seen[root] = at
		}
	}
	if end, err := f.Stat(); err != nil || end.Size() != st.Size() || !end.ModTime().Equal(st.ModTime()) {
		return seen, incomplete
	}
	return seen, readErr
}
