import { h, add, icon, mark, button, segmented, toast } from "../dom.js";
import { t, agentName, appOf, blobWhy, cacheNote, fullName, itemName, listing, reason, sentences, shortName, storeNote, toolName, toolNote, treeMoves, treeNote, treeWhy, wholeNotice } from "../i18n.js";
import { size, sizeParts, ago, clock, dirName, spent, tilde } from "../format.js";
import { inApp, shell } from "../api.js";
import { store, rescan, send, busy, explain, OFTEN } from "../store.js";
import * as model from "../model.js";
import { logo, common, outdated, team } from "../logos.js";
import { confirmClean, showList } from "../sheet.js";
import { confirmStop, heldBy } from "../stop.js";
import { command, left } from "../place.js";
import { askLine } from "../star.js";
import { here, look } from "../deep.js";
import { onOther, ticks } from "../menu.js";
import { deepCard, check } from "./deep.js";
import { left as rest, asUsual, choose, reset as restore, units, seek, retry, seeking } from "../left.js";
import { leftCard, leftPart, reviewCard, matching, confirmLeft, free, goTo, picked, ready as settled, amount as weight } from "./left.js";
import { calm, scanBoard, pour, glide, count as countTo, countFigure } from "../motion.js";
import { usage, pause } from "../usage.js";
import { usageCard } from "./usage.js";
import { inventoryCard, matching as inInventory } from "./inventory.js";
import { paged } from "./pages.js";

const toolOf = new Map(); // which tool a cache belongs to, once it is out of the list
// A newer backend says so in the result itself, also after the page was opened anew.
const toolIn = (item) => item.tool || toolOf.get(item.id) || "";
const ui = { by: "project", sort: "size", query: "", kind: "", open: new Set(), scroll: 0, view: "agent", window: "all" };
const known = (kind) => model.KINDS.includes(kind);
const by = (agent, words = agentName(agent), title) => agent && h("em", { class: "by", title }, logo(agent, 11), words);
// Who made it, and how AJK knows.
function made(item) {
  const agent = model.maker(item), m = item.madeBy;
  if (!agent) return null;
  const known = m?.agent === agent && m.how === "command" && ["install", "build", "test", "venv"].includes(m.what);
  return known ? by(agent, t("made." + m.what, { agent: agentName(agent) }), t("made.proof", { agent: agentName(agent), when: clock(m.at) })) : by(agent, undefined, item.kind === "worktree" || item.kind === "agent-file" ? undefined : t("made.place", { agent: agentName(agent) }));
}

// How much a row or a sum takes. Not measured is not the same as nothing there.
const said = ({ bytes, status }) => (status !== "complete" && !bytes ? t("size.unknown") : status === "complete" ? size(bytes) : t("size.least", { size: size(bytes) }));
const taken = ({ bytes, status }) => h("span", { class: "num" }, status !== "complete" && !bytes ? t("size.unknown") : [size(bytes), status !== "complete" && h("small", {}, t("list.partial"))]);
// Always there, unlike the buttons of a row that can be cleaned: going to look
// is all there is to do here. keep brings the keyboard back to it.
const seeWord = () => t(here() ? "act.explorer" : "act.reveal"); // as its entry in the menu there
// On the Mac the page has words of its own for when it cannot be shown.
const see = (id) => { const own = store.state.platform === "darwin"; return send("reveal", { id }, { quiet: own }).catch((error) => { if (own) toast(["offline", "broken", "busy"].includes(error.code) ? explain(error) : t("act.revealFailed"), "bad"); }); };
const reveal = (item) => h("button", { type: "button", class: "tool", title: seeWord(), "aria-label": item.name ? t("act.revealNamed", { name: item.name }) : seeWord(), data: { keep: `reveal ${item.id}` }, onclick: () => see(item.id) }, icon("open", 15));

// The menu of a row, on Windows. guard: how to put it under Never clean.
const other = (item, guard) => here() && onOther(item.path, (e) => [...goTo(item.path, e.currentTarget, () => send("reveal", { id: item.id }).catch(() => {})), guard && { icon: "shield", text: t("act.protect"), run: guard }]);

