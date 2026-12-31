// Caches of npx, uv and Homebrew. How much uv frees is only known once it is
// done, and Homebrew is only shown: a plain 0 stands for neither.
import test from "node:test";
import assert from "node:assert/strict";
import { card, dock, everywhere, press, sheet, still, unfold, visit } from "./browser.mjs";
import { sample } from "./usage.mjs";
import { caches, fixture } from "./mock.mjs";

const all = () => [...fixture(), ...caches()], NONE = /(^|[^\d.])0 ?B/, UV = "cache-uv";
const none = (page) => dock(page).getByRole("button", { name: "全不选" }).click();
const pick = async (page, name = "选择 uv") => { if (!(await card(page, "caches").locator(".item").count())) await card(page, "caches").locator(".group-head").click(); await page.getByRole("checkbox", { name, exact: true }).check(); };
const row = (page, name) => card(page, "caches").locator(".item", { has: page.getByText(name, { exact: true }) });

test("each new cache has a name, what it takes, and a word about cleaning it", async () => {
  const { page, done } = await visit({ items: all() });
  try {
    const box = card(page, "caches");
    await unfold(page, box.locator(".group-head"));
    assert.match(await box.locator(".group-head").innerText(), /5 项[^]*15\.5 GB/, "as much as its rows");
    assert.match(await row(page, "npx 副本").innerText(), /运行过的 MCP 服务和命令留下的，清掉后下次运行会重新下载[^]*420 MB/);
    assert.match(await row(page, "uv").innerText(), /能腾出多少要清完才知道[^]*3\.2 GB/);
    assert.match(await row(page, "Homebrew").innerText(), /只显示占用。[^]*还会删掉旧版软件[^]*1\.1 GB/);
    assert.equal(await box.getByText(/与别处共用/).count(), 0, "a 0 is no estimate here");
    assert.match(await page.locator(".legend").innerText(), /工具缓存\s*11\.2 GB/, "neither uv nor Homebrew counts as cleanable");
    assert.equal(await row(page, "uv").getByRole("checkbox").isChecked(), false, "never picked for the user");
  } finally { await done(); }
});

test("Homebrew is only shown: nothing to tick, and picking them all leaves it out", async () => {
  const { page, server, done } = await visit({ items: all() });
  try {
    await card(page, "caches").locator(".group-head").click();
    const brew = row(page, "Homebrew");
    assert.equal(await brew.getByRole("checkbox").count(), 0);
    assert.deepEqual(await brew.getByRole("button").evaluateAll((all) => all.map((b) => b.title)), ["在文件夹中显示"]);
    await brew.click();
    await none(page);
    await page.getByRole("checkbox", { name: "选择 开发工具缓存 的全部项" }).check();
    assert.match(await card(page, "caches").locator(".picked").innerText(), /4\/4/);
    await dock(page).getByRole("button", { name: "清理…" }).click();
    await sheet(page).locator(".danger").waitFor();
    assert.equal(server.calls[0].body.ids.includes("cache-brew"), false);
    assert.equal(server.calls[0].body.ids.length, 4);
  } finally { await done(); }
  const only = await visit({ items: caches().filter((i) => i.tool === "brew") });
  try {
    await only.page.getByText("1 项 · 所有项目共用，只显示占用").waitFor();
    assert.equal(await only.page.locator("input[type=checkbox]").count(), 0);
    assert.equal(await only.page.locator(".dock").isVisible(), false);
  } finally { await only.done(); }
});

test("with only uv picked nothing says that 0 bytes go, from the first tick to the end", async () => {
  const { page, server, done } = await visit({ items: all(), freed: { [UV]: 640e6 }, stepMs: 700, planMs: 300 });
  try {
    const top = page.locator(".summary");
    await none(page);
    await pick(page); // at once, while the number is still counting down
    await still(page);
    assert.match(await dock(page).innerText(), /已选 1 项\s*能腾出多少，清完才知道/);
    assert.match(await top.innerText(), /已选中\s*能腾出多少，清完才知道\s*已选 1 项/);
    assert.doesNotMatch(await dock(page).innerText() + await top.innerText(), NONE);
    await press(page, dock(page).getByRole("button", { name: "清理…" }));
    await sheet(page).getByText("清理 1 项？", { exact: true }).waitFor();
    assert.match(await sheet(page).innerText(), /清理工具缓存\s*清完才知道[^]*只清掉没在用的部分，能腾出多少，清完才知道。[^]*~\/\.cache\/uv\s*共占用 3\.2 GB/);
    assert.doesNotMatch(await sheet(page).innerText(), NONE);
    assert.equal(await sheet(page).locator(".danger").innerText(), "清理 1 项");
    assert.equal(await page.evaluate(() => document.activeElement.textContent), "取消");
    assert.deepEqual(server.calls[0].body.ids, [UV]);
    await still(page);
    await page.waitForTimeout(400); // the button takes no click before that
    await press(page, sheet(page).locator(".danger"));
    await page.locator(".working").waitFor();
    assert.match(await top.innerText(), /正在清理\s*能腾出多少，清完才知道/);
    await page.locator(".finished").waitFor();
    assert.match(await top.innerText(), /已腾出约\s*640\s*MB\s*清理了 1 项/);
  } finally { await done(); }
});

