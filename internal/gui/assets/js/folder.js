import { h, icon } from "./dom.js";
import { t } from "./i18n.js";
import { inApp, shell } from "./api.js";

// One folder, typed in or picked in the app's own dialog. A path that is
// refused stays where it was typed.
export function folderForm(id, action, submit) {
  const input = h("input", { type: "text", class: "field", id, placeholder: t("set.rootPath"), "aria-label": t("set.rootPath"), autocomplete: "off", spellcheck: "false" });
  const form = h("form", { class: "setting adder", onsubmit: async (e) => {
    e.preventDefault();
    const value = input.value.trim();
    if (!value) return;
    try { await submit(value); if (input.value.trim() === value) input.value = ""; } catch { input.focus(); }
  } }, inApp ? h("button", { type: "button", class: "btn plain", onclick: async () => {
    const { path: picked } = await shell("folder").catch(() => ({}));
    if (picked) { input.value = picked; form.requestSubmit(); }
  } }, icon("folder", 15), h("span", {}, t("set.pick"))) : icon("folder", 16), input, h("button", { type: "submit", class: "btn plain" }, action));
  return form;
}
