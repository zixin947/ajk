// Serves the real page over an in-memory backend that follows the UI contract.
// Nothing here touches the disk outside this folder, and nothing is deleted.
import http from "node:http";
import { readFile } from "node:fs/promises";
import { extname, join, normalize } from "node:path";
import { fileURLToPath } from "node:url";
import { KINDS, estimate, index, kindOf, merged, pieces, reportOnly, temp, toTrash, whole as entire, within } from "../assets/js/model.js";
import { answers } from "./usage.mjs";

const assets = fileURLToPath(new URL("../assets/", import.meta.url));
const types = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml" };
const day = 86400e3;

export function fixture(now = Date.now()) {
  const home = "/Users/sam";
  const items = [];
  const put = (project, rel, kind, bytes, days, extra = {}) => {
    const root = extra.root || `${home}/code/${project}`;
    const path = extra.path || `${root}/${rel}`;
    const rebuildable = ["dependency", "build", "test-output"].includes(kind);
    items.push({
      id: `id-${items.length + 1}`, path, kind, agent: extra.agent || "", rebuildable,
      project: { root, name: project, agents: extra.agents || [] },
      size: { bytes, status: extra.status || "complete" }, lastActivity: new Date(now - days * day).toISOString(),
      protected: extra.protected || "", defaultSelected: (rebuildable && days > 7 && !extra.protected),
      ...(extra.tool ? { tool: extra.tool } : {}),
      deleteMode: { worktree: "git-worktree-remove", "agent-session": "report-only", "agent-log": "report-only", "agent-file": "report-only", "tool-cache": "owner-command" }[kind] || "permanent",
      ...(extra.branch ? { branch: extra.branch, head: "9f2c1e7" } : {}),
    });
  };
  put("storefront", "node_modules", "dependency", 1.42e9, 34, { agents: ["claudecode", "codex"] });
  put("storefront", ".next", "build", 612e6, 34, { agents: ["claudecode", "codex"] });
  put("storefront", "packages/ui/node_modules", "dependency", 188e6, 41, { agents: ["claudecode", "codex"] });
  put("ledger-engine", "target", "build", 6.3e9, 19, { agents: ["codex"] });
  put("notes-app", "node_modules", "dependency", 874e6, 2, { agents: ["t3"] });
  put("notes-app", "dist", "build", 41e6, 0.1, { agents: ["t3"] });
  put("forecast", ".venv", "dependency", 2.1e9, 63, {});
  put("forecast", "__pycache__", "build", 3.4e6, 63, {});
  const tree = `${home}/.codex/worktrees/a41f/storefront`;
  put("storefront", "", "worktree", 1.61e9, 12, { path: tree, agent: "codex", branch: "fix/cart-rounding" });
  put("storefront", "", "dependency", 1.39e9, 12, { path: `${tree}/node_modules`, agent: "codex" });
  put("ledger-engine", "", "worktree", 74e6, 5, { path: `${home}/.t3/worktrees/ledger/7be0`, agent: "t3", protected: "存在未提交或未跟踪改动；未推送或合并状态未知", branch: "spike/fx" });
  put("storefront", "", "agent-session", 212e6, 48, { path: `${home}/.claude/projects/storefront/2f1c.jsonl`, agent: "claudecode" });
  for (const [n, days] of [[1, 41], [2, 6], [3, 3]]) put("storefront", "", "agent-session", n * 1e6, days, { path: `${home}/.codex/sessions/2026/12/rollout-${n}.jsonl`, agent: "codex" });
  put("", "", "agent-session", 4e6, 2, { root: home, path: `${home}/.claude/projects/home/77.jsonl`, agent: "claudecode" });
  put("开发工具缓存", "", "tool-cache", 9.4e9, 1, { root: home, path: `${home}/Library/Caches/go-build`, tool: "go" });
  put("开发工具缓存", "", "tool-cache", 1.4e9, 1, { root: home, path: `${home}/go/pkg/mod`, tool: "go-mod" });
  put("site", "dist", "build", 9e6, 90, { protected: "密钥或环境文件" });
  put("notes-app", "scratch_test.py", "agent-file", 4100, 3, { agent: "codex" });
  put("storefront", "playwright-report", "test-output", 4e6, 34, { agents: ["claudecode", "codex"] });
  return items;
}

