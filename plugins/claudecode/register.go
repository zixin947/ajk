package claudecode

import "github.com/zixin947/ajk/internal/agent"

func init() {
	agent.Register(agent.Plugin{ID: "claudecode", RepoRelative: ".claude/worktrees"})
}
