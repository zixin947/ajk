// Worktrees as macOS tells them apart: what Git can remove, what only goes to the Trash as
// a whole, and what has to stay. All names are made up.
const day = 86400e3, home = "/Users/sam";

export function one(id, main, path, bytes, days, extra = {}, now = Date.now()) {
  return {
    id, path: `${home}/${path}`, kind: "worktree", agent: "", project: { root: `${home}/code/${main}`, name: main, agents: [] }, size: { bytes, status: "complete" },
    lastActivity: new Date(now - days * day).toISOString(), rebuildable: false, defaultSelected: false, interactiveOnly: true, protected: "", deleteMode: "git-worktree-remove",
    branch: `feature/${id}`, head: "9f2c1e7", merged: "no", mergedInto: "main", dirtyFiles: 0, unpushed: 0, ignoredPaths: [], ...extra,
  };
}
export const notice = ({ dirtyFiles = 0, unpushed = 0, ignoredPaths = [] }) => `整棵工作树移入废纸篓，保留 Git 登记。未提交或未跟踪 ${dirtyFiles} 个文件，未推送 ${unpushed} 个提交，忽略路径 [${ignoredPaths.map((p) => JSON.stringify(p)).join(" ")}]`;
export const toBin = (id, main, path, bytes, days, holds, now) => one(id, main, path, bytes, days, { deleteMode: "trash", ...holds, notice: notice(holds) }, now);
export const inside = (id, tree, bytes, extra = {}) => ({ ...tree, id, path: `${tree.path}/node_modules`, kind: "dependency", size: { bytes, status: "complete" }, rebuildable: true, defaultSelected: true, deleteMode: "permanent", branch: undefined, head: undefined, merged: undefined, dirtyFiles: undefined, unpushed: undefined, ignoredPaths: undefined, notice: "", protected: "", restore: "locked", restoreCommand: "npm ci", restoreDir: tree.path, ...extra });
export const plain = (id, main, rel, bytes, days, extra = {}, now = Date.now()) => ({ id, path: `${home}/code/${main}/${rel}`, kind: rel === "dist" ? "build" : "dependency", agent: "", project: { root: `${home}/code/${main}`, name: main, agents: ["codex"] }, size: { bytes, status: "complete" }, lastActivity: new Date(now - days * day).toISOString(), rebuildable: true, defaultSelected: days > 7, protected: "", deleteMode: "permanent", ...extra });

const RECENT = "存在未提交或未跟踪改动或忽略的非产物，闲置不足一天或活动未知";
// A project with few of them, and one of each sort.
export function few(now = Date.now()) {
  const clean = one("clean", "harbor", ".codex/worktrees/1a2b/harbor", 900e6, 12, { unpushed: 2, notice: "保留本地分支，未推送 2 个提交" }, now);
  const mixed = toBin("mixed", "harbor", ".codex/worktrees/3c4d/harbor", 1.5e9, 9, { dirtyFiles: 3, unpushed: 2, ignoredPaths: [".verify/", "output/", "notes/", "logs/", ".env.local"] }, now);
  return [
    plain("harbor-deps", "harbor", "node_modules", 700e6, 20, {}, now), clean, inside("clean-deps", clean, 400e6), mixed, inside("mixed-deps", mixed, 600e6),
    one("fresh", "harbor", ".codex/worktrees/5e6f/harbor", 300e6, 0.2, { deleteMode: "git-worktree-remove", protected: RECENT, dirtyFiles: 1 }, now),
  ];
}
// A project with dozens: 30 that can go at once, 9 for the Trash, 7 that stay.
export function many(now = Date.now()) {
  const kept = [RECENT, "正被占用", "内部产物：密钥或环境文件", "含打包资源", "Git 状态未知", "含 Agent 设置或记录", "嵌套 Git 仓库"], hex = (n) => (0x1a2b + n * 977).toString(16);
  const free = Array.from({ length: 30 }, (_, i) => one(`free-${i}`, "lantern", i % 3 ? `.codex/worktrees/${hex(i)}/lantern` : `code/lantern/.claude/worktrees/task-${i}`, 100e6 + i * 10e6, 10 + i, { agent: i % 3 ? "codex" : "claudecode", unpushed: i % 5 ? 0 : 1 }, now));
  const bin = Array.from({ length: 9 }, (_, i) => toBin(`bin-${i}`, "lantern", `.t3/worktrees/lantern/${hex(40 + i)}`, 200e6 + i * 10e6, 5 + i, { dirtyFiles: i, unpushed: i % 3, ignoredPaths: i % 2 ? [".verify/"] : [] }, now));
  const stay = kept.map((why, i) => one(`stay-${i}`, "lantern", `.codex/worktrees/${hex(60 + i)}/lantern`, 50e6, i ? 30 : 0.3, { protected: why }, now));
  return [plain("lantern-deps", "lantern", "node_modules", 1.1e9, 2, {}, now), plain("lantern-dist", "lantern", "dist", 90e6, 30, {}, now), ...free, ...bin, ...stay, inside("free-1-deps", free[1], 60e6), inside("bin-1-deps", bin[1], 80e6)];
}
