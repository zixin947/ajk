// A star on GitHub: asked for once a clean-up has freed enough, and always to
// be had in the settings. Nothing goes online before somebody presses it.
import test from "node:test";
import assert from "node:assert/strict";
import { card, dock, everywhere, narrow, sheet, still, visit, widen } from "./browser.mjs";
import { branches, fixture } from "./mock.mjs";

const LINE = ".star-ask", line = (page) => page.locator(`${LINE}.open`), row = (page) => page.locator(".setting.star");
const press = (page, name) => line(page).getByRole("button", { name, exact: true });
// One project with a folder of each of these sizes. The first is ticked.
const sizes = (...all) => all.map((bytes, n) => ({ ...fixture()[0], id: `s${n}`, path: `/Users/sam/code/storefront/${n ? `part${n}/` : ""}node_modules`, size: { bytes, status: "complete" }, defaultSelected: !n }));
const SAVED = 7.4e9, items = () => sizes(SAVED, 2.1e9);
const clean = async (page) => { await dock(page).locator(".btn.ink").click(); await sheet(page).locator(".danger").click(); await page.locator(".summary.finished").waitFor(); await still(page); };
const sent = (server) => server.calls.filter((c) => c.name === "star").map((c) => c.body);
const lit = (at) => at.locator(".mark-star.lit").count();
const go = (page, name) => page.evaluate((name) => { location.hash = name; }, name);
const tickAll = async (page) => { await page.locator(".summary.finished").getByRole("button", { name: "完成" }).click(); await card(page, "junk").locator(".box").first().click(); };

async function open(t, options = {}, view) {
  const it = await visit({ items: items(), star: {}, ...options }, view);
  t.after(it.done);
  return it;
}

test("after a clean-up that freed a gigabyte or more, one line under the result asks for a star", async (t) => {
  const { page, server } = await open(t);
  assert.equal(await line(page).count(), 0, "not before");
  await page.evaluate(() => { window.focused = []; document.addEventListener("focusin", (e) => window.focused.push(Boolean(e.target.closest(".star-ask")))); });
  await clean(page);
  assert.match(await line(page).innerText(), /^腾出了 7\.4 GB。觉得有用的话，点个 star？\s*点个 star\s*不用了$/);
  assert.equal(await page.locator("dialog[open], .toast").count(), 0, "nothing in the way");
  assert.ok(!(await page.evaluate(() => window.focused.includes(true) || document.activeElement.closest(".star-ask"))), "the keyboard stays where it was");
  const at = await page.evaluate(() => [".summary", ".star-ask", ".lists"].map((s) => { const b = document.querySelector(s).getBoundingClientRect(); return [b.top, b.bottom]; }));
  assert.ok(at[0][1] <= at[1][0] && at[1][1] <= at[2][0], `under the result, over the list: ${JSON.stringify(at)}`);
  assert.deepEqual(sent(server), [], "nothing is sent without a press");
});

test("a gigabyte is a thousand million bytes, counted by what was really freed", async (t) => {
  for (const [bytes, asks] of [[1e9, 1], [999_999_999, 0], [1e6, 0]]) {
    const { page } = await open(t, { items: sizes(bytes) });
    await clean(page);
    assert.equal(await line(page).count(), asks, String(bytes));
  }
  // The list said 7.4 GB, but shared with others: hardly any of it came back.
  const { page } = await open(t, { freed: { s0: 300e6 } });
  await clean(page);
  assert.equal(await line(page).count(), 0);
});

test("an older backend, or another system, says nothing of a star, and neither does the page", async (t) => {
  for (const platform of ["darwin", "windows"]) {
    const { page, server } = await open(t, { star: null, platform });
    await clean(page);
    assert.equal(await line(page).count(), 0, platform);
    assert.doesNotMatch(await page.locator("main").innerText(), /star/i);
    await go(page, "settings");
    await page.getByRole("heading", { name: "关于" }).waitFor();
    assert.equal(await row(page).count(), 0);
    assert.doesNotMatch(await page.locator("main").innerText(), /star/i);
    assert.deepEqual(sent(server), []);
  }
});

