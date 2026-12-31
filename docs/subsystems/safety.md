# 清理安全层与回收站

会话和日志只显示占用，草稿不作为清理项。扫描结果中的默认选择只用于估算。调用方仍需处理白名单、用户确认和历史记录。

## 从扫描到执行

1. 扫描统计大小时，`internal/safety/check` 从目录取得设备号、文件编号和修改时间。Windows 使用卷序列号和文件索引。指纹不进入 JSON，调用方必须使用本次扫描的内存对象，不能信任外部传入的路径、类型、大小或删除方式。
2. 统计大小时同时检查嵌套 Git 仓库、同步目录和敏感文件名。build 和 test-output 在任意深度检查密钥、凭据与环境文件。build 至少检查最外层的数据库，macOS 检查所有层。dependency 在所有平台都检查最外层密钥、环境文件和数据库，macOS 还按下文检查子目录。最外层检查只认普通文件，不跟随链接。仅按常见文件名判断，可能漏掉用户文件。
   数据库按 .db、.sqlite、.sqlite3、.db3 及各自的 -wal、-shm、-journal 旁文件匹配，忽略大小写。构建根目录的固定例外是 [SwiftPM 构建数据库](https://github.com/swiftlang/swift-package-manager/blob/main/Sources/Build/BuildOperation.swift) `.build/build.db` 和它的旁文件。其他目录的同名文件仍受保护。macOS 的 test-output 在任意深度检查数据库，不享受 SwiftPM 例外。工具缓存有独立规则。
   命中即保护整项。移动前和改名暂存后复查最外层，暂存后命中会尝试无覆盖恢复原名。恢复受阻的暂存目录再次扫描时按原目录名判断。自动清理与 `clean --safe` 也遵守此规则。
3. 调用方用真实家目录和全部可信扫描根、Agent 登记根构造 `safety.Policy`。即使外层目录已覆盖某个根，也要传入该根以保护它本身。Validate 要求绝对且已规范化的路径，拒绝 NUL、路径回退、系统根、家目录及其上级、用户常用目录本身和同步盘。家目录下的 Library、AppData、.ssh、.gnupg、.aws、.config 连同子树均受保护。解析链接后再次校验，目标必须严格位于允许范围内，不能是链接、根本身或包含其他根的目录。
4. 一批候选项共用一个 `NewInspector(ctx, policy)`，对每项调用 Inspect。它复用扫描的内容检查，核对指纹和路径。从实际工作区向上寻找最近的 .git，使用字面路径执行 `git ls-files -z`，避免误用主仓库索引。存在跟踪文件、查询失败或超过 3 秒均阻止操作。非仓库跳过 Git 检查。
5. macOS 每批调用一次当前用户的 `lsof -nP -u UID -Fpn0`，Linux 读取同一用户的 /proc 进程 cwd 与 fd。按路径分量建立祖先集合，限时 5 秒，无法确认时保护。Linux 进程退出或描述符关闭时跳过消失的条目。若同 UID 进程因权限不足无法检查，Inspector 和执行结果会报告数量。仅对可重建产物的永久清理，在不可读比例不超过一半时允许继续，避免少数受限进程阻塞所有项目，代价是可能漏掉占用而需要重新构建。回收站操作仍要求完整检查。无法读取 /proc、启用 hidepid、看不到其他进程、不可读比例超过一半、超时或其他错误均阻止操作。快照不能捕获之后新打开的文件或其他用户的占用。Windows 只列出正在运行的程序在哪里、停在哪个目录，删除前再查一遍文件夹，见 [Windows](windows.md#正在运行的程序)。
6. `Policy.Delete` 重走目录树检查内容和设备边界，重新获取占用快照、复核 Git、路径和指纹。仅可重建的依赖、构建和测试产物允许永久清理。先通过打开的父目录句柄在同一目录改名为 `.<原名>.ajk-deleting-<随机串>`，再核对指纹，最后只对暂存名执行 RemoveAll。失败后检查返回值的 stagingPath 和 error，不自动重试或覆盖原路径。成功的 bytes 为扫描统计值，部分失败按 0 记，不承诺等于实际释放空间。

校验和文件系统操作之间仍有竞态窗口。目录 mtime 不能证明每个后代文件内容都没变化，同设备绑定挂载也不一定能识别。不要在有对抗性并发写入的工作区中执行清理。

### macOS 夹带文件保护

AJK 在依赖、构建和测试目录里检查**数据库及其旁文件和常见备份、登录资料、密钥和 `.env`、录音录像、办公文档、PDF 和电子表格**。常见例子有 `app.db.bak`、`app.db-20261201`、`cookies.json` 和 `orders.xlsx`。如果看不出是包自带或工具生成的文件，也找不到能保留的相同副本，就保留整项。手动勾选也不能直接删除。请先备份并移出需要的文件，再重新扫描。

**图片和 CSV 要看放在哪里。** 在构建目录、测试产物和覆盖率报告中，普通 PNG、JPG、JPEG、GIF、WebP、SVG、ICO、BMP、AVIF 图片和 CSV 会随目录删除，已识别的应用包中的 CSV 除外。即使原件已经丢了，`dist/avatar.jpg`、`target/export/orders.csv` 或 `test-results/home-diff.png` 也不会单独触发保护。HEIC、相机原片和名字像相机照片或系统截屏的图片仍会检查，例如 `_MG_1234.JPG`、`_DSC1234.JPG`、`IMG_1234 2.JPG`、`IMG_1234(1).jpg`、`IMG_E1234.jpg`、`DJI_0001.jpg`、`截屏2026-05-10.png` 和 `Screenshot 2026-05-10.png`。相机照片的常见副本和编辑后缀也会检查，例如 `IMG_1234 拷贝.jpg`、`IMG_1234-edited.jpg`、`PXL_20260101_120000123.MP.jpg`。加了散列或尺寸后缀的 `IMG_1234.8f3a2b1c.jpg`、`IMG_1234-800w.jpg` 等按产物处理。依赖目录（包括 `node_modules/.cache`）里的常见照片和 CSV 仍按包的来源判断。`credentials.csv` 等已识别的凭据文件仍受保护。

直接散放在 `node_modules` 或虚拟环境**最外层**的 `.py`、`.ipynb`、`.sh`、`.js`、`.ts` 和 `.md` 也会触发保护。`node_modules` 最外层的 `credentials.mjs` 等文件即使后缀像代码也会按凭据检查。原有的检查仍然生效，例如嵌套 Git 仓库、虚拟环境顶层多出的内容、coverage 中的部分源码、没有被 Git 忽略的前端 dist 或 build 中的部分源码，以及 .NET 的编译清单检查。

**构建产物里的应用包。** `名称.app/Contents/` 中有普通文件 `Info.plist` 或真实目录 `MacOS` 时，AJK 只将其中的文档、音频和视频当作应用资源。数据库及旁文件、登录资料、令牌、密钥、数据表（包括 CSV）和相机原名照片仍会检查。例如打包的 python-docx 和 python-pptx 所带的 `default.docx` 和 `default.pptx` 不会阻止整项清理。单靠同名目录或指向标记的软链接不能放行。例外只用于构建产物，不适用于依赖、虚拟环境或测试目录。嵌套 Git 仓库、密钥和环境文件、构建目录顶层打包资源等原有保护仍有效。清理前和暂存后会复查。请勿把个人文档放进应用包，它们也可能被清掉。因这项规则新获准的产物只参与交互预选。

**怎样认出包和工具的文件**

- Node 依赖按实际安装位置找所属包的 `package.json`，包括别名包、作用域包和嵌套包。包名和版本都要有值。照片、文档、数据表和一般数据库与清单的创建时间相差不超过 3 分钟时，通常视为一起安装。pnpm 升级时会复用旧文件，`.pnpm` 有效包里的普通图片、CSV 等数据表、证书和密钥可以比清单早得多。手动移进去的旧文件也可能因此漏掉。数据库和登录类文件没有这项 pnpm 例外。`token.json`、`login.json` 等登录类文件也按清单前后 3 分钟判断，不读取 JSON 内容猜用途。随包安装的图标集、设计变量能通过，刚装完就放入或原地替换的登录资料也可能被清掉。浏览器资料、个人资料目录和 `credentials` 前缀的保护规则不变。包根的普通 `.env` 要求包名与安装路径匹配，创建和修改时间与清单分别相差不超过 1 秒。清单有 `files` 时还须明确列出它，且不能有排除项。
- `node_modules` 里的证书和密钥（`.pem`、`.key`、`.crt`、`.cer`、`.der`、`.p12`、`.pfx`、`.p8`、`.ppk`、`.jks`、`.jceks`、`.keystore`）也按所属包清单的创建时间判断，通常前后最多相差 3 分钟，pnpm 复用旧文件的例外见上条。安装在同一时间的示例证书会随包清理，不需要知道包名。除下列例外，直接放在最外层、找不到有效清单、时间不明或晚于清单超过 3 分钟时仍触发保护。只看创建时间可能认不出刚装完就放入或原地替换的密钥。`.env.*`、凭据文件、SSH 身份文件和个人资料目录不能靠证书后缀放行。
- 依赖和产物中的 `.pem`、`.crt`、`.cer` 另有内容核对。只读不超过 2 MiB 的本地普通文件。只含可完整解析的 X.509 证书（含版本、序列号、签名算法、签发者、有效期、主体、公钥信息和可选扩展）且没有 `PRIVATE KEY` 的 PEM 文件可随目录清理，包括带注释或 OpenSSL 证书说明的公开根证书集合。允许旧根证书的负序列号，不验证签名或信任链。构建及测试产物内和依赖目录最外层的 `.pem` 文件仅可交互确认清理。执行前和暂存后若这些位置新出现此类证书，无人确认的计划也会停止清理该项。内容无法识别、超限或读取失败时仍要通过原有的来源检查。`.key`、`.p12`、`.pfx` 不适用这项例外。
- 两个固定位置的开发服务器证书也可随依赖清理，分别是 `node_modules/.cache/webpack-dev-server/server.pem` 和 [Vite basic SSL](https://github.com/vitejs/vite-plugin-basic-ssl/blob/main/src/index.ts) 默认的 `node_modules/.vite/basic-ssl/_cert.pem`。其他目录和文件名不适用这项例外。
- Python 虚拟环境只针对上述要紧文件核对 [安装清单 RECORD](https://packaging.python.org/en/latest/specifications/recording-installed-packages/) 的路径、已填写的大小及 SHA-256 摘要。只有摘要存在且与文件内容一致，清单才能认领该文件。`.env` 不能靠清单放行。虚拟环境和 `__pycache__` 里的 `credentials.cpython-314.pyc` 等字节码按代码处理。环境中安装的 Node 依赖也会核对所属包。另检查 `bin/activate` 中变量名以 KEY、TOKEN、SECRET 或 PASSWORD 结尾的赋值（忽略大小写和注释行，不要求同一行有 export），读取上限为 512 KiB，不显示内容。脚本打不开、读取出错或超限时保留整个环境。没有清单、清单损坏、安装中断或认不出启动脚本，单凭这些都不会拦住整个目录。
- 仍会辨认工具的固定输出，例如 `.angular/cache` 下的 `angular-compiler.db`、SwiftPM 和 mypy 的缓存数据库、Playwright 报告中按内容编号的音视频附件。

**副本要能留下。** 对允许用副本核对的文件，AJK 在项目里找同样大小的普通文件，逐字节比较，复查文件身份和时间。Git 项目从最近的仓库根目录查起，例如 `src-tauri/target` 打包的音频可以与仓库根下的 `vendor` 原件核对。跳过其他清理目录、隐藏子目录、链接、同步目录、占位文件和其他仓库。单独清理工作树里的 `dist` 时，Git 已跟踪的 `public/guide.pdf` 可以证明相同的 PDF 还会留下。删除前会重新核实副本是否仍受 Git 跟踪、内容是否相同。移除整棵工作树时，里面的文件都不算副本。最多核对 512 个候选、10 万个目录条目，双方合计最多读 2 GiB。嵌套 Git 仓库、最外层的散放脚本和笔记、激活脚本里的密钥等不会因找到副本而放行。

**哪些会漏掉。** 包里的普通代码、脚本和笔记，即使后来添加、改过大小或没有列在清单里，也可能随目录一起删除。可编辑安装的源码也一样。网页、普通 JSON、日志、压缩包、磁盘映像和程序本身都不会触发这项保护。AJK 不会打开压缩包，也不会逐个查看普通配置文件里有没有密码。复制、同步或恢复过的项目可能丢失原来的时间差，刚装完就放入的文件、同路径替换的文件和碰巧与工具输出同名的文件也可能认不出来。

删除前和改名暂存后都会按原目录名复查。中断后留下的暂存目录也一样。请把重要文件放在依赖和产物目录之外。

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

### macOS 临时目录分块

交互扫描枚举 `/private/tmp` 和本用户 `$TMPDIR` 的顶层真实目录。只处理本用户拥有、同设备、闲置满一天、没有进程使用的分块。进程命令行引用、打开文件、进程工作目录或占用检查不完整均阻止清理。跳过应用包、浏览器资料标记、登录数据和会话目录，保留 Git、个人目录和白名单保护。短名和非 ASCII 根目录仍只统计占用。

- 完整通过下列逐文件证明的分块不要求会话归属。交互时默认勾选，永久删除前及暂存后重新核验。未知来源不推断 Agent。目录名或安装时间本身不构成证明。
- 未提供整目录操作时，其他分块仅在有明确创建证据且通过敏感内容等检查时可手动移入废纸篓。只认 `mktemp -d` 在调用窗口内唯一匹配的目录，完整输出须有恰好一个同模板根路径且独占一行。变量接收时还须无条件、未重定向地打印原变量。截断、歧义、未结束调用、近期活动或复核失败均不授权。后续引用和 `mkdir` 不证明创建。只解码带明确传输元数据的 Codex 工具结果。
- 不满足下述整目录条件的无归属未核验内容仅统计占用。自动清理、低空间提醒、`--safe` 和 `--yes` 不增加临时分块。

#### 手动移入废纸篓

顶层临时目录估计至少 100 MiB 且有剩余内容时，可单独选择“整个目录的其余部分”。只接受真实目录、本用户、同设备、全部条目闲置至少一天。排除挂载、特殊文件、应用包、安装器、浏览器资料、Git 工作树标记、AJK 数据位置及占用不明或正在使用的目录。在 `/private/tmp` 下，仅根本身属于应用包或浏览器资料时因此排除，内含应用包或浏览器资料会提示，仍检查占用。用户临时区保留严格排除且需要项目标记或创建记录。内部符号链接随目录移动，不访问目标。私钥、数据库、报告或 Git 内容仅作风险提示，需人工检查。

整目录永不默认勾选，不支持永久删除。与永久分块同选时，分块先执行，只有成功移除的分块才从预期快照中扣除，同时更新其直属父目录的时间戳。其他条目和未移除块仍逐项比对，移动前重查身份、活动、占用和目录结构。仅选整目录时，未单独清理的分块也会随目录移入废纸篓。使用同卷重命名，失败不会改用复制或永久删除。小目录和整目录被拦截时仍可按原规则单独处理合格的手动分块。

临时项用 KERN_PROCARGS2 按 argc 读取本用户进程的参数，保留空格边界，读取失败且进程仍存活时阻止清理。解析本地软链接参数，相对路径以进程工作目录为准。每个参数和选项等号后的值都独立检查，非本地卷不探测。工作目录未知时仅保护相对参数中明确提到的临时根。仅通过环境变量、配置文件、标准输入或长字符串中的片段（如 `sh -c` 的脚本）引用，且没有打开文件、工作目录也不在其中时，AJK 无法识别。

只有下列通过逐文件校验的分块才能默认勾选并永久清理。扫描核验、删除前和暂存后均检查块根及内部条目的扩展属性，不跟随链接。只允许系统来源、文件提供程序忽略、备份排除三种标记和空资源分叉。其他属性、非空资源分叉或读取失败均不能永久删除。

- npm content-v2 文件的 SHA-512 与分桶路径一致。
- Go 编译缓存须有标准 README 和 256 个分桶。每个 `-d` 文件的 SHA-256 必须与文件名相符。`-a` 只接受 175 字节的 v1 记录，检查操作编号、输出编号、大小、时间戳和固定列宽。
- uv 按归档目录分别核验。只允许一个有效的 dist-info/RECORD，必须包含空摘要及空大小的自身行。其他每个文件必须有且仅有一行，路径、大小及 SHA-256 全部匹配。拒绝多余、重复、缺失、越界的路径和链接。
- uv 创建的 CPython 虚拟环境按包检查 RECORD，允许指向环境内 bin 的标准脚本路径。配置、解释器链接、引导文件和激活脚本按固定规则核验。当前只认与 uv 0.7.6 模板摘要相符的脚本。字节码须有对应源码和匹配的解释器标签，也必须有 RECORD 摘要，防止只保留文件头就能夹带其他内容。
- npm 安装的 `node_modules` 按项目锁文件中的 SHA-512 在临时目录的常用缓存位置和本机 npm 缓存中查找压缩包。只读本地文件，不联网、不运行脚本、不解压到磁盘。逐个核对包内文件的路径、长度和内容，隐藏锁文件的包条目必须与项目锁一致。`.bin` 只接受已核验的 package.json 中 bin 或 directories.bin 可以推导出命令名和相对目标的链接。缺包、生成额外文件、压缩包超过 32 MiB 或展开超出 256 MiB 限制时放弃永久清理。

| 默认永久清理块 | 普通文件依据 | 链接依据 | 空目录依据 | 特殊文件 |
| --- | --- | --- | --- | --- |
| npm content-v2 | SHA-512 分桶路径 | 不允许 | 不允许 | 拒绝 |
| Go 编译缓存 | README、十位时间戳、固定格式操作记录和数据摘要 | 不允许 | 仅固定的 00 至 ff 分桶 | 拒绝 |
| uv 归档 | 单份 RECORD 自身行及逐文件摘要和长度 | 不允许 | 不允许 | 拒绝 |
| CPython 虚拟环境 | 每包 RECORD、固定配置和引导模板，字节码另查源码与标签 | 仅配置对应的解释器及版本别名 | 不允许 | 拒绝 |
| npm 安装树 | 项目锁对应的压缩包内容及匹配的隐藏锁 | 仅包清单声明的命令及相对目标 | 不允许 | 拒绝 |

非空目录由核实的子项确定。硬链接按普通文件逐路径核对，释放量按 inode 去重，保留外部链接占用的字节。无法证明的链接或空目录使整块取消默认选择。特殊文件直接阻止清理。

安装时间、包名和锁文件不能单独证明解包后的文件没有被改写。能识别布局但无法完整核验的块仍须满足上述手动权限要求。发现疑似私钥、凭据、环境文件、数据库等敏感内容时，该分块不可单独清理。文件名和文件头检查不能识别所有伪装内容。上文的整目录手动操作仍可包含敏感文件，只能移入废纸篓。发现 Agent 会话或登录资料标记时，分块和整目录都保留。分块选择和执行时重新核验，暂存改名后也复查。显示缓存和旧版本索引不能授权删除。文件系统操作仍存在并发竞态，请勿在有对抗性写入的目录执行清理。

提醒和自动周期跳过临时目录发现和核验，--safe 与 --yes 不包含临时项。用 `scan --json --interactive-defaults` 查看交互预览，筛选 `storageKind == "agent-temp"`。部署目标仍为 macOS 12，沿用现有文件元数据接口。

若多个分块或剩余文件共享同一个硬链接对象，各部分单独计算时可能低估可释放量，甚至达不到整目录门槛。先删除一处链接也会改变其他链接的状态时间，后续分块或整目录可能因此保留。此时请等待目录重新闲置并扫描，不忽略状态时间变化。

## macOS 的工作树清理

工作树整项始终默认关闭。手动操作前，核对工作树的 `.git`、主仓库的 `worktrees` 登记与反向指针。已验证的非主工作树可以等于扫描根，也可以包含会话扫描根。T3 的 `worktrees` 和 `scratch` 下只为通过登记核验的整棵工作树开放例外。普通目录、主工作区、应用数据、用户主目录、内嵌仓库或其他工作树仍受保护。内容、占用、白名单、子模块、Git 操作中和锁状态检查继续生效。已有 Claude Code 遗留锁的单独确认流程不适用于移入废纸篓。

- **直接移除**先记下隔离路径、为该登记加临时锁，再用同卷排他改名把目录移到相邻的 `.ajk-deleting-*`。在隔离目录复查指纹、登记、索引摘要、HEAD 和分支、Git 状态、忽略项、内容及占用。只移走确认过的那条登记，保留分支。文件系统须支持目录克隆，不能创建回滚副本就拒绝删除。检查失败原样改回，部分删除失败时从同卷克隆恢复内容，文件 inode 可能改变。原路径被抢占时不覆盖，按历史中的 `stagingPath` 核查。异常退出时还应检查同名的 `.rollback` 副本和主仓库 `.git` 下与隔离目录同名的登记，再按原路径和反向指针恢复。不要对残留登记运行全局 prune。
- **锁文件**只比较未暂存且普通文件模式未变的 `package-lock.json` 与 HEAD。仅在 v2/v3 的 `packages` 非空键包记录以及 v1/v2 的 `dependencies` 包记录（含嵌套依赖）忽略 `peer`、`dev`、`optional`、`devOptional`、`extraneous` 的布尔值。根包、数组、其他对象和依赖声明保留原值。未知结构、重复键或其他变化按真实改动处理。移除过程中不改写锁文件或索引。
- **打包资源**只在整树操作时允许完全受 Git 跟踪且干净的 build 目录，单独清理仍保留。未跟踪或忽略的普通文件仅在 `.DS_Store` 以 `00 00 00 01 42 75 64 31` 开头或 `.localized` 为空时才按 Finder 元数据处理。其他同名文件按用户改动处理。扫描时 Git 状态命令超时，在并行检查结束后单独以 30 秒上限重试一次。仍超时或命令报错都保护，分别给出原因。
- **整棵移入废纸篓**仍要求闲置至少 24 小时。移动前使用随机 AJK 标识锁住 Git 登记，Git 按路径解锁无法保证核验后锁未被替换，因此加锁命令报错、移动失败、隔离回滚、撤销和清空废纸篓都不自动释放这类锁。请先用 `git worktree list --porcelain` 核对主仓库、工作树路径、锁原因和当前使用者。只有确认属于本次操作且无需继续保护时，才在主仓库手动执行 `git worktree unlock <路径>`。锁已换人或无法确认时请保留，切勿直接删除登记或全局清理登记。撤销移回后再点一次撤销，AJK 核对目录、登记、指针、索引、HEAD 和分支并确认锁已不存在，才补记回执。
- **依赖和构建产物**在交互选择时按所在工作树自己的源文件、Git 元数据、会话和产物活动判断，沿用 7 天门槛，仍需可恢复且通过内容与占用检查。主工作区原规则不变。新增选择不进入无人值守清理、低磁盘估算、`--safe` 或 `--yes`。Linux、Windows 不启用以上新权限。

清理前请停止向工作树写入。隔离后在占用快照之后再次检查 Git 状态和内容，但检查与删除之间仍无法原子地排除外部写入。T3 的例外仅适用于整树本身，若内部产物另受应用数据保护，整树仍会保留。遇到含转义代理码位的 npm 锁文件时，保守地按有改动处理。Agent 的会话、归档和对话记录目录也会阻止整树清理。
