// What has grown since the last time AJK can compare with. One line for all
// that was found, and the projects that added the most.
import { send } from "./store.js";
import { h, add, button } from "./dom.js";
import { t, agentName, storeName } from "./i18n.js";
import { size, sizeParts, day, clock, tilde } from "./format.js";
import { ticks } from "./model.js";
import { common, team } from "./logos.js";
import { usage } from "./usage.js";

const SVG = "http://www.w3.org/2000/svg";
const NOISE = 50e6;

// Everything is placed in per cent, so the drawing follows the window by itself.
function chart(points, since) {
  const at = points.map((p) => Date.parse(p.time)), from = at[0], span = at.at(-1) - from || 1;
  const high = Math.max(...points.map((p) => p.bytes)), marks = ticks(high), top = Math.max(high, marks.at(-1), 1) * 1.05;
  const xs = at.map((a) => ((a - from) / span) * 100), ys = points.map((p) => 100 - (p.bytes / top) * 100);
  const when = (time) => (span < 36 * 3600e3 ? clock : day)(time);

  const svg = document.createElementNS(SVG, "svg");
  for (const [key, value] of Object.entries({ viewBox: "0 0 100 100", preserveAspectRatio: "none", "aria-hidden": "true" })) svg.setAttribute(key, value);
  const line = (first) => xs.slice(first).map((x, i) => `${i ? "L" : "M"}${x.toFixed(2)} ${ys[first + i].toFixed(2)}`).join("");
  // The shaded part is the days the number above speaks of. Older ones are for comparison.
  const first = Math.max(0, at.findLastIndex((a) => a <= since));
  for (const [name, d] of [["wash", `${line(first)}V100H${xs[first].toFixed(2)}Z`], ["line", line(0)]]) {
    const path = document.createElementNS(SVG, "path");
    path.setAttribute("class", name);
    path.setAttribute("d", d);
    svg.append(path);
  }

  const value = h("strong"), date = h("span"), tip = h("div", { class: "tip", "aria-hidden": "true" }, value, date);
  const plot = h("div", { class: "plot", role: "slider", tabindex: "0", "aria-label": t("grow.chart"), "aria-valuemin": "0", "aria-valuemax": String(points.length - 1) },
    marks.map((m) => h("span", { class: "tick", vars: { "--y": 100 - (m / top) * 100 + "%" } }, h("i", {}, m ? size(m).replace(/\.0 /, " ") : "0"))),
    svg, h("span", { class: "hair" }), h("span", { class: "spot" }), tip);
  let now = points.length - 1;
  const show = (i) => {
    now = Math.max(0, Math.min(points.length - 1, i));
    plot.style.setProperty("--x", xs[now] + "%");
    plot.style.setProperty("--v", ys[now] + "%");
    value.textContent = size(points[now].bytes);
    date.textContent = when(points[now].time);
    plot.setAttribute("aria-valuenow", String(now));
    plot.setAttribute("aria-valuetext", `${date.textContent} ${value.textContent}`);
  };
  const rest = () => { plot.classList.remove("reading"); show(points.length - 1); };
  plot.addEventListener("pointermove", (e) => {
    const box = svg.getBoundingClientRect(), x = ((e.clientX - box.left) / box.width) * 100;
    plot.classList.add("reading");
    show(xs.reduce((best, v, i) => (Math.abs(v - x) < Math.abs(xs[best] - x) ? i : best), 0));
  });
  plot.addEventListener("pointerleave", rest);
  plot.addEventListener("blur", rest);
  plot.addEventListener("keydown", (e) => {
    const to = { ArrowLeft: now - 1, ArrowDown: now - 1, ArrowRight: now + 1, ArrowUp: now + 1, Home: 0, End: points.length - 1 }[e.key];
    if (to === undefined) return;
    e.preventDefault();
    plot.classList.add("reading");
    show(to);
  });
  show(now);
  return h("div", { class: "chart" }, plot, h("div", { class: "dates" }, h("span", {}, when(points[0].time)), h("span", {}, when(points.at(-1).time))));
}

