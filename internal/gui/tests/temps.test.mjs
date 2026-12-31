// The Mac answers a scan twice: first with everything but the test caches in temporary
// folders, which take minutes to go through, and then with those too.
// Besides, there is what only shows its size.
import test from "node:test";
import assert from "node:assert/strict";
import * as model from "../assets/js/model.js";
import { card, dock, everywhere, press, sheet, still, unfold, visit, watchCopies } from "./browser.mjs";
import { fixture } from "./mock.mjs";
import { few, folder, little, plenty, real } from "./temps.mjs";

const late = () => ({ items: few(), inventory: little() });
const temps = (page) => card(page, "temp"), only = (page) => card(page, "inventory");
const head = (box) => box.locator(".group-head").first();
const line = (page, name) => page.locator('.card[data-row="temp"] .items .group', { hasText: name });
const row = (page, id) => page.locator(`.item[data-row="${id}"]`);
const plans = (server) => server.calls.filter((c) => c.name === "plan").map((c) => c.body);
const scans = (server) => server.calls.filter((c) => c.name === "scan").length;
const state = (server) => server.asked.filter((path) => path.startsWith("state")).length;
const facts = (page) => page.locator(".facts");
const figure = (page) => page.locator(".summary .figure");
// The first scan is over with its first part, and the page shows that.
async function first(options = {}, view) {
  const it = await visit({ late: late(), scanned: false, scanMs: 300, untilTold: true, ...options }, view);
  await it.page.locator(".board").first().waitFor();
  it.server.finish();
  await dock(it.page).waitFor();
  await still(it.page);
  return it;
}
const whole = async (page, server) => { server.finish(); await temps(page).locator("button.group-head").first().waitFor(); await page.waitForFunction(() => !document.querySelector(".coming")); await still(page); };

test("the first part of a scan can be used at once, and the page says that more is coming", async () => {
  const { page, server, done } = await first({}, { reducedMotion: "no-preference" });
  try {
    assert.equal(server.state.scan.partial, true);
    assert.equal(await facts(page).locator(".coming").innerText(), "还在找更多");
    const place = temps(page);
    assert.match(await place.innerText(), /临时测试缓存\s+0:0\d · 第一次会比较久 · 其他的可以先清/);
    assert.equal(await place.locator("input, button").count(), 0, "there is nothing to press yet");
    assert.equal(await place.locator(".meter").evaluate((m) => m.getAnimations().length), 1, "and it is seen to go on");
    await page.waitForFunction(() => /^0:0[1-9] · /.test(document.querySelector('.card[data-row="temp"] .path').textContent));
    assert.doesNotMatch(await page.locator("main").innerText(), /上次的结果|刚刚扫描/);
    assert.equal(await only(page).count(), 0);
    assert.ok(await card(page, "junk").locator(".group").count() > 2, "the regular list is all there");
    assert.equal(state(server), 2, "asked for once, and not again and again: " + server.asked.filter((p) => p.startsWith("state")));
    const at = await place.boundingBox(), from = parseFloat(await figure(page).innerText());
    await whole(page, server);
    assert.equal(Math.round((await temps(page).boundingBox()).y), Math.round(at.y), "it comes where its place was kept");
    assert.ok(parseFloat(await figure(page).innerText()) > from);
    assert.match(await facts(page).innerText(), /刚刚扫描/);
    assert.equal(await page.locator(".coming").count(), 0);
    const ends = await facts(page).locator("> span").evaluateAll((all) => all.map((e) => { const words = document.createRange(); words.selectNodeContents(e); return Math.round(words.getBoundingClientRect().right); }));
    assert.equal(new Set(ends).size, 1, `room kept for longer words does not push the short ones aside: ${ends}`);
    assert.match(await temps(page).innerText(), /7 项 · 3 项能重新生成，3 项只移到废纸篓，1 项现在不能清/);
    assert.equal(scans(server), 1);
  } finally { await done(); }
});

test("what comes in later leaves ticks, open lines, the search, the keyboard and the place on the page alone", async () => {
  const items = Array.from({ length: 40 }, (_, n) => fixture().slice(0, 2).map((i) => ({ ...i, id: `${i.id}-${n}`, project: { ...i.project, root: `/Users/sam/code/app-${n}`, name: `app-${n}` }, path: i.path.replace("storefront", `app-${n}`) }))).flat();
  const { page, server, done } = await first({ items });
  try {
    const app = page.locator('.group[data-row="project /Users/sam/code/app-20"]');
    await unfold(page, app.locator(".group-head"));
    const box = app.locator(".item input").first();
    await box.focus();
    await page.keyboard.press("Space");
    await still(page);
    const top = () => box.evaluate((b) => Math.round(b.getBoundingClientRect().top)), scroll = () => page.locator("main").evaluate((m) => m.scrollTop);
    const before = await top();
    assert.equal(await box.isChecked(), false);
    assert.ok(await scroll() > 100, "further down on the page");
    server.finish();
    await temps(page).locator("button.group-head").waitFor({ state: "attached" });
    await still(page);
    assert.ok(Math.abs(await top() - before) <= 1, `${before} became ${await top()}`);
    assert.equal(await box.isChecked(), false, "taken out by hand");
    assert.equal(await box.evaluate((b) => b === document.activeElement), true, "the keyboard is still on it");
    assert.match(await app.getAttribute("class"), /open/);
    assert.equal(await page.locator(".group.open").count(), 1, "and nothing opened by itself");
  } finally { await done(); }
  const { page: next, server: other, done: over } = await first();
  try {
    await next.locator("#search").pressSequentially("node");
    await next.waitForTimeout(100);
    other.finish();
    await temps(next).locator("button.group-head").waitFor();
    assert.equal(await next.locator("#search").evaluate((s) => s === document.activeElement && s.value), "node");
    assert.match(await temps(next).innerText(), /1 项/, "and it goes for what came in too");
  } finally { await over(); }
});

