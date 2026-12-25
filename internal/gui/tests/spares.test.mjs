// What agents have left of themselves: old versions and caches. They can be
// cleaned, for good, and are kept apart from the data that is only shown.
import test from "node:test";
import assert from "node:assert/strict";
import { card, dock, everywhere, press, sheet, still, unfold, visit } from "./browser.mjs";
import { fixture, spares, stored } from "./mock.mjs";

const all = () => [...fixture(), ...spares()], CLAUDE = "Claude Code", clean = (page) => dock(page).getByRole("button", { name: "清理…" });
const none = (page) => dock(page).getByRole("button", { name: "全不选" }).click();
const line = (page, name) => card(page, "own").locator(".items .group-head", { hasText: name });
const row = (page, id) => page.locator(`[data-row="spare-${id}"]`);
const open = async (page, ...names) => { await unfold(page, card(page, "own").locator(".group-head").first()); for (const name of names) await unfold(page, line(page, name)); return card(page, "own"); };

test("old versions and caches stand by agent, and each says what it is", async () => {
  const { page, done } = await visit({ items: [...all(), ...stored()] });
  try {
    const box = await open(page, CLAUDE, "Codex", "Cursor", "OpenCode");
    assert.match(await box.locator(".group-head").first().innerText(), /^Agent 的旧版本和缓存\s*可以清理\s*11 项 · 直接删除，不能撤销 · 4 项不能清理\s*1\.4 GB$/);
    assert.deepEqual(await box.locator(".items .group-head .name").allInnerTexts(), [CLAUDE, "Codex", "Cursor", "OpenCode"]);
    assert.deepEqual(await box.locator(".items .group-head .path").allInnerTexts(), ["2 个旧版本 · 3 份缓存", "1 个旧版本 · 3 份缓存 · 3 项不能清理", "1 个旧版本 · 不能清理", "1 份缓存"]);
    assert.deepEqual(await box.locator(".items .group-head .num").allInnerTexts(), ["886 MB", "251 MB", "158 MB", "87.0 MB"]);
    assert.deepEqual(await box.locator(".item[data-row] .name").allInnerTexts(), ["旧版本 2.1.101", "旧版本 2.1.9", "网页缓存（Cache）", "脚本缓存（Code Cache）", "显卡缓存（GPUCache）", "旧版本 0.1.0", "网页缓存（Cache）", "脚本缓存（Code Cache）", "显卡缓存（GPUCache）", "旧版本 2026.10.01-fff1111", "自带依赖（node_modules）"]);
    assert.equal(await box.getByText("正在用的版本和它前一个版本会留着").count(), 3, "once for each agent that has old versions");
    assert.match(await row(page, "claudecode-Cache").innerText(), /~\/Library\/Application Support\/Claude\/Cache\s*Claude 桌面版存下的网页内容。清掉后会重新下载/);
    assert.match(await row(page, "opencode-node_modules").innerText(), /OpenCode 自己下载的依赖。清掉后，用到时会重新下载，离线时可能用不了/);
    // The card that is only for looking knows nothing about them, and the other way round.
    const kept = card(page, "records");
    assert.match(await kept.locator(".group-head").first().innerText(), /Agent 自己的数据\s*只看不删\s*至少占用 21\.8 GB/);
    assert.equal(await kept.locator("input").count(), 0);
    assert.equal(await page.locator('.card[data-row="junk"]').getByText(/旧版本|Agent 程序和缓存/).count(), 0);
    assert.match(await page.locator(".legend").innerText(), /Agent 旧版本和缓存\s*1\.4 GB/);
  } finally { await done(); }
});

test("nothing of it is ticked for the user, not even with the project next to it", async () => {
  const { page, server, done } = await visit({ items: all() });
  try {
    await open(page, CLAUDE);
    assert.equal(await card(page, "own").locator("input:checked").count(), 0);
    await none(page);
    for (const box of await page.locator('.card[data-row="junk"] .group-row > input').all()) await box.check();
    assert.equal(await card(page, "own").locator("input:checked").count(), 0);
    await clean(page).click();
    await sheet(page).locator(".danger").waitFor();
    assert.equal(server.calls.at(-1).body.ids.some((id) => id.startsWith("spare-")), false);
    assert.equal(await sheet(page).getByText("删除 Agent 的旧版本和缓存").count(), 0);
  } finally { await done(); }
});

