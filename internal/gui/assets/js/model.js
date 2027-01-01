export const estimate = (item) => item.size.freeable ?? item.size.bytes;

// uv only clears what nothing uses, and does not say beforehand how much that
// is. Report-only items also carry an estimate of 0,
// which means "not known" there, so what they take has to be read from their size.
export const unsized = (item) => item.kind === "tool-cache" && (item.tool === "uv" || item.extraPaths?.length || reportOnly(item));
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
  if (item.kind === "test-output" || temp(item)) return "test";
  // Old copies of an agent's own program, and what its app can fetch again.
  if (item.kind === "agent-version" || item.kind === "agent-cache") return "agent";
  return item.kind;
}

// Test caches in the system's temporary place, whoever made them. Of some of it every
// file was compared with where it came from: that can be made again, and goes for good.
// The rest could not be checked in full, so it is not ticked by itself and only goes
// to the Trash.
export const temp = (item) => item.storageKind === "agent-temp";
// A worktree goes there when it has something in it that Git does not have elsewhere.
export const tree = (item) => item.kind === "worktree";
export const toTrash = (item) => (temp(item) || tree(item)) && item.deleteMode === "trash";
// The whole of such a folder, for whoever wants all of it gone. It has a row of its own
// next to what was checked in there, whose size is not in it. Nothing but a tick on that
// very row ever takes it.
export const whole = (item) => temp(item) && item.tempKind === "remainder";
// What is in it, the most first, and what of it is worth a look before it goes. That one
// of these is not named does not mean that there is none.
export function contents(item) {
  const of = item.tempContents || {}, all = ["dependencies", "environments", "build", "other"].map((kind) => ({ kind, bytes: of[kind] || 0 })).filter((c) => c.bytes > 0).sort((a, b) => b.bytes - a.bytes);
  return all.filter((c) => c.bytes >= all[0].bytes / 100);
}
export const holds = (items) => ["reports", "scripts", "database", "sensitive", "git"].filter((what) => items.some((i) => i.tempContents?.[what]));
// Caches of the same tool in one folder share a row. The backend makes its id out
// of what is in it, and takes it apart again to clean it.
export const MERGED = ["uv-wheel", "npm-content", "pip", "cargo", "mod", "go"];
export const merged = (item) => temp(item) && MERGED.includes(item.tempKind);
// How many pieces are in it. Their names only the backend knows.
export const pieces = (item) => (merged(item) ? Number(/ · (\d+) 个(?:已核验)?分块/.exec(item.notice || "")?.[1] || 1) : 1);

// What the user ticked and took out, by id, on top of the scan's own defaults. Two
// more things are kept with it, so that asking for the defaults ends them as well.
// NONE: "nothing at all" also holds for what is found later. It has the scan after
// which it is over, once someone has asked for a new one.
// And what a merged row was, once it is taken out by hand: with something new in it it
// has another id. true: that also holds for the other sort, should all of it turn into
// that. false: the other sort has had its own say since.
export const NONE = "none\0";
const lot = (item, mode = item.deleteMode) => `out\0${item.project.root}\0${item.tempKind}\0${mode}`;
const turned = (item) => lot(item, toTrash(item) ? "permanent" : "trash");
// Whether a row can be ticked now, be it something found or a branch (which has no size).
export const tickable = (row) => (row.size ? selectable(row) : branchFree(row));
// rows: what the ids are of. One that cannot go now is not ticked ahead of time: a tick
// only takes back that it was taken out, so once it can go it is as the scan has it.
export function tick(overrides, rows, ids, on) {
  const all = new Map(rows.map((i) => [i.id, i])), have = new Set(rows.filter(merged).map((i) => lot(i)));
  for (const id of ids) {
    const row = all.get(id);
    if (on && row && !tickable(row)) overrides.delete(id); else overrides.set(id, on);
    if (!row || !merged(row)) continue;
    const key = lot(row), other = turned(row);
    if (!on) { overrides.set(key, true); continue; }
    // The last word counts. With both sorts there, each is a thing of its own. With
    // only this one, it is what became of the other, and nothing is held against it.
    overrides.delete(key);
    if (!have.has(other)) overrides.delete(other); else if (overrides.has(other)) overrides.set(other, false);
  }
}
// Every row there has been so far, for "nothing at all": that is also meant for what is
// not on the page just then. A merged row is there once, however often its id changes.
export function know(known, now) {
  // Only keep identities. Dropping old ids would allow a returning default to be selected.
  for (const row of now) known.set(merged(row) ? lot(row) : row.id, row.id);
}
export function selectNone(overrides, known) {
  overrides.clear();
  overrides.set(NONE, true);
  for (const [key, id] of known) {
    overrides.set(id, false);
    if (key !== id) overrides.set(key, true);
  }
}
// Found last time, and being looked at again. It stays on the page and keeps its
// tick, but the backend cleans nothing of it before that is over.
export const pending = (item) => item.pending === true;

