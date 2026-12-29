export const estimate = (item) => item.size.freeable ?? item.size.bytes;

// uv only clears what nothing uses, and does not say beforehand how much that
// is. Homebrew and some others are never cleaned. Their estimate is a plain 0,
// which means "not known" there, so what they take has to be read from their size.
export const unsized = (item) => item.kind === "tool-cache" && ((["uv", "brew"].includes(item.tool) || item.extraPaths?.length) || reportOnly(item));
export const later = (item) => unsized(item) && selectable(item);
export const takes = (item, own = estimate(item)) => (unsized(item) ? item.size.bytes : own);

// How short of room the disk is, as the backend sees it: 0 is plenty, 1 is
// about to run out. Its reminder goes by the same number.
export const strain = (value) => Math.max(0, Math.min(1, value || 0));
export const mood = (strain) => (strain > 0.9 ? "full" : strain > 0.15 ? "tight" : "fine");

// Windows keeps projects on several drives. The shortest of room are named, in
// the order of their letters.
export const tightest = (disks, n = 3) => [...disks].sort((a, b) => strain(b.strain) - strain(a.strain) || a.free - b.free).slice(0, n).sort((a, b) => (a.name < b.name ? -1 : 1));
// The drives a clean-up made a difference on.
export const eased = (before, now) => before.map((b) => ({ name: b.name, a: b.free, b: now.find((d) => d.name === b.name)?.free ?? 0 })).filter((d) => d.a > 0 && d.b - d.a > 50e6);

// Pure functions over a scan result: grouping, sums and what a choice includes.
// No DOM here, so the arithmetic is tested on its own.

// What the space bar tells apart. A kind the page does not know is still shown.
export const KINDS = ["dependency", "build", "worktree", "test", "cache", "agent"];

export function kindOf(item) {
  if (item.kind === "agent-log" || item.kind === "agent-session") return "session";
  if (item.kind === "agent-storage") return "storage";
  if (item.kind === "tool-cache") return "cache";
  if (item.kind === "test-output") return "test";
  // Old copies of an agent's own program, and what its app can fetch again.
  if (item.kind === "agent-version" || item.kind === "agent-cache") return "agent";
  return item.kind;
}

// A lock Claude Code left behind when it quit. Whether that is so only the
// backend can tell. If anything it says is missing, the lock stands.
export const unlocks = (item) => item.kind === "worktree" && item.workspaceState === "locked" && item.unlockable === true && !item.protected && item.deleteMode === "git-worktree-remove";
export const reportOnly = (item) => item.deleteMode === "report-only" || item.kind === "agent-file" || ["session", "storage"].includes(kindOf(item)) || (item.kind === "worktree" && Boolean(item.workspaceState) && !unlocks(item));
// Temporary files of a desktop app go for good, and the app must not be running.
// So the backend has to say that they are ready, and only the user picks them.
export const blob = (item) => item.storageKind === "blob";
export const selectable = (item) => !item.protected && !reportOnly(item) && (!blob(item) || item.blobState === "ready");
export const byDefault = (item) => Boolean(item.defaultSelected) && !blob(item);
// An agent's old programs and caches go for good. Once one of them cannot go, or
// is not there, its tick is over: it is not back before the user picks it again.
// was, now: the items of the last result and of this one.
export const lasting = (item) => kindOf(item) !== "agent";
export function lapse(overrides, was, now) {
  const free = new Map(now.filter(selectable).map((i) => [i.id,i]));
  for (const item of was) {
    const next = free.get(item.id);
    if (lasting(item) || !overrides.get(item.id)) continue;
    if (!next || (blob(item) && (item.blobBatch !== next.blobBatch || item.size.bytes !== next.size.bytes || item.lastActivity !== next.lastActivity))) overrides.delete(item.id);
  }
}
// Whose databases of late could not be read. Nobody can tell then which projects
// are in use, so none of them is ticked by itself.
export const unread = ({ warnings, items }) => (items.some((i) => ["dependency", "build", "test-output"].includes(i.kind) && selectable(i) && !i.defaultSelected)
  ? [...new Set((warnings || []).map((said) => /^(\S+) 近期的 SQLite WAL 无法读取/.exec(said)?.[1]).filter(Boolean))] : []);
// What could go if only its app were quit, where nothing else can.
export const waiting = (items) => (items.some(selectable) ? [] : items.filter((i) => blob(i) && i.blobState === "running" && takes(i) > 0));

