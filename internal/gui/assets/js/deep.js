import { api } from "./api.js";
import { t, lang, reason } from "./i18n.js";
import { toast } from "./dom.js";
import { store, explain } from "./store.js";

// The check of one whole folder, on Windows only. It is not part of the state:
// a page that shows it asks once when it opens, and again only while it works.
// picks: unit id to the side that goes. tried: the same, for the last clean-up.
// choosing: another folder is being picked.
export const deep = { state: null, error: null, picks: new Map(), tried: new Map(), choosing: false };
export const here = () => store.state?.platform === "windows";
export const working = () => ["reading", "cleaning"].includes(deep.state?.status);
export const moving = () => deep.state?.status === "cleaning"; // no scan can start meanwhile

const listeners = new Set();
export const onDeep = (fn) => { listeners.add(fn); };
const tell = () => { for (const fn of listeners) fn(); };

let turn = 0, timer = 0, stopping = false;
const again = (wait) => { clearTimeout(timer); if (working()) timer = setTimeout(look, wait); };

function take(next) {
  const was = deep.state, other = next.id !== was?.id;
  Object.assign(deep, { state: next, error: null });
  if (other) { deep.choosing = false; deep.tried.clear(); }
  // Nothing stays ticked once it was tried: what was refused has to be chosen anew.
  if (other || (was?.status === "cleaning" && next.status !== "cleaning")) deep.picks.clear();
  if (stopping && next.status !== "reading") {
    stopping = false;
    if (other || next.status !== "done") toast(t("deep.stopped"));
  }
  tell();
  again(500);
}

// Only the latest question counts. An older answer may still say what was true
// before a check began.
async function ask(path, body) {
  const mine = ++turn;
  clearTimeout(timer);
  try {
    const next = await api(path, body);
    if (mine === turn) take(next);
  } catch (error) {
    if (mine === turn) {
      if (body) look();
      else { deep.error = error; tell(); again(3000); }
    }
    throw error;
  }
}
export function look() { return ask("deep").catch(() => {}); }

export function say(error) {
  if (!["busy", "root", "gone", "empty"].includes(error.code)) return explain(error);
  return (lang() === "zh" && error.message) || t("deep.err." + error.code);
}
// Shows one of the places of a list in Explorer. list: "left" or "deep".
export const show = (list, path) => api(`${list}/reveal`, { path }).catch((error) => toast(error.code === "absent" ? reason(error.message).join(" ") : error.code === "reveal" ? t("err.http") : say(error), "bad"));
const loud = (error) => { toast(say(error), "bad"); throw error; };

// Explorer copies a path with quotes around it, and others end it with a slash.
const plain = (path) => path.replace(/^"(.*)"$/, "$1").replace(/\//g, "\\").replace(/([^:\\])\\+$/, "$1");
export const start = (path) => ask("deep/start", { path: plain(path) }).catch(loud);
export function clean(picks) {
  for (const { id, side } of picks) deep.tried.set(id, side);
  return ask("deep/clean", { id: deep.state.id, picks });
}
export function cancel() {
  stopping = true;
  return ask("deep/cancel", {}).catch((error) => { stopping = false; loud(error); });
}
