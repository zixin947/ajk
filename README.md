<div align="center">
  <img src="internal/gui/icons/app-256.png" width="112" alt="AJK 图标：长着尖耳朵的垃圾桶">
  <h1>AJK · Agent Junk Killer</h1>
  <p><b>Claude Code、Codex 写完代码就走了，留下的几十 GB 归 AJK 收拾。</b></p>
  <p>
    <a href="https://github.com/zixin947/ajk/releases/latest"><img src="https://img.shields.io/github/v/release/zixin947/ajk?label=%E6%9C%80%E6%96%B0%E7%89%88%E6%9C%AC&color=0d9488" alt="最新版本"></a>
    <img src="https://img.shields.io/badge/macOS-12%2B-1a211e" alt="macOS 12 及以上">
    <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-1a211e" alt="MIT 许可证"></a>
  </p>
  <p>简体中文 · <a href="README.en.md">English</a></p>
  <p><a href="#安装">安装</a> · <a href="#怎么用">怎么用</a> · <a href="#能找到什么">能找到什么</a> · <a href="#安全">安全</a> · <a href="#常见问题">常见问题</a></p>
</div>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/demo-clean-dark.webp">
  <img src="docs/images/demo-clean.webp" alt="点清理，核对清单，确认后碎片一块块飞进小狐狸，磁盘剩余从 31 GB 变成 45.6 GB">
</picture>

<p align="center"><sub>动图里的项目和大小都是示例数据。</sub></p>

用 Agent 写代码，一天能开好几个项目和工作区，每个都有自己的 `node_modules`、`target` 和 `.venv`。它们散在各处，很少有人回头清理。

AJK 把这些东西找出来，按项目列好，只勾选**放着没动、又能重新生成**的。你看一眼，确认，空间就回来了。

- **知道是谁留下的。** 认识 Claude Code、Codex、Cursor 等 26 种 Agent，对照它们的本机记录，标出谁在哪个项目里工作过。查得到记录的，还会写明这个文件夹是谁装的、谁构建的。
- **不打断你干活。** 7 天内有改动的项目不勾选，清理前还会告诉你哪些要重新安装，用什么命令。
- **不碰会话。** 聊天记录、日志、配置和登录凭证只看大小，从不清理。
- **宁可漏掉，不删错。** 被 Git 跟踪的、正在使用的、认出有密钥或数据库的，都会留下。
- **全在本机。** 不用注册账号，不上传数据。只在检查和下载新版，以及你点 star 时联网（用这台电脑上已登录 GitHub 的 `gh` 直接点），桌面版的每日检查可以关掉。

## 安装

支持 macOS 12 及以上（Intel 和 Apple 芯片通用），以及 64 位 Windows 10 和 11。

### Windows

