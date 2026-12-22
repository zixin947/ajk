# 只读扫描

`ajk scan` 通过 appdir 读取配置，调用 scan.Run 发现候选目录、识别项目和 [Agent](agents.md)，再统计文件大小和最近修改时间。文本与 JSON 共用同一结果。

默认在主目录下查找 code、Code、Projects、projects、dev、src、GitHub、github、workspace、Developer，并加入插件路径、配置中的绝对路径和本机 Agent 记录中的工作目录。重复的 `--root` 共同替换这些根。使用 `--no-agent-roots` 跳过会话发现。配置缺失时使用默认值，读取失败时退出。配置保存接口使用同目录临时文件和重命名，扫描不调用保存接口。

## 识别依据

依据文件须为普通文件，除特别注明外位于候选目录的父目录。下表是筛选规则，不能证明目录里的每个文件均可重建。

| 目录 | 依据文件 | 可重建 | 来源 |
| --- | --- | --- | --- |
| node_modules | package.json | 是 | [npm](https://docs.npmjs.com/cli/v11/configuring-npm/folders) |
| .next | package.json | 是 | [Next.js](https://nextjs.org/docs/pages/api-reference/config/next-config-js/distDir) |
| .turbo | package.json | 是 | [Turborepo](https://turborepo.com/docs/crafting-your-repository/caching) |
| dist | package.json | 是 | [Vite](https://vite.dev/config/build-options) |
| build | package.json 或 build.gradle | 是 | [TypeScript 输出目录](https://www.typescriptlang.org/tsconfig/outDir.html)、[Gradle](https://docs.gradle.org/current/userguide/directory_layout.html) |
| target | Cargo.toml 或 pom.xml | 是 | [Cargo](https://doc.rust-lang.org/cargo/reference/build-cache.html)、[Maven](https://maven.apache.org/guides/introduction/introduction-to-the-standard-directory-layout.html) |
| .venv | 目录内的 pyvenv.cfg | 是 | [Python venv](https://docs.python.org/3/library/venv.html) |
| __pycache__ | pyproject.toml 或 setup.py | 是 | [Python 模块缓存](https://docs.python.org/3/tutorial/modules.html) |
| .pytest_cache | pyproject.toml 或 setup.py | 是 | [pytest](https://docs.pytest.org/en/stable/how-to/cache.html) |
| .gradle | build.gradle | 是 | [Gradle](https://docs.gradle.org/current/userguide/directory_layout.html) |
| .dart_tool | pubspec.yaml | 是 | [Dart](https://dart.dev/tools/pub/package-layout) |

发现深度最多 16 层。先解析根目录的符号链接并复核真实路径，遍历时跳过符号链接、vendor、Pods、常见同步盘目录以及未登记且不是产物的隐藏子目录。同步盘按目录名识别，无法发现任意改名的同步目录。仅当目录名与依据文件都匹配时才停止向内发现项目。最近的 .git 确定项目，标准 `.git/worktrees/<名称>` 指针映射到主仓库，未找到仓库时按产物父目录分组。

## 统计与限制

最多 4 个工作线程。每项遍历限深 128 层，每次访问条目检查 30 秒期限，不能中断已阻塞的系统调用。按设备和文件编号去重，跨项硬链接归到排序靠前的项。统计逻辑字节数，不保证等于实际释放空间。

JSON 版本为 `schema: 1`，ID 来自绝对路径的 SHA-256。发现阶段的错误记入 warnings。统计结果为 complete、partial 或 unknown。依赖和构建产物要求统计完整、可重建、未受保护，项目和产物均闲置超过 7 天。命令行、网页和自动清理复用进程快照，项目中有其他进程的工作目录或打开的文件时取消预选。Windows 无进程快照，仍在执行时检查占用。totalBytes 汇总已测字节，reclaimableBytes 仅汇总默认选中项。当前不做删除前的安全校验，不能据此直接删除。

验证命令为 `go test ./internal/scan ./internal/cli`、`make cli` 和 `./ajk scan --json`。

## 并行

查找目录、统计大小、检查 worktree 和安全复核都由 [crew](../../internal/crew/crew.go) 并行执行，并发数随处理器核数在 4 到 12 之间。结果在最后排序，与完成顺序无关。统计时先做完一棵目录树再开始下一棵，单项 30 秒的上限只计算它自己的时间。

根目录按磁盘上的真实名称记录。不区分大小写的磁盘上，`~/code` 和 `~/Code` 是同一个目录，只扫描一次。

## 目录遍历与空间估算

工作区与内部产物共用目录读取和文件元数据，分别维护保护、深度、最近活动和截止时间。父项超时后，尚未访问的产物仍独立测量。会话文件每 16 项调度一次。

macOS 统计目录时使用 `getattrlistbulk`。遇到不支持的属性、错误记录、挂载点或目录变化，丢弃该目录的批量结果，按原方式重新读取。发现项目时也批量读取源码时间，但不查询私有大小。跳过未下载的占位目录，不读取占位文件内容。

macOS 批量读取 `ATTR_CMNEXT_EXT_FLAGS`。未标记为可能共享的文件按内容大小估算。有 `EF_MAY_SHARE_BLOCKS` 标记且小于 32 KiB 的文件按零估算，可能少报。其余带标记文件使用同一目录描述符和 `FSOPT_NOFOLLOW` 单独查询 `ATTR_CMNEXT_PRIVATESIZE`，以文件内容大小为上限。查询失败时回退到内容大小。

硬链接的内容字节按稳定顺序只分配一次。估算时，每项分别统计同一文件的链接数，只有全部链接都在该项范围内才计入。例如两个产物各有一个链接，单独清理其中一个预计释放零字节，包含所有链接的工作区可以计入一次。一起清掉多个产物或克隆时可能实际释放更多。工具只清掉部分缓存或文件仍留在回收站时，释放量也会与估算不同。

## 项目活动与恢复依据

复用发现阶段读取的普通文件时间，排除识别出的产物与 Git 对象。合并 Git 的 index、HEAD、logs/HEAD 和已识别的项目会话时间。工作区按自身位置判断。未遍历的隐藏目录、vendor、Pods 和未识别的会话不计入活动。活动未知时不预选。

从依赖所在目录向上查到项目根，锁文件优先于清单。Node 支持 npm、pnpm、Yarn、Bun，Python 支持 uv、Poetry、PDM、Pipenv 的锁文件和常用安装清单。无依据的依赖不预选。命令仅展示并写入历史。
