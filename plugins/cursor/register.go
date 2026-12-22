package cursor

import "github.com/zixin947/ajk/internal/agent"

func init() {
	agent.Register(agent.Plugin{BranchPrefix: "cursor/", ID: "cursor"})
}