// Caches AJK deletes by itself. The others are cleared by their own tool.
export const direct = (item) => item.kind === "tool-cache" && item.deleteMode === "permanent";
// What Cargo unpacked can only be checked against what it downloaded. Once the
// downloads are gone on their own, the sources cannot be cleaned any more.
export const unpacked = (items) => items.find((i) => i.tool === "cargo-registry-src");
export const downloads = (item) => item.tool === "cargo-registry-cache";
// The project some build data belongs to. Where the backend could not tell, the
// place it gives is only the folder all of them are in.
export const builtFor = (item) => (item.tool === "xcode-derived" && /\.(xcodeproj|xcworkspace)$/.test(item.project.root) ? item.project.root : "");
export const orphaned = (item) => Boolean(builtFor(item)) && /^项目已不在/.test(item.notice || "");

// Kept only because a program has it open. Once that program is closed the
// folder can go like any other, so this is no lasting protection.
export const inUse = (item) => item.protected === "正被占用" && !reportOnly(item);

// Worktrees that need a word of explanation: the main repository is gone, only
// Git's entry is left, or someone locked it. AJK leaves all three alone, but
// for a lock it can take off itself.
export const stray = (item) => (item.kind === "worktree" && !unlocks(item) && ["missing-main", "registration-only", "locked"].includes(item.workspaceState) ? item.workspaceState : "");

// A path as one word for the shell, whatever is in it. With characters that
// would do something to the terminal it is spelled out instead.
const CONTROL = /[\x00-\x1f\x7f-\x9f]/;
export const quoted = (path) => (CONTROL.test(path)
  ? `$'${path.replace(/[\\']/g, "\\$&").replace(new RegExp(CONTROL, "g"), (c) => [...new TextEncoder().encode(c)].map((b) => "\\x" + b.toString(16).padStart(2, "0")).join(""))}'`
  : `'${path.replaceAll("'", "'\\''")}'`);

// What the user can run, and in which folder. There is none for a lock while
// something is using the folder, or may be, and none when the main repository
// is gone: Git could not say any more what would be lost.
export function remedy(item) {
  const dir = item.project.root, state = stray(item);
  if (!dir) return null;
  if (state === "registration-only") return { dir, command: "git worktree prune" };
  return state === "locked" && item.programState === "stopped" ? { dir, command: `git worktree unlock ${quoted(item.path)}` } : null;
}

// The agent a folder comes from: it stands in that agent's own place, or one of
// its commands made it. Without either nobody is named.
export const maker = (item) => item.agent || item.madeBy?.agent || "";

// One line for each program. An app often has several processes.
export function programs(holders = []) {
  const all = new Map();
  for (const p of holders) {
    const key = `${p.app ? "app" : p.pid} ${p.name}`, one = all.get(key);
    if (!one) { all.set(key, { ...p }); continue; }
    if (Date.parse(p.since) < Date.parse(one.since)) one.since = p.since;
    one.inside ||= p.inside;
    one.startedBy ||= p.startedBy;
    if (!p.canStop && one.canStop) { one.canStop = false; one.why = p.why; }
  }
  return [...all.values()].sort((a, b) => (Date.parse(a.since) || 0) - (Date.parse(b.since) || 0));
}

const sep = (path) => (path.includes("\\") && !path.startsWith("/") ? "\\" : "/");
export const within = (parent, path) => path.length > parent.length && path.startsWith(parent.endsWith(sep(parent)) ? parent : parent + sep(parent));

// Files inside a worktree are listed on their own too. Give each byte to one
// item: a worktree owns what its listed contents do not.
export function index(items) {
  const worktrees = items.filter((i) => i.kind === "worktree").sort((a, b) => b.path.length - a.path.length);
  const parent = new Map();
  const own = new Map(items.map((i) => [i.id, estimate(i)]));
  for (const item of items) {
    const home = worktrees.find((w) => within(w.path, item.path));
    if (!home) continue;
    parent.set(item.id, home.id);
    own.set(home.id, Math.max(0, own.get(home.id) - estimate(item)));
  }
  return { parent, own };
}

export function included(item, selected, idx) {
  const home = idx.parent.get(item.id);
  return home !== undefined && selected.has(home);
}

export function totals(items, selected, idx) {
  const byKind = new Map();
  // unknown: the tools picked that only say afterwards how much they freed.
  const unknown = [];
  let chosen = 0, count = 0, all = 0;
  for (const item of items) {
    if (reportOnly(item) && kindOf(item) !== "agent") continue; // an old version that has to stay was still found
    if (later(item) && selected.has(item.id)) unknown.push(item.tool);
    const bytes = idx.own.get(item.id);
    const kind = kindOf(item);
    const sum = byKind.get(kind) || { all: 0, chosen: 0 };
    const inside = included(item, selected, idx);
    sum.all += bytes;
    all += bytes;
    if (selected.has(item.id) || inside) { sum.chosen += bytes; chosen += bytes; }
    if (selected.has(item.id) && !inside) count++;
    byKind.set(kind, sum);
  }
  return { byKind, chosen, count, all, unknown };
}

