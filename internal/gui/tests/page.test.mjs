import test from "node:test";
import assert from "node:assert/strict";
import { browser, dock, endpoint, engine, narrow, sheet, still, visit, watchCopies, widen } from "./browser.mjs";
import { branches, fixture, holding, interrupted, richer, settled, sourced, trend } from "./mock.mjs";
import { few } from "./temps.mjs";

test("opening the app scans once, and scanning deletes nothing", async () => {
  const { page, server, done } = await visit({ scanned: false, scanMs: 300 });
  await page.getByText("可以放心清理").waitFor();
  assert.deepEqual(server.calls.map((c) => c.name), ["scan"]);
  await done();
});

test("a slow answer to the first scan does not start, or complain about, a second one", async () => {
  const { page, server, done } = await visit({ scanned: false, scanMs: 5000, lagMs: 900 });
  await page.evaluate(() => { location.hash = "settings"; });
  await page.waitForTimeout(150);
  await page.evaluate(() => { location.hash = "clean"; });
  await page.waitForTimeout(1500);
  assert.deepEqual(server.calls.map((c) => c.name), ["scan"]);
  assert.equal(await page.locator(".toast").count(), 0);
  await done();
});

test("the first scan fills the page with projects before their sizes are known", async () => {
  const { page, server, done } = await visit({ scanned: false, scanMs: 2400, untilTold: true, late: { items: few() } });
  await page.locator(".board .group", { hasText: "ledger-engine" }).waitFor();
  assert.equal(await page.locator(".board input").count(), 0, "nothing can be ticked yet");
  assert.equal(await page.locator(".dock").isVisible(), false);
  await page.locator(".board .measured", { hasText: "ledger-engine" }).waitFor();
  const top = await page.locator(".board .group .name").first().textContent();
  assert.equal(top, "ledger-engine", "the largest one known so far is first");
  // Found and measured in one go. The page may be drawn again at any moment, and
  // a mark that has just been replaced lies nowhere.
  const lie = (list) => page.evaluate((list) => { const mark = document.querySelector(".summary .face"); return { side: mark.offsetLeft + mark.offsetWidth, top: document.querySelector(list).getBoundingClientRect().top }; }, list);
  const before = await lie(".board");
  assert.ok(before.side > 0);
  assert.equal(server.state.scan.status, "running", "all of this was seen before the end");
  server.finish();
  await page.locator(".dock-in").waitFor();
  const after = await lie('.card[data-row="junk"]');
  assert.equal(after.side, before.side, "the mark stays where it is");
  assert.ok(Math.abs(before.top - after.top) < 2, `the list moved from ${before.top} to ${after.top}`);
  assert.match(await dock(page).textContent(), /已选 8 项12\.0 GB/);
  await done();
});

test("pieces fly only for what was really cleaned, and the list shrinks with them", async () => {
  const { page, done } = await visit({ stepMs: 400, fail: ["id-4"] });
  await page.evaluate(() => {
    window.pieces = 0;
    // Crumbs only say that it is still at it, see crumbs.test.mjs.
    new MutationObserver((all) => { for (const m of all) window.pieces += [...m.addedNodes].filter((e) => !e.matches(".crumb")).length; }).observe(document.querySelector(".pour"), { childList: true });
  });
  await dock(page).getByRole("button", { name: "清理…" }).click();
  await sheet(page).locator(".danger").click();
  await page.locator(".group", { hasText: "storefront" }).getByText(/^[0-6] 项/).waitFor();
  await page.getByText("清理了 7 项").waitFor();
  assert.equal(await page.evaluate(() => window.pieces), 7, "one for each item cleaned, none for the one that failed");
  await page.locator(".group-head", { hasText: "ledger-engine" }).waitFor();
  assert.equal(await page.locator(".face.happy").count(), 1);
  await page.waitForTimeout(900);
  assert.equal(await page.locator(".pour > *").count(), 0, "nothing is left behind");
  await done();
});

test("with reduced motion nothing flies, and the numbers are the same", async () => {
  const { page, done } = await visit({ stepMs: 200 }, { reducedMotion: "reduce" });
  await dock(page).getByRole("button", { name: "清理…" }).click();
  await sheet(page).locator(".danger").click();
  await page.locator(".summary.working").waitFor();
  await page.waitForTimeout(500);
  assert.equal(await page.locator(".pour > *").count(), 0);
  await page.getByText("清理了 8 项").waitFor();
  assert.match(await page.locator(".figure").first().textContent(), /12\.0GB/);
  await done();
});

test("a backend without live data still shows a working scan", async () => {
  const { page, server, done } = await visit({ scanned: false, scanMs: 60000, silent: true });
  server.state.scan.found = 7;
  await page.getByText("已找到 7 项").waitFor();
  await done();
});

test("cleaning needs a fresh check, then a confirmation of that exact plan", async () => {
  const { page, server, done } = await visit();
  await dock(page).getByRole("button", { name: "清理…" }).click();
  await sheet(page).getByText("清理 8 项，腾出约 12.0 GB？").waitFor();
  assert.deepEqual(server.calls.map((c) => c.name), ["plan"]);
  assert.equal(server.calls[0].body.ids.length, 8);
  assert.equal(await page.evaluate(() => document.activeElement.textContent), "取消", "Return must not start a deletion");
  await sheet(page).getByRole("button", { name: "清理 12.0 GB" }).click();
  await page.getByText("清理了 8 项").waitFor();
  assert.deepEqual(server.calls.map((c) => c.name), ["plan", "clean"]);
  await done();
});

test("with nothing picked the bar shows no amount, not even while numbers move", async () => {
  const { page, done } = await visit();
  await dock(page).getByText(/^已选/).waitFor();
  await still(page);
  const words = await dock(page).evaluate((e) => {
    [...e.querySelectorAll("button")].find((b) => b.textContent === "全不选").click();
    return [...e.querySelectorAll(".dock-label, .num")].map((n) => n.textContent);
  });
  assert.deepEqual(words, ["没有选中任何项", ""]);
  await done();
});

test("Escape and Cancel leave everything alone", async () => {
  const { page, server, done } = await visit();
  await dock(page).getByRole("button", { name: "清理…" }).click();
  await sheet(page).getByRole("button", { name: "清理 12.0 GB" }).waitFor();
  await page.keyboard.press("Escape");
  await sheet(page).waitFor({ state: "detached" });
  await dock(page).getByRole("button", { name: "清理…" }).click();
  await sheet(page).getByRole("button", { name: "取消" }).click();
  await sheet(page).waitFor({ state: "detached" });
  assert.equal(server.calls.some((c) => c.name === "clean"), false);
  await done();
});

test("closing the sheet while it is still checking never opens a plan later", async () => {
  const { page, server, done } = await visit({ planMs: 400 });
  await dock(page).getByRole("button", { name: "清理…" }).click();
  await page.keyboard.press("Escape");
  await page.waitForTimeout(600);
  assert.equal(await sheet(page).count(), 0);
  assert.deepEqual(server.calls.map((c) => c.name), ["plan"]);
  await done();
});

test("a worktree takes its contents with it and is explained before removal", async () => {
  const { page, server, done } = await visit();
  await page.locator(".group-head", { hasText: "storefront" }).click();
  const tree = page.locator(".item", { hasText: "fix/cart-rounding" });
  assert.equal(await tree.getByRole("checkbox").isChecked(), false);
  await tree.getByRole("checkbox").check();
  const inside = page.locator(".item", { hasText: "随工作区一起删除" });
  assert.equal(await inside.getByRole("checkbox").isDisabled(), true);
  await still(page);
  assert.match(await dock(page).textContent(), /已选 8 项12\.2 GB/);
  await dock(page).getByRole("button", { name: "清理…" }).click();
  await sheet(page).getByText("Agent 会话可能无法继续").waitFor();
  assert.equal(server.calls[0].body.ids.length, 8, "the contents are not sent on their own");
  await done();
});

test("sessions and logs are shown for their size, with nothing to tick", async () => {
  const { page, done } = await visit();
  try {
    const card = page.locator(".group", { hasText: "Agent 的会话和日志" });
    await card.getByText("共 222 MB。以后可能还要用，AJK 只显示占用，不清理").waitFor();
    await card.locator(".group-head").click();
    await card.locator(".item", { hasText: "Codex" }).filter({ hasText: "3 个文件" }).waitFor();
    assert.equal(await card.getByRole("checkbox").count(), 0);
    assert.equal(await page.locator(".legend").getByText(/会话/).count(), 0, "not part of what can be cleaned");
  } finally { await done(); }
});

test("shared tool caches stand apart, are never picked for you, and say what they cost", async () => {
  const { page, server, done } = await visit();
  const card = page.locator(".card", { hasText: "开发工具缓存" });
  assert.equal(await card.getByRole("checkbox").first().isChecked(), false);
  assert.equal(await page.locator(".card").first().getByText("开发工具缓存").count(), 0);
  await card.locator(".group-head").click();
  await card.getByText("清掉后，离线时可能无法构建").waitFor();
  await card.getByRole("checkbox", { name: "选择 Go 构建缓存" }).check();
  await dock(page).getByRole("button", { name: "清理…" }).click();
  await sheet(page).getByText("由 npm、Go 等工具自己的命令清理").waitFor();
  assert.equal(server.calls[0].body.ids.length, 9);
  await done();
});

test("a scan that waits for the system says so, in the app only", async () => {
  for (const [shell, count] of [["app", 1], ["web", 0]]) {
    const { page, server, done } = await visit({ scanned: false, scanMs: 60000, silent: true, shell });
    server.state.scan.startedAt = new Date(Date.now() - 5000).toISOString();
    await page.waitForTimeout(900);
    assert.equal(await page.getByText("macOS 可能正在询问").count(), count, shell);
    await done();
  }
});

test("a scan that stops moving says why, even after it has begun", async () => {
  const { page, server, done } = await visit({ scanned: false, scanMs: 60000, silent: true, shell: "app" });
  server.state.scan.current = "/Users/sam/Downloads";
  await page.getByText("~/Downloads").waitFor();
  assert.equal(await page.getByText("macOS 可能正在询问").count(), 0);
  await page.getByText("macOS 可能正在询问").waitFor({ timeout: 7000 });
  await done();
});

test("reading the agents' records has its own words and leaves the bar alone", async () => {
  const { page, server, done } = await visit({ scanned: false, scanMs: 60000, silent: true, shell: "app" });
  Object.assign(server.state.scan, { phase: "records", done: 120, total: 480, startedAt: new Date(Date.now() - 5000).toISOString() });
  await page.getByText("正在读取 Agent 的记录，120 / 480").waitFor();
  assert.equal(await page.getByRole("progressbar").getAttribute("aria-valuenow"), "0");
  assert.equal(await page.getByText("macOS 可能正在询问").count(), 0);
  await done();
});

test("protected items show why and have nothing to tick", async () => {
  const { page, done } = await visit();
  await page.getByRole("button", { name: /受保护，不会清理/ }).click();
  await page.getByText("密钥或环境文件").waitFor();
  assert.equal(await page.locator(".item.still input").count(), 0);
  await done();
});

test("a failed item is named, with its reason, and stays in the list", async () => {
  const { page, done } = await visit({ fail: ["id-7"] });
  await dock(page).getByRole("button", { name: "清理…" }).click();
  await sheet(page).locator(".danger").click();
  await page.locator(".failures", { hasText: "正被占用" }).waitFor();
  await page.locator(".group-head", { hasText: "forecast" }).waitFor();
  await done();
});

test("a hand-made choice survives a new scan", async () => {
  const { page, done } = await visit({ scanMs: 200 });
  await page.getByRole("checkbox", { name: "选择 ledger-engine 的全部项" }).uncheck();
  await still(page);
  assert.match(await dock(page).textContent(), /5\.7 GB/);
  await page.getByRole("button", { name: "重新扫描" }).click();
  await page.getByText(/正在后台更新/).waitFor();
  await page.getByText(/正在后台更新/).waitFor({ state: "hidden" });
  await still(page);
  assert.match(await dock(page).textContent(), /5\.7 GB/);
  await done();
});

test("a hostile file name is shown as text", async () => {
  const items = fixture();
  items[0].path = `/Users/sam/code/storefront/<img src=x onerror="window.hacked=1">/node_modules`;
  items[0].project.name = `<b id="bold">storefront</b>`;
  const { page, done } = await visit({ items });
  await page.locator(".group-head", { hasText: "storefront" }).first().click();
  assert.equal(await page.locator("#bold").count(), 0);
  assert.equal(await page.evaluate(() => window.hacked), undefined);
  await done();
});

test("typing in search keeps the caret, and clearing brings everything back", async () => {
  const { page, done } = await visit();
  await page.keyboard.press("/");
  await page.keyboard.type("forecast", { delay: 15 });
  await still(page);
  assert.equal(await page.locator(".group").count(), 1);
  assert.equal(await page.locator("#search").inputValue(), "forecast");
  await page.keyboard.type(" nothing");
  await page.getByRole("button", { name: "清除筛选" }).click();
  assert.equal(await page.locator(".group").count() > 3, true);
  await done();
});

test("undo is offered only where something can come back", async () => {
  const { page, server, done } = await visit({}, { path: "#history" });
  assert.equal(await page.getByRole("button", { name: "撤销" }).count(), 1);
  await page.getByRole("button", { name: "撤销" }).click();
  await page.getByText("已放回原处").waitFor();
  assert.deepEqual(server.calls.filter((c) => c.name !== "history/detail"), [{ name: "undo", body: { runId: "R2" } }], "besides that it only reads");
  await done();
});

test("language and theme change at once", async () => {
  const { page, done } = await visit({}, { path: "#settings" });
  await page.getByRole("radio", { name: "深色" }).click();
  await page.waitForFunction(() => getComputedStyle(document.body).backgroundColor === "rgb(22, 26, 25)");
  await page.getByRole("radio", { name: "English" }).click();
  await page.getByText("Folders to scan").waitFor();
  assert.equal(await page.evaluate(() => document.documentElement.lang), "en");
  await done();
});

