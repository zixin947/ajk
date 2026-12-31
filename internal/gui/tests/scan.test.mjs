// The first scan, from the first row to the list it turns into: what an agent
// left of itself has a line of its own all the way.
import test from "node:test";
import assert from "node:assert/strict";
import { card, everywhere, narrow, still, visit, widen } from "./browser.mjs";
import { caches, fixture, spares } from "./mock.mjs";
import { few } from "./temps.mjs";

const NAME = { zh: "Agent 的旧版本和缓存", en: "Old agent versions and caches" }, NONE = { zh: "不属于某个项目", en: "Not in a project" };
// Nothing in it is protected or only shown, so every row of the scan stays.
const free = () => fixture().filter((i) => !i.protected && !["agent-session", "agent-log", "agent-file"].includes(i.kind));
const items = () => [...free(), ...caches().filter((i) => ["go-build", "npm", "npx"].includes(i.tool)), ...spares()];
// As on the Mac, what is in temporary folders comes in a second part.
const first = (options, view) => visit({ scanned: false, scanMs: 600, untilTold: true, late: { items: few() }, ...options }, view);
const row = (page, name) => page.locator(".board .group", { hasText: name });
// All found and all measured, but the scan has not ended.
const measured = async (page) => {
  await page.waitForFunction(() => { const all = [...document.querySelectorAll(".board .group")]; return all.length > 1 && all.every((g) => g.classList.contains("measured")); });
  await still(page);
};
const finish = async (page, server) => { server.finish(); await page.locator(".dock-in").waitFor(); await still(page); };
const complete = async (page, server) => { server.finish(); await card(page, "temp").locator("button.group-head").first().waitFor(); await still(page); };
// What a line looks like, and where it is.
const looks = (el) => el.evaluate((group) => {
  const at = group.getBoundingClientRect(), $ = (s) => group.querySelector(s), bar = $(".meter i:not([style*='--g: 0'])");
  return { top: at.top, left: at.left, width: at.width, name: $(".name").firstChild.textContent, about: $(".path").textContent, size: $(".group-head > .num").textContent, icon: $(".group-head > .team").innerHTML, colour: getComputedStyle(bar).backgroundColor, bar: Math.round(bar.getBoundingClientRect().width), round: getComputedStyle(bar).borderRadius };
});
const legend = (page) => page.locator(".legend .key").evaluateAll((all) => all.filter((k) => k.offsetParent && !(k.classList.contains("quiet") && !k.classList.contains("in"))).map((k) => ({ says: k.textContent, colour: getComputedStyle(k.querySelector("i")).backgroundColor })));

test("old versions and caches of agents have a line of their own from the first scan on, and it stays as it is", async () => {
  for (const lang of ["zh", "en"]) for (const reducedMotion of ["no-preference", "reduce"]) {
    const { page, server, done } = await first({ items: items(), lang }, { reducedMotion });
    try {
      await row(page, NAME[lang]).waitFor();
      await measured(page);
      assert.equal(await row(page, NONE[lang]).count(), 0, "it is no project without a name");
      const before = await looks(row(page, NAME[lang])), said = await legend(page), sum = await page.locator(".figure").innerText();
      assert.equal(server.state.scan.status, "running", "all of this was seen before the end");
      await finish(page, server);
      const after = await looks(card(page, "own").locator(".group").first()), kept = lang === "zh" ? " · 4 项不能清理" : " · 4 cannot be cleaned";
      assert.deepEqual(after, { ...before, about: before.about + kept }, `${lang} ${reducedMotion}: only what cannot go is known afterwards`);
      assert.deepEqual(await legend(page), said, "the kinds and what each takes");
      assert.ok((await page.locator(".facts").innerText()).includes(sum.replace(/\s+/, " ")), `${sum} was found, and still is`);
    } finally { await done(); }
  }
});

// Letters are not as wide everywhere, and where a line breaks hangs on that. So
// each width is seen with several: what is left free has to be right for all. So
// it has to be where scrollbars take room, and the page is narrower for it.
test("however wide the window is, nothing in the list moves when the first scan ends", async () => {
  for (const lang of ["zh", "en"]) await Promise.all([1080, 800, 761, 640, 480, 400, 360, 320].map(async (width) => {
    const { page, server, done } = await first({ items: items(), lang }, { viewport: { width, height: 900 } });
    try {
      await measured(page);
      // The second part changes the sums over the list, and with them where those
      // break. Only that may move it, so then it is measured from under them.
      const tops = async (cards, under) => {
        const all = {};
        for (const bars of [false, true]) for (const wide of [0, 0.03, 0.05, 0.08, 0.11, 0.15, 0.18]) {
          await widen(page, wide);
          if (bars) await narrow(page); else await page.locator("main").evaluate((main) => { main.style.marginInline = ""; });
          all[`letters ${wide} wider${bars ? ", beside scrollbars" : ""}`] = await page.locator(cards).evaluateAll((all, under) => all.map((c) => Math.round(c.getBoundingClientRect().top - (under ? document.querySelector(".space").offsetHeight : 0))), under);
        }
        return all;
      };
      const before = await tops(".board, .soon"), below = await tops(".board, .soon", true);
      assert.equal(Object.values(before)[0].length, 4, "what is in temporary folders, projects, what they share, and what agents left");
      await widen(page, 0);
      await finish(page, server);
      for (const part of ["the first part", "all of it"]) {
        const all = part === "all of it", was = all ? below : before;
        if (all) await widen(page, 0).then(() => complete(page, server));
        const after = await tops('.card:is([data-row="temp"], [data-row="junk"], [data-row="caches"], [data-row="own"])', all);
        const moved = Object.keys(was).filter((how) => after[how].length !== 4 || after[how].some((top, n) => Math.abs(top - was[how][n]) >= 2)).map((how) => `${how}: ${was[how]} became ${after[how]}`);
        assert.deepEqual(moved, [], `${lang} ${width}, after ${part}`);
      }
    } finally { await done(); }
  }));
});

test("the largest project is still measured against projects only", async () => {
  const one = spares()[0], { page, done } = await first({ items: [...free(), { ...one, size: { bytes: 90e9, status: "complete" } }] });
  try {
    await measured(page);
    assert.equal(await row(page, "ledger-engine").locator(".meter").evaluate((m) => m.style.getPropertyValue("--w")), "100%");
    assert.equal(await page.locator(".board .group .name").first().innerText(), "ledger-engine");
  } finally { await done(); }
});

test("a backend that does not tell them apart is shown as before", async () => {
  for (const [list, options] of [[free(), {}], [items(), { lumped: true }]]) {
    const { page, done } = await first({ items: list, ...options });
    try {
      await measured(page);
      assert.equal(await row(page, NAME.zh).count(), 0);
      assert.equal(await page.locator(".board:visible").count(), 2, "projects, and what they share");
      assert.equal(await page.locator(".legend .key").count() - await page.locator(".legend .key[hidden]").count(), 5, "no room is kept for a kind it does not have");
      assert.ok(!(await legend(page)).some((k) => k.says.includes("Agent")));
      if (options.lumped) assert.match(await row(page, "开发工具缓存").innerText(), /14 项/);
    } finally { await done(); }
  }
});

test("the first scan reads well in both languages and themes, at every width", async () => {
  await everywhere({ items: items(), scanned: false, scanMs: 600, untilTold: true }, async (page) => { await measured(page); return page.locator("main .column").first(); }, async (page, box, lang) => {
    assert.match(await row(page, NAME[lang]).innerText(), lang === "zh" ? /11 项 · 直接删除，不能撤销/ : /11 items · deleted for good, this cannot be undone/);
  });
});
