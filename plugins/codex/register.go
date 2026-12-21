package codex

import (
	"encoding/json"

	"github.com/zixin947/ajk/internal/agent"
)

func init() {
	agent.Register(agent.Plugin{ProjectRoots: agent.Sessions(".codex/sessions", "rollout-", 8, metadata), ID: "codex", HomeRelative: ".codex/worktrees"})
}

func metadata(line []byte) (string, error) {
	var record struct {
		Type    string
		Payload struct{ Cwd string }
	}
	err := json.Unmarshal(line, &record)
	if record.Type != "session_meta" {
		return "", err
	}
	return record.Payload.Cwd, err
}
