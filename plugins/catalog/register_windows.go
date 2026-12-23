// Package catalog registers local agent metadata, never cleanup targets.
package catalog

import (
	"encoding/json"

	"github.com/zixin947/ajk/internal/agent"
)

// These are the folders and formats that agents have on Windows. Where each is
// from is in docs/subsystems/agents.md.
func init() {
	const lines = `^[^/]+/[^/]+\.jsonl$`
	const roaming, local = "AppData/Roaming/", "AppData/Local/"

	add("dsh", []string{".dsh"},
		sessions(".dsh/sessions", `^[^/]+/[^/]+/session(\.v[0-9]+)?\.jsonl(\.zstd)?$`, folder))
	add("copilot", []string{".copilot"},
		sessions(".copilot/session-state", `^[^/]+/events\.jsonl$`, started))
	add("kimi", []string{".kimi-code"},
		sessions(".kimi-code/sessions", `^[^/]+/[^/]+/state\.json$`, folder),
		sized(".kimi-code/sessions", `^.*/agents/[^/]+/wire\.jsonl$`))
	add("droid", []string{".factory"},
		sessions(".factory/sessions", `^([^/]+/)?[^/]+\.jsonl$`, folder),
		logs(".factory/logs"))
	add("pi", []string{".pi"},
		sessions(".pi/agent/sessions", lines, folder))
	add("omp", []string{".omp"},
		sessions(".omp/agent/sessions", lines, folder),
		sessions(".omp/profiles", `^[^/]+/agent/sessions/[^/]+/[^/]+\.jsonl$`, folder))
	add("stepcode", []string{".stepcode"},
		sessions(".stepcode/agent/sessions", lines, folder))
	add("qoder", []string{".qoder", ".qoder-cn"},
		sessions(".qoder/projects", lines, folder),
		sessions(".qoder-cn/projects", lines, folder))
	add("workbuddy", []string{".workbuddy", ".workbuddy-ai"},
		sessions(".workbuddy/projects", `^.+\.jsonl$`, folder),
		sessions(".workbuddy-ai/projects", `^.+\.jsonl$`, folder))
	add("grok", []string{".grok"},
		sessions(".grok/sessions", `^[^/]+/[^/]+/summary\.json$`, summary),
		sized(".grok/sessions", `^[^/]+/[^/]+/updates\.jsonl$`))
	add("cline", []string{".cline"},
		// The name of a session has no dot. What was said is in <name>.messages.json.
		sessions(".cline/data/sessions", `^[^/]+/[^/.]+\.json$`, folder),
		sized(".cline/data/sessions", `^[^/]+/[^/]+\.messages\.json$`))
	stored("gemini", []string{".gemini"}, gemini,
		sized(".gemini/tmp", `^[^/]+/chats/session-[^/]+\.jsonl?$`))

	// Only what ran without a terminal is in the database. Until then there is
	// no table.
	stored("kiro", []string{".kiro", local + "kiro-cli"},
		databases(database{local + "kiro-cli/data.sqlite3", []string{"SELECT key AS folder, updated_at AS used FROM conversations_v2", "SELECT NULL AS folder, NULL AS used"}}),
		sessions(".kiro/sessions/cli", `^[^/]+\.json$`, folder),
		sessions(".kiro/sessions", `^[^/]+/[^/]+/session\.json$`, workspace),
		sized(".kiro/sessions", `^[^/]+/.+\.jsonl$`),
		logs(".kiro/logs"))
	// ZCode was made from OpenCode. An early OpenCode 2 had a table of its own.
	directories := []string{"SELECT directory AS folder, time_updated AS used FROM session", "SELECT directory AS folder, time_updated AS used FROM session_v2"}
	stored("opencode", []string{".local/share/opencode"},
		databases(database{".local/share/opencode/opencode.db", directories}, database{".local/share/opencode/opencode-next.db", directories}),
		sized(".local/share/opencode", `^opencode(-next)?\.db$`))
	stored("zcode", []string{".zcode"},
		databases(database{".zcode/cli/db/db.sqlite", directories[:1]}),
		sized(".zcode/cli/db", `^db\.sqlite$`))
	devin := []string{"SELECT working_directory AS folder, coalesce(last_activity_at, created_at) AS used FROM sessions"}
	stored("devin", []string{roaming + "devin", ".local/share/devin", ".devin"},
		databases(database{roaming + "devin/cli/sessions.db", devin}, database{".local/share/devin/cli/sessions.db", devin}),
		sized(roaming+"devin/cli", `^sessions\.db$`), sized(".local/share/devin/cli", `^sessions\.db$`))
	// A session has no end while it can go on.
	hermes := []string{"SELECT cwd AS folder, coalesce((SELECT max(timestamp) FROM messages WHERE session_id = s.id), ended_at, started_at) AS used FROM sessions s"}
	stored("hermes", []string{local + "hermes", ".hermes"},
		databases(database{local + "hermes/state.db", hermes}, database{local + "hermes/profiles/*/state.db", hermes},
			database{".hermes/state.db", hermes}, database{".hermes/profiles/*/state.db", hermes}),
		sized(local+"hermes", `^state\.db$`), sized(".hermes", `^state\.db$`),
		logs(local+"hermes/logs"), logs(".hermes/logs"))
	antigravity := []string{"SELECT workspace_uris AS folder, strftime('%s', last_modified_time) AS used FROM conversation_summaries"}
	stored("antigravity", []string{".gemini/antigravity", ".gemini/antigravity-ide", ".gemini/antigravity-cli"},
		databases(database{".gemini/antigravity-cli/conversation_summaries.db", antigravity}, database{".gemini/antigravity/conversation_summaries.db", antigravity},
			database{".gemini/antigravity-ide/conversation_summaries.db", antigravity}),
		sized(".gemini/antigravity-cli/conversations", `^[^/]+\.db$`), sized(".gemini/antigravity/conversations", `^[^/]+\.db$`),
		sized(".gemini/antigravity-ide/conversations", `^[^/]+\.db$`))
	// It kept files before it had a database. The first event of a session is
	// about the session. All that was said is in the table, so the index leads.
	stored("openclaw", []string{".openclaw"},
		databases(database{".openclaw/agents/*/agent/openclaw-agent.sqlite", []string{`SELECT json_extract(e.event_json, '$.cwd') AS folder,
			(SELECT created_at FROM transcript_events WHERE session_id = s.session_id ORDER BY seq DESC LIMIT 1) AS used
			FROM (SELECT session_id FROM transcript_events WHERE seq = 0) s
			CROSS JOIN transcript_events e ON e.session_id = s.session_id AND e.seq = 0 WHERE json_valid(e.event_json)`}}),
		sessions(".openclaw/agents", `^[^/]+/sessions/[^/]+\.jsonl$`, folder),
		sized(".openclaw/agents", `^[^/]+/agent/openclaw-agent\.sqlite$`), logs(".openclaw/logs"))
	stored("orca", []string{roaming + "orca"},
		databases(database{roaming + "orca/agent-session-journal.db", []string{`SELECT json_extract(record_json, '$.cwd') AS folder, json_extract(record_json, '$.updatedAt') AS used
			FROM agent_session_records WHERE json_valid(record_json)`}}),
		sessions(roaming+"orca/codex-runtime-home/home/sessions", `^.*/rollout-[^/]+\.jsonl$`, payload),
		sized(roaming+"orca", `^agent-session-journal\.db$`), logs(roaming+"orca/logs"))
	stored("minimax", []string{".minimax"},
		databases(database{".minimax/v2/sqlite/runtime-state.sqlite", []string{"SELECT workspace_dir AS folder, updated_at_ms AS used FROM local_runtime_sessions"}}),
		sized(".minimax/v2/sessions", `^.*/messages\.jsonl$`), sized(".minimax/v2/sqlite", `^runtime-state\.sqlite$`))
	stored("catpaw", []string{".sankuai/CatPawAI"},
		databases(database{".sankuai/CatPawAI/sqliteDB/globalCache.sqlite", []string{"SELECT workspace_id AS folder, update_time AS used FROM t_conversations"}}),
		sized(".sankuai/CatPawAI/sqliteDB", `^globalCache\.sqlite$`))
}

