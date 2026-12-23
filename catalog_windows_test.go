package main

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

const sessionID = "00000000-0000-0000-0000-000000000001"

// agentHome is a home with sessions, and projects that lie elsewhere.
type agentHome struct {
	t          *testing.T
	home, work string
}

func newAgentHome(t *testing.T) agentHome {
	t.Helper()
	home, err := filepath.EvalSymlinks(testenv.Home(t))
	if err != nil {
		t.Fatal(err)
	}
	work, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return agentHome{t, home, work}
}

func (a agentHome) put(path string, body string) {
	a.t.Helper()
	if !filepath.IsAbs(path) {
		path = filepath.Join(a.home, path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		a.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		a.t.Fatal(err)
	}
}

func (a agentHome) project(name string) string {
	a.t.Helper()
	dir := filepath.Join(a.work, name)
	a.put(filepath.Join(dir, "package.json"), "{}")
	a.put(filepath.Join(dir, "package-lock.json"), "{}")
	a.put(filepath.Join(dir, "node_modules", "x", "index.js"), "x")
	return dir
}

func text(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b) + "\n"
}

// session writes what each agent keeps about a session in dir. The formats
// are described in docs/subsystems/agents.md.
func (a agentHome) session(id, dir string) string {
	a.t.Helper()
	key := filepath.Base(dir)
	const secret = "never-persist"
	var path, body string
	switch id {
	case "claudecode":
		path, body = ".claude/projects/"+key+"/"+sessionID+".jsonl", text(a.t, map[string]string{"cwd": dir})
	case "codex":
		path, body = ".codex/sessions/2026/01/01/rollout-2026-01-01T01-01-01-"+sessionID+".jsonl", text(a.t, map[string]any{"type": "session_meta", "payload": map[string]string{"cwd": dir}})
	case "dsh":
		enc, err := zstd.NewWriter(nil)
		if err != nil {
			a.t.Fatal(err)
		}
		// Each write is a frame of its own.
		head := enc.EncodeAll([]byte(text(a.t, map[string]any{"type": "session", "version": 4, "createdAt": 1766400000000, "cwd": dir})), nil)
		path, body = ".dsh/sessions/--"+key+"--/session-"+sessionID+"/session.v4.jsonl.zstd", string(enc.EncodeAll([]byte(text(a.t, map[string]string{"text": secret})), head))
	case "copilot":
		path, body = ".copilot/session-state/"+key+"/events.jsonl", text(a.t, map[string]any{"type": "session.start", "timestamp": "2026-01-01T00:00:00Z", "data": map[string]any{"sessionId": sessionID, "context": map[string]string{"cwd": dir}}})+text(a.t, map[string]any{"type": "user.message", "data": map[string]string{"content": secret}})
	case "kimi":
		b, err := json.MarshalIndent(map[string]any{"id": sessionID, "version": 2, "lastPrompt": secret, "cwd": dir}, "", "  ")
		if err != nil {
			a.t.Fatal(err)
		}
		path, body = ".kimi-code/sessions/wd_"+key+"/"+sessionID+"/state.json", string(b)
	case "cursor":
		path, body = ".cursor/chats/"+key+"/"+sessionID+"/meta.json", text(a.t, map[string]any{"title": secret, "cwd": dir})
	case "droid":
		path, body = ".factory/sessions/-"+key+"/"+sessionID+".jsonl", text(a.t, map[string]any{"type": "session_start", "version": 2, "title": secret, "cwd": dir})
	case "pi", "omp", "stepcode", "qoder", "workbuddy":
		folder := map[string]string{"pi": ".pi/agent/sessions", "omp": ".omp/agent/sessions", "stepcode": ".stepcode/agent/sessions", "qoder": ".qoder/projects", "workbuddy": ".workbuddy/projects"}[id]
		path, body = folder+"/--"+key+"--/"+sessionID+".jsonl", text(a.t, map[string]any{"type": "session", "cwd": dir})+text(a.t, map[string]string{"text": secret})
	case "grok":
		path, body = ".grok/sessions/"+key+"/"+sessionID+"/summary.json", text(a.t, map[string]any{"title": secret, "info": map[string]string{"cwd": dir}})
	case "kiro":
		path, body = ".kiro/sessions/"+key+"/sess_"+sessionID+"/session.json", text(a.t, map[string]any{"title": secret, "workspacePaths": []string{dir}})
	case "cline":
		path, body = ".cline/data/sessions/"+key+"/"+key+".json", text(a.t, map[string]any{"title": secret, "cwd": dir})
	case "gemini":
		// On Windows it lowers what it keeps.
		a.put(".gemini/tmp/"+key+"/.project_root", strings.ToLower(dir))
		path, body = ".gemini/tmp/"+key+"/chats/session-1.json", text(a.t, map[string]string{"text": secret})
	default:
		return a.record(id, dir, time.Now())
	}
	a.put(path, body)
	return filepath.Join(a.home, path)
}