test("ticking an agent takes what can go of it, the card's own box takes the rest", async () => {
  const { page, done } = await visit({ items: all() });
  try {
    const box = await open(page, CLAUDE, "Codex"), whole = page.getByRole("checkbox", { name: "选择 Agent 的旧版本和缓存 的全部项" }), codex = page.getByRole("checkbox", { name: "选择 Codex 的全部项" });
    await none(page);
    await press(page, page.getByRole("checkbox", { name: `选择 ${CLAUDE} 的全部项` }), " ");
    assert.equal(await box.locator(".item input:checked").count(), 5);
    assert.equal(await whole.evaluate((e) => e.indeterminate), true);
    await still(page);
    assert.match(await dock(page).innerText(), /已选 5 项\s*886 MB/);
    await press(page, page.getByRole("checkbox", { name: "选择 旧版本 2.1.9", exact: true }), " ");
    assert.equal(await page.getByRole("checkbox", { name: `选择 ${CLAUDE} 的全部项` }).evaluate((e) => e.indeterminate), true);
    await codex.check();
    assert.equal(await box.locator('[data-row^="spare-codex"] input').count(), 1, "what is in use has no box");
    await whole.check();
    assert.equal(await box.locator(".item input:checked").count(), 6);
    assert.match(await box.locator(".picked").innerText(), /7\/7/);
  } finally { await done(); }
});

test("what a running program needs cannot be ticked, and says which one to quit", async () => {
  for (const [lang, quit, still] of [["zh", "Codex 正在运行。先退出它，再重新扫描", "都不能清理，展开看原因"], ["en", "Codex is running. Quit it, then scan again", "None can be cleaned. Open to see why"]]) {
    const { page, done } = await visit({ items: all(), lang });
    try {
      await open(page, "Codex");
      const cache = row(page, "codex-Cache");
      await cache.getByText(quit).waitFor();
      assert.equal(await cache.locator("input").count(), 0);
      await cache.click();
      assert.equal(await card(page, "own").locator("input:checked").count(), 0);
      assert.equal(await card(page, "held").getByText(/Codex 正在运行|Codex is running/).count(), 0, "said in one place");
    } finally { await done(); }
    const busy = await visit({ items: spares().filter((i) => i.protected), lang });
    try {
      assert.match(await card(busy.page, "own").innerText(), new RegExp(still));
      assert.equal(await busy.page.locator("input[type=checkbox]").count(), 0);
      assert.equal(await busy.page.getByText(/^可以清理$|^cleanable$/).count(), 0);
      assert.equal(await busy.page.locator(".dock").isVisible(), false);
    } finally { await busy.done(); }
  }
});

// Nothing Cursor leaves behind says what an old version held at first, so
// nobody can tell whether the user put something in it.
test("old versions of Cursor are only shown, say why, and are part of nothing that can be cleaned", async () => {
  for (const [lang, whole, why, none, clean] of [["zh", "选择 Agent 的旧版本和缓存 的全部项", "Cursor 没有留下可以对照的文件清单，看不出里面有没有你自己放的或改过的东西，所以只显示，不清理", "1 个旧版本 · 不能清理", "清理…"], ["en", "Select everything in Old agent versions and caches", "Cursor leaves no list of files to check against, so AJK cannot tell whether you put something in it or changed it. It is only shown, never cleaned", "1 old version · cannot be cleaned", "Clean up…"]]) {
    const { page, server, done } = await visit({ items: all(), lang });
    try {
      const box = await open(page, "Cursor"), old = row(page, "cursor-2026.10.01-fff1111"), found = await page.locator(".facts").innerText();
      assert.equal(await old.locator(".why").innerText(), why);
      assert.equal(await old.locator("input").count(), 0);
      assert.equal(await line(page, "Cursor").locator(".path").innerText(), none);
      assert.equal(await box.locator('.group:not(.open .group)').getByRole("checkbox", { name: /Cursor/ }).count(), 0, "its line has no box either");
      assert.match(await old.locator(".num").innerText(), /158 MB/, "what it takes is still said");
      await dock(page).getByRole("button", { name: lang === "zh" ? "全不选" : "Clear" }).click();
      await page.getByRole("checkbox", { name: whole }).check();
      await still(page);
      assert.match(await dock(page).innerText(), /1\.1 GB/, "and no part of what is picked");
      assert.equal(await page.locator(".facts").innerText(), found);
      await dock(page).getByRole("button", { name: clean }).click();
      await sheet(page).locator(".danger").waitFor();
      assert.equal(server.calls.at(-1).body.ids.some((id) => id.includes("cursor")), false);
      assert.doesNotMatch(await sheet(page).innerText(), /Cursor/);
    } finally { await done(); }
    const alone = await visit({ items: spares().filter((i) => i.agent === "cursor"), lang });
    try {
      assert.match(await card(alone.page, "own").innerText(), lang === "zh" ? /都不能清理，展开看原因\s*158 MB/ : /None can be cleaned\. Open to see why\s*158 MB/);
      assert.equal(await alone.page.locator("input[type=checkbox]").count(), 0);
      assert.equal(await alone.page.getByText(/^可以清理$|^cleanable$/).count(), 0);
    } finally { await alone.done(); }
  }
});

