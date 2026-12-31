// Test caches in the system's temporary place, as the backend tells it: rows that can be
// made again, rows that could not be checked in full, and what only shows its size.
import { sample } from "./usage.mjs";

const day = 86400e3, TMP = "/private/tmp", VAR = "/private/var/folders/q7/x1y2z3/T";
const CACHES = { "uv-wheel": "uv 缓存", "npm-content": "npm 缓存", pip: "pip 缓存", cargo: "Cargo 缓存", mod: "Go 模块缓存", go: "Go 编译缓存" };
const HELD = "测试、构建或恢复目录，可能含用户文件，仅统计占用", NAMED = "仅按名称归类，不能证明归属或整目录可删除；已核验分块另列", TREE = "工作区整体占用，清理权限按独立产物判断", APP = "应用数据或备份，保留";

// Of these the backend can compare every file with where it came from. Of the others it never can.
const PROVED = ["venv", "node", "go", "npm-content", "uv-wheel"], UNSURE = "没法确认全是安装生成的，手动选中后移入废纸篓";

// One folder. parts: [tempKind, bytes, where in it, how many pieces, unsure]. Without an
// agent nobody knows who made it. The backend then says "" and null, or nothing at all (bare).
export function folder(path, agent, days, parts, { protected: why = "", picked = true, bare = false, now = Date.now() } = {}) {
  const at = (n) => new Date(now - n * day).toISOString(), from = bare ? {} : { agent: agent || "" }, common = { kind: "build", storageKind: "agent-temp", ...from, interactiveOnly: true, protected: why, lastActivity: at(days), projectActivity: at(days) };
  return parts.map(([kind, bytes, rel, pieces = 1, unsure = !PROVED.includes(kind)], n) => {
    const own = `${path}/${rel}`, label = CACHES[kind], up = own.split("/").at(-2);
    const displayName = label || `${up} · ${own.split("/").at(-1)}`;
    return { ...common, id: `temp ${path} ${n}`, path: own, tempKind: kind, displayName, project: { root: path, name: displayName, ...(!bare && { agents: agent ? [agent] : null }) }, rebuildable: !unsure, deleteMode: unsure ? "trash" : "permanent", defaultSelected: picked && !why && !unsure, size: { bytes, freeable: bytes, status: "complete" },
      notice: unsure ? (label ? `${label} · ${pieces} 个分块，${UNSURE}` : UNSURE) : label ? `${label} · ${pieces} 个已核验分块` : `只清理临时目录中的可重建产物 · ${kind}` };
  });
}

// The rest of a folder, which goes to the Trash as a whole. of: how much of what is in it,
// without what was checked. holds: what of it someone may want to keep. id: nothing the
// page can work out, since that is up to the backend.
export const APP_IN_IT = "含应用或浏览器资料，请先检查。";
export const WHOLE = "手动移入废纸篓，包括未单独清理的分块。大小为估计值，清空废纸篓后才释放空间。";
export function rest(path, agent, days, of, holds = [], { id = `whole:${path.split("").reverse().join("")}?=%/${days}`, notice = WHOLE, protected: why = "", now = Date.now() } = {}) {
  if (holds.includes("nestedApp")) notice = APP_IN_IT + notice;
  const at = new Date(now - days * day).toISOString(), bytes = Object.values(of).reduce((n, b) => n + b, 0), displayName = `整个目录的其余部分 · ${path.split("/").pop()}`;
  return [{ id, path, kind: "build", storageKind: "agent-temp", tempKind: "remainder", agent, interactiveOnly: true, displayName, project: { root: path, name: displayName, agents: agent ? [agent] : null }, rebuildable: false, deleteMode: "trash", defaultSelected: false, protected: why, notice, lastActivity: at, projectActivity: at,
    size: { bytes, freeable: bytes, status: "complete" }, tempContents: { dependencies: 0, environments: 0, build: 0, other: 0, ...of, ...Object.fromEntries(["reports", "scripts", "database", "sensitive", "git"].map((what) => [what, holds.includes(what)])), ...(holds.includes("nestedApp") && { nestedApp: true }) } }];
}
// Folders with what was checked and the rest, one with nothing checked in it, and a small one.
export const wholes = () => [
  ...folder(`${TMP}/lab-evidence.Demo01`, "", 5, [["uv-wheel", 3.6e9, "cache/uv/archive-v0", 4], ["npm-content", 3e9, "cache/npm/_cacache/content-v2", 2]]),
  ...rest(`${TMP}/lab-evidence.Demo01`, "", 5, { dependencies: 9.1e9, environments: 2.4e9, build: 1.2e9, other: 700e6 }, ["reports", "scripts", "database", "sensitive", "git"]),
  ...folder(`${TMP}/lab-review4`, "codex", 6, [["node", 2.9e9, "round-1/node_modules"]]),
  ...rest(`${TMP}/lab-review4`, "codex", 6, { dependencies: 7.5e9, other: 20e6 }, ["scripts"]),
  ...rest(`${VAR}/release-dry.Zk31`, "", 3, { build: 4.2e9, dependencies: 1.6e9 }),
  ...folder(`${TMP}/uv-check-7`, "", 9, [["uv-wheel", 250e6, "cache/archive-v0", 2]]),
];