从 [Windows 版发布页](https://github.com/zixin947/ajk/releases/tag/windows-v0.4.0)下载 `AJK-windows.zip`，解压后双击 `AJK.exe`，不用安装。程序没有代码签名，首次打开被拦下时点“更多信息 › 仍要运行”。命令行版和系统要求见发布页。

### macOS 桌面应用

1. 从[最新版本](https://github.com/zixin947/ajk/releases/latest)下载 `AJK-macos.zip`，解压后把 `AJK.app` 拖进“应用程序”。
2. 第一次打开会被 macOS 拦下，因为应用没有经过苹果公证。到“系统设置 › 隐私与安全性”，在页面下方点“仍要打开”。
3. Agent 在桌面、文稿或下载里工作过的话，首次扫描时 macOS 会询问能否访问。不允许的会被跳过。

以后有新版，窗口右上角会提示，点“更新”下载，再点“重新打开”就换好了。v0.3.0 还没有这个功能，要手动下载一次。

### macOS 命令行

```sh
curl -fsSL https://raw.githubusercontent.com/zixin947/ajk/main/scripts/install.sh | bash
```

安装到 `~/.local/bin/ajk`，下载后会核对 SHA256，以后用 `ajk update` 更新。如果提示找不到 `ajk`，把 `~/.local/bin` 加进 `PATH`。

### 让 Agent 自己来

在 Claude Code 里运行：

```
/plugin marketplace add zixin947/ajk
/plugin install ajk@ajk-tools
```

然后跟它说“用 ajk 看看哪些能清”。它会先扫描和预览，把清单给你看，你同意了才清理。Codex 的用法见[插件说明](docs/subsystems/plugins.md)。

## 怎么用

### 1. 打开就扫描

找到一个项目就显示一个，大小边算边长。以后再打开，会先显示上次的结果，不用等。

<img src="docs/images/demo-scan.webp" alt="第一次扫描：项目逐个出现，大小逐渐算出来">

### 2. 看清楚再决定

按项目、Agent 或类型分组，按大小或闲置时间排序。展开项目，能看到每一项多大、多久没动、怎么恢复，没勾选的也会写明原因。

<img src="docs/images/demo-browse.webp" alt="切换分组和排序，展开项目查看恢复命令和没有勾选的原因">

macOS 上，正被占用的文件夹会写明是哪个程序。不用它了，就点“停止占用…”，停下后再决定清不清。

<img src="docs/images/stop.png" width="560" alt="停止占用：写明是哪个程序、什么时候启动的，提醒先保存，停止后也不会自动删除">

### 3. 确认，清理

点“清理”会重新检查每一项。扫描后有变化的会取消勾选，最近还在改的项目会单独提醒。

<img src="docs/images/confirm.png" width="560" alt="确认清理：先提醒最近还在改的项目，再列出要删除的内容">

那只小狐狸的表情就是磁盘剩余空间：越满，眉头皱得越紧。磁盘快满、又有东西可清时，桌面版会发通知提醒你。在 macOS 上，某个 Agent 自己的数据一天里突然变大时也会提醒。

### 4. 看看谁涨得最多

历史页写着最近几天新增多少、清掉多少，哪些项目涨得最快。在 macOS 上，还会写出各 Agent 自己的数据涨了多少、主要是哪一类，这部分只显示，不会删。

<img src="docs/images/growth.png" alt="最近 7 天新增 11.4 GB，清掉 8.9 GB，下面列出涨得最多的项目">

### 也可以交给它定期做

自动清理默认关闭。开启后每 7 天检查一次，只考虑 14 天没动过的产物。它会先发通知列出清单，至少等 24 小时才动手，期间随时可以取消。

<img src="docs/images/auto-clean.png" width="560" alt="自动清理的设置和预告">

### 命令行

```sh
ajk scan                 # 扫描，只读取
ajk clean --dry-run      # 预览会清理什么
ajk clean                # 勾选，输入 yes 后清理
ajk history              # 查看清理记录
ajk undo                 # 恢复已移除的分支
ajk protect add PATH     # 永不清理这个项目或文件夹
ajk roots add PATH       # 增加扫描范围
ajk web                  # 在浏览器里用同样的界面
```

`scan`、`clean` 和 `history` 支持 `--json`。`ajk clean --safe --yes` 跳过确认，只清理符合条件的依赖、构建和测试产物。macOS 的界面和交互式 `ajk clean` 还会勾选可清理的开发工具缓存。自动清理、`--safe` 和未指定 ID 的 `--yes` 都会跳过这些缓存。

## 能找到什么

| 类型 | 例子 | 默认勾选 | 清理方式 |
| --- | --- | --- | --- |
| 依赖 | `node_modules`、`.venv` | 闲置超过 7 天，且有清单或锁文件 | 直接删除，按清单重装 |
| 构建产物 | `target`、`dist`、`.next`、`__pycache__` | 闲置超过 7 天，JS 项目的 `dist`、`build` 还要被 Git 忽略 | 直接删除，重新构建 |
| 测试产物 | 覆盖率报告、测试报告、`.pytest_cache` | 闲置超过 7 天 | 直接删除，重新测试 |
| 临时工作区 | Agent 建的 git worktree | 不勾选 | 用 `git worktree remove` 移除，保留分支和提交 |
| 本地旧分支 | Agent 建的、已合并、30 天没动 | 不勾选 | 只删本地分支，可以撤销 |
| 工具缓存 | npm、pnpm、Yarn、Bun、pip、Go，macOS 上还有 npx、uv | macOS 预选可自动恢复的缓存。发现项目直接链接到 Bun 缓存时需手选。uv 和 pnpm 只列占用，清完再算释放量 | 用各工具自己的命令清理 |
| Cargo 缓存和 Xcode 构建数据（macOS） | `~/.cargo` 里下载和解包的依赖，Xcode 的 DerivedData，每个项目一行 | 默认勾选可清理的项，最近 7 天用过或核实不了项目的 Xcode 数据不能勾选 | 直接删除，以后重新下载或生成 |
| Homebrew 下载件（macOS） | 标准 downloads 中以 64 位十六进制和 `--` 开头的下载件及直连链接 | 通过检查时预选，仍在下载时跳过 | 保留已安装软件。需要时会重新下载，已下架的旧包可能取不回来 |
| 只看大小的工具缓存（macOS） | Gradle、Playwright 浏览器 | 不能勾选 | 只显示占用 |
| Agent 的旧版本和缓存（macOS） | Claude Code、Codex、Cursor 的旧版程序和桌面版网页缓存，OpenCode 自己下载的依赖。Cursor 的旧版程序只显示占用，不清理 | 可核实且未使用的旧版本和可重建缓存预选，Cursor 图片临时文件只手选 | 直接删除，正在用的和前一个版本会留着 |
| Agent 自己的数据 | 会话和日志，macOS 上还有文件快照、数据库、虚拟机 | 不能勾选 | 只显示占用 |
| 本地模型（macOS） | Ollama 和 LM Studio 标准目录 | 不能勾选 | 只看大小，同一文件的硬链接只算一次 |
| Agent 写的文件 | 没有纳入 Git 的脚本和测试文件 | 不能勾选 | 只列出 |

“闲置”要求整个项目和这一项都没动过。完整规则见[扫描规则](docs/subsystems/scan.md)。

认识的 26 种 Agent：Claude Code、Codex、Cursor、T3 Code、Orca、Antigravity、OpenCode、Copilot CLI、Droid、Devin、Cline、Kimi Code、Qoder、Grok Build、Kiro、Gemini CLI、DeepSeek Harness、Hermes、Pi、oh-my-pi、OpenClaw、ZCode、WorkBuddy、MiniMax Code、Step Code、CatPaw。在 macOS 上，Kiro 和 Gemini CLI 只能看到会话占多大，看不出在哪个项目里工作过。

别的 Agent 留下的依赖和产物同样能找到，只是不会标出是谁。macOS 上没有 Agent 记录的项目也会列出来。只有项目文件、Git 活动和产物都至少 30 天没动，才在界面和交互式清理中预选。项目根目录还要有至少一个普通文件的状态变更时间已满 30 天。根目录没有普通文件时，改看待清目录本身，创建和上次状态变更都要早于 30 天前。刚复制、刚解压、时间不明或正在用的项目不预选。即使服务从别处启动，只要命令行里有项目路径也会保留。确认后才启动服务或改动源码，轮到这一项时会跳过。

在 macOS 上，界面和交互式命令行预选产物和依赖时，目录和只有一个硬链接的普通文件按修改时间与状态变更时间中较晚的一个算。多个硬链接的普通文件只看修改时间。若目录时间与同层普通文件 `.DS_Store` 或 `.localized` 的创建、修改或状态变更时间相差不超过 3 秒，就改看其他直接条目的最新状态变更时间，包括子目录。移入旧文件、改权限或加标签都可能取消预选。确认后即使只有访达写入，目录发生变化也会跳过，请重新扫描。自动清理、低磁盘提醒、`--safe` 和 `--yes` 仍按原时间判断。

在 macOS 上，点缓存行的「每次先不勾」就能一直保留这个工具的缓存。仍可手动选，也能在设置里恢复默认勾选。正在编译或安装的缓存仍计入首页，确认时如果还在忙，会列明跳过的项和少腾的空间。清理后可能要重新下载或编译，离线时可能编不了。

按项目名或路径搜索会话，点占用增长里的「查看位置」可看这类文件里目前最大的三份。清理后打开历史，可逐项核对预计值、清理后估算值和跳过原因。详见[这次的 macOS 变化](docs/releases/interactive-macos.md)。

## 安全

依赖、构建产物、测试产物，还有 Agent 的旧版本和缓存、Cargo 缓存、Xcode 构建数据，都会**直接删除，不能撤销**，所以 AJK 在动手前查得很严。

- **每一项都再查一次。** 扫描后有改动、正被程序使用，或者检查不出结果的，都会跳过。
- **AJK 会保留** Git 跟踪的文件、嵌套仓库、Electron 打包图标和签名配置、系统目录、同步盘和你设为永不清理的项目。
- **工作区要全部满足条件才能勾选：** 没有未提交的改动，提交已推送或[确认已合并](docs/subsystems/worktrees.md)，没有锁定，也没有被忽略的私有文件。在 macOS 上，Claude Code 退出后留下的锁除外：确认后 AJK 会先解锁，再移除。
- **都有记录。** 删了什么、多大、在哪、怎么恢复，历史里都能查到。

在 macOS 上，AJK 会检查依赖、构建和测试目录里的数据库、登录资料、密钥和 `.env`、录音录像、办公文档、PDF 和电子表格。发现可能属于你的文件，又找不到清理后会留下的相同副本时，AJK 会保留整个目录。散放在 `node_modules` 或虚拟环境最外层的常见脚本和笔记也会触发保护。

npm 缓存中 `_cacache/tmp/git-cloneXXXXXX` 这类安装残留会随缓存清掉，包括不完整的 Git 克隆。请勿在这里保存工作。

AJK 在同一 Git 仓库内查找副本，包括仓库根目录下 `vendor` 中的原件。只含公开证书的 PEM 文件可以随产物和依赖清理。构建产物中的 `.pem` 文件和依赖目录最外层的 `.pem` 文件仍需交互确认。

构建目录里的 `.app/Contents/` 有 `Info.plist` 文件或 `MacOS` 目录时，内含的文档、音频和视频会随应用包清理。数据库、登录资料、密钥、表格和相机原名照片仍会检查。请勿把个人文件存进应用包。

在 `node_modules` 里，AJK 会比较证书、密钥、`token.json` 等文件和所属包有效清单 `package.json` 的创建时间。两者相差不超过 3 分钟时，通常视为包自带的文件。pnpm 升级时会复用旧文件，因此 `.pnpm` 有效包里的证书和密钥可以比清单更早。移进去的旧密钥、安装时放进去或原地替换的个人密钥和登录资料也可能一起清掉，请另存到依赖目录外。个人资料目录和 `.env` 另行检查。

**构建目录、测试产物和覆盖率报告里的普通图片和 CSV 会随目录删除。** 已识别的应用包内仍会检查 CSV。 AJK 仍会检查 HEIC、相机原片和看起来像相机照片或系统截屏的文件，如 `IMG_1234.jpg` 和 `截屏2026-05-10.png`。常见副本名如 `IMG_1234 拷贝.jpg` 仍会检查。带散列或尺寸后缀的图片，如 `IMG_1234-800w.jpg`，按产物处理。依赖目录里的图片和 CSV 另按包的来源检查。

包里的普通脚本、笔记、日志、普通 JSON、网页和压缩包也可能被删。复制过的项目、刚装完就放入的文件和同名替换都可能让检查失效。其他系统对依赖中的敏感文件和构建数据库只检查最外层。清理前请核对清单，备份并移出需要的文件，再重新扫描。[查看具体规则和例外](docs/subsystems/safety.md#macos-夹带文件保护)。

## 常见问题

<details>
<summary><b>清理完还能接着开发吗？</b></summary>

能，但要先重新安装或构建。

- **依赖**按锁文件重装。只有清单、没有锁文件的，可能装到不同版本。恢复命令和该在哪个文件夹运行，列表和历史里都有写。
- **构建产物和工具缓存**需要重新构建或下载。离线工作前请先留着。
- **测试报告**可以重新生成，但不一定和当时一样，需要留档的请先保存。
- 检测到有程序正在项目里运行，或者打开着里面的文件，这个项目不会预选。

</details>

<details>
<summary><b>为什么显示的大小和实际腾出的不一样？</b></summary>

macOS 上多个文件可以共用同一份磁盘数据，pnpm 的依赖就常这样。AJK 优先估算删掉后真正能腾出的空间，展开项目能看到内容大小和估算值的差别。

</details>

<details>
<summary><b>有些项目没扫到怎么办？</b></summary>

默认会看 `~/code`、`~/Projects` 等常见目录，加上 Agent 工作过的项目。macOS 上还会看家目录下两层内的项目，以及 VS Code、Cursor、JetBrains 等编辑器最近打开过的项目。

桌面、文稿和下载默认不看，除非 Agent 在里面工作过。要一起看，在设置里打开。其他位置点列表下面的“添加文件夹…”，或者用 `ajk roots add`。

<img src="docs/images/origin.png" alt="展开的项目写明依赖是 Claude Code 安装的，列表下面可以添加没找到的文件夹">

</details>

<details>
<summary><b>不想让它碰某个项目？</b></summary>

在列表里点这一项右边的盾牌，或者运行 `ajk protect add PATH`。

</details>

<details>
<summary><b>为什么打开时会被 macOS 拦下？</b></summary>

苹果公证需要付费的开发者账号，目前没有办理。每个版本都附带 SHA256 清单和 Sigstore 签名，可以[自己验证](docs/subsystems/release.md)，也可以从源码构建。

</details>

<details>
<summary><b>支持 Windows 和 Linux 吗？</b></summary>

Windows 有[免安装版](https://github.com/zixin947/ajk/releases/tag/windows-v0.4.0)。Linux 暂时没有安装包，可以从源码构建，用 `ajk web` 打开界面。

</details>

## 文档

- 扫描：[扫描规则](docs/subsystems/scan.md)、[归因依据](docs/subsystems/agents.md)、[Agent 写的文件](docs/subsystems/agent-files.md)
- 清理：[清理与历史](docs/subsystems/clean.md)、[安全分层](docs/subsystems/safety.md)、[工作树](docs/subsystems/worktrees.md)、[会话和日志](docs/subsystems/records.md)、[工具缓存](docs/subsystems/tool-caches.md)、[撤销](docs/subsystems/undo.md)
- 界面：[桌面端与界面](docs/subsystems/desktop.md)、[网页入口](docs/subsystems/web-shell.md)、[JSON 接口](docs/subsystems/web-api.md)、[提醒与自动清理](docs/subsystems/reminder.md)、[应用内更新](docs/subsystems/update.md)
- 项目：[功能路线图](docs/roadmap.md)、[代码规范](docs/code-standards.md)、[发布与签名验证](docs/subsystems/release.md)

## 开发

需要 Go 1.26 或更高版本。

```sh
make test      # Go 测试
make test-ui   # 界面测试，需要 Node.js
make cli       # 命令行版，得到 ./ajk
make app       # macOS 桌面应用，得到 bin/AJK.app
```

误删、漏扫或者认错了，欢迎[提 issue](https://github.com/zixin947/ajk/issues)。误删的问题最优先处理。

## 许可证

[MIT](LICENSE)。用到的开源代码和 Agent 图标见[第三方素材](docs/third-party.md)。
