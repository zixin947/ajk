const zh = {
  "tool.brewDownloads": "只清下载件，需要时会重新下载",
  "tool.brewReadOnly": "只显示占用，没有可安全清理的下载件",
  "tool.brewBusy": "Homebrew 正在使用下载件，仍在忙就跳过",
  "sheet.brew": "清理 Homebrew 下载件",
  "sheet.brewWhy": "直接删除，不能撤销。已安装的软件保留，需要时会重新下载。",
  "sheet.brewLink": "同时移除指向该下载件的 1 个链接。",
  "sheet.brewLinks": "同时移除缓存根目录和 Cask 里指向这些下载件的 {n} 个链接。",
  "tool.bunLocal": "已装好的包可继续使用，离线时可能无法重装",
  "tool.bunLinked": "有项目直接链接到 Bun 缓存。清理后要重新安装依赖才能运行。",
  "tool.busy": "正在编译或安装，清理时若仍在忙就跳过",
  "tool.inUse": "工具正在运行，清理时若仍在用就跳过",
  "sheet.busy": "仍在使用，这次跳过 {n} 项",
  "sheet.less": "少腾 {size}",
  "sheet.busyLater": "原本未预估",
  "his.amounts":"{before} · 清理后约腾出 {after}", "his.noDrop":"未量到净减少。文件可能仍被引用或已经重新生成。", "his.compare":"查看每项结果", "his.pendingEstimate":"未预估", "his.selectedEstimate":"预计 {before}",
  "store.model":"本地模型", "store.withModels":"Agent 数据和本地模型", "keep.model":"仅统计默认位置。共享文件只算一次。删除后可能要重新下载，AJK 不删。",
  "grow.locations": "查看位置", "grow.largest": "这类文件中目前最大的几份，按当前大小排列",
  "tool.manual": "每次先不勾", "tool.restore": "恢复默认勾选", "set.manualTools": "每次先不勾的工具", "set.manualHint": "仍可单独勾选。恢复后，只预选通过检查的缓存。",
  "store.images": "会话图片",
  "store.downloads": "连接器下载件",
  "store.output": "工具输出",
  "usage.badTime": "时间异常",
  "usage.filtered": "匹配的项目会话",
  "usage.noMatches": "没有匹配的项目会话",
  "grow.since": "从 {when} 起",
  "sum.estimate": "预计腾出",
  "sum.total": "可选项占用 {size}",
  "sum.old": "已选 {n} 项，无记录的项目至少 30 天没动过",
  "sum.shared": "已选 {n} 项，含共享缓存或旧版本",
  "sheet.cost": "需重新下载或编译，离线可能编不了",
  "sheet.also": "还会清理元数据和过期的执行缓存",
  "list.idle": "没有 Agent 记录，至少 30 天没动过",
  "list.unseen": "没有 Agent 记录，未确认闲置满 30 天",
  "sum.protectedOnly": "这些项都受保护或只显示占用，展开可查看原因。",
  "sum.noRecent": "未确认闲置够久的项目，请自己选择。",
  "sum.incomplete": "没读全 {names} 的使用记录，相关项目请手选",
  "sum.limit": "{names} 只核对了最近 2048 个工作目录",
  "sum.schema": "不认识 {names} 的数据库格式，相关项目请手选",
  "temp.title": "临时测试缓存", "temp.sub": "{n} 个临时目录，能重新生成", "temp.can": "{n} 项能重新生成", "temp.bin": "{n} 项只移到废纸篓", "temp.held": "{n} 项现在不能清", "temp.open": "展开逐个勾", "temp.and": "，", "temp.byHand": "逐个勾了 {n} 项", "temp.alsoByHand": "另外逐个勾了 {n} 项",
  "temp.selectAll": "选择临时目录里能重新生成的 {n} 项，{size}，直接删除", "temp.selectIn": "选择 {dir} 里能重新生成的 {n} 项，{size}，直接删除", "temp.selectRow": "选择 {dir} 里的 {name}，{size}，{way}", "temp.at": "{name}（{path}）", "temp.forGood": "直接删除", "temp.toBin": "移到废纸篓", "temp.trashOnly": "只移到废纸篓，展开逐个勾", "temp.again": "上次找到的，正在重新核对", "temp.search": "正在找临时测试缓存",
  "temp.looking": "第一次会比较久", "temp.rest": "其他的可以先清", "temp.paused": "先停在这里，清理完接着核对", "temp.stopped": "没有核对完，请重新扫描", "temp.waiting": "另有 {size} 还在核对，这次先不清",
  "temp.pieces": "{n} 处", "temp.others": " 等 {n} 种", "temp.moreDirs": "再看一些，还有 {n} 个目录",
  "temp.trash": "移到废纸篓", "temp.trashWhy": "没法全部核对，所以没有替你勾，要清也只移到废纸篓", "temp.note": "默认勾上的都逐个核对过：能重新下载或生成，闲置满一天，没有程序在用。清理时直接删除。", "temp.noteBin": "标着“移到废纸篓”的没法全部核对，要清就逐个勾，清空废纸篓后才会真正腾出空间。", "temp.toTrash": "另有 {size} 移到废纸篓，清空后才腾出",
  "whole.name": "整个文件夹", "whole.rest": "其余内容", "whole.in": "里面有{list}", "whole.besides": "缓存之外还有{list}", "whole.dependencies": "依赖", "whole.environments": "虚拟环境", "whole.build": "构建产物", "whole.other": "其他文件",
  "whole.reports": "报告或笔记", "whole.scripts": "脚本", "whole.database": "数据库", "whole.sensitive": "密钥", "whole.git": "Git 提交", "whole.care": "里面可能有{list}，先打开看看再决定。",
  "whole.select": "把整个 {dir} 文件夹移到废纸篓，{size}", "whole.open": "展开可勾整个文件夹", "whole.on": "整个文件夹移到废纸篓", "whole.along": "跟着整个文件夹移到废纸篓",
  "whole.more": "另有 {size} 没勾，可以整个文件夹移到废纸篓", "whole.all": "{n} 个文件夹整个移到废纸篓", "whole.left": "还有 {size} 可以手动移到废纸篓", "whole.note": "还想多清，就展开文件夹，单独勾“整个文件夹”，全选不会带上它。",
  "whole.sheet": "把整个文件夹移到废纸篓", "whole.sheetWhy": "文件夹里的全部内容都会移走，清空废纸篓后才会真正腾出空间。", "whole.alongWhy": "里面没勾的 {n} 项缓存也会一起移走，{size} 已算在内。", "whole.title": "把 {n} 个文件夹整个移到废纸篓？",
  "tree.title": "工作区", "tree.free": "{n} 个能直接清", "tree.trash": "{n} 个能移到废纸篓", "tree.stay": "{n} 个现在不能清",
  "tree.freeHead": "能直接清的 {n} 个，共 {size}。移除后不能撤销，本地分支会留着。", "tree.trashHead": "能移到废纸篓的 {n} 个，共 {size}。里面有没存进 Git 的东西，要清就逐个勾。", "tree.stayHead": "现在不能清的 {n} 个，共 {size}。",
  "tree.select": "选择 {name}，{size}，整个移到废纸篓", "tree.selectAll": "选择能直接清的 {n} 个工作区，{size}", "tree.trashWhy": "里面有没存进 Git 的东西，所以没有替你勾，要清也只移到废纸篓",
  "tree.dirty": "{n} 个没提交的文件", "tree.unpushed": "{n} 个没推送的提交", "tree.has": "有 {list}", "tree.ignored": "有被 Git 忽略的 {names}", "tree.andIgnored": "，还有被 Git 忽略的 {names}", "tree.some": "{names} 等 {n} 个", "tree.moves": "{has}，会整个移到废纸篓，可以撤销", "tree.movesOnly": "会整个移到废纸篓，可以撤销", "tree.kept": "有 {n} 个没推送的提交，本地分支会留着",
  "tree.along": "随工作区一起移到废纸篓", "tree.name": "整个工作区", "tree.recent": "最近一天动过，里面还有没存进 Git 的东西。闲置满一天后重新扫描再看", "tree.outsideToo": "它也不在 AJK 扫描的文件夹里", "tree.unsure": "里面有没存进 Git 的东西，又看不出上次什么时候动过，所以不清理",
  "tree.sheet": "把整个工作区移到废纸篓", "tree.sheetWhy": "整个文件夹都会移走，包括没提交的和被忽略的文件。Git 登记会保留。撤销移回或清空废纸篓后，需要核对锁的归属并手动解锁。", "tree.sheetCare": "清空废纸篓后才会真正腾出空间。以后可能想撤销的话，先别清空废纸篓。", "tree.sheetTitle": "把 {n} 个工作区整个移到废纸篓？", "tree.sheetKept": "其中 {n} 个有没推送的提交，本地分支会留着。",
  "rest.trees": "还有 {free} 工作区可以手动清", "rest.both": "还有 {free} 工作区可以手动清，{trash} 可以手动移到废纸篓", "rest.free": "还能手动清 {free}", "rest.trash": "还能手动移到废纸篓 {trash}", "rest.also": "还能手动清 {free}、移到废纸篓 {trash}", "sum.byHandTrees": "工作区清不清由你定，需要的话可以在下面手动勾选。",
  "only.title": "仅显示占用", "only.sub": "{n} 条，AJK 不清理，展开看原因", "only.note": "大小会互相包含，所以不加总。里面能清的，已经单独列在上面。", "only.alike": "名字以 {name} 开头的临时目录", "only.rest": "其他临时目录", "only.places": "{n} 个目录",
  "only.partial": "可能没算全", "only.partialWhy": "统计时有些内容没读到，或者正好在变，实际可能更大", "only.copy": "复制 {name} 的路径", "only.stop": "{why}。", "only.more": "再看一些，还有 {n} 条", "only.morePlaces": "再看一些，还有 {n} 个目录",
  "sum.more": "还在找更多", "sum.recheck": "还在核对临时目录", "sum.paused": "临时目录还没核对完", "sum.temp": "已选 {n} 项，其中 {size} 是临时测试缓存",
  "sheet.wait": "这次先不清 {n} 项", "sheet.waitWhy": "上次在临时目录里找到的，要重新核对过才能清，勾选会留着。", "sheet.waitTrash": "其中 {size} 会移到废纸篓。", "sheet.waitStop": "清理时会先停下扫描，核对过的会记住，清完接着来。", "sheet.waitTitle": "正在重新扫描，扫描完再清这些", "sheet.waitFailed": "扫描没有完成，重新扫描后再清这些", "sheet.waitNow": "{now}。", "sheet.stop": "临时目录还在核对。清理时会先停下，刚核对过的会记住，清完接着来。",
  "sheet.temp": "删除临时测试缓存", "sheet.tempWhy": "都逐个核对过，闲置满一天，没有程序在用。直接删除，不能撤销。以后用到会重新下载或生成，离线时可能不行。",
  "sheet.trash": "移到废纸篓", "sheet.trashWhy": "没法全部核对，所以只移到废纸篓，不直接删除。清空废纸篓后才会真正腾出空间。", "sheet.titleNow": "清理 {n} 项，马上腾出约 {size}？", "sheet.titleTrash": "把 {n} 项移到废纸篓？", "sheet.goTrash": "移到废纸篓",
  "run.checkLocks": "部分项目已放回。请在历史中核对其余工作区的锁，再清空废纸篓。",
  "run.pieces": "{done} / {total} 处", "run.places": "处", "run.things": "项", "run.doneAt": "清理了 {n} 处", "run.notes": "{n} 个工作区清掉了，还有一点没收尾", "run.along": "{n} 项没能直接删除，已随整个文件夹移到废纸篓",
  "nav.clean": "清理", "nav.history": "历史", "nav.settings": "设置", "nav.label": "页面",
  "act.rescan": "重新扫描", "act.scan": "开始扫描", "act.cancel": "取消", "act.close": "关闭", "act.retry": "重试", "act.add": "添加", "act.remove": "移除", "act.reveal": "在文件夹中显示", "act.revealNamed": "在文件夹中显示 {name}", "act.revealFailed": "没能显示它在哪里，可能已经不在了", "act.explorer": "打开所在文件夹", "act.explorerOther": "打开留下的那份所在文件夹", "act.protect": "永不清理", "act.undo": "撤销", "act.done": "完成",

  "sum.cachePicked": "已选 {n} 项，缓存会按需重新下载或生成",
  "sum.ready": "可以放心清理", "sum.picked": "已选中",
  "sum.why": "{n} 项能重新生成，所在的项目也有 7 天没动过", "sum.whyPicked": "已选 {n} 项",
  "sum.found": "共找到 {size}", "sum.scanned": "{ago}扫描",
  "disk.left": "磁盘剩余 {size}", "disk.free": "剩余", "disk.drive": "{name} 剩余从 {a} 到 {b}", "disk.total": "共 {total}", "disk.change": "磁盘剩余从 {a} 到 {b}", "disk.note": "共 {total}。访达显示的会多一些，因为它把系统随时能腾出的部分也算进去了。",
  "sum.nothing": "没有可以清理的东西", "sum.nothingWhy": "扫描范围里没有找到能清理的依赖、产物或缓存。",
  "sum.unread": "没读出 {names} 最近用过哪些项目，所以没有替你勾。想清的可以在下面自己勾。", "sum.unreadElse": "没读出 {names} 最近用过哪些项目，所以别的项目没有替你勾", "sum.recordsWhy": "没找到 Agent 的使用记录，或者最近有改动，所以没有替你勾。想清的可以在下面自己勾。",
  "sum.twigs": "已选 {n} 个分支", "sum.quit": "暂时没有能清理的东西", "sum.quitWhy": "退出 {app} 再重新扫描，可以清掉 {size} 临时文件。",
  "sum.recentOnly": "暂时没有默认要清理的", "sum.recentOnlyWhy": "找到的项目最近都有改动，需要的话可以在下面手动勾选。", "sum.byHand": "找到的是缓存这类东西，清不清由你定，需要的话可以在下面手动勾选。",
  "scan.refresh": "这是上次的结果，正在后台更新", "scan.title": "正在扫描", "scan.soFar": "已经找到", "scan.rest": "其余项目", "scan.found": "已找到 {n} 项", "scan.records": "正在读取 Agent 的记录，{done} / {total}", "scan.measured": "正在计算大小，{done} / {total}", "scan.note": "只读取，不会改动任何文件", "scan.asking": "macOS 可能正在询问是否允许访问文件夹。选择允许后会继续；不允许的话，AJK 会跳过那里。",
  "scan.failed": "扫描没有完成", "scan.first": "看看有多少可以清理",
  "run.title": "正在清理", "run.binning": "正在移到废纸篓", "run.progress": "{done} / {total} 项", "run.freed": "已腾出约 {size}",
  "run.freed": "已腾出约", "run.done": "已腾出约", "run.doneSub": "清理了 {n} 项", "run.failedCount": "{n} 项没有清理", "run.failedAll": "没有清理成功", "run.stopped": "清理中途停止", "run.branches": "已删除 {n} 个分支", "run.trashed": "已移到废纸篓", "run.trashedAlso": "另有 {size} 移到了废纸篓，清空后才会腾出", "run.trashedAll": "清空废纸篓后才会真正腾出空间", "run.reinstall": "接着开发前先重装依赖，命令在历史里",
  "run.skipped": "跳过了 {n} 项", "run.skippedAll": "跳过了 {n} 项，没有删除文件", "run.skippedWhy": "文件没有删，还在原来的位置。想清理的话，重新扫描后再选一次。",
  "left.files": "剩下的文件没有丢，现在放在这里，但可能已经不完整：", "left.filesNext": "不用了的话，重新扫描后它会出现在列表里，可以再清理一次。还要用的话，请重新安装或构建。",
  "left.tree": "里面的文件没有动，现在放在这里：", "left.treeNext": "把文件夹名改回 {name}，就能接着用。在那之前先别删它，旁边要是有同名的 .rollback，那是备份，也留着。",
  "place.copy": "复制路径", "place.copied": "已复制", "place.copiedMac": "已复制。在访达里按 ⇧⌘G，粘贴就能打开", "place.copiedWindows": "已复制。粘贴到文件资源管理器的地址栏就能打开", "place.notCopied": "没能复制。路径已经选中，请手动复制",
  "place.before": "原来的位置", "place.maybe": "也可能在", "place.repo": "所在的仓库", "place.bin": "系统回收站",

  "kind.dependency": "依赖", "kind.build": "构建产物", "kind.worktree": "临时工作区", "kind.test": "测试产物", "kind.cache": "工具缓存", "kind.agent-file": "Agent 写的文件", "kind.agent": "Agent 旧版本和缓存",
  "kind.tool-cache": "工具缓存", "kind.duplicate": "重复文件", "kind.leftover": "AI 剩余",
  "kind.filterOn": "只看{kind}", "kind.of": "已选 {a}，共 {b}",

  "list.search": "搜索项目或路径", "list.group": "分组方式", "list.sort": "排序方式",
  "group.none": "不属于某个项目",
  "cache.title": "开发工具缓存", "cache.sub": "所有项目共用，清掉后会重新下载",
  "tool.npm": "npm", "tool.npm-t3": "npm（T3 自带）", "tool.npm-t3-codex": "npm（T3 自带）", "tool.pnpm": "pnpm 存储 {v}", "tool.yarn": "Yarn", "tool.bun": "Bun", "tool.pip": "pip", "tool.go": "Go 构建缓存", "tool.go-mod": "Go 模块", "tool.note.go-mod": "清掉后，离线时可能无法构建", "tool.note.pnpm": "pnpm 只清掉没有项目在用的部分，实际腾出的会比这个少", "tool.note.bun": "清掉后，可能要重新安装依赖",
  "tool.npx": "npx 副本", "tool.npx-t3": "npx 副本（T3 自带）", "tool.npx-t3-codex": "npx 副本（T3 自带）", "tool.uv": "uv", "tool.brew": "Homebrew",
  "tool.cargo-registry-cache": "Cargo 下载缓存", "tool.cargo-registry-src": "Cargo 依赖源码", "tool.cargo-checkouts": "Cargo 的 Git 依赖", "tool.xcode-derived": "Xcode 构建数据", "tool.gradle": "Gradle 缓存", "tool.playwright": "Playwright 浏览器",
  "tool.note.cargo-registry-cache": "下载过的依赖包，清掉后会重新下载", "tool.note.cargo-registry-src": "从依赖包里解出来的源码，清掉后会重新解包或下载", "tool.note.cargo-checkouts": "从 Git 仓库取来的依赖，清掉后会重新取一份", "tool.note.gradle": "只显示占用。所有 Gradle 项目共用，没法只挑出没在用的，所以 AJK 不清理它", "tool.note.playwright": "只显示占用。里面是跑测试用的浏览器，别的项目可能还在用，所以 AJK 不清理它",
  "xcode.why": "Xcode 会重新生成这些构建数据和索引，清掉后下次构建会慢一些。项目本身不会动。", "xcode.at": "项目在 {path}", "xcode.was": "项目原来在 {path}", "xcode.gone": "项目已不在", "cache.subBuilds": "清掉后会重新下载或生成",
  "tool.note.npx": "运行过的 MCP 服务和命令留下的，清掉后下次运行会重新下载", "tool.note.uv": "这是总占用。只会清掉没在用的部分，能腾出多少要清完才知道，所以没有算进可清理的里面", "tool.note.brew": "只显示占用。Homebrew 的清理命令还会删掉旧版软件，没法只清缓存，所以 AJK 不清理它",
  "cache.subStill": "所有项目共用，只显示占用",
  "own.title": "Agent 的旧版本和缓存", "own.can": "可以清理", "own.sub": "直接删除，不能撤销", "own.subStill": "都不能清理，展开看原因", "own.some": "{n} 项不能清理", "own.none": "不能清理", "own.versions": "{n} 个旧版本", "own.caches": "{n} 份缓存", "own.kept": "正在用的版本和它前一个版本会留着，没有列在这里。",
  "own.version": "旧版本 {v}", "own.Cache": "网页缓存（Cache）", "own.Code Cache": "脚本缓存（Code Cache）", "own.GPUCache": "显卡缓存（GPUCache）", "own.node_modules": "自带依赖（node_modules）", "own.blob_storage": "临时文件（blob_storage）",
  "own.note.Cache": "{app} 桌面版存下的网页内容。清掉后会重新下载，下次打开可能慢一点", "own.note.Code Cache": "{app} 桌面版提前处理好的网页脚本。清掉后会重新生成，下次打开可能慢一点", "own.note.GPUCache": "{app} 桌面版画界面时存下的显卡数据。清掉后会重新生成", "own.note.node_modules": "{app} 自己下载的依赖。清掉后，用到时会重新下载，离线时可能用不了",
  "later.takes": "共占用 {size}", "later.known": "清完才知道", "later.figure": "能腾出多少，清完才知道", "later.only": "能腾出多少，清完才知道", "later.also": "{names} 另算，清完才知道", "later.picked": "已选 {n} 项，{names} 能腾出多少要清完才知道", "later.sum": "{size}，{names} 另算", "later.freed": "其中 {name} 腾出 {size}", "later.none": "{name} 没有找到用不上的缓存，所以没有腾出空间",
  "group.project": "项目", "group.agent": "Agent", "group.kind": "类型", "sort.size": "占用最大", "sort.idle": "最久没动",
  "list.items": "{n} 项", "list.none": "没有符合条件的项", "list.clearFilter": "清除筛选",
  "list.workedHere": "{agents} 在这里工作过", "list.unknownAgent": "来源未知",
  "list.selectGroup": "选择 {name} 的全部项", "list.selectItem": "选择 {name}",
  "list.included": "随工作区一起删除", "list.estimate": "共 {content}，其余与别处共用，删了不腾空间", "list.partial": "大小未测完", "list.branch": "分支 {name}", "list.detached": "未在分支上",
  "made.install": "{agent} 安装的", "made.build": "{agent} 构建的", "made.test": "{agent} 测试时留下的", "made.venv": "{agent} 建的", "made.proof": "它出现的时候，{agent} 正在这个项目里运行对应的命令（{when}）", "made.place": "它在 {agent} 的临时工作区里", "made.unsure": "来源未知",
  "list.noRecord": "没有 Agent 来过的记录，所以没有替你勾选",
  "find.title": "没找到你的项目？", "find.sub": "把它所在的文件夹加进来，AJK 就会去看。", "find.personal": "最近打开过的文件夹里，有 {n} 个在桌面、文稿或下载里，AJK 默认不看那里。", "find.add": "添加文件夹…", "find.look": "也看看这些地方", "find.added": "已添加，正在扫描",
  "list.active": "还在开发", "list.activeWhy": "这个项目最近 7 天有改动，清理后要马上重新安装或构建", "list.restore": "恢复用 {cmd}", "list.restoreIn": "恢复用 {cmd}，在 {dir} 里运行", "list.noRestore": "没有依赖清单，删了可能装不回一样的", "list.merged": "已合并到 {into}",
  "branch.title": "Agent 留下的旧分支", "branch.sub": "{n} 个，其中 {m} 个已经合并", "branch.subNone": "{n} 个，都还没合并，仅供查看", "branch.unmerged": "还没合并，仅供查看", "branch.unknown": "看不出是否合并，仅供查看", "branch.all": "选择全部已合并的分支", "branch.picked": "{n} 个分支",
  "held.title": "正被程序占用", "held.sub": "{n} 项，约 {size}。停掉占用它的程序就能清理", "held.by": "正被 {names} 占用，{ago}启动", "held.byOnly": "正被 {names} 占用", "held.many": "{name} 等 {n} 个程序", "held.since": "{ago}启动", "held.stop": "停止占用…", "held.subLater": "{n} 项。停掉占用它的程序就能清理",
  "stop.looking": "正在看是谁占用了它", "stop.lookingSub": "马上就好", "stop.title": "停止 {name}？", "stop.titleMany": "停止这 {n} 个程序？", "stop.go": "停止",
  "stop.startedBy": "由 {name} 启动，可能还在用。", "stop.orphan": "它在后台运行，没有窗口，多半是忘了关。", "stop.inside": "这个程序就在要清理的文件夹里。清理后，要重新构建才能再打开。",
  "stop.unsaved": "如果里面还有没保存的内容，请先保存。", "stop.after": "停止后，AJK 会重新检查并选中这个文件夹。你点清理之前，不会删除任何文件。",
  "stop.stopping": "正在等它退出", "stop.stoppingSub": "最多等 10 秒", "stop.forcing": "正在强制停止",
  "stop.alive": "{names} 没有退出", "stop.aliveSub": "它可能在等你保存，请先看看它的窗口。强制停止会丢掉没保存的内容。", "stop.aliveBack": "它可能还在收尾，可以再等一会儿。强制停止会直接结束它。", "stop.wait": "再等一会儿", "stop.force": "强制停止",
  "stop.failed": "{names} 停不下来", "stop.failedSub": "重启电脑后再试一次。", "stop.taken": "停止后，又有程序占用了它，可能是自动重启的。", "stop.changed": "占用它的程序刚刚有变化，请再看一遍。",
  "stop.yours": "这个要你自己关", "stop.again": "再看一次", "stop.unknown": "看不出是哪个程序", "stop.unknownSub": "这个文件夹还在被使用，但系统没有说是谁。过一会儿再看一次，或者重启电脑。", "stop.kept": "没有程序占用了，但它还不能清理", "stop.done": "已选中，可以清理了，约 {size}", "stop.doneLater": "已选中，可以清理了",
  "stop.why.system": "这是系统程序，通常过一会儿就会用完。", "stop.why.self": "AJK 自己正在用它。", "stop.why.terminal": "有个终端窗口停在这个文件夹里。请关掉那个窗口。", "stop.why.editor": "请在 {name} 里关掉这个项目。", "stop.why.agent": "{name} 正在这里工作。请等它做完，或者结束那个会话。", "stop.why.other_user": "这是电脑上另一个用户的程序。", "stop.why.unknown": "看不出这是什么程序，AJK 不会停止它。", "stop.why.other": "关掉其他程序后，AJK 可以停止它。",
  "prot.title": "受保护，不会清理", "prot.sub": "{n} 项，展开看原因", "prot.inside": "里面有东西不能清理：{why}", "prot.halfway": "上次没删完，还剩这些。{why}。请先检查一遍，备份要用的文件，再自己动手处理这个文件夹", "prot.renamed": "{why}。检查时给文件夹改了名，没能改回来", "prot.partly": "没有删完，可能已经少了一部分：{why}。主仓库 {main}，分支 {branch}，提交 {commit}",
  "state.missing-main": "在原来的位置找不到它的主仓库了，可能删了，也可能挪走了。这里可能有唯一一份没提交的代码，先打开看看，把要留的复制出来。",
  "state.registration-only": "文件夹已经不在了，只剩 Git 里的一条登记，几乎不占空间，留着也没关系。如果是你刚移到废纸篓的，撤销时要用到它，先别动。", "state.prune": "想清掉它，就在 {dir} 里运行下面的命令。这个仓库里同样的登记会一起清掉：",
  "state.locked": "被锁住了，Git 不让移除它。", "state.lockReason": "锁的原因：", "state.lockNone": "加锁时没有写原因。",
  "state.running": "现在有程序在用它，先别解锁。等用完再重新扫描。", "state.runningBy": "{names} 正在用它，先别解锁。等用完再重新扫描。", "state.unknown": "看不出有没有程序在用它，先别解锁。过一会儿重新扫描再看。", "state.stopped": "没有发现程序在用它。", "state.left": "Claude Code 留下的锁，程序已经退出。清理时会先解锁，再移除", "state.unlock": "确认没人在用，再到 {dir} 里运行下面的命令解锁，然后重新扫描：",
  "cmd.copy": "复制命令", "cmd.copied": "已复制。在终端里进入那个文件夹，粘贴后按回车", "cmd.notCopied": "没能复制。命令已经选中，请手动复制",
  "records.title": "Agent 的会话和日志", "records.sub": "共 {size}。以后可能还要用，AJK 只显示占用，不清理", "records.files": "{n} 个文件",
  "store.title": "Agent 自己的数据", "store.view": "只看不删", "store.sub": "{takes}，不算在可清理的里面。以后可能还要用，AJK 只显示，不会删", "store.takes": "占用 {size}", "store.least": "至少占用 {size}", "store.blank": "大小未知",
  "store.session": "会话", "store.log": "日志", "store.snapshot": "快照", "store.vm": "虚拟机", "store.database": "数据库", "store.other": "其他", "store.rest": "其他数据",
  "store.note.session": "以前的对话。接着聊，或者回头查内容，都要用到", "store.note.log": "运行时记下的细节，出问题时用来查原因", "store.note.snapshot": "改文件之前留的副本，用来退回到以前的样子", "store.note.vm": "它干活用的虚拟电脑，里面可能有别处没有的文件", "store.note.database": "它保存自己数据的地方", "store.note.other": "它留着自己用的其他数据",
  "store.blob": "临时文件",
  "usage.view": "只显示占用", "usage.sub": "会话、数据库、日志这些，展开看各占多少", "usage.subLeast": "有些地方没读全，实际可能更大。展开看是哪些", "usage.none": "没有找到 Agent 存下的会话、日志或数据库",
  "usage.how": "怎么看", "usage.agent": "按 Agent", "usage.project": "按项目看会话", "usage.when": "时间", "usage.7d": "最近 7 天", "usage.30d": "最近 30 天", "usage.all": "全部", "usage.reading": "正在读取…",
  "usage.sum.7d": "最近 7 天动过的会话，{takes}", "usage.sum.30d": "最近 30 天动过的会话，{takes}", "usage.sum.all": "全部会话，{takes}", "usage.takes": "共占 {size}", "usage.least": "至少占 {size}", "usage.blank": "大小未知", "usage.until": "截止到 {when}", "usage.renewing": "截止到 {when}，正在重新扫描",
  "usage.no.7d": "最近 7 天没有会话动过", "usage.no.30d": "最近 30 天没有会话动过", "usage.no.all": "没有找到会话", "usage.undated": "另有 {n} 个文件看不出什么时候动过，没算在里面", "usage.touched": "{ago}动过", "usage.untold": "不知道什么时候动过",
  "usage.moreProjects": "再看一些，还有 {n} 个项目", "usage.moreFiles": "再看一些，还有 {n} 个文件", "usage.morePlaces": "再看一些，还有 {n} 处", "usage.noFiles": "没有文件",
  "usage.unassigned": "对不上项目的会话", "usage.counted": "{why}（{n} 个）", "usage.shared": "共用的数据库", "usage.always": "不受时间影响", "usage.sharedWhy": "各个项目的内容混在里面，没法按项目分开算",
  "usage.why.no_project": "没写明在哪个项目里", "usage.why.unsupported": "这种记录里不写项目", "usage.why.header_limit": "开头太长，没读到项目", "usage.why.unreadable": "开头读不出来", "usage.why.ambiguous": "写了不止一个项目，分不清算谁的", "usage.why.other": "看不出是哪个项目的",
  "usage.gone": "它已经不在这次的结果里了", "usage.err.busy": "正在清理，清完就能看", "usage.err.usage_expired": "结果刚刚更新了，请再试一次", "usage.err.failed": "没读出来。上面的总数不受影响",
  "usage.issue.denied": "有些地方 AJK 没有权限读，所以大小不全", "usage.issue.io": "有些文件读不出来，所以大小不全", "usage.issue.limit": "文件太多，没有数完，所以大小不全", "usage.issue.unsafe": "有些位置不是普通的文件夹，或者在同步盘里，AJK 没有读，所以大小不全", "usage.issue.symlink": "有的文件夹其实放在别处，这里只有一个链接。AJK 没有跟过去，所以那边的没算进来", "usage.issue.other": "有些地方没读全，所以大小不全",
  "usage.toTick": "去勾选", "usage.toRow": "去看那一项",
  "keep.session": "以前的对话。接着聊、回头查都要用到，所以 AJK 不删", "keep.log": "运行时记下的细节。出问题时要靠它查原因，所以 AJK 不删", "keep.snapshot": "改文件之前留的副本。退回以前的样子要靠它，所以 AJK 不删", "keep.vm": "它干活用的虚拟电脑，里面可能有别处没有的文件，所以 AJK 不删", "keep.database": "它保存自己数据的地方，删了可能找不回来，所以 AJK 不删", "keep.other": "它留着自己用的数据。看不出删了会丢什么，所以 AJK 不删",
  "blob.note": "{app} 显示图片时存下的临时文件", "blob.noteReopen": "{app} 显示图片时存下的临时文件。重开 {app} 通常也会自己清掉", "blob.care": "直接删除，不能撤销。先退出 {app} 才能清",
  "blob.ready": "可以手动清，在“Agent 的旧版本和缓存”里勾选", "blob.running": "{app} 正在运行，所以现在不能清。先退出它，再重新扫描", "blob.busy": "有程序正在用里面的文件，所以现在不能清。等它用完，再重新扫描", "blob.unknown": "看不出 {app} 有没有在运行，或者大小没量完，所以先不清。过一会儿重新扫描再看", "blob.invalid": "里面有不像临时文件的东西，可能是你自己放的，所以不清", "blob.protected": "它在你的“永不清理”里，或者受别的保护，所以不清", "blob.unverified": "还没核实过这个版本的 {app} 怎么用它，所以只显示大小，不清",
  "size.unknown": "大小未知", "size.least": "至少 {size}",
  "report.title": "Agent 写的文件", "report.sub": "{n} 个，仅供查看，AJK 不会删除",

  "bar.picked": "已选 {n} 项", "bar.none": "没有选中任何项", "bar.reset": "恢复默认", "bar.clear": "全不选", "bar.clean": "清理…",

  "sheet.title": "清理 {n} 项，腾出约 {size}？", "sheet.checking": "正在重新检查 {n} 项", "sheet.checkingSub": "确认它们没有新改动，也没有被程序占用", "sheet.checkingCargo": "Cargo 依赖源码要逐个包对照，可能要等一会儿", "sheet.checked": "{done} / {total}",
  "sheet.permanent": "直接删除", "sheet.permanentWhy": "依赖、构建产物和测试产物。以后用到要重新安装、构建或测试，不能撤销。",
  "sheet.cache": "清空工具缓存", "sheet.cacheWhy": "由 npm、Go 等工具自己的命令清理。以后用到时会重新下载，不能撤销。",
  "sheet.own": "删除 Agent 的旧版本和缓存", "sheet.ownWhy": "直接删除，不能撤销。", "sheet.ownVersions": "正在用的和前一个版本会留着。", "sheet.ownCaches": "缓存以后会重新下载或生成。", "sheet.ownBlob": "先退出 {app} 才能删临时文件。", "sheet.ownReopen": "重开通常也会自己清掉。",
  "sheet.cargo": "删除 Cargo 缓存", "cargo.both": "源码要靠下载缓存核对，只清下载缓存，源码就清不掉了。想清源码的话，和它一起清。", "sheet.cargoWhy": "直接删除，不能撤销。以后用到会重新下载，离线时可能无法构建。", "sheet.xcode": "删除 Xcode 构建数据", "sheet.xcodeWhy": "直接删除，不能撤销。Xcode 会重新生成，下次构建会慢一些。项目本身不会动。",
  "sheet.worktree": "移除工作区", "sheet.unlock": "其中 {n} 个还锁着。锁是 Claude Code 留下的，程序已经退出。确认后会先解锁，再移除。", "sheet.unlockAll": "这 {n} 个还锁着。锁是 Claude Code 留下的，程序已经退出。确认后会先解锁，再移除。", "sheet.unlockFirst": "先解锁", "sheet.worktreeWhy": "提交仍在仓库里，但绑定这个工作区的 Agent 会话可能无法继续。远端状态以本地记录为准。移除后不能撤销。",
  "sheet.changed": "有变化的已取消勾选，还想清理的话，可以在列表里重新勾上。", "sheet.dropped": "重新检查后，{n} 项不再清理", "sheet.go": "清理 {size}", "sheet.empty": "选中的项现在都不能清理", "sheet.expired": "检查结果已过期，请重新确认", "sheet.renewed": "结果刚刚更新了，正在核对你选的这些", "sheet.moved": "扫描之后又有变化。请重新扫描，再选一次。",
  "sheet.active": "这些项目最近还在改", "sheet.activeWhy": "{names}。清理后，接着开发前要重新安装或构建。", "sheet.noRestore": "{n} 项没有依赖清单，删了可能装不回一样的。", "sheet.notice": "{n} 项：{why}。",
  "sheet.branches": "删除分支", "sheet.branchesWhy": "改动已经在默认分支里。只删本机的分支，可以在历史里撤销。", "sheet.branchTitle": "删除 {n} 个分支？", "sheet.branchGo": "删除 {n} 个分支",
  "sheet.more": "另外 {n} 项",
  "sheet.titleLater": "清理 {n} 项？", "sheet.titleAlso": "清理 {n} 项，腾出约 {size}，{names} 另算？", "sheet.goLater": "清理 {n} 项", "sheet.cachePart": "清理工具缓存", "sheet.cacheOwn": "由 {names} 自己的命令清理。以后用到时会重新下载，不能撤销。", "sheet.cacheLater": "{names} 只清掉没在用的部分，能腾出多少，清完才知道。",

  "his.empty": "还没有清理记录", "his.emptySub": "每次清理的内容都会记在这里。", "his.freed": "腾出约 {size}", "his.items": "{n} 项", "his.failed": "{n} 项失败", "his.incomplete": "中途中断",
  "his.undoVerify": "目录已移回，等待核验", "his.undoing": "正在撤销", "his.undone": "已放回原处", "his.undoFailed": "没有全部放回，原因写在这次清理下面", "his.undoNone": "没有放回去", "his.undoLost": "撤销中途停下了", "his.back": "已放回 {size}", "his.branchBack": "已恢复这个分支", "his.backAlong": "已随整个文件夹放回原处", "his.undoSome": "只放回了一部分", "his.undoOther": "没能放回原处，也没有说明原因。东西应该还在废纸篓里，请打开看看", "his.total": "累计腾出约", "his.handled": "累计处理了", "his.did": "处理了 {size}", "his.didItem": "{before} · 处理了 {after}", "his.unsure": "有的可能只是移到了废纸篓", "his.binned": "{size} 移到废纸篓", "his.alsoBinned": "另有 {size} 移到废纸篓", "his.sumDone": "累计处理了 {size}，{n} 次清理", "his.inTrash": "移到了废纸篓，清空后才腾出", "his.toTrash": "{before} · 移到废纸篓，清空后才腾出", "his.runs": "{n} 次清理", "his.title": "清理记录", "his.sum": "累计腾出约 {size}，{n} 次清理", "his.none": "还没有腾出空间", "his.records": "{n} 条记录", "his.sumNone": "还没有腾出空间，{n} 条记录", "his.idle": "没有清理",
  "grow.title": "最近 {n} 天新增", "grow.none": "最近 {n} 天没有新增", "grow.short": "{n} 天新增 {size}", "grow.cleaned": "清掉 {size}", "grow.more": "现在多占 {size}", "grow.less": "现在少占 {size}", "grow.top": "涨得最多的", "grow.agentsSub": "会话、日志、快照这类数据的变化。只给你看，AJK 不会删，也不算在可清理的里面。", "grow.usageSub": "会话、数据库、临时文件这类数据的变化。这里只显示占用，不算在可清理的里面。", "grow.now": "现在 {size}", "grow.mostly": "涨的主要是{kind}", "grow.up": "{n} 天涨了 {size}", "grow.down": "{n} 天少了 {size}", "grow.spike": "涨得很快", "grow.chart": "占用变化",
  "his.noDetail": "这次没有逐项记录", "his.skipped": "跳过了，没有删。{why}", "his.skips": "{n} 项跳过", "his.untouched": "还在原来的位置", "his.gone": "已经不在了", "his.replaced": "原来的那份已经不在了，现在这里是新的，不用管", "his.cache": "清理到一半停下了。缺了会自动重新下载，不用管", "his.unclear": "清理到这里时停下了，可以打开原来的位置看一看",
  "his.pending": "{n} 项需要核对", "his.pendingTitle": "这 {n} 项不确定有没有删掉", "his.pendingWhy": "清理到这里时中断了，AJK 没有等到结果。请打开下面的位置看一看。AJK 不会自动移动它们，“撤销”也不包括它们。",
  "check.files": "两个位置都看一看。原来的位置如果有东西，可能是后来新装的。另一个位置里是剩下的文件，可能已经不完整：不用了就重新扫描，再清理一次；还要用就重新安装或构建。", "check.plain": "看看原来的位置。里面的文件可能已经不完整，也可能是后来新装的。还要用的话，重新安装或构建最稳妥。",
  "check.trash": "两个位置都看一看。原来的位置如果有东西，可能是后来新装的。另一个位置里是原来那份，想留着就自己移回来。移之前，先确认原来的位置没有同名的文件夹。",
  "check.tree": "打开看看文件齐不齐。提交过的内容还在仓库里。", "check.treeMoved": "两个位置都看一看，文件齐不齐。原来的位置没有的话，把另一个位置的文件夹名改回 {name} 就行。提交过的内容还在仓库里。",
  "check.branch": "看看这个仓库里还有没有这个分支。没有也不要紧，它的改动已经在默认分支里。", "check.cache": "这是工具自己的缓存，缺了会重新下载，不用管。",
  "his.auto": "自动", "his.branch": "分支 {name}", "his.broken": "历史记录读不出来", "his.brokenSub": "清理功能不受影响，但暂时看不到以前的记录，也不能撤销。",

  "set.look": "外观", "set.theme": "主题", "set.lang": "语言", "opt.system": "跟随系统", "opt.light": "浅色", "opt.dark": "深色",
  "set.roots": "扫描范围", "set.rootsSub": "AJK 只在这些文件夹里找。Agent 工作过的、编辑器打开过的项目会自动加进来。", "set.rootPath": "文件夹路径", "set.pick": "选择…",
  "src.default": "默认", "src.user": "你添加的", "src.agent": "{agents} 用过", "src.home": "在家目录里", "src.editor": "用 {apps} 打开过", "src.seen": "以前见过",
  "set.more": "另外 {n} 个自动找到的", "set.personal": "桌面、文稿和下载", "set.personalSub": "默认不看。打开后，macOS 会问你是否允许。", "set.personalSkipped": "最近打开过的文件夹里，有 {n} 个在这里，还没有看。打开后，macOS 会问你是否允许。", "set.personalDenied": "macOS 没有允许 AJK 看{names}。可以在“系统设置 › 隐私与安全性 › 文件与文件夹”里打开。", "place.Desktop": "桌面", "place.Documents": "文稿", "place.Downloads": "下载",
  "set.protect": "永不清理", "set.protectSub": "这些项目和文件夹，无论如何都不会动。", "set.protectNone": "还没有添加。在清理列表里也可以直接把项目加进来。",
  "set.agents": "Agent", "set.agentsSub": "关掉后，不再查找它留下的东西。",
  "set.remind": "定期提醒", "set.remindSub": "定期扫描，垃圾太多时通知你。只提醒，不删除。", "set.remindAgents": "某个 Agent 自己的数据一天里突然变大时，也会提醒。", "set.interval": "扫描间隔", "set.threshold": "超过多少时提醒", "set.lowDisk": "磁盘快满时提醒", "set.lowDiskSub": "空间不多，又有能清的，才会通知",
  "unit.hours": "每 {n} 小时", "unit.day": "每天", "unit.week": "每周", "unit.twoWeeks": "每两周", "unit.month": "每月", "unit.days": "{n} 天",
  "auto.title": "自动清理", "auto.sub": "只清能重新生成的依赖、构建产物和测试产物，不碰工作区、分支和工具缓存。先通知你，至少一天后才清理，只清通知过的。", "auto.web": "只在桌面应用开着时运行。",
  "auto.interval": "多久一次", "auto.idle": "项目多久没动才清理", "auto.next": "下次检查", "auto.last": "上次清理", "auto.skipped": "上次没有清理",
  "auto.pending": "{when} 后会自动清理 {n} 项，约 {size}", "auto.pendingSub": "期间又动过的项目会自动跳过", "auto.show": "看看是哪些", "auto.cancel": "这次不清理", "auto.cancelled": "这次不清理了", "auto.list": "将要自动清理的 {n} 项",
  "star.ask": "腾出了 {size}。觉得有用的话，点个 star？", "star.go": "点个 star", "star.give": "点个 star", "star.no": "不用了", "star.going": "正在点…", "star.thanks": "已点 star，谢谢", "star.failed": "没能直接点上，可以去 GitHub 网页上点。", "star.open": "打开 GitHub",
  "star.away": "没能点上 star，可以在设置里再试。", "star.title": "在 GitHub 点个 star", "star.sub": "点了才联网，用的是这台电脑上已登录的 gh。没有的话可以去网页上点。",
  "set.about": "关于", "set.version": "版本", "set.local": "扫描和清理都在这台电脑上完成，你的文件和清理记录不会上传。",
  "up.latest": "已经是最新版", "up.never": "还没有检查过更新", "up.checked": "{ago}查过", "up.check": "检查更新", "up.checking": "正在检查更新",
  "up.news": "有新版本", "up.newsReady": "新版已就绪", "up.new": "新版本 {v}", "up.notes": "看看更新了什么", "up.page": "打开下载页", "up.go": "更新",
  "up.loading": "正在下载 {v}", "up.verifying": "正在核对 {v}", "up.ready": "{v} 已经下载好", "up.readySub": "重新打开后就是新版，直接退出也会换上", "up.reopen": "重新打开",
  "up.auto": "自动检查更新", "up.autoSub": "只向 GitHub 问最新的版本号，不发送你的数据",
  "up.err.offline": "连不上 GitHub。看看网络或代理，再试一次。", "up.err.damaged": "下载的安装包有问题，已经丢掉，旧版没动。请再试一次。", "up.err.readonly": "AJK 所在的文件夹不能改动，请从下载页手动换新版。",
  "up.err.moved": "先把 AJK 拖到“应用程序”，从那里打开，就能在这里更新。", "up.err.system": "新版需要更高版本的 macOS。", "up.err.failed": "没有更新成功，旧版照常能用。可以再试一次，或从下载页手动换。",

  "left.title": "AI 干活剩下的", "left.reading": "正在找 AI 干活剩下的", "left.looking": "正在找 AI 剩余…", "sum.set": "已经勾好", "sum.rebuilt": "{n} 项能重新生成", "sum.toBin": "{n} 项放进回收站", "left.lookingWhy": "要对照对话和文件，大约一分钟。", "left.failed": "AI 剩余没查成", "left.none": "没有发现", "left.count": "{n} 项", "left.also": "AI 剩余 {n} 项", "left.placed": "{n} 项，列在各个项目里", "left.gone": "已放进回收站 {n} 项，{size}", "left.all": "全部 {n} 项剩余",
  "left.toBin": "放进回收站 {size}…", "left.more": "AI 还剩下 {size}", "left.morePicked": "AI 还剩下 {size}，已勾 {picked}", "left.only": "AI 剩下 {size}", "left.onlyWhy": "都没勾，看过再选。", "left.onlyPicked": "已勾 {picked}，会放进回收站。", "left.see": "去看看", "left.note": "AJK 判断的，可能看错。只会放进回收站。",
  "left.calm": "{n} 天没用", "left.untouched": "{n} 天没碰", "left.since": "最后用到：{when}", "left.counted": "天数只算你用过 AI 的日子", "left.same": "和 {where} 一样", "left.sameIn": "{where} 里还有一份", "left.unpacked": "已解压到 {where}", "left.sign.undone": "录了没剪完", "left.recent": "{n} 天没用，满 3 天会勾上", "left.idle": "刚用过", "left.mayErr": "{n} 项没有另一份，先看一眼清单。", "left.recheck": "动手前再核对一遍，有变化的不动。", "left.again": "正在再核对一遍", "left.named": "{where} 提到它", "left.etc": "{where} 等 {n} 个文件",
  "left.sign.film": "成片已做好", "left.redo": "删了要重录", "left.redoes": "录屏 {n} 项（{size}），删了要重录。",
  "left.sign.download": "下载的安装包", "left.sign.build": "编译产物", "left.sign.tool": "装来用的工具", "left.sign.newer": "有更新的一份", "left.sign.trial": "试做的", "left.sign.old": "旧版本", "left.sign.temp": "临时文件",
  "left.sign.untold": "交付时没提到", "left.sign.unneeded": "没有文件用到", "left.sign.unused": "没再用过",
  "deep.title": "深入检查", "deep.sub": "比较一个文件夹里的全部内容，找出存了两份的东西", "deep.here": "深入检查这个文件夹", "deep.go": "检查",
  "deep.choose": "选择文件夹…", "deep.show": "查看结果", "deep.watch": "查看进度", "deep.back": "返回清理", "deep.toResult": "返回结果", "deep.again": "再查一次", "deep.other": "检查别的文件夹",
  "deep.head": "看看哪些东西存了两份", "deep.headWhy": "把一个文件夹里的内容全部比较一遍，找出多出来的文件夹、视频和压缩包。只读取，不会改动任何文件。", "deep.pick": "检查哪个文件夹", "deep.pickSub": "文件多时要等几分钟。",
  "deep.reading": "正在检查 {name}", "deep.phase.walk": "正在看有哪些文件", "deep.phase.archives": "正在看压缩包里有什么", "deep.phase.read": "正在读文件内容", "deep.phase.compare": "正在比较", "deep.phase.mentions": "正在找哪里提到了它们",
  "deep.stopped": "检查已取消，没有改动任何文件", "deep.failed": "检查没有完成", "deep.lost": "读不到检查结果", "deep.notes": "检查时的提醒",
  "deep.extra": "{name} 里多出来的内容", "deep.sure": "{n} 项，每项都有一样的内容留下", "deep.open": "另有 {n} 项要你来定", "deep.onlyOpen": "有 {n} 项要你来定", "deep.looked": "检查了 {n} 个文件，共 {size}",
  "deep.none": "没有找到可以建议删除的重复内容", "deep.noneWhy": "Git 跟踪的文件、存了两份的程序和“永不清理”里的内容不会列出。", "deep.count": "有 {n} 项存了两份", "deep.allDone": "都处理完了",
  "deep.sureTitle": "多出来的一份", "deep.sureSub": "勾上的会放进回收站，写着“留下”的那份不动。", "deep.all": "全部 {n} 项", "deep.tick": "把 {name} 放进回收站",
  "deep.openTitle": "你来定", "deep.openSub": "内容有重复，但 AJK 看不出该留哪份。勾上要删的那份，不勾就都留着。",
  "deep.placesTitle": "其他占地方的", "deep.placesSub": "只供查看，AJK 不会动。", "deep.mostly": "最多的是 {type}，占 {share}%",
  "deep.kind.dir": "文件夹", "deep.kind.file": "文件", "deep.kind.archive": "压缩包", "deep.itself": "这个文件夹本身",
  "deep.goes": "删掉", "deep.stays": "留下", "deep.onlyStays": "只能留下", "deep.stayed": "留下了", "deep.inBin": "已放进回收站", "deep.refused": "没有动：{why}", "deep.clash": "和“{name}”的选择冲突，两份会一起没了",
  "deep.why.earlier": "留下的那份更早就在这里", "deep.why.unclear": "分不清哪份在先", "deep.why.renamed": "内容一样，名字不同", "deep.why.unpacked": "压缩包里的每个文件都已经原样解压在那里", "deep.why.packed": "内容在外面都有，但压缩包比它们新，可能是特意打包的，比如要发给别人", "deep.why.equal": "压缩包和文件夹的内容完全一样", "deep.why.inside": "文件夹里的每个文件，压缩包里都有", "deep.why.aside": "另一份在临时文件夹里",
  "deep.mentioned": "有 {n} 处提到它，如 {where}", "deep.moreMentions": "再看几处",
  "deep.toBinAsk": "放进回收站…", "deep.toBin": "放进回收站", "deep.ask": "把 {n} 项放进回收站，共 {size}？", "deep.binWhy": "空间不会马上腾出来，清空回收站后才会。", "deep.recheck": "动手前会把两边都重新读一遍，有变化的不动。",
  "deep.named": "{n} 项在别处被提到，删掉后那里可能会找不到。", "deep.unnamedRest": "没有找到谁提到其余的，但这不代表没有程序在用。", "deep.unnamed": "没有找到提到它们的地方，但这不代表没有程序在用。",
  "deep.moving": "正在放进回收站", "deep.movedNone": "没有放进回收站", "deep.notMoved": "{n} 项没有动", "deep.destroyed": "{n} 项没有进回收站，已经直接删除",
  "deep.err.busy": "AJK 正在扫描、清理或检查，请等它完成。", "deep.err.root": "不能检查这个文件夹。请核对路径，或换一个。", "deep.err.gone": "这次检查的结果已经过期，请再查一次。", "deep.err.empty": "没有选中能放进回收站的项。",

  "time.unknown": "时间未知", "time.now": "刚刚", "time.minutes": "{n} 分钟前", "time.hours": "{n} 小时前", "time.days": "{n} 天前", "time.months": "{n} 个月前",
  "panel.open": "打开 AJK", "panel.quit": "退出", "panel.top": "占用最多的项目",
  "err.offline": "连不上 AJK。如果它已经退出，请重新打开。", "err.broken": "AJK 返回的内容不完整，请重试。", "err.busy": "正在扫描或清理，请等它完成。", "err.http": "操作没有成功，请重试。",
  "protected.added": "已加入永不清理", "saved": "已保存",
};

