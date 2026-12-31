import { api } from "./api.js";
import { t, setLang } from "./i18n.js";
import { toast } from "./dom.js";
import { setHome } from "./format.js";
import { answered, anew, know, lapse, temp } from "./model.js";

// One state object. Views subscribe and redraw what they own.
// checking: the clean-up sheet is open, so nothing else may start. queue: what
// was confirmed in it, in the order it goes, and the run that came of it. known: every
// row there has been, also those that are away now.
export const store = { state: null, overrides: new Map(), known: new Map(), scanId: "", offline: false, checking: false, queue: null };
const listeners = new Set();
export const subscribe = (fn) => { listeners.add(fn); return () => listeners.delete(fn); };
const emit = (change) => { for (const fn of [...listeners]) fn(change); };

// A check or a download is under way. It holds nothing else up.
const updating = () => ["checking", "downloading"].includes(store.state?.update?.status);
export const busy = () => store.state?.scan?.status === "running" || store.state?.run?.status === "running";

export function explain(error) {
  if (error.code === "offline") return t("err.offline");
  if (error.code === "broken") return t("err.broken");
  if (error.code === "busy") return t("err.busy");
  if (error.code === "deep") return t("deep.err.busy");
  return error.message || t("err.http");
}

// Where the user's own home is, on the Mac: the folders AJK looks in by itself
// are right inside it, and so is what belongs to no project.
function home({ platform, settings, result }) {
  if (platform !== "darwin") return "";
  const root = (settings?.roots || []).find((r) => !r.removable && r.sources?.includes("默认"));
  return root ? root.path.replace(/\/[^/]*$/, "") : (result?.items || []).map((i) => i.project?.root || "").find((path) => /^\/Users\/[^/]+$/.test(path)) || "";
}

// A scan of the Mac answers twice: first with everything but the temporary
// folders, which take minutes to go through, and then with those too. Until then
// the page shows what was found in them last time, marked as being looked at again.
// cut: the first of the two answers. It stays unfinished when a clean-up ends the
// scan early. kept: what the last whole answer said about those folders.
let cut = "", kept = null;
function fill(state) {
  const { result, scan, platform } = state;
  if (!result) { cut = ""; kept = null; return; }
  if (scan?.status === "running" ? scan.partial : platform === "darwin" && !result.stale && scan?.status === "idle") cut = result.scanId;
  const temps = (result.items || []).filter(temp);
  if (result.scanId !== cut) {
    kept = { temps, inventory: result.inventory };
    // From before AJK was started: it has to look again before it cleans any of it.
    if (result.scanId === "cached") for (const item of temps) item.pending = true;
    return;
  }
  result.partial = true;
  if (!kept) return;
  result.items = [...(result.items || []).filter((i) => !temp(i)), ...kept.temps.map((i) => ({ ...i, pending: true }))];
  result.inventory = kept.inventory;
}

let last = []; // what the last result had in it, also while there is none
export function accept(state) {
  const before = store.state;
  store.state = state;
  fill(state);
  offline(false);
  if (state.result) { // whichever page is open
    const now = [...(state.result.items || []), ...(state.result.branches || [])];
    lapse(store.overrides, last, now);
    know(store.known, now);
    answered(store.overrides, state.result.scanId);
    last = now;
  }
  const settings = state.settings || {}, own = home(state);
  if (own) setHome(own);
  if (settings.language !== before?.settings?.language) setLang(settings.language);
  const root = document.documentElement;
  root.toggleAttribute("data-extended", state.platform==="darwin" && state.result?.usage?.version===1);
  if (settings.theme === "light" || settings.theme === "dark") root.dataset.theme = settings.theme;
  else delete root.dataset.theme;
  emit({ full: true, before });
  schedule();
}

// Said on the page too: what only shows that something goes on stops by it.
function offline(on) { store.offline = on; document.documentElement.toggleAttribute("data-offline", on); }

export async function load() {
  try { accept(await api("state")); } catch (error) { lost(error); }
}

function lost(error) {
  if (!store.offline) {
    offline(true);
    emit({ offline: explain(error) });
  }
  schedule(3000);
}

// While something runs, ask often and lightly. Otherwise only notice changes
// made elsewhere: the tray, the terminal, a second window.
export const OFTEN = 350;
let timer = 0;
function schedule(wait) {
  clearTimeout(timer);
  timer = setTimeout(tick, wait ?? (busy() || updating() ? OFTEN : 4000));
}
async function tick() {
  if (document.hidden && !busy() && !updating()) return schedule();
  try {
    if (!store.state) return await load();
    const next = await api("progress");
    const moved = next.rev !== store.state.rev;
    const ended = (now, was) => was?.status === "running" && now?.status !== "running";
    // The first part of a scan is there to be shown, while the rest goes on.
    const part = next.scan?.partial && next.scan.status === "running" && !(store.state.scan?.partial && store.state.scan.startedAt === next.scan.startedAt);
    if (part || store.offline || (moved && !(next.scan?.status === "running" || next.run?.status === "running")) || ended(next.scan, store.state.scan) || ended(next.run, store.state.run)) return await load();
    store.state.scan = next.scan;
    store.state.run = next.run && { ...store.state.run, ...next.run };
    if (next.disk) store.state.disk = next.disk;
    if (next.disks) store.state.disks = next.disks;
    const loading = updating();
    if (next.update) store.state.update = next.update;
    if (moved) store.state.rev = next.rev;
    if (busy() || loading) emit({ progress: true });
    schedule();
  } catch (error) { lost(error); }
}
document.addEventListener("visibilitychange", () => { if (!document.hidden) tick(); });

// ready: what has to be known before the page shows the answer.
export async function send(path, body, { quiet, signal, ready } = {}) {
  try {
    const state = await api(path, body, signal);
    if (state && state.schema && state.settings) { ready?.(state); accept(state); }
    return state;
  } catch (error) {
    if (!quiet) toast(explain(error), "bad");
    throw error;
  }
}

// Part of the state came with an answer of its own, or something under way has ended.
export function note(part) { Object.assign(store.state, part); emit({ part: true }); }

// The answer can take a moment. Asking again meanwhile would only be refused.
let asked = false;
// A scan the page starts by itself may reuse what was measured a while ago.
// When someone asks for one, everything is measured again.
export const rescan = () => scan(true);
export async function scan(full = false) {
  if (asked || busy() || store.checking) return;
  asked = true;
  // "Nothing at all" ends with a scan someone asks for, and not with one that goes on by itself.
  const ready = () => { if (full) anew(store.overrides, store.state.result?.scanId || ""); };
  try { await send("scan", full ? { full } : {}, { ready }); } catch { /* send has said why */ } finally { asked = false; }
}

// While the sheet is open the scan behind it rests. Letting go makes the page
// look again whether one is due.
let holds = 0;
export function hold() {
  holds++;
  store.checking = true;
  return () => {
    if (--holds) return;
    store.checking = false;
    emit({ full: true, before: store.state });
  };
}
