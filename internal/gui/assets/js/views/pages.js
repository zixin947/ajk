// A list too long to be read shows its first rows, and more of them when asked.
import { h } from "../dom.js";
import { t } from "../i18n.js";

// How far each of them was opened. A list that is made anew comes back as long
// as it was left.
const reached = new Map();

// all: what the rows are made of. make gives a node, or a node with how to bring
// it up to date. words: how many are left. The first rows are ready at once, and
// what is asked for later goes in before the last one, which asks.
export function paged(key, all, make, words, step = 30) {
  const row = (x) => { const made = make(x); return made instanceof Node ? { el: made } : made; };
  const rows = all.slice(0, reached.get(key) || step).map(row);
  if (rows.length === all.length) return rows;
  const later = [], left = () => all.length - rows.length - later.length;
  const ask = h("button", { type: "button", class: "more", data: { keep: `more ${key}` }, onclick: () => {
    const from = rows.length + later.length, fresh = all.slice(from, from + step * 2).map(row);
    later.push(...fresh);
    for (const r of fresh) r.update?.();
    tail.before(...fresh.map((r) => r.el));
    reached.set(key, from + fresh.length);
    tell();
    if (tail.hidden) fresh[0].el.querySelector("button, input")?.focus({ preventScroll: true }); // the keyboard goes on from there
  } });
  const tail = h("div", { class: "item still tail" }, ask);
  const tell = () => { ask.textContent = t(words, { n: left() }); tail.hidden = !left(); };
  tell();
  return [...rows, { el: tail, update() { for (const r of later) r.update?.(); } }];
}
