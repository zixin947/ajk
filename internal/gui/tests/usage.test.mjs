// How much each agent takes, and where: one card, folded at first, and nothing in it to tick.
import test from "node:test";
import assert from "node:assert/strict";
import { card, dock, everywhere, press, still, unfold, visit } from "./browser.mjs";
import { fixture, stored } from "./mock.mjs";
import { sample } from "./usage.mjs";

const box = (page) => card(page, "records"), head = (page) => box(page).locator(".group-head").first();
const agent = (page, id) => box(page).locator(`[data-row="records ${id}"]`), of = (page, id) => agent(page, id).locator(".group-head");
const names = (rows) => rows.locator(".name").allInnerTexts();
const asks = (server) => server.calls.filter((c) => c.name.startsWith("usage/"));

test("one folded card says how much all of it takes, and asks for no more than that", async () => {
  const { page, server, done } = await visit({ usage: sample("normal") });
  try {
    await still(page);
    assert.equal(await box(page).count(), 1);
    assert.equal(await head(page).getAttribute("aria-expanded"), "false");
    assert.match(await head(page).innerText(), /^Agent 自己的数据\s*只显示占用\s*会话、数据库、日志这些，展开看各占多少\s*310 MB$/);
    assert.deepEqual(asks(server), []);
    assert.ok(server.asked.length > 0 && server.asked.every((url) => /[?&]usage=compact$/.test(url)), server.asked.join());
    await unfold(page, head(page));
    assert.deepEqual(asks(server), [], "the agents came with the scan");
    assert.deepEqual(await names(box(page).locator(".items .group-head")), ["Cursor", "Codex", "Claude Code", "Copilot CLI", "OpenCode", "Gemini CLI", "Pi"]);
    assert.deepEqual(await box(page).locator(".items .group-head .num").allInnerTexts(), ["115 MB", "73.4 MB", "67.1 MB", "22.0 MB", "21.0 MB", "10.5 MB", "1.0 MB"]);
    assert.match(await of(page, "cursor").innerText(), /临时文件 83\.9 MB · 数据库 31\.5 MB/);
    await unfold(page, of(page, "codex"), " ");
    assert.deepEqual(asks(server).map((c) => c.body), [{ scanId: "scan-1", usageId: "usage-1", agent: "codex", offset: 0, limit: 25 }]);
    await unfold(page, of(page, "codex"));
    await unfold(page, of(page, "codex"));
    assert.equal(asks(server).length, 1, "what was read stays read");
  } finally { await done(); }
});

test("every place says what it is and why it stays, in plain words", async () => {
  for (const lang of ["zh", "en"]) {
    const { page, server, done } = await visit({ usage: sample("normal"), lang });
    try {
      await unfold(page, head(page));
      for (const row of await box(page).locator(".items .group-head").all()) await unfold(page, row);
      const rows = box(page).locator(".item.tell");
      assert.equal(await rows.count(), 23);
      if (lang === "zh") {
        assert.deepEqual(await names(agent(page, "codex").locator(".item.tell")), ["会话目录数据库", "归档的会话", "图片库", "会话", "数据库还没收进去的部分", "终端版的日志", "数据库的临时索引"]);
        assert.deepEqual(await names(agent(page, "opencode").locator(".item.tell")), ["会话数据库", "工具输出", "日志"]);
        assert.deepEqual(await names(agent(page, "gemini").locator(".item.tell")), ["会话", "快照"]);
        assert.deepEqual(await names(agent(page, "copilot").locator(".item.tell")), ["会话", "会话数据库", "会话附带的文件", "日志"]);
        assert.deepEqual(await names(agent(page, "claudecode").locator(".item.tell")), ["会话", "日志", "下载插件的临时文件夹"]);
        assert.deepEqual(await names(agent(page, "cursor").locator(".item.tell")), ["临时文件（blob_storage）", "数据库的备份", "一个工作区的数据库"]);
      } else assert.doesNotMatch(await box(page).innerText(), /[一-鿿]/);
      for (const row of await rows.all()) {
        const path = await row.locator(".path bdi").innerText(), said = (await row.locator(".say").allInnerTexts()).join(" ");
        assert.match(said, /blob_storage$/.test(path) ? /可以手动清|by hand/ : /所以 AJK 不删|so AJK leaves/, path);
      }
      assert.equal(await box(page).locator("input").count(), 0, "nothing to tick");
      // Not every place can be shown: some stand for files that lie all over.
      assert.equal(await agent(page, "codex").locator(".tool").count(), 5);
      const button = agent(page, "codex").locator(".tool").first(), was = server.calls.length;
      await press(page, button);
      await page.waitForTimeout(200);
      assert.deepEqual(server.calls.slice(was), [{ name: "reveal", body: { id: "6".padStart(64, "0") } }]);
      assert.equal(await button.evaluate((e) => e === document.activeElement), true, "the keyboard stays where it was");
    } finally { await done(); }
  }
});

