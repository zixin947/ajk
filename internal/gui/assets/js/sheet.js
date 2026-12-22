import { estimate } from "./model.js";
import { h, add, button, icon, mark } from "./dom.js";
import { t, reason } from "./i18n.js";
import { size, tilde } from "./format.js";
import { send, explain } from "./store.js";

// The one place a clean-up starts. It always shows the result of a fresh
// check, and only that exact plan can be confirmed.
export function confirmClean(scanId, ids) {
  const body = h("div", { class: "sheet-body" });
  const foot = h("div", { class: "sheet-foot" });
  const title = h("h2", { id: "sheet-title" });
  const dialog = h("dialog", { class: "sheet", "aria-labelledby": "sheet-title" }, title, body, foot);
  document.body.append(dialog);
  let gone = false;
  const close = () => dialog.close();
  dialog.addEventListener("close", () => { gone = true; dialog.remove(); });
  dialog.addEventListener("click", (e) => { if (e.target === dialog) close(); });
  dialog.showModal();

  const check = async (note) => {
    title.textContent = t("sheet.checking", { n: ids.length });
    body.replaceChildren(h("div", { class: "checking busy" }, mark(40), h("p", {}, note || t("sheet.checkingSub"))));
    const cancel = button(t("act.cancel"), close);
    foot.replaceChildren(cancel);
    cancel.focus();
    try {
      const plan = await send("plan", { scanId, ids }, { quiet: true });
      if (!gone) show(plan);
    } catch (error) {
      if (gone) return;
      title.textContent = t("err.http");
      body.replaceChildren(h("p", { class: "note bad" }, icon("warn"), h("span", {}, explain(error))));
      foot.replaceChildren(button(t("act.close"), close), button(t("act.retry"), () => check(), { kind: "ink" }));
    }
  };

  const show = (plan) => {
    const dropped = plan.protected || [];
    if (!plan.planned) {
      title.textContent = t("sheet.empty");
      body.replaceChildren(droppedList(dropped));
      foot.replaceChildren(button(t("act.close"), close));
      return;
    }
    title.textContent = t("sheet.title", { n: plan.planned, size: size(plan.plannedBytes) });
    const worktrees = plan.items.filter((i) => i.kind === "worktree");
    const treeBytes = worktrees.reduce((sum, i) => sum + estimate(i), 0);
        const caches = plan.items.filter((i) => i.kind === "tool-cache");
    const cacheBytes = caches.reduce((sum, i) => sum + estimate(i), 0);
    const others = plan.items.filter((i) => i.kind !== "worktree" && i.kind !== "tool-cache");
    const direct = Math.max(0, plan.permanentBytes - treeBytes - cacheBytes);
    const trash = others.filter((i) => i.deleteMode === "trash");
    const way = (name, why, bytes, items, tone) => items.length > 0 && h("section", { class: "way " + tone },
      h("div", { class: "way-head" }, h("h3", {}, name), h("span", { class: "num" }, size(bytes))),
      h("p", {}, why), preview(items));
    body.replaceChildren();
    add(body, [
      way(t("sheet.worktree"), t("sheet.worktreeWhy"), treeBytes, worktrees, "care"),
      way(t("sheet.permanent"), t("sheet.permanentWhy"), direct, others.filter((i) => i.deleteMode !== "trash"), ""),
      way(t("sheet.cache"), t("sheet.cacheWhy"), cacheBytes, caches, ""),
      way(t("sheet.trash"), t("sheet.trashWhy"), plan.trashBytes, trash, ""),
      dropped.length > 0 && droppedList(dropped),
    ]);
    const go = button(t("sheet.go", { size: size(plan.plannedBytes) }), async () => {
      go.disabled = true;
      try { await send("clean", { planId: plan.planId }, { quiet: true }); close(); }
      catch (error) { if (error.code === "plan_expired") check(t("sheet.expired")); else { go.disabled = false; foot.prepend(h("span", { class: "foot-error" }, explain(error))); } }
    }, { kind: "danger" });
    const cancel = button(t("act.cancel"), close);
    foot.replaceChildren(cancel, go);
    cancel.focus(); // Return must not start a deletion by accident.
  };
  check();
}

function preview(items) {
  const sorted = [...items].sort((a, b) => estimate(b) - estimate(a));
  const list = h("ul", { class: "paths" });
  const row = (i) => h("li", {}, h("span", { class: "path", title: i.path }, tilde(i.path)), h("span", { class: "num" }, size(estimate(i))));
  add(list, sorted.slice(0, 4).map(row));
  if (sorted.length > 4) {
    const more = h("button", { type: "button", class: "more", onclick: () => { more.parentElement.remove(); add(list, sorted.slice(4).map(row)); } }, t("sheet.more", { n: sorted.length - 4 }));
    list.append(h("li", {}, more));
  }
  return list;
}

function droppedList(items) {
  return h("section", { class: "way kept" },
    h("div", { class: "way-head" }, h("h3", {}, t("sheet.dropped", { n: items.length }))),
    h("ul", { class: "paths" }, items.map((i) => h("li", {}, h("span", { class: "path", title: i.path }, tilde(i.path)), h("span", { class: "why" }, reason(i.protected).join(" "))))));
}
