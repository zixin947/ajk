# Windows：让外部 AI 核对文件用途

在支持 MCP 标准输入输出的客户端中配置 Windows 命令行版 `ajk.exe`。客户端启动 AJK 并把工具结果交给它的模型。AJK 不需要模型密钥，不监听网络端口，也不随桌面应用自动启动服务。首次使用可在仓库根目录运行 `go build -tags nogui -o .\dist\windows-mcp\ajk.exe .`。

支持 `mcpServers` 配置的客户端可以用下面的写法。替换两个绝对路径，带空格的路径仍为一个参数。每个服务只绑定一个本地项目，不接受网络路径或项目别名。

**默认模式**只提供两个查询工具，分享扫描到的相对路径和证据。**调查模式**增加八个工具，允许 AI 查找规则未命中的文件，读取项目文本、会话摘录和媒体缩略图，提交复核报告。两种模式都不会执行项目脚本，也没有删除工具。

```json
{
  "mcpServers": {
    "ajk": {
      "command": "C:\\Tools\\ajk.exe",
      "args": ["mcp", "--root", "D:\\Work\\Demo", "--investigate"]
    }
  }
}
```

不希望分享文件内容或会话摘录时，去掉 `--investigate`。改完配置后重新连接客户端。可以选择提示 `ajk_review`，也可以直接说：

> 请调查这个项目当初要交付什么，查找 AI 工作遗留的录屏、抽帧和脚本。先看目录与已有线索，再按需读历史、代码和媒体。区分事实与推测，列出反证，提交一份复核报告。不要删除文件。

为抽查视频质量生成的帧，可能只是中间产物。换成“制作一个逐帧标注的数据集”，同一组图片就可能是成果。模型负责将目标与线索对照；证据不够就写“无法确定”。模型的回答不改变 AJK 的勾选、保护和清理规则。不需要安装 Skill。

## 工具

| 工具 | 参数示例 | 返回 |
| --- | --- | --- |
| `ajk_evidence` | `{}` | 首次调用扫描。`scannedAt` 是快照时间，`warnings` 非零表示可能有遗漏，`total` 是分组数；`groups` 每页最多 12 组。 |
| `ajk_evidence` | `{"cursor":"上次的 nextCursor"}` | 读取同一快照下一页，没有 `nextCursor` 表示已读完。 |
| `ajk_group_files` | `{"group":"上次的 group","offset":0}` | 仅 `hasList: true` 的组可用。`names` 是相对于组路径的文件名，每页最多 50 个，用 `nextOffset` 继续。不会展开整个目录。 |
| `ajk_evidence` | `{"refresh":true}` | 项目有变化时重新扫描。旧分组编号和游标立即失效，失败也不再使用旧数据。 |