test("while it looks again, what was found last time stays, and is not cleaned yet", async () => {
  const { page, server, done } = await visit({ late: late(), scanMs: 300, untilTold: true });
  try {
    await unfold(page, head(temps(page)));
    await unfold(page, head(line(page, "lab-ui.Mock02")));
    const box = row(page, "temp /private/tmp/lab-ui.Mock02 1").locator("input");
    await box.uncheck();
    await still(page);
    const sum = await figure(page).innerText();
    await page.locator(".top").getByRole("button", { name: "重新扫描" }).click();
    server.finish();
    await page.locator(".coming").waitFor();
    await still(page);
    assert.equal(server.state.result.items.some(model.temp), false, "the backend does not have them now");
    assert.equal(await facts(page).locator(".coming").innerText(), "还在核对临时目录");
    assert.match(await head(temps(page)).innerText(), /7 项 · 上次找到的，正在重新核对/);
    assert.equal(await box.isChecked(), false);
    assert.equal(Math.round((parseFloat(sum) - parseFloat(await figure(page).innerText())) * 10), 43, "the number is what can go now");
    assert.match(await page.locator(".summary").innerText(), /另有 4\.3 GB 还在核对，这次先不清/, "and the rest is said apart");
    assert.equal(await row(page, "temp /private/tmp/lab-ui.Mock02 0").locator(".tools").count(), 0, "it cannot be shown or protected meanwhile");
    assert.equal(await only(page).count(), 1);
    assert.match(await dock(page).innerText(), /另有 \d\.\d GB 还在核对，这次先不清/);
    // Now a clean-up. It takes the rest, and says what it leaves out.
    await dock(page).getByRole("button", { name: "清理…" }).click();
    await sheet(page).locator(".danger").waitFor();
    const [plan] = plans(server);
    assert.ok(plan.ids.length > 1 && !plan.ids.some((id) => id.startsWith("temp")), String(plan.ids));
    assert.match(await sheet(page).innerText(), /这次先不清 2 项\s+少腾 4\.3 GB\s+正在重新扫描，扫描完再清这些。上次在临时目录里找到的，要重新核对过才能清，勾选会留着。清理时会先停下扫描，核对过的会记住，清完接着来。/);
    assert.equal(server.state.scan.status, "idle", "the check of it has stopped the scan");
    assert.match(await head(temps(page)).innerText(), /先停在这里，清理完接着核对/);
    await sheet(page).locator(".danger").click();
    await page.locator(".summary.finished").waitFor();
    await page.waitForFunction(() => document.querySelector(".top").matches(".busy"));
    assert.equal(scans(server), 2, "and it goes on by itself");
    server.finish();
    await page.waitForFunction(() => /正在重新核对/.test(document.querySelector('.card[data-row="temp"]').innerText));
    server.finish();
    await page.waitForFunction(() => /\d 项能重新生成/.test(document.querySelector('.card[data-row="temp"]').innerText));
    assert.equal(await box.isChecked(), false, "taken out by hand, and it still is after three scans");
    await dock(page).getByRole("button", { name: "清理…" }).click();
    await sheet(page).locator(".danger").waitFor();
    assert.deepEqual(plans(server).at(-1).ids.filter((id) => id.startsWith("temp")), ["temp /private/tmp/lab-ui.Mock02 0", "temp /private/tmp/uv-check-7 0"]);
  } finally { await done(); }
});

test("a clean-up before all is found takes what there is, and leaving the sheet goes on with the scan", async () => {
  const { page, server, done } = await first();
  try {
    await dock(page).getByRole("button", { name: "清理…" }).click();
    await sheet(page).locator(".danger").waitFor();
    assert.match(await sheet(page).innerText(), /临时目录还在核对。清理时会先停下，刚核对过的会记住，清完接着来。/);
    assert.match(await temps(page).innerText(), /先停在这里，清理完接着核对/);
    assert.equal(scans(server), 1, "nothing starts behind the sheet");
    await sheet(page).getByRole("button", { name: "取消" }).click();
    await page.waitForFunction(() => document.querySelector(".top").matches(".busy"));
    assert.equal(scans(server), 2);
    server.finish();
    await page.locator(".coming").waitFor();
    await whole(page, server);
    assert.match(await temps(page).innerText(), /3 项能重新生成/);
    assert.equal(scans(server), 2, "and once that is whole, it is over");
  } finally { await done(); }
});

