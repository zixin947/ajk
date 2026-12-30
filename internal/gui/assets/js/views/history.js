import { h, add, icon, mark, button, toast } from "../dom.js";
import { t, reason } from "../i18n.js";
import { size, sizeParts, clock, tilde } from "../format.js";
import { store, send, load, busy } from "../store.js";
import { growth } from "../trend.js";
import { left, unsure } from "../place.js";

function account(item,result) {
  const before = item.unestimated ? t("his.pendingEstimate") : t("his.selectedEstimate", {before:size(item.plannedBytes)});
  return result.error || result.skipped ? before : t("his.amounts", {before, after:size(result.bytes)});
}

export function historyView() {
  const column = h("div", { class: "column" });
  const el = h("main", { class: "view", id: "view" }, column);
  const open = new Set();
  let seen = "";

  // One that is still going on has an item without a result too, for a moment.
  const live = (run) => store.state.run?.status === "running" && store.state.run.runId === run.runId;

  // What was read last, so that a run drawn again is not blank first, and the
  // open ones with how to read them again.
  const read = new Map(), looks = new Map();
  function detail(run, box, failed) {
    let shown = null, turn = 0;
    const show = (data) => {
      const items = (data.items || []).filter((i) => i.path || i.kind === "branch");
      const loose = live(run) ? [] : items.filter((i) => i.pending);
      box.replaceChildren();
      if (loose.length) add(box, [h("div", { class: "item still ask" }, h("div", { class: "what" }, h("span", { class: "name" }, t("his.pendingTitle", { n: loose.length })), h("p", { class: "say" }, t("his.pendingWhy")))), loose.map(unsure)]);
      add(box, items.length ? items.filter((i) => !loose.includes(i)).map((i) => {
        // Cut short, but known by now. Its error only says that nobody knew then.
        const known = i.settled && ({ untouched: "his.untouched", gone: "his.gone", replaced: "his.replaced", cache: "his.cache" }[i.settled] || "his.unclear");
        const r = i.result || i, bad = r.error && !r.skipped && !i.pending && !i.settled, byBin = ["duplicate", "leftover"].includes(i.kind);
        return h("div", { class: "item still" + (bad ? " bad" : "") }, h("div", { class: "what" }, h("span", { class: "path", title: i.path || i.repo }, i.kind === "branch" ? `${t("his.branch", { name: i.branch || i.name })} · ${tilde(i.repo || "")}` : (byBin ? `${t("kind." + i.kind)} · ` : "") + tilde(i.path)), known && h("p", { class: "say" }, t(known)),
          store.state.platform==="darwin" && Number.isFinite(i.plannedBytes) && !i.pending && !known && h("p",{class:"say"},
            account(i,r),
            !r.error && !r.bytes && " "+t("his.noDrop")), (i.settled ? i.settled === "gone" : !r.error) && i.restoreCommand && h("span", { class: "path restore", title: i.restoreDir }, i.restoreDir ? t("list.restoreIn", { cmd: i.restoreCommand, dir: tilde(i.restoreDir) }) : t("list.restore", { cmd: i.restoreCommand })), bad && h("span", { class: "why", title: r.stagingPath && r.error }, reason(r.error).join(" ")), bad && r.stagingPath && left(i, r.stagingPath), byBin && !r.error && r.warning && h("span", { class: "why" }, reason(r.warning).join(" ")), r.skipped && h("p", { class: "say" }, t("his.skipped", { why: reason(r.error || "").join(" ") })), i.pending && h("p", { class: "say" }, t("run.title"))), h("span", { class: "num" }, Number.isFinite(i.plannedBytes) || r.error || i.settled || i.kind === "branch" ? "" : size(r.bytes)));
      }) : [h("p", { class: "loading" }, t("his.noDetail"))]);
      shown = JSON.stringify(data.items);
    };
    return () => {
      const mine = ++turn;
      if (shown === null) { if (read.has(run.runId)) show(read.get(run.runId)); else box.replaceChildren(h("p", { class: "loading" }, "…")); }
      send("history/detail", { runId: run.runId }, { quiet: true }).then((data) => {
        if (mine !== turn) return;
        if (!live(run)) read.set(run.runId, data);
        if (JSON.stringify(data.items) !== shown) show(data); // the same again leaves the page, and the keyboard, alone
      }, () => {
        if (mine !== turn) return;
        failed();
        if (shown === null) box.replaceChildren(h("p", { class: "loading" }, t("err.http")));
      });
    };
  }

  function draw() {
    const runs = store.state.history || [];
    const { historyError: broken, trend } = store.state;
    const review = store.reviewRun;
    store.reviewRun = "";
    const key = JSON.stringify([review,runs, broken, trend, store.state.result?.usage?.usageId, busy(), document.documentElement.lang]);
    if (key === seen) return;
    seen = key;
    looks.clear();
    column.replaceChildren();
    // With something to compare, what grew comes first and the runs follow it.
    const grown = trend ? growth(trend) : [];
    column.append(...grown);
    const block = (sub, ...rest) => h("section", { class: "block" }, h("div", { class: "block-head" }, h("h2", {}, t("his.title")), sub && h("p", {}, sub)), rest);
    if (grown.length && (broken || !runs.length)) {
      column.append(block("", h("div", { class: "card empty" }, h("p", {}, t(broken ? "his.broken" : "his.empty")), h("p", { class: "sub" }, t(broken ? "his.brokenSub" : "his.emptySub")), broken && h("p", { class: "why" }, broken))));
      return;
    }
    if (broken) {
      column.append(h("section", { class: "summary first" }, h("div", { class: "face" }, mark(56)), h("p", { class: "headline" }, t("his.broken")), h("p", { class: "sub" }, t("his.brokenSub")), h("p", { class: "why" }, broken)));
      return;
    }
    if (!runs.length) {
      column.append(h("section", { class: "summary first" }, h("div", { class: "face" }, mark(56)), h("p", { class: "headline" }, t("his.empty")), h("p", { class: "sub" }, t("his.emptySub"))));
      return;
    }
    const freed = runs.reduce((sum, r) => sum + r.bytes, 0), [n, unit] = sizeParts(freed), count = { n: runs.length };
    // Everything in it was left alone. A 0 would read as if cleaning had failed.
    const idle = (run) => run.skipped > 0 && !run.success && !run.failed && !run.pending && !live(run);
    const card = h("section", { class: "card" });
    for (const run of runs) {
      const inner = h("div", { class: "items" });
      const wrap = h("div", { class: "group" });
      const facts = run.success || !run.skipped ? [t("his.items", { n: run.success })] : [];
      if (run.failed) facts.push(t("his.failed", { n: run.failed }));
      if (run.skipped) facts.push(t("his.skips", { n: run.skipped }));
      if (!run.complete) facts.push(t("his.incomplete"));
      if (run.pending && !live(run)) facts.push(t("his.pending", { n: run.pending }));
      const head = h("button", { type: "button", class: "group-head past", "aria-expanded": "false", onclick: () => toggle() },
        h("span", { class: "what" }, h("span", { class: "name" }, clock(run.time), run.trigger === "auto" && h("em", {}, t("his.auto"))), h("span", { class: "path" + (run.failed || !run.complete ? " care" : "") }, facts.join(" · "))), h("span", { class: "num" }, idle(run) ? t("his.idle") : size(run.bytes)), icon("chevron", 16));
      const look = detail(run, inner, () => { asked = false; });
      let asked = false; // once is enough, unless it failed: then opening it again asks again
      const toggle = (now = head.getAttribute("aria-expanded") !== "true") => {
        head.setAttribute("aria-expanded", String(now));
        wrap.classList.toggle("open", now);
        inner.inert = !now;
        if (now) { open.add(run.runId); looks.set(run.runId, look); if (!asked) { asked = true; look(); } } else { open.delete(run.runId); looks.delete(run.runId); }
      };
      const undo = run.undoable && button(t("act.undo"), async () => {
        undo.disabled = true;
        try { await send("undo", { runId: run.runId }); toast(t("his.undone")); } catch { undo.disabled = false; }
      }, { kind: "plain undo", iconName: "undo", disabled: busy() });
      inner.inert = true;
      add(wrap, [h("div", { class: "group-row" }, head, undo), h("div", { class: "fold" }, inner)]);
      card.append(wrap);
      if (open.has(run.runId) || review===run.runId) toggle(true);
      if (review===run.runId) requestAnimationFrame(()=>head.scrollIntoView({block:"start"}));
    }
    if (grown.length) column.append(block(freed ? t("his.sum", { size: size(freed), ...count }) : t("his.sumNone", count), card));
    else add(column, [h("section", { class: "summary" }, h("div", { class: "lead" }, freed ? [h("p", { class: "label" }, t("his.total")), h("p", { class: "figure" }, h("strong", {}, n), h("span", {}, unit)), h("p", { class: "sub" }, t("his.runs", count))] : [h("p", { class: "headline" }, t("his.none")), h("p", { class: "sub" }, t("his.records", count))])), card]);
  }
  // Where files are is looked up when asked, and nobody tells AJK when someone
  // has dealt with them in another window. So it asks again on the way back. The
  // number left may be the same and stand for others, so the open runs are read too.
  const ask = async () => {
    if (!el.isConnected || !store.state.history?.some((run) => run.pending)) return;
    const was = seen;
    await load();
    if (seen === was) for (const look of [...looks.values()]) look(); // drawn again, they have just been read
  };
  addEventListener("focus", ask);
  return { el, update: (change) => { if (change.full) draw(); }, shown() { draw(); ask(); } };
}