test("whoever starred it, or said no, is not asked", async (t) => {
  for (const star of [{ starred: true }, { dismissed: true }, { starred: true, dismissed: true }]) {
    const { page } = await open(t, { star });
    await clean(page);
    assert.equal(await line(page).count(), 0, JSON.stringify(star));
  }
});

test("a clean-up that failed in part, stopped, or only took branches does not ask", async (t) => {
  const two = () => items().map((i) => ({ ...i, defaultSelected: true }));
  for (const [what, options] of Object.entries({ failed: { items: two(), fail: ["s1"] }, half: { items: two(), stuck: { s1: { path: "/Users/sam/code/storefront/.x" } } } })) {
    const { page } = await open(t, options);
    await clean(page);
    assert.match(await page.locator(".summary").innerText(), /7\.4\s*GB/, what);
    assert.equal(await line(page).count(), 0, what);
  }
  const stopped = await open(t, { items: two(), stepMs: 1500 });
  await dock(stopped.page).locator(".btn.ink").click();
  await sheet(stopped.page).locator(".danger").click();
  await stopped.page.locator(".summary.working").getByText("1 / 2 项").waitFor();
  assert.equal(await line(stopped.page).count(), 0, "not while it runs");
  Object.assign(stopped.server.state.run, { status: "error", error: "清理中途停止: x" });
  stopped.server.state.rev++;
  await stopped.page.locator(".summary.finished").getByText("清理中途停止").waitFor();
  await still(stopped.page);
  assert.equal(await line(stopped.page).count(), 0, "stopped early");

  const { page } = await open(t, { items: sizes(SAVED).map((i) => ({ ...i, defaultSelected: false })), twigs: branches() });
  await card(page, "branches").locator(".box").first().click();
  await dock(page).locator(".btn.ink").click();
  await sheet(page).locator(".btn:is(.danger, .ink)").click();
  await page.locator(".summary.finished").waitFor();
  await still(page);
  assert.equal(await line(page).count(), 0, "branches take no space");
});

test("one that was only skipped is no failure, so what went can still be asked about", async (t) => {
  const { page } = await open(t, { items: items().map((i) => ({ ...i, defaultSelected: true })), skip: ["s1"] });
  await clean(page);
  assert.match(await line(page).innerText(), /7\.4 GB/);
});

test("automatic clean-ups, undo and what is in the history never ask", async (t) => {
  const { page, server } = await open(t);
  server.state.history.unshift({ runId: "auto", time: new Date().toISOString(), bytes: 9e9, success: 4, failed: 0, complete: true, undoable: true, trigger: "auto" });
  server.state.rev++;
  await go(page, "history");
  await page.getByText("9.0 GB").first().waitFor();
  await page.getByRole("button", { name: "撤销" }).first().click();
  await page.waitForFunction(() => document.querySelectorAll(".undo").length < 2);
  assert.equal(await page.locator(LINE).count(), 0);
  await go(page, "clean");
  await page.locator(".dock-in").waitFor();
  await still(page);
  assert.equal(await line(page).count(), 0);
  // One that was over before the page was opened is history too.
  await clean(page);
  await line(page).waitFor();
  await page.reload();
  await page.locator(".summary.finished").waitFor();
  await still(page);
  assert.equal(await line(page).count(), 0);
  assert.deepEqual(sent(server), []);
});

test("pressing it stars once, says thanks in the same place, and goes away", async (t) => {
  const { page, server } = await open(t, { starMs: 900 });
  await clean(page);
  const button = press(page, "点个 star");
  assert.equal(await lit(line(page)), 0);
  await button.dblclick();
  await press(page, "正在点…").waitFor();
  assert.equal(await press(page, "正在点…").getAttribute("aria-disabled"), "true");
  await press(page, "正在点…").click({ force: true });
  await line(page).getByText("已点 star，谢谢").waitFor();
  assert.deepEqual(sent(server), [{ action: "star" }], "once, however often it was pressed, and with no address");
  assert.equal(await line(page).getByRole("button").count(), 0);
  assert.equal(await lit(line(page)), 1);
  await page.waitForTimeout(1500);
  assert.equal(await line(page).count(), 1, "long enough to read");
  await line(page).waitFor({ state: "detached", timeout: 6000 }).catch(() => {});
  assert.equal(await line(page).count(), 0);
  // Done is done: the settings know, and the next clean-up does not ask.
  await go(page, "settings");
  await row(page).getByText("已点 star，谢谢").waitFor();
  await go(page, "clean");
  await tickAll(page);
  await clean(page);
  assert.equal(await line(page).count(), 0);
  assert.equal(sent(server).length, 1);
});

