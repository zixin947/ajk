// Runs before the first paint so the saved theme and shell never flash.
(() => {
  const boot = window.AJK || {};
  const root = document.documentElement;
  if (boot.theme === "light" || boot.theme === "dark") root.dataset.theme = boot.theme;
  root.dataset.shell = boot.shell || "web";
  root.dataset.platform = boot.platform || "";
  root.dataset.mode = new URLSearchParams(location.search).get("mode") === "panel" ? "panel" : "window";
})();
