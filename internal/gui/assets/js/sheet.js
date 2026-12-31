import { active, blob, branchFree, direct, downloads, estimate, holds, kindOf, lasting, later, namesakes, temp, toTrash, tree, unsized, takes, unlocks, unpacked, whole } from "./model.js";
import { h, add, button, icon, mark } from "./dom.js";
import { t, appOf, fullName, listing, reason, reopens, sentences, toolName, treeHolds, treeWhy, wholeNotice } from "./i18n.js";
import { dirName, size, tilde } from "./format.js";
import { store, send, load, hold, explain } from "./store.js";
import { api } from "./api.js";
import { appear, fade, grow } from "./motion.js";

// The one place a clean-up starts. It always shows the result of a fresh
// check, and only that exact plan can be confirmed. The list may be from an
// earlier day: pick says what is ticked in it now. What was ticked when the
// button was pressed is all there is to clean. A newer list can take from it,
// and never adds to it. waiting: what is ticked, and still being looked at again.
// The backend cannot clean that yet, and the sheet says so.
export function confirmClean(pick, from) {
  const first = pick(), found = () => [store.state.result?.items || [], store.state.result?.branches || []], [things, twigs] = found();
  const asked = [...first.ids, ...(first.waiting || []).map((i) => i.id)];
  if (!asked.length && !first.branches.length) return;
  const wanted = [...things.filter((i) => asked.includes(i.id)), ...twigs.filter((b) => first.branches.includes(b.id)).map((b) => ({ id: b.id, kind: "branch", branch: b.name, path: b.repo, size: { bytes: 0 } }))];
  // With no plan yet for a whole folder, what goes along with it is added up here.
  const entire = (item, all) => { const bytes = all.reduce((n, i) => n + (temp(i) && !whole(i) && i.project.root === item.project.root && !asked.includes(i.id) ? estimate(i) : 0), estimate(item)); return { ...item, size: { ...item.size, freeable: bytes } }; };
  // What is left of it in the list there is now, and why the rest is not.
  function rest() {
    const now = pick(), ids = now.ids.filter((id) => asked.includes(id)), wait = (now.waiting || []).filter((i) => asked.includes(i.id)).map((i) => (whole(i) ? entire(i, found()[0]) : i)), branches = now.branches.filter((id) => first.branches.includes(id)), [items, others] = found();
    const why = ({ id, kind }) => { const it = (kind === "branch" ? others : items).find((x) => x.id === id); return !it ? "已经不在了" : it.protected || (kind === "branch" && !branchFree(it) ? "未确认合并" : "扫描后有改动"); };
    return { scanId: now.scanId, ids, branches, wait, lost: wanted.filter((i) => !ids.includes(i.id) && !branches.includes(i.id) && !wait.some((w) => w.id === i.id)).map((i) => ({ ...i, toolBusy: false, reason: undefined, protected: why(i) })) };
  }
  alike = namesakes(things);
  let gone = false, waiting = false;
  const stop = new AbortController(), release = hold();
  const { title, body, foot, close, dialog } = sheet(async () => {
    gone = true;
    stop.abort();
    // A check takes a moment to stop, and no scan can start before it has.
    while (waiting && (await api("progress").catch(() => null))?.check) await new Promise((next) => setTimeout(next, 250));
    release();
  }, from);

  const check = async (note, again) => {
    const { scanId, ids, branches, wait, lost } = rest();
    if (!ids.length && !branches.length) return none(lost, wait);
    const cut = store.state.scan?.status === "running" && Boolean(store.state.result?.partial || wait.length); // this ends the scan before it is whole
    const fill = h("i"), count = h("span", { class: "num" }), bar = h("div", { class: "measure", vars: { visibility: "hidden" } }, h("div", { class: "progress" }, fill), count);
    title.textContent = t("sheet.checking", { n: ids.length + branches.length });
    const sources = (store.state.result?.items || []).some((i) => i.tool === "cargo-registry-src" && ids.includes(i.id));
    body.replaceChildren(h("div", { class: "checking busy" }, mark(40), h("p", {}, note || t("sheet.checkingSub")), sources && h("p", {}, t("sheet.checkingCargo")), bar));
    const cancel = button(t("act.cancel"), close);
    foot.replaceChildren(cancel);
    cancel.focus();
    waiting = true;
    try {
      const answer = send("plan", { scanId, ids, ...(branches.length && { branches }) }, { quiet: true, signal: stop.signal });
      watch(answer, ({ done, total }) => {
        if (gone || !total) return;
        bar.style.visibility = "";
        fill.style.width = (done / total) * 100 + "%";
        count.textContent = t("sheet.checked", { done, total }); // of items at first, then of the packages in them: no word for either
      });
      const plan = await answer;
      waiting = false;
      // What has changed or cannot go starts over: ticked only if the user ticks it again.
      for (const item of [...(plan.changed || []), ...(plan.protected || [])]) store.overrides.delete(item.id);
      if (!gone) load();
      if (!gone) { grow(dialog, () => show(plan, lost, wait, cut), body); foot.firstElementChild.focus(); } // Cancel: Return must not start a deletion by accident.
    } catch (error) {
      if (gone) return;
      waiting = false;
      // The list was replaced between the last look and the click.
      const expired = error.code === "scan_expired";
      if (expired && !again) { await load(); if (!gone && pick().scanId) return check(note || t("sheet.renewed"), true); }
      if (gone) return;
      if (expired) { for (const i of wanted) if (!lasting(i)) store.overrides.delete(i.id); load(); }
      title.textContent = t("err.http");
      body.replaceChildren(h("p", { class: "note bad" }, icon("warn"), h("span", {}, expired ? t("sheet.moved") : explain(error))));
      foot.replaceChildren(button(t("act.close"), close), ...(expired ? [] : [button(t("act.retry"), () => check(), { kind: "ink" })]));
      foot.firstElementChild.focus();
    }
  };

  // Nothing of it can go. There is nothing to ask the backend for either.
  function none(dropped, wait = []) {
    const only = wait.length > 0 && !dropped.length;
    title.textContent = only ? awaited() : t("sheet.empty");
    body.replaceChildren();
    add(body, [waitList(wait, { only }), busyList(dropped), droppedList(dropped.filter((i) => !i.toolBusy))]);
    foot.replaceChildren(button(t("act.close"), close));
    foot.firstElementChild.focus();
  }

  const show = (plan, lost, wait, cut) => {
    const dropped = [...lost, ...(plan.changed || []), ...(plan.protected || [])], twigs = plan.branches || [], items = plan.items || [];
    if (!items.length && !twigs.length) return none(dropped, wait);
    // How much these free is only known once they are done. No sum speaks for them.
    const open = items.filter(later), names = listing(open.map((i) => toolName(i.tool))), n = items.length + twigs.length;
    // What goes to the Trash still takes its room there. The title and the button only promise the rest.
    const trash = items.filter(toTrash), freed = trash.length ? plan.permanentBytes : plan.plannedBytes, onlyTrash = trash.length > 0 && trash.length === n;
    title.textContent = !items.length ? t("sheet.branchTitle", { n }) : t(onlyTrash && trash.every(whole) ? "whole.title" : onlyTrash && trash.every(tree) ? "tree.sheetTitle" : onlyTrash ? "sheet.titleTrash" : !freed && (open.length || trash.length) ? "sheet.titleLater" : open.length ? "sheet.titleAlso" : trash.length ? "sheet.titleNow" : "sheet.title", { n, size: size(freed), names });
    const worktrees = items.filter((i) => tree(i) && !toTrash(i)), trees = trash.filter(tree);
    const locked = worktrees.filter(unlocks).length, kept = worktrees.filter((i) => i.unpushed > 0).length;
    const treeBytes = worktrees.reduce((sum, i) => sum + estimate(i), 0);
    const caches = items.filter((i) => i.kind === "tool-cache" && !direct(i)), cargo = items.filter((i) => direct(i) && i.tool?.startsWith("cargo-")), xcode = items.filter((i) => direct(i) && i.tool === "xcode-derived");
    // Sources that were ticked too go along, or have just been found unfit.
    const alone = cargo.some(downloads) && unpacked(store.state.result?.items || []) && !unpacked([...items, ...dropped]);
    const total = (of) => of.reduce((sum, i) => sum + estimate(i), 0), cacheBytes = total(caches);
    const brew = items.filter((i) => direct(i) && i.tool === "brew");
    const own = items.filter((i) => kindOf(i) === "agent"), temps = items.filter((i) => temp(i) && !toTrash(i)), apart = [...worktrees, ...caches, ...cargo, ...xcode, ...brew, ...own, ...temps];
    const others = items.filter((i) => !apart.includes(i) && !trash.includes(i));
    // Whole folders are said apart from the rest that goes to the Trash. What was checked in
    // them and does not go by itself goes along. The backend has that in their size here.
    const full = trash.filter(whole), loose = trash.filter((i) => !whole(i) && !tree(i)), roots = full.map((i) => i.project.root), inside = (store.state.result?.items || []).filter((i) => temp(i) && !whole(i) && roots.includes(i.project.root) && !items.some((x) => x.id === i.id));
    const care = holds(full), extra = [...new Set(full.map((i) => wholeNotice(i)[0]).filter(Boolean))];
    const rest = Math.max(0, plan.permanentBytes - total(apart));
    const way = (name, why, bytes, items, tone) => items.length > 0 && h("section", { class: "way " + tone },
      h("div", { class: "way-head" }, h("h3", {}, name), h("span", { class: "num" }, bytes)),
      Array.isArray(why) ? why.filter(Boolean).map((part) => h("p", {}, part)) : h("p", {}, why), preview(items));
    const busy = [...new Map(items.filter((i) => active(i)).map((i) => [i.project.root, i.project.name])).values()], bare = items.filter((i) => i.restore === "none" && !i.notice).length;
    // Items that are not dependencies bring their own reason.
    const notes = new Map();
    for (const i of items) if (i.restore === "none" && i.notice) notes.set(i.notice, (notes.get(i.notice) || 0) + 1);
    body.replaceChildren();
    add(body, [
      wait.length ? waitList(wait, { cut }) : cut && h("p", { class: "note" }, icon("clock"), h("span", {}, t("sheet.stop"))),
      busyList(dropped),
      caches.some((i) => i.bunLinked) && h("section", { class: "way care" }, h("h3", {}, toolName("bun")), h("p", {}, t("tool.bunLinked"))),
      (busy.length > 0 || bare > 0 || notes.size > 0) && h("section", { class: "way care" }, busy.length > 0 && h("h3", {}, t("sheet.active")), busy.length > 0 && h("p", {}, t("sheet.activeWhy", { names: listing(busy) })), bare > 0 && h("p", {}, t("sheet.noRestore", { n: bare })), [...notes].map(([why, n]) => h("p", {}, t("sheet.notice", { n, why: reason(why).join(" ") })))),
      way(t("sheet.worktree"), sentences(locked > 0 && t(locked === worktrees.length ? "sheet.unlockAll" : "sheet.unlock", { n: locked }), t("sheet.worktreeWhy"), kept > 0 && t("tree.sheetKept", { n: kept })), size(treeBytes), worktrees, "care"),
      way(t("sheet.temp"), t("sheet.tempWhy"), size(total(temps)), temps, ""),
      way(t("sheet.trash"), t("sheet.trashWhy"), size(total(loose)), loose, "care"),
      way(t("tree.sheet"), [t("tree.sheetWhy"), t("tree.sheetCare")], size(total(trees)), trees, "care"),
      way(t("whole.sheet"), [h("span", {}, sentences(t("whole.sheetWhy"), inside.length > 0 && t("whole.alongWhy", { n: inside.length, size: size(total(inside)) }))), care.length + extra.length > 0 && h("span", { class: "why" }, sentences(care.length > 0 && t("whole.care", { list: listing(care.map((what) => t("whole." + what))) }), ...extra))], size(total(full)), full, "care"),
      way(t("sheet.permanent"), t("sheet.permanentWhy"), size(rest), others, ""),
      way(t("sheet.own"), sentences(t("sheet.ownWhy"), own.some((i) => i.kind === "agent-version") && t("sheet.ownVersions"), own.some((i) => i.kind === "agent-cache" && !blob(i)) && t("sheet.ownCaches"), ...[["sheet.ownBlob", own.filter(blob)], ["sheet.ownReopen", own.filter((i) => blob(i) && reopens(i))]].map(([key, some]) => some.length > 0 && t(key, { app: listing([...new Set(some.map(appOf))]) }))), size(total(own)), own, ""),
      way(t("sheet.brew"), sentences(t("sheet.brewWhy"), brew[0]?.brewLinks && t(brew[0].brewLinks === 1 ? "sheet.brewLink" : "sheet.brewLinks", { n: brew[0].brewLinks })), size(total(brew)), brew, ""),
      way(t("sheet.cargo"), sentences(t("sheet.cargoWhy"), alone && t("cargo.both")), size(total(cargo)), cargo, ""),
      way(t("sheet.xcode"), t("sheet.xcodeWhy"), size(total(xcode)), xcode, ""),
      open.length === caches.length ? way(t("sheet.cachePart"), sentences(t("sheet.cacheOwn", { names }), t("sheet.cacheLater", { names })), t("later.known"), caches, "")
        : way(t("sheet.cache"), sentences(t("sheet.cacheWhy"), open.length > 0 && t("sheet.cacheLater", { names })), open.length ? t("later.sum", { size: size(cacheBytes), names }) : size(cacheBytes), caches, ""),
      twigs.length > 0 && h("section", { class: "way" }, h("div", { class: "way-head" }, h("h3", {}, t("sheet.branches"))), h("p", {}, t("sheet.branchesWhy")),
        h("ul", { class: "paths" }, twigs.map((b) => h("li", {}, h("span", { class: "path", title: b.name }, b.name), h("span", { class: "num" }, b.repo.split(/[\\/]/).pop()))))),
      droppedList(dropped.filter((i) => !i.toolBusy)),
    ]);
    for (const path of new Set(caches.flatMap(i => i.extraPaths || []))) {
      body.append(h("section", {class:"way"}, h("h3",{},t("sheet.also")),h("p",{class:"path whole"},tilde(path))));
    }
    const go = button(onlyTrash ? t("sheet.goTrash") : open.length || (trash.length && !freed) ? t("sheet.goLater", { n }) : items.length ? t("sheet.go", { size: size(freed) }) : t("sheet.branchGo", { n: twigs.length }), async () => {
      go.disabled = true;
      foot.querySelector(".foot-error")?.remove();
      try {
        await send("clean", { planId: plan.planId }, { quiet: true, ready: ({ run }) => { const rows = [...items.filter((i) => !whole(i)), ...twigs, ...full]; store.queue = run && { runId: run.runId, ids: rows.map((i) => i.id), rows }; } });
        close();
      }
      catch (error) { if (error.code === "plan_expired") check(t("sheet.expired")); else { go.disabled = false; foot.prepend(h("span", { class: "foot-error" }, explain(error))); } }
    }, { kind: "danger" });
    const cancel = button(t("act.cancel"), close);
    foot.replaceChildren(cancel, go);
    if (store.state.result?.usage?.projectSearch && (caches.length || brew.length || cargo.length || xcode.length || own.some(i => !blob(i)))) {
      foot.prepend(h("span", {class:"cache-cost"}, t("sheet.cost")));
    }
    // It appears where Cancel was a moment ago. A click already on its way must not hit it.
    go.style.pointerEvents = "none";
    setTimeout(() => { go.style.pointerEvents = ""; }, 400);
  };
  check();
}

