// Which sessions belong to which project, and what they take now. What was asked
// for last is what is shown, however late the answers come.
import test from "node:test";
import assert from "node:assert/strict";
import { card, everywhere, press, still, unfold, visit } from "./browser.mjs";
import { sample } from "./usage.mjs";

const box = (page) => card(page, "records"), head = (page) => box(page).locator(".group-head").first();
const choice = (page, key) => page.locator(`[data-keep="choose ${key}"]`), row = (page, key) => box(page).locator(`[data-row="records ${key}"]`);
const told = (page) => box(page).locator(".told"), lines = (page) => box(page).locator('.items > [data-row^="records in /"] > .group-row .name');
const project = (name) => `in /Users/demo/code/${name}`, more = (of) => of.locator(":scope > .fold > .items > .tail .more");
const asks = (server, name) => server.calls.filter((c) => c.name === `usage/${name}`).map((c) => c.body);
// The old rows stand there for a moment, with nothing in them to press. This waits for the new ones.
const read = async (page) => { await page.waitForFunction(() => { const box = document.querySelector('.card[data-row="records"]'); return !box.querySelector(".items > [inert]") && !box.innerText.includes("正在读取"); }); await still(page); };
const pick = async (page, key) => { await press(page, choice(page, key)); await read(page); };
const show = async (page, line) => { await press(page, line.locator(".group-head").first()); await read(page); };
async function projects(options, view) {
  const at = await visit(options, view);
  await unfold(at.page, head(at.page));
  await pick(at.page, "project");
  return at;
}
// The page as it is in every frame: what is chosen, what is said, and where things are.
const watch = (page) => page.evaluate(() => {
  const frames = window.frames = [], began = performance.now();
  const seen = (e) => e.checkVisibility({ visibilityProperty: true, opacityProperty: true }) && e.getBoundingClientRect().height > 0;
  const look = () => {
    const root = document.querySelector('[data-row="records"]'), rows = [...root.querySelectorAll('.items > [data-row^="records in /"]')].filter(seen);
    frames.push({ at: performance.now() - began, on: root.querySelector('.choose .seg:last-child [aria-checked="true"]').dataset.key, said: root.querySelector(".told")?.innerText || "", rows: rows.map((r) => `${r.querySelector(".name").innerText} ${r.querySelector(".num").innerText}`), top: root.querySelector(".choose").getBoundingClientRect().top, height: root.offsetHeight });
    window.watching = requestAnimationFrame(look);
  };
  look();
});
const watched = (page) => page.evaluate(() => { cancelAnimationFrame(window.watching); return window.frames; });
const FOR = { "7d": "最近 7 天动过的会话", "30d": "最近 30 天动过的会话", all: "全部会话" };

test("sessions stand by project, for the days that were chosen, and say what they take now", async () => {
  const { page, server, done } = await projects({ usage: sample("normal") });
  try {
    assert.equal(await box(page).count(), 1);
    assert.equal(await choice(page, "all").getAttribute("aria-checked"), "true");
    assert.equal(await told(page).innerText(), "全部会话，现在占 102 MB · 9 个文件");
    assert.deepEqual(await lines(page).allInnerTexts(), ["atlas", "studio"]);
    assert.match(await row(page, project("atlas")).innerText(), /^atlas\s*~\/code\/atlas · 4 个文件 · .*动过\s*57\.7 MB$/);
    assert.match(await row(page, "in").innerText(), /^对不上项目的会话\s*没写明在哪个项目里（2 个） · 这种记录里不写项目（1 个）\s*14\.7 MB$/);
    const shared = /^共用的数据库\s*不受时间影响\s*各个项目的内容混在里面，没法按项目分开算 · 7 个文件\s*89\.1 MB$/;
    assert.match(await row(page, "shared").innerText(), shared);
    for (const [key, sum, names, lost] of [["7d", "最近 7 天动过的会话，现在占 53.5 MB · 4 个文件", ["atlas"], "4.2 MB"], ["30d", "最近 30 天动过的会话，现在占 81.8 MB · 7 个文件", ["atlas", "studio"], "11.5 MB"]]) {
      await pick(page, key);
      assert.equal(await told(page).innerText(), sum);
      assert.deepEqual(await lines(page).allInnerTexts(), names);
      assert.equal(await row(page, "in").locator(".num").innerText(), lost);
      assert.match(await row(page, "shared").innerText(), shared, "the same for every period");
      assert.match(await head(page).innerText(), /310 MB$/, "and so is all of it");
    }
    assert.doesNotMatch(await box(page).innerText(), /新增|增加|涨/);
    assert.equal(await box(page).locator("input").count(), 0);
    assert.deepEqual(asks(server, "projects").map((b) => b.window), ["all", "7d", "30d"]);
    await pick(page, "all");
    assert.equal(asks(server, "projects").length, 3, "what was read is not asked for again");
  } finally { await done(); }
});