test("nothing spills sideways in a narrow window, in either language", async () => {
  for (const lang of ["zh", "en"]) for (const path of ["", "#history", "#settings"]) {
    const preview = { runAfter: new Date().toISOString(), bytes: 3.4e9, items: [{ id: "a", path: "/a", kind: "build", bytes: 3.4e9 }] };
    const { page, done } = await visit({ lang, items: richer(), twigs: branches(), autoClean: { enabled: true, preview } }, { path, viewport: { width: 420, height: 700 } });
    for (const [width, by] of [[420, 0], [420, 0.15], [320, 0], [320, 0.15], [640, 0.15]]) {
      await widen(page, by);
      await page.setViewportSize({ width, height: 700 });
      const [wide, room] = await page.evaluate(() => [Math.max(...[...document.querySelectorAll("main *")].map((e) => e.getBoundingClientRect().right)), innerWidth]);
      assert.ok(wide <= room + 1, `${lang} ${path} ${width}${by ? " wide" : ""}: ${wide} > ${room}`);
      assert.deepEqual(await page.locator(".setting:has(.seg) .name").evaluateAll((all) => all.filter((e) => e.scrollWidth > e.clientWidth + 1).map((e) => e.textContent)), [], `${lang} ${width}: cut short`);
    }
    await done();
  }
});

test("a lost connection is said, and the page recovers by itself", async () => {
  const { page, done } = await visit();
  await page.route("**/api/**", (route) => route.abort());
  await page.getByText("连不上 AJK").waitFor({ timeout: 8000 });
  await page.unroute("**/api/**");
  await page.getByText("连不上 AJK").waitFor({ state: "hidden", timeout: 8000 });
  await done();
});

test("the last results can be cleaned at once, and the scan carries on afterwards", async () => {
  const { page, server, done } = await visit({ stale: true, scanMs: 6000, planMs: 1200 });
  const names = () => server.calls.map((c) => c.name);
  try {
    await page.getByText(/正在后台更新/).waitFor({ timeout: 3000 });
    const button = dock(page).getByRole("button", { name: "清理…" });
    assert.equal(await button.isEnabled(), true, "nobody waits for the scan");
    await button.click();
    await sheet(page).getByText(/^[1-8] \/ 8$/).waitFor({ timeout: 3000 });
    assert.equal(server.state.scan.status, "idle", "the scan makes way");
    await sheet(page).locator(".danger").click();
    await page.getByText("清理了 8 项").waitFor();
    await page.waitForFunction(() => document.querySelector(".top.busy"), null, { timeout: 6000 });
    assert.deepEqual(names(), ["scan", "plan", "clean", "scan"]);
    assert.equal(await page.locator(".toast").count(), 0);
  } finally { await done(); }
});

test("choices made in the last results stay when the new ones arrive", async () => {
  const { page, done } = await visit({ stale: true, scanMs: 1500 });
  try {
    await page.getByText(/正在后台更新/).waitFor({ timeout: 3000 });
    const box = page.locator("input.box:visible").first();
    await box.click();
    const checked = await box.isChecked();
    await page.getByText(/正在后台更新/).waitFor({ state: "hidden", timeout: 6000 });
    assert.equal(await box.isChecked(), checked);
  } finally { await done(); }
});

test("closing the sheet during the check lets the scan go on", async () => {
  const { page, server, done } = await visit({ stale: true, scanMs: 900, planMs: 1500 });
  try {
    await dock(page).getByRole("button", { name: "清理…" }).click();
    await sheet(page).getByText(/^\d \/ 8$/).waitFor({ timeout: 3000 });
    await page.waitForTimeout(300);
    assert.equal(server.calls.filter((c) => c.name === "scan").length, 1, "not while the sheet is open");
    await page.keyboard.press("Escape");
    await page.getByText(/正在后台更新/).waitFor({ state: "hidden", timeout: 12000 });
    assert.equal(server.calls.some((c) => c.name === "clean"), false);
    assert.equal(await page.locator(".toast").count(), 0);
  } finally { await done(); }
});

test("what changed since the last scan is left alone, unticked, and explained", async () => {
  const { page, server, done } = await visit({ changed: { "id-1": "项目在上次扫描后有改动", "id-4": "已经不在了" } });
  try {
    // Ticked by hand, too: a change still starts it over.
    await page.locator(".group-head", { hasText: "storefront" }).click();
    const box = page.getByRole("checkbox", { name: "选择 node_modules" }).first();
    await box.uncheck();
    await box.check();
    await dock(page).getByRole("button", { name: "清理…" }).click();
    const kept = sheet(page).locator(".kept");
    await kept.getByText("重新检查后，2 项不再清理").waitFor();
    await kept.locator("li", { hasText: "storefront/node_modules" }).getByText("项目在上次扫描后有改动").waitFor();
    await kept.locator("li", { hasText: "ledger-engine/target" }).getByText("已经不在了").waitFor();
    assert.match(await sheet(page).locator("h2").textContent(), /清理 6 项，腾出约 4\.3 GB/);
    await sheet(page).getByRole("button", { name: "取消" }).click();
    await still(page);
    assert.equal(await box.isChecked(), false);
    assert.equal(await page.locator(".group-head", { hasText: "ledger-engine" }).count(), 0);
    assert.match(await dock(page).textContent(), /已选 6 项4\.3 GB/);
    // Asked for again, now that the change is known, it goes.
    await box.check();
    await dock(page).getByRole("button", { name: "清理…" }).click();
    await sheet(page).getByText("清理 7 项，腾出约 5.7 GB？").waitFor();
    assert.equal(await sheet(page).locator(".kept").count(), 0);
    assert.equal(server.calls.some((c) => c.name === "clean"), false);
  } finally { await done(); }
});

test("when all of it has changed there is nothing to confirm", async () => {
  const items = fixture().filter((i) => i.project.name === "ledger-engine");
  const { page, done } = await visit({ items, changed: { "id-4": "上次扫描后重新生成过" } });
  try {
    await dock(page).getByRole("button", { name: "清理…" }).click();
    await sheet(page).getByText("选中的项现在都不能清理").waitFor();
    await sheet(page).getByText("上次扫描后重新生成过").waitFor();
    assert.equal(await sheet(page).locator(".danger").count(), 0);
    assert.equal(await sheet(page).getByText(/重新勾上/).count(), 1);
  } finally { await done(); }
  const gone = await visit({ items, changed: { "id-4": "已经不在了" } });
  try {
    await dock(gone.page).getByRole("button", { name: "清理…" }).click();
    await sheet(gone.page).getByText("已经不在了").waitFor();
    assert.equal(await sheet(gone.page).getByText(/重新勾上/).count(), 0, "there is nothing left to tick");
  } finally { await gone.done(); }
});

test("a list replaced a moment before the click is read again by itself", async () => {
  const { page, server, done } = await visit();
  try {
    server.state.result.scanId = "newer";
    await dock(page).getByRole("button", { name: "清理…" }).click();
    await sheet(page).locator(".danger").waitFor();
    assert.deepEqual(server.calls.map((c) => c.body.scanId === "newer"), [false, true]);
  } finally { await done(); }
});

test("an estimate explains the difference from content size", async () => {
  const items = fixture();
  items[0].size.freeable = 820e6;
  const { page, done } = await visit({ items });
  try {
    await page.locator(".group-head", { hasText: "storefront" }).click();
    await page.locator(".item", { hasText: "共 1.4 GB，其余与别处共用" }).filter({ hasText: "820 MB" }).waitFor({ timeout: 4000 });
    assert.equal(await page.getByText(/与别处共用/).count(), 1, "only a real difference is worth a line");
    assert.match(await page.locator(".figure").first().innerText(), /11\.4\s*GB/, "the total uses what is really freed");
  } finally { await done(); }
});

test("a worktree stays smaller once the files inside it are gone", async () => {
  const { page, done } = await visit();
  try {
    await dock(page).getByRole("button", { name: "清理…" }).click();
    await sheet(page).getByRole("button", { name: /^清理/ }).click();
    await page.getByText("已腾出约", { exact: true }).waitFor({ timeout: 8000 });
    const group = page.locator(".group-head", { hasText: "storefront" });
    assert.match(await group.innerText(), /220 MB/);
    await group.click();
    await page.locator(".item", { hasText: "fix/cart-rounding" }).filter({ hasText: "220 MB" }).waitFor({ timeout: 4000 });
  } finally { await done(); }
});

test("a project in progress is marked, and its cost is said before cleaning", async () => {
  const { page, done } = await visit({ items: richer() });
  try {
    const notes = page.locator(".group", { hasText: "notes-app" });
    assert.match(await notes.locator(".name").first().innerText(), /还在开发/);
    assert.equal(await page.locator(".group-head", { hasText: "storefront" }).getByText("还在开发").count(), 0);
    assert.equal(await page.getByRole("checkbox", { name: "选择 notes-app 的全部项" }).isChecked(), false);
    await page.getByRole("checkbox", { name: "选择 notes-app 的全部项" }).check();
    await dock(page).getByRole("button", { name: "清理…" }).click();
    await sheet(page).getByText("notes-app。清理后，接着开发前要重新安装或构建。").waitFor();
  } finally { await done(); }
});

test("dependencies say how to get them back, or that you may not", async () => {
  const { page, done } = await visit({ items: richer() });
  try {
    await page.locator(".group-head", { hasText: "storefront" }).click();
    const row = (path) => page.locator(".item", { has: page.locator(`.path[title="${path}"]`) }), home = "/Users/sam/code/storefront";
    await row(`${home}/node_modules`).getByText("恢复用 pnpm install --frozen-lockfile").waitFor();
    await row(`${home}/packages/ui/node_modules`).getByText("恢复用 pnpm install --frozen-lockfile，在 packages/ui 里运行").waitFor();
    await page.locator(".group-head", { hasText: "forecast" }).click();
    await page.getByText("没有依赖清单，删了可能装不回一样的").waitFor();
    assert.equal(await page.getByRole("checkbox", { name: "选择 .venv" }).isChecked(), false, "never picked for the user");
    // Away from its project a row has to name the whole folder.
    await page.getByRole("radio", { name: "类型" }).click();
    await page.locator(".group-head", { hasText: "依赖" }).first().click();
    await row(`${home}/node_modules`).getByText("恢复用 pnpm install --frozen-lockfile，在 ~/code/storefront 里运行").waitFor();
  } finally { await done(); }
});

// Windows lists build output that no Git rule covers. It is not a dependency.
test("an item with its own reason shows that one, in the list and before cleaning", async () => {
  const items = richer(), bin = items.find((i) => i.path.endsWith("/forecast/__pycache__"));
  const notice = "不在 Git 仓库里，删前请确认能重新编译，也没有别的项目引用它";
  Object.assign(bin, { path: bin.path.replace("__pycache__", "bin"), restore: "none", defaultSelected: false, notice });
  const { page, done } = await visit({ items, platform: "windows" });
  try {
    await page.locator(".group-head", { hasText: "forecast" }).click();
    const row = (name) => page.locator(".item", { has: page.getByRole("checkbox", { name: `选择 ${name}`, exact: true }) });
    await row("bin").getByText(notice, { exact: true }).waitFor();
    assert.equal(await row("bin").getByText("没有依赖清单").count(), 0);
    assert.equal(await row(".venv").getByText("没有依赖清单，删了可能装不回一样的").count(), 1);
    await dock(page).getByRole("button", { name: "全不选" }).click();
    await page.getByRole("checkbox", { name: "选择 bin", exact: true }).check();
    await dock(page).getByRole("button", { name: "清理…" }).click();
    await sheet(page).getByText(`1 项：${notice}。`, { exact: true }).waitFor();
    assert.equal(await sheet(page).getByText("没有依赖清单").count(), 0);
  } finally { await done(); }
});

test("only merged branches can be picked, never by default, and they go through the same check", async () => {
  const { page, server, done } = await visit({ items: richer(), twigs: branches() });
  try {
    await page.getByText("4 个，其中 2 个已经合并").waitFor();
    assert.equal(await page.getByRole("checkbox", { name: "选择全部已合并的分支" }).isChecked(), false);
    await page.locator(".group-head", { hasText: "Agent 留下的旧分支" }).click();
    const spike = page.locator(".item", { hasText: "codex/fx-spike" });
    await spike.getByText("还没合并，仅供查看").waitFor();
    assert.equal(await spike.getByRole("checkbox").count(), 0);
    await dock(page).getByRole("button", { name: "全不选" }).click();
    await page.getByRole("checkbox", { name: "选择全部已合并的分支" }).check();
    assert.match(await dock(page).innerText(), /2 个分支/);
    await dock(page).getByRole("button", { name: "清理…" }).click();
    await sheet(page).getByText("删除 2 个分支？").waitFor();
    assert.deepEqual(server.calls.at(-1).body.branches, ["b1", "b2"]);
    assert.deepEqual(server.calls.at(-1).body.ids, []);
    await sheet(page).getByRole("button", { name: "删除 2 个分支" }).click();
    await page.locator(".finished").getByText("已删除 2 个分支").waitFor();
    await page.getByText("2 个，都还没合并，仅供查看").waitFor();
  } finally { await done(); }
});

test("automatic clean-up is off until asked for, and announces what it will take", async () => {
  const { page, server, done } = await visit({ autoClean: {} }, { path: "#settings" });
  try {
    const on = page.getByRole("switch", { name: "自动清理" });
    assert.equal(await on.isChecked(), false);
    assert.equal(await page.getByText("项目多久没动才清理").count(), 0);
    await on.check();
    await page.getByText("项目多久没动才清理").waitFor();
    assert.deepEqual(server.calls.at(-1), { name: "settings", body: { autoClean: { enabled: true, intervalDays: 7, idleDays: 14 } } });
  } finally { await done(); }
});

test("an announced clean-up can be read and called off", async () => {
  const preview = { at: new Date().toISOString(), runAfter: new Date(Date.now() + 864e5).toISOString(), bytes: 3.4e9, items: [{ id: "a", path: "/Users/sam/code/forecast/dist", kind: "build", bytes: 3e9 }, { id: "b", path: "/Users/sam/code/storefront/.next", kind: "build", bytes: 4e8 }] };
  const { page, server, done } = await visit({ autoClean: { enabled: true, preview } });
  try {
    await page.getByText(/后会自动清理 2 项，约 3\.4 GB/).waitFor();
    await page.getByRole("button", { name: "看看是哪些" }).click();
    await sheet(page).getByText("~/code/forecast/dist").waitFor();
    await sheet(page).getByRole("button", { name: "关闭" }).click();
    await page.getByRole("button", { name: "这次不清理" }).click();
    await page.getByText(/后会自动清理/).waitFor({ state: "hidden" });
    assert.deepEqual(server.calls.at(-1), { name: "auto-clean", body: { action: "cancel" } });
  } finally { await done(); }
});

