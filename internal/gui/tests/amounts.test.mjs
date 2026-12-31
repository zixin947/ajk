// How much is freed is only said of what is deleted. What goes to the Trash takes its
// room until that is emptied, and what is still being checked is not cleaned yet.
import test from "node:test";
import assert from "node:assert/strict";
import { card, dock, endpoint, sheet, still, unfold, visit, widen } from "./browser.mjs";
import { few, folder, little, plenty } from "./temps.mjs";

const temps = (page) => card(page, "temp");
const head = (box) => box.locator(".group-head").first();
const line = (page, name) => page.locator('.card[data-row="temp"] .items .group', { hasText: name });
const row = (page, id) => page.locator(`.item[data-row="${id}"]`);
const figure = async (page) => (await page.locator(".summary .figure").innerText()).replace(/\s+/g, " ");
const FOLDER = "/private/tmp/probe", MIXED = () => folder(FOLDER, "claudecode", 3, [["go", 900e6, "gocache", 3], ["go", 300e6, "gocache", 2, true]]);
const go = async (page) => {
  await dock(page).getByRole("button", { name: "清理…" }).click();
  await sheet(page).locator(".danger").click();
  await page.locator(".summary.working").waitFor();
};
const open = async (page, ...ids) => {
  await unfold(page, head(temps(page)));
  await unfold(page, head(line(page, FOLDER.split("/").pop())));
  for (const id of ids) await row(page, id).locator("input").check();
};
const told = (page, words) => page.waitForFunction((words) => document.querySelector(".summary").innerText.replace(/\s+/g, " ").includes(words), words);

test("the large number is what is freed, and what goes to the Trash is said apart", async () => {
  const { usage } = plenty(), pip = folder(FOLDER, "codex", 3, [["pip", 300e6, "pip-cache", 2]]);
  usage.state.result.items = pip;
  const { page, done } = await visit({ usage });
  try {
    await open(page, pip[0].id);
    await still(page);
    assert.equal(await figure(page), "0 B");
    assert.match(await page.locator(".summary").innerText(), /另有 300 MB 移到废纸篓，清空后才腾出/);
    assert.match(await dock(page).innerText(), /已选 1 项\s+另有 300 MB 移到废纸篓，清空后才腾出/);
  } finally { await done(); }
  const { page: next, done: over } = await visit({ items: [], late: { items: MIXED(), inventory: [] } });
  try {
    await open(next, `temp ${FOLDER} 1`);
    await still(next);
    assert.equal(await figure(next), "900 MB");
    assert.match(await next.locator(".summary").innerText(), /已选 2 项，其中 900 MB 是临时测试缓存 · 另有 300 MB 移到废纸篓，清空后才腾出/);
    assert.match(await dock(next).innerText(), /已选 2 项\s+900 MB\s+另有 300 MB 移到废纸篓，清空后才腾出/);
  } finally { await over(); }
});

test("what is still being checked is in none of these, and what of it would only go to the Trash is not called less", async () => {
  const { page, done } = await visit({ items: [], late: { items: few(), inventory: little() }, asBefore: true, scanMs: 300, untilTold: true });
  try {
    await unfold(page, head(temps(page)));
    await unfold(page, head(line(page, "uv-check-7")));
    await row(page, "temp /private/tmp/uv-check-7 1").locator("input").check();
    await still(page);
    assert.equal(await figure(page), "0 B");
    assert.match(await dock(page).innerText(), /已选 4 项\s+另有 5\.8 GB 还在核对，这次先不清/);
    assert.doesNotMatch(await dock(page).innerText(), /废纸篓/, "it is not going there this time");
    await dock(page).getByRole("button", { name: "清理…" }).click();
    await page.waitForFunction(() => document.querySelector("#sheet-title")?.textContent === "正在重新扫描，扫描完再清这些");
    assert.match(await sheet(page).innerText(), /先不清 4 项\s+少腾 5\.5 GB\s+上次在临时目录里找到的，要重新核对过才能清，勾选会留着。其中 300 MB 会移到废纸篓。[\s\S]*uv-check-7 · uv 缓存\s+移到废纸篓 · 300 MB/);
  } finally { await done(); }
});

