import { h, add, icon, mark, button } from "../dom.js";
import { t, reason } from "../i18n.js";
import { size, sizeParts, tilde } from "../format.js";
import { store, hold } from "../store.js";
import { deep, look, start, cancel, clean, say, show } from "../deep.js";
import { onOther, ticks } from "../menu.js";
import { goTo } from "./left.js";
import { folderForm } from "../folder.js";
import { sheet } from "../sheet.js";
import { count as countTo, countFigure } from "../motion.js";
import * as model from "../model.js";

// Compares everything in one folder. Nothing here is ever ticked for the user,
// and what goes is always shown next to what stays.
export async function check(path) {
  await start(path);
  if (location.hash !== "#deep") location.hash = "deep";
}

const PHASES = ["walk", "archives", "read", "compare", "mentions"];
const phase = (d) => t("deep.phase." + (PHASES.includes(d.phase) ? d.phase : "walk"));
const left = (d) => (d.units || []).filter((u) => !u.gone);
const WHYS = ["earlier", "unclear", "renamed", "unpacked", "packed", "equal", "inside", "aside"];
const why = (u) => (WHYS.includes(u.why) ? t("deep.why." + u.why) : "");
// There is a result to look at, even when cleaning up stopped part way.
const settled = (d) => d?.status === "done" || (d?.status === "error" && d.units?.length > 0);
const says = (error) => reason(error.replace(/^没有移入回收站: /, "")).join(" ");
const base = (path) => path.split(/[\\/]/).filter(Boolean).pop() || path;
const UNSURE = "没能确认放进了回收站，请打开回收站看一看";
const warned = (u) => (u.warning ? reason(u.warning).join(" ") : u.unsure ? reason(UNSURE).join(" ") : "");

// One line on the clean-up page: the way in, and how a check is getting on.
export function deepCard() {
  const name = h("span", { class: "name" }), sub = h("span", { class: "path full" });
  const go = button(t("deep.choose"), () => { location.hash = "deep"; });
  const draw = () => {
    const d = deep.state, n = d ? left(d).length : 0, { lost, unsure } = model.binned(d?.units);
    const bad = [lost.length > 0 && t("deep.destroyed", { n: lost.length }), unsure.length > 0 && t("deep.unsure", { n: unsure.length }), d?.status === "error" && !lost.length && !unsure.length && t("run.stopped")].filter(Boolean).join(" · ");
    const done = n ? [t("deep.count", { n }), bad].filter(Boolean).join(" · ") : d?.units?.length ? (bad || t("deep.allDone")) : t("deep.none");
    const words = d?.status === "reading" ? [t("deep.reading", { name: d.name }), phase(d), t("deep.watch")]
      : d?.status === "cleaning" ? [`${t("deep.title")} · ${d.name}`, t("deep.moving"), t("deep.watch")]
      : d?.status === "error" && !settled(d) ? [`${t("deep.title")} · ${d.name}`, t("deep.failed"), t("deep.show")]
      : settled(d) ? [`${t("deep.title")} · ${d.name}`, done, t("deep.show")]
      : [t("deep.title"), t("deep.sub"), t("deep.choose")];
    [name, sub, go.firstChild].forEach((el, i) => { if (el.textContent !== words[i]) el.textContent = words[i]; });
  };
  draw();
  const head = h("div", { class: "group-head" }, h("span", { class: "team none", "aria-hidden": "true" }, icon("copy", 18)), h("div", { class: "what" }, name, sub), go);
  return { el: h("section", { class: "card", data: { row: "deep" } }, h("div", { class: "group-row" }, h("span", { class: "box none", "aria-hidden": "true" }), head)), draw };
}