test("what could not be read in full is never a 0", async () => {
  const { page, done } = await visit({ usage: sample("partial") });
  try {
    await still(page);
    assert.match(await head(page).innerText(), /有些地方没读全，实际会更大。展开看是哪些\s*至少 17\.8 MB$/);
    await unfold(page, head(page));
    assert.deepEqual(await box(page).locator(".items .group-head .num").allInnerTexts(), ["至少 14.7 MB", "3.1 MB", "大小未知"]);
    assert.match(await of(page, "codex").innerText(), /会话 至少 14\.7 MB · 数据库 大小未知/);
    for (const row of await box(page).locator(".items .group-head").all()) await unfold(page, row);
    await agent(page, "claudecode").getByText("有些地方 AJK 没有权限读，所以大小不全").waitFor();
    await agent(page, "codex").getByText("有些文件读不出来，所以大小不全").waitFor();
    assert.deepEqual(await agent(page, "codex").locator(".item > .num").allInnerTexts(), ["至少 14.7 MB", "大小未知"]);
    assert.doesNotMatch(await box(page).innerText(), /(^|[^\d.])0 ?B/);
    // This version of Cursor is not known, so there is no row to go to either.
    const blob = agent(page, "cursor").locator(".item.tell");
    assert.match(await blob.innerText(), /还没核实过这个版本的 Cursor 怎么用它，所以只显示大小，不清/);
    assert.equal(await blob.locator(".more").count(), 0);
  } finally { await done(); }
});

test("nothing found is said once, and before the first scan nothing is", async () => {
  const none = await visit({ usage: sample("empty") });
  try {
    await still(none.page);
    assert.equal(await box(none.page).innerText().then((s) => s.trim().split(/\n+/).join("|")), "Agent 自己的数据|没有找到 Agent 存下的会话、日志或数据库");
    assert.equal(await box(none.page).locator("button").count(), 0);
    assert.deepEqual(asks(none.server), []);
  } finally { await none.done(); }
  const fresh = await visit({ usage: sample("normal"), scanned: false, untilTold: true });
  try {
    await fresh.page.getByText("正在扫描").or(fresh.page.getByText("已经找到")).first().waitFor();
    assert.equal(await box(fresh.page).count(), 0);
    fresh.server.finish();
    await head(fresh.page).waitFor();
    assert.match(await head(fresh.page).innerText(), /310 MB$/);
  } finally { await fresh.done(); }
});

test("it is there with nothing to clean, and nothing else says that there is something", async () => {
  const { page, done } = await visit({ usage: sample("many") });
  try {
    await still(page);
    await page.getByText("没有可以清理的东西").waitFor();
    assert.match(await head(page).innerText(), /1\.6 GB$/);
    assert.equal(await dock(page).isVisible(), false);
    assert.equal(await page.locator(".facts, .legend").count(), 0);
  } finally { await done(); }
});

