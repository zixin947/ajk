# 本地接口

gui.Handler 接收 Options，按 Host 限制访问。页面从 /boot.js 读取本次服务的随机令牌。POST 必须使用同源 Origin、X-AJK-Token 和 application/json。桌面壳可额外声明精确来源和主机。令牌不能防御本机恶意进程。

POST /api/scan 启动后台扫描，GET /api/progress 返回轻量进度，GET /api/state 返回完整快照。按 scanId 和 ids 提交 /api/plan，用户复核后用一次性 planId 调用 /api/clean，五分钟失效。CLI 和服务共用 internal/clean。设置变更清空计划。扫描和清理互斥。历史详情、定位、根目录、保护和设置入口分别为 /api/history/detail、/api/reveal、/api/roots、/api/protect、/api/settings。

验证用 go test -race ./internal/gui，所有写操作使用临时 HOME。

网页和菜单栏共用 last-scan.json。文件位于 appdir 缓存目录，权限 0600，含本机绝对路径，不上传、不写日志。完整扫描后原子保存，清理开始前作废，结束后保存剩余项及原来的 scannedAt。macOS 快照格式为 4，scannedAt 保留秒内精度，避免同一秒写入的会话被误算为未来记录。Linux 和 Windows 保持整秒。版本或范围不符、损坏时忽略。命令行不使用快照。

## 从旧列表生成计划

`POST /api/plan` 接收当前 scanId 和用户选择的 ids、branches。遇到后台扫描时先取消并等锁释放。取消后扫描回到 idle，保留上次结果和完成时间。旧快照或超过十分钟的扫描要重新发现和测量选项。适用于 macOS 和 [Windows](windows.md)，Linux 仍需完成新扫描。

核对在接口锁外运行。只有 `GET /api/progress` 会临时返回 check.done 和 check.total，发现阶段 total 为 0。断开请求会取消核对，新请求取代旧请求时旧请求返回 409 superseded。核对时发起扫描或清理返回 409 busy。未知 ID 返回 400，扫描编号、配置范围或身份不符返回 409 scan_expired。

计划的 changed 数组列出已消失、活动变化、恢复依据变化或项目占用导致取消预选的项，以及指向已变的分支。每项有 reason，不计入计划数或预计释放量。受保护项另列。手动勾选的非默认项仍需通过保护检查。核对更新列表与 rev，保留 scanId、scannedAt 和 stale。清理遇到扫描时也先取消扫描，锁冲突不消耗有效计划。

## 进度与空间

只有 `GET /api/progress` 返回下列增量数据，`/api/state` 不带这些数组。

- 扫描中，`scan.projects` 按已计空间降序排列。每项有 root、name、agents、items、done、bytes 和 kinds。kinds 分为 dependency、build、test、worktree、cache、agent。超过 60 个项目时，前 59 个单列，其余合计为 root 为 `…`、rest 为 true 的一条。工具缓存的 root 为 cache。Agent 旧版本和缓存合并到 root 为 agent 的独立行，字节数记在 kinds.agent。会话、日志和只报告的文件不计入，工作区扣除内部已列项目。硬链接在统计完成时统一校正。
- 清理中，`run.recent` 按完成顺序给出最近 12 项的 seq、id、kind、bytes、error、skipped。skipped 为布尔值，与 run.items 中同名字段相同。seq 从 1 开始，对应当时的 done。每项另有 rowId 和 deleteMode，rowId 是它在 result.items 里所属那一行的 ID，单独成行时与 id 相同。`run.trashBytes` 是 `run.bytes` 中移到废纸篓的部分。
- `size.bytes` 和 `totalBytes` 仍按内容大小计算。空间估算取 `size.freeable ?? size.bytes`，零是有效估算。默认选择、计划、进度、清理结果和新历史使用估算值。旧历史不会重算。

硬链接的内容按全局顺序去重，可释放量按当前项是否包含全部链接判断。工作区与子项分别估算，汇总时避免重复。macOS 对可能共享且小于 32 KiB 的文件按零估算，更大的文件按私有大小估算，查询失败按内容大小回退。

清理成功后，保留的工作区扣除已移除产物的内容大小和估算值，最低为零。服务重新计算 totalBytes 和 reclaimableBytes，并将新结果保存到快照。随工作区一起移除的子项不再单独扣减。并发写入和跨项硬链接归属变化要到重新扫描后才会反映。