// How far the check is, asked for until it answers. A quick one never says.
async function watch(answer, tell) {
  let on = true;
  const stop = () => { on = false; };
  answer.then(stop, stop);
  while (on) {
    await new Promise((next) => setTimeout(next, 250));
    if (!on) return;
    const now = await api("progress").catch(() => null);
    if (on && now?.check) tell(now.check);
  }
}

// from is the button it was asked for with: it comes out of there, and the
// keyboard goes back there.
export function sheet(onclose, from) {
  for (const old of document.querySelectorAll(".sheet.leaving, .veil")) old.remove();
  const body = h("div", { class: "sheet-body" }), foot = h("div", { class: "sheet-foot" }), title = h("h2", { id: "sheet-title" });
  const dialog = h("dialog", { class: "sheet", "aria-labelledby": "sheet-title" }, title, body, foot);
  document.body.append(dialog);
  const close = () => {
    if (!dialog.open) return;
    fade(dialog, () => dialog.close());
    if (from?.isConnected) from.focus({ preventScroll: true });
  };
  dialog.addEventListener("cancel", (e) => { e.preventDefault(); close(); });
  dialog.addEventListener("close", () => { onclose?.(); if (!dialog.classList.contains("leaving")) dialog.remove(); });
  dialog.addEventListener("click", (e) => { if (e.target === dialog) close(); });
  dialog.showModal();
  queueMicrotask(() => { if (dialog.open) appear(dialog, from); }); // by then it holds its first words, and has its size
  return { title, body, foot, close, dialog };
}

