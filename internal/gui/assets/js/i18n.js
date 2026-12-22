const zh = {
  "nav.clean": "清理", "nav.history": "历史", "nav.settings": "设置", "nav.label": "页面",
  "act.rescan": "重新扫描", "act.scan": "开始扫描", "act.cancel": "取消", "act.close": "关闭", "act.retry": "重试", "act.add": "添加", "act.remove": "移除", "act.reveal": "在文件夹中显示", "act.protect": "永不清理", "act.undo": "撤销", "act.done": "完成",

  "sum.ready": "可以放心清理", "sum.picked": "已选中",
  "sum.why": "{n} 项能重新生成，并且 7 天没有动过", "sum.whyPicked": "已选 {n} 项",
  "sum.whyAged": "{n} 项：能重新生成的，和 30 天没用过的旧会话", "sum.found": "共找到 {size}", "sum.scanned": "{ago}扫描",
  "sum.nothing": "没有可以清理的东西", "sum.nothingWhy": "扫描范围里没有找到 Agent 留下的垃圾。",
  "sum.recentOnly": "暂时没有默认要清理的", "sum.recentOnlyWhy": "找到的项目最近都有改动，需要的话可以在下面手动勾选。",
  "scan.refresh": "正在更新上次结果，完成后可清理", "scan.title": "正在扫描", "scan.soFar": "已经找到", "scan.rest": "其余项目", "scan.found": "已找到 {n} 项", "scan.measured": "正在计算大小，{done} / {total}", "scan.note": "只读取，不会改动任何文件", "scan.asking": "macOS 可能正在询问是否允许访问文件夹。选择允许后会继续；不允许的话，AJK 会跳过那里。",
  "scan.failed": "扫描没有完成", "scan.first": "看看 Agent 留下了多少垃圾",
  "run.title": "正在清理", "run.progress": "{done} / {total} 项", "run.freed": "已腾出约 {size}",
  "run.done": "已腾出约", "run.doneSub": "清理了 {n} 项", "run.failedCount": "{n} 项没有清理", "run.failedAll": "没有清理成功", "run.stopped": "清理中途停止",

  "kind.dependency": "依赖", "kind.build": "构建产物", "kind.worktree": "临时工作区", "kind.session": "日志和会话", "kind.cache": "工具缓存", "kind.agent-file": "Agent 写的文件",
  "kind.agent-log": "日志", "kind.agent-session": "会话", "kind.tool-cache": "工具缓存",
  "kind.filterOn": "只看{kind}", "kind.of": "已选 {a}，共 {b}",

  "list.search": "搜索项目或路径", "list.group": "分组方式", "list.sort": "排序方式",
  "group.none": "不属于某个项目", "stack.name": "{agent} 的会话和日志", "stack.files": "{n} 个文件", "stack.old": "{n} 个超过 30 天没用",
  "cache.title": "开发工具缓存", "cache.sub": "所有项目共用，清掉后会重新下载",
  "tool.npm": "npm", "tool.pnpm": "pnpm 存储 {v}", "tool.yarn": "Yarn", "tool.bun": "Bun", "tool.pip": "pip", "tool.go": "Go 构建缓存", "tool.go-mod": "Go 模块", "tool.note.go-mod": "清掉后，离线时可能无法构建", "tool.note.pnpm": "pnpm 只清掉没有项目在用的部分，实际腾出的会比这个少", "tool.note.bun": "清掉后，可能要重新安装依赖",
  "group.project": "项目", "group.agent": "Agent", "group.kind": "类型", "sort.size": "占用最大", "sort.idle": "最久没动",
  "list.items": "{n} 项", "list.none": "没有符合条件的项", "list.clearFilter": "清除筛选",
  "list.workedHere": "{agents} 在这里工作过", "list.unknownAgent": "来源未知",
  "list.selectGroup": "选择 {name} 的全部项", "list.selectItem": "选择 {name}",
  "list.included": "随工作区一起删除", "list.estimate": "共 {content}，其余与别处共用，删了不腾空间", "list.partial": "大小未测完", "list.branch": "分支 {name}", "list.detached": "未在分支上",
  "prot.title": "受保护，不会清理", "prot.sub": "{n} 项，展开看原因",
  "report.title": "Agent 写的文件", "report.sub": "{n} 个，仅供查看，AJK 不会删除",

  "bar.picked": "已选 {n} 项", "bar.none": "没有选中任何项", "bar.reset": "恢复默认", "bar.clear": "全不选", "bar.clean": "清理…", "bar.wait": "更新完就能清理",

  "sheet.title": "清理 {n} 项，腾出约 {size}？", "sheet.checking": "正在重新检查 {n} 项", "sheet.checkingSub": "确认它们没有新改动，也没有被程序占用",
  "sheet.permanent": "直接删除", "sheet.permanentWhy": "依赖和构建产物。删除后要重新安装或构建，不能撤销。",
  "sheet.cache": "清空工具缓存", "sheet.cacheWhy": "由 npm、Go 等工具自己的命令清理。以后用到时会重新下载，不能撤销。", "sheet.trash": "移到回收站", "sheet.trashWhy": "日志和会话。可以在历史里撤销。",
  "sheet.worktree": "移除工作区", "sheet.worktreeWhy": "提交仍在仓库里，但绑定这个工作区的 Agent 会话可能无法继续。远端状态以本地记录为准。",
  "sheet.dropped": "重新检查后，{n} 项不再清理", "sheet.go": "清理 {size}", "sheet.empty": "选中的项现在都不能清理", "sheet.expired": "检查结果已过期，请重新确认",
  "sheet.more": "另外 {n} 项",

  "his.empty": "还没有清理记录", "his.emptySub": "每次清理的内容都会记在这里。", "his.freed": "腾出约 {size}", "his.items": "{n} 项", "his.failed": "{n} 项失败", "his.incomplete": "中途中断",
  "his.undoing": "正在撤销", "his.undone": "已放回原处", "his.total": "累计腾出约", "his.runs": "{n} 次清理",
  "his.noDetail": "这次没有逐项记录", "his.broken": "历史记录读不出来", "his.brokenSub": "清理功能不受影响，但暂时看不到以前的记录，也不能撤销。",

  "set.look": "外观", "set.theme": "主题", "set.lang": "语言", "opt.system": "跟随系统", "opt.light": "浅色", "opt.dark": "深色",
  "set.roots": "扫描范围", "set.rootsSub": "AJK 只在这些文件夹里找。Agent 工作过的项目会自动加进来。", "set.rootPath": "文件夹路径", "set.pick": "选择…",
  "src.default": "默认", "src.user": "你添加的", "src.agent": "{agents} 用过",
  "set.protect": "永不清理", "set.protectSub": "这些项目和文件夹，无论如何都不会动。", "set.protectNone": "还没有添加。在清理列表里也可以直接把项目加进来。",
  "set.agents": "Agent", "set.agentsSub": "关掉后，不再查找它留下的东西。",
  "set.remind": "定期提醒", "set.remindSub": "定期扫描，垃圾太多时通知你。永远不会自动删除。", "set.interval": "扫描间隔", "set.threshold": "超过多少时提醒",
  "unit.hours": "每 {n} 小时", "unit.day": "每天", "unit.week": "每周",
  "set.about": "关于", "set.version": "版本", "set.local": "AJK 只在这台电脑上工作，不上传任何数据。",

  "time.unknown": "时间未知", "time.now": "刚刚", "time.minutes": "{n} 分钟前", "time.hours": "{n} 小时前", "time.days": "{n} 天前", "time.months": "{n} 个月前",
  "panel.open": "打开 AJK", "panel.quit": "退出", "panel.top": "占用最多的项目",
  "err.offline": "连不上 AJK。如果它已经退出，请重新打开。", "err.broken": "AJK 返回的内容不完整，请重试。", "err.busy": "正在扫描或清理，请等它完成。", "err.http": "操作没有成功，请重试。",
  "protected.added": "已加入永不清理", "saved": "已保存",
};

