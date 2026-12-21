package codex

import "github.com/zixin947/ajk/internal/agent"

func init() {
	agent.Register(agent.Plugin{ID: "codex", HomeRelative: ".codex/worktrees"})
}