test("history says what ran by itself and how to get dependencies back", async () => {
  const { page, done } = await visit({}, { path: "#history" });
  try {
    const run = page.locator(".group", { hasText: "自动" });
    assert.equal(await run.count(), 1);
    await run.locator(".group-head").click();
    await run.getByText("恢复用 npm ci，在 ~/code/storefront 里运行").waitFor();
    await run.getByText("恢复用 yarn install", { exact: true }).waitFor(); // written before the folder was
    await run.getByText(/分支 codex\/cart-rounding · ~\/code\/storefront/).waitFor();
  } finally { await done(); }
});

test("every row starts with the mark of who worked there, and still says it in words", async () => {
  const { page, done } = await visit({ items: richer(), twigs: branches() });
  try {
    const marks = (name) => page.locator(".group-head", { hasText: name }).first().locator(".team .logo").evaluateAll((all) => all.map((e) => e.classList[1]));
    assert.deepEqual(await marks("ledger-engine"), ["codex"]);
    assert.deepEqual(await marks("storefront"), ["claudecode", "codex"]);
    assert.deepEqual(await marks("notes-app"), ["t3"]);
    assert.deepEqual(await marks("forecast"), [], "nobody known: a plain folder");
    assert.match(await page.locator(".group-head", { hasText: "storefront" }).innerText(), /Claude Code、Codex 在这里工作过/);
    const starts = await page.locator(".group-head > .what").evaluateAll((all) => [...new Set(all.map((e) => Math.round(e.getBoundingClientRect().left)))]);
    assert.equal(starts.length, 1, `titles share one edge: ${starts}`);
  } finally { await done(); }
});

test("sorting slides rows to their new place, and leaves nothing behind", async () => {
  const { page, done } = await visit();
  try {
    const names = () => page.locator(".lists .group .name").allTextContents();
    const tools = await page.locator(".listbar").textContent();
    const first = await names();
    // Read in the same task as the click: this is the first thing that is painted.
    const jumped = await page.evaluate(() => {
      const at = () => new Map([...document.querySelectorAll(".lists .group")].filter((e) => e.offsetParent).map((e) => [e.querySelector(".name").textContent, e.getBoundingClientRect().top]));
      const before = at();
      document.querySelector(".listbar [data-key=idle]").click();
      return [...at()].map(([name, top]) => Math.abs(top - before.get(name))).filter((d) => d > 1).length;
    });
    assert.equal(jumped, 0, "every row sets off from where it was");
    assert.notDeepEqual(await names(), first);
    const fading = await page.evaluate(() => {
      const box = document.querySelector("#search");
      box.value = "ledger";
      box.dispatchEvent(new Event("input"));
      return document.querySelectorAll(".ghosts").length;
    });
    assert.equal(fading, 1, "what left is still fading");
    await still(page);
    assert.equal(await page.locator(".ghosts").count(), 0);
    assert.equal(await page.locator(".listbar").textContent(), tools, "the controls keep their words");
  } finally { await done(); }
});

test("with reduced motion the list changes at once", async () => {
  const { page, done } = await visit({}, { reducedMotion: "reduce" });
  try {
    const left = await page.evaluate(() => {
      const box = document.querySelector("#search");
      box.value = "ledger";
      box.dispatchEvent(new Event("input"));
      return [document.querySelectorAll(".ghosts").length, document.querySelector(".lists .group").getAnimations().length];
    });
    assert.deepEqual(left, [0, 0]);
  } finally { await done(); }
});

test("a word typed with pinyin arrives whole", { skip: engine !== "chromium" && "only Chromium can play an input method" }, async () => {
  const { page, done } = await visit();
  try {
    const keys = await page.context().newCDPSession(page);
    await page.locator("#search").click();
    for (const text of ["g", "go", "gon", "gong"]) await keys.send("Input.imeSetComposition", { text, selectionStart: text.length, selectionEnd: text.length });
    await keys.send("Input.insertText", { text: "工" });
    assert.equal(await page.locator("#search").inputValue(), "工");
  } finally { await done(); }
});

test("pointing at a kind shows where it is in every row", async () => {
  const { page, done } = await visit();
  try {
    const lit = () => page.locator(".meter i:not(.dim)").evaluateAll((all) => [...new Set(all.map((e) => e.dataset.kind))].sort());
    const all = await lit();
    assert.ok(all.length > 2);
    await page.locator(".key", { hasText: "依赖" }).hover();
    assert.deepEqual(await lit(), ["dependency"]);
    await page.mouse.move(2, 400);
    assert.deepEqual(await lit(), all);
  } finally { await done(); }
});

test("the sheet grows into its answer, and Return still means Cancel", async () => {
  const { page, done } = await visit({ planMs: 300 });
  try {
    // It lasts a quarter of a second, so the page itself keeps the record.
    await page.evaluate(() => {
      window.seen = [];
      new MutationObserver(() => {
        const sheet = document.querySelector("dialog.sheet");
        if (sheet) window.seen.push({ height: sheet.offsetHeight, growing: sheet.classList.contains("growing") });
      }).observe(document.body, { childList: true, subtree: true, attributes: true, attributeFilter: ["class"] });
    });
    await dock(page).getByRole("button", { name: "清理…" }).click();
    await sheet(page).locator(".danger").waitFor();
    assert.equal(await page.evaluate(() => document.activeElement.textContent), "取消");
    await page.waitForFunction(() => window.seen.at(-1).growing === false && window.seen.some((s) => s.growing));
    const seen = await page.evaluate(() => window.seen), start = seen.find((s) => s.growing).height;
    assert.ok(start < seen.at(-1).height - 40, `it starts small: ${start} of ${seen.at(-1).height}`);
  } finally { await done(); }
});

test("a click meant for Cancel never lands on the button that deletes", async () => {
  for (const reducedMotion of ["no-preference", "reduce"]) {
    const { page, server, done } = await visit({ planMs: 1500 }, { reducedMotion });
    try {
      await dock(page).getByRole("button", { name: "清理…" }).click();
      await sheet(page).getByText(/正在重新检查/).waitFor();
      await page.waitForFunction(() => !document.querySelector("dialog.sheet").getAnimations().length); // it has come to rest
      const hit = await page.evaluate(() => new Promise((found) => {
        const sheet = document.querySelector("dialog.sheet"), at = sheet.querySelector(".sheet-foot button").getBoundingClientRect();
        new MutationObserver(() => {
          const go = sheet.querySelector(".danger");
          if (!go) return;
          const over = go.getBoundingClientRect(), x = at.x + at.width / 2, y = over.y + over.height / 2;
          found({ over: x > over.left && x < over.right, danger: document.elementFromPoint(x, y)?.closest(".danger") !== null });
        }).observe(sheet, { childList: true, subtree: true });
      }));
      assert.deepEqual(hit, { over: true, danger: false });
      await sheet(page).locator(".danger").click(); // a moment later it works
      await page.getByText("清理了 8 项").waitFor();
      assert.equal(server.calls.at(-1).name, "clean");
    } finally { await done(); }
  }
});

test("with nothing to clean the mark dozes off, and wakes when someone comes near", async () => {
  const { page, done } = await visit({ items: fixture().filter((i) => i.kind === "agent-session") });
  try {
    const eyes = (open) => page.waitForFunction((open) => { const see = (c) => Number(getComputedStyle(document.querySelector(`.nap .${c}`)).opacity); return open ? see("eye") === 1 && see("lid") === 0 : see("eye") === 0 && see("lid") === 1; }, open, { timeout: 4000 });
    await eyes(false);
    const face = await page.locator(".nap").boundingBox();
    await page.mouse.move(face.x - 20, face.y + 20);
    await eyes(true);
    await page.mouse.move(2, 2);
    await eyes(false);
    // Asleep means still: nothing keeps running while the window sits there.
    await page.waitForFunction(() => !document.getAnimations().some((a) => a.playState === "running"), null, { timeout: 2000 });
  } finally { await done(); }
});

test("the mark wears how much room is left, eases while cleaning, and is honest afterwards", async () => {
  const { page, done } = await visit({ disk: { free: 8e9, total: 494e9 }, stepMs: 250 });
  try {
    const face = page.locator(".summary .face"), feels = () => face.evaluate((e) => e.dataset.mood);
    await page.getByText("磁盘剩余 8.0 GB").waitFor();
    assert.equal(await feels(), "full");
    await still(page);
    assert.equal(await page.evaluate(() => document.getAnimations().some((a) => a.playState === "running")), false, "worried, but it sits still");
    await page.evaluate(() => {
      window.felt = [];
      new MutationObserver(() => { const f = document.querySelector(".face.busy"); if (f?.dataset.mood) window.felt.push([f.dataset.mood, Number(f.style.getPropertyValue("--strain"))]); })
        .observe(document.querySelector(".summary"), { childList: true, subtree: true, attributes: true, attributeFilter: ["style"] });
    });
    await dock(page).getByRole("button", { name: "清理…" }).click();
    await sheet(page).locator(".danger").click();
    await page.getByText("磁盘剩余从 8.0 GB 到 20.0 GB").waitFor();
    assert.equal(await page.locator(".face.happy").count(), 1);
    const felt = await page.evaluate(() => window.felt), levels = felt.map((f) => f[1]);
    assert.deepEqual([...new Set(felt.map((f) => f[0]))], ["full", "tight", "fine"]);
    assert.deepEqual(levels, [...levels].sort((a, b) => b - a), "it only ever gets better");
    await page.getByRole("button", { name: "完成" }).click();
    await page.getByText("磁盘剩余 20.0 GB").waitFor();
    assert.equal(await feels(), "tight", "20 GB is still not much");
  } finally { await done(); }
});

test("several drives are each named, and a clean-up says which one gained", async () => {
  const { page, done } = await visit({ platform: "windows", disks: [{ name: "C:", free: 4e9, total: 156e9 }, { name: "J:", free: 163e9, total: 409e9 }] });
  try {
    const line = page.locator(".facts > span").first();
    assert.equal(await line.textContent(), "剩余 C: 4.0 GB · J: 163 GB");
    assert.deepEqual(await line.locator(".short").allTextContents(), ["C: 4.0 GB"]);
    assert.equal(await line.getAttribute("title"), "C: 4.0 GB / 156 GB\nJ: 163 GB / 409 GB");
    assert.equal(await page.locator(".summary .face").evaluate((e) => e.dataset.mood), "full");
    await dock(page).getByRole("button", { name: "清理…" }).click();
    await sheet(page).locator(".danger").click();
    await page.getByText("J: 剩余从 163 GB 到 175 GB").waitFor();
    assert.equal(await page.getByText(/C: 剩余从/).count(), 0);
  } finally { await done(); }
});

test("one drive on Windows reads as one disk, without a word about Finder", async () => {
  const { page, done } = await visit({ platform: "windows" });
  try {
    assert.equal(await page.getByText("磁盘剩余 212 GB").getAttribute("title"), "共 494 GB");
  } finally { await done(); }
});

test("without knowing the disk the mark is at ease and claims nothing", async () => {
  const { page, done } = await visit({ disk: null });
  try {
    assert.equal(await page.locator(".summary .face").evaluate((e) => e.dataset.mood), "fine");
    assert.equal(await page.getByText(/磁盘剩余/).count(), 0);
    await dock(page).getByRole("button", { name: "清理…" }).click();
    await sheet(page).locator(".danger").click();
    await page.getByText("清理了 8 项").waitFor();
    assert.equal(await page.getByText(/磁盘剩余/).count(), 0);
  } finally { await done(); }
});

test("what grew is one line away from the clean-up page, and can be read point by point", async () => {
  const { page, done } = await visit({ grown: trend() });
  try {
    await page.getByRole("button", { name: "7 天新增 11.4 GB" }).click();
    assert.equal(await page.evaluate(() => location.hash), "#history");
    await page.getByText("最近 7 天新增").waitFor();
    await page.getByText("现在多占 2.5 GB").waitFor();
    assert.deepEqual(await page.locator(".grew .name").allTextContents(), ["ledger-engine", "开发工具缓存", "storefront", "notes-app"]);
    assert.deepEqual(await page.locator(".grew .num").allTextContents(), ["+6.3 GB", "+2.9 GB", "+1.5 GB", "+640 MB"]);
    await page.getByText("累计腾出约 8.0 GB，2 次清理").waitFor();

    // Two older days are drawn too, but only the seven in question are shaded.
    const from = await page.locator(".wash").evaluate((e) => Number(e.getAttribute("d").match(/^M([\d.]+)/)[1]));
    assert.ok(from > 15 && from < 30, String(from));

    const plot = page.getByRole("slider", { name: "占用变化" }), tip = plot.locator(".tip"), told = () => plot.getAttribute("aria-valuetext");
    assert.equal(await tip.evaluate((e) => getComputedStyle(e).opacity), "0");
    assert.match(await told(), /23\.9 GB/);
    const box = await plot.boundingBox();
    // Anywhere near a day is enough, high above the line too.
    await page.mouse.move(box.x + box.width * 0.66, box.y + 4);
    assert.equal(await tip.evaluate((e) => getComputedStyle(e).opacity), "1");
    assert.match(await tip.textContent(), /27\.8 GB/);
    await page.mouse.move(box.x + box.width / 2, box.y + 300);
    assert.equal(await tip.evaluate((e) => getComputedStyle(e).opacity), "0");
    await plot.focus();
    await page.keyboard.press("Home");
    assert.match(await told(), /18\.2 GB/);
    await page.keyboard.press("ArrowRight");
    assert.match(await tip.textContent(), /20\.7 GB/);
    for (const edge of ["Home", "End"]) {
      await page.keyboard.press(edge);
      const [t, view] = [await tip.boundingBox(), await page.locator(".chart").boundingBox()];
      assert.ok(t.x >= view.x && t.x + t.width <= view.x + view.width, `${edge}: the reading stays inside`);
    }
  } finally { await done(); }
});

test("the page's own scans may reuse sizes, one asked for by hand measures everything", async () => {
  const { page, server, done } = await visit({ stale: true, scanMs: 200 });
  try {
    while (server.state.result.stale) await page.waitForTimeout(20);
    await page.waitForTimeout(400);
    assert.deepEqual(server.calls, [{ name: "scan", body: {} }]);
    const asked = async (press) => {
      // The page ignores this while it believes a scan is on, and it may hear late that one ended.
      const n = server.calls.length;
      while (server.calls.length === n) { await press(); await page.waitForTimeout(150); }
      while (server.state.scan.status !== "done") await page.waitForTimeout(20);
      assert.deepEqual(server.calls.slice(n), [{ name: "scan", body: { full: true } }]);
    };
    await asked(() => page.getByRole("button", { name: "重新扫描" }).click());
    await asked(() => page.keyboard.press("Meta+r"));
  } finally { await done(); }
  // Never scanned, and asked for from another page: opening the clean-up page
  // must not get its own scan in first.
  const other = await visit({ scanned: false, scanMs: 200 }, { path: "#settings" });
  try {
    await other.page.getByRole("button", { name: "重新扫描" }).click();
    await other.page.locator(".dock-in").waitFor();
    assert.deepEqual(other.server.calls, [{ name: "scan", body: { full: true } }]);
  } finally { await other.done(); }
});

