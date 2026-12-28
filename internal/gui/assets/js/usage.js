// What agents keep, a page at a time. How much it is comes with the scan. Where
// it is, and which sessions belong to a project, is asked for once someone wants
// to see it. Every answer belongs to one result, and is worth nothing after it.
import { api } from "./api.js";
import { store, load } from "./store.js";

const PAGE = 25, FEW = 8; // as many as one answer brings, and as many as are shown before someone asks for more
const PATIENCE = 120; // ms. Most answers come before anyone sees that something is missing.

// Only a newer backend on the Mac sums it up like this.
export function usage() {
  const { platform, result } = store.state;
  return platform === "darwin" && result?.usage?.version === 1 ? result.usage : null;
}

// key: which list, the same for every result. of: the result its rows are from.
// shown: how many of them are on the page. late: the answer takes its time.
// room: how high the page keeps their place until the new ones are there.
const lists = new Map();
const blank = () => ({ of: "", head: null, rows: [], next: 0, shown: FEW, asking: null, late: false, error: "", open: false, room: 0 });
let current = "", ids = {}, renewed = "", tell = () => {};
export const onUsage = (fn) => { tell = fn; };
export const fresh = (list) => list.of === current && Boolean(list.head);
const cleaning = () => store.state.run?.status === "running";

// A new result: what is on its way is of no use, and what is on the page is
// read again. Until then the old rows only keep the place.
export function sync() {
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
  list.asking?.abort();
  list.asking = null;
  list.late = false;
}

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
  Object.assign(list, { open: false, shown: FEW, error: "", room: 0 });
}

// How many rows are on the page. A button for the last one or two would take as
// much room as they do.
export function visible(list) {
  const { length } = list.rows, all = list.head?.total ?? 0;
  return length >= all && all - list.shown <= 2 ? length : Math.min(length, list.shown);
}

const next = (list) => (list.shown < PAGE ? PAGE : list.shown + PAGE);
export function more(list) {
  if (list.asking) return;
  const to = next(list);
  if (list.next !== null && list.rows.length < to) return read(list, to);
  list.shown = to;
  tell(list);
}

export function again(list) {
  renewed = "";
  if (!list.asking) read(list, fresh(list) ? next(list) : list.shown);
}

// Reads on until there are as many as are to be shown. Nothing of it is on the
// page before all of it is there, and an answer nobody waits for is thrown away.
async function read(list, upto) {
  const mine = list.asking = new AbortController(), of = current, mark = ids, on = fresh(list);
  let rows = on ? list.rows : [], next = on ? list.next : 0, head = list.head;
  list.error = "";
  const timer = setTimeout(() => { list.late = true; tell(list); }, PATIENCE);
  try {
    do {
      head = await api("usage/" + list.path, { ...mark, ...list.body, offset: next, limit: PAGE }, mine.signal);
      if (list.asking !== mine) return;
      if (head.scanId !== mark.scanId || head.usageId !== mark.usageId || !Array.isArray(head.rows)) throw { code: "broken" };
      rows = [...rows, ...head.rows];
      next = head.nextOffset > next ? head.nextOffset : null;
    } while (next !== null && rows.length < upto);
    Object.assign(list, { of, head, rows, next, shown: Math.max(list.shown, upto) });
  } catch (error) {
    if (list.asking !== mine) return;
    // The page did not know yet that there is a newer result. It asks once.
    if (error.code === "usage_expired" && renewed !== of) {
      renewed = of;
      await load();
      if (list.asking !== mine) return;
    }
    list.error = error.code || "broken";
  } finally { clearTimeout(timer); }
  list.asking = null;
  list.late = false;
  tell(list);
}
