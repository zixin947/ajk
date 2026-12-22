# 本地接口

gui.Handler 接收 Options，按 Host 限制访问。页面从 /boot.js 读取本次服务的随机令牌。POST 必须使用同源 Origin、X-AJK-Token 和 application/json。桌面壳可额外声明精确来源和主机。令牌不能防御本机恶意进程。

POST /api/scan 启动后台扫描，GET /api/progress 返回轻量进度，GET /api/state 返回完整快照。按 scanId 和 ids 提交 /api/plan，用户复核后用一次性 planId 调用 /api/clean，五分钟失效。CLI 和服务共用 internal/clean。设置变更清空计划。扫描和清理互斥。历史详情、定位、根目录、保护和设置入口分别为 /api/history/detail、/api/reveal、/api/roots、/api/protect、/api/settings。

验证用 go test -race ./internal/gui，所有写操作使用临时 HOME。

网页和菜单栏共用 last-scan.json。文件位于 appdir 缓存目录，权限 0600，含本机绝对路径，不上传、不写日志。只在完整扫描后原子保存，清理开始前作废，结束后保存剩余项。版本或范围不符、损坏时忽略。result.stale 为 true 时只可浏览和勾选，scannedAt 为上次完成时间。服务拒绝用旧快照生成计划。命令行不使用快照。

## 进度与空间

只有 `GET /api/progress` 返回下列增量数据，`/api/state` 不带这些数组。

- 扫描中，`scan.projects` 按已计空间降序排列。每项有 root、name、agents、items、done、bytes 和 kinds。kinds 分为 dependency、build、test、worktree、session、cache。超过 60 个项目时，前 59 个单列，其余合计为 root 为 `…`、rest 为 true 的一条。无项目会话的 root 和 name 为空，工具缓存的 root 为 cache。只报告的文件不计入，工作区扣除内部已列项目。硬链接在统计完成时统一校正。
- 清理中，`run.recent` 按完成顺序给出最近 12 项的 seq、id、kind、bytes、error。seq 从 1 开始，对应当时的 done。
- `size.bytes` 和 `totalBytes` 仍按内容大小计算。空间估算取 `size.freeable ?? size.bytes`，零是有效估算。默认选择、计划、进度、清理结果和新历史使用估算值。旧历史不会重算。

硬链接的内容按全局顺序去重，可释放量按当前项是否包含全部链接判断。工作区与子项分别估算，汇总时避免重复。macOS 对可能共享且小于 32 KiB 的文件按零估算，更大的文件按私有大小估算，查询失败按内容大小回退。

清理成功后，保留的工作区扣除已移除产物的内容大小和估算值，最低为零。服务重新计算 totalBytes 和 reclaimableBytes，并将新结果保存到快照。随工作区一起移除的子项不再单独扣减。并发写入和跨项硬链接归属变化要到重新扫描后才会反映。

## v0.3.0

- Item 的 projectActivity 是 RFC3339 时间，未知为空。restore 取 locked、listed、none，非依赖为空。restoreCommand 只用于显示。test-output 使用 permanent，进度分类为 test。会话和日志使用 report-only。保留 trashBytes 和旧历史还原字段。
- 工作区的 merged 为 yes、no 或 unknown，mergedInto 给出目标分支。result.branches 单列旧分支，不计入空间。计划可传 branches ID 数组，允许只选分支。清理结果与历史用 branch、repo 和 head 描述本地引用。
- `POST /api/clean` 在开始前获取跨进程锁。锁冲突返回 409 `busy`，不消耗计划，在原有效期内可重试。
- settings.autoClean 可写 enabled、intervalDays、idleDays。lastRunAt、nextRunAt、skipped 和 preview 只读。预告包含 at、runAfter、bytes 和 items。向 `POST /api/auto-clean` 提交 `{"action":"cancel"}` 可取消预告。网页只管理设置，不运行调度器。
- 历史 trigger 区分 manual 和 auto，旧记录按 manual 读取。每项保留 restoreCommand。