const en = {
  "tool.brewDownloads": "Downloads only. Homebrew fetches them again when needed.",
  "tool.brewReadOnly": "Size only. No verified downloads to clear.",
  "tool.brewBusy": "Homebrew is using downloads. Skipped if still busy.",
  "sheet.brew": "Clear Homebrew downloads",
  "sheet.brewWhy": "Deleted permanently. Installed apps stay in place. Homebrew downloads files again when needed.",
  "sheet.brewLink": "Also remove 1 link to a download in the cache root or Cask.",
  "sheet.brewLinks": "Also remove {n} links to these downloads in the cache root and Cask.",
  "tool.bunLocal": "Installed packages keep working. Reinstalling offline may fail.",
  "tool.bunLinked": "A project links to the Bun cache. After cleanup, reinstall its dependencies before running it.",
  "tool.busy": "Building or installing. Skipped if still busy at cleanup.",
  "tool.inUse": "Tool running. Skipped if still in use at cleanup.",
  "sheet.busy": "Still in use. Skipping {n} this time",
  "sheet.less": "{size} less",
  "sheet.busyLater": "Not estimated",
  "his.amounts":"{before} · Freed about {after}", "his.noDrop":"No net decrease measured. Files may still be in use or already rebuilt.", "his.compare":"Review each item", "his.pendingEstimate":"No estimate", "his.selectedEstimate":"Estimate {before}",
  "store.model":"Local models", "store.withModels":"Agent data and local models", "keep.model":"Default locations only. Shared files count once. AJK keeps them to avoid another download.",
  "grow.locations": "Show locations", "grow.largest": "Largest files in this category now, sorted by current size",
  "tool.manual": "Start unchecked", "tool.restore": "Use defaults", "set.manualTools": "Tools left unchecked", "set.manualHint": "You can still select them. Only eligible caches are selected by default.",
  "store.images": "Chat images",
  "store.downloads": "Connector downloads",
  "store.output": "Tool output",
  "usage.badTime": "Invalid timestamp",
  "usage.filtered": "Matching project sessions",
  "usage.noMatches": "No matching project sessions",
  "grow.since": "Since {when}",
  "sum.estimate": "Estimated savings",
  "sum.total": "Selectable items occupy {size}",
  "sum.old": "{n} selected. Projects without records have been idle for at least 30 days",
  "sum.shared": "{n} selected, including shared caches or old versions",
  "sheet.cost": "May need a download or rebuild. Offline builds may fail.",
  "sheet.also": "Also prunes metadata and expired runner caches",
  "list.idle": "No agent record, idle for at least 30 days",
  "list.unseen": "No agent record, 30 days of inactivity unconfirmed",
  "sum.protectedOnly": "These items are protected or view only. Expand them to see why.",
  "sum.noRecent": "Choose manually if the idle period is uncertain.",
  "sum.incomplete": "Some activity records for {names} could not be read. Pick related projects manually.",
  "sum.limit": "Only the latest 2,048 folders were checked for {names}",
  "sum.schema": "Unknown database format for {names}. Pick related projects manually.",
  "temp.title": "Temporary test caches", "temp.sub": "in {n} temporary folders, can be made again", "temp.can": "{n} can be made again", "temp.bin": "{n} only go to the Trash", "temp.held": "{n} cannot be cleaned now", "temp.open": "open it to pick one by one", "temp.and": ", ", "temp.byHand": "{n} picked one by one", "temp.alsoByHand": "{n} more picked one by one",
  "temp.selectAll": "Select the {n} items in temporary folders that can be made again, {size}, deleted for good", "temp.selectIn": "Select the {n} items in {dir} that can be made again, {size}, deleted for good", "temp.selectRow": "Select {name} in {dir}, {size}, {way}", "temp.at": "{name} ({path})", "temp.forGood": "deleted for good", "temp.toBin": "moved to the Trash", "temp.trashOnly": "only goes to the Trash, open it to pick one by one", "temp.again": "Found last time, being checked again", "temp.search": "Looking for temporary test caches",
  "temp.looking": "The first time takes a while", "temp.rest": "The rest can be cleaned already", "temp.paused": "Paused. It goes on after the clean-up", "temp.stopped": "Not checked. Please scan again", "temp.waiting": "{size} more still being checked, not cleaned this time",
  "temp.pieces": "{n} places", "temp.others": " and more, {n} kinds", "temp.moreDirs": "Show more, {n} folders left",
  "temp.trash": "To the Trash", "temp.trashWhy": "It could not be checked in full, so it is not ticked for you and only goes to the Trash", "temp.note": "What is ticked for you was checked one by one: it can be downloaded or built again, has been idle for at least a day and is not in use. It is deleted for good.", "temp.noteBin": "What is marked “To the Trash” could not be checked in full, so tick it row by row if you want it gone. It only frees space once you empty the Trash.", "temp.toTrash": "{size} more goes to the Trash and is freed once you empty that",
  "whole.name": "Whole folder", "whole.rest": "everything else", "whole.in": "Holds {list}", "whole.besides": "Besides the caches: {list}", "whole.dependencies": "dependencies", "whole.environments": "virtual environments", "whole.build": "build output", "whole.other": "other files",
  "whole.reports": "reports or notes", "whole.scripts": "scripts", "whole.database": "databases", "whole.sensitive": "keys", "whole.git": "Git commits", "whole.care": "There may be {list} in it. Take a look before you decide.",
  "whole.select": "Move the whole folder {dir} to the Trash, {size}", "whole.open": "open it to pick the whole folder", "whole.on": "the whole folder goes to the Trash", "whole.along": "Goes to the Trash with the whole folder",
  "whole.more": "{size} more not ticked, can go to the Trash as whole folders", "whole.all": "{n} whole folders go to the Trash", "whole.left": "{size} more can go to the Trash if you pick it", "whole.note": "To clear more, open a folder and tick “Whole folder”. Selecting all never includes it.",
  "whole.sheet": "Move whole folders to the Trash", "whole.sheetWhy": "Everything in them goes. Space is only freed once you empty the Trash.", "whole.alongWhy": "{n} caches in there that are not ticked go along. Their {size} is included.", "whole.title": "Move {n} whole folders to the Trash?",
  "tree.title": "Worktrees", "tree.free": "{n} can go right away", "tree.trash": "{n} can go to the Trash", "tree.stay": "{n} cannot be cleaned now",
  "tree.freeHead": "{n} can go right away, {size} in all. Removal cannot be undone. Local branches are kept.", "tree.trashHead": "{n} can go to the Trash, {size} in all. They hold things that are not in Git, so tick them one by one.", "tree.stayHead": "{n} cannot be cleaned now, {size} in all.",
  "tree.select": "Select {name}, {size}, all of it moved to the Trash", "tree.selectAll": "Select the {n} worktrees that can go right away, {size}", "tree.trashWhy": "It holds things that are not in Git, so it is not ticked for you and only goes to the Trash",
  "tree.dirty": "{n} uncommitted files", "tree.unpushed": "{n} unpushed commits", "tree.has": "Holds {list}", "tree.ignored": "Holds what Git ignores: {names}", "tree.andIgnored": ", and what Git ignores: {names}", "tree.some": "{names} and more, {n} in all", "tree.moves": "{has}. All of it goes to the Trash, and you can undo that", "tree.movesOnly": "All of it goes to the Trash, and you can undo that", "tree.kept": "{n} unpushed commits. The local branch is kept",
  "tree.along": "Goes to the Trash with its worktree", "tree.name": "Whole worktree", "tree.recent": "It changed in the last day and holds things that are not in Git. Scan again once it has been idle for a day", "tree.outsideToo": "It is outside the folders AJK scans, too", "tree.unsure": "It holds things that are not in Git, and AJK could not tell when it last changed, so it is left alone",
  "tree.sheet": "Move whole worktrees to the Trash", "tree.sheetWhy": "The whole folder goes, with uncommitted and ignored files. Git keeps its entry locked. After restoring from History or emptying the Trash, verify the lock owner and unlock manually.", "tree.sheetCare": "Space is only freed once you empty the Trash. If you may want to undo this, do not empty it yet.", "tree.sheetTitle": "Move {n} whole worktrees to the Trash?", "tree.sheetKept": "{n} of them have unpushed commits. Their local branches are kept.",
  "rest.trees": "{free} of worktrees can still be cleaned if you pick them", "rest.both": "If you pick them, {free} of worktrees can still be cleaned and {trash} can go to the Trash", "rest.free": "{free} more to pick", "rest.trash": "{trash} more for the Trash if you pick it", "rest.also": "{free} more to pick, {trash} for the Trash", "sum.byHandTrees": "Worktrees are up to you: you can pick them below.",
  "only.title": "Sizes only", "only.sub": "{n} entries AJK does not clean. Open to see why", "only.note": "One can be inside another, so there is no total. What can be cleaned in them is listed above.", "only.alike": "Temporary folders starting with {name}", "only.rest": "Other temporary folders", "only.places": "{n} folders",
  "only.partial": "may be incomplete", "only.partialWhy": "Some of it could not be read, or was changing. There may be more", "only.copy": "Copy the path of {name}", "only.stop": "{why}.", "only.more": "Show more, {n} entries left", "only.morePlaces": "Show more, {n} folders left",
  "sum.more": "Still finding more", "sum.recheck": "Still checking temporary folders", "sum.paused": "Temporary folders not checked yet", "sum.temp": "{n} items selected, {size} of it temporary test caches",
  "sheet.wait": "{n} items not cleaned this time", "sheet.waitWhy": "Found in temporary folders last time, they have to be checked again first. They stay ticked.", "sheet.waitTrash": "{size} of it will go to the Trash.", "sheet.waitStop": "The scan stops for the clean-up. It remembers what it has just checked, and goes on from there.", "sheet.waitTitle": "Scanning again. These can go once that is done", "sheet.waitFailed": "The scan did not finish. Scan again to clean these", "sheet.waitNow": "{now}.", "sheet.stop": "Temporary folders are still being checked. That stops for the clean-up, remembers what it has just checked, and goes on from there.",
  "sheet.temp": "Delete temporary test caches", "sheet.tempWhy": "Checked one by one, idle for at least a day and not in use. Deleted for good. Downloaded or built again when needed, which may not work offline.",
  "sheet.trash": "Move to the Trash", "sheet.trashWhy": "These could not be checked in full, so they only go to the Trash and are not deleted for good. Space is only freed once you empty the Trash.", "sheet.titleNow": "Clean {n} items and free about {size} right away?", "sheet.titleTrash": "Move {n} items to the Trash?", "sheet.goTrash": "Move to the Trash",
  "run.checkLocks": "Some items were put back. Check the remaining locks in History before emptying the Trash.",
  "run.pieces": "{done} of {total} places", "run.places": "places", "run.things": "items", "run.doneAt": "{n} places cleaned", "run.notes": "{n} worktrees are gone, but something is left to look at", "run.along": "{n} items could not be deleted by themselves and went to the Trash with their folder",
  "nav.clean": "Clean up", "nav.history": "History", "nav.settings": "Settings", "nav.label": "Pages",
  "act.rescan": "Scan again", "act.scan": "Scan", "act.cancel": "Cancel", "act.close": "Close", "act.retry": "Try again", "act.add": "Add", "act.remove": "Remove", "act.reveal": "Show in folder", "act.revealNamed": "Show {name} in folder", "act.revealFailed": "Could not show where it is. It may be gone.", "act.explorer": "Open file location", "act.explorerOther": "Open location of the copy that stays", "act.protect": "Never clean", "act.undo": "Undo", "act.done": "Done",

  "sum.cachePicked": "{n} selected. Caches will be downloaded or rebuilt as needed",
  "sum.ready": "Safe to clean", "sum.picked": "Selected",
  "sum.why": "{n} items that can be rebuilt, in projects untouched for 7 days", "sum.whyPicked": "{n} items selected",
  "sum.found": "{size} found", "sum.scanned": "Scanned {ago}",
  "disk.left": "{size} free on disk", "disk.free": "Free", "disk.drive": "{name} went from {a} to {b} free", "disk.total": "Of {total}", "disk.change": "Free space went from {a} to {b}", "disk.note": "Of {total}. Finder shows a little more, because it also counts what the system can clear when needed.",
  "sum.nothing": "Nothing to clean", "sum.nothingWhy": "No dependencies, build output or caches to clean were found in the folders AJK scans.",
  "sum.unread": "AJK could not read which projects {names} used lately, so none of them is ticked for you. You can pick them below.", "sum.unreadElse": "AJK could not read which projects {names} used lately, so the other projects are not ticked for you", "sum.recordsWhy": "No record of an agent using them was found, or they changed recently, so nothing is ticked for you. You can pick them below.",
  "sum.twigs": "{n} branches selected", "sum.quit": "Nothing can be cleaned right now", "sum.quitWhy": "Quit {app}, then scan again to clean {size} of temporary files.",
  "sum.recentOnly": "Nothing selected by default", "sum.recentOnlyWhy": "Everything found changed recently. You can still pick items below.", "sum.byHand": "Only caches and the like were found. They are up to you: you can pick them below.",
  "scan.refresh": "These are the last results. Updating in the background", "scan.title": "Scanning", "scan.soFar": "Found so far", "scan.rest": "Other projects", "scan.found": "{n} items so far", "scan.records": "Reading agent records, {done} of {total}", "scan.measured": "Measuring {done} of {total}", "scan.note": "Read only. No files are changed.", "scan.asking": "macOS may be asking whether AJK can open a folder. Allow it to continue, or AJK skips that folder.",
  "scan.failed": "The scan did not finish", "scan.first": "See how much can be cleaned",
  "run.title": "Cleaning", "run.binning": "Moving to the Trash", "run.progress": "{done} of {total}", "run.freed": "About {size} freed",
  "run.freed": "Space freed", "run.done": "Estimated savings", "run.doneSub": "{n} items cleaned", "run.failedCount": "{n} items were not cleaned", "run.failedAll": "Nothing was cleaned", "run.stopped": "Cleaning stopped early", "run.branches": "{n} branches deleted", "run.trashed": "Moved to the Trash", "run.trashedAlso": "{size} more went to the Trash and is freed once you empty that", "run.trashedAll": "Space is only freed once you empty the Trash", "run.reinstall": "Install dependencies again before you continue. The commands are in History.",
  "run.skipped": "{n} items were skipped", "run.skippedAll": "{n} items were skipped. No files were deleted", "run.skippedWhy": "The files were not deleted and are where they were. To clean them, scan again and pick them again.",
  "left.files": "The rest is not lost. It is here now, but may be incomplete:", "left.filesNext": "If you do not need it, scan again: it will be in the list, and you can clean it once more. If you do, install or build it again.",
  "left.tree": "The files in it were not touched. They are here now:", "left.treeNext": "Name the folder {name} again, and you can carry on. Until then do not delete it. A folder next to it that ends in .rollback is a copy of it, so keep that too.",
  "place.copy": "Copy path", "place.copied": "Copied", "place.copiedMac": "Copied. In Finder, press ⇧⌘G and paste to open it", "place.copiedWindows": "Copied. Paste it into the address bar of File Explorer to open it", "place.notCopied": "Could not copy. The path is selected, so you can copy it yourself",
  "place.before": "Where it was", "place.maybe": "It may be in", "place.repo": "Its repository", "place.bin": "the Recycle Bin",

  "kind.dependency": "Dependencies", "kind.build": "Build output", "kind.worktree": "Worktrees", "kind.test": "Test output", "kind.cache": "Tool caches", "kind.agent-file": "Files written by agents", "kind.agent": "Old agent versions and caches",
  "kind.tool-cache": "Tool cache", "kind.duplicate": "Duplicate", "kind.leftover": "Left by AI",
  "kind.filterOn": "Show only {kind}", "kind.of": "{a} selected of {b}",

  "list.search": "Search projects or paths", "list.group": "Group by", "list.sort": "Sort by",
  "group.none": "Not in a project",
  "cache.title": "Developer tool caches", "cache.sub": "shared by every project, downloaded again when needed",
  "tool.npm": "npm", "tool.npm-t3": "npm (bundled with T3)", "tool.npm-t3-codex": "npm (bundled with T3)", "tool.pnpm": "pnpm store {v}", "tool.yarn": "Yarn", "tool.bun": "Bun", "tool.pip": "pip", "tool.go": "Go build cache", "tool.go-mod": "Go modules", "tool.note.go-mod": "Builds may fail offline afterwards", "tool.note.pnpm": "pnpm only removes what no project uses, so less than this will be freed", "tool.note.bun": "Dependencies may need installing again",
  "tool.npx": "npx copies", "tool.npx-t3": "npx copies (bundled with T3)", "tool.npx-t3-codex": "npx copies (bundled with T3)", "tool.uv": "uv", "tool.brew": "Homebrew",
  "tool.cargo-registry-cache": "Cargo downloads", "tool.cargo-registry-src": "Cargo dependency sources", "tool.cargo-checkouts": "Cargo Git dependencies", "tool.xcode-derived": "Xcode build data", "tool.gradle": "Gradle cache", "tool.playwright": "Playwright browsers",
  "tool.note.cargo-registry-cache": "Packages it has downloaded. Downloaded again when needed", "tool.note.cargo-registry-src": "Sources unpacked from those packages. Unpacked or downloaded again when needed", "tool.note.cargo-checkouts": "Dependencies fetched from Git repositories. Fetched again when needed", "tool.note.gradle": "Shown for its size only. Every Gradle project shares it, and what is unused cannot be told apart, so AJK leaves it alone", "tool.note.playwright": "Shown for its size only. These are browsers for running tests, and other projects may still use them, so AJK leaves them alone",
  "xcode.why": "Xcode makes this build data and its index again, so the next build takes longer. The projects themselves are not touched.", "xcode.at": "project at {path}", "xcode.was": "project was at {path}", "xcode.gone": "project is gone", "cache.subBuilds": "downloaded or made again when needed",
  "tool.note.npx": "Left by MCP servers and commands you ran. Downloaded again the next time they run", "tool.note.uv": "This is all it takes. Only what is not in use is cleared, and how much that frees is known afterwards, so it is not counted as cleanable", "tool.note.brew": "Shown for its size only. Homebrew’s own clean-up also removes old versions of apps and cannot be limited to the cache, so AJK leaves it alone",
  "cache.subStill": "shared by every project, shown for their size only",
  "own.title": "Old agent versions and caches", "own.can": "cleanable", "own.sub": "deleted for good, this cannot be undone", "own.subStill": "None can be cleaned. Open to see why", "own.some": "{n} cannot be cleaned", "own.none": "cannot be cleaned", "own.versions": "{n} old versions", "own.caches": "{n} caches", "own.kept": "The version in use and the one before it are kept, and are not listed here.",
  "own.version": "Old version {v}", "own.Cache": "Web cache (Cache)", "own.Code Cache": "Script cache (Code Cache)", "own.GPUCache": "Graphics cache (GPUCache)", "own.node_modules": "Its own dependencies (node_modules)", "own.blob_storage": "Temporary files (blob_storage)",
  "own.note.Cache": "Web content the {app} app has stored. Downloaded again afterwards, so the app may open a little slower next time", "own.note.Code Cache": "Web scripts the {app} app has prepared in advance. Made again afterwards, so the app may open a little slower next time", "own.note.GPUCache": "Graphics data the {app} app keeps for drawing its windows. Made again afterwards", "own.note.node_modules": "Dependencies {app} downloaded for itself. Downloaded again when needed, so it may not work offline",
  "later.takes": "takes {size}", "later.known": "known afterwards", "later.figure": "You will see how much once it is done", "later.only": "you will see how much once it is done", "later.also": "plus {names}, known afterwards", "later.picked": "{n} items selected. How much {names} frees is known afterwards", "later.sum": "{size}, plus {names}", "later.freed": "{size} of it from {name}", "later.none": "{name} found nothing unused, so nothing was freed",
  "group.project": "Project", "group.agent": "Agent", "group.kind": "Kind", "sort.size": "Largest", "sort.idle": "Longest idle",
  "list.items": "{n} items", "list.none": "Nothing matches", "list.clearFilter": "Clear filters",
  "list.workedHere": "{agents} worked here", "list.unknownAgent": "Unknown source",
  "list.selectGroup": "Select everything in {name}", "list.selectItem": "Select {name}",
  "list.included": "Removed with its worktree", "list.estimate": "{content} in total. The rest is shared with other copies and frees nothing.", "list.partial": "size incomplete", "list.branch": "branch {name}", "list.detached": "not on a branch",
  "made.install": "installed by {agent}", "made.build": "built by {agent}", "made.test": "from tests {agent} ran", "made.venv": "made by {agent}", "made.proof": "It appeared while {agent} was running a matching command in this project ({when})", "made.place": "It is in a worktree of {agent}", "made.unsure": "unknown source",
  "list.noRecord": "No record of an agent here, so nothing is ticked for you",
  "find.title": "Is a project missing?", "find.sub": "Add the folder it is in, and AJK will look there.", "find.personal": "{n} folders you opened recently are in Desktop, Documents or Downloads, where AJK does not look by default.", "find.add": "Add folder…", "find.look": "Look there too", "find.added": "Added. Scanning now",
  "list.active": "in progress", "list.activeWhy": "This project changed in the last 7 days. You will need to install or build again right away.", "list.restore": "restore with {cmd}", "list.restoreIn": "restore with {cmd} in {dir}", "list.noRestore": "No list of dependencies. You may not get the same versions back.", "list.merged": "merged into {into}",
  "branch.title": "Old branches left by agents", "branch.sub": "{n} branches, {m} already merged", "branch.subNone": "{n} branches, none merged. For your information.", "branch.unmerged": "Not merged. For your information.", "branch.unknown": "Could not tell whether it is merged. For your information.", "branch.all": "Select every merged branch", "branch.picked": "{n} branches",
  "held.title": "In use by a program", "held.sub": "{n} items, about {size}. Stop the program and they can be cleaned", "held.by": "In use by {names}, started {ago}", "held.byOnly": "In use by {names}", "held.many": "{name} and others ({n} programs)", "held.since": "Started {ago}", "held.stop": "Stop…", "held.subLater": "{n} items. Stop the program and they can be cleaned",
  "stop.looking": "Finding out what is using it", "stop.lookingSub": "This takes a moment", "stop.title": "Stop {name}?", "stop.titleMany": "Stop these {n} programs?", "stop.go": "Stop",
  "stop.startedBy": "Started by {name}, which may still need it.", "stop.orphan": "It runs in the background without a window. It was probably left running.", "stop.inside": "This program is inside the folder to be cleaned. You will have to build it again before you can open it.",
  "stop.unsaved": "If anything in it is not saved yet, save it first.", "stop.after": "AJK then checks the folder again and ticks it. Nothing is deleted until you choose Clean.",
  "stop.stopping": "Waiting for it to quit", "stop.stoppingSub": "This takes 10 seconds at most", "stop.forcing": "Forcing it to stop",
  "stop.alive": "{names} did not quit", "stop.aliveSub": "It may be waiting for you to save, so look at its window first. Force stop loses anything not saved.", "stop.aliveBack": "It may still be finishing something, so you can wait longer. Force stop ends it at once.", "stop.wait": "Wait longer", "stop.force": "Force stop",
  "stop.failed": "{names} could not be stopped", "stop.failedSub": "Restart your Mac and try again.", "stop.taken": "A program is using it again. It may have restarted by itself.", "stop.changed": "The programs using it have just changed. Please look again.",
  "stop.yours": "You need to close this yourself", "stop.again": "Look again", "stop.unknown": "Could not tell which program it is", "stop.unknownSub": "This folder is still in use, but the system does not say by what. Look again later, or restart your Mac.", "stop.kept": "Nothing is using it now, but it still cannot be cleaned", "stop.done": "Ticked and ready to clean, about {size}", "stop.doneLater": "Ticked and ready to clean",
  "stop.why.system": "This is part of macOS and is usually done after a while.", "stop.why.self": "AJK itself is using it.", "stop.why.terminal": "A terminal window is open in this folder. Close that window.", "stop.why.editor": "Close this project in {name}.", "stop.why.agent": "{name} is working here. Wait until it is done, or end that session.", "stop.why.other_user": "This program belongs to another user of this Mac.", "stop.why.unknown": "AJK cannot tell what this program is, so it leaves it alone.", "stop.why.other": "AJK can stop this one once the others are closed.",
  "prot.title": "Protected, never cleaned", "prot.sub": "{n} items. Open to see why.", "prot.inside": "Something inside cannot be cleaned: {why}", "prot.halfway": "Left over from a clean-up that did not finish. {why}. Look through it and back up the files you need, then deal with the folder yourself", "prot.renamed": "{why}. Its folder was renamed for a check and could not be named back", "prot.partly": "Not all of it was deleted, and some may be gone already: {why}. Main repository {main}, branch {branch}, commit {commit}",
  "state.missing-main": "Its main repository is not where it was. It may have been deleted or moved. This folder may hold the only copy of code that was never committed, so open it and copy out what you want to keep.",
  "state.registration-only": "The folder is gone. Only an entry in Git is left. It takes next to no space and does no harm. If you have just moved it to the Trash, undoing that needs the entry, so leave it alone.", "state.prune": "To clear it, run this in {dir}. Other entries like it in that repository are cleared too:",
  "state.left": "Claude Code left this lock and has quit. It is unlocked first, then removed", "state.locked": "It is locked, so Git will not remove it.", "state.lockReason": "Reason given: ", "state.lockNone": "No reason was given.",
  "state.running": "Something is using it now, so leave it locked. Scan again once that is done.", "state.runningBy": "In use by {names}, so leave it locked. Scan again once that is done.", "state.unknown": "AJK could not tell whether anything is using it, so leave it locked. Scan again in a while.", "state.stopped": "Nothing was found using it.", "state.unlock": "Make sure nobody is, then run this in {dir} to unlock it, and scan again:",
  "cmd.copy": "Copy command", "cmd.copied": "Copied. In Terminal, go to that folder, paste and press Return", "cmd.notCopied": "Could not copy. The command is selected, so you can copy it yourself",
  "records.title": "Agent sessions and logs", "records.sub": "{size} in total. You may need them later, so AJK only shows the size and never cleans them", "records.files": "{n} files",
  "store.title": "Agents’ own data", "store.view": "view only", "store.sub": "{takes}, not counted as cleanable. You may need it later, so AJK only shows it and never deletes it", "store.takes": "Takes {size}", "store.least": "Takes at least {size}", "store.blank": "Size unknown",
  "store.session": "Sessions", "store.log": "Logs", "store.snapshot": "Snapshots", "store.vm": "Virtual machine", "store.database": "Database", "store.other": "Other", "store.rest": "other data",
  "store.note.session": "Past conversations, needed to pick one up again or look something up", "store.note.log": "Details written down while it ran, for finding out what went wrong", "store.note.snapshot": "Copies kept before files were changed, so you can go back", "store.note.vm": "The virtual computer it works in. It may hold files that are nowhere else", "store.note.database": "Where it keeps its own data", "store.note.other": "Other data it keeps for itself",
  "store.blob": "Temporary files",
  "usage.view": "sizes only", "usage.sub": "Sessions, databases, logs and the like. Open to see how much each takes", "usage.subLeast": "Some of it could not be read, so there may be more. Open to see what", "usage.none": "Found no sessions, logs or databases kept by agents",
  "usage.how": "View", "usage.agent": "By agent", "usage.project": "Sessions by project", "usage.when": "Period", "usage.7d": "Last 7 days", "usage.30d": "Last 30 days", "usage.all": "All", "usage.reading": "Reading…",
  "usage.sum.7d": "Sessions changed in the last 7 days{takes}", "usage.sum.30d": "Sessions changed in the last 30 days{takes}", "usage.sum.all": "All sessions{takes}", "usage.takes": " take {size}", "usage.least": " take at least {size}", "usage.blank": ", size unknown", "usage.until": "as of {when}", "usage.renewing": "as of {when}, scanning again now",
  "usage.no.7d": "No session changed in the last 7 days", "usage.no.30d": "No session changed in the last 30 days", "usage.no.all": "Found no sessions", "usage.undated": "{n} more files are left out, because nothing says when they changed", "usage.touched": "changed {ago}", "usage.untold": "unknown when it changed",
  "usage.moreProjects": "Show more, {n} projects left", "usage.moreFiles": "Show more, {n} files left", "usage.morePlaces": "Show more, {n} places left", "usage.noFiles": "No files",
  "usage.unassigned": "Sessions of no known project", "usage.counted": "{why} ({n})", "usage.shared": "Shared databases", "usage.always": "same for every period", "usage.sharedWhy": "They hold all projects together, so they cannot be split by project",
  "usage.why.no_project": "names no project", "usage.why.unsupported": "this kind of record names no project", "usage.why.header_limit": "its beginning is too long to find the project", "usage.why.unreadable": "its beginning could not be read", "usage.why.ambiguous": "names more than one project", "usage.why.other": "no telling which project",
  "usage.gone": "It is no longer in this result", "usage.err.busy": "A clean-up is running. You can look once it is done", "usage.err.usage_expired": "The result has just changed. Please try again", "usage.err.failed": "Could not be read. The total above still holds",
  "usage.issue.denied": "AJK is not allowed to read some of it, so the size is incomplete", "usage.issue.io": "Some files could not be read, so the size is incomplete", "usage.issue.limit": "There are too many files to count them all, so the size is incomplete", "usage.issue.unsafe": "Some places are not ordinary folders, or are in a cloud-synced one. AJK did not read them, so the size is incomplete", "usage.issue.symlink": "Some folders are only links to somewhere else. AJK did not follow them, so what is there is not counted", "usage.issue.other": "Some of it could not be read, so the size is incomplete",
  "usage.toTick": "Go and tick it", "usage.toRow": "Go to it",
  "keep.session": "Past conversations. You need them to pick one up again or look something up, so AJK leaves them alone", "keep.log": "Details written down while it ran. You need them to find out what went wrong, so AJK leaves them alone", "keep.snapshot": "Copies kept before files were changed. You need them to go back, so AJK leaves them alone", "keep.vm": "The virtual computer it works in. It may hold files that are nowhere else, so AJK leaves it alone", "keep.database": "Where it keeps its own data. Once deleted it may be lost for good, so AJK leaves it alone", "keep.other": "Data it keeps for itself. No telling what would be lost with it, so AJK leaves it alone",
  "blob.note": "Temporary files {app} stored while showing pictures", "blob.noteReopen": "Temporary files {app} stored while showing pictures. Opening {app} again usually clears them too", "blob.care": "Deleted for good, this cannot be undone. {app} has to be quit first",
  "blob.ready": "You can clean it by hand: tick it under “Old agent versions and caches”", "blob.running": "{app} is running, so it cannot be cleaned now. Quit it, then scan again", "blob.busy": "Something is using files in it, so it cannot be cleaned now. Once that is done, scan again", "blob.unknown": "AJK could not tell whether {app} is running, or could not measure all of it, so it is left alone for now. Scan again in a while", "blob.invalid": "It holds something that does not look like a temporary file. You may have put it there, so it is left alone", "blob.protected": "It is on your Never clean list or protected in another way, so it is left alone", "blob.unverified": "How this version of {app} uses it has not been verified, so AJK only shows the size",
  "size.unknown": "size unknown", "size.least": "at least {size}",
  "report.title": "Files written by agents", "report.sub": "{n} files, for your information. AJK never deletes them.",

  "bar.picked": "{n} selected", "bar.none": "Nothing selected", "bar.reset": "Reset", "bar.clear": "Clear", "bar.clean": "Clean up…",

  "sheet.title": "Clean {n} items and free about {size}?", "sheet.checking": "Checking {n} items again", "sheet.checkingSub": "Making sure nothing changed and nothing is in use", "sheet.checkingCargo": "The sources Cargo keeps are compared package by package, which can take a while", "sheet.checked": "{done} of {total}",
  "sheet.permanent": "Delete", "sheet.permanentWhy": "Dependencies, build output and test output. You will need to install, build or test again. This cannot be undone.",
  "sheet.cache": "Clear tool caches", "sheet.cacheWhy": "Cleared with each tool's own command. Downloaded again when needed. This cannot be undone.",
  "sheet.own": "Delete old agent versions and caches", "sheet.ownWhy": "Deleted for good. This cannot be undone.", "sheet.ownVersions": "The version in use and the one before it are kept.", "sheet.ownCaches": "Caches are downloaded or made again later.", "sheet.ownBlob": "{app} has to be quit before its temporary files can go.", "sheet.ownReopen": "Opening it again usually clears them too.",
  "sheet.cargo": "Delete Cargo caches", "cargo.both": "The sources are checked against the downloads. Clear only the downloads, and the sources can no longer be cleaned. To clean the sources too, clear both together.", "sheet.cargoWhy": "Deleted for good. This cannot be undone. Downloaded again when needed, so builds may fail offline.", "sheet.xcode": "Delete Xcode build data", "sheet.xcodeWhy": "Deleted for good. This cannot be undone. Xcode makes it again, so the next build takes longer. The projects themselves are not touched.",
  "sheet.worktree": "Remove worktrees", "sheet.unlock": "{n} of them are still locked. Claude Code left the locks and has quit. Once you confirm, they are unlocked first and then removed.", "sheet.unlockAll": "All {n} are still locked. Claude Code left the locks and has quit. Once you confirm, they are unlocked first and then removed.", "sheet.unlockFirst": "unlock first", "sheet.worktreeWhy": "Commits stay in the repository, but agent sessions tied to a worktree may not resume. Remote status is from your local records. This cannot be undone.",
  "sheet.changed": "What has changed is no longer ticked. Tick it again in the list if you still want it gone.", "sheet.dropped": "{n} items will be left alone after the new check", "sheet.go": "Clean {size}", "sheet.empty": "None of the selected items can be cleaned now", "sheet.expired": "The check has expired. Please confirm again.", "sheet.renewed": "There is a newer list. Checking only what you selected", "sheet.moved": "Things have changed since the scan. Scan again, then choose once more.",
  "sheet.active": "You are still working on these", "sheet.activeWhy": "{names}. You will need to install or build again before you continue.", "sheet.noRestore": "{n} items have no list of dependencies. You may not get the same versions back.", "sheet.notice": "{n} items: {why}.",
  "sheet.branches": "Delete branches", "sheet.branchesWhy": "Their changes are already in the default branch. Only the local branch goes, and you can undo this from History.", "sheet.branchTitle": "Delete {n} branches?", "sheet.branchGo": "Delete {n} branches",
  "sheet.more": "{n} more",
  "sheet.titleLater": "Clean {n} items?", "sheet.titleAlso": "Clean {n} items and free about {size}, plus {names}?", "sheet.goLater": "Clean {n} items", "sheet.cachePart": "Clean tool caches", "sheet.cacheOwn": "Cleaned with {names}’s own command. Downloaded again when needed. This cannot be undone.", "sheet.cacheLater": "{names} only clears what is not in use. How much that frees is known afterwards.",

  "his.empty": "No clean-ups yet", "his.emptySub": "Everything you clean is recorded here.", "his.freed": "About {size} freed", "his.items": "{n} items", "his.failed": "{n} failed", "his.incomplete": "Interrupted",
  "his.undoVerify": "Folder put back, verification pending", "his.undoing": "Undoing", "his.undone": "Put back", "his.undoFailed": "Not all of it was put back. See why under this clean-up", "his.undoNone": "Nothing was put back", "his.undoLost": "Undo stopped part way", "his.back": "{size} put back", "his.branchBack": "Branch restored", "his.backAlong": "It is back with the whole folder", "his.undoSome": "Only some of it was put back", "his.undoOther": "It could not be put back, and no reason was given. It should still be in the Trash, so please look there", "his.total": "Estimated total savings", "his.handled": "Handled in total", "his.did": "{size} handled", "his.didItem": "{before} · {after} handled", "his.unsure": "Some of it may only have gone to the Trash", "his.binned": "{size} moved to the Trash", "his.alsoBinned": "{size} more moved to the Trash", "his.sumDone": "{size} handled in {n} clean-ups", "his.inTrash": "Moved to the Trash. It takes its room until you empty that", "his.toTrash": "{before} · Moved to the Trash. It takes its room until you empty that", "his.runs": "{n} clean-ups", "his.title": "Clean-ups", "his.sum": "About {size} freed in {n} clean-ups", "his.none": "No space freed yet", "his.records": "{n} records", "his.sumNone": "No space freed yet, {n} records", "his.idle": "Not cleaned",
  "grow.title": "Added in {n} days", "grow.none": "Nothing added in {n} days", "grow.short": "{size} added in {n} days", "grow.cleaned": "{size} cleaned", "grow.more": "{size} more than before", "grow.less": "{size} less than before", "grow.top": "Growing most", "grow.agentsSub": "How sessions, logs, snapshots and the like have changed. This is for your information: AJK never deletes them, and they do not count as cleanable.", "grow.usageSub": "How sessions, databases, temporary files and the like have changed. These are sizes only, and do not count as cleanable.", "grow.now": "now {size}", "grow.mostly": "growth mostly from {kind}", "grow.up": "up {size} in {n} days", "grow.down": "down {size} in {n} days", "grow.spike": "growing fast", "grow.chart": "Space taken over time",
  "his.noDetail": "No item records for this run", "his.skipped": "Skipped, not deleted. {why}", "his.skips": "{n} skipped", "his.untouched": "It is still where it was", "his.gone": "It is gone", "his.replaced": "The old one is gone. What is here now is new, so there is nothing to do", "his.cache": "The clean-up stopped part way. What is missing is downloaded again, so there is nothing to do", "his.unclear": "The clean-up stopped here. You can open the place and look",
  "his.pending": "{n} items to check", "his.pendingTitle": "AJK cannot tell whether these {n} items were deleted", "his.pendingWhy": "The clean-up was cut short here, and AJK never got an answer. Please open the places below and look. AJK does not move anything by itself, and Undo leaves these alone.",
  "check.files": "Please look in both places. If there is something where it was, it may have been installed later. The other place holds what is left, which may be incomplete: scan again and clean it once more, or install or build it again if you need it.", "check.plain": "Please look where it was. The files there may be incomplete, or may have been installed later. If you need them, it is safest to install or build them again.",
  "check.trash": "Please look in both places. If there is something where it was, it may have been installed later. The other place holds the old one. To keep it, move it back yourself. First make sure there is no folder of the same name where it was.",
  "check.tree": "Open it and see whether the files are all there. What was committed is still in the repository.", "check.treeMoved": "Please look in both places and see whether the files are all there. If there is nothing where it was, name the folder in the other place {name} again. What was committed is still in the repository.",
  "check.branch": "See whether the repository still has this branch. If not, nothing is lost: its changes are in the default branch.", "check.cache": "This is a tool's own cache. What is missing is downloaded again, so there is nothing to do.",
  "his.auto": "automatic", "his.branch": "branch {name}", "his.broken": "History could not be read", "his.brokenSub": "Cleaning still works, but past runs cannot be shown or undone for now.",

  "set.look": "Appearance", "set.theme": "Theme", "set.lang": "Language", "opt.system": "System", "opt.light": "Light", "opt.dark": "Dark",
  "set.roots": "Folders to scan", "set.rootsSub": "AJK only looks in these folders. Projects your agents worked in or your editor opened are added for you.", "set.rootPath": "Folder path", "set.pick": "Choose…",
  "src.default": "Default", "src.user": "Added by you", "src.agent": "Used by {agents}", "src.home": "In your home folder", "src.editor": "Opened in {apps}", "src.seen": "Seen before",
  "set.more": "{n} more found automatically", "set.personal": "Desktop, Documents and Downloads", "set.personalSub": "Not scanned by default. macOS will ask for your permission.", "set.personalSkipped": "{n} folders you opened recently are in there and have not been scanned. macOS will ask for your permission.", "set.personalDenied": "macOS does not let AJK read {names}. You can allow it in System Settings › Privacy & Security › Files and Folders.", "place.Desktop": "Desktop", "place.Documents": "Documents", "place.Downloads": "Downloads",
  "set.protect": "Never clean", "set.protectSub": "These projects and folders are never touched.", "set.protectNone": "Nothing here yet. You can also add a project from the clean-up list.",
  "set.agents": "Agents", "set.agentsSub": "Turn one off to stop looking for what it leaves behind.",
  "set.remind": "Reminders", "set.remindSub": "Scan regularly and notify you when junk piles up. This only reminds you and deletes nothing.", "set.remindAgents": "You are also told when an agent’s own data suddenly grows within a day.", "set.interval": "Scan", "set.threshold": "Remind me above", "set.lowDisk": "Remind me when the disk is nearly full", "set.lowDiskSub": "Only when room is short and there is something to clean",
  "unit.hours": "Every {n} hours", "unit.day": "Every day", "unit.week": "Every week", "unit.twoWeeks": "Every 2 weeks", "unit.month": "Every month", "unit.days": "{n} days",
  "auto.title": "Automatic clean-up", "auto.sub": "Only dependencies, build output and test output that can be made again. Never worktrees, branches or tool caches. You are told first, nothing is removed for at least a day, and only what you were told about goes.", "auto.web": "Runs only while the desktop app is open.",
  "auto.interval": "How often", "auto.idle": "Project untouched for", "auto.next": "Next check", "auto.last": "Last clean-up", "auto.skipped": "Last time nothing was cleaned",
  "auto.pending": "{n} items, about {size}, will be cleaned automatically after {when}", "auto.pendingSub": "Projects you touch before then are left alone", "auto.show": "Show them", "auto.cancel": "Not this time", "auto.cancelled": "Nothing will be cleaned this time", "auto.list": "{n} items to be cleaned automatically",
  "star.ask": "You just got {size} back. If AJK helped, would you give it a star?", "star.go": "Star on GitHub", "star.give": "Star", "star.no": "No thanks", "star.going": "Starring…", "star.thanks": "Starred. Thank you!", "star.failed": "That did not go through. You can star it on the GitHub page instead.", "star.open": "Open GitHub",
  "star.away": "The star did not go through. You can try again in Settings.", "star.title": "Star AJK on GitHub", "star.sub": "Goes online only when you press it, using the gh already signed in on this computer. Without gh, you can star it on the GitHub page.",
  "set.about": "About", "set.version": "Version", "set.local": "Scanning and cleaning happen on this computer. Your files and records are not uploaded.",
  "up.latest": "AJK is up to date", "up.never": "Not checked for updates yet", "up.checked": "Checked {ago}", "up.check": "Check for updates", "up.checking": "Checking for updates",
  "up.news": "Update", "up.newsReady": "Update ready", "up.new": "{v} is available", "up.notes": "What’s new", "up.page": "Open download page", "up.go": "Update",
  "up.loading": "Downloading {v}", "up.verifying": "Checking {v}", "up.ready": "{v} is ready", "up.readySub": "Reopen AJK to use it. Quitting installs it too.", "up.reopen": "Reopen",
  "up.auto": "Check for updates automatically", "up.autoSub": "Only asks GitHub for the latest version number. None of your data is sent.",
  "up.err.offline": "Could not reach GitHub. Check your network or proxy and try again.", "up.err.damaged": "Something was wrong with the download, so it was thrown away. Your current version is untouched. Please try again.", "up.err.readonly": "The folder AJK is in cannot be changed. Get the new version from the download page instead.",
  "up.err.moved": "Move AJK to Applications and open it from there. Then it can update itself here.", "up.err.system": "The new version needs a newer macOS.", "up.err.failed": "The update did not work. Your current version is fine. Try again, or get it from the download page.",

  "left.title": "Left behind by AI", "left.reading": "Looking for what AI left behind", "left.looking": "Looking for what AI left…", "sum.set": "Ticked and ready", "sum.rebuilt": "{n} can be rebuilt", "sum.toBin": "{n} for the recycle bin", "left.lookingWhy": "It goes through conversations and files, for about a minute.", "left.failed": "Could not look for what AI left", "left.none": "Found nothing", "left.count": "{n} items", "left.also": "{n} left by AI", "left.placed": "{n} items, listed with their projects", "left.gone": "{n} items, {size}, in the recycle bin", "left.all": "All {n} leftovers",
  "left.toBin": "Recycle {size}…", "left.more": "AI left {size} more", "left.morePicked": "AI left {size} more, {picked} ticked", "left.only": "AI left {size} behind", "left.onlyWhy": "Nothing is ticked. Look, then choose.", "left.onlyPicked": "{picked} ticked, for the recycle bin.", "left.see": "Show them", "left.note": "AJK can be wrong here. It only goes to the recycle bin.",
  "left.calm": "unused for {n} days", "left.untouched": "not touched for {n} days", "left.since": "Last used on {when}", "left.counted": "Only days on which you used AI count", "left.same": "same as {where}", "left.sameIn": "another one is in {where}", "left.unpacked": "unpacked to {where}", "left.sign.undone": "never cut into a film", "left.recent": "unused for {n} days, ticked after 3", "left.idle": "just used", "left.mayErr": "{n} have no other copy. Look through the list first.", "left.recheck": "Everything is checked again first. What has changed stays.", "left.again": "Checking once more", "left.named": "Named in {where}", "left.etc": "{where} and others, {n} files in all",
  "left.sign.film": "the film is done", "left.redo": "needs re-recording", "left.redoes": "{n} recordings ({size}) can only be made again.",
  "left.sign.download": "downloaded installer", "left.sign.build": "build output", "left.sign.tool": "installed tool", "left.sign.newer": "a newer one exists", "left.sign.trial": "a trial", "left.sign.old": "old version", "left.sign.temp": "temporary",
  "left.sign.untold": "not handed over", "left.sign.unneeded": "no file uses it", "left.sign.unused": "not used since",
  "deep.title": "Deep check", "deep.sub": "Compares everything in one folder and finds what is stored twice", "deep.here": "Deep check this folder", "deep.go": "Check",
  "deep.choose": "Choose folder…", "deep.show": "Show result", "deep.watch": "Show progress", "deep.back": "Back to clean-up", "deep.toResult": "Back to the result", "deep.again": "Check again", "deep.other": "Check another folder",
  "deep.head": "See what is stored twice", "deep.headWhy": "Compares everything in one folder and finds extra folders, videos and archives. Read only. No files are changed.", "deep.pick": "Which folder", "deep.pickSub": "This takes a few minutes when there are many files.",
  "deep.reading": "Checking {name}", "deep.phase.walk": "Looking through the files", "deep.phase.archives": "Looking into archives", "deep.phase.read": "Reading the files", "deep.phase.compare": "Comparing", "deep.phase.mentions": "Looking for places that name them",
  "deep.stopped": "Check cancelled. No files were changed.", "deep.failed": "The check did not finish", "deep.lost": "Could not read the result", "deep.notes": "Notes from this check",
  "deep.extra": "Extra copies in {name}", "deep.sure": "{n} items, each with the same content staying", "deep.open": "{n} more are up to you", "deep.onlyOpen": "{n} items are up to you", "deep.looked": "{n} files checked, {size} in total",
  "deep.none": "Found nothing AJK can suggest deleting", "deep.noneWhy": "Files tracked by Git, programs stored twice and anything under Never clean are left out on purpose.", "deep.count": "{n} items are stored twice", "deep.allDone": "All dealt with",
  "deep.sureTitle": "Extra copies", "deep.sureSub": "What you tick goes to the recycle bin. The copy marked “Stays” is left alone.", "deep.all": "All {n} items", "deep.tick": "Move {name} to the recycle bin",
  "deep.openTitle": "Up to you", "deep.openSub": "These overlap, but AJK cannot tell which one to keep. Tick the one that should go, or leave both.",
  "deep.placesTitle": "Other large places", "deep.placesSub": "For your information. AJK leaves them alone.", "deep.mostly": "Largest type: {type}, {share}%",
  "deep.kind.dir": "Folder", "deep.kind.file": "File", "deep.kind.archive": "Archive", "deep.itself": "The checked folder itself",
  "deep.goes": "Goes", "deep.stays": "Stays", "deep.onlyStays": "Has to stay", "deep.stayed": "Kept", "deep.inBin": "In the recycle bin", "deep.refused": "Left alone: {why}", "deep.clash": "Clashes with your choice for {name}. Both copies would go.",
  "deep.why.earlier": "The copy that stays was here first", "deep.why.unclear": "No telling which was here first", "deep.why.renamed": "Same content, different names", "deep.why.unpacked": "Every file in the archive is already unpacked there", "deep.why.packed": "All of it also lies outside, but the archive is newer. It may have been packed on purpose, for instance to send to someone", "deep.why.equal": "The archive and the folder hold exactly the same", "deep.why.inside": "The archive has every file of the folder", "deep.why.aside": "The other copy is in a temporary folder",
  "deep.mentioned": "Named in {n} places, such as {where}", "deep.moreMentions": "Show more",
  "deep.toBinAsk": "Move to recycle bin…", "deep.toBin": "Move to recycle bin", "deep.ask": "Move {n} items, {size}, to the recycle bin?", "deep.binWhy": "Room is only freed once you empty the recycle bin.", "deep.recheck": "Both sides are read again first. Whatever has changed is left alone.",
  "deep.named": "{n} items are named elsewhere. Whatever names them may no longer find them.", "deep.unnamedRest": "Finding nothing about the rest does not mean nothing uses them.", "deep.unnamed": "No place was found that names them, but that does not mean nothing uses them.",
  "deep.moving": "Moving to the recycle bin", "deep.movedNone": "Not moved to the recycle bin", "deep.notMoved": "{n} items were left alone", "deep.destroyed": "{n} items were deleted for good, not kept in the recycle bin",
  "deep.err.busy": "AJK is scanning, cleaning or checking. Please wait for it to finish.", "deep.err.root": "This folder cannot be checked. Check the path or choose another one.", "deep.err.gone": "This result has expired. Please check again.", "deep.err.empty": "Nothing selected can go to the recycle bin.",

  "time.unknown": "unknown time", "time.now": "just now", "time.minutes": "{n} min ago", "time.hours": "{n} h ago", "time.days": "{n} days ago", "time.months": "{n} months ago",
  "panel.open": "Open AJK", "panel.quit": "Quit", "panel.top": "Largest projects",
  "err.offline": "AJK is not responding. If it has quit, open it again.", "err.broken": "AJK sent an incomplete reply. Please try again.", "err.busy": "A scan or clean-up is running. Please wait for it to finish.", "err.http": "That did not work. Please try again.",
  "protected.added": "Added to Never clean", "saved": "Saved",
};

