# 清理安全层与回收站

会话和日志只显示占用，草稿不作为清理项。扫描结果中的默认选择只用于估算。调用方仍需处理白名单、用户确认和历史记录。

## 从扫描到执行

1. 扫描统计大小时，`internal/safety/check` 从目录取得设备号、文件编号和修改时间。Windows 使用卷序列号和文件索引。指纹不进入 JSON，调用方必须使用本次扫描的内存对象，不能信任外部传入的路径、类型、大小或删除方式。
2. 统计大小时同时检查嵌套 Git 仓库、同步目录和敏感文件名。build 和 test-output 在任意深度检查密钥、凭据与环境文件。build 至少检查最外层的数据库，macOS 检查所有层。dependency 在所有平台都检查最外层密钥、环境文件和数据库，macOS 还按下文检查子目录。最外层检查只认普通文件，不跟随链接。仅按常见文件名判断，可能漏掉用户文件。
   数据库按 .db、.sqlite、.sqlite3、.db3 及各自的 -wal、-shm、-journal 旁文件匹配，忽略大小写。构建根目录的固定例外是 [SwiftPM 构建数据库](https://github.com/swiftlang/swift-package-manager/blob/main/Sources/Build/BuildOperation.swift) `.build/build.db` 和它的旁文件。其他目录的同名文件仍受保护。macOS 的 test-output 在任意深度检查数据库，不享受 SwiftPM 例外。工具缓存有独立规则。
   命中即保护整项。移动前和改名暂存后复查最外层，暂存后命中会尝试无覆盖恢复原名。恢复受阻的暂存目录再次扫描时按原目录名判断。自动清理与 `clean --safe` 也遵守此规则。
3. 调用方用真实家目录和全部可信扫描根、Agent 登记根构造 `safety.Policy`。即使外层目录已覆盖某个根，也要传入该根以保护它本身。Validate 要求绝对且已规范化的路径，拒绝 NUL、路径回退、系统根、家目录及其上级、用户常用目录本身和同步盘。家目录下的 Library、AppData、.ssh、.gnupg、.aws、.config 连同子树均受保护。解析链接后再次校验，目标必须严格位于允许范围内，不能是链接、根本身或包含其他根的目录。
4. 一批候选项共用一个 `NewInspector(ctx, policy)`，对每项调用 Inspect。它复用扫描的内容检查，核对指纹和路径。从实际工作区向上寻找最近的 .git，使用字面路径执行 `git ls-files -z`，避免误用主仓库索引。存在跟踪文件、查询失败或超过 3 秒均阻止操作。非仓库跳过 Git 检查。
5. macOS 每批调用一次当前用户的 `lsof -nP -u UID -Fpn0`，Linux 读取同一用户的 /proc 进程 cwd 与 fd。按路径分量建立祖先集合，限时 5 秒，无法确认时保护。Linux 进程退出或描述符关闭时跳过消失的条目。若同 UID 进程因权限不足无法检查，Inspector 和执行结果会报告数量。仅对可重建产物的永久清理，在不可读比例不超过一半时允许继续，避免少数受限进程阻塞所有项目，代价是可能漏掉占用而需要重新构建。回收站操作仍要求完整检查。无法读取 /proc、启用 hidepid、看不到其他进程、不可读比例超过一半、超时或其他错误均阻止操作。快照不能捕获之后新打开的文件或其他用户的占用。Windows 不做预查，重命名若因共享冲突失败则停止。允许共享删除的句柄不一定阻止重命名。
6. `Policy.Delete` 重走目录树检查内容和设备边界，重新获取占用快照、复核 Git、路径和指纹。仅可重建的依赖、构建和测试产物允许永久清理。先通过打开的父目录句柄在同一目录改名为 `.<原名>.ajk-deleting-<随机串>`，再核对指纹，最后只对暂存名执行 RemoveAll。失败后检查返回值的 stagingPath 和 error，不自动重试或覆盖原路径。成功的 bytes 为扫描统计值，部分失败按 0 记，不承诺等于实际释放空间。

校验和文件系统操作之间仍有竞态窗口。目录 mtime 不能证明每个后代文件内容都没变化，同设备绑定挂载也不一定能识别。不要在有对抗性并发写入的工作区中执行清理。

### macOS 夹带文件保护

扫描、删除前和改名暂存后，AJK 都按原目录名重新检查。中断后留下的暂存目录也一样。发现可疑文件就保留整项，连同准备移除的外层工作树一起保护。手动选择和指定 ID 也会被拦住。遇到这种情况，请先把需要的文件备份到不会清理的位置，核对副本，再移出原文件并重新扫描。不要靠改名或改时间绕过检查。

**先看文件从哪来。**

- **Python 虚拟环境**会核对 [安装清单 RECORD](https://packaging.python.org/en/latest/specifications/recording-installed-packages/) 中的路径和可用的大小，包括没有扩展名的文件。环境骨架、解释器、常规激活脚本、访达元数据、普通 `.pyc` 和可核实的运行时文件单独处理。例如带有 uv 或 virtualenv 标记的环境可以有 `_virtualenv.pth` 和 `_virtualenv.py`，Jupyter 内核目录中的配置标明 `ipykernel_launcher` 时可以有配套的标准图标。清单外的个人文件会保护整项。`.tox`、`.nox` 的子环境有 `pyvenv.cfg` 时，其 bin、lib、lib64 也做这项检查。
- 清单缺失、自身未列入、格式错误、越出环境或超过读取上限时保留整项。每份清单最多 8 MiB、不到 20 万行，合计最多 64 MiB。清单核对无法识别同路径、同大小的内容替换。`.env` 不能凭清单放行。只检查 `bin/activate` 中额外导出的密钥、口令等赋值，最多读取 512 KiB，不展示或保存内容。其他 shell 的激活脚本只按位置和名称辨认。
- [可编辑安装](https://packaging.python.org/en/latest/specifications/direct-url-data-structure/) 检查 direct_url.json 的本地 URL，检查 .pth 的源码路径或与同一清单配套的 setuptools 加载器。旧式 .egg-link 按标记所在目录解析，配套的 easy-install.pth 只接受与已核实链接一致的纯路径。仅解析路径和目录元数据判断位置，不遍历、登记或显示源码目录，不执行加载器。逐级比较源码目录祖先和待清目录的文件系统身份，避免 Unicode、大小写、软链接和系统卷别名绕过。源码在清理目录内、链接无法解析或位置不明时保护整个清理项。清单确认了配套加载器和 .pth 时，允许相同模块在对应 __pycache__ 目录中新生成的 CPython 字节码。tox、nox 以整个待清目录为边界。Poetry 的绝对清单路径仅接受当前环境内部的规范路径，暂存后按原目录名复核。仍拒绝清单外的脚本，无法从元数据识别伪造的加载器或被篡改的清单。
- **Node 依赖**按实际安装位置找到所属的 `package.json`，包括作用域包、嵌套包以及 pnpm、Bun、Yarn 和 Deno 的存储目录。包名和版本都要有值，别名安装允许目录名与包名不同。依赖根层只认包管理器和访达的固定文件。没有有效清单的普通文件夹、认不出的 `.bin` 启动脚本也会触发保护。pnpm 跨子包的启动器要能从脚本中核对执行路径和末尾记录的目标，检查时不运行脚本。
- 同包文件可能隔几分钟才装完。文件的创建时间比包清单晚 **超过 3 分钟** 时，AJK 会把它视为后来添加的文件，包括源码、笔记和数据。只改修改时间不会触发这条规则。带 `binding.gyp` 的包中，build 下的普通编译文件可以晚生成。另识别 Prisma、Vite、Astro 等工具的目录，以及带安装完成标记的 [Playwright 本地浏览器](https://github.com/microsoft/playwright/blob/main/packages/playwright-core/src/server/registry/index.ts)。
- 包根的普通 `.env` 仍要求包名吻合，创建和修改时间与清单的对应时间差都不超过 **1 秒**。有 `files` 字段时还得明确列出它，不能有排除项。深层 `.env` 会触发保护。常见的包内样例、模板和 `credentials.h` 等源文件可以随包清理。登录资料和浏览器数据另查，设计工具的 token 表还要核实文件位置和 JSON 结构。
- **构建目录**里，`__pycache__` 应放字节码。对于 .NET 项目，bin 内的文件要逐项符合编译清单。Cargo 项目只在 `target/debug`、`target/release` 的固定布局里检查异常位置，例如可执行文件旁的笔记或自建数据目录。允许常见的编译子目录、调试符号和打包目录。文档、基准测试、跨平台构建等可以使用其他目录。普通源码或脚本的后缀本身通常不会触发保护。coverage 仍保留原有的部分源码检查，例如 `.py` 和 `.go`，网页报告里的 JavaScript 可以清理。

**还会检查哪些文件。** 按常见名称和格式尽量识别数据库和旁文件、数据库备份（如 `app.db.bak`、`app.db-20261201`）、登录资料、密钥、环境文件、录音录像、照片、办公文档、数据表和压缩包。工具生成的固定文件有例外，例如 SwiftPM 的 build.db、[mypy 缓存数据库](https://github.com/python/mypy/blob/master/misc/convert-cache.py)、[Next 图片缓存](https://github.com/vercel/next.js/blob/canary/packages/next/src/server/image-optimizer.ts)、带散列名的前端资源、JaCoCo 报告、覆盖率图标、Playwright 失败截图和 Allure 的编号附件。

[Playwright 默认运行](https://github.com/microsoft/playwright/blob/main/packages/playwright/src/runner/tasks.ts)会先清空输出目录，保留输出的运行模式可能例外。`test-results` 和 `node_modules/.cache` 按临时目录处理。仍查数据库、登录资料、密钥、影音、照片和办公文档。普通脚本、笔记、网页报告、日志、JSON、CSV 和压缩包不会单凭格式得到保护。含登录状态的 JSON、认证目录仍会拦住。

**项目里还有一份时。** 对能核对副本的文件，AJK 会在项目中找同样大小的普通文件，逐字节比较并复查身份和时间，不记录内容。跳过其他可清目录、暂存目录、隐藏子目录、链接、同步目录、占位文件和其他仓库。要移除的工作树内的文件不能证明副本会留下。最多检查 512 个候选、10 万个目录条目。比对双方合计最多读 2 GiB，单个文件最多 1 GiB。第一块就不同，只扣实际读到的字节。找不到可靠副本时保留整项。无效的安装清单、可编辑源码风险和不安全的激活脚本不能用副本解除限制。

**仍可能漏掉的情况。** 整个项目被复制、同步或恢复时间后，文件之间的先后顺序可能消失。安装后很快放入、同名覆盖、手写完整的包、藏在工具缓存或生成目录中的源码，都可能被当成可重建文件。工具输出被换成同名文件、伪造清单、任意改名也可能骗过检查。AJK 不打开压缩包查里面的内容。请把需要保留的东西放在依赖和产物目录外。

## 回收站

`internal/trash.Move` 只负责搬移已获授权的对象。Unix 使用随机名称，同卷改名，跨设备错误直接返回，绝不复制后删除。

- macOS 优先使用 `~/.Trash`，其他卷使用卷根的 `.Trashes/<uid>`。不调用 Finder 或 AppleScript，避免触发自动化权限弹窗。Finder 没有“放回原处”信息，原路径和实际位置需由后续历史与 undo 功能关联。
- Linux 按 [freedesktop 回收站规范](https://specifications.freedesktop.org/trash/latest/) 使用 `$XDG_DATA_HOME/Trash`，默认在 `~/.local/share` 下。其他挂载点使用 `.Trash-<uid>`。先在 info 中发布带 URL 编码路径和本地删除时间的 .trashinfo，再移到 files。其他卷记录相对挂载根的路径。
- Windows 使用 [SHFileOperationW](https://learn.microsoft.com/en-us/windows/win32/api/shellapi/nf-shellapi-shfileoperationw) 和 [FOF_ALLOWUNDO](https://learn.microsoft.com/en-us/windows/win32/api/shellapi/ns-shellapi-shfileopstructw)，仅接受本地固定盘的常规长度路径。使用双 NUL 终止，检查返回码和中止标志。成功只返回 recycle-bin 标记，无法定位具体条目。系统策略和容量会影响能否还原，不能把这个标记当作可恢复的证明。路径过长、回收站停用或容量不足时会先拒绝，见 [Windows](windows.md#回收站)。

## 验证

在仓库根目录运行以下命令。文件操作只使用临时 HOME、USERPROFILE 和 XDG_DATA_HOME。Windows 的真实 Shell 测试仅在 GitHub Actions 内运行，操作临时文件。

```sh
make test
go test -race ./...
go test ./internal/safety -fuzz=FuzzValidate -fuzztime=5s
go test -v ./internal/safety ./internal/trash
```

macOS 的竞态检测测试二进制给真实 lsof 和快照解析共 15 秒，避免多个测试包并发时过早超时。普通测试和应用（含以 -race 构建的应用）仍为 5 秒。超时或取消后仍判为占用状态未知并拒绝清理。

危险路径语料位于 `internal/safety/testdata/dangerous_paths.txt`，只用于拒绝测试。跨设备失败由测试注入，不对真实外接盘操作。

## 旧列表的信任边界

macOS 上，缓存路径仅帮助排除无关子树，不会成为扫描根。按当前设置重新发现项，核对 ID、路径和类型，用新根、新指纹、新大小与保护结论生成计划。旧工作区的 HEAD 或分支变化会阻止移除。旧的“包含仅报告文件”只会增加保护。近期会话单独分配归因读取预算，同时按原有上限复核历史会话，避免依赖可被改写的快照时间。受限于会话格式和读取上限，仍无法确认所有文件的来源。

核对不能替代执行前的安全检查。只有核对完成且扫描编号和配置范围仍匹配时才能发布计划。取消、断开或被取代的请求不会授权执行。

## 停止占用程序

macOS 扫描复用同一次 lsof 的路径和进程号，按目录边界匹配。启动时间、用户和亲子关系来自内核。只取可执行文件名、应用名或脚本的文件名，不保存命令行。无法判断身份时拒绝停止。系统程序、AJK 和它的祖先及子进程、终端和 shell、编辑器、Agent 本体均受保护。按确切名字识别，改名或未登记的程序可能无法正确分类。沿父进程链到 1，没有应用、Agent、编辑器或终端的后台程序标为孤立。带控制终端的 shell 和包含这类 shell 或 Agent 的宿主均不可停。来源显示跳过 shell。解释器只展示脚本文件名、Python 模块名或 Java 主类名。

只有显式停止请求会发信号。先重新扫描核对整项，再按父进程优先的顺序逐个确认路径、用户和启动时间。桌面版对顶层应用请求正常退出，无法取得原生应用对象时使用 SIGTERM。普通退出先等待上层占用者退出，才向仍占用的下级发 SIGTERM，总共等待 10 秒。纯 Go 网页使用 SIGTERM。强制停止用 SIGKILL，可能丢失未保存的内容。系统查询和发信号是分开的操作，无法完全消除最后一刻进程变化的竞争。

停止不删除文件，也不会自动勾选。释放后重新检查 Git、敏感文件和白名单等条件。清理、自动清理和提醒都不会主动停止进程。

在 Mac 上先用 `CGO_ENABLED=0 go build -tags nogui -o /tmp/ajk-check .` 构建，再运行 `python3 scripts/test-holders.py /tmp/ajk-check`。脚本只在临时 HOME 建项目和启动测试进程，检查正常退出、强制停止的前提、退出时新写入的密钥和独立的清理流程。

macOS 忽略 /System/ 下系统进程以编号文件描述符只读打开的目录。Spotlight 索引进程只读打开的普通文件同样忽略。工作目录、可写打开和身份不明的进程仍按占用处理。

## macOS 的 Cursor 桌面临时文件

只处理当前用户固定的 `~/Library/Application Support/Cursor/blob_storage`。另两款桌面应用 Claude 和 Codex 的同名位置只显示。Cookie、IndexedDB、会话库和其他持久存储不在此范围。

[Chromium 的初始化代码](https://github.com/chromium/chromium/blob/150.0.7871.46/content/browser/blob_storage/chrome_blob_storage_context.cc#L105-L146)为当前进程生成小写 UUID v4 工作目录。非隐身且 I/O 就绪时异步[删除其他旧目录](https://github.com/chromium/chromium/blob/150.0.7871.46/content/browser/blob_storage/chrome_blob_storage_context.cc#L49-L64)。重开 Cursor 通常也会清掉上次留下的临时文件。这个任务可能未执行完。

这里的临时分页索引在进程内。上下文持有[按 UUID 索引的内存表](https://github.com/chromium/chromium/blob/150.0.7871.46/storage/browser/blob/blob_storage_registry.h#L52-L58)，[引用归零即移除条目](https://github.com/chromium/chromium/blob/150.0.7871.46/storage/browser/blob/blob_storage_context.cc#L394-L412)。分页使用[十进制编号](https://github.com/chromium/chromium/blob/150.0.7871.46/storage/browser/blob/blob_memory_controller.cc#L1059-L1065)，文件引用带[最终释放时删除](https://github.com/chromium/chromium/blob/150.0.7871.46/storage/browser/blob/blob_memory_controller.cc#L936-L955)标志。退出后下次初始化使用新目录，没有从旧分页文件恢复索引的步骤。该结论只适用于这个临时目录。

按 [Cursor 的应用标识](https://forum.cursor.com/t/cursor-bundle-identifier/779/)核对 Cursor.app。读取 [Electron 框架的 CFBundleVersion](https://github.com/electron/electron/blob/v43.0.0/shell/common/resources/mac/Info.plist)及[构建时替换的版本值](https://github.com/electron/electron/blob/v43.0.0/BUILD.gn#L1190-L1195)，要求正式三段式数字版本。应用缺失、身份冲突、框架无法核实或主版本超出下表时只显示。抽查的是上游发布源码，不能证明每份下游二进制没有私有改动。

| Electron 发布标签与依赖锁定 | Chromium 旧目录清理 | 分页器 |
| --- | --- | --- |
| [40.0.0](https://github.com/electron/electron/blob/v40.0.0/DEPS) | [144.0.7559.60](https://github.com/chromium/chromium/blob/144.0.7559.60/content/browser/blob_storage/chrome_blob_storage_context.cc#L115-L138) | [编号](https://github.com/chromium/chromium/blob/144.0.7559.60/storage/browser/blob/blob_memory_controller.cc#L1012) |
| [41.0.0](https://github.com/electron/electron/blob/v41.0.0/DEPS) | [146.0.7680.65](https://github.com/chromium/chromium/blob/146.0.7680.65/content/browser/blob_storage/chrome_blob_storage_context.cc#L115-L138) | [编号](https://github.com/chromium/chromium/blob/146.0.7680.65/storage/browser/blob/blob_memory_controller.cc#L1010) |
| [42.0.0](https://github.com/electron/electron/blob/v42.0.0/DEPS) | [148.0.7778.96](https://github.com/chromium/chromium/blob/148.0.7778.96/content/browser/blob_storage/chrome_blob_storage_context.cc#L115-L138) | [编号](https://github.com/chromium/chromium/blob/148.0.7778.96/storage/browser/blob/blob_memory_controller.cc#L1013) |
| [43.0.0](https://github.com/electron/electron/blob/v43.0.0/DEPS) | [150.0.7871.46](https://github.com/chromium/chromium/blob/150.0.7871.46/content/browser/blob_storage/chrome_blob_storage_context.cc#L115-L138) | [编号](https://github.com/chromium/chromium/blob/150.0.7871.46/storage/browser/blob/blob_memory_controller.cc#L1061) |

扩大范围时从新主版本 DEPS 获取 Chromium 标签，重新检查初始化、进程内索引、引用释放、分页文件命名、Electron 补丁和框架版本字段。同步更新主版本边界与测试，保留下一主版本拒绝样本。

只有核实过的缓存走手动直接删除，不默认选择，不进入安全清理、自动预告或自动执行。仅接受一层 UUID v4 目录及其直接子级的十进制普通文件。出现额外文件（包括 .DS_Store）、链接、跨设备、不可读或空目录无可确认文件时阻止操作。记录相对名称、设备、文件身份、大小和修改时间的摘要，不读内容。主进程和 Helper 必须全部退出，占用检查完整且没有占用。确认、删除前和原子暂存后复核。不再匹配时中止并尝试无覆盖恢复。未能恢复的暂存目录不会被当成下一轮的临时文件。恢复的历史快照只供查看，必须重新扫描。