test("when gh cannot do it, the page on GitHub is offered, and only opened by a press of its own", async (t) => {
  const { page, server } = await open(t, { gh: false, starMs: 0 });
  await clean(page);
  await press(page, "点个 star").click({ clickCount: 3, delay: 30 });
  await press(page, "打开 GitHub").waitFor();
  assert.match(await line(page).innerText(), /没能直接点上，可以去 GitHub 网页上点。/);
  assert.equal(await press(page, "点个 star").count(), 0);
  assert.equal(await lit(line(page)), 0);
  await page.waitForTimeout(300);
  assert.deepEqual(sent(server), [{ action: "star" }], "no page opens by itself, not even for a quick double click");
  await press(page, "打开 GitHub").click();
  await page.waitForFunction((s) => !document.querySelector(s + ".open"), LINE);
  assert.deepEqual(sent(server), [{ action: "star" }, { action: "open" }]);
  await tickAll(page);
  await clean(page);
  assert.equal(await line(page).count(), 0, "it is up to them now");
});

// Presses in one place, so many ms apart, counted the way the system counts a double click.
async function series(page, target, ms, count) {
  await target.scrollIntoViewIfNeeded();
  const at = await target.boundingBox();
  await page.evaluate(() => { window.loose ??= document.addEventListener("click", (e) => { if (e.detail > 1) window.loose.push(e.target.textContent); }) || []; });
  await page.mouse.move(at.x + at.width - 14, at.y + at.height / 2);
  for (let n = 1; n <= count; n++) { await page.mouse.down({ clickCount: n }); await page.mouse.up({ clickCount: n }); await page.waitForTimeout(n < count ? ms : 700); }
}
const places = {
  "under the result": [{}, async (page) => { await clean(page); return line(page); }],
  "in the settings": [{ path: "#settings" }, async (page) => { await row(page).waitFor(); return row(page); }],
};
for (const [where, [view, show]] of Object.entries(places)) for (const count of [2, 3]) {
  test(`${count} quick presses are one, ${where}, however far apart the system lets them be`, async (t) => {
    await Promise.all([60, 460, 490].map(async (ms) => {
      const { page, server } = await open(t, { gh: false, starMs: 0 }, view), at = await show(page), button = (name) => at.getByRole("button", { name, exact: true }), says = `${ms} ms apart`;
      const star = { action: "star" }, web = { action: "open" };
      await series(page, button("点个 star"), ms, count);
      await button("打开 GitHub").waitFor();
      assert.deepEqual([sent(server), server.state.star.dismissed], [[star], false], says);
      await series(page, button("打开 GitHub"), ms, count); // after a rest it is a press of its own
      assert.deepEqual([sent(server), server.state.star.dismissed], [[star, web], true], says);
      assert.deepEqual(await page.evaluate(() => window.loose), [], `${says}: nothing that moved to this place was pressed`);
    }));
  });
}

test("no thanks said twice is said once, and presses nothing that takes its place", async (t) => {
  await Promise.all([60, 460, 490].map(async (ms) => {
    const { page, server } = await open(t);
    await clean(page);
    await series(page, press(page, "不用了"), ms, 3);
    assert.equal(await line(page).count(), 0);
    assert.deepEqual(sent(server), [{ action: "dismiss" }]);
    assert.deepEqual(await page.evaluate(() => window.loose), [], `${ms} ms apart`);
    const box = card(page, "junk").locator(".box").first(); // a double click elsewhere is nobody's business
    await box.dblclick();
    assert.equal((await page.evaluate(() => window.loose)).length > 0, true);
  }));
});

