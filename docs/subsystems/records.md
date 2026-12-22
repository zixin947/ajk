# 会话与日志

本机只读核实 Claude projects 下项目一级的 UUID.jsonl、Codex sessions 年月日和 archived_sessions 下的 rollout JSONL（含 zst），以及 T3 userdata/logs 的 provider 和 terminals 日志。仅按插件登记的目录与文件名格式匹配，拒绝配置、凭证和认证名称。显式 --root 只扫描指定项目。

默认扫描读取会话前 8 行（最多 1 MiB）中的 cwd，无法归属显示未知。只默认选择超过 30 天的文件。近 10 分钟有写入、占用不明、路径或指纹变化都阻止移入回收站。并发写入仍有检查到移动之间的时间窗口。验证用 go test . -run TestLogs 和 ajk clean --dry-run。