func add(id string, private []string, records ...agent.Record) {
	agent.Register(agent.Plugin{ID: id, Private: private, Records: records})
}

// stored adds an agent whose sessions do not all name their folder. Next to a
// database there can be the whole program, so its folders are not walked.
func stored(id string, private []string, worked agent.Worked, records ...agent.Record) {
	p := agent.Plugin{ID: id, Private: private, Records: records, DiscoverRecords: true}
	if id == "orca" {
		p.HomeRelative = "orca/workspaces"
	}
	agent.Register(p)
	agent.RegisterWorked(id, worked)
}

func sessions(dir, pattern string, cwd func([]byte) (string, error)) agent.Record {
	return agent.Record{Dir: dir, Pattern: pattern, Cwd: cwd}
}

func sized(dir, pattern string) agent.Record {
	return agent.Record{Dir: dir, Pattern: pattern, Session: true}
}

func logs(dir string) agent.Record { return agent.Record{Dir: dir, Pattern: `^[^/]+\.log$`} }

// folder reads what a session says about itself. Kimi used to say workDir, and
// Cline says workspace_root where it has no cwd.
func folder(b []byte) (string, error) {
	var v struct {
		Cwd, WorkDir string
		Root         string `json:"workspace_root"`
	}
	err := json.Unmarshal(b, &v)
	for _, dir := range []string{v.Cwd, v.WorkDir, v.Root} {
		if dir != "" {
			return dir, err
		}
	}
	return "", err
}

// started reads the event Copilot opens a session with.
func started(b []byte) (string, error) {
	var v struct {
		Data struct{ Context struct{ Cwd string } }
	}
	err := json.Unmarshal(b, &v)
	return v.Data.Context.Cwd, err
}

func summary(b []byte) (string, error) {
	var v struct{ Info struct{ Cwd string } }
	err := json.Unmarshal(b, &v)
	return v.Info.Cwd, err
}

func payload(b []byte) (string, error) {
	var v struct{ Payload struct{ Cwd string } }
	err := json.Unmarshal(b, &v)
	return v.Payload.Cwd, err
}

// workspace reads the folders Kiro has open. It works in the first.
func workspace(b []byte) (string, error) {
	var v struct{ WorkspacePaths, RootPaths []string }
	err := json.Unmarshal(b, &v)
	if all := append(v.WorkspacePaths, v.RootPaths...); len(all) > 0 {
		return all[0], err
	}
	return "", err
}
