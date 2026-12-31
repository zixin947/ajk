# 发布

scripts/package.sh 接收版本和不存在的输出目录，使用 nogui 和 CGO_ENABLED=0 默认构建 darwin 的 amd64 和 arm64 压缩包。输出目录后可显式指定一个或多个目标系统（darwin、linux、windows）。Ubuntu 单独构建 Linux 安装测试包，放在运行器临时目录，不上传。scripts/package-macos.sh 在 macOS 上构建通用的 AJK.app，未公证，得到 AJK-macos.zip。v 开头的标签只发布 macOS 版：ajk-darwin-arm64.tar.gz、ajk-darwin-amd64.tar.gz、AJK-macos.zip、覆盖这三个包的 SHA256SUMS 和 SHA256SUMS.sigstore.json。发布说明取自 docs/releases/版本号.md，没有时自动生成。Windows 用 windows-v 开头的标签单独发布，见 [Windows](windows.md)。因此 Makefile 取版本号时只看 v 开头的标签。PR 与手动触发只上传测试产物，不授予发布权限。

GitHub 的 macOS 机器经常分配不到，所以 AJK.app 在维护者的 Mac 上打包。在 main 的最新提交上运行 `scripts/release-macos.sh 版本号`：打包、签名，把 AJK-macos.zip 放进草稿发布，再推送标签。标签触发的工作流构建命令行包，核对应用的版本，给校验清单签名后公开发布。用 Go 1.26 打包，Go 1.27 不再支持 macOS 12。

## 应用签名

发布的 AJK.app 用项目自己的证书签名。macOS 按“包标识加证书”识别应用，同一张证书签的新旧版本算同一个应用，更新后沿用已有的文件夹权限。临时签名每次构建都不同，更新后会重新询问。这张证书不是苹果签发的，不能替代公证，首次打开仍要手动放行。

证书的 SHA-1 写在 package-macos.sh，签完会核对。私钥和密码在维护者的 Mac 上，默认读取 ~/.config/ajk-signing 里的 ajk.p12 和 password.txt，不进仓库。发布时缺少证书会失败，平时打包用临时签名。

证书 2051 年到期。更换证书时改掉脚本里的 SHA-1，所有用户会被重新询问一次权限。从 v0.3.0 及更早版本升级也会问一次。

## 校验清单

仅版本标签的 push 进入发布作业。清单的签名证明它出自本仓库的发布工作流。命令行包由工作流从源码构建，AJK.app 由维护者打包，工作流只核对版本。用 GitHub OIDC 和 cosign keyless 对清单签名，验证后创建 GitHub Release。独立验证时将下列版本替换为实际标签，在下载目录运行：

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

## npm 命令行包装包

`packaging/npm/package.json` 的版本与 macOS 标签去掉 v 后一致。确认对应 GitHub Release 公开且两个架构的压缩包和 SHA256SUMS 齐全后，在该目录执行 `npm test` 和 `npm pack --dry-run`。发布时可先 `export NPM_CONFIG_USERCONFIG="$HOME/.npmrc-ajk"`，用 `npm whoami --registry=https://registry.npmjs.org/` 核对账号为 zixin947，再手动执行 `npm publish`。不要提交凭据。此包独立发布，使用 npm 升级。
