<div align="center">
  <img src="internal/gui/icons/app-256.png" width="112" alt="AJK 图标：长着尖耳朵的垃圾桶">
  <h1>AJK · Agent Junk Killer</h1>
  <p>找出编程 Agent 留在磁盘上的东西，归到对应的项目，确认后再清理。</p>
  <p><a href="https://github.com/zixin947/ajk/releases/latest">下载</a> · <a href="#安装">安装</a> · <a href="#安全">安全</a> · <a href="#文档">文档</a></p>
</div>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/main-dark.png">
  <img src="docs/images/main-light.png" alt="AJK 主界面：显示能放心清理的空间，并按项目列出">
</picture>

Claude Code、Codex 这类 Agent 用久了，磁盘上会堆满 `node_modules`、构建产物、临时 worktree 和会话记录。它们散在各处，很难看出属于哪个项目、能不能删。AJK 把它们找出来，告诉你每一项是什么、谁留下的、多久没动过。

## 能找到什么

| 类型 | 例子 | 默认勾选 | 清理方式 |
| --- | --- | --- | --- |
| 依赖 | `node_modules`、`.venv` | 项目与依赖均闲置超过 7 天且有恢复依据 | 直接删除，按清单重装 |
| 构建产物 | `target`、`dist`、`.next`、`__pycache__` | 项目与产物均闲置超过 7 天 | 直接删除，重新构建 |
| 临时工作区 | Agent 建的 git worktree | 不勾选 | 用 `git worktree remove` 移除，保留分支和提交 |
| 日志和会话 | Claude Code、Codex 的会话，T3 Code 的日志 | 30 天没用过的 | 移到回收站，可以撤销 |
| 临时目录 | 闲置超过 30 天且未受保护的 T3 草稿 | 不勾选 | 移入回收站 |
| 本地旧分支 | 已合并且闲置的 Agent 分支 | 不勾选 | 仅删除本地引用 |
| 工具缓存 | npm、pnpm、Yarn、Bun、pip、Go | 不勾选 | 用各工具自己的命令清理 |
| Agent 写的文件 | 没有纳入 Git 的脚本和测试文件 | 只列出，不能删除 | 不清理 |

## 安装

### macOS 桌面应用

