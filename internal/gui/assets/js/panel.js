import { h, add, icon, mark, button } from "./dom.js";
import { t } from "./i18n.js";
import { size, sizeParts, ago } from "./format.js";
import { shell } from "./api.js";
import { store, rescan, busy } from "./store.js";
import * as model from "./model.js";
import { common, team } from "./logos.js";
import { news } from "./update.js";

// The menu bar panel: how much, where it is, and a way into the window.
export function panelView() {
  const el = h("main", { class: "panel" });
  const ask = (action) => shell(action).catch(() => {});
  function draw() {
    const { result, scan: s } = store.state;
    const items = result?.items || [];
    const idx = model.index(items);
    const chosen = model.selection(items, store.overrides);
    const sums = model.totals(items, chosen, idx);
    const [n, unit] = sizeParts(sums.chosen);
    const groups = model.sortGroups(model.groupBy(items.filter(model.selectable), "project"), "size", idx).slice(0, 5);
    const kinds = model.KINDS.filter((k) => sums.byKind.get(k)?.all > 0);
    el.replaceChildren();
    add(el, [
      h("header", { class: busy() ? "busy" : "" }, mark(20), h("strong", {}, "AJK"), h("span", { class: "gap" }), news() && button(news(), () => ask("update"), { kind: "plain news" }), h("button", { type: "button", class: "tool", title: t("act.rescan"), "aria-label": t("act.rescan"), disabled: busy(), onclick: rescan }, icon("rescan", 17))),
      !result && h("section", { class: "blank" }, h("p", { class: "headline" }, t(s?.status === "running" ? "scan.title" : "scan.first")), h("p", { class: "sub" }, t("scan.note")), s?.status !== "running" && button(t("act.scan"), rescan)),
      result && h("p", { class: "label" }, result.stale || busy() ? t("scan.refresh") : t("sum.ready")),
      result && h("p", { class: "figure" }, h("strong", {}, n), h("span", {}, unit)),
      kinds.length > 0 && h("div", { class: "bar" }, kinds.map((k) => { const sum = sums.byKind.get(k); const p = h("span", { class: "part", vars: { "--k": `var(--k-${k})` }, title: `${t("kind." + k)}: ${size(sum.all)}` }, h("i", { vars: { width: "0" } })); p.style.flexGrow = Math.max(sum.all, sums.all * 0.01); p.firstChild.style.width = (sum.all ? sum.chosen / sum.all : 0) * 100 + "%"; return p; })),
      groups.length > 0 && h("section", { class: "card" }, groups.map((g) => h("div", { class: "setting" }, g.items[0].kind === "tool-cache" ? common() : team([...new Set(g.items.flatMap((i) => [...(i.project.agents || []), i.agent]))]), h("div", { class: "what" }, h("span", { class: "name" }, g.name)), h("span", { class: "num" }, size(g.bytes))))),
      h("footer", {}, h("span", { class: "sub" }, s?.finishedAt ? t("sum.scanned", { ago: ago(s.finishedAt) }) : ""), h("span", { class: "gap" }), button(t("panel.quit"), () => ask("quit"), { kind: "quiet" }), button(t("panel.open"), () => ask("open"), { kind: "ink" })),
    ]);
  }
  return { el, update: draw, shown: draw };
}