test("a key held down presses once, also when its button is gone", async (t) => {
  for (const [name, action, options] of [["不用了", "dismiss", {}], ["点个 star", "star", {}]]) {
    const { page, server } = await open(t, options);
    await clean(page);
    await press(page, name).focus();
    for (let n = 0; n < 14; n++) { await page.keyboard.down("Enter"); await page.waitForTimeout(60); }
    assert.equal(await page.evaluate(() => document.activeElement.textContent), "完成");
    assert.equal(await page.locator(".summary.finished").count(), 1, "the button that has the keyboard now was not pressed");
    await page.keyboard.up("Enter");
    assert.deepEqual(sent(server), [{ action }]);
    await page.keyboard.press("Enter");
    await page.locator(".summary.finished").waitFor({ state: "detached" });
  }
});

test("the list below stays where it is when the thanks take the place of the buttons, and the bar at the foot stays on top", async (t) => {
  for (const [width, lang, by = 0] of [[1080, "zh"], [640, "en"], [320, "en"], [320, "en", 0.25]]) {
    const { page } = await open(t, { lang, starMs: 700 }, { viewport: { width, height: 740 } });
    await widen(page, by);
    await clean(page);
    const top = () => page.locator(".lists").evaluate((list) => list.getBoundingClientRect().top + document.querySelector("main").scrollTop);
    const before = await top();
    await line(page).locator(".btn").first().click();
    await line(page).locator(".going").waitFor();
    assert.equal(await top(), before, `${lang} ${width} ${by}, under way`);
    await line(page).locator(".lit").waitFor();
    await still(page);
    assert.equal(await top(), before, `${lang} ${width} ${by}`);
    // In a window so low that the bar lies over the choices of the list, they are under it.
    const button = page.locator(".listbar .seg button").first(), bar = page.locator(".dock");
    await page.setViewportSize({ width, height: Math.round((await button.boundingBox()).y + (await bar.boundingBox()).height - 12) });
    const [at, on] = await button.evaluate((e) => { const b = e.getBoundingClientRect(); return [b.top - document.querySelector(".dock").getBoundingClientRect().top, Boolean(document.elementFromPoint(b.left + b.width / 2, b.top + b.height / 2)?.closest(".dock"))]; });
    assert.ok(at > 0 && at < 40 && on, `${lang} ${width}: ${at}, ${on}`);
  }
});

test("no thanks means never again", async (t) => {
  const { page, server } = await open(t);
  await clean(page);
  await press(page, "不用了").click();
  await page.waitForFunction((s) => !document.querySelector(s + ".open"), LINE);
  assert.deepEqual(sent(server), [{ action: "dismiss" }]);
  await tickAll(page);
  await clean(page);
  assert.equal(await line(page).count(), 0);
  // Asking is over, but the settings still have it for whoever changes their mind.
  await go(page, "settings");
  await row(page).getByRole("button", { name: "点个 star" }).waitFor();
});

test("leaving without an answer is no refusal: gone for this clean-up, back after the next", async (t) => {
  for (const leave of ["history", "done"]) {
    const { page, server } = await open(t);
    await clean(page);
    await line(page).waitFor();
    if (leave === "history") {
      await go(page, "history");
      await page.locator(".past").first().waitFor();
      await go(page, "clean");
      await page.locator(".summary.finished").waitFor();
      await still(page);
      assert.equal(await line(page).count(), 0, "once for each clean-up");
    } else server.state.rev++; // something else changed: it stays while nobody leaves
    if (leave === "done") { await page.waitForTimeout(4500); assert.equal(await line(page).count(), 1); }
    await tickAll(page);
    await still(page);
    assert.equal(await line(page).count(), 0, leave);
    await clean(page);
    assert.match(await line(page).innerText(), /2\.1 GB/, leave);
    assert.deepEqual(sent(server), []);
  }
});

