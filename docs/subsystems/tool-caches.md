# 开发工具缓存

扫描只读 appdir 中的标准用户目录，跳过符号链接，发现 npx 时限时查询 npm 帮助，发现标准 Homebrew 下载目录时用 `brew --cache` 核对位置。非标准路径可能漏报。macOS 的界面和交互式 `ajk clean` 默认勾选可清理的开发工具缓存。统计不完整、受保护或只显示占用的项不勾选。Linux 和 Windows 仍需手动勾选。

确认后在用户主目录用固定参数向工具查询，只有工具报告路径与扫描路径一致且指纹未变才调用所属命令。找不到工具、路径不符或命令失败时停止该项，不递归删除兜底。

| 工具与依据 | 查询 | 清理 |
| --- | --- | --- |
| [npm](https://docs.npmjs.com/cli/v11/commands/npm-cache) | npm config get cache | npm cache clean --force |
| npx（macOS） | npm config get cache | npm cache npx rm --force |
| [pnpm](https://pnpm.io/cli/store) | pnpm store path | macOS 使用 `pnpm store prune --config.cache-dir=<预览中的缓存根>`，其他平台使用 `pnpm store prune` |
| [Yarn Classic](https://classic.yarnpkg.com/lang/en/docs/cli/cache/) | yarn cache dir | yarn cache clean |
| [Bun](https://bun.com/docs/pm/cli/pm) | bun pm cache | bun pm cache rm |
| [Go](https://pkg.go.dev/cmd/go) | go env GOCACHE 或 GOMODCACHE | go clean -cache 或 -modcache |
| [pip](https://pip.pypa.io/en/stable/cli/pip_cache/) | pip cache dir | pip cache purge |

工具决定实际清理范围。pnpm 只裁剪无引用内容，也可能清理元数据。Bun 直接链接到缓存的项目可能需重装依赖。Go 模块需重新下载。按目录前后大小估算释放量。验证用 go test ./internal/safety -run TestCacheSelection 和 ajk clean --dry-run。

T3 专用 npm 缓存按 [Agent 目录依据](agents.md) 验证位置。通过单独的参数指定 `--cache`，先核实 npm 报告的位置再清理，不递归删除整个 T3 缓存父目录。

npm 和 T3 只量 `_cacache`，另列 `_npx`。旧快照中的 npm 父目录行不复用。工具不支持 npx 子命令或副本正在使用时不清理。查询帮助、核对位置和清理时都用 `npm_config_logs_dir` 把本次日志隔离到私有临时目录，结束后只删除该临时目录。仅设置 `npm_config_logs_max=0` 会让 npm 轮转并删除已有的 `_logs` 日志。

## macOS 部分清理与只读项

- [uv](https://docs.astral.sh/uv/reference/cli/#uv-cache-prune) 只识别 `~/.cache/uv`。核对 `uv cache dir` 后仅调用 `uv cache prune --offline --cache-dir <路径>`。检测到 uv、uvx 或进程检查失败时跳过。prune 没有预报释放字节数的选项，展示总占用，计划不计入，执行前后重新测量差值。

macOS 的 npm 拆分改变了统计范围，趋势从升级后第一次完整扫描重新积累，不与旧口径比较。

## macOS 直接管理和只读目录

Cargo 与 Xcode 只对白名单内直接管理的目录使用 permanent。重新核对路径、配置、进程、占用、目录身份和内容，改名暂存后再查一次。Homebrew 按下方文件清单逐项处理，其余工具仍按原有命令处理。直接管理项不复用六小时估算，可清理的 Cargo 缓存和 Xcode 构建数据在交互时默认勾选，不自动清理。

- [Cargo Home](https://doc.rust-lang.org/cargo/guide/cargo-home.html) 明确允许缓存重新解包或下载。只认 ~/.cargo/registry/cache、registry/src、git/checkouts，后者包含 Cargo 自身的 Git 检出。cargo、rustc、rust-analyzer 运行时跳过。离线可能构建失败。凭据、配置、bin、git/db 和自定义根均不在范围内。
- [Apple 的 Derived Data 说明](https://developer.apple.com/library/archive/documentation/Xcode/Conceptual/RN-Xcode-Archive/Chapters/xc4_release_notes.html)。只枚举 ~/Library/Developer/Xcode/DerivedData 的直接子目录。按本项目的保守规则用 plutil 提取普通 info.plist 中的 WorkspacePath，项目或工作区名须对应目录名前缀，路径必须在家目录且父目录可验证。原位置明确不存在时单独说明。路径无法核对、统计不完整或任意内容最近七天有修改时不允许清理。执行前后再次检查 Xcode、xcodebuild、构建服务和文件时间。不调用构建脚本，不涉及 Archives、模拟器和设备支持目录。
- [Gradle caches](https://docs.gradle.org/current/userguide/directory_layout.html) 和 [Playwright 浏览器](https://playwright.dev/docs/browsers#managing-browser-binaries) 分别只显示 ~/.gradle/caches 和 ~/Library/Caches/ms-playwright。Docker 不接入。

找不到 npm 时，npm 和 npx（含 T3 变体）都按 report-only 返回，并提供 protected 原因。

### Homebrew 下载件

只认真实的 `~/Library/Caches/Homebrew/downloads`。有自定义 `HOMEBREW_CACHE` 指向别处、`brew --cache` 报告不符、路径是链接时，整项保留。扫描、确认和执行前核对目录与内容，不复用旧估算。可用时默认勾选，支持“每次先不勾”，不会加入自动清理、提醒或 `--safe`。

只清理 downloads 第一层以 64 位小写十六进制字符加 `--` 和非空文件名命名的普通下载件，以及缓存根和真实 Cask 目录内直接指向这些文件的链接。只统计清单中下载件的大小。其他文件、子目录、硬链接和目录内的软链接都留下，不影响其余下载件。跳过原本已断开的链接、间接链接和其他位置的链接。保留 downloads 目录、api、bootsnap、portable-ruby、Cellar、Caskroom 和已安装软件。选择依据是标准目录和内容结构，无法区分手动放入其中且看起来像下载件的普通文件。请勿把需要长期保留的安装包放进该缓存。

执行前重新检查配置、保护路径、进程、占用和清单。brew 安装、升级、下载或文件仍被打开时，本次跳过。符合下载件命名规则且闲置的 .incomplete 残留文件可清。只对已打开并核实身份的目录按文件名逐个解除链接，不递归删除。下载件在需要时会重新下载，**旧安装包若已被上游下架，可能无法取回**。多文件清理中途发生变化时停止，已经移除的文件无法撤销。

部分本机 `man brew` 的 `--scrub` 说明允许直接清掉下载缓存。[线上手册](https://docs.brew.sh/Manpage#cleanup-options-formulacask-) 说明 `--prune=all` 可包含已装软件的下载。AJK 仅调用查询命令，不运行 `brew cleanup`，不对缓存根做整目录删除。

### Cargo 包边界

按 [Cargo registry 实现](https://github.com/rust-lang/cargo/blob/master/src/cargo/sources/registry/mod.rs) 和 [Git 检出结构](https://doc.rust-lang.org/stable/nightly-rustc/cargo/sources/git/source/struct.GitSource.html) 验证缓存，路径均相对 ~/.cargo。

- registry/src 只接受注册表目录下有 Cargo.toml 和普通 .cargo-ok（JSON 的 v 为 1、精确的 ok 两字节或空文件），且清单的包名与版本匹配目录名的包名加版本目录。只有这个范围内的发布文件允许带证书、日志或数据库等名称。[Cargo 的 unpack_package 与 LockMetadata](https://doc.rust-lang.org/stable/nightly-rustc/src/cargo/sources/registry/mod.rs.html) 说明 1.34 前标记为空，后来写入 ok，1.71 改用 JSON。空文件也可能表示中断，Cargo 会删除旧目录并重新解包。标记不证明文件此后未变，缺标记、其他内容或无法核实清单时仍保护。
- registry/cache 只接受注册表目录下的包名加版本 .crate 普通文件。额外文件、跨设备、链接或无法检查时整项只读。
- git/checkouts 只接受仓库名加哈希下与 HEAD 匹配的短提交号目录。根据 [Cargo Git 检出标记](https://doc.rust-lang.org/stable/nightly-rustc/src/cargo/sources/git/utils.rs.html) 要求空的普通 .cargo-ok。只允许检出根的 .git 目录，检查本地引用及 HEAD、索引和工作区。忽略规则不豁免多余文件。

扫描只在统计大小时检查目录结构、标记、清单和 Git 元数据是否存在，不逐个仓库运行 Git。用户勾选后，确认计划、删除前和改名暂存后分别完整核实。使用现有受限 Git 参数，[ls-tree](https://git-scm.com/docs/git-ls-tree) 和 [ls-files](https://git-scm.com/docs/git-ls-files) 核对模式、路径与索引，[hash-object --no-filters](https://git-scm.com/docs/git-hash-object) 对比原始文件，不运行仓库钩子或内容过滤器。遇到 Git 操作未完成、子模块、浅克隆、外部对象库、无法核实或超时则不清。

### Xcode 的 Swift 包

只在 DerivedData 已核实项目内允许 SourcePackages/checkouts/包名/.git 这个位置的普通 Git 元数据目录。其他位置的 .git 仍受保护。按 [SwiftPM 的 Git 实现](https://github.com/swiftlang/swift-package-manager/blob/main/Sources/SourceControl/GitRepository.swift) 同时考虑普通检出和共享克隆。共享对象库只能是本项目 SourcePackages/repositories 下的同卷镜像，不接受外部或串联对象库。暂存改名后，只有受限 Git 子进程使用复核过的暂存镜像路径，不写入仓库设置。

检出适用与 Cargo 相同的文件、索引和提交检查。另用 [git rev-list](https://git-scm.com/docs/git-rev-list) 核对 HEAD 和各本地引用是否都能从本地远端跟踪引用到达。不联网，不把空的远端跟踪信息当成已同步。没有充分依据、出现局部修改、未跟踪文件或未同步提交时，确认计划的 protected 列表会写明原因并排除整项。未勾选时不会为此读取检出文件内容。包以外的文件名保护、七天限制及 Xcode 进程检查继续生效。

#### Cargo 源码与下载包

即使时间戳没有变化也不能证明源码未改。确认、实际清理和暂存后依据 [Cargo Home 的 cache 与 src 对应关系](https://doc.rust-lang.org/cargo/guide/cargo-home.html) 读取同一注册表下的同名 .crate。流式读取 gzip/tar，不解压到磁盘，不用压缩包内的路径打开文件。对比相对路径与 SHA-256，允许 Cargo 标记和额外的普通 .DS_Store。新增、删除、改写、归档缺失或损坏都会拒绝整项，提示包名。每包压缩和展开分别限 512 MiB、10 万条、路径总长 16 MiB，拒绝链接、路径越界和异常类型。每次 Cargo 源码核对有 90 秒基础时限，每满 32 MiB 增加 1 秒，最多 30 分钟。串行处理，可取消。三次核对都重新读取，避免复用过期结果。两项同时选择时先清源码再清下载缓存。只清下载缓存会使保留的源码失去本地比对依据，需等 Cargo 重新下载。该比对以本地归档为基准，不验证远端签名。

Xcode 单个项目的直接子项只允许普通 info.plist、scm.plist、OpenQuickly-ReferencedFrameworks.index-v1、.DS_Store 与 Build、Index.noindex、Index、Logs、SourcePackages、TextIndex、SymbolCache、XCBuildData 目录。依据包括前述 Apple Derived Data 说明、[Xcode 索引输出实测](https://github.com/awslabs/aws-sdk-swift/issues/2218)、[XCLogParser 的构建日志布局](https://github.com/MobileNativeFoundation/XCLogParser)及 SwiftPM 检出布局。[旧版 Index 与 Index.noindex](https://outskirts.dev/docs/getting-started/)、[TextIndex 目录](https://onmyway133.com/posts/how-to-use-derived-data-in-xcode/) 和[含 OpenQuickly 索引、scm.plist、SymbolCache、XCBuildData 的公开目录清单](https://lightbuzz.com/realsense-macos/)补充了不同版本的名称。未核实 TestResults 是默认根目录，因此保留保护。普通 .DS_Store 不触发陌生文件保护，原七天活跃限制仍生效。构建脚本可自行决定 Build 内部文件名，仍按原产物规则保护密钥、数据库等，普通自放文件会随产物删除。

## macOS 交互确认

普通 Node 服务和 gopls 不代表安装。识别构建、安装和缓存写入子命令，只影响临时占用的项目仍保留在首页候选中。确认时重新检查，仍在忙就从本次计划扣除并列明原因。执行前再查，新启动的任务仍能阻止清理。状态读不出、白名单或其他保护仍会直接阻止勾选。pnpm 只移除无引用包，还会处理元数据和过期执行缓存。预览列出 store 和锁定的缓存根，有受保护的子路径就跳过整项。兼容 pnpm 9、10、12，识别 pnpm-native、pnpx、pnx 和 pn。即使启动器已退出，只要子进程命令行仍指向该缓存下的 dlx 目录，确认与执行时都跳过。pnpm、uv 不累计到预计释放，跳过时也不把全部占用当成少腾的空间。

[Bun 默认在 macOS 上克隆包](https://bun.com/docs/pm/global-cache)，清掉缓存不影响已安装的克隆，离线重装可能失败。[全局链接存储](https://bun.com/docs/pm/global-store)和显式软链接安装不同。AJK 在发现的项目中只读 node_modules 的链接目标，包括 .bun 内的目录链接和单文件链接。指向缓存的项需要手选，项目内部的本地链接以及空的 links 目录不会阻止预选。确认时在正常扫描范围重新发现项目，执行前再检查这次发现的目录。扫描范围外的项目、经过外部链接多次转向的路径无法保证覆盖。已知有这类项目时可设为每次先不勾。

npm 的 `_cacache/tmp/git-cloneXXXXXX`（末尾恰好六位英文字母或数字）是安装临时目录。缓存目录、tmp 和克隆目录都必须是当前用户拥有的真实目录。即使安装中断、Git 索引缺失也按缓存处理，不核对里面的提交或改动。放在这里的个人文件也会随 npm 缓存清掉。其他位置的 Git 仓库仍受保护。uv 的 `git-v0/checkouts/<标识>/<提交>` 仍核对 Git 版本、索引、文件和本地提交。参考 [pacote](https://github.com/npm/pacote/blob/main/lib/git.js)、[uv](https://github.com/astral-sh/uv/blob/main/crates/uv-git/src/source.rs)、[pnpm](https://pnpm.io/cli/store)。

设置「每次先不勾」只影响该工具标识对应的交互预选，不等于保护目录。以后仍可手选。若要始终保留，使用白名单。扫描中恢复默认时，本轮扫描结束会采用最新设置。取消这项设置不会给上次扫描的旧快照新增勾选。

Go 模块缓存预览不复用旧大小。扫描和执行前均检查缓存。除各层普通 .DS_Store 和 .localized 外，顶层 cache/ 和 模块@版本/ 之外的普通文件会保护整项。解包模块内的普通文件有写权限或权限读不出就保护整项。目录可写不代表文件改过。顶层 cache/、下载元数据和只读替换文件不能靠这个信号识别。uv 的完整检出须有完成标记、同一镜像的远端提交和干净文件树，未完成或有额外内容仍保护。
