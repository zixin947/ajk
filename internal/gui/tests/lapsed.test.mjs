// What cannot go any more loses its tick by hand, whatever kind of row it is and however the
// page came to know: it is as the scan has it once it can go again. "None", "as found" and a
// box for several are meant for all of their rows, also for those that cannot be ticked then.
import test from "node:test";
import assert from "node:assert/strict";
import { card, dock, sheet, still, unfold, visit } from "./browser.mjs";
import { branches } from "./mock.mjs";
import { few, many, plain } from "./trees.mjs";
import { folder, little, wholes } from "./temps.mjs";

const TMP = "/private/tmp", WHOLE = wholes().find((i) => i.tempKind === "remainder" && i.path === `${TMP}/lab-review4`).id;
const found = () => [...few(), plain("harbor-dist", "harbor", "dist", 80e6, 2)];
const project = (page, name = "harbor") => card(page, "junk").locator(`.group[data-row="project /Users/sam/code/${name}"]`), head = (box) => box.locator(".group-head").first();
const box = (page, id) => page.locator(`.item[data-row="${id}"] input`), all = (of) => of.locator(".group-row input").first();
const button = (page, name) => dock(page).getByRole("button", { name }), label = (page) => dock(page).locator(".dock-label").innerText();
// The page has the list of now, and nothing goes on.
const at = async (page, server) => {
  const there = () => page.evaluate((id) => import("/js/store.js").then(({ store, busy }) => store.scanId === id && !busy()), server.state.result.scanId);
  for (let n = 0; !(await there()); n++) { assert.ok(n < 300, "the page never came to know"); await page.waitForTimeout(30); }
};
// Someone asks for a new scan, or the page sees by itself that there is another result.
const ways = {
  "by a new scan": async (page, server, change) => {
    server.next(change);
    const old = server.state.result.scanId;
    await page.locator(".top").getByRole("button", { name: "重新扫描" }).click();
    for (let n = 0; server.state.scan.status === "running" || server.state.result.scanId === old; n++) {
      assert.ok(n < 300, "rescan did not finish");
      await page.waitForTimeout(30);
    }
    await at(page, server);
    await still(page);
  },
  "by itself": async (page, server, change) => {
    server.refit(change);
    await page.evaluate(() => document.dispatchEvent(new Event("visibilitychange")));
    await at(page, server);
    await still(page);
  },
};
const states = {
  protected: (i) => [{ ...i, protected: "含打包资源" }],
  "in use": (i) => [{ ...i, protected: "正被占用", holders: [] }],
  gone: () => [],
};
const becomes = (ids, how) => (items) => items.flatMap((i) => (ids.includes(i.id) ? how(i) : [i]));
const sent = async (page, server) => {
  await button(page, "清理…").click();
  await sheet(page).locator(".danger").waitFor();
  return server.calls.filter((c) => c.name === "plan").at(-1).body.ids;
};
const open = async (page) => {
  await unfold(page, head(card(page, "temp")));
  await unfold(page, head(card(page, "temp").locator(".items .group", { hasText: "lab-review4" })));
  await unfold(page, head(project(page)));
};

const HAND = ["clean", "mixed", "harbor-dist", WHOLE];
for (const [state, how] of Object.entries(states)) test(`${state} for a while: a worktree, a whole folder and an ordinary row all lose their tick by hand`, async () => {
  const cases = Object.keys(ways).flatMap((way) => [[way, false], [way, true]]);
  await Promise.all(cases.map(async ([way, none]) => {
    const said = `${way}${none ? ", with none pressed meanwhile" : ""}`, late = { items: wholes(), inventory: little(), ms: 60 }, items = found(), before = [...items, ...late.items];
    const { page, server, done } = await visit({ items, late, scanMs: 200 });
    try {
      await open(page);
      const usual = await label(page);
      for (const id of HAND) { await box(page, id).check(); assert.equal(await box(page, id).isChecked(), true, id); }
      const changed = none ? [...HAND, "harbor-deps"] : HAND;
      await ways[way](page, server, becomes(changed, how));
      if (none) await button(page, "全不选").click(); else assert.equal(await label(page), usual, said);
      await ways[way](page, server, () => before);
      assert.deepEqual(await Promise.all([...HAND, "harbor-deps"].map((id) => box(page, id).isChecked())), [false, false, false, false, !none], said);
      if (none) {
        assert.equal(await label(page), "没有选中任何项", said);
        await box(page, "harbor-deps").check();
        assert.deepEqual(await sent(page, server), ["harbor-deps"], said);
      } else {
        const ids = await sent(page, server);
        assert.deepEqual(HAND.filter((id) => ids.includes(id)), [], said);
        assert.equal(ids.includes("harbor-deps"), true, said);
      }
    } finally { await done(); }
  }));
});

