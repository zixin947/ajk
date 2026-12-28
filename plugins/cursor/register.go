package cursor

import (
	"encoding/json"
	"github.com/zixin947/ajk/internal/agent"
	"runtime"
)

func init() {
	p := agent.Plugin{Storage: []agent.Storage{
		{Kind: "database", Path: "Library/Application Support/Cursor/User/globalStorage/state.vscdb.backup", PlainFile: true, Note: "Cursor 全局状态备份"},
		{Kind: "database", Path: "Library/Application Support/Cursor/User/workspaceStorage", ChildFile: "state.vscdb", Note: "Cursor 工作区状态数据库"},
		{Kind: "blob", Path: "Library/Application Support/Cursor/blob_storage", Note: "重开 Cursor 通常也会清掉上次留下的临时文件。"},
		{Kind: "database", Path: "Library/Application Support/Cursor/User/globalStorage/state.vscdb", Note: "Cursor 全局状态数据库"},
	}, BranchPrefix: "cursor/", ID: "cursor"}
	if runtime.GOOS != "linux" {
		p.Private = []string{".cursor"}
		p.DiscoverRecords = runtime.GOOS == "darwin"
		p.Records = []agent.Record{{Dir: ".cursor/chats", Pattern: `^[^/]+/[^/]+/meta\.json$`, Cwd: func(b []byte) (string, error) {
			var v struct{ Cwd string }
			e := json.Unmarshal(b, &v)
			return v.Cwd, e
		}}, {Dir: ".cursor/chats", Pattern: `^[^/]+/[^/]+/store\.db$`, Session: true}, {Dir: ".cursor/projects", Pattern: `^[^/]+/agent-transcripts/.+\.(jsonl|txt)$`, Session: true}}
	}
	if runtime.GOOS == "darwin" {
		p.Private = append(p.Private, ".local/share/cursor-agent")
	}
	agent.Register(p)
}
