export const estimate = (item) => item.size.freeable ?? item.size.bytes;

// Pure functions over a scan result: grouping, sums and what a choice includes.
// No DOM here, so the arithmetic is tested on its own.

// What the space bar tells apart. A kind the page does not know is still shown.
export const KINDS = ["dependency", "build", "worktree", "session", "temp", "cache"];

export function kindOf(item) {
  if (item.kind === "agent-log" || item.kind === "agent-session") return "session";
  if (item.kind === "tool-cache") return "cache";
  if (item.kind === "agent-temp") return "temp";
  return item.kind;
}

export const reportOnly = (item) => item.deleteMode === "report-only" || item.kind === "agent-file";
export const selectable = (item) => !item.protected && !reportOnly(item);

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

// A session run from the home folder, or whose folder is unknown, belongs to no
// project.
const rootless = (item) => !item.project.root || (["session", "temp"].includes(kindOf(item)) && /^(\/Users\/[^/]+|\/home\/[^/]+|\/root|[A-Za-z]:\\Users\\[^\\]+)$/.test(item.project.root));

// Sessions and logs are many small files with names nobody reads. One line
// stands for all that share an agent, or a project when sorted by kind.
export function stacks(items, by) {
  const rows = [], piles = new Map();
  for (const item of items) {
    if (kindOf(item) !== "session") { rows.push([item]); continue; }
    const key = by === "kind" ? (rootless(item) ? "" : item.project.root) : item.agent;
    if (!piles.has(key)) { piles.set(key, []); rows.push(piles.get(key)); }
    piles.get(key).push(item);
  }
  return rows;
}

export function groupBy(items, by) {
  const groups = new Map();
  for (const item of items) {
    let key, name, path = "";
    if (by === "agent") { key = item.agent || ""; name = key; }
    else if (by === "kind") { key = kindOf(item); name = key; }
    else if (rootless(item)) { key = ""; name = ""; }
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

export function matches(item, query) {
  if (!query) return true;
  const text = (item.project ? `${item.project.name} ${item.path} ${item.agent} ${item.branch || ""}` : `${item.name} ${item.repo} ${item.agent}`).toLowerCase();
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
