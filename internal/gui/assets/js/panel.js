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
  const ask = (action) => shell(action).catch(() => {});
  // A scan has the panel drawn several times a second. What can be pressed is
  // never taken off it, or a press and the keyboard's place would go with it.
  const fresh = h("button", { type: "button", class: "btn plain news", hidden: true, onclick: () => ask("update") });
  const again = h("button", { type: "button", class: "tool", title: t("act.rescan"), "aria-label": t("act.rescan"), onclick: rescan }, icon("rescan", 17));
  const head = h("header", {}, mark(20), h("strong", {}, "AJK"), h("span", { class: "gap" }), fresh, again);
  const title = h("p", { class: "headline" }), start = button(t("act.scan"), rescan);
  const blank = h("section", { class: "blank" }, title, h("p", { class: "sub" }, t("scan.note")), start);
  const when = h("span", { class: "sub" });
  const foot = h("footer", {}, when, h("span", { class: "gap" }), button(t("panel.quit"), () => ask("quit"), { kind: "quiet" }), button(t("panel.open"), () => ask("open"), { kind: "ink" }));
  const el = h("main", { class: "panel" }, head, blank, foot);
  function draw() {
    const { result, scan: s } = store.state;
    const items = result?.items || [];
    const idx = model.index(items);
    const chosen = model.selection(items, store.overrides);
    const sums = model.totals(items, chosen, idx);
    const [n, unit] = sizeParts(sums.chosen);
    const groups = model.sortGroups(model.groupBy(items.filter(model.selectable), "project"), "size", idx).slice(0, 5);
    const kinds = [...new Set([...model.KINDS, ...sums.byKind.keys()])].filter((k) => sums.byKind.get(k)?.all > 0);
    const word = news();
    head.classList.toggle("busy", busy());
    if (fresh.textContent !== word) fresh.textContent = word;
    fresh.hidden = !word;
    again.disabled = busy();
    title.textContent = t(s?.status === "running" ? "scan.title" : "scan.first");
    start.hidden = s?.status === "running";
    blank.hidden = Boolean(result);
    when.textContent = s?.finishedAt ? t("sum.scanned", { ago: ago(s.finishedAt) }) : "";
    while (blank.nextSibling !== foot) blank.nextSibling.remove();
    blank.after(add(document.createDocumentFragment(), [
      result && h("p", { class: "label" }, result.stale || (busy() && !result.partial) ? t("scan.refresh") : result.partial ? t("sum.more") : t("sum.ready")),
      result && h("p", { class: "figure" }, h("strong", {}, n), h("span", {}, unit)),
      result && sums.held > 0 && h("p", { class: "sub" }, t("temp.waiting", { size: size(sums.held) })),
      kinds.length > 0 && h("div", { class: "bar" }, kinds.map((k) => { const sum = sums.byKind.get(k); const p = h("span", { class: "part", vars: { "--k": `var(--k-${k}, var(--ink-3))` }, title: `${t("kind." + k)}: ${size(sum.all)}` }, h("i", { vars: { width: "0" } })); p.style.flexGrow = Math.max(sum.all, sums.all * 0.01); p.firstChild.style.width = (sum.all ? sum.chosen / sum.all : 0) * 100 + "%"; return p; })),
      groups.length > 0 && h("section", { class: "card" }, groups.map((g) => h("div", { class: "setting" }, model.kindOf(g.items[0]) === "cache" || (g.key === "temp" && !model.owners(g.items).length) ? common() : team([...new Set(g.items.flatMap((i) => [...(i.project.agents || []), i.agent]))]), h("div", { class: "what" }, h("span", { class: "name" }, { cache: t("cache.title"), agent: t("own.title"), temp: t("temp.title") }[g.key] || g.name)), h("span", { class: "num" }, size(g.bytes))))),
    ]));
  }
  return { el, update: draw, shown: draw };
}