// What newer scans add: projects still in progress, how to get dependencies
// back, merged worktrees and old branches.
export function richer(now = Date.now()) {
  const items = fixture(now), home = "/Users/sam", iso = (days) => new Date(now - days * day).toISOString();
  for (const i of items) {
    i.projectActivity = i.project.name === "notes-app" ? iso(0.1) : i.project.name === "forecast" ? iso(63) : iso(12);
    if (i.kind === "dependency") [i.restore, i.restoreCommand] = i.path.includes("node_modules") ? ["locked", "pnpm install --frozen-lockfile"] : ["none", ""];
    if (i.restore === "none") i.defaultSelected = false;
    if (i.restoreCommand) i.restoreDir = i.path.replace(/\/node_modules$/, "");
    if (i.kind === "worktree") [i.merged, i.mergedInto] = i.protected ? ["no", "main"] : ["yes", "main"];
  }
  return items;
}
// What AJK can say about where things come from: a command an agent ran, or
// nothing at all. toolbox was only ever opened in an editor.
export function sourced(now = Date.now()) {
  const items = richer(now), home = "/Users/sam", at = (path) => items.find((i) => i.path === `${home}/code/${path}`);
  at("storefront/node_modules").madeBy = { agent: "claudecode", at: new Date(now - 34 * day).toISOString(), how: "command", what: "install" };
  at("ledger-engine/target").madeBy = { agent: "codex", at: new Date(now - 60 * day).toISOString(), how: "command", what: "build" };
  const own = (rel, kind, bytes, extra) => items.push({ ...structuredClone(at("storefront/node_modules")), madeBy: undefined, id: `own-${rel}`, path: `${home}/IdeaProjects/toolbox/${rel}`, kind, project: { root: `${home}/IdeaProjects/toolbox`, name: "toolbox", agents: [] }, size: { bytes, status: "complete" }, defaultSelected: false, noRecord: true, ...extra });
  own("web/node_modules", "dependency", 780e6, { restoreDir: `${home}/IdeaProjects/toolbox/web` });
  own("target", "build", 310e6, { restore: undefined, restoreCommand: undefined, restoreDir: undefined });
  return items;
}
// What agents keep for themselves, as a newer backend sums it up. The sessions
// and logs of the fixture are still listed one by one. Those of Cursor and T3
// are in none of the sums.
export function stored(now = Date.now(), home = "/Users/sam") {
  const support = `${home}/Library/Application Support`, old = (agent, kind, path, bytes) => ({ ...only(`old-${path}`, kind, path, bytes), agent });
  const only = (id, kind, path, bytes, status = "complete") => ({ id, path, kind, agent: "", project: { root: "", name: "", agents: null }, size: { bytes, status }, lastActivity: new Date(now - day).toISOString(), rebuildable: false, defaultSelected: false, protected: "仅显示占用", deleteMode: "report-only" });
  const sum = (agent, storageKind, path, bytes, notice, status) => ({ ...only(`sum-${path}`, "agent-storage", path, bytes, status), agent, storageKind, notice });
  return [
    sum("claudecode", "session", `${home}/.claude/projects`, 2.1e9, "项目会话、子 Agent 记录和工具输出。会话保留天数可在 Claude Code 中用 cleanupPeriodDays 设置。"),
    sum("claudecode", "log", `${home}/.claude/debug`, 860e6, "Claude Code 调试日志"),
    sum("claudecode", "snapshot", `${home}/.claude/file-history`, 1.3e9, "Claude Code 文件历史快照", "partial"),
    sum("claudecode", "vm", `${support}/Claude/vm_bundles`, 11.2e9, "Claude 桌面版虚拟机，按已分配磁盘块统计"),
    sum("codex", "session", `${home}/.codex/sessions`, 640e6, "Codex 会话记录"),
    sum("codex", "session", `${home}/.codex/archived_sessions`, 120e6, "Codex 已归档会话"),
    sum("codex", "database", `${home}/.codex/logs_2.sqlite`, 3.4e9, "Codex 诊断日志数据库"),
    sum("codex", "database", `${home}/.codex/logs_2.sqlite-wal`, 210e6, "Codex 诊断日志数据库的预写日志"),
    sum("cursor", "database", `${support}/Cursor/User/globalStorage/state.vscdb`, 1.8e9, "Cursor 全局状态数据库"),
    sum("opencode", "snapshot", `${home}/.local/share/opencode/snapshot`, 0, "OpenCode 文件快照", "unknown"),
    sum("gemini", "other", `${home}/.gemini/tmp`, 46e6, "Gemini CLI 项目临时数据，包含会话记录"),
    old("gemini", "agent-session", `${home}/.gemini/tmp/9f2c/chats/session-1.json`, 5e6),
    old("cursor", "agent-session", `${home}/.cursor/chats/7a/1c/meta.json`, 2e6), old("cursor", "agent-session", `${home}/.cursor/chats/7a/2d/meta.json`, 3e6),
    old("t3", "agent-log", `${home}/.t3/userdata/logs/provider/events.a1.log`, 90e6),
  ];
}
// Caches of more tools. How much uv frees is not known beforehand, and Homebrew
// is only shown: for both, freeable is 0. An npm too old for it leaves its npx copies.
export function caches(home = "/Users/sam", old = false) {
  const one = (tool, path, size, extra) => ({ id: `cache-${tool}`, path: `${home}/${path}`, kind: "tool-cache", tool, agent: "", project: { root: home, name: "开发工具缓存", agents: null }, size: { status: "complete", ...size }, lastActivity: new Date().toISOString(), rebuildable: true, defaultSelected: false, protected: "", deleteMode: "owner-command", ...extra });
  return [
    one("npx", ".npm/_npx", { bytes: 420e6 }, old && { protected: "npm 不可用或不支持清理 npx 副本", deleteMode: "report-only" }),
    one("uv", ".cache/uv", { bytes: 3.2e9, freeable: 0 }, { notice: "仅移除未使用的缓存，实际释放量可能少于总占用，未计入预计释放量" }),
    one("brew", "Library/Caches/Homebrew", { bytes: 1.1e9, freeable: 0 }, { protected: "仅显示 Homebrew 缓存占用", deleteMode: "report-only", notice: "brew cleanup 还会移除已安装的旧版本，无法将执行范围限定在预览清单内" }),
  ];
}
// Caches AJK deletes by itself, and more that are only shown. Xcode has one for
// each project: of these one is gone, one was used lately, one belongs to nobody knows what.
export function builds(now = Date.now(), home = "/Users/sam", more = 0) {
  const one = (tool, path, bytes, extra) => ({ id: `${tool}-${path.split("/").pop()}`, path: `${home}/${path}`, kind: "tool-cache", tool, agent: "", project: { root: `${home}/${path.split("/").slice(0, -1).join("/")}`, name: "开发工具缓存", agents: null }, size: { bytes, status: "complete" }, lastActivity: new Date(now - 9 * day).toISOString(), rebuildable: true, defaultSelected: false, protected: "", deleteMode: "permanent", ...extra });
  const cargo = (tool, path, bytes) => one(tool, path, bytes, { notice: "Cargo 需要重新下载或解包，离线时可能无法构建" });
  const only = (bytes, why) => ({ size: { bytes, status: "complete", freeable: 0 }, deleteMode: "report-only", protected: why });
  const built = (name, bytes, extra = {}) => one("xcode-derived", `Library/Developer/Xcode/DerivedData/${name}-abcdefghijklmnopqrstuvwxyzaa`, bytes, { project: { root: `${home}/code/${name}/${name}.xcodeproj`, name, agents: null }, notice: "Xcode 会重新生成构建数据和索引", ...extra });
  const lost = built("Mismatch", 210e6, { ...only(210e6, "无法核实 Xcode 工作区路径"), notice: undefined });
  return [
    cargo("cargo-registry-cache", ".cargo/registry/cache", 730e6), cargo("cargo-registry-src", ".cargo/registry/src", 2.4e9), cargo("cargo-checkouts", ".cargo/git/checkouts", 350e6),
    one("gradle", ".gradle/caches", 0, { ...only(5.2e9, "仅显示占用"), notice: "共享缓存或浏览器安装，无法安全预估移除范围" }),
    one("playwright", "Library/Caches/ms-playwright", 0, { ...only(1.3e9, "仅显示占用"), notice: "共享缓存或浏览器安装，无法安全预估移除范围" }),
    built("Lantern", 3.1e9), built("Tidepool", 1.7e9, { notice: "项目已不在，原路径未找到工作区" }), built("Harbor", 940e6, only(940e6, "最近七天仍有使用或时间未知")),
    { ...lost, project: { root: `${home}/Library/Developer/Xcode/DerivedData`, name: lost.path.split("/").pop(), agents: null } },
    ...Array.from({ length: more }, (_, i) => built(`Sample${i + 1}`, (i + 1) * 40e6)),
  ];
}
// What agents have left of themselves: old copies of their programs, and caches
// their apps make again. Codex's app is running, so its caches have to wait.
export function spares(now = Date.now(), home = "/Users/sam") {
  const one = (kind, agent, path, bytes, days, extra) => ({ id: `spare-${agent}-${path.split("/").pop()}`, path: `${home}/${path}`, kind, agent, project: { root: home, name: "Agent 程序和缓存", agents: null }, size: { bytes, status: "complete" }, lastActivity: new Date(now - days * day).toISOString(), rebuildable: true, defaultSelected: false, protected: "", deleteMode: "permanent", ...extra });
  const old = (agent, path, version, bytes, days, extra) => one("agent-version", agent, path, bytes, days, { version, notice: "旧版程序，删除后无法撤销", ...extra });
  const app = (agent, name, sizes, extra) => ["Cache", "Code Cache", "GPUCache"].map((dir, i) => one("agent-cache", agent, `Library/Application Support/${name}/${dir}`, sizes[i], 1, { notice: `${name} 桌面版网页缓存，退出应用后可清理`, ...extra }));
  return [
    old("claudecode", ".local/share/claude/versions/2.1.9", "2.1.9", 214e6, 41), old("claudecode", ".local/share/claude/versions/2.1.101", "2.1.101", 221e6, 20),
    ...app("claudecode", "Claude", [380e6, 62e6, 9e6]),
    old("codex", ".codex/packages/standalone/releases/0.1.0-aarch64-apple-darwin", "0.1.0", 96e6, 33),
    ...app("codex", "Codex", [120e6, 31e6, 4e6], { protected: "Codex 正在运行" }),
    old("cursor", ".local/share/cursor-agent/versions/2026.10.01-fff1111", "2026.10.01-fff1111", 158e6, 60, { deleteMode: "report-only", protected: "无法核实 Cursor 旧版目录是否改动", notice: "没有可核实的安装完成时间或本地文件清单" }),
    one("agent-cache", "opencode", ".cache/opencode/node_modules", 87e6, 12, { notice: "OpenCode 会按需重新下载依赖，离线时可能无法使用" }),
  ];
}
// Worktrees that are only explained. One of them stands in a folder whose name
// means something to a shell.
export const AWKWARD = `/Users/sam/My Code/sam's "big" $HOME \`idea\` \\ 100%;&/tree`;
export function strays(now = Date.now(), home = "/Users/sam") {
  const one = (id, workspaceState, path, main, size, extra) => ({ id: `stray-${id}`, path, kind: "worktree", agent: "", project: { root: `${home}/code/${main}`, name: main, agents: [] }, size: { status: "complete", ...size }, lastActivity: new Date(now - 20 * day).toISOString(), rebuildable: false, defaultSelected: false, deleteMode: "report-only", workspaceState, ...extra });
  const locked = (id, programState, path, main, size, extra) => one(id, "locked", path, main, size, { programState, protected: "工作树已锁定", merged: "yes", branch: id, ...extra });
  return [
    one("orphan", "missing-main", `${home}/.codex/worktrees/c19a/atlas`, "atlas", { bytes: 1.2e9 }, { protected: "原位置找不到主仓库，工作区可能是唯一副本" }),
    one("entry", "registration-only", `${home}/.t3/worktrees/ledger/2b7d`, "ledger-engine", { bytes: 0, status: "unknown" }, { protected: "只剩 Git 登记，原位置找不到工作区目录" }),
    locked("busy", "running", `${home}/code/storefront/.claude/worktrees/checkout`, "storefront", { bytes: 640e6 }, { lockReason: "claude session 7f3a", holders: [{ pid: 9, started: "1", name: "claude" }] }),
    locked("idle", "stopped", AWKWARD, "storefront", { bytes: 310e6 }, { lockReason: "keep until review" }),
    locked("odd", "unknown", `${home}/code/storefront/.claude/worktrees/search`, "storefront", { bytes: 95e6, status: "partial" }, { protected: "工作树已锁定；存在未提交或未跟踪改动" }),
  ];
}
// One Claude Code locked and left. AJK can take that lock off by itself.
export const leftover = (now = Date.now(), home = "/Users/sam") => ({ ...strays(now, home)[3], id: "left", path: `${home}/code/storefront/.claude/worktrees/coupon`, agent: "claudecode", branch: "HEAD", mergedInto: "main", size: { bytes: 540e6, status: "complete" }, protected: "", deleteMode: "git-worktree-remove", unlockable: true, lockReason: "claude agent coupon (pid 81037 start 123)", notice: "确认后先解除 Claude Code 遗留的锁，再移除工作区" });
export function branches(now = Date.now()) {
  const make = (id, name, repo, agent, days, merged, extra = {}) => ({ id, name, repo: `/Users/sam/code/${repo}`, agent, head: "9f2c1e7", updatedAt: new Date(now - days * day).toISOString(), merged, mergedInto: "main", protected: "", ...extra });
  return [make("b1", "codex/cart-rounding", "storefront", "codex", 41, "yes"), make("b2", "claude/fix-login", "storefront", "claudecode", 58, "yes"), make("b3", "codex/fx-spike", "ledger-engine", "codex", 77, "no"), make("b4", "t3/old-idea", "notes-app", "t3", 90, "unknown")];
}

