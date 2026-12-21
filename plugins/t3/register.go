package t3

import "github.com/zixin947/ajk/internal/agent"

func init() {
	agent.Register(agent.Plugin{ID: "t3", ProjectRoots: projects, HomeRelative: ".t3/worktrees"})
}