// record adds a session to the database of an agent that has one.
func (a agentHome) record(id, dir string, used time.Time) string {
	a.t.Helper()
	quoted := func(v string) string { return "'" + strings.ReplaceAll(v, "'", "''") + "'" }
	folder, ms := quoted(dir), strconv.FormatInt(used.UnixMilli(), 10)
	seconds, iso := strconv.FormatInt(used.Unix(), 10), quoted(used.UTC().Format("2006-01-02T15:04:05.000Z"))
	var path string
	var sql []string
	switch id {
	case "opencode", "zcode":
		path = map[string]string{"opencode": ".local/share/opencode/opencode.db", "zcode": ".zcode/cli/db/db.sqlite"}[id]
		sql = []string{"CREATE TABLE IF NOT EXISTS session(title, directory, time_updated)", "INSERT INTO session VALUES('never-persist', " + folder + ", " + ms + ")"}
	case "devin":
		path = "AppData/Roaming/devin/cli/sessions.db"
		sql = []string{"CREATE TABLE IF NOT EXISTS sessions(working_directory, created_at, last_activity_at)", "INSERT INTO sessions VALUES(" + folder + ", 1, " + seconds + ")"}
	case "hermes":
		// The session is open, and began long ago.
		path = "AppData/Local/hermes/state.db"
		sql = []string{"CREATE TABLE IF NOT EXISTS sessions(id, cwd, started_at REAL, ended_at REAL)", "CREATE TABLE IF NOT EXISTS messages(session_id, content, timestamp REAL)",
			"INSERT INTO sessions VALUES(" + folder + ", " + folder + ", 1.5, NULL)", "INSERT INTO messages VALUES(" + folder + ", 'never-persist', " + seconds + ".25)"}
	case "antigravity":
		path = ".gemini/antigravity-cli/conversation_summaries.db"
		uris := "[" + strings.TrimSpace(text(a.t, (&url.URL{Scheme: "file", Path: "/" + filepath.ToSlash(dir)}).String())) + "]"
		sql = []string{"CREATE TABLE IF NOT EXISTS conversation_summaries(title, workspace_uris, last_modified_time)", "INSERT INTO conversation_summaries VALUES('never-persist', " + quoted(uris) + ", " + quoted(used.Format("2006-01-02 15:04:05.000000-07:00")) + ")"}
	case "openclaw":
		path = ".openclaw/agents/main/agent/openclaw-agent.sqlite"
		session := quoted(dir + ms)
		head := quoted(text(a.t, map[string]string{"type": "session", "cwd": dir}))
		sql = []string{"CREATE TABLE IF NOT EXISTS transcript_events(session_id, seq, event_json, created_at, event_zstd, PRIMARY KEY(session_id, seq))",
			"INSERT INTO transcript_events VALUES(" + session + ", 0, " + head + ", 1, NULL)", "INSERT INTO transcript_events VALUES(" + session + ", 1, NULL, " + ms + ", x'00')"}
	case "orca":
		path = "AppData/Roaming/orca/agent-session-journal.db"
		sql = []string{"CREATE TABLE IF NOT EXISTS agent_session_records(session_id, record_json)", "INSERT INTO agent_session_records VALUES('1', " + quoted(text(a.t, map[string]any{"cwd": dir, "title": "never-persist", "updatedAt": used.UnixMilli()})) + ")"}
	case "minimax":
		path = ".minimax/v2/sqlite/runtime-state.sqlite"
		sql = []string{"CREATE TABLE IF NOT EXISTS local_runtime_sessions(workspace_dir, updated_at_ms)", "INSERT INTO local_runtime_sessions VALUES(" + folder + ", " + ms + ")"}
	case "kiro":
		path = "AppData/Local/kiro-cli/data.sqlite3"
		sql = []string{"CREATE TABLE IF NOT EXISTS conversations_v2(key, updated_at)", "INSERT INTO conversations_v2 VALUES(" + folder + ", " + ms + ")"}
	case "catpaw":
		path = ".sankuai/CatPawAI/sqliteDB/globalCache.sqlite"
		sql = []string{"CREATE TABLE IF NOT EXISTS t_conversations(workspace_id, update_time)", "INSERT INTO t_conversations VALUES(" + folder + ", " + ms + ")"}
	case "t3":
		path = ".t3/userdata/statev2.sqlite"
		sql = []string{"CREATE TABLE IF NOT EXISTS projection_projects(project_id, workspace_root, deleted_at)", "CREATE TABLE IF NOT EXISTS projection_threads(project_id, updated_at, deleted_at)",
			"INSERT INTO projection_projects VALUES(" + folder + ", " + folder + ", NULL)", "INSERT INTO projection_threads VALUES(" + folder + ", " + iso + ", NULL)"}
	default:
		a.t.Fatal(id)
	}
	path = filepath.Join(a.home, path)
	db := testenv.OpenSQLite(a.t, path)
	defer db.Close()
	db.Exec(sql...)
	return path
}