test("together with others uv is named apart from what they free", async () => {
  const { page, done } = await visit({ items: all(), freed: { [UV]: 640e6 }, stepMs: 20 });
  try {
    await pick(page);
    await still(page);
    assert.match(await dock(page).innerText(), /已选 9 项\s*12\.0 GB\s*uv 另算，清完才知道/);
    assert.match(await page.locator(".summary").innerText(), /12\.0\s*GB\s*已选 9 项，uv 能腾出多少要清完才知道/);
    await pick(page, "选择 Go 模块");
    await dock(page).getByRole("button", { name: "清理…" }).click();
    await sheet(page).getByText("清理 10 项，腾出约 13.4 GB，uv 另算？", { exact: true }).waitFor();
    assert.match(await sheet(page).innerText(), /清空工具缓存\s*1\.4 GB，uv 另算[^]*uv 只清掉没在用的部分/);
    assert.doesNotMatch(await sheet(page).innerText(), NONE);
    await sheet(page).getByRole("button", { name: "清理 10 项", exact: true }).click();
    await page.locator(".finished").waitFor();
    await page.locator(".finished").getByText("其中 uv 腾出 640 MB").waitFor();
    assert.match(await page.locator(".figure").first().innerText(), /14\.1\s*GB/, "what it really freed is part of the sum now");
  } finally { await done(); }
});

test("unticking uv brings the number back", async () => {
  const { page, done } = await visit({ items: all() });
  try {
    await none(page);
    await pick(page);
    await page.locator(".figure.words").waitFor();
    const at = () => page.locator(".space").evaluate((e) => e.offsetTop), before = await at();
    await pick(page, "选择 Go 模块");
    await still(page);
    assert.match(await page.locator(".figure").first().innerText(), /^1\.4\s*GB$/);
    assert.equal(await at(), before, "the page below does not move");
    await page.getByRole("checkbox", { name: "选择 uv", exact: true }).uncheck();
    assert.equal(await dock(page).locator(".dock-more").isVisible(), false);
  } finally { await done(); }
});

test("when uv had nothing to clear, or was left alone, the result says why", async () => {
  const idle = await visit({ items: caches(), freed: { [UV]: 0 }, stepMs: 20 });
  try {
    await pick(idle.page);
    await dock(idle.page).getByRole("button", { name: "清理…" }).click();
    await sheet(idle.page).locator(".danger").click();
    await idle.page.locator(".finished").getByText("uv 没有找到用不上的缓存，所以没有腾出空间").waitFor();
  } finally { await idle.done(); }
  const why = { [UV]: "uv 正在运行或占用状态未知", "cache-npx": "npx 副本正在使用或占用状态未知" };
  for (const [lang, clean, uv, npx] of [["zh", "清理…", /uv 正在运行，或者看不出它有没有在运行。等它结束后再清理/, /有程序正在用这些副本，比如还开着的 MCP 服务/], ["en", "Clean up…", /uv is running, or AJK could not tell whether it is/, /Something is using these copies, such as an MCP server/]]) {
    const { page, done } = await visit({ items: caches(), why, lang, stepMs: 20 });
    try {
      await card(page, "caches").locator(".group-row input").check();
      await dock(page).getByRole("button", { name: clean }).click();
      await sheet(page).locator(".danger").click();
      const said = page.locator(".skips");
      await said.waitFor();
      assert.match(await said.innerText(), uv);
      assert.match(await said.innerText(), npx);
      assert.equal(await page.locator(".failures").count(), 0, "it is no failure");
      if (lang === "en") assert.doesNotMatch(await page.locator(".summary").innerText(), /[一-鿿]/);
    } finally { await done(); }
  }
});

