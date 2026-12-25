import { api } from "./api.js";
import { store } from "./store.js";
import { deep, here, look as lookDeep, onDeep } from "./deep.js";

// What agents left behind in the projects of the last scan, on Windows only.
// The scan does not wait for it: the page asks once for each scan, and again
// only while there is something to wait for.
// picks: ids of what is ticked. kept: what was put under Never clean here.
export const left = { state: null, error: null, picks: new Set(), kept: new Set() };
export const looking = () => ["reading", "cleaning"].includes(left.state?.status);
export const binning = () => left.state?.status === "cleaning"; // no scan can start meanwhile
export const units = () => (left.state?.units || []).filter((u) => !left.kept.has(u.id));

const listeners = new Set();
export const onLeft = (fn) => { listeners.add(fn); };
export const tell = () => { for (const fn of listeners) fn(); };

let turn = 0, timer = 0, asked = "";
const again = (wait) => { clearTimeout(timer); if (looking()) timer = setTimeout(look, wait); };

function take(next) {
  const was = left.state;
  Object.assign(left, { state: next, error: null });
  if (next.id !== was?.id) left.kept.clear();
  // Nothing stays ticked once it was tried: what was refused has to be chosen anew.
  if (next.id !== was?.id || (was?.status === "cleaning" && next.status !== "cleaning")) left.picks.clear();
  tell();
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
export const clean = (id, ids) => ask("left/clean", { id, picks: ids.map((id) => ({ id, side: "path" })) });

// A deep check that cleaned up has taken from this list what it dealt with.
let sorting = false;
onDeep(() => {
  const was = sorting;
  sorting = deep.state?.status === "cleaning";
  if (was && !sorting && left.state) look();
});