test("a search looks for agents and kinds, and adds up what it found", async () => {
  const { page, server, done } = await visit({ usage: sample("normal") });
  try {
    const search = page.locator("#search");
    await search.fill("codex");
    await still(page);
    assert.match(await head(page).innerText(), /73\.4 MB$/);
    await unfold(page, head(page));
    assert.deepEqual(await names(box(page).locator(".items .group-head")), ["Codex"]);
    assert.equal(await box(page).locator(".seg").count(), 0, "projects are not searched, so they are not offered");
    await search.fill("快照");
    await still(page);
    assert.deepEqual(await names(box(page).locator(".items .group-head")), ["Gemini CLI"]);
    await search.fill("nobody");
    await box(page).waitFor({ state: "detached" }); // it fades out first
    await page.getByText("没有符合条件的项").waitFor();
    assert.deepEqual(asks(server), []);
    await search.fill("");
    await still(page);
    assert.equal(await box(page).locator(".items .group-head").count(), 7);
    // Someone who only wants to see one kind of junk does not get this.
    await page.locator(".legend .key").first().click();
    await box(page).waitFor({ state: "detached" });
  } finally { await done(); }
});

test("an older backend, or another system, has the page it always had", async () => {
  for (const platform of ["darwin", "windows", "linux"]) {
    const { page, server, done } = await visit({ platform, items: [...fixture(), ...stored()] });
    try {
      await box(page).getByText("只看不删").waitFor();
      await box(page).getByText("AJK 只显示，不会删").waitFor();
      await unfold(page, head(page));
      assert.equal(await box(page).locator(".seg").count(), 0);
      assert.equal(await box(page).locator(".items .group-head").count(), 6);
      for (const row of await box(page).locator(".items .group-head").all()) await unfold(page, row);
      assert.deepEqual(asks(server), []);
      assert.equal(server.asked.some((url) => url.includes("usage")), platform === "darwin", "only the Mac is asked for less");
    } finally { await done(); }
  }
  // A sum in a form this page does not know is as good as none.
  const data = sample("normal");
  data.state.result.usage.version = 2;
  const { page, server, done } = await visit({ usage: data });
  try {
    await still(page);
    assert.equal(await box(page).count(), 0);
    assert.deepEqual(asks(server), []);
  } finally { await done(); }
});

test("names from outside stay text", async () => {
  const nasty = `<img src=x onerror="window.hacked=1">`, data = sample("normal");
  for (const call of data.calls) for (const row of call.response.rows || []) { row.path = `/Users/demo/${nasty}/${nasty}`; if (row.name) { row.name = nasty; row.root = `/Users/demo/${nasty}${row.root}`; } row.notice &&= nasty; if (row.kind) row.kind = nasty; }
  const { page, done } = await visit({ usage: data });
  try {
    await unfold(page, head(page));
    await unfold(page, of(page, "codex"));
    assert.equal(await agent(page, "codex").locator(".name", { hasText: "其他" }).count(), 7, "a kind it does not know");
    await press(page, page.locator('[data-keep="choose project"]'));
    await still(page);
    await unfold(page, box(page).locator(".items .group-head").first());
    assert.ok(await box(page).getByText(nasty).count() > 2);
    assert.equal(await page.locator("main img").count(), 0);
    assert.equal(await page.evaluate(() => window.hacked), undefined);
  } finally { await done(); }
});

for (const name of ["normal", "partial"]) test(`the places read well in both languages and themes, at every width: ${name}`, async () => {
  const data = sample(name), deep = "a-rather-long-folder-name/".repeat(4);
  for (const call of data.calls) for (const row of call.response.rows || []) if (row.kind) row.path = row.path.replace("/Users/demo/", `/Users/demo/${deep}`);
  await everywhere({ usage: data }, async (page) => {
    await head(page).click();
    for (const row of await box(page).locator(".items .group-head").all()) await row.click();
    await still(page);
    return box(page);
  }, async (page, area, lang) => {
    assert.doesNotMatch(await area.innerText(), /(^|\s)0 B/);
    if (lang === "en") for (const text of await area.locator(".item .path, .say, .why").all()) assert.equal(await text.evaluate((e) => e.scrollWidth > e.clientWidth + 1), false, "all of it is there");
  });
});