test("someone who leaves while it is under way still learns how it went", async (t) => {
  for (const [gh, words] of [[true, "已点 star，谢谢"], [false, "没能点上 star，可以在设置里再试"]]) {
    const { page } = await open(t, { gh, starMs: 1500 });
    await clean(page);
    await press(page, "点个 star").click();
    await go(page, "history");
    await page.locator(".toast", { hasText: words }).waitFor({ timeout: 4000 });
    await go(page, "clean");
    await page.locator(".summary.finished").waitFor();
    await still(page);
    assert.equal(await line(page).count(), 0);
  }
});

test("if AJK itself does not answer, it says so and the button is there again", async (t) => {
  const { page, server } = await open(t, { broken: true });
  await clean(page);
  await press(page, "点个 star").click();
  await page.locator(".toast.bad").waitFor();
  await press(page, "点个 star").waitFor();
  await press(page, "不用了").click();
  await page.waitForFunction(() => document.querySelectorAll(".toast.bad").length === 2);
  assert.equal(await line(page).count(), 1, "nothing was remembered, so it is not put away either");
  assert.equal(server.state.star.dismissed, false);

  const shut = await open(t, { gh: false, web: false }, { path: "#settings" });
  await row(shut.page).getByRole("button", { name: "点个 star" }).click();
  await row(shut.page).getByRole("button", { name: "打开 GitHub" }).click();
  await shut.page.locator(".toast.bad").waitFor();
  await row(shut.page).getByRole("button", { name: "打开 GitHub" }).waitFor();
});

test("the keyboard gets through it, holding Enter presses once, and focus is never lost", async (t) => {
  const { page, server } = await open(t, { gh: false });
  await clean(page);
  const on = () => page.evaluate(() => document.activeElement.textContent);
  await page.locator(".summary.finished").getByRole("button", { name: "完成" }).focus();
  await page.keyboard.press("Tab");
  assert.equal(await on(), "点个 star");
  await page.keyboard.press("Tab");
  assert.equal(await on(), "不用了");
  await page.keyboard.press("Shift+Tab");
  for (let n = 0; n < 12; n++) { await page.keyboard.down("Enter"); await page.waitForTimeout(70); } // held down it repeats
  await page.keyboard.up("Enter");
  await press(page, "打开 GitHub").waitFor();
  assert.deepEqual(sent(server), [{ action: "star" }]);
  assert.equal(await on(), "打开 GitHub", "the same button, with a new name");
  await page.keyboard.press("Tab");
  assert.equal(await on(), "不用了");
  await page.keyboard.press("Space");
  await page.waitForFunction((s) => !document.querySelector(s + ".open"), LINE);
  assert.deepEqual(sent(server), [{ action: "star" }, { action: "dismiss" }]);
  assert.equal(await on(), "完成", "back to the button of the result");
  await page.keyboard.press("Tab");
  assert.ok(!(await page.evaluate(() => document.activeElement.closest(".star-ask"))), "nothing to reach in a line that is gone");

  const other = await open(t);
  await clean(other.page);
  await press(other.page, "点个 star").focus();
  await other.page.keyboard.press("Enter");
  await line(other.page).getByText("已点 star，谢谢").waitFor();
  assert.equal(await other.page.evaluate(() => document.activeElement.textContent), "完成");
});

test("a screen reader hears each change, and only the words", async (t) => {
  const { page } = await open(t, { gh: false });
  // It is there from the start: what is put in later is read out, a line that comes with its words may not be.
  await page.evaluate((s) => {
    const live = document.querySelector(s + " [aria-live]");
    window.heard = [];
    window.live = live;
    new MutationObserver(() => { if (!live.closest("[inert]") && live.textContent) window.heard.push(live.textContent); }).observe(live, { childList: true, characterData: true, subtree: true });
  }, LINE);
  assert.equal(await page.evaluate(() => window.live.getAttribute("aria-live") + window.live.textContent), "polite");
  await clean(page);
  await press(page, "点个 star").click();
  await press(page, "打开 GitHub").waitFor();
  assert.deepEqual(await page.evaluate(() => window.heard), ["腾出了 7.4 GB。觉得有用的话，点个 star？", "没能直接点上，可以去 GitHub 网页上点。"]);
  assert.equal(await page.evaluate(() => window.live.isConnected && !window.live.querySelector("button")), true, "the same place all along, without the buttons");

  const { page: settings } = await open(t, {}, { path: "#settings" });
  await row(settings).waitFor();
  await settings.evaluate(() => { const live = document.querySelector(".setting.star [aria-live=polite]"); window.heard = []; new MutationObserver(() => window.heard.push(live.textContent)).observe(live, { childList: true, characterData: true, subtree: true }); });
  await row(settings).getByRole("button", { name: "点个 star" }).click();
  await row(settings).getByText("已点 star，谢谢").waitFor();
  assert.deepEqual(await settings.evaluate(() => window.heard), ["已点 star，谢谢"]);
});

