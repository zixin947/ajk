import { h, button, star, toast } from "./dom.js";
import { t } from "./i18n.js";
import { size } from "./format.js";
import { note, send, store, subscribe } from "./store.js";
import { light } from "./motion.js";
import { freed } from "./model.js";

// A star on GitHub, given with the gh this computer is signed in with. Nothing
// goes online before somebody presses. A backend that cannot do it says nothing
// of a star, and then none of this is shown.
const ENOUGH = 1e9, READING = 4000, MOMENT = 400;

// A double click is one press, and so is a key held down. What follows the first
// part counts for nothing, wherever it lands: by then the button may offer
// something else, or the list may have moved to its place. How far apart two
// clicks can be is for the system to say, and the browser counts them that way.
let ours = false;
const once = (e, more) => {
  const here = Boolean(e.target.closest?.(".star-line .btn, .setting.star .btn"));
  if (!more) ours = here;
  else if (ours || here) { e.preventDefault(); e.stopImmediatePropagation(); }
};
document.addEventListener("click", (e) => once(e, e.detail > 1), true);
document.addEventListener("keydown", (e) => { if (e.key === "Enter") once(e, e.repeat); }, true);

// What was pressed and has no answer yet, whichever row it was in. A star takes
// a moment even when the answer is there at once, or the words would only flicker.
let going = "";
async function act(action) {
  going = action;
  try {
    const [{ ok, starred, dismissed }] = await Promise.all([send("star", { action }), action === "star" && new Promise((done) => setTimeout(done, MOMENT))]);
    going = "";
    note({ star: { starred, dismissed } });
    return ok;
  } finally { if (going) { going = ""; note({}); } }
}

// One button whose name changes with what it does, so the keyboard keeps its
// place. For the same reason it is never really disabled.
function changing(press) {
  const label = h("span"), el = h("button", { type: "button", class: "btn plain", onclick: () => { if (!going) press(); } }, label);
  return { el, name(text) { label.textContent = going === "star" ? t("star.going") : text; el.setAttribute("aria-disabled", String(Boolean(going))); } };
}

// Only a clean-up that was seen running is news. One that was over when the page opened is history.
let seen = "", asked = "";
subscribe(() => { const run = store.state?.run; if (run?.status === "running") seen = run.runId; });
const open = () => { const s = store.state.star; return Boolean(s) && !s.starred && !s.dismissed; };
const worth = (run) => run?.status === "done" && run.runId === seen && run.runId !== store.dismissed && run.success > 0 && !run.failed && freed(run) >= ENOUGH;

// The line under the result of a clean-up. It is on the page all the time,
// folded away, so what it says later is read out. next: where the keyboard goes
// when the buttons do.
export function askLine(next) {
  let step = "", timer = 0; // ask, failed or thanks, and nothing while it is folded away
  const mark = star(18), words = h("p", { "aria-live": "polite" });
  const main = changing(press), no = button(t("star.no"), refuse, { kind: "quiet" });
  const controls = h("div", { class: "controls" }, main.el, no);
  const card = h("div", { class: "card star-line" }, mark, words, controls), inner = h("div", { class: "clip", inert: true }, card);
  const el = h("div", { class: "star-ask" }, inner);

  function paint() {
    main.name(t(step === "failed" ? "star.open" : "star.go"));
    no.setAttribute("aria-disabled", String(Boolean(going)));
    mark.classList.toggle("going", going === "star");
  }
  // What it says under way is shorter, and the thanks have no buttons. Both take as much room, so the list below stays where it is.
  const hold = () => { card.style.minHeight = card.getBoundingClientRect().height + "px"; };
  function show(now, says) {
    step = now;
    clearTimeout(timer);
    if ((!step || step === "thanks") && controls.contains(document.activeElement)) next()?.focus({ preventScroll: true });
    inner.inert = !step;
    el.classList.toggle("open", Boolean(step));
    if (step === "thanks") hold(); else if (step) card.style.minHeight = "";
    if (step) { words.textContent = says; controls.hidden = step === "thanks"; } else timer = setTimeout(() => { words.textContent = ""; }, 300);
    if (step === "ask") mark.classList.remove("lit");
    paint();
  }
  async function press() {
    const action = step === "failed" ? "open" : "star", answer = act(action);
    hold();
    paint();
    const ok = await answer.catch(() => null), here = el.isConnected; // null: AJK did not answer, and that has been said
    if (!ok) card.style.minHeight = "";
    paint();
    if (action === "open") { if (ok) show(""); else if (ok === false) toast(t("err.http"), "bad"); }
    else if (ok && here) { show("thanks", t("star.thanks")); light(mark); timer = setTimeout(() => show(""), READING); }
    else if (ok) toast(t("star.thanks"));
    else if (ok === false && here && worth(store.state.run)) show("failed", t("star.failed"));
    else if (ok === false) { show(""); toast(t("star.away"), "bad"); }
    if (!here || (step !== "thanks" && !worth(store.state.run))) show("");
  }
  async function refuse() {
    if (going) return;
    try { await act("dismiss"); show(""); } catch { paint(); }
  }
  return {
    el,
    draw() {
      const run = store.state.run, fits = open() && worth(run);
      if (going || step === "thanks") return;
      if (step && !fits) show("");
      else if (!step && fits && run.runId !== asked) { asked = run.runId; show("ask", t("star.ask", { size: size(freed(run)) })); }
    },
    // Not answering is no refusal, but once is enough for one clean-up.
    left() { if (step && !going) show(""); },
  };
}

// The row in the settings, for whoever thinks of it by themselves.
export function starRow() {
  let failed = false, drawn = false;
  const mark = star(18), name = h("span", { class: "name", "aria-live": "polite" }), sub = h("span", { class: "hint", "aria-live": "polite" });
  const main = changing(async () => {
    const action = failed ? "open" : "star", answer = act(action);
    draw();
    const ok = await answer.catch(() => null);
    if (action === "star") failed = ok === false;
    else if (ok) failed = false;
    else if (ok === false) toast(t("err.http"), "bad");
    draw();
  });
  const el = h("div", { class: "setting star", tabindex: "-1" }, h("div", { class: "what" }, name, sub), h("div", { class: "controls" }, mark, main.el));
  const put = (node, text) => { if (node.textContent !== text) node.textContent = text; };

  function draw() {
    const s = store.state.star;
    if (!s) return;
    put(name, t(s.starred ? "star.thanks" : "star.title"));
    put(sub, s.starred ? "" : t(failed ? "star.failed" : "star.sub"));
    sub.hidden = s.starred;
    main.name(t(failed ? "star.open" : "star.give"));
    mark.classList.toggle("going", going === "star");
    if (s.starred && main.el === document.activeElement) el.focus({ preventScroll: true });
    main.el.hidden = s.starred;
    if (!s.starred) mark.classList.remove("lit");
    else if (!mark.classList.contains("lit")) { if (drawn) light(mark); else mark.classList.add("lit"); }
    drawn = true;
  }
  return { el, draw, left() { failed = false; } };
}
