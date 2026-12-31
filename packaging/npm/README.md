# @zixin947/ajk

AJK 的 macOS 命令行包装包，支持 macOS 12 及以上的 Intel 和 Apple 芯片，需要 Node.js 18+ 和系统自带的 curl、tar。其他系统安装时 npm 会报 EBADPLATFORM。[桌面版和 Windows 版请到 GitHub Releases 下载](https://github.com/zixin947/ajk/releases)。

```sh
npx @zixin947/ajk --help
# 或全局安装
npm i -g @zixin947/ajk
ajk --help
```

安装时尝试从 GitHub Releases 下载与 npm 包同版本的命令行压缩包和 SHA256SUMS。跳过安装脚本或预下载失败时，首次运行会重试。包装包不上传用户数据。解压前核对 SHA-256，不自动验证签名。缓存命中时直接运行，升级请用 npm。

缓存位于 `$XDG_CACHE_HOME/ajk`（绝对路径）或 `~/Library/Caches/ajk`，按来源、版本和架构隔离。只使用自己控制的缓存目录。下载沿用 curl 的代理环境变量。可用 `AJK_RELEASE_BASE_URL` 指定可信 HTTPS 镜像的下载根目录，程序追加 `/v版本号/文件名`。镜像仅允许同源重定向，本机测试也支持回环 HTTP。镜像同时提供程序和校验值，请谨慎选择。
