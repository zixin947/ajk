// What agents keep: how much each of them takes and where. All of it is only to
// be seen, so nothing in this card can be ticked. What can be cleaned stands in a
// card of its own.
import { h, add, icon, toast } from "../dom.js";
import { t, agentName, blobNote, blobWhy, spot } from "../i18n.js";
import { tilde } from "../format.js";
import { store } from "../store.js";
import { usage, onUsage, peek, want, drop, more, again, fresh, visible } from "../usage.js";
import { grow } from "../motion.js";
import { measured } from "../model.js";
import { team } from "../logos.js";

const KINDS = ["session", "log", "snapshot", "vm", "database", "blob"];
const kindName = (kind) => t("store." + (KINDS.includes(kind) ? kind : "other"));
// What the backend only gives a code for. One it learns later still says something.
const coded = (key, code, known, other = "other") => t(key + (known.includes(code) ? code : other));
const issue = (code) => coded("usage.issue.", code, ["denied", "io", "limit", "unsafe"]);
const failed = (code) => (["offline", "broken"].includes(code) ? t("err." + code) : coded("usage.err.", code, ["busy", "usage_expired"], "failed"));
const line = (...parts) => parts.flat().filter(Boolean).flatMap((part, i) => (i ? [" · ", part] : [part]));
const place = (path) => h("bdi", {}, tilde(path)); // a name from outside, whichever way it is written
const files = (n) => t("records.files", { n });

// The agents that are shown. Someone may be looking for one, or for a kind.
export function agentsFor(query) {
  const words = query.toLowerCase().split(/\s+/);
  return usage().agents.filter((a) => { const text = [a.agent, agentName(a.agent), ...a.kinds.map((k) => kindName(k.kind))].join(" ").toLowerCase(); return words.every((w) => text.includes(w)); });
}

// The page can get shorter than where it is scrolled to. What someone looks at
// stays where it is, with some room below, until they scroll away from it.
function steady(box) {
  const main = box.closest("main"), list = box.closest(".lists"), spare = () => Math.max(0, main.scrollHeight - main.clientHeight - main.scrollTop);
  list.style.minHeight = Math.ceil(list.offsetHeight - spare()) + "px";
  main.onscroll = () => {
    const height = parseFloat(list.style.minHeight) - spare();
    list.style.minHeight = height > 0 ? height + "px" : "";
    if (!(height > 0)) main.onscroll = null;
  };
}

// Changes what is in the box. If it is still opening, or growing, that is over first.
function swap(box, change) {
  if (!box.isConnected || box.inert) return change();
  steady(box);
  grow(box, () => {
    for (let at = box; at; at = at.parentElement.closest(".items")) for (const a of [...at.getAnimations(), ...at.parentElement.getAnimations()]) a.finish();
    change();
  });
}

// What the keyboard is on, and the lines it is in.
function trail(at) {
  const keys = [at.dataset.keep];
  for (let group = at.closest(".group"); group; group = group.parentElement.closest(".group")) keys.push(group.querySelector(".group-head").dataset.keep);
  return keys.filter(Boolean);
}

