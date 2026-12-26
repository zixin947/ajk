import { h, icon } from "./dom.js";
import { here } from "./deep.js";

// The menu of the other mouse button. Nothing happens until an entry is chosen.
// It lies on a sheet of glass, so that a click beside it only closes it, and does
// not tick the row it happens to hit.
let shut = null;

// entries: { icon, text, run }. The keyboard opens it too, and then stands on the first.
export function menu(e, label, entries) {
  shut?.();
  const from = document.activeElement, id = e.currentTarget.dataset.row, row = e.currentTarget.getBoundingClientRect();
  const keys = e.button !== 2 && e.pointerType !== "touch"; // a key comes as a mouse without a button
  const list = h("div", { class: "menu", role: "menu", tabIndex: -1, "aria-label": label }, entries.filter(Boolean).map((entry) =>
    h("button", { type: "button", role: "menuitem", tabIndex: -1, onclick: () => { close(); once(); entry.run(); }, onpointermove: (ev) => ev.currentTarget.focus({ preventScroll: true }) }, icon(entry.icon, 15), h("span", {}, entry.text))));
  const glass = h("div", { class: "glass" }, list), rows = [...list.children];
  const close = () => {
    if (!glass.isConnected) return;
    glass.remove();
    shut = null;
    removeEventListener("blur", close);
    removeEventListener("resize", close);
    removeEventListener("hashchange", close);
    // The row may have been made anew meanwhile.
    const back = from?.isConnected ? from : id && document.querySelector(`[data-row="${CSS.escape(id)}"] :is(button, input)`);
    if (back && back !== document.body) back.focus({ preventScroll: true });
  };
  shut = close;
  const beside = (ev) => ev.target === glass;
  glass.addEventListener("click", (ev) => { if (beside(ev)) { close(); once(); } });
  glass.addEventListener("wheel", close, { passive: true });
  glass.addEventListener("contextmenu", (ev) => {
    ev.preventDefault();
    if (!beside(ev)) return;
    close();
    // On another row it is that row's menu they want.
    const { clientX, clientY, pointerType } = ev;
    document.elementFromPoint(clientX, clientY)?.dispatchEvent(new PointerEvent("contextmenu", { bubbles: true, cancelable: true, button: 2, clientX, clientY, pointerType }));
  });
  list.addEventListener("keydown", (ev) => {
    ev.stopPropagation(); // the page has keys of its own
    const at = rows.indexOf(document.activeElement), n = rows.length;
    const to = { ArrowDown: (at + 1) % n, ArrowUp: (at <= 0 ? n : at) - 1, Home: 0, End: n - 1 }[ev.key];
    if (to !== undefined) rows[to].focus({ preventScroll: true });
    else if (ev.key === "Escape" || ev.key === "Tab") close();
    else return;
    ev.preventDefault();
  });
  addEventListener("blur", close);
  addEventListener("resize", close);
  addEventListener("hashchange", close);
  document.body.append(glass);
  const x = keys ? row.left + 24 : e.clientX, y = keys ? Math.min(row.bottom, innerHeight) - 8 : e.clientY, { offsetWidth: w, offsetHeight: tall } = list;
  list.style.left = Math.max(8, Math.min(x, innerWidth - w - 8)) + "px";
  list.style.top = Math.max(8, y + tall + 8 > innerHeight ? y - tall : y) + "px";
  (keys ? rows[0] : list).focus({ preventScroll: true });
}

// The second half of a double click would hit what lay below the menu.
function once() {
  const swallow = (ev) => { if (ev.detail > 1) { ev.preventDefault(); ev.stopPropagation(); } };
  addEventListener("click", swallow, true);
  setTimeout(() => removeEventListener("click", swallow, true), 500);
}

// Some of the text of a row is marked. What is marked elsewhere does not count.
const marked = (row) => { const s = getSelection(); return Boolean(s.toString().trim()) && s.containsNode(row, true); };
// A click that ends marking some of its text does not tick a row, and neither
// does the second half of a double click.
export const ticks = (e) => (here() ? e.detail < 2 && !marked(e.currentTarget) : !getSelection().toString());
// What was marked before a click is no part of it, and goes. By themselves browsers
// keep it where nothing can be marked.
let was = "";
addEventListener("pointerdown", () => { was = getSelection().toString(); }, true);
addEventListener("click", () => { if (here() && was && getSelection().toString() === was) getSelection().removeAllRanges(); }, true);

// For a row. On text that is marked, the browser's own menu copies that.
export const onOther = (label, entries) => (e) => {
  const on = (r) => e.clientX >= r.left && e.clientX <= r.right && e.clientY >= r.top && e.clientY <= r.bottom;
  if (marked(e.currentTarget) && [...getSelection().getRangeAt(0).getClientRects()].some(on)) return;
  e.preventDefault();
  menu(e, label, entries(e));
};
