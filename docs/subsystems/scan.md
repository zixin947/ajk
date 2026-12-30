# 只读扫描

`ajk scan` 通过 appdir 读取配置，调用 scan.Run 发现候选目录、识别项目和 [Agent](agents.md)，再统计文件大小和最近修改时间。文本与 JSON 共用同一结果。

默认在主目录下查找 code、Code、Projects、projects、dev、src、GitHub、github、workspace、Developer，并加入插件路径、配置中的绝对路径和本机 Agent 记录中的工作目录。重复的 `--root` 共同替换这些根。使用 `--no-agent-roots` 时不从会话扩展根目录。macOS 还会跳过补充活动查询和 Agent 占用汇总。未指定 `--root` 时仍会读取部分会话记录，同时指定 `--root` 时不读取会话记录。配置缺失时使用默认值，读取失败时退出。配置保存接口使用同目录临时文件和重命名，扫描不调用保存接口。

## 识别依据

依据文件须为普通文件，除特别注明外位于候选目录的父目录。下表是筛选规则，不能证明目录里的每个文件均可重建。

| 目录 | 依据文件 | 可重建 | 来源 |
| --- | --- | --- | --- |
| node_modules | package.json | 是 | [npm](https://docs.npmjs.com/cli/v11/configuring-npm/folders) |
| .next | package.json | 是 | [Next.js](https://nextjs.org/docs/pages/api-reference/config/next-config-js/distDir) |
| .turbo | package.json | 是 | [Turborepo](https://turborepo.com/docs/crafting-your-repository/caching) |
| dist | package.json，Git 忽略时才可默认勾选 | 需核对 | [Vite](https://vite.dev/config/build-options) |
| build | build.gradle 或 package.json，后者检查 Git 忽略和打包资源 | 视依据而定 | [TypeScript 输出目录](https://www.typescriptlang.org/tsconfig/outDir.html)、[Gradle](https://docs.gradle.org/current/userguide/directory_layout.html) |
| target | Cargo.toml 或 pom.xml | 是 | [Cargo](https://doc.rust-lang.org/cargo/reference/build-cache.html)、[Maven](https://maven.apache.org/guides/introduction/introduction-to-the-standard-directory-layout.html) |
| .venv | 目录内的 pyvenv.cfg | 是 | [Python venv](https://docs.python.org/3/library/venv.html) |
| __pycache__ | pyproject.toml 或 setup.py | 是 | [Python 模块缓存](https://docs.python.org/3/tutorial/modules.html) |
| .gradle | build.gradle | 是 | [Gradle](https://docs.gradle.org/current/userguide/directory_layout.html) |
| .dart_tool | pubspec.yaml | 是 | [Dart](https://dart.dev/tools/pub/package-layout) |

发现深度最多 16 层。先解析根目录的符号链接并复核真实路径，遍历时跳过符号链接、vendor、Pods、常见同步盘目录以及未登记且不是产物的隐藏子目录。同步盘按目录名识别，无法发现任意改名的同步目录。仅当目录名与依据文件都匹配时才停止向内发现项目。最近的 .git 确定项目，标准 `.git/worktrees/<名称>` 指针映射到主仓库，未找到仓库时按产物父目录分组。

## 统计与限制

最多 4 个工作线程。每项遍历限深 128 层，每次访问条目检查 30 秒期限，不能中断已阻塞的系统调用。按设备和文件编号去重，跨项硬链接归到排序靠前的项。统计逻辑字节数，不保证等于实际释放空间。

JSON 版本为 `schema: 1`，ID 来自绝对路径的 SHA-256。发现阶段的错误记入 warnings。统计结果为 complete、partial 或 unknown。依赖、构建和测试产物要求统计完整、可重建、未受保护，项目和产物均闲置超过 7 天。命令行、网页和自动清理复用进程快照，项目中有其他进程的工作目录或打开的文件时取消预选。Windows 无进程快照，仍在执行时检查占用。totalBytes 汇总已测字节，reclaimableBytes 仅汇总默认选中项。当前不做删除前的安全校验，不能据此直接删除。

验证命令为 `go test ./internal/scan ./internal/cli`、`make cli` 和 `./ajk scan --json`。

## 并行

查找目录、统计大小、检查 worktree 和安全复核都由 [crew](../../internal/crew/crew.go) 并行执行，并发数随处理器核数在 4 到 12 之间。结果在最后排序，与完成顺序无关。统计时先做完一棵目录树再开始下一棵，单项 30 秒的上限只计算它自己的时间。

根目录按磁盘上的真实名称记录。不区分大小写的磁盘上，`~/code` 和 `~/Code` 是同一个目录，只扫描一次。

## 目录遍历与空间估算

工作区与内部产物共用目录读取和文件元数据，分别维护保护、深度、最近活动和截止时间。父项超时后，尚未访问的产物仍独立测量。会话文件每 16 项调度一次。

macOS 统计目录时使用 `getattrlistbulk`。遇到不支持的属性、错误记录、挂载点或目录变化，丢弃该目录的批量结果，按原方式重新读取。发现项目时也批量读取源码时间，但不查询私有大小。跳过未下载的占位目录，不读取占位文件内容。

macOS 批量读取 `ATTR_CMNEXT_EXT_FLAGS`。未标记为可能共享的文件按内容大小估算。有 `EF_MAY_SHARE_BLOCKS` 标记且小于 32 KiB 的文件按零估算，可能少报。其余带标记文件使用同一目录描述符和 `FSOPT_NOFOLLOW` 单独查询 `ATTR_CMNEXT_PRIVATESIZE`，以文件内容大小为上限。查询失败时回退到内容大小。

Windows 统计时每个目录只打开一次取得卷序列号，再用 `NtQueryInformationByName` 按名称查询其中文件的编号和链接数，不打开文件。不是重解析点且当前用户可读时直接采用，查询失败或系统不支持时逐个打开文件。被其他程序独占打开的文件不再让统计变成不完整，占用仍由删除前的改名检查。

Windows 启动 git 较慢。从目录向上到盘符，按给定路径和解析后的真实路径都找不到 `.git` 时，视为不在仓库中，不启动 git。有任何疑问仍交给 git 判断。

硬链接的内容字节按稳定顺序只分配一次。估算时，每项分别统计同一文件的链接数，只有全部链接都在该项范围内才计入。例如两个产物各有一个链接，单独清理其中一个预计释放零字节，包含所有链接的工作区可以计入一次。一起清掉多个产物或克隆时可能实际释放更多。工具只清掉部分缓存或文件仍留在回收站时，释放量也会与估算不同。

## 项目活动与恢复依据

复用发现阶段读取的普通文件时间，排除识别出的产物与 Git 对象。合并 Git 的 index、HEAD、logs/HEAD 和已识别的项目会话时间。工作区按自身位置判断。未遍历的隐藏目录、vendor、Pods 和未识别的会话不计入活动。活动未知时不预选。

macOS 对项目文件和产物同时记录两套时间。自动清理、低磁盘提醒、`--safe` 和 `--yes` 使用原时间。界面和交互式命令行对有记录、无记录的项目都排除访达写入的普通文件 `.DS_Store` 和 `.localized`，文件仍计入占用。

产物和依赖的每层目录取修改时间（mtime）和状态变更时间（ctime）中较晚的一个。若与同层访达普通文件的创建、修改或状态变更时间相差不超过 3 秒，就改取其余直接条目的最新 ctime。子目录也计入，即使它里面也有访达写入。除访达元数据外，单链接普通文件取 mtime 和 ctime 中较晚的一个，多硬链接文件只看 mtime。条目或 ctime 读不全时按有活动处理。仅还原 mtime 不会让刚移入旧文件的目录重新闲置。

源码目录按 mtime 匹配访达文件的创建或修改时间，同层子目录的 ctime 与自身 mtime 相差不超过 3 秒时交由子目录判断。确认后只有源码目录仍允许访达例外，匹配的访达写入也须晚于确认。移走或删除源码文件可能没有留下可查的条目。待删目录按[执行复查规则](clean.md)处理。

优先使用依赖所在目录的锁文件。Python 只认虚拟环境同级的锁文件或清单。Node 子包有 package.json 时，最多向上查到项目根，只有上层工作区明确包含子包才使用它的锁文件。pnpm 逐行读取不超过 64 MiB 的 pnpm-lock.yaml，在各文档的顶层 importers 中精确匹配子包相对路径（两格缩进），命中即停。npm、Yarn 和 Bun 读取 package.json 的 workspaces 数组或 packages 对象，支持 `./`、`*`、`**` 和 `!` 排除。同级 package.json 必须是可读的 JSON 对象（允许 UTF-8 BOM，上限 1 MiB），否则即使有锁文件也记为 none。工作区键名区分大小写。上层有锁文件但模式无法解析时记为 none，不预选也不自动清理。明确不包含子包时在子包目录运行 npm install。Node 支持 npm、pnpm、Yarn、Bun，Python 支持 uv、Poetry、PDM、Pipenv 的锁文件和常用安装清单。无依据的依赖不预选。命令仅展示并写入历史。

## 测试和新增构建产物

工具文档用来确认输出用途，以下是 AJK 额外要求的本机证据。只认真实目录和普通文件，存在 [CACHEDIR.TAG](https://bford.info/cachedir/spec.html) 时必须匹配规范签名。清理前再次检查。未识别时不按此规则清理。

| 工具 | 目录和证据 |
| --- | --- |
| [nyc](https://github.com/istanbuljs/nyc) | `.nyc_output` 内有 JSON |
| [Playwright](https://playwright.dev/docs/test-reporters) | `playwright-report` 有 index.html 和配置、data 目录或内嵌报告标记之一。blob-report 有配置和 ZIP |
| [tox](https://tox.wiki/en/latest/config.html)、[Nox](https://nox.thea.codes/en/stable/usage.html) | .tox 有 tox 配置，.nox 有 noxfile.py |
| [mypy](https://mypy.readthedocs.io/en/stable/command_line.html)、[Ruff](https://docs.astral.sh/ruff/configuration/)、[pytest](https://docs.pytest.org/en/stable/how-to/cache.html) | .mypy_cache、.ruff_cache、.pytest_cache 有有效标记。无标记时还接受有 mypy 配置的 mypy 缓存或含 v/cache/nodeids 的 pytest 缓存 |
| [Jest](https://jestjs.io/docs/configuration)、[coverage.py](https://coverage.readthedocs.io/en/latest/commands/cmd_html.html) | coverage 有 lcov.info、coverage-final.json、clover.xml 或 coverage-summary.json。htmlcov 有 index.html 和 status.json |
| [Playwright运行记录](https://github.com/microsoft/playwright/blob/main/packages/playwright/src/runner/lastRun.ts)、[dotnet-test](https://learn.microsoft.com/en-us/dotnet/core/tools/dotnet-test-vstest) | test-results 有 .last-run.json，TestResults 有 trx 文件 |
| [Allure结果](https://allurereport.org/docs/how-it-works-test-result-file/)、[Allure报告](https://allurereport.org/docs/v2/generate-report/) | allure-results 有结果或容器 JSON，allure-report 有 index.html 和 widgets/summary.json |
| [Storybook](https://storybook.js.org/docs/sharing/publish-storybook)、[SvelteKit](https://svelte.dev/docs/kit/project-structure) | storybook-static 有 index.html 和 iframe.html，.svelte-kit 有项目配置和生成的 tsconfig.json |
| [Nuxt构建](https://nuxt.com/docs/4.x/directory-structure/nuxt)、[Nuxt输出](https://nuxt.com/docs/4.x/directory-structure/output) | .nuxt 有 nuxt.d.ts 或 nuxt.json，.output 有 Nuxt 配置及 nitro.json |
| [Parcel](https://parceljs.org/features/cli/)、[Angular](https://angular.dev/cli/cache) | .parcel-cache 有 data.mdb 和项目清单，.angular/cache 对应 angular.json |
| [Next.js](https://nextjs.org/docs/app/guides/static-exports) | out 有 Next 配置和真实的 _next 子目录 |
| [.NET](https://learn.microsoft.com/en-us/dotnet/core/tools/dotnet-build) | bin、obj 同级有项目文件。bin 要求 Debug 或 Release 下框架目录有 deps.json，且逐文件核对编译清单，obj 要求 project.assets.json |
| [SwiftPM](https://docs.swift.org/main/documentation/packagemanagerdocs/usingbuildconfigurations/) | .build 同级有 Package.swift，内部有 build.db 或 workspace-state.json |

coverage、htmlcov、test-results、TestResults、两类 Allure 目录及 out、bin、obj 还必须被 Git 忽略。不依据 screenshots、videos、reports、tmp、.tmp、.cache、快照目录、.hypothesis 或 cypress 名称推断产物。已识别产物内不重复发现。测试产物沿用构建产物的闲置和永久删除规则。macOS 会在依赖、构建与测试产物各层核对包清单、工具生成位置和可能保留的同内容文件，保护来源不明的数据库、凭据、影音文档与脚本，详见[夹带文件保护](safety.md#macos-夹带文件保护)。

## 自行放入的文件

仅凭 package.json 识别的 dist 和 build，在仓库外、未被 Git 忽略或无法确认忽略状态时，只能手动选择，不参加自动清理。build 顶层有 .icns、entitlements*.plist 或 .nsh 打包资源时禁止清理，匹配不区分大小写。Gradle 的 build 沿用原规则。

.NET 的 bin 逐文件核对同级 obj 下的 *.FileListAbsolute.txt 和 PublishOutputs.*.txt，以解析符号链接后的绝对路径为准。也接受清单所列 .deps.json 引用的运行时 DLL 和程序集同名的 .pdb、.xml。每份清单和依赖图最多 8 MiB。缺少依据、文件不匹配、链接或特殊文件都会阻止清理。访达留下的 .DS_Store 不算。项目移动后可能需要重新编译。删除前再次核对，同一项目先处理 bin 再处理 obj。

### macOS 非 Git 项目

从扫描根往下，优先取最外层有 Agent 工作记录或直接含可见普通文件的目录。家目录、默认扫描目录、桌面、文稿、下载、T3 scratch 和直接包含多个 Git 仓库的目录不作为合并依据。自建目录没有可见普通文件，且自身和至少两个不同子目录树都有会话时，各子项目分开归类。总目录自身的会话活动仍保护每个子项目，兄弟项目之间互不影响。只有一个子目录树有会话时仍合并。没有记录也没有根文件时仍可能拆开。多项目的上层如果有 README，也可能合并，活动判断因此更保守。嵌套仓库独立归类。旧列表复核会查看整个项目，项目归属变化时原默认选择需重新确认。恢复命令应在实际找到锁文件或依赖清单的目录执行。

macOS 在 .venv*、venv*、env、virtualenv 中同时检查 pyvenv.cfg、bin/activate 和 bin/python。顶层有 src 或其他非标准内容时保护整个环境。build 和 .gradle 识别 build.gradle.kts，仅 .gradle 还接受 settings.gradle 和 settings.gradle.kts。

### macOS 项目位置

扫描常见代码目录、家目录下两层内有项目标记的目录及编辑器最近打开的本地项目。家目录最多检查 500 项，每层最多 300 项。编辑器记录只接受家目录内的本地真实目录，跳过同步盘、软件 SDK 和外部路径。macOS 对常见根、手动添加的根、额外发现的根和显式 `--root` 使用同一预选条件。没有已启用 Agent 的项目记录或专属工作区依据时，依赖、构建和测试产物标为 `noRecord`，界面和交互式清理仅在项目和产物均闲置至少 30 天时预选。项目根目录中若有普通文件（不含 `.DS_Store` 和 `.localized`），至少一个文件的状态变更时间要满 30 天，避免仅凭复制或解压时保留的旧修改时间勾选。给项目根目录加标签或删除相邻产物不会单独重置这个期限。没有普通文件时，逐项检查待清目录本身的创建和状态变更时间，两者都须早于 30 天前。`clean --safe` 和自动清理都跳过。关闭会话发现时也保守取消这些预选。仅有编辑器历史不算 Agent 记录。启用 Claude Code 时，可用完整历史中的同路径记录证明项目用过。详见 [项目使用依据与活动核对](agents.md#macos-项目使用依据与活动核对)。

默认完整扫描把会话和编辑器发现的路径、来源和时间原子写入状态目录 projects.json，最多 4096 条。恢复时重新验证路径，忽略已关闭的 Agent。显式指定根、禁用发现和清理预演不写入。

macOS 仅凭 package.json 认出的 build、dist 未被 Git 忽略时只可手选，若包含 .ts、.tsx、.mts、.cts、.vue、.svelte 或 .jsx 源码（.d.ts 除外）则整项保留。其他夹带文件保护仍然生效。build 旁有 CMakeLists.txt 且目录里有 CMakeCache.txt 时，整项保留。同级还有 build.gradle.kts 时优先按 Gradle 项目判断，不走这项 CMake 检查。

## macOS 的占用计量

完整扫描在原并发计量中跳过已有独立记录的路径。按会话和日志、明确文件和桌面临时文件、目录余量的顺序分配硬链接，平局按 Agent、类别、路径排序。普通文件按内容字节，虚拟机按分配块。保留旧目录行的包含式总量，另存独占字节和普通文件数。会话目录下的附件归 other。读不全时记录受影响的位置和原因码。增长、卡片和命令行都消费同一份去重结果，不相加旧行与新版汇总。
