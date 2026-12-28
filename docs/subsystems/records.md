# 会话与日志

本机只读核实 Claude projects 下项目一级的 UUID.jsonl、Codex sessions 年月日和 archived_sessions 下的 rollout JSONL（含 zst），以及 T3 userdata/logs 的 provider 和 terminals 日志。仅按插件登记的目录与文件名格式匹配，拒绝配置、凭证和认证名称。显式 --root 只扫描指定项目。

默认扫描读取会话前 64 行（最多 1 MiB）中的 cwd，无法归属显示未知。会话时间仍用于判断项目活动和文件归因。macOS 还会按[使用依据与活动核对](agents.md#macos-项目使用依据与活动核对)读取 Claude 历史中的路径与时间。历史不作为新会话列出，不记录输入内容。

会话和日志的模式固定为 `report-only`。占用计入总量，不计入预计释放量或提醒阈值。显式指定 ID、旧快照、自动任务和底层删除入口均不能授权清理。旧版本已移入回收站的记录仍可按[历史撤销](undo.md)还原。

验证用 `go test . ./internal/gui ./internal/cli -run 'TestLogs|TestRecordPlan|TestCleanRecordID'`。