## v0.3.0

- Item 的 projectActivity 是 RFC3339 时间，未知为空。restore 取 locked、listed、none，非依赖为空。restoreCommand 只用于显示。test-output 使用 permanent，进度分类为 test。会话和日志使用 report-only。保留 trashBytes 和旧历史还原字段。
- 工作区的 merged 为 yes、no 或 unknown，mergedInto 给出目标分支。result.branches 单列旧分支，不计入空间。计划可传 branches ID 数组，允许只选分支。清理结果与历史用 branch、repo 和 head 描述本地引用。
- `POST /api/clean` 在开始前获取跨进程锁。锁冲突返回 409 `busy`，不消耗计划，在原有效期内可重试。
- settings.autoClean 可写 enabled、intervalDays、idleDays。lastRunAt、nextRunAt、skipped 和 preview 只读。预告包含 at、runAfter、bytes 和 items。向 `POST /api/auto-clean` 提交 `{"action":"cancel"}` 可取消预告。网页只管理设置，不运行调度器。
- 历史 trigger 区分 manual 和 auto，旧记录按 manual 读取。每项保留 restoreCommand。摘要的 trashBytes 是 bytes 中移到废纸篓的部分，清掉的项里有没写处理方式的，就没有这个字段。

## 磁盘空间

macOS 的 `/api/state` 和清理中的 `/api/progress` 返回 `disk`，其中 `free` 和 `total` 为家目录所在卷的用户可用字节数和总字节数。进度轮询最多每秒读取一次。清理开始前强制读取并保存为 `run.freeBefore`。读取失败或平台不支持时，`disk` 为 null，`freeBefore` 为 0。其他进程和 APFS 共享块都会影响磁盘读数，前后差值不能直接当作本次清理量。

Windows 上 `disk` 是最紧张的盘，`name` 为盘符。需要关心的盘多于一个时，另外返回 `disks`，按盘符排列，每项与 `disk` 的字段相同，清理开始前的读数保存为 `run.disksBefore`。只有一个盘时没有这两个字段。选盘的规则见 [Windows](windows.md)。

## 占用变化

macOS 和 [Windows](windows.md) 的默认完整扫描将每日合计原子写入状态目录的 usage.json，最多保留 180 天。不保存文件清单。工作树内的产物不重复计数，会话和日志单列。大小取 `size.freeable ?? size.bytes`，清理按历史里实际腾出的量补回，与清理页的数字同一口径，与别处共用的部分不算占用。旧历史没有项目时不补算。

状态的 trend 以七天前或更早的最近记录为基线，历史不足时至少相隔 20 小时。用户设置的目录、Agent 开关或规则变化、历史损坏时不显示比较。只列新增至少 50 MB 的前八个项目。清理后更新当前比较值，不把它当作完整扫描落盘。

比较只看用户目录、Agent 开关和规则版本。自动根另存；首次发现且不在旧范围的项目，只有确认创建时间晚于基线才算新增。天数按最近整数计算，至少一天。总新增逐项目取非负后求和，工具缓存按实际减少量补回。

## 空间提醒

disk.strain 取容量比例与剩余字节两项压力的较小值，限制在 0 到 1。run.strainBefore 记录清理前的值，读不到或 freeBefore 为零时返回零。reminder.lowDisk 默认开启，并受总提醒开关控制。桌面运行时每 30 分钟检查一次，压力至少 0.65 且默认可清至少 1 GB 时才提醒。可清量超过 24 小时或配置改变时重新检查。三天内只在剩余空间又减半时重复，同一天不与普通提醒、自动清理预告重复。提醒本身不会清理。Windows 按盘判断压力和可清量，通知回调另有 Disk 和 Drives。

空间不足时只在复扫前探测清理锁，扫描不持锁。失败至少六小时后再试。通知回调的 Free 为剩余字节数。

## 自动刷新中的工具缓存

`POST /api/scan` 默认只复用未满六小时、路径和工具相同的完整工具缓存测量。原测量时间随快照保存，复用不续期。清理历史中有后续操作时重新测量，历史损坏时放弃复用。目录、指纹和保护条件仍在本次扫描中检查。手动刷新传 `{"full":true}`。macOS 交互预选为工具逐项判断，选入计划后重新测量。Bun 和 Go 模块缓存不复用旧测量。命令行、定期提醒和自动清理均不读取这份估算。