// English needs a second form for one thing.
const one = {
  "tree.freeHead": "1 can go right away, {size}. Removal cannot be undone. Its local branch is kept.", "tree.trashHead": "1 can go to the Trash, {size}. It holds things that are not in Git, so it is only ticked by hand.", "tree.stayHead": "1 cannot be cleaned now, {size}.",
  "tree.selectAll": "Select the 1 worktree that can go right away, {size}", "tree.dirty": "1 uncommitted file", "tree.unpushed": "1 unpushed commit", "tree.kept": "1 unpushed commit. The local branch is kept", "tree.sheetTitle": "Move 1 whole worktree to the Trash?", "run.notes": "1 worktree is gone, but something is left to look at", "tree.sheetKept": "1 of them has unpushed commits. Its local branch is kept.",
  "whole.all": "1 whole folder goes to the Trash", "whole.alongWhy": "1 cache in there that is not ticked goes along. Its {size} is included.", "whole.title": "Move 1 whole folder to the Trash?",
  "temp.sub": "in 1 temporary folder, can be made again", "temp.bin": "1 only goes to the Trash", "temp.selectAll": "Select the 1 item in temporary folders that can be made again, {size}, deleted for good", "temp.selectIn": "Select the 1 item in {dir} that can be made again, {size}, deleted for good", "run.places": "place", "run.things": "item", "sheet.titleNow": "Clean 1 item and free about {size} right away?", "sheet.titleTrash": "Move 1 item to the Trash?", "temp.moreDirs": "Show more, 1 folder left", "only.sub": "1 entry AJK does not clean. Open to see why", "only.places": "1 folder", "only.more": "Show more, 1 entry left", "only.morePlaces": "Show more, 1 folder left", "temp.pieces": "1 place",
  "sum.temp": "1 item selected, {size} of it temporary test caches", "sheet.wait": "1 item not cleaned this time", "run.doneAt": "1 place cleaned", "run.along": "1 item could not be deleted by itself and went to the Trash with its folder",
  "sum.twigs": "1 branch selected",
  "sum.why": "1 item that can be rebuilt, in a project untouched for 7 days", "sum.whyPicked": "1 item selected", "scan.found": "1 item so far", "run.doneSub": "1 item cleaned", "run.failedCount": "1 item was not cleaned", "run.skipped": "1 item was skipped", "run.skippedAll": "1 item was skipped. No files were deleted", "his.pending": "1 item to check", "his.pendingTitle": "AJK cannot tell whether this item was deleted",
  "find.personal": "1 folder you opened recently is in Desktop, Documents or Downloads, where AJK does not look by default.", "set.personalSkipped": "1 folder you opened recently is in there and has not been scanned. macOS will ask for your permission.",
  "sheet.unlock": "1 of them is still locked. Claude Code left the lock and has quit. Once you confirm, it is unlocked first and then removed.", "sheet.unlockAll": "It is still locked. Claude Code left the lock and has quit. Once you confirm, it is unlocked first and then removed.",
  "own.versions": "1 old version", "own.caches": "1 cache",
  "usage.undated": "1 more file is left out, because nothing says when it changed", "usage.moreProjects": "Show more, 1 project left", "usage.moreFiles": "Show more, 1 file left", "usage.morePlaces": "Show more, 1 place left",
  "list.items": "1 item", "records.files": "1 file", "prot.sub": "1 item. Open to see why.", "held.sub": "1 item, about {size}. Stop the program and it can be cleaned", "report.sub": "1 file, for your information. AJK never deletes it.", "sheet.title": "Clean 1 item and free about {size}?", "sheet.checking": "Checking 1 item again", "sheet.dropped": "1 item will be left alone after the new check",
  "branch.subNone": "1 branch, not merged. For your information.", "branch.sub": "1 branch, already merged", "branch.picked": "1 branch", "sheet.noRestore": "1 item has no list of dependencies. You may not get the same versions back.", "sheet.notice": "1 item: {why}.", "sheet.branchTitle": "Delete 1 branch?", "sheet.branchGo": "Delete 1 branch", "run.branches": "1 branch deleted", "auto.pending": "1 item, about {size}, will be cleaned automatically after {when}", "auto.list": "1 item to be cleaned automatically",
  "left.redoes": "1 recording ({size}) can only be made again.",
  "left.count": "1 item", "left.recent": "unused for 1 day, ticked after 3", "left.placed": "1 item, listed with its project", "left.gone": "1 item, {size}, in the recycle bin", "left.all": "1 leftover", "left.mayErr": "1 has no other copy. Look at it first.",
  "deep.sure": "1 item, with the same content staying", "deep.open": "1 more is up to you", "deep.onlyOpen": "1 item is up to you", "deep.count": "1 item is stored twice", "deep.all": "1 item", "deep.looked": "1 file checked, {size} in total", "deep.mentioned": "Named in 1 place, {where}", "deep.ask": "Move 1 item, {size}, to the recycle bin?", "deep.named": "1 item is named elsewhere. Whatever names it may no longer find it.", "deep.notMoved": "1 item was left alone", "deep.destroyed": "1 item was deleted for good, not kept in the recycle bin",
  "later.picked": "1 item selected. How much {names} frees is known afterwards", "sheet.titleLater": "Clean 1 item?", "sheet.goLater": "Clean 1 item", "held.subLater": "1 item. Stop the program and it can be cleaned",
  "his.items": "1 item", "his.runs": "1 clean-up", "his.sum": "About {size} freed in 1 clean-up", "his.sumDone": "{size} handled in 1 clean-up", "his.records": "1 record", "his.sumNone": "No space freed yet, 1 record", "grow.title": "Added in 1 day", "grow.none": "Nothing added in 1 day", "grow.short": "{size} added in 1 day", "grow.up": "up {size} in 1 day", "grow.down": "down {size} in 1 day", "time.days": "1 day ago", "time.months": "1 month ago",
};

