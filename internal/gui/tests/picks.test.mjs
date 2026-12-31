// What is ticked is what someone agreed to: a tick ends with its row, "none" holds for
// what is still to come, and a box for several takes nothing that has to be picked by hand.
import test from "node:test";
import assert from "node:assert/strict";
import { card, dock, press, sheet, still, unfold, visit } from "./browser.mjs";
import { fixture } from "./mock.mjs";
import { few, folder, little } from "./temps.mjs";

const late = () => ({ items: few(), inventory: little() });
const temps = (page) => card(page, "temp");
const head = (box) => box.locator(".group-head").first();
const line = (page, name) => page.locator('.card[data-row="temp"] .items .group', { hasText: name });
const row = (page, id) => page.locator(`.item[data-row="${id}"]`);
const label = (page) => dock(page).locator(".dock-label").innerText();
const button = (page, name) => dock(page).getByRole("button", { name });
const sent = async (page, server) => {
  await button(page, "清理…").click();
  await sheet(page).locator(".danger").waitFor();
  return server.calls.filter((c) => c.name === "plan").at(-1).body.ids;
};
// The page looks for something new by itself, but only every few seconds.
const renewed = async (page, server, change) => {
  server.refit(change);
  await page.evaluate(() => document.dispatchEvent(new Event("visibilitychange")));
  await page.waitForFunction((id) => import("/js/store.js").then(({ store }) => store.scanId === id), server.state.result.scanId);
  await still(page);
};
const FOLDER = "/private/tmp/probe";
// One cache in one folder, whose id goes by what is in it.
const cache = (id, kind, bytes, pieces) => folder(FOLDER, "codex", 3, [[kind, bytes, `${kind}-cache`, pieces]]).map((i) => ({ ...i, id }));

test("a tick by hand ends when its row is gone or another, and is not back with the old one", async () => {
  const A = cache("A", "pip", 300e6, 2), B = cache("B", "pip", 340e6, 3);
  const { page, server, done } = await visit({ items: [], late: { items: A, inventory: [] } });
  try {
    await unfold(page, head(temps(page)));
    await unfold(page, head(line(page, "probe")));
    await row(page, "A").locator("input").check();
    assert.equal(await label(page), "已选 1 项");
    await renewed(page, server, () => B);
    assert.equal(await label(page), "没有选中任何项", "there is more in it than someone agreed to");
    await row(page, "B").locator("input").check();
    await row(page, "B").locator("input").uncheck();
    await renewed(page, server, () => A);
    assert.equal(await row(page, "A").locator("input").isChecked(), false, "the last word was no");
    assert.equal(await button(page, "清理…").isDisabled(), true);
    // The same for a row that was only away for a while.
    await row(page, "A").locator("input").check();
    await renewed(page, server, () => []);
    await renewed(page, server, () => A);
    assert.equal(await row(page, "A").locator("input").isChecked(), false);
  } finally { await done(); }
});

test("what was taken out by hand stays out, also after it was away and came back as another", async () => {
  const A = cache("A", "go", 900e6, 3), B = cache("B", "go", 950e6, 4);
  const { page, server, done } = await visit({ items: [], late: { items: A, inventory: [] } });
  try {
    await unfold(page, head(temps(page)));
    await unfold(page, head(line(page, "probe")));
    await row(page, "A").locator("input").uncheck();
    await renewed(page, server, () => []);
    await renewed(page, server, () => B);
    assert.equal(await row(page, "B").locator("input").isChecked(), false);
    assert.equal(await label(page), "没有选中任何项");
    await button(page, "恢复默认").click();
    assert.equal(await row(page, "B").locator("input").isChecked(), true, "until the defaults are asked for");
    await row(page, "B").locator("input").uncheck();
    await row(page, "B").locator("input").check();
    await renewed(page, server, () => A);
    assert.equal(await row(page, "A").locator("input").isChecked(), true, "or it is ticked again: then nothing is held against it");
  } finally { await done(); }
});