依赖项和清理历史明细新增可选字符串 `restoreDir`，表示适用于该依赖的锁文件或清单所在的绝对目录。Node 仅在确认工作区包含子包时使用上层目录，Python 只使用虚拟环境所在目录。执行 `restoreCommand` 时以此为工作目录。旧历史可能没有该字段。

占用记录通过独立的 `usage.lock` 串行读写，最多等待约两秒。超时时仅比较，不写入。较早完成采样的进程不能覆盖较新记录。读取不完整时记录受影响的目录，保留当天已有的完整记录。增减对比排除任一端没有读全的项目，折线只比较展示期间都能读取的项目。

## 桌面更新

state 和 progress 都含 `update`。网页、开发版、非 macOS 或应用包外为 null。对象含 status（idle、checking、downloading、ready）、version（仅新版）、checkedAt（最近成功检查的 RFC3339 时间）、done 和 total（字节，未知总量为 0）、error（手动操作的 offline、damaged、readonly、moved、system、failed）。空字符串表示没有值。字节变化不增加 rev。

`POST /api/update` 接受 action 为 check 或 install，返回当前状态，后台执行。重复操作忽略，无新版请求下载返回 409。不打断扫描、清理或计划。设置 updates.auto 默认开启，只控制检查。桌面启动约 30 秒后检查，成功后间隔 24 小时，失败后约 6 小时重试，唤醒后按当前时间判断。

桌面 POST /shell/update 显示主窗口并跳到 #update，/shell/notes 打开后端确定的发布页。/shell/restart 仅在 ready 且未清理时对换并重启，否则返回 409。已下载并验证的更新在正常退出时也会换上，不自动重启。详见 [应用更新](update.md)。

## macOS 占用者

仅当项目的唯一保护原因是「正被占用」时，清单项才附带 `holders`。每个进程一条，同一应用的多个进程也独立返回。身份是数字 pid 和字符串 started（启动时间的 Unix 微秒数），since 为 RFC3339。name、runtime、app、inside、orphan、startedBy 用于显示。canStop 为 false 时 why 是 system、self、terminal、editor、agent、other_user 或 unknown。

- POST /api/holders 传 scanId、id，返回 id、protected、holders。每次从磁盘核对，已释放时刷新清单。
- POST /api/stop 另传 holders（每个对象包括 pid 和 started）和 force。普通退出请求最多等待 10 秒。两分钟内只允许对同一扫描、同一项上一次普通请求核对过的整组占用者强制停止，包括仍在等待父进程退出的下级。新增进程或有任一进程不可停时返回 409 holders_changed 和最新 holders。未先请求退出返回 409 not_asked。
- 成功响应包括 status、alive、holders、protected。free 表示占用已解除，alive 表示原进程仍在，taken 表示又有程序占用。程序退出时可能写入文件，应以重新核对的保护原因为准。即使已释放，也要用户选择并重新走 plan 和 clean。

两项操作都可取消启动时的后台扫描。清理、核对或停止进行中返回 409 busy。断开请求不会中止已经开始的复核。其他平台不支持。

### macOS 扫描位置

settings.personalFolders 含 enabled、skipped（因关闭跳过的已知项目数）、denied（授权失败的目录名）。POST /api/settings 传 personalFolders 布尔值，修改后需重新扫描。默认关闭，不从新来源进入桌面、文稿、下载，旧的显式根及原有会话来源保留。macOS 的 items[].noRecord 对所有来源生效。依赖、构建、测试产物和工作区找不到已启用 Agent 的项目记录、已有记忆或专属工作区依据时为 true。关闭发现时也作无记录处理。与 notice、restore 和清理权限独立。核对时从有记录变为无记录，changed[].reason 返回“没有 Agent 使用记录了”。

在 macOS 上，扫描条目可带 `madeBy`。其中 `agent` 为插件 ID，`at` 为 RFC3339 时间，`how` 为 `command` 或 `worktree`，`what` 为 `install`、`build`、`test` 或 `venv`。缺少证据时省略。此字段不授权清理。

扫描进度的 `scan.phase` 在读取记录时为 `records`，其余阶段为空。各阶段的 done 和 total 独立计数。

