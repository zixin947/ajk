# Agent 路径归因

插件只声明路径和 ID。main.go 导入 plugins/all，各插件在初始化时向 internal/agent 注册。空 ID 或重复 ID 会中止注册。internal 不导入插件，具体插件之间也不互相导入。

| ID | worktree 搜索位置 | 依据 |
| --- | --- | --- |
| claudecode | 仓库下的 `.claude/worktrees` | [Claude Code CLI 的 --worktree](https://code.claude.com/docs/en/cli-reference)，不登记用户主目录下的同名路径 |
| codex | `~/.codex/worktrees` | 本机观察到该目录，[官方说明](https://developers.openai.com/codex/app/worktrees/)使用 `$CODEX_HOME/worktrees`。当前仅登记默认位置 |
| t3 | `~/.t3/worktrees` | 本机观察到该目录。[项目设置](https://github.com/pingdotgg/t3code/blob/main/docs/user/project-settings.md)仅作背景，实际路径以本机观察为准 |
| cursor | 待核实，未登记 | 本机未发现目录。[配置文档](https://cursor.com/docs/configuration/worktrees)的初始化配置不等于存储位置，[论坛答复](https://forum.cursor.com/t/configure-worktree-location/149222/3)仅作线索 |

扫描器把用户目录下的登记位置加入默认根目录，在遍历项目时单独进入已登记的仓库相对路径。按最近匹配的路径标记 Agent，无法判断时留空。这只能表明产物位于对应工作区，不能证明文件由谁写入。自定义目录不根据名称猜测来源，不读取会话。

验证可运行 `go test . ./internal/agent`，覆盖导入边界、插件注册、重复 ID 和临时工作区归因。