export function deepView() {
  const column = h("div", { class: "column" }), dock = h("div", { class: "dock", hidden: true });
  const el = h("main", { class: "view clean deep", id: "view", tabindex: "-1" }, column, dock);
  let rows = [], parts = [], live = null, seen = "", listed = "";

  // Every place is written out in full: the end of a path is what tells two
  // copies apart. It breaks after a folder where it can.
  const rel = (path) => { const { root } = deep.state; return path === root ? t("deep.itself") : model.inside(root, path); };
  const full = (path, lead, look = "path") => h("span", { class: look + " full", title: path }, lead && h("em", {}, lead), (rel(path).match(/[^\\/]+[\\/]*|[\\/]+/g) || []).flatMap((part) => [part, h("wbr")]));
  const spot = (text = "") => model.inside(deep.state.root, text);
  const block = (title, sub, ...rest) => h("section", { class: "block" }, h("div", { class: "block-head" }, h("h2", {}, title), sub && h("p", {}, sub)), rest);
  const figure = (bytes) => { const [n, unit] = sizeParts(bytes); return h("p", { class: "figure" }, h("strong", {}, n), h("span", {}, unit)); };

  function bar() {
    const d = deep.state, back = deep.choosing && settled(d);
    return h("div", { class: "deepbar" },
      h("button", { type: "button", class: "btn quiet back", onclick: () => { if (back) { deep.choosing = false; draw(); } else location.hash = "clean"; } }, icon("chevron", 15), h("span", {}, t(back ? "deep.toResult" : "deep.back"))),
      h("span", { class: "gap" }),
      settled(d) && !deep.choosing && [button(t("deep.again"), () => start(d.root).catch(() => {}), { kind: "quiet" }), button(t("deep.other"), () => { deep.choosing = true; draw(); }, { kind: "quiet" })]);
  }

  // Which folder: any path, or one AJK already knows.
  function chooser() {
    const roots = store.state.settings?.roots || [];
    return [block(t("deep.pick"), t("deep.pickSub"), h("div", { class: "card" }, folderForm("deep-path", t("deep.go"), start),
      roots.map((r) => h("div", { class: "setting" }, h("div", { class: "what" }, h("span", { class: "name", title: r.path }, tilde(r.path))),
        h("button", { type: "button", class: "btn plain", "aria-label": `${t("deep.go")} ${r.path}`, onclick: () => start(r.path).catch(() => {}) }, t("deep.go"))))))];
  }

  function progress() {
    const d = deep.state, step = h("p", { class: "headline", "aria-live": "polite" }), amount = h("span", { class: "num" }), fill = h("i");
    const track = h("div", { class: "progress", role: "progressbar", "aria-label": t("deep.reading", { name: d.name }) }, fill);
    const stop = button(t("act.cancel"), () => { stop.disabled = true; cancel().catch(() => { stop.disabled = false; }); });
    live = () => {
      const now = deep.state, known = now.total > 0, share = known ? Math.min(100, (now.done / now.total) * 100) : 0;
      if (step.textContent !== phase(now)) step.textContent = phase(now);
      amount.textContent = known ? `${size(now.done)} / ${size(now.total)}` : now.done ? size(now.done) : "";
      track.classList.toggle("endless", !known);
      fill.style.width = known ? share + "%" : "";
      if (known) track.setAttribute("aria-valuenow", Math.round(share)); else track.removeAttribute("aria-valuenow");
    };
    return h("section", { class: "summary working" }, h("div", { class: "lead" }, h("p", { class: "label" }, t("deep.reading", { name: d.name })), step, h("p", { class: "sub" }, amount, h("span", {}, t("scan.note")))),
      h("div", { class: "actions" }, stop, h("div", { class: "face busy" }, mark(56))), track);
  }

  function moving() {
    const number = h("strong"), unit = h("span"), done = h("span", { class: "num" }), now = h("span", { class: "path" }), fill = h("i");
    live = () => {
      const run = deep.state.run || { done: 0, total: 0, bytes: 0 };
      countFigure(number, unit, model.binned(deep.state.units).bytes);
      done.textContent = t("run.progress", { done: run.done, total: run.total });
      now.textContent = run.current ? rel(run.current) : "";
      fill.style.width = (run.total ? (run.done / run.total) * 100 : 0) + "%";
    };
    return h("section", { class: "summary working" }, h("div", { class: "lead" }, h("p", { class: "label" }, t("deep.moving")), h("p", { class: "figure" }, number, unit), h("p", { class: "sub" }, done, now)),
      h("div", { class: "face busy" }, mark(56)), h("div", { class: "progress", role: "progressbar", "aria-label": t("deep.moving") }, fill));
  }

  // Everything this check has led to so far, so it still adds up after a second go.
  function outcome() {
    const { units, error } = deep.state, { count, bytes, lost, unsure } = model.binned(units), failed = units.filter((u) => u.error && !u.gone), bad = lost.length + unsure.length;
    // After a reload nobody knows which of two was refused, so both are named.
    const sides = (u) => (u.gone || deep.tried.has(u.id) || !u.alt ? [u.gone || deep.tried.get(u.id) || "path"] : ["path", "keep"]);
    const listed = (words, list, why) => list.length > 0 && h("div", { class: "failures" }, h("h3", {}, words), h("ul", { class: "paths tall" }, list.map((u) => h("li", {}, sides(u).map((which) => full(u[which])), why && h("span", { class: "why" }, says(u.error))))));
    return h("section", { class: "summary finished" },
      h("div", { class: "lead" }, h("p", { class: "label" + (count ? " good" : "") }, count ? t("deep.inBin") : failed.length && !bad ? t("deep.movedNone") : ""),
        count ? figure(bytes) : h("p", { class: "headline" }, lost.length ? t("deep.destroyed", { n: lost.length }) : unsure.length ? t("deep.unsure", { n: unsure.length }) : failed.length ? t("deep.notMoved", { n: failed.length }) : t("run.stopped")),
        h("p", { class: "sub" }, count > 0 && [h("span", {}, t("list.items", { n: count })), h("span", {}, t("deep.binWhy"))], error && h("span", { class: "why full" }, reason(count + bad + failed.length ? error : error.replace(/^清理中途停止: /, "")).join(" ")))),
      h("div", { class: "face" + (count && !bad ? " happy" : "") }, mark(56)),
      listed(t("deep.destroyed", { n: lost.length }), lost), listed(t("deep.unsure", { n: unsure.length }), unsure), listed(t("deep.notMoved", { n: failed.length }), failed, true));
  }

  function overview() {
    const d = deep.state, sure = left(d).filter((u) => !u.choice), open = left(d).length - sure.length, looked = t("deep.looked", { n: d.files, size: size(d.bytes) });
    if (!d.units?.length) return h("section", { class: "summary first" }, h("div", { class: "face nap" }, mark(56)), h("p", { class: "headline" }, t("deep.none")), h("p", { class: "sub" }, h("span", {}, d.name), h("span", {}, looked)), h("p", { class: "sub" }, t("deep.noneWhy")));
    return h("section", { class: "summary finished" }, h("div", { class: "lead" }, h("p", { class: "label" }, sure.length ? t("deep.extra", { name: d.name }) : d.name),
      sure.length ? figure(sure.reduce((sum, u) => sum + u.bytes, 0)) : h("p", { class: "headline" }, open ? t("deep.onlyOpen", { n: open }) : t("deep.allDone")),
      h("p", { class: "sub" }, sure.length > 0 && h("span", {}, t("deep.sure", { n: sure.length })), sure.length > 0 && open > 0 && h("span", {}, t("deep.open", { n: open })), h("span", {}, looked))),
      h("div", { class: "face" }, mark(56)));
  }

  const failure = (words, text, retry) => h("section", { class: "summary first" }, h("div", { class: "face" }, mark(56)), h("p", { class: "headline" }, words), h("p", { class: "sub" }, h("span", {}, text), deep.state?.root && h("span", { class: "full" }, deep.state.root)), button(t("act.retry"), retry, { kind: "ink" }));
  const opening = () => h("section", { class: "summary" }, h("div", { class: "lead" }, h("p", { class: "headline" }, t("deep.head")), h("p", { class: "sub" }, t("deep.headWhy"))));

  // Said where it is known. Its absence is explained, never taken for a yes.
  function mentions(s) {
    if (!s.mentioned) return null;
    const rest = s.mentions.slice(1);
    const box = h("span", { class: "why full" }, t("deep.mentioned", { n: s.mentioned, where: spot(s.mentions[0]) }));
    const more = rest.length > 0 && h("button", { type: "button", class: "more", onclick: () => { more.remove(); add(box, rest.map((text) => h("span", {}, spot(text)))); } }, t("deep.moreMentions"));
    return add(box, [" ", more]);
  }

  const pick = (list, on) => {
    for (const [u, which] of list) {
      if (!on) { if (deep.picks.get(u.id) === which) deep.picks.delete(u.id); }
      else if (!now(u).gone && !model.clash(deep.state.units, deep.picks, u, which)) deep.picks.set(u.id, which);
    }
    refresh();
  };

  // The rows outlive an answer. This is what the last one says about a unit.
  const now = (u) => deep.state.units.find((x) => x.id === u.id) || u;
  const refusal = (u) => { const { error, gone } = now(u); return error && !gone ? t("deep.refused", { why: says(error) }) : ""; };

  // One of the two places. lone: the other one is only named below it.
  function line(u, which, lone) {
    const s = model.side(u, which), can = which === "path" || u.alt;
    const box = h("input", { type: "checkbox", class: "box", "aria-label": t("deep.tick", { name: rel(s.path) }), onchange: () => pick([[u, which]], box.checked) });
    const slot = h("span", { class: "slot" }), note = h("span", { class: "cover" }), refused = h("span", { class: "why full" });
    const row = h("div", { class: "item twin", oncontextmenu: onOther(rel(s.path), (e) => goTo(s.path, e.currentTarget, () => show("deep", s.path), lone && (() => show("deep", u.keep)))), onclick: (e) => { if (e.target.closest("button, input") || !box.isConnected || box.disabled || !ticks(e)) return; box.click(); } }, slot,
      h("div", { class: "what" }, h("span", { class: "name full" }, base(s.path), h("em", {}, t("deep.kind." + (["dir", "archive"].includes(s.kind) ? s.kind : "file")))),
        rel(s.path) !== base(s.path) && full(s.path), lone && full(u.keep, t("deep.stays"), "path stays"), lone && why(u) && h("span", { class: (u.why === "packed" ? "why" : "path") + " full" }, why(u)), mentions(s), note, lone && refused),
      h("span", { class: "num" }, s.bytes > 0 && size(s.bytes), s.kind === "dir" && s.files > 0 && h("small", {}, t("records.files", { n: s.files }))));
    rows.push({ update: () => {
      const item = now(u), { gone } = item, problem = warned(item), picked = deep.picks.get(u.id), here = gone === which, block = !gone && can && picked !== which && model.clash(deep.state.units, deep.picks, u, which);
      const sign = here ? (problem ? "warn" : "gone") : gone || !can ? "none" : "box";
      if (slot.dataset.sign !== sign) {
        slot.dataset.sign = sign;
        slot.replaceChildren(sign === "gone" ? icon("check", 16) : sign === "warn" ? icon("warn", 16) : sign === "box" ? box : h("span", { class: "box none", "aria-hidden": "true" }));
        slot.style.color = sign === "warn" ? "var(--warn)" : "";
      }
      box.checked = picked === which;
      box.disabled = deep.state.status !== "done" || Boolean(block);
      row.classList.toggle("over", here);
      row.classList.toggle("still", sign !== "box" || box.disabled);
      note.textContent = here ? (problem || t("deep.inBin")) : gone ? (lone ? "" : t("deep.stayed")) : block ? t("deep.clash", { name: base(block.path) }) : lone ? "" : picked && picked !== which ? t("deep.stays") : !can ? t("deep.onlyStays") : "";
      note.classList.toggle("why", Boolean(block || (here && problem)));
      refused.textContent = refusal(u);
    } });
    return row;
  }

  function sureCard(units) {
    const box = h("input", { type: "checkbox", class: "box", "aria-label": t("deep.all", { n: units.length }), onchange: () => pick(units.map((u) => [u, "path"]), box.checked) });
    const words = h("span", { class: "name" }), amount = h("span", { class: "num" });
    const head = h("div", { class: "item twin all", onclick: (e) => { if (e.target !== box && !box.disabled && ticks(e)) box.click(); } }, h("span", { class: "slot" }, box), h("div", { class: "what" }, words), amount);
    rows.push({ update: () => {
      const free = units.filter((u) => !now(u).gone), on = free.filter((u) => deep.picks.has(u.id)).length;
      words.textContent = free.length ? t("deep.all", { n: free.length }) : t("deep.allDone");
      amount.textContent = free.length ? size(free.reduce((sum, u) => sum + u.bytes, 0)) : "";
      box.checked = on > 0 && on === free.length;
      box.indeterminate = on > 0 && on < free.length;
      box.disabled = deep.state.status !== "done" || !free.length;
      head.classList.toggle("still", box.disabled);
    } });
    return h("div", { class: "card" }, units.length > 1 && head, units.map((u) => line(u, "path", true)));
  }

  function duo(u) {
    const refused = h("span", { class: "why full" });
    rows.push({ update: () => { refused.textContent = refusal(u); } });
    return h("div", { class: "duo", role: "group", "aria-label": `${base(u.path)}: ${why(u)}` }, h("p", { class: "duo-why" }, why(u), refused), line(u, "path"), line(u, "keep"));
  }

  function lists() {
    const d = deep.state, units = d.units || [], sure = units.filter((u) => !u.choice), open = units.filter((u) => u.choice), places = d.places || [], notes = d.warnings || [];
    rows = [];
    return [
      notes.length > 0 && h("section", { class: "failures" }, h("h3", {}, t("deep.notes")), h("ul", { class: "paths tall" }, notes.map((text) => h("li", {}, h("span", { class: "path full" }, reason(text).join(" ")))))),
      sure.length > 0 && block(t("deep.sureTitle"), t("deep.sureSub"), sureCard(sure)),
      open.length > 0 && block(t("deep.openTitle"), t("deep.openSub"), h("div", { class: "card" }, open.map(duo))),
      places.length > 0 && block(t("deep.placesTitle"), t("deep.placesSub"), h("div", { class: "card" }, places.map((p) =>
        h("div", { class: "item twin still", oncontextmenu: onOther(p.path, (e) => goTo(p.path, e.currentTarget, () => show("deep", p.path))) }, h("div", { class: "what" }, full(p.path, "", "name"), p.type && h("span", { class: "path" }, t("deep.mostly", { type: p.type, share: Math.round(p.share * 100) }))), h("div", { class: "tools" }, h("button", { type: "button", class: "tool", title: t("act.explorer"), "aria-label": t("act.explorer"), onclick: () => show("deep", p.path) }, icon("open", 15))), h("span", { class: "num" }, size(p.bytes)))))),
    ].filter(Boolean);
  }

  const label = h("span", { class: "dock-label" }), amount = h("strong", { class: "num" });
  const go = button(t("deep.toBinAsk"), confirm, { kind: "ink" });
  const none = button(t("bar.clear"), () => { deep.picks.clear(); refresh(); }, { kind: "quiet" });
  dock.append(h("div", { class: "dock-in" }, label, amount, h("span", { class: "gap" }), none, go));

  const chosen = () => (deep.state?.units || []).filter((u) => !u.gone && deep.picks.has(u.id)).map((u) => { const which = deep.picks.get(u.id); return { u, which, goes: model.side(u, which), stays: model.side(u, model.other(which)) }; });
  const sum = (list) => list.reduce((all, c) => all + c.goes.bytes, 0);

  function refresh() {
    for (const row of rows) row.update();
    const list = chosen();
    dock.hidden = !(rows.length && deep.state.status === "done" && left(deep.state).length);
    label.textContent = list.length ? t("bar.picked", { n: list.length }) : t("bar.none");
    countTo(amount, sum(list), (v) => { amount.textContent = v ? size(v) : ""; }, { ms: 220, from: list.length ? undefined : 0 });
    go.disabled = none.disabled = !list.length;
  }

  // What goes, what stays for it, and what that does not promise.
  function confirm() {
    const list = chosen(), bytes = sum(list), named = list.filter((c) => c.goes.mentioned > 0).length;
    const { title, body, foot, close } = sheet(hold());
    title.textContent = t("deep.ask", { n: list.length, size: size(bytes) });
    add(body, [
      h("section", { class: "way" + (named ? " care" : " kept") }, named > 0 && h("p", {}, t("deep.named", { n: named })), named < list.length && h("p", {}, t(named ? "deep.unnamedRest" : "deep.unnamed"))),
      h("section", { class: "way" }, h("div", { class: "way-head" }, h("h3", {}, t("deep.toBin")), h("span", { class: "num" }, size(bytes))), h("p", {}, t("deep.binWhy")), h("p", {}, t("deep.recheck")),
        h("ul", { class: "paths tall pairs" }, list.map((c) => h("li", {}, h("div", { class: "pair" }, h("div", { class: "what" }, full(c.goes.path, t("deep.goes")), full(c.stays.path, t("deep.stays")), c.goes.mentioned > 0 && h("span", { class: "why full" }, t("deep.mentioned", { n: c.goes.mentioned, where: spot(c.goes.mentions[0]) }))), h("span", { class: "num" }, size(c.goes.bytes))))))),
    ]);
    const cancelled = button(t("act.cancel"), close);
    const yes = button(t("deep.toBin"), async () => {
      yes.disabled = true;
      try { await clean(list.map(({ u, which }) => ({ id: u.id, side: which }))); close(); el.scrollTo({ top: 0, behavior: "smooth" }); }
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

  function draw() {
    const d = deep.state, status = d?.status;
    const page = !d ? (deep.error ? "lost" : "") : status === "reading" ? "read" : deep.choosing || status === "idle" ? "pick" : status === "error" && !d.units?.length ? "error" : "list";
    const what = [page, d?.id, page !== "list" && page !== "read" && page !== "" && JSON.stringify(store.state.settings?.roots)].join();
    const shape = [what, status, d?.error, deep.choosing, status !== "cleaning" && d?.run ? JSON.stringify(d.units?.map((u) => [u.id, u.gone, u.error, u.warning, u.unsure])) : ""].join();
    if (shape !== seen) {
      const at = el.scrollTop, held = el.contains(document.activeElement);
      if (what !== listed) { rows = []; parts = page === "list" ? lists() : ["pick", "error"].includes(page) ? chooser() : []; }
      seen = shape;
      live = null;
      column.replaceChildren();
      const again = () => start(d.root).catch(() => {});
      const top = { "": () => null, lost: () => failure(t("deep.lost"), say(deep.error), look), pick: opening, read: progress, error: () => failure(t("deep.failed"), d.error ? reason(d.error).join(" ") : "", again),
        list: () => (status === "cleaning" ? moving() : d.run ? outcome() : overview()) }[page]();
      add(column, [bar(), top, parts]);
      el.scrollTop = what === listed ? at : 0;
      listed = what;
      if (held && !el.contains(document.activeElement)) el.focus({ preventScroll: true });
    }
    live?.();
    refresh();
  }

  return { el, update: (change) => { if (change.deep || change.full) draw(); }, shown() { draw(); look(); } };
}