清理时 /api/state 的 run.items 每项带 stagingPath，改名后清理失败且仍能确认位置时为暂存绝对路径，其他时候为空。暂存位置无法核实时，run.error 和该项 error 会提示原路径可能失效。此时历史意图内的暂存路径仅是最后已知位置。skipped 为 true 时显示 error 中的跳过原因，计入 run.done、run.skipped，不计入 run.failed。改名后原位置已移走的条目（含工作树和其内部条目）从 result.items 移除并重算合计，失败仍保留在 run.items。历史摘要 skipped 是执行时实际跳过的项数，零时省略，不含计划阶段未入选项，不计入成功和失败。历史摘要 pending 只统计读取时仍待核对的意图，详情 items[].pending=true 时仅提示核对原路径和 result.stagingPath、result.trashPath，不可当作已完成或自动恢复。明细的 settled 与 pending=true 互斥，不算清理成功。目录设备号和文件编号相同为 untouched，不比较修改时间；原位置换成其他对象为 replaced；原位置不存在且父目录身份一致为 gone。永久清理与回收站意图须先核对 parent.device 和 parent.inode，身份不符、目录缺失、读取出错或旧意图没有 parent 均保留待核对。中断的工具缓存命令返回 cache，不计入 pending。工作树仍待核对。判定条件见 [撤销](undo.md)。CLI 同样在失败行打印独立的暂存路径。

macOS 的 tool 新增 npx、npx-t3、npx-t3-codex、uv、brew。npm 系列改按 _cacache 计量，恢复快照时丢弃旧父目录行。uv 的 size.bytes 是总占用，size.freeable 为 0 表示无法预估。通过核对的 brew 行只表示 downloads 目录，模式为 permanent，brewLinks 为同时移除的直接链接数。别的 Homebrew 位置和不支持清理的 npx 使用 report-only。确认与执行都不能从持久化快照恢复下载清单。

macOS 完整扫描增加只读的 kind=agent-storage，storageKind 为 session、log、snapshot、vm、database、blob、downloads、model 或 other。合计不重复计算被覆盖的会话和日志。worktree 的可选 workspaceState、lockReason 和 programState 见[工作树说明](worktrees.md)。旧结果没有这些字段，原显示方式不变。

macOS 上工作树可选 unlockable 布尔值。仅明确为 true、无保护且 deleteMode=git-worktree-remove 时可手选解除遗留锁并移除，确认前必须展示 notice。新 kind 为 agent-version、agent-cache，前者另带 version 字符串，均按 agent 分组，可重建且通过检查的项可预选，使用 permanent，不能撤销。blob 例外，须手选，blobBatch 变化时撤销手选。旧快照没有这些字段时不得据缺省值推断授权。

trend.agents 为可选数组，按净增长降序，字段 agent、bytes、net、days、spike 及增量最大的 storageKind。没有可比基线时不返回对应行；项目趋势尚无日基线而 Agent 可以比较时，trend.days 为 0，projects 和 points 为空。显示突增与实际系统通知分开，后者还受提醒开关、冷却和系统权限限制。

清理结果 run.items、运行中 run.recent 和历史详情的条目增加 tool 字符串，取值沿用扫描项，如 npm、npx、uv。非工具项可为空，旧记录缺省时按原有 kind 和 path 展示。

核对 Cargo 源码期间，/api/progress 的 check.done、check.total 改为本阶段已核实包数与总包数。切换阶段时计数可从零重新开始。中止 /api/plan 请求会取消核对，不产生可执行计划。

## GitHub Star（仅 macOS）

GET /api/state 的 star 对象含 starred、dismissed 两个布尔值。前者只表示在 AJK 内成功过，后者表示关闭过提示或已打开仓库页。未设置时均为 false。状态无法读取或系统不支持时省略，界面不提示。整个配置损坏时沿用原有配置错误响应。状态随 config.json 原子保存，旧版会保留未知字段。

POST /api/star 沿用同源、令牌和 JSON 校验，只读取 action。返回扁平对象，例如 `{"starred":true,"dismissed":false,"ok":true}`。未知操作返回 400。

- star 仅在用户主动点击后通过本机已登录的 gh 对 github.com 的 zixin947/ajk 发起 PUT，不预查、不轮询、不自动打开网页。并发请求共用一次执行，成功后再次点击不发请求。找不到工具、未登录、网络故障、退出失败或超时返回 200 和 ok=false，不写入状态。请求取消、窗口关闭或超过 15 秒时终止命令及其进程组。AJK 不收集或记录命令输出。
- open 仅在用户选择后交给系统浏览器打开 https://github.com/zixin947/ajk，打开成功才记 dismissed，不核实网页上的操作。
- dismiss 只在本地记 dismissed，不联网。

