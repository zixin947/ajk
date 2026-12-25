# 开发工具缓存

扫描只读 appdir 中的标准用户目录，跳过符号链接，仅在发现 npx 时限时查询一次 npm 帮助。非标准路径可能漏报。默认不勾选。确认后在用户主目录用固定参数向工具查询，只有工具报告路径与扫描路径一致且指纹未变才调用所属命令。找不到工具、路径不符或命令失败时停止该项，不递归删除兜底。

| 工具与依据 | 查询 | 清理 |
| --- | --- | --- |
| [npm](https://docs.npmjs.com/cli/v11/commands/npm-cache) | npm config get cache | npm cache clean --force |
| npx（macOS） | npm config get cache | npm cache npx rm --force |
| [pnpm](https://pnpm.io/cli/store) | pnpm store path | pnpm store prune |
| [Yarn Classic](https://classic.yarnpkg.com/lang/en/docs/cli/cache/) | yarn cache dir | yarn cache clean |
| [Bun](https://bun.com/docs/pm/cli/pm) | bun pm cache | bun pm cache rm |
| [Go](https://pkg.go.dev/cmd/go) | go env GOCACHE 或 GOMODCACHE | go clean -cache 或 -modcache |
| [pip](https://pip.pypa.io/en/stable/cli/pip_cache/) | pip cache dir | pip cache purge |

工具决定实际清理范围。pnpm 只裁剪无引用内容，也可能清理元数据。Bun 全局存储变化可能需重装依赖。Go 模块需重新下载。按目录前后大小估算释放量。验证用 go test ./internal/safety -run TestCacheSelection 和 ajk clean --dry-run。

T3 专用 npm 缓存按 [Agent 目录依据](agents.md) 验证位置。通过单独的参数指定 `--cache`，先核实 npm 报告的位置再清理，不递归删除整个 T3 缓存父目录。

npm 和 T3 只量 `_cacache`，另列 `_npx`。旧快照中的 npm 父目录行不复用。工具不支持 npx 子命令或副本正在使用时不清理。

## macOS 部分清理与只读项

- [uv](https://docs.astral.sh/uv/reference/cli/#uv-cache-prune) 只识别 `~/.cache/uv`。核对 `uv cache dir` 后仅调用 `uv cache prune --offline --cache-dir <路径>`。检测到 uv、uvx 或进程检查失败时跳过。prune 没有预报释放字节数的选项，展示总占用，计划不计入，执行前后重新测量差值。
- [Homebrew](https://docs.brew.sh/Manpage#cleanup-options-formulacask-) 只统计 `~/Library/Caches/Homebrew`。cleanup 的范围包括旧版本软件和锁文件，官方 dry-run 不能生成可交给执行命令的固定清单，缓存前后差值也无法核对安装目录释放量。因此只显示，不执行 brew，指定 ID 或改变删除模式也不能清理。

macOS 的 npm 拆分改变了统计范围，趋势从升级后第一次完整扫描重新积累，不与旧口径比较。

找不到 npm 时，npm 和 npx（含 T3 变体）都按 report-only 返回，并提供 protected 原因。