test("only what is still being checked is ticked: the sheet says so, and asks for nothing", async () => {
  const { page, server, done } = await visit({ late: late(), asBefore: true, scanMs: 300, untilTold: true });
  try {
    // The list AJK kept when it was closed. The backend could not clean any of these from it.
    await dock(page).waitFor();
    await dock(page).getByRole("button", { name: "全不选" }).click();
    await unfold(page, head(temps(page)));
    await line(page, "uv-check-7").locator("input").first().check();
    await dock(page).getByRole("button", { name: "清理…" }).click();
    await page.waitForFunction(() => document.querySelector("#sheet-title")?.textContent === "正在重新扫描，扫描完再清这些");
    assert.match(await sheet(page).innerText(), /先不清 1 项\s+少腾 2\.5 GB\s+上次在临时目录里找到的，要重新核对过才能清，勾选会留着。[\s\S]*uv-check-7 · uv 缓存/);
    assert.doesNotMatch(await sheet(page).innerText(), /失败|不能清理|停下/, "it does not look like something went wrong");
    assert.deepEqual(plans(server), []);
    assert.equal(await sheet(page).locator(".danger").count(), 0);
    await sheet(page).getByRole("button", { name: "关闭" }).click();
    server.finish();
    await page.locator(".coming").waitFor();
    await whole(page, server);
    assert.equal(await dock(page).locator(".dock-label").innerText(), "已选 1 项", "it is still ticked");
    await dock(page).getByRole("button", { name: "清理…" }).click();
    await sheet(page).locator(".danger").waitFor();
    assert.deepEqual(plans(server).at(-1).ids, ["temp /private/tmp/uv-check-7 0"]);
  } finally { await done(); }
});

test("they stand by the folder they are in, each called what it is", async () => {
  const { page, done } = await visit({ late: late() });
  try {
    const cards = await page.locator(".lists > [data-row]").evaluateAll((all) => all.map((c) => c.dataset.row));
    assert.equal(cards[0], "temp", "the most there is comes first");
    assert.match(await head(temps(page)).innerText(), /7 项 · 3 项能重新生成，3 项只移到废纸篓，1 项现在不能清\s+3\/3\s+6\.5 GB/);
    await unfold(page, head(temps(page)));
    const lines = temps(page).locator(".items > .group > .group-row");
    assert.deepEqual((await lines.allInnerTexts()).map((x) => x.split("\n").filter(Boolean)), [
      ["lab-ui.Mock02", "node_modules、Go 编译缓存、dist · 3 天前 · /private/tmp", "3.0 GB"],
      ["uv-check-7", "uv 缓存 · 9 天前 · /private/tmp", "2.8 GB"],
      ["probe-3f2", ".venv · 1 天前 · /private/var/folders/q7/x1y2z3/T", "600 MB"],
      ["pip-try移到废纸篓", "展开逐个勾 · pip 缓存 · 5 天前 · /private/tmp", "75.0 MB"],
    ]);
    assert.equal(await lines.nth(2).locator("input").count(), 0, "in use, so there is nothing to tick");
    await unfold(page, head(line(page, "lab-ui.Mock02")));
    await unfold(page, head(line(page, "probe-3f2")));
    const names = await line(page, "lab-ui.Mock02").locator(".item").evaluateAll((all) => all.map((i) => [i.querySelector(".name").textContent, i.querySelector(".path").textContent]));
    assert.deepEqual(names, [["node_modules", "/private/tmp/lab-ui.Mock02/node_modules"], ["Go 编译缓存", "gocache · 3 处"], ["web · dist移到废纸篓", "web/dist"]]);
    assert.match(await line(page, "probe-3f2").locator(".item").innerText(), /api · \.venv[\s\S]*临时目录正在使用，用完再扫描/);
    assert.equal(await card(page, "held").getByText("api/.venv").count(), 0, "said once, where it is");
    for (const by of ["Agent", "类型"]) {
      await page.locator(".listbar").getByRole("radio", { name: by, exact: true }).click();
      await still(page);
      assert.match(await head(temps(page)).innerText(), /3 项能重新生成/, `one card also by ${by}`);
      assert.doesNotMatch(await card(page, "junk").innerText(), /uv-check|Mock02/);
    }
    await page.locator(".legend .key", { hasText: "测试产物" }).click();
    assert.equal(await temps(page).count(), 1, "they are what was tested with");
    await page.locator(".legend .key", { hasText: "依赖" }).click();
    assert.equal(await temps(page).count(), 0);
  } finally { await done(); }
});