test("with nothing to compare, nothing is said about growth", async () => {
  const { page, done } = await visit();
  try {
    assert.equal(await page.getByRole("button", { name: /天新增/ }).count(), 0);
    await page.evaluate(() => { location.hash = "history"; });
    await page.getByText("累计腾出约").waitFor();
    assert.equal(await page.locator(".chart, .grew").count(), 0);
  } finally { await done(); }
});

test("growth stands on its own: no runs yet, a single point, nothing added", async () => {
  const quiet = { ...trend(), days: 1, added: 0, cleaned: 0, net: -3e9, projects: [] };
  quiet.points = quiet.points.slice(-1);
  const { page, server, done } = await visit({ grown: quiet, lang: "en" }, { path: "#history" });
  try {
    await page.getByText("Nothing added in 1 day").waitFor();
    await page.getByText("3.0 GB less than before").waitFor();
    assert.equal(await page.locator(".chart, .grew").count(), 0, "one point is not a line");
    server.state.history = [];
    server.state.trend = { ...trend(), cleaned: 0, net: 11.4e9 };
    server.state.rev++;
    await page.getByText("No clean-ups yet").waitFor();
    await page.locator(".chart").waitFor();
    assert.equal(await page.getByText("more than before").count(), 0, "the same number is not said twice");
    server.state.historyError = "bad line 3";
    server.state.rev++;
    await page.getByText("bad line 3").waitFor();
    assert.equal(await page.locator(".grew").count(), 4);
  } finally { await done(); }
});

test("the reminder for a full disk is the app's own, and goes with reminders", async () => {
  const name = { name: "磁盘快满时提醒" };
  const web = await visit({}, { path: "#settings" });
  try { assert.equal(await web.page.getByRole("switch", name).or(web.page.getByRole("checkbox", name)).count(), 0); } finally { await web.done(); }
  const { page, server, done } = await visit({ shell: "app" }, { path: "#settings" });
  try {
    const low = page.getByRole("switch", name).or(page.getByRole("checkbox", name));
    assert.equal(await low.isChecked(), true);
    await low.click();
    await low.and(page.locator(":not(:checked)")).waitFor();
    assert.deepEqual(server.calls.at(-1), { name: "settings", body: { reminder: { enabled: true, intervalHours: 24, thresholdBytes: 10e9, lowDisk: false } } });
    await page.getByRole("switch", { name: "定期提醒" }).or(page.getByRole("checkbox", { name: "定期提醒" })).click();
    await low.waitFor({ state: "detached" });
  } finally { await done(); }
});

test("every agent has a name and a mark, and an unknown one gets its first letter", async () => {
  const agents = ["claudecode", "codex", "cursor", "antigravity", "kiro", "opencode", "gemini", "copilot", "droid", "devin", "dsh", "hermes", "pi", "openclaw", "kimi", "qoder", "grok", "cline", "omp", "zcode", "workbuddy", "minimax", "stepcode", "catpaw", "orca", "t3", "newcomer"];
  const { page, done } = await visit({ agents }, { path: "#settings" });
  try {
    const rows = page.locator(".setting:has(.logo)");
    assert.equal(await rows.count(), agents.length);
    const names = await rows.locator(".name").evaluateAll((all) => all.map((e) => e.lastChild.textContent));
    assert.deepEqual(names.filter((n) => agents.includes(n)), ["newcomer"], "only the unknown one shows its id");
    const letters = await page.locator(".logo.letter").evaluateAll((all) => all.map((e) => e.textContent));
    assert.deepEqual(letters, ["H", "O", "C", "N"]);
  } finally { await done(); }
});

test("a new version is only fetched when asked for, and only opened when asked for", async () => {
  const { page, server, done } = await visit({ shell: "app", update: {}, latest: "v0.4.1", byHand: true }, { path: "#settings" });
  try {
    const row = page.locator(".update"), update = server.state.update;
    await row.getByText("还没有检查过更新").waitFor();
    assert.equal(await page.locator(".news").isVisible(), false);
    await row.getByRole("button", { name: "检查更新" }).click();
    await row.getByText("新版本 v0.4.1").waitFor();
    assert.equal(await page.locator(".news").textContent(), "有新版本");
    await page.waitForTimeout(600);
    assert.deepEqual(server.calls, [{ name: "update", body: { action: "check" } }], "knowing about it downloads nothing");
    await row.getByRole("button", { name: "看看更新了什么" }).click();
    await arrived(server, ["update", "shell/notes"]);
    await row.getByRole("button", { name: "更新", exact: true }).click();
    await row.getByText("正在下载 v0.4.1").waitFor();
    update.done = 3e6;
    await row.getByText("3.0 MB / 9.8 MB", { exact: true }).waitFor();
    assert.equal(await row.locator(".load").getAttribute("aria-valuenow"), "30");
    assert.equal(await row.locator(".name").textContent(), "正在下载 v0.4.1");
    assert.equal(await row.getByRole("button").count(), 0);
    update.done = update.total; // all of it is here, but nobody has looked at it yet
    await row.getByText("正在核对 v0.4.1").waitFor();
    assert.equal(await row.getByRole("button").count(), 0, "what is not checked cannot be opened");
    assert.equal(await page.locator(".news").textContent(), "有新版本");
    update.status = "ready";
    server.state.rev++;
    await row.getByText("v0.4.1 已经下载好").waitFor();
    assert.equal(await page.locator(".news").textContent(), "新版已就绪");
    assert.ok(await row.getByRole("button", { name: "重新打开" }).evaluate((e) => e === document.activeElement || e.closest(".update") === document.activeElement), "the keyboard stays on this row");
    assert.equal(server.calls.some((c) => c.name === "shell/restart"), false);
    await row.getByRole("button", { name: "重新打开" }).click();
    await arrived(server, ["update", "shell/notes", "update", "shell/restart"]);
  } finally { await done(); }
});

test("the word about a new version leads to its row, from here or from the menu bar", async () => {
  const { page, server, done } = await visit({ shell: "app", update: { version: "v0.4.1" } });
  try {
    const seen = () => page.locator(".update").evaluate((e) => { const r = e.getBoundingClientRect(); return r.top > 0 && r.bottom < innerHeight; });
    await page.getByRole("button", { name: "有新版本" }).click();
    await page.locator(".update").waitFor();
    assert.equal(await seen(), true);
    await page.locator("main").evaluate((e) => { e.scrollTop = 0; });
    assert.equal(await seen(), false);
    await page.evaluate(() => { location.hash = "update"; });
    await page.waitForFunction(() => location.hash === "#settings");
    assert.equal(await seen(), true);
    const bar = await browser.newPage();
    await bar.goto(server.url + "?mode=panel");
    await bar.getByRole("button", { name: "有新版本" }).click();
    await bar.waitForTimeout(100);
    await bar.close();
    assert.equal(server.calls.at(-1).name, "shell/update");
  } finally { await done(); }
});

// The first word on how things are comes when the test says so, and is taken in before anything else that waits its turn.
const answerLate = () => {
  const ask = window.fetch;
  let first = true;
  window.fetch = async (path, options) => {
    const answer = await ask(path, options);
    if (!first || !String(path).startsWith("/api/state")) return answer;
    first = false;
    const data = await answer.json();
    return new Promise((resolve) => { window.answer = () => resolve({ ok: true, status: 200, json: async () => data }); });
  };
};
test("a page asked for before there is anything to show is the one that opens", async () => {
  const { page, server, done } = await visit({ shell: "app", update: { version: "v0.4.1" } });
  try {
    await page.addInitScript(answerLate);
    for (const [name, at, seen] of [["history", "#history", ".past"], ["settings", "#settings", ".update"], ["update", "#settings", ".update:focus"], ["clean", "#clean", ".dock-in"]]) {
      // Either the page hears of it while it still waits, or both come at once and the answer is first.
      for (const heard of [true, false]) {
        await page.goto("about:blank");
        await page.goto(server.url);
        await page.waitForFunction(() => window.answer);
        await page.evaluate(async ([name, heard]) => {
          const told = new Promise((next) => addEventListener("hashchange", next, { once: true }));
          location.hash = name;
          if (heard) await told;
          window.answer();
        }, [name, heard]);
        await page.locator(seen).first().waitFor();
        assert.equal(await page.evaluate(() => location.hash), at, `${name}, ${heard ? "heard of before" : "at the same time"}`);
        assert.equal(await page.locator(".nav [aria-checked=true]").getAttribute("data-key"), at.slice(1));
      }
    }
    assert.deepEqual(server.calls, [], "nothing was started for a page nobody asked for");
  } finally { await done(); }
});

test("an update that fails says why, and leaves a way on", async () => {
  for (const [refusal, words, way] of [["offline", "连不上 GitHub", "看看更新了什么"], ["damaged", "旧版没动", "看看更新了什么"], ["readonly", "手动换新版", "打开下载页"], ["moved", "拖到“应用程序”", "看看更新了什么"], ["system", "更高版本的 macOS", "看看更新了什么"], ["failed", "旧版照常能用", "打开下载页"]]) {
    const { page, done } = await visit({ shell: "app", update: { version: "v0.4.1" }, refusal }, { path: "#settings" });
    try {
      const row = page.locator(".update");
      await row.getByRole("button", { name: "更新", exact: true }).click();
      await row.getByText(words).waitFor();
      assert.equal(await row.getByRole("button", { name: way }).count(), 1, refusal);
      assert.equal(await row.getByRole("button", { name: "更新", exact: true }).isEnabled(), true);
      const text = row.locator(".path");
      assert.ok(await text.evaluate((e) => e.scrollWidth <= e.clientWidth + 1), `${refusal}: the reason is cut off`);
    } finally { await done(); }
  }
  const { page, done } = await visit({ shell: "app", update: { version: "v0.4.1", status: "ready" }, refusal: "busy" }, { path: "#settings" });
  try {
    await page.getByRole("button", { name: "重新打开" }).click();
    await page.locator(".toast.bad", { hasText: "正在扫描或清理" }).waitFor();
    assert.equal(await page.getByRole("button", { name: "重新打开" }).isVisible(), true);
  } finally { await done(); }
});

test("updates are the desktop app's own, and looking for them can be turned off", async () => {
  const web = await visit({}, { path: "#settings" });
  try { assert.equal(await web.page.getByText("自动检查更新").count() + await web.page.locator(".update").count(), 0); } finally { await web.done(); }
  const { page, server, done } = await visit({ shell: "app", update: { checkedAt: new Date(Date.now() - 3 * 3600e3).toISOString() } }, { path: "#settings" });
  try {
    await page.locator(".update").getByText("已经是最新版").waitFor();
    await page.locator(".update").getByText("3 小时前查过").waitFor();
    const auto = page.getByRole("switch", { name: "自动检查更新" }).or(page.getByRole("checkbox", { name: "自动检查更新" }));
    assert.equal(await auto.isChecked(), true);
    await auto.click();
    await auto.and(page.locator(":not(:checked)")).waitFor();
    assert.deepEqual(server.calls, [{ name: "settings", body: { updates: { auto: false } } }]);
    assert.equal(await page.locator(".update").getByRole("button", { name: "检查更新" }).isEnabled(), true, "asking by hand still works");
  } finally { await done(); }
});

test("a folder a program has open says which one, and is ticked once that is stopped", async () => {
  const { page, server, done } = await visit({ held: holding() });
  await dock(page).getByText("已选 6 项").waitFor();
  const card = page.locator('[data-row="used"]');
  await card.getByText("2 项，约 7.7 GB。停掉占用它的程序就能清理").waitFor();
  await card.locator(".group-head").click();
  await card.getByText("正被 Ledger 占用，4 天前启动").waitFor();
  await card.locator(".item", { hasText: "ledger-engine" }).getByRole("button", { name: "停止占用…" }).click();
  await sheet(page).getByText("停止 Ledger？").waitFor();
  assert.equal(await sheet(page).locator(".programs li").count(), 1, "two processes of one app are one line");
  await sheet(page).getByText(/要重新构建才能再打开/).waitFor();
  assert.equal(await page.evaluate(() => document.activeElement.textContent), "取消", "Return must not stop anything");
  assert.deepEqual(server.calls.map((c) => c.name), ["holders"], "looking stops nothing");
  await sheet(page).getByRole("button", { name: "停止", exact: true }).click();
  await sheet(page).waitFor({ state: "detached" });
  await page.getByText("已选中，可以清理了，约 6.3 GB").waitFor();
  assert.deepEqual(server.calls.map((c) => c.name), ["holders", "stop"], "and nothing is cleaned without being asked");
  assert.deepEqual(server.calls[1].body.holders.map((p) => p.pid), [501, 502]);
  assert.equal(server.calls[1].body.force, false);
  await dock(page).getByText("已选 7 项").waitFor();
  await dock(page).getByRole("button", { name: "清理…" }).click();
  await sheet(page).getByText(/清理 7 项/).waitFor();
  await done();
});

test("force is offered only after a program was asked and did not quit", async () => {
  const held = holding();
  held["id-1"].deaf = true;
  const { page, server, done } = await visit({ held });
  await page.locator('[data-row="used"] .group-head').click();
  await page.locator('[data-row="used"] .item', { hasText: "node_modules" }).getByRole("button").click();
  await sheet(page).getByText(/多半是忘了关/).waitFor();
  assert.equal(await sheet(page).getByRole("button", { name: "强制停止" }).count(), 0);
  assert.equal(await sheet(page).getByText(/没保存的内容/).count(), 0, "a program without a window has nothing to save");
  await sheet(page).getByRole("button", { name: "停止", exact: true }).click();
  await sheet(page).getByText("vite 没有退出").waitFor();
  assert.equal(await page.evaluate(() => document.activeElement.textContent), "取消");
  await sheet(page).getByRole("button", { name: "强制停止" }).click();
  await sheet(page).waitFor({ state: "detached" });
  assert.deepEqual(server.calls.filter((c) => c.name === "stop").map((c) => c.body.force), [false, true]);
  await done();
});

