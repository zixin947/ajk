// Package catalog registers local macOS agent metadata, never cleanup targets.
package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/zixin947/ajk/internal/agent"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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
	add := func(id, dir string, db agent.Discover, records ...agent.Record) {
		p := agent.Plugin{ID: id, Private: []string{dir}, ProjectRoots: db, Records: records, DiscoverRecords: true}
		switch id {
		case "gemini":
			p.Activity = geminiActivity
			p.Storage = []agent.Storage{
				{Kind: "snapshot", Path: ".gemini/history", Note: "Gemini CLI 检查点"},
				{Kind: "other", Path: ".gemini/tmp", Note: "Gemini CLI 项目临时数据，包含会话记录"},
			}
		case "opencode":
			p.Activity = openCodeActivity
			p.Private = append(p.Private, ".cache/opencode")
			p.Storage = []agent.Storage{
				{Kind: "other", Path: ".local/share/opencode/tool-output", Note: "OpenCode 工具输出"},
				{Kind: "log", Path: ".local/share/opencode/log", Note: "OpenCode 日志"},
				{Kind: "snapshot", Path: ".local/share/opencode/snapshot", Note: "OpenCode 文件快照"},
				{Kind: "database", Path: ".local/share/opencode/opencode.db", Note: "OpenCode 本地数据库"},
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
	const agy = "SELECT workspace_uris AS root FROM conversation_summaries"
	add("antigravity", ".gemini/antigravity", database(agy, ".gemini/antigravity-cli/conversation_summaries.db", ".gemini/antigravity/conversation_summaries.db"), bytesOnly(".gemini/antigravity-cli/conversations", `^[^/]+\.db$`), bytesOnly(".gemini/antigravity/conversations", `^[^/]+\.db$`))
	add("kiro", ".kiro", nil, bytesOnly(".kiro/sessions", `^[^/]+/[^/]+/[^/]+\.jsonl$`), logs(".kiro/logs"))
	add("opencode", ".local/share/opencode", database("SELECT directory AS root FROM session", ".local/share/opencode/opencode.db"), bytesOnly(".local/share/opencode", `^opencode\.db$`))
	add("droid", ".factory", nil, sessions(".factory/sessions", `^([^/]+/)?[^/]+\.jsonl$`), logs(".factory/logs"))
	add("devin", ".local/share/devin", database("SELECT working_directory AS root FROM sessions", ".local/share/devin/cli/sessions.db"), bytesOnly(".local/share/devin/cli", `^sessions\.db$`))
	add("dsh", ".dsh", nil, sessions(".dsh/sessions", `^[^/]+/[^/]+/session(\.v[0-9]+)?\.jsonl(\.zstd)?$`))
	add("hermes", ".hermes", database("SELECT cwd AS root FROM sessions", ".hermes/state.db"), bytesOnly(".hermes", `^state\.db$`), logs(".hermes/logs"))
	add("pi", ".pi", nil, sessions(".pi/agent/sessions", lines))
	add("openclaw", ".openclaw", nil, sessions(".openclaw/agents", `^[^/]+/sessions/[^/]+\.jsonl$`), logs(".openclaw/logs"))
	add("gemini", ".gemini", nil, bytesOnly(".gemini/tmp", `^[^/]+/chats/session-[^/]+\.jsonl?$`))
	add("copilot", ".copilot", nil, sessions(".copilot/session-state", `^[^/]+/events\.jsonl$`))
	add("kimi", ".kimi-code", nil, sessions(".kimi-code/sessions", `^[^/]+/[^/]+/state\.json$`), bytesOnly(".kimi-code/sessions", `^.*/agents/[^/]+/wire\.jsonl$`))
	add("qoder", ".qoder", nil, sessions(".qoder/projects", lines))
	add("grok", ".grok", nil, sessions(".grok/sessions", `^[^/]+/[^/]+/summary\.json$`), bytesOnly(".grok/sessions", `^[^/]+/[^/]+/updates\.jsonl$`))
	add("cline", ".cline", nil, sessions(".cline/data/sessions", `^[^/]+/[^/]+\.json$`))
	add("omp", ".omp", nil, sessions(".omp/agent/sessions", lines))
	add("zcode", ".zcode", database("SELECT directory AS root FROM session", ".zcode/cli/db/db.sqlite"), bytesOnly(".zcode/cli/db", `^db\.sqlite$`))
	add("workbuddy", ".workbuddy", nil, sessions(".workbuddy/projects", `^.+\.jsonl$`), sessions(".workbuddy-ai/projects", `^.+\.jsonl$`))
	add("minimax", ".minimax", database("SELECT workspace_dir AS root FROM local_runtime_sessions", ".minimax/v2/sqlite/runtime-state.sqlite"), bytesOnly(".minimax/v2/sessions", `^.*/messages\.jsonl$`))
	add("stepcode", ".stepcode", nil, sessions(".stepcode/agent/sessions", lines))
	add("catpaw", ".sankuai/CatPawAI", database("SELECT workspace_id AS root FROM t_conversations", ".sankuai/CatPawAI/sqliteDB/globalCache.sqlite"), bytesOnly(".sankuai/CatPawAI/sqliteDB", `^globalCache\.sqlite$`))
}
func database(query string, files ...string) agent.Discover {
	return func(ctx context.Context, home string) ([]string, error) {
		var roots []string
		var issue error
		for _, file := range files {
			path := filepath.Join(home, file)
			info, err := os.Lstat(path)
			if os.IsNotExist(err) {
				continue
			}
			unavailable := errors.New("项目元数据不可读")
			real, e := filepath.EvalSymlinks(path)
			if err != nil || e != nil || real != path || !info.Mode().IsRegular() {
				issue = unavailable
				continue
			}
			u := url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro&immutable=1"}
			cmd := exec.CommandContext(ctx, "/usr/bin/sqlite3", "-readonly", "-safe", "-init", os.DevNull, "-json", u.String(), "SELECT DISTINCT root FROM ("+query+") WHERE length(root) BETWEEN 1 AND 4096 LIMIT 2048")
			pipe, e := cmd.StdoutPipe()
			if e != nil || cmd.Start() != nil {
				issue = unavailable
				continue
			}
			b, e := io.ReadAll(io.LimitReader(pipe, 1<<20))
			pipe.Close()
			var rows []struct{ Root string }
			if cmd.Wait() != nil || e != nil || len(b) >= 1<<20 || len(b) > 0 && json.Unmarshal(b, &rows) != nil {
				issue = unavailable
				continue
			}
			for _, row := range rows {
				values := []string{row.Root}
				if strings.HasPrefix(row.Root, "[") {
					if json.Unmarshal([]byte(row.Root), &values) != nil {
						continue
					}
				}
				for _, v := range values {
					if u, e := url.Parse(v); e == nil && u.Scheme == "file" && u.Host == "" {
						v = u.Path
					}
					if filepath.IsAbs(v) {
						roots = append(roots, v)
					}
				}
			}
		}
		return roots, issue
	}
}
