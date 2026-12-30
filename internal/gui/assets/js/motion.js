// Everything that moves. Each piece shows something true: what has been found
// so far while scanning, and what has actually gone while cleaning. With
// "reduce motion" on, the same information appears without the movement.
import { h, add, mark } from "./dom.js";
import { t, agentName, listing } from "./i18n.js";
import { size, sizeParts, tilde } from "./format.js";
import { KINDS } from "./model.js";
import { common, outdated, team } from "./logos.js";

export const calm = () => matchMedia("(prefers-reduced-motion: reduce)").matches;
const colour = (kind) => (KINDS.includes(kind) ? `var(--k-${kind})` : "var(--ink-3)");

// Counts a number to its new value from whatever it shows now.
const shown = new WeakMap();
export function count(el, to, show, { from, ms = 320 } = {}) {
  const was = shown.get(el);
  if (was?.to === to && from === undefined) return;
  cancelAnimationFrame(was?.frame);
  const start = from ?? was?.now ?? to;
  const state = { to, now: start };
  shown.set(el, state);
  if (calm() || start === to || document.hidden) { state.now = to; show(to); return; }
  const began = performance.now();
  const step = (time) => {
    const k = Math.min(1, Math.max(0, (time - began) / ms));
    state.now = start + (to - start) * (1 - (1 - k) ** 3);
    show(k === 1 ? to : state.now);
    if (k < 1) state.frame = requestAnimationFrame(step);
  };
  show(start);
  state.frame = requestAnimationFrame(step);
}

export const countFigure = (number, unit, to, options) => count(number, to, (v) => { [number.textContent, unit.textContent] = sizeParts(v); }, options);

// Rows that are no project. Each has a card of its own, called what it will be
// called once the scan is over.
const SHARED = { cache: { name: "cache.title", sub: "cache.sub", lead: common }, agent: { name: "own.title", sub: "own.sub", whole: true, lead: outdated } };

