// How much each agent takes, and where: one card, folded at first, and nothing in it to tick.
import test from "node:test";
import assert from "node:assert/strict";
import { card, dock, everywhere, press, still, unfold, visit } from "./browser.mjs";
import { branches, caches, fixture, stored } from "./mock.mjs";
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
    assert.match(await head(page).innerText(), /有些地方没读全，实际可能更大。展开看是哪些\s*至少 17\.8 MB$/);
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
  // Neither has another system that is sent the sums all the same.
  for (const platform of ["windows", "linux"]) {
    const { page, server, done } = await visit({ platform, usage: sample("normal"), loose: true });
    try {
      assert.equal(server.state.result.usage?.version, 1);
      await still(page);
      assert.equal(await box(page).count(), 0);
      assert.equal(await page.getByText("只显示占用").count(), 0);
      assert.deepEqual(asks(server), []);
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

const hero = (page) => page.locator(".summary");
const stamp = (time, lang = "zh-CN") => new Intl.DateTimeFormat(lang, { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" }).format(new Date(time));
// All of a sample as it was some days earlier, like a result kept from then.
const aged = (name, days) => JSON.parse(JSON.stringify(sample(name)), (_, v) => (typeof v === "string" && /^20\d\d-\d\d-\d\dT[\d:.]+Z$/.test(v) ? new Date(Date.parse(v) - days * 864e5).toISOString() : v));

test("only the new sums change what the first screen says", async () => {
  // The same old answer everywhere: nothing but a cache.
  const was = "找到的项目最近都有改动，需要的话可以在下面手动勾选。";
  for (const platform of ["darwin", "windows", "linux"]) {
    const { page, server, done } = await visit({ platform, items: caches().slice(0, 1) });
    try {
      assert.equal(await hero(page).locator(".sub").innerText(), was, platform);
      assert.deepEqual(asks(server), []);
    } finally { await done(); }
  }
  for (const platform of ["darwin", "windows", "linux"]) for (const twig of [false, true]) {
    const { page, done } = await visit({ platform, items: [], twigs: branches() });
    try {
      if (twig) { await unfold(page, card(page, "branches").locator(".group-head")); await card(page, "branches").locator(".item input").first().check(); }
      // On Windows it looks for something else first.
      await page.waitForFunction(() => /^没有可以清理的东西\s*扫描范围里没有找到 Agent 留下的垃圾。\s*重新扫描$/.test(document.querySelector(".summary").innerText.trim()));
    } finally { await done(); }
  }
  const data = sample("empty");
  data.state.result.items = caches("/Users/demo").slice(0, 1);
  const { page, done } = await visit({ usage: data });
  try { assert.match(await hero(page).locator(".sub").innerText(), /^找到的是缓存这类东西/); } finally { await done(); }
});

test("an old result says until when it counts, and that a new scan is on", async () => {
  for (const [lang, sum, none, busy, first, old] of [
    ["zh", /^最近 7 天动过的会话，共占 576 MB · 375 个文件 · 截止到 (.+)，正在重新扫描$/, /没有可以清理的东西/, /这是上次的结果，正在后台更新/, /个月前扫描/, /，正在重新扫描/],
    ["en", /^Sessions changed in the last 7 days take 576 MB · 375 files · as of (.+), scanning again now$/, /Nothing to clean/, /These are the last results\. Updating in the background/, /Scanned .* ago/, /, scanning again now/],
  ]) {
    const data = aged("many", 90);
    data.state.result.stale = true;
    data.state.scan.status = "idle";
    const { page, server, done } = await visit({ usage: data, untilTold: true, lang });
    try {
      await page.waitForFunction(() => document.querySelector(".top").classList.contains("busy"));
      await unfold(page, head(page));
      await press(page, page.locator('[data-keep="choose project"]'));
      await press(page, page.locator('[data-keep="choose 7d"]'));
      await still(page);
      const said = await box(page).locator(".told").innerText(), locale = lang === "zh" ? "zh-CN" : "en";
      assert.match(said, sum);
      assert.equal(sum.exec(said)[1], stamp(data.calls[0].response.asOf, locale));
      assert.doesNotMatch(said, /现在|\bnow take/);
      assert.match(await hero(page).innerText(), none);
      assert.match(await hero(page).innerText(), busy);
      // Once it is over neither is said any more.
      server.finish();
      await page.waitForFunction((busy) => !new RegExp(busy).test(document.querySelector("main").innerText), busy.source);
      await still(page);
      assert.doesNotMatch(await box(page).locator(".told").innerText(), old);
      assert.match(await hero(page).innerText(), lang === "zh" ? /刚刚扫描/ : /Scanned just now/);
    } finally { await done(); }
    // One that is not being renewed says how old it is.
    const { page: later, done: over } = await visit({ usage: aged("many", 90), lang });
    try {
      assert.doesNotMatch(await hero(later).innerText(), busy);
      assert.match(await hero(later).innerText(), first);
    } finally { await over(); }
  }
});

test("a branch that is ticked is something to clean", async () => {
  const data = sample("cursor-running");
  data.state.result.branches = branches();
  for (const [lang, one, two, none] of [["zh", "已选 1 个分支", "已选 2 个分支", "暂时没有能清理的东西"], ["en", "1 branch selected", "2 branches selected", "Nothing can be cleaned right now"]]) for (const waits of [true, false]) {
    const { page, done } = await visit({ usage: waits ? data : { ...sample("empty"), state: { ...sample("empty").state, result: { ...sample("empty").state.result, branches: branches() } } }, twigs: branches(), lang });
    try {
      const line = hero(page).locator(".headline"), nothing = await line.innerText();
      if (waits) assert.equal(nothing, none);
      await unfold(page, card(page, "branches").locator(".group-head"));
      const ticks = card(page, "branches").locator(".item input");
      await ticks.nth(0).check();
      assert.equal(await line.innerText(), one);
      await ticks.nth(1).check();
      assert.equal(await line.innerText(), two);
      if (waits) assert.match(await hero(page).innerText(), /Cursor[^]*93\.0 GB/, "to quit the app is still worth saying"); else assert.match(await hero(page).innerText(), lang === "zh" ? /可以在历史里撤销/ : /History|undo/i);
      for (const n of [0, 1]) await ticks.nth(n).uncheck();
      assert.equal(await line.innerText(), nothing);
    } finally { await done(); }
  }
});

test("a part of it that comes to 0 is of unknown size, wherever it is said", async () => {
  const data = sample("partial"), zero = (of) => Object.assign(of, { bytes: 0, status: "partial" });
  for (const a of [data.state.result.usage, ...data.state.result.usage.agents]) { zero(a); a.kinds?.forEach(zero); }
  for (const lang of ["zh", "en"]) {
    const { page, done } = await visit({ usage: data, lang, ask: { change: (name, body, r) => { if (name === "projects") for (const of of [r.summary, r.unassigned, r.shared, ...r.rows]) zero(of); else r.rows.forEach(zero); } } });
    const unknown = lang === "zh" ? "大小未知" : "size unknown";
    try {
      assert.equal(await head(page).locator(".num").innerText(), unknown);
      await unfold(page, head(page));
      assert.deepEqual([...new Set(await box(page).locator(".items .group-head .num").allInnerTexts())], [unknown]);
      await press(page, page.locator('[data-keep="choose project"]'));
      await box(page).locator(".told").waitFor();
      await still(page);
      assert.match(await box(page).locator(".told").innerText(), lang === "zh" ? /^全部会话，大小未知 · 3 个文件/ : /^All sessions, size unknown · 3 files/);
      assert.deepEqual([...new Set(await box(page).locator(".items .group-head .num").allInnerTexts())], [unknown]);
      assert.doesNotMatch(await box(page).innerText(), /(^|[^\d.])0 ?B|至少|at least/);
    } finally { await done(); }
  }
});

test("only the user's own home is ~, and each file can be told by the name of its button", async () => {
  const twin = "/Users/other/code/atlas", change = (name, body, r) => { if (name === "projects") r.rows[1] = { ...r.rows[1], root: twin, name: "atlas" }; };
  // Folders AJK looks in by itself tell whose home it is, and so does what belongs to no project.
  for (const roots of [[{ path: "/Users/demo/code", sources: ["默认"], removable: false }], []]) {
    const data = sample("normal");
    data.state.settings.roots = roots;
    const { page, done } = await visit({ usage: data, ask: { change } });
    try {
      await unfold(page, head(page));
      await press(page, page.locator('[data-keep="choose project"]'));
      await page.locator(`[data-row="records in ${twin}"]`).waitFor();
      await still(page);
      assert.deepEqual(await box(page).locator('.items > [data-row^="records in /"] .path bdi').allInnerTexts(), ["~/code/atlas", twin]);
      const atlas = page.locator('[data-row="records in /Users/demo/code/atlas"]');
      await unfold(page, atlas.locator(".group-head"));
      await atlas.locator(".tool").first().waitFor();
      const files = await atlas.locator(".item .name").allInnerTexts(), says = await atlas.locator(".tool").evaluateAll((all) => all.map((e) => [e.getAttribute("aria-label"), e.title]));
      assert.deepEqual(says, files.map((name) => [`在文件夹中显示 ${name}`, "在文件夹中显示"]));
    } finally { await done(); }
  }
  // Elsewhere every home is written as it always was.
  const { page, done } = await visit({ platform: "linux", items: fixture() });
  try { assert.match(await page.locator("main").innerText(), /~\/code\/|worked here|用过/); } finally { await done(); }
});

test("that a place cannot be shown is said in the language of the page", async () => {
  for (const [lang, words, broken] of [["zh", "没能显示它在哪里，可能已经不在了", "没能"], ["en", "Could not show where it is. It may be gone.", "Could not"]]) {
    const { page, done } = await visit({ usage: sample("normal"), lang });
    try {
      await unfold(page, head(page));
      await unfold(page, of(page, "codex"));
      let answer = { status: 404, json: { code: "missing", error: "已经不在了" } };
      await page.route(/\/api\/reveal(\?|$)/, (route) => route.fulfill(answer));
      for (const next of [{ status: 404, json: { code: "id", error: "项目不存在" } }, { status: 500, json: { code: "reveal", error: "无法打开目录" } }, null]) {
        await press(page, agent(page, "codex").locator(".tool").first());
        const toast = page.locator(".toast").last();
        await toast.waitFor();
        assert.equal(await toast.innerText(), words);
        assert.ok((await toast.innerText()).startsWith(broken));
        await page.evaluate(() => document.getElementById("toasts").replaceChildren());
        if (next) answer = next;
      }
    } finally { await done(); }
  }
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
