# Windows

Windows 的扫描路径、目录联接、会话读取和补充规则都在 `internal/scan` 的 `*_windows.go` 中。共用代码只在 `platform.go` 声明的接入点调用它们，其他系统上接入点为空，走原来的逻辑。

## 扫描哪里

macOS 通常只有一个盘，默认在主目录下找 code、dev、Projects 等目录。Windows 的项目可能在任何一个盘，因此按以下顺序决定默认范围：

1. Agent 会话记录中的工作目录，以及 Agent 在它之外写过文件的目录，不限盘符。
2. 用户用 `ajk roots add` 或在设置里添加的目录。
3. 前两项都没有可用目录时，才尝试主目录下的常用目录。

`~/.codex/worktrees` 等 Agent 工作区和 T3 草稿目录仍按[路径归因](agents.md)加入。`--root` 扫描指定目录，加上在该目录内启动的会话写过文件的项目外目录，在项目里可以写 `--root .`。`--no-agent-roots` 不读会话，与 `--root` 同用时只扫描指定目录。`ajk clean`、网页和自动清理使用相同的范围。设置页仍会列出主目录下存在的常用目录，即使这次没有扫描它们。

- 会话除共用的发现方式外，还读取 Codex 的 `.jsonl.zst` 和 `archived_sessions`，每个会话最多查看前 64 行、1 MiB。每个 Agent 限时 3 秒，未读完时给出提示。
- 除 Claude Code 和 Codex 外，还认其他 24 个 Agent 的会话，与 macOS 相同，位置和出处见[Windows 项目来源](agents.md#windows-项目来源)。同一项目用过多个 Agent 时全部列出。
- 会话中的目录已删除、盘符不存在或没有插入介质时直接跳过。网络路径和映射的网络盘不从会话加入，避免离线时长时间等待，需要时手动添加。
- 每个盘的根目录、Windows、Program Files、Program Files (x86)、ProgramData、Users、回收站和 System Volume Information 都会拒绝，主目录的私密目录同样拒绝。`D:\dev`、`D:\tmp`、`D:\bin` 是普通目录。

## 项目外的目录

项目在 J 盘，Agent 可能把工具、源码和编译结果放到 D 盘，这些目录只出现在会话内容里。扫描从会话读取按完整路径写入或修改的文件，包括 Codex 在脚本和命令里调用的补丁，以及 Claude 的 Write、Edit、MultiEdit 和 NotebookEdit。再由文件所在目录决定扫描哪里：

- 从该目录向上，取创建时间不早于本项目第一个会话、也不晚于写入它的会话结束的最上层目录。Codex 压缩旧会话时会把文件时间改回会话开始，因此以会话最后一行的时间为准。编译结果通常在源码旁边，只扫源码目录会漏掉。目录整体复制到别处后创建时间会变晚，不按此规则向上取。
- 早已存在的目录只取它本身，在 Git 仓库内时取仓库根目录。主目录下早已存在的一级目录不取，例如桌面和下载。
- 目录已经删除时，只接受上级中在项目期间新建的目录。
- 路径中有以点开头的目录时，取它的上级。属于另一个 Agent 项目的目录归那个项目。系统目录、主目录和 AppData 仍按上面的规则拒绝。

识别、保护和默认勾选的规则与项目内相同。项目外目录的闲置时间同时参考这个项目最近的会话，项目还在使用时不默认勾选。项目目录已删除时，项目外的目录仍会扫描。

只用命令生成、从未直接写入文件的目录无法发现，例如用环境变量指定的缓存位置。NuGet 等工具的全局缓存也不在此列。

读过的会话记在[记录表](agent-files.md)里，没有变化的不再读取。目录是否存在、里面有什么，每次扫描都重新查看磁盘。

## 项目归组

在 Git 仓库内的内容归到仓库，与其他系统相同。不在仓库内时，归到上级中最近的 Agent 工作目录或项目外目录，找不到时才以产物的上级目录为项目。`--root` 指向项目的一部分时，归到指定的目录。使用 `--no-agent-roots` 时不知道 Agent 在哪里工作过，仍以产物的上级目录为项目。

闲置时间按归组后的整个项目计算，并计入该项目的会话。项目里任何一处最近 7 天有改动，或者最近 7 天用过 Agent，其中的产物都不默认勾选。

## 目录联接

扫描根、主目录和白名单可以是目录联接（junction），也可以位于联接之下。先换成真实路径再检查，结果只显示真实路径。没有盘符的目标不扫描。根以下的联接不进入。会话记录的目录也换成真实路径，大小写不同或经联接打开的会话归到同一项目。`ajk protect add` 对联接之下的路径会报错，请改用真实路径。

## 补充规则

共用规则认不出时才使用。

| 目录 | 证据 | 默认勾选 |
| --- | --- | --- |
| `__pycache__` | 只含 .pyc 普通文件 | 每个都能在上级目录找到同名 .py 或 .pyw 时 |
| `venv`、`env` | 目录内有 pyvenv.cfg | 与 `.venv` 相同 |
| `build`、`.gradle` | 同级有 build.gradle.kts，`.gradle` 还接受 settings.gradle 和 settings.gradle.kts | 与 build.gradle 相同 |
| `build`、`out`、`cmake-build-*` | CMakeCache.txt 记录的源码目录仍存在，且不在该目录内。也接受只含这类目录的上级目录 | 否，参数需要重新填写 |
| `bin`、`obj`、`build`、`out` | MSBuild 留在 obj 里的 `*.FileListAbsolute.txt` 列出其中的文件，且项目文件仍存在。SDK 项目的 `bin`、`obj` 也接受共用规则的证据 | 仅限仓库内 |

CMake 和 .NET 的目录在 Git 仓库内时必须被忽略，否则不列出。

共用规则也会核对 `bin` 和 `build` 里有没有用户自己的文件，但它不认识 CMake 的目录，也不认识 .NET 的资源库、`.exe` 的 .pdb 和大小写不同的路径。Windows 通过 `platformOwnership` 用下面的规则代替它核对这些目录。同级有 package.json 或 build.gradle 的 `build`，以及所有 `dist`，仍由共用规则判断。

.NET 目录不在仓库中时没有忽略规则可以参考，因此只列出，不默认勾选，也不参与自动清理。除 `obj` 外逐个文件核对编译清单，同时接受清单内 `.deps.json` 引用的库，以及这些程序集的 .pdb 和 .xml。有一个文件对不上，或者找不到清单，就保护整个目录，因为手工放入的 DLL 和程序保存的结果无法重新编译出来。在仓库内被忽略的目录同样核对，不因为被忽略就放行。

不默认勾选的产物，恢复依据记为 `none`，`notice` 写明原因。界面在列表和确认窗口显示这个原因，没有 `notice` 的才按缺少依赖清单提示。删除前重新判断一次，扫描后新增的文件会让清理停止。先删 `obj` 会失去清单，之后同一项目的 `bin` 只显示为受保护。Unreal 的 Intermediate、.vcxproj 的输出和 `pip --target` 安装的目录暂不识别。

## 自己放入的文件

- `.venv`、`venv` 和 `env` 的顶层只能有创建虚拟环境和安装包时产生的名称。出现其他文件或文件夹时保护整个目录，因为有人把程序直接写在里面。
- 询问 Git 是否跟踪了产物里的文件时不分大小写。文件夹只改过大小写时，索引里仍是旧名字，按原样比较会漏掉。
- `iCloudDrive` 是 iCloud 在 Windows 上的文件夹名，按同步盘保护。

## 待清理目录里的联接

npm link、pnpm 和工作区会在 `node_modules` 里创建目录联接。永久删除只移除联接本身。移除工作区由 `git worktree remove` 完成，它会留下联接却报告成功，因此先去掉可重建目录里的联接。只调用不递归的删除，不会动联接指向的内容。`node_modules` 本身是联接时，工作区受保护。

## Git 设置

AJK 运行 Git 时不读系统和用户的配置，以免执行其中的命令。Git for Windows 恰好把两项必需的设置放在那里，因此每次单独传入：

- `core.longpaths=true` 总是传入。缺少它时 Git 看不到超过 260 个字符的路径，会漏掉工作区里用户自己的文件，移除工作区时也会删到一半停下。
- `core.autocrlf` 只在查看状态和移除工作区时传入，值取用户自己的 Git 在该目录下的结果，仓库里单独设置过的也算。缺少它时，没有改过的文件会因为换行不同被当成有改动。三秒内读不到就不传，这时最多是多保护一些。

## 多个盘

项目可能在任何一个盘，只看家目录所在的 C 盘没有意义。需要关心的盘是家目录所在的盘，加上有可清理项的盘。只有会话或 Agent 文件的盘不算。网络盘不读。

- 界面列出这些盘各自的剩余空间，清理后只写出明显变大的盘。表情按最紧张的盘决定。
- 空间不足的提醒按盘判断：这个盘紧张，并且盘上默认可清的内容至少 1 GB，才提醒。通知写明是哪个盘。三天内只有同一个盘的剩余空间又减半时才重复。

## 从上次的结果清理

与 macOS 相同，打开后不必等扫描结束就能请求清理，流程见[从旧列表生成计划](web-api.md)。Windows 上有两点不同：

- 不在 Git 仓库内的项目可能比产物的上级目录大得多，因此核对时查看整个项目，否则会漏掉别处最近的改动。
- 扫描在读会话、查找项目外目录时也能立即取消。取消后保留已经读过的会话记录，下次不必重读。

## 占用变化

记录和比较的方式与 macOS 相同，见[占用变化](web-api.md)。Windows 的扫描范围来自会话，会随会话增减变化，因此两次扫描在一个项目里看的目录不一致时，这个项目不参与比较：

- 会话过期或盘被拔掉后，项目不再出现在扫描里，不算减少。项目目录确实已被删除，且所在的盘还在时，才算减少。
- 同一项目新扫描到的目录不算增加，从下一次比较开始计入。
- 新项目以目录的创建时间判断。

历史页的曲线画的是每天扫描到的合计，没有做上述排除，会话过期时曲线仍会下降。

## 工具缓存

pip 报告的路径与磁盘上的大小写可能不同，例如 `pip\cache` 和 `pip\Cache`。比较时不分大小写，并确认是同一个目录，列表显示磁盘上的写法。

## 桌面版与发布

桌面版没有控制台，直接启动 git 会让 Windows 每次弹出一个窗口。[quiet](../../internal/quiet/quiet_windows.go) 让这些程序在后台运行，新增调用外部程序的地方也要经过它。

`scripts/package-windows.sh 版本 输出目录` 在任何系统上都能构建，得到 `AJK-windows.zip`、两种架构的命令行压缩包和 SHA256SUMS。图标、清单和版本信息来自 `packaging/windows/winres.json`。

Windows 使用单独的标签和[工作流](../../.github/workflows/release-windows.yml)，不影响 macOS 的发布：

- 标签写作 `windows-v0.4.0`，程序的版本是 `v0.4.0-windows`。发布说明必须先写好，放在 `docs/releases/标签.md`。
- 发布时不标记为最新版本。macOS 的应用内更新和安装脚本从最新版本下载，那里必须有它们的包。
- 发布前在 Windows 上启动一次打好的程序。清单用 cosign 签名，验证方法与[校验清单](release.md#校验清单)相同，证书身份换成 `release-windows.yml@refs/tags/标签`。

目前没有代码签名，也没有应用内更新。

## 验证

```sh
go test ./internal/scan -run 'TestWindows|Junction|TestFolders|TestWorkFolder|TestScanFollows|TestPacked|TestLoose'
go test ./internal/safety -run 'TestBuildOutput|TestWindows'
scripts/package-windows.sh v0.0.0-windows dist
go test ./internal/gui ./internal/reminder ./internal/trend ./internal/volume -run TestWindows
go test . -run 'TestLateAndPackedSessions|TestWindowsAgents'
go test ./internal/sqlite
```
