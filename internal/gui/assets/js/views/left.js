import { h, add, icon, button, toast } from "../dom.js";
import { t, agentName, reason, listing, sentences } from "../i18n.js";
import { size, tilde, day } from "../format.js";
import { store, hold, send } from "../store.js";
import { say, show } from "../deep.js";
import { onOther, ticks } from "../menu.js";
import { copy } from "../place.js";
import { left, units, clean, choose, tell, seeking } from "../left.js";
import { sheet } from "../sheet.js";
import * as model from "../model.js";

// What an agent left behind, as a model reads it from the files and from what
// was said about them. It can be wrong, so all of it goes to the recycle bin, and
// nothing is ticked for the user.
const base = (path) => path.split(/[\\/]/).filter(Boolean).pop() || path;
const folder = (path) => path.replace(/[\\/]*[^\\/]+[\\/]*$/, ""); // where it lies, "" for the project itself
const full = (path, lead, look = "") => h("span", { class: `path full ${look}`.trim(), title: path }, lead && h("em", {}, lead), (path.match(/[^\\/]+[\\/]*|[\\/]+/g) || []).flatMap((part) => [part, h("wbr")]));
const says = (error) => reason(error.replace(/^没有移入回收站: /, "")).join(" ");
const UNSURE = "没能确认放进了回收站，请打开回收站看一看";
const warned = (u) => (u.warning ? reason(u.warning).join(" ") : u.unsure ? reason(UNSURE).join(" ") : "");
export const free = () => units().filter((u) => !u.gone);
export const amount = (list) => list.reduce((sum, u) => sum + u.bytes, 0);

// No IDs or checkboxes. The folder is a location, not a proposed deletion.
export function reviewCard(quietCard, query) {
  const words = query.toLowerCase().split(/\s+/);
  const list = (left.state?.review || []).filter((r) => {
    if (!query) return true;
    const text = [r.path, r.peer, r.script, r.index, r.launcher, r.agent && agentName(r.agent), ...(r.names || [])].join(" ").toLowerCase();
    return words.every((w) => text.includes(w));
  });
  if (!list.length) return null;
  return quietCard("process-review", "eye", t("review.title"), t("review.sub", { n: list.length }), () => list.map((r) => {
    const title = t("review." + r.kind, { n: r.matched || r.names?.length }), when = [r.agent && agentName(r.agent), day(r.at)].filter(Boolean).join(" · ");
    const source = [r.launcher, r.script].filter(Boolean).map((p) => tilde(p)).join(" → ") || (!r.evidence && ["frames", "recordings"].includes(r.kind) && "FFmpeg");
    const proof = [r.protection && t("review." + r.protection), source, r.index && t("review.index", { name: base(r.index) }), r.sidecars && t("review.pairs", { n: r.sidecars }), r.evidence && t("review." + r.evidence), r.referenced && t("review.mentioned")].filter(Boolean).join(" · ");
    return h("div", { class: "item still" },
      h("div", { class: "what" }, h("span", { class: "name full" }, title, " · ", when), full(tilde(r.path)),
        proof && h("span", { class: "why full" }, proof),
        r.peer && full(tilde(r.peer), "↔ "),
        r.names && h("details", {}, h("summary", {}, t("review.files")), h("span", { class: "path full" }, r.names.join(" · ")))),
      h("button", { class: "tool", type: "button", title: t("act.explorer"), "aria-label": t("act.explorer"), onclick: () => show("left", r.path) }, icon("open", 15)),
      h("span", { class: "num" }, size(r.bytes)));
  }));
}