// The first scan. Projects are named as soon as they are found, then each one
// gets its size, and the largest rise to the top. What is on the page when the
// scan ends is already the result.
export function scanBoard() {
  const number = h("strong"), unit = h("span"), note = h("span", { class: "num" }), now = h("span", { class: "path" });
  const face = h("div", { class: "face busy watch" }, mark(56));
  const track = h("div", { class: "bar filling", role: "progressbar", "aria-label": t("scan.title") });
  const legend = h("div", { class: "legend" });
  const kinds = new Map(KINDS.map((kind) => {
    const part = h("i", { vars: { "--k": colour(kind) } }), amount = h("span", { class: "num" });
    const key = h("span", { class: "key quiet", vars: { "--k": colour(kind) } }, h("i"), h("span", {}, t("kind." + kind)), amount);
    track.append(part);
    legend.append(key);
    // Not every backend tells this one apart. No room is kept for what never comes.
    if (kind === "agent") part.hidden = key.hidden = true;
    return [kind, { part, key, amount }];
  }));
  const card = h("section", { class: "card board", hidden: true });
  const homes = new Map(Object.keys(SHARED).map((root) => [root, h("section", { class: "card board shared", hidden: true })]));
  const rows = new Map();

  function make(p) {
    const own = SHARED[p.root], name = own ? t(own.name) : p.rest ? t("scan.rest") : p.name || t("group.none");
    const row = { bytes: 0, lead: h("span"), path: h("span", { class: "path" + (own?.whole ? " whole" : "") }), meter: h("span", { class: "meter" }), size: h("span", { class: "num" }), bars: new Map() };
    for (const kind of own ? [p.root] : KINDS) { const bar = h("i", { vars: { "--k": colour(kind), "--g": 0 } }); row.bars.set(kind, bar); row.meter.append(bar); }
    row.el = h("div", { class: "group" }, h("div", { class: "group-row" }, h("span", { class: "box ghost", "aria-hidden": "true" }),
      h("div", { class: "group-head" }, row.lead, h("span", { class: "what" }, h("span", { class: "name" }, name), row.path), row.meter, h("span", { class: "picked" }), row.size, h("span", { class: "chevron-gap" }))));
    return row;
  }

  function look(row) {
    const a = face.getBoundingClientRect(), b = row.el.getBoundingClientRect();
    const bound = (v) => Math.max(-1, Math.min(1, v));
    face.style.setProperty("--ex", bound((b.left + b.width / 2 - a.left - a.width / 2) / 260) * 1.5 + "px");
    face.style.setProperty("--ey", bound((Math.min(b.top + b.height / 2, innerHeight) - a.top - a.height / 2) / 300) * 1.7 + "px");
  }

  const board = {
    total: 0,
    top: [h("div", { class: "lead" }, h("p", { class: "label" }, t("scan.soFar")), h("p", { class: "figure" }, number, unit), h("p", { class: "sub" }, note, now)), face, h("div", { class: "space" }, track, legend)],
    projects: card, shared: [...homes.values()],
    update(scan, words) {
      note.textContent = words.note;
      now.textContent = words.now;
      now.classList.toggle("wrap", words.asking);
      const projects = scan.projects || [];
      const sums = Object.fromEntries(KINDS.map((k) => [k, 0]));
      let active = null, gain = 0, fresh = 0;
      for (const p of projects) {
        const key = p.rest ? "rest" : p.root;
        const own = SHARED[p.root], home = homes.get(p.root) || card;
        if (!rows.has(key)) {
          const row = make(p);
          rows.set(key, row);
          home.hidden = false;
          home.append(row.el);
          if (!calm()) row.el.animate([{ opacity: 0, transform: "translateY(8px)" }, { opacity: 1, transform: "none" }], { duration: 260, delay: Math.min(fresh++, 12) * 35, easing: "ease-out", fill: "backwards" });
        }
        const row = rows.get(key);
        const who = own ? p.root : (p.agents || []).join();
        if (who !== row.who) { row.who = who; const next = own ? own.lead() : team(p.agents || []); row.lead.replaceWith(next); row.lead = next; }
        row.path.textContent = [t("list.items", { n: p.items }), own ? t(own.sub) : p.root && p.agents?.length ? t("list.workedHere", { agents: listing(p.agents.map(agentName)) }) : p.root && !p.rest && tilde(p.root)].filter(Boolean).join(" · ");
        if (p.bytes - row.bytes > gain) { gain = p.bytes - row.bytes; active = row; }
        row.bytes = p.bytes;
        row.el.classList.toggle("measured", p.done >= p.items && scan.total > 0);
        row.el.classList.toggle("waiting", !p.bytes);
        if (p.bytes) count(row.size, p.bytes, (v) => { row.size.textContent = size(v); }); else row.size.textContent = "…";
        for (const kind of KINDS) { const bytes = p.kinds?.[kind] || 0; sums[kind] += bytes; row.bars.get(kind)?.style.setProperty("--g", bytes); }
      }
      const largest = Math.max(1, ...projects.filter((p) => !SHARED[p.root]).map((p) => p.bytes));
      for (const p of projects) rows.get(p.rest ? "rest" : p.root).meter.style.setProperty("--w", (p.bytes ? Math.max(2, (SHARED[p.root] ? 1 : p.bytes / largest) * 100) : 0) + "%");

      board.total = KINDS.reduce((sum, k) => sum + sums[k], 0);
      countFigure(number, unit, board.total);
      // How far the bar reaches is how much has been measured. How it is
      // divided is what that turned out to be.
      const reach = scan.total ? scan.done / scan.total : 0;
      track.setAttribute("aria-valuenow", Math.round(reach * 100));
      if (rows.has("agent") || sums.agent) { const { part, key } = kinds.get("agent"); part.hidden = key.hidden = false; }
      for (const [kind, k] of kinds) {
        k.part.style.width = (board.total ? (sums[kind] / board.total) * reach * 100 : 0) + "%";
        k.key.classList.toggle("in", sums[kind] > 0);
        if (sums[kind]) count(k.amount, sums[kind], (v) => { k.amount.textContent = size(v); });
      }
      settleOrder();
      if (active) look(active);
    },
  };

  // Largest first. A row that changes place slides there.
  function settleOrder() {
    const before = [...card.children];
    const wanted = [...rows.values()].filter((r) => r.el.parentNode === card).map((r, at) => ({ r, at })).sort((a, b) => b.r.bytes - a.r.bytes || a.at - b.at).map((x) => x.r.el);
    if (wanted.every((el, n) => el === before[n])) return;
    const from = calm() ? null : new Map(before.map((el) => [el, el.getBoundingClientRect().top]));
    card.append(...wanted);
    if (!from) return;
    for (const el of wanted) {
      const to = el.getBoundingClientRect().top, moved = from.get(el) - to;
      if (moved && to < innerHeight && from.get(el) > -60) el.animate([{ transform: `translateY(${moved}px)` }, { transform: "none" }], { duration: 420, easing: "cubic-bezier(.2,.7,.2,1)" });
    }
  }
  return board;
}

