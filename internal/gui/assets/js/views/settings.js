import { h, add, icon, button, segmented, toggle, toast } from "../dom.js";
import { t, agentName, listing, sentences, skipped } from "../i18n.js";
import { clock, size, tilde } from "../format.js";
import { inApp, shell } from "../api.js";
import { logo } from "../logos.js";
import { store, send } from "../store.js";
import { updateRow } from "../update.js";
import { starRow } from "../star.js";

const GB = 1e9;
const rules = ({ enabled, intervalDays, idleDays }) => ({ enabled, intervalDays, idleDays });

export function settingsView() {
  const fresh = updateRow(), star = starRow();
  let seen = "";
  const save = (patch, control, back) => send("settings", patch).catch(() => { if (control.set) control.set(back); else control.checked = back; });
  const choice = (options, value, patch, label) => { const seg = segmented(options, value, (v) => save(patch(v), seg, value), label); return seg; };

  const section = (title, sub, ...rows) => h("section", { class: "block" }, h("div", { class: "block-head" }, h("h2", {}, title), sub && h("p", {}, sub)), h("div", { class: "card" }, rows));
  const row = (name, sub, ...controls) => h("div", { class: "setting" }, h("div", { class: "what" }, h("span", { class: "name" }, name), sub && h("span", { class: "path", title: sub }, sub)), controls);

  function adder(id, path) {
    const input = h("input", { type: "text", class: "field", id, placeholder: t("set.rootPath"), "aria-label": t("set.rootPath"), autocomplete: "off", spellcheck: "false" });
    const form = h("form", { class: "setting adder", onsubmit: async (e) => {
      e.preventDefault();
      const value = input.value.trim();
      if (!value) return;
      try { await send(path, { action: "add", path: value }); toast(t("saved")); if (input.value.trim() === value) input.value = ""; } catch { input.focus(); }
    } }, inApp ? h("button", { type: "button", class: "btn plain", onclick: async () => {
      const { path: picked } = await shell("folder").catch(() => ({}));
      if (picked) { input.value = picked; form.requestSubmit(); }
    } }, icon("folder", 15), h("span", {}, t("set.pick"))) : icon("folder", 16), input, h("button", { type: "submit", class: "btn plain" }, t("act.add")));
    return form;
  }
  // Where a path is typed stays on the page while everything around it is drawn
  // again: taking the box off would lose the text, the caret and the focus.
  const scope = section(t("set.roots"), t("set.rootsSub"), adder("add-root", "roots"));
  const kept = section(t("set.protect"), t("set.protectSub"), adder("add-protect", "protect"));
  const column = h("div", { class: "column settings" }, scope, kept);
  const el = h("main", { class: "view", id: "view" }, column);
  const parts = (list) => add(document.createDocumentFragment(), list);
  const fill = (block, rows) => { const card = block.lastChild, form = card.lastChild; while (card.firstChild !== form) card.firstChild.remove(); form.before(parts(rows)); };
  const remove = (path, value) => h("button", { type: "button", class: "tool", title: t("act.remove"), "aria-label": `${t("act.remove")} ${value}`, onclick: () => send(path, { action: "remove", path: value }).catch(() => {}) }, icon("close", 15));

  function sources(list) {
    const agents = list.filter((s) => agentName(s) !== s), ours = ["用户添加", "user", "默认", "default", "家目录", "以前见过", "桌面、文稿和下载"];
    const apps = list.filter((s) => !agents.includes(s) && !ours.includes(s));
    const words = [];
    if (list.includes("用户添加") || list.includes("user")) words.push(t("src.user"));
    if (list.includes("默认") || list.includes("default")) words.push(t("src.default"));
    if (agents.length) words.push(t("src.agent", { agents: listing(agents.map(agentName)) }));
    if (apps.length) words.push(t("src.editor", { apps: listing(apps) }));
    if (list.includes("家目录")) words.push(t("src.home"));
    if (!words.length && list.includes("以前见过")) words.push(t("src.seen"));
    return words.join(" · ");
  }

  // What was found by itself can be long. A few say enough until asked for more.
  let all = false;
  function rootRows(roots) {
    const line = (r) => row(tilde(r.path), sources(r.sources || []), r.removable && remove("roots", r.path));
    const own = (r) => r.removable || (r.sources || []).some((s) => ["默认", "default", "桌面、文稿和下载"].includes(s));
    const first = roots.filter(own), found = roots.filter((r) => !own(r));
    if (all || found.length <= 6) return [...first, ...found].map(line);
    const more = h("button", { type: "button", class: "setting rest", "aria-expanded": "false", onclick: () => {
      all = true;
      const rest = found.slice(5).map(line);
      more.replaceWith(...rest);
      rest[0].tabIndex = -1;
      rest[0].focus();
    } }, h("span", { class: "what" }, t("set.more", { n: found.length - 5 })), icon("chevron", 16));
    return [...[...first, ...found.slice(0, 5)].map(line), more];
  }
  function personalRow({ enabled, skipped = 0, denied = [] }) {
    const why = enabled ? (denied.length ? t("set.personalDenied", { names: listing(denied.map((d) => t("place." + d))) }) : "") : skipped ? t("set.personalSkipped", { n: skipped }) : t("set.personalSub");
    return h("div", { class: "setting" }, h("div", { class: "what" }, h("span", { class: "name" }, t("set.personal")), why && h("span", { class: enabled ? "why" : "hint" }, why)), toggle(enabled, (personalFolders, input) => save({ personalFolders }, input, enabled), t("set.personal")));
  }

  function draw() {
    const s = store.state.settings || {}, updates = store.state.update && s.updates;
    const key = JSON.stringify([s, store.state.version, Boolean(updates), Boolean(store.state.star), document.documentElement.lang]);
    if (key === seen) return;
    seen = key;
    const at = el.scrollTop;
    const roots = s.roots || [], agents = s.agents || [], remind = s.reminder, auto = s.autoClean;
    const guarded = [...(s.protect?.projects || []), ...(s.protect?.paths || [])];
    for (const node of [...column.childNodes]) if (node !== scope && node !== kept) node.remove();
    scope.before(section(t("set.look"), "",
      row(t("set.theme"), "", choice([["system", t("opt.system")], ["light", t("opt.light")], ["dark", t("opt.dark")]], s.theme || "system", (theme) => ({ theme }), t("set.theme"))),
      row(t("set.lang"), "", choice([["system", t("opt.system")], ["zh", "中文"], ["en", "English"]], s.language || "system", (language) => ({ language }), t("set.lang")))));
    fill(scope, [rootRows(roots), s.personalFolders && personalRow(s.personalFolders)]);
    fill(kept, [guarded.length ? guarded.map((p) => row(tilde(p), "", remove("protect", p))) : h("p", { class: "setting hint" }, t("set.protectNone"))]);
    kept.after(parts([
      agents.length > 0 && section(t("set.agents"), t("set.agentsSub"),
        agents.map((a) => row([logo(a.id, 15), agentName(a.id)], "", toggle(a.enabled, (enabled, input) => save({ agents: [{ id: a.id, enabled }] }, input, a.enabled), agentName(a.id))))),
      remind && section(t("set.remind"), sentences(t("set.remindSub"), store.state.platform === "darwin" && t("set.remindAgents")),
        row(t("set.remind"), "", toggle(remind.enabled, (enabled, input) => save({ reminder: { ...remind, enabled } }, input, remind.enabled), t("set.remind"))),
        remind.enabled && row(t("set.interval"), "", choice([["6", t("unit.hours", { n: 6 })], ["24", t("unit.day")], ["168", t("unit.week")]], String(remind.intervalHours), (v) => ({ reminder: { ...remind, intervalHours: Number(v) } }), t("set.interval"))),
        remind.enabled && row(t("set.threshold"), "", choice([5, 10, 20, 50].map((n) => [String(n), `${n} GB`]), String(Math.round(remind.thresholdBytes / GB)), (v) => ({ reminder: { ...remind, thresholdBytes: Number(v) * GB } }), t("set.threshold"))),
        inApp && remind.enabled && remind.lowDisk !== undefined && row(t("set.lowDisk"), t("set.lowDiskSub"), toggle(remind.lowDisk, (lowDisk, input) => save({ reminder: { ...remind, lowDisk } }, input, remind.lowDisk), t("set.lowDisk")))),
      auto && section(t("auto.title"), t("auto.sub"),
        row(t("auto.title"), inApp ? "" : t("auto.web"), toggle(auto.enabled, (enabled, input) => save({ autoClean: { ...rules(auto), enabled } }, input, auto.enabled), t("auto.title"))),
        auto.enabled && row(t("auto.interval"), "", choice([["7", t("unit.week")], ["14", t("unit.twoWeeks")], ["30", t("unit.month")]], String(auto.intervalDays), (v) => ({ autoClean: { ...rules(auto), intervalDays: Number(v) } }), t("auto.interval"))),
        auto.enabled && row(t("auto.idle"), "", choice([7, 14, 30].map((n) => [String(n), t("unit.days", { n })]), String(auto.idleDays), (v) => ({ autoClean: { ...rules(auto), idleDays: Number(v) } }), t("auto.idle"))),
        auto.enabled && auto.preview ? row(t("auto.pending", { when: clock(auto.preview.runAfter), n: auto.preview.items.length, size: size(auto.preview.bytes) }), t("auto.pendingSub")) : auto.enabled && auto.nextRunAt && row(t("auto.next"), "", h("span", { class: "num" }, clock(auto.nextRunAt))),
        auto.enabled && auto.skipped ? row(t("auto.skipped"), skipped(auto.skipped)) : auto.enabled && auto.lastRunAt && row(t("auto.last"), "", h("span", { class: "num" }, clock(auto.lastRunAt)))),
      section(t("set.about"), "", row(t("set.version"), t("set.local"), h("span", { class: "num" }, store.state.version)),
        updates && fresh.el,
        updates && row(t("up.auto"), t("up.autoSub"), toggle(updates.auto, (auto, input) => save({ updates: { auto } }, input, updates.auto), t("up.auto"))),
        store.state.star && star.el),
    ]));
    el.scrollTop = at;
  }
  return {
    el,
    update(change) { if (change.full) draw(); fresh.draw(); star.draw(); },
    shown() { draw(); fresh.draw(); star.draw(); },
    left: star.left,
    // Where a click on "new version" leads.
    reveal() { fresh.el.scrollIntoView({ block: "center" }); fresh.el.focus({ preventScroll: true }); },
  };
}
