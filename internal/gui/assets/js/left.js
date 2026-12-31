import { api } from "./api.js";
import { store } from "./store.js";
import { deep, here, look as lookDeep, onDeep } from "./deep.js";
import { toast } from "./dom.js";
import { t } from "./i18n.js";

// What agents left behind in the projects of the last scan, on Windows only.
// The scan does not wait for it: the page asks once for each scan, and again
// only while there is something to wait for.
// picks: ids of what is ticked. kept: what was put under Never clean here. own:
// what the user ticked or not, by id, which the next scan does not undo, unless
// nobody had used it for days then, and somebody did since.
export const left = { state: null, error: null, picks: new Set(), kept: new Set(), own: new Map() };
export const looking = () => ["reading", "cleaning"].includes(left.state?.status);
export const seeking = () => !left.error && (!left.state || left.state.status === "reading"); // what is shown is from the last look
export const binning = () => left.state?.status === "cleaning"; // no scan can start meanwhile
export const units = () => (left.state?.units || []).filter((u) => !left.kept.has(u.id));

export function choose(list, on) {
  for (const { id, rested, since } of list) { left.picks[on ? "add" : "delete"](id); left.own.set(id, on && { kind: rested ? "rested" : "any", since }); }
}
// Nothing is ticked for the user. A take of a film that is done can only be made
// again with the same work, however long ago that was.
export const asUsual = () => !left.picks.size;
export function reset() { left.own.clear(); left.picks.clear(); }

const listeners = new Set();
export const onLeft = (fn) => { listeners.add(fn); };
export const tell = () => { for (const fn of listeners) fn(); };

let turn = 0, timer = 0, asked = "";
const again = (wait) => { clearTimeout(timer); if (looking()) timer = setTimeout(look, wait); };

function take(next) {
  const was = left.state;
  Object.assign(left, { state: next, error: null });
  const other = next.id !== was?.id;
  if (other) left.kept.clear();
  if (next.status === "done") for (const u of next.units || []) {
    const own = left.own.get(u.id);
    if (own?.kind === "rested" && (!u.rested || own.since && u.since && Date.parse(u.since) > Date.parse(own.since))) left.own.delete(u.id);
  }
  // Nothing stays ticked once it was tried: what was refused has to be chosen anew.
  const tried = was?.status === "cleaning" && next.status !== "cleaning", stuck = next.units?.filter((u) => u.error && !u.gone).length;
  const anew = ["done", "reading"].includes(next.status) && (other || was?.status === "reading");
  if (anew || other || tried) left.picks.clear();
  // What the last look found is shown until the next is over, ticked as it was.
  if (anew) for (const u of units()) if (!u.gone && (left.own.get(u.id)?.kind === "rested" ? u.rested : left.own.get(u.id)?.kind === "any")) left.picks.add(u.id);
  tell();
  if (tried && !other && stuck) toast(t("deep.notMoved", { n: stuck }), "bad"); // the project it is in may be folded
  again(700);
  if (was?.status === "cleaning" && next.status !== "cleaning") lookDeep(); // it has taken out what went
}

// Only the latest question counts.
async function ask(path, body) {
  const mine = ++turn;
  clearTimeout(timer);
  try {
    const next = await api(path, body);
    if (mine === turn) take(next);
  } catch (error) {
    if (mine === turn) {
      if (body) look();
      else { left.error = error; tell(); again(3000); }
    }
    throw error;
  }
}
const look = (again) => ask(again === true ? "left?again" : "left").catch(() => {});

export function seek() {
  const { result, scan } = store.state;
  if (!here() || !result || result.stale || scan?.status === "running" || asked === result.scanId) return;
  asked = result.scanId;
  look();
}
export const retry = () => { asked = store.state.result?.scanId; return look(true); };
// id is the list the user said yes to, which may not be the one shown by now.
export function clean(id, ids) {
  for (const id of ids) left.own.delete(id);
  return ask("left/clean", { id, picks: ids.map((id) => ({ id, side: "path" })) });
}

// A deep check that cleaned up has taken from this list what it dealt with.
let sorting = false;
onDeep(() => {
  const was = sorting;
  sorting = deep.state?.status === "cleaning";
  if (was && !sorting && left.state) look();
});