// Rearranging the list. What stays slides to its new place, what is new fades
// in, and what left fades away underneath. Rows carry a data-row to be known by.
export function glide(view, list, change) {
  const keyed = () => [...list.querySelectorAll("[data-row]")].filter((el) => el.offsetParent && !el.closest("[inert]"));
  const top = () => list.getBoundingClientRect().top + view.scrollTop;
  const before = calm() || document.hidden ? new Map() : new Map(keyed().map((el) => [el.dataset.row, { el, at: el.getBoundingClientRect() }]));
  if (!before.size) return change();
  const start = top();
  change();
  const shift = top() - start, now = keyed().map((el) => ({ el, at: el.getBoundingClientRect() })), kept = new Map(now.map((x) => [x.el.dataset.row, x.at]));
  const seen = (at) => at && at.bottom > 0 && at.top < innerHeight;
  const moves = new Map(), timing = { duration: 260, easing: "cubic-bezier(.2,.7,.2,1)" };
  for (const { el, at } of now) { // a card comes before its rows
    const was = before.get(el.dataset.row)?.at, inside = moves.get(el.parentElement.closest("[data-row]"));
    if (inside === null || !was) { moves.set(el, null); if (inside !== null && seen(at)) el.animate([{ opacity: 0 }, {}], { duration: 200, easing: "ease-out" }); continue; }
    const moved = Math.max(-was.height, Math.min(innerHeight, was.top + shift)) - at.top;
    moves.set(el, moved);
    const own = moved - (inside || 0);
    if (Math.abs(own) >= 1 && (seen(was) || seen(at))) el.animate([{ transform: `translateY(${own}px)` }, { transform: "none" }], timing);
  }
  const box = view.getBoundingClientRect(), layer = h("div", { class: "ghosts", "aria-hidden": "true", inert: true });
  Object.assign(layer.style, { left: box.left + "px", top: box.top + "px", width: box.width + "px", height: box.height + "px" });
  for (const [key, { el, at }] of before) {
    const card = el.classList.contains("card");
    if (!card && kept.has(key)) { el.style.height = at.height + "px"; el.replaceChildren(); } // it is in the new list
    if (!card || !seen(at) || kept.get(key)?.height >= at.height) continue;
    Object.assign(el.style, { left: at.left - box.left + "px", top: at.top - box.top + shift + "px", width: at.width + "px", height: at.height + "px" });
    layer.append(el);
  }
  if (!layer.childNodes.length) return;
  view.append(layer);
  const gone = () => layer.remove();
  layer.animate([{ opacity: 1 }, { opacity: 0 }], { duration: 170, easing: "ease-out", fill: "forwards" }).finished.then(gone, gone);
}