test("a project opens to its files, and nothing that was said in them", async () => {
  const { page, server, done } = await projects({ usage: sample("normal") });
  try {
    const atlas = row(page, project("atlas"));
    await show(page, atlas);
    assert.deepEqual(asks(server, "files"), [{ scanId: "scan-1", usageId: "usage-1", group: "project", projectId: "p-1", window: "all", offset: 0, limit: 25 }]);
    assert.deepEqual(await atlas.locator(".item .name").allInnerTexts(), ["00000000-0000-4000-8000-000000000001.jsonl", "demo.jsonl", "events.jsonl", "rollout-2026-12-02T03-42-12-00000000-0000-4000-8000-000000000004.jsonl"]);
    assert.match(await atlas.locator(".item").nth(2).innerText(), /动过 · Copilot CLI · ~\/\.copilot\/session-state\/00000000-0000-4000-8000-000000000006\s*6\.3 MB$/);
    await press(page, atlas.locator(".tool").nth(1));
    await page.waitForTimeout(200);
    assert.deepEqual(server.calls.at(-1), { name: "reveal", body: { id: "10".padStart(64, "0") } });
    await show(page, row(page, "in"));
    assert.match(await row(page, "in").locator(".item").nth(1).innerText(), /Gemini CLI · 这种记录里不写项目 · ~\/\.gemini\/tmp\/xyz\/chats/);
    await show(page, row(page, "shared"));
    assert.equal(await row(page, "shared").locator(".item .name").count(), 7);
    assert.deepEqual(asks(server, "files").slice(1).map(({ group, window }) => [group, window]), [["unassigned", "all"], ["shared", "all"]]);
    // For other days another list: projects are folded again. Databases are not, they are the same.
    await pick(page, "7d");
    assert.equal(await atlas.locator(".group-head").getAttribute("aria-expanded"), "false");
    assert.equal(await row(page, "shared").locator(".item .name").count(), 7);
    await show(page, atlas);
    assert.equal(await atlas.locator(".item .name").count(), 3);
    assert.equal(asks(server, "files").length, 4);
  } finally { await done(); }
});