test("a cache that cannot be cleaned stays in sight, with the reason and its real size", async () => {
  const items = caches(undefined, true), uv = items.find((i) => i.tool === "uv");
  const { page, done } = await visit({ items: items.map((i) => (i === uv ? { ...i, protected: "找不到所属工具" } : i)) });
  try {
    await unfold(page, card(page, "caches").locator(".group-head"));
    const npx = row(page, "npx 副本");
    await npx.getByText("没有找到 npm，或者它的版本不能单独清理这些副本").waitFor();
    assert.equal(await npx.getByRole("checkbox").count(), 0);
    await unfold(page, card(page, "held").locator(".group-head"));
    assert.match(await card(page, "held").locator(".item").innerText(), /^uv\s*工具缓存[^]*没有找到这个工具，没法用它自己的命令清理\s*3\.2 GB$/);
  } finally { await done(); }
  const busy = await visit({ items: caches(), held: { [UV]: { holders: [{ pid: 9, started: "1", since: new Date().toISOString(), name: "python", canStop: true }] } } });
  try {
    await busy.page.getByText("1 项。停掉占用它的程序就能清理").waitFor();
    await unfold(busy.page, card(busy.page, "used").locator(".group-head"));
    assert.match(await card(busy.page, "used").locator(".item").innerText(), /3\.2 GB/);
    await busy.page.getByRole("button", { name: "停止占用…" }).click();
    await sheet(busy.page).getByText("~/.cache/uv · 3.2 GB").waitFor();
    await sheet(busy.page).getByRole("button", { name: "停止", exact: true }).click({ delay: 450 });
    await busy.page.locator(".toast", { hasText: /^已选中，可以清理了$/ }).waitFor();
  } finally { await busy.done(); }
});

test("the result tells npm, npx and uv apart, also when the page is opened anew", async () => {
  const npm = { ...caches()[0], id: "cache-npm", tool: "npm", path: "/Users/sam/.npm" };
  const options = { items: [npm, ...caches()], freed: { [UV]: 640e6 }, why: { "cache-npx": "npx 副本正在使用或占用状态未知", "cache-npm": "npx 副本正在使用或占用状态未知" }, stepMs: 20 };
  for (const named of [true, false]) {
    const { page, server, done } = await visit({ ...options, named });
    try {
      await card(page, "caches").locator(".group-row input").check();
      await dock(page).getByRole("button", { name: "清理…" }).click();
      await sheet(page).locator(".danger").click();
      const uv = page.locator(".finished").getByText(/^uv /), rows = page.locator(".skips .path");
      await rows.first().waitFor();
      assert.deepEqual((await rows.allInnerTexts()).sort(), ["npm · ~/.npm", "npx 副本 · ~/.npm/_npx"], "without the field the list still knows");
      assert.equal(server.state.run.items.some((i) => "tool" in i), named);
      server.state.run.items.find((i) => i.id === UV).bytes = 0;
      server.state.result.items = [];
      await page.reload();
      await rows.first().waitFor();
      assert.deepEqual((await rows.allInnerTexts()).sort(), named ? ["npm · ~/.npm", "npx 副本 · ~/.npm/_npx"] : ["~/.npm", "~/.npm/_npx"]);
      assert.equal(await uv.count(), named ? 1 : 0, "nobody can say any more which one was uv");
    } finally { await done(); }
  }
});

test("without npm both of its caches stay in one place, each with its reason", async () => {
  const [npx] = caches(undefined, true), npm = { ...npx, id: "cache-npm", tool: "npm", path: "/Users/sam/.npm", protected: "找不到所属工具" };
  for (const [lang, copies, why, whyCopies] of [["zh", "npx 副本", "没有找到这个工具，没法用它自己的命令清理", "没有找到 npm，或者它的版本不能单独清理这些副本"], ["en", "npx copies", "This tool was not found, so its own command cannot be used", "npm was not found, or this version of it cannot clear these copies on their own"]]) {
    const { page, done } = await visit({ items: [...fixture(), npm, npx], lang });
    try {
      await unfold(page, card(page, "caches").locator(".group-head"));
      await row(page, "npm").getByText(why, { exact: true }).waitFor();
      await row(page, copies).getByText(whyCopies, { exact: true }).waitFor();
      for (const name of ["npm", copies]) {
        assert.equal(await row(page, name).getByRole("checkbox").count(), 0);
        if (lang === "en") assert.doesNotMatch(await row(page, name).innerText(), /[一-鿿]/);
      }
      await card(page, "held").locator(".group-head").click();
      assert.equal(await card(page, "held").getByText(/npm|npx/).count(), 0);
    } finally { await done(); }
  }
});

