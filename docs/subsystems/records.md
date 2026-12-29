# 会话与日志

本机只读核实 Claude projects 下项目一级的 UUID.jsonl、Codex sessions 年月日和 archived_sessions 下的 rollout JSONL（含 zst），以及 T3 userdata/logs 的 provider 和 terminals 日志。仅按插件登记的目录与文件名格式匹配，拒绝配置、凭证和认证名称。显式 --root 只扫描指定项目。

默认扫描读取会话前 64 行（最多 1 MiB）中的 cwd，无法归属显示未知。会话时间仍用于判断项目活动和文件归因。macOS 还会按[使用依据与活动核对](agents.md#macos-项目使用依据与活动核对)读取 Claude 历史中的路径与时间。历史不作为新会话列出，不记录输入内容。

会话和日志的模式固定为 `report-only`。占用计入总量，不计入预计释放量或可清空间提醒。macOS 的 Agent 增长提醒会计入这些字节。显式指定 ID、旧快照、自动任务和底层删除入口均不能授权清理。旧版本已移入回收站的记录仍可按[历史撤销](undo.md)还原。

验证用 `go test . ./internal/gui ./internal/cli -run 'TestLogs|TestRecordPlan|TestCleanRecordID'`。

## macOS 按项目和时间查看

`ajk usage [--agent ID] [--json]` 显示汇总或位置。`ajk sessions [--window all|7d|30d] [--project 绝对路径 | --unassigned | --shared] [--json]` 显示项目或文件。位置、项目与文件可用 `--offset N --limit N` 翻页。查询只生成当次观测，不记增长、不更新项目记忆或扫描快照。路径仅与已有分组精确比对。项目内按文件大小降序排列，同大小按最近修改时间降序，时间未知的排在同大小的末尾，再按 Agent 和路径升序。项目最近时间取所有已知文件时间的最大值。

时间按文件最后修改时刻计算，包含边界。最近 7 天动过的会话显示的是这些文件现在占用的空间。未来和未知时间只计入全部。会话文件数不等于对话次数。可确认的绝对工作目录取已发现项目的最长祖先，否则沿用可靠工作目录。Copilot 的 data.context.cwd 只补显示归属，不增加扫描根。线索冲突、读取失败、超限、无对应格式或无有效目录时单列原因。WorkBuddy 的两个 projects 目录均计入子目录 JSONL，新增的子目录会话只补充显示归属和活动核对。读不到某个子目录时标注缺口并继续统计其他目录。共用数据库不拆分、不随时间过滤。沿用已有文件头读取上限，展示和翻页不再读取文件。

项目分页可传 search，按项目绝对路径匹配后再分页，不读取对话内容。晚于扫描时间的文件在全部会话里标注时间异常，不覆盖项目的有效活动日期。Codex 会话图片、Claude 连接器下载件、OpenCode 工具输出各自列出。临时文件的批次由目录结构和文件身份确定，批次变化后需重新手选。