var (
	fileAgents   = []string{"claudecode", "codex", "dsh", "copilot", "kimi", "cursor", "droid", "pi", "omp", "stepcode", "qoder", "workbuddy", "grok", "kiro", "cline", "gemini"}
	recordAgents = []string{"opencode", "zcode", "devin", "hermes", "antigravity", "openclaw", "orca", "minimax", "catpaw", "t3"}
)

func TestWindowsAgents(t *testing.T) {
	a := newAgentHome(t)
	want := map[string][]string{}
	for _, id := range slices.Concat(fileAgents, recordAgents) {
		dir := a.project("by-" + id)
		a.session(id, dir)
		want[dir] = []string{id}
	}
	// Several agents worked here, and one of them in a folder inside.
	shared := a.project("shared")
	a.session("claudecode", shared)
	a.put(filepath.Join(shared, ".git", "HEAD"), "ref: refs/heads/main\n")
	a.put(filepath.Join(shared, "web", "a"), "")
	a.session("dsh", shared)
	a.session("copilot", filepath.Join(shared, "web"))
	want[shared] = []string{"claudecode", "copilot", "dsh"}
	// Older sessions of Kimi name the folder differently.
	old := a.project("old-kimi")
	a.put(".kimi-code/sessions/wd_old/"+sessionID+"/state.json", text(t, map[string]string{"workDir": old}))
	want[old] = []string{"kimi"}
	// Other versions and editions keep them elsewhere, or say it differently.
	for path, id := range map[string]string{
		".openclaw/agents/main/sessions/" + sessionID + ".jsonl":          "openclaw",
		".omp/profiles/work/agent/sessions/--x--/" + sessionID + ".jsonl": "omp",
		".qoder-cn/projects/x/" + sessionID + ".jsonl":                    "qoder",
		".workbuddy-ai/projects/x/" + sessionID + ".jsonl":                "workbuddy",
		".kiro/sessions/cli/" + sessionID + ".json":                       "kiro",
	} {
		dir := a.project("at-" + strings.ReplaceAll(filepath.Dir(path), string(filepath.Separator), "-"))
		a.put(path, text(t, map[string]string{"cwd": dir}))
		want[dir] = []string{id}
	}
	rooted := a.project("cline-root")
	a.put(".cline/data/sessions/r/r.json", text(t, map[string]string{"cwd": "", "workspace_root": rooted}))
	want[rooted] = []string{"cline"}
	moved := a.project("kiro-root")
	a.put(".kiro/sessions/r/sess_r/session.json", text(t, map[string]any{"rootPaths": []string{moved}}))
	want[moved] = []string{"kiro"}
	headless := a.project("kiro-headless")
	a.record("kiro", headless, time.Now())
	want[headless] = []string{"kiro"}
	// In Orca, Codex has a home of its own.
	inOrca := a.project("codex-in-orca")
	a.put("AppData/Roaming/orca/codex-runtime-home/home/sessions/2026/01/01/rollout-1.jsonl", text(t, map[string]any{"payload": map[string]string{"cwd": inOrca}}))
	want[inOrca] = []string{"orca"}

	// These only count for their size, and say nothing about a project.
	sized := map[string]string{}
	for path, id := range map[string]string{
		".cursor/projects/g-work/agent-transcripts/" + sessionID + "/" + sessionID + ".jsonl": "cursor",
		".cursor/chats/by-cursor/" + sessionID + "/store.db":                                  "cursor",
		".kimi-code/sessions/wd_old/" + sessionID + "/agents/main/wire.jsonl":                 "kimi",
		".grok/sessions/by-grok/" + sessionID + "/updates.jsonl":                              "grok",
		".kiro/sessions/by-kiro/sess_" + sessionID + "/messages.jsonl":                        "kiro",
		".kiro/sessions/cli/" + sessionID + ".jsonl":                                          "kiro",
		".cline/data/sessions/by-cline/by-cline.messages.json":                                "cline",
		".gemini/tmp/by-gemini/chats/session-2.jsonl":                                         "gemini",
		".minimax/v2/sessions/x/messages.jsonl":                                               "minimax",
	} {
		a.put(path, text(t, map[string]string{"cwd": a.project("only-sized")}))
		sized[filepath.Join(a.home, path)] = id
	}
	// Nothing to scan: the home, a folder that is gone, an agent's own folder.
	a.put(".copilot/node_modules/x", "x")
	a.put(".copilot/package.json", "{}")
	for n, dir := range []string{a.home, filepath.Join(a.work, "gone"), filepath.Join(a.home, ".copilot"), `relative\folder`} {
		a.put(".factory/sessions/none-"+string(rune('a'+n))+"/"+sessionID+".jsonl", text(t, map[string]string{"type": "session_start", "cwd": dir}))
	}
	// Not sessions, though they lie next to them.
	a.put(".factory/sessions/-by-droid/"+sessionID+".settings.json", text(t, map[string]string{"cwd": a.project("settings")}))
	a.put(".dsh/attachments/v1/objects/session.jsonl", text(t, map[string]string{"cwd": a.project("attachment")}))

	// Not folders of this computer.
	a.record("catpaw", "defaultWorkspace", time.Now())
	a.record("catpaw", filepath.Join(a.work, "x.code-workspace"), time.Now())
	a.put(filepath.Join(a.work, "x.code-workspace"), "{}")
	a.record("minimax", "/home/someone/app", time.Now())
	for _, id := range recordAgents {
		// The size of these is in other files.
		if id != "t3" && id != "antigravity" {
			sized[a.record(id, filepath.Join(a.work, "gone"), time.Now())] = id
		}
	}

	r := scan.Run(a.home, appdir.Config{}, nil)
	if len(r.Warnings) > 0 {
		t.Error(r.Warnings)
	}
	for _, i := range r.Items {
		if scan.IsRecord(i) {
			if i.DeleteMode != scan.ReportOnly || i.DefaultSelected {
				t.Error("a session is up for cleaning", i.Path)
			}
			if id, ok := sized[i.Path]; ok {
				if i.Agent != id || i.Project.Root != "" {
					t.Error("sized", i.Agent, i.Project, i.Path)
				}
				delete(sized, i.Path)
			}
			continue
		}
		if agents, ok := want[i.Project.Root]; !ok || i.Path != filepath.Join(i.Project.Root, "node_modules") || !slices.Equal(i.Project.Agents, agents) {
			t.Error("project", i.Path, i.Project.Agents, "want", agents)
		}
		delete(want, i.Project.Root)
	}
	if len(want) > 0 || len(sized) > 0 {
		t.Error("missing", want, sized)
	}
	if b, _ := json.Marshal(r); strings.Contains(string(b), "never-persist") {
		t.Error("what was said is in the result")
	}

	off := map[string]bool{"dsh": false}
	for _, i := range scan.Run(a.home, appdir.Config{Preferences: appdir.Preferences{Agents: off}}, nil).Items {
		if i.Agent == "dsh" || slices.Contains(i.Project.Agents, "dsh") {
			t.Error("turned off", i.Path, i.Project.Agents)
		}
	}
}