const en = {
  "nav.clean": "Clean up", "nav.history": "History", "nav.settings": "Settings", "nav.label": "Pages",
  "act.rescan": "Scan again", "act.scan": "Scan", "act.cancel": "Cancel", "act.close": "Close", "act.retry": "Try again", "act.add": "Add", "act.remove": "Remove", "act.reveal": "Show in folder", "act.protect": "Never clean", "act.undo": "Undo", "act.done": "Done",

  "sum.ready": "Safe to clean", "sum.picked": "Selected",
  "sum.why": "{n} items that can be rebuilt and have not changed for 7 days", "sum.whyPicked": "{n} items selected",
  "sum.whyAged": "{n} items: files that can be rebuilt, and sessions idle for 30 days", "sum.found": "{size} found", "sum.scanned": "Scanned {ago}",
  "sum.nothing": "Nothing to clean", "sum.nothingWhy": "No agent leftovers were found in the folders AJK scans.",
  "sum.recentOnly": "Nothing selected by default", "sum.recentOnlyWhy": "Everything found changed recently. You can still pick items below.",
  "scan.refresh": "Updating previous results. Cleanup will be available shortly.", "scan.title": "Scanning", "scan.soFar": "Found so far", "scan.rest": "Other projects", "scan.found": "{n} items so far", "scan.measured": "Measuring {done} of {total}", "scan.note": "Read only. No files are changed.", "scan.asking": "macOS may be asking whether AJK can open a folder. Allow it to continue, or AJK skips that folder.",
  "scan.failed": "The scan did not finish", "scan.first": "See what your agents left behind",
  "run.title": "Cleaning", "run.progress": "{done} of {total}", "run.freed": "About {size} freed",
  "run.done": "Estimated savings", "run.doneSub": "{n} items cleaned", "run.failedCount": "{n} items were not cleaned", "run.failedAll": "Nothing was cleaned", "run.stopped": "Cleaning stopped early",

  "kind.dependency": "Dependencies", "kind.build": "Build output", "kind.worktree": "Worktrees", "kind.session": "Logs and sessions", "kind.cache": "Tool caches", "kind.agent-file": "Files written by agents",
  "kind.agent-log": "Log", "kind.agent-session": "Session", "kind.tool-cache": "Tool cache",
  "kind.filterOn": "Show only {kind}", "kind.of": "{a} selected of {b}",

  "list.search": "Search projects or paths", "list.group": "Group by", "list.sort": "Sort by",
  "group.none": "Not in a project", "stack.name": "{agent} sessions and logs", "stack.files": "{n} files", "stack.old": "{n} idle for over 30 days",
  "cache.title": "Developer tool caches", "cache.sub": "shared by every project, downloaded again when needed",
  "tool.npm": "npm", "tool.pnpm": "pnpm store {v}", "tool.yarn": "Yarn", "tool.bun": "Bun", "tool.pip": "pip", "tool.go": "Go build cache", "tool.go-mod": "Go modules", "tool.note.go-mod": "Builds may fail offline afterwards", "tool.note.pnpm": "pnpm only removes what no project uses, so less than this will be freed", "tool.note.bun": "Dependencies may need installing again",
  "group.project": "Project", "group.agent": "Agent", "group.kind": "Kind", "sort.size": "Largest", "sort.idle": "Longest idle",
  "list.items": "{n} items", "list.none": "Nothing matches", "list.clearFilter": "Clear filters",
  "list.workedHere": "{agents} worked here", "list.unknownAgent": "Unknown source",
  "list.selectGroup": "Select everything in {name}", "list.selectItem": "Select {name}",
  "list.included": "Removed with its worktree", "list.estimate": "{content} in total. The rest is shared with other copies and frees nothing.", "list.partial": "size incomplete", "list.branch": "branch {name}", "list.detached": "not on a branch",
  "prot.title": "Protected, never cleaned", "prot.sub": "{n} items. Open to see why.",
  "report.title": "Files written by agents", "report.sub": "{n} files, for your information. AJK never deletes them.",

  "bar.picked": "{n} selected", "bar.none": "Nothing selected", "bar.reset": "Reset", "bar.clear": "Clear", "bar.clean": "Clean up…", "bar.wait": "Ready once the update is done",

  "sheet.title": "Clean {n} items and free about {size}?", "sheet.checking": "Checking {n} items again", "sheet.checkingSub": "Making sure nothing changed and nothing is in use",
  "sheet.permanent": "Delete", "sheet.permanentWhy": "Dependencies and build output. You will need to install or build again. This cannot be undone.",
  "sheet.cache": "Clear tool caches", "sheet.cacheWhy": "Cleared with each tool's own command. Downloaded again when needed. This cannot be undone.", "sheet.trash": "Move to Trash", "sheet.trashWhy": "Logs and sessions. You can undo this from History.",
  "sheet.worktree": "Remove worktrees", "sheet.worktreeWhy": "Commits stay in the repository, but agent sessions tied to a worktree may not resume. Remote status is from your local records.",
  "sheet.dropped": "{n} items will be left alone after the new check", "sheet.go": "Clean {size}", "sheet.empty": "None of the selected items can be cleaned now", "sheet.expired": "The check has expired. Please confirm again.",
  "sheet.more": "{n} more",

  "his.empty": "No clean-ups yet", "his.emptySub": "Everything you clean is recorded here.", "his.freed": "About {size} freed", "his.items": "{n} items", "his.failed": "{n} failed", "his.incomplete": "Interrupted",
  "his.undoing": "Undoing", "his.undone": "Put back", "his.total": "Estimated total savings", "his.runs": "{n} clean-ups",
  "his.noDetail": "No item records for this run", "his.broken": "History could not be read", "his.brokenSub": "Cleaning still works, but past runs cannot be shown or undone for now.",

  "set.look": "Appearance", "set.theme": "Theme", "set.lang": "Language", "opt.system": "System", "opt.light": "Light", "opt.dark": "Dark",
  "set.roots": "Folders to scan", "set.rootsSub": "AJK only looks in these folders. Projects your agents worked in are added for you.", "set.rootPath": "Folder path", "set.pick": "Choose…",
  "src.default": "Default", "src.user": "Added by you", "src.agent": "Used by {agents}",
  "set.protect": "Never clean", "set.protectSub": "These projects and folders are never touched.", "set.protectNone": "Nothing here yet. You can also add a project from the clean-up list.",
  "set.agents": "Agents", "set.agentsSub": "Turn one off to stop looking for what it leaves behind.",
  "set.remind": "Reminders", "set.remindSub": "Scan regularly and notify you when junk piles up. Nothing is ever deleted automatically.", "set.interval": "Scan", "set.threshold": "Remind me above",
  "unit.hours": "Every {n} hours", "unit.day": "Every day", "unit.week": "Every week",
  "set.about": "About", "set.version": "Version", "set.local": "AJK works on this computer only and uploads nothing.",

  "time.unknown": "unknown time", "time.now": "just now", "time.minutes": "{n} min ago", "time.hours": "{n} h ago", "time.days": "{n} days ago", "time.months": "{n} months ago",
  "panel.open": "Open AJK", "panel.quit": "Quit", "panel.top": "Largest projects",
  "err.offline": "AJK is not responding. If it has quit, open it again.", "err.broken": "AJK sent an incomplete reply. Please try again.", "err.busy": "A scan or clean-up is running. Please wait for it to finish.", "err.http": "That did not work. Please try again.",
  "protected.added": "Added to Never clean", "saved": "Saved",
};