test("hundreds of projects come a few at a time", async () => {
  const data = sample("many");
  // Two of them are called the same.
  for (const call of data.calls) for (const r of call.response.rows) if (r.projectId === "p-3") r.name = "app-002";
  const { page, server, done } = await projects({ usage: data });
  try {
    assert.equal(await lines(page).count(), 8);
    assert.equal(asks(server, "projects").length, 1);
    assert.deepEqual((await lines(page).allInnerTexts()).slice(0, 3), ["app-001", "app-002", "app-002"]);
    assert.deepEqual(await box(page).locator('.items > [data-row^="records in /"] .path bdi').allInnerTexts().then((all) => all.slice(1, 3)), ["~/code/app-002", "~/code/app-003"]);
    const card_ = box(page).locator(".group").first(), next = more(card_);
    assert.equal(await next.innerText(), "再看一些，还有 312 个项目");
    assert.ok(await box(page).evaluate((e) => e.offsetHeight) < 1000);
    await next.focus();
    const top = await lines(page).first().evaluate((e) => e.getBoundingClientRect().top);
    await page.keyboard.press("Enter");
    await still(page);
    assert.equal(await lines(page).count(), 25);
    assert.equal(asks(server, "projects").length, 1, "they were there already");
    assert.equal(await page.evaluate(() => document.activeElement.closest("[data-row]").dataset.row), "records in /Users/demo/code/app-009", "the keyboard goes on with the first new one");
    assert.equal(await lines(page).first().evaluate((e) => e.getBoundingClientRect().top), top);
    let shown = 25;
    while (await next.isVisible()) {
      await next.click();
      shown = Math.min(320, shown + 25);
      await page.waitForFunction((n) => document.querySelectorAll('[data-row^="records in /"]').length === n, shown);
    }
    assert.deepEqual(asks(server, "projects").map((b) => b.offset), Array.from({ length: 13 }, (_, i) => i * 25));
    assert.equal(new Set(await box(page).locator('.items > [data-row^="records in /"]').evaluateAll((all) => all.map((e) => e.dataset.row))).size, 320);
    const last = box(page).locator('[data-row="records in /Users/demo/code/app-320"]');
    await show(page, last);
    assert.equal(await last.locator(".item .name").count(), 4);
    // Folded and opened once more it starts from the top.
    await unfold(page, head(page));
    await unfold(page, head(page));
    assert.equal(await lines(page).count(), 8);
    // So do the files of a project.
    const first = row(page, project("app-001"));
    await show(page, first);
    assert.equal(await first.locator(".item .name").count(), 8);
    for (const [n, left] of [[25, "再看一些，还有 33 个文件"], [50, "再看一些，还有 8 个文件"], [58, null]]) {
      await press(page, more(first));
      await still(page);
      assert.equal(await first.locator(".item .name").count(), n);
      if (left) assert.equal(await more(first).innerText(), left); else assert.equal(await more(first).isVisible(), false);
    }
    assert.equal(await page.evaluate(() => document.activeElement.matches(".tool")), true, "with no button left the keyboard is still on the list");
  } finally { await done(); }
});

test("choosing quickly shows only the last choice, without a flash or a jump", async () => {
  for (const lag of [0, 400]) {
    const { page, server, done } = await projects({ usage: sample("many"), ask: { lag: (name, { window, offset }) => (name === "projects" && window !== "all" && !offset ? lag : 0) } });
    try {
      // At the end of the page, where a shorter list would pull everything down.
      await page.locator("main").evaluate((e) => { e.scrollTop = e.scrollHeight; });
      await choice(page, "7d").scrollIntoViewIfNeeded();
      await still(page);
      const before = await box(page).evaluate((e) => e.offsetHeight);
      await watch(page);
      for (const key of ["7d", "30d", "7d", "all", "30d"]) await choice(page, key).click();
      await page.waitForTimeout(lag + 500);
      await still(page);
      const frames = await watched(page), end = frames.at(-1);
      assert.equal(end.said, "最近 30 天动过的会话，现在占 911 MB · 695 个文件");
      const tops = frames.map((f) => f.top), heights = frames.map((f) => f.height), after = end.height;
      assert.ok(Math.max(...tops) - Math.min(...tops) < 1, `what was clicked stays where it is, ${Math.min(...tops)} to ${Math.max(...tops)}`);
      assert.ok(Math.min(...heights) >= Math.min(before, after) - 1 && Math.max(...heights) <= Math.max(before, after) + 1, `${Math.min(...heights)} to ${Math.max(...heights)}, from ${before} to ${after}`);
      // Whatever stands there says itself which days it is for. Of an earlier choice it is gone after a moment.
      let since = 0, on = frames[0].on;
      for (const f of frames) {
        if (f.on !== on) { on = f.on; since = f.at; }
        const others = Object.entries(FOR).filter(([key]) => key !== f.on).some(([, words]) => f.said.startsWith(words));
        if (f.at - since > 300) assert.equal(others, false, `${f.said} ${Math.round(f.at - since)} ms after ${f.on} was chosen`);
        if (f.said === "正在读取…") assert.deepEqual(f.rows, [], "no old rows under it");
      }
      assert.equal(frames.some((f) => f.said === "正在读取…"), lag > 0, "it only says so when it takes a while");
      assert.equal(asks(server, "files").length, 0);
    } finally { await done(); }
  }
});

