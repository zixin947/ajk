package t3

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/zixin947/ajk/internal/agent"
	"github.com/zixin947/ajk/internal/sqlite"
)

// Windows has no sqlite3 command.
func init() {
	agent.RegisterWorked("t3", func(ctx context.Context, home string) (map[string]time.Time, error) {
		const query = `SELECT workspace_root AS folder, (SELECT strftime('%s', max(t.updated_at)) FROM projection_threads t
			WHERE t.project_id = p.project_id AND t.deleted_at IS NULL) AS used FROM projection_projects p WHERE deleted_at IS NULL`
		found, err := sqlite.Folders(ctx, filepath.Join(home, ".t3", "userdata", "statev2.sqlite"), query)
		if errors.Is(err, os.ErrNotExist) {
			err = nil
		}
		return found, err
	})
}