// What agents keep for themselves, by agent. This is only told: AJK deletes none
// of it, so nothing here may look as if it could be cleaned.
function agentGrowth(agents) {
  const row = ({ agent, bytes, net, days, spike, storageKind, since }) => {
    const more = net > 0, about = [since && t("grow.since", { when: clock(since) }), bytes > 0 && t("grow.now", { size: size(bytes) }), more && storageKind && t("grow.mostly", { kind: storeName(storageKind) })].filter(Boolean);
    const files = more && usage()?.agents.find(a=>a.agent===agent)?.kinds.find(k=>k.kind===storageKind)?.largest;
    const detail = files?.length && h("div",{class:"item still",hidden:true},
      h("div",{class:"what"},h("p",{class:"say"},t("grow.largest")),
        files.map(f=>h("div",{class:"largest-row"},h("span",{class:"path whole"},tilde(f.path)),h("span",{class:"num"},size(f.bytes)),
          button(t("act.reveal"),()=>send("reveal",{id:f.revealId}).catch(()=>{}),{kind:"more"})))));
    const show = detail && button(t("grow.locations"),e=>{
      detail.hidden = !detail.hidden;
      e.currentTarget.setAttribute("aria-expanded",String(!detail.hidden));
    },{kind:"more"});
    if(show) show.setAttribute("aria-expanded","false");
    const line = h("div", { class: "group grew" }, team([agent]),
      h("span", { class: "what" }, h("span", { class: "name" }, agentName(agent), more && spike && h("em", { class: "care" }, t("grow.spike"))), h("span", { class: "path whole" }, about.join(" · ")),show),
      // The same as before is no growth of 0, and neither is nothing to compare with.
      (more || net < 0) && h("span", { class: "num" + (more && spike ? " care" : "") }, since ? (more ? "+" : "−") + size(Math.abs(net)) : t(more ? "grow.up" : "grow.down", { n: Math.max(1, days || 0), size: size(Math.abs(net)) })));
    return detail ? [line,detail] : line;
  };
  return h("section", { class: "block" }, h("div", { class: "block-head" }, h("h2", {}, t("store.title")), h("p", {}, t(usage() ? "grow.usageSub" : "grow.agentsSub"))), h("div", { class: "card agents" }, agents.map(row)));
}

// Projects are compared by the day, agents already within one. So there may be
// something to say about agents alone, and then days is 0.
export function growth(trend) {
  const agents = trend.agents || [];
  return [...(trend.days > 0 ? projectGrowth(trend) : []), ...(agents.length ? [agentGrowth(agents)] : [])];
}

function projectGrowth(trend) {
  const [n, unit] = sizeParts(trend.added), days = { n: trend.days }, parts = [];
  const lead = h("div", { class: "lead" });
  add(lead, [
    ...(trend.added > 0 ? [h("p", { class: "label" }, t("grow.title", days)), h("p", { class: "figure" }, h("strong", {}, n), h("span", {}, unit))] : [h("p", { class: "headline" }, t("grow.none", days))]),
    h("p", { class: "sub" },
      trend.cleaned > 0 && h("span", {}, t("grow.cleaned", { size: size(trend.cleaned) })),
      // Without a clean-up in between, more than before is what was added.
      (trend.net <= -NOISE || (trend.net >= NOISE && trend.cleaned > 0)) && h("span", {}, t(trend.net > 0 ? "grow.more" : "grow.less", { size: size(Math.abs(trend.net)) }))),
  ]);
  const points = trend.points || [], projects = trend.projects || [];
  parts.push(h("section", { class: "summary grown" }, lead, points.length > 1 && chart(points, Date.parse(trend.since))));
  if (projects.length) {
    const max = Math.max(...projects.map((p) => p.added));
    parts.push(h("section", { class: "block" }, h("div", { class: "block-head" }, h("h2", {}, t("grow.top"))), h("div", { class: "card" }, projects.map((p) => {
      const shared = p.root === "cache";
      const about = [shared ? t("cache.sub") : tilde(p.root), p.cleaned > 0 && t("grow.cleaned", { size: size(p.cleaned) })].filter(Boolean).join(" · ");
      return h("div", { class: "group grew" }, shared ? common() : team(p.agents || []),
        h("span", { class: "what" }, h("span", { class: "name" }, shared ? t("cache.title") : p.name), h("span", { class: "path", title: shared ? "" : p.root }, about)),
        h("span", { class: "meter", vars: { "--w": Math.max(2, (p.added / max) * 100) + "%", "--k": "var(--ink-3)" }, "aria-hidden": "true" }, h("i", { vars: { "--g": 1 } })),
        h("span", { class: "num" }, "+" + size(p.added)));
    }))));
  }
  return parts;
}