// A lock Claude Code left behind when it quit. Whether that is so only the
// backend can tell. If anything it says is missing, the lock stands.
export const unlocks = (item) => item.kind === "worktree" && item.workspaceState === "locked" && item.unlockable === true && !item.protected && item.deleteMode === "git-worktree-remove";
export const reportOnly = (item) => item.deleteMode === "report-only" || item.kind === "agent-file" || ["session", "storage"].includes(kindOf(item)) || (item.kind === "worktree" && Boolean(item.workspaceState) && !unlocks(item));
// Temporary files of a desktop app go for good, and the app must not be running.
// So the backend has to say that they are ready, and only the user picks them.
export const blob = (item) => item.storageKind === "blob";
export const selectable = (item) => !item.protected && !reportOnly(item) && (!blob(item) || item.blobState === "ready");
export const byDefault = (item) => Boolean(item.defaultSelected) && !blob(item) && !whole(item) && !(tree(item) && toTrash(item));
// What a box for several takes along. What only goes to the Trash was confirmed by
// nobody, or may be the only copy, so that is ticked row by row.
export const together = (item) => selectable(item) && !toTrash(item) && !whole(item);
export const byHand = (item) => selectable(item) && !together(item);
// A tick by hand is for what someone saw. Once that is not there, is another, or cannot
// go (protected, or in use), the tick is over, whatever kind of row it is: when it can go
// again it is as the scan has it, until the user picks it again. What was taken out by
// hand stays out. was, now: the items and branches of the last result and of this one.
export function lapse(overrides, was, now) {
  const there = new Map(now.map((i) => [i.id, i]));
  for (const item of was) {
    const next = there.get(item.id);
    if (!next && merged(item)) overrides.delete(item.id); // whether it was taken out is known by what it was
    if (overrides.get(item.id) !== true) continue;
    if (!next || ((temp(item) || tree(item)) && (item.deleteMode !== next.deleteMode || item.tempKind !== next.tempKind)) || !tickable(next)
      || ((blob(item) || whole(item) || (tree(item) && toTrash(item))) && (item.blobBatch !== next.blobBatch || item.size.bytes !== next.size.bytes || item.lastActivity !== next.lastActivity))
      || (tree(item) && toTrash(item) && item.notice !== next.notice)) overrides.delete(item.id);
  }
  // What was taken out stays out, however long it was away and whatever its id is now.
  // The same cache can have a row of each sort, and each goes by its own. Only where
  // the other sort is all there is now, it is that one that has changed.
  const rows = now.filter(merged), have = new Set(rows.map((i) => lot(i)));
  for (const item of rows) {
    if (overrides.has(item.id)) continue;
    const key = lot(item), other = turned(item);
    if (!overrides.has(key) && !have.has(other) && overrides.get(other) === true) overrides.set(key, true);
    if (overrides.has(key)) overrides.set(item.id, false);
  }
}
// An agent's old programs and caches go for good, so for them the tick is over too when
// a check comes to nothing because the list was replaced under it.
export const lasting = (item) => kindOf(item) !== "agent";
// Someone asks for a new scan. The next answer is ticked as usual again.
export const anew = (overrides, scanId) => { if (overrides.has(NONE)) overrides.set(NONE, scanId); };
export const answered = (overrides, scanId) => { if (typeof overrides.get(NONE) === "string" && overrides.get(NONE) !== scanId) overrides.delete(NONE); };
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
  const parent = new Map(), inner = new Map(worktrees.map((w) => [w.id, []]));
  const own = new Map(items.map((i) => [i.id, estimate(i)]));
  for (const item of items) {
    const home = worktrees.find((w) => within(w.path, item.path));
    if (!home) continue;
    parent.set(item.id, home.id);
    inner.get(home.id).push(item);
    own.set(home.id, Math.max(0, own.get(home.id) - estimate(item)));
  }
  // The row that takes all of a temporary folder, by that folder.
  return { parent, own, inner, trees: new Map(worktrees.map((w) => [w.id, w])), whole: new Map(items.filter(whole).map((i) => [i.project.root, i.id])), alike: namesakes(items) };
}
// The temporary folders that share their name with another one.
export function namesakes(items) {
  const by = new Map(), name = (root) => root.split("/").pop().toLowerCase(), roots = [...new Set(items.filter(temp).map((i) => i.project.root))];
  for (const root of roots) by.set(name(root), (by.get(name(root)) || 0) + 1);
  return new Set(roots.filter((root) => by.get(name(root)) > 1));
}
// Not ticked itself, but in a folder that goes as a whole.
export const along = (item, selected, idx) => temp(item) && !whole(item) && !selected.has(item.id) && selected.has(idx.whole.get(item.project.root));