test("what nobody can tell of is told apart from what can be made again, in the list, in the sheet and once it is over", async () => {
  const { page, done } = await visit({ items: [], late: late(), disk: { free: 100e9, total: 494e9 } });
  try {
    await unfold(page, head(temps(page)));
    const said = await temps(page).locator(".hint").first().innerText();
    assert.match(said, /^默认勾上的都逐个核对过：能重新下载或生成，闲置满一天，没有程序在用。清理时直接删除。标着“移到废纸篓”的没法全部核对，要清就逐个勾，清空废纸篓后才会真正腾出空间。$/);
    await unfold(page, head(line(page, "lab-ui.Mock02")));
    const dist = row(page, "temp /private/tmp/lab-ui.Mock02 2"), marks = await line(page, "lab-ui.Mock02").locator(".item").evaluateAll((all) => all.map((i) => [i.querySelector("input").checked, i.querySelector(".name em")?.textContent || ""]));
    assert.deepEqual(marks, [[true, ""], [true, ""], [false, "移到废纸篓"]]);
    assert.match(await dist.locator("em").getAttribute("title"), /^没法全部核对，所以没有替你勾，要清也只移到废纸篓$/);
    assert.doesNotMatch(await dist.innerText(), /重新生成/);
    assert.doesNotMatch(await dock(page).innerText(), /废纸篓/);
    await dist.locator("input").check();
    await still(page);
    assert.match(await dock(page).innerText(), /已选 4 项\s+5\.5 GB\s+另有 40\.0 MB 移到废纸篓，清空后才腾出/);
    await dock(page).getByRole("button", { name: "清理…" }).click();
    await sheet(page).locator(".danger").waitFor();
    assert.equal(await sheet(page).locator("h2").innerText(), "清理 4 项，马上腾出约 5.5 GB？");
    assert.equal(await sheet(page).locator(".danger").innerText(), "清理 5.5 GB", "the button promises no more than that either");
    const [now, later] = await sheet(page).locator(".way").allInnerTexts();
    assert.match(now, /^删除临时测试缓存\s+5\.5 GB\s+都逐个核对过，闲置满一天，没有程序在用。直接删除，不能撤销。以后用到会重新下载或生成，离线时可能不行。/);
    assert.match(later, /^移到废纸篓\s+40\.0 MB\s+没法全部核对，所以只移到废纸篓，不直接删除。清空废纸篓后才会真正腾出空间。\s+lab-ui\.Mock02 · web · dist/);
    assert.doesNotMatch(later, /重新生成|报告和截图/);
    await sheet(page).locator(".danger").click();
    await page.locator(".summary.finished").waitFor();
    await still(page);
    assert.match(await page.locator(".summary").innerText(), /5\.5\s+GB\s+清理了 \d+ 处[\s\S]*另有 40\.0 MB 移到了废纸篓，清空后才会腾出/);
    assert.match(await head(temps(page)).innerText(), /3 项 · 2 项只移到废纸篓，展开逐个勾，1 项现在不能清/, "the one in use");
  } finally { await done(); }
});

test("where all of it goes to the Trash, no space is promised", async () => {
  const items = folder("/private/tmp/uv-check-7", "codex", 9, [["uv-wheel", 300e6, "cache/archive-v0", 2, true]]);
  const { page, done } = await visit({ items: [], late: { items, inventory: [] } });
  try {
    assert.match(await head(temps(page)).innerText(), /1 项 · 只移到废纸篓，展开逐个勾\s+300 MB/);
    await unfold(page, head(temps(page)));
    assert.match(await line(page, "uv-check-7").locator(".name").first().innerText(), /移到废纸篓/, "said by the folder, too");
    await unfold(page, head(line(page, "uv-check-7")));
    await row(page, items[0].id).locator("input").check();
    assert.match(await line(page, "uv-check-7").locator(".path").first().innerText(), /^逐个勾了 1 项 · uv 缓存/);
    await dock(page).getByRole("button", { name: "清理…" }).click();
    await sheet(page).locator(".danger").waitFor();
    assert.equal(await sheet(page).locator("h2").innerText(), "把 1 项移到废纸篓？");
    assert.equal(await sheet(page).locator(".danger").innerText(), "移到废纸篓");
    assert.doesNotMatch(await sheet(page).innerText(), /重新生成|马上腾出|不能撤销/);
    await sheet(page).locator(".danger").click();
    await page.locator(".summary.finished").waitFor();
    await still(page);
    const over = await page.locator(".summary").innerText();
    assert.match(over, /已移到废纸篓\s+300\s+MB[\s\S]*清空废纸篓后才会真正腾出空间/);
    assert.doesNotMatch(over, /已腾出约/);
  } finally { await done(); }
});

test("a cache that is partly for the Trash is named once in the line of its folder", async () => {
  const items = folder("/private/tmp/lab-ui.Mock02", "claudecode", 3, [["go", 900e6, "gocache", 3], ["go", 300e6, "gocache", 2, true]]);
  const { page, done } = await visit({ items: [], late: { items, inventory: [] } });
  try {
    await unfold(page, head(temps(page)));
    const path = line(page, "lab-ui").locator(".path").first();
    assert.match(await path.innerText(), /^Go 编译缓存 · /);
    await unfold(page, head(line(page, "lab-ui")));
    await row(page, items[1].id).locator("input").check();
    assert.match(await path.innerText(), /^另外逐个勾了 1 项 · Go 编译缓存 · /, "and it says what its box does not");
  } finally { await done(); }
});

test("something flies for each piece of a row that stands for several, and the row stays until it is over where nobody names it", async () => {
  const items = folder("/private/tmp/lab-ui.Mock02", "claudecode", 3, [["go", 900e6, "gocache", 3], ["node", 500e6, "web/node_modules"]]);
  const { page, server, done } = await visit({ items: [], late: { items, inventory: [] }, stepMs: Infinity, brief: true }, { reducedMotion: "no-preference" });
  try {
    await unfold(page, head(temps(page)));
    await unfold(page, head(line(page, "lab-ui")));
    await page.evaluate(() => { window.flown = []; new MutationObserver((all) => { for (const el of all.flatMap((m) => [...m.addedNodes])) if (!el.matches(".crumb")) window.flown.push(el.firstChild.style.getPropertyValue("--k")); }).observe(document.querySelector(".pour"), { childList: true }); });
    await dock(page).getByRole("button", { name: "清理…" }).click();
    await sheet(page).locator(".danger").click();
    await page.locator(".summary.working").waitFor();
    const amount = () => head(temps(page)).locator(".num").innerText(), go = row(page, items[0].id);
    assert.match(await page.locator(".summary").innerText(), /0 \/ 4 处/, "the backend counts places, not rows");
    for (const n of [1, 2, 3]) {
      server.step();
      await page.waitForFunction((n) => window.flown.length === n, n);
      assert.equal(await amount(), "1.4 GB");
      assert.equal(await go.isVisible(), true, "nobody has said that all of it is gone");
    }
    await page.waitForFunction(() => /^900\s+MB/.test(document.querySelector(".summary .figure").innerText), null, { timeout: 4000 }); // all of it is deleted, so the number is right
    server.step();
    await row(page, items[1].id).waitFor({ state: "hidden" });
    assert.equal(await amount(), "900 MB", "a row that is named goes at once, as ever");
    assert.equal(await go.isVisible(), true);
    assert.deepEqual(await page.evaluate(() => window.flown), Array(4).fill("var(--k-test)"), "one piece for each, in the colour of its row");
    server.step();
    await page.locator(".summary.finished").waitFor();
    assert.match(await page.locator(".summary").innerText(), /清理了 4 处/);
  } finally { await done(); }
});