test("ticking it again is the last word, also when AJK thought otherwise of it before", async () => {
  const hand = (id) => folder(FOLDER, "codex", 3, [["go", 900e6, "gocache", 3, true]]).map((i) => ({ ...i, id }));
  const { page, server, done } = await visit({ items: [], late: { items: hand("A"), inventory: [] } });
  try {
    await unfold(page, head(temps(page)));
    await unfold(page, head(line(page, "probe")));
    await row(page, "A").locator("input").check();
    await row(page, "A").locator("input").uncheck();
    await renewed(page, server, () => cache("B", "go", 900e6, 3));
    assert.equal(await row(page, "B").locator("input").isChecked(), false, "it was taken out");
    await row(page, "B").locator("input").check();
    await renewed(page, server, () => cache("C", "go", 950e6, 4));
    assert.equal(await row(page, "C").locator("input").isChecked(), true, "and then ticked again");
    assert.equal(await label(page), "已选 1 项");
  } finally { await done(); }
});

// The first scan is over with its first part.
async function first() {
  const it = await visit({ late: late(), scanned: false, scanMs: 300, untilTold: true });
  await it.page.locator(".board").first().waitFor();
  it.server.finish();
  await dock(it.page).waitFor();
  await still(it.page);
  return it;
}
const rest = async (page, server) => { server.finish(); await temps(page).locator("button.group-head").first().waitFor(); await page.waitForFunction(() => !document.querySelector(".coming")); await still(page); };

test("nothing at all, said while the rest is still looked for, holds for the rest", async () => {
  const { page, server, done } = await first();
  try {
    await button(page, "全不选").click();
    await rest(page, server);
    assert.equal(await label(page), "没有选中任何项", "what came in later is not ticked either");
    assert.equal(await temps(page).locator(".group-row input").first().isChecked(), false);
    const one = page.locator('.group[data-row^="project "] .group-row input').first();
    await one.check();
    const ids = await sent(page, server);
    assert.ok(ids.length && !ids.some((id) => id.startsWith("temp")), `only what was ticked by hand is asked about: ${ids}`);
    await sheet(page).getByRole("button", { name: "取消" }).click();
    await button(page, "恢复默认").click();
    await still(page);
    assert.match(await temps(page).innerText(), /3\/3/, "the defaults are back when they are asked for");
  } finally { await done(); }
});

test("a scan the user asks for ends it, and one that goes on by itself does not", async () => {
  const { page, server, done } = await first();
  try {
    await button(page, "全不选").click();
    // The check stops the scan, and it goes on once the sheet is closed.
    const one = page.locator('.group[data-row^="project "] .group-row input').first();
    await one.check();
    await sent(page, server);
    await sheet(page).getByRole("button", { name: "取消" }).click();
    await page.waitForFunction(() => document.querySelector(".top").matches(".busy"));
    server.finish();
    await page.locator(".coming").waitFor();
    await rest(page, server);
    assert.doesNotMatch(await temps(page).innerText(), /\d\/3/, "still none of it");
    await page.locator(".top").getByRole("button", { name: "重新扫描" }).click();
    await page.waitForFunction(() => document.querySelector(".top").matches(".busy"));
    server.finish();
    await page.locator(".coming").waitFor();
    // Said again meanwhile, it counts again.
    await button(page, "全不选").click();
    await rest(page, server);
    assert.equal(await label(page), "没有选中任何项");
    server.refit((items) => [...items, ...folder("/private/tmp/new-one", "codex", 2, [["go", 700e6, "gocache", 2]])]);
    await page.locator(".top").getByRole("button", { name: "重新扫描" }).click();
    await page.waitForFunction(() => document.querySelector(".top").matches(".busy"));
    server.finish();
    await page.locator(".coming").waitFor();
    await rest(page, server);
    assert.equal(await label(page), "已选 1 项", "what is new in a scan someone asked for is ticked as usual");
  } finally { await done(); }
});