export function included(item, selected, idx) {
  const home = idx.parent.get(item.id);
  return home !== undefined && selected.has(home);
}
// Where it goes with what is picked: what is in a worktree goes the way of that.
export const binnedWith = (item, selected, idx) => toTrash(included(item, selected, idx) ? idx.trees.get(idx.parent.get(item.id)) : item);

// How much of these could still be picked by hand: what would go at once, and what only
// to the Trash. Nothing that has to stay is in it, and nothing twice: what is in a
// worktree is counted with that, and what of it is picked already is not left.
export function unpicked(items, selected, idx) {
  const sum = { free: 0, trash: 0 }, all = new Set(items.map((i) => i.id)), can = (i) => selectable(i) && !pending(i);
  for (const item of items) {
    if (!can(item) || selected.has(item.id) || included(item, selected, idx) || along(item, selected, idx)) continue;
    const home = idx.trees.get(idx.parent.get(item.id));
    if (home && can(home) && all.has(home.id) && !(toTrash(home) && together(item))) continue;
    // A project checkbox can pick rebuildable children without their Trash-only parent.
    const picked = (idx.inner.get(item.id) || []).reduce((n, i) => n + (selected.has(i.id) || (toTrash(item) && all.has(i.id) && can(i) && together(i)) ? estimate(i) : 0), 0);
    sum[toTrash(item) || whole(item) ? "trash" : "free"] += Math.max(0, estimate(item) - picked);
  }
  return sum;
}

