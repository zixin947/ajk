import { active, estimate } from "./model.js";
import { h, add, button, icon, mark } from "./dom.js";
import { t, listing, reason } from "./i18n.js";
import { size, tilde } from "./format.js";
import { send, explain } from "./store.js";
import { grow } from "./motion.js";

// The one place a clean-up starts. It always shows the result of a fresh
// check, and only that exact plan can be confirmed.
export function confirmClean(scanId, ids, branches = []) {
  let gone = false;
  const { title, body, foot, close, dialog } = sheet(() => { gone = true; });

  const check = async (note) => {
    title.textContent = t("sheet.checking", { n: ids.length + branches.length });
    body.replaceChildren(h("div", { class: "checking busy" }, mark(40), h("p", {}, note || t("sheet.checkingSub"))));
    const cancel = button(t("act.cancel"), close);
    foot.replaceChildren(cancel);
    cancel.focus();
    try {
      const plan = await send("plan", { scanId, ids, ...(branches.length && { branches: branches.map((b) => b.id) }) }, { quiet: true });
      if (!gone) { grow(dialog, () => show(plan), body); foot.firstElementChild.focus(); } // Cancel: Return must not start a deletion by accident.
    } catch (error) {
      if (gone) return;
      title.textContent = t("err.http");
      body.replaceChildren(h("p", { class: "note bad" }, icon("warn"), h("span", {}, explain(error))));
      foot.replaceChildren(button(t("act.close"), close), button(t("act.retry"), () => check(), { kind: "ink" }));
    }
  };

  const show = (plan) => {
    const dropped = plan.protected || [], twigs = plan.branches || [], items = plan.items || [];
    if (!items.length && !twigs.length) {
      title.textContent = t("sheet.empty");
      body.replaceChildren(droppedList(dropped));
      foot.replaceChildren(button(t("act.close"), close));
      return;
    }
    title.textContent = items.length ? t("sheet.title", { n: items.length + twigs.length, size: size(plan.plannedBytes) }) : t("sheet.branchTitle", { n: twigs.length });
    const worktrees = items.filter((i) => i.kind === "worktree");
    const treeBytes = worktrees.reduce((sum, i) => sum + estimate(i), 0);
    const caches = items.filter((i) => i.kind === "tool-cache");
    const cacheBytes = caches.reduce((sum, i) => sum + estimate(i), 0);
    const others = items.filter((i) => i.kind !== "worktree" && i.kind !== "tool-cache");
    const direct = Math.max(0, plan.permanentBytes - treeBytes - cacheBytes);
    const way = (name, why, bytes, items, tone) => items.length > 0 && h("section", { class: "way " + tone },
      h("div", { class: "way-head" }, h("h3", {}, name), h("span", { class: "num" }, size(bytes))),
      h("p", {}, why), preview(items));
    const busy = [...new Map(items.filter((i) => active(i)).map((i) => [i.project.root, i.project.name])).values()], bare = items.filter((i) => i.restore === "none" && !i.notice).length;
    // Items that are not dependencies bring their own reason.
    const own = new Map();
    for (const i of items) if (i.restore === "none" && i.notice) own.set(i.notice, (own.get(i.notice) || 0) + 1);
    body.replaceChildren();
    add(body, [
      (busy.length > 0 || bare > 0 || own.size > 0) && h("section", { class: "way care" }, busy.length > 0 && h("h3", {}, t("sheet.active")), busy.length > 0 && h("p", {}, t("sheet.activeWhy", { names: listing(busy) })), bare > 0 && h("p", {}, t("sheet.noRestore", { n: bare })), [...own].map(([why, n]) => h("p", {}, t("sheet.notice", { n, why: reason(why).join(" ") })))),
      way(t("sheet.worktree"), t("sheet.worktreeWhy"), treeBytes, worktrees, "care"),
      way(t("sheet.permanent"), t("sheet.permanentWhy"), direct, others, ""),
      way(t("sheet.cache"), t("sheet.cacheWhy"), cacheBytes, caches, ""),
      twigs.length > 0 && h("section", { class: "way" }, h("div", { class: "way-head" }, h("h3", {}, t("sheet.branches"))), h("p", {}, t("sheet.branchesWhy")),
        h("ul", { class: "paths" }, twigs.map((b) => h("li", {}, h("span", { class: "path", title: b.name }, b.name), h("span", { class: "num" }, b.repo.split(/[\\/]/).pop()))))),
      dropped.length > 0 && droppedList(dropped),
    ]);
    const go = button(items.length ? t("sheet.go", { size: size(plan.plannedBytes) }) : t("sheet.branchGo", { n: twigs.length }), async () => {
      go.disabled = true;
      try { await send("clean", { planId: plan.planId }, { quiet: true }); close(); }
      catch (error) { if (error.code === "plan_expired") check(t("sheet.expired")); else { go.disabled = false; foot.prepend(h("span", { class: "foot-error" }, explain(error))); } }
    }, { kind: "danger" });
    const cancel = button(t("act.cancel"), close);
    foot.replaceChildren(cancel, go);
    // It appears where Cancel was a moment ago. A click already on its way must not hit it.
    go.style.pointerEvents = "none";
    setTimeout(() => { go.style.pointerEvents = ""; }, 400);
  };
  check();
}

function sheet(onclose) {
  const body = h("div", { class: "sheet-body" }), foot = h("div", { class: "sheet-foot" }), title = h("h2", { id: "sheet-title" });
  const dialog = h("dialog", { class: "sheet", "aria-labelledby": "sheet-title" }, title, body, foot);
  document.body.append(dialog);
  const close = () => dialog.close();
  dialog.addEventListener("close", () => { onclose?.(); dialog.remove(); });
  dialog.addEventListener("click", (e) => { if (e.target === dialog) close(); });
  dialog.showModal();
  return { title, body, foot, close, dialog };
}

// A list to read, with nothing to confirm.
export function showList(name, items) {
  const { title, body, foot, close } = sheet();
  title.textContent = name;
  body.append(h("ul", { class: "paths" }, [...items].sort((a, b) => b.bytes - a.bytes).map((i) => h("li", {}, h("span", { class: "path", title: i.path }, tilde(i.path)), h("span", { class: "num" }, size(i.bytes))))));
  const done = button(t("act.close"), close);
  foot.append(done);
  done.focus();
}

function preview(items) {
  const sorted = [...items].sort((a, b) => estimate(b) - estimate(a));
  const list = h("ul", { class: "paths" });
  const row = (i) => h("li", {}, h("span", { class: "path", title: i.path }, tilde(i.path)), h("span", { class: "num" }, size(estimate(i))));
  add(list, sorted.slice(0, 4).map(row));
  if (sorted.length > 4) {
    const more = h("button", { type: "button", class: "more", onclick: () => grow(more.closest("dialog"), () => { more.parentElement.remove(); add(list, sorted.slice(4).map(row)); }) }, t("sheet.more", { n: sorted.length - 4 }));
    list.append(h("li", {}, more));
  }
  return list;
}

function droppedList(items) {
  return h("section", { class: "way kept" },
    h("div", { class: "way-head" }, h("h3", {}, t("sheet.dropped", { n: items.length }))),
    h("ul", { class: "paths" }, items.map((i) => h("li", {}, h("span", { class: "path", title: i.path }, tilde(i.path)), h("span", { class: "why" }, reason(i.protected).join(" "))))));
}
