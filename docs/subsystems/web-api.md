# 本地接口

gui.Handler 接收 Options，按 Host 限制访问。页面从 /boot.js 读取本次服务的随机令牌。POST 必须使用同源 Origin、X-AJK-Token 和 application/json。桌面壳可额外声明精确来源和主机。令牌不能防御本机恶意进程。

POST /api/scan 启动后台扫描，GET /api/progress 返回轻量进度，GET /api/state 返回完整快照。按 scanId 和 ids 提交 /api/plan，用户复核后用一次性 planId 调用 /api/clean，五分钟失效。CLI 和服务共用 internal/clean。设置变更清空计划。扫描和清理互斥。历史详情、定位、根目录、保护和设置入口分别为 /api/history/detail、/api/reveal、/api/roots、/api/protect、/api/settings。

验证用 go test -race ./internal/gui，所有写操作使用临时 HOME。

网页和菜单栏共用 last-scan.json。文件位于 appdir 缓存目录，权限 0600，含本机绝对路径，不上传、不写日志。只在完整扫描后原子保存，清理开始前作废，结束后保存剩余项。版本或范围不符、损坏时忽略。result.stale 为 true 时只可浏览和勾选，scannedAt 为上次完成时间。服务拒绝用旧快照生成计划。命令行不使用快照。