从[最新版本](https://github.com/zixin947/ajk/releases/latest)下载 `AJK-macos.zip`，解压后把 `AJK.app` 拖进“应用程序”。支持 macOS 12 及以上，Intel 和 Apple 芯片通用。

应用还没有经过苹果公证，第一次打开会被拦下。到“系统设置 › 隐私与安全性”，在页面下方点“仍要打开”。首次扫描时，macOS 会询问能否访问“文稿”等文件夹，不允许的文件夹会被跳过。

### 命令行（macOS、Linux）

```sh
curl -fsSL https://raw.githubusercontent.com/zixin947/ajk/main/scripts/install.sh | bash
```

安装到 `~/.local/bin/ajk`，下载后会核对 SHA256。以后用 `ajk update` 更新。如果提示找不到 `ajk`，把 `~/.local/bin` 加进 `PATH`。

### Windows

从[最新版本](https://github.com/zixin947/ajk/releases/latest)下载 `ajk-windows-amd64.tar.gz` 或 `ajk-windows-arm64.tar.gz`，解压得到 `ajk.exe`。

### 给 Agent 用

在 Claude Code 里运行：

```
/plugin marketplace add zixin947/ajk
/plugin install ajk@ajk-tools
```

Codex 的用法见[插件说明](docs/subsystems/plugins.md)。Agent 会先扫描和预览，把清单给你看，确认后才清理。

## 使用

打开桌面应用会先显示上次结果，同时重新扫描。更新时可以搜索、展开和勾选，新扫描完成后才能清理。首次打开需要等扫描完成。没有桌面版的系统，运行 `ajk web`，在浏览器里用同样的界面。

也可以只用命令行：

```sh
ajk scan                 # 扫描，只读取
ajk clean --dry-run      # 预览会清理什么
ajk clean                # 勾选，输入 yes 后清理
ajk undo                 # 撤销上一次，放回回收站里的文件
ajk history              # 查看清理记录
ajk protect add PATH     # 永不清理这个项目或文件夹
ajk roots add PATH       # 增加扫描范围
```

`scan`、`clean` 和 `history` 支持 `--json`。`ajk clean --safe --yes` 不再询问，直接清理默认勾选的项，用在脚本里要小心。

在 macOS 上，AJK 优先按文件独占的磁盘空间估算可以腾出的大小。展开项目能看到内容大小与估算值的差别。详见 [v0.2.0 说明](docs/releases/v0.2.0.md)。

## 清理会不会影响开发

在 macOS 和 Linux 上，如果检测到进程在项目内运行或打开文件，项目的依赖和构建产物不会预选，也不参与自动清理。仍可手动选择通过保护检查的项。

- **依赖**需要重新安装。锁文件有助于还原版本，但仍需要可用的软件源和凭证。只有清单可能装到不同版本。没有清单或锁文件的虚拟环境不会预选，手工安装的包和修改可能无法找回。恢复命令只供参考，请在对应项目或工作区根目录执行。
- **构建产物和工具缓存**需要重新构建或下载。离线工作前请保留依赖和缓存。产物目录中自己添加的文件未必能重新生成。
- **工作区和分支**需要时可用历史中的提交号重建工作区。旧分支可撤销，但同名分支存在或 Git 已回收提交时无法恢复。AJK 不联网查合并状态，GitHub 合并后请先拉取。
- **会话、日志和临时目录**移走后可能无法继续会话。清空回收站前可尝试还原。Agent 写的文件只报告。

[桌面自动清理](docs/subsystems/reminder.md)默认关闭。默认每 7 天检查一次，只预告项目和产物都超过 14 天没动的可重建依赖及构建产物。通知成功至少 24 小时后才可能永久删除，可提前取消。CLI 和网页不启动调度器。详见 [v0.3.0 说明](docs/releases/v0.3.0.md)。

## 安全

<img src="docs/images/confirm.png" width="560" alt="确认清理：分别列出会直接删除、移到回收站和移除的工作区">

- **先检查，再确认。** 清理前重新检查每一项。扫描后有改动、正被程序使用，或者检查不出结果的，都会跳过。
- **这些不会删：** Git 跟踪的文件、嵌套的仓库、含密钥或 `.env` 的构建目录、系统目录、同步盘，以及你设为永不清理的项目。
- **工作区要全部满足条件才能勾选：** 没有未提交的改动，提交已推送或符合[本地合并判定](docs/subsystems/worktrees.md)，没有锁定，也没有被忽略的私有文件。
- **不碰 Agent 的配置和登录凭证。**
- **上次结果只供查看。** 网页和桌面版将含本机路径的 `last-scan.json` 保存在本地缓存目录。命令行扫描、清理都重新读取磁盘。
- **不上传任何数据。** 扫描全在本机完成，只有 `ajk update` 会联网。

依赖和构建产物会**直接删除，不能撤销**。日志和会话进回收站；在 Windows 上需要从回收站手动还原。

## 已知局限

- 桌面应用目前只提供 macOS 版。Windows 和 Linux 的桌面版能编译，还没有在真机上验证。
- 识别“谁留下的”，依据是文件所在的工作区和 Agent 的本机记录，不一定都能判断出来。
- 默认范围是常见的代码目录和 Agent 工作过的项目。其他位置用 `ajk roots add` 或在设置里添加。

## 文档

- 扫描：[扫描规则](docs/subsystems/scan.md)、[归因依据](docs/subsystems/agents.md)、[Agent 写的文件](docs/subsystems/agent-files.md)
- 清理：[清理与历史](docs/subsystems/clean.md)、[安全分层](docs/subsystems/safety.md)、[工作树](docs/subsystems/worktrees.md)、[会话和日志](docs/subsystems/records.md)、[工具缓存](docs/subsystems/tool-caches.md)、[撤销](docs/subsystems/undo.md)
- 界面：[桌面端与界面](docs/subsystems/desktop.md)、[网页入口](docs/subsystems/web-shell.md)、[JSON 接口](docs/subsystems/web-api.md)、[定期提醒](docs/subsystems/reminder.md)
- 项目：[功能路线图](docs/roadmap.md)、[代码规范](docs/code-standards.md)、[发布与签名验证](docs/subsystems/release.md)

## 开发

需要 Go 1.26 或更高版本。

```sh
make test      # Go 测试
make test-ui   # 界面测试，需要 Node.js
make cli       # 命令行版，得到 ./ajk
make app       # macOS 桌面应用，得到 bin/AJK.app
```

## 许可证

[MIT](LICENSE)
