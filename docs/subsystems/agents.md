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

以下结构来自本机只读核对。只提取路径，不记录会话正文。其他 Agent 见下面 [macOS](#macos-项目来源) 和 [Windows](#windows-项目来源) 的表。

| 插件 | 本机来源 | 字段 |
| --- | --- | --- |
| Claude Code | `~/.claude/projects/*/*.jsonl` | 首条带顶层 `cwd` 的记录 |
| Codex | `~/.codex/sessions/**/rollout-*.jsonl` | `type=session_meta` 的 `payload.cwd` |
| T3 | `~/.t3/userdata/statev2.sqlite` | `projection_projects.workspace_root`，排除已删除的项目 |

每个插件有 3 秒发现预算。JSONL 每个插件最多遍历 20,000 个条目、读取 2,048 个文件和 32 MiB，每个文件最多检查前 16 行、512 KiB，找到路径即停。Codex 查找深度最多 8 层，每层按名称倒序遍历，优先读取最新日期。Claude Code 按设计只读取每个项目最近修改的 3 个会话，正常抽样不会产生提示。达到全局读取上限时会提示截取数量。预算在文件和行之间检查，无法中断已阻塞的文件系统调用。T3 通过本机 sqlite3 只读查询，最多取 2,048 条，输出上限 1 MiB。macOS 使用下文的私有快照。Linux 使用 immutable 模式，可能遗漏尚未写回主数据库的记录。读取异常或超限会返回警告，保留已识别的路径。Windows 不用 sqlite3 命令，见[Windows 项目来源](#windows-项目来源)。

`ajk roots list` 和默认扫描共用根目录解析。发现的路径必须是已存在的本地绝对目录，解析软链后排除家目录及上级、系统目录和同步盘。相同目录合并来源，嵌套路径只保留外层，同时保留内层的项目活动记录。显式 `--root` 覆盖默认范围。`--no-agent-roots` 停止从会话扩展根目录。macOS 还会跳过补充活动查询和 Agent 占用汇总。未指定 `--root` 时仍会读取部分会话记录，同时指定 `--root` 时不读取会话记录。

验证可运行 `go test . ./internal/cli ./plugins/t3`、`ajk roots list` 和 `ajk scan --no-agent-roots`。

## 草稿与缓存

不列出系统临时目录和 T3 草稿本身。启用 T3 时，真实的 `~/.t3/scratch` 作为项目搜索根，内部依赖和产物按普通项目判断。

- 本机 `~/.t3/caches/npm/%40openai%2Fcodex` 内有 npm 的 `_cacache` 和 `_logs`。在已知位置分别识别真实的 `_cacache` 和 macOS 的 `_npx`，显式传入父目录作为 `--cache`。Windows 保持父目录优先。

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

新增来源每个最多检查 20000 个目录条目、2048 个文件头，每文件至多 64 行、1 MiB。SQLite 按最近活动取前 2048 个工作目录，最多 1 MiB。超限会提示，结构未知仅暂停相关项目的交互预选。近期 WAL 本身无法验证仍从严处理。仅覆盖默认位置，非标准配置和无法识别的格式会漏计。

### macOS 项目使用依据与活动核对

已有的 `projects.json` 保留上次见过的 Agent 与项目路径。会话过期后，仍存在且通过原来源检查的项目可沿用这份记录。显式指定根也只匹配扫描实际到达的项目，不能从记忆中追加根。禁用的 Agent 和编辑器不提供预选依据。

启用 Claude Code 时还核对 [history.jsonl](https://code.claude.com/docs/en/claude-directory.md)。普通会话到期后历史通常保留，HIPAA 配置等情况例外。只解析绝对项目路径 `project` 和[毫秒时间戳](https://github.com/anthropics/claude-code/issues/86761) `timestamp`，不保存提示词，不写入项目记忆。完整读到的历史只有与已扫描活动根精确匹配时才提供使用依据。取最近时间，路径已知但时间异常则该项目不预选。单文件最多 32 MiB、每行最多 1 MiB、少于 10 万行、限时 3 秒。历史不会补齐原本未知的文件活动，不改项目归属或安装者。

以下线索只在项目发现、归组结束后用于核对活动。它们不增加项目、扫描范围、安装者、清理权限或持久化的项目来源。只在原本满足条件时保留预选。每个补充来源限时 3 秒，文件来源最多 20,000 个条目和 2,048 个文件头。

- OpenCode、ZCode、Devin、Hermes、Antigravity、MiniMax、CatPaw 和 T3 的 SQLite 项目和活动查询只取路径、时间。OpenCode 对同目录取最新的 [time_updated 毫秒值](https://github.com/anomalyco/opencode/issues/25392)。没有可用时间列、时间单位异常或同一项目含无效值时，不自动勾选该项目。
- macOS 用 clonefile 将主库及非空 WAL 克隆到权限 0700 的临时子目录。克隆前后复核设备、文件编号、大小、修改和状态变更时间，有变化最多试三次。只读打开副本，由 [SQLite](https://sqlite.org/wal.html) 在临时目录重建共享内存，并检查 [WAL 索引](https://sqlite.org/walformat.html)是否读到已提交帧。不复制原共享内存，不在来源目录写入。用完立即清理，启动时只清掉未被其他进程锁定的遗留副本。超过限制时每库按最近活动取前 2,048 个目录并提示。表或字段不认识时，交互预选只避开能关联到这个 Agent 的项目。近期非空 WAL 本身读不出，无法判断受影响项目时，仍警告并取消全部项目预选。没有非空 WAL 或 WAL 早于七天且不能克隆时，沿用主库 immutable 只读查询。手选仍要通过其他检查。
- Copilot 补读[启动事件](https://github.com/github/copilot-cli/issues/2000)的 `data.context.cwd`，与旧字段冲突则双方都不预选。WorkBuddy 另外检查两个已登记 projects 路径下子目录的 JSONL。
- Gemini 只用 [项目标记](https://github.com/google-gemini/gemini-cli/blob/main/packages/core/src/config/projectRegistry.ts) `.project_root` 关联同项目 chats 内会话的修改时间。没有标记的旧哈希不能反推目录。

单份坏文件不阻断同来源的后续记录，可确定目录的异常时间只影响对应项目。超限、超时、目录不可读等来源级失败会提示并取消该来源已知项目及本次读到的相关项目的预选。仅凭其他来源记录的项目照常判断，无法归属的活动可能漏计。macOS 对家目录内没有直接命中的路径补查目录身份，识别软链接、Unicode 写法和系统卷别名。家目录本身可以是链接。别名复核复用扫描来源的路径限制，先排除同步盘和关闭的个人目录（桌面、文稿、下载），再逐级查目录。已经扫描到的项目及内部路径允许核对，每次链接跳转都重新判断，不能用相邻的未扫描项目扩大范围。会话工作目录及其中间链接在访问前排除云盘，Agent 在桌面、文稿和下载中实际工作过的项目仍按原规则发现。读到链接时先判断下一跳，越出家目录、落入排除位置、无法解析或超过 40 步就停止。只用文件系统元数据比对已经扫描的项目及外层会话目录，不新增扫描根或安装者证据。别名只能取消预选或推进活动时间，无法解析的别名可能漏计。会话文件仍然只报告占用。

## Windows 项目来源

Windows 识别的 Agent 与 macOS 相同。位置、文件格式和表结构参照各 Agent 的官方仓库，以及已支持 Windows 的开源项目 [tokscale](https://github.com/junhoyeo/tokscale)、[Wake](https://github.com/iAmCorey/Wake)、[deja-vu](https://github.com/vshulcz/deja-vu) 和 [magpie](https://github.com/yetone/magpie)（均为 MIT）。只参照路径和字段，没有复制代码。路径相对家目录，项目可以在任何本地盘。

会话是文件的：

| 来源 | 会话位置与目录依据 | 出处 |
|---|---|---|
| DSH | .dsh/sessions 下 session.jsonl 及版本化、zstd 文件首行的 cwd | 本机 |
| Copilot | .copilot/session-state 的 events.jsonl，session.start 的 data.context.cwd | [目录说明](https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-config-dir-reference)、[Windows 上的事件样例](https://gist.github.com/RockNoggin/8cc87f640ce5e3d284298a6db21f7523) |
| Kimi | .kimi-code/sessions 下 state.json 的 cwd，旧版为 workDir；agents 下 wire.jsonl 只计大小 | [数据位置](https://github.com/MoonshotAI/kimi-code/blob/main/docs/en/configuration/data-locations.md)、[写入该文件的源码](https://github.com/MoonshotAI/kimi-code/blob/main/packages/agent-core-v2/src/session/sessionMetadata/sessionMetadataService.ts) |
| Cursor | .cursor/chats 下 meta.json 的 cwd，只有命令行版会写；store.db 和 projects 下 agent-transcripts 只计大小 | [deja-vu](https://github.com/vshulcz/deja-vu/blob/main/docs/registry/cursor.md) |
| Droid | .factory/sessions 下 JSONL 首行的 cwd 和 logs | [Windows 10 上的实测](https://github.com/zoefix/agent-speed/issues/33) |
| Pi | .pi/agent/sessions 下 JSONL 首行的 cwd | [deja-vu](https://github.com/vshulcz/deja-vu/blob/main/docs/registry/pi.md) |
| OMP | .omp/agent/sessions 和 .omp/profiles 下各配置的 agent/sessions，格式同 Pi | [deja-vu](https://github.com/vshulcz/deja-vu/blob/main/docs/registry/omp.md) |
| StepCode | .stepcode/agent/sessions，格式同 Pi | [官方文档](https://github.com/stepfun-ai/Step-Code/blob/main/packages/coding-agent/docs/sessions.md) |
| Qoder | .qoder 和 .qoder-cn 下 projects 的 cwd | [deja-vu](https://github.com/vshulcz/deja-vu/blob/main/docs/registry/qoder.md) |
| WorkBuddy | .workbuddy 和 .workbuddy-ai 下 projects 的 cwd | [tokscale](https://github.com/junhoyeo/tokscale/blob/main/crates/tokscale-core/src/clients.rs) |
| Grok | .grok/sessions 下 summary.json 的 info.cwd；updates.jsonl 只计大小 | [Wake](https://github.com/iAmCorey/Wake/blob/main/crates/wake-core/src/adapters/grok.rs) |
| Cline | .cline/data/sessions 下与会话同名的 JSON 的 cwd，没有时用 workspace_root；messages.json 只计大小 | [deja-vu](https://github.com/vshulcz/deja-vu/blob/main/docs/registry/cline.md) |
| Gemini | .gemini/tmp 下各项目的 .project_root；chats 只计大小。较早版本只有目录的哈希，无法还原 | [官方源码](https://github.com/google-gemini/gemini-cli/blob/main/packages/core/src/config/projectRegistry.ts) |

会话在 SQLite 里的，只查目录和最近使用时间：

| 来源 | 数据库、表和字段 | 出处 |
|---|---|---|
| T3 | .t3/userdata/statev2.sqlite 的 projection_projects.workspace_root，时间取 projection_threads.updated_at | [官方表结构](https://github.com/pingdotgg/t3code/blob/main/apps/server/src/persistence/Migrations/005_Projections.ts) |
| OpenCode | .local/share/opencode 下 opencode.db 和 opencode-next.db 的 session、session_v2 | [Wake](https://github.com/iAmCorey/Wake/blob/main/crates/wake-core/src/adapters/opencode.rs) |
| ZCode | .zcode/cli/db/db.sqlite 的 session | [Wake](https://github.com/iAmCorey/Wake/blob/main/crates/wake-core/src/adapters/zcode.rs) |
| Devin | AppData/Roaming/devin 或 .local/share/devin 下 cli/sessions.db 的 sessions.working_directory | [Wake 在 Windows 上的实测](https://github.com/iAmCorey/Wake/blob/main/crates/wake-core/src/adapters/devin.rs) |
| Hermes | AppData/Local/hermes 或 .hermes 下 state.db 及各配置的 state.db，sessions.cwd，时间取最后一条消息 | [官方表结构](https://github.com/NousResearch/hermes-agent/blob/main/persistence/sqlite/_schema_ddl.py)、[Windows 位置](https://github.com/junhoyeo/tokscale/blob/main/crates/tokscale-core/src/scanner.rs) |
| Antigravity | .gemini 下 antigravity、antigravity-ide、antigravity-cli 的 conversation_summaries.db，workspace_uris | [Wake](https://github.com/iAmCorey/Wake/blob/main/crates/wake-core/src/adapters/antigravity.rs) |
| OpenClaw | .openclaw/agents 下各 agent/openclaw-agent.sqlite 的首个会话事件的 cwd；旧版为 sessions 下 JSONL 的 cwd | [官方表结构](https://github.com/openclaw/openclaw/blob/main/src/state/openclaw-agent-schema.sql) |
| Orca | AppData/Roaming/orca/agent-session-journal.db 的 agent_session_records；内置 Codex 的 rollout 文件；工作区在 orca/workspaces | [官方表结构](https://github.com/stablyai/orca/blob/main/src/main/native-chat/agent-session-journal/database/journal-database-schema.ts)、[deja-vu](https://github.com/vshulcz/deja-vu/blob/main/docs/registry/orca.md) |
| Kiro | AppData/Local/kiro-cli/data.sqlite3 的 conversations_v2.key；另有 .kiro/sessions 下命令行版 JSON 的 cwd 和 IDE 版 session.json 的 workspacePaths 首项，旧为 rootPaths | [deja-vu](https://github.com/vshulcz/deja-vu/blob/main/docs/registry/kiro.md) |
| MiniMax | .minimax/v2/sqlite/runtime-state.sqlite 的 local_runtime_sessions.workspace_dir | [官方表结构](https://github.com/MiniMax-AI/minimax-code/blob/main/packages/local-runtime-v2/src/infra/db/schema/sessions.ts) |
| CatPaw | .sankuai/CatPawAI/sqliteDB/globalCache.sqlite 的 t_conversations.workspace_id | [magpie](https://github.com/yetone/magpie/blob/main/internal/sessions/catpaw.go) |

本机只有 Claude Code、Codex 和 DSH 的真实会话，其余按上述格式用模拟数据测试。

- 这些会话只用来找到项目、计算项目最近的使用时间和显示大小，不解析写过哪些文件，因此不会从中发现项目外的目录。
- 数据库用 Windows 自带的 winsqlite3.dll 只读打开，不需要安装 sqlite3 命令，不改动数据库和旁边的文件。Agent 正在运行时，也能读到还在 WAL 里的最新会话。每个 Agent 限时 3 秒，每个库最多取最近的 2048 个目录。表或字段对不上时给出提示，不猜测。
- 数据库里每个会话有自己的时间，不用数据库文件的修改时间，否则一个项目在用会让其他项目都显得在用。
- 它们的私有目录不扫描，也不清理。`~/.cursor/worktrees` 和 `~/.factory/worktrees` 里的工作区因此不列出。
- 只查默认位置，不读 `COPILOT_HOME`、`KIMI_CODE_HOME` 等环境变量。
- 设置页只列出在本机留下过目录的 Agent，以及已经关掉的 Agent，与 macOS 相同。

验证用 `go test . -run TestWindowsAgents` 和 `go test ./internal/sqlite`。

## 私有目录中的工作树

私有目录内仅对通过 Git 双向登记、公共目录和卷校验的工作树及其内部产物开放扫描，按最长匹配的插件目录归属。未登记目录和单向指针仍排除，Agent 目录本身或包含它的目录即使登记为工作树也排除。

macOS 读取 VS Code 系编辑器 workspaceStorage 的本地文件 URI 和 JetBrains、Android Studio 的 recentProjects.xml。每个来源最多 2048 项，合计约 3 秒。编辑器打开记录只帮助找目录，不作为 Agent 工作证据。

## macOS 的只读占用明细

完整扫描按启用的插件登记汇总位置。新增的扫描只取目录与文件元数据，不打开会话、数据库或虚拟机内容。既有项目发现和会话详情仍按原规则工作。跳过符号链接，沿用并发目录读取和单项超时，部分读到为 partial，完全量不到为 unknown。数据库与存在的 [SQLite 预写日志](https://sqlite.org/wal.html) 各占一行，ID 与旧会话详情分离。总量优先计汇总，不重复计其下的会话、日志。只读项可以参与 Agent 增长统计与提醒，不能授权清理。固定数据库还计同名 -shm、-journal，备份不通配旁文件。

- Claude Code 的 [项目记录及子会话](https://code.claude.com/docs/en/sub-agents)、工具输出在 `~/.claude/projects` 一并统计，保留天数见 [cleanupPeriodDays](https://code.claude.com/docs/en/settings)。另列 `debug` 和 `file-history`，参见[更新记录](https://code.claude.com/docs/en/changelog)与[检查点说明](https://code.claude.com/docs/en/checkpointing)。Claude Desktop 的 [Cowork 虚拟机](https://support.claude.com/en/articles/17828685-run-your-endpoint-detection-and-response-edr-sensor-in-claude-cowork-on-claude-desktop) 路径依据[公开检测脚本](https://gist.github.com/nwlucas/3ad9447b57672c70107bf8d9d2569039)，仅统计 `~/Library/Application Support/Claude/vm_bundles` 中常规文件的 st_blocks × 512，不提供删除指引。
- Codex 的 [会话和归档](https://github.com/openai/codex/tree/main/codex-rs/rollout) 分列为 sessions 和 archived_sessions。[Codex 运行时](https://github.com/openai/codex/blob/rust-v0.180.0/codex-rs/state/src/sqlite.rs) 将日志、目标、记忆、队列、状态和线程历史分别存储。仅按元数据汇总 `~/.codex` 直接子文件中的 .sqlite、.sqlite3、.db 和 .db3 及其 -wal、-shm、-journal，包括 turn_metadata、未来编号和只剩旁文件的情况。不会据此打开这些文件或遍历其他子目录。
- OpenCode 的 [snapshot 源码](https://github.com/anomalyco/opencode/blob/dev/packages/opencode/src/snapshot/index.ts) 和[数据库文档](https://opencode.ai/docs/troubleshooting/)对应 `~/.local/share/opencode/{snapshot,opencode.db}`。
- Cursor 全局状态文件 `~/Library/Application Support/Cursor/User/globalStorage/state.vscdb` 的位置依据[公开脚本](https://gist.github.com/jameslk/a26297fc78205978858a035ada1a42e4)，不读取键值。
- [Gemini CLI 会话](https://geminicli.com/docs/cli/session-management/)位于 `~/.gemini/tmp` 下，识别出的会话归 session，其余文件归 other。另计 `~/.gemini/history` 下的[快照](https://github.com/google-gemini/gemini-cli/blob/main/docs/cli/checkpointing.md)。

- Codex 另计 `rollout-images` 和 `log/codex-tui.log`。Cursor 另计 `User/globalStorage/state.vscdb.backup` 与 `User/workspaceStorage/<一级目录>/state.vscdb`。不扫描工作区存储的其他内容。
- OpenCode 另计 `tool-output`、`log` 和 `opencode-next.db`。T3、Antigravity、Devin、Hermes、MiniMax、ZCode、CatPaw 也按已登记的项目数据库和旁文件计量。同一文件出现在旧会话清单时只计一次。CatPaw 的 globalCache.sqlite 归共用数据库。Cursor 和 Antigravity 的单会话数据库旁文件归其他，不增加会话数。[Copilot](https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-config-dir-reference) 计 `.copilot/session-store.db`、`logs` 以及 `session-state`，单列 events.jsonl 后其余算 other。
- [Claude Code 2.1.332 的变更记录](https://code.claude.com/docs/en/changelog?v=2.1.332)说明插件下载失败可能留下临时目录。仅计 `.claude/plugins/cache/temp_*` 的直接匹配目录。
- Claude、Codex、Cursor 桌面版另计 `~/Library/Application Support/<应用名>/blob_storage`。上次删除中断留下的 Cursor 暂存目录按原有随机名称格式识别，每个目录单列，只显示占用，不能再加入清理。见[安全限制](safety.md)。

Claude Code 的 MCP 日志另列一条 log。依据 [Anthropic 官方 npm 包 2.1.1](https://registry.npmjs.org/@anthropic-ai/claude-code/-/claude-code-2.1.1.tgz) 的 `package/cli.js`，macOS 缓存目录以 claude-cli 和默认 nodejs 后缀命名，mcpLogs 在工作目录对应的子目录下按服务器分开。只合计 `~/Library/Caches/claude-cli-nodejs/<项目>/mcp-logs-*/`，不计同级 messages、errors 或其他文件，不展示项目和服务器名。只在该已核实路径统计，其他版本若改变布局可能不显示。

## 手选旧版程序和可重建缓存（macOS）

不从 PATH 猜安装位置，不执行 Agent 或安装脚本。只识别下列默认布局。Codex 独立版按选择历史保留当前和上次选择的版本。即使当前版本不是最高版，其他通过核验的版本也可列为候选。Claude Code 和 Cursor CLI 按版本排序，保留当前和前一版。对这两类工具，当前不是最高版、入口断开、多入口不一致、构建日期重复、出现临时目录或版本不完整时不列候选。正在占用、无法核验、含疑似凭据、会话、设置、日志或数据库时不删。可核验的旧版本和可重建缓存会在 macOS 交互清理中预选，Cursor 图片临时文件只手选。直接删除，无法撤销。复核时重新解析入口，检查白名单和目录内容，改名暂存后再查一次版本、进程与文件身份，若发现切换则尝试无覆盖恢复。新项不在只读汇总目录中。

- **Claude Code**。[官方包 2.1.101](https://registry.npmjs.org/@anthropic-ai/claude-code/-/claude-code-2.1.101.tgz) 的 package/cli.js 原生安装器使用数据目录的 claude/versions、缓存目录的 claude/staging 和 ~/.local/bin/claude。仅识别 ~/.local/share/claude/versions 中三段数字的普通可执行文件，检查多级入口的最终目标，暂存区非空时保留。可按[官方安装说明](https://code.claude.com/docs/en/setup)更新或指定版本重新安装，不清理 staging、锁、配置或插件。
- **Cursor CLI**。[官方安装脚本](https://cursor.com/install) 静态核对构建 2026.12.23-045d656，先在 versions 内临时解包再切换 agent 和 cursor-agent 两个链接。仅识别 ~/.local/share/cursor-agent/versions/日期-提交号，要求两入口最终指向同一版本的 cursor-agent。官方脚本也会回收旧版本，未核实可靠的官方降级命令，不承诺可以回滚。排除桌面版、编辑器状态及未证实可重建的缓存。
- **OpenCode**。[路径定义](https://github.com/anomalyco/opencode/blob/v1.2.0/packages/opencode/src/global/index.ts)和[缺包重装逻辑](https://github.com/anomalyco/opencode/blob/v1.2.0/packages/opencode/src/bun/index.ts)说明依赖可按需重装。只列 ~/.cache/opencode/node_modules，要求同级 version 和 package.json 为普通文件。进程在运行时跳过，保留清单、锁、数据库和其他数据。离线时不能立即重建。[upgrade target](https://github.com/anomalyco/opencode/blob/v1.2.0/packages/opencode/src/cli/cmd/upgrade.ts) 可请求具体版本，安装方式不同，不推断旧二进制目录。
- **Codex**。[官方 npm 包 0.180.0](https://registry.npmjs.org/@openai/codex/-/codex-0.180.0.tgz) 的 bin/codex.js 解析平台包及 vendor，升级或降级由包管理器选择版本。没有从中确认独立可删的旧版本树或纯缓存目录，不列。
- **Copilot CLI**。[官方安装与更新](https://docs.github.com/en/copilot/how-tos/set-up/install-copilot-cli)及[官方 npm 包 1.0.129](https://registry.npmjs.org/@github/copilot/-/copilot-1.0.129.tgz)的 npm-loader.js 指向平台包。未确认自更新后回退版本的完整选择规则或可单独删除的纯缓存目录，不列。
- **Gemini CLI**。[安装方式](https://geminicli.com/docs/get-started/installation/)包括 npm、npx 等。可通过安装器选择发布版本，不能把包管理器的全局数据当作独立旧版本。其 [tmp 包含会话](https://geminicli.com/docs/cli/session-management/)，不列为可清缓存。

缓存和旧版本按实际敏感文件名、数据库及其旁文件、JSONL、环境变量和密钥后缀保护。包名或源码名含 auth、token、session 等普通词不构成拦截依据。与依赖项一样识别嵌套 Git 仓库和同步目录，清理前和暂存后都再查一次。

### Codex 独立安装版（macOS）

依据 [OpenAI 安装脚本](https://github.com/openai/codex/blob/main/scripts/install/install.sh) 的独立发行目录与选版历史。只识别默认 ~/.codex/packages/standalone/releases，要求本地卷、current 与 selection-history 中版本和链接身份一致。按选版历史保留当前和上一次选择，不能拿版本号排序替代。逐包核对 codex-package.json、版本、平台、bin/codex 和唯一允许的 codex → bin/codex 别名，拒绝特殊文件、其他链接和跨设备内容。缺失或不一致时保守保留。安装目录锁存在时不授权，执行时还要非阻塞独占现有 install.lock。结合 ps、lsof 和原路径、暂存路径复查占用；无法排除其他用户正在用相关程序时保留。不写 current 或选版历史，不处理 daemon、npm、其他 CODEX_HOME 或其他 ~/.codex 内容。

### macOS 桌面网页缓存

[Electron 的 appData、userData 与 sessionData](https://www.electronjs.org/docs/latest/api/app#appgetpathname) 在 macOS 默认以 ~/Library/Application Support 和应用名定位；会话目录还含 Cookie 和本地存储，不能整体清理。只列三个直接子目录 Cache、Code Cache、GPUCache，退出应用后才能手选，拒绝链接和其他位置。目录名依据为 [Claude 官方支持](https://support.claude.com/en/articles/13947068-what-happened-to-dispatch-in-claude-cowork)、[Cursor 支持论坛](https://forum.cursor.com/t/cursor-latest-version-3-1-broken-agents-window-and-update-requests/157604)、[Codex 应用](https://developers.openai.com/codex/app/)和[公开的 macOS 路径实测](https://github.com/openai/codex/issues/24253)。后者是用户报告，与 Electron 默认路径相符，非 OpenAI 的删除指南。Local Storage、Cookies、IndexedDB、Session Storage 和其余应用目录不在白名单内。

### 确认及暂存时的内容检查

- Cursor 安装脚本在解包、移动之后 touch 版本目录，官方 SHA-256 校验的是下载压缩包。新增文件也会改写父目录时间，安装后没有可据以核对整个目录的持久清单。旧版 Cursor CLI 只展示占用，指定 ID 或篡改删除方式也不能清理。此限制不影响 Cursor 的桌面缓存。
- Codex 独立版核对 [0.133.0 安装器](https://github.com/openai/codex/blob/rust-v0.133.0/scripts/install/install.sh) 与[当前安装器](https://github.com/openai/codex/blob/main/scripts/install/install.sh)。解包并设置权限后才建立 codex → bin/codex，之后移动整个目录。因此只接受 bin、codex-path、codex-resources、codex-package.json 和该链接。逐项检查创建时间，普通文件再查修改时间及状态变更时间，不得晚于链接创建时间。目录时间可因访达或暂存改名变化，不作为文件修改依据。复制、迁移或元数据改变可能触发保护；时间检查依赖原始安装链接，不能验证被重新创建链接之前的内容或检测所有缺失文件。
- 三个 Electron 应用的缓存只接受 [Chromium HTTP 缓存根布局](https://chromium.googlesource.com/chromium/src.git/+/HEAD/content/browser/network_service_instance_impl.h)、[脚本缓存子目录](https://github.com/chromium/chromium/blob/main/content/browser/code_cache/generated_code_cache_context.cc)、[旧版块文件](https://github.com/chromium/chromium/blob/main/net/disk_cache/blockfile/disk_format.h)与[外置文件](https://github.com/chromium/chromium/blob/main/net/disk_cache/blockfile/backend_impl.cc)、[简单缓存条目](https://github.com/chromium/chromium/blob/main/net/disk_cache/simple/simple_util.cc)、[索引](https://github.com/chromium/chromium/blob/main/net/disk_cache/simple/simple_index_file.cc)和[查询缓存文件](https://github.com/chromium/chromium/blob/main/net/http/no_vary_search_cache_storage.cc)对应的名字和位置。陌生文件、目录或链接会保护整项。Codex 与网页缓存均忽略访达生成的普通 .DS_Store 和 .localized。识别路径不等于验证文件内容。OpenCode 的 node_modules 复用项目依赖目录规则，不从 Agent 家目录寻找副本。
