// Opens the page over the pretend backend. Each file of tests has a browser of its own.
import { after, before } from "node:test";
import assert from "node:assert/strict";
import * as playwright from "playwright";
import { mock } from "./mock.mjs";

// The desktop app draws with WebKit on macOS and Linux, Chromium on Windows.
export const engine = process.env.AJK_ENGINE || "chromium";
const channel = process.env.AJK_CHANNEL || undefined;
export let browser;
const servers = new Set();
before(async () => { browser = await playwright[engine].launch({ channel }); });
// A failed test may never reach done(). A server left open would keep the whole run from ending.
after(async () => { for (const server of servers) server.close(); await browser?.close(); });

// With clock the page's timers and its idea of the time are the test's, see page.clock.
export async function visit(options = {}, { path = "", clock = false, ...view } = {}) {
  const server = await mock(options);
  servers.add(server);
  const page = await browser.newPage({ viewport: { width: 1080, height: 740 }, ...view });
  page.setDefaultTimeout(10000);
  if (clock) await page.clock.install();
  const errors = [];
  page.on("pageerror", (e) => errors.push(String(e)));
  await page.goto(server.url + path);
  await page.locator("main").waitFor();
  return { page, server, async done() { await page.close(); server.close(); assert.deepEqual(errors, []); } };
}
// Where the page asks for something. On the Mac it says how much of an answer it wants after that.
export const endpoint = (path) => new RegExp(`/api/${path}(\\?|$)`);
export const dock = (page) => page.locator(".dock-in");
export const sheet = (page) => page.locator("dialog.sheet");
// Numbers count up to where they stop, and rows slide. Wait until all is still.
// What follows a new size only sets off when a frame is drawn, and what is done once
// a motion is over, such as taking away the card that faded, waits for one as well. On
// a slow machine that takes a while. So it has to be still, and still be so after the
// second frame from then: that one begins after one is done in full.
// While something is being cleaned crumbs fly all the time, and the mark swallows
// them. The air is hardly ever clear of them, so nobody waits for that.
export const still = async (page) => {
  await page.evaluate(() => { window.calm = null; });
  await page.waitForFunction(() => {
    const now = document.querySelector("main").textContent, same = now === window.was;
    window.was = now;
    const moving = (a) => a.playState === "running" && a.effect.getComputedTiming().iterations !== Infinity && !a.effect.target?.closest(".crumb, .summary.working .face");
    if (!same || document.getAnimations().some(moving)) { window.calm = null; return false; }
    if (window.calm) return window.calm.drawn;
    const calm = window.calm = { drawn: false };
    requestAnimationFrame(() => requestAnimationFrame(() => { calm.drawn = true; }));
    return false;
  }, null, { polling: 60, timeout: 5000 });
};
// A card of the clean-up page, by the name it carries.
export const card = (page, key) => page.locator(`.card[data-row="${key}"]`);
// Opens a line the way someone without a mouse does.
export const press = async (page, target, key = "Enter") => { await target.focus(); await page.keyboard.press(key); };
// The same, and waits until what was folded away can be seen. It starts out with
// no height at all, and WebKit reads no words from it until it has some.
export const unfold = async (page, target, key) => { await press(page, target, key); await still(page); };
// Letters as wide as those of the fonts Linux has, a third more than on a Mac.
export const widen = (page, by = 0.15) => page.evaluate((by) => { const wide = new CSSStyleSheet(); if (by) wide.replaceSync(`* { letter-spacing: ${by}em !important; }`); document.adoptedStyleSheets = [wide]; }, by);
// Where scrollbars take room, the page keeps 15 px free for one on both sides. A
// Mac's lie on top and take none. Now it is that narrow everywhere.
export const narrow = (page) => page.evaluate(() => { const main = document.querySelector("main"); main.style.marginInline = `${(30 - main.offsetWidth + main.clientWidth) / 2}px`; });

// What the page put on the clipboard. The desktop app's page may not have one, and copies the older way.
export const watchCopies = (page, modern) => page.evaluate((modern) => {
  window.copied = [];
  Object.defineProperty(navigator, "clipboard", { configurable: true, value: modern ? { writeText: async (text) => { window.copied.push(text); } } : undefined });
  addEventListener("copy", (e) => window.copied.push(e.clipboardData.getData("text/plain")));
}, modern);

// Both languages, both themes and every width, in wider letters too: nothing
// sticks out, what is said can be read, and English has no Chinese left in it.
export async function everywhere(options, open, check = () => {}) {
  for (const lang of ["zh", "en"]) for (const theme of ["light", "dark"]) {
    const { page, done } = await visit({ ...options, lang, theme }, { viewport: { width: 640, height: 740 } });
    try {
      const box = await open(page, lang);
      for (const [width, by] of [[1080], [640], [400], [320], [320, 0.05], [320, 0.15], [640, 0.15]]) {
        await widen(page, by || 0);
        await page.setViewportSize({ width, height: 740 });
        await still(page);
        const faults = await box.evaluate((root) => {
          const main = document.querySelector("main"), edge = root.getBoundingClientRect(), bad = [main.scrollWidth - main.clientWidth, document.documentElement.scrollWidth - innerWidth].filter(Boolean).map((n) => `the page is ${n} too wide`);
          const rgb = (c) => { const [r, g, b, a = 1] = c.match(/[\d.]+/g).map(Number); return { c: [r, g, b], a }; };
          const light = (c) => { const [r, g, b] = c.map((v) => { v /= 255; return v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4; }); return 0.2126 * r + 0.7152 * g + 0.0722 * b; };
          const under = (e) => { for (; e; e = e.parentElement) { const b = rgb(getComputedStyle(e).backgroundColor); if (b.a === 1) return b.c; } return [255, 255, 255]; };
          for (const e of root.querySelectorAll("*")) {
            const text = [...e.childNodes].some((n) => n.nodeType === 3 && n.data.trim()), at = e.getBoundingClientRect(), style = getComputedStyle(e);
            if (!at.width || e.closest("[inert]") || style.visibility === "hidden") continue;
            if (at.right > edge.right + 0.5 || at.left < edge.left - 0.5) bad.push(`out: ${e.className} ${e.textContent.slice(0, 40)}`);
            if (!text || e.closest(":disabled")) continue;
            const a = light(rgb(style.color).c), b = light(under(e)), ratio = (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
            if (ratio < 4.5) bad.push(`pale: ${ratio.toFixed(1)} ${e.textContent.slice(0, 40)}`);
          }
          return bad;
        });
        assert.deepEqual(faults, [], `${lang} ${theme} ${width}${by ? ` letters ${by} wider` : ""}`);
      }
      await widen(page, 0);
      if (lang === "en") assert.doesNotMatch(await box.innerText(), /[一-鿿]/);
      await check(page, box, lang);
    } finally { await done(); }
  }
}