test("a program AJK leaves alone is named, and nothing is stopped", async () => {
  const held = holding();
  Object.assign(held["id-1"].holders[0], { name: "Codex", runtime: "", orphan: false, canStop: false, why: "agent" });
  const { page, server, done } = await visit({ held });
  await page.locator('[data-row="used"] .group-head').click();
  await page.locator('[data-row="used"] .item', { hasText: "node_modules" }).getByRole("button").click();
  await sheet(page).getByText("Codex 正在这里工作。请等它做完，或者结束那个会话。").waitFor();
  assert.equal(await sheet(page).getByRole("button", { name: "停止", exact: true }).count(), 0);
  held["id-1"].holders = [];
  await sheet(page).getByRole("button", { name: "关闭" }).click();
  assert.deepEqual(server.calls.map((c) => c.name), ["holders"]);
  await done();
});

test("a new or restarted program is shown before anything else is stopped", async () => {
  const held = holding(), other = { ...held["id-1"].holders[0], pid: 900, name: "esbuild", runtime: "" };
  held["id-1"].joins = other;
  held["id-1"].back = { ...held["id-1"].holders[0], pid: 901 };
  const { page, server, done } = await visit({ held });
  await page.locator('[data-row="used"] .group-head').click();
  await page.locator('[data-row="used"] .item', { hasText: "node_modules" }).getByRole("button").click();
  await sheet(page).getByRole("button", { name: "停止", exact: true }).click();
  await sheet(page).getByText("占用它的程序刚刚有变化，请再看一遍。").waitFor();
  await sheet(page).getByText("停止这 2 个程序？").waitFor();
  await sheet(page).getByRole("button", { name: "停止", exact: true }).click();
  await sheet(page).getByText(/可能是自动重启的/).waitFor();
  assert.deepEqual(server.calls.at(-1).body.holders.map((p) => p.pid), [733, 900]);
  await done();
});

test("a folder that is kept for another reason stays kept once the program is gone", async () => {
  const held = holding();
  held["id-1"].then = "Git 跟踪文件";
  const { page, done } = await visit({ held });
  await page.locator('[data-row="used"] .group-head').click();
  await page.locator('[data-row="used"] .item', { hasText: "node_modules" }).getByRole("button").click();
  await sheet(page).getByRole("button", { name: "停止", exact: true }).click();
  await sheet(page).getByText("没有程序占用了，但它还不能清理").waitFor();
  await sheet(page).getByText("Git 跟踪文件").waitFor();
  await sheet(page).getByRole("button", { name: "关闭" }).click();
  await dock(page).getByText("已选 6 项").waitFor();
  await done();
});

test("elsewhere than on a Mac such a folder is protected like before", async () => {
  const { page, done } = await visit({ held: holding(), platform: "windows" });
  assert.equal(await page.locator('[data-row="used"]').count(), 0);
  await page.getByRole("button", { name: /受保护，不会清理/ }).click();
  assert.equal(await page.getByText("正被占用").count(), 2);
  assert.equal(await page.getByRole("button", { name: "停止占用…" }).count(), 0);
  await done();
});

test("the sheet says so when no program can be named, or the reason has changed", async () => {
  const held = holding();
  Object.assign(held["id-4"], { holders: [], nameless: true });
  held["id-1"].late = "密钥或环境文件";
  const { page, server, done } = await visit({ held });
  const row = (text) => page.locator('[data-row="used"] .item', { hasText: text }).getByRole("button");
  await page.locator('[data-row="used"] .group-head').click();
  await page.locator('[data-row="used"]').getByText("正被占用", { exact: true }).waitFor();
  await row("ledger-engine").click();
  await sheet(page).getByText("看不出是哪个程序").waitFor();
  await sheet(page).getByRole("button", { name: "关闭" }).click();
  await row("node_modules").click();
  await sheet(page).getByText("密钥或环境文件").waitFor();
  await sheet(page).getByRole("button", { name: "关闭" }).click();
  assert.ok(!server.calls.some((c) => c.name === "stop"));
  await dock(page).getByText("已选 6 项").waitFor();
  await done();
});

test("a folder says which agent made it, or that nobody can tell", async () => {
  const { page, done } = await visit({ items: sourced() });
  try {
    const row = (path) => page.locator(".item", { has: page.locator(`.path[title="/Users/sam/code/${path}"]`) });
    await page.locator(".group-head", { hasText: "storefront" }).click();
    await row("storefront/node_modules").getByText("Claude Code 安装的").waitFor();
    assert.match(await row("storefront/node_modules").locator(".by").getAttribute("title"), /Claude Code 正在这个项目里运行对应的命令/);
    await row("storefront/.next").getByText("来源未知").waitFor();
    assert.equal(await row("storefront/node_modules").getByText("来源未知").count(), 0);
    await page.locator(".group-head", { hasText: "ledger-engine" }).click();
    await row("ledger-engine/target").getByText("Codex 构建的").waitFor();
    // Sorted by agent, it stands with the agent that made it.
    await page.getByRole("radio", { name: "Agent" }).click();
    await still(page);
    await page.locator(".lists .group-head", { hasText: "Claude Code" }).click(); // the old rows are still fading out
    await row("storefront/node_modules").waitFor();
  } finally { await done(); }
});

test("nobody is said to be unknown where nobody has looked", async () => {
  for (const options of [{ platform: "windows" }, { stale: true, scanMs: 60000 }]) {
    const { page, done } = await visit({ items: richer(), ...options });
    try {
      await page.locator(".group-head", { hasText: "storefront" }).click();
      await page.locator(".item", { hasText: "node_modules" }).first().waitFor();
      assert.equal(await page.getByText("来源未知").count(), 0);
    } finally { await done(); }
  }
});

test("a project no agent worked in is shown, says so, and is left for the user to tick", async () => {
  const { page, done } = await visit({ items: sourced() });
  try {
    const group = page.locator(".group", { hasText: "toolbox" }), why = "没有 Agent 来过的记录，所以没有替你勾选";
    await group.locator(".group-head").getByText(why).waitFor();
    assert.equal(await page.getByRole("checkbox", { name: "选择 toolbox 的全部项" }).isChecked(), false);
    await group.locator(".group-head").click();
    assert.equal(await group.locator(".item").getByText(why).count(), 0, "once is enough");
    await page.getByRole("checkbox", { name: "选择 toolbox 的全部项" }).check();
    assert.equal(await group.locator(".item .box:checked").count(), 2);
    await page.getByRole("radio", { name: "类型" }).click();
    await page.locator(".group-head", { hasText: "依赖" }).first().click();
    await page.locator(".item", { hasText: "IdeaProjects/toolbox/web/node_modules" }).getByText(why).waitFor();
  } finally { await done(); }
});

test("whoever misses a project can add its folder right under the list", async () => {
  const { page, server, done } = await visit({ shell: "app" });
  try {
    await page.route("**/shell/folder", (route) => route.fulfill({ json: { path: "/Users/sam/labs" } }));
    await page.getByText("没找到你的项目？").waitFor();
    assert.equal(await page.getByRole("button", { name: "也看看这些地方" }).count(), 0);
    await page.getByRole("button", { name: "添加文件夹…" }).click();
    await page.getByText("已添加，正在扫描").waitFor();
    assert.deepEqual(server.calls.find((c) => c.name === "roots"), { name: "roots", body: { action: "add", path: "/Users/sam/labs" } });
    await page.waitForFunction(() => document.querySelector(".top.busy"));
  } finally { await done(); }
});

test("in the browser, and with nothing found, the same line leads to the settings", async () => {
  const { page, done } = await visit({ items: [] });
  try {
    await page.getByText("没有可以清理的东西").waitFor();
    await page.getByRole("button", { name: "添加文件夹…" }).click();
    await page.getByRole("heading", { name: "扫描范围" }).waitFor();
    assert.equal(await page.evaluate(() => document.activeElement.id), "add-root");
  } finally { await done(); }
});

test("Desktop, Documents and Downloads are only looked at when asked for", async () => {
  const { page, server, done } = await visit({ personal: { skipped: 3 } });
  try {
    await page.getByText("最近打开过的文件夹里，有 3 个在桌面、文稿或下载里，AJK 默认不看那里。").waitFor();
    assert.equal(server.calls.some((c) => c.name === "settings"), false);
    await page.getByRole("button", { name: "也看看这些地方" }).click();
    await page.getByRole("button", { name: "也看看这些地方" }).waitFor({ state: "detached" });
    assert.deepEqual(server.calls.find((c) => c.name === "settings"), { name: "settings", body: { personalFolders: true } });
    await page.waitForFunction(() => document.querySelector(".top.busy"));
    await page.getByRole("radio", { name: "设置" }).click();
    assert.equal(await page.getByRole("switch", { name: "桌面、文稿和下载" }).isChecked(), true);
  } finally { await done(); }
});

test("a folder macOS keeps closed is named, with where to open it", async () => {
  const { page, done } = await visit({ personal: { enabled: true, denied: ["Documents", "Desktop"] } }, { path: "#settings" });
  try { await page.getByText("macOS 没有允许 AJK 看文稿、桌面。可以在“系统设置 › 隐私与安全性 › 文件与文件夹”里打开。").waitFor(); } finally { await done(); }
  const other = await visit({ platform: "windows" }, { path: "#settings" });
  try { assert.equal(await other.page.getByRole("switch", { name: "桌面、文稿和下载" }).count(), 0); } finally { await other.done(); }
});

test("folders found by themselves say how, and a long list stays short until asked", async () => {
  const roots = [["Cursor", "VS Code"], ["家目录"], ["codex", "Cursor"], ["以前见过"], ["家目录"], ["家目录"], ["家目录"], ["claudecode", "以前见过"]].map((sources, n) => ({ path: `/Users/sam/found-${n}`, sources }));
  const { page, done } = await visit({ roots }, { path: "#settings" });
  try {
    const row = (n) => page.locator(".setting", { hasText: `~/found-${n}` });
    assert.match(await row(0).innerText(), /用 Cursor、VS Code 打开过/);
    assert.match(await row(1).innerText(), /在家目录里/);
    assert.match(await row(2).innerText(), /Codex 用过 · 用 Cursor 打开过/);
    assert.match(await row(3).innerText(), /以前见过/);
    assert.equal(await row(7).count(), 0);
    await page.getByText("/Volumes/work").waitFor(); // what the user added is never folded away
    await page.getByRole("button", { name: "另外 4 个自动找到的" }).click();
    assert.match(await row(7).innerText(), /Claude Code 用过/);
    assert.doesNotMatch(await row(7).innerText(), /以前见过/);
    assert.equal(await page.getByRole("button", { name: /自动找到的/ }).count(), 0);
  } finally { await done(); }
});

// Long enough for the page to have drawn what is going on more than once.
const progress = async (page, times = 3) => { for (let n = 0; n < times; n++) await page.waitForResponse(endpoint("progress")); };
const panel = { path: "?mode=panel", viewport: { width: 360, height: 560 } };
// A click is answered at once by the page, but its request takes a moment to arrive.
const arrived = async (server, names) => {
  const got = () => server.calls.map((c) => c.name);
  for (let n = 0; n < 150 && got().length < names.length; n++) await new Promise((next) => setTimeout(next, 20));
  assert.deepEqual(got(), names);
};

test("a press in the menu bar panel counts, however often it is drawn before the button is let go", async () => {
  const hold = async (page, name) => {
    const { x, y, width, height } = await page.getByRole("button", { name }).evaluate((e) => e.getBoundingClientRect().toJSON());
    await page.mouse.move(x + width / 2, y + height / 2);
    await page.mouse.down();
    await progress(page);
    await page.mouse.up();
  };
  const { page, server, done } = await visit({ shell: "app", stale: true, scanMs: 60000, update: { version: "v0.4.1" } }, panel);
  try {
    await page.locator(".busy").waitFor();
    for (const name of ["有新版本", "退出", "打开 AJK"]) await hold(page, name);
    assert.equal(server.state.scan.status, "running");
    await arrived(server, ["scan", "shell/update", "shell/quit", "shell/open"]);
  } finally { await done(); }
  const first = await visit({ shell: "app", scanned: false, scanMs: 60000, update: { version: "v0.4.1", status: "downloading", total: 9e6 } }, panel);
  try {
    await hold(first.page, "开始扫描");
    await first.page.getByText("正在扫描").waitFor({ timeout: 3000 });
    await arrived(first.server, ["scan"]);
  } finally { await first.done(); }
});

test("the keyboard stays on a button of the panel while a scan goes on, and after it", async () => {
  const { page, server, done } = await visit({ shell: "app", stale: true, scanMs: 2500 }, panel);
  try {
    const open = page.getByRole("button", { name: "打开 AJK" }), focused = () => page.evaluate(() => document.activeElement.textContent);
    await page.locator(".busy").waitFor();
    await open.focus();
    await progress(page);
    assert.equal(server.state.scan.status, "running");
    assert.equal(await focused(), "打开 AJK");
    await page.getByText("可以放心清理").waitFor();
    assert.equal(await focused(), "打开 AJK");
    await page.keyboard.press("Enter");
    await arrived(server, ["scan", "shell/open"]);
  } finally { await done(); }
});

test("a path being typed is left alone when the settings change meanwhile", async () => {
  const { page, server, done } = await visit({}, { path: "#settings" });
  try {
    for (const id of ["add-root", "add-protect"]) {
      const box = page.locator("#" + id);
      await box.fill("/Users/sam/half typed");
      await box.evaluate((e) => e.setSelectionRange(11, 15));
      // A scan that ends brings the projects it found.
      server.state.settings.roots.push({ path: `/Users/sam/IdeaProjects/${id}`, sources: ["codex"], removable: false });
      server.state.rev++;
      await page.evaluate(() => document.dispatchEvent(new Event("visibilitychange"))); // looks at once
      await page.getByText(`~/IdeaProjects/${id}`).waitFor();
      assert.deepEqual(await box.evaluate((e) => [e.value, document.activeElement === e, e.selectionStart, e.selectionEnd]), ["/Users/sam/half typed", true, 11, 15], id);
    }
    // What was added leaves its own box, and only that one.
    await page.locator("#add-root").fill("/Volumes/new");
    await page.keyboard.press("Enter");
    await page.locator(".setting .name", { hasText: "/Volumes/new" }).waitFor();
    await page.getByText("已保存").waitFor();
    assert.equal(await page.locator("#add-root").inputValue(), "");
    assert.equal(await page.locator("#add-protect").inputValue(), "/Users/sam/half typed");
  } finally { await done(); }
});

