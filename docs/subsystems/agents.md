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

## 临时目录的依据

- 本机 Claude Code 的 `/private/tmp/claude-<uid>/<项目>/<UUID>` 中，部分 UUID 能与 `~/.claude/projects/<项目>/<UUID>.jsonl` 一一对应。Linux 使用同一规则的 `/tmp` 位置。逐层校验目录和当前 UID，记录缺失或任一方未闲置七天时不可选。
- 本机 T3 的 `~/.t3/scratch` 下按日期和会话标题命名。只列一级目录，至少闲置 30 天。绑定它的 T3 会话可能无法继续。
- 两者都只允许手动移入回收站。嵌套仓库、密钥、占用或占用检查不完整都会拦截。Windows 暂不开放临时目录清理。
- 本机 `~/.t3/caches/npm/%40openai%2Fcodex` 内有 npm 的 `_cacache` 和 `_logs`。只对含真实 `_cacache` 的已知缓存位置调用 npm，并显式传入 `--cache`。父目录直接含缓存时优先用父目录。
