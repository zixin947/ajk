package t3

import "github.com/zixin947/ajk/internal/agent"

func init() {
	agent.Register(agent.Plugin{Storage: []agent.Storage{{Kind: "database", Path: ".t3/userdata/statev2.sqlite", Note: "T3 项目数据库"}}, Private: []string{".t3"}, BranchPrefix: "t3/", Records: []agent.Record{{Dir: ".t3/userdata/logs/provider", Pattern: `^events\.[a-zA-Z0-9_-]+\.log(\.[0-9]+)?$`, Cwd: nil}, {Dir: ".t3/userdata/logs/terminals", Pattern: `^terminal_[a-zA-Z0-9_-]+\.log(\.[0-9]+)?$`, Cwd: nil}}, ID: "t3", ProjectRoots: projects, Activity: projectActivity, HomeRelative: ".t3/worktrees"})
}