// A few of them, with one of each case.
export const few = () => [
  ...folder(`${TMP}/lab-ui.Mock02`, "claudecode", 3, [["node", 1.8e9, "node_modules"], ["go", 1.2e9, "gocache", 3], ["build", 40e6, "web/dist"]]),
  ...folder(`${TMP}/uv-check-7`, "codex", 9, [["uv-wheel", 2.5e9, "cache/archive-v0", 4], ["uv-wheel", 300e6, "cache/archive-v0", 2, true]]),
  ...folder(`${VAR}/probe-3f2`, "codex", 1, [["venv", 600e6, "api/.venv"]], { protected: "临时目录正在使用" }),
  ...folder(`${TMP}/pip-try`, "claudecode", 5, [["pip", 75e6, "pip-cache", 2]]),
];
export const little = () => [
  { path: "/Users/sam/code/atlas/.cache/verify", project: "atlas", reason: HELD, bytes: 900e6 },
  { path: "/Users/sam/orca/workspaces/atlas/review", project: "atlas", reason: TREE, bytes: 3.1e9, partial: true },
  { path: "/Users/sam/.t3/worktrees", project: "T3", reason: APP, bytes: 1.4e9 },
  { path: "", project: "xyz 临时目录，1450 个", reason: NAMED, bytes: 2.4e9, partial: true, members: Array.from({ length: 1450 }, (_, n) => ({ path: `${VAR}/XYZ_${String(n).padStart(4, "0")}`, project: "", reason: "", bytes: Math.round(3.3e6 - n * 2.2e3), ...(n === 1449 && { partial: true }) })) },
];

// As they are on a real computer: 87 that go by themselves and 151 by hand, in ten folders.
// Who made them is known of two, and all that goes by hand is in those.
export function real() {
  const parts = (n, kind, bytes, where, ...more) => Array.from({ length: n }, (_, k) => [kind, Math.round(bytes / n * (1.5 - k / n)), where(k), ...more]);
  return [
    ...folder(`${TMP}/lab-cache-review.Mock03`, "", 4, [["uv-wheel", 12829, "uv/archive-v0"]]),
    ...folder(`${TMP}/lab-complete.Ab12`, "", 2, [["go", 4.51e9, "gocache", 38]]),
    ...folder(`${TMP}/lab-dev.Demo04`, "", 3, [["go", 837e6, "home/Library/Caches/go-build", 9]]),
    ...folder(`${TMP}/lab-dev.Demo05`, "", 3, [["go", 330e6, "gocache", 4]], { bare: true }),
    ...folder(`${TMP}/lab-evidence.Demo01`, "", 5, [["uv-wheel", 3.6e9, "cache/uv/archive-v0", 412], ["npm-content", 3.01e9, "cache/npm/_cacache/content-v2", 256], ...parts(17, "node", 1.24e9, (k) => `sets/${["maps", "icons", "charts", "forms", "motion"][k % 5]}-${k}/node_modules`)]),
    ...folder(`${TMP}/lab-feature-review.Ab06`, "", 4, [["uv-wheel", 12878, "uv/archive-v0"]], { bare: true }),
    ...folder(`${TMP}/lab-final.Sample07`, "codex", 2, [["npm-content", 275e6, "build14/.npm/_cacache/content-v2", 61], ...parts(51, "build", 229e6, (k) => `build${k}/dist`)]),
    ...folder(`${TMP}/lab-lastfix.Sample08`, "codex", 2, parts(100, "build", 9.2e6, (k) => `case-${k}/dist`)),
    ...folder(`${TMP}/lab-review4`, "", 6, [["npm-content", 4.19e9, "cache/npm/_cacache/content-v2", 300], ["uv-wheel", 806e6, "cache/uv/archive-v0", 90], ...parts(58, "node", 2.93e9, (k) => `round-${k}/node_modules`)]),
    ...folder(`${TMP}/xyz-v123-release.Sample09`, "", 8, [["venv", 500e3, "a/.venv"], ["venv", 250e3, "b/.venv"]]),
  ];
}

