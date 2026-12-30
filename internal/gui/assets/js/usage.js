// What agents keep, a page at a time. How much it is comes with the scan. Where
// it is, and which sessions belong to a project, is asked for once someone wants
// to see it. Every answer belongs to one result, and is worth nothing after it.
import { api } from "./api.js";
import { store, load, subscribe } from "./store.js";

const PAGE = 25, FEW = 8; // as many as one answer brings, and as many as are shown before someone asks for more
const PATIENCE = 120; // ms. Most answers come before anyone sees that something is missing.
const WAITS = [1000, 3000]; // ms, before it asks again by itself where the backend was busy

// Only a newer backend on the Mac sums it up like this.
export function usage() {
  const { platform, result } = store.state;
  return platform === "darwin" && result?.usage?.version === 1 ? result.usage : null;
}

// key: which list, the same for every result. of: the result its rows are from.
// shown: how many of them are on the page. late: the answer takes its time.
// room: how high the page keeps their place until the new ones are there.
// tries: how often it was busy, and retry: the next time it asks.
const lists = new Map();
const blank = () => ({ of: "", head: null, rows: [], next: 0, shown: FEW, asking: null, late: false, error: "", open: false, room: 0, tries: 0, retry: 0 });
let current = "", ids = {}, renewed = "", tell = () => {};
export const onUsage = (fn) => { tell = fn; };
export const fresh = (list) => list.of === current && Boolean(list.head);
export const cleaning = () => store.state?.run?.status === "running";

// A new result: what is on its way is of no use, and what is on the page is
// read again. Until then the old rows only keep the place. This comes before
// any page is drawn, and also while another one is open.
subscribe(() => { if (store.state) sync(); });
function sync() {
  const now = usage(), of = now ? JSON.stringify([store.state.result.scanId, now.usageId]) : "";
  if (of === current) return;
  const was = current;
  current = of;
  ids = now ? { scanId: store.state.result.scanId, usageId: now.usageId } : {};
  for (const [key, list] of lists) {
    halt(list);
    list.error = "";
    if (!now || !list.open) lists.delete(key);
    else if (list.of !== was) lists.set(key, { ...blank(), room: list.room });
  }
}

function halt(list) {
  clearTimeout(list.retry);
  list.asking?.abort();
  list.asking = null;
  list.late = false;
}

// Nobody looks at it now. What was on its way is asked for once they are back.
export function pause() { for (const list of lists.values()) halt(list); }
// The card is folded away, and gives back what it held.
export function empty() { pause(); lists.clear(); }

// What there is of a list, without asking for anything.
export const peek = (key) => lists.get(key) || blank();

// The list, and an answer on its way if it has none yet.
export function want(key, path, body) {
  const list = Object.assign(peek(key), { path, body, open: true });
  lists.set(key, list);
  if (list.error === "busy" && !cleaning()) list.error = "";
  // While a clean-up is on nobody answers, so it is asked for afterwards.
  if (!fresh(list) && !list.asking && !list.error) {
    if (cleaning()) list.error = "busy"; else read(list, list.shown);
  }
  return list;
}

// Folded away, or another choice was made. It starts from the top the next time.
export function drop(list) {
  halt(list);
  Object.assign(list, { open: false, shown: FEW, error: "", room: 0, tries: 0 });
}

// How many rows are on the page. A button for the last one or two would take as
// much room as they do.
export function visible(list) {
  const { length } = list.rows, all = list.head?.total ?? 0;
  return length >= all && all - list.shown <= 2 ? length : Math.min(length, list.shown);
}

const next = (list) => (list.shown < PAGE ? PAGE : list.shown + PAGE);
const unread = (list) => list.next !== null && list.rows.length < next(list);
// More of it would have to be asked for, and nobody answers right now.
export const stuck = (list) => cleaning() && unread(list);
// Someone asks for more. While a clean-up is on that is only answered with why not.
function ask(list, upto) {
  if (!cleaning()) return read(list, upto);
  list.error = "busy";
  tell(list);
}
export function more(list) {
  if (list.asking) return;
  if (unread(list)) return ask(list, next(list));
  list.shown = next(list);
  tell(list);
}

export function again(list) {
  renewed = "";
  list.tries = 0;
  if (!list.asking) ask(list, fresh(list) ? next(list) : list.shown);
}

// Whether an answer is for what was asked, and has in it what the page reads.
const sum = (of) => typeof of?.status === "string" && Number.isFinite(of.bytes) && Number.isFinite(of.files);
const fits = (path, ask, head) => ["scanId", "usageId", "offset", "agent", "window", "group", "projectId"].every((key) => !(key in ask) || head[key] === ask[key])
  && Array.isArray(head.rows) && Number.isFinite(head.total) && (path !== "projects" || [head.summary, head.unassigned, head.shared].every(sum));

// Reads on until there are as many as are to be shown. Nothing of it is on the
// page before all of it is there, and an answer nobody waits for is thrown away.
async function read(list, upto) {
  const mine = list.asking = new AbortController(), of = current, mark = ids, on = fresh(list);
  let rows = on ? list.rows : [], next = on ? list.next : 0, head = list.head;
  clearTimeout(list.retry);
  list.error = "";
  const timer = setTimeout(() => { list.late = true; tell(list); }, PATIENCE);
  try {
    do {
      const ask = { ...mark, ...list.body, offset: next, limit: PAGE };
      head = await api("usage/" + list.path, ask, mine.signal);
      if (list.asking !== mine) return;
      if (!fits(list.path, ask, head)) throw { code: "broken" };
      rows = [...rows, ...head.rows];
      next = head.nextOffset > next ? head.nextOffset : null;
    } while (next !== null && rows.length < upto);
    Object.assign(list, { of, head, rows, next, shown: Math.max(list.shown, upto), tries: 0 });
  } catch (error) {
    if (list.asking !== mine) return;
    // The page did not know yet that there is a newer result. It asks once.
    if (error.code === "usage_expired" && renewed !== of) {
      renewed = of;
      await load();
      if (list.asking !== mine) return;
    }
    list.error = error.code || "broken";
    // A clean-up the page knows nothing of has just begun, or is just over.
    if (list.error === "busy" && list.tries < WAITS.length) list.retry = setTimeout(() => { if (!cleaning()) read(list, upto); }, WAITS[list.tries++]);
  } finally { clearTimeout(timer); }
  list.asking = null;
  list.late = false;
  tell(list);
}