test("the star lights up with one small move, and without any when motion is reduced", async (t) => {
  for (const reducedMotion of ["no-preference", "reduce"]) {
    const { page } = await open(t, {}, { reducedMotion });
    await clean(page);
    await page.evaluate((s) => {
      window.moved = [];
      const real = Element.prototype.animate;
      Element.prototype.animate = function (...all) { if (this.closest(s)) window.moved.push(all[1].duration); return real.apply(this, all); };
    }, LINE);
    await press(page, "点个 star").click();
    await line(page).getByText("已点 star，谢谢").waitFor();
    assert.equal(await lit(line(page)), 1);
    const moved = await page.evaluate(() => window.moved);
    if (reducedMotion === "reduce") assert.deepEqual(moved, []);
    else assert.ok(moved.length > 0 && moved.every((ms) => ms <= 500), JSON.stringify(moved));
  }
});

test("the settings have a quiet one that works the same, whatever was said before", async (t) => {
  for (const star of [{}, { dismissed: true }]) {
    const { page, server } = await open(t, { star, starMs: 700 }, { path: "#settings" });
    const own = row(page);
    assert.match(await own.innerText(), /^在 GitHub 点个 star\s*点了才联网，用的是这台电脑上已登录的 gh。没有的话可以去网页上点。\s*点个 star$/);
    assert.equal(await lit(own), 0);
    await own.getByRole("button").dblclick();
    assert.equal(await own.getByRole("button", { name: "正在点…" }).getAttribute("aria-disabled"), "true");
    await own.getByText("已点 star，谢谢").waitFor();
    assert.equal(await own.getByRole("button").count(), 0, "it cannot be pressed again");
    assert.equal(await lit(own), 1);
    assert.deepEqual(sent(server), [{ action: "star" }]);
  }
  const done = await open(t, { star: { starred: true } }, { path: "#settings" });
  assert.match(await row(done.page).innerText(), /^已点 star，谢谢$/);
  assert.equal(await row(done.page).getByRole("button").count(), 0);
});

test("in the settings too the page is only opened when asked, and then it is as before", async (t) => {
  const { page, server } = await open(t, { gh: false }, { path: "#settings" });
  const own = row(page), button = (name) => own.getByRole("button", { name, exact: true });
  await button("点个 star").focus();
  await page.keyboard.press("Enter");
  await button("打开 GitHub").waitFor();
  assert.match(await own.innerText(), /没能直接点上，可以去 GitHub 网页上点。/);
  assert.equal(await page.evaluate(() => document.activeElement.textContent), "打开 GitHub");
  assert.deepEqual(sent(server), [{ action: "star" }]);
  await page.waitForTimeout(500);
  await page.keyboard.press("Enter");
  await button("点个 star").waitFor();
  assert.deepEqual(sent(server), [{ action: "star" }, { action: "open" }]);
  // Someone who has signed in to gh meanwhile gets another go.
  await button("点个 star").click();
  await button("打开 GitHub").waitFor();
  await go(page, "history");
  await page.locator(".past").first().waitFor();
  await go(page, "settings");
  await button("点个 star").waitFor();
});

test("an answer given in another window counts here at once", async (t) => {
  const { page, server } = await open(t);
  await clean(page);
  await line(page).waitFor();
  server.state.star = { starred: false, dismissed: true };
  server.state.rev++;
  await page.waitForFunction((s) => !document.querySelector(s + ".open"), LINE, { timeout: 6000 });
});

