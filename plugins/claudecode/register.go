package claudecode

import (
	"encoding/json"

	"github.com/zixin947/ajk/internal/agent"
)

func init() {
	agent.Register(agent.Plugin{Private: []string{".claude"}, BranchPrefix: "claude/", Records: []agent.Record{{Dir: ".claude/projects", Pattern: `^[^/]+/` + agent.UUID + `\.jsonl$`, Cwd: metadata}}, ProjectRoots: agent.Sessions(".claude/projects", "", 2, metadata), ID: "claudecode", RepoRelative: ".claude/worktrees"})
}

func metadata(line []byte) (string, error) {
	var record struct {
		Cwd string `json:"cwd"`
	}
	err := json.Unmarshal(line, &record)
	return record.Cwd, err
}