test("as found also ends a no for what cannot be ticked at the time", async () => {
  await Promise.all(Object.keys(ways).map(async (way) => {
    const { page, server, done } = await visit({ items: found(), scanMs: 200 }), before = found();
    try {
      await unfold(page, head(project(page)));
      await box(page, "harbor-deps").uncheck();
      await ways[way](page, server, becomes(["harbor-deps", "clean"], states.protected));
      await button(page, "全不选").click();
      await button(page, "恢复默认").click();
      await ways[way](page, server, () => before);
      assert.deepEqual([await box(page, "harbor-deps").isChecked(), await box(page, "clean").isChecked()], [true, false], way);
    } finally { await done(); }
  }));
});

test("a box for several is meant for those of its rows that cannot go now as well, and ticks none ahead of time", async () => {
  const { page, server, done } = await visit({ items: found(), scanMs: 200 }), before = found();
  try {
    await unfold(page, head(project(page)));
    const held = becomes(["harbor-deps", "clean"], states["in use"]), back = () => ways["by itself"](page, server, () => before), on = () => Promise.all(["harbor-deps", "clean", "harbor-dist", "mixed"].map((id) => box(page, id).isChecked()));
    await ways["by itself"](page, server, held);
    await all(project(page)).check();
    await all(project(page)).uncheck();
    await back();
    assert.deepEqual(await on(), [false, false, false, false], "taken out with the rest");
    await ways["by itself"](page, server, held);
    await all(project(page)).check();
    await back();
    assert.deepEqual(await on(), [true, false, true, false], "as found, and only what could be ticked is ticked");
  } finally { await done(); }
});

test("so are the box of many worktrees, the one of a temporary folder and the one of branches", async () => {
  const twigs = branches().map((b) => ({ ...b, merged: "yes" })), temps = folder(`${TMP}/probe`, "codex", 3, [["pip", 300e6, "pip-cache", 2], ["node", 200e6, "web/node_modules"]]), before = [...many(), ...temps];
  const { page, server, done } = await visit({ items: many(), late: { items: temps, inventory: [], ms: 60 }, twigs, scanMs: 200 });
  try {
    await unfold(page, head(project(page, "lantern")));
    const trees = page.locator('.group[data-row^="trees "]'), temp = card(page, "temp"), pip = temps[0].id;
    await unfold(page, head(temp));
    const overrides = () => page.evaluate(() => import("/js/store.js").then(({ store }) => Object.fromEntries(store.overrides)));
    await ways["by itself"](page, server, becomes(["free-1", "free-2", pip], states["in use"]));
    await all(trees).check();
    await all(trees).uncheck();
    await all(temp).uncheck();
    let now = await overrides();
    assert.deepEqual([now["free-1"], now["free-2"], now["free-3"], now[pip]], [false, false, false, false]);
    await all(trees).check();
    await all(temp).check();
    now = await overrides();
    assert.deepEqual([now["free-1"], now["free-2"], now["free-3"], now[pip]], [undefined, undefined, true, undefined]);
    assert.equal(Object.keys(now).some((id) => id.startsWith("bin-")), false, "what only goes to the Trash is still ticked row by row");
    await ways["by itself"](page, server, () => before);
    now = await overrides();
    assert.deepEqual([now["free-1"], now["free-3"], now[pip]], [undefined, true, undefined]);
  } finally { await done(); }
});

test("a branch that cannot go for a while is not ticked when it can again", async () => {
  const twigs = branches();
  await Promise.all(Object.keys(ways).map(async (way) => {
    const { page, server, done } = await visit({ items: found(), twigs: structuredClone(twigs), scanMs: 200 });
    try {
      const own = card(page, "branches"), tick = own.locator('.item[data-row="b1"] input');
      await unfold(page, own.getByRole("button").first());
      await tick.check();
      assert.match(await label(page), /1 个分支/);
      server.twig("b1", { protected: "正在工作区里使用" });
      await ways[way](page, server, (items) => items);
      assert.doesNotMatch(await label(page), /个分支/);
      server.twig("b1", { protected: "" });
      await ways[way](page, server, (items) => items);
      assert.equal(await tick.isChecked(), false, way);
      assert.doesNotMatch(await label(page), /个分支/);
    } finally { await done(); }
  }));
});