// English needs a second form for one thing.
const one = {
  "sum.why": "1 item that can be rebuilt and has not changed for 7 days", "sum.whyPicked": "1 item selected", "scan.found": "1 item so far", "run.doneSub": "1 item cleaned", "run.failedCount": "1 item was not cleaned",
  "list.items": "1 item", "stack.files": "1 file", "stack.old": "1 idle for over 30 days", "prot.sub": "1 item. Open to see why.", "report.sub": "1 file, for your information. AJK never deletes it.", "sheet.title": "Clean 1 item and free about {size}?", "sheet.checking": "Checking 1 item again", "sheet.dropped": "1 item will be left alone after the new check",
  "his.items": "1 item", "his.runs": "1 clean-up", "time.days": "1 day ago", "time.months": "1 month ago",
};

// The backend explains protection in Chinese. Known reasons have an English form.
const reasons = [
  [/^密钥或环境文件/, "Contains keys or an .env file"], [/^Git 跟踪文件/, "Contains files tracked by Git"], [/^正被占用/, "In use by a running program"],
  [/^白名单/, "On your Never clean list"], [/^等待复核/, "Waiting for the next check"], [/^嵌套 Git 仓库/, "Contains another Git repository"], [/^存在未提交或未跟踪改动/, "Has uncommitted changes"],
  [/^未推送或合并状态未知/, "Has commits that may not be pushed"], [/^工作树已锁定/, "Worktree is locked"], [/^存在被 Git 隐藏的本地文件/, "Has local changes hidden from Git"],
  [/^占用状态未知/, "Could not check whether it is in use"], [/^Git 状态未知/, "Could not read Git status"], [/^忽略的非产物/, "Has ignored files that may be your only copy:"],
  [/^大小未知或不完整|^统计不完整|^incomplete measurement/, "Size could not be measured"], [/^包含子模块/, "Contains submodules"], [/^扫描后有改动/, "Changed since the scan"], [/no such file|cannot find/i, "It is already gone"], [/^工具报告的缓存路径不匹配/, "The installed version of this tool does not use this cache, so it was left alone"], [/^同步盘/, "In a cloud-synced folder"],
];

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
  const parts = text.split("；").filter(Boolean);
  if (current === "zh") return parts.map((p) => (/no such file|cannot find/i.test(p) ? "已经不在了" : /^工具报告的缓存路径不匹配/.test(p) ? "现在安装的工具版本不用这份缓存，没有清理" : p).replace(/工作树/g, "工作区").replace(/^忽略的非产物 "(.*)"$/, "$1 被 Git 忽略，可能是唯一的一份"));
  return parts.map((p) => {
    const known = reasons.find(([pattern]) => pattern.test(p));
    const name = p.match(/"(.*)"/);
    return known ? known[1] + (known[1].endsWith(":") && name ? " " + name[1] : "") : p;
  });
}
const agentNames = { claudecode: "Claude Code", codex: "Codex", cursor: "Cursor", t3: "T3 Code" };
export const agentName = (id) => agentNames[id] || id || t("list.unknownAgent");
// A tool this page does not know yet is shown by its own name.
export function toolName(id) {
  const [base, v] = /^pnpm-/.test(id) ? id.split("-") : [id, ""];
  const name = t("tool." + base, { v });
  return name.startsWith("tool.") ? id : name;
}
export const toolNote = (id) => {
  const key = "tool.note." + (/^pnpm-/.test(id) ? "pnpm" : id), note = t(key);
  return note === key ? "" : note;
};
export const listing = (names) => names.join(current === "zh" ? "、" : ", ");
export const dictionaries = { zh, en };