// Sessions and logs are kept for later work, so the page only says how much
// they take. One line stands for all that share an agent.
export function records(items) {
  const byAgent = new Map();
  for (const item of items) {
    if (kindOf(item) !== "session") continue;
    const sum = byAgent.get(item.agent) || { agent: item.agent, files: 0, bytes: 0 };
    sum.files++;
    sum.bytes += estimate(item);
    byAgent.set(item.agent, sum);
  }
  return [...byAgent.values()].sort((a, b) => b.bytes - a.bytes);
}

// What agents keep for themselves, by agent, the largest first. The backend sums
// up whole places. A session or log it also lists by itself is part of such a
// sum, unless it is somewhere none of them speaks of: then it has a line here.
// Which of them are shown makes no difference to which are part of a sum.
const STORES = ["session", "log", "snapshot", "vm", "database", "other"];
const storeOf = (item) => (item.kind === "agent-session" ? "session" : item.kind === "agent-log" ? "log" : STORES.includes(item.storageKind) ? item.storageKind : "other");
export function stores(items, shown = items) {
  const sums = items.filter((i) => kindOf(i) === "storage"), told = new Set(sums.map((i) => `${i.agent} ${storeOf(i)}`));
  const counted = (i) => told.has(`${i.agent} ${storeOf(i)}`) || sums.some((s) => s.path === i.path || within(s.path, i.path));
  const byAgent = new Map(), loose = new Map();
  const put = (agent, row) => { if (!byAgent.has(agent)) byAgent.set(agent, []); byAgent.get(agent).push(row); return row; };
  for (const item of shown) {
    const kind = storeOf(item), key = `${item.agent} ${kind}`;
    if (kindOf(item) === "storage") { put(item.agent, { kind, item, bytes: item.size.bytes, status: item.size.status }); continue; }
    if (kindOf(item) !== "session" || counted(item)) continue;
    if (!loose.has(key)) loose.set(key, put(item.agent, { kind, item, files: 0, bytes: 0, parts: [] }));
    const row = loose.get(key), bytes = estimate(item);
    if (bytes > estimate(row.item)) row.item = item; // the one worth looking at
    row.files++;
    row.bytes += bytes;
    row.parts.push({ bytes, status: item.size.status });
  }
  for (const row of loose.values()) { row.status = measured(row.parts); delete row.parts; }
  const sum = (rows) => ({ bytes: rows.reduce((n, r) => n + r.bytes, 0), status: measured(rows) });
  const largest = (a, b) => b.bytes - a.bytes;
  return [...byAgent].map(([agent, rows]) => {
    const kinds = STORES.map((kind) => ({ kind, rows: rows.filter((r) => r.kind === kind) })).filter((k) => k.rows.length).map((k) => ({ kind: k.kind, ...sum(k.rows) }));
    return { agent, rows: rows.sort(largest), kinds: kinds.sort(largest), ...sum(rows) };
  }).sort(largest);
}
// A sum is only as good as its parts. With nothing measured at all it says nothing.
export const measured = (parts) => (parts.every((p) => p.status === "complete") ? "complete" : parts.some((p) => p.bytes > 0) ? "partial" : "unknown");

export function groupBy(items, by) {
  const groups = new Map();
  for (const item of items) {
    let key, name, path = "";
    if (by === "agent") { key = maker(item); name = key; }
    else if (by === "kind") { key = kindOf(item); name = key; }
    else if (["cache", "agent"].includes(kindOf(item))) { key = kindOf(item); name = item.project.name; } // no project's, wherever they are
    else if (!item.project.root) { key = ""; name = ""; }
    else { key = item.project.root; name = item.project.name; path = item.project.root; }
    if (!groups.has(key)) groups.set(key, { key, name, path, items: [] });
    groups.get(key).items.push(item);
  }
  return [...groups.values()];
}

// What agents left behind in a project stands with the rest of it, also where
// the scan found nothing else to clean. items are all of the scan, since they
// tell what a project is called and who works there.
export function join(groups, units, items) {
  const low = (path) => path.toLowerCase(), by = new Map(groups.filter((g) => g.path).map((g) => [low(g.path), g]));
  for (const unit of units) {
    let group = by.get(low(unit.root));
    if (!group) {
      const known = items.filter((i) => low(i.project.root || "") === low(unit.root)), { root, name } = known[0]?.project || { root: unit.root };
      group = { key: root, name: name || root.split(/[\\/]/).filter(Boolean).pop() || root, path: root, items: [], agents: known.flatMap((i) => i.project.agents || []), touched: Math.max(...known.map((i) => Date.parse(i.lastActivity) || 0), 0) || Infinity };
      by.set(low(unit.root), group);
      groups.push(group);
    }
    (group.left ||= []).push(unit);
    if (!unit.gone) group.extra = (group.extra || 0) + unit.bytes;
  }
  return groups;
}

