import { t, lang } from "./i18n.js";

export function size(bytes) {
  const [value, unit] = sizeParts(bytes);
  return `${value} ${unit}`;
}

export function sizeParts(bytes) {
  let value = bytes || 0;
  const units = ["B", "KB", "MB", "GB", "TB"];
  let i = 0;
  while (value >= 999.5 && i < units.length - 1) { value /= 1000; i++; }
  const digits = i === 0 || value >= 100 ? 0 : 1;
  return [value.toFixed(digits), units[i]];
}

export function ago(time, now = Date.now()) {
  const at = Date.parse(time);
  if (!at || at < 0) return t("time.unknown");
  const minutes = Math.floor((now - at) / 60000);
  if (minutes < 1) return t("time.now");
  if (minutes < 60) return t("time.minutes", { n: minutes });
  if (minutes < 1440) return t("time.hours", { n: Math.floor(minutes / 60) });
  const days = Math.floor(minutes / 1440);
  if (days < 60) return t("time.days", { n: days });
  return t("time.months", { n: Math.floor(days / 30) });
}

// How long something has been going on, as a clock shows it.
export function spent(since, now = Date.now()) {
  const seconds = Math.floor((now - Date.parse(since)) / 1000);
  return seconds > 0 ? `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}` : "";
}

export function clock(time) {
  return new Intl.DateTimeFormat(lang() === "zh" ? "zh-CN" : "en", { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" }).format(new Date(time));
}

export function day(time) {
  return new Intl.DateTimeFormat(lang() === "zh" ? "zh-CN" : "en", { month: "short", day: "numeric" }).format(new Date(time));
}

// Show a home folder as ~, on every platform's spelling of it. Where it is known
// whose is the user's own, only that one: two homes may hold a project of the same name.
let own = "";
export const setHome = (path) => { own = path; };
export function tilde(path) {
  if (own) return path === own || path.startsWith(own + "/") ? "~" + path.slice(own.length) : path;
  return path.replace(/^(\/Users\/[^/]+|\/home\/[^/]+|[A-Za-z]:\\Users\\[^\\]+)(?=[/\\]|$)/, "~");
}
// A temporary folder by its name. Where another one has the same (alike), it also says
// where this one is.
export function dirName(root, alike) {
  const at = root.lastIndexOf("/"), name = root.slice(at + 1);
  return alike.has(root) ? t("temp.at", { name, path: tilde(root.slice(0, at) || "/") }) : name;
}
