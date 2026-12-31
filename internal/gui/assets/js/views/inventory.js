// What takes room and is not cleaned as a whole. One folder of this list can
// stand inside another, or hold something that is listed above and can go. So it
// says how many there are and never how much in all, and nothing can be ticked.
import { h, icon } from "../dom.js";
import { t, reason, sentences } from "../i18n.js";
import { size, tilde } from "../format.js";
import { copy } from "../place.js";
import { paged } from "./pages.js";

const last = (path) => path.split("/").pop();
const largest = (a, b) => b.bytes - a.bytes || (a.path < b.path ? -1 : 1);
// Temporary folders whose names begin alike share a row, and the backend counts
// them in its name.
const alike = (row) => /^(.+) 临时目录，\d+ 个$/.exec(row.project)?.[1] || "", REST = "其他"; // the ones that begin like no others
export const nameOf = (row) => (alike(row) === REST ? t("only.rest") : alike(row) ? t("only.alike", { name: alike(row) }) : row.project && last(row.path) !== row.project ? `${row.project} · ${last(row.path)}` : last(row.path));

export function matching(rows, query) {
  const words = query.toLowerCase().split(/\s+/);
  return (rows || []).filter((row) => { const text = [nameOf(row), row.path, ...(row.members || []).map((m) => m.path)].join(" ").toLowerCase(); return words.every((w) => text.includes(w)); });
}

// folded, quietCard: how the page makes a line that opens, and a card of one.
export function inventoryCard(rows, { folded, quietCard }) {
  const amount = (of) => h("span", { class: "num" }, size(of.bytes), of.partial && h("small", { title: t("only.partialWhy") }, t("only.partial")));
  // The backend only shows a place it has an item for, and there is none here.
  // So the path can be copied.
  function line(of, name, ...more) {
    const path = h("span", { class: "path", title: of.path }, tilde(of.path));
    return h("div", { class: "item still" }, h("div", { class: "what" }, h("span", { class: "name" }, name), path, more),
      h("button", { type: "button", class: "tool", title: t("place.copy"), "aria-label": t("only.copy", { name: last(of.path) }), data: { keep: `copy ${of.path}` }, onclick: () => copy(of.path, path, "place.copiedMac", "place.notCopied") }, icon("copy", 15)), amount(of));
  }
  const why = (row) => { const [first, ...more] = reason(alike(row) === REST ? row.reason.replace(/^仅按名称归类，/, "") : row.reason || ""); return first ? sentences(more.length ? t("only.stop", { why: first }) : first, more.join(" ")) : ""; };
  const group = (row) => folded(`only ${alike(row) || nameOf(row)}`, { row: true, title: nameOf(row), sub: h("span", { class: "path whole" }, [t("only.places", { n: row.members.length }), why(row)].filter(Boolean).join(" · ")), side: amount(row) },
    () => paged(`only ${row.project.split(" ")[0]}`, [...row.members].sort(largest), (m) => line(m, last(m.path)), "only.morePlaces").map((r) => r.el));
  return quietCard("inventory", "eye", t("only.title"), t("only.sub", { n: rows.length }), () => [
    h("div", { class: "item still hint" }, h("p", { class: "say" }, t("only.note"))),
    ...paged("only", [...rows].sort(largest), (row) => (row.members?.length ? group(row) : line(row, nameOf(row), why(row) && h("span", { class: "say" }, why(row)))), "only.more").map((r) => r.el),
  ]);
}