test("the menu bar panel gives a cache its size too", async () => {
  const { page, done } = await visit({ items: caches().filter((i) => i.tool === "uv"), shell: "app" }, { path: "?mode=panel", viewport: { width: 360, height: 560 } });
  try { assert.match(await page.locator(".panel .setting").innerText(), /开发工具缓存\s*3\.2 GB/); } finally { await done(); }
});

test("caches read well in both languages and themes, down to a very narrow window", async () => {
  const items = [...fixture(), ...caches(undefined, true)], size = { "cache-brew": { bytes: 0, status: "unknown", freeable: 0 }, "cache-npx": { bytes: 420e6, status: "partial" } };
  await everywhere({ items: items.map((i) => ({ ...i, size: size[i.id] || i.size })) }, async (page) => {
    await card(page, "caches").locator(".group-head").click();
    return card(page, "caches");
  }, async (page, box, lang) => {
    const said = lang === "zh" ? ["大小未知", "大小未测完"] : ["size unknown", "size incomplete"];
    assert.equal(await row(page, "Homebrew").locator(".num").innerText(), said[0]);
    assert.equal(await row(page, lang === "zh" ? "npx 副本" : "npx copies").locator(".num").innerText(), "420 MB\n" + said[1]);
    assert.doesNotMatch(await box.innerText(), NONE);
  });
});

test("the confirmation for uv fits a very narrow window, alone and with others", async () => {
  for (const alone of [true, false]) await everywhere({ items: all() }, async (page, lang) => {
    if (alone) await dock(page).getByRole("button", { name: lang === "zh" ? "全不选" : "Clear" }).click();
    await pick(page, lang === "zh" ? "选择 uv" : "Select uv");
    await dock(page).getByRole("button", { name: lang === "zh" ? "清理…" : "Clean up…" }).click();
    await sheet(page).locator(".danger").waitFor();
    return sheet(page);
  }, async (page, box) => assert.doesNotMatch(await box.innerText(), NONE));
});

test("macOS cache defaults survive reset and respect an opt-out across scans", async () => {
  for (const lang of ["zh", "en"]) {
    const items = [{ ...caches()[0], defaultSelected: true }];
    const usage = sample("empty");
    usage.state.result.items = items;
    usage.state.result.usage.projectSearch = true;
    const { page, done } = await visit({ usage, lang, platform: "darwin", scanMs: 300 });
    try {
      await still(page);
      const lead = page.locator(".lead");
      assert.match(await lead.innerText(), /420\s*MB/);
      assert.doesNotMatch(await lead.innerText(), /7 天|7 days|Nothing selected|没有默认/);
      const box = card(page, "caches").getByRole("checkbox").first();
      assert.ok(await box.isChecked());
      await box.uncheck();
      if (lang === "zh") {
        await page.getByRole("button", { name: "重新扫描" }).click();
        await page.getByText(/正在后台更新/).waitFor();
        await page.getByText(/正在后台更新/).waitFor({ state: "hidden" });
        assert.ok(!(await box.isChecked()));
      }
      const reset = dock(page).getByRole("button", { name: lang === "zh" ? "恢复默认" : "Reset" });
      await reset.click();
      assert.ok(await box.isChecked());
      await dock(page).getByRole("button", { name: lang === "zh" ? "全不选" : "Clear", exact: true }).click();
      assert.ok(!(await box.isChecked()));
      await reset.click();
      await dock(page).getByRole("button", { name: lang === "zh" ? "清理…" : "Clean up…" }).click();
      await sheet(page).locator(".danger").waitFor();
      assert.match(await sheet(page).innerText(), /重新下载|download/i);
    } finally { await done(); }
  }
});

test("a default uv selection has no up-front estimate", async () => {
  for (const lang of ["zh", "en"]) {
    const usage = sample("empty");
    usage.state.result.items = [{ ...caches()[1], defaultSelected: true }];
    usage.state.result.usage.projectSearch = true;
    const { page, done } = await visit({ usage, lang });
    try {
      await still(page);
      const text = await page.locator(".lead").innerText();
      assert.match(text, /清完才知道|once it is done/);
      assert.match(await page.locator(".facts").innerText(), /3\.2 GB/);
      assert.doesNotMatch(text, /3\.2|7 天|7 days|没有默认|Nothing selected/);
    } finally { await done(); }
  }
});