// In a few words: what it is, and what says that nobody needs it.
const WHAT = ["film", "undone", "download", "build", "tool", "newer", "trial", "old", "temp"], IDLE = ["unused", "untold", "unneeded"], WEEK = ["undone", "untouched"];
export function why(u, chosen) {
  if (u.why !== "left") {
    const keep = model.inside(u.root, u.keep), named = base(keep) === base(u.path) && folder(keep);
    return u.why === "unpacked" ? t("left.unpacked", { where: keep }) : named ? t("left.sameIn", { where: named }) : t("left.same", { where: keep });
  }
  const first = (list) => list.find((code) => u.signs?.includes(code)), is = first(WHAT), idle = first(IDLE);
  return [is && t("left.sign." + is), u.since ? rest(u, chosen) : idle && t("left.sign." + idle)].filter(Boolean).join(" · ");
}
// How long nobody has used the takes of a film. After a week without them it is the
// days of the calendar that say it.
const byWeek = (u) => WEEK.some((code) => u.signs.includes(code));
// Where something else speaks against it, the row says that instead.
const held = (u, chosen) => ["spoken", "offered", "unclear", "long", !chosen && "asked"].find((code) => u.signs.includes(code));
function rest(u, chosen) {
  const code = held(u, chosen);
  if (code) return t("left." + code);
  if (byWeek(u)) return t("left.untouched", { n: Math.floor((Date.now() - new Date(u.since)) / 864e5) });
  return t(u.days ? "left.calm" : "left.idle", { n: u.days });
}
const about = (u) => [u.path, u.since && t("left.since", { when: day(u.since) }), u.since && !byWeek(u) && !held(u) && t("left.counted")].filter(Boolean).join("\n");
// What was recorded for a film can only be recorded again.
const once = (u) => Boolean(u.signs?.includes("redo"));
const redo = (u) => once(u) && h("em", { class: "care" }, t("left.redo"));
// Which files still name it, so that anyone can tell whether these matter.
function named(u) {
  const names = (u.mentions || []).slice(0, 3), where = listing(names);
  return u.mentioned > 0 && names.length > 0 && h("span", { class: "why full" }, t("left.named", { where: u.mentioned > names.length ? t("left.etc", { where, n: u.mentioned }) : where }));
}
export const picked = () => free().filter((u) => left.picks.has(u.id));
export const ready = () => left.state?.status === "done" && store.state.run?.status !== "running";
const FEW = 8; // of each project, until someone asks for the rest
export const matching = (query) => units().filter((u) => query.toLowerCase().split(/\s+/).every((word) => u.path.toLowerCase().includes(word)));
// What the menu of a row says of a place. from: the row, reveal: how to get there,
// stays: the same for the copy that stays.
export const goTo = (path, from, reveal, stays) => [
  { icon: "open", text: t("act.explorer"), run: reveal },
  stays && { icon: "open", text: t("act.explorerOther"), run: stays },
  { icon: "copy", text: t("place.copy"), run: () => copy(path, from.querySelector(".path, .name") || from, "place.copiedWindows", "place.notCopied") }];

// One leftover. In the list of projects a dot keeps it in line with the rest.
function row(u, picked, dotted) {
  const name = base(u.path), where = model.inside(u.root, u.path), can = !u.gone, problem = u.gone ? warned(u) : "";
  const box = can ? h("input", { type: "checkbox", class: "box", "aria-label": t("deep.tick", { name: where }), onchange: () => { choose([u], box.checked); picked(); } }) : icon(problem ? "warn" : "check", 16);
  const guard = () => send("protect", { action: "add", path: u.path }).then(() => { left.kept.add(u.id); left.picks.delete(u.id); toast(t("protected.added")); tell(); }, () => {});
  const keep = h("button", { type: "button", class: "tool", title: t("act.protect"), "aria-label": t("act.protect"), onclick: guard }, icon("shield", 15));
  const seen = h("button", { type: "button", class: "tool", title: t("act.explorer"), "aria-label": t("act.explorer"), onclick: () => show("left", u.path) }, icon("open", 15));
  const other = onOther(where, (e) => [...goTo(u.path, e.currentTarget, () => show("left", u.path), u.keep && (() => show("left", u.keep))), ready() && { icon: "shield", text: t("act.protect"), run: guard }]);
  const line = h("div", { class: "item twin" + (can ? "" : " over still"), data: { row: u.id }, oncontextmenu: can && other, onclick: (e) => { if (can && !e.target.closest("button, input") && !box.disabled && ticks(e)) box.click(); } }, h("span", { class: "slot", ...(problem && { style: "color: var(--warn)" }) }, box), dotted && dot(),
    h("div", { class: "what" }, h("span", { class: "name full" }, name, can && redo(u)),
      h("span", { class: "path", title: about(u) }, [why(u), folder(where)].filter(Boolean).join(" · ")),
      can && named(u),
      u.gone && h("span", { class: "cover" + (problem ? " why" : "") }, problem || t("deep.inBin")),
      u.error && !u.gone && h("span", { class: "why full" }, t("deep.refused", { why: says(u.error) }))),
    can && h("div", { class: "tools" }, seen, keep),
    h("span", { class: "num" }, size(u.bytes), u.kind === "dir" && u.files > 0 && h("small", {}, t("records.files", { n: u.files }))));
  return { el: line, update: () => { if (can) { box.checked = left.picks.has(u.id); box.disabled = keep.disabled = !ready(); line.classList.toggle("still", box.disabled); } } };
}
const dot = () => h("i", { class: "dot", vars: { "--k": "var(--ink-3)" }, title: t("left.title") });