test("a cache or version that holds something of the user's is left out once it is picked, and says so", async () => {
  const unfit = { "spare-claudecode-Cache": "网页缓存含不认识的文件、目录或链接", "spare-codex-0.1.0-aarch64-apple-darwin": "Codex 发行目录含不认识的文件、目录或链接" }, ids = Object.keys(unfit);
  for (const [lang, title, cache, version] of [["zh", "清理 1 项，腾出约 214 MB？", "里面有不属于这份缓存的东西，可能是你自己放的或改过的，所以不清理", "里面有不属于 Codex 的东西，可能是你自己放的或改过的，所以不清理"], ["en", "Clean 1 item and free about 214 MB?", "It holds something that is not part of this cache. You may have put it there or changed it, so it is left alone", "It holds something that did not come with Codex. You may have put it there or changed it, so it is left alone"]]) {
    const { page, done } = await visit({ items: spares(), unfit, lang });
    try {
      const box = await open(page, CLAUDE, "Codex");
      for (const id of [...ids, "spare-claudecode-2.1.9"]) await page.locator(`[data-row="${id}"] input`).check();
      await dock(page).getByRole("button", { name: lang === "zh" ? "清理…" : "Clean up…" }).click();
      await sheet(page).locator(".danger").waitFor();
      assert.equal(await sheet(page).locator("h2").innerText(), title);
      const kept = await sheet(page).locator(".way.kept").innerText();
      for (const words of [cache, version]) assert.ok(kept.includes(words), `${words} in ${kept}`);
      await sheet(page).getByRole("button", { name: lang === "zh" ? "取消" : "Cancel" }).click();
      await sheet(page).waitFor({ state: "detached" });
      for (const [n, id] of ids.entries()) {
        await page.locator(`[data-row="${id}"] .why`, { hasText: [cache, version][n] }).waitFor();
        assert.equal(await page.locator(`[data-row="${id}"] input`).count(), 0, "it cannot be ticked again");
      }
      assert.equal(await box.locator(".item input:checked").count(), 1);
      assert.match(await box.locator(".group-head .path").first().innerText(), lang === "zh" ? /· 6 项不能清理$/ : /· 6 cannot be cleaned$/);
    } finally { await done(); }
  }
});

test("the confirmation says they are gone for good, by name, and what is kept", async () => {
  const { page, server, done } = await visit({ items: [...all(), { ...spares()[0], id: "spare-gone", path: "/Users/sam/.local/share/claude/versions/2.1.8", version: "2.1.8" }], stepMs: 20, why: { "spare-codex-0.1.0-aarch64-apple-darwin": "旧版本正在使用" } });
  try {
    await open(page);
    await page.getByRole("checkbox", { name: "选择 Agent 的旧版本和缓存 的全部项" }).check();
    await press(page, clean(page));
    const way = sheet(page).locator(".way", { hasText: "删除 Agent 的旧版本和缓存" });
    await way.getByText("直接删除，不能撤销。正在用的和前一个版本会留着。缓存以后会重新下载或生成。").waitFor();
    await way.getByRole("button", { name: "另外 4 项" }).click();
    assert.deepEqual((await way.locator("li").allInnerTexts()).map((l) => l.split("\n")[0]).slice(0, 4), ["Claude Code · 网页缓存（Cache）", "Claude Code · 旧版本 2.1.101", "Claude Code · 旧版本 2.1.9", "Claude Code · 旧版本 2.1.8"]);
    assert.match(await way.locator(".way-head").innerText(), /1\.3 GB/, "without what cannot go");
    assert.match(await sheet(page).locator(".way", { hasText: "依赖、构建产物和测试产物" }).locator(".way-head").innerText(), /12\.0 GB/, "counted apart");
    await sheet(page).locator(".danger").click();
    await page.locator(".finished").waitFor();
    await page.locator(".skips").getByText("有程序还在用这个旧版本。等它结束后，再重新扫描").waitFor();
    assert.equal(server.state.run.items.filter((i) => i.id.startsWith("spare-") && !i.error).length, 7);
    await page.locator(".finished").getByRole("button", { name: "完成" }).click();
    assert.deepEqual(await card(page, "own").locator(".items .group-head .name").allInnerTexts(), ["Codex", "Cursor"]);
  } finally { await done(); }
});

test("only versions, or only caches, are spoken of as what they are", async () => {
  for (const [kind, said, not] of [["agent-version", "正在用的和前一个版本会留着。", /缓存以后/], ["agent-cache", "缓存以后会重新下载或生成。", /前一个版本/]]) {
    const { page, done } = await visit({ items: spares().filter((i) => i.kind === kind && !i.protected) });
    try {
      await card(page, "own").locator(".group-row input").first().check();
      await clean(page).click();
      await sheet(page).getByText(`直接删除，不能撤销。${said}`).waitFor();
      assert.doesNotMatch(await sheet(page).innerText(), not);
    } finally { await done(); }
  }
});

