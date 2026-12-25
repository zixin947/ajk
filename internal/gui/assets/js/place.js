// Where files are when a clean-up did not get to its end. A path here is looked
// up by hand, so it is shown in full and can be copied.
import { h, button, toast } from "./dom.js";
import { t } from "./i18n.js";
import { store } from "./store.js";
import { kindOf } from "./model.js";

const name = (path) => path.split(/[\\/]/).pop();
const say = (text) => h("p", { class: "say" }, text);

// shown is where the text stands on the page.
export async function copy(text, shown, done, failed) {
  try { await navigator.clipboard.writeText(text); } catch {
    // A page at an address the browser does not call secure, as the desktop
    // app's may be, has no clipboard. What is selected can still be copied.
    const put = (e) => { e.clipboardData.setData("text/plain", text); e.preventDefault(); };
    getSelection().selectAllChildren(shown);
    document.addEventListener("copy", put, { once: true });
    const copied = document.execCommand("copy");
    document.removeEventListener("copy", put);
    if (!copied) return toast(t(failed), "bad");
  }
  toast(t(done));
}

// Something to run. It is shown as it is copied, so nobody pastes what they have not seen.
export function command(text, keep) {
  const shown = h("span", { class: "path command" }, text), press = button(t("cmd.copy"), () => copy(text, shown, "cmd.copied", "cmd.notCopied"), { iconName: "copy" });
  press.dataset.keep = keep;
  return h("div", { class: "place" }, shown, press);
}

function place(path, label) {
  const known = path !== "recycle-bin", shown = h("span", { class: "path" }, known ? path : t("place.bin")); // all Windows says about its own
  return h("div", { class: "place" }, label && h("span", { class: "say" }, label), shown, known && button(t("place.copy"), () => copy(path, shown, { darwin: "place.copiedMac", windows: "place.copiedWindows" }[store.state.platform] || "place.copied", "place.notCopied"), { iconName: "copy" }));
}

// A deletion that stopped half way leaves the rest under another name, and the
// next scan lists it. A worktree is only ever renamed. It is whole and may hold
// work, so nobody is told to clean it away.
export function left(item, path) {
  const way = item.kind === "worktree" ? "left.tree" : "left.files";
  return [say(t(way)), place(path), say(t(way + "Next", { name: name(item.path) }))];
}

// Begun, but how it ended was never written down. It may be gone, half gone or
// untouched, so this only says where to look.
export function unsure(item) {
  const { stagingPath: staged, trashPath: trashed } = item.result || {}, kind = kindOf(item), branch = kind === "branch";
  const next = branch ? "branch" : kind === "cache" ? "cache" : kind === "worktree" ? (staged ? "treeMoved" : "tree") : trashed ? "trash" : staged ? "files" : "plain";
  return h("div", { class: "item still check" }, h("div", { class: "what" },
    h("span", { class: "name" }, branch ? t("his.branch", { name: item.branch }) : name(item.path), !branch && item.kind && h("em", {}, t("kind." + kind))),
    place(item.path, t(branch ? "place.repo" : "place.before")), [staged, trashed].filter(Boolean).map((path) => place(path, t("place.maybe"))),
    say(t("check." + next, { name: name(item.path) }))));
}
