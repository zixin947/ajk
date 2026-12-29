package claudecode

import (
	"encoding/json"

	"github.com/zixin947/ajk/internal/agent"
)

func init() {
	agent.Register(agent.Plugin{Storage: []agent.Storage{
		{Kind: "downloads", Path: ".claude/projects", ChildFile: "connector-downloads", Note: "Claude Code 连接器下载件"},
		{Kind: "other", Path: ".claude/plugins/cache", ChildPrefix: "temp_", Note: "Claude Code 插件下载临时目录"},
		{Kind: "blob", Path: "Library/Application Support/Claude/blob_storage", Note: "Claude 桌面版临时文件"},
		{Kind: "session", Path: ".claude/projects", Note: "项目会话、子 Agent 记录和工具输出。会话保留天数可在 Claude Code 中用 cleanupPeriodDays 设置。"},
		{Kind: "log", Path: ".claude/debug", Note: "Claude Code 调试日志"},
		{Kind: "log", Path: "Library/Caches/claude-cli-nodejs", ProjectLogPrefix: "mcp-logs-", Note: "Claude Code 各项目的 MCP 日志"},
		{Kind: "snapshot", Path: ".claude/file-history", Note: "Claude Code 文件历史快照"},
		{Kind: "vm", Path: "Library/Application Support/Claude/vm_bundles", Note: "Claude 桌面版虚拟机，按已分配磁盘块统计"},
	}, Private: []string{".claude"}, BranchPrefix: "claude/", Records: []agent.Record{{Dir: ".claude/projects", Pattern: `^[^/]+/` + agent.UUID + `\.jsonl$`, Cwd: metadata}}, ProjectRoots: agent.Sessions(".claude/projects", "", 2, metadata), ID: "claudecode", RepoRelative: ".claude/worktrees"})
}

func metadata(line []byte) (string, error) {
	var record struct {
		Cwd string `json:"cwd"`
	}
	err := json.Unmarshal(line, &record)
	return record.Cwd, err
}