// The backend explains protection in Chinese. Known reasons have an English form.
const reasons = [
  [/^构建目录最外层含数据库或旁文件/, "Database or database sidecar file at the top level of the build folder"],
  [/^依赖目录最外层含数据库或旁文件/, "Database or database sidecar file at the top level of the dependency folder"],
  [/^密钥或环境文件/, "Contains keys or an .env file"], [/^Git 跟踪文件/, "Contains files tracked by Git"], [/^正被占用/, "In use by a running program"],
  [/^白名单/, "On your Never clean list"], [/^等待复核/, "Waiting for the next check"], [/^嵌套 Git 仓库/, "Contains another Git repository"], [/^存在未提交或未跟踪改动/, "Has uncommitted changes"],
  [/^未推送或合并状态未知/, "Has commits that may not be pushed"], [/^工作树已锁定/, "Worktree is locked"], [/^存在被 Git 隐藏的本地文件/, "Has local changes hidden from Git"],
  [/^占用状态未知/, "Could not check whether it is in use"], [/^Git 状态未知/, "Could not read Git status"], [/^忽略的非产物/, "Has ignored files that may be your only copy:"],
  [/^大小未知或不完整|^统计不完整|^incomplete measurement/, "Size could not be measured"], [/^包含子模块/, "Contains submodules"], [/^扫描后有改动/, "Changed since the scan"], [/no such file|cannot find|^已经不在了|系统找不到指定的/i, "It is already gone"], [/^项目在上次扫描后有改动/, "The project has changed since the last scan"], [/^项目范围在上次扫描后有变化/, "What belongs to this project has changed since the last scan"], [/^上次扫描后重新生成过/, "Rebuilt since the last scan"], [/^项目正在使用/, "The project is in use"], [/^没有恢复依据了/, "Its list of dependencies is gone"], [/^分支在上次扫描后有变化/, "The branch has moved since the last scan"], [/^工具报告的缓存路径不匹配/, "The installed version of this tool does not use this cache, so it was left alone"], [/^同步盘/, "In a cloud-synced folder"],
  [/^没有被 Git 忽略/, "Not ignored by Git, so it may hold files of your own"], [/^不在 Git 仓库里，可能/, "Not in a Git repository, so it may hold files of your own"], [/^含打包资源/, "Holds icons or signing files used for packaging"],
  [/^含非编译生成的文件/, "Holds a file no build made:"], [/^没有编译清单/, "There is no build list to check its files against"], [/^含用户脚本/, "Contains scripts"], [/^含源码文件/, "Contains source files"], [/^虚拟环境含额外内容/, "The virtual environment holds something it was not made with:"], [/^虚拟环境内容未知/, "Could not read what the virtual environment holds"], [/^含录像或登录状态/, "Contains recordings or a saved sign-in"], [/^产物依据已变化/, "It no longer looks like something a tool made"],
  [/^不在 Git 仓库里/, "Not in a Git repository, so check that it can be built again and that no other project uses it"], [/^删除后需要按原来的参数重新运行 cmake/, "You will have to run cmake again with the same options"], [/^部分字节码找不到源文件/, "Some compiled Python files have no source left"],
  [/^检查后有改动/, "Changed since the check"], [/^现在看来可能还有用/, "It may be in use after all"], [/^对话里说过要留下/, "Somebody said in a conversation that it stays"], [/^没能重新判断它还有没有用/, "Could not check again whether it is in use"], [/^要留下的那份变了或不在了/, "The copy that stays has changed or is gone"], [/^要留下的那份正被占用/, "The copy that stays is in use"], [/^要留下的那份在可清理的目录里/, "The copy that stays is in a folder AJK may clean"],
  [/^里面有太长的路径/, "A path in it is too long for the recycle bin"], [/^回收站已停用/, "The recycle bin is turned off"], [/^这个盘的回收站已停用/, "The recycle bin is turned off for this drive"], [/^回收站快满了/, "The recycle bin is nearly full, and more would push out what was deleted earlier. Empty it first"], [/^比这个盘的回收站容量大/, "It is larger than the recycle bin of this drive"], [/^这个位置没有回收站|^unsupported recycle path|^recycle requires/, "There is no recycle bin for this place"],
  [/^SHFileOperationW code=/, "Something in it is open or may not be deleted"], [/^系统没有放进回收站，已经直接删除/, "Windows did not keep it in the recycle bin. It is deleted for good"], [/^没有完全移入回收站/, "Not all of it went to the recycle bin"],
  [/^读不出清理历史/, "The cleaning history could not be read, so nothing was listed"], [/^读不出答应留下的文件/, "The list of copies that are to stay could not be read, so nothing was taken for a leftover this time"],
  [/^AJK 不能扫描这个文件夹/, "AJK cannot scan this folder"], [/^Agent 数据目录/, "Holds an agent’s own data"], [/^其他项目太多/, "There are many other projects. Only some were searched for places that name these"], [/^protected scan root/, "System folders, your home folder, whole drives and synced folders are off limits"], [/^scan root must be a directory/, "It is not a folder"],
];

