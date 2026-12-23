# Agent 路径归因

插件声明路径、ID 和可选的项目发现函数。main.go 导入 plugins/all，各插件在初始化时向 internal/agent 注册。空 ID 或重复 ID 会中止注册。internal 不导入插件，具体插件之间也不互相导入。

| ID | worktree 搜索位置 | 依据 |
| --- | --- | --- |
| claudecode | 仓库下的 `.claude/worktrees` | [Claude Code CLI 的 --worktree](https://code.claude.com/docs/en/cli-reference)，不登记用户主目录下的同名路径 |
| codex | `~/.codex/worktrees` | 本机观察到该目录，[官方说明](https://developers.openai.com/codex/app/worktrees/)使用 `$CODEX_HOME/worktrees`。当前仅登记默认位置 |
| t3 | `~/.t3/worktrees` | 本机观察到该目录。[项目设置](https://github.com/pingdotgg/t3code/blob/main/docs/user/project-settings.md)仅作背景，实际路径以本机观察为准 |
| cursor | 待核实，未登记 | 本机未发现目录。[配置文档](https://cursor.com/docs/configuration/worktrees)的初始化配置不等于存储位置，[论坛答复](https://forum.cursor.com/t/configure-worktree-location/149222/3)仅作线索 |

扫描器把用户目录下的登记位置加入默认根目录，在遍历项目时单独进入已登记的仓库相对路径。按最近匹配的路径标记 Agent，无法判断时留空。这只能表明产物位于对应工作区，不能证明文件由谁写入。自定义目录不根据名称猜测来源。

验证可运行 `go test . ./internal/agent`，覆盖导入边界、插件注册、重复 ID 和临时工作区归因。

## 项目发现

`project.agents` 是项目活动记录中的 Agent ID，按名称排序去重。工作目录按最近的 Git 根归组，标准 worktree 映射回主仓库，非仓库目录按路径匹配。`item.agent` 仅表示文件位于某个 Agent 的工作区。例如在普通仓库里启动过 Codex，项目可以包含 codex，文件的 agent 仍为空。两者都不能证明文件由特定 Agent 写入。

以下结构来自本机只读核对。只提取路径，不记录会话正文。未核实 Cursor 的会话格式，暂不启用发现。

| 插件 | 本机来源 | 字段 |
| --- | --- | --- |
| Claude Code | `~/.claude/projects/*/*.jsonl` | 首条带顶层 `cwd` 的记录 |
| Codex | `~/.codex/sessions/**/rollout-*.jsonl` | `type=session_meta` 的 `payload.cwd` |
| T3 | `~/.t3/userdata/statev2.sqlite` | `projection_projects.workspace_root`，排除已删除的项目 |

每个插件有 3 秒发现预算。JSONL 每个插件最多遍历 20,000 个条目、读取 2,048 个文件和 32 MiB，每个文件最多检查前 16 行、512 KiB，找到路径即停。Codex 查找深度最多 8 层，每层按名称倒序遍历，优先读取最新日期。Claude Code 按设计只读取每个项目最近修改的 3 个会话，正常抽样不会产生提示。达到全局读取上限时会提示截取数量。预算在文件和行之间检查，无法中断已阻塞的文件系统调用。T3 通过本机 sqlite3 只读查询，最多取 2,048 条，输出上限 1 MiB。使用 immutable 模式避免创建锁和日志，可能遗漏尚未写回主数据库的记录。读取异常或超限会返回警告，保留已识别的路径。

`ajk roots list` 和默认扫描共用根目录解析。发现的路径必须是已存在的本地绝对目录，解析软链后排除家目录及上级、系统目录和同步盘。相同目录合并来源，嵌套路径只保留外层，同时保留内层的项目活动记录。显式 `--root` 覆盖默认范围。关闭发现后不读上述记录，项目的 agents 为空数组。

验证可运行 `go test . ./internal/cli ./plugins/t3`、`ajk roots list` 和 `ajk scan --no-agent-roots`。

## 草稿与缓存

不列出系统临时目录和 T3 草稿本身。启用 T3 时，真实的 `~/.t3/scratch` 作为项目搜索根，内部依赖和产物按普通项目判断。

- 本机 `~/.t3/caches/npm/%40openai%2Fcodex` 内有 npm 的 `_cacache` 和 `_logs`。只对含真实 `_cacache` 的已知缓存位置调用 npm，并显式传入 `--cache`。父目录直接含缓存时优先用父目录。

## macOS 项目来源

下表的源码依据均为 magpie 的 internal/sessions 下同名 Go 文件，按存储格式独立实现。路径相对家目录。没有证据的工作区和分支前缀均留空，仅按 Git 登记发现。Orca 的 orca/workspaces 在本机核实。表中只计大小的记录不用于猜测项目，数据库文件大小可能包含索引和其他元数据。配置和会话不能作为清理项。

| 来源 | 会话位置与目录依据 | 核实方式 |
|---|---|---|
| Cursor | .cursor/chats 下 meta.json 的 cwd，store.db 和 projects 下 agent-transcripts 只计大小 | cursor.go |
| Orca | Library/Application Support/orca 下 codex-runtime-home/home/sessions 的 payload.cwd 及 logs | orca_homes.go、本机 |
| Antigravity | .gemini 下 antigravity 和 antigravity-cli 的 conversation_summaries.db，workspace_uris；conversations 下的数据库只计大小 | agy.go、antigravity_app.go |
| Kiro | .kiro/sessions 下 JSONL 和 logs，只计大小 | 本机 |
| OpenCode | .local/share/opencode/opencode.db 的 session.directory | opencode.go、本机 |
| Droid | .factory/sessions 的 cwd 和 logs | droid.go、本机 |
| Devin | .local/share/devin/cli/sessions.db 的 sessions.working_directory，缺列时不推断 | calls_devin.go、devin.go、本机 |
| DSH | .dsh/sessions 下 session.jsonl 及版本化、zstd 文件头的 cwd | dsh.go、本机 |
| Hermes | .hermes/state.db 的 sessions.cwd 和 logs | 本机表结构 |
| Pi | .pi/agent/sessions 的 cwd | pi.go |
| OpenClaw | .openclaw/agents 下 sessions 的 cwd 和 .openclaw/logs | 本机 |
| Gemini | .gemini/tmp 下 chats/session-*，只计大小 | traces_gemini.go |
| Copilot | .copilot/session-state 的 events.jsonl，有明确 cwd 才采用 | [GitHub CLI 目录说明](https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-config-dir-reference) |
| Kimi | .kimi-code/sessions 下 state.json 的 workDir 和 agents 下 wire.jsonl | calls_kimi.go、kimi.go |
| Qoder | .qoder/projects 下 JSONL 的 cwd | qoder.go、sessions.go |
| Grok | .grok/sessions 下 summary.json 的 cwd 和 updates.jsonl | grok.go |
| Cline | .cline/data/sessions 下 JSON 元数据的 cwd | cline.go |
| OMP | .omp/agent/sessions 下 Pi 格式 JSONL 的 cwd | omp.go |
| ZCode | .zcode/cli/db/db.sqlite 的 session.directory | zcode.go |
| WorkBuddy | .workbuddy 和 .workbuddy-ai 下 projects 的 cwd | workbuddy.go |
| MiniMax | .minimax/v2 下 sqlite/runtime-state.sqlite 的 local_runtime_sessions.workspace_dir 和 sessions 下 messages.jsonl | calls_minimax.go、minimax.go |
| StepCode | .stepcode/agent/sessions 下 Pi 格式 JSONL 的 cwd | stepcode.go |
| CatPaw | .sankuai/CatPawAI/sqliteDB/globalCache.sqlite 的 t_conversations.workspace_id | catpaw.go |

新增来源每个最多检查 20000 个目录条目、2048 个文件头，每文件至多 8 行、1 MiB。只读 SQLite 使用 immutable，最多 2048 行、1 MiB，可能未看到 WAL 内尚未合并的更新。仅覆盖默认位置，非标准配置和无法识别的格式会漏计。

私有目录内仅对通过 Git 双向登记、公共目录和卷校验的工作树及其内部产物开放扫描，按最长匹配的插件目录归属。未登记目录和单向指针仍排除，Agent 目录本身或包含它的目录即使登记为工作树也排除。
