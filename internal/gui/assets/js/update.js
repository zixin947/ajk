import { h, add, button, toast } from "./dom.js";
import { t } from "./i18n.js";
import { size, ago } from "./format.js";
import { shell } from "./api.js";
import { store, send, explain } from "./store.js";

// Only the desktop app updates itself. Elsewhere the state says null, and none
// of this is shown.
const codes = ["offline", "damaged", "readonly", "moved", "system", "failed"];
const reason = (code) => t("up.err." + (codes.includes(code) ? code : "failed"));

// A word in the top bar and in the menu bar panel, once there is something new.
export function news() {
  const u = store.state?.update;
  return u?.version ? t(u.status === "ready" ? "up.newsReady" : "up.news") : "";
}

const act = (action) => send("update", { action }).catch(() => {});
async function reopen() {
  try { await shell("restart"); } catch (error) {
    // The answer can be lost when the app closes in time. That is what was asked for.
    if (error.code !== "offline") toast(error.code === "busy" ? explain(error) : reason(error.code), "bad");
  }
}

// One row that stays in place while its words change, so a download does not
// take the focus or the scroll position along with it.
export function updateRow() {
  const name = h("span", { class: "name", "aria-live": "polite" });
  const sub = h("span", { class: "path" });
  const fill = h("i");
  const load = h("span", { class: "load", role: "progressbar", "aria-valuemin": "0", "aria-valuemax": "100" }, fill);
  const controls = h("div", { class: "controls" });
  const el = h("div", { class: "setting update", tabindex: "-1" }, h("div", { class: "what" }, name, sub, load), controls);
  let seen = "";

  function draw() {
    const u = store.state.update;
    if (!u) return;
    const loading = u.status === "downloading", checking = loading && u.total > 0 && u.done >= u.total;
    const [title, note] = u.status === "checking" ? [t("up.checking"), ""]
      : loading ? [t(checking ? "up.verifying" : "up.loading", { v: u.version }), u.total ? `${size(u.done)} / ${size(u.total)}` : u.done ? size(u.done) : ""]
      : u.status === "ready" ? [t("up.ready", { v: u.version }), t("up.readySub")]
      : [u.version ? t("up.new", { v: u.version }) : t(u.checkedAt ? "up.latest" : "up.never"), u.error ? reason(u.error) : u.checkedAt && !u.version ? t("up.checked", { ago: ago(u.checkedAt) }) : ""];
    if (name.textContent !== title) name.textContent = title;
    sub.textContent = note;
    sub.classList.toggle("wrap", Boolean(u.error) && u.status === "idle");
    sub.hidden = !note;
    load.hidden = !loading;
    const share = u.total ? Math.min(100, Math.floor((u.done / u.total) * 100)) : 0;
    fill.style.width = share + "%";
    load.setAttribute("aria-valuenow", share);
    load.setAttribute("aria-label", title);

    const key = [u.status, u.version, u.error, document.documentElement.lang].join();
    if (key === seen) return;
    seen = key;
    const held = controls.contains(document.activeElement);
    controls.replaceChildren();
    const page = (label) => button(label, () => shell("notes").catch((e) => toast(explain(e), "bad")), { kind: "quiet" });
    add(controls, u.status === "ready" ? [page(t("up.notes")), button(t("up.reopen"), reopen, { kind: "ink" })]
      : loading ? []
      : u.version && u.status === "idle" ? [page(t(["readonly", "failed"].includes(u.error) ? "up.page" : "up.notes")), button(t("up.go"), () => act("install"), { kind: "ink" })]
      : [button(t("up.check"), () => act("check"), { disabled: u.status === "checking" })]);
    if (held) (controls.querySelector("button:last-child:not(:disabled)") || el).focus();
  }
  return { el, draw };
}
