# 发布

scripts/package.sh 接收版本和不存在的输出目录，使用 nogui 和 CGO_ENABLED=0 默认构建 darwin 的 amd64 和 arm64 压缩包。输出目录后可显式指定一个或多个目标系统（darwin、linux、windows）。Ubuntu 单独构建 Linux 安装测试包，放在运行器临时目录，不上传。scripts/package-macos.sh 在 macOS 上构建通用的 AJK.app，本机临时签名，未公证，得到 AJK-macos.zip。v0.3.0 只发布 ajk-darwin-arm64.tar.gz、ajk-darwin-amd64.tar.gz、AJK-macos.zip、覆盖这三个包的 SHA256SUMS 和 SHA256SUMS.sigstore.json。发布说明取自 docs/releases/版本号.md，没有时自动生成。PR 与手动触发只上传测试产物，不授予发布权限。工作流进入默认分支后可在 Actions 手动试跑。

仅已有版本标签的 push 进入发布作业。用 GitHub OIDC 和 cosign keyless 对清单签名，验证后创建 GitHub Release。独立验证时将下列版本替换为实际标签，在下载目录运行：

```sh
version=v1.2.3
cosign verify-blob --bundle SHA256SUMS.sigstore.json \
  --certificate-identity "https://github.com/zixin947/ajk/.github/workflows/release.yml@refs/tags/$version" \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com SHA256SUMS
sha256sum --ignore-missing -c SHA256SUMS
```

安装脚本和 update 使用 GitHub HTTPS 与 SHA256SUMS 校验传输完整性，不自动验证签名。若发布源和校验清单同时被篡改，仅校验哈希不足以保证来源。安装脚本根据最新版本的校验清单判断是否提供当前平台的包。缺包时安装和更新都会停止，原程序保留。update 只更新安装脚本登记的 ~/.local/bin/ajk，校验后在同目录临时写入、同步、重命名。其他安装渠道请原渠道升级。packaging/ajk.rb.in 是未发布的公式模板，填入版本和两种 Mac 架构的校验值后再使用。

在 macOS 上验证用 scripts/package.sh v0.0.0-preview dist、scripts/test-install.sh dist 和 go test ./internal/update。测试安装在临时 HOME，使用本地模拟下载，验证首次安装、覆盖安装、缺包和校验失败时保留旧版。Ubuntu 用 scripts/package.sh v0.0.0-preview fixture linux 和 scripts/test-install.sh fixture 验证。

桌面更新见 [macOS 应用更新](update.md)。命令行也先检查正式标签，再按标签下载，已是最新时不下载。