// Programs that keep folders in use, by item. deaf ones ignore a polite request,
// back ones start again by themselves, and then is what the folder is kept for afterwards.
export function holding(now = Date.now()) {
  const one = (pid, name, days, extra = {}) => ({ pid, started: String((now - days * day) * 1000), since: new Date(now - days * day).toISOString(), name, runtime: "", app: false, inside: false, orphan: false, startedBy: "", canStop: true, why: "", ...extra });
  return {
    "id-4": { holders: [one(501, "Ledger", 4, { app: true, inside: true }), one(502, "Ledger", 4, { app: true, inside: true })] },
    "id-1": { holders: [one(733, "vite", 7, { runtime: "node", orphan: true })] },
  };
}

// How short of room the disk is. The backend works this out, and the page only shows it.
const strain = ({ free, total }) => Math.max(0, Math.min(1, (0.2 - free / total) / 0.15, (100e9 - free) / 90e9));

// What was found on each of the last days, and who added to it.
export function trend(now = Date.now()) {
  const sizes = [18.2, 20.7, 21.4, 22.9, 22.6, 25.3, 27.8, 19.2, 20.1, 23.9];
  const project = (root, name, agents, added, cleaned) => ({ root, name, agents, added, cleaned, net: added - cleaned });
  return {
    since: new Date(now - 7 * day).toISOString(), days: 7, added: 11.4e9, cleaned: 8.9e9, net: 2.5e9,
    projects: [
      project("/Users/sam/code/ledger-engine", "ledger-engine", ["codex", "orca"], 6.3e9, 5.1e9),
      project("cache", "", [], 2.9e9, 0),
      project("/Users/sam/code/storefront", "storefront", ["claudecode", "codex"], 1.5e9, 3.8e9),
      project("/Users/sam/code/notes-app", "notes-app", ["kiro"], 640e6, 0),
    ],
    points: sizes.map((n, i) => ({ time: new Date(now - (sizes.length - 1 - i) * day).toISOString(), bytes: n * 1e9 })),
  };
}

// What a deep check of one folder answers, on Windows only.
export function deepResult(root = "J:\\素材整理") {
  const unit = (id, path, keep, kind, why, bytes, extra = {}) => ({ id, path: `${root}\\${path}`, keep: keep ? `${root}\\${keep}` : root, kind, why, bytes, files: 1, choice: false, alt: false, altBytes: 0, mentions: [], mentioned: 0, altMentions: [], altMentioned: 0, gone: "", error: "", warning: "", ...extra });
  return {
    status: "done", id: "D1", root, name: root.split("\\").filter(Boolean).pop(), phase: "mentions", done: 0, total: 0, error: "", bytes: 24.6e9, files: 46235, warnings: [], run: null,
    units: [
      unit("u1", "旧工作区\\安装包副本", "原始安装包／海岸篇：灯塔与姐妹\\第一部与第二部\\灯塔与姐妹 Ver. 1.1.1\\灯塔与姐妹", "dir", "earlier", 1.52e9, { files: 8120, mentioned: 8, mentions: ["旧工作区\\logs\\r1\\README.txt:9", "旧工作区\\scripts\\build.py:31", "旧工作区\\notes.md:4"] }),
      unit("u2", "录像清单-第二版-60帧.rar", "录像清单-第二版-60帧", "archive", "unpacked", 549e6),
      unit("u3", "转场练习：推近，拉远，横移，淡入，淡出停顿.mp4", "参考\\转场练习：推近，拉远，横移，淡入，淡出停顿.mp4", "file", "earlier", 121e6),
      unit("u4", "旧工作区\\资料包-第三版", "资料包第三版.zip", "dir", "equal", 390e6, { files: 214, choice: true, alt: true, altBytes: 281e6, mentioned: 4, mentions: ["旧工作区\\scripts\\assemble.py:12"] }),
      unit("u5", "temp\\60fps\\35-04-trial.mp4", "temp\\60fps\\35-04.mp4", "file", "renamed", 34.2e6, { choice: true, alt: true, altBytes: 34.2e6, altMentioned: 1, altMentions: ["temp\\60fps\\35.txt:4"] }),
      unit("u6", "history\\full-export", "交付\\全部导出.rar", "dir", "inside", 14e6, { files: 96, choice: true }),
    ],
    places: [{ path: `${root}\\旧工作区\\export`, bytes: 3.83e9, type: ".unity", share: 0.88 }, { path: `${root}\\temp\\60fps`, bytes: 3.43e9, type: ".mp4", share: 1 }],
  };
}
// What a look at the projects of the last scan answers: things nobody needs any
// more, and copies.
export function leftResult(roots = ["J:\\素材整理", "D:\\film"]) {
  const unit = (id, root, path, kind, bytes, signs, extra = {}) => ({ id, root, path: `${root}\\${path}`, keep: "", kind, why: "left", signs, bytes, files: 1, choice: false, alt: false, gone: "", error: "", warning: "", ...extra });
  return {
    status: "done", id: "L1", root: "", name: "", phase: "", done: 0, total: 0, error: "", bytes: 70.6e9, files: 157435, places: [], warnings: [], run: null,
    units: [
      unit("l1", roots[1], "static-analysis\\downloads", "dir", 1.52e9, ["download", "untold", "unused"], { files: 12 }),
      unit("l2", roots[0], "temp\\edge-profile", "dir", 298e6, ["trial", "temp", "untold"], { files: 840, mentioned: 2, mentions: ["make.py", "tools\\cut.py"] }),
      unit("l3", roots[0], "frames", "dir", 1.43e9, ["build", "unused"], { files: 2400 }),
      unit("l4", roots[0], "downloads\\cmake.zip", "archive", 56e6, [], { why: "unpacked", keep: `${roots[0]}\\tools\\cmake-4.5.0`, signs: undefined }),
    ],
  };
}
const noDeep = { status: "idle", id: "", root: "", name: "", phase: "", done: 0, total: 0, error: "", bytes: 0, files: 0, units: [], places: [], warnings: [], run: null };