test("the panel in the menu bar tells it apart, too", async () => {
  const { page, done } = await visit({ late: { items: few(), inventory: little() }, asBefore: true, scanMs: 60000, shell: "app" }, { path: "?mode=panel", viewport: { width: 360, height: 560 } });
  try {
    await page.locator(".panel .figure").waitFor();
    const said = (await page.locator(".panel").innerText()).replace(/\s+/g, " ");
    assert.match(said, /12\.0 GB 另有 5\.5 GB 还在核对，这次先不清/);
    assert.equal(await page.locator(".panel").evaluate((e) => e.scrollHeight <= e.clientHeight), true, "and all of it fits");
  } finally { await done(); }
});

const summary = async (page) => (await page.locator(".summary").innerText()).replace(/\s+/g, " ");
// What has set off so far, and how far from the middle of the row it belongs to.
const fly = (page) => page.evaluate(() => {
  window.flown = [];
  new MutationObserver((all) => { for (const el of all.flatMap((m) => [...m.addedNodes])) if (!el.matches(".crumb")) window.flown.push(Number(el.firstChild.getAnimations()[0].effect.getKeyframes()[0].transform.match(/\((-?[\d.]+)px/)[1]) + parseFloat(el.firstChild.style.width) / 2); }).observe(document.querySelector(".pour"), { childList: true });
});
const middle = (page, id) => row(page, id).evaluate((e) => { const at = e.getBoundingClientRect(); return at.top + at.height / 2; });

test("while it cleans it says how much that freed so far, what went to the Trash, and which rows are gone", async () => {
  // The backend takes them in an order of its own: here the last one first.
  const { page, server, done } = await visit({ items: [], late: { items: MIXED(), inventory: [] }, stepMs: Infinity, turns: (all) => [all[4], ...all.slice(0, 4)] }, { reducedMotion: "no-preference" });
  const [go0, go1] = [`temp ${FOLDER} 0`, `temp ${FOLDER} 1`];
  try {
    await open(page, go1);
    await go(page);
    assert.match(await summary(page), /正在清理 0 B 0 \/ 5 处/);
    await still(page);
    await fly(page);
    const from = await middle(page, go1);
    server.step();
    await told(page, "0 B 1 / 5 处 · 另有 150 MB 移到废纸篓");
    await page.waitForFunction(() => window.flown.length === 1);
    assert.ok(Math.abs((await page.evaluate(() => window.flown[0])) - from) < 2, "it flies from the row it was in, and not from the first one");
    server.step(); server.step();
    await told(page, "600 MB 3 / 5 处 · 另有 150 MB 移到废纸篓");
    assert.deepEqual([await row(page, go0).isVisible(), await row(page, go1).isVisible()], [true, true], "some of each is still there");
    assert.match(await head(temps(page)).innerText(), /1\.2 GB/);
    server.step();
    await told(page, "900 MB 4 / 5 处 · 另有 150 MB 移到废纸篓");
    await row(page, go0).waitFor({ state: "hidden" });
    assert.equal(await row(page, go1).isVisible(), true);
    assert.match(await head(temps(page)).innerText(), /300 MB/);
    server.step();
    await told(page, "900 MB 5 / 5 处 · 另有 300 MB 移到废纸篓");
    await row(page, go1).waitFor({ state: "hidden" });
    server.step();
    await page.locator(".summary.finished").waitFor();
    await still(page);
    assert.match(await summary(page), /900 MB 清理了 5 处.*另有 300 MB 移到了废纸篓，清空后才会腾出/);
  } finally { await done(); }
});

test("a clean-up that only fills the Trash says so while it does, in both languages and in a narrow window", async () => {
  const items = folder(FOLDER, "codex", 3, [["pip", 300e6, "pip-cache", 3]]);
  for (const [lang, said] of [["zh", /正在移到废纸篓 200 MB 2 \/ 3 处 · 清空废纸篓后才会真正腾出空间/], ["en", /Moving to the Trash 200 MB 2 of 3 places · Space is only freed once you empty the Trash/]]) {
    const { page, server, done } = await visit({ items: [], late: { items, inventory: [] }, stepMs: Infinity, lang });
    try {
      await open(page, items[0].id);
      await dock(page).locator(".btn.ink").click();
      await sheet(page).locator(".danger").click();
      await page.locator(".summary.working").waitFor();
      server.step(); server.step();
      await told(page, "200 MB 2 ");
      assert.match(await summary(page), said);
      await widen(page);
      for (const width of [1080, 640, 400, 320]) {
        await page.setViewportSize({ width, height: 740 });
        assert.deepEqual(await page.evaluate(() => { const top = document.querySelector(".summary"), edge = top.querySelector(".face").getBoundingClientRect().left, words = document.createRange(); return [...top.querySelectorAll(".lead p > *")].filter((e) => e.textContent).flatMap((e) => { words.selectNodeContents(e); return e.matches(".path") ? [] : [...words.getClientRects()].filter((at) => at.right > edge + 0.5).map((at) => `${e.textContent}: ${at.right - edge}`); }); }), [], `${lang} ${width}`);
      }
    } finally { await done(); }
  }
});

test("what does not add up is not said, and no row goes for it", async () => {
  const last = (server) => server.state.run.recent.at(-1), id = `temp ${FOLDER} 0`;
  // stays: whether the row it is about is still there after the last of its three pieces.
  for (const [what, spoil, sure, stays] of [
    ["more than there is", (server) => { server.state.run.trashBytes = server.state.run.bytes + 1; }],
    ["less than nothing", (server) => { server.state.run.trashBytes = -1; }],
    ["something that is no number", (server) => { server.state.run.trashBytes = null; }],
    ["one it does not say it of", (server) => { last(server).deleteMode = ""; }],
    ["one that went there and is not in the sum", (server) => { last(server).deleteMode = "trash"; }, false, true],
    ["a row that is not on the page", (server) => { last(server).rowId = "nobody"; }, true, true],
    ["no row", (server) => { delete last(server).rowId; }, true, true],
  ]) {
    const { page, server, done } = await visit({ items: [], late: { items: MIXED(), inventory: [] }, stepMs: Infinity });
    try {
      await open(page, `temp ${FOLDER} 1`);
      await go(page);
      server.step();
      spoil(server);
      await told(page, "1 / 5 处");
      server.step(); server.step();
      await told(page, "3 / 5 处");
      if (sure) await told(page, "900 MB"); // that is right all the same
      if (!sure) assert.match(await summary(page), /3 \/ 5 处 能腾出多少，清完才知道/, what);
      if (stays) {
        // With the second answer from here the one before has been gone through, and a row that is to fold is marked at once.
        for (let n = 0; n < 2; n++) await page.waitForResponse(endpoint("progress"));
        assert.equal(await row(page, id).and(page.locator(":not([data-gone])")).isVisible(), true, what);
      } else await row(page, id).waitFor({ state: "hidden" });
      server.step(); server.step(); server.step();
      await page.locator(".summary.finished").waitFor();
      await still(page);
      assert.match(await summary(page), /900 MB 清理了 5 处/, what);
    } finally { await done(); }
  }
});

test("a clean-up that does not say what of it went to the Trash only counts places, until it is over", async () => {
  const { page, server, done } = await visit({ items: [], late: { items: MIXED(), inventory: [] }, stepMs: Infinity, brief: true });
  try {
    await open(page, `temp ${FOLDER} 1`);
    await go(page);
    assert.match(await page.locator(".summary").innerText(), /0 \/ 5\s*处\s+能腾出多少，清完才知道/);
    // All at once, as on a fast disk: the page hears of five pieces in one answer.
    for (let n = 0; n < 5; n++) server.step();
    await told(page, "5 / 5 处");
    await page.waitForTimeout(400);
    assert.doesNotMatch(await page.locator(".summary").innerText(), /[KMG]B/, "it cannot be told what of it went where");
    assert.equal(await row(page, `temp ${FOLDER} 0`).isVisible() && await row(page, `temp ${FOLDER} 1`).isVisible(), true, "and no row goes on a guess");
    assert.match(await head(temps(page)).innerText(), /1\.2 GB/);
    server.step();
    await page.locator(".summary.finished").waitFor();
    await still(page);
    assert.match(await page.locator(".summary").innerText(), /900\s+MB\s+清理了 5 处[\s\S]*另有 300 MB 移到了废纸篓，清空后才会腾出/);
    assert.equal(await temps(page).count(), 0);
  } finally { await done(); }
});

test("nothing is made up for what was missed while the window was hidden", async () => {
  const items = folder(FOLDER, "codex", 3, [["pip", 1.5e9, "pip-cache", 15]]);
  for (const brief of [false, true]) {
  const { page, server, done } = await visit({ items: [], late: { items, inventory: [] }, stepMs: Infinity, brief });
  try {
    await open(page, items[0].id);
    await go(page);
    const hide = (away) => page.evaluate((away) => { Object.defineProperty(document, "hidden", { configurable: true, value: away }); document.dispatchEvent(new Event("visibilitychange")); }, away);
    await hide(true);
    await page.route(endpoint("progress"), (route) => route.abort());
    for (let n = 0; n < 15; n++) server.step();
    await page.waitForTimeout(500);
    await page.unroute(endpoint("progress"));
    await hide(false);
    await told(page, "15 / 15 处"); // only the last 12 are told of
    await page.waitForTimeout(400);
    if (brief) assert.doesNotMatch(await page.locator(".summary").innerText(), /[KMG]B/); else await told(page, "正在移到废纸篓 1.5 GB");
    assert.equal(await row(page, items[0].id).isVisible(), true, "three of its pieces were not heard of");
    server.step();
    await page.locator(".summary.finished").waitFor();
    assert.match(await page.locator(".summary").innerText(), /已移到废纸篓\s+1\.5\s+GB/);
  } finally { await done(); }
  }
});

test("a page opened anew in the middle of it, or cut off for a while, goes on where it is", async () => {
  const { page, server, done } = await visit({ items: [], late: { items: MIXED(), inventory: [] }, stepMs: Infinity });
  try {
    await open(page, `temp ${FOLDER} 1`);
    await go(page);
    server.step();
    await told(page, "300 MB 1 / 5 处");
    await page.route(endpoint("progress"), (route) => route.abort());
    await page.getByText("连不上 AJK").waitFor();
    for (let n = 0; n < 3; n++) server.step();
    await page.unroute(endpoint("progress"));
    await told(page, "900 MB 4 / 5 处 · 另有 150 MB 移到废纸篓");
    await row(page, `temp ${FOLDER} 0`).waitFor({ state: "hidden" });
    await page.reload();
    await told(page, "900 MB 4 / 5 项 · 另有 150 MB 移到废纸篓");
    server.step(); server.step();
    await page.locator(".summary.finished").waitFor();
    await told(page, "900 MB 清理了 5 项");
  } finally { await done(); }
});

test("without that, a page opened anew in the middle of it says no more than it knows", async () => {
  const { page, server, done } = await visit({ items: [], late: { items: MIXED(), inventory: [] }, stepMs: Infinity, brief: true });
  try {
    await open(page, `temp ${FOLDER} 1`);
    await go(page);
    server.step();
    await told(page, "1 / 5 处");
    await page.route(endpoint("progress"), (route) => route.abort());
    await page.getByText("连不上 AJK").waitFor();
    for (let n = 0; n < 3; n++) server.step();
    await page.unroute(endpoint("progress"));
    await told(page, "4 / 5 处");
    assert.doesNotMatch(await page.locator(".summary").innerText(), /[KMG]B/);
    await page.reload();
    await told(page, "4 / 5");
    assert.doesNotMatch(await page.locator(".summary").innerText(), /[KMG]B/, "what was confirmed is not known here any more");
    server.step(); server.step();
    await page.locator(".summary").getByText("900").waitFor();
  } finally { await done(); }
});

test("one that fails between others is said once it is over, and the row stays with the rest of it", async () => {
  const items = folder(FOLDER, "claudecode", 3, [["go", 900e6, "gocache", 3], ["node", 500e6, "web/node_modules"]]);
  const { page, server, done } = await visit({ items: [], late: { items, inventory: [] }, stepMs: Infinity, fail: [`${items[0].id}:1`] });
  try {
    await open(page);
    await go(page);
    // Nothing of this goes to the Trash, so the amount is right all along.
    for (let n = 0; n < 4; n++) server.step();
    await told(page, "4 / 4 处");
    await told(page, "1.1 GB");
    await row(page, items[1].id).waitFor({ state: "hidden" });
    assert.equal(await row(page, items[0].id).isVisible(), true);
    assert.equal(await page.locator(".item.missed").getAttribute("data-row"), items[0].id, "and it is marked");
    server.step();
    await page.locator(".summary.finished").waitFor();
    await still(page);
    assert.match(await page.locator(".summary").innerText(), /1\.1\s+GB[\s\S]*1 项没有清理[\s\S]*gocache\/1/);
    assert.equal(await row(page, items[0].id).isVisible(), true);
  } finally { await done(); }
});

const read = (server) => server.calls.filter((c) => c.name === "history/detail").map((c) => c.body.runId);

test("the history says what was freed and what went to the Trash", async () => {
  const { page, server, done } = await visit({ items: [], late: { items: MIXED(), inventory: [] } });
  try {
    await open(page, `temp ${FOLDER} 1`);
    await go(page);
    await page.locator(".summary.finished").waitFor();
    await page.evaluate(() => { location.hash = "history"; });
    await page.getByText("累计腾出约", { exact: true }).waitFor();
    await still(page);
    assert.equal(await figure(page), "8.9 GB");
    assert.match(await page.locator(".summary").innerText(), /3 次清理 · 另有 300 MB 移到废纸篓/);
    const run = page.locator("main .card .group").first();
    assert.match(await run.innerText(), /5 项 · 300 MB 移到废纸篓\s+900 MB/);
    assert.deepEqual(read(server), [], "the list says so itself");
    await unfold(page, head(run));
    assert.match(await run.locator(".item").last().innerText(), /移到了废纸篓，清空后才腾出\s+150 MB/);
    assert.deepEqual(read(server), [server.state.history[0].runId], "only the open one is read");
  } finally { await done(); }
});

// A long history: each run freed 100 MB and moved 50 MB to the Trash.
const long = (n) => Array.from({ length: n }, (_, k) => ({ runId: `L${k}`, time: new Date(Date.now() - k * 36e5).toISOString(), bytes: 150e6, success: 2, failed: 0, complete: true, items: [{ type: "item", kind: "build", path: `/private/tmp/p${k}/a`, result: { bytes: 100e6, mode: "permanent" } }, { type: "item", kind: "build", path: `/private/tmp/p${k}/b`, result: { bytes: 50e6, mode: "trash" } }] }));

test("however long the history is, the sum is right at once and no record is read for it", async () => {
  const { page, server, done } = await visit({ past: long(200) });
  try {
    server.state.history.length = 200;
    await page.reload();
    await page.evaluate(() => { location.hash = "history"; });
    await page.locator(".past").first().waitFor();
    assert.match(await page.locator(".summary").innerText(), /累计腾出约\s+20\.0\s+GB\s+200 次清理 · 另有 10\.0 GB 移到废纸篓/);
    assert.match(await page.locator(".past").nth(150).innerText(), /2 项 · 50\.0 MB 移到废纸篓\s+100 MB/);
    await page.locator("main").evaluate((e) => { e.scrollTop = e.scrollHeight; });
    await still(page);
    await page.waitForTimeout(300);
    assert.deepEqual(read(server), []);
    // Opened and shut and opened again while the answer is on its way, it is asked for once.
    const held = [];
    let wait = true;
    await page.route(endpoint("history/detail"), (route) => { if (wait) held.push(route); else return route.continue(); });
    const last = page.locator(".past").last();
    for (let n = 0; n < 3; n++) await last.click();
    for (let n = 0; n < 100 && !held.length; n++) await page.waitForTimeout(20);
    await page.waitForTimeout(200);
    assert.equal(held.length, 1);
    wait = false;
    await held[0].continue();
    await page.locator(".group.open .item").nth(1).waitFor();
    assert.deepEqual(read(server), ["L199"]);
  } finally { await done(); }
});

test("a clean-up still going on is in the sum with what it has done so far", async () => {
  const { page, server, done } = await visit({ past: long(1) });
  try {
    server.state.history.length = 1;
    Object.assign(server.state.history[0], { complete: false, pending: 1 });
    server.state.run = { status: "running", runId: "L0", done: 2, total: 4, bytes: 150e6, trashBytes: 50e6, success: 2, failed: 0, skipped: 0, current: "", error: "", items: [] };
    await page.reload();
    await page.evaluate(() => { location.hash = "history"; });
    await page.locator(".past").first().waitFor();
    assert.match(await page.locator(".summary").innerText(), /累计腾出约\s+100\s+MB\s+1 次清理 · 另有 50\.0 MB 移到废纸篓/);
  } finally { await done(); }
});

test("where nobody can tell any more, the history says how much was handled and promises nothing", async () => {
  for (const [lang, all, one, rest] of [["zh", /累计处理了\s+8\.0\s+GB\s+2 次清理 · 有的可能只是移到了废纸篓/, /处理了 7\.8 GB/, /3 项\s+212 MB/], ["en", /Handled in total\s+8\.0\s+GB\s+2 clean-ups · Some of it may only have gone to the Trash/, /7\.8 GB handled/, /3 items\s+212 MB/]]) {
    const { page, server, done } = await visit({ lang });
    try {
      for (const odd of [undefined, null, -1, 7.9e9, "0"]) { // nothing, or nothing that can be
        server.state.history[1].trashBytes = odd;
        await page.reload();
        await page.evaluate(() => { location.hash = "history"; });
        await page.locator(".past").first().waitFor();
        const said = await page.locator("main").innerText();
        assert.match(said, all, String(odd));
        assert.match(said, one, String(odd));
        assert.match(said, rest, "and of the other one it is known");
        assert.doesNotMatch(said, /腾出|freed|savings/);
      }
      await page.waitForTimeout(300);
      assert.deepEqual(read(server), [], "its records do not know either, so nobody asks them");
      // Longer words than a plain amount, and they fit in a narrow window as well.
      await widen(page);
      for (const width of [640, 400, 320]) {
        await page.setViewportSize({ width, height: 740 });
        assert.deepEqual(await page.evaluate(() => { const main = document.querySelector("main"); return [main.scrollWidth - main.clientWidth, ...[...document.querySelectorAll(".group-head, .group-head .name, .group-head .num")].map((e) => e.scrollWidth - e.clientWidth)].filter((over) => over > 0); }), [], `${lang} ${width}`);
      }
    } finally { await done(); }
  }
});

test("a record of one thing that went to the Trash does not call it freed", async () => {
  const past = [{ runId: "T1", time: new Date().toISOString(), bytes: 300e6, success: 1, failed: 0, complete: true, undoable: true, items: [{ type: "item", kind: "build", path: "/private/tmp/probe/pip-cache", plannedBytes: 300e6, result: { bytes: 300e6, mode: "trash", trashPath: "/Users/sam/.Trash/pip-cache" } }] }];
  const { page, server, done } = await visit({ past }, { path: "#history" });
  try {
    server.state.history.length = 1;
    await page.reload();
    await page.getByText("1 项 · 300 MB 移到废纸篓").waitFor();
    await unfold(page, page.locator(".past"));
    const said = await page.locator("main").innerText();
    assert.match(said, /预计 300 MB · 移到废纸篓，清空后才腾出/);
    assert.doesNotMatch(said, /约腾出|腾出约/);
  } finally { await done(); }
});

test("a record that does not say what was done with it is only said to be handled", async () => {
  const past = [{ runId: "T1", time: new Date().toISOString(), bytes: 300e6, success: 1, failed: 0, complete: true, items: [{ type: "item", kind: "build", path: "/private/tmp/probe/cache", plannedBytes: 300e6, result: { bytes: 300e6 } }] }];
  for (const [lang, all, one] of [["zh", /累计处理了\s+300\s+MB\s+1 次清理 · 有的可能只是移到了废纸篓/, /预计 300 MB · 处理了 300 MB/], ["en", /Handled in total\s+300\s+MB\s+1 clean-up · Some of it may only have gone to the Trash/, /Estimate 300 MB · 300 MB handled/]]) {
    const { page, server, done } = await visit({ past, lang });
    try {
      server.state.history.length = 1;
      await page.reload();
      await page.evaluate(() => { location.hash = "history"; });
      await unfold(page, page.locator(".past"));
      await page.locator(".group.open .item").first().waitFor();
      const said = await page.locator("main").innerText();
      assert.match(said, all);
      assert.match(said, one);
      assert.doesNotMatch(said, /腾出|freed|savings/i);
      assert.deepEqual(read(server), ["T1"], "read once, for being open");
    } finally { await done(); }
  }
});
