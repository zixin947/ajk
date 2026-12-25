import { h, add, button, icon, mark, toast } from "./dom.js";
import { t, listing, reason } from "./i18n.js";
import { ago, size, tilde } from "./format.js";
import { store, send, load, hold, explain } from "./store.js";
import { estimate, programs, takes, unsized } from "./model.js";
import { sheet } from "./sheet.js";
import { grow } from "./motion.js";

// Who keeps a folder in use, in one line.
export function heldBy(holders) {
  const all = programs(holders);
  if (!all.length) return reason("正被占用")[0];
  const names = all.length > 2 ? t("held.many", { name: all[0].name, n: all.length }) : listing(all.map((p) => p.name));
  return all[0].since ? t("held.by", { names, ago: ago(all[0].since) }) : t("held.byOnly", { names });
}

// Stops what keeps one folder in use. It deletes nothing: the folder is ticked
// at the end, and the usual clean-up takes it from there.
export function confirmStop(item, from) {
  let gone = false;
  const asked = new AbortController(), release = hold();
  const { title, body, foot, close, dialog } = sheet(() => { gone = true; asked.abort(); release(); }, from);
  const ask = (path, more) => send(path, { scanId: store.state.result?.scanId, id: item.id, ...more }, { quiet: true, signal: asked.signal });
  const same = (holders) => holders.map(({ pid, started }) => ({ pid, started }));

  // Return must not stop anything by accident, so the first button has the focus.
  const show = (name, parts, buttons) => {
    const change = () => {
      title.textContent = name;
      body.replaceChildren();
      add(body, parts);
    };
    if (body.firstChild) grow(dialog, change, body); else change(); // the first words come with the sheet
    foot.replaceChildren(...buttons);
    buttons[0].focus();
  };
  const wait = (name, note) => show(name, [h("div", { class: "checking busy" }, mark(40), h("p", {}, note))], [button(t("act.cancel"), close)]);
  const where = () => h("p", { class: "path", title: item.path }, tilde(item.path) + " · " + size(takes(item)));
  const rows = (holders, say) => h("ul", { class: "programs" }, programs(holders).map((p) => h("li", {},
    h("div", { class: "way-head" }, h("h3", {}, p.name, p.runtime && p.runtime !== p.name && h("em", {}, p.runtime)), p.since && h("span", { class: "num" }, t("held.since", { ago: ago(p.since) }))),
    say(p).map((line) => h("p", {}, line)))));

  async function failed(error, again) {
    if (gone) return;
    // The list knows better by now: the folder is free, kept for another reason, or no longer there.
    if (["protected", "scan_expired"].includes(error.code)) {
      await load();
      if (gone) return;
      const now = store.state.result?.items.find((i) => i.id === item.id);
      if (!now) return show(t("stop.kept"), [where(), h("p", { class: "after" }, reason("已经不在了")[0])], [button(t("act.close"), close)]);
      if (now.protected !== "正被占用") return finish(now.protected);
    }
    show(t("err.http"), [h("p", { class: "note bad" }, icon("warn"), h("span", {}, explain(error)))], [button(t("act.close"), close), button(t("act.retry"), again, { kind: "ink" })]);
  }

  async function look() {
    wait(t("stop.looking"), t("stop.lookingSub"));
    try { const now = await ask("holders"); if (!gone) settle(now); } catch (error) { failed(error, look); }
  }

  // What to do about the answer: nobody is left, or these programs are.
  function settle({ holders = [], protected: why }, note) {
    if (!holders.length) return why === "正被占用" ? show(t("stop.unknown"), [where(), h("p", { class: "after" }, t("stop.unknownSub"))], [button(t("act.close"), close), button(t("stop.again"), look, { kind: "ink" })]) : finish(why);
    if (holders.some((p) => !p.canStop)) return refuse(holders);
    const names = programs(holders).map((p) => p.name);
    const go = button(t("stop.go"), () => stop(holders, false), { kind: "ink" });
    show(names.length === 1 ? t("stop.title", { name: names[0] }) : t("stop.titleMany", { n: names.length }), [
      where(),
      note && h("p", { class: "note" }, icon("warn"), h("span", {}, note)),
      rows(holders, (p) => [p.startedBy && t("stop.startedBy", { name: p.startedBy }), p.orphan && !p.startedBy && t("stop.orphan"), p.inside && t("stop.inside")].filter(Boolean)),
      holders.some((p) => p.app) && h("section", { class: "way care" }, h("p", {}, t("stop.unsaved"))),
      h("p", { class: "after" }, t("stop.after")),
    ], [button(t("act.cancel"), close), go]);
    // It appears under a click that may still be on its way.
    go.style.pointerEvents = "none";
    setTimeout(() => { go.style.pointerEvents = ""; }, 400);
  }

  // One program AJK leaves alone is enough: stopping the others would not free the folder.
  function refuse(holders) {
    show(t("stop.yours"), [where(), rows(holders, (p) => [p.canStop ? t("stop.why.other") : t("stop.why." + (WHY.includes(p.why) ? p.why : "unknown"), { name: p.name })])],
      [button(t("act.close"), close), button(t("stop.again"), look, { kind: "ink" })]);
  }

  async function stop(holders, force) {
    wait(t(force ? "stop.forcing" : "stop.stopping"), t(force ? "stop.lookingSub" : "stop.stoppingSub"));
    try {
      const now = await ask("stop", { holders: same(holders), force });
      if (gone) return;
      if (now.status === "alive") return stuck(now.alive?.length ? now.alive : holders, force);
      if (now.status === "taken") return settle(now, t("stop.taken"));
      finish(now.protected);
    } catch (error) {
      if (gone) return;
      if (error.code === "holders_changed") return settle(error.data, t("stop.changed"));
      if (error.code === "not_asked") return look();
      failed(error, look);
    }
  }

  function stuck(alive, forced) {
    const names = listing(programs(alive).map((p) => p.name));
    if (forced) return show(t("stop.failed", { names }), [where(), h("p", { class: "after" }, t("stop.failedSub"))], [button(t("act.close"), close), button(t("stop.again"), look)]);
    const go = button(t("stop.force"), () => stop(alive, true), { kind: "danger" });
    show(t("stop.alive", { names }), [where(), h("section", { class: "way care" }, h("p", {}, t(alive.some((p) => p.app) ? "stop.aliveSub" : "stop.aliveBack")))], [button(t("act.cancel"), close), button(t("stop.wait"), () => stop(alive, false)), go]);
    go.style.pointerEvents = "none";
    setTimeout(() => { go.style.pointerEvents = ""; }, 400);
  }

  // The folder was looked at again. It may still be kept, for another reason.
  async function finish(why) {
    if (why) {
      load();
      return show(t("stop.kept"), [where(), h("p", { class: "after" }, h("span", { class: "why" }, reason(why).join(" · ")))], [button(t("act.close"), close)]);
    }
    store.overrides.set(item.id, true);
    await load();
    if (gone) return;
    close();
    toast(t(unsized(item) ? "stop.doneLater" : "stop.done", { size: size(estimate(item)) }));
  }

  look();
}
const WHY = ["system", "self", "terminal", "editor", "agent", "other_user", "unknown"];