// What a box for several of them ticks: that of which another copy stays, and no
// more. The rest was guessed, so each of it is ticked by itself.
const together = (list) => list.filter((u) => u.why !== "left");

const note = () => h("p", { class: "left-note" }, t("left.note"));

// The largest of them, and a word that brings the rest.
function few(list, key, open, draw, refresh) {
  const small = list.slice(FEW), rest = open.has(key) || small.length < 2 ? [] : small;
  const more = rest.length > 0 && h("div", { class: "item still left-more" }, h("button", { type: "button", class: "more", onclick: () => { const fresh = rest.map(draw); open.add(key); more.replaceWith(...fresh); refresh(); fresh[0].querySelector("input, button")?.focus({ preventScroll: true }); } }, t("sheet.more", { n: rest.length })));
  return [list.filter((u) => !rest.includes(u)).map(draw), more];
}

// What a box stands for, and how much of it is ticked.
function counted(list) {
  const on = list.filter((u) => left.picks.has(u.id)), of = new Set([...together(list), ...on]);
  return { on: on.length, of: of.size };
}
function tally(box, list) {
  const { on, of } = counted(list);
  box.checked = on > 0 && on === of;
  box.indeterminate = on > 0 && on < of;
  box.disabled = !of || !ready();
  box.title = alone(list);
}
// Why a box can tick none of them.
const alone = (list) => (list.length && !counted(list).of ? t("left.single") : "");
const mark = (list, on) => choose(on ? together(list) : list, on);

// What was left behind in one project of the list, to be folded out. It is open
// from the start if eager is set. changed is called when something is ticked,
// and has to call update.
export function leftPart({ list, key, open, eager, changed }) {
  const lines = [], can = list.filter((u) => !u.gone), { lost, unsure } = model.binned(list);
  const all = h("input", { type: "checkbox", class: "box", "aria-label": t("left.all", { n: can.length }), onchange: () => { mark(can, all.checked); changed(); } });
  const line = (u) => { const r = row(u, changed, true); lines.push(r); return r.el; };
  const about = h("span", { class: lost.length || unsure.length ? "path full" : "path" });
  const update = () => {
    const { on } = counted(can);
    about.textContent = [can.length > 0 && t("left.count", { n: can.length }), on > 0 && t("bar.picked", { n: on }), lost.length > 0 && t("deep.destroyed", { n: lost.length }), unsure.length > 0 && t("deep.unsure", { n: unsure.length })].filter(Boolean).join(" · ");
    tally(all, can);
    for (const l of lines) l.update();
  };
  const unfold = "left open " + key, shut = "left shut " + key;
  const opened = !open.has(shut) && (eager || open.has(unfold));
  const inner = h("div", { class: "lines" }), el = h("div", { class: "left-part" + (opened ? " open" : ""), data: { row: "left " + key } });
  let built = false;
  const fill = () => { if (built) return; built = true; add(inner, [note(), few(list, "left " + key, open, line, update)]); };
  const turn = (now) => {
    if (now) { fill(); update(); }
    open.delete(now ? shut : unfold);
    open.add(now ? unfold : shut);
    head.setAttribute("aria-expanded", String(now));
    el.classList.toggle("open", now);
    inner.inert = !now;
  };
  const head = h("button", { type: "button", "aria-expanded": String(opened), onclick: () => turn(head.getAttribute("aria-expanded") !== "true") },
    dot(), h("span", { class: "what" }, h("span", { class: "name" }, t("left.title")), about), h("span", { class: "num" }, can.length ? size(amount(can)) : ""), icon("chevron", 16));
  inner.inert = !opened;
  if (opened) fill();
  add(el, [h("div", { class: "left-head" }, can.length ? all : h("span", { class: "box none", "aria-hidden": "true" }), head), h("div", { class: "fold" }, inner)]);
  return {
    el, count: can.length, bytes: amount(can), update,
    open: ready, // for another choice
    all: () => (ready() || seeking() ? can.length : 0),
    free: () => (ready() || seeking() ? counted(can).of : 0),
    on: () => (ready() || seeking() ? counted(can).on : 0),
    why: () => alone(can),
    mark: (on) => { if (ready()) mark(can, on); },
  };
}