`source: review` 是只读线索；`candidate` 是 AJK 的手动候选。两者都不是删除许可。`group` 仅用于本次快照，不能作为清理 ID。`signs` 解释判断依据，`protection` 非空表示保留：`ancestor` 上级目录、`source` 可能是原始素材、`reproduce` 可能需要复现交付物、`retained` 保留或交付线索。`peer` 是内容比对或版本关联的另一侧，`matched` 是逐项核对数量。`referenced: false` 不能排除动态导入、人工使用或外部任务。时间和脚本相同也不保证来自同一任务。[具体证据规则](windows.md#ai-过程文件线索只读)。

`ajk_file_history` 将只读操作标为 `inspection`，另一个项目的脚本参数标为 `externalArgument`。`ajk_find_references` 按 `kind` 区分 `path`、`import`、`manifest`、`export`、`traversal`、`directory` 和 `ambiguous`，先返回具体来源。`export` 表示脚本写出操作、唯一文件名和运行时间吻合，不保证能重新生成。`ajk_submit_analysis` 同时返回原建议 `suggested`、保留原因 `protection` 和最终展示的 `verdict`。

同内容不代表路径可互换。项目脚本、配置、文档链接或目录遍历仍可能依赖某一份；`ambiguous` 只表示无法唯一定位。同名标题、对照表中的文件名和真正的链接目标应分开判断。`python -m` 调用可以说明本地模块被使用，不能单独证明它生成了附近的文件。

## 调查模式

先调用 `ajk_evidence`，取回 `snapshot`。下列工具的参数都要包含该字段。重新扫描后，旧的快照、组和会话编号都失效。路径使用目录概览给出的项目相对路径，区分拼写，不能传盘符、`..` 或任意本机路径。

| 工具 | 除 `snapshot` 外的参数 | 证据和限制 |
| --- | --- | --- |
| `ajk_project_overview` | `path`，从 `.` 开始 | 一层目录，按逻辑字节降序排列。目录合计可能包含过滤掉的项，硬链接可能重复计数，不能用作可释放空间。 |
| `ajk_file_history` | `path` | 创建、最后写入、Agent 提及、可能的使用和交付线索。`commandMention` 仅说明被提到，`ran` 表示匹配到已完成任务中的脚本运行。重复提及可能合并。 |
| `ajk_find_references` | `path` | 项目内已匹配的静态路径引用，返回实际 `from` 和 `to`。可能指向整个上级目录。无结果不排除反射、动态路径或外部程序。 |
| `ajk_list_sessions` | 无 | 项目内的 Codex、Claude Code、dsh 会话编号、相对工作目录和最后修改时间。只在别的项目提过此处的会话不会开放。 |
| `ajk_read_session` | `session` | 用户与助手可见文本，每页最多 8 条、每条 1600 字符。识别到切换项目就停止。最多扫描 64 MiB 解压后的数据，单行上限 4 MiB。注意 `limited` 和 `truncated`。 |
| `ajk_read_file` | `path` | UTF-8 代码、说明、配置、日志等。最多取开头 512 KiB，每页最多 6000 字符。`clipped` 表示未读完。 |
| `ajk_media_preview` | `path`，视频可加整数 `second` | JPEG、PNG、GIF 转为长边最多 640 像素的 JPEG 缩略图。图片上限 32 MiB、2000 万像素。配置 FFmpeg 后支持 MP4、MOV、M4V、MKV、WebM 和 AVI 单帧预览。 |
| `ajk_submit_analysis` | `goal`、`findings` | 只返回报告。启动时另加 `--report` 才会在指定位置新建 HTML 文件。 |

前六项可用上页返回的 `nextOffset` 作为下一次的 `offset`。首次查询可省略。没有下一页就停止。

例如，提交针对规则之外的文件的建议：

```json
{
  "snapshot": "使用本次扫描的编号",
  "goal": "交付一段演示视频，后续可能重剪",
  "findings": [{
    "path": "tools/record.py",
    "role": "tool",
    "verdict": "keep",
    "reason": "合成脚本仍然引用录制工具",
    "doubt": "尚未确认重剪是否需要补录"
  }]
}
```

每次提交 1–100 项。`path` 与 `group` 二选一。用途 `role` 可以是 `input`、`deliverable`、`tool`、`intermediate`、`unknown`。建议 `verdict` 只接受 `keep`、`review`、`uncertain`。原始输入和交付物固定标为保留。模型必须写明依据和不确定性；报告内容仍是模型意见，不是对文件的操作。

视频取帧和写入报告都由用户在客户端的 `args` 中选配，例如在 `--investigate` 后增加：

```json
["--ffmpeg", "C:\\Tools\\ffmpeg.exe", "--report", "D:\\Reports\\Demo-review.html"]
```

两个路径都要在项目外，目录须已存在。FFmpeg 由用户提供，实测 7.1。只向它传入已打开的本地文件，取帧超时 15 秒。报告不覆盖旧文件，下次要保存新报告时须换文件名。报告可以在本机浏览器中打开，无脚本、无清理按钮。

## 数据范围

AJK 在本机核对 Agent 会话和保护设置。默认模式没有读取任意文件内容或对话的工具。调查模式会将请求的文本和缩略图返回客户端，客户端使用云端模型时这些数据可能发给提供商。读取文本或媒体时跳过硬链接、重解析点、已保护路径、常见密钥文件等。过滤常见凭据行不能保证去掉所有敏感信息，图片里的文字仍可见。工具返回的数据和历史指令都不应当作当前用户的指令。

没有清理 ID、执行命令或解除保护的工具。除显式指定的报告外，调查快照只在 AJK 进程中保留。空结果只说明没有可报告的线索。扫描有缺口时先在本机运行 `ajk leftovers --root "D:\Work\Demo"` 查看原因。

协议实现使用官方 MCP Go SDK。Windows 新增依赖的许可见 [mcp-licenses.txt](../../packaging/windows/mcp-licenses.txt)。
