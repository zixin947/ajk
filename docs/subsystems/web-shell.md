# Web 入口

[main](../../main.go) 将版本传给 [cli.Main](../../internal/cli/cli.go)。web 子命令默认监听 127.0.0.1:8080，由 [gui.Handler](../../internal/gui/handler.go) 提供嵌入资源与只读 JSON。修改资源后需要重新构建。

[app.js](../../internal/gui/assets/app.js) 通过 api() 请求 GET /api/state，将返回的 version 放入页面状态并由 render() 展示。读取失败时显示状态未知。

所有路由先检查 Host，仅接受 localhost、127.0.0.1、[::1] 及其带端口形式。只允许回环地址（localhost、127.0.0.0/8、::1），因为网络客户端可以伪造 Host，不能靠它阻止局域网访问。localhost 固定绑定到 127.0.0.1。更改监听地址不会扩大 Host 允许列表。Host 校验用于防 DNS 重绑定，不能代替鉴权。将来添加 POST 时必须验证随机 CSRF token。

在仓库根目录运行 make test，再运行 make web。另开终端验证以下请求，依次应得到首页、版本 JSON 和 403。

```sh
curl -i http://127.0.0.1:8080/
curl -i http://127.0.0.1:8080/api/state
curl -i -H 'Host: invalid.example' http://127.0.0.1:8080/api/state
```
