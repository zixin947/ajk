# AJK — Agent Junk Killer

> 磁盘黑洞清理工具：找出 AI Agent 留下的垃圾，归因到项目，一键安全清理。

## 要解决的问题

AI 编码 Agent 跑久了会在磁盘上留下大量文件，比如：

- 测试文件、临时脚本
- `node_modules` 等依赖目录
- 构建产物与缓存
- 临时 git worktree
- 日志文件

这些文件分散在各处，很难判断哪些属于哪个项目、哪些可以放心删掉。

## 目标

- **扫描**：找出 Agent 产生的垃圾文件与目录
- **归因**：把每一项归到对应的项目
- **安全清理**：一键清理，删除前可预览、可撤销
- **全平台**：以插件或独立工具的形式提供，可带 UI

## 状态

已有命令行、浏览器界面和 macOS 桌面应用。依赖和构建产物会直接删除，无法撤销；日志和会话进回收站，可以撤销。

## 桌面应用

`make app` 在 macOS 上生成 `bin/AJK.app`。打开后自动扫描，显示能放心清理多少空间，可以按项目、Agent 或类型查看。清理前会重新检查并请你确认，日志和会话可以在历史里撤销。不想装桌面版时，`ajk web` 在浏览器里提供同样的界面。详见[桌面端与界面](docs/subsystems/desktop.md)。

## 只读扫描

```sh
ajk scan
ajk scan --root ~/Projects --root ~/src
ajk scan --json
ajk scan --no-agent-roots
```

默认扫描常用代码目录、已登记的 worktree、用户添加的目录和从本机 Agent 记录中发现的项目。用 `--no-agent-roots` 跳过会话和项目记录，保留 worktree。用一个或多个 `--root` 只扫描指定目录，跳过自动发现。

## 管理扫描目录

```sh
ajk roots list
ajk roots add ~/workspace/example
ajk roots remove ~/workspace/example
```

`list` 显示合并后的有效目录和来源。嵌套目录只显示外层。`remove` 仅取消手动添加的路径，目录仍可能通过其他来源被发现。不会删除目录或修改会话记录。

手动目录写入 `~/.config/ajk/config.json` 的 `roots` 数组。设置 `XDG_CONFIG_HOME` 时使用其下的 `ajk/config.json`，便携模式使用 `data/config/config.json`。配置无法读取或解析时退出。T3 项目发现需要支持 JSON 的 sqlite3 命令，缺少时提示警告并继续扫描其他来源。

结果按项目分组，`[x]` 表示默认选择。JSON 含本机绝对路径，分享前请脱敏。详见[扫描规则](docs/subsystems/scan.md)和[归因依据](docs/subsystems/agents.md)。

## 清理与保护

先运行 `ajk clean --dry-run` 查看计划和保护原因。运行 `ajk clean` 后输入编号切换选择，`a` 恢复默认，`n` 全不选，回车核对总量，输入 `yes` 才执行。

```sh
ajk clean --root ~/Projects --dry-run --json
ajk protect add ~/Projects/example
ajk protect list
ajk protect remove ~/Projects/example
ajk history --limit 10
ajk history --json
```

`--safe` 仅选择默认项，也可用重复的 `--id ID` 指定扫描 JSON 中的项。每次都会重新扫描并检查保护规则。**非交互运行 `ajk clean --safe --yes` 会立即永久删除默认项**。详见[清理与历史](docs/subsystems/clean.md)。

## Agent 工作树

用 `ajk scan --json` 查看工作树 ID，`ajk clean --dry-run --id ID` 预演，`ajk clean --id ID` 核对并确认。工作树默认不选，`--safe` 不会删除工作树。内部构建产物仍可单独清理。

远端状态只依据本机的远端跟踪分支，不联网更新。工作树仅通过 Git 移除，保留分支。Windows 删除时再检测占用。详见[工作树保护与重建](docs/subsystems/worktrees.md)。

## 功能规划

查看[功能路线图](docs/roadmap.md)，了解各阶段的功能、清理规则和不处理的内容。

## 开发

使用 Go 1.26 或更高版本，在仓库根目录运行以下命令。

```sh
make test
make cli
./ajk version
./ajk web
```

打开 http://127.0.0.1:8080/ 查看状态。也可以用 `make web` 构建并启动，或用 `./ajk web --addr 127.0.0.1:9090` 更换端口。只允许回环地址（localhost、127.0.0.0/8、::1），因为网络客户端可以伪造 Host，不能靠它阻止局域网访问。

没有 Make 时可运行 `go vet ./...`、`go test ./...` 和 `go build .`。详见 [Web 入口](docs/subsystems/web-shell.md) 和[代码规范](docs/code-standards.md)。

## 许可证

[MIT](LICENSE)

默认扫描也包含[会话和日志](docs/subsystems/records.md)，超过 30 天默认选中，清理时移入系统回收站。

本地网页后端提供[JSON 接口](docs/subsystems/web-api.md)，清理需要先生成计划再确认。

用 `ajk undo` 或 `ajk undo --run ID` [还原回收站文件](docs/subsystems/undo.md)。已存在的文件不会被覆盖。

参见 [Claude Code 和 Codex 插件安装与使用](docs/subsystems/plugins.md)。

[桌面提醒逻辑](docs/subsystems/reminder.md)只生成扫描结果，不自动清理，需桌面宿主接入。

默认扫描显示[Agent 写入证据](docs/subsystems/agent-files.md)，仅报告，不允许选择清理。

[开发工具缓存](docs/subsystems/tool-caches.md)默认不勾选。使用 `ajk clean --dry-run` 预览，清理 Go 模块缓存会影响离线构建。

## 安装与更新

有正式版本后，macOS 和 Linux 可审阅并运行 `bash scripts/install.sh`，默认安装到 `~/.local/bin`。运行 `ajk update` 更新脚本安装的二进制。包管理器安装请用原渠道升级。参见[发布和签名验证](docs/subsystems/release.md)。