test("a row that could not go in full stays, and is not said to be gone", async () => {
  const items = folder("/private/tmp/lab-ui.Mock02", "claudecode", 3, [["go", 900e6, "gocache", 3], ["node", 500e6, "web/node_modules"]]);
  const { page, server, done } = await visit({ items: [], late: { items, inventory: [] }, stepMs: Infinity, fail: [`${items[0].id}:1`] });
  try {
    await unfold(page, head(temps(page)));
    await unfold(page, head(line(page, "lab-ui")));
    await dock(page).getByRole("button", { name: "清理…" }).click();
    await sheet(page).locator(".danger").click();
    await page.locator(".summary.working").waitFor();
    for (let n = 1; n < 5; n++) { server.step(); await page.waitForFunction((n) => document.querySelector(".summary").innerText.includes(`${n} / 4`), n); }
    await row(page, items[1].id).waitFor({ state: "hidden" });
    assert.equal(await row(page, items[0].id).isVisible(), true);
    server.step();
    await page.locator(".summary.finished").waitFor();
    assert.match(await page.locator(".summary").innerText(), /1 项没有清理[\s\S]*gocache\/1/);
  } finally { await done(); }
});

test("what only shows its size says how many there are, never how much, and opens to why", async () => {
  const { page, server, done } = await visit({ late: late() });
  try {
    const shut = await only(page).innerText();
    assert.match(shut, /仅显示占用\s+4 条，AJK 不清理，展开看原因/);
    assert.doesNotMatch(shut, /[KMGT]B/, "they lie inside each other, so there is no sum");
    const sums = await page.locator(".summary").innerText();
    await unfold(page, head(only(page)));
    const box = only(page).locator(".items").first();
    assert.match(await box.innerText(), /大小会互相包含，所以不加总/);
    assert.deepEqual(await box.locator(":scope > :not(.hint)").evaluateAll((all) => all.map((r) => [r.querySelector(".name").textContent, r.querySelector(".num").textContent])), [
      ["atlas · review", "3.1 GB可能没算全"], ["名字以 xyz 开头的临时目录", "2.4 GB可能没算全"], ["T3 · worktrees", "1.4 GB"], ["atlas · verify", "900 MB"],
    ]);
    for (const why of [/整个工作区的大小/, /只是名字开头一样，看不出是谁的，也不能确定整个都能删。里面核对过/, /应用自己的数据或备份/, /里面可能有你自己的文件/]) assert.match(await box.innerText(), why);
    assert.equal(await only(page).locator("input").count(), 0);
    assert.equal(await page.locator(".summary").innerText(), sums, "and it is in no total");
    // One line for 1450 of them. A page at a time, or the list would be endless.
    const xyz = box.locator(".group", { hasText: "xyz" });
    assert.equal(await xyz.locator(".item").count(), 0);
    await unfold(page, head(xyz));
    assert.equal(await xyz.locator(".item:not(.tail)").count(), 30);
    const more = xyz.locator(".tail button");
    assert.equal(await more.innerText(), "再看一些，还有 1420 个目录");
    await press(page, more);
    assert.equal(await xyz.locator(".item:not(.tail)").count(), 90);
    assert.equal(await more.evaluate((b) => b === document.activeElement), true);
    // It stays as long as it was, also in a newer list.
    server.renew();
    await page.waitForFunction(() => window.performance.now() > 0);
    await page.locator(".top").getByRole("button", { name: "重新扫描" }).click();
    await page.waitForFunction(() => !document.querySelector(".top").matches(".busy"), null, { timeout: 8000 });
    assert.equal(await only(page).locator(".group .group .item:not(.tail)").count(), 90);
    await watchCopies(page, true);
    await box.getByRole("button", { name: "复制 verify 的路径" }).click();
    assert.deepEqual(await page.evaluate(() => window.copied), ["/Users/sam/code/atlas/.cache/verify"]);
    assert.equal(server.calls.some((c) => c.name === "reveal"), false);
    await page.locator("#search").fill("XYZ_0007");
    await still(page);
    assert.match(await only(page).innerText(), /1 条/);
    await page.locator("#search").fill("nothing of the kind");
    await still(page);
    assert.equal(await only(page).count(), 0);
  } finally { await done(); }
});

