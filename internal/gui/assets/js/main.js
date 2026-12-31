import { h, add, icon, mark, segmented } from "./dom.js";
import { t, setLang } from "./i18n.js";
import { store, subscribe, load, scan, busy } from "./store.js";
import { cleanView } from "./views/clean.js";
import { historyView } from "./views/history.js";
import { settingsView } from "./views/settings.js";
import { deepView } from "./views/deep.js";
import { panelView } from "./panel.js";
import { inApp } from "./api.js";
import { news } from "./update.js";
import { here, moving as sorting, onDeep, working } from "./deep.js";
import { binning, onLeft } from "./left.js";

// Moves the window by its top bar. Only the desktop shell serves it.
if (inApp) import("/wails/runtime.js").catch(() => {});

// Something is on its way to the recycle bin. No scan can start meanwhile.
const moving = () => sorting() || binning();

setLang(window.AJK?.lang);
const app = document.getElementById("app");
const panel = document.documentElement.dataset.mode === "panel";
const makers = { clean: cleanView, history: historyView, settings: settingsView, deep: deepView };
let views = {}, current = "clean", language = "", nav, rescan, banner, fresh;

function open(name, focus) {
  if (name === "deep" && !here()) name = "clean";
  if (name !== current) views[current]?.left?.();
  current = name;
  nav?.set(name === "deep" ? "clean" : name); // it is a part of cleaning up
  if (location.hash.slice(1) !== name) history.replaceState(null, "", "#" + name);
  const view = (views[name] ||= makers[name]());
  document.getElementById("view")?.remove();
  app.append(view.el);
  view.shown();
  if (focus) view.el.focus?.();
  wake();
}

// Scanning only reads, so the clean-up page never waits to be asked: on first
// open, and after a change to where or for whom AJK looks.
function wake() {
  const s = store.state;
  if (s && !store.checking && !moving() && (s.result?.stale || s.result?.partial || (!panel && current === "clean" && !s.result)) && s.scan?.status === "idle") scan();
}

// The word about a new version leads to the row that installs it.
function toUpdate() { open("settings"); views.settings.reveal(); }

// Asked for by hand. The scan goes first, or opening the page would start its own.
function again() { scan(true); open("clean"); }

function build() {
  // The address can have changed with the word of that still on its way, and the
  // first page to open writes its own over it. So it is read here, not before.
  const asked = location.hash.slice(1);
  if (makers[asked]) current = asked;
  language = document.documentElement.lang;
  views = {};
  if (panel) {
    views.panel = panelView();
    app.replaceChildren(views.panel.el);
    views.panel.shown();
    return;
  }
  nav = segmented(["clean", "history", "settings"].map((key) => [key, t("nav." + key)]), current, (key) => open(key), t("nav.label"));
  nav.classList.add("nav");
  rescan = h("button", { type: "button", class: "tool", title: t("act.rescan"), "aria-label": t("act.rescan"), onclick: again }, icon("rescan", 18));
  fresh = h("button", { type: "button", class: "btn plain news", hidden: true, onclick: toUpdate });
  banner = h("div", { class: "banner", role: "alert", hidden: true });
  app.replaceChildren(h("header", { class: "top" }, h("div", { class: "brand" }, mark(22), h("strong", {}, "AJK")), nav, h("div", { class: "top-end" }, fresh, rescan)), banner);
  if (asked === "update") toUpdate(); else open(current);
  chrome();
}

function chrome() {
  if (!rescan) return;
  rescan.disabled = busy() || moving();
  fresh.textContent = news();
  fresh.hidden = !news();
  document.querySelector(".top").classList.toggle("busy", busy() || working() || binning());
}

subscribe((change) => {
  if (change.offline) {
    if (banner) { banner.hidden = false; banner.replaceChildren(icon("warn", 16), h("span", {}, change.offline)); }
    else if (!store.state) add(app, [h("div", { class: "banner", role: "alert" }, icon("warn", 16), h("span", {}, change.offline))]);
    return;
  }
  if (banner && !store.offline) banner.hidden = true;
  if (document.documentElement.lang !== language) { build(); wake(); return; }
  chrome();
  (panel ? views.panel : views[current]).update(change);
  if (change.full) wake();
});

// These answer on their own. A scan that had to wait for one can start now.
let held = false;
const heard = (change) => () => {
  chrome();
  views[current]?.update(change);
  if (held && !moving()) wake();
  held = moving();
};
if (!panel) { onDeep(heard({ deep: true })); onLeft(heard({ left: true })); }

document.addEventListener("keydown", (e) => {
  if (panel || !store.state || document.querySelector("dialog[open]")) return;
  const mod = e.metaKey || e.ctrlKey;
  const pages = ["clean", "history", "settings"];
  if (mod && pages[Number(e.key) - 1]) { e.preventDefault(); open(pages[Number(e.key) - 1]); }
  else if (mod && e.key === ",") { e.preventDefault(); open("settings"); }
  else if (mod && e.key === "r" && !e.shiftKey) { e.preventDefault(); if (!busy() && !moving()) again(); }
  else if ((mod && e.key === "f") || (e.key === "/" && !/^(INPUT|TEXTAREA)$/.test(document.activeElement.tagName))) { e.preventDefault(); if (current !== "clean") open("clean"); views.clean.find(); }
});
addEventListener("hashchange", () => {
  if (panel || !store.state) return; // before there is anything to show, build() sees to it
  const name = location.hash.slice(1);
  if (name === "update") toUpdate(); else if (makers[name] && name !== current) open(name, name === "deep");
});

// Out of sight, a page takes back at once what only moves to be seen.
document.addEventListener("visibilitychange", () => { if (document.hidden) views[current]?.hidden?.(); });

load();