## macOS 占用和会话分页

`GET /api/state?usage=compact` 及回送 state 的 POST 可选用精简格式。仅传输时隐藏 agent-storage、agent-session、agent-log，在 result.usage 内返回 version=1、usageId、bytes、sessionFiles、status、agents、issues。未带参数时保持原格式。非 macOS 或无 usage 的客户端沿用原列表。macOS 快照格式 4 含独占计量依据，格式 3 不再恢复，恢复时重新生成 usageId。

三个 POST 沿用同源、令牌、JSON 和 1 MiB 限制。必传 scanId、usageId，可传 offset（默认 0）和 limit（默认 25，最大 50）。每页返回 asOf、两个 ID、offset、limit、total、nextOffset 与 rows。按 nextOffset 续取，为 null 时结束。大小为字节，完整性为 complete、partial、unknown。

- `/api/usage/locations` 必传 agent。各位置按大小降序，再按 kind、path 升序。会话目录的其他内容完整且文件数和字节数都为零时省略该行，total 和 locations 同步扣除。不完整或含零字节文件的行仍保留。session 位置的 revealId 定位该目录。没有独立目录行时使用本次快照专用 ID。revealId 只可定位，cacheItemId 关联现有手选行。symlink 表示跳过了符号链接来源。
- `/api/usage/projects` 可传 window（all、7d、30d）。projectSearch 为真时，可传 search 按路径或项目名先搜索再分页，忽略大小写，空白分词全部匹配。过滤时只汇总匹配项目。项目按大小降序、root 升序。没有过滤时 summary 含未归属，unassigned 单列原因，shared 为全部共用数据库。7 天和 30 天为截至 asOf 的连续 24 小时区间。
- `/api/usage/files` 必传 group（project 需 projectId，unassigned、shared 禁止传该字段）。同样支持 window，shared 只接受 all。project 先按 bytes 降序，同大小按 modifiedAt 降序，时间未知的排在同大小的末尾，再按 agent、path 升序。lastModifiedAt 取项目内最新的有效文件时间，invalidTime 表示时间晚于快照。unassigned 和 shared 沿用修改时间降序、未知最后，再按 agent、path 升序。只返回文件元数据。

清理中返回 409 busy，换快照、改范围或复核后旧 ID 返回 409 usage_expired。选项错误返回 400 usage_args，格式错误返回 400 json。无该 Agent 或项目返回 404 usage_not_found。已知空组返回 200 和空数组。读不全仍返回 200 和状态，索引不可用返回 500 usage。

位置行的 blobState 在普通位置为 null。未经核实的临时位置为 unverified，cacheItemId 为 null。已核实的 Cursor 缓存仅保留一条 agent-cache 行，storageKind 为 blob，不重复加总。状态依保护优先级为 protected、invalid、unknown、running、busy 或 ready。只有 ready 可手动加入现有确认计划。核对或执行改动后重取精简 state，新旧 usageId 不可混用。详见[临时文件安全检查](safety.md#macos-的-cursor-桌面临时文件)。

### macOS 交互偏好和对账

- `POST /api/settings` 可传 `{"manualTool":{"tool":"go","manual":true}}`。只接受可预选的工具 ID。设置页读取 `settings.manualTools`，传 false 恢复。改变设置会使旧计划失效，旧快照只会取消已有勾选。
- `toolBusy` 表示工具有活动。初始列表保留选择，确认时仍忙的项出现在 `protected`，按钮只用 `plannedBytes`，不会把跳过的项加回来。取消后仍可重新核对。`bunLinked` 表示找到项目直接使用 Bun 缓存，需明确手选。
- `extraPaths` 列出工具命令会另外处理的根。pnpm 的附带目录也要显示和保护。工具只裁剪部分内容时不把总大小计入计划。
- 占用类别的 `largest` 最多三行，只在当前界面快照有效。每行含 path、bytes 和仅用于定位的 revealId。没有删除入口。增长比较的起点是 since。
- 清理明细的 `plannedBytes` 是确认时预计值，`unestimated` 为真时没有可靠预报。结果读 `result.bytes`，跳过读 `result.skipped` 和 `result.error`。旧记录没有预报字段时只显示原结果。