test("temporary folders that begin like no others are not said to begin alike", async () => {
  const [xyz] = little().slice(-1), rest = { ...xyz, project: "其他 临时目录，2 个", bytes: 5e6, partial: undefined, members: [{ path: "/private/tmp/7f3a", bytes: 3e6 }, { path: "/private/tmp/check", bytes: 2e6 }] };
  for (const [lang, name, why] of [["zh", "其他临时目录", /2 个目录 · 看不出是谁的，也不能确定整个都能删。里面核对过/], ["en", "Other temporary folders", /2 folders · It is not clear whose they are/]]) {
    const { page, done } = await visit({ late: { items: few(), inventory: [rest, xyz] }, lang });
    try {
      await unfold(page, head(only(page)));
      const row = only(page).locator(".items .group", { hasText: name });
      assert.equal(await row.locator(".name").first().innerText(), name);
      assert.match(await row.innerText(), why);
      assert.doesNotMatch(await row.innerText(), lang === "zh" ? /开头/ : /begin|其他/);
      await unfold(page, head(row));
      assert.deepEqual(await row.locator(".item .name").allInnerTexts(), ["7f3a", "check"]);
    } finally { await done(); }
  }
});

test("nothing found so far is not said to be nothing at all", async () => {
  const { page, server, done } = await visit({ items: [], late: late(), scanned: false, scanMs: 300, untilTold: true });
  try {
    await page.locator(".summary.scanning").waitFor();
    server.finish();
    await page.locator(".headline").waitFor();
    assert.match(await page.locator(".summary").innerText(), /正在找临时测试缓存\s+第一次会比较久/);
    assert.doesNotMatch(await page.locator("main").innerText(), /其他的可以先清/, "there is nothing else");
    assert.doesNotMatch(await page.locator("main").innerText(), /没有可以清理的东西/);
    await whole(page, server);
    assert.match(await page.locator(".summary").innerText(), /已选 3 项，其中 5\.5 GB 是临时测试缓存/);
    assert.equal(await only(page).count(), 1);
  } finally { await done(); }
});

test("where there are none their place goes, and what is looked at stays where it is", async () => {
  const { page, server, done } = await first({ late: { items: [], inventory: little() } }, { viewport: { width: 1080, height: 520 } });
  try {
    await page.locator("main").evaluate((e) => { e.scrollTop = 280; }); // past the place that goes
    await still(page);
    const at = () => page.evaluate(() => { const line = document.querySelector("main").getBoundingClientRect().top, row = window.row ||= [...document.querySelectorAll(".lists .group")].find((r) => r.getBoundingClientRect().top > line).dataset.row; return [row, Math.round(document.querySelector(`.lists .group[data-row="${row}"]`).getBoundingClientRect().top)]; });
    const before = await at();
    server.finish();
    await only(page).waitFor();
    await still(page);
    assert.equal(await temps(page).count(), 0);
    assert.equal(await page.locator(".coming").count(), 0);
    assert.deepEqual(await at(), before);
  } finally { await done(); }
});

test("all of it goes by the keyboard", async () => {
  const { page, server, done } = await visit({ late: late() });
  try {
    await unfold(page, head(temps(page)));
    const folderBox = line(page, "lab-ui").locator(".group-row input"), at = () => page.evaluate(() => document.activeElement.closest("[data-row]").dataset.row);
    await press(page, folderBox, "Space");
    assert.equal(await folderBox.isChecked(), false);
    await page.keyboard.press("Space");
    assert.equal(await folderBox.isChecked(), true);
    await page.keyboard.press("Tab");
    await page.keyboard.press("Enter");
    await still(page);
    await page.keyboard.press("Tab");
    assert.equal(await at(), "temp /private/tmp/lab-ui.Mock02 0");
    await page.keyboard.press("Space");
    // What only goes to the Trash is ticked in its own row.
    const dist = row(page, "temp /private/tmp/lab-ui.Mock02 2").locator("input");
    assert.equal(await dist.isChecked(), false, "the box of the folder has left it alone");
    await press(page, dist, "Space");
    await press(page, dock(page).getByRole("button", { name: "清理…" }));
    await sheet(page).locator(".danger").waitFor();
    assert.deepEqual(plans(server)[0].ids.filter((id) => id.startsWith("temp /private/tmp/lab-ui")), ["temp /private/tmp/lab-ui.Mock02 1", "temp /private/tmp/lab-ui.Mock02 2"]);
  } finally { await done(); }
});

test("with reduced motion nothing keeps moving, and the time still goes on", async () => {
  const { page, done } = await first({}, { reducedMotion: "reduce" });
  try {
    await page.waitForFunction(() => /^0:0[2-9] · /.test(document.querySelector('.card[data-row="temp"] .path').textContent));
    assert.equal(await page.evaluate(() => document.getAnimations().filter((a) => a.playState === "running").length), 0);
  } finally { await done(); }
});

