// Package catalog registers local macOS agent metadata, never cleanup targets.
package catalog

import (
	"encoding/json"
	"path/filepath"

	"github.com/zixin947/ajk/internal/agent"
	"github.com/zixin947/ajk/internal/sqlite"
)

func cwd(b []byte) (string, error) {
	var h struct {
		Cwd, WorkDir string
		Context      struct{ Cwd string }
		Payload      struct{ Cwd string }
	}
	e := json.Unmarshal(b, &h)
	if e == nil {
		for _, v := range []string{h.Cwd, h.WorkDir, h.Context.Cwd, h.Payload.Cwd} {
			if filepath.IsAbs(v) {
				return v, nil
			}
		}
	}
	return "", e
}
func sessions(dir, pattern string) agent.Record {
	return agent.Record{Dir: dir, Pattern: pattern, Cwd: cwd}
}
func bytesOnly(dir, pattern string) agent.Record {
	return agent.Record{Dir: dir, Pattern: pattern, Session: true}
}
func logs(dir string) agent.Record { return agent.Record{Dir: dir, Pattern: `^[^/]+\.log$`} }
func init() {
	add := func(id, dir string, db *sqlite.Source, records ...agent.Record) {
		p := agent.Plugin{ID: id, Private: []string{dir}, Records: records, DiscoverRecords: true}
		if db != nil {
			p.ProjectRoots, p.Activity = db.Projects, db.Activity
			for _, file := range db.Paths {
				p.Storage = append(p.Storage, agent.Storage{Kind: "database", Path: file, Note: "Agent 项目数据库"})
			}
		}
		switch id {
		case "gemini":
			p.Activity = geminiActivity
			p.Storage = []agent.Storage{
				{Kind: "snapshot", Path: ".gemini/history", Note: "Gemini CLI 检查点"},
				{Kind: "other", Path: ".gemini/tmp", Note: "Gemini CLI 项目临时数据，包含会话记录"},
			}
		case "opencode":

			p.Private = append(p.Private, ".cache/opencode")
			p.Storage = []agent.Storage{
				{Kind: "other", Path: ".local/share/opencode/tool-output", Note: "OpenCode 工具输出"},
				{Kind: "log", Path: ".local/share/opencode/log", Note: "OpenCode 日志"},
				{Kind: "snapshot", Path: ".local/share/opencode/snapshot", Note: "OpenCode 文件快照"},
				{Kind: "database", Path: ".local/share/opencode/opencode.db", Note: "OpenCode 本地数据库"},
				{Kind: "database", Path: ".local/share/opencode/opencode-next.db", Note: "OpenCode 本地数据库"},
			}
		case "orca":
			p.HomeRelative = "orca/workspaces"
		case "devin":
			p.Private = append(p.Private, ".devin")
		case "copilot":
			p.Activity = copilotActivity
			p.Storage = []agent.Storage{
				{Kind: "database", Path: ".copilot/session-store.db", Note: "Copilot 会话索引"},
				{Kind: "other", Path: ".copilot/session-state", Note: "Copilot 会话附件和其他状态"},
				{Kind: "log", Path: ".copilot/logs", Note: "Copilot 日志"},
			}
		case "workbuddy":
			p.Activity = workBuddyActivity
			p.Private = append(p.Private, ".workbuddy-ai")
		}
		agent.Register(p)
	}
	const lines = `^[^/]+/[^/]+\.jsonl$`
	add("orca", "Library/Application Support/orca", nil, logs("Library/Application Support/orca/logs"), sessions("Library/Application Support/orca/codex-runtime-home/home/sessions", `^.*/rollout-[^/]+\.jsonl$`))

	add("antigravity", ".gemini/antigravity", database("workspace_uris", "strftime('%s',last_modified_time)*1000", "conversation_summaries", ".gemini/antigravity-cli/conversation_summaries.db", ".gemini/antigravity/conversation_summaries.db"), bytesOnly(".gemini/antigravity-cli/conversations", `^[^/]+\.db$`), bytesOnly(".gemini/antigravity/conversations", `^[^/]+\.db$`))
	add("kiro", ".kiro", nil, bytesOnly(".kiro/sessions", `^[^/]+/[^/]+/[^/]+\.jsonl$`), logs(".kiro/logs"))
	add("opencode", ".local/share/opencode", database("directory", "time_updated", "session", ".local/share/opencode/opencode.db"), bytesOnly(".local/share/opencode", `^opencode\.db$`))
	add("droid", ".factory", nil, sessions(".factory/sessions", `^([^/]+/)?[^/]+\.jsonl$`), logs(".factory/logs"))
	add("devin", ".local/share/devin", database("working_directory", "strftime('%s',coalesce(last_activity_at,created_at))*1000", "sessions", ".local/share/devin/cli/sessions.db"), bytesOnly(".local/share/devin/cli", `^sessions\.db$`))
	add("dsh", ".dsh", nil, sessions(".dsh/sessions", `^[^/]+/[^/]+/session(\.v[0-9]+)?\.jsonl(\.zstd)?$`))
	add("hermes", ".hermes", database("cwd", "cast(1000*coalesce((SELECT max(timestamp) FROM messages WHERE session_id=s.id),ended_at,started_at) as integer)", "sessions s", ".hermes/state.db"), bytesOnly(".hermes", `^state\.db$`), logs(".hermes/logs"))
	add("pi", ".pi", nil, sessions(".pi/agent/sessions", lines))
	add("openclaw", ".openclaw", nil, sessions(".openclaw/agents", `^[^/]+/sessions/[^/]+\.jsonl$`), logs(".openclaw/logs"))
	add("gemini", ".gemini", nil, bytesOnly(".gemini/tmp", `^[^/]+/chats/session-[^/]+\.jsonl?$`))
	add("copilot", ".copilot", nil, sessions(".copilot/session-state", `^[^/]+/events\.jsonl$`))
	add("kimi", ".kimi-code", nil, sessions(".kimi-code/sessions", `^[^/]+/[^/]+/state\.json$`), bytesOnly(".kimi-code/sessions", `^.*/agents/[^/]+/wire\.jsonl$`))
	add("qoder", ".qoder", nil, sessions(".qoder/projects", lines))
	add("grok", ".grok", nil, sessions(".grok/sessions", `^[^/]+/[^/]+/summary\.json$`), bytesOnly(".grok/sessions", `^[^/]+/[^/]+/updates\.jsonl$`))
	add("cline", ".cline", nil, sessions(".cline/data/sessions", `^[^/]+/[^/]+\.json$`))
	add("omp", ".omp", nil, sessions(".omp/agent/sessions", lines))
	add("zcode", ".zcode", database("directory", "time_updated", "session", ".zcode/cli/db/db.sqlite"), bytesOnly(".zcode/cli/db", `^db\.sqlite$`))
	add("workbuddy", ".workbuddy", nil, sessions(".workbuddy/projects", `^([^/]+/)*[^/]+\.jsonl$`), sessions(".workbuddy-ai/projects", `^([^/]+/)*[^/]+\.jsonl$`))
	add("minimax", ".minimax", database("workspace_dir", "updated_at_ms", "local_runtime_sessions", ".minimax/v2/sqlite/runtime-state.sqlite"), bytesOnly(".minimax/v2/sessions", `^.*/messages\.jsonl$`))
	add("stepcode", ".stepcode", nil, sessions(".stepcode/agent/sessions", lines))
	add("catpaw", ".sankuai/CatPawAI", database("workspace_id", "update_time", "t_conversations", ".sankuai/CatPawAI/sqliteDB/globalCache.sqlite"), bytesOnly(".sankuai/CatPawAI/sqliteDB", `^globalCache\.sqlite$`))
}

func database(root, used, from string, files ...string) *sqlite.Source {
	return &sqlite.Source{Paths: files, Root: root, Used: used, From: from}
}