test("a program that only holds one open can be stopped, like for any other folder", async () => {
  const id = "spare-claudecode-2.1.9";
  const { page, done } = await visit({ items: all(), held: { [id]: { holders: [{ pid: 9, started: "1", since: new Date().toISOString(), name: "claude", canStop: true }] } } });
  try {
    await unfold(page, card(page, "used").locator(".group-head"));
    assert.match(await card(page, "used").locator(".item").innerText(), /^Claude Code · 旧版本 2\.1\.9/);
    await open(page, CLAUDE);
    assert.equal(await row(page, "claudecode-2.1.9").count(), 0, "in one place only");
  } finally { await done(); }
});

test("versions and folders AJK has never heard of are shown as they are, and stay text", async () => {
  const nasty = `<img src=x onerror="window.hacked=1">`, [version, , cache] = spares();
  const { page, done } = await visit({ items: [...fixture(), { ...version, version: nasty }, { ...cache, path: `/Users/sam/${nasty}`, notice: nasty, agent: nasty }, { ...version, id: "spare-bare", version: undefined }, { ...cache, id: "spare-odd", protected: nasty }] });
  try {
    const box = await open(page, nasty, CLAUDE);
    assert.equal(await box.getByText(`旧版本 ${nasty}`, { exact: true }).count(), 1);
    assert.equal(await row(page, "bare").locator(".name").innerText(), "2.1.9");
    await box.locator(".why", { hasText: nasty }).waitFor();
    await page.getByRole("checkbox", { name: "选择 Agent 的旧版本和缓存 的全部项" }).check();
    await clean(page).click();
    await sheet(page).getByText(`Claude Code · 旧版本 ${nasty}`, { exact: true }).waitFor();
    assert.equal(await page.locator("main img, dialog img").count(), 0);
    assert.equal(await page.evaluate(() => window.hacked), undefined);
  } finally { await done(); }
});

test("without any of them the page is as it was", async () => {
  const { page, done } = await visit();
  try {
    await card(page, "caches").waitFor();
    assert.equal(await card(page, "own").count(), 0);
    assert.doesNotMatch(await page.locator("main").innerText(), /旧版本/);
  } finally { await done(); }
});

test("the menu bar panel gives them a line of their own", async () => {
  for (const [lang, own, tools] of [["zh", "Agent 的旧版本和缓存", "开发工具缓存"], ["en", "Old agent versions and caches", "Developer tool caches"]]) {
    const { page, done } = await visit({ items: all().filter((i) => ["tool-cache", "agent-version", "agent-cache"].includes(i.kind)), shell: "app", lang }, { path: "?mode=panel", viewport: { width: 360, height: 560 } });
    try { assert.deepEqual(await page.locator(".panel .setting .name").allInnerTexts(), [tools, own]); assert.equal(await page.locator(".panel .bar .part").count(), 2); } finally { await done(); }
  }
});

test("old versions and caches read well in both languages and themes, at every width", async () => {
  const deep = "/Users/sam/" + "a-rather-long-folder-name/".repeat(4).slice(0, -1), size = { "spare-claudecode-2.1.9": { bytes: 0, status: "unknown" }, "spare-claudecode-Cache": { bytes: 380e6, status: "partial" } };
  const items = [...fixture(), ...spares(undefined, deep).map((i) => ({ ...i, size: size[i.id] || i.size }))];
  await everywhere({ items }, (page) => open(page, CLAUDE, "Codex", "Cursor", "OpenCode"), async (page, box, lang) => {
    assert.equal(await row(page, "claudecode-2.1.9").locator(".num").innerText(), lang === "zh" ? "大小未知" : "size unknown");
    assert.equal(await row(page, "claudecode-Cache").locator(".num").innerText(), lang === "zh" ? "380 MB\n大小未测完" : "380 MB\nsize incomplete");
    assert.equal(await line(page, CLAUDE).locator(".num").innerText(), lang === "zh" ? "至少 672 MB" : "at least 672 MB");
    assert.doesNotMatch(await box.innerText(), /(^|[^\d.])0 ?B/);
    for (const name of await box.locator(".name").all()) assert.equal(await name.evaluate((e) => e.scrollWidth > e.clientWidth + 1), false, `${await name.innerText()} is there in full`);
  });
  await everywhere({ items: items.map((i) => (i.id.startsWith("spare-") ? { ...i, defaultSelected: true } : i)) }, async (page, lang) => { await dock(page).getByRole("button", { name: lang === "zh" ? "清理…" : "Clean up…" }).click(); await sheet(page).locator(".danger").waitFor(); return sheet(page); });
});
