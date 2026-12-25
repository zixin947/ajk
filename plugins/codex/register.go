package codex

import (
	"encoding/json"

	"github.com/zixin947/ajk/internal/agent"
)

func init() {
	agent.Register(agent.Plugin{Storage: []agent.Storage{
		{Kind: "session", Path: ".codex/sessions", Note: "Codex 会话记录"},
		{Kind: "session", Path: ".codex/archived_sessions", Note: "Codex 已归档会话"},
		{Kind: "database", Path: ".codex/logs_1.sqlite", Note: "Codex 诊断日志数据库"},
		{Kind: "database", Path: ".codex/logs_2.sqlite", Note: "Codex 诊断日志数据库"},
	}, Private: []string{".codex"}, BranchPrefix: "codex/", Records: []agent.Record{{Dir: ".codex/sessions", Pattern: `^[0-9]{4}/[0-9]{2}/[0-9]{2}/rollout-[0-9T-]+-` + agent.UUID + `(_` + agent.UUID + `)?\.jsonl(\.zst)?$`, Cwd: metadata}, {Dir: ".codex/archived_sessions", Pattern: `^rollout-[0-9T-]+-` + agent.UUID + `(_` + agent.UUID + `)?\.jsonl(\.zst)?$`, Cwd: metadata}}, ProjectRoots: agent.Sessions(".codex/sessions", "rollout-", 8, metadata), ID: "codex", HomeRelative: ".codex/worktrees"})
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
