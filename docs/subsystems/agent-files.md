# Agent 写入证据

本机只读核实 Claude JSONL 的 message.content 中 Write 输入 file_path 和 Codex response_item 的 custom_tool_call 输入。仅解析 apply_patch 的 Add File，按会话 cwd 解析相对路径。默认扫描在已知扫描范围内与 git ls-files --others --exclude-standard 的结果求交。仅记录文件名、会话文件名、Agent 和最早观察到的事件时间，不存会话正文。

写入请求不保证成功，也不能证明文件最初由该 Agent 创建。Linux 单个会话最多解压读取 4 MiB，总计 128 MiB，单行上限 1 MiB。超限、缺少 cwd 或时间、无法核实 Git 状态的记录可能漏报。显式 --root 不读取会话证据。识别到的文件只报告，不参与默认选择，禁止按 ID 删除。验证用 go test . -run TestEvidence。

## macOS 和 Windows 的记录表

macOS 和 Windows 完整读取会话，不受上面 4 MiB、128 MiB 和 1 MiB 的限制，单行上限 32 MiB。读过的结果存入 appdir 缓存目录的 `agent-writes.json`，权限 0600，内容是会话路径、大小、修改时间、读取位置、会话开始和结束时间、其中写入的文件名与时间，以及按完整路径写入或修改的文件所在目录，不含会话正文，不上传。

- 大小和修改时间都没变的会话不再读取。JSONL 变长时核对上次末尾 4 KiB 的哈希，只读新增部分。变短、哈希不符或压缩的会话重新读取。
- 表丢失、损坏、格式不同或由另一个 AJK 程序写入时重建。写入失败不影响结果，只是下次重读。
- 在 macOS 上，首次扫描按会话数显示进度，取消后保留已读完的 JSONL 行，下次续读。Windows 每次扫描最多新读约 2 GiB，未读完的会话给出提示，下次继续。
- 表只省去读取会话。文件是否存在、是否被跟踪或忽略，每次都重新查看磁盘和 git。同一工作目录的文件合并查询，一批失败时对半拆开重试。

命令产生的文件不在会话的写入记录里，仍由目录扫描发现。验证用 `go test ./internal/scan -run Table`。