// What the backend says of every row that takes a whole temporary folder.
const USUAL = /手动移入废纸篓，包括未单独清理的分块。大小为估计值，清空废纸篓后才释放空间。$/;
// Said too much like a program, so both languages have their own words for
// these. $1 is the file the backend names.
const plain = [
  // Of whole worktrees, when they are found and when they are about to go.
  [/^存在未提交或未跟踪改动或忽略的非产物，闲置不足一天或活动未知$/, "里面有没存进 Git 的东西，闲置还不满一天，或者看不出上次什么时候动过", "It holds things that are not in Git, and has been idle for less than a day, or AJK could not tell"],
  [/^含本地登录资料、浏览器数据或 Agent 设置$/, "里面有登录信息、浏览器数据或 Agent 的设置，所以不清理", "It holds sign-in data, browser data or agent settings, so it is left alone"],
  [/^含 Agent 设置或记录$/, "里面有 Agent 的设置或对话记录，所以不清理", "It holds agent settings or conversations, so it is left alone"],
  [/^无法检查登录资料$/, "查不出里面有没有登录信息，所以不清理", "AJK could not check it for sign-in data, so it is left alone"],
  [/^未推送状态未知$/, "看不出有没有没推送的提交，所以不清理", "AJK could not tell whether it has unpushed commits, so it is left alone"],
  [/^工作树状态已变化$/, "扫描之后，这个工作区又有变化，所以没有清。重新扫描再看", "This worktree has changed since the scan, so it was left alone. Scan again"],
  [/^工作树内容或活动已变化$/, "确认之后，里面的文件又有变化，或者又有人在用，所以没有清。重新扫描再看", "What is in this worktree has changed since you confirmed, or it is in use again, so it was left alone. Scan again"],
  [/^工作树有新增改动$/, "确认之后，里面多了没存进 Git 的东西，所以没有清。重新扫描再看", "Something that is not in Git has been added since you confirmed, so it was left alone. Scan again"],
  [/^只能手动移入废纸篓$|^仅允许手动确认工作树$/, "这个工作区要你手动勾选、确认才能清", "This worktree only goes if you pick and confirm it yourself"],
  [/^隔离后发现新增改动$/, "最后核对时，里面多了没存进 Git 的东西，所以没有清。重新扫描再看", "Something that is not in Git turned up in the last check, so it was left alone. Scan again"],
  [/^隔离工作区占用或未知$/, "最后核对时有程序在用它，或者看不出有没有在用，所以没有清", "Something was using it in the last check, or AJK could not tell, so it was left alone"],
  [/^原路径被重新占用$/, "清理时，原来的位置又有了新文件，所以停下了", "Something new appeared in its place during the clean-up, so AJK stopped"],
  [/^工作树(登记变化|索引或登记已变化|登记、锁、HEAD 或索引不匹配|指针已变化)$|^隔离工作树登记异常$/, "它在 Git 里的登记和扫描时对不上，所以没有清。重新扫描再看", "Its entry in Git is not what it was at the scan, so it was left alone. Scan again"],
  [/^工作树索引不可读$/, "读不出它在 Git 里的暂存记录，所以没有清", "What Git has staged for it could not be read, so it was left alone"],
  [/^移入废纸篓后目录身份不一致$/, "废纸篓里的那份和原来的对不上", "What is in the Trash is not the same folder"],
  [/^无登记凭据目录$/, "没有地方存它的记录", "There is no place to keep a record of it"],
  [/^Git 状态查询超时$/, "Git 太久没有答复，说不准有没有没保存的改动，所以先不清理。过一会儿重新扫描再看", "Git took too long to answer, so there may be changes that are not saved. It is left alone. Scan again in a while"],
  [/^Git 状态命令失败$/, "Git 报错，读不出它的状态，说不准有没有没保存的改动，所以不清理", "Git reported an error, so there may be changes that are not saved. It is left alone"],
  [/^解锁失败：请核对工作树登记和锁的归属，确认后手动解锁$/, "工作区仍锁定。请核对登记和锁的归属，确认后手动解锁", "The worktree remains locked. Verify its registration and lock owner before unlocking manually."],
  [/^解锁失败：[^]*$/, "AJK 临时加的锁也没能解开，它在 Git 里还锁着", "The lock AJK put on it for this could not be taken off either, so Git still has it locked"],
  [/^保留工作树锁，清空后需手动核验：[^]*$/, "已经移到废纸篓，也还能撤销。但 AJK 没能记下它的位置，清空废纸篓后，它在 Git 里的锁不会自动解开", "It is in the Trash, and you can still undo that. But AJK could not note where it is, so its lock in Git stays after you empty the Trash"],
  [/^工作树已移除，登记残留：([^]*)$/, "工作区已经移除，但有一点 Git 登记没删掉，留在 $1", "The worktree is gone, but some of its Git entry could not be deleted and is left in $1"],
  // What Undo could not put back.
  [/^没有可还原项$/, "这次清理里没有能放回的东西", "There is nothing in this clean-up to put back"],
  [/^历史文件类型异常$/, "清理历史的文件不是普通文件，AJK 没有读它", "The file with the cleaning history is not a regular file, so AJK did not read it"],
  [/^已还原但无法记录撤销状态：[^]*$/, "有一项已经放回原处，但没能记进历史，所以停在这里。后面要是还有，可以再撤销一次", "One thing is back where it was, but the history could not be updated, so AJK stopped there. If there is more to put back, undo again"],
  [/^未还原：工作树登记、锁或索引缺失或已变化$/, "这个工作区没有放回去。它在 Git 里的登记、锁或暂存记录不见了，或者和移走时不一样。东西还在废纸篓里，请先别清空", "This worktree was not put back. Its entry, its lock or what was staged in Git is gone, or is not what it was. It is still in the Trash, so do not empty that yet"],
  [/^无法(锁定|准备)撤销记录：[^]*$/, "无法锁定或准备撤销记录，请检查历史目录的权限后重试", "Could not lock or prepare the undo record. Check permissions on the history folder and retry."],
  [/^请核对工作树登记和锁的归属，确认后手动解锁$/, "请核对工作区登记和锁的归属，确认后手动解锁", "Verify the worktree registration and lock owner before unlocking manually."],
  [/^无法读取撤销记录：[^]*$/, "撤销记录无法读取，请先修复记录再重试。尚未还原任何项目", "The undo record could not be read. Repair it before retrying. Nothing has been restored"],
  [/^目录已移回，工作树核验或解锁失败$/, "文件夹已经放回原处，但它在 Git 里的登记没核对上，或者没能解锁。先打开看看，再接着用", "The folder is back where it was, but its entry in Git did not match or could not be unlocked. Take a look before you carry on"],
  [/^已还原或回收站文件不存在$/, "已经放回去过，或者废纸篓里找不到了", "It was put back before, or it is not in the Trash any more"],
  [/^缺少回收站文件指纹，无法核实身份$|^回收站文件已变化$|^回收站文件不可用$|^回收站来源异常$/, "废纸篓里的那份和移走时对不上，或者读不出来，所以没有放回去", "What is in the Trash is not what was moved there, or could not be read, so it was not put back"],
  [/^原路径异常$|^原目录不存在或已改变$/, "原来的位置不在了，或者变了，所以没有放回去。东西还在废纸篓里", "The place it came from is gone or has changed, so it was not put back. It is still in the Trash"],
  [/^无法还原，不覆盖已有文件: [^]*$/, "原来的位置已经有别的东西，AJK 不会覆盖，所以没有放回去。东西还在废纸篓里", "Something else is where it was, and AJK does not overwrite that. It is still in the Trash"],
  [/^文件已恢复，但回收站元数据未清除: [^]*$/, "已经放回原处，但废纸篓里还留着它的记录", "It is back where it was, but the Trash still has a record of it"],
  [/^操作未确认，未自动移动：[^]*$/, "有的东西当时没确认有没有移走，AJK 不会自动去动，请照下面写的位置自己看看", "Of some things AJK never knew whether they were moved, and does not touch them by itself. Please look in the places below"],
  [/^分支记录无效$/, "这条分支的记录不完整，没能恢复分支", "The record of this branch is not complete, so it could not be brought back"],
  // Of the temporary folders, and of what only shows how much it takes.
  [/^应用数据、验证或恢复目录，保留$/, "它在应用数据、验证或恢复用的目录里，所以保留", "It is in a folder with app data, or one kept for verifying or restoring, so it stays"],
  [/^测试、构建或恢复目录，可能含用户文件，仅统计占用$/, "测试、构建或恢复用的目录，里面可能有你自己的文件，所以只显示大小", "A folder for testing, building or restoring. It may hold files of your own, so only its size is shown"],
  [/^应用数据或备份，保留$/, "应用自己的数据或备份，所以保留", "An app’s own data or backups, so it stays"],
  [/^工作区整体占用，清理权限按独立产物判断$/, "这是整个工作区的大小。里面能清的，单独列在上面", "This is the size of the whole worktree. What can go in it is listed above by itself"],
  [/^不能证明归属或整目录可删除$/, "看不出是谁的，也不能确定整个都能删", "It is not clear whose they are, or that all of it can go"],
  [/^仅按名称归类，不能证明归属或整目录可删除$/, "只是名字开头一样，看不出是谁的，也不能确定整个都能删", "Their names begin the same. That does not tell whose they are, or that all of it can go"],
  [/^已核验分块另列$/, "里面核对过、能清的，单独列在上面", "What was checked and can go is listed above by itself"],
  [/^临时目录需重新交互确认$/, "临时目录要重新扫描、再确认一次才能清", "Scan the temporary folder again and confirm it before it is cleaned"],
  [/^临时目录、会话或活动时间已变化$/, "扫描之后，这个临时目录又有变化，所以没有清。重新扫描再看", "This temporary folder has changed since the scan, so it was left alone. Scan again"],
  [/^未能完成打开文件和工作目录检查，暂不清理$/, "没能查完有没有程序在用这个临时目录，所以先不清。重新扫描再看", "AJK could not finish checking whether anything uses this temporary folder, so it is left alone. Scan again"],
  [/^未能读取进程命令行，暂不清理$/, "没能看到正在运行的命令，说不准有没有用到这个临时目录，所以先不清。重新扫描再看", "AJK could not read which commands are running, so one may use this temporary folder. It is left alone. Scan again"],
  [/^未能解析指向临时目录的进程参数，暂不清理$/, "有正在运行的命令可能用到了这个临时目录，但看不准，所以先不清。重新扫描再看", "A command that is running may use this temporary folder, and AJK could not tell. It is left alone. Scan again"],
  [/^创建该目录的会话记录正在使用$/, "创建它的那个 Agent 会话还开着，结束后再扫描", "The agent session that made it is still open. Scan again once that is done"],
  [/^临时目录内有打开的文件或进程工作目录$/, "有程序正在用里面的文件，或者就在里面运行，结束后再扫描", "Something has files in it open, or runs inside it. Scan again once that is done"],
  [/^运行中的进程命令行引用了临时目录$/, "有正在运行的命令用到了这个临时目录，结束后再扫描", "A command that is still running names this temporary folder. Scan again once that is done"],
  [/^临时目录正在使用或占用未知$/, "临时目录正在使用，或者看不出有没有在用，所以不清", "The temporary folder is in use, or AJK could not tell, so it is left alone"],
  [/^临时目录正在使用$/, "临时目录正在使用，用完再扫描", "The temporary folder is in use. Scan again once that is done"],
  [/^临时分块已变化或无法复核$/, "扫描之后又有变化，或者没法再核对一遍，所以没有清", "It has changed since the scan or could not be checked again, so it was left alone"],
  [/^扫描后目录内容有变化$/, "扫描之后，里面的内容又有变化，所以没有清。重新扫描再看", "What is in it has changed since the scan, so it was left alone. Scan again"],
  [/^整目录已变化、不存在或无法重新核对$/, "这个文件夹有变化、已经不在了，或者没法再核对一遍，所以没有清", "The folder has changed, is gone or could not be checked again, so it was left alone"],
  [/^该项已随整个文件夹移入废纸篓$/, "后来已随整个文件夹移到废纸篓", "It went to the Trash later, with the whole folder"],
  [/^含应用或浏览器资料，请先检查。/, "含应用或浏览器资料，请先检查。", "It holds an app or browser data. Check that first."],
  [USUAL, "勾上会把整个文件夹移到废纸篓，包括没单独清的缓存。大小是估计的，清空后才腾出。", "This moves the whole folder to the Trash, with any caches in it that are not cleaned on their own. The size is an estimate, and is freed once you empty the Trash."],
  [/^unsafe trash directory$/, "废纸篓文件夹的权限不对，没有移过去，东西还在原处", "The Trash folder has the wrong permissions, so nothing was moved. It is still where it was"],
  [/^证书需要手动确认$/, "证书需要手动确认", "This certificate needs manual confirmation"],
  [/^工具未能清理缓存，请检查版本或占用后重试$/, "工具未能清理缓存，请检查版本或占用后重试", "The tool could not clear its cache. Check the version and close any tasks using it, then retry."],
  [/^确认后项目有改动或无法复查$/, "确认后项目有改动或无法复查", "The project changed after review or could not be checked again"],
  [/^项目开始直接使用 Bun 缓存，需要重新确认$/, "有项目开始直接使用 Bun 缓存，请重新确认", "A project now links to the Bun cache. Check again before cleaning."],
  [/^无法检查项目是否链接到 Bun 缓存$/, "看不出是否有项目直接使用 Bun 缓存，所以不清理", "AJK could not check for links into the Bun cache, so it was left alone"],
  [/^已安装的包仍可用，离线时可能无法重装$/, "已装好的包可继续使用，离线时可能无法重装", "Installed packages keep working. Reinstalling offline may fail."],
  [/^项目直接链接到 Bun 缓存，清理后需重新安装依赖才能运行$/, "有项目直接使用 Bun 缓存，清理后要重新安装依赖才能运行", "A project links to the Bun cache. Reinstall dependencies after cleaning."],
  [/^Homebrew 下载项已变化，请重新扫描$/, "Homebrew 下载件有变化，请重新扫描", "Homebrew downloads changed. Scan again."],
  [/^无法确认 Homebrew 使用标准缓存位置$/, "看不出 Homebrew 是否在用默认缓存位置，所以不清理", "AJK could not verify the default Homebrew cache location."],
  [/^Homebrew 下载目录含其他文件、文件夹或链接$/, "Homebrew 下载目录有其他内容或读不全，所以不清理", "The downloads folder has other contents or could not be read in full."],
  [/^只清 Homebrew 下载件，需要时会重新下载$/, "只清 Homebrew 下载件，需要时会重新下载", "Homebrew downloads only. Fetched again when needed."],
  [/^部分 Homebrew 下载件已移除，剩余项目请重新扫描$/, "只清理了部分 Homebrew 下载件，请重新扫描", "Some Homebrew downloads were removed. Scan again for the rest."],
  [/^正在编译或安装/, "正在编译或安装", "Building or installing"],
  [/^无法确认是否正在编译或安装/, "无法确认是否正在编译或安装", "Could not check for a build or install"],
  [/^可能是 CMake 构建目录，不能当作网页产物清理/, "可能是 CMake 构建目录，不能当作网页产物清理", "May be a CMake folder, so it is kept out of web cleanup"],
  [/^恢复依据已变化或不可读[^]*/, "你确认之后，依赖清单或锁文件变了，或者读不出来了", "Its list of dependencies or lock file changed after you confirmed, or could not be read"],
  [/^操作未确认完成[^]*/, "清理中断了，不确定有没有删掉", "It was cut short, so AJK cannot tell whether it was deleted"],
  [/^暂存目录清理不完整[^]*/, "没有删完", "Not all of it was deleted"],
  [/^改回失败[^]*|^无法恢复原名[^]*/, "检查时给文件夹改了名，没能改回来", "Its folder was renamed for a check and could not be named back"],
  [/^无法核对恢复依据：清单或锁文件与扫描结果不一致$/, "扫描之后，依赖清单或锁文件变了，请重新扫描", "Its list of dependencies or lock file has changed since the scan. Scan again"],
  [/^无法核对恢复依据：目录不可读或范围异常$/, "所在的文件夹读不出来，不确定删了能不能装回来", "Its folder could not be read, so it may not be possible to install it again"],
  [/^无法核对恢复依据：无法读取 ([^]+)$/, "$1 读不出来，不确定删了能不能装回来", "$1 could not be read, so it may not be possible to install it again"],
  [/^无法核对恢复依据：([^]+) 超过 64 MiB$/, "$1 太大，超过 64 MiB，没法检查，不确定删了能不能装回来", "$1 is over 64 MiB, too large to check, so it may not be possible to install it again"],
  [/^无法核对恢复依据：([^]+) 不可读或读取期间发生变化$/, "$1 读不出来，或者正在被改动，不确定删了能不能装回来", "$1 could not be read or was being changed, so it may not be possible to install it again"],
  [/^原位置找不到主仓库[^]*/, "在原来的位置找不到它的主仓库了，里面可能是唯一的一份", "Its main repository is not where it was, so this may be the only copy"],
  [/^只剩 Git 登记[^]*/, "文件夹已经不在了，只剩 Git 里的一条登记", "The folder is gone and only an entry in Git is left"],
  [/^主仓库不可访问$/, "它的主仓库现在打不开", "Its main repository cannot be opened right now"],
  [/^锁状态已变化$|^工作树锁已变化$/, "它的锁在扫描之后变了，所以没有动它。重新扫描再看", "Its lock has changed since the scan, so it was left alone. Scan again"],
  [/^工作区正在使用或占用状态未知$/, "有程序在用这个工作区，或者看不出有没有在用", "Something is using this worktree, or AJK could not tell"],
  [/^恢复工作树锁失败：[^]*/, "解锁以后没能移除，也没能重新锁上", "It was unlocked but could not be removed, and could not be locked again"],
  [/^只读工作区$/, "这个工作区只供查看，AJK 不会清理它", "This worktree is only shown. AJK does not clean it"],
  [/^uv 正在运行或占用状态未知$/, "uv 正在运行，或者看不出它有没有在运行。等它结束后再清理", "uv is running, or AJK could not tell whether it is. Clean it once uv is done"],
  [/^npx 副本正在使用或占用状态未知$/, "有程序正在用这些副本，比如还开着的 MCP 服务，或者看不出有没有在用。等它结束后再清理", "Something is using these copies, such as an MCP server that is still running, or AJK could not tell. Clean them once it is done"],
  [/^不支持 npx 清理命令$|^npm 不可用或不支持清理 npx 副本$/, "没有找到 npm，或者它的版本不能单独清理这些副本", "npm was not found, or this version of it cannot clear these copies on their own"],
  [/^找不到所属工具$|^工具不可用$/, "没有找到这个工具，没法用它自己的命令清理", "This tool was not found, so its own command cannot be used"],
  [/^(Claude|Codex|Cursor|OpenCode) 正在运行$/, "$1 正在运行。先退出它，再重新扫描", "$1 is running. Quit it, then scan again"],
  [/^(Claude|Codex|Cursor|OpenCode|Cargo|Xcode) 运行状态未知$/, "看不出 $1 有没有在运行，所以先不清理。过一会儿重新扫描再看", "AJK could not tell whether $1 is running, so it was left alone. Scan again in a while"],
  [/^Cargo 正在运行$/, "Cargo 正在运行，编辑器里的 rust-analyzer 也算。等它结束后，再重新扫描", "Cargo is running, or rust-analyzer in your editor. Once it is done, scan again"],
  [/^Xcode 正在运行$/, "Xcode 正在运行。先退出它，再重新扫描", "Xcode is running. Quit it, then scan again"],
  [/^仅显示( Homebrew 缓存)?占用$|^仅报告项不可删除$|^会话和日志只显示占用$/, "只显示占用，AJK 不清理它", "Shown for its size only. AJK does not clean it"],
  [/^无法核实 Xcode 工作区路径$/, "核实不了它属于哪个项目，所以不清理", "AJK could not verify which project this belongs to, so it is left alone"],
  [/^最近七天仍有使用或时间未知$/, "最近 7 天还用过，或者看不出上次什么时候用的，所以不清理", "Used in the last 7 days, or AJK could not tell when it was last used, so it is left alone"],
  [/^Xcode 构建数据最近七天有变化$/, "最近 7 天有变化，可能还在用，所以没有清理", "It changed in the last 7 days and may still be in use, so it was left alone"],
  [/^缓存目录跨设备$/, "它放在另一块磁盘上，所以不清理", "It is on another disk, so it is left alone"],
  [/^嵌套 Git 仓库$/, "里面还有别的 Git 仓库，那里的改动可能只有这一份，所以不清理", "It holds another Git repository, whose changes may be nowhere else, so it is left alone"],
  [/^同步盘$/, "它在同步盘里，清掉会连别的设备上的一起没了，所以不清理", "It is in a cloud-synced folder. Cleaning it would remove it from your other devices too, so it is left alone"],
  [/^不是普通目录$|^不是目录$|^拒绝符号链接或非目录$/, "它不是普通的文件夹，AJK 不认得，所以不清理", "It is not an ordinary folder, so it is left alone"],
  [/^(lstat|stat|open|readdirent|fdopendir) [^]+: (permission denied|operation not permitted)$/, "AJK 没有权限读里面的东西，所以不清理", "AJK is not allowed to read what is in it, so it is left alone"],
  [/^Cargo (缓存外层含未知文件或目录|包目录外有额外文件|下载缓存含非 crate 文件)$/, "里面有不是 Cargo 放的文件，可能是你自己的，所以不清理", "It holds files Cargo did not put there. They may be yours, so it is left alone"],
  [/^无法核实 Cargo (Git 检出标记|包解包标记或清单)$/, "里面有些依赖包不完整，核实不了，所以不清理", "Some of the packages in it are not complete and could not be verified, so it is left alone"],
  [/^无法确认 Swift 包目录$|^包目录(不是本地真实目录|含符号链接|含非普通文件|跨设备|跨设备或含非普通文件)$|^无法核实包的 Git 检出状态$/, "里面的依赖包核实不了，所以不清理", "The packages in it could not be verified, so it is left alone"],
  [/^Swift 检出目录含额外内容$/, "Swift 包的文件夹里有别的文件，可能是你自己的，所以不清理", "The Swift package folder holds other files. They may be yours, so it is left alone"],
  [/^包检出有未提交改动或额外文件$/, "里面有依赖包被改过，或者多了文件，清掉就没了，所以不清理", "A package in it was changed or has extra files, which would be lost, so it is left alone"],
  [/^检出含本地提交或缺少远端跟踪依据$/, "里面的依赖包可能有只存在这台电脑上的提交，所以不清理", "A package in it may have commits that are only on this computer, so it is left alone"],
  [/^包内容核对超时，无法确认安全$/, "核实里面的依赖包花的时间太长，没有核实完，所以不清理。可以稍后再试", "Checking the packages in it took too long and did not finish, so it is left alone. You can try again later"],
  [/^context deadline exceeded$/, "检查花的时间太长，没有查完", "The check took too long and did not finish"],
  [/^旧版本正在使用$/, "有程序还在用这个旧版本。等它结束后，再重新扫描", "Something is still using this old version. Once it is done, scan again"],
  [/^旧版本占用状态未知$/, "看不出有没有程序在用这个旧版本，所以先不清理", "AJK could not tell whether anything is using this old version, so it was left alone"],
  [/^Codex 发行包正在使用或占用未知$/, "有程序在用 Codex，或者看不出有没有在用。等它结束后，再重新扫描", "Something is using Codex, or AJK could not tell. Once it is done, scan again"],
  [/^Codex 正在更新或安装锁不可用$|^无法核对 Codex 安装锁$/, "Codex 可能正在更新，所以没有清理。等它更新完再试", "Codex may be updating, so it was left alone. Try again once that is done"],
  [/^程序版本、入口或缓存目录已变化$|^暂存期间程序版本或缓存位置变化$/, "扫描之后，程序的版本或文件夹变了，所以没有清理。重新扫描再看", "The program's version or folder has changed since the scan, so it was left alone. Scan again"],
  [/^Agent 已停用$/, "你在设置里关掉了这个 Agent，所以没有清理", "This agent is turned off in Settings, so it was left alone"],
  [/^原位置已重新生成$/, "清理时，原来的位置又有了新文件，所以停下了", "Something new appeared in its place during the clean-up, so AJK stopped"],
  [/^暂存项被占用或占用未知$|^暂存失败，可能被占用: [^]*|^可能被占用: [^]*/, "有程序在用它，或者看不出有没有在用", "Something is using it, or AJK could not tell"],
  [/^含可能的用户数据$|^未知发行包内容$/, "里面有认不出的文件，可能是你自己的，所以不清理", "It holds files AJK does not recognise. They may be yours, so it is left alone"],
  [/^网页缓存含不认识的文件、目录或链接$/, "里面有不属于这份缓存的东西，可能是你自己放的或改过的，所以不清理", "It holds something that is not part of this cache. You may have put it there or changed it, so it is left alone"],
  [/^Codex 发行目录含不认识的文件、目录或链接$/, "里面有不属于 Codex 的东西，可能是你自己放的或改过的，所以不清理", "It holds something that did not come with Codex. You may have put it there or changed it, so it is left alone"],
  [/^Codex 发行目录含安装后新增或改动的文件$/, "里面有些文件是装好以后才加进来或改动的，可能是你自己放的或改的，所以不清理", "Some files in it were added or changed after it was installed. You may have done that, so it is left alone"],
  [/^无法核实 Cursor 旧版目录是否改动$/, "Cursor 没有留下可以对照的文件清单，看不出里面有没有你自己放的或改过的东西，所以只显示，不清理", "Cursor leaves no list of files to check against, so AJK cannot tell whether you put something in it or changed it. It is only shown, never cleaned"],
  [/^无法核实 Xcode 项目目录$/, "这个项目的构建数据读不出来，看不出里面有没有你自己放的东西，所以不清理", "The build data of this project could not be read, so AJK cannot tell whether it holds something of yours, and it is left alone"],
  [/^Xcode 项目目录含不认识的文件或目录$/, "里面有不是 Xcode 放的东西，可能是你自己放的或改过的，所以不清理", "It holds something Xcode did not put there. You may have put it there or changed it, so it is left alone"],
  [/^Cargo 包 ([^]+)：源码与下载包不一致$/, "$1 的源码和下载时的不一样，可能是你改过，或者往里面放了东西，清掉就没了，所以不清理", "The source of $1 is not as it was downloaded. You may have changed it or put something in it, which would be lost, so it is left alone"],
  [/^Cargo 包 ([^]+)：缺少可核实的下载包$/, "$1 的下载包不在了，没法对照源码有没有被你改过，所以不清理。先别清“Cargo 下载缓存”，对照时要用到它", "The download of $1 is gone, so AJK cannot tell whether you changed its source, and it is left alone. Do not clear “Cargo downloads” first: AJK needs them to compare"],
  [/^Cargo 包 ([^]+)：下载包损坏、格式异常或超过核对上限$/, "$1 的下载包坏了，或者太大，没法对照源码有没有被你改过，所以不清理", "The download of $1 is damaged or too large, so AJK cannot tell whether you changed its source, and it is left alone"],
  [/^Cargo 包 ([^]+)：核对超时或被取消$/, "检查 $1 花的时间太长，或者中途停了，没有查完，所以不清理。可以稍后再试", "Checking $1 took too long or was stopped, so it is left alone. You can try again later"],
  [/^incomplete measurement$/, "大小没有量完，所以没有清理", "Size could not be measured"],
  [/^无法核对恢复依据：([^]+) 不可读或已变化$/, "$1 读不出来，或者已经变了，不确定删了能不能装回来", "$1 could not be read or has changed, so it may not be possible to install it again"],
  // Folders of dependencies, virtual environments and test output.
  [/^Agent 写入证据，仅报告$/, "Agent 自己写的文件，只显示，AJK 不清理它", "An agent wrote this file. It is only shown, never cleaned"],
  [/^包含仅报告文件$/, "里面有 Agent 自己写的文件，可能是它的成果，所以不清理", "It holds files an agent wrote itself, which may be what you asked it for, so it is left alone"],
  [/^依赖目录最外层含脚本或笔记$/, "依赖文件夹最外层有脚本或笔记，可能是你自己放的，所以不清理", "There are scripts or notes at the top of the dependency folder. They may be yours, so AJK leaves them alone"],
  [/^含数据表$/, "里面有数据表，可能是你保存的，所以不清理", "It holds a spreadsheet you may have saved, so AJK leaves it alone"],
  [/^含登录资料或凭据$/, "里面有登录资料或凭据，所以不清理", "It holds sign-in details or credentials, so AJK leaves it alone"],
  [/^含源码文件$/, "里面有源代码，可能是你自己写的，所以不清理", "It holds source code you may have written, so AJK leaves it alone"],
  [/^依赖目录最外层含数据库或旁文件$/, "依赖里有数据库，可能是你自己的数据，所以不清理", "There is a database among the dependencies. It may hold data of yours, so it is left alone"],
  [/^含数据库或旁文件$/, "里面有数据库，可能是你自己的数据，所以不清理", "There is a database in it. It may hold data of yours, so it is left alone"],
  [/^含可能由你保存的影音、照片或文档$/, "里面有录音、视频、照片或文档，可能是你自己存的，所以不清理", "It holds recordings, videos, pictures or documents. You may have saved them there, so it is left alone"],
  [/^无法核实 Go 模块文件权限$/, "读不到 Go 模块的文件权限，所以不清理", "AJK could not check Go module file permissions, so it leaves this cache alone"],
  [/^Go 模块内含可写文件，可能是后来添加或改过的$/, "Go 模块里有可写文件，可能是后来加的或改过的，所以不清理", "A Go module has writable files that may have been added or changed, so AJK leaves this cache alone"],
  [/^测试产物含数据库或旁文件$/, "测试留下的文件里有数据库，可能是你自己的数据，所以不清理", "There is a database in the test output. It may hold data of yours, so it is left alone"],
  [/^虚拟环境激活脚本含密钥或密码设置$/, "虚拟环境的激活脚本（activate）里写了密钥或密码，可能只有这一份，所以不清理", "The activate script of the virtual environment sets a key or a password, which may be nowhere else, so it is left alone"],
  [/^虚拟环境含额外数据库$/, "虚拟环境里有数据库，可能是你自己的数据，所以不清理", "There is a database in the virtual environment. It may hold data of yours, so it is left alone"],
  [/^含浏览器个人资料$/, "里面有浏览器的个人资料，比如登录信息和历史，所以不清理", "It holds a browser profile, such as sign-ins and history, so it is left alone"],
  [/^含浏览器个人资料或登录状态$/, "里面有浏览器的个人资料或登录信息，所以不清理", "It holds a browser profile or a saved sign-in, so it is left alone"],
  [/^含登录状态$/, "里面存着登录信息，所以不清理", "It holds a saved sign-in, so it is left alone"],
  [/^无法核对恢复依据：上级目录不可读或已变化$/, "上一级文件夹读不出来，或者刚变过，不确定删了能不能装回来", "The folder above it could not be read or has just changed, so it may not be possible to install it again"],
  [/^无法核对恢复依据：文件或上级目录在读取期间发生变化$/, "检查时，项目里的文件还在变，不确定删了能不能装回来。等它停下来，再重新扫描", "Files of the project kept changing during the check, so it may not be possible to install it again. Once that is over, scan again"],
  // Worktrees and branches.
  [/^内部产物统计不完整$/, "里面有些文件夹没量完，看不全都有什么，所以不清理", "Some folders in it could not be read in full, so AJK cannot tell all that is in there, and it is left alone"],
  [/^内部产物路径已变化$/, "里面有文件夹在检查时变了，或者不见了，所以不清理。重新扫描再看", "A folder in it changed or went away during the check, so it is left alone. Scan again"],
  [/^工作树身份未知$/, "看不出这个工作区是哪个仓库的，所以不清理", "AJK could not tell which repository this worktree belongs to, so it is left alone"],
  [/^HEAD 未知$/, "看不出它停在哪次提交上，所以不清理", "AJK could not tell which commit it is on, so it is left alone"],
  [/^扫描后 HEAD 或分支变化$/, "扫描之后，它换了分支或者有了新提交，所以不清理。重新扫描再看", "It has a new commit or another branch since the scan, so it is left alone. Scan again"],
  [/^Git 操作进行中 [^]*/, "里面有没做完的 Git 操作，比如合并或变基，所以不清理", "A Git operation in it is not finished, such as a merge or a rebase, so it is left alone"],
  [/^(locked|MERGE_HEAD|rebase-apply|rebase-merge|CHERRY_PICK_HEAD|BISECT_START|sequencer|REVERT_HEAD) 状态未知$/, "看不出它有没有锁上，或者有没有没做完的 Git 操作，所以不清理", "AJK could not tell whether it is locked or a Git operation in it is not finished, so it is left alone"],
  [/^隐藏文件状态未知$/, "看不出里面有没有对 Git 隐藏的改动，所以不清理", "AJK could not tell whether it has changes hidden from Git, so it is left alone"],
  [/^子模块状态未知$/, "看不出里面有没有子模块，所以不清理", "AJK could not tell whether it holds submodules, so it is left alone"],
  [/^工作树复查不完整$/, "删之前没能把它再检查一遍，所以没有删。重新扫描再试", "It could not be checked once more before it was deleted, so it was left alone. Scan again"],
  [/^未确认合并$/, "看不出它有没有合并过，所以不删", "AJK could not tell whether it was merged, so it is left alone"],
  [/^分支已变化或受保护$/, "扫描之后，这个分支变了，或者被保护了，所以没有删", "The branch has changed since the scan or is protected now, so it was left alone"],
  [/^分支不在计划中$/, "它不在你确认过的清单里，所以没有删", "It was not on the list you confirmed, so it was left alone"],
  [/^没有 Agent 使用记录了$/, "这次没有找到 Agent 的使用记录，所以不再替你勾选", "No record of an agent using it was found this time, so it is no longer ticked for you"],
  // The temporary files of a desktop app.
  [/^临时文件目录含未识别的文件、目录或链接$/, "里面有不像临时文件的东西，可能是你自己放的，所以不清", "It holds something that does not look like a temporary file. You may have put it there, so it is left alone"],
  [/^没有可核实的临时文件$/, "里面没有临时文件，没什么可清的", "There are no temporary files in it, so there is nothing to clean"],
  [/^无法核实临时文件目录$|^临时文件未经核实$|^无法确认临时文件状态$/, "没能把里面的东西检查完，所以先不清。过一会儿重新扫描再看", "What is in it could not be checked in full, so it is left alone for now. Scan again in a while"],
  [/^临时文件在扫描后有变化$/, "扫描之后，里面的文件又变了，所以没有清。重新扫描再看", "The files in it have changed since the scan, so it was left alone. Scan again"],
  [/^上次扫描的临时文件需要重新扫描$/, "这是上次扫描的结果，重新扫描以后才能清", "This is from the last scan. Scan again before you clean it"],
  // What stops a clean-up on its way.
  [/^目录指纹未知$/, "它的信息读不出来，清理时没法确认还是不是它，所以不清理", "Its details could not be read, so AJK could not make sure later that it is still the same folder, and it is left alone"],
  [/^拒绝跨设备目录$/, "里面有文件夹在另一块磁盘上，所以不清理", "A folder in it is on another disk, so it is left alone"],
  [/^路径未知$/, "看不出它到底在哪，所以不清理", "AJK could not tell where it really is, so it is left alone"],
  [/^路径受保护或不在允许的根目录内$/, "它在受保护的位置，或者不在 AJK 扫描的文件夹里，所以不清理", "It is in a protected place or outside the folders AJK scans, so it is left alone"],
  [/^不在 AJK 扫描的文件夹里$/, "它不在 AJK 扫描的文件夹里，所以不清理。想清的话，先用“添加文件夹”加上它所在的文件夹", "It is outside the folders AJK scans, so it is left alone. To clean it, first add the folder it is in with “Add folder”"],
  [/^根目录未知: [^]*/, "它所在的扫描文件夹打不开，所以不清理", "The scanned folder it is in could not be opened, so it is left alone"],
  [/^AJK 配置或历史$/, "AJK 自己的设置或历史在里面，所以不清理", "AJK keeps its own settings or history in it, so it is left alone"],
  [/^缓存(路径|位置)异常$/, "这份缓存不在那个工具平时放的地方，所以不清理", "This cache is not where the tool usually keeps it, so it is left alone"],
  [/^清理后缓存大小未知$/, "清理的命令跑完了，但量不出还剩多少", "The command to clean it is done, but what is left could not be measured"],
  [/^禁止直接删除$|^不允许移入回收站$|^不支持的清理方式$/, "AJK 不能这样清理它，所以没有动", "AJK may not clean it this way, so it was left alone"],
  [/^自动清理条件已变化$/, "自动清理的条件变了，所以停下了", "What automatic clean-up may take has changed, so it stopped"],
  [/^暂存位置无法核实[^]*/, "清理到一半，这个文件夹找不到了。看看项目是不是被移走了", "The folder could not be found any more during the clean-up. Check whether the project was moved"],
  [/^暂存目录身份已变化$/, "清理到一半，这个文件夹被换掉了，所以停下了", "The folder was replaced during the clean-up, so AJK stopped"],
  [/^正在扫描或清理$/, "另一个 AJK 正在扫描或清理。等它完成再试", "Another AJK is scanning or cleaning. Try again once it is done"],
];
// Some reasons stand inside a longer one: the first group is said on its own.
const around = [
  [/^内部产物：([^]*)$/, (why) => t("prot.inside", { why })],
  [/^这是上次没删完的目录，([^]*)。请先检查并备份需要的文件，再手动处理该目录$/, (why) => t("prot.halfway", { why })],
  [/^([^]*)，暂存目录无法改回原名：[^]*$/, (why) => t("prot.renamed", { why })],
  [/^([^]*)，可能已部分删除，主仓库 "([^]*)"，工作树 "[^]*"，分支 "([^]*)"，HEAD ([^]*)$/, (why, main, branch, commit) => t("prot.partly", { why, main, branch, commit })],
];
// What a clean-up of the temporary files of Cursor could not take. The folder is a hidden one.
const unfinished = ["上次清到一半停下了，剩下的都在这里，AJK 不会再动它。确认 Cursor 已经退出后，可以在访达里自己删掉。看不到的话，按 ⇧⌘. 显示隐藏的文件", "The last clean-up stopped half-way. This is what is left, and AJK will not touch it again. After you quit Cursor, you can delete it yourself in Finder. If you cannot see it there, press ⇧⌘. to show hidden files"];
// What the backend says about a place an agent keeps things in. The same goes
// for these: known words are said plainly, in both languages.
const places = [
  [/cleanupPeriodDays/, "以前的对话，还有子 Agent 的记录和工具输出。留多少天，可以在 Claude Code 里用 cleanupPeriodDays 设置", "Past conversations, sub-agent records and tool output. How many days they are kept can be set in Claude Code with cleanupPeriodDays"],
  [/的预写日志$/, "同名数据库还没收进去的部分，程序会自己处理", "What the database of the same name has not taken in yet. The program does that by itself"],
  [/已归档会话$/, "你归档过的对话", "Conversations you archived"],
  [/诊断日志数据库$/, "运行时记下的细节，出问题时用来查原因", "Details written down while it ran, for finding out what went wrong"],
  [/^上次没有清完的 Cursor 临时文件/, ...unfinished],
  [/ 旁文件 -(wal|shm|journal)$/, "同名数据库的一部分，程序会自己处理", "Part of the database of the same name. The program deals with it by itself"],
  [/^OpenCode 本地数据库$/, "它保存自己数据的地方，对话也在里面", "Where it keeps its own data, conversations included"],
  [/桌面版虚拟机/, "Claude 桌面版干活用的虚拟电脑，里面可能有别处没有的文件。这里写的是实际占用", "The virtual computer Claude Desktop works in. It may hold files that are nowhere else. This is the space it really takes"],
  [/^Gemini CLI 项目临时数据/, "每个项目的临时文件，对话也在里面", "Temporary files for each project, conversations included"],
];
// The kind of data in the middle of a sentence.
export const storeName = (kind) => { const known = ["session", "log", "snapshot", "vm", "database", "blob", "output", "downloads", "images"].includes(kind); return known ? (current === "zh" ? t("store." + kind) : t("store." + kind).toLowerCase()) : t("store.rest"); };
const terse = /^(Codex 会话记录|Claude Code 调试日志|Claude Code 文件历史快照|OpenCode 文件快照|Cursor 全局状态数据库|(Codex 本地|T3 项目|Agent 项目)数据库)$/; // says no more than its heading
export function storeNote(kind, notice = "") {
  const known = places.find(([pattern]) => pattern.test(notice));
  if (known) return known[current === "zh" ? 1 : 2];
  return notice && !terse.test(notice) && (current === "zh" || !/[\u4e00-\u9fff]/.test(notice)) ? notice : t("store.note." + kind);
}
// The places a newer backend tells apart: what each of them is, and why AJK
// leaves it where it is. A place not known here is described by its kind.
const spots = [
  ["", /-wal$/, "database", ["数据库还没收进去的部分", "同名数据库的一部分，程序会自己处理。单独删掉会弄坏数据库，所以 AJK 不删"], ["What a database has not taken in yet", "Part of the database of the same name. The program deals with it, and deleting it alone would break the database, so AJK leaves it alone"]],
  ["", /-shm$/, "database", ["数据库的临时索引", "同名数据库运行时用的，程序会自己处理，所以 AJK 不删"], ["Index of an open database", "Used while the database of the same name is open. The program deals with it, so AJK leaves it alone"]],
  ["", /-journal$/, "database", ["数据库的恢复记录", "程序中途断掉时，要靠它把同名数据库恢复好，所以 AJK 不删"], ["Recovery log of a database", "If the program is cut short, the database of the same name is put right with it, so AJK leaves it alone"]],
  ["codex", /\/archived_sessions$/, "session", ["归档的会话", "你归档过的对话。以后可能还要翻，所以 AJK 不删"], ["Archived sessions", "Conversations you archived. You may want to look at them again, so AJK leaves them alone"]],
  ["codex", /\/rollout-images$/, "other", ["图片库", "对话里用到的图片。删了，以前的对话里可能就看不到图，所以 AJK 不删"], ["Pictures", "Pictures used in conversations. Without them, past conversations may not show them any more, so AJK leaves them alone"]],
  ["codex", /\/codex-tui\.log$/, "log", ["终端版的日志", "在终端里用 Codex 时记下的细节。出问题时要靠它查原因，所以 AJK 不删"], ["Log of the terminal version", "Details written down while Codex ran in a terminal. You need them to find out what went wrong, so AJK leaves them alone"]],
  ["codex", /\/state_\d+\.sqlite$/, "database", ["会话目录数据库", "Codex 靠它记住有哪些对话。删了，以前的对话可能就找不到了，所以 AJK 不删"], ["Database of sessions", "This is how Codex knows which conversations there are. Without it, past ones may not be found, so AJK leaves it alone"]],
  ["codex", /\/logs_\d+\.sqlite$/, "database", ["诊断日志数据库", "运行时记下的细节。出问题时要靠它查原因，所以 AJK 不删"], ["Database of diagnostic logs", "Details written down while it ran. You need them to find out what went wrong, so AJK leaves them alone"]],
  ["cursor", /\/\.blob_storage\.ajk-deleting-[^/]+$/, "blob", ["上次没清完的临时文件", unfinished[0]], ["Temporary files left from a clean-up", unfinished[1]]],
  ["cursor", /\/globalStorage\/state\.vscdb$/, "database", ["聊天和设置数据库", "Cursor 的聊天记录和设置都在里面，所以 AJK 不删"], ["Database of chats and settings", "Cursor keeps its chats and settings in it, so AJK leaves it alone"]],
  ["cursor", /\/state\.vscdb\.backup$/, "database", ["数据库的备份", "Cursor 自己留的备份。原来那份坏了要靠它恢复，所以 AJK 不删"], ["Backup of the database", "Kept by Cursor itself. If the other one breaks, this is what is left, so AJK leaves it alone"]],
  ["cursor", /\/workspaceStorage\/[^/]+\/state\.vscdb$/, "database", ["一个工作区的数据库", "Cursor 给每个打开过的文件夹各留一份，里面可能有聊天记录，所以 AJK 不删"], ["Database of one workspace", "Cursor keeps one for each folder you opened. It may hold chats, so AJK leaves it alone"]],
  ["opencode", /\/tool-output$/, "other", ["工具输出", "命令和工具打印出来的长内容。回头看对话时可能要用，所以 AJK 不删"], ["Tool output", "Long output of commands and tools. Past conversations may point to it, so AJK leaves it alone"]],
  ["opencode", /\/opencode[^/]*\.db$/, "database", ["会话数据库", "OpenCode 的对话都在里面，所以 AJK 不删"], ["Database of sessions", "OpenCode keeps its conversations in it, so AJK leaves it alone"]],
  ["copilot", /\/session-store\.db$/, "database", ["会话数据库", "Copilot CLI 靠它查找以前的对话，所以 AJK 不删"], ["Database of sessions", "This is how Copilot CLI finds past conversations, so AJK leaves it alone"]],
  ["copilot", /\/session-state$/, "other", ["会话附带的文件", "对话之外的文件，比如计划和检查点。接着聊可能要用，所以 AJK 不删"], ["Files that go with sessions", "Files besides the conversations, such as plans and checkpoints. Picking one up again may need them, so AJK leaves them alone"]],
  ["gemini", /\/tmp$/, "other", ["各个项目的临时文件", "里面可能有检查点和日志，看不出哪些还有用，所以 AJK 不删"], ["Temporary files of projects", "They may hold checkpoints and logs. No telling which are still needed, so AJK leaves them alone"]],
  ["claudecode", /\/plugins\/cache\/temp_[^/]*$/, "other", ["下载插件的临时文件夹", "装插件时留下的。看不出是不是还在用，所以 AJK 不删"], ["Temporary folder for a plugin", "Left from installing plugins. No telling whether it is still in use, so AJK leaves it alone"]],
  ["claudecode", /\/\.claude\/projects$/, "session", ["会话", "以前的对话，还有子 Agent 的记录，所以 AJK 不删。留多少天，可以在 Claude Code 里用 cleanupPeriodDays 设置"], ["Sessions", "Past conversations and sub-agent records, so AJK leaves them alone. How many days they are kept can be set in Claude Code with cleanupPeriodDays"]],
  ["claudecode", /\/claude-cli-nodejs$/, "log", ["MCP 服务的日志", "MCP 服务运行时记下的细节。出问题时要靠它查原因，所以 AJK 不删"], ["Logs of MCP servers", "Details written down while MCP servers ran. You need them to find out what went wrong, so AJK leaves them alone"]],
  ["claudecode", /\/vm_bundles$/, "vm", ["桌面版的虚拟机", "Claude 桌面版干活用的虚拟电脑，里面可能有别处没有的文件，所以 AJK 不删。这里写的是实际占用"], ["Virtual machine of the desktop app", "The virtual computer Claude Desktop works in. It may hold files that are nowhere else, so AJK leaves it alone. This is the space it really takes"]],
];
const KEPT = ["session", "log", "snapshot", "vm", "database", "other"];
export function spot({ kind, path }, agent) {
  if (kind === "model") return [t("store.model"), t("keep.model")];
  if (kind === "downloads") return [t("store.downloads"),t("keep.other")];
  if (kind === "images" || kind === "output") kind = "other";
  const known = spots.find(([whose, where, what]) => (!whose || whose === agent) && what === kind && where.test(path));
  if (known) return known[current === "zh" ? 3 : 4];
  if (kind === "blob") return [t("own.blob_storage"), ""];
  const like = KEPT.includes(kind) ? kind : "other";
  return [t("store." + like), t("keep." + like)];
}
function plainly(part) {
  const who = windows && /^用过 ([\w、-]+)$/.exec(part);
  if (who) return `(${t("left.by", { agents: listing(who[1].split("、").map(agentName)) })})`;
  for (const [pattern, say] of around) {
    const [, why, ...rest] = pattern.exec(part) || [];
    if (why) return say(reason(why).join(" "), ...rest);
  }
  const known = plain.find(([pattern]) => pattern.test(part));
  return known && part.replace(known[0], known[current === "zh" ? 1 : 2]);
}