// Claude Code made a folder elsewhere and was last used long ago. A session of
// another agent in the same project keeps both in use.
func TestWindowsAgentsKeepProjectActive(t *testing.T) {
	for _, id := range slices.Concat([]string{""}, fileAgents[2:], recordAgents) {
		t.Run("with "+id, func(t *testing.T) {
			a := newAgentHome(t)
			dir, tools := a.project("app"), a.project("tools")
			a.put(".claude/projects/app/"+sessionID+".jsonl", text(t, map[string]any{"cwd": dir, "timestamp": time.Now().Add(-60 * 24 * time.Hour)})+
				text(t, map[string]any{"cwd": dir, "timestamp": time.Now().Add(-60 * 24 * time.Hour), "message": map[string]any{"content": []any{map[string]any{"type": "tool_use", "name": "Write", "input": map[string]string{"file_path": filepath.Join(tools, "package.json")}}}}}))
			when := time.Now().Add(-30 * 24 * time.Hour)
			for _, root := range []string{a.work, a.home} {
				if err := filepath.WalkDir(root, func(path string, _ os.DirEntry, err error) error {
					if err != nil {
						return err
					}
					return os.Chtimes(path, when, when)
				}); err != nil {
					t.Fatal(err)
				}
			}
			if id != "" {
				a.session(id, dir)
			}
			seen := 0
			for _, i := range scan.Run(a.home, appdir.Config{}, nil).Items {
				if i.Kind != scan.Dependency {
					continue
				}
				seen++
				if i.DefaultSelected != (id == "") {
					t.Error(i.Path, "selected", i.DefaultSelected, i.ProjectActivity)
				}
			}
			if seen != 2 {
				t.Error("found", seen)
			}
		})
	}
}

