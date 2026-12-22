# Agent 写入证据

本机只读核实 Claude JSONL 的 message.content 中 Write 输入 file_path 和 Codex response_item 的 custom_tool_call 输入。仅解析 apply_patch 的 Add File，按会话 cwd 解析相对路径。默认扫描在已知扫描范围内与 git ls-files --others --exclude-standard 的结果求交。仅记录文件名、会话文件名、Agent 和最早观察到的事件时间，不存会话正文。

写入请求不保证成功，也不能证明文件最初由该 Agent 创建。单个会话最多解压读取 4 MiB，总计 128 MiB，单行上限 1 MiB。超限、缺少 cwd 或时间、无法核实 Git 状态的记录可能漏报。显式 --root 不读取会话证据。识别到的文件只报告，不参与默认选择，禁止按 ID 删除。验证用 go test . -run TestEvidence。