test("a choice that could not be saved goes back to what it was", async () => {
  const { page, server, done } = await visit({ autoClean: { enabled: true } }, { path: "#settings" });
  try {
    await page.route(endpoint("settings"), (route) => route.fulfill({ status: 500, json: { code: "config", error: "配置写不进去" } }));
    const groups = page.locator("main .seg"), stuck = [];
    assert.equal(await groups.count(), 6);
    for (const group of await groups.all()) {
      const chosen = () => group.locator("[aria-checked=true]").textContent(), was = await chosen();
      const answer = page.waitForResponse(endpoint("settings"));
      await group.locator("[aria-checked=false]").first().click();
      await answer;
      await page.waitForTimeout(100);
      if (await chosen() !== was) stuck.push(await group.getAttribute("aria-label"));
    }
    assert.deepEqual(stuck, [], "these still show what was not saved");
    await page.unroute(endpoint("settings"));
    await page.getByRole("radio", { name: "深色" }).click();
    await page.waitForFunction(() => document.documentElement.dataset.theme === "dark");
    assert.equal(server.state.settings.theme, "dark");
  } finally { await done(); }
});

test("details of a run that did not load are asked for again, those that did are not", async () => {
  const { page, server, done } = await visit({}, { path: "#history" });
  try {
    const reads = () => server.calls.filter((c) => c.name === "history/detail").length, before = reads();
    await page.route(endpoint("history/detail"), (route) => route.abort(), { times: 1 });
    const run = page.locator(".group-head").first();
    await run.click();
    await page.getByText("操作没有成功，请重试。").waitFor();
    await run.click();
    await run.click();
    await page.getByText("yarn install").waitFor({ timeout: 3000 });
    await run.click();
    await run.click();
    await page.getByText("yarn install").waitFor();
    assert.equal(reads(), before + 1);
    assert.equal(server.calls.some((c) => c.name !== "history/detail"), false);
  } finally { await done(); }
});

test("a clean-up that cannot start says why once, however often it is tried", async () => {
  const { page, done } = await visit();
  try {
    let tries = 0;
    await page.route(endpoint("clean"), (route) => route.fulfill({ status: 409, json: ++tries < 3 ? { code: "busy", error: "" } : { code: "config", error: "配置不可读" } }));
    await dock(page).getByRole("button", { name: "清理…" }).click();
    const go = sheet(page).locator(".danger:enabled");
    for (let n = 0; n < 3; n++) {
      const answer = page.waitForResponse(endpoint("clean"));
      await go.click();
      await answer;
      await go.waitFor();
    }
    assert.deepEqual(await page.locator(".foot-error").allTextContents(), ["配置不可读"]);
    await page.unroute(endpoint("clean"));
    await go.click();
    await page.getByText("清理了 8 项").waitFor();
  } finally { await done(); }
});

// WebKit has no innerText for a row that is still unfolding, and a check for
// what must not be there would pass on nothing at all. So wait until all is
// still, and make sure there is something to read.
const words = async (page, target) => {
  await still(page);
  const all = await target.allInnerTexts();
  assert.ok(all.length > 0 && all.every((text) => text.trim()), "there is nothing to read");
  return all.join();
};

// Cleans what is ticked, and waits for the page to say how it went.
async function cleanAll(page) {
  await dock(page).locator(".btn.ink").click();
  await sheet(page).locator(".danger:enabled").click();
  await page.locator(".summary.finished").waitFor();
}
const deep = "/Users/sam/code/" + "a-rather-long-folder-name/".repeat(9) + ".target.ajk-deleting-ABCDEFGHIJKLMNOPQRSTUVWXYZ";

test("what changed just before its turn is said to be skipped, not to have failed", async () => {
  const { page, done } = await visit({ skip: ["id-1", "id-3"] });
  try {
    await cleanAll(page);
    const skips = page.locator(".skips");
    await skips.getByText("跳过了 2 项", { exact: true }).waitFor({ timeout: 3000 }); // and not the four that the plan's own count would make
    assert.equal(await skips.getByText("还在原来的位置").count(), 1);
    assert.equal(await skips.locator("li", { hasText: "~/code/storefront/node_modules" }).count(), 1);
    assert.equal(await skips.locator("li", { hasText: "依赖清单或锁文件变了" }).count(), 2);
    assert.equal(await page.locator(".failures").count(), 0);
    assert.doesNotMatch(await page.locator(".summary").innerText(), /没有清理|失败|恢复依据/);
    assert.match(await page.locator(".summary").innerText(), /清理了 6 项/);
  } finally { await done(); }
});

test("when everything was skipped, nothing is said to have failed or to be gone", async () => {
  const { page, done } = await visit({ skip: fixture().map((i) => i.id) });
  try {
    await cleanAll(page);
    const summary = page.locator(".summary");
    await summary.getByText("跳过了 8 项，没有删除文件").waitFor({ timeout: 3000 });
    assert.doesNotMatch(await summary.innerText(), /没有清理成功|0 项|已腾出/);
    assert.equal(await page.locator(".face.happy").count(), 0);
  } finally { await done(); }
});

test("a deletion that stopped half way says where the rest is, and the path can be copied", async () => {
  for (const modern of [true, false]) {
    const { page, done } = await visit({ skip: ["id-1"], fail: ["id-7"], stuck: { "id-4": { path: deep } } });
    try {
      await cleanAll(page);
      const failures = page.locator(".failures"), item = failures.locator("li", { hasText: "ledger-engine/target" });
      await failures.getByText("2 项没有清理").waitFor();
      await item.getByText(deep, { exact: true }).waitFor({ timeout: 3000 }); // all of it, not shortened
      assert.match(await item.innerText(), /没有删完[^]*剩下的文件没有丢[^]*重新扫描[^]*重新安装或构建/);
      assert.doesNotMatch(await item.innerText(), /unlinkat|暂存/);
      assert.equal(await failures.locator("li", { hasText: "forecast/.venv" }).getByText("正被占用").count(), 1);
      await watchCopies(page, modern);
      await item.getByRole("button", { name: "复制路径" }).click();
      await page.getByText("已复制").waitFor();
      assert.deepEqual(await page.evaluate(() => window.copied), [deep]);
    } finally { await done(); }
  }
});

test("a worktree that kept its other name is whole, so the page says to name it back", async () => {
  const items = fixture(), tree = items.find((i) => i.kind === "worktree" && !i.protected), away = tree.path.replace("storefront", ".ajk-probe-ABC");
  const { page, done } = await visit({ platform: "windows", items: [{ ...tree, defaultSelected: true }], stuck: { [tree.id]: { path: away, error: `改回失败，工作树位于 "${away}": Access is denied.` } } });
  try {
    await cleanAll(page);
    const said = page.locator(".failures li");
    await said.getByText(away, { exact: true }).waitFor({ timeout: 3000 });
    assert.match(await said.innerText(), /没能改回来[^]*里面的文件没有动[^]*改回 storefront/);
    assert.doesNotMatch(await said.innerText(), /再清理一次|Access is denied/, "it may hold work, so nobody is told to clean it");
  } finally { await done(); }
});

test("history says what was cut short, where to look, and promises nothing", async () => {
  const { page, done } = await visit({ past: [interrupted()] }, { path: "#history" });
  try {
    const run = page.locator(".group", { hasText: "中途中断" });
    await run.getByText("5 项需要核对").waitFor({ timeout: 3000 });
    assert.equal(await run.getByRole("button", { name: "撤销" }).count(), 0);
    await run.locator(".group-head").click();
    await run.getByText("这 5 项不确定有没有删掉").waitFor();
    const rows = run.locator(".item.check"), row = (text) => rows.filter({ hasText: text });
    assert.equal(await rows.count(), 5);
    for (const path of ["/Users/sam/code/storefront/node_modules", "/Users/sam/code/storefront/.node_modules.ajk-deleting-ZYXWVUTSRQPONMLKJIHGFEDCBA"]) assert.equal(await row(".node_modules.ajk-deleting-").getByText(path, { exact: true }).count(), 1, path);
    assert.equal(await row("提交过的内容还在仓库里").getByText("/Users/sam/.codex/worktrees/a41f/storefront", { exact: true }).count(), 1);
    assert.equal(await row("分支 codex/cart-rounding").getByText("/Users/sam/code/storefront", { exact: true }).count(), 1);
    assert.equal(await row("缺了会重新下载").getByText("/Users/sam/Library/Caches/go-build", { exact: true }).count(), 1);
    assert.equal(await row("自己移回来").getByText("/Users/sam/.Trash/dist 2", { exact: true }).count(), 1);
    assert.doesNotMatch(await words(page, rows), /已删除|可还原|恢复用|操作未确认完成|撤销/);
    // What has a result is told apart from what has none.
    const others = run.locator(".item:not(.check)");
    assert.equal(await others.filter({ hasText: "恢复用 yarn install" }).count(), 1);
    assert.match(await words(page, others.filter({ hasText: "~/code/site/node_modules" })), /跳过了，没有删/);
    assert.equal(await others.filter({ hasText: "~/code/site/node_modules" }).locator(".why").count(), 0, "skipped is no failure");
    assert.equal(await others.filter({ hasText: "剩下的文件没有丢" }).getByText("/Users/sam/code/site/.dist.ajk-deleting-ABCDEFGHIJKLMNOPQRSTUVWXYZ", { exact: true }).count(), 1);
    await watchCopies(page, true);
    await row("自己移回来").getByRole("button", { name: "复制路径" }).last().click();
    await page.getByText("已复制").waitFor();
    assert.deepEqual(await page.evaluate(() => window.copied), ["/Users/sam/.Trash/dist 2"]);
  } finally { await done(); }
});

test("undo covers nothing of its run, however narrow the window, and works by keyboard", async () => {
  const past = [{ runId: "R9", time: "2026-12-25T12:53:00+08:00", bytes: 17.8e9, success: 41, failed: 2, skipped: 3, complete: true, undoable: true, trigger: "auto", items: [] }];
  for (const lang of ["zh", "en"]) {
    const { page, server, done } = await visit({ past, lang }, { path: "#history" });
    try {
      const undo = page.getByRole("button", { name: lang === "zh" ? "撤销" : "Undo" });
      await undo.nth(1).waitFor();
      for (const [width, wide] of [[320], [360], [400], [480], [640], [1080], [320, true], [400, true]]) {
        if (wide) await widen(page);
        await page.setViewportSize({ width, height: 740 });
        await still(page);
        const faults = await page.evaluate(() => [...document.querySelectorAll(".group-row:has(> .undo)")].flatMap((row) => {
          const over = row.querySelector(".undo").getBoundingClientRect(), edge = row.getBoundingClientRect(), bad = [];
          if (over.left < edge.left || over.right > edge.right || over.top < edge.top || over.bottom > edge.bottom) bad.push("undo sticks out");
          for (const e of row.querySelectorAll(".name, .path, em, .num, .group-head > .icon")) {
            const words = document.createRange();
            words.selectNodeContents(e);
            for (const at of e.matches(".icon, em") ? [e.getBoundingClientRect()] : words.getClientRects()) if (at.left < over.right && at.right > over.left && at.top < over.bottom && at.bottom > over.top) bad.push(`covered: ${e.textContent}`);
            if (e.scrollWidth > e.clientWidth + 1 && !e.matches("em, .icon")) bad.push(`cut: ${e.textContent}`);
            if (e.matches(".name")) { words.selectNode(e.firstChild); if (words.getClientRects().length > 1) bad.push(`the date is broken: ${e.textContent}`); }
          }
          return bad;
        }));
        assert.deepEqual(faults, [], `${lang} ${width}${wide ? " wide" : ""}`);
        assert.equal(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth), 0, `${lang} ${width}`);
        // With room for it, it stays on the line, ahead of the size.
        const [button, size] = await page.evaluate(() => [".undo", ".num"].map((s) => { const at = document.querySelector(`.group-row:has(> .undo) ${s}`).getBoundingClientRect(); return { middle: (at.top + at.bottom) / 2, left: at.left, right: at.right }; }));
        if (width >= 640) assert.ok(Math.abs(button.middle - size.middle) < 2 && button.right < size.left, `${lang} ${width}`);
      }
      await page.setViewportSize({ width: 320, height: 740 });
      await page.locator(".group-head").first().focus();
      await page.keyboard.press("Tab");
      assert.equal(await undo.first().evaluate((e) => e === document.activeElement), true);
      const sent = page.waitForRequest(endpoint("undo"));
      await page.keyboard.press("Enter");
      assert.equal((await sent).postDataJSON().runId, "R9");
    } finally { await done(); }
  }
});

test("undo is still offered for the rest of such a run, and says it leaves these alone", async () => {
  const { page, done } = await visit({ past: [{ ...interrupted(), undoable: true }] }, { path: "#history" });
  try {
    const run = page.locator(".group", { hasText: "中途中断" });
    assert.equal(await run.getByRole("button", { name: "撤销" }).count(), 1);
    await run.locator(".group-head").click();
    await run.getByText("“撤销”也不包括它们").waitFor({ timeout: 3000 });
    assert.equal(await run.locator(".item.check").getByRole("button", { name: "撤销" }).count(), 0);
  } finally { await done(); }
});

test("a clean-up still going on has nothing to look into yet", async () => {
  const { page, server, done } = await visit({ stepMs: 60000, past: [{ ...interrupted(), runId: "live", pending: 1 }] });
  try {
    await dock(page).getByRole("button", { name: "清理…" }).click();
    await sheet(page).locator(".danger:enabled").click();
    await page.locator(".summary.working").waitFor();
    server.state.run.runId = "live";
    server.state.rev++;
    await page.reload();
    await page.locator(".summary.working").waitFor();
    await page.evaluate(() => { location.hash = "history"; });
    const run = page.locator(".group").first();
    await run.getByText("中途中断").waitFor();
    assert.doesNotMatch(await run.innerText(), /需要核对/);
    server.state.run.status = "error";
    server.state.rev++;
    await run.getByText("1 项需要核对").waitFor({ timeout: 3000 });
  } finally { await done(); }
});