export function cleanView() {
  const top = h("section", { class: "summary" });
  const list = h("div", { class: "lists" });
  const dock = h("div", { class: "dock", hidden: true });
  const ask = askLine(() => top.querySelector(".actions .btn"));
  const el = h("main", { class: "view clean", id: "view" }, h("div", { class: "column" }, h("div", {}, top, ask.el), list), dock);

  let items = [], branches = [], idx, chosen = new Set(), rows = [], seen = null;
  let board = null, handoff, whole = null, more = null;
  // While a run is on: what is already gone, and where each item is shown.
  const bin = pour(el);
  // tally: of each row, how many of its pieces are over and how many of them went. vague:
  // it could not be told once how much went to the Trash, so for this run it is not said.
  let gone = new Set(), missed = new Set(), over = new Set(), tally = new Map(), vague = false, ran = "", played = 0, places = new Map(), face = null;
  let tellComing = [], figured, parted = false;
  const isGone = (item) => gone.has(item.id) || gone.has(idx.parent.get(item.id)) || (model.temp(item) && gone.has(idx.whole.get(item.project.root)));
  const twigs = () => model.pickedBranches(branches, store.overrides);

  const pick = (ids, on) => {
    model.tick(store.overrides, [...items, ...branches], ids, on);
    chosen = model.selection(items, store.overrides);
    refresh();
  };

  function read() {
    const result = store.state.result;
    if (result?.scanId !== store.scanId) store.scanId = result?.scanId || "";
    items = result?.items || [];
    for (const i of items) if (model.blob(i)) i.defaultSelected = false; // only the user picks one, whatever it says
    branches = result?.branches || [];
    idx = model.index(items);
    chosen = model.selection(items, store.overrides);
    for (const i of items) if (i.tool) toolOf.set(i.id, i.tool);
  }

  // The bar: every byte found, by kind. The solid part is what is chosen, so
  // ticking a row visibly moves it.
  let bar;
  const point = (kind) => { for (const part of list.querySelectorAll(".meter i")) part.classList.toggle("dim", Boolean(kind) && part.dataset.kind !== kind); };
  // The legend describes occupancy. Unknown savings must not show as
  // zero-sized folders or inflate the separate selected estimate.
  const inventory = () => {
    if (!usage()?.projectSearch) return model.totals(items, chosen, idx);
    const byKind = new Map();
    let all = 0;
    for (const item of items.filter(model.selectable)) {
      const kind = model.kindOf(item);
      const sum = byKind.get(kind) || {all:0, chosen:0};
      const bytes = model.takes(item, idx.own.get(item.id));
      all += bytes;
      sum.all += bytes;
      if (chosen.has(item.id) || model.included(item, chosen, idx) || model.along(item, chosen, idx)) sum.chosen += bytes;
      byKind.set(kind, sum);
    }
    return {all, byKind};
  };
  function spaceBar() {
    const sums = inventory();
    const kinds = [...model.KINDS, ...[...sums.byKind.keys()].filter((k) => !known(k))].filter((k) => sums.byKind.get(k)?.all > 0);
    const parts = new Map();
    const track = h("div", { class: "bar", role: "group", "aria-label": t("group.kind") });
    const legend = h("div", { class: "legend" });
    for (const kind of kinds) {
      const colour = { "--k": known(kind) ? `var(--k-${kind})` : "var(--ink-3)" };
      const name = t("kind." + kind);
      const filter = () => { ui.kind = ui.kind === kind ? "" : kind; draw(); };
      const fill = h("i");
      const segment = h("span", { class: "part", vars: colour, onclick: filter }, fill);
      const amount = h("span", { class: "num" });
      const key = h("button", { type: "button", class: "key", vars: colour, "aria-pressed": "false", title: t("kind.filterOn", { kind: name }), onclick: filter }, h("i"), h("span", {}, name), amount);
      for (const node of [segment, key]) {
        node.addEventListener("pointerenter", () => { track.dataset.on = kind; segment.classList.add("on"); point(kind); });
        node.addEventListener("pointerleave", () => { delete track.dataset.on; segment.classList.remove("on"); point(""); });
      }
      track.append(segment);
      legend.append(key);
      parts.set(kind, { segment, fill, key, amount });
    }
    const update = () => {
      const now = inventory();
      for (const [kind, p] of parts) {
        const sum = now.byKind.get(kind);
        p.segment.style.flexGrow = Math.max(sum.all, now.all * 0.006);
        p.fill.style.width = (sum.all ? (sum.chosen / sum.all) * 100 : 0) + "%";
        p.amount.textContent = size(sum.all);
        p.segment.title = `${t("kind." + kind)}: ${t("kind.of", { a: size(sum.chosen), b: size(sum.all) })}`;
        p.key.setAttribute("aria-pressed", String(ui.kind === kind));
        p.segment.classList.toggle("dim", Boolean(ui.kind) && ui.kind !== kind);
      }
    };
    update();
    return { el: h("div", { class: "space" }, track, legend), update };
  }

  // The mark wears how much room the disk has left. A clean-up eases it, and
  // once that is over it says again how things really are.
  const wear = (node, strain) => { node.style.setProperty("--strain", strain.toFixed(3)); node.dataset.mood = model.mood(strain); return node; };
  const before = (run) => model.strain(run.strainBefore ?? store.state.disk?.strain);

  const figure = (bytes) => { const [n, unit] = sizeParts(bytes); return h("p", { class: "figure" }, h("strong", {}, n), h("span", {}, unit)); };

  const total = (disk) => t(store.state.platform === "windows" ? "disk.total" : "disk.note", { total: size(disk.total) });
  const short = (disk) => (model.mood(model.strain(disk.strain)) === "full" ? "short" : "");
  // Several drives share one line. All of them are in the hint.
  const drives = (disks) => h("span", { title: disks.map((d) => `${d.name} ${size(d.free)} / ${size(d.total)}`).join("\n") }, t("disk.free"), model.tightest(disks).map((d, i) => [i ? " · " : " ", h("span", { class: short(d) }, `${d.name} ${size(d.free)}`)]));

  // Room before and after, when the disk says it made a difference. The system
  // may hold on to what was deleted for a while, in its own snapshots.
  const space = () => { const { disk, disks } = store.state; return disks?.length > 1 ? drives(disks) : disk && h("span", { class: short(disk), title: total(disk) }, t("disk.left", { size: size(disk.free) })); };
  const roomOn = ({ freeBefore }) => { const free = store.state.disk?.free; return free > 0 && h("span", {}, freeBefore > 0 && free - freeBefore > 50e6 ? t("disk.change", { a: size(freeBefore), b: size(free) }) : t("disk.left", { size: size(free) })); };
  const room = (run) => {
    const { disks } = store.state;
    if (!(disks?.length > 1)) return roomOn(run);
    const better = model.eased(run.disksBefore || [], disks);
    return better.length ? better.map((d) => h("span", {}, t("disk.drive", { name: d.name, a: size(d.a), b: size(d.b) }))) : drives(disks);
  };

  // In place of a number, where a plain 0 would only mean that nobody knows yet.
  function untold(number, unit) {
    countFigure(number, unit, 0, { from: 0 }); // stops one that is still counting
    number.textContent = t("later.figure"); unit.textContent = "";
    number.parentElement.classList.add("words");
  }
  const names = (ids) => listing(ids.map(toolName));

  const mac = () => store.state.platform === "darwin";
  // The words under the number are known only once a scan is over. What they may
  // take is kept free from the start, by the same words where nobody sees them.
  const spare = () => h("div", { class: "spare", "aria-hidden": "true", data: { words: t("sum.why", { n: 88 }), temp: mac() ? t("sum.temp", { n: 88, size: size(88.8e9) }) : "" } }, mac() && h("span", {}, stillThere({ free: 88.8e9, trash: 88.8e9 })));
  // Most of what there is may only go if someone picks it, so that has a line of its own.
  const stillThere = ({ free, trash }) => (free || trash ? t(!trash ? "rest.trees" : free ? "rest.both" : "whole.left", { free: size(free), trash: size(trash), size: size(trash) }) : "");

  // What agents left behind is known a while after the scan. A word next to the
  // total leads to it: to the project with the most, or to the card.
  const hint = h("button", { type: "button", class: "more", hidden: true, onclick: () => {
    ui.query = search.value = ""; ui.kind = "";
    lists();
    const most = [...homes].sort((a, b) => (b.extra || 0) - (a.extra || 0))[0];
    ui.open.add(most ? "project" + most.key : "left");
    if (most) { ui.open.delete("left shut " + most.key); ui.open.add("left open " + most.key); }
    draw();
    const at = most ? rows.find((r) => r.key === most.key)?.el : more?.el;
    at?.scrollIntoView({ block: "start", behavior: "smooth" });
  } });
  // How much there is, and how much of it goes to the recycle bin. Where nothing
  // else can be cleaned, that is the news.
  const binned = () => (here() && (settled() || seeking()) ? picked() : []); // it is ticked, but cannot go while a look is on
  function tellLeft() {
    const wait = seeking(), failed = rest.error || rest.state?.status === "error";
    const bytes = wait || rest.state?.status === "done" ? weight(free()) : 0, on = weight(binned());
    const said = { size: size(bytes), picked: size(on) }, news = wait ? t("left.looking") : failed ? t("left.failed") : "";
    hint.hidden = !bytes && !(news && !(idle && wait));
    hint.textContent = [bytes && (idle ? t("left.see") : t(on ? "left.morePicked" : "left.more", said)), !(idle && wait) && news].filter(Boolean).join(" · ");
    if (!idle) return;
    const [head, sub] = barren();
    idle.head.textContent = bytes ? t("left.only", said) : wait ? news : head;
    idle.sub.textContent = bytes ? t(on ? "left.onlyPicked" : "left.onlyWhy", said) : wait ? t("left.lookingWhy") : sub;
  }
  // Nothing can be cleaned: nothing was found, or an app has to be quit first.
  function barren() {
    const held = model.waiting(items);
    if (partial()) return [t("temp.search"), going()];
    return held.length ? [t("sum.quit"), t("sum.quitWhy", { app: appOf(held[0]), size: size(held.reduce((sum, i) => sum + model.takes(i), 0)) })] : [t("sum.nothing"), t("sum.nothingWhy")];
  }
  // The rest of this list is on its way: the temporary folders are still being
  // gone through. It stops for a clean-up, and starts over after that.
  const partial = () => Boolean(store.state.result?.partial && !store.state.result.stale);
  const coming = () => (partial() || !store.state.result) && store.state.scan?.status === "running";
  // Said of what was found last time (then), or where nothing was yet. With an error nothing goes on by itself.
  const going = (then) => { const { status } = store.state.scan || {}; return t(status === "error" ? "temp.stopped" : status !== "running" ? "temp.paused" : then ? "temp.again" : "temp.looking"); };
  const elapsed = () => spent(store.state.scan?.startedAt);
  // In a narrow window a longer word takes one more line, and the list would move. So
  // on the Mac there is room for the longest from the start.
  const when = (words, since = "") => h("span", { class: "when" + (partial() && coming() ? " coming" : ""), data: { ago: since, room: store.state.platform === "darwin" ? t("sum.more") : "" } }, words);
  const again = () => items.some(model.pending); // what was found in them last time is there meanwhile
  // The last list stands there while a new one is on its way.
  function renewing() {
    const { result, scan: p } = store.state;
    if (partial()) return "";
    return result.stale || p.status === "running" ? t("scan.refresh") + (p.total && p.phase !== "records" ? " · " + p.done + " / " + p.total : "") : "";
  }
  let homes = [], placed = ""; // the projects that hold some, and which these were
  const apart = () => !items.length || ui.by !== "project";
  const outline = () => {
    if (!here()) return "";
    return (rest.state?.review?.length ? `${rest.state.id}:${rest.state.review.length}` : "") +
      (apart() ? "" : JSON.stringify(units().map((u) => [u.id, u.gone, u.error, u.rested, u.days, u.since, u.signs])));
  };
  function drawLeft() {
    if (list.isConnected && placed !== outline() && store.state.run?.status !== "running") glide(el, list, relist);
    more?.draw();
    refresh();
  }
  // The rows are made anew. Whoever is on one of them with the keyboard stays there.
  function relist() {
    const on = document.activeElement, row = on !== search && list.contains(on) && on.closest("[data-row]"), at = el.scrollTop;
    const n = row ? [...row.querySelectorAll("button, input")].indexOf(on) : -1, of = () => [...list.querySelectorAll("[data-row]")], nth = row ? of().indexOf(row) : -1;
    lists();
    el.scrollTop = at;
    if (n < 0 || on.isConnected) return;
    // One that is gone for good leaves the keyboard with the next.
    const now = of(), same = now.find((r) => r.dataset.row === row.dataset.row), keys = (same || now[Math.min(nth, now.length - 1)])?.querySelectorAll("button, input");
    (keys?.[n] || keys?.[0])?.focus({ preventScroll: true });
  }

  let idle = null; // what it says when nothing can be cleaned
  let live = null, moved = { step: "", at: 0 };
  function summary() {
    const { scan: s, run, result } = store.state;
    live = null; bar = null; idle = null;
    top.className = "summary";
    if (run?.status !== "running") bin.hush(); // however it ended
    if (run?.status === "running") {
      const title = h("p", { class: "label" }), number = h("strong"), unit = h("span"), count = h("span", { class: "wrap" }), now = h("span", { class: "path" }), fill = h("i");
      top.classList.add("working");
      top.replaceChildren(h("div", { class: "lead" }, title, h("p", { class: "figure" }, number, unit), h("p", { class: "sub" }, count, now)),
        face = h("div", { class: "face busy" }, mark(56)), h("div", { class: "progress", role: "progressbar", "aria-label": t("run.title") }, fill));
      live = () => {
        const r = store.state.run, now = model.totals(items, chosen, idx), rows = order(r), split = rows.length > 0 && rows.length !== r.total;
        follow(r);
        // What goes to the Trash is in the backend's number too, and is not freed. Where it
        // does not say how much of it that is, only the places are counted until the end.
        vague ||= model.inTrashYet(r) === null;
        const mixed = vague && (rows.length ? rows : items).some(model.toTrash), only = !vague && rows.length > 0 && rows.every(model.toTrash);
        const binned = vague ? 0 : r.trashBytes, bytes = only ? binned : r.bytes - binned;
        title.textContent = t(only ? "run.binning" : "run.title");
        if (mixed) {
          countFigure(number, unit, 0, { from: 0 }); // stops one that is still counting
          number.textContent = `${r.done} / ${r.total}`;
          unit.textContent = t(split ? "run.places" : "run.things", { n: r.total });
        } else if (!bytes && !now.chosen && now.unknown.length) untold(number, unit);
        else { number.parentElement.classList.remove("words"); countFigure(number, unit, bytes); }
        count.textContent = mixed ? t("later.figure") : [t(split ? "run.pieces" : "run.progress", { done: r.done, total: r.total }), only ? t("run.trashedAll") : binned > 0 && t("his.alsoBinned", { size: size(binned) })].filter(Boolean).join(" · ");
        now.textContent = r.current ? tilde(r.current) : "";
        fill.style.width = (r.total ? (r.done / r.total) * 100 : 0) + "%";
        wear(face, before(r) * (1 - (r.total ? r.done / r.total : 0)));
      };
      live();
      return;
    }
    if (!result && s?.status === "running") {
      top.classList.add("scanning");
      board ||= scanBoard();
      // What stands here once it is over has its place already, so the list stays where it is.
      top.replaceChildren(spare(), ...board.top, h("p", { class: "facts", "aria-hidden": "true" }, space(), h("span", {}, t("sum.found", { size: size(88.8e9) })), when(t("sum.scanned", { ago: ago(new Date().toISOString()) }))));
      live = () => {
        const p = store.state.scan;
        // Looking through folders never pauses for long. When it does, the system
        // is waiting for an answer, and its question may be behind another window.
        const step = `${p.startedAt} ${p.phase || ""} ${p.found} ${p.current}`;
        if (step !== moved.step) moved = { step, at: p.current || p.found ? Date.now() : Math.min(Date.now(), Date.parse(p.startedAt) || Date.now()) };
        const asking = inApp && store.state.platform === "darwin" && !p.total && Date.now() - moved.at > 3000;
        // Reading the agents' records comes before any size, so it moves the words
        // and not the bar.
        board.update(p.phase === "records" ? { ...p, done: 0, total: 0 } : p, {
          asking,
          note: asking ? "" : p.total ? t(p.phase === "records" ? "scan.records" : "scan.measured", { done: p.done, total: p.total }) : p.found ? t("scan.found", { n: p.found }) : t("scan.note"),
          now: asking ? t("scan.asking") : /^([/\\]|[A-Za-z]:)/.test(p.current) ? tilde(p.current) : "",
        });
      };
      live();
      return;
    }
    if (run && run.runId !== store.dismissed && (run.status === "done" || run.status === "error")) {
      // Left alone because it had changed is no failure. run.skipped also counts
      // what the plan never took in, so the items themselves are counted.
      const along = (run.items || []).filter(model.movedAlong), stayed = (run.items || []).filter((i) => !along.includes(i));
      const failures = stayed.filter((i) => i.error && !i.skipped), skips = stayed.filter((i) => i.skipped);
      const nothing = !run.success, passed = nothing && !failures.length && skips.length > 0, cleaned = (run.items || []).filter((i) => !i.error);
      // What went to the Trash is not freed yet, and is said apart. What Undo has put back
      // since is not there any more.
      const trash = model.trashed(run), binned = trash.reduce((n, i) => n + (i.bytes || 0), 0), onlyTrash = trash.length > 0 && cleaned.every((i) => i.trashPath || i.kind === "branch");
      const summary = (store.state.history || []).find((r) => r.runId === run.runId), returned = new Set(summary?.undoneIds || []);
      const back = Math.min(binned, model.putBack(summary)), there = binned - back, undone = back > 0 && !there;
      const noted = (run.items || []).filter((i) => !i.error && !returned.has(i.id) && !(undone && i.trashPath) && treeNote(i));
      const onlyBranches = cleaned.length > 0 && cleaned.every((i) => i.kind === "branch"), reinstall = cleaned.some((i) => i.kind === "dependency");
      // What could not be said before.
      const freed = cleaned.filter((i) => toolIn(i) === "uv").map((i) => h("span", {}, i.bytes > 0 ? cleaned.length > 1 && t("later.freed", { name: toolName("uv"), size: size(i.bytes) }) : t("later.none", { name: toolName("uv") })));
      // npm keeps the copies of npx inside its own folder, so a path alone says little.
      const where = (i) => h("span", { class: "path", title: i.path }, [toolIn(i) && toolName(toolIn(i)), tilde(i.path)].filter(Boolean).join(" · "));
      top.classList.add("finished");
      face = h("div", { class: "face" + (nothing ? "" : " happy") }, mark(56));
      top.replaceChildren();
      add(top, [h("div", { class: "lead" },
        !nothing && h("p", { class: "label good" }, onlyBranches ? "" : t(onlyTrash ? (undone ? "his.undone" : "run.trashed") : usage()?.projectSearch ? "run.freed" : "run.done")),
        nothing ? h("p", { class: "headline" }, failures.length ? t("run.failedCount", { n: failures.length }) : passed ? t("run.skippedAll", { n: skips.length }) : t("run.failedAll")) : onlyBranches ? h("p", { class: "headline" }, t("run.branches", { n: run.success })) : figure(onlyTrash ? there || binned : model.freed(run)),
        h("p", { class: "sub" }, run.status === "error" ? reason(run.error || "").join(" ") || t("run.stopped") : nothing || onlyBranches || (onlyTrash && undone) ? "" : t(store.queue?.runId === run.runId && store.queue.ids.length !== run.total ? "run.doneAt" : "run.doneSub", { n: run.success }), trash.length > 0 && !undone && h("span", {}, onlyTrash ? t("run.trashedAll") : t("run.trashedAlso", { size: size(there) })), back > 0 && !(onlyTrash && undone) && h("span", {}, t("his.back", { size: size(back) })), !nothing && !onlyBranches && freed,
          usage()?.projectSearch && !nothing && !onlyBranches && !run.bytes && h("span",{},t("his.noDrop")),
          usage()?.projectSearch && run.runId && button(t("his.compare"), () => { store.reviewRun = run.runId; location.hash = "history"; }, { kind: "more review-items" }), !nothing && !onlyBranches && room(run), reinstall && h("span", {}, t("run.reinstall")))),
      h("div", { class: "actions" }, button(t("act.done"), () => { store.dismissed = run.runId; draw(); }, { kind: "ink" }), face),
      failures.length > 0 && h("div", { class: "failures" }, !nothing && h("h3", {}, t("run.failedCount", { n: failures.length })),
        h("ul", { class: "paths" }, failures.map((f) => h("li", { class: f.stagingPath && "tall" }, where(f), h("span", { class: "why", title: f.stagingPath && f.error }, reason(f.error).join(" ")), f.stagingPath && left(f, f.stagingPath))))),
      skips.length > 0 && h("div", { class: "skips" }, !passed && h("h3", {}, t("run.skipped", { n: skips.length })), h("p", { class: "say" }, t("run.skippedWhy")),
        h("ul", { class: "paths" }, skips.map((i) => h("li", {}, where(i), h("span", { class: "why" }, reason(i.error).join(" ")))))),
      back > 0 && there > 0 && noted.some((i) => i.trashPath) && h("p", { class: "why" }, t("run.checkLocks")),
      noted.length > 0 && h("div", { class: "skips" }, h("h3", {}, t("run.notes", { n: noted.length })),
        h("ul", { class: "paths" }, noted.map((i) => h("li", { class: "tall" }, where(i), h("span", { class: "why names" }, treeNote(i)))))),
      // They are in the Trash, and in what is said to have gone there.
      along.length > 0 && !undone && h("div", { class: "skips" }, h("h3", {}, t("run.along", { n: along.length })),
        h("ul", { class: "paths" }, along.map((i) => h("li", {}, where(i), h("span", { class: "why" }, reason(model.ownError(i)).join(" ")))))),
      ]);
      return;
    }
    if (s?.status === "error" || !result) {
      top.classList.add("first");
      const failed = s?.status === "error";
      top.replaceChildren(h("div", { class: "face" }, mark(56)), h("p", { class: "headline" }, t(failed ? "scan.failed" : "scan.first")),
        h("p", { class: "sub" }, failed ? reason(s.error || "").join(" ") : t("scan.note")), button(t(failed ? "act.retry" : "act.scan"), rescan, { kind: "ink" }));
      return;
    }
    const cleanable = items.filter((i) => !model.reportOnly(i));
    if (!cleanable.length || model.waiting(items).length) {
      top.classList.add("first");
      const [head, sub] = barren().map((words, n) => h("p", { class: n ? "sub" : "headline" }, words));
      if (here()) idle = { head, sub };
      // With a newer backend on the Mac there is more to see below, and that is as
      // old as the scan. Branches take no room, but they can be cleaned.
      const age = usage() && h("p", { class: "path whole" });
      top.replaceChildren(h("div", { class: "face nap" }, mark(56)), head, sub, ...(age ? [age] : []), ...(here() ? [hint] : []), button(t("act.rescan"), rescan));
      if (!age) return;
      live = () => {
        const n = twigs().length, [first, why] = barren();
        head.textContent = n ? t("sum.twigs", { n }) : first;
        sub.textContent = n && !model.waiting(items).length ? t("sheet.branchesWhy") : why;
        age.textContent = renewing() || (coming() ? elapsed() : "") || t("sum.scanned", { ago: ago(result.scannedAt || s?.finishedAt) });
      };
      live();
      return;
    }
    const label = h("p", { class: "label" }), number = h("strong"), unit = h("span"), why = h("p", { class: "sub" }), rest = mac() && h("p", { class: "sub" });
    bar = spaceBar();
    const { disk, disks, trend } = store.state, tight = model.strain(disk?.strain);
    const facts = h("p", { class: "facts" }, space(), h("span", {}, t(usage()?.projectSearch ? "sum.total" : "sum.found", { size: size(inventory().all) })), here() && hint, trend?.added >= 50e6 && h("button", { type: "button", class: "more", onclick: () => { location.hash = "history"; } }, t("grow.short", { n: trend.days, size: size(trend.added) })), when(partial() ? t(!coming() ? "sum.paused" : again() ? "sum.recheck" : "sum.more") : t("sum.scanned", { ago: ago(result.scannedAt || s?.finishedAt) }), result.scannedAt || s?.finishedAt));
    top.replaceChildren(spare(), h("div", { class: "lead" }, label, h("p", { class: "figure" }, number, unit), why, rest), facts, wear(h("div", { class: "face" }, mark(56)), tight), bar.el);
    live = () => {
      const now = model.totals(items, chosen, idx), bin = binned(), bytes = now.chosen + weight(bin);
      const pristine = asFound() && (!here() || asUsual());
      const extended = usage()?.projectSearch;
      const cachePicked = usage() && items.some((i) => (i.kind === "tool-cache" || (extended && model.kindOf(i)==="agent")) && chosen.has(i.id));
      const quiet = pristine && now.count + bin.length === 0;
      label.textContent = quiet ? t("sum.recentOnly") : t(!pristine || cachePicked ? "sum.picked" : "sum.ready");
      const { classList } = number.parentElement;
      if (!bytes && now.unknown.length) untold(number, unit);
      else {
        const was = classList.contains("words");
        classList.remove("words");
        countFigure(number, unit, bytes, was ? { from: 0, ms: 220 } : handoff === undefined ? { ms: 220 } : { from: handoff, ms: 650 });
      }
      handoff = undefined;
      figured = bytes;
      // Why the projects are left to the user, where a newer backend on the Mac says so.
      const unread = usage() && pristine ? listing(model.unread({ warnings: result.warnings, items }).map((id) => agentName(id))) : "";
      why.textContent = quiet ? t(cleanable.every(model.tree) ? "sum.byHandTrees" : !usage() ? "sum.recentOnlyWhy" : cleanable.every((i) => ["cache", "agent"].includes(model.kindOf(i)) || model.whole(i)) ? "sum.byHand" : unread ? "sum.unread" : cleanable.some((i) => i.noRecord) ? "sum.recordsWhy" : "sum.recentOnlyWhy", { names: unread }) : bin.length ? [now.sure > 0 && t("sum.rebuilt", { n: now.sure }), t("sum.toBin", { n: bin.length })].filter(Boolean).join(" · ") : now.chosen && now.unknown.length ? t("later.picked", { n: now.count, names: names(now.unknown) }) : [pristine && !cachePicked ? now.sure > 0 && t("sum.why", { n: now.sure }) : t(cachePicked && !now.unknown.length ? "sum.cachePicked" : "sum.whyPicked", { n: now.count }), unread && t("sum.unreadElse", { names: unread })].filter(Boolean).join(" · ");
      // Most of it can be what was left in temporary folders, and that is in no project.
      const temps = quiet ? 0 : items.reduce((n, i) => n + (model.temp(i) && !model.pending(i) && (model.included(i, chosen, idx) || chosen.has(i.id)) && !model.binnedWith(i, chosen, idx) ? idx.own.get(i.id) : 0), 0);
      const temporary = temps > 0 && !now.unknown.length && t("sum.temp", { n: now.count, size: size(temps) });
      if (temporary) why.textContent = temporary;
      if (extended) {
        const notes = [];
        if (!quiet && now.count) {
          label.textContent = t("sum.estimate");
          if (cachePicked) notes.push(t("sheet.cost"));
          if (pristine && !now.unknown.length && items.some(i => i.noRecord && chosen.has(i.id))) why.textContent = t("sum.old",{n:now.count});
          else if (cachePicked && !now.unknown.length) why.textContent = t("sum.shared",{n:now.count});
        }
        if (quiet && !unread && cleanable.some((i) => i.noRecord)) why.textContent = t("sum.noRecent");
        if (quiet && !unread && items.length && !items.some(model.selectable) && !branches.length) why.textContent = t("sum.protectedOnly");
        if (temporary) why.textContent = temporary;
        if (unread && !quiet && !why.textContent.includes(unread)) notes.push(t("sum.unreadElse", { names: unread }));
        for (const [reason, key] of [["只核对了最近", "sum.limit"], ["数据库格式无法识别", "sum.schema"], ["项目活动读取不完整", "sum.incomplete"]]) {
          const agents = (result.warnings || []).filter((w) => w.includes(reason)).map((w) => agentName(w.split(" ")[0]));
          if (agents.length) notes.push(t(key, { names: listing([...new Set(agents)]) }));
        }
        // If an activity source failed, avoid attributing a lack of
        // selections to recent use when the project was actually idle.
        if (quiet && !unread && notes.length && cleanable.some(model.selectable)) why.textContent = "";
        why.textContent = [why.textContent, ...notes].filter(Boolean).join(" · ");
      }
      if (quiet && coming()) { label.textContent = t("sum.more"); why.textContent = t("temp.looking"); }
      else if (!bytes && now.held && !now.trash && !now.unknown.length) label.textContent = t("sum.recheck"); // the number is not there yet
      why.textContent = [renewing() || why.textContent, ...notNow(now)].filter(Boolean).join(" · ");
      if (rest) rest.textContent = stillThere({ free: now.free, trash: now.more });
      bar.update();
    };
    live();
  }

  // What is picked and not in the number: it is still being checked, or only goes to the Trash.
  const notNow = ({ held, trash }) => [held > 0 && t("temp.waiting", { size: size(held) }), trash > 0 && t("temp.toTrash", { size: size(trash) })].filter(Boolean);
  // Ticked as the scan left it.
  const asFound = () => !store.overrides.has(model.NONE) && items.every((i) => !model.selectable(i) || chosen.has(i.id) === model.byDefault(i));

  // Only the Mac looks for who made a folder, and an older list has not asked yet.
  const unsure = (item) => store.state.platform === "darwin" && !model.temp(item) && !store.state.result.stale && ["dependency", "build", "test-output"].includes(item.kind) && !model.maker(item);

  // Where all of these can only go to the Trash, that stands by the name.
  const binBadge = (of) => of.every(model.toTrash) && h("em", { title: t(of.every(model.tree) ? "tree.trashWhy" : "temp.trashWhy") }, t("temp.trash"));

  function itemRow(item, name = itemName(item)) {
    const covered = () => model.included(item, chosen, idx), can = model.selectable(item);
    const temp = model.temp(item), all = model.whole(item), dir = temp && dirName(item.project.root, idx.alike);
    // Many of these have the same name, so it says which folder, how much, and what happens to it.
    const call = all ? t("whole.select", { dir, size: said({ bytes: model.takes(item), status: item.size.status }) }) : temp ? t("temp.selectRow", { dir, name, size: said({ bytes: model.takes(item), status: item.size.status }), way: t(model.toTrash(item) ? "temp.toBin" : "temp.forGood") }) : model.toTrash(item) ? t("tree.select", { name, size: size(model.takes(item)) }) : t("list.selectItem", { name });
    const box = h("input", { type: "checkbox", class: "box", "aria-label": call, onchange: () => pick([item.id], box.checked) });
    const note = h("span", { class: "cover" });
    const kind = model.kindOf(item), shared = ["cache", "agent"].includes(kind); // in no project, so its whole path is given
    const where = all ? holding(item) || tilde(item.path) : temp ? [item.path === `${item.project.root}/${name}` || item.path === item.project.root ? tilde(item.path) : item.path.slice(item.project.root.length + 1), model.pieces(item) > 1 && t("temp.pieces", { n: model.pieces(item) })].filter(Boolean).join(" · ") : item.kind === "worktree"
      ? (item.branch && item.branch !== "HEAD" ? t("list.branch", { name: item.branch }) : t("list.detached"))
      : model.builtFor(item) ? t(model.orphaned(item) ? "xcode.was" : "xcode.at", { path: tilde(model.builtFor(item)) }) : tilde(!shared && item.project.root && model.within(item.project.root, item.path) && ui.by === "project" ? item.path.slice(item.project.root.length + 1) : item.path);
    // Which folder to run it in, unless that is the project the row stands under.
    const root = ui.by === "project" ? item.project.root : "", at = item.restoreDir || root;
    const restore = item.restoreCommand && (at === root ? t("list.restore", { cmd: item.restoreCommand }) : t("list.restoreIn", { cmd: item.restoreCommand, dir: root && model.within(root, at) ? at.slice(root.length + 1) : tilde(at) }));
    const about = item.tool === "brew" && usage()?.projectSearch
      ? t(model.direct(item) ? "tool.brewDownloads" : "tool.brewReadOnly")
      : item.tool === "bun" && usage()?.projectSearch ? t(item.bunLinked ? "tool.bunLinked" : "tool.bunLocal")
      : item.tool ? toolNote(item.tool) : cacheNote(item);
    const busyTool = item.toolBusy && !item.protected && h("span", { class: "why" },
      t(item.tool === "brew" ? "tool.brewBusy" : model.direct(item) || item.tool === "uv" ? "tool.inUse" : "tool.busy"));
    const temporary = model.blob(item) && h("span", { class: "why" }, can ? t("blob.care", { app: appOf(item) }) : blobWhy(item));
    const source = can && model.downloads(item) && model.unpacked(items), both = source && h("span", { class: "why" }, t("cargo.both"));
    const manual = store.state.settings?.manualTools;
    const optedOut = manual?.includes(item.tool);
    const remember = can && usage()?.projectSearch && manual && kind === "cache" && (item.defaultSelected || optedOut) &&
      h("button", {type:"button",class:"more",onclick:async () => {
        try { await send("settings", {manualTool:{tool:item.tool,manual:!optedOut}}); } catch { return; }
        for (const row of items) if (row.tool === item.tool) store.overrides.delete(row.id);
        draw();
      }}, t(optedOut ? "tool.restore" : "tool.manual"));
    const guard = () => send("protect", { action: "add", path: item.path }).then(() => toast(t("protected.added")), () => {});
    const el = h("div", { class: "item" + (can ? "" : " still off"), data: { row: item.id }, oncontextmenu: other(item, can && guard), onclick: (e) => { if (!can || e.target.closest("button, input") || box.disabled || !ticks(e)) return; box.click(); } },
      can ? box : h("span", { class: "box none", "aria-hidden": "true" }), h("i", { class: "dot", vars: { "--k": known(kind) ? `var(--k-${kind})` : "var(--ink-3)" }, title: t("kind." + kind) }),
      h("div", { class: "what" }, h("span", { class: "name" }, name, kind !== "agent" && !temp && made(item), item.merged === "yes" && h("em", {}, t("list.merged", { into: item.mergedInto })), model.orphaned(item) && h("em", {}, t("xcode.gone")), can && binBadge([item])), h("span", { class: "path" + (all ? " whole" : ""), title: item.path }, where === name ? t("kind." + kind) : where, restore && h("span", { class: "restore", title: item.restoreDir }, ` · ${restore}`), unsure(item) && ` · ${t("made.unsure")}`), note, all && caution(item), can && model.tree(item) && (model.toTrash(item) || item.unpushed > 0) && h("span", { class: "say names" }, model.toTrash(item) ? treeMoves(item) : t("tree.kept", { n: item.unpushed })), model.unlocks(item) && h("span", { class: "say", title: item.lockReason }, t("state.left")), item.noRecord && ui.by !== "project" && h("span", { class: "path" }, t(usage()?.projectSearch ? item.defaultSelected ? "list.idle" : "list.unseen" : "list.noRecord")), item.restore === "none" && !model.tree(item) && h("span", { class: "why" }, item.notice ? reason(item.notice).join(" ") : t("list.noRestore")), !model.unsized(item) && size(item.size.bytes) !== size(model.estimate(item)) && h("span", { class: "path shared" }, t("list.estimate", { content: size(item.size.bytes) })), about && h("span", { class: kind === "agent" || /^(npx|uv|brew|cargo|gradle|playwright)/.test(item.tool) ? "say" : "why" }, about), can && /^cargo-/.test(item.tool) && h("span", { class: "why" }, t("tool.note.go-mod")), both, temporary, busyTool, remember, !can && !temporary && item.protected && !(about && item.protected.startsWith("仅显示")) && h("span", { class: "why names" }, model.tree(item) ? treeWhy(item) : reason(item.protected).join(" · "))),
      !model.pending(item) && h("div", { class: "tools" }, // the backend has no such item before that is over
        h("button", { type: "button", class: "tool", title: seeWord(), "aria-label": seeWord(), onclick: () => see(item.id) }, icon("open", 15)),
        can && h("button", { type: "button", class: "tool", title: t("act.protect"), "aria-label": t("act.protect"), onclick: guard }, icon("shield", 15))),
      h("span", { class: "age" }, ago(item.lastActivity)),
      taken({ bytes: model.takes(item), status: item.size.status }));
    places.set(item.id, { ...places.get(item.id), row: el });
    return { el, item, update: () => {
      if (isGone(item)) return bin.fold(el);
      if (!can) return;
      el.classList.toggle("missed", missed.has(item.id));
      const inside = covered(), along = model.along(item, chosen, idx);
      box.checked = chosen.has(item.id) || inside;
      box.disabled = inside || store.state.run?.status === "running";
      note.textContent = inside ? t(model.binnedWith(item, chosen, idx) ? "tree.along" : "list.included") : along ? t("whole.along") : "";
      if (both) both.hidden = chosen.has(source.id) || isGone(source);
      el.classList.toggle("off", !box.checked && !along);
    } };
  }
  // What the whole of a temporary folder has in it, and what of that someone may want to
  // keep. The caches with rows of their own are not in it.
  const holding = (item) => {
    const all = model.contents(item).map(({ kind, bytes }) => `${t("whole." + kind)} ${size(bytes)}`), besides = items.some((i) => model.temp(i) && !model.whole(i) && i.project.root === item.project.root);
    return all.length > 0 && t(besides ? "whole.besides" : "whole.in", { list: listing(all) });
  };
  const caution = (item) => {
    const all = model.holds([item]), [own, usual] = wholeNotice(item), care = sentences(all.length > 0 && t("whole.care", { list: listing(all.map((what) => t("whole." + what))) }), own);
    return [care && h("span", { class: "why" }, care), usual && h("span", { class: "say" }, usual)];
  };

  // Caches every project shares. They are not an agent's leftovers, so they
  // have their own card, below, and are never picked for the user.
  function cacheCard(caches) {
    const builds = caches.filter((i) => i.tool === "xcode-derived"), alone = caches.filter((i) => builds.length < 2 || !builds.includes(i));
    const group = { key: "cache", name: t("cache.title"), items: caches, sub: t(!caches.some(model.selectable) ? "cache.subStill" : builds.length ? "cache.subBuilds" : "cache.sub"),
      // One row for each project would push everything else out of sight.
      rows: () => model.sortGroups([...alone.map((i) => ({ items: [i] })), ...(builds.length > 1 ? [{ items: builds }] : [])], ui.sort, idx).map(({ items }) => (items.length > 1
        ? bundle("caches xcode", { lead: team([]), title: toolName("xcode-derived"), sub: t("list.items", { n: items.length }), items, note: t("xcode.why") }) : itemRow(items[0], fullName(items[0])))) };
    model.sortGroups([group], ui.sort, idx);
    return groupCard([group], "caches");
  }

  // What agents have left of themselves: old copies of the program, and caches
  // the app makes again. Nothing here is part of the card that is only for looking.
  function ownCard(own) {
    const free = own.some(model.selectable), agents = model.sortGroups(model.groupBy(own, "agent"), ui.sort, idx);
    // A box takes only what can go, so what it leaves behind is said next to it.
    const left = (items) => { const n = items.filter((i) => !model.selectable(i)).length; return n > 0 && t(n === items.length ? "own.none" : "own.some", { n }); };
    const group = { key: "own", name: t("own.title"), badge: free && t("own.can"), items: own, sub: free ? [t("own.sub"), left(own)].filter(Boolean).join(" · ") : t("own.subStill"), lead: outdated(), rows: () => agents.map(({ key, items }) => {
      const old = items.filter((i) => i.kind === "agent-version"), caches = items.length - old.length;
      return bundle(`own ${key}`, { lead: team([key]), title: agentName(key), sub: [old.length > 0 && t("own.versions", { n: old.length }), caches > 0 && t("own.caches", { n: caches }), left(items)].filter(Boolean).join(" · "), items: [...old, ...items.filter((i) => !old.includes(i))], note: old.length > 0 && t("own.kept") });
    }) };
    model.sortGroups([group], ui.sort, idx);
    return groupCard([group], "own");
  }

  // Test caches in the system's temporary place, by the folder they are in. They are
  // the most there is to clean, so they stand first, however the rest is grouped. Often
  // nobody knows who made them. Then neither the words nor the mark of the card say so.
  function tempCard(temps) {
    const dirs = model.folders(temps, ui.sort, idx), old = temps.some(model.pending);
    // "Can be made again" is only said of what was checked file by file.
    const words = () => {
      if (old) return [going(true), coming() && elapsed()].filter(Boolean).join(" · ");
      const there = temps.filter((i) => !isGone(i)), left = there.filter((i) => !model.whole(i)), can = left.filter(model.together).length, bin = left.filter(model.byHand).length, held = left.length - can - bin;
      // How much more there is to pick, folder by folder.
      const all = there.filter((i) => model.whole(i) && model.selectable(i)), open = all.filter((i) => !chosen.has(i.id)), more = open.length > 0 ? t("whole.more", { size: saidOf(open) }) : !left.length && all.length > 0 && t("whole.all", { n: all.length });
      if (!left.length) return more || "";
      if (can === left.length) return [t("temp.sub", { n: dirs.filter((d) => d.items.some((i) => left.includes(i))).length }), more].filter(Boolean).join(t("temp.and"));
      if (bin === left.length && !more) return t("temp.trashOnly");
      return [can > 0 && t("temp.can", { n: can }), bin > 0 && t("temp.bin", { n: bin }), bin > 0 && !can && t("temp.open"), held > 0 && t("temp.held", { n: held }), more].filter(Boolean).join(t("temp.and"));
    };
    const about = sentences(temps.some(model.together) && t("temp.note"), temps.some((i) => model.byHand(i) && !model.whole(i)) && t("temp.noteBin"), temps.some((i) => model.byHand(i) && model.whole(i)) && t("whole.note")), whose = model.owners(temps);
    const note = about && { el: h("div", { class: "item still hint" }, h("p", { class: "say" }, about)), update() {} };
    const group = { key: "temp", name: t("temp.title"), items: temps, sub: words, live: true, label: (free) => t("temp.selectAll", { n: free.length, size: saidOf(free) }), lead: whose.length ? team(whose) : common(), rows: () => [...(note ? [note] : []), ...paged("temp", dirs, (d) => {
      const parts = new Map(); // what is in it, the largest first, and each of a kind once
      for (const i of [...d.items].sort((a, b) => model.takes(b) - model.takes(a))) parts.set(shortName(i), (parts.get(shortName(i)) || 0) + (model.merged(i) && parts.has(shortName(i)) ? 0 : 1)); // a cache can have two rows: what was checked, and the rest
      // With nothing else in it, it says what the folder is full of.
      const all = d.items.find(model.whole), full = all && d.items.length === 1 && model.contents(all);
      if (full?.length) { parts.clear(); for (const { kind } of full) parts.set(t("whole." + kind), 1); }
      const said = [...parts].slice(0, 3).map(([name, n]) => (n > 1 ? `${name} × ${n}` : name));
      const base = d.key.slice(0, d.key.lastIndexOf("/")) || "/", what = [listing(said) + (parts.size > said.length ? t("temp.others", { n: parts.size }) : ""), ago(new Date(d.newest).toISOString()), tilde(base)];
      // Its box leaves out what only goes to the Trash. So the line says how that is ticked, and how many are.
      const hand = d.items.filter(model.byHand), alone = !d.items.some(model.together), line = h("span", { class: "path", title: d.key });
      return bundle(`temp ${d.key}`, { lead: team(d.agents), title: d.name, tag: d.items.some(model.selectable) && binBadge(d.items), items: d.items, name: (i) => itemName(i, d.name), sub: line,
        label: (free) => t("temp.selectIn", { dir: dirName(d.key, idx.alike), n: free.length, size: saidOf(free) }), tell: () => {
          const n = hand.filter((i) => !isGone(i) && chosen.has(i.id)).length, now = [all && chosen.has(all.id) ? t("whole.on") : all && alone && model.selectable(all) ? t("whole.open") : n > 0 ? t(alone ? "temp.byHand" : "temp.alsoByHand", { n }) : alone && hand.length > 0 && t("temp.open"), ...what].filter(Boolean).join(" · ");
          if (line.textContent !== now) line.textContent = now;
        } });
    }, "temp.moreDirs")] };
    model.sortGroups([group], ui.sort, idx);
    return groupCard([group], "temp");
  }
  // Their place, from the first scan on and before anything is known of them. Nothing
  // says how far it is, so the time goes on, and that is all there is to see of it.
  function tempPlace() {
    // One line, as they will have, with the time where it is never cut off.
    const note = h("span", { class: "path" });
    const say = () => {
      const words = [going(), partial() && coming() && items.some(model.selectable) && t("temp.rest")].filter(Boolean).join(" · "), now = [coming() && elapsed(), words].filter(Boolean).join(" · ");
      if (note.textContent !== now) { note.textContent = now; note.title = words; }
    };
    say();
    tellComing.push(say);
    return h("section", { class: "card soon", data: { row: "temp" } }, h("div", { class: "group" + (coming() ? " waiting" : "") }, h("div", { class: "group-row" }, h("span", { class: "box ghost", "aria-hidden": "true" }),
      h("div", { class: "group-head" }, h("span", { class: "team none", "aria-hidden": "true" }, icon("search", 18)), h("span", { class: "what" }, h("span", { class: "name" }, t("temp.title")), note), h("span", { class: "meter", "aria-hidden": "true" }), h("span", { class: "picked" }), h("span", { class: "num", "aria-hidden": "true" }, coming() ? "…" : ""), h("span", { class: "chevron-gap" })))));
  }

  // A project can have dozens of worktrees. What can go at once comes first, then what only
  // goes to the Trash, and what has to stay last. Each lot says how many and how much.
  const MANY = 4;
  const inFull = (of) => said({ bytes: of.reduce((n, i) => n + model.takes(i), 0), status: model.measured(of.map((i) => i.size)) });
  const treeRows = (trees) => model.trees(trees).flatMap(([lot, of]) => {
    const words = h("p", { class: "say" }), rows = of.map((i) => itemRow(i)), el = h("div", { class: "item still hint" }, words);
    return [{ el, update() {
      const left = of.filter((i) => !isGone(i));
      if (!left.length) return bin.fold(el);
      const now = t(`tree.${lot}Head`, { n: left.length, size: inFull(left) });
      if (words.textContent !== now) words.textContent = now;
    } }, ...rows];
  });
  // One line for all of them where a project has other things too. Its box takes what can go at once.
  function treeBundle(key, trees) {
    const lots = new Map(model.trees(trees)), can = trees.filter(model.selectable), hand = lots.get("trash") || [], line = h("span", { class: "path whole" });
    return bundle(`trees ${key}`, { lead: team([]), title: t("tree.title"), items: can, of: trees, rows: () => treeRows(trees), sub: line, amount: inFull, label: (free) => t("tree.selectAll", { n: free.length, size: inFull(free) }), tell: () => {
      const on = hand.filter((i) => !isGone(i) && chosen.has(i.id)).length;
      const now = [...[...lots].map(([lot, of]) => [lot, of.filter((i) => !isGone(i)).length]).filter(([, n]) => n).map(([lot, n]) => t("tree." + lot, { n })), on > 0 && t("temp.alsoByHand", { n: on })].filter(Boolean).join(" · ");
      if (line.textContent !== now) line.textContent = now;
    } });
  }

  // Ticked, half ticked or not, going by the rows it stands for. lot is what
  // agents left behind there.
  function settle(box, free, lot) {
    const on = free.filter((i) => chosen.has(i.id) || model.included(i, chosen, idx)).length + (lot?.on() || 0), of = free.length + (lot?.free() || 0);
    box.checked = on > 0 && on === of;
    box.indeterminate = on > 0 && on < of;
    box.disabled = store.state.run?.status === "running" || !(lot && !lot.open() ? free.length : of);
    if (lot) box.title = of ? "" : lot.why();
    return on;
  }
  const sum = (of) => ({ bytes: of.reduce((n, i) => n + model.takes(i, idx.own.get(i.id)), 0), status: model.measured(of.map((i) => ({ bytes: i.size.bytes, status: i.size.status }))) });
  const saidOf = (of) => said(sum(of));

  // What a box for several is for: what it ticks (free), and those of its rows that cannot
  // go now. Taken out with it, they stay out once they can. Ticked, they are as found.
  const pickAll = (free, rows, on) => pick([...free, ...rows.filter((i) => !model.tickable(i))].map((i) => i.id), on);

  // A line inside a card that stands for several of its rows, and opens to show them.
  // label: what its box is called. tell: what of its line changes with the ticks.
  // rows: what it opens to, if that is more than a row for each. amount: how much they take.
  // of: all it stands for, if those that cannot go are not among its items.
  function bundle(key, { lead, title, tag, sub, items: all, note, name, label, tell, rows: inside = () => all.map((i) => itemRow(i, name?.(i))), amount: much = saidOf, of = all }) {
    const free = all.filter(model.together), amount = h("span", { class: "num" }), built = [];
    const box = free.length > 0 && h("input", { type: "checkbox", class: "box", "aria-label": label?.(free) || t("list.selectGroup", { name: title }), onchange: () => pickAll(free, of, box.checked) });
    const el = folded(key, { row: true, lead, title: tag ? [title, tag] : title, sub: sub instanceof Node ? sub : h("span", { class: "path whole" }, sub), side: amount, box: box || h("span", { class: "box none", "aria-hidden": "true" }) }, () => {
      built.push(...inside());
      for (const row of built) row.update();
      return [note && h("div", { class: "item still hint" }, h("p", { class: "say" }, note)), ...built.map((row) => row.el)];
    });
    for (const i of all) places.set(i.id, { ...places.get(i.id), line: el.firstChild });
    return { el, update() {
      const left = all.filter((i) => !isGone(i));
      for (const row of built) row.update();
      if (!left.length) return bin.fold(el);
      amount.textContent = much(left);
      tell?.();
      if (box) settle(box, free.filter((i) => !isGone(i)));
    } };
  }

  // kept: what else is of the same group, but cannot go now. Only its worktrees show here.
  function groupCard(groups, key = "junk", kept = new Map()) {
    const max = Math.max(...groups.map((g) => g.bytes), 1);
    const card = h("section", { class: "card", data: { row: key } });
    for (const group of groups) {
      const title = group.sub ? group.name : ui.by === "agent" ? agentName(group.key) : ui.by === "kind" ? t("kind." + group.key) : group.name || t("group.none");
      const free = group.items.filter(model.together), hand = group.items.filter(model.byHand);
      const box = h("input", { type: "checkbox", class: "box", "aria-label": group.label?.(free) || t("list.selectGroup", { name: title }) });
      const lot = group.left && leftPart({ list: group.left, key: group.key, open: ui.open, eager: Boolean(ui.query) || !group.items.length, changed: () => refresh() });
      box.addEventListener("change", () => { lot?.mark(box.checked); pickAll(free, [...group.items, ...(kept.get(group.key) || [])], box.checked); });
      const open = ui.open.has(ui.by + group.key);
      const inner = h("div", { class: "items" });
      const shell = h("div", { class: "fold" }, inner);
      let built = null;
      const each = () => {
        const trees = [...group.items.filter(model.tree), ...(kept.get(group.key) || []).filter(model.tree)], others = group.items.filter((i) => !model.tree(i));
        if (trees.length < MANY) return [...group.items].sort((a, b) => model.toTrash(a) - model.toTrash(b)).map((i) => itemRow(i));
        return others.length ? [treeBundle(group.key, trees), ...others.map((i) => itemRow(i))] : treeRows(trees);
      };
      const build = () => {
        if (!built) { built = group.rows ? group.rows() : each(); add(inner, [lot?.el, built.map((r) => r.el), ui.by === "project" && group.path && here() && deepRow(group.path)]); }
        for (const r of built) r.update();
        lot?.update();
      };
      const meter = h("span", { class: "meter", vars: { "--w": Math.max(2, (group.bytes / max) * 100) + "%" }, "aria-hidden": "true" });
      const shares = (of) => { const sums = new Map(); for (const i of of) sums.set(model.kindOf(i), (sums.get(model.kindOf(i)) || 0) + model.takes(i, idx.own.get(i.id))); return sums; };
      const all = shares(group.items), bars = new Map();
      if (lot) all.set("left", lot.bytes);
      for (const k of [...model.KINDS, ...all.keys()].filter((k, n, a) => a.indexOf(k) === n && all.get(k) > 0)) {
        const part = h("i", { data: { kind: k }, vars: { "--k": known(k) ? `var(--k-${k})` : "var(--ink-3)", "--g": all.get(k) } });
        bars.set(k, part);
        meter.append(part);
      }
      const picked = h("span", { class: "picked" }), told = (of, bytes) => (group.sub ? saidOf(of) : size(bytes)), amount = h("span", { class: "num" }, told(group.items, group.bytes)), about = h("span", { class: "path" + (group.badge !== undefined ? " whole" : ""), title: group.path }), still = !group.sub && mac();
      for (const i of group.items) places.set(i.id, { ...places.get(i.id), group: meter });
      // An agent that left a worktree here worked here too, session or not.
      const agents = [...new Set(group.items.flatMap((i) => [...(i.project.agents || []), i.agent]).concat(group.agents || []).filter(Boolean))].sort();
      const worked = ui.by === "project" && group.key && agents.length > 0 && t("list.workedHere", { agents: listing(agents.map(agentName)) });
      const lead = group.lead ? group.lead : group.sub ? common() : ui.by === "kind" ? h("span", { class: "team", "aria-hidden": "true" }, h("span", { class: "dot big", vars: { "--k": `var(--k-${group.key}, var(--ink-3))` } })) : team(ui.by === "agent" ? [group.key] : agents);
      const head = h("button", { type: "button", class: "group-head", "aria-expanded": String(open), onclick: () => {
        const now = head.getAttribute("aria-expanded") !== "true";
        if (now) { build(); ui.open.add(ui.by + group.key); } else ui.open.delete(ui.by + group.key);
        head.setAttribute("aria-expanded", String(now));
        wrap.classList.toggle("open", now);
        inner.inert = !now;
      } }, lead, h("span", { class: "what" }, h("span", { class: "name" }, title, group.badge && h("em", {}, group.badge), ui.by === "project" && group.items.some((i) => model.active(i)) && h("em", { title: t("list.activeWhy") }, t("list.active"))), about),
        meter, picked, amount, icon("chevron", 16));
      let many = group.items.length;
      // How much of it could still be picked. It comes first, so what does not fit is the rest.
      const remains = () => { const { free, trash } = model.unpicked(group.items.filter((i) => !isGone(i)), chosen, idx); return (free || trash) && t(!trash ? "rest.free" : free ? "rest.also" : "rest.trash", { free: size(free), trash: size(trash) }); };
      const words = (n = many) => { many = n; const now = [n > 0 && t("list.items", { n }), still && remains(), lot?.count > 0 && t("left.also", { n: lot.count }), (typeof group.sub === "function" ? group.sub() : group.sub) || worked || (ui.by === "project" && group.items.length > 0 && group.items.every((i) => i.noRecord) && t(usage()?.projectSearch ? group.items.some(i=>i.defaultSelected) ? "list.idle" : "list.unseen" : "list.noRecord")) || (group.path && tilde(group.path))].filter(Boolean).join(" · "); if (about.textContent !== now) { about.textContent = now; if (group.live) about.title = now; } };
      words();
      if (group.live) tellComing.push(words);
      const wrap = h("div", { class: "group" + (open ? " open" : ""), data: { row: group.sub ? group.key : `${ui.by} ${group.key}` } }, h("div", { class: "group-row" }, free.length || lot ? box : h("span", { class: "box none", "aria-hidden": "true" }), head), shell);
      inner.inert = !open;
      if (open) build();
      rows.push({ el: wrap, key: group.key, update: () => {
        const left = gone.size ? group.items.filter((i) => !isGone(i)) : group.items;
        if (built) { for (const r of built) r.update(); lot?.update(); }
        if (!left.length && !lot) return bin.fold(wrap);
        const there = free.filter((i) => !isGone(i));
        if (left.length !== group.items.length) {
          const now = shares(left);
          if (lot) now.set("left", lot.bytes);
          const bytes = [...now.values()].reduce((a, b) => a + b, 0);
          words(left.length);
          amount.textContent = told(left, bytes);
          meter.style.setProperty("--w", Math.max(2, (bytes / max) * 100) + "%");
          for (const [k, part] of bars) { part.style.setProperty("--g", now.get(k) || 0); if (!now.get(k)) part.style.minWidth = 0; }
        }
        else if (group.live || still) words(left.length); // it also says what is not picked
        const on = settle(box, there, lot), more = hand.filter((i) => !isGone(i) && chosen.has(i.id)).length;
        picked.textContent = [on > 0 && `${on}/${there.length + (lot?.free() || 0)}`, more > 0 && `+${more}`].filter(Boolean).join(" ");
        picked.title = more ? t("temp.alsoByHand", { n: more }) : "";
      } });
      card.append(wrap);
    }
    return card;
  }

  // A project can hold far more than what agents left. This looks at all of it.
  const deepRow = (path) => h("div", { class: "item still tail" }, button(t("deep.here"), () => check(path).catch(() => {}), { kind: "quiet", iconName: "copy", title: t("deep.sub") }));

  // Branches take no space worth counting, so they stay out of every total.
  function branchCard(found) {
    const free = found.filter(model.branchFree), order = [...free, ...found.filter((b) => !free.includes(b))];
    const box = h("input", { type: "checkbox", class: "box", "aria-label": t("branch.all"), onchange: () => pickAll(free, found, box.checked) });
    const lines = order.map((b) => {
      const can = free.includes(b);
      const tick = can ? h("input", { type: "checkbox", class: "box", "aria-label": t("list.selectItem", { name: b.name }), onchange: () => pick([b.id], tick.checked) }) : h("span", { class: "box none", "aria-hidden": "true" });
      const row = h("div", { class: "item" + (can ? "" : " still"), data: { row: b.id }, onclick: (e) => { if (can && e.target !== tick && !tick.disabled && ticks(e)) tick.click(); } }, tick, team([b.agent]),
        h("div", { class: "what" }, h("span", { class: "name" }, b.name, can && h("em", {}, t("list.merged", { into: b.mergedInto }))), h("span", { class: "path", title: b.repo }, tilde(b.repo)),
          !can && h("span", { class: "path" }, b.merged === "yes" ? reason(b.protected).join(" · ") : t(b.merged === "no" ? "branch.unmerged" : "branch.unknown"))),
        h("span", { class: "age" }, ago(b.updatedAt)));
      if (can) places.set(b.id, { row });
      return { b, can, tick, row };
    });
    const card = quietCard("branches", "branch", t("branch.title"), t(free.length ? "branch.sub" : "branch.subNone", { n: found.length, m: free.length }), () => lines.map((l) => l.row), free.length ? box : null);
    rows.push({ update: () => {
      const locked = store.state.run?.status === "running", on = free.filter((b) => store.overrides.get(b.id)).length;
      for (const { b, can, tick, row } of lines) {
        if (gone.has(b.id)) { bin.fold(row); continue; }
        if (can) { tick.checked = Boolean(store.overrides.get(b.id)); tick.disabled = locked; row.classList.toggle("off", !tick.checked); row.classList.toggle("missed", missed.has(b.id)); }
      }
      box.checked = on > 0 && on === free.length;
      box.indeterminate = on > 0 && on < free.length;
      box.disabled = locked;
    } });
    return card;
  }

  // What the app means to clean by itself. Nothing goes that is not on this list.
  function pendingCard({ preview }) {
    const cancel = button(t("auto.cancel"), async () => { cancel.disabled = true; try { await send("auto-clean", { action: "cancel" }); toast(t("auto.cancelled")); } catch { cancel.disabled = false; } });
    return h("section", { class: "card pending", data: { row: "auto" } }, icon("clock", 18), h("div", { class: "what" }, h("span", { class: "name" }, t("auto.pending", { when: clock(preview.runAfter), n: preview.items.length, size: size(preview.bytes) })), h("span", { class: "path" }, t("auto.pendingSub"))),
      button(t("auto.show"), (e) => showList(t("auto.list", { n: preview.items.length }), preview.items, e.currentTarget), { kind: "quiet" }), cancel);
  }

  const keptRow = (i, why, act) => h("div", { class: "item still", oncontextmenu: other(i) }, h("div", { class: "what" }, h("span", { class: "name" }, i.tool || model.kindOf(i) === "agent" ? fullName(i) : i.project.name, h("em", {}, t("kind." + model.kindOf(i)))), h("span", { class: "path", title: i.path }, tilde(i.path)), h("span", { class: "why" }, why)), act, taken({ bytes: model.takes(i), status: i.size.status }));

  // A worktree with something to explain: how things are, and what can be done
  // about it. What the lock says was written by someone else and stays text.
  function strayRow(i) {
    const state = model.stray(i), fix = model.remedy(i), dir = fix && tilde(fix.dir), say = (...words) => h("p", { class: "say" }, words);
    const users = model.programs(i.holders).map((p) => p.name).filter(Boolean);
    const lines = {
      "missing-main": () => [say(t("state.missing-main"))],
      "registration-only": () => [say(sentences(t("state.registration-only"), fix && t("state.prune", { dir })))],
      locked: () => [say(sentences(t("state.locked"), !i.lockReason && t("state.lockNone"))), i.lockReason && say(t("state.lockReason"), h("bdi", {}, i.lockReason)),
        say(i.programState === "running" ? (users.length ? t("state.runningBy", { names: listing(users) }) : t("state.running")) : i.programState === "stopped" ? sentences(t("state.stopped"), fix && t("state.unlock", { dir })) : t("state.unknown"))],
    }[state]();
    const others = (i.protected || "").split("；").filter((p) => p && !/^(工作树已锁定|原位置找不到主仓库|只剩 Git 登记)/.test(p) && !(state === "missing-main" && p === "内部产物：Git 状态未知")).join("；"); // without its repository Git cannot say anything
    return h("div", { class: "item still tell", oncontextmenu: state !== "registration-only" && other(i) }, h("div", { class: "what" }, h("span", { class: "name" }, i.project.name, h("em", {}, t("kind.worktree"))), h("span", { class: "path whole", title: i.path }, tilde(i.path))),
      state !== "registration-only" && reveal(i), taken({ bytes: i.size.bytes, status: i.size.status }),
      h("div", { class: "words" }, others && h("p", { class: "why" }, reason(others).join(" · ")), lines, fix && command(fix.command, `copy ${i.id}`)));
  }

  // A line that opens to show what is in it. onfold: it was opened once more, or closed.
  function folded(key, { lead, title, sub, side, box, row, onfold }, rowsOf) {
    const open = ui.open.has(key);
    const inner = h("div", { class: "items" });
    let built = false;
    const build = () => { if (built) return onfold?.(true); built = true; add(inner, [rowsOf(inner)]); };
    const wrap = h("div", { class: "group" + (open ? " open" : ""), data: { ...(row && { row: key }) } });
    const head = h("button", { type: "button", class: "group-head quiet", "aria-expanded": String(open), data: { keep: key }, onclick: () => {
      const now = head.getAttribute("aria-expanded") !== "true";
      if (now) { build(); ui.open.add(key); } else { ui.open.delete(key); onfold?.(false); }
      head.setAttribute("aria-expanded", String(now));
      wrap.classList.toggle("open", now);
      inner.inert = !now;
    } }, lead, h("span", { class: "what" }, h("span", { class: "name" }, title), sub), side, icon("chevron", 16));
    inner.inert = !open;
    if (open) build();
    return add(wrap, [h("div", { class: "group-row" }, box, head), h("div", { class: "fold" }, inner)]);
  }

  // Rows the page only explains: nothing in them can be ticked.
  function quietCard(key, name, title, sub, rowsOf, box, more) {
    return h("section", { class: "card", data: { row: key } }, folded(key, {
      lead: h("span", { class: "team none", "aria-hidden": "true" }, icon(name, 18)), title,
      sub: typeof sub === "string" ? h("span", { class: "path" }, sub) : sub,
      box: box || h("span", { class: "box none", "aria-hidden": "true" }), ...more,
    }, rowsOf));
  }

  // Leads from how much a cache takes to the row where it can be ticked.
  function seekRow(item) {
    ui.query = search.value = ""; ui.kind = "";
    ui.open.add(ui.by + "own").add(`own ${item.agent}`);
    draw();
    const row = [...list.querySelectorAll("[data-row]")].find((r) => r.dataset.row === item.id);
    row?.scrollIntoView({ block: "center", behavior: calm() ? "auto" : "smooth" });
    row?.querySelector("input:not(:disabled), button")?.focus({ preventScroll: true });
  }
  // A newer backend on the Mac sums it up, and says more of it when asked.
  const keepsCard = (query = ui.query) => (usage() ? usageCard({ ui, query, folded, quietCard, said, reveal, seek: seekRow }) : null);

  // What agents keep for themselves. It is here to be seen: how much each of them
  // takes, what that is, and where. AJK never deletes any of it.
  function storeCard(all) {
    const bytes = all.reduce((sum, a) => sum + a.bytes, 0), how = { complete: "takes", partial: "least", unknown: "blank" }[model.measured(all)];
    return quietCard("records", "eye", [t("store.title"), h("em", {}, t("store.view"))], h("span", { class: "path whole" }, t("store.sub", { takes: t("store." + how, { size: size(bytes) }) })), () => all.map((a) => {
      const parts = a.kinds.map((k) => `${t("store." + k.kind)} ${said(k)}`).join(" · ");
      return folded(`records ${a.agent}`, { row: true, lead: team([a.agent]), title: agentName(a.agent), sub: h("span", { class: "path", title: parts }, parts), side: h("span", { class: "num" }, said(a)) }, () => a.rows.map((r) =>
        h("div", { class: "item still tell", oncontextmenu: other(r.item) }, h("div", { class: "what" }, h("span", { class: "name" }, t("store." + r.kind)), h("span", { class: "path", title: r.item.path }, r.files ? t("records.files", { n: r.files }) : tilde(r.item.path))), reveal(r.item), taken(r),
          h("div", { class: "words" }, h("p", { class: "say" }, storeNote(r.kind, r.files ? "" : r.item.notice))))));
    }));
  }

  const search = h("input", { type: "search", class: "field", id: "search", placeholder: t("list.search"), "aria-label": t("list.search"), autocomplete: "off", spellcheck: "false", oninput: () => { ui.query = search.value.trim(); draw(); } });
  search.value = ui.query;
  const tools = h("div", { class: "listbar" }, h("label", { class: "find" }, icon("search", 15), search),
    segmented([["project", t("group.project")], ["agent", t("group.agent")], ["kind", t("group.kind")]], ui.by, (v) => { ui.by = v; draw(); }, t("list.group")),
    segmented([["size", t("sort.size")], ["idle", t("sort.idle")]], ui.sort, (v) => { ui.sort = v; draw(); }, t("list.sort")));

  // Right under the projects, for whoever misses one of theirs.
  function missing() {
    const personal = store.state.settings?.personalFolders, more = personal && !personal.enabled && personal.skipped > 0;
    const look = more && button(t("find.look"), () => { look.disabled = true; send("settings", { personalFolders: true }).then(() => toast(t("find.added")), () => { look.disabled = false; }); });
    const folder = button(t("find.add"), async () => {
      if (!inApp) { addEventListener("hashchange", () => document.getElementById("add-root")?.focus(), { once: true }); location.hash = "settings"; return; }
      const { path } = await shell("folder").catch(() => ({}));
      if (path) send("roots", { action: "add", path }).then(() => toast(t("find.added")), () => {});
    });
    return h("section", { class: "missing", data: { row: "missing" } }, h("div", { class: "what" }, h("span", { class: "name" }, t("find.title")), h("span", { class: "hint" }, more ? t("find.personal", { n: personal.skipped }) : t("find.sub"))), h("div", { class: "actions" }, look, folder));
  }

  function lists() {
    rows = []; homes = []; tellComing = [];
    placed = outline();
    places = new Map();
    const scanning = !store.state.result && store.state.scan?.status === "running";
    list.classList.toggle("scanning", scanning);
    list.classList.toggle("roomy", mac()); // only there a project says how much of it is left
    tools.inert = scanning || store.state.run?.status === "running";
    if (scanning) {
      // What comes between them afterwards has its place already.
      const later = missing();
      later.inert = true;
      later.style.visibility = "hidden";
      list.replaceChildren(tools, ...(store.state.platform === "darwin" ? [tempPlace()] : []), board.projects, later, ...board.shared);
      return;
    }
    whole = here() ? deepCard() : null;
    // They are of no kind, but what is ticked stays in sight.
    const alone = Boolean(ui.kind);
    more = here() && store.state.result && (!alone || picked().length) ? leftCard({ open: ui.open, query: ui.query, apart: alone || apart(), retry, changed: refresh }) : null;
    const review = more && !alone && reviewCard(quietCard, ui.query);
    const temps = items.filter((i) => model.temp(i) && model.matches(i, ui.query) && (!ui.kind || model.kindOf(i) === ui.kind));
    const temporary = temps.length ? tempCard(temps) : partial() && !again() && !ui.query && (!ui.kind || ui.kind === "test") ? tempPlace() : null;
    const only = ui.kind ? [] : inInventory(store.state.result?.inventory, ui.query), occupied = only.length ? inventoryCard(only, { folded, quietCard }) : null;
    const sessionsOnly = !items.length && usage()?.projectSearch && usage().sessionFiles > 0;
    if (!store.state.result || (!items.length && !branches.length && !sessionsOnly)) { list.replaceChildren(...[temporary, more?.el, review, store.state.result && missing(), occupied, keepsCard(""), whole?.el].filter(Boolean)); return; }
    const shown = items.filter((i) => !model.temp(i) && model.matches(i, ui.query) && (!ui.kind || model.kindOf(i) === ui.kind));
    const open = shown.filter(model.selectable);
    // Only the Mac can say which program it is, and close it.
    const used = store.state.platform === "darwin" ? shown.filter(model.inUse) : [];
    const caches = shown.filter((i) => i.kind === "tool-cache" && (model.selectable(i) || model.reportOnly(i) || model.direct(i)) && !used.includes(i));
    // One that cannot go yet stays with the others of its agent, and says why.
    const own = shown.filter((i) => model.kindOf(i) === "agent" && !used.includes(i));
    // A worktree AJK only explains is no less there than one it could clean.
    const held = shown.filter((i) => (i.kind === "worktree" ? i.protected || model.reportOnly(i) : i.protected && (!model.reportOnly(i) || ["dependency", "build", "test-output"].includes(i.kind))) && ![used, own, caches].some((of) => of.includes(i)));
    const reports = shown.filter((i) => i.kind === "agent-file"), records = shown.filter((i) => model.kindOf(i) === "session");
    // An older list only has sessions and logs, one by one.
    const keeps = ui.kind ? null : keepsCard(), kept = usage() ? [] : items.some((i) => model.kindOf(i) === "storage") ? model.stores(items, shown) : null;
    const parts = [], auto = store.state.settings?.autoClean;
    const twigsShown = ui.kind ? [] : branches.filter((b) => model.matches(b, ui.query));
    if (auto?.enabled && auto.preview && store.state.run?.status !== "running") parts.push(pendingCard(auto));
    if (items.length || sessionsOnly) { for (const seg of tools.querySelectorAll(".seg")) seg.hidden = Boolean(sessionsOnly); parts.push(tools); }
    const junk = open.filter((i) => !["cache", "agent"].includes(model.kindOf(i)));
    const groups = model.groupBy(junk, ui.by), found = more ? matching(ui.query) : [];
    if (more && !alone && !apart()) homes = model.join(groups, found, items).filter((g) => g.left);
    if (temporary) parts.push(temporary);
    if (groups.length) parts.push(groupCard(model.sortGroups(groups, ui.sort, idx), "junk", new Map(model.groupBy(model.ordered(shown.filter((i) => !model.selectable(i)), ui.sort), ui.by).map((g) => [g.key, g.items]))));
    if (more) parts.push(more.el);
    if (review) parts.push(review);
    parts.push(missing());
    if (caches.length) parts.push(cacheCard(caches));
    if (own.length) parts.push(ownCard(own));
    if (!review && !open.length && !temporary && !occupied && !found.length && !caches.length && !own.length && !used.length && !held.length && !reports.length && !keeps && !(kept || records).length && !twigsShown.length) parts.push(h("section", { class: "card empty" }, h("p", {}, t("list.none")), button(t("list.clearFilter"), () => { ui.query = search.value = ""; ui.kind = ""; draw(); })));
    if (twigsShown.length) parts.push(branchCard(twigsShown));
    const free = used.reduce((sum, i) => sum + (model.included(i, new Set(used.map((u) => u.id)), idx) ? 0 : model.estimate(i)), 0);
    if (used.length) parts.push(quietCard("used", "power", t("held.title"), t(!free && used.some(model.unsized) ? "held.subLater" : "held.sub", { n: used.length, size: size(free) }), () => used.sort((a, b) => model.estimate(b) - model.estimate(a)).map((i) => keptRow(i, heldBy(i.holders), button(t("held.stop"), (e) => confirmStop(i, e.currentTarget))))));
    if (held.length) parts.push(quietCard("held", "shield", t("prot.title"), t("prot.sub", { n: held.length }), () => held.sort((a, b) => Boolean(model.stray(b)) - Boolean(model.stray(a)) || model.takes(b) - model.takes(a)).map((i) => (model.stray(i) ? strayRow(i) : keptRow(i, model.tree(i) ? treeWhy(i) : reason(i.protected).join(" · "))))));
    if (occupied) parts.push(occupied);
    if (keeps) parts.push(keeps);
    if (kept?.length) parts.push(storeCard(kept));
    if (!kept && records.length) parts.push(quietCard("records", "eye", t("records.title"), t("records.sub", { size: size(records.reduce((sum, i) => sum + model.estimate(i), 0)) }), () => model.records(records).map((r) =>
      h("div", { class: "item still" }, h("span", { class: "box none", "aria-hidden": "true" }), team([r.agent]), h("div", { class: "what" }, h("span", { class: "name" }, agentName(r.agent)), h("span", { class: "path" }, t("records.files", { n: r.files }))), h("span", { class: "num" }, size(r.bytes))))));
    if (reports.length) parts.push(quietCard("report", "eye", t("report.title"), t("report.sub", { n: reports.length }), () => reports.map((i) =>
      h("div", { class: "item still", oncontextmenu: other(i) }, h("div", { class: "what" }, h("span", { class: "name" }, i.path.split(/[\\/]/).pop(), by(i.agent)), h("span", { class: "path", title: i.path }, tilde(i.path))), h("span", { class: "age" }, ago(i.lastActivity)), h("span", { class: "num" }, size(model.estimate(i)))))));
    if (whole) parts.push(whole.el);
    for (const row of rows) row.update(); // ticked before they show, so only a click draws a tick
    // The search box is never taken off the page while someone types: that would
    // lose the caret, and break up a word still being put together (pinyin).
    const at = tools.parentNode === list ? parts.indexOf(tools) : -1;
    if (at < 0) return list.replaceChildren(...parts);
    for (const node of [...list.childNodes]) if (node !== tools) node.remove();
    tools.before(...parts.slice(0, at));
    tools.after(...parts.slice(at + 1));
  }

  const label = h("span", { class: "dock-label" }), amount = h("strong", { class: "num" }), later = h("span", { class: "dock-more" });
  const go = button(t("bar.clean"), (e) => confirmClean(() => {
    const on = items.filter((i) => chosen.has(i.id) && !model.included(i, chosen, idx));
    return { scanId: store.state.result?.scanId, ids: on.filter((i) => !model.pending(i)).map((i) => i.id), waiting: on.filter(model.pending), branches: twigs().map((b) => b.id) };
  }, e.currentTarget), { kind: "ink" });
  const reset = button(t("bar.reset"), () => { restore(); store.overrides.clear(); chosen = model.selection(items, store.overrides); refresh(); }, { kind: "quiet" });
  const none = button(t("bar.clear"), () => { choose(picked(), false); more?.draw(); model.selectNone(store.overrides, store.known); chosen = model.selection(items, store.overrides); refresh(); }, { kind: "quiet" });
  const toBin = button(t("deep.toBinAsk"), (e) => confirmLeft(e.currentTarget), { kind: "ink" });
  dock.append(h("div", { class: "dock-in" }, label, amount, later, h("div", { class: "dock-acts" }, reset, none, go)));

  function refresh() {
    for (const row of rows) row.update();
    live?.();
    const ready = Boolean(store.state.result) && (items.some(model.selectable) || branches.some(model.branchFree)) && store.state.run?.status !== "running";
    if (here()) tellLeft();
    // What goes to the recycle bin has its own button: the rest is deleted.
    const bin = binned();
    toBin.disabled = !settled();
    toBin.title = toBin.disabled ? t("left.looking") : "";
    toBin.firstChild.textContent = t("left.toBin", { size: size(weight(bin)) });
    if (!bin.length) toBin.remove(); else if (!toBin.isConnected) go.before(toBin);
    dock.hidden = !ready && !bin.length;
    go.hidden = !ready;
    if (dock.hidden) return;
    const now = model.totals(items, chosen, idx), extra = twigs().length;
    label.textContent = [now.count + bin.length && t("bar.picked", { n: now.count + bin.length }), extra && t("branch.picked", { n: extra })].filter(Boolean).join(" · ") || t("bar.none");
    // With nothing picked the amount goes at once: "nothing" next to a number would be wrong.
    countTo(amount, now.count + bin.length ? now.chosen + weight(bin) : 0, (v) => { amount.textContent = v ? size(v) : ""; }, { ms: 220, from: now.count + bin.length ? undefined : 0 });
    later.textContent = [now.unknown.length > 0 && (now.chosen || bin.length ? t("later.also", { names: names(now.unknown) }) : t("later.only")), ...notNow(now)].filter(Boolean).join(" · ");
    go.disabled = now.count + extra === 0; // what is picked is checked again first, however old the list is
    none.disabled = now.count + extra + bin.length === 0;
    reset.disabled = !extra && (!settled() || asUsual()) && asFound();
  }

  // Where an item is shown: its row, or else the bar of the group it is in.
  const spot = (id) => { const at = places.get(id); return [at?.row, at?.line, at?.group].find((e) => e?.isConnected && e.offsetParent && !e.closest("[inert]"))?.getBoundingClientRect(); };
  // What was confirmed on this page, in the order it goes. A run from elsewhere has none.
  const order = (run) => (store.queue?.runId === run.runId ? store.queue.rows : []);
  // Which row of the page that was, where the backend names it. A row that goes another
  // way than what it did is not the one.
  function rowOf(done) {
    const of = (id) => items.find((i) => i.id === id) || branches.find((b) => b.id === id), row = of(done.rowId);
    return of(done.id) || (row && (!done.deleteMode || (done.deleteMode === "trash") === model.toTrash(row)) ? row : undefined);
  }
  // Whose turn it is. The backend only names an item once it is over. With more of the
  // same row to come it is most likely still at that. They go in the order that was
  // confirmed, save for some that it may take first. A run that was not confirmed on
  // this page has no order to go by.
  function turn(run) {
    const rows = order(run), last = rows.length && run.recent?.length && rowOf(run.recent.at(-1));
    const id = [last, model.rowAt(rows, run.done), ...rows].find((row) => row && !over.has(row.id))?.id;
    const item = items.find((i) => i.id === id);
    return { from: spot(id), face, kind: item && model.kindOf(item) };
  }

  // Plays what the last answer says was cleaned, once each, and says that it is
  // still at the next one.
  function follow(run) {
    let n = 0, news = false;
    for (const done of run.recent || []) {
      if (done.seq <= played) continue;
      played = done.seq;
      // A row that stands for several is over once all of them are, and gone only if all
      // of them were heard of and went. Until then it stays, and says how much it had.
      const item = rowOf(done), sum = item && (tally.get(item.id) || { over: 0, went: 0 });
      if (item) {
        tally.set(item.id, sum);
        if (++sum.over >= model.pieces(order(run).find((row) => row.id === item.id) || item)) over.add(item.id);
      }
      if (done.skipped) continue; // it stays, and nothing went wrong
      if (done.error) { if (item) { missed.add(item.id); news = true; } continue; }
      const from = item || model.rowAt(order(run), done.seq - 1);
      bin.drop({ from: spot(from?.id), face, kind: model.kindOf(from || done), bytes: done.bytes }, n++ * 70);
      if (item && ++sum.went === model.pieces(item)) gone.add(item.id);
      news = true;
    }
    if (news) for (const row of rows) row.update();
    if (run.done < run.total && !store.offline) bin.crumble(turn(run), OFTEN);
  }

  const draw = () => glide(el, list, redraw);
  // A newer list comes while someone is further down: what they look at stays
  // where it is on the screen, whatever came in above it.
  function anchor() {
    // A card and a line in it can go by the same name, so each is counted.
    const marks = () => { const met = {}; return [...list.querySelectorAll("[data-row]")].filter((r) => r.offsetParent && !r.closest("[inert]")).map((r) => [`${r.dataset.row} ${(met[r.dataset.row] = (met[r.dataset.row] || 0) + 1)}`, r.getBoundingClientRect().top]); };
    const line = el.getBoundingClientRect().top, seen = marks().filter(([, top]) => top >= line);
    return () => {
      const now = new Map(marks()), same = seen.find(([name]) => now.has(name));
      if (same) el.scrollTop += now.get(same[0]) - same[1];
    };
  }
  function redraw() {
    const renewed = Boolean(seen?.result && store.state.result) && store.state.result.scanId !== store.scanId, back = renewed && el.scrollTop > 0 && anchor();
    read();
    const at = el.scrollTop, on = list.contains(document.activeElement) && document.activeElement.dataset.keep;
    const run = store.state.run, cleaning = run?.status === "running";
    if (cleaning && run.runId !== ran) {
      ran = run.runId; played = 0; gone = new Set(); missed = new Set(); over = new Set(); tally = new Map(); vague = false;
      bin.hush();
      top.style.minHeight = top.offsetHeight + "px"; // the list below stays where it is
      el.scrollTo({ top: 0, behavior: "smooth" });
    }
    if (!cleaning) { gone = new Set(); missed = new Set(); }
    if (!cleaning && (!run || run.runId === store.dismissed || store.state.scan?.status === "running")) top.style.minHeight = "";
    const finished = board && store.state.result;
    if (finished) {
      handoff = board.total;
      board = null;
      for (const [node, name] of [[list, "settle"], [el, "settling"]]) { node.classList.add(name); setTimeout(() => node.classList.remove(name), 700); }
    }
    if (store.state.scan?.status !== "running") board = null;
    if (renewed && parted) handoff = figured; // the rest came in, and the number goes on from where it was
    parted = Boolean(store.state.result?.partial);
    summary();
    ask.draw();
    if ((here() || renewed) && !on) relist(); else lists();
    drawLeft();
    if (on) [...list.querySelectorAll("[data-keep]")].find((b) => b.dataset.keep === on)?.focus({ preventScroll: true });
    el.classList.toggle("locked", store.state.run?.status === "running");
    refresh();
    if (!cleaning) el.scrollTop = at;
    if (back && !cleaning) back();
    seen = store.state;
  }

  el.addEventListener("scroll", () => { ui.scroll = el.scrollTop; }, { passive: true });
  return {
    el,
    update(change) { if (change.deep) whole?.draw(); else if (change.left) drawLeft(); else if (change.progress) { live?.(); for (const say of tellComing) say(); } else if (store.state !== seen) draw(); seek(); },
    shown() { redraw(); el.scrollTop = ui.scroll; if (here()) look(); seek(); },
    left() { ask.left(); pause(); bin.hush(); },
    hidden() { bin.hush(); },
    find() { search.focus(); search.select(); },
  };
}
