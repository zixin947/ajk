// Small DOM helpers. Text always goes in through textContent, so a path or a
// branch name from disk can never become markup.
const SVG = "http://www.w3.org/2000/svg";

export function h(tag, props = {}, ...children) {
  const el = document.createElement(tag);
  for (const [key, value] of Object.entries(props)) {
    if (value === undefined || value === null || value === false) continue;
    if (key === "class") el.className = value;
    else if (key === "data") Object.assign(el.dataset, value);
    else if (key === "vars") for (const [name, v] of Object.entries(value)) el.style.setProperty(name, v);
    else if (key.startsWith("on")) el.addEventListener(key.slice(2), value);
    else if (key in el && typeof value !== "string") el[key] = value;
    else el.setAttribute(key, value === true ? "" : value);
  }
  add(el, children);
  return el;
}

export function add(el, children) {
  for (const child of children.flat(Infinity)) {
    if (child === undefined || child === null || child === false) continue;
    el.append(child instanceof Node ? child : String(child));
  }
  return el;
}

const icons = {
  search: ["M10.500 4a6.500 6.500 0 1 0 0 13 6.500 6.500 0 0 0 0-13Z", "m15.400 15.400 4.600 4.600"],
  rescan: ["M19.500 12a7.500 7.500 0 1 1-2.300-5.400", "M19.500 3.500v4h-4"],
  chevron: ["m9.500 6 6 6-6 6"],
  folder: ["M3.500 7.500a2 2 0 0 1 2-2h3.700l2 2.200h7.300a2 2 0 0 1 2 2v7.300a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2Z"],
  shield: ["M12 3.500 5 6v5.500c0 4.300 2.900 7.500 7 9 4.100-1.500 7-4.700 7-9V6Z"],
  eye: ["M2.800 12S6.200 5.800 12 5.800 21.200 12 21.200 12 17.800 18.200 12 18.200 2.800 12 2.800 12Z", "M12 9.400a2.600 2.600 0 1 0 0 5.200 2.600 2.600 0 0 0 0-5.200Z"],
  warn: ["M12 4 2.900 19.500h18.200Z", "M12 10v4.500", "M12 17v.1"],
  check: ["m5 12.500 4.500 4.500L19 7.500"],
  close: ["m6.500 6.500 11 11", "m17.500 6.500-11 11"],
  undo: ["M8.500 5 4.500 9l4 4", "M4.500 9h9a5.500 5.500 0 0 1 0 11h-3"],
  plus: ["M12 5v14", "M5 12h14"],
  box: ["M12 3.500 4.500 7.500v9l7.500 4 7.500-4v-9Z", "m4.500 7.500 7.500 4 7.500-4", "M12 11.500v9"],
  branch: ["M7 4.500v10", "M7 14.500a2.500 2.500 0 1 0 0 5 2.500 2.500 0 0 0 0-5Z", "M17 4.500a2.500 2.500 0 1 0 0 5 2.500 2.500 0 0 0 0-5Z", "M17 9.500c0 4-4 4.500-8 6"],
  power: ["M12 3.800v7.700", "M7.300 6.800a7.300 7.300 0 1 0 9.400 0"],
  clock: ["M12 4a8 8 0 1 0 0 16 8 8 0 0 0 0-16Z", "M12 8v4.300l2.800 1.700"],
  copy: ["M10.500 8.500h7a2 2 0 0 1 2 2v7a2 2 0 0 1-2 2h-7a2 2 0 0 1-2-2v-7a2 2 0 0 1 2-2Z", "M15.500 8.500v-2a2 2 0 0 0-2-2h-7a2 2 0 0 0-2 2v7a2 2 0 0 0 2 2h2"],
  open: ["M13.500 4.500h6v6", "m19.500 4.500-8 8", "M17.500 13.500v4a2 2 0 0 1-2 2h-9a2 2 0 0 1-2-2v-9a2 2 0 0 1 2-2h4"],
};

export function icon(name, size = 16) {
  const svg = document.createElementNS(SVG, "svg");
  for (const [key, value] of Object.entries({ viewBox: "0 0 24 24", width: size, height: size, class: "icon", "aria-hidden": "true" })) svg.setAttribute(key, value);
  for (const d of icons[name]) {
    const path = document.createElementNS(SVG, "path");
    path.setAttribute("d", d);
    svg.append(path);
  }
  return svg;
}

// A star that can be lit: its light is a shape of its own, inside the rim.
export function star(size = 18) {
  const svg = document.createElementNS(SVG, "svg");
  for (const [key, value] of Object.entries({ viewBox: "0 0 24 24", width: size, height: size, class: "mark-star", "aria-hidden": "true" })) svg.setAttribute(key, value);
  for (const name of ["light", "rim"]) {
    const path = document.createElementNS(SVG, "path");
    path.setAttribute("class", name);
    path.setAttribute("d", "M12 3.500 14.410 9.380 20.750 9.860 15.900 13.970 17.410 20.140 12 16.800 6.590 20.140 8.100 13.970 3.250 9.860 9.590 9.380Z");
    svg.append(path);
  }
  return svg;
}