test("a new result replaces the old one where it stands", async () => {
  let turn = 0;
  const change = (name, body, reply) => { if (!turn) return; if (name === "projects") { reply.summary.bytes += turn * 1e6; for (const r of reply.rows) r.bytes += 1e6; } if (name === "files") for (const r of reply.rows) r.bytes += 1e6; };
  for (const lag of [0, 350]) {
    turn = 0;
    const { page, server, done } = await projects({ usage: sample("normal"), ask: { change, lag: () => (turn ? lag : 0) } });
    try {
      const atlas = row(page, project("atlas"));
      await pick(page, "30d");
      await show(page, atlas);
      await atlas.locator(".tool").first().focus();
      await page.locator("main").evaluate((e) => { e.scrollTop = 300; });
      await still(page);
      const top = await page.locator("main").evaluate((e) => e.scrollTop), was = server.calls.length;
      await watch(page);
      turn = 1;
      server.renew();
      await page.evaluate(() => document.dispatchEvent(new Event("visibilitychange")));
      await page.waitForTimeout(lag * 2 + 500);
      await still(page);
      const frames = await watched(page), asked = server.calls.slice(was).filter((c) => c.name.startsWith("usage/")), { usageId, scanId } = server.state.result.usage ? { usageId: server.state.result.usage.usageId, scanId: server.state.result.scanId } : {};
      assert.deepEqual(asked.map((c) => [c.name, c.body.usageId, c.body.scanId, c.body.projectId]), [["usage/projects", usageId, scanId, undefined], ["usage/files", usageId, scanId, "p-1~1"]], "each once, by the ids of the new result");
      assert.equal(await told(page).innerText(), "最近 30 天动过的会话，现在占 82.8 MB · 7 个文件");
      assert.equal(await atlas.locator(".group-head .num").innerText(), "58.7 MB");
      assert.deepEqual(await atlas.locator(".item > .num").allInnerTexts(), ["42.9 MB", "2.0 MB", "7.3 MB", "9.4 MB"]);
      assert.equal(await page.locator("main").evaluate((e) => e.scrollTop), top, "the page stays where it is");
      assert.equal(await page.evaluate(() => document.activeElement.dataset.keep), `reveal ${"1".padStart(64, "0")}`, "and so does the keyboard");
      const tops = frames.map((f) => f.top), heights = frames.map((f) => f.height);
      assert.ok(Math.max(...tops) - Math.min(...tops) < 1 && Math.max(...heights) - Math.min(...heights) < 1, `${heights}`);
      if (lag) assert.ok(frames.filter((f) => f.said === "正在读取…").every((f) => !f.rows.length), "nothing of the old result is left while it waits");
    } finally { await done(); }
  }
});

test("the page drawn anew while an answer is awaited stands still, and shows nothing old", async () => {
  const { page, server, done } = await projects({ usage: sample("many"), ask: { lag: (name, { window }) => (window === "30d" ? 700 : 0) } });
  try {
    await watch(page);
    await choice(page, "30d").click();
    for (const wait of [60, 200]) {
      await page.waitForTimeout(wait);
      server.state.rev++;
      await page.evaluate(() => document.dispatchEvent(new Event("visibilitychange")));
    }
    await page.waitForFunction(() => document.querySelector(".told").innerText.startsWith("最近 30 天"));
    await still(page);
    const frames = await watched(page), tops = frames.map((f) => f.top), heights = frames.map((f) => f.height);
    assert.ok(Math.max(...tops) - Math.min(...tops) < 1);
    assert.ok(Math.min(...heights) >= Math.min(heights[0], heights.at(-1)) - 1, `${Math.min(...heights)}, from ${heights[0]} to ${heights.at(-1)}`);
    assert.equal(asks(server, "projects").filter((b) => b.window === "30d").length, 1, "the answer on its way is still the right one");
    assert.equal(await page.locator(".ghosts").count(), 0);
  } finally { await done(); }
});