// Why a worktree has to stay. A cache or a build folder is kept for some of the same
// reasons, and there they are said in fewer words. $1 is what the backend names.
const inTree = [
  [/^密钥或环境文件$/, "里面有密钥或环境文件，可能只有这一份，所以不清理", "It holds keys or an .env file, which may be nowhere else, so it is left alone"],
  [/^存在未提交或未跟踪改动$/, "里面有没提交的改动，可能只有这一份，所以不清理", "It has uncommitted changes, which may be nowhere else, so it is left alone"],
  [/^忽略的非产物 "([^]*)"$/, "里面的 $1 被 Git 忽略，可能只有这一份，所以不清理", "Git ignores $1 in it, which may be nowhere else, so it is left alone"],
  [/^未推送或合并状态未知$/, "里面可能有没推送的提交，所以不清理", "It may have unpushed commits, so it is left alone"],
  [/^含打包资源$/, "里面有打包用的图标或签名文件，所以不清理", "It holds icons or signing files used for packaging, so it is left alone"],
  [/^(Git |隐藏文件|子模块)状态未知$/, "Git 状态读不出来，说不准有没有没保存的改动，所以不清理", "Its Git status could not be read, so there may be changes that are not saved. It is left alone"],
  [/^HEAD 未知$|^工作树身份未知$/, "核实不了它属于哪个仓库、停在哪个提交，所以不清理", "AJK could not verify which repository and commit it belongs to, so it is left alone"],
  [/^包含子模块$/, "里面有 Git 子模块，AJK 核对不了，所以不清理", "It contains Git submodules, which AJK cannot check, so it is left alone"],
  [/^存在被 Git 隐藏的本地文件$/, "里面有改动没显示在 Git 里，可能只有这一份，所以不清理", "It has local changes that Git does not show, which may be nowhere else, so it is left alone"],
  [/^Git 操作进行中 [^]*$/, "合并、变基这类 Git 操作还没做完，所以不清理", "A merge, rebase or the like is not finished in it, so it is left alone"],
  [/^工作树已锁定$/, "被锁住了，Git 不让移除它", "It is locked, so Git does not let it go"],
  [/^正被占用$/, "有程序正在用它，用完再重新扫描", "A program is using it. Scan again once that is done"],
  [/^占用状态未知$/, "看不出有没有程序在用它，所以先不清理", "AJK could not tell whether anything is using it, so it is left alone"],
  [/^统计不完整$|^大小未知或不完整$/, "里面没能全部读到，大小也量不准，所以先不清理", "Not all of it could be read or measured, so it is left alone"],
  [/^白名单$/, "你设了永不清理", "It is on your Never clean list"],
];
const DAY = 86400e3;
export function treeWhy(item, text = item.protected || "") {
  const parts = text.split("；").filter(Boolean), told = parts.some((part) => /^Git 状态(查询超时|命令失败)$/.test(part)); // then nothing vaguer about the same
  const said = parts.filter((part) => !told || !/状态未知$/.test(part) || /^占用|^未推送/.test(part)).map((part) => {
    const why = part.replace(/^内部产物：/, ""), known = inTree.find(([pattern]) => pattern.test(why));
    if (/闲置不足一天或活动未知$/.test(why)) return t(Date.now() - Date.parse(item.lastActivity) < DAY ? "tree.recent" : "tree.unsure");
    if (parts.length > 1 && why === "不在 AJK 扫描的文件夹里") return t("tree.outsideToo"); // to add the folder would not be enough
    return known ? why.replace(known[0], known[current === "zh" ? 1 : 2]) : reason(why).join(" ");
  });
  return [...new Set(said)].join(" · ");
}
// What is in a worktree that Git does not have elsewhere. Of what Git ignores the first
// few are named, and then how many there are. Names come from elsewhere and stay text.
export function treeHolds({ dirtyFiles = 0, unpushed = 0, ignoredPaths }) {
  const counts = [dirtyFiles > 0 && t("tree.dirty", { n: dirtyFiles }), unpushed > 0 && t("tree.unpushed", { n: unpushed })].filter(Boolean);
  const all = (ignoredPaths || []).map((path) => path.replace(/\/+$/, "")), first = listing(all.slice(0, 3)), names = all.length > 3 ? t("tree.some", { names: first, n: all.length }) : first;
  return (counts.length ? t("tree.has", { list: listing(counts) }) : "") + (names && t(counts.length ? "tree.andIgnored" : "tree.ignored", { names }));
}
export const treeMoves = (item) => { const has = treeHolds(item); return t(has ? "tree.moves" : "tree.movesOnly", { has }); };