// A sheet comes out of the button that was pressed. Small as it starts, it is
// kept inside the window, wherever that button was. Without one it rises a little.
export function appear(box, from) {
  if (calm() || document.hidden) return;
  const to = box.getBoundingClientRect(), at = from?.isConnected && from.getBoundingClientRect();
  let start = "translateY(8px) scale(.985)";
  if (at?.width) {
    const small = Math.max(0.2, Math.min(0.5, at.width / to.width));
    const way = (a, long, b, wide, room) => { const half = (wide * small) / 2 + 8; return Math.max(half, Math.min(room - half, a + long / 2)) - b - wide / 2; };
    start = `translate(${way(at.left, at.width, to.left, to.width, innerWidth)}px, ${way(at.top, at.height, to.top, to.height, innerHeight)}px) scale(${small})`;
  }
  // It passes under the pointer. The second half of a double click must not hit it.
  box.style.pointerEvents = "none";
  const still = () => { box.style.pointerEvents = ""; };
  box.animate([{ transform: start, opacity: 0 }, { opacity: 1, offset: 0.5 }, { transform: "none", opacity: 1 }], { duration: 240, easing: "cubic-bezier(.32,.72,0,1)" }).finished.then(still, still);
}

// Closing is done at once: the page, the keyboard and what comes next do not
// wait. What fades is only a picture. Its buttons are dead, and a late click on
// it stops there, so it does not reach the row behind.
export function fade(box, close) {
  if (calm() || document.hidden) { close(); box.remove(); return; }
  const { opacity, transform } = getComputedStyle(box), veil = h("div", { class: "veil", "aria-hidden": "true" });
  for (const a of box.getAnimations()) a.cancel();
  box.before(veil);
  box.classList.add("leaving");
  close();
  for (const part of box.children) part.inert = true;
  const gone = () => { veil.remove(); box.remove(); }, timing = { duration: 150, easing: "ease-out", fill: "forwards" };
  veil.animate([{ opacity }, { opacity: 0 }], timing);
  box.animate([{ transform, opacity }, { transform: "scale(.985)", opacity: 0 }], timing).finished.then(gone, gone);
}

// A star lights up: the light spreads from the middle, and it gives one small hop.
export function light(star) {
  star.classList.add("lit");
  if (calm() || document.hidden) return;
  star.animate([{ transform: "scale(.72) rotate(-16deg)" }, { transform: "scale(1.2) rotate(5deg)", offset: 0.5 }, { transform: "none" }], { duration: 460, easing: "ease-out" });
  star.querySelector(".light").animate([{ transform: "scale(0)" }, { transform: "none" }], { duration: 280, easing: "cubic-bezier(.2,.7,.2,1)" });
}

// Changes what a box holds, and lets it grow or shrink to fit.
export function grow(box, change, fresh) {
  const from = box.offsetHeight;
  change();
  const to = box.offsetHeight;
  if (calm() || document.hidden) return;
  if (fresh) for (const el of fresh.children) el.animate([{ opacity: 0 }, {}], { duration: 240, easing: "ease-out" });
  if (from === to) return;
  box.classList.add("growing");
  const done = () => box.classList.remove("growing");
  box.animate([{ height: from + "px" }, { height: to + "px" }], { duration: 240, easing: "cubic-bezier(.2,.7,.2,1)" }).finished.then(done, done);
}