// What it is given is how the page folds lines, writes sizes and opens folders.
export function usageCard({ query, folded, quietCard, said, reveal }) {
  const all = usage(), agents = query ? agentsFor(query) : all.agents, panes = new Set();
  let lost = document.activeElement?.closest('.card[data-row="records"]') ? trail(document.activeElement) : []; // the card is made anew, and the keyboard may be on the old one
  onUsage((list) => { for (const p of [...panes]) if (p.list === list) p.draw(); });
  const num = (of) => h("span", { class: "num" }, said(of));

  // A list that is read a page at a time. Its rows stand right in the box, after
  // what is in there already. All of them are from one answer: rows of an earlier
  // one stay for a moment, since the next is mostly there before anyone sees that
  // something is missing, and after that only their room does.
  // source: its key, path and body. rows: what stands there until it is read.
  // old: nothing newer can be asked for yet.
  function pane(box, source, { row, last = () => [], head, rest, none = "", old, rows = [] }) {
    const say = h("p", { class: "say", role: "status" }), go = h("button", { type: "button", class: "more", onclick: () => (list.error ? again : more)(list) });
    const tail = h("div", { class: "item still tail", hidden: true }, say, go);
    let list, ends = [], from = "";
    const mine = () => [...rows, tail, ...ends], mark = () => source[0] + list.of;
    const end = (text, label = "") => { say.textContent = text; say.hidden = !text; go.textContent = label; go.hidden = !label; tail.hidden = !text && !label; };
    const room = (height) => { list.room = height; box.style.minHeight = height ? height + "px" : ""; };

    // Nothing of an earlier answer can be pressed.
    const hush = (on) => {
      const at = document.activeElement;
      if (on && mine().some((part) => part.contains(at))) lost = trail(at);
      for (const part of mine()) part.inert = on;
    };
    // The keyboard goes back to where it was. If that is gone, to the line above
    // it, but not before everything is there.
    const wake = () => {
      hush(false);
      const at = document.activeElement;
      if (!box.isConnected || !lost.length) return;
      if (at && at !== document.body) { lost = []; return; }
      const there = [...box.closest(".card").querySelectorAll("[data-keep]")].filter((b) => !b.closest("[inert]"));
      const to = ([...panes].some((p) => p.list.asking) ? lost.slice(0, 1) : lost).map((key) => there.find((b) => b.dataset.keep === key)).find(Boolean);
      if (!to) return;
      lost = [];
      to.focus({ preventScroll: true });
    };
    const clear = () => {
      hush(true);
      for (const part of [...rows, ...ends]) { part.remove(); for (const p of panes) if (part.contains(p.box)) panes.delete(p); }
      rows = []; ends = []; from = "";
    };

    function fill(stale) {
      const n = visible(list), on = document.activeElement === go;
      room(0);
      if (stale || mark() !== from || n < rows.length) {
        clear();
        from = mark();
        head?.(list.head);
        ends = last(list.head, stale).filter(Boolean);
        tail.after(...ends);
      }
      const next = list.rows.slice(rows.length, n).map((r) => row(r, stale)), left = list.head.total - n;
      tail.before(...next);
      rows.push(...next);
      go.dataset.keep = "more " + source[0];
      end(list.error ? failed(list.error) : n || left ? "" : none, list.error ? t("act.retry") : left > 0 ? (list.late ? t("usage.reading") : t(rest, { n: left })) : "");
      if (stale) return hush(true);
      wake();
      if (!on || !next.length) return;
      const first = next[0].querySelector("button") || next[0];
      if (first === next[0]) first.tabIndex = -1;
      first.focus({ preventScroll: true });
    }
    // One sentence in place of the rows. A line above them has it, if there is one.
    function tell(text, label) {
      clear();
      head?.(null, text);
      end(head ? "" : text, label);
      tail.inert = false;
    }
    function draw() {
      if (fresh(list)) return mark() === from && visible(list) === rows.length && !list.room ? fill() : swap(box, () => fill());
      if (list.error === "usage_not_found" && box.closest(".fold").parentElement.dataset.row) { toast(t("usage.gone"), "bad"); return box.closest(".group").querySelector(".group-head").click(); }
      if (list.error) return swap(box, () => { room(0); tell(failed(list.error), list.error === "busy" ? "" : t("act.retry")); wake(); });
      if (list.late) return swap(box, () => { if (rows.length || list.room) room(list.room || box.offsetHeight); tell(t("usage.reading")); });
      if (!rows.length && list.head) return fill(true);
      hush(true);
    }

    const p = {
      box, draw,
      get list() { return list; },
      turn(to = source) { drop(list); source = to; list = want(...to); if (rows.length && !fresh(list)) room(box.offsetHeight); draw(); },
      shut() { box.style.minHeight = ""; drop(list); },
    };
    box.append(tail);
    list = old ? peek(source[0]) : want(...source);
    if (!old) panes.add(p);
    if (list.room && !fresh(list)) room(list.room);
    draw();
    return p;
  }

  // A line that opens to show such a list. first: what is said before it.
  function opening(key, head, source, { first = [], ...how }) {
    let p;
    return folded(key, { row: true, ...head, onfold: (now) => (now ? p.turn() : p.shut()) }, (box) => { add(box, first); p = pane(box, source, how); });
  }

  // By agent: the places it keeps things in, what each of them is, and why it stays.
  function agentRow(a) {
    const parts = a.kinds.map((k) => `${kindName(k.kind)} ${said(k)}`).join(" · ");
    return opening(`records ${a.agent}`, { lead: team([a.agent]), title: agentName(a.agent), sub: h("span", { class: "path", title: parts }, parts), side: num(a) }, [`places ${a.agent}`, "locations", { agent: a.agent }],
      { row: (r) => spotRow(r, a.agent), rest: "usage.morePlaces", none: t("usage.noFiles"), first: all.issues.filter((i) => i.agent === a.agent).map((i) => h("div", { class: "item still" }, h("p", { class: "why" }, issue(i.code)))) });
  }
  function spotRow(r, agent) {
    const [name, why] = spot(r, agent), item = r.cacheItemId && store.state.result.items.find((i) => i.id === r.cacheItemId), it = item || { ...r, agent };
    return h("div", { class: "item still tell" }, h("div", { class: "what" }, h("span", { class: "name" }, name), h("span", { class: "path whole" }, line(place(r.path), r.files > 1 && files(r.files)))), r.revealId && reveal({ id: r.revealId }), num(r),
      h("div", { class: "words" }, r.kind !== "blob" ? h("p", { class: "say" }, why) : [h("p", { class: "say" }, blobNote(it)),
        h("p", { class: "say" }, blobWhy(it))]));
  }

  const sub = (text) => h("span", { class: "path whole" }, text);
  if (!agents.length && (query || all.status === "complete")) return query ? null : h("section", { class: "card", data: { row: "records" } }, h("div", { class: "group" }, h("div", { class: "group-row" }, h("span", { class: "box none", "aria-hidden": "true" }),
    h("div", { class: "group-head" }, h("span", { class: "team none", "aria-hidden": "true" }, icon("eye", 18)), h("span", { class: "what" }, h("span", { class: "name" }, t("store.title")), sub(t("usage.none")))))));
  const total = query ? { bytes: agents.reduce((n, a) => n + a.bytes, 0), status: measured(agents) } : all;
  let inside;
  return quietCard("records", "eye", [t("store.title"), h("em", {}, t("usage.view"))], sub(t(total.status === "complete" ? "usage.sub" : "usage.subLeast")), (box) => { inside = box; add(box, agents.map(agentRow)); }, null, {
    side: num(total),
    onfold: (now) => { if (now) { inside.replaceChildren(); add(inside, agents.map(agentRow)); } else { for (const p of panes) p.shut(); panes.clear(); } },
  });
}
