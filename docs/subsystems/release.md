# 发布

scripts/package.sh 接收版本和不存在的输出目录，使用 nogui 和 CGO_ENABLED=0 构建 darwin、linux、windows 的 amd64 和 arm64 压缩包。scripts/package-macos.sh 在 macOS 上构建通用的 AJK.app，本机临时签名，未公证，得到 AJK-macos.zip。SHA256SUMS 覆盖全部压缩包。发布说明取自 docs/releases/版本号.md，没有时自动生成。PR 与手动触发只上传测试产物，不授予发布权限。工作流进入默认分支后可在 Actions 手动试跑。

仅已有版本标签的 push 进入发布作业。用 GitHub OIDC 和 cosign keyless 对清单签名，验证后创建 GitHub Release。独立验证时将下列版本替换为实际标签，在下载目录运行：

```sh
version=v1.2.3
cosign verify-blob --bundle SHA256SUMS.sigstore.json \
  --certificate-identity "https://github.com/zixin947/ajk/.github/workflows/release.yml@refs/tags/$version" \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com SHA256SUMS
sha256sum --ignore-missing -c SHA256SUMS
```

安装脚本和 update 使用 GitHub HTTPS 与 SHA256SUMS 校验传输完整性，不自动验证签名。若发布源和校验清单同时被篡改，仅校验哈希不足以保证来源。安装脚本适用于 macOS 和 Linux。update 只更新安装脚本登记的 ~/.local/bin/ajk，校验后在同目录临时写入、同步、重命名。其他安装渠道请原渠道升级。Windows 手动替换。packaging/ajk.rb.in 是未发布的公式模板，填入版本和各平台校验值后再使用。

验证用 scripts/package.sh v0.0.0-preview dist、scripts/test-install.sh dist 和 go test ./internal/update。测试安装在临时 HOME，使用本地模拟下载，并验证损坏的压缩包无法覆盖旧版。