// Everything a part of the page says, to the eye and to a screen reader.
const says = (box) => box.evaluateAll((all) => all.flatMap((root) => [root.innerText, ...[root, ...root.querySelectorAll("*")].flatMap((e) => ["title", "aria-label", "alt", "placeholder"].filter((name) => e.hasAttribute(name)).map((name) => e.getAttribute(name) || (name === "title" ? "" : `an empty ${name}`)))]).join("\n").split("\n"));
const marks = (box) => box.evaluate((e) => { const team = e.querySelector(".team"); return [team.classList.contains("none") ? "" : "a logo", team.getAttribute("title")]; });
const named = async (box) => (await says(box)).filter((words) => /undefined|null|NaN|\[object|an empty|Claude|Codex|Agent|来源未知|unknown source/i.test(words));
// Two of these folders come without a word about who made them, the others with an empty one.
const unnamed = () => real().filter((i) => !i.agent && !/round-\d\d|sets/.test(i.path));

test("where nobody knows who made them, nobody is named, in the list, the sheet, the panel and the history", async () => {
  for (const [lang, title, why] of [
    ["zh", "临时测试缓存", /^默认勾上的都逐个核对过：能重新下载或生成，闲置满一天，没有程序在用。清理时直接删除。$/],
    ["en", "Temporary test caches", /^What is ticked for you was checked one by one: it can be downloaded or built again, has been idle for at least a day and is not in use. It is deleted for good.$/],
  ]) {
    const items = unnamed();
    assert.ok(items.some((i) => i.agent === "" && i.project.agents === null) && items.some((i) => !("agent" in i) && !("agents" in i.project)));
    const { page, done } = await visit({ items: [], late: { items, inventory: [] }, lang, stepMs: 5 });
    try {
      assert.equal(await head(temps(page)).locator(".name").innerText(), title);
      await unfold(page, head(temps(page)));
      assert.match(await temps(page).locator(".hint").innerText(), why, "none of it is for the Trash, so nothing is said of that");
      await unfold(page, head(line(page, "lab-dev.Demo05")));
      await unfold(page, head(line(page, "lab-review4")));
      assert.deepEqual(await marks(head(temps(page))), ["", null]);
      for (const name of ["lab-dev.Demo05", "lab-review4"]) assert.deepEqual(await marks(head(line(page, name))), ["", null]);
      for (const part of [temps(page), page.locator(".summary"), dock(page)]) assert.deepEqual(await named(part), []);
      await dock(page).locator(".btn.ink").click();
      await sheet(page).locator(".danger").waitFor();
      await sheet(page).locator(".more").click();
      await still(page);
      assert.equal(await sheet(page).locator(".paths li").count(), items.length);
      assert.match(await sheet(page).locator(".way").innerText(), lang === "zh" ? /^删除临时测试缓存\s+18\.0 GB\s+都逐个核对过，闲置满一天，没有程序在用。直接删除，不能撤销。/ : /^Delete temporary test caches\s+18\.0 GB\s+Checked one by one, idle for at least a day and not in use\. Deleted for good\./);
      assert.deepEqual(await named(sheet(page)), []);
      await sheet(page).locator(".danger").click();
      await page.locator(".summary.finished").waitFor({ timeout: 20000 });
      assert.deepEqual(await named(page.locator(".summary")), []);
      await page.evaluate(() => { location.hash = "history"; });
      const run = page.locator("main .card .group").first();
      await unfold(page, head(run));
      await run.locator(".item").first().waitFor();
      assert.match(await run.innerText(), /lab-review4/);
      assert.deepEqual(await named(run), []);
    } finally { await done(); }
    const { page: small, done: over } = await visit({ items: [], late: { items: unnamed(), inventory: [] }, lang, shell: "app" }, { path: "?mode=panel", viewport: { width: 360, height: 560 } });
    try {
      const card = small.locator(".panel .card");
      await card.waitFor();
      assert.match(await card.innerText(), new RegExp(`^${title}\\s+18\\.0 GB$`));
      assert.deepEqual(await marks(card), ["", null]);
      assert.deepEqual(await named(card), []);
    } finally { await over(); }
  }
});

test("who made one is shown where it is known, and does not stand for the others", async () => {
  const { page, done } = await visit({ items: [], late: { items: real(), inventory: [] } });
  try {
    assert.deepEqual(await marks(head(temps(page))), ["", null], "one agent is known, of two folders in ten");
    await unfold(page, head(temps(page)));
    assert.deepEqual(await marks(head(line(page, "lab-final"))), ["a logo", "Codex"]);
    assert.deepEqual(await marks(head(line(page, "lab-complete"))), ["", null]);
    await page.locator("#search").fill("codex");
    await page.waitForFunction(() => document.querySelectorAll('.card[data-row="temp"] .items > .group').length === 2);
    assert.deepEqual(await marks(head(temps(page))), ["a logo", "Codex"], "of these two it is known");
  } finally { await done(); }
  const { page: next, done: over } = await visit({ items: [], late: late() });
  try {
    assert.deepEqual(await marks(head(temps(next))), ["a logo", "Claude Code · Codex"]);
  } finally { await over(); }
});

test("as many as there really are fit in ten lines, open at once, and what goes by itself comes first", async () => {
  const { page, server, done } = await visit({ items: [], late: { items: real(), inventory: little() } });
  try {
    assert.match(await head(temps(page)).innerText(), /238 项 · 87 项能重新生成，151 项只移到废纸篓\s+87\/87\s+22\.0 GB/);
    await unfold(page, head(temps(page)));
    const lines = temps(page).locator(".items > .group"), names = () => lines.evaluateAll((all) => all.map((g) => g.querySelector(".name").firstChild.textContent));
    const large = ["lab-review4", "lab-evidence.Demo01", "lab-complete.Ab12", "lab-dev.Demo04", "lab-final.Sample07", "lab-dev.Demo05", "xyz-v123-release.Sample09", "lab-feature-review.Ab06", "lab-cache-review.Mock03", "lab-lastfix.Sample08"];
    assert.deepEqual(await names(), large);
    assert.equal(await lines.last().locator(".group-row input").count(), 0, "all of that one is for the Trash");
    const took = await page.evaluate(async () => {
      const frame = () => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))), all = [];
      for (const head of document.querySelectorAll('.card[data-row="temp"] .items > .group > .group-row .group-head')) { const from = performance.now(); head.click(); await frame(); all.push(Math.round(performance.now() - from)); }
      return all;
    });
    assert.ok(took.every((ms) => ms < 1000), `opening each of them: ${took} ms`); // a thirtieth of that, on a machine with nothing else to do
    await still(page);
    const ticks = await line(page, "lab-final").locator(".item input").evaluateAll((all) => all.map((b) => b.checked));
    assert.deepEqual([ticks.length, ticks.indexOf(false), ticks.lastIndexOf(true)], [52, 1, 0], "inside a folder too");
    await dock(page).getByRole("button", { name: "清理…" }).click();
    await sheet(page).locator(".danger").waitFor();
    assert.equal(plans(server)[0].ids.length, 87);
    assert.equal(await sheet(page).locator(".paths li").count(), 5, "the four largest, and how many more");
    await page.keyboard.press("Escape");
    await page.locator(".listbar").getByRole("radio", { name: "最久没动", exact: true }).click();
    await still(page);
    const idle = await names();
    assert.deepEqual([idle[0], idle.at(-1)], ["xyz-v123-release.Sample09", "lab-lastfix.Sample08"]);
  } finally { await done(); }
});

