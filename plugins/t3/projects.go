//go:build !darwin

package t3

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

// Query project metadata only. Immutable mode avoids journal and lock writes.
func projects(ctx context.Context, home string) ([]string, error) {
	path := filepath.Join(home, ".t3", "userdata", "statev2.sqlite")
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	unavailable := errors.New("project metadata unavailable (requires sqlite3 with JSON support)")
	if err != nil || !info.Mode().IsRegular() {
		return nil, unavailable
	}
	name := filepath.ToSlash(path)
	if !strings.HasPrefix(name, "/") {
		name = "/" + name
	}
	uri := url.URL{Scheme: "file", Path: name, RawQuery: "immutable=1&mode=ro"}
	const query = "SELECT workspace_root FROM projection_projects WHERE deleted_at IS NULL AND length(workspace_root) BETWEEN 1 AND 4096 LIMIT 2049"
	cmd := exec.CommandContext(ctx, "sqlite3", "-readonly", "-init", os.DevNull, "-json", uri.String(), query)
	pipe, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return nil, unavailable
	}
	data, err := io.ReadAll(io.LimitReader(pipe, 1<<20))
	pipe.Close()
	if cmd.Wait() != nil || err != nil || len(data) >= 1<<20 {
		return nil, unavailable
	}
	var rows []struct {
		Root string `json:"workspace_root"`
	}
	if len(data) > 0 && json.Unmarshal(data, &rows) != nil {
		return nil, unavailable
	}
	var paths []string
	for i, row := range rows {
		if i == 2048 {
			return paths, errors.New("project limit reached")
		}
		paths = append(paths, row.Root)
	}
	return paths, nil
}

var projectActivity func(context.Context, string) (map[string]time.Time, error)