// Undo answers with a line for each thing, and then with how many are back and how many are
// not, or with why it went no further (lost: one is back, and is not written down). Said is
// why something is not back, once each. What is back needs no reason.
export function undoWhy(text = "") {
  const [, all, back] = /^([^]*?)已还原 (\d+) 项，失败 \d+ 项，没有其他可还原项$/.exec(text) || [, text, 0];
  const lost = all.includes("已还原但无法记录撤销状态：");
  // Older servers joined the final error directly to the preceding success.
  const lines = all.replace(/(?=已还原但无法记录撤销状态：|无法准备撤销记录：)/, "；");
  const fine = /^(已还原 "|已还原分支 |永久删除无法撤销 |工作树不能撤销，可重建：)/, why = lines.split("；").filter((line) => line && !fine.test(line)).flatMap((line) => reason(line));
  const said = [...new Set(why)].filter((line) => current === "zh" || !/[\u4e00-\u9fff]/.test(line) || /permission denied|operation not permitted|no such file|read-only file system|access is denied|file exists|not a directory|timed out/i.test(line));
  return { verify: /(?:^|；)目录已移回，工作树核验或解锁失败/.test(lines), some: lost || Number(back) > 0 || /(?:^|；)已还原(?: "|分支 )/.test(lines), lost, said: said.length ? said : [t("his.undoOther")] };
}
// Said of a worktree that is gone all the same. What else the backend notes there is about
// other programs, and nothing to act on.
export const treeNote = ({ kind, warning = "" }) => (kind === "worktree" && /^(工作树已移除，登记残留|保留工作树锁)/.test(warning) ? reason(warning).join(" ") : "");

// These say what happened, and then why.
const heads = [["没有移入回收站: ", "Not moved to the recycle bin: "], ["清理中途停止: ", "Cleaning stopped early: "], ["不能检查这个文件夹: ", "This folder cannot be checked: "], ["读不出这个文件夹: ", "This folder cannot be read: "], ["历史记录写不进去: ", "The history could not be written: "], ["Git 没有给出答案，这个仓库里的文件都没有列出: ", "Git gave no answer, so nothing in this repository is listed: "],
  ["读不出会话，什么也没有列出: ", "A conversation could not be read, so nothing is listed: "], ["读不出这个会话，相关的项目没有列出: ", "This conversation could not be read, so its project is not listed: "], ["读不出这个文件，它的项目没有判断剩余: ", "This file could not be read, so its project was not searched for leftovers: "], ["没能检查这个项目: ", "This project could not be checked: "], ["文件太多，请用深入检查单独看: ", "Too many files. Use the deep check for this folder: "], ["大文件太多，有些没有比较: ", "Too many large files. Some were not compared: "], ["内部错误: ", "AJK made a mistake: "]];

// The shared UI also runs on macOS and Linux. Register the extra labels and
// translations only for Windows, including errors shared with other platforms.
const windows = globalThis.AJK?.platform === "windows";
if (windows) {
  Object.assign(zh, {
    "review.index": "同一任务的清单：{name}",
    "review.mentioned": "文件或目录曾被提及或引用",
    "review.history": "帧数吻合，关联到同一脚本的历史运行",
    "review.activity": "帧数吻合，录制脚本与任务相关，来源未确认",
    "review.check": "帧数和校验记录吻合，来源未确认",
    "review.concat": "与合成脚本和拼接清单吻合",
    "review.inputs": "拼接清单列作输入，帧数与日志吻合，来源未确认",
    "review.screens": "步骤截图 · {n} 张",
    "review.images": "临时图片副本 · {n} 张",
    "review.logs": "过程日志 · {n} 个",
    "review.ancestor": "受上级目录保护，保留",
    "review.source": "可能是原始素材，保留",
    "review.reproduce": "关联项目输出，保留以便复现",
    "review.retained": "存在保留、交付或依赖线索，保留",
    "review.content": "内容一致 · 核对 {n} 个文件",
    "review.sameFiles": "两份文件的 SHA-256 相同，路径可能各有用途",
    "review.sameTree": "本目录的文件在另一目录中均有同内容副本",
    "review.archiveMembers": "归档成员逐一比对一致，目录可能有新增文件",
    "review.telemetry": "视频帧数和采集记录吻合，无法确认创建者",
    "review.versions": "早期输出",
    "review.retry": "同一任务先失败，随后成功写出另一版本",
    "review.superseded": "同一任务后来交付或提及了另一版本",
    "review.workspace": "工作区缓存 · {n} 个",
    "review.profileCache": "临时浏览器工作区中，与启动时间吻合的缓存条目",
    "review.trace": "日志样本与任务操作吻合，来源未确认",
    "review.capture": "截图命令提到该路径，写入时间吻合",
    "review.imageCopy": "临时目录外有内容相同的图片，可能仍按路径使用",
    "review.singleTask": "同一任务写入并运行，至少一周未见复用",
    "review.authored": "同一次工具调用有补丁和命令记录，未确认执行脚本",
    "review.title": "AI 过程文件线索",
    "review.sub": "{n} 组待核对，仅供查看，不计入可清理空间",
    "review.files": "查看匹配的文件名",
    "review.recordings": "视频 · {n} 个",
    "review.frames": "编号图片 · {n} 张",
    "review.pairs": "{n} 个有同名 JSON",
    "review.script": "任务脚本 · 未发现静态引用",
    "left.single": "没有另一份，要清就逐项勾",
    "left.asked": "可能还要改，先放 7 天",
    "left.spoken": "你提过这些录屏",
    "left.offered": "问过要不要删，还没定",
    "left.unclear": "有句话没听懂，先看一眼",
    "left.long": "录得很久，先看一眼",
    "left.by": "这里用过 {agents}",
    "deep.unsure": "{n} 项没能确认放进了回收站，请打开回收站看一看",
  });
  Object.assign(en, {
    "review.index": "Task manifest: {name}",
    "review.mentioned": "File or folder mentioned or referenced",
    "review.history": "Frame counts match an earlier run of the same script",
    "review.activity": "Frame counts match; recording script associated with task, origin unconfirmed",
    "review.check": "Frame counts and validation logs match, origin unconfirmed",
    "review.concat": "Matches the rendering script and concat list",
    "review.inputs": "Listed as concat inputs; frame counts match the logs, origin unconfirmed",
    "review.screens": "Step screenshots · {n}",
    "review.images": "Temporary image copies · {n}",
    "review.logs": "Task logs · {n}",
    "review.ancestor": "Keep: protected by parent folder",
    "review.source": "Keep: possible original material",
    "review.reproduce": "Keep: this script may be needed to reproduce project outputs",
    "review.retained": "Keep: retention, handover or dependency signal",
    "review.content": "Matching content · {n} files compared",
    "review.sameFiles": "Same SHA-256; both paths may still be needed",
    "review.sameTree": "Each file has a matching copy in the other folder",
    "review.archiveMembers": "All archive members match; the folder may contain additional files",
    "review.telemetry": "Video frame counts match capture records; creator unknown",
    "review.versions": "Earlier output",
    "review.retry": "A failed attempt followed by a successful one in the same task",
    "review.superseded": "A later version was delivered or mentioned in the same task",
    "review.workspace": "Workspace cache · {n} files",
    "review.profileCache": "Cache entries written during temporary browser startup",
    "review.trace": "Log sample and task activity match; origin unconfirmed",
    "review.capture": "Capture command named the path and timing matches",
    "review.imageCopy": "Identical image outside temporary storage; both paths may still be in use",
    "review.singleTask": "Written and run in one task; no observed reuse for at least a week",
    "review.authored": "Patch and command in the same tool call; script execution unconfirmed",
    "review.title": "Possible AI working files",
    "review.sub": "{n} groups for review only, excluded from cleanup",
    "review.files": "Show matching file names",
    "review.recordings": "Videos · {n}",
    "review.frames": "Numbered images · {n}",
    "review.pairs": "{n} with matching JSON",
    "review.script": "Task script · No static references found",
    "left.single": "No other copy of these stays. Tick them one by one.",
    "left.asked": "may still change, wait 7 days",
    "left.spoken": "you spoke of these",
    "left.offered": "asked about, and nobody said yes",
    "left.unclear": "AJK did not follow all that was said, have a look",
    "left.long": "took long to record, have a look",
    "left.by": "{agents} worked here",
    "deep.unsure": "{n} items could not be confirmed in the recycle bin. Open the recycle bin and look",
  });
  Object.assign(one, {
    "left.calm": "unused for 1 day",
    "deep.unsure": "1 item could not be confirmed in the recycle bin. Open the recycle bin and look",
  });
  reasons.unshift(
    [/^含数据或模型文件/, "Contains data or model files"],
    [/^已在普通清理列表里/, "Already in the ordinary clean-up list"],
    [/^读不出回收站的设置/, "The settings of the recycle bin could not be read, so nobody knows whether it would keep this"],
    [/^读不出回收站里的内容/, "What is in the recycle bin could not be read"],
    [/^没能确认放进了回收站/, "Could not confirm that it went to the recycle bin. Open the recycle bin and look"],
  );
  plain.unshift(
    [/^无法读取工具报告的缓存路径/, "无法读取工具报告的缓存路径，没有清理", "Could not read the cache path reported by the tool"],
    [/^无法核对恢复依据：清单或锁文件在读取期间发生变化$/, "检查时，依赖清单或锁文件变了。请等改动结束后重新扫描", "A dependency list or lock file changed during the check. Scan again once the changes are complete"],
    [/^trash source changed$/, "检查后有改动", "Changed since the check"],
    [/^trash source identity is unknown$/, "无法核实文件身份，未执行删除", "Could not verify the file's identity; nothing was deleted"],
  );
  heads.unshift(
    ["有 AI 的对话没读全，只列了有另一份的: ", "Not all conversations could be read, so only copies are listed: "],
  );
}

let current = "zh";
export const lang = () => current;
export function setLang(choice) {
  current = choice === "zh" || choice === "en" ? choice : (navigator.language || "").toLowerCase().startsWith("zh") ? "zh" : "en";
  document.documentElement.lang = current === "zh" ? "zh-CN" : "en";
}
export function t(key, vars = {}) {
  const text = current === "zh" ? zh[key] : (vars.n === 1 && one[key]) || en[key];
  if (text === undefined) return key;
  return text.replace(/\{(\w+)\}/g, (_, name) => vars[name] ?? "");
}
export function reason(text) {
  const unlock = "目录已移回，工作树核验或解锁失败";
  if (text.startsWith(unlock + "：")) {
    const detail = text.slice(unlock.length + 1);
    const translated = {
      "请核对工作树登记和锁的归属，确认后手动解锁": "Verify the registration and lock owner, unlock manually, then retry Undo.",
      "工作树指针已变化": "The worktree pointer changed.",
      "工作树登记、锁、HEAD 或索引不匹配": "The registration, lock, HEAD or index does not match.",
      "主仓库不可访问": "The main repository is unavailable.",
    };
    if (detail === "请核对工作树登记和锁的归属，确认后手动解锁") return [current === "zh" ? "目录已移回。请核对工作区登记和锁的归属，确认后手动解锁，再点撤销完成记录" : "The folder is back. " + translated[detail]];
    return [...reason(unlock), current === "zh" ? detail : translated[detail] || detail];
  }
  const parts = text.split(/；|\n/).filter(Boolean); // several errors in one have a line each
  const [head, words] = heads.find(([start]) => text.startsWith(start)) || [];
  if (head) return [(current === "zh" ? head.replace(": ", "：") : words) + reason(text.slice(head.length)).join(" ")];
  if (current === "zh") return parts.map((p) => plainly(p) || (/no such file|cannot find/i.test(p) ? "已经不在了" : /^工具报告的缓存路径不匹配/.test(p) ? "现在安装的工具版本不用这份缓存，没有清理" : /^SHFileOperationW code=/.test(p) ? "里面有文件正在使用，或者不允许删除" : p === "protected scan root" ? "系统目录、主目录、整个盘和同步盘都不行" : p === "scan root must be a directory" ? "这不是文件夹" : /^unsupported recycle path|^recycle requires/.test(p) ? "这个位置没有回收站" : p === "没有恢复依据了" ? "依赖清单不在了，删了可能装不回一样的" : p).replace(/工作树/g, "工作区").replace(/^忽略的非产物 "(.*)"$/, "$1 被 Git 忽略，可能是唯一的一份").replace(/^虚拟环境含额外内容 "(.*)"$/, "虚拟环境里还有别的内容：$1"));
  return parts.map((p) => {
    const own = plainly(p);
    if (own) return own;
    const known = reasons.find(([pattern]) => pattern.test(p));
    const name = p.match(/"(.*)"/);
    return known ? known[1] + (known[1].endsWith(":") && name ? " " + name[1] : "") : p;
  });
}
// Of such a row: what is only said of this one, which stands first, and what is said of all.
export function wholeNotice({ notice = "" }) {
  const own = notice.replace(USUAL, "");
  return [own, notice.slice(own.length)].map((part) => reason(part).join(" "));
}
// Why automatic clean-up left things alone. Most of these are the user's own doing.
const skips = {
  "已取消": ["你取消了这一次", "You called it off"],
  "没有符合条件的产物": ["没有放得够久的东西", "Nothing has been idle long enough"],
  "预告未送达": ["通知没有送达。请在系统设置里允许 AJK 发通知", "The notice did not arrive. Allow notifications from AJK in your system settings"],
  "预告项目已变化": ["通知过的项目后来都有改动", "Everything announced has changed since"],
  "设置变化": ["你改了设置，会重新通知", "You changed the settings. AJK will tell you again"],
  "正在扫描或清理": ["当时正在扫描或清理", "A scan or clean-up was running"],
  "系统时间倒退": ["系统时间往回调过", "The system clock was set back"],
  "占用状态未知": ["查不出哪些文件正被使用", "Could not tell which files are in use"],
  "执行中断": ["清理中途停止，详情在历史里", "Stopped part way. See History"],
};
export const skipped = (text) => skips[text]?.[current === "zh" ? 0 : 1] || (current === "zh" ? text : "The check could not be completed");
const agentNames = {
  ollama: "Ollama", lmstudio: "LM Studio",
  claudecode: "Claude Code", codex: "Codex", cursor: "Cursor", t3: "T3 Code", orca: "Orca", antigravity: "Antigravity", kiro: "Kiro", opencode: "OpenCode", droid: "Droid", devin: "Devin",
  dsh: "DeepSeek Harness", hermes: "Hermes", pi: "Pi", openclaw: "OpenClaw", gemini: "Gemini CLI", copilot: "Copilot CLI", kimi: "Kimi Code", qoder: "Qoder", grok: "Grok Build", cline: "Cline",
  omp: "oh-my-pi", zcode: "ZCode", workbuddy: "WorkBuddy", minimax: "MiniMax Code", stepcode: "Step Code", catpaw: "CatPaw",
};
export const agentName = (id) => agentNames[id] || id || t("list.unknownAgent");
// A tool this page does not know yet is shown by its own name.
export function toolName(id) {
  const [base, v] = /^pnpm-/.test(id) ? id.split("-") : [id, ""];
  const name = t("tool." + base, { v });
  return name.startsWith("tool.") ? id : name;
}
export const toolNote = (id) => {
  const key = "tool.note." + (/^(pnpm|npx)-/.exec(id)?.[1] || id), note = t(key);
  return note === key ? "" : note;
};
// What a row is called. Versions and folders come from elsewhere: they are only
// ever written as text.
const last = (path, n = 1) => path.split(/[\\/]/).slice(-n).join("/");
// The app that made a cache. It may be called something else than the agent.
export const appOf = (item) => /^(Claude|Codex|Cursor) 桌面版/.exec(item.notice)?.[1] || /\/Application Support\/(Claude|Codex|Cursor)\//.exec(item.path)?.[1] || agentName(item.agent);
const saved = (item, key = "own.") => { const text = item.kind === "agent-cache" && t(key + last(item.path), { app: appOf(item) }); return text && !text.startsWith("own.") ? text : ""; };
// The same kind of thing is called the same in every temporary folder. The
// backend names the caches in Chinese, and what stands alone by the folder it is
// in. That says nothing new right under that folder.
const caches = { "uv-wheel": "uv cache", "npm-content": "npm cache", pip: "pip cache", cargo: "Cargo cache", mod: "Go module cache", go: "Go build cache" };
export function shortName(item) {
  if (item.tempKind === "remainder") return t("whole.rest");
  const cache = caches[item.tempKind];
  return cache ? (current === "zh" && item.displayName) || cache : last(item.path);
}
export function itemName(item, home = "") {
  if (item.storageKind === "agent-temp" && item.tempKind === "remainder") return t("whole.name");
  if (item.storageKind === "agent-temp") return caches[item.tempKind] || !item.displayName || (home && item.displayName.startsWith(home + " · ")) ? shortName(item) : item.displayName;
  if (item.tool === "xcode-derived") return item.project.name || last(item.path);
  if (item.kind === "tool-cache") return toolName(item.tool);
  if (item.kind === "agent-version" && item.version) return t("own.version", { v: item.version });
  return saved(item) || last(item.path, item.kind === "worktree" ? 2 : 1);
}
// The same where nothing around it says which agent or tool it belongs to. dir: what a
// temporary folder is called there, if not only by its name.
export function fullName(item, dir) {
  if (item.storageKind === "agent-temp") return `${dir || last(item.project.root)} · ${itemName(item, last(item.project.root))}`;
  const of = ["agent-version", "agent-cache"].includes(item.kind) ? agentName(item.agent) : item.tool === "xcode-derived" ? toolName(item.tool) : "";
  return [of, itemName(item, of)].filter(Boolean).join(" · ");
}
export const cacheNote = (item) => (item.storageKind === "blob" ? blobNote(item) : saved(item, "own.note."));
// The temporary files of a desktop app: what they are, and why they cannot go.
// The backend's own reason comes first, where it is known here.
const BLOB = ["ready", "running", "busy", "unknown", "invalid", "protected", "unverified"];
export const reopens = (item) => /^重开 .+也会/.test(item.notice);
export const blobNote = (item) => t(reopens(item) ? "blob.noteReopen" : "blob.note", { app: appOf(item) });
export function blobWhy(item) {
  const why = (item.protected || "").split("；").filter(Boolean).map(plainly);
  return why.length && why.every(Boolean) ? why.join(" · ") : t("blob." + (BLOB.includes(item.blobState) ? item.blobState : "unknown"), { app: appOf(item) });
}
export const sentences = (...parts) => parts.filter(Boolean).join(current === "zh" ? "" : " ");
export const listing = (names) => names.join(current === "zh" ? "、" : ", ");
export const dictionaries = { zh, en };