test("a list as long as a real one opens at once", async () => {
  const { page, server, done } = await first(plenty());
  try {
    await whole(page, server);
    assert.match(await head(temps(page)).innerText(), /198 项 · 86 项能重新生成，102 项只移到废纸篓，10 项现在不能清\s+86\/86/);
    assert.match(await page.locator(".summary").innerText(), /其中 32\.0 GB 是临时测试缓存/);
    assert.match(await head(only(page)).innerText(), /156 条/);
    const took = await page.evaluate(async () => {
      const frame = () => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))), all = [];
      for (const act of [() => document.querySelector('.card[data-row="temp"] .group-head').click(), () => document.querySelector('.card[data-row="inventory"] .group-head').click(), () => document.querySelector('.card[data-row="temp"] .group-row input').click()]) { const from = performance.now(); act(); await frame(); all.push(Math.round(performance.now() - from)); }
      return all;
    });
    assert.ok(took.every((ms) => ms < 1000), `opening both, and taking out 86 at once: ${took} ms`); // a tenth of that, on a machine with nothing else to do
    assert.equal(await temps(page).locator(".items > .group").count(), 30, "the largest first, and the rest when asked");
    assert.equal(await only(page).locator(".items > :is(.item, .group):not(.hint, .tail)").count(), 30);
    assert.ok(await page.locator("main *").count() < 9000);
  } finally { await done(); }
});

test("the panel in the menu bar has a name for them, and does not call the first part an old one", async () => {
  const { page, server, done } = await visit({ late: late(), scanned: false, scanMs: 300, untilTold: true, shell: "app" }, { path: "?mode=panel", viewport: { width: 360, height: 560 } });
  try {
    await page.getByRole("button", { name: "开始扫描" }).click();
    await page.waitForFunction(() => document.querySelector("main").innerText.includes("正在扫描"));
    server.finish();
    await page.locator(".panel .figure").waitFor();
    assert.match(await page.locator(".panel .label").innerText(), /还在找更多/);
    server.finish();
    await page.locator(".panel .card", { hasText: "临时测试缓存" }).waitFor();
  } finally { await done(); }
});

const opened = async (page, ...keys) => { for (const key of keys) { await head(card(page, key)).click(); await still(page); } };
test("the folders and what is in them read well in both languages and themes, at every width", async () => {
  await everywhere({ late: late() }, async (page) => {
    await opened(page, "temp");
    for (const name of ["lab-ui", "probe"]) await head(line(page, name)).click();
    return temps(page);
  });
});
test("the sizes read well in both languages and themes, at every width", async () => {
  await everywhere({ late: late() }, async (page) => {
    await opened(page, "inventory");
    await head(only(page).locator(".items .group", { hasText: "xyz" })).click();
    return only(page);
  });
});
test("what is still looked for reads well in both languages and themes, at every width", async () => {
  for (const [part, says] of [[".facts", { zh: /还在找更多/, en: /Still finding more/ }], ['.card[data-row="temp"]', { zh: /第一次会比较久/, en: /The first time takes a while/ }]]) {
    await everywhere({ late: { ...late(), ms: 1e6 }, scanned: false, scanMs: 100 }, async (page) => { await dock(page).waitFor(); return page.locator(part); }, async (page, box, lang) => { assert.match(await box.innerText(), says[lang]); });
  }
});
test("the sheet reads well in both languages and themes, at every width", async () => {
  await everywhere({ late: { ...late(), ms: 1e6 }, asBefore: true, scanMs: 100 }, async (page) => {
    await page.locator(".coming").waitFor();
    await dock(page).locator(".btn.ink").click();
    await sheet(page).locator(".danger").waitFor();
    return sheet(page);
  });
});