test("long paths stay inside the page, wherever it says where files are", async () => {
  for (const lang of ["zh", "en"]) for (const width of [1080, 460]) {
    const wide = () => { const view = document.querySelector("main"), edge = view.getBoundingClientRect().right; return [view.scrollWidth - view.clientWidth, ...[...document.querySelectorAll(".place, .place *, .say")].map((e) => e.getBoundingClientRect().right - edge).filter((over) => over > 0)]; };
    const { page, done } = await visit({ lang, skip: ["id-1"], stuck: { "id-4": { path: deep } }, past: [interrupted(undefined, "/Users/sam/" + "a-rather-long-folder-name/".repeat(9).slice(0, -1))] }, { viewport: { width, height: 740 } });
    try {
      await cleanAll(page);
      await page.locator(".failures .place").waitFor({ timeout: 3000 });
      for (const by of [0.15, 0]) { await widen(page, by); assert.deepEqual(await page.evaluate(wide), [0], `${lang} ${width} result, letters ${by} wider`); }
      if (lang === "en") assert.doesNotMatch(await page.locator(".summary").innerText(), /[一-鿿]/);
      await page.evaluate(() => { location.hash = "history"; });
      await page.locator(".group-head").filter({ hasText: lang === "zh" ? "需要核对" : "to check" }).click();
      await page.locator(".item.check .place").first().waitFor();
      for (const by of [0.15, 0]) { await widen(page, by); assert.deepEqual(await page.evaluate(wide), [0], `${lang} ${width} history, letters ${by} wider`); }
      if (lang === "en") assert.doesNotMatch(await words(page, page.locator(".group.open")), /[一-鿿]/);
    } finally { await done(); }
  }
});

test("what was cut short but is known by now reads plainly, and asks nothing of anyone", async () => {
  const { page, done } = await visit({ past: [settled()] }, { path: "#history" });
  try {
    const run = page.locator(".group", { hasText: "中途中断" });
    assert.doesNotMatch(await run.innerText(), /需要核对|失败/);
    await run.locator(".group-head").click();
    const rows = run.locator(".item"), row = (text) => rows.filter({ hasText: text });
    await rows.first().waitFor();
    assert.equal(await rows.count(), 6);
    // It may have been named back by hand after part of it went, so being there is all that is said.
    assert.match(await words(page, row("~/code/storefront/node_modules")), /node_modules\s+还在原来的位置$/);
    assert.match(await words(page, row("~/code/older/node_modules")), /已经不在了/);
    assert.match(await words(page, row("分支 codex/cart-rounding")), /storefront\s+还在原来的位置$/);
    // One was installed again since. There is nothing to restore.
    assert.match(await words(page, row("~/code/site/node_modules")), /原来的那份已经不在了，现在这里是新的，不用管$/);
    assert.match(await words(page, row("~/Library/Caches/go-build")), /缺了会自动重新下载，不用管$/);
    // A word this page does not know yet is no failure, and is not passed over in silence.
    assert.match(await words(page, row("~/code/notes-app/dist")), /清理到这里时停下了，可以打开原来的位置看一看$/);
    assert.equal(await rows.filter({ hasText: "恢复用" }).count(), 1, "only for what is gone");
    assert.equal(await run.locator(".why, .place, .bad, .check, .ask").count(), 0, "no failure, and nowhere to look");
    assert.doesNotMatch(await words(page, run), /中断了|核对|复制路径|0 B$/);
  } finally { await done(); }
  const other = await visit({ lang: "en", past: [settled()] }, { path: "#history" });
  try {
    await other.page.locator(".group-head").first().click();
    await other.page.getByText("It is still where it was", { exact: true }).first().waitFor({ timeout: 3000 });
    for (const said of ["What is here now is new", "is downloaded again", "You can open the place and look"]) assert.equal(await other.page.locator(".item .say", { hasText: said }).count(), 1, said);
    assert.doesNotMatch(await words(other.page, other.page.locator(".group").first()), /[一-鿿]/);
  } finally { await other.done(); }
});

test("history says how many were skipped before a run is opened", async () => {
  const run = (runId, extra) => ({ ...interrupted(), runId, pending: undefined, complete: true, bytes: 0, ...extra });
  const { page, done } = await visit({ past: [run("a", { success: 0, failed: 0, skipped: 2 }), run("b", { success: 3, failed: 1, skipped: 1, bytes: 1e9 }), run("c", { success: 0, failed: 0, skipped: undefined })] }, { path: "#history" });
  try {
    const facts = (n) => page.locator(".group-head").nth(n).locator(".path");
    await facts(0).waitFor();
    assert.deepEqual([await facts(0).textContent(), await facts(1).textContent(), await facts(2).textContent()], ["2 项跳过", "3 项 · 1 项失败 · 1 项跳过", "0 项"]);
    assert.equal(await page.locator(".group-head").nth(0).locator(".care").count(), 0, "skipped is no failure");
  } finally { await done(); }
});

// A run by what became of it. All of these were finished.
const outcome = (runId, extra) => ({ runId, time: "2026-12-25T12:53:00+08:00", bytes: 0, trashBytes: 0, success: 0, failed: 0, complete: true, undoable: false, trigger: "manual", ...extra });
const past = async (page, server, runs, grown = null) => { Object.assign(server.state, { history: runs, trend: grown }); await page.reload(); await page.locator(".group-head").nth(runs.length - 1).waitFor(); };

test("a run that skipped everything says so instead of 0 B", async () => {
  for (const [lang, none] of [["zh", "没有清理"], ["en", "Not cleaned"]]) {
    const { page, server, done } = await visit({ lang }, { path: "#history" });
    try {
      await past(page, server, [outcome("a", { skipped: 1 }), outcome("b", { success: 1, skipped: 1, bytes: 1.2e9 }), outcome("c", { success: 2 }), outcome("d", { failed: 1, skipped: 1 }), outcome("e", { skipped: 1, complete: false, pending: 2 }), outcome("f", { success: 3, trigger: "auto" })]);
      // Branches free nothing, a failure is no skip, and of a run cut short nobody knows yet.
      assert.deepEqual(await page.locator(".group-head .num").allInnerTexts(), [none, "1.2 GB", "0 B", "0 B", "0 B", "0 B"]);
      // A date is said in full, also in the wider letters of other systems.
      for (const [width, wide] of [[1080], [400], [320], [320, true], [400, true], [640, true]]) {
        if (wide) await widen(page);
        await page.setViewportSize({ width, height: 740 });
        assert.deepEqual(await page.evaluate(() => { const main = document.querySelector("main"); return [main.scrollWidth - main.clientWidth, ...[...document.querySelectorAll(".group-head, .group-head .name")].map((e) => e.scrollWidth - e.clientWidth)].filter(Boolean); }), [], `${lang} ${width}${wide ? " wide" : ""}: too wide, or cut short`);
      }
    } finally { await done(); }
  }
});

test("while no run has freed anything, a sentence stands where the sum would be", async () => {
  for (const [lang, none, two, one] of [["zh", "还没有腾出空间", "2 条记录", "1 条记录"], ["en", "No space freed yet", "2 records", "1 record"]]) {
    const { page, server, done } = await visit({ lang }, { path: "#history" });
    try {
      await past(page, server, [outcome("a", { skipped: 1 }), outcome("b", { failed: 1 })]);
      assert.equal(await page.locator(".summary .figure").count(), 0, "no large 0");
      assert.deepEqual((await page.locator(".summary").innerText()).split(/\n+/), [none, two]);
      await past(page, server, [outcome("a", { skipped: 1 })]);
      assert.deepEqual((await page.locator(".summary").innerText()).split(/\n+/), [none, one]);
      await past(page, server, [outcome("a", { skipped: 1 })], { ...trend(), projects: [] });
      const head = page.locator(".block-head", { hasText: lang === "zh" ? "清理记录" : "Clean-ups" });
      assert.match(await head.innerText(), new RegExp(`${none}[^\\d]+${one}$`), "the same below what has grown");
      await past(page, server, [outcome("a", { skipped: 1 }), outcome("b", { success: 1, bytes: 640e6 })]);
      assert.match(await page.locator(".summary").innerText(), /640\s*MB/, "once something was freed the sum is back");
    } finally { await done(); }
  }
});

test("while cleaning, what is skipped does not look like a failure", async () => {
  const { page, done } = await visit({ skip: ["id-1"], fail: ["id-7"], stepMs: 500 });
  try {
    for (const name of ["storefront", "forecast"]) await page.locator(".group-head", { hasText: name }).click();
    await dock(page).locator(".btn.ink").click();
    await sheet(page).locator(".danger:enabled").click();
    await page.locator('[data-row="id-7"].missed').waitFor();
    assert.equal(await page.locator(".summary.working").count(), 1);
    assert.equal(await page.locator('[data-row="id-1"]').isVisible(), true);
    assert.equal(await page.locator('[data-row="id-1"].missed').count(), 0);
  } finally { await done(); }
});

test("when all of it failed, or stopped before it began, that is said once", async () => {
  const { page, server, done } = await visit({ fail: fixture().map((i) => i.id) });
  try {
    await cleanAll(page);
    const summary = page.locator(".summary"), times = async (text) => (await summary.innerText()).split(text).length - 1;
    assert.equal(await times("没有清理"), 1);
    assert.equal(await summary.locator(".headline").textContent(), "8 项没有清理");
    assert.equal(await summary.locator(".failures li", { hasText: "正被占用" }).count(), 8);
    Object.assign(server.state.run, { status: "error", items: [], failed: 0, error: "清理中途停止: 历史写不进去" });
    server.state.rev++;
    await page.evaluate(() => document.dispatchEvent(new Event("visibilitychange")));
    await summary.getByText("历史写不进去").waitFor();
    assert.equal(await summary.locator(".headline").textContent(), "没有清理成功");
    assert.doesNotMatch(await summary.innerText(), /0 项/);
  } finally { await done(); }
  const skipped = await visit({ skip: fixture().map((i) => i.id) });
  try {
    await cleanAll(skipped.page);
    await skipped.page.locator(".skips").waitFor();
    assert.equal((await skipped.page.locator(".summary").innerText()).split("跳过了").length - 1, 1);
  } finally { await skipped.done(); }
});

test("once the half that is left has moved, the old entry is in no list, sum or choice", async () => {
  const { page, done } = await visit({ stuck: { "id-4": { path: deep } } });
  try {
    await cleanAll(page);
    await still(page); // the old list has faded away
    assert.equal(await page.locator(".group-head", { hasText: "ledger-engine" }).count(), 0);
    await dock(page).getByText("没有选中任何项").waitFor();
    assert.equal(await dock(page).locator(".btn.ink").isDisabled(), true);
    await page.getByRole("button", { name: "完成" }).click();
    await still(page);
    assert.match(await page.locator(".summary").innerText(), /共找到 12\.0 GB/); // 24.0 before, of which 5.7 went and 6.3 moved
  } finally { await done(); }
});

test("whoever went to look at the files comes back to a list that knows", async () => {
  const late = interrupted(), { page, server, done } = await visit({ past: [late] });
  try {
    const run = page.locator(".group", { hasText: "中途中断" }), entry = server.state.history[0];
    let asked = 0;
    page.on("request", (r) => { if (endpoint("state").test(r.url())) asked++; });
    // Files that are moved or thrown away elsewhere are nothing the backend announces.
    entry.pending = 2;
    await page.evaluate(() => { location.hash = "history"; });
    await run.getByText("2 项需要核对").waitFor({ timeout: 2000 });
    await run.locator(".group-head").click();
    await run.locator(".item.check").first().waitFor();
    delete entry.pending;
    late.items = settled().items;
    await page.evaluate(() => dispatchEvent(new Event("focus")));
    await run.getByText("已经不在了", { exact: true }).waitFor({ timeout: 2000 });
    assert.doesNotMatch(await words(page, run), /核对/);
    const before = asked;
    await page.evaluate(() => dispatchEvent(new Event("focus")));
    await page.waitForTimeout(300);
    assert.equal(asked, before, "with nothing left to look into there is nothing to ask");
  } finally { await done(); }
});

test("what waits to be looked into is never said to be untouched because something is there", async () => {
  // Someone may have installed it again while the rest of the old one still lies beside it.
  for (const [lang, both, told] of [["zh", /两个位置都看一看[^]*后来新装的/, /没删|没有删|不用管/], ["en", /look in both places[^]*installed later/i, /not deleted|nothing to do/i]]) {
    const { page, done } = await visit({ lang, past: [interrupted()] }, { path: "#history" });
    try {
      await page.locator(".group-head").first().click();
      for (const path of [".node_modules.ajk-deleting-", "/.Trash/dist 2"]) {
        const text = await words(page, page.locator(".item.check", { hasText: path }));
        assert.match(text, both, `${lang} ${path}`);
        assert.doesNotMatch(text, told, `${lang} ${path}`);
      }
    } finally { await done(); }
  }
});

test("coming back reads the open runs again, even when as many are left to look into", async () => {
  const one = interrupted(), was = one.items.find((i) => i.id === "p4"), now = { ...structuredClone(was), id: "p9", path: "/Users/sam/code/notes-app/node_modules" };
  Object.assign(one, { pending: 1, items: [was, { ...now, pending: undefined, settled: "untouched" }] });
  const { page, server, done } = await visit({ past: [one] }, { path: "#history" });
  try {
    const run = page.locator(".group", { hasText: "1 项需要核对" }), check = run.locator(".item.check"), back = () => page.evaluate(() => dispatchEvent(new Event("focus")));
    const reads = () => server.calls.filter((c) => c.name === "history/detail").length;
    await run.locator(".group-head").click();
    await check.getByText(was.path, { exact: true }).waitFor();
    // Nothing is different: it is read again, and not a single piece is drawn again.
    await page.evaluate(() => { window.drawn = 0; new MutationObserver((all) => { window.drawn += all.length; }).observe(document.querySelector("main"), { childList: true, subtree: true, characterData: true }); });
    const copy = check.getByRole("button", { name: "复制路径" }).first();
    await copy.focus();
    const before = reads();
    await back();
    for (let n = 0; n < 100 && reads() === before; n++) await page.waitForTimeout(20);
    assert.equal(reads(), before + 1, "it was read again");
    await page.waitForTimeout(150);
    assert.equal(await page.evaluate(() => window.drawn), 0);
    assert.equal(await copy.evaluate((e) => document.activeElement === e), true);
    // One was dealt with and another is not to be read just now. Still one, but not the same one.
    one.items = [{ ...was, pending: undefined, settled: "gone" }, now];
    await page.evaluate(() => { window.blank = false; new MutationObserver(() => { if (document.querySelector("main .loading")) window.blank = true; }).observe(document.querySelector("main"), { childList: true, subtree: true }); });
    await back();
    await check.getByText(now.path, { exact: true }).waitFor({ timeout: 3000 });
    assert.equal(await check.getByText(was.path, { exact: true }).count(), 0);
    // And when the number does change, what was open does not go blank first.
    one.items = [{ ...was, pending: undefined, settled: "gone" }, { ...now, pending: undefined, settled: "untouched" }];
    delete server.state.history[0].pending;
    await back();
    await page.locator(".group.open").getByText("还在原来的位置").waitFor({ timeout: 3000 });
    assert.equal(await page.evaluate(() => window.blank), false);
  } finally { await done(); }
});