// Cleaning. A piece flies into the bin only once its item is really gone. Until
// then crumbs do: they say that it is still at it, and never how far it is.
export function pour(view) {
  const layer = h("div", { class: "pour", "aria-hidden": "true" }), crumbs = new Map();
  view.append(layer);
  let gulped = 0, due = 0;
  // A crumb goes down lightly, and never over the gulp a whole item gets.
  const gulp = (face, much) => {
    const now = performance.now();
    if (now - gulped < (much < 1 ? 240 : 110)) return;
    if (much === 1) gulped = now;
    face.firstElementChild?.animate([{ transform: "none" }, { transform: `scale(${1 + 0.07 * much}, ${1 - 0.1 * much}) translateY(${1.5 * much}px)`, offset: 0.35 }, { transform: `scale(${1 - 0.02 * much}, ${1 + 0.03 * much})`, offset: 0.7 }, { transform: "none" }], { duration: 230, easing: "ease-out" });
  };
  // from is where the item is on the page, or null when it is out of sight.
  function toss({ from, face, kind }, { side, delay, ms = 640, aside = 0, rise = 30, shade = 1, crumb = false }) {
    if (calm() || !face || document.hidden) return;
    const bin = face.getBoundingClientRect();
    if (bin.bottom < 0) return;
    const x0 = (from ? from.left + from.width / 2 : bin.left - 260) + aside - side / 2;
    const y0 = Math.max(60, Math.min(innerHeight - 20, from ? from.top + from.height / 2 : innerHeight - 20)) - side / 2;
    const x1 = bin.left + bin.width / 2 - side / 2, y1 = bin.top + bin.height * 0.45, peak = bin.top - rise;
    const piece = h("i", { vars: { "--k": colour(kind) } }), arm = h("span", { class: crumb && "crumb" }, piece);
    piece.style.width = piece.style.height = side + "px";
    layer.append(arm);
    const timing = { duration: ms, delay, fill: "both" };
    arm.animate([{ transform: `translateX(${x0}px)`, easing: "cubic-bezier(.4,0,.5,1)" }, { transform: `translateX(${x1}px)`, offset: 0.74 }, { transform: `translateX(${x1}px)` }], timing);
    const fall = piece.animate([
      { transform: `translateY(${y0}px) scale(.4)`, opacity: 0, easing: "cubic-bezier(.2,.75,.45,1)" },
      { opacity: shade, offset: 0.12 },
      { transform: `translateY(${peak}px) rotate(110deg)`, offset: 0.7, easing: "cubic-bezier(.55,0,.9,.6)" },
      { transform: `translateY(${y1}px) rotate(170deg) scale(.8)`, opacity: shade },
    ], timing);
    const gone = () => { arm.remove(); crumbs.delete(arm); };
    if (crumb) crumbs.set(arm, fall);
    fall.finished.then(() => { gone(); if (face.isConnected) gulp(face, crumb ? 0.45 : 1); }, gone);
  }
  // Takes the crumbs back out of the air. The next ones wait a moment.
  function hush() {
    due = performance.now() + 600;
    for (const [arm, fall] of crumbs) { arm.remove(); fall.cancel(); }
    crumbs.clear();
  }
  return {
    hush,
    drop({ bytes, ...item }, delay = 0) {
      toss(item, { side: Math.max(7, Math.min(18, 7 + Math.log10(Math.max(1, bytes / 1e6)) * 3.2)), delay });
      due = performance.now() + delay + 900; // it has the air to itself
    },
    // One item can take half a minute, and nothing is heard of it before it is
    // gone. Each answer that says the run is still on sends out the crumbs due
    // before the next one, ms from now. So there is no timer to leave behind, and
    // without an answer nothing pretends to go on. The largest crumb is smaller
    // than the smallest piece: that of another item may be in the air with it.
    crumble(item, ms) {
      if (calm() || document.hidden) return hush();
      const now = performance.now();
      for (due = Math.max(due, now); due < now + ms; due += 380 + 820 * Math.random() ** 2) {
        const any = (from, to) => from + (to - from) * Math.random();
        toss(item, { side: any(5.5, 6.8), delay: due - now, ms: any(640, 800), aside: any(-0.4, 0.4) * Math.min(120, item.from?.width ?? 120), rise: any(12, 30), shade: 0.85, crumb: true });
      }
    },
    // Closes the gap an item leaves behind.
    fold(el) {
      if (el.dataset.gone) return;
      el.dataset.gone = "1";
      const done = () => { el.hidden = true; };
      if (calm() || !el.offsetHeight) return done();
      const height = el.offsetHeight;
      el.style.overflow = "hidden";
      el.animate([{ height: height + "px", opacity: 1 }, { height: height + "px", opacity: 0, offset: 0.35 }, { height: 0, opacity: 0 }], { duration: 380, easing: "ease-in-out" }).finished.then(done, done);
    },
  };
}