// How what agents keep for themselves has changed. It is compared within a day,
// so there may be this and nothing about projects yet: alone, with days at 0.
export const agentTrend = () => [
  { agent: "codex", bytes: 139586437120, net: 32212254720, days: 1, spike: true, storageKind: "log" },
  { agent: "claudecode", bytes: 6442450944, net: 2147483648, days: 1, spike: true, storageKind: "vm" },
  { agent: "gemini", bytes: 7516192768, net: 1073741824, days: 3, spike: false, storageKind: "other" },
  { agent: "opencode", bytes: 310e6, net: 0, days: 1, spike: false },
  { agent: "cursor", bytes: 7516192768, net: -1073741824, days: 2, spike: false },
];
export const onlyAgents = (agents = agentTrend()) => ({ agents, since: "0001-01-01T00:00:00Z", days: 0, added: 0, cleaned: 0, net: 0, projects: [], points: [] });

// A clean-up that was cut short. What had been started has no result, so all
// AJK knows is where to look. The rest went as far as it says.
export function interrupted(now = Date.now(), home = "/Users/sam") {
  const unsure = (id, kind, path, where = {}, extra = {}) => ({ type: "item", pending: true, id, kind, path, restoreCommand: "", result: { bytes: 0, mode: "permanent", error: "操作未确认完成，请核对原路径和目标位置", ...where }, ...extra });
  return {
    runId: "R3", time: new Date(now - 3600e3).toISOString(), bytes: 1.2e9, success: 1, failed: 1, skipped: 1, complete: false, undoable: false, trigger: "manual", pending: 5,
    items: [
      { type: "item", id: "p1", kind: "dependency", path: `${home}/code/older/node_modules`, restoreCommand: "yarn install", result: { bytes: 1.2e9, mode: "permanent" } },
      { type: "item", id: "p2", kind: "dependency", path: `${home}/code/site/node_modules`, restoreCommand: "npm ci", result: { bytes: 0, mode: "permanent", skipped: true, error: CHANGED } },
      { type: "item", id: "p3", kind: "build", path: `${home}/code/site/dist`, restoreCommand: "", result: { bytes: 0, mode: "permanent", stagingPath: `${home}/code/site/.dist.ajk-deleting-ABCDEFGHIJKLMNOPQRSTUVWXYZ`, error: HALFWAY } },
      unsure("p4", "dependency", `${home}/code/storefront/node_modules`, { stagingPath: `${home}/code/storefront/.node_modules.ajk-deleting-ZYXWVUTSRQPONMLKJIHGFEDCBA` }, { restoreCommand: "npm ci" }),
      unsure("p5", "worktree", `${home}/.codex/worktrees/a41f/storefront`, { mode: "git-worktree-remove" }),
      unsure("p6", "branch", `${home}/code/storefront`, { mode: "branch-delete" }, { repo: `${home}/code/storefront`, branch: "codex/cart-rounding" }),
      unsure("p7", "tool-cache", `${home}/Library/Caches/go-build`, { mode: "owner-command" }),
      unsure("p8", "build", `${home}/code/notes-app/dist`, { mode: "trash", trashPath: `${home}/.Trash/dist 2` }),
    ],
  };
}
// The same kind of run, later. What had no result can be told by now, though
// what was written down at the time still reads like an error.
export function settled(home = "/Users/sam") {
  const known = (id, kind, path, settled, extra = {}) => ({ type: "item", id, kind, path, settled, restoreCommand: "npm ci", restoreDir: path.replace(/\/node_modules$/, ""), result: { bytes: 0, mode: "permanent", stagingPath: `${path}.ajk-deleting-ABCDEFGHIJKLMNOPQRSTUVWXYZ`, error: "操作未确认完成，请核对原路径和目标位置" }, ...extra });
  return {
    runId: "R4", time: new Date(Date.now() - 7200e3).toISOString(), bytes: 0, success: 0, failed: 0, complete: false, undoable: false, trigger: "manual",
    items: [
      known("s1", "dependency", `${home}/code/storefront/node_modules`, "untouched"),
      known("s2", "dependency", `${home}/code/older/node_modules`, "gone"),
      known("s3", "branch", `${home}/code/storefront`, "untouched", { repo: `${home}/code/storefront`, branch: "codex/cart-rounding", restoreCommand: "", result: { bytes: 0, mode: "branch-delete" } }),
      known("s4", "dependency", `${home}/code/site/node_modules`, "replaced"),
      known("s5", "tool-cache", `${home}/Library/Caches/go-build`, "cache", { restoreCommand: "" }),
      known("s6", "build", `${home}/code/notes-app/dist`, "something-newer"),
    ],
  };
}
// Why an item was left alone just before it was to go, and what stopped one half way.
export const CHANGED = "恢复依据已变化或不可读，请重新扫描并重新确认";
export const MOVED = "；该项已随整个文件夹移入废纸篓";
export const HALFWAY = "暂存目录清理不完整: unlinkat .target.ajk-deleting-ABCDEFGHIJKLMNOPQRSTUVWXYZ/debug: permission denied";

// How much of a past clean-up went to the Trash, as the backend adds it up from its
// records. undefined: one of them does not say what was done with it.
const MODES = ["permanent", "owner-command", "git-worktree-remove", "branch-delete"];
const bin = (r) => r.mode === "trash" || Boolean(r.trashPath);
const binnedOf = (records) => {
  const done = records.map((i) => i.result).filter((r) => r && !r.error && !r.skipped);
  return done.every((r) => bin(r) || MODES.includes(r.mode)) ? done.reduce((n, r) => n + (bin(r) ? r.bytes : 0), 0) : undefined;
};

const idle = () => ({ status: "idle", startedAt: "", finishedAt: "", found: 0, done: 0, total: 0, current: "", error: "" });