test("in a very narrow window the bar at the foot folds, its button stays inside, and nothing makes the page wider", async () => {
  for (const lang of ["en", "zh"]) for (const width of [320, 360]) {
    const { page, done } = await visit({ lang, skip: ["id-1"], stuck: { "id-4": { path: deep } } }, { viewport: { width, height: 740 } });
    const over = () => page.evaluate(() => { const main = document.querySelector("main"); return [main.scrollWidth - main.clientWidth, Math.max(0, document.querySelector(".dock-in .btn.ink").getBoundingClientRect().right - innerWidth)]; });
    try {
      await dock(page).waitFor();
      const fits = async (when) => { await narrow(page); for (const by of [0, 0.05, 0.15, 0.2, 0.25, 0.3]) { await widen(page, by); assert.deepEqual(await over(), [0, 0], `${lang} ${width}${when}, letters ${by} wider`); } };
      await fits("");
      await cleanAll(page);
      await fits(", with a result");
    } finally { await done(); }
  }
});

test("in a very narrow window the bar at the top keeps its button inside, in wider letters too", async () => {
  for (const lang of ["en", "zh"]) for (const path of ["", "#history", "#settings"]) {
    const { page, done } = await visit({ lang }, { path, viewport: { width: 320, height: 740 } });
    try {
      for (const wide of [false, true]) {
        if (wide) await widen(page);
        const over = await page.evaluate(() => { const [logo, nav, end] = [".top .face, .top .brand", ".top .nav", ".top-end"].map((s) => document.querySelector(s).getBoundingClientRect()); return [document.documentElement.scrollWidth - innerWidth, Math.max(0, end.right - innerWidth), Math.max(0, nav.right - end.left), Math.max(0, logo.left - nav.left)]; });
        assert.deepEqual(over, [0, 0, 0, 0], `${lang} ${path}${wide ? " wide" : ""}`);
      }
    } finally { await done(); }
  }
});

// On a machine that draws slowly, scripts go on while whatever waits for the next
// frame has to wait: here for twenty of them.
const drawnLate = () => {
  const soon = window.requestAnimationFrame.bind(window), Real = window.ResizeObserver;
  const late = (then, frames = 20) => soon((at) => (frames > 1 ? late(then, frames - 1) : then(at)));
  window.requestAnimationFrame = (then) => late(then);
  window.ResizeObserver = class extends Real { constructor(then) { super((...all) => late(() => then(...all))); } };
};

test("nothing is measured before the bar at the top has followed the window, however late that is drawn", async () => {
  const { page, done } = await visit({ lang: "en" }, { path: "#settings" });
  try {
    await page.addInitScript(drawnLate);
    await page.reload();
    await page.locator("main").waitFor();
    await still(page);
    for (const width of [640, 320, 1080, 320]) {
      await page.setViewportSize({ width, height: 740 });
      await still(page);
      // Left where it was in the wider window, the thumb would make the page too wide.
      const [off, over] = await page.evaluate(() => { const [thumb, on] = [".nav .thumb", '.nav [aria-checked="true"]'].map((s) => document.querySelector(s).getBoundingClientRect()); return [Math.max(Math.abs(thumb.left - on.left), Math.abs(thumb.right - on.right)), document.documentElement.scrollWidth - innerWidth]; });
      assert.ok(off <= 1 && over === 0, `${width}: the thumb is ${off} off, the page ${over} too wide`);
    }
  } finally { await done(); }
});

// Holds what moves a sheet at its start and in its middle, and notes where it
// is. The page keeps the record, so nothing races a fifth of a second. stay
// keeps a closing one on the page until it is let go.
const watchSheets = (page, stay = false) => page.evaluate((stay) => {
  window.moves = []; window.closing = [];
  const animate = Element.prototype.animate;
  Element.prototype.animate = function (...how) {
    const a = animate.apply(this, how), { duration } = a.effect.getComputedTiming();
    if (!this.matches("dialog.sheet") || how[0].some((k) => "height" in k)) return a; // growing into its answer is another matter
    a.pause();
    const at = [0, 0.5, 0.999].map((k) => { a.currentTime = duration * k; const { left, top, right, bottom } = this.getBoundingClientRect(); return { left, top, right, bottom, x: (left + right) / 2, y: (top + bottom) / 2, opacity: Number(getComputedStyle(this).opacity) }; });
    window.moves.push({ duration, at, open: this.open });
    a.currentTime = 0;
    if (stay && !this.open) window.closing.push(a); else a.play();
    return a;
  };
}, stay);
const middle = (target) => target.evaluate((e) => { const r = e.getBoundingClientRect(); return { x: r.left + r.width / 2, y: r.top + r.height / 2 }; });
const inside = ({ left, top, right, bottom }, { width, height }) => left >= 0 && top >= 0 && right <= width && bottom <= height;

test("a sheet comes out of the button that was pressed, and never leaves the window", async () => {
  const held = holding(), plan = (kinds) => ({ enabled: true, preview: { at: new Date().toISOString(), runAfter: new Date(Date.now() + 864e5).toISOString(), bytes: 2e9, items: kinds.map((path) => ({ path, bytes: 1e9 })) } });
  for (const viewport of [{ width: 1080, height: 740 }, { width: 640, height: 480 }]) for (const how of ["mouse", "keyboard"]) {
    const { page, done } = await visit({ held, autoClean: plan(["/Users/sam/code/a/dist", "/Users/sam/code/b/dist"]) }, { viewport });
    try {
      await page.locator(".group-head", { hasText: "正被程序占用" }).click();
      await still(page);
      await watchSheets(page);
      for (const [button, say] of [[dock(page).locator(".btn.ink"), "clean"], [page.getByRole("button", { name: "看看是哪些" }), "list"], [page.getByRole("button", { name: "停止占用…" }).first(), "stop"]]) {
        await button.scrollIntoViewIfNeeded();
        const from = await middle(button);
        if (how === "mouse") await button.click(); else { await button.focus(); await page.keyboard.press("Enter"); }
        await sheet(page).waitFor();
        const { at: [first, half, last], duration } = await page.evaluate(() => window.moves.at(-1)), word = `${say} ${how} ${viewport.width}`;
        const off = (p) => Math.hypot(p.x - from.x, p.y - from.y);
        assert.ok(off(first) < 90 && off(first) < off(half) && off(half) < off(last), `${word}: starts ${off(first)} px from the button, then ${off(half)}, then ${off(last)}`);
        assert.ok(first.right - first.left < (last.right - last.left) * 0.6, `${word}: starts small`);
        assert.ok(first.opacity < 0.05 && last.opacity > 0.98, word);
        assert.ok([first, half, last].every((p) => inside(p, viewport)), `${word}: ${JSON.stringify([first, half, last])}`);
        assert.ok(Math.abs(last.x - viewport.width / 2) < 2 && Math.abs(last.y - viewport.height / 2) < 2, `${word}: ends in the middle`);
        assert.ok(duration >= 180 && duration <= 260, `${word}: ${duration} ms`);
        await page.keyboard.press("Escape");
        await sheet(page).waitFor({ state: "detached" });
        assert.equal(await button.evaluate((e) => document.activeElement === e), true, `${word}: the keyboard is back where it was`);
        if (how === "keyboard") continue;
        await button.dblclick(); // the second click falls on the sheet as it passes, and neither presses nor closes it
        await page.waitForTimeout(300);
        assert.equal(await page.locator("dialog[open]").count(), 1, `${word}: a double click opens it once`);
        await page.keyboard.press("Escape");
        await sheet(page).waitFor({ state: "detached" });
      }
    } finally { await done(); }
  }
});

test("a sheet that closes is gone at once for everything but the eye", async () => {
  const { page, server, done } = await visit({ stepMs: 400 });
  const go = dock(page).locator(".btn.ink"), danger = sheet(page).locator(".danger");
  const open = async () => { await go.click(); await danger.waitFor(); await still(page); await page.waitForTimeout(420); };
  try {
    await watchSheets(page, true);
    for (const close of [() => page.keyboard.press("Escape"), () => sheet(page).getByRole("button", { name: "取消" }).click(), () => page.mouse.click(8, 400)]) {
      await open();
      const before = await sheet(page).evaluate((e) => e.getBoundingClientRect().toJSON()), at = await middle(danger);
      await close();
      await page.waitForFunction(() => window.closing.length === 1);
      const { duration, at: [first] } = await page.evaluate(() => window.moves.at(-1));
      assert.ok(duration >= 120 && duration <= 180, `${duration} ms`);
      for (const side of ["left", "top", "right", "bottom"]) assert.ok(Math.abs(first[side] - before[side]) < 0.6, `it jumped: ${side} ${before[side]} to ${first[side]}`);
      assert.equal(await page.locator("dialog[open]").count(), 0);
      assert.equal(await go.evaluate((e) => document.activeElement === e), true, "the keyboard is back where it was");
      const under = () => page.evaluate(() => [document.querySelectorAll(".group.open").length, document.querySelector(".dock-label").textContent].join());
      const was = await under();
      await page.mouse.click(at.x, at.y); // where the button that deletes can still be seen
      assert.deepEqual(server.calls.filter((c) => c.name === "clean"), []);
      assert.equal(await under(), was, "nor does it reach the row behind");
      // Open again before it has faded: there is one sheet, and it works.
      await open();
      assert.equal(await page.locator("dialog").count(), 1);
      assert.equal(await page.locator(".veil").count(), 0);
      await page.evaluate(() => { window.closing.length = 0; });
      await page.keyboard.press("Escape");
      await page.waitForFunction(() => window.closing.length === 1);
      await page.evaluate(() => window.closing.pop().finish());
      await page.waitForFunction(() => !document.querySelector("dialog, .veil"));
    }
    // The clean-up does not wait for the sheet to fade: here it never does.
    await open();
    await danger.click();
    await page.locator(".summary.working").waitFor();
    await page.getByText("清理了 8 项").waitFor();
    assert.equal(await page.evaluate(() => window.closing.length), 1);
  } finally { await done(); }
});

test("without a button to come from a sheet still opens, and with reduced motion nothing moves", async () => {
  const { page, done } = await visit({ held: holding(), planMs: 300 });
  try {
    await page.locator(".group-head", { hasText: "正被程序占用" }).click();
    await still(page);
    await watchSheets(page);
    // The list is drawn again under the press, so its button is no longer there.
    await page.getByRole("button", { name: "停止占用…" }).first().evaluate((e) => { e.addEventListener("click", () => e.remove(), { capture: true, once: true }); e.click(); });
    await sheet(page).waitFor();
    const { at: [first, , last] } = await page.evaluate(() => window.moves.at(-1));
    assert.ok(Math.abs(first.x - last.x) < 2 && Math.abs(first.y - last.y) < 20, JSON.stringify([first, last]));
    await page.keyboard.press("Escape");
    await sheet(page).waitFor({ state: "detached" });
  } finally { await done(); }
  const calm = await visit({ stale: true, scanMs: 700, planMs: 300 }, { reducedMotion: "reduce" });
  try {
    await watchSheets(calm.page);
    for (let n = 0; n < 3; n++) {
      await dock(calm.page).locator(".btn.ink").click();
      await sheet(calm.page).waitFor();
      await calm.page.keyboard.press("Escape");
      assert.equal(await calm.page.evaluate(() => new Promise((next) => requestAnimationFrame(() => next(document.querySelectorAll("dialog, .veil").length)))), 0);
    }
    assert.deepEqual(await calm.page.evaluate(() => window.moves), []);
    await calm.page.getByText("可以放心清理").waitFor(); // and the scan that had made way goes on
  } finally { await calm.done(); }
});

test("icon buttons and choices give a little when pressed, and the press still counts at their very edge", async () => {
  const { page, server, done } = await visit({}, { path: "#settings" });
  const scale = (target) => target.evaluate((e) => new DOMMatrix(getComputedStyle(e).transform).a);
  try {
    const add = page.getByRole("button", { name: "移除 /Volumes/work" }), dark = page.getByRole("radio", { name: "深色" });
    for (const [button, to, call] of [[dark, 0.96, "settings"], [add, 0.92, "roots"]]) {
      await button.scrollIntoViewIfNeeded();
      await page.waitForTimeout(150);
      const { left, top, height } = await button.evaluate((e) => e.getBoundingClientRect().toJSON());
      const calls = server.calls.length;
      await page.mouse.move(left + 0.4, top + height / 2);
      assert.equal(await scale(button), 1);
      await page.mouse.down();
      await page.waitForFunction(([e, to]) => Math.abs(new DOMMatrix(getComputedStyle(e).transform).a - to) < 0.001, [await button.elementHandle(), to], { timeout: 2000 });
      await page.mouse.up();
      await page.waitForTimeout(100);
      assert.deepEqual(server.calls.slice(calls).map((c) => c.name), [call], `a press at the edge of ${call} was lost`);
    }
    const seconds = await page.locator(".tool, .seg button").evaluateAll((all) => [...new Set(all.map((e) => { const s = getComputedStyle(e), n = s.transitionProperty.split(", ").indexOf("transform"); return s.transitionDuration.split(", ")[n]; }))]);
    assert.deepEqual(seconds, ["0.12s"]);
  } finally { await done(); }
  // One that is off does not answer, and with reduced motion none does.
  const off = await visit({ scanned: false, scanMs: 60000 });
  try {
    const again = off.page.getByRole("button", { name: "重新扫描" });
    await off.page.locator(".top.busy").waitFor();
    const at = await middle(again);
    await off.page.mouse.move(at.x, at.y);
    await off.page.mouse.down();
    await off.page.waitForTimeout(200);
    assert.equal(await scale(again), 1);
    await off.page.mouse.up();
  } finally { await off.done(); }
  const calm = await visit({}, { path: "#settings", reducedMotion: "reduce" });
  try {
    for (const button of [calm.page.getByRole("radio", { name: "深色" }), calm.page.getByRole("button", { name: "移除 /Volumes/work" })]) {
      const at = await middle(button);
      await calm.page.mouse.move(at.x, at.y);
      await calm.page.mouse.down();
      await calm.page.waitForTimeout(100);
      assert.equal(await scale(button), 1);
      await calm.page.mouse.move(4, 300);
      await calm.page.mouse.up();
    }
  } finally { await calm.done(); }
});
