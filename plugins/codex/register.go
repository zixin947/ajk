package codex

import (
	"encoding/json"

	"github.com/zixin947/ajk/internal/agent"
)

func init() {
	agent.Register(agent.Plugin{Private: []string{".codex"}, BranchPrefix: "codex/", Records: []agent.Record{{Dir: ".codex/sessions", Pattern: `^[0-9]{4}/[0-9]{2}/[0-9]{2}/rollout-[0-9T-]+-` + agent.UUID + `(_` + agent.UUID + `)?\.jsonl(\.zst)?$`, Cwd: metadata}, {Dir: ".codex/archived_sessions", Pattern: `^rollout-[0-9T-]+-` + agent.UUID + `(_` + agent.UUID + `)?\.jsonl(\.zst)?$`, Cwd: metadata}}, ProjectRoots: agent.Sessions(".codex/sessions", "rollout-", 8, metadata), ID: "codex", HomeRelative: ".codex/worktrees"})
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