// Letters wider than any font is known to have them, so that a few pixels never decide.
// Every word is there in full, and stays inside the lines around it.
async function roomy(page, box, lang) {
  if (await page.evaluate(() => document.documentElement.dataset.theme === "dark")) return; // colours take no room
  for (const by of [0.15, 0.2, 0.25, 0.3]) for (const width of [320, 360, 640]) {
    await widen(page, by);
    await narrow(page);
    await page.setViewportSize({ width, height: 740 });
    await still(page);
    const faults = await box.evaluate((root) => {
      const main = document.querySelector("main"), card = root.querySelector(".star-line") || root, edge = card.getBoundingClientRect(), pad = parseFloat(getComputedStyle(card).paddingRight), bad = [];
      if (main.scrollWidth > main.clientWidth) bad.push("the page is too wide");
      for (const e of root.querySelectorAll("p, .what, .name, .hint, .controls, .btn, .btn span, .mark-star")) {
        const at = e.getBoundingClientRect();
        if (!at.width) continue;
        if (getComputedStyle(e).display !== "inline" && e.scrollWidth > e.clientWidth + 1) bad.push(`cut: ${e.textContent}`);
        if (at.left < edge.left - 0.5 || at.right > edge.right - pad + 0.5 || at.bottom > edge.bottom + 0.5) bad.push(`out: ${e.textContent || "the star"}`);
      }
      return bad;
    });
    assert.deepEqual(faults, [], `${lang} ${width} letters ${by} wider`);
  }
}

const steps = {
  ask: [{}, async () => {}, { zh: /7\.4 GB。觉得有用的话/, en: /You just got 7\.4 GB back/ }],
  waiting: [{ starMs: 60000 }, (page) => line(page).locator(".btn").first().click(), { zh: /正在点…/, en: /Starring…/ }],
  failed: [{ gh: false }, async (page) => { await line(page).locator(".btn").first().click(); await line(page).getByRole("button", { name: /^(打开|Open) GitHub$/ }).waitFor(); }, { zh: /没能直接点上/, en: /did not go through/ }],
  thanks: [{}, async (page) => { await line(page).locator(".btn").first().click(); await line(page).locator(".lit").waitFor(); }, { zh: /已点 star，谢谢/, en: /Starred\. Thank you/ }],
};
for (const [name, [options, step, words]] of Object.entries(steps)) {
  test(`the line fits at every width, in both languages and themes: ${name}`, async () => {
    await everywhere({ items: items(), star: {}, ...options }, async (page, lang) => {
      if (name === "thanks") await page.evaluate(() => { const real = setTimeout; window.setTimeout = (f, ms, ...rest) => real(f, ms > 3000 && ms < 4500 ? ms * 20 : ms, ...rest); }); // it would be gone before all widths were seen
      await clean(page);
      await step(page);
      assert.match(await line(page).innerText(), words[lang]);
      return line(page);
    }, roomy);
  });
}

// The mark in the top bar slides to where the narrow bar has it. On its way it may
// stick out, and what is measured then is of no window that stands still.
test("a window of another size is only measured once all has come to rest", async (t) => {
  const { page } = await open(t, { lang: "en" });
  await go(page, "settings");
  await row(page).waitFor();
  await widen(page, 0.1);
  await still(page);
  await page.setViewportSize({ width: 320, height: 740 });
  await still(page);
  const [bar, mark] = await page.evaluate(() => [".nav", ".nav .thumb"].map((s) => document.querySelector(s).getBoundingClientRect().right));
  assert.ok(mark <= bar, `${mark} ${bar}`);
});

test("the row in the settings fits everywhere, before, meanwhile, after and when it did not work", async () => {
  const tap = (page) => row(page).locator(".btn").click();
  for (const [options, step] of [[{ star: {} }], [{ star: {}, starMs: 60000 }, tap], [{ star: { starred: true } }], [{ star: {}, gh: false }, async (page) => { await tap(page); await row(page).getByRole("button", { name: /^(打开|Open) GitHub$/ }).waitFor(); }]]) {
    await everywhere(options, async (page) => {
      await go(page, "settings");
      await row(page).waitFor();
      await step?.(page);
      return row(page);
    }, roomy);
  }
});