// A list to read, with nothing to confirm.
export function showList(name, items, from) {
  const { title, body, foot, close } = sheet(null, from);
  title.textContent = name;
  body.append(h("ul", { class: "paths" }, [...items].sort((a, b) => b.bytes - a.bytes).map((i) => h("li", {}, h("span", { class: "path", title: i.path }, tilde(i.path)), h("span", { class: "num" }, size(i.bytes))))));
  const done = button(t("act.close"), close);
  foot.append(done);
  done.focus();
}

const moves = (item) => tree(item) && toTrash(item) && !item.protected && !item.reason;
let alike = new Set(); // the temporary folders whose name alone does not tell which it is
function preview(items, side = (i) => h("span", { class: "num" }, later(i) ? t("later.takes", { size: size(takes(i)) }) : [unlocks(i) && t("sheet.unlockFirst"), size(estimate(i))].filter(Boolean).join(" · "))) {
  const sorted = [...items].sort((a, b) => takes(b) - takes(a));
  const list = h("ul", { class: "paths" });
  const limit = items.some(i => i.extraPaths?.length) ? items.length : 4;
  // All of a worktree goes, so what is only in there is told of each.
  const row = (i) => h("li", { class: moves(i) && "tell" }, h("span", { class: "path" + ((temp(i) && alike.has(i.project.root)) || tree(i) ? " whole" : ""), title: i.path }, i.kind === "branch" ? i.branch : temp(i) ? fullName(i, dirName(i.project.root, alike)) : kindOf(i) === "agent" ? fullName(i) : i.tool === "xcode-derived" ? i.path.split("/").pop() : tilde(i.path)), side(i), moves(i) && h("span", { class: "say" }, treeHolds(i)));
  add(list, sorted.slice(0, limit).map(row));
  if (sorted.length > limit) {
    const more = h("button", { type: "button", class: "more", onclick: () => grow(more.closest("dialog"), () => { more.parentElement.remove(); add(list, sorted.slice(4).map(row)); }) }, t("sheet.more", { n: sorted.length - 4 }));
    list.append(h("li", {}, more));
  }
  return list;
}

