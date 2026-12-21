package claudecode

import (
	"encoding/json"

	"github.com/zixin947/ajk/internal/agent"
)

func init() {
	agent.Register(agent.Plugin{ProjectRoots: agent.Sessions(".claude/projects", "", 2, metadata), ID: "claudecode", RepoRelative: ".claude/worktrees"})
}

func metadata(line []byte) (string, error) {
	var record struct {
		Cwd string `json:"cwd"`
	}
	err := json.Unmarshal(line, &record)
	return record.Cwd, err
}