// The card for all projects. Where the projects of the list hold the leftovers,
// it only says how the search for them goes.
export function leftCard(ui) {
  const el = h("section", { class: "card", data: { row: "left" } });
  let rows = [], seen = "", live = null;
  const shown = () => (ui.apart ? matching(ui.query) : []);
  const picks = () => { refresh(); ui.changed(); };
  const line = (u) => { const r = row(u, picks); rows.push(r.update); return r.el; };

  function build() {
    const d = left.state, list = shown(), open = list.filter((u) => !u.gone), all = units(), gone = model.binned(all), stuck = all.filter((u) => u.error && !u.gone).length, warned = d?.warnings || [];
    const busy = left.error || d?.status !== "done", remaining = all.filter((u) => !u.gone).length;
    const issues = Boolean(warned.length || gone.lost.length || gone.unsure.length || stuck || d?.status === "error");
    // Nothing to say but that they are found, and they are shown elsewhere.
    el.hidden = !busy && !warned.length && !gone.count && !gone.lost.length && !gone.unsure.length && !stuck && all.length > 0 && !list.length;
    const total = h("span", { class: "num" }, open.length ? size(amount(open)) : "");
    const words = h("span", { class: list.length && !issues ? "path" : "path full" });
    rows = [];
    live = () => {
      const run = left.state?.run, on = open.filter((u) => left.picks.has(u.id));
      const outcome = [
        gone.count > 0 && t("left.gone", { n: gone.count, size: size(gone.bytes) }),
        gone.lost.length > 0 && t("deep.destroyed", { n: gone.lost.length }),
        gone.unsure.length > 0 && t("deep.unsure", { n: gone.unsure.length }),
        stuck > 0 && t("deep.notMoved", { n: stuck }),
      ];
      words.textContent = left.error ? say(left.error)
        : !d || d.status === "reading" ? t("left.reading")
        : d.status === "cleaning" && !run?.current && !run?.done ? t("left.again")
        : d.status === "cleaning" ? `${t("deep.moving")} · ${t("run.progress", { done: run?.done || 0, total: run?.total || 0 })}`
        : d.status === "error" ? [...outcome, reason(d.error || "").join(" ")].filter(Boolean).join(" · ")
        : [on.length ? t("bar.picked", { n: on.length }) : open.length ? t("left.count", { n: open.length }) : !ui.apart && remaining ? t("left.placed", { n: remaining }) : gone.count || gone.lost.length || gone.unsure.length || stuck || warned.length ? "" : t("left.none"), ...outcome, warned.map((text) => reason(text).join(" ")).join(" ")].filter(Boolean).join(" · ");
    };
    const failed = left.error || d?.status === "error", retry = failed && button(t("act.retry"), ui.retry);
    const team = h("span", { class: "team none", "aria-hidden": "true" }, icon("box", 18)), what = h("span", { class: "what" }, h("span", { class: "name" }, t("left.title")), words);
    el.replaceChildren();
    if (!list.length) {
      return add(el, [h("div", { class: "group-row" }, h("span", { class: "box none", "aria-hidden": "true" }), h("div", { class: "group-head" }, team, what, retry))]);
    }
    const box = h("input", { type: "checkbox", class: "box", "aria-label": t("left.all", { n: open.length }), onchange: () => { mark(open, box.checked); picks(); } });
    const inner = h("div", { class: "items" }), opened = ui.open.has("left"), wrap = h("div", { class: "group" + (opened ? " open" : "") });
    let built = false;
    const fill = () => {
      if (built) return;
      built = true;
      const by = Map.groupBy ? Map.groupBy(list, (u) => u.root) : list.reduce((m, u) => m.set(u.root, [...(m.get(u.root) || []), u]), new Map());
      const groups = [...by].sort((a, b) => amount(b[1]) - amount(a[1]));
      const block = ([root, mine]) => [h("div", { class: "item still left-root" }, h("span", { class: "name", title: root }, tilde(root)), h("span", { class: "num" }, size(amount(mine.filter((u) => !u.gone))))), few(mine, "left " + root, ui.open, line, refresh)];
      add(inner, [note(), groups.map(block)]);
    };
    const head = h("button", { type: "button", class: "group-head", "aria-expanded": String(opened), onclick: () => {
      const now = head.getAttribute("aria-expanded") !== "true";
      if (now) { fill(); refresh(); ui.open.add("left"); } else ui.open.delete("left");
      head.setAttribute("aria-expanded", String(now));
      wrap.classList.toggle("open", now);
      inner.inert = !now;
    } }, team, what, total, icon("chevron", 16));
    rows.push(() => tally(box, open));
    inner.inert = !opened;
    if (opened) fill();
    add(wrap, [h("div", { class: "group-row" }, box, head, retry), h("div", { class: "fold" }, inner)]);
    el.append(wrap);
  }

  function refresh() {
    for (const update of rows) update();
    live?.();
  }

  function draw() {
    const d = left.state;
    const shape = JSON.stringify([d?.id, d?.status, d?.error, d?.warnings, left.error?.code, ui.query, units().map((u) => [u.id, u.gone, u.error, u.warning, u.unsure])]);
    if (shape !== seen) { seen = shape; const at = el.contains(document.activeElement); build(); if (at && !el.contains(document.activeElement)) el.querySelector("button, input")?.focus({ preventScroll: true }); }
    refresh();
  }
  draw();
  return { el, draw };
}

