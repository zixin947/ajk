export const estimate = (item) => item.size.freeable ?? item.size.bytes;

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
export const KINDS = ["dependency", "build", "worktree", "test", "cache"];

export function kindOf(item) {
  if (item.kind === "agent-log" || item.kind === "agent-session") return "session";
  if (item.kind === "tool-cache") return "cache";
  if (item.kind === "test-output") return "test";
  return item.kind;
}

export const reportOnly = (item) => item.deleteMode === "report-only" || item.kind === "agent-file" || kindOf(item) === "session";
export const selectable = (item) => !item.protected && !reportOnly(item);

// Kept only because a program has it open. Once that program is closed the
// folder can go like any other, so this is no lasting protection.
export const inUse = (item) => item.protected === "正被占用" && !reportOnly(item);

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
  let chosen = 0, count = 0, all = 0;
  for (const item of items) {
    if (reportOnly(item)) continue;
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
  return { byKind, chosen, count, all };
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

export function groupBy(items, by) {
  const groups = new Map();
  for (const item of items) {
    let key, name, path = "";
    if (by === "agent") { key = maker(item); name = key; }
    else if (by === "kind") { key = kindOf(item); name = key; }
    else if (!item.project.root) { key = ""; name = ""; }
    else { key = item.project.root; name = item.project.name; path = item.project.root; }
    if (!groups.has(key)) groups.set(key, { key, name, path, items: [] });
    groups.get(key).items.push(item);
  }
  return [...groups.values()];
}

export function sortGroups(groups, sort, idx) {
  const bytes = (g) => g.items.reduce((sum, i) => sum + idx.own.get(i.id), 0);
  const newest = (g) => Math.max(...g.items.map((i) => Date.parse(i.lastActivity) || 0));
  for (const g of groups) {
    g.bytes = bytes(g);
    g.newest = newest(g);
    g.items.sort((a, b) => (sort === "idle" ? (Date.parse(a.lastActivity) || 0) - (Date.parse(b.lastActivity) || 0) : estimate(b) - estimate(a)));
  }
  return groups.sort((a, b) => (sort === "idle" ? a.newest - b.newest : b.bytes - a.bytes));
}

// Someone is still working in this project, so what is cleaned here has to be
// installed or built again right away.
const WEEK = 7 * 86400e3;
export const active = (item, now = Date.now()) => ["dependency", "build"].includes(item.kind) && now - (Date.parse(item.projectActivity) || 0) < WEEK;

// Branches agents left behind. Only what the default branch already contains
// can be picked, and never by default.
export const branchFree = (branch) => branch.merged === "yes" && !branch.protected;
export const pickedBranches = (branches, overrides) => branches.filter((b) => branchFree(b) && overrides.get(b.id));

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
    if (overrides.get(item.id) ?? item.defaultSelected) chosen.add(item.id);
  }
  return chosen;
}
