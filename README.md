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

M0 提供命令行和本地状态页，尚未实现扫描或清理。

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