// The mark: a bin with ears. The ears are separate shapes so they can twitch,
// each in a group of its own that can droop at the same time.
export function mark(size = 22) {
  const svg = document.createElementNS(SVG, "svg");
  for (const [key, value] of Object.entries({ viewBox: "0 0 24 24", width: size, height: size, class: "mark", "aria-hidden": "true" })) svg.setAttribute(key, value);
  const parts = [
    ["ear left", "M3.500 10.500 4.300 3.200c.1-.8 1-1.200 1.600-.7l5 4Z"],
    ["ear right", "M20.500 10.500 19.700 3.200c-.1-.8-1-1.200-1.600-.7l-5 4Z"],
    ["body", "M7.500 5.600h9a4 4 0 0 1 4 4V17a4 4 0 0 1-4 4h-9a4 4 0 0 1-4-4V9.600a4 4 0 0 1 4-4Z"],
    ["eye", "M8.900 11.500v2.500"],
    ["eye", "M15.100 11.500v2.500"],
    ["smile", "M7.500 13.500q1.400-2.300 2.800 0"],
    ["smile", "M13.700 13.500q1.400-2.300 2.800 0"],
    ["lid", "M7.200 12.700q1.600 1.500 3.200 0"],
    ["lid", "M13.600 12.700q1.600 1.500 3.200 0"],
    ["brow", "M7.200 10.300l2.900-1.100"],
    ["brow", "M16.800 10.300l-2.900-1.100"],
    ["squint", "M7.500 11.100l2.500 1.500-2.500 1.500"],
    ["squint", "M16.500 11.100l-2.500 1.500 2.500 1.500"],
    ["sweat", "M23.300 6.200c.9 1.300 1.500 2.100 1.500 3a1.500 1.500 0 0 1-3 0c0-.9.6-1.700 1.500-3Z"],
  ];
  for (const [name, d] of parts) {
    const path = document.createElementNS(SVG, "path");
    path.setAttribute("class", name);
    path.setAttribute("d", d);
    if (!/^(ear|eye)/.test(name)) { svg.append(path); continue; }
    const pose = document.createElementNS(SVG, "g");
    pose.setAttribute("class", "pose-" + name);
    pose.append(path);
    svg.append(pose);
  }
  return svg;
}

export function button(label, onclick, { kind = "plain", iconName, disabled, title } = {}) {
  return h("button", { type: "button", class: `btn ${kind}`, onclick, disabled, title }, iconName && icon(iconName, 15), label && h("span", {}, label));
}

// A row of choices with a thumb that slides to the chosen one.
export function segmented(options, value, onchange, label) {
  const el = h("div", { class: "seg", role: "radiogroup", "aria-label": label });
  const buttons = options.map(([key, text]) => h("button", {
    type: "button", role: "radio", "aria-checked": String(key === value), data: { key },
    onclick: () => { el.set(key); onchange(key); },
  }, text));
  const thumb = h("span", { class: "thumb", "aria-hidden": "true" });
  add(el, [thumb, buttons]);
  const place = () => {
    const on = buttons.find((b) => b.getAttribute("aria-checked") === "true");
    if (!on || !on.offsetWidth) return;
    const first = document.documentElement.hasAttribute("data-extended") && !thumb.style.width; // it slides from one choice to the next, and not to where it starts
    if (first) thumb.style.transition = "none";
    thumb.style.width = on.offsetWidth + "px";
    thumb.style.transform = `translateX(${on.offsetLeft}px)`;
    if (first && thumb.offsetWidth) thumb.style.transition = "";
  };
  el.set = (key) => {
    for (const b of buttons) {
      const on = b.dataset.key === key;
      b.setAttribute("aria-checked", String(on));
      b.tabIndex = on ? 0 : -1;
    }
    place();
  };
  el.addEventListener("keydown", (e) => {
    const step = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[e.key];
    if (!step) return;
    e.preventDefault();
    const at = buttons.indexOf(document.activeElement);
    const next = buttons[(at + step + buttons.length) % buttons.length];
    next.focus();
    next.click();
  });
  el.set(value);
  new ResizeObserver(place).observe(el);
  return el;
}

export function toggle(checked, onchange, label) {
  const input = h("input", { type: "checkbox", role: "switch", class: "switch", "aria-label": label });
  input.checked = checked;
  input.addEventListener("change", () => onchange(input.checked, input));
  return input;
}

export function toast(text, kind = "") {
  const el = h("div", { class: `toast ${kind}` }, kind === "bad" ? icon("warn", 15) : icon("check", 15), h("span", {}, text));
  document.getElementById("toasts").append(el);
  setTimeout(() => {
    el.classList.add("leaving");
    setTimeout(() => el.remove(), 200);
  }, kind === "bad" ? 6000 : 3200);
}