test("a result that is no longer there is fetched once, not asked for again and again", async () => {
  const { page, server, done } = await projects({ usage: sample("normal") });
  try {
    // The page has not heard of the new one yet.
    server.renew();
    const was = server.asked.length;
    await press(page, choice(page, "7d"));
    await page.waitForTimeout(400);
    await still(page);
    assert.equal(await told(page).innerText(), "最近 7 天动过的会话，现在占 53.5 MB · 4 个文件");
    assert.deepEqual(server.asked.slice(was).filter((url) => !url.startsWith("progress")), ["usage/projects?usage=compact", "state?usage=compact", "usage/projects?usage=compact"]);
  } finally { await done(); }
  // One that keeps saying so is asked for twice at the most, until someone wants to try again.
  let stuck = true;
  const at = await projects({ usage: sample("normal"), ask: { refuse: (name, body) => stuck && body.window === "7d" && [409, "usage_expired", "扫描结果已更新，请重新展开。"] } });
  try {
    await press(at.page, choice(at.page, "7d"));
    await at.page.getByText("结果刚刚更新了，请再试一次").waitFor();
    assert.equal(asks(at.server, "projects").filter((b) => b.window === "7d").length, 1);
    assert.deepEqual(await lines(at.page).allInnerTexts(), []);
    stuck = false;
    await press(at.page, box(at.page).getByRole("button", { name: "重试" }));
    await still(at.page);
    assert.equal(await told(at.page).innerText(), "最近 7 天动过的会话，现在占 53.5 MB · 4 个文件");
  } finally { await at.done(); }
});

test("what goes wrong is said, can be tried again, and changes nothing else", async () => {
  const no = new Map([["projects 7d", [500, "usage", "内部错误 /Users/someone"]], ["files", [500, "paths", "x"]]]);
  const { page, server, done } = await projects({ usage: sample("many"), ask: { refuse: (name, body) => no.get(`${name} ${body.window}`) || (body.offset ? no.get("page") : no.get(name)) } });
  try {
    await pick(page, "7d");
    assert.equal(await told(page).innerText(), "没读出来。上面的总数不受影响");
    assert.deepEqual(await lines(page).allInnerTexts(), []);
    assert.match(await head(page).innerText(), /1\.6 GB$/);
    no.delete("projects 7d");
    await press(page, box(page).getByRole("button", { name: "重试" }));
    await still(page);
    assert.equal(await lines(page).count(), 8);
    // The files of one project, and then a page of the projects themselves.
    const first = row(page, project("app-001"));
    await show(page, first);
    await first.getByText("没读出来。上面的总数不受影响").waitFor();
    no.delete("files");
    await press(page, first.getByRole("button", { name: "重试" }));
    await still(page);
    assert.equal(await first.locator(".item .name").count(), 8);
    const next = more(box(page).locator(".group").first());
    await press(page, next);
    await still(page);
    no.set("page", [500, "usage", "x"]);
    await press(page, next);
    await still(page);
    assert.equal(await lines(page).count(), 25, "what was there stays");
    assert.equal(await next.innerText(), "重试");
    no.delete("page");
    await press(page, next);
    await still(page);
    assert.equal(await lines(page).count(), 50);
    assert.equal(await page.locator(".toast").count(), 0);
    assert.doesNotMatch(await page.locator("main").innerText(), /someone/);
    // A project that is not in this result any more folds away.
    no.set("files", [404, "usage_not_found", "没有找到。"]);
    await press(page, row(page, project("app-002")).locator(".group-head"));
    await page.locator(".toast", { hasText: "它已经不在这次的结果里了" }).waitFor();
    assert.equal(await row(page, project("app-002")).locator(".group-head").getAttribute("aria-expanded"), "false");
    assert.ok(server.calls.every((c) => c.name.startsWith("usage/")));
  } finally { await done(); }
});