// What goes, and that a model may be wrong about it.
export function confirmLeft(from) {
  const { id } = left.state, list = picked(), bytes = amount(list), guesses = list.filter((u) => u.why === "left"), copies = list.length - guesses.length, takes = list.filter(once);
  const { title, body, foot, close } = sheet(hold(), from);
  title.textContent = t("deep.ask", { n: list.length, size: size(bytes) });
  add(body, [
    guesses.length > 0 && h("section", { class: "way care" }, h("p", {}, sentences(t("left.mayErr", { n: guesses.length }), takes.length > 0 && t("left.redoes", { n: takes.length, size: size(amount(takes)) })))),
    h("section", { class: "way" }, h("div", { class: "way-head" }, h("h3", {}, t("deep.toBin")), h("span", { class: "num" }, size(bytes))), h("p", {}, t("deep.binWhy")), h("p", {}, t(copies ? "deep.recheck" : "left.recheck")),
      h("ul", { class: "paths tall pairs" }, list.map((u) => h("li", {}, h("div", { class: "pair" }, h("div", { class: "what" }, full(u.path), h("span", { class: "path full" }, [why(u, true), once(u) && t("left.redo")].filter(Boolean).join(" · ")), named(u)), h("span", { class: "num" }, size(u.bytes))))))),
  ]);
  const cancelled = button(t("act.cancel"), close);
  const yes = button(t("deep.toBin"), async () => {
    yes.disabled = true;
    try { await clean(id, list.map((u) => u.id)); close(); }
    catch (error) {
      yes.disabled = error.code === "gone";
      foot.querySelector(".foot-error")?.remove();
      foot.prepend(h("span", { class: "foot-error", role: "alert" }, say(error)));
    }
  }, { kind: "danger" });
  foot.append(cancelled, yes);
  cancelled.focus(); // Return must not start it, and neither may the second half of a double click.
  yes.style.pointerEvents = "none";
  setTimeout(() => { yes.style.pointerEvents = ""; }, 400);
}