// All sessions of these agents are in one file, which says nothing about when
// a project was last worked on. Each session does.
func TestWindowsAgentsRecordTime(t *testing.T) {
	for _, id := range append(slices.Clone(recordAgents), "kiro") {
		t.Run(id, func(t *testing.T) {
			a := newAgentHome(t)
			idle, busy := a.project("idle"), a.project("busy")
			when := time.Now().Add(-30 * 24 * time.Hour)
			if err := filepath.WalkDir(a.work, func(path string, _ os.DirEntry, err error) error {
				if err != nil {
					return err
				}
				return os.Chtimes(path, when, when)
			}); err != nil {
				t.Fatal(err)
			}
			a.record(id, idle, when)
			a.record(id, busy, when)
			a.record(id, busy, time.Now().Add(-time.Hour))
			for _, roots := range [][]string{nil, {a.work}} {
				r := scan.Run(a.home, appdir.Config{}, roots)
				if len(r.Warnings) > 0 {
					t.Error(r.Warnings)
				}
				seen := 0
				for _, i := range r.Items {
					if i.Kind != scan.Dependency {
						continue
					}
					seen++
					if i.DefaultSelected != (i.Project.Root == idle) || !slices.Equal(i.Project.Agents, []string{id}) {
						t.Error(roots, i.Path, "selected", i.DefaultSelected, i.ProjectActivity, i.Project.Agents)
					}
				}
				if seen != 2 {
					t.Error(roots, "found", seen)
				}
			}
		})
	}
}

// These agents say once where a session is, and go on in another file.
func TestWindowsAgentsWrittenApart(t *testing.T) {
	when := time.Now().Add(-30 * 24 * time.Hour)
	for path, id := range map[string]string{
		".grok/sessions/app/" + sessionID + "/updates.jsonl":       "grok",
		".kiro/sessions/app/sess_" + sessionID + "/messages.jsonl": "kiro",
		".kiro/sessions/cli/app.jsonl":                             "kiro",
		".kiro/sessions/cli/other.jsonl":                           "",
		".cline/data/sessions/app/app.messages.json":               "cline",
	} {
		t.Run(filepath.Base(path), func(t *testing.T) {
			a := newAgentHome(t)
			dir := a.project("app")
			if strings.Contains(path, "/cli/") {
				a.put(".kiro/sessions/cli/app.json", text(t, map[string]string{"cwd": dir}))
			} else {
				a.session(id, dir)
			}
			for _, root := range []string{a.work, a.home} {
				if err := filepath.WalkDir(root, func(path string, _ os.DirEntry, err error) error {
					if err != nil {
						return err
					}
					return os.Chtimes(path, when, when)
				}); err != nil {
					t.Fatal(err)
				}
			}
			a.put(path, "{}")
			seen := 0
			for _, i := range scan.Run(a.home, appdir.Config{}, nil).Items {
				if i.Kind == scan.Dependency {
					seen++
					// Another session, of no known project, is no use of this one.
					if i.DefaultSelected != (id == "") {
						t.Error(i.Path, "selected", i.DefaultSelected, i.ProjectActivity)
					}
				}
			}
			if seen != 1 {
				t.Error("found", seen)
			}
		})
	}
}

// A version of an agent with another database is reported, and holds up neither
// the scan nor the other agents.
func TestWindowsAgentsUnknownDatabase(t *testing.T) {
	a := newAgentHome(t)
	dir := a.project("app")
	a.session("pi", dir)
	testenv.OpenSQLite(t, filepath.Join(a.home, ".minimax/v2/sqlite/runtime-state.sqlite")).Exec("CREATE TABLE renamed(x)")
	a.put(".zcode/cli/db/db.sqlite", strings.Repeat("not a database ", 100))
	// Kiro makes its table when it needs one.
	testenv.OpenSQLite(t, filepath.Join(a.home, "AppData/Local/kiro-cli/data.sqlite3")).Exec("CREATE TABLE history(x)")
	r := scan.Run(a.home, appdir.Config{}, nil)
	warned := strings.Join(r.Warnings, "\n")
	if len(r.Warnings) != 2 || !strings.Contains(warned, "minimax: ") || !strings.Contains(warned, "zcode: ") {
		t.Error(r.Warnings)
	}
	if !slices.ContainsFunc(r.Items, func(i scan.Item) bool { return i.Project.Root == dir && i.Kind == scan.Dependency }) {
		t.Error("project is missing")
	}
}
