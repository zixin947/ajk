# Web 入口

[main](../../main.go) 将版本传给 [cli.Main](../../internal/cli/cli.go)。web 子命令默认监听 127.0.0.1:8080，由 [gui.Handler](../../internal/gui/handler.go) 提供嵌入资源与 JSON 接口。修改资源后需要重新构建。

页面本身见 [桌面端与界面](desktop.md)，接口见 [网页接口](web-api.md)。

macOS 和 Windows 都有这个本机网页入口。`/api/left` 和 `ajk leftovers` 目前仅在 Windows 提供。网页服务同时包含清理等写操作，不是供外部 AI 调用的只读服务。

所有路由先检查 Host，仅接受 localhost、127.0.0.1、[::1] 及其带端口形式。只允许回环地址（localhost、127.0.0.0/8、::1），因为网络客户端可以伪造 Host，不能靠它阻止局域网访问。localhost 固定绑定到 127.0.0.1。更改监听地址不会扩大 Host 允许列表。Host 校验用于防 DNS 重绑定，不能代替鉴权。POST 还要校验随机令牌和 Origin。

在仓库根目录运行 make test，再运行 make web。另开终端验证以下请求，依次应得到首页、完整状态 JSON 和 403。

```sh
curl -i http://127.0.0.1:8080/
curl -i http://127.0.0.1:8080/api/state
curl -i -H 'Host: invalid.example' http://127.0.0.1:8080/api/state
```