// chosen is what a clean-up now would free. trash: what is picked and only goes to
// the Trash, and what goes along with a whole folder. held: what is picked and still
// being checked, so it stays this time. sure: how many of those picked can be made
// again. more: the temporary folders that could go as a whole and the worktrees that could
// go to the Trash, and are not picked. free: the worktrees that could go at once.
export function totals(items, selected, idx) {
  const byKind = new Map();
  // unknown: the tools picked that only say afterwards how much they freed.
  const unknown = [];
  let chosen = 0, count = 0, all = 0, trash = 0, held = 0, sure = 0;
  for (const item of items) {
    if (reportOnly(item) && kindOf(item) !== "agent") continue; // an old version that has to stay was still found
    if (later(item) && selected.has(item.id)) unknown.push(item.tool);
    const bytes = idx.own.get(item.id);
    const kind = kindOf(item);
    const sum = byKind.get(kind) || { all: 0, chosen: 0 };
    const inside = included(item, selected, idx);
    sum.all += bytes;
    all += bytes;
    if (selected.has(item.id) || inside) {
      sum.chosen += bytes;
      if (pending(item)) held += bytes; else if (binnedWith(item, selected, idx)) trash += bytes; else chosen += bytes;
    }
    else if (along(item, selected, idx)) { sum.chosen += bytes; if (pending(item)) held += bytes; else trash += bytes; }
    if (selected.has(item.id) && !inside) { count++; if (!pending(item) && !toTrash(item)) sure++; }
    byKind.set(kind, sum);
  }
  const { free, trash: more } = unpicked(items.filter((i) => tree(i) || whole(i)), selected, idx);
  return { byKind, chosen, count, all, unknown, trash, held, sure, more, free };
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
    else if (temp(item)) { key = "temp"; name = key; }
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

// Worktrees by what can become of them: what can go at once, what only goes to the
// Trash, and what has to stay.
export const trees = (items) => [["free", items.filter(together)], ["trash", items.filter(byHand)], ["stay", items.filter((i) => !selectable(i))]].filter(([, of]) => of.length);

export const ordered = (items, sort) => items.sort((a, b) => (sort === "idle" ? (Date.parse(a.lastActivity) || 0) - (Date.parse(b.lastActivity) || 0) : takes(b) - takes(a)));
export function sortGroups(groups, sort, idx) {
  const bytes = (g) => g.items.reduce((sum, i) => sum + takes(i, idx.own.get(i.id)), g.extra || 0);
  const newest = (g) => (g.items.length ? Math.max(...g.items.map((i) => Date.parse(i.lastActivity) || 0)) : g.touched);
  for (const g of groups) {
    g.bytes = bytes(g);
    g.newest = newest(g);
    ordered(g.items, sort);
  }
  return groups.sort((a, b) => (sort === "idle" ? (a.newest === b.newest ? 0 : a.newest - b.newest) : b.bytes - a.bytes));
}

// Someone is still working in this project, so what is cleaned here has to be
// installed or built again right away.
const WEEK = 7 * 86400e3;
export const active = (item, now = Date.now()) => ["dependency", "build"].includes(item.kind) && !temp(item) && now - (Date.parse(item.projectActivity) || 0) < WEEK;

// The temporary folders, each with what is in it: first what was checked and goes by
// itself, and then what only goes to the Trash. Folders with none of the first come last.
// Who made one is often not known. Then agents is empty.
export function folders(items, sort, idx) {
  const by = new Map();
  for (const item of items) {
    const { root } = item.project;
    if (!by.has(root)) by.set(root, { key: root, name: root.split("/").pop(), items: [], agents: [] });
    by.get(root).items.push(item);
  }
  for (const g of by.values()) g.agents = [...new Set(g.items.flatMap(makers))];
  const groups = sortGroups([...by.values()], sort, idx);
  for (const g of groups) g.items.sort((a, b) => toTrash(a) - toTrash(b));
  return groups.sort((a, b) => b.items.some(together) - a.items.some(together));
}
const makers = (item) => [...(item.project.agents || []), item.agent].filter(Boolean);
// Whose all of these are. Nobody is named for the lot of them because one is known.
export const owners = (items) => (items.every((i) => makers(i).length) ? [...new Set(items.flatMap(makers))].sort() : []);
// Which row the nth thing of a clean-up is most likely in, going by the order that was
// confirmed, for when the backend does not name the row. This is good enough to let
// something fly from there, and for nothing else.
export const rowAt = (rows, n) => rows.find((row) => (n -= pieces(row)) < 0);

// What a clean-up moved to the Trash still takes its room there, so it is not in
// what was freed. The backend counts both as cleaned.
export const trashed = (run) => (run?.items || []).filter((i) => i.trashPath && !i.error);
export const freed = (run) => Math.max(0, (run?.bytes || 0) - trashed(run).reduce((n, i) => n + (i.bytes || 0), 0));
// One that could not be cleaned by itself, and then went to the Trash with all of its
// folder. The backend counts it as failed or skipped, and its size with the folder's.
const MOVED = /；该项已随整个文件夹移入废纸篓$/;
export const movedAlong = (item) => MOVED.test(item.error || "");
export const ownError = (item) => item.error.replace(MOVED, "");
// How much of a clean-up went to the Trash, as the backend adds it up, in the history and
// while it is on. null: it does not say, or it cannot be, so nobody can tell what was freed.
export const inTrash = ({ bytes = 0, trashBytes: n }) => (Number.isFinite(n) && n >= 0 && n <= bytes ? n : null);
// How much of that Undo has put back since. What was freed is not less for it.
export const putBack = (run) => (run?.undoneTrashBytes > 0 ? Math.min(run.undoneTrashBytes, inTrash(run) ?? 0) : 0);
// One that is on also names what it did last, and that has to fit in.
export function inTrashYet(run) {
  const n = inTrash(run), did = (run.recent || []).filter((i) => !i.error && !i.skipped && i.bytes > 0);
  const sum = (bin) => did.reduce((all, i) => all + ((i.deleteMode === "trash") === bin ? i.bytes : 0), 0);
  return n === null || did.some((i) => !i.deleteMode) || sum(true) > n || sum(false) > run.bytes - n ? null : n;
}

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
// Windows deep checks and leftovers count only confirmed recycle bin moves.
export function binned(units) {
  const gone = (units || []).filter((u) => u.gone), kept = gone.filter((u) => !u.warning && !u.unsure);
  return {
    count: kept.length, bytes: kept.reduce((sum, u) => sum + side(u, u.gone).bytes, 0),
    lost: gone.filter((u) => u.warning && !u.unsure), unsure: gone.filter((u) => u.unsure),
  };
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
  const text = (item.project ? `${item.project.name} ${temp(item) ? item.project.root + " " : ""}${item.path} ${maker(item)} ${item.branch || ""}` : `${item.name} ${item.repo} ${item.agent}`).toLowerCase();
  return query.toLowerCase().split(/\s+/).every((word) => text.includes(word));
}

// The scan's own defaults, with what the user changed by hand on top.
export function selection(items, overrides) {
  const chosen = new Set();
  for (const item of items) {
    if (!selectable(item)) continue;
    if (overrides.get(item.id) ?? (!overrides.has(NONE) && byDefault(item))) chosen.add(item.id);
  }
  return chosen;
}