test("a box for several takes what can be made again, and the rest is ticked one by one", async () => {
  const { page, server, done } = await visit({ items: [], late: { items: [...folder(FOLDER, "claudecode", 3, [["go", 900e6, "gocache", 3], ["go", 300e6, "gocache", 2, true]]), ...folder("/private/tmp/by-hand", "codex", 2, [["pip", 200e6, "pip-cache"], ["build", 40e6, "web/dist"]])], inventory: [] } });
  try {
    const all = temps(page).locator(".group-row input").first();
    assert.equal(await all.isChecked(), true, "all of what it stands for is ticked");
    assert.equal(await all.evaluate((b) => b.indeterminate), false);
    assert.match(await head(temps(page)).innerText(), /1\/1/);
    await unfold(page, head(temps(page)));
    const box = line(page, "probe").locator(".group-row input");
    await box.uncheck();
    assert.equal(await label(page), "没有选中任何项");
    await box.check();
    assert.equal(await label(page), "已选 1 项", "the one for the Trash stays out");
    await all.uncheck();
    await all.check();
    assert.equal(await label(page), "已选 1 项");
    // Nothing in this one can be taken along, and it says what to do instead.
    const hand = line(page, "by-hand");
    assert.equal(await hand.locator(".group-row input").count(), 0);
    assert.match(await hand.innerText(), /by-hand\s*移到废纸篓\s+展开逐个勾 · pip 缓存、dist/);
    await unfold(page, head(line(page, "probe")));
    await row(page, `temp ${FOLDER} 1`).locator("input").check();
    assert.equal(await box.evaluate((b) => b.checked && !b.indeterminate), true, "what is ticked by hand changes nothing about the box");
    assert.match(await head(temps(page)).innerText(), /1\/1 \+1/);
    assert.deepEqual(await sent(page, server), [`temp ${FOLDER} 0`, `temp ${FOLDER} 1`]);
    await sheet(page).getByRole("button", { name: "取消" }).click();
    await button(page, "全不选").click();
    assert.equal(await label(page), "没有选中任何项", "none is none, also of those");
  } finally { await done(); }
});

test("where all of it is picked by hand the card has no box either, and says how", async () => {
  const { page, done } = await visit({ items: [], late: { items: folder(FOLDER, "codex", 3, [["pip", 300e6, "pip-cache", 2]]), inventory: [] } });
  try {
    assert.equal(await temps(page).locator(".group-row input").count(), 0);
    assert.match(await head(temps(page)).innerText(), /1 项 · 只移到废纸篓，展开逐个勾/);
  } finally { await done(); }
});

test("boxes with the same name say which folder, how much, and what happens to it", async () => {
  for (const [lang, all, one, rows] of [
    ["zh", "选择临时目录里能重新生成的 3 项，5.5 GB，直接删除", "选择 uv-check-7 里能重新生成的 1 项，2.5 GB，直接删除", ["选择 uv-check-7 里的 uv 缓存，2.5 GB，直接删除", "选择 uv-check-7 里的 uv 缓存，300 MB，移到废纸篓"]],
    ["en", "Select the 3 items in temporary folders that can be made again, 5.5 GB, deleted for good", "Select the 1 item in uv-check-7 that can be made again, 2.5 GB, deleted for good", ["Select uv cache in uv-check-7, 2.5 GB, deleted for good", "Select uv cache in uv-check-7, 300 MB, moved to the Trash"]],
  ]) {
    const { page, done } = await visit({ items: [], late: late(), lang });
    try {
      assert.equal(await temps(page).getByRole("checkbox").first().getAttribute("aria-label"), all);
      await unfold(page, head(temps(page)));
      await unfold(page, head(line(page, "uv-check-7")));
      await unfold(page, head(line(page, "lab-ui")));
      assert.deepEqual(await line(page, "uv-check-7").getByRole("checkbox").evaluateAll((boxes) => boxes.map((b) => b.getAttribute("aria-label"))), [one, ...rows]);
      const names = await temps(page).getByRole("checkbox").evaluateAll((boxes) => boxes.map((b) => b.getAttribute("aria-label")));
      assert.equal(new Set(names).size, names.length, `no two are called the same: ${names}`);
    } finally { await done(); }
  }
});

test("what cannot be cleaned now is not among what can be made again", async () => {
  for (const [lang, says] of [["zh", /7 项 · 3 项能重新生成，3 项只移到废纸篓，1 项现在不能清/], ["en", /7 items · 3 can be made again, 3 only go to the Trash, 1 cannot be cleaned now/]]) {
    const { page, done } = await visit({ items: fixture(), late: late(), lang });
    try { assert.match(await head(temps(page)).innerText(), says); } finally { await done(); }
  }
});