export function mock({ items = fixture(), scanned = true, stale = false, scanMs = 900, stepMs = 60, brief = false, turns = (all) => all, fail = [], lang = "zh", theme = "system", shell = "web", platform = "darwin", planMs = 50, crates = 0, uncounted = false, silent = false, lagMs = 0, twigs = [], changed = {}, disk = { free: 212e9, total: 494e9 }, disks = null, grown = null, agents = ["claudecode", "codex", "cursor", "t3"], autoClean, update = null, latest = "", loadMs = 400, byHand = false, refusal = "", held = {}, stopMs = 50, personal = null, roots = [], skip = [], why = {}, freed = {}, stuck = {}, past = [], untilTold = false, named = false, unfit = {}, lumped = false, star = null, starMs = 50, gh = true, web = true, broken = false, deep = {}, left = {}, usage = null, ask = {}, loose = false, late = null, asBefore = false, stays = "", half = null, notes = {} } = {}) {
  // usage: one of the samples in usage.mjs. ask: how it answers what is asked about it.
  // loose: the sums are there whether or not they were asked for, and on any system.
  // late: what only the second part of a scan brings, as on the Mac: the rows and
  // the inventory of temps.mjs. That part takes ms, and with untilTold it waits for
  // finish() too. asBefore: the list is the one AJK kept when it was closed.
  if (usage) items = structuredClone(usage.state.result.items);
  if (late) items = [...items, ...structuredClone(late.items)];
  held = structuredClone(held);
  items = items.map((i) => (held[i.id] ? { ...i, protected: "正被占用", defaultSelected: false, holders: held[i.id].holders } : i));
  let occupied = late?.inventory;
  // The rows of a temporary folder next to the one for all of it.
  const cachesIn = (w) => items.filter((i) => temp(i) && !entire(i) && i.project.root === w.path);
  const requested = new Set();
  // Older backends do not say these things. Newer ones also count what the plan left out as skipped.
  const newer = skip.length > 0 || Object.keys(why).length > 0 || Object.keys(stuck).length > 0;
  // named: the result says which tool a cache belongs to.
  // brief: a run does not say what of it went to the Trash, nor which rows it is at.
  // turns: the order they go in, which need not be the one on the page.
  const token = "test-token";
  const refuse = (status, code, error) => Object.assign(new Error(error), { status, code });
  const kept = usage && answers(usage, ask, refuse), asked = [];
  let plan = null, check = null, halt = () => {}, finish = () => {}, step = () => {};
  const calls = [], ledger = new Map(); // what is written down of each run
  // Several drives, as on Windows. What is cleaned is on the last one, and the tightest is the disk.
  const drives = disks?.map((d) => ({ ...d, get strain() { return strain(this); } }));
  const state = {
    ...(star && { star: { starred: false, dismissed: false, ...star } }), // only a newer backend, on the Mac, knows of it
    update: update && { status: "idle", version: "", checkedAt: "", done: 0, total: 0, error: "", ...update },
    schema: 1, rev: 1, version: "0.1.0", platform, disk: disk && { ...disk, get strain() { return strain(this); } }, ...(drives && { disks: drives, get disk() { return drives.reduce((a, b) => (b.strain > a.strain ? b : a)); } }), trend: grown, scan: scanned && !stale && !asBefore ? { ...idle(), status: "done", finishedAt: new Date(Date.now() - 4 * 60e3).toISOString() } : idle(),
    result: scanned ? { ...result(), ...(asBefore && { scanId: "cached" }), stale: stale || asBefore, scannedAt: new Date().toISOString() } : null, run: null,
    history: [
      ...past.map(({ items: records, ...run }) => ({ ...(records && { trashBytes: binnedOf(records) }), ...run })),
      { runId: "R2", time: "2026-12-20T09:12:00+08:00", bytes: 212e6, trashBytes: 0, success: 3, failed: 0, complete: true, undoable: true },
      { runId: "R1", time: "2026-12-11T21:40:00+08:00", bytes: 7.8e9, trashBytes: 0, success: 41, failed: 2, complete: true, undoable: false, trigger: "auto" },
    ],
    settings: {
      language: lang, theme,
      roots: [{ path: "/Users/sam/code", sources: ["默认"], removable: false }, { path: "/Users/sam/Documents/lab", sources: ["claudecode", "t3"], removable: false }, { path: "/Volumes/work", sources: ["用户添加"], removable: true }, ...roots.map((r) => ({ removable: false, ...r }))],
      ...(personal && { personalFolders: { enabled: false, skipped: 0, denied: [], ...personal } }),
      protect: { paths: [], projects: ["/Users/sam/code/thesis"] },
      agents: agents.map((id) => ({ id, enabled: true, found: true })),
      reminder: { enabled: true, intervalHours: 24, thresholdBytes: 10e9, lowDisk: true },
      updates: { auto: true },
      ...(autoClean && { autoClean: { enabled: false, intervalDays: 7, idleDays: 14, lastRunAt: "", nextRunAt: "", skipped: "", preview: null, ...autoClean } }),
    },
  };
  if (usage) Object.assign(state, structuredClone({ ...usage.state, settings: { ...usage.state.settings, language: lang, theme } }), { platform, ...(grown && { trend: grown }), ...(!scanned && { result: null, scan: idle() }) });
  function result(part = false) {
    const all = items, sum = (list, of) => list.reduce((n, i) => n + of(i), 0), { parent } = index(all);
    if (part) return { ...result(), items: all.filter((i) => !temp(i)), inventory: null };
    return { ...(late && { inventory: occupied }), ...(kept && { usage: kept.usage }), scanId: "S" + Date.now(), items, branches: twigs, totalBytes: sum(items.filter((i) => !parent.has(i.id)), (i) => i.size.bytes), reclaimableBytes: sum(items.filter((i) => i.defaultSelected), estimate), warnings: [], roots: [], stale: false, scannedAt: new Date().toISOString() };
  }
  // What the contract calls scan.projects: named when found, then measured.
  function projects(found, done) {
    const all = items.filter((i) => !temp(i) && (!reportOnly(i) || kindOf(i) === "agent")), { own } = index(all), out = new Map();
    all.slice(0, found).forEach((i, n) => {
      // lumped: what an older backend does with an agent's old versions and caches.
      const kind = lumped && kindOf(i) === "agent" ? "cache" : kindOf(i), root = ["cache", "agent"].includes(kind) ? kind : i.project.root;
      if (!out.has(root)) out.set(root, { root, name: root === kind ? "" : i.project.name, agents: [], items: 0, done: 0, bytes: 0, kinds: Object.fromEntries(KINDS.filter((k) => !lumped || k !== "agent").map((k) => [k, 0])) });
      const p = out.get(root);
      p.items++;
      p.agents = [...new Set([...p.agents, ...(i.project.agents || []), i.agent])].filter(Boolean).sort();
      if (n >= done) return;
      p.done++; p.bytes += own.get(i.id); p.kinds[kind] += own.get(i.id);
    });
    return [...out.values()];
  }
  // Nobody has it open any more, so what is left is every other reason to keep it.
  function judge(id) {
    items = items.map((i) => (i.id === id ? { ...i, protected: held[id].then || "", holders: undefined } : i));
    state.result = { ...result(), scanId: state.result.scanId, stale: state.result.stale, scannedAt: state.result.scannedAt };
    state.rev++;
  }
  // AJK looks in other places now, so the last list no longer counts.
  const elsewhere = () => { state.result = null; state.scan = idle(); };
  const bump = () => { state.rev++; return state; };
  const running = () => state.scan.status === "running" || state.run?.status === "running";

  // Another result, as after a scan nobody here asked for. change: what is different in it.
  // The regular part is there already, and what is in temporary folders is still looked for.
  const second = () => {
    state.result = { ...result(true), scanId: "S" + ++state.rev };
    Object.assign(state.scan, { phase: "temporary", partial: true, current: "正在核验临时目录" });
    const over = () => { if (!state.scan.partial) return; state.scan = { ...idle(), status: "done", finishedAt: new Date().toISOString() }; kept?.renew(); state.result = { ...result(), scanId: "S" + ++state.rev }; };
    const end = untilTold ? 0 : setTimeout(over, late.ms ?? 400);
    end && end.unref();
    finish = over;
    halt = () => { clearTimeout(end); if (state.scan.status === "running") { state.scan = idle(); state.rev++; } };
  };
  const renew = (change) => { kept?.renew(); state.result = { ...result(), scanId: "S" + ++state.rev }; change?.(state.result); };
  // The same, and from now on this is what there is.
  const refit = (change) => { items = change(items); renew(); };
  // Only the next scan finds it that way.
  const next = (change) => { items = change(items); };
  const twig = (id, more) => { twigs = twigs.map((b) => (b.id === id ? { ...b, ...more } : b)); };
  const askFor = (name) => (body) => kept.read(name, body, { items, scanId: state.result?.scanId, cleaning: state.run?.status === "running" });

  const routes = {
    ...(kept && Object.fromEntries(["locations", "projects", "files"].map((name) => ["usage/" + name, askFor(name)]))),
    scan() {
      if (running() || check) throw refuse(409, "busy", "正在扫描或清理");
      if (state.result) state.result.stale = true;
      state.scan = { ...idle(), status: "running", startedAt: new Date().toISOString(), current: silent ? "" : "/Users/sam/code" };
      let n = 0;
      const steps = Math.max(8, Math.round(scanMs / 300));
      const step = silent ? 0 : setInterval(() => { const half = ++n > steps * 0.3; state.scan.found = Math.min(items.length, Math.ceil((n / (steps * 0.3)) * items.length)); state.scan.total = half ? items.length : 0; state.scan.done = half ? Math.min(items.length, Math.floor(((n - steps * 0.3) / (steps * 0.66)) * items.length)) : 0; state.scan.current = half ? "" : items[n % items.length]?.project.root || ""; state.scan.projects = projects(state.scan.found, state.scan.done); state.rev++; }, scanMs / steps);
      step && step.unref(); // a test may be over before the scan is
      finish = () => { clearInterval(step); if (state.scan.status !== "running") return; if (late) return second(); state.scan = { ...idle(), status: "done", finishedAt: new Date().toISOString() }; kept?.renew(); state.result = result(); state.rev++; };
      // With untilTold the scan goes on, however slow the machine is, until the test calls finish().
      const end = untilTold ? 0 : setTimeout(finish, scanMs);
      end && end.unref();
      halt = () => { clearInterval(step); clearTimeout(end); if (state.scan.status === "running") { state.scan = idle(); state.rev++; } };
      return bump();
    },
    // Looks at what was picked again, and stops a scan that is in the way.
    async plan({ scanId, ids, branches: wanted = [] }) {
      if (scanId !== state.result?.scanId || !(ids.length + wanted.length)) throw refuse(409, "scan_expired", "请重新扫描并选择项目");
      halt();
      const mine = check = { done: 0, total: 0 }, begun = Date.now();
      while (Date.now() - begun < planMs) {
        await new Promise((done) => setTimeout(done, Math.min(50, planMs)));
        if (check !== mine) throw refuse(409, "superseded", "已重新核对");
        if (uncounted) continue;
        mine.total = ids.length + wanted.length;
        mine.done = Math.min(mine.total, Math.floor(((Date.now() - begun) / planMs) * mine.total));
      }
      // The test advances the package check and releases it after cancelling
      // or confirming that the sheet is still waiting, even on a slow browser.
      const sources = crates && items.some((i) => i.tool === "cargo-registry-src" && ids.includes(i.id));
      if (sources) {
        Object.assign(mine, { done: 0, total: crates });
        await new Promise((resolve) => {
          step = () => { mine.done = Math.min(crates, mine.done + Math.ceil(crates / 2)); };
          finish = resolve;
        });
        if (check !== mine) throw refuse(409, "superseded", "已重新核对");
      }
      check = null;
      // unfit: what is inside a cache is looked into only once it is picked.
      const found = ids.filter((id) => unfit[id]);
      if (found.length) { items = items.map((i) => (found.includes(i.id) ? { ...i, protected: unfit[i.id], ...(!entire(i) && { deleteMode: "report-only" }) } : i)); state.result = { ...result(), scanId, stale: state.result.stale, scannedAt: state.result.scannedAt }; state.rev++; }
      // The rest of a folder that cannot go is not listed any more. Only the plan says why.
      const barred = items.filter((i) => found.includes(i.id) && entire(i));
      if (barred.length) { items = items.filter((i) => !barred.includes(i)); state.result.items = items; }
      const known = [...state.result.items, ...barred], there = [...items, ...barred];
      if (late && ids.some((id) => !known.some((i) => i.id === id))) throw refuse(400, "id", "选择项不存在或仅供查看");
      const all = ids.map((id) => there.find((i) => i.id === id));
      const moved = all.filter((i) => changed[i.id] && i.defaultSelected).map((i) => ({ ...i, reason: changed[i.id] }));
      items = items.filter((i) => !(moved.some((m) => m.id === i.id) && changed[i.id] === "已经不在了")).map((i) => (moved.some((m) => m.id === i.id) ? { ...i, defaultSelected: false } : i));
      if (moved.length) { state.result = { ...result(), scanId, stale: state.result.stale, scannedAt: state.result.scannedAt }; state.rev++; }
      const bytes = (list) => list.reduce((n, i) => n + estimate(i), 0);
      // What is in a folder that goes as a whole, and is not cleaned by itself, counts with it.
      const going = all.filter((i) => !i.protected && !moved.some((m) => m.id === i.id)), rest = (i) => bytes(cachesIn(i).filter((x) => !going.includes(x)));
      const picked = going.map((i) => { const all = entire(i) && estimate(i) + rest(i); return all ? { ...i, size: { ...i.size, bytes: all, freeable: all } } : i; });
      plan = { planId: "P" + state.rev, planned: picked.length, plannedBytes: bytes(picked), permanentBytes: bytes(picked.filter((i) => !toTrash(i))), trashBytes: bytes(picked.filter(toTrash)), items: picked, protected: all.filter((i) => i.protected), changed: moved, included: [], branches: twigs.filter((b) => wanted.includes(b.id) && b.merged === "yes"), warnings: [] };
      return plan;
    },
    clean({ planId }) {
      if (check) throw refuse(409, "busy", "正在扫描或清理");
      if (!plan || planId !== plan.planId) throw refuse(409, "plan_expired", "计划已过期");
      // A row that stands for several is cleaned piece by piece, and only those are told of.
      const apart = (i) => (merged(i) ? Array.from({ length: pieces(i) }, (_, n) => ({ ...i, id: `${i.id}:${n}`, row: i.id, path: `${i.path}/${n}`, size: { bytes: Math.round(i.size.bytes / pieces(i)), status: "complete" } })) : [i]);
      const todo = turns([...plan.items.flatMap(apart), ...plan.branches.map((b) => ({ ...b, kind: "branch", deleteMode: "branch-delete", path: "", size: { bytes: 0 } }))]);
      // What takes all that is left of a folder comes after everything that is in it.
      todo.sort((a, b) => entire(a) - entire(b));
      plan = null;
      state.run = { status: "running", runId: "C" + state.rev, done: 0, total: todo.length, bytes: 0, ...(!brief && { trashBytes: 0 }), success: 0, failed: 0, skipped: newer ? 2 : 0, current: "", error: "", items: [], freeBefore: state.disk?.free || 0, ...(drives && { disksBefore: drives.map((d) => ({ ...d })) }), strainBefore: state.disk?.strain || 0 };
      const next = () => {
        const item = todo[state.run.done];
        if (!item) {
          // What stopped half way is no longer where the list says, so it leaves the list too.
          const gone = new Set(state.run.items.filter((i) => !i.error || i.stagingPath).map((i) => i.id)), left = new Set(todo.filter((i) => i.row && !gone.has(i.id)).map((i) => i.row));
          for (const i of todo) if (i.row && !left.has(i.row)) gone.add(i.row);
          const passed = state.run.items.filter((i) => i.skipped).length;
          for (const w of todo) if (entire(w) && gone.has(w.id)) {
            for (const i of cachesIn(w)) gone.add(i.id);
            occupied = occupied?.map((g) => { const members = g.members?.filter((m) => m.path !== w.path); return members && members.length < g.members.length ? { ...g, members, bytes: members.reduce((n, m) => n + m.bytes, 0) } : g; });
          }
          const lost = items.filter((i) => gone.has(i.id));
          kept?.renew(lost);
          twigs = twigs.filter((b) => !gone.has(b.id));
          items = items.filter((i) => !gone.has(i.id) && !lost.some((w) => w.kind === "worktree" && within(w.path, i.path))).map((i) => {
            const inside = i.kind === "worktree" ? lost.filter((x) => within(i.path, x.path)) : [];
            if (!inside.length) return i;
            const size = { ...i.size, bytes: i.size.bytes - inside.reduce((n, x) => n + x.size.bytes, 0) };
            if (i.size.freeable != null) size.freeable = Math.max(0, i.size.freeable - inside.reduce((n, x) => n + estimate(x), 0));
            return { ...i, size };
          });
          state.result = { ...result(), scanId: state.result.scanId, stale: state.result.stale, scannedAt: state.result.scannedAt };
          state.run.status = "done";
          ledger.set(state.run.runId, state.run.items.map(({ bytes, error, skipped, trashPath, warning, ...i }) => ({ type: "item", ...i, projectRoot: todo.find((x) => x.id === i.id)?.project?.root, movedIds: todo.find((x) => x.id === i.id)?.movedIds, result: { bytes, mode: trashPath ? "trash" : "permanent", ...(error && { error }), ...(skipped && { skipped }), ...(trashPath && { trashPath }), ...(warning && { warning }) } })));
          state.history.unshift({ runId: state.run.runId, time: new Date().toISOString(), bytes: state.run.bytes, ...(!brief && { trashBytes: state.run.trashBytes }), success: state.run.success, failed: state.run.failed, ...(passed && { skipped: passed }), complete: true, undoable: state.run.items.some((i) => i.trashPath) });
          state.rev++;
          return;
        }
        // why: what an item is skipped for. freed: what only its own tool knows.
        // What stayed in a folder goes to the Trash with it after all, and says so.
        const stayed = entire(item) ? state.run.items.filter((i) => i.error && todo.some((x) => x.id === i.id && temp(x) && x.project.root === item.path)) : [];
        const passed = skip.includes(item.id) || item.id in why, half = stuck[item.id], bytes = freed[item.id] ?? estimate(item) + todo.reduce((n, x) => n + (stayed.some((i) => i.id === x.id) ? estimate(x) : 0), 0);
        const error = passed ? why[item.id] || CHANGED : half ? half.error || HALFWAY : fail.includes(item.id) ? "正被占用" : "";
        if (!error) for (const i of stayed) { i.error += MOVED; (item.movedIds ||= []).push(i.id); }
        state.run.current = item.path || item.repo;
        state.run.done++;
        if (passed) state.run.skipped++; else if (error) state.run.failed++; else { state.run.success++; state.run.bytes += bytes; if (!brief && toTrash(item)) state.run.trashBytes += bytes; const disk = drives?.at(-1) || state.disk; if (disk && !toTrash(item)) disk.free += bytes; }
        state.run.recent = [...(state.run.recent || []), { seq: state.run.done, id: item.id, ...(!brief && { rowId: item.row || item.id, deleteMode: item.deleteMode || "permanent" }), kind: item.kind, bytes: error ? 0 : bytes, error, ...(named && { tool: item.tool || "" }), ...(newer && { skipped: passed }) }].slice(-12);
        state.run.items.push({ id: item.id, path: item.path, kind: item.kind, bytes: error ? 0 : bytes, error, ...(!error && toTrash(item) && { trashPath: `/Users/sam/.Trash/${item.path.split("/").pop()}` }), ...(named && { tool: item.tool || "" }), ...(notes[item.id] && { warning: notes[item.id] }), ...(newer && { skipped: passed, stagingPath: half?.path || "" }) });
        state.rev++;
        wait();
      };
      // With stepMs at Infinity each item is under way until the test calls step(), and so is the end.
      const wait = () => { if (stepMs < Infinity) setTimeout(next, stepMs).unref(); }; // a test may be over before the clean-up is
      step = next;
      wait();
      return bump();
    },
    holders({ scanId, id }) {
      const item = items.find((i) => i.id === id);
      if (scanId !== state.result?.scanId || item?.protected !== "正被占用") throw refuse(409, "scan_expired", "请重新扫描");
      halt();
      if (held[id].late) { held[id].then = held[id].late; held[id].holders = []; judge(id); throw refuse(409, "protected", "项目受保护"); }
      if (!held[id].holders.length && !held[id].nameless) judge(id);
      return { id, protected: items.find((i) => i.id === id).protected, holders: held[id].holders };
    },
    // Asks politely first. Force is only for those that were asked and stayed.
    async stop({ id, holders, force }) {
      const it = held[id], key = (p) => p.pid + " " + p.started, known = new Set(holders.map(key));
      if (it.joins) { it.holders.push(it.joins); delete it.joins; }
      if (it.holders.some((p) => !known.has(key(p)) || !p.canStop)) throw Object.assign(refuse(409, "holders_changed", "占用者有变化"), { more: { holders: it.holders } });
      if (force && !it.holders.every((p) => requested.has(key(p)))) throw refuse(409, "not_asked", "请先正常停止");
      await new Promise((done) => setTimeout(done, stopMs));
      for (const p of it.holders) requested.add(key(p));
      if (it.deaf && !force) return { status: "alive", alive: it.holders, holders: it.holders, protected: "正被占用" };
      if (it.back) { it.holders = [it.back]; delete it.back; return { status: "taken", alive: [], holders: it.holders, protected: "正被占用" }; }
      it.holders = [];
      judge(id);
      return { status: "free", alive: [], holders: [], protected: it.then || "" };
    },
    undo({ runId }) {
      const run = state.history.find((r) => r.runId === runId);
      if (!run?.undoable) throw refuse(409, "not_undoable", "这次清理不能撤销");
      // Each is written down once it is back, and not touched again. stays: what it says when
      // something is not, none of them or, with half, those paths. The page has to ask then.
      // Keep external history updates visible until this mock writes its own copy.
      past = past.map((r) => r.runId === runId ? structuredClone(r) : r);
      const records = past.find((r) => r.runId === runId)?.items || ledger.get(runId) || [];
      for (const i of records) {
        if (i.undone || i.pending || i.result?.error || i.result?.skipped || !(bin(i.result || {}) || i.kind === "branch") || (stays && (!half || half.includes(i.path || i.branch)))) continue;
        i.undone = true;
        if (bin(i.result || {})) run.undoneTrashBytes = (run.undoneTrashBytes || 0) + i.result.bytes;
      }
      if (stays) throw refuse(409, "undo", stays);
      run.undoable = false;
      return bump();
    },
    "history/detail": ({ runId }) => ({ items: past.find((run) => run.runId === runId)?.items || ledger.get(runId) || [{ type: "item", path: "/Users/sam/code/storefront/node_modules", restoreCommand: "npm ci", restoreDir: "/Users/sam/code/storefront", result: { bytes: 1.2e9, mode: "permanent" } }, { type: "item", path: "/Users/sam/code/older/node_modules", restoreCommand: "yarn install", result: { bytes: 1e6, mode: "permanent" } }, { type: "item", kind: "branch", branch: "codex/cart-rounding", repo: "/Users/sam/code/storefront", result: { bytes: 0 } }, { type: "item", path: "/Users/sam/code/site/dist", result: { bytes: 0, error: "正被占用" } }] }),
    roots({ action, path }) { if (!path.startsWith("/")) throw refuse(400, "bad_path", "请输入完整的文件夹路径"); const s = state.settings; s.roots = action === "add" ? [...s.roots, { path, sources: ["用户添加"], removable: true }] : s.roots.filter((r) => r.path !== path); elsewhere(); return bump(); },
    protect({ action, path }) { const p = state.settings.protect; p.projects = p.projects.filter((x) => x !== path); p.paths = p.paths.filter((x) => x !== path); if (action === "add") p.paths.push(path); return bump(); },
    settings(patch) { const { agents, autoClean: rules, personalFolders, ...rest } = patch; if (personalFolders !== undefined) { state.settings.personalFolders.enabled = personalFolders; elsewhere(); } if (rules) Object.assign(state.settings.autoClean, rules, rules.enabled ? {} : { preview: null }); Object.assign(state.settings, structuredClone(rest)); for (const a of agents || []) state.settings.agents.find((x) => x.id === a.id).enabled = a.enabled; return bump(); },
    "auto-clean"({ action }) { if (action !== "cancel") throw refuse(400, "action", "操作无效"); state.settings.autoClean.preview = null; return bump(); },
    reveal({ id }) { if (late && !state.result?.items.some((i) => i.id === id)) throw refuse(404, "missing", "项目不存在"); return state; },
    // gh: whether the one on this computer gets it done. web: whether a browser opens. broken: AJK itself fails.
    async star({ action }) {
      if (!state.star) throw refuse(404, "missing", "接口不存在");
      if (!["star", "open", "dismiss"].includes(action)) throw refuse(400, "action", "未知操作");
      await new Promise((done) => setTimeout(done, action === "star" ? starMs : 0));
      if (broken) throw refuse(500, "config", "配置不可读");
      const ok = action === "star" ? gh : action === "open" ? web : true, next = { ...state.star, ...(ok && { [action === "star" ? "starred" : "dismissed"]: true }) };
      if (next.starred !== state.star.starred || next.dismissed !== state.star.dismissed) { state.star = next; state.rev++; }
      return { ...state.star, ok };
    },
    // Answers at once. What happens next is read from progress, like the real one.
    update({ action }) {
      const u = state.update;
      if (u.status !== "idle") return state;
      u.error = "";
      if (action === "check") {
        u.status = "checking";
        setTimeout(() => { Object.assign(u, { status: "idle", ...(refusal ? { error: refusal } : { version: latest, checkedAt: new Date().toISOString() }) }); state.rev++; }, loadMs / 2);
        return bump();
      }
      if (!u.version) throw refuse(409, "update", "没有新版本");
      Object.assign(u, { status: "downloading", done: 0, total: 9.8e6 });
      // The page asks every 350 ms, so a stage shorter than that may never be seen.
      // By hand, the test says when the next one comes.
      if (byHand) return bump();
      let n = 0;
      const step = setInterval(() => {
        u.done = Math.min(u.total, (++n * u.total) / 8);
        if (n < 10) return;
        clearInterval(step);
        Object.assign(u, refusal ? { status: "idle", error: refusal } : { status: "ready" });
        state.rev++;
      }, loadMs / 10);
      return bump();
    },
  };

  // deep: state is what is there already, found what a check will find, refused
  // the units that have changed since, by id, and lost those the bin did not keep.
  let whole = deep.state || noDeep, work = 0;
  const { found = deepResult, readMs = 300, moveMs = 60, refused = {}, lost = [] } = deep;
  // left: the same for what follows each scan. Without found there is nothing.
  // While a test has set held in either, that goes on, however slow the computer is.
  let rest = left.state || noDeep, looked = left.state ? state.result?.scanId : "", watch = 0;
  const follow = (again) => {
    const { result, scan } = state;
    if (again && rest.status === "error") looked = "";
    if (platform !== "windows" || !result || result.stale || scan?.status === "running" || rest.status === "cleaning" || looked === result.scanId) return rest;
    looked = result.scanId;
    const next = { ...(left.found?.() || { ...noDeep, status: "done" }), id: "L" + looked };
    rest = { ...noDeep, id: next.id, status: "reading", units: (rest.units || []).filter((u) => !u.gone).map((u) => ({ ...u, error: "" })) };
    clearTimeout(watch);
    const over = () => { if (left.held) watch = setTimeout(over, 20).unref(); else rest = next; };
    watch = setTimeout(over, left.readMs ?? 100);
    return rest;
  };
  Object.assign(routes, {
    // The other list takes out what went.
    "left/clean"({ id, picks }) {
      whole = { ...whole, units: whole.units.filter((u) => !left.takes?.includes(u.id)) };
      if (id !== rest.id || rest.status !== "done") throw refuse(409, "gone", "请重新扫描");
      const mine = rest = { ...rest, status: "cleaning", units: rest.units.map((u) => ({ ...u, error: "" })), run: { done: 0, total: picks.length, bytes: 0, current: "", failed: 0 } };
      watch = setInterval(() => {
        const u = mine.units.find((x) => x.id === picks[mine.run.done]?.id);
        if (!u || left.breaks === mine.run.done) { clearInterval(watch); mine.status = u ? "error" : "done"; if (u) mine.error = "清理中途停止: 配置不可读"; return; }
        mine.run.done++;
        if (left.refused?.[u.id]) { u.error = left.refused[u.id]; mine.run.failed++; } else { u.gone = "path"; if (left.lost?.includes(u.id)) u.warning = "系统没有放进回收站，已经直接删除"; }
      }, left.moveMs ?? 60);
      return rest;
    },
    "deep/start"({ path }) {
      if (["reading", "cleaning"].includes(whole.status) || running()) throw refuse(409, "busy", "正在扫描、清理或检查");
      if (!/^[A-Z]:\\./.test(path)) throw refuse(400, "root", "请输入完整的文件夹路径");
      const next = { ...found(path), id: "D" + Date.now() }, phases = ["walk", "archives", "read", "read", "read", "compare", "mentions"];
      whole = { ...noDeep, id: next.id, root: path, name: next.name, status: "reading", phase: "walk" };
      let n = 0;
      work = setInterval(() => {
        if (deep.held && n === phases.length - 1) return;
        whole.phase = phases[++n];
        Object.assign(whole, whole.phase === "read" ? { total: next.bytes, done: (next.bytes * (n - 1)) / 4 } : { total: 0, done: 0 });
        if (n < phases.length) return;
        clearInterval(work);
        whole = next;
      }, readMs / phases.length).unref();
      return whole;
    },
    // absent: what somebody has removed since.
    "left/reveal"({ path }) { if (left.absent?.includes(path)) throw refuse(404, "absent", "已经不在了"); return rest; },
    "deep/reveal": () => whole,
    "deep/cancel"() { clearInterval(work); if (whole.status === "reading") whole = noDeep; return whole; },
    "deep/clean"({ id, picks }) {
      if (id !== whole.id || whole.status !== "done") throw refuse(409, "gone", "检查结果已经过期");
      if (!picks.length) throw refuse(400, "empty", "没有选中任何项");
      rest = { ...rest, units: rest.units.filter((u) => !deep.takes?.includes(u.id)) };
      const mine = whole = { ...whole, status: "cleaning", units: whole.units.map((u) => ({ ...u, error: "" })), run: { done: 0, total: picks.length, bytes: 0, current: "", failed: 0 } };
      work = setInterval(() => {
        const pick = picks[mine.run.done], u = mine.units.find((x) => x.id === pick?.id);
        if (!pick) { clearInterval(work); mine.status = "done"; return; }
        mine.run.current = u[pick.side];
        mine.run.done++;
        if (refused[u.id]) { u.error = refused[u.id]; mine.run.failed++; } else { u.gone = pick.side; if (lost.includes(u.id)) u.warning = "系统没有放进回收站，已经直接删除"; mine.run.bytes += pick.side === "path" ? u.bytes : u.altBytes; }
      }, moveMs);
      return whole;
    },
  });

  const server = http.createServer(async (req, res) => {
    const url = new URL(req.url, "http://x");
    const send = (status, body, type = "application/json") => { res.writeHead(status, { "Content-Type": type + "; charset=utf-8", "Cache-Control": "no-store" }); res.end(typeof body === "string" || Buffer.isBuffer(body) ? body : JSON.stringify(body)); };
    try {
      if (url.pathname === "/boot.js") return send(200, `window.AJK=${JSON.stringify({ token, lang: state.settings.language, theme: state.settings.theme, platform, version: state.version, shell })}`, "text/javascript");
      if (url.pathname.startsWith("/api/")) asked.push(url.pathname.slice(5) + url.search);
      // Without the word for it the page gets the lists as they always were.
      const { usage: sums, ...plain } = state.result || {}, brief = url.searchParams.get("usage") === "compact" && platform === "darwin", as = sums && !brief && !loose && { result: plain };
      if (url.pathname === "/api/state") return send(200, { ...state, ...as, scan: { ...state.scan, projects: undefined }, run: state.run && { ...state.run, recent: undefined } });
      if (url.pathname === "/api/progress") return send(200, { rev: state.rev, update: state.update, scan: state.scan, ...(check && { check }), ...(state.run?.status === "running" && { disk: state.disk, disks: drives }), run: state.run && { ...state.run, items: undefined } });
      if (url.pathname === "/api/left") { calls.push({ name: "left" }); return send(200, follow(url.searchParams.has("again"))); }
      if (url.pathname === "/api/deep") { calls.push({ name: "deep" }); return send(200, whole); }
      if (url.pathname.startsWith("/shell/")) {
        if (req.headers["x-ajk-token"] !== token) throw refuse(403, "token", "请求未授权");
        calls.push({ name: url.pathname.slice(1) });
        if (url.pathname === "/shell/restart" && refusal) throw refuse(409, refusal, "没有换上新版");
        return send(200, {});
      }
      if (url.pathname.startsWith("/api/")) {
        const name = url.pathname.slice(5);
        let raw = "";
        for await (const chunk of req) raw += chunk;
        if (req.headers["x-ajk-token"] !== token) throw refuse(403, "token", "请求未授权");
        if (!routes[name]) throw refuse(404, "missing", "没有这个接口");
        const body = JSON.parse(raw);
        calls.push({ name, body });
        const reply = await routes[name](body);
        if (lagMs) await new Promise((done) => setTimeout(done, lagMs));
        return send(200, reply === state ? { ...state, ...as } : reply);
      }
      const file = normalize(url.pathname === "/" ? "/index.html" : url.pathname);
      return send(200, await readFile(join(assets, file)), types[extname(file)] || "application/octet-stream");
    } catch (error) {
      if (error.code === "ENOENT") return send(404, "not found", "text/plain");
      return send(error.status || 500, { error: error.message, code: error.code || "internal", ...error.more });
    }
  });
  return new Promise((done) => server.listen(0, "127.0.0.1", () => done({ url: `http://127.0.0.1:${server.address().port}/`, state, calls, asked, finish: () => finish(), step: () => step(), renew, refit, next, twig, close: () => { clearInterval(work); clearInterval(watch); server.closeAllConnections(); server.close(); } })));
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const { url } = await mock({ scanned: process.argv[2] !== "fresh" });
  console.log(url);
}