// As many as there are on a computer that has seen a lot of it: about 1400 rows, of
// which 198 are temporary, 86 of them ticked, 32 GB, and 102 only by hand, and 156 that only
// show their size.
export function plenty(now = Date.now()) {
  let seed = 7;
  const any = () => (seed = (seed * 16807) % 2147483647) / 2147483647, of = (list) => list[Math.floor(any() * list.length)], at = (days) => new Date(now - days * day).toISOString();
  const words = ["atlas", "ledger", "notes", "forecast", "studio", "relay", "harbor", "quartz", "meadow", "signal", "copper", "lantern"], ends = ["web", "api", "engine", "app", "site", "tools", "docs", "worker"];
  const names = words.flatMap((w) => ends.map((e) => `${w}-${e}`)), agents = [["claudecode"], ["codex"], ["claudecode", "codex"], ["t3"], ["cursor"], []];
  const items = [];
  const put = (path, kind, bytes, days, project, extra = {}) => items.push({ id: `real-${items.length}`, path, kind, agent: "", rebuildable: true, project, size: { bytes: Math.round(bytes), status: "complete" }, lastActivity: at(days), protected: "", defaultSelected: days > 7, deleteMode: "permanent", ...extra });
  for (let n = 0; items.length < 1180; n++) {
    const name = names[n % names.length], root = `/Users/sam/code/${name}`, days = Math.floor(any() ** 2 * 90), project = { root, name, agents: agents[n % agents.length] }, deep = n < names.length ? "" : `packages/${of(ends)}-${Math.floor(n / names.length)}/`;
    put(`${root}/${deep}node_modules`, "dependency", 20e6 + any() ** 3 * 900e6 / (deep ? 6 : 1), days, project);
    put(`${root}/${deep}${of(["dist", ".next", "target", "build"])}`, "build", 2e6 + any() ** 4 * 500e6 / (deep ? 6 : 1), days, project);
  }
  // Some that may hold something of the user's own, and are only said to be there.
  for (const i of items.slice(-60)) Object.assign(i, { protected: "应用数据、验证或恢复目录，保留", deleteMode: "report-only", defaultSelected: false });
  const temps = [], count = (test) => temps.filter(test).length, hand = (i) => i.deleteMode === "trash" && !i.protected;
  for (let n = 0; count((i) => i.defaultSelected) < 86 || count(hand) < 102; n++) {
    const agent = of(["claudecode", "codex", "codex", "t3"]), base = any() < 0.6 ? TMP : VAR, name = `${of(["lab-verify", "ui-check", "uv-probe", "repro", "smoke", "release-dry", "bench"])}.${Math.floor(any() * 36 ** 6).toString(36).padStart(6, "0")}`;
    const parts = [["node", 0, "node_modules"], ["go", 0, "gocache", 2 + n % 5], ["go", 0, "gocache", 1 + n % 3, true], ["npm-content", 0, "npm/_cacache", 1 + n % 3], ["uv-wheel", 0, "uv/archive-v0", 1 + n % 6], ["uv-wheel", 0, "uv/archive-v0", 2, true], ["node", 0, "web/node_modules", 1, true], ["venv", 0, "api/.venv"], ["build", 0, "web/dist"], ["mod", 0, "gomod", 3]].filter(() => any() < 0.3).map(([kind, , ...more]) => [kind, 4e6 + any() ** 3 * 520e6, ...more]);
    // As many of each as there are to be, and no more.
    let on = 86 - count((i) => i.defaultSelected), off = 102 - count(hand);
    const fits = parts.filter(([kind, , , , unsure = !PROVED.includes(kind)]) => (unsure ? off-- : on--) > 0);
    if (!fits.length) continue;
    temps.push(...folder(`${base}/${name}`, agent, any() * 9, fits, { now, ...(n % 23 === 0 && { protected: "临时目录正在使用" }) }));
  }
  // What is ticked is 32 GB, as on the real one.
  const share = 32e9 / temps.reduce((n, i) => n + (i.defaultSelected ? i.size.bytes : 0), 0);
  for (const i of temps) i.size.bytes = i.size.freeable = Math.round(i.size.bytes * share);
  const inventory = [...little()];
  while (inventory.length < 156) {
    const n = inventory.length, name = names[n % names.length], bytes = Math.round(11e6 + any() ** 4 * 5e9), partial = n % 19 === 0 && { partial: true };
    inventory.push(n % 9 === 0 ? { path: "", project: `${of(["tmp", "pytest", "playwright", "go", "node", "vite"])}${n} 临时目录，${10 + n} 个`, reason: NAMED, bytes, ...partial, members: Array.from({ length: 10 + n }, (_, k) => ({ path: `${TMP}/case${n}-${k}`, project: "", reason: "", bytes: Math.round(bytes / (10 + n)) })) }
      : n % 4 === 0 ? { path: `/Users/sam/orca/workspaces/${name}/task-${n}`, project: name, reason: TREE, bytes, ...partial } : { path: `/Users/sam/code/${name}/${of([".cache/verify", "test-results", "recovery", "build-check"])}-${n}`, project: name, reason: HELD, bytes, ...partial });
  }
  // The rest of what the Mac says: what agents keep for themselves.
  const mine = (of) => JSON.parse(JSON.stringify(of).replaceAll("/Users/sam", "/Users/demo")), usage = sample("normal");
  usage.state.result.usage.projectSearch = true;
  usage.state.result.items = [...usage.state.result.items, ...mine(items)];
  return { usage, late: { items: temps, inventory: mine(inventory) } };
}