export function sortGroups(groups, sort, idx) {
  const bytes = (g) => g.items.reduce((sum, i) => sum + takes(i, idx.own.get(i.id)), g.extra || 0);
  const newest = (g) => (g.items.length ? Math.max(...g.items.map((i) => Date.parse(i.lastActivity) || 0)) : g.touched);
  for (const g of groups) {
    g.bytes = bytes(g);
    g.newest = newest(g);
    g.items.sort((a, b) => (sort === "idle" ? (Date.parse(a.lastActivity) || 0) - (Date.parse(b.lastActivity) || 0) : takes(b) - takes(a)));
  }
  return groups.sort((a, b) => (sort === "idle" ? (a.newest === b.newest ? 0 : a.newest - b.newest) : b.bytes - a.bytes));
}

// Someone is still working in this project, so what is cleaned here has to be
// installed or built again right away.
const WEEK = 7 * 86400e3;
export const active = (item, now = Date.now()) => ["dependency", "build"].includes(item.kind) && now - (Date.parse(item.projectActivity) || 0) < WEEK;

// Branches agents left behind. Only what the default branch already contains
// can be picked, and never by default.
export const branchFree = (branch) => branch.merged === "yes" && !branch.protected;
export const pickedBranches = (branches, overrides) => branches.filter((b) => branchFree(b) && overrides.get(b.id));

// A deep check names two places for each thing. A side is one of them, with what
// goes when it is chosen.
export const other = (which) => (which === "path" ? "keep" : "path");
export function side(unit, which) {
  if (which === "path") return { path: unit.path, bytes: unit.bytes, files: unit.files, kind: unit.kind, mentions: unit.mentions || [], mentioned: unit.mentioned || 0 };
  const mixed = ["unpacked", "packed", "equal", "inside"].includes(unit.why);
  return { path: unit.keep, bytes: unit.altBytes || 0, files: 0, kind: !mixed ? unit.kind : unit.kind === "dir" ? "archive" : "dir", mentions: unit.altMentions || [], mentioned: unit.altMentioned || 0 };
}
// What the recycle bin really has, and what the system deleted for good instead.
export function binned(units) {
  const gone = units.filter((u) => u.gone), kept = gone.filter((u) => !u.warning);
  return { count: kept.length, bytes: kept.reduce((sum, u) => sum + side(u, u.gone).bytes, 0), lost: gone.filter((u) => u.warning) };
}
export const inside = (root, path) => (within(root, path) ? path.slice(root.length).replace(/^[\\/]/, "") : path);

// Two choices may each be right and still leave nothing: what one keeps, the
// other removes. Says which unit stands in the way.
export function clash(units, picks, unit, which) {
  const takes = (a, b) => { const [x, y] = [a.toLowerCase(), b.toLowerCase()]; return x === y || within(x, y); };
  const goes = side(unit, which).path, stays = side(unit, other(which)).path;
  return units.find((u) => {
    const on = u.id !== unit.id && !u.gone && picks.get(u.id);
    return on && (takes(goes, side(u, other(on)).path) || takes(side(u, on).path, stays));
  });
}

// Round amounts for the side of a chart: zero and one to four above it.
export function ticks(high) {
  if (!(high > 0)) return [0];
  const unit = 10 ** Math.floor(Math.log10(high));
  const step = [0.2, 0.5, 1, 2, 5].map((n) => n * unit).find((n) => high / n < 4);
  return Array.from({ length: Math.floor(high / step + 1e-9) + 1 }, (_, i) => i * step);
}

export function matches(item, query) {
  if (!query) return true;
  const text = (item.project ? `${item.project.name} ${item.path} ${maker(item)} ${item.branch || ""}` : `${item.name} ${item.repo} ${item.agent}`).toLowerCase();
  return query.toLowerCase().split(/\s+/).every((word) => text.includes(word));
}

// The scan's own defaults, with what the user changed by hand on top.
export function selection(items, overrides) {
  const chosen = new Set();
  for (const item of items) {
    if (!selectable(item)) continue;
    if (overrides.get(item.id) ?? byDefault(item)) chosen.add(item.id);
  }
  return chosen;
}