// Ticked, but not gone through yet. It keeps its tick for the next time. only: there is
// nothing else, and the title says what it waits for.
const awaited = () => t(store.state.scan?.status === "error" ? "sheet.waitFailed" : "sheet.waitTitle");
function waitList(items, { cut, only }) {
  if (!items.length) return null;
  // What only goes to the Trash would have freed nothing, so there is no less of that.
  const sum = (of) => of.reduce((n, i) => n + estimate(i), 0), trash = sum(items.filter(toTrash)), less = sum(items) - trash;
  return h("section", { class: "way kept" },
    h("div", { class: "way-head" }, h("h3", {}, t("sheet.wait", { n: items.length })), less > 0 && h("span", { class: "num" }, t("sheet.less", { size: size(less) }))),
    h("p", {}, sentences(!only && t("sheet.waitNow", { now: awaited() }), t("sheet.waitWhy"), trash > 0 && t("sheet.waitTrash", { size: size(trash) }), cut && t("sheet.waitStop"))),
    preview(items, (i) => h("span", { class: "num" }, [toTrash(i) && t("temp.trash"), size(estimate(i))].filter(Boolean).join(" · "))));
}

// A busy tool is skipped for this confirmation only. Its home-page
// selection is retained, but its size is never added to the button.
function busyList(items) {
  const busy = items.filter((i) => i.toolBusy);
  if (!busy.length) return null;
  const known = busy.filter((i) => !unsized(i));
  const bytes = known.reduce((sum, i) => sum + estimate(i), 0);
  return h("section", { class: "way kept skipped-tools" },
    h("div", { class: "way-head" }, h("h3", {}, t("sheet.busy", { n: busy.length })),
      known.length > 0 && h("span", { class: "num" }, t("sheet.less", { size: size(bytes) }))),
    h("ul", { class: "paths" }, busy.map((i) => h("li", {},
      h("span", { class: "path", title: i.path }, toolName(i.tool), " · ", tilde(i.path)),
      h("span", { class: "num" }, unsized(i) ? t("sheet.busyLater") : size(estimate(i)))))));
}

function droppedList(items) {
  if (!items.length) return null;
  return h("section", { class: "way kept" },
    h("div", { class: "way-head" }, h("h3", {}, t("sheet.dropped", { n: items.length }))),
    items.some((i) => i.reason && i.reason !== "已经不在了") && h("p", {}, t("sheet.changed")),
    preview(items, (i) => h("span", { class: "why" }, tree(i) ? treeWhy(i, i.reason || i.protected) : reason(i.reason || i.protected).join(" "))));
}