test("no files, no dates and no sizes each say so", async () => {
  const { page, done } = await projects({ usage: sample("partial") });
  try {
    assert.equal(await told(page).innerText(), "全部会话，现在至少占 14.7 MB · 3 个文件");
    assert.deepEqual(await box(page).locator('.items > .group > .group-row .num').allInnerTexts(), ["12.6 MB", "大小未知", "2.1 MB", "大小未知"]);
    await show(page, row(page, "in"));
    assert.match(await row(page, "in").locator(".item").first().innerText(), /不知道什么时候动过 · Codex · 开头太长，没读到项目/);
    await pick(page, "7d");
    assert.match(await told(page).innerText(), /^最近 7 天动过的会话，现在至少占 12\.6 MB · 2 个文件\s+另有 1 个文件看不出什么时候动过，没算在里面$/);
    assert.equal(await row(page, "in").count(), 0, "none of these are without a project");
    assert.equal(await row(page, "shared").locator(".num").innerText(), "大小未知");
    assert.doesNotMatch(await box(page).innerText(), /(^|[^\d.])0 ?B/);
  } finally { await done(); }
  const none = await projects({ usage: sample("cursor-running") });
  try {
    assert.match(await told(none.page).innerText(), /没有找到会话/);
    await pick(none.page, "30d");
    assert.match(await told(none.page).innerText(), /最近 30 天没有会话动过/);
    assert.equal(await row(none.page, "shared").count(), 1);
  } finally { await none.done(); }
});

test("the choices work with the arrow keys, and what is shown is announced", async () => {
  const { page, done } = await visit({ usage: sample("normal") });
  try {
    await unfold(page, head(page));
    await choice(page, "agent").focus();
    await page.keyboard.press("ArrowRight");
    await still(page);
    assert.equal(await choice(page, "project").evaluate((e) => e === document.activeElement), true);
    await page.keyboard.press("Tab");
    assert.equal(await choice(page, "all").evaluate((e) => e === document.activeElement), true);
    await page.keyboard.press("ArrowLeft");
    await page.keyboard.press("ArrowLeft");
    await still(page);
    assert.equal(await choice(page, "7d").evaluate((e) => e === document.activeElement), true);
    assert.equal(await told(page).locator('[role="status"]').innerText(), "最近 7 天动过的会话，现在占 53.5 MB · 4 个文件");
    await page.keyboard.press("Tab");
    assert.equal(await page.evaluate(() => document.activeElement.dataset.keep), "records in /Users/demo/code/atlas");
    await page.keyboard.press("Enter");
    await still(page);
    await page.keyboard.press("Tab");
    assert.equal(await page.evaluate(() => document.activeElement.className), "tool");
    // Folded away nothing of it can be reached.
    await press(page, head(page));
    await still(page);
    await page.keyboard.press("Tab");
    assert.equal(await page.evaluate(() => Boolean(document.activeElement.closest('[data-row="records"]'))), false);
  } finally { await done(); }
});

test("with less motion nothing slides, and it says the same", async () => {
  const { page, done } = await projects({ usage: sample("many") }, { reducedMotion: "reduce" });
  try {
    await choice(page, "7d").click();
    await page.waitForFunction(() => document.querySelector(".told").innerText.startsWith("最近 7 天"));
    assert.deepEqual(await page.evaluate(() => document.getAnimations().filter((a) => a.effect.getComputedTiming().duration > 1).length), 0);
    assert.equal(await lines(page).count(), 8);
  } finally { await done(); }
});

for (const [name, open] of [["normal", "atlas"], ["many", "app-001"]]) test(`projects read well in both languages and themes, at every width: ${name}`, async () => {
  const data = sample(name), deep = "a-rather-long-folder-name/".repeat(4);
  for (const call of data.calls) for (const r of call.response.rows || []) { if (r.root) r.root = r.root.replace("/code/", `/${deep}`); else if (r.agent) r.path = r.path.replace("/Users/demo/", `/Users/demo/${deep}`); }
  await everywhere({ usage: data }, async (page) => {
    await head(page).click();
    await choice(page, "project").click();
    await still(page);
    for (const at of [box(page).locator('.items > [data-row^="records in /"]').first(), row(page, "in"), row(page, "shared")]) await at.locator(".group-head").click();
    await still(page);
    return box(page);
  }, async (page, area, lang) => {
    assert.equal(await area.locator(".item .name").first().isVisible(), true, open);
    for (const text of await area.locator(".path.whole, .told p, .seg button").all()) assert.equal(await text.evaluate((e) => e.scrollWidth > e.clientWidth + 1), false, `${await text.innerText()} is there in full`);
    if (lang === "en") assert.match(await told(page).innerText(), /^All sessions now take [\d.]+ [MG]B · [\d,]+ files$/);
  });
});
