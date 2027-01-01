// What only Windows has: what agents left behind, and the deep check of a folder.
import test from "node:test";
import assert from "node:assert/strict";
import { dock, endpoint, engine, sheet, still, visit, watchCopies } from "./browser.mjs";
import { branches, deepResult, leftResult, richer } from "./mock.mjs";

// The deep check is for Windows, where paths look like this.
const there = (path) => (path.startsWith("/") ? "C:" + path.replaceAll("/", "\\") : path);
const windows = (deep, more) => ({ platform: "windows", items: richer().map((i) => ({ ...i, path: there(i.path), project: { ...i.project, root: there(i.project.root) } })), deep, ...more });
const units = (page) => page.locator(".twin:not(.all)");
const asks = (server) => server.calls.filter((c) => c.name.startsWith("deep/")).map((c) => c.body);

test("away from Windows there is no word of a deep check, and nobody asks for one", async () => {
  const { page, server, done } = await visit({ items: richer() }, { path: "#deep" });
  try {
    assert.equal(await page.evaluate(() => location.hash), "#clean");
    await page.locator(".group-head", { hasText: "storefront" }).click();
    await page.locator(".group.open .item").first().waitFor();
    assert.equal(await page.locator(".tail, .deep, [data-row=deep]").count() + await page.getByText("深入检查").count(), 0);
    assert.deepEqual(server.calls, []);
  } finally { await done(); }
});

test("a deep check starts from a project, can be left, and is asked about only while it works", async () => {
  const deep = { held: true };
  const { page, server, done } = await visit(windows(deep));
  try {
    await page.locator(".group-head", { hasText: "storefront" }).click();
    await page.getByRole("button", { name: "深入检查这个文件夹" }).click();
    await page.getByRole("progressbar", { name: "正在检查 storefront" }).waitFor();
    assert.deepEqual(asks(server), [{ path: "C:\\Users\\sam\\code\\storefront" }]);
    assert.equal(await page.getByRole("radio", { name: "清理" }).getAttribute("aria-checked"), "true", "it belongs to the clean-up page");
    await page.getByRole("button", { name: "返回清理" }).click();
    const card = page.locator("[data-row=deep]");
    await card.getByText("正在检查 storefront").waitFor();
    deep.held = false;
    await card.getByText("有 6 项存了两份").waitFor();
    const asked = () => server.calls.filter((c) => c.name === "deep").length, before = asked();
    await page.waitForTimeout(1300);
    assert.equal(asked(), before, "a finished check is left in peace");
    await card.getByRole("button", { name: "查看结果" }).click();
    await page.getByText("storefront 里多出来的内容").waitFor();
    assert.equal(await page.locator(".figure").textContent(), "2.2GB");
  } finally { await done(); }
});

test("any folder can be typed in, also where nothing was found", async () => {
  const { page, server, done } = await visit(windows({ readMs: 100 }, { items: [] }));
  try {
    await page.locator("[data-row=deep]").getByRole("button", { name: "选择文件夹…" }).click();
    const field = page.getByRole("textbox", { name: "文件夹路径" });
    await field.fill("素材");
    await field.press("Enter");
    await page.locator(".toast.bad", { hasText: "请输入完整的文件夹路径" }).waitFor();
    assert.equal(await field.inputValue(), "素材", "it can be put right");
    assert.equal(await field.evaluate((e) => e === document.activeElement), true);
    await field.fill('"D:/素材 整理/"');
    await field.press("Enter");
    await page.getByText("素材 整理 里多出来的内容").waitFor();
    assert.equal(asks(server).at(-1).path, "D:\\素材 整理");
    await page.getByRole("button", { name: "检查别的文件夹" }).click();
    assert.equal(await page.locator(".card .setting").count(), 4, "the field and three known folders");
    await page.getByRole("button", { name: "返回结果" }).click();
    await units(page).first().waitFor();
  } finally { await done(); }
});

test("a cancelled deep check says so and leaves nothing behind", async () => {
  const { page, server, done } = await visit(windows({ readMs: 60000 }), { path: "#deep" });
  try {
    await page.getByRole("textbox").fill("J:\\素材整理");
    await page.getByRole("textbox").press("Enter");
    await page.locator(".progress.endless").waitFor();
    await page.getByRole("button", { name: "取消" }).click();
    await page.locator(".toast", { hasText: "检查已取消，没有改动任何文件" }).waitFor();
    await page.getByText("检查哪个文件夹").waitFor();
    assert.equal(await page.locator(".progress").count(), 0);
    assert.deepEqual(server.calls.at(-1), { name: "deep/cancel", body: {} });
  } finally { await done(); }
});

test("an answer from before the check began does not end it", async () => {
  const { page, done } = await visit(windows({ readMs: 60000 }));
  try {
    let first = true;
    await page.route(endpoint("deep"), async (route) => {
      const late = first && (first = false, true), answer = await route.fetch();
      if (late) await new Promise((next) => setTimeout(next, 700));
      await route.fulfill({ response: answer });
    });
    await page.evaluate(() => { location.hash = "deep"; });
    await page.locator("[data-row=deep]").waitFor({ state: "detached" });
    await page.evaluate(() => { document.querySelector("#deep-path").value = "J:\\\\素材"; document.querySelector(".adder").requestSubmit(); });
    await page.locator(".deep .progress").waitFor();
    await page.waitForTimeout(1000);
    assert.equal(await page.locator(".deep .progress").count(), 1);
    await page.unrouteAll({ behavior: "ignoreErrors" }); // the page asks on, and closing it would cut an answer off
  } finally { await done(); }
});

test("nothing is ticked beforehand, and both sides are named before anything goes", async () => {
  const { page, server, done } = await visit(windows({ state: deepResult(), refused: { u3: "检查后有改动" } }), { path: "#deep" });
  try {
    await units(page).first().waitFor();
    assert.equal(await page.locator(".deep input:checked").count(), 0);
    assert.equal(await page.getByRole("button", { name: "放进回收站…" }).isDisabled(), true);
    const first = units(page).first();
    assert.match(await first.textContent(), /留下原始安装包／海岸篇：灯塔与姐妹\\第一部与第二部.*留下的那份更早就在这里.*有 8 处提到它，如 旧工作区\\logs/);
    await first.getByRole("button", { name: "再看几处" }).click();
    await first.getByText("旧工作区\\notes.md:4").waitFor();
    await page.locator(".all input").click();
    assert.match(await dock(page).textContent(), /已选 3 项/);
    await page.getByRole("button", { name: "放进回收站…" }).click();
    await sheet(page).getByText("把 3 项放进回收站，共 2.2 GB？").waitFor();
    assert.equal(await page.evaluate(() => document.activeElement.textContent), "取消", "Return must not start it");
    const words = await sheet(page).textContent();
    assert.match(words, /清空回收站后才会/);
    assert.match(words, /1 项在别处被提到.*不代表没有程序在用/);
    assert.deepEqual(await sheet(page).locator(".pairs li").nth(1).locator(".path").allTextContents(), ["删掉录像清单-第二版-60帧.rar", "留下录像清单-第二版-60帧"]);
    await sheet(page).locator(".danger").click();
    await page.locator(".summary .label.good", { hasText: "已放进回收站" }).waitFor();
    assert.deepEqual(asks(server).at(-1), { id: "D1", picks: ["u1", "u2", "u3"].map((id) => ({ id, side: "path" })) });
    assert.match(await page.locator(".failures").textContent(), /1 项没有动转场练习.*检查后有改动/);
    assert.equal(await units(page).nth(0).locator("input").count(), 0, "what is gone cannot be picked again");
    assert.match(await units(page).nth(0).textContent(), /已放进回收站/);
    assert.match(await units(page).nth(2).textContent(), /没有动：检查后有改动/);
    assert.equal(await units(page).nth(2).locator("input").isEnabled(), true);
    assert.equal(await page.locator(".deep input:checked").count(), 0, "and nothing stays ticked");
  } finally { await done(); }
});

test("where nobody can tell, one side goes or neither, never both", async () => {
  const { page, server, done } = await visit(windows({ state: deepResult() }), { path: "#deep" });
  try {
    const pair = page.locator(".duo").nth(1), box = (n) => pair.locator("input").nth(n);
    assert.equal(await page.locator(".duo").nth(2).locator("input").count(), 1);
    await page.locator(".duo").nth(2).getByText("只能留下").waitFor();
    await box(0).focus();
    await page.keyboard.press("Space");
    assert.deepEqual([await box(0).isChecked(), await box(1).isChecked()], [true, false]);
    await box(1).click();
    assert.deepEqual([await box(0).isChecked(), await box(1).isChecked()], [false, true]);
    assert.match(await pair.locator(".twin").first().textContent(), /留下34\.2 MB$/);
    await box(1).click();
    assert.deepEqual([await box(0).isChecked(), await box(1).isChecked()], [false, false]);
    await box(1).click();
    await page.getByRole("button", { name: "放进回收站…" }).click();
    await sheet(page).getByText("有 1 处提到它").waitFor();
    await sheet(page).locator(".danger").click();
    await pair.getByText("留下了").waitFor();
    assert.deepEqual(asks(server).at(-1).picks, [{ id: "u5", side: "keep" }]);
    assert.equal(await pair.locator("input").count(), 0);
  } finally { await done(); }
});

test("a refusal names the side that was meant to go", async () => {
  const { page, done } = await visit(windows({ state: deepResult(), refused: { u5: "要留下的那份正被占用" } }), { path: "#deep" });
  try {
    await page.locator(".duo").nth(1).locator("input").nth(1).click();
    await page.getByRole("button", { name: "放进回收站…" }).click();
    await sheet(page).locator(".danger").click();
    await page.locator(".failures").waitFor();
    assert.deepEqual(await page.locator(".failures li > span").allTextContents(), ["temp\\60fps\\35-04.mp4", "要留下的那份正被占用"]);
    await page.reload();
    await page.locator(".failures").waitFor();
    assert.deepEqual(await page.locator(".failures .path").allTextContents(), ["temp\\60fps\\35-04-trial.mp4", "temp\\60fps\\35-04.mp4"], "after a reload nobody knows which, so both are named");
  } finally { await done(); }
});

test("a choice that would take the copy another one relies on is held back", async () => {
  const state = deepResult(), third = { ...state.units[4], id: "u7", path: state.root + "\\35-04-again.mp4", alt: false };
  const { page, done } = await visit(windows({ state: { ...state, units: [state.units[4], third] } }), { path: "#deep" });
  try {
    await page.locator(".duo").nth(1).locator("input").click();
    const other = page.locator(".duo").first().locator(".twin").nth(1);
    assert.equal(await other.locator("input").isDisabled(), true);
    await other.getByText("和“35-04-again.mp4”的选择冲突").waitFor();
    await page.locator(".duo").nth(1).locator("input").click();
    assert.equal(await other.locator("input").isEnabled(), true);
  } finally { await done(); }
});

test("what the recycle bin did not keep is never said to be in it", async () => {
  const { page, done } = await visit(windows({ state: deepResult(), lost: ["u2"] }), { path: "#deep" });
  try {
    await units(page).nth(1).locator("input").click();
    await units(page).nth(2).locator("input").click();
    await page.getByRole("button", { name: "放进回收站…" }).click();
    await sheet(page).locator(".danger").click();
    await page.locator(".failures", { hasText: "1 项没有进回收站，已经直接删除" }).waitFor();
    await still(page);
    assert.equal(await page.locator(".figure").textContent(), "121MB");
    assert.equal(await page.locator(".face.happy").count(), 0, "not happy when something was deleted for good");
    assert.match(await units(page).nth(1).textContent(), /系统没有放进回收站，已经直接删除549 MB$/);
    assert.doesNotMatch(await units(page).nth(1).textContent(), /已放进回收站/);
  } finally { await done(); }
});

test("deep check separates destroyed, unsure and refused outcomes, and never reports false success", async () => {
  const destroyedMsg = "系统没有放进回收站，已经直接删除", unsureMsg = "没能确认放进了回收站，请打开回收站看一看";
  // Pure unsure: never called destroyed, never called in bin, never happy.
  for (const lang of ["zh", "en"]) {
    const base = deepResult();
    const state = {
      ...base,
      units: base.units.map((u, i) => (i === 1 ? { ...u, gone: "path", warning: unsureMsg, unsure: true } : u)),
      run: { done: 1, total: 1, bytes: 0, current: "", failed: 1 },
    };
    const { page, done } = await visit(windows({ state }, { lang }), { path: "#deep" });
    try {
      const lead = page.locator(".summary.finished .lead");
      const wantUnsure = lang === "en" ? "1 item could not be confirmed in the recycle bin. Open the recycle bin and look" : "1 项没能确认放进了回收站，请打开回收站看一看";
      assert.equal(await lead.locator(".label").textContent(), "");
      assert.equal(await lead.locator(".headline").textContent(), wantUnsure);
      assert.equal(await page.locator(".face.happy").count(), 0);
      assert.equal(await page.locator(".failures").count(), 1);
      assert.equal(await page.locator(".failures h3").textContent(), wantUnsure);
      assert.match(await units(page).nth(1).textContent(), lang === "en" ? /Could not confirm that it went to the recycle bin/ : /没能确认放进了回收站，请打开回收站看一看/);
      assert.doesNotMatch(await units(page).nth(1).textContent(), lang === "en" ? /In the recycle bin|deleted for good/ : /已放进回收站|已经直接删除/);
    } finally { await done(); }
  }

  // Mixed failures without any confirmed recycle-bin item: destroyed + unsure + refused (unreadable bin).
  for (const lang of ["zh", "en"]) {
    const base = deepResult();
    const state = {
      ...base,
      units: base.units.map((u, i) => (
        i === 0 ? { ...u, error: "没有移入回收站: 读不出回收站里的内容" }
          : i === 1 ? { ...u, gone: "path", warning: destroyedMsg }
          : i === 2 ? { ...u, gone: "path", warning: unsureMsg, unsure: true }
          : u
      )),
      run: { done: 3, total: 3, bytes: 0, current: "", failed: 3 },
    };
    const { page, done } = await visit(windows({ state }, { lang }), { path: "#deep" });
    try {
      const lead = page.locator(".summary.finished .lead");
      assert.equal(await lead.locator(".label").textContent(), "");
      assert.equal(await lead.locator(".headline").textContent(), lang === "en" ? "1 item was deleted for good, not kept in the recycle bin" : "1 项没有进回收站，已经直接删除");
      assert.equal(await page.locator(".face.happy").count(), 0);
      assert.deepEqual(await page.locator(".failures h3").allTextContents(), lang === "en"
        ? ["1 item was deleted for good, not kept in the recycle bin", "1 item could not be confirmed in the recycle bin. Open the recycle bin and look", "1 item was left alone"]
        : ["1 项没有进回收站，已经直接删除", "1 项没能确认放进了回收站，请打开回收站看一看", "1 项没有动"]);
      assert.match(await page.locator(".failures").nth(2).textContent(), lang === "en" ? /What is in the recycle bin could not be read/ : /读不出回收站里的内容/);
      if (lang === "en") assert.doesNotMatch((await page.locator(".summary.finished :is(.label, .headline, .failures h3, .failures .why)").allTextContents()).join(" "), /[\u4e00-\u9fff]/);
    } finally { await done(); }
  }

  // Mixed unsure + refused (no destroyed, no binned): label stays empty (not "movedNone"), headline is unsure.
  {
    const base = deepResult();
    const state = {
      ...base,
      units: base.units.map((u, i) => (
        i === 0 ? { ...u, error: "没有移入回收站: 读不出回收站里的内容" }
          : i === 1 ? { ...u, gone: "path", warning: "", unsure: true }
          : u
      )),
      run: { done: 2, total: 2, bytes: 0, current: "", failed: 2 },
    };
    const { page, done } = await visit(windows({ state }), { path: "#deep" });
    try {
      const lead = page.locator(".summary.finished .lead");
      assert.equal(await lead.locator(".label").textContent(), "");
      assert.equal(await lead.locator(".headline").textContent(), "1 项没能确认放进了回收站，请打开回收站看一看");
      assert.deepEqual(await page.locator(".failures h3").allTextContents(), ["1 项没能确认放进了回收站，请打开回收站看一看", "1 项没有动"]);
      assert.match(await units(page).nth(1).textContent(), /没能确认放进了回收站，请打开回收站看一看/);
      assert.doesNotMatch(await units(page).nth(1).textContent(), /已放进回收站/);
    } finally { await done(); }
  }

  // Mixed confirmed-in-bin + destroyed + unsure + refused: figure counts ONLY the confirmed item, face is not happy, all 3 failure groups are separate.
  {
    const base = deepResult();
    const state = {
      ...base,
      units: [
        { ...base.units[0], gone: "path" },
        { ...base.units[1], gone: "path", warning: destroyedMsg },
        { ...base.units[2], gone: "path", warning: unsureMsg, unsure: true },
        { ...base.units[3], error: "检查后有改动" },
      ],
      run: { done: 4, total: 4, bytes: 1.52e9, current: "", failed: 3 },
    };
    const { page, done } = await visit(windows({ state }), { path: "#deep" });
    try {
      const lead = page.locator(".summary.finished .lead");
      assert.equal(await lead.locator(".label.good").textContent(), "已放进回收站");
      assert.equal(await lead.locator(".figure").textContent(), "1.5GB");
      assert.equal(await page.locator(".face.happy").count(), 0);
      assert.deepEqual(await page.locator(".failures h3").allTextContents(), [
        "1 项没有进回收站，已经直接删除",
        "1 项没能确认放进了回收站，请打开回收站看一看",
        "1 项没有动",
      ]);
    } finally { await done(); }
  }

  // On #clean, deepCard does not claim "all done" when all units are gone due to destroyed/unsure.
  {
    const base = deepResult();
    const state = {
      ...base,
      units: [
        { ...base.units[1], gone: "path", warning: destroyedMsg },
        { ...base.units[2], gone: "path", warning: unsureMsg, unsure: true },
      ],
      run: { done: 2, total: 2, bytes: 0, current: "", failed: 2 },
    };
    const { page, done } = await visit(windows({ state }));
    try {
      const row = page.locator("[data-row=deep]");
      await row.getByText("1 项没有进回收站，已经直接删除 · 1 项没能确认放进了回收站，请打开回收站看一看").waitFor();
      assert.doesNotMatch(await row.textContent(), /都处理完了/);
    } finally { await done(); }
  }
});

test("a deep check with nothing to say, or that failed, says that", async () => {
  const none = await visit(windows({ state: { ...deepResult(), units: null, places: null, warnings: ["Git 没有给出答案，这个仓库里的文件都没有列出: J:\\素材整理\\app"] } }), { path: "#deep" });
  try {
    await none.page.getByText("没有找到可以建议删除的重复内容").waitFor();
    await none.page.getByText("Git 跟踪的文件、存了两份的程序").waitFor();
    await none.page.locator(".failures").getByText("这个仓库里的文件都没有列出：J:\\素材整理\\app").waitFor();
    assert.equal(await none.page.locator(".dock").isVisible(), false);
  } finally { await none.done(); }
  const { page, server, done } = await visit(windows({ readMs: 100, state: { ...deepResult(), status: "error", error: "不能检查这个文件夹: protected scan root", units: [] } }), { path: "#deep" });
  try {
    await page.getByText("检查没有完成").waitFor();
    await page.getByText("系统目录、主目录、整个盘和同步盘都不行").waitFor();
    assert.equal(await page.locator("#deep-path").count(), 1, "another folder can be given at once");
    await page.getByRole("button", { name: "重试" }).click();
    await units(page).first().waitFor();
    assert.deepEqual(asks(server), [{ path: "J:\\素材整理" }]);
  } finally { await done(); }
});

test("a clean-up that stopped part way keeps what it did in sight", async () => {
  const stopped = "清理中途停止: 历史记录写不进去: 磁盘已满", lost = "系统没有放进回收站，已经直接删除", unsure = "没能确认放进了回收站，请打开回收站看一看";
  for (const [marks, label, headline, words] of [
    [[{ gone: "path" }, { gone: "path", warning: lost }, { error: "检查后有改动" }], "已放进回收站", "1.5GB", "1 项空间不会马上腾出来，清空回收站后才会。清理中途停止：历史记录写不进去：磁盘已满"],
    [[{ gone: "path", warning: lost }, { gone: "path", warning: unsure, unsure: true }, { error: "检查后有改动" }], "", "1 项没有进回收站，已经直接删除", "清理中途停止：历史记录写不进去：磁盘已满"],
    [[{ gone: "path", warning: unsure, unsure: true }, { error: "检查后有改动" }], "", "1 项没能确认放进了回收站，请打开回收站看一看", "清理中途停止：历史记录写不进去：磁盘已满"],
    [[], "", "清理中途停止", "历史记录写不进去：磁盘已满"],
  ]) {
    const base = deepResult(), state = { ...base, status: "error", error: stopped, units: base.units.map((u, i) => ({ ...u, ...marks[i] })), run: { done: marks.length, total: 4, bytes: 2.07e9, current: "", failed: marks.filter((m) => m.error).length } };
    const { page, done } = await visit(windows({ state, readMs: 100 }), { path: "#deep" });
    try {
      const lead = page.locator(".summary.finished .lead");
      assert.deepEqual(await Promise.all([".label", ".figure, .headline", ".sub"].map((part) => lead.locator(part).textContent())), [label, headline, words]);
      assert.equal(await page.locator(".failures").count(), new Set(marks.filter((m) => m.warning || m.error).map((m) => m.warning || m.error)).size);
      assert.equal(await page.locator(".twin.over").count(), marks.filter((m) => m.gone).length);
      assert.equal(await page.locator(".deep input:enabled").count(), 0, "it has to be checked again first");
      assert.equal(await page.locator(".dock").isVisible(), false);
      await page.getByRole("button", { name: "再查一次" }).click();
      await page.locator(".deep input:enabled").first().waitFor();
    } finally { await done(); }
  }
});

test("long paths and fifty units stay inside a narrow window, in either language", async () => {
  const state = deepResult(), long = "一个没有空格也没有标点的很长的文件夹名字".repeat(4);
  state.warnings = ["其他项目太多，只搜了一部分里的引用", state.root + ("\\" + long)];
  state.units = Array.from({ length: 50 }, (_, i) => ({ ...state.units[i % 6], id: "n" + i, path: `${state.root}\\${long}\\${i}\\${long}.mp4` }));
  state.places[0].path += "\\" + long;
  const spill = (page) => page.evaluate(() => Math.max(...[...document.querySelectorAll("main *, dialog *")].map((e) => e.getBoundingClientRect().right)) - innerWidth);
  for (const lang of ["zh", "en"]) for (const deep of [{ state }, { state: { ...state, status: "reading", phase: "read", done: 1e9, total: 24.6e9 } }, {}]) {
    const { page, done } = await visit(windows(deep, { lang }), { path: "#deep", viewport: { width: 420, height: 700 } });
    try {
      await page.locator(".deepbar + .summary").waitFor();
      assert.ok(await spill(page) <= 1, `${lang} ${deep.state?.status}`);
      if (deep.state?.status !== "done") continue;
      assert.equal(await page.locator(".twin .path").evaluateAll((all) => all.some((e) => e.scrollWidth > e.clientWidth + 1 && getComputedStyle(e).display !== "inline")), false, "no path is cut short");
      await page.locator(".all input").click();
      await page.locator(".dock .ink").click();
      assert.equal(await sheet(page).locator(".pairs li").count(), 26);
      assert.ok(await spill(page) <= 1, lang + " sheet");
    } finally { await done(); }
  }
});

const card = (page) => page.locator(".lists [data-row=left]");
// By project, each project holds its own. In every other view there is one card.
const openCard = async (page) => { if (await page.locator("#search").count()) await page.locator(".listbar .seg").first().locator("button, input, label").nth(2).click(); await card(page).locator("button.group-head").click(); await card(page).locator(".twin").first().waitFor(); };
const project = (page, name) => page.locator(".lists [data-row=junk] > .group", { has: page.locator(".group-head .name", { hasText: name }) });
const lookedFor = (server) => server.calls.filter((c) => c.name === "left").length;

test("process evidence is searchable but never selectable, even with no cleanup units", async () => {
  const found = () => ({ ...leftResult(), units: [], review: [
    { kind: "frames", agent: "codex", path: "D:\\demo\\tmp\\shots", script: "D:\\demo\\render.py", at: "2026-01-13T01:00:00Z", names: ["tile-010.jpg", "tile-020.jpg"], bytes: 90000 },
    { kind: "recordings", agent: "codex", path: "D:\\demo\\tmp\\takes", script: "D:\\demo\\validate.py", at: "2026-01-13T01:00:00Z", names: ["pass-01.mov", "pass-02.mov"], sidecars: 2, evidence: "check", bytes: 440000 },
    { kind: "recordings", agent: "codex", path: "D:\\demo\\tmp\\parts", script: "D:\\demo\\record.py", index: "D:\\demo\\tmp\\parts\\day7.txt", at: "2026-01-13T01:00:00Z", names: ["day7-left.mov", "day7-right.mov"], sidecars: 2, evidence: "inputs", bytes: 500000 },
    { kind: "script", agent: "codex", path: "D:\\demo\\tmp\\once.js", evidence: "authored", at: "2026-01-14T02:00:00Z", bytes: 628 },
    { kind: "logs", agent: "claudecode", path: "D:\\demo\\runs", evidence: "trace", protection: "ancestor", at: "2026-01-15T00:00:00Z", names: ["trace.tsv"], bytes: 520 },
    { kind: "images", agent: "codex", path: "D:\\demo\\tmp\\export", evidence: "imageCopy", at: "2026-01-15T00:00:00Z", names: ["atlas\\top.png", "atlas\\bottom.png"], bytes: 2048 },
    { kind: "content", path: "D:\\demo\\data.zip", peer: "D:\\demo\\delivery", matched: 8, evidence: "archiveMembers", protection: "retained", at: "2026-01-15T00:00:00Z", bytes: 20000000 },
    { kind: "recordings", path: "D:\\demo\\scratch", names: ["east.mov", "west.mov"], evidence: "telemetry", protection: "source", at: "2026-01-15T00:00:00Z", bytes: 900000 },
  ] });
  const { page, done } = await visit(windows({}, { left: { found } }));
  try {
    const evidence = page.locator("[data-row=process-review]");
    await evidence.getByText("AI 过程文件线索").click();
    await evidence.getByText(/once\.js/).first().waitFor();
    await evidence.getByText(/帧数和校验记录吻合，来源未确认/).waitFor();
    await evidence.getByText(/day7\.txt.*拼接清单列作输入，帧数与日志吻合，来源未确认/).waitFor();
    await evidence.getByText(/受上级目录保护，保留.*日志样本与任务操作吻合/).waitFor();
    await evidence.getByText(/未确认执行脚本/).waitFor();
    await evidence.getByText(/可能是原始素材，保留.*视频帧数和采集记录吻合/).waitFor();
    assert.equal(await evidence.getByText(/FFmpeg/).count(), 0);
    await evidence.locator("summary").first().click();
    await evidence.getByText(/tile-010\.jpg/).waitFor();
    assert.equal(await evidence.locator("input").count(), 0);
    await page.locator("#search").fill("tile-020");
    await evidence.getByText(/once\.js/).waitFor({ state: "detached" });
    await evidence.getByText(/render\.py/).first().waitFor();
    await page.locator("#search").fill("atlas\\bottom");
    await evidence.getByText(/临时目录外有内容相同的图片/).waitFor();
    await page.locator("#search").fill("delivery");
    await evidence.getByText(/内容一致 · 核对 8 个文件/).waitFor();
    await evidence.getByText(/归档成员逐一比对一致/).waitFor();
    assert.equal(await evidence.locator("input").count(), 0);
  } finally { await done(); }
});

test("away from Windows nobody asks what was left behind", async () => {
  const { page, server, done } = await visit({ items: richer(), left: { found: leftResult } });
  try {
    await page.locator(".group-head", { hasText: "storefront" }).waitFor();
    await page.waitForTimeout(300);
    assert.equal(await card(page).count(), 0);
    assert.equal(lookedFor(server), 0);
  } finally { await done(); }
});

test("every scan is followed by a look for leftovers, which holds nothing up", async () => {
  const left = { found: leftResult, held: true };
  const { page, server, done } = await visit(windows({}, { left, scanMs: 200 }));
  try {
    await card(page).getByText("正在找 AI 干活剩下的").waitFor();
    await page.locator(".facts .more", { hasText: /^正在找 AI 剩余…$/ }).waitFor(); // where nobody has to scroll to see it
    assert.equal(await page.getByRole("button", { name: "重新扫描" }).isEnabled(), true);
    assert.equal(await page.locator(".dock").isVisible(), true, "the ordinary list can be cleaned meanwhile");
    assert.equal(await page.locator(".twin, .left-head").count(), 0);
    left.held = false;
    await project(page, "素材整理").getByText("AI 剩余 3 项").waitFor();
    assert.equal(await card(page).isVisible(), false, "all there is to say is in the projects");
    await page.getByRole("button", { name: "AI 还剩下 3.3 GB" }).click();
    await project(page, "素材整理").locator(".twin").first().waitFor();
    assert.equal(await page.locator(".twin").count(), 3, "the project with the most is opened");
    assert.equal(await page.locator(".left-head input:checked, .twin input:checked").count(), 0);
    const before = lookedFor(server);
    await page.waitForTimeout(1200);
    assert.equal(lookedFor(server), before, "an answer is not asked for again");
    // Until the next look is over the last list stays, to look at only.
    left.held = true;
    await page.getByRole("button", { name: "重新扫描" }).click();
    await card(page).getByText("正在找 AI 干活剩下的").waitFor();
    await page.locator(".facts .more", { hasText: /^AI 还剩下 3\.3 GB · 正在找 AI 剩余…$/ }).waitFor();
    const rows = project(page, "素材整理").locator(".twin");
    assert.deepEqual([await rows.count(), await rows.locator("input:disabled").count()], [3, 3]);
    left.held = false;
    await project(page, "素材整理").locator(".twin input:enabled").first().waitFor();
    assert.equal(await rows.count(), 3);
    await page.locator(".facts .more", { hasText: /^AI 还剩下 3\.3 GB$/ }).waitFor();
  } finally { await done(); }
});

test("a list from an earlier day is not looked into", async () => {
  const { page, server, done } = await visit(windows({}, { left: { found: leftResult }, stale: true, scanMs: 3000 }));
  try {
    await page.locator(".group-head", { hasText: "storefront" }).waitFor();
    await page.waitForTimeout(500);
    assert.equal(lookedFor(server), 0);
    await project(page, "film").getByText("AI 剩余 1 项").waitFor();
  } finally { await done(); }
});

test("leftovers are shown with their project and why, and go to the recycle bin only when ticked", async () => {
  const { page, server, done } = await visit(windows({}, { left: { found: leftResult, refused: { l2: "检查后有改动" } } }));
  try {
    await openCard(page);
    assert.deepEqual(await card(page).locator(".left-root .name").allTextContents(), ["J:\\素材整理", "D:\\film"]);
    const row = (id) => card(page).locator(`[data-row=${id}]`);
    assert.match(await row("l3").textContent(), /^frames编译产物 · 没再用过1\.4 GB/);
    assert.match(await row("l1").textContent(), /^downloads下载的安装包 · 没再用过 · static-analysis1\.5 GB12 个文件$/);
    assert.match(await row("l4").textContent(), /已解压到 tools\\cmake-4\.5\.0/);
    const recycle = dock(page).getByRole("button", { name: /^放进回收站/ });
    assert.equal(await recycle.isVisible(), false);
    const before = Number((await dock(page).textContent()).match(/已选 (\d+) 项/)[1]);
    for (const id of ["l2", "l3", "l4"]) await row(id).locator("input").click();
    assert.match(await card(page).locator(".group-head").textContent(), /已选 3 项/);
    assert.match(await dock(page).textContent(), new RegExp(`已选 ${before + 3} 项`));
    assert.equal(await dock(page).getByRole("button", { name: "清理…" }).isVisible(), true, "the rest is cleaned on its own");
    assert.equal(await recycle.textContent(), "放进回收站 1.8 GB…");
    await recycle.click();
    await sheet(page).getByText("把 3 项放进回收站，共 1.8 GB？").waitFor();
    assert.equal(await page.evaluate(() => document.activeElement.textContent), "取消");
    const words = await sheet(page).textContent();
    assert.match(words, /2 项没有另一份，先看一眼清单/);
    assert.match(words, /清空回收站后才会/);
    await sheet(page).locator(".danger").click();
    await card(page).getByText("已放进回收站 2 项，1.5 GB").waitFor();
    assert.deepEqual(server.calls.filter((c) => c.name === "left/clean").map((c) => c.body.picks), [["l2", "l3", "l4"].map((id) => ({ id, side: "path" })).sort((a, b) => a.id.localeCompare(b.id))]);
    assert.match(await row("l2").textContent(), /没有动：检查后有改动/);
    assert.equal(await row("l3").locator("input").count(), 0);
    assert.equal(await card(page).locator("input:checked").count(), 0);
    await page.getByRole("button", { name: "AI 还剩下 1.8 GB" }).waitFor();
  } finally { await done(); }
});

// Two of these projects hold other things to clean, and the third holds nothing else.
const three = () => {
  const r = leftResult(["c:\\users\\sam\\CODE\\storefront", there("/Users/sam/code/ledger-engine")]);
  r.units.push({ ...r.units[1], id: "l5", root: "D:\\film", path: "D:\\film\\temp\\take-1", mentioned: 0 });
  return r;
};
const joined = (extra = {}) => windows({}, { left: { found: three, ...extra.left }, ...extra.more });

test("leftovers stand with the rest of their project, unticked, and count for its size", async () => {
  const { page, server, done } = await visit(joined({ left: { refused: { l2: "检查后有改动" } } }));
  try {
    const store = project(page, "storefront"), film = project(page, "film");
    await store.getByText("AI 剩余 3 项").waitFor();
    assert.equal(await store.count(), 1, "one project, however its path is written");
    assert.match(await store.locator(".group-head .path").textContent(), /^6 项 · AI 剩余 3 项 · .*在这里工作过$/);
    assert.equal(await store.locator(".group-head .num").textContent(), "5.6 GB");
    assert.match(await film.locator(".group-head").textContent(), /AI 剩余 1 项 · D:\\film298 MB/);
    const names = await page.locator(".lists [data-row=junk] .group-head .name").allTextContents();
    assert.match(names[0], /^ledger-engine/);
    assert.match(names[1], /^storefront/, "the order goes by all of it");
    const before = Number((await dock(page).textContent()).match(/已选 (\d+) 项/)[1]);
    await store.locator(".group-head").click();
    const fold = store.getByRole("button", { name: /^AI 干活剩下的/ });
    assert.equal(await fold.getAttribute("aria-expanded"), "false", "folded, as the rest may be what one came for");
    assert.equal(await store.locator(".twin").count(), 0);
    assert.match(await fold.textContent(), /3 项1\.8 GB$/);
    await fold.click();
    await store.getByText("可能看错").waitFor();
    assert.deepEqual(await store.locator("[data-row]").evaluateAll((all) => all.slice(0, 4).map((e) => e.dataset.row.split(" ")[0])), ["left", "l2", "l3", "l4"], "they come first, as the rest may be long");
    assert.equal(await store.locator(".left-head input:checked, .twin input:checked").count(), 0);
    assert.equal(await store.locator(".group-row input").evaluate((e) => e.indeterminate), true, "the rest of it is ticked");
    // All of the project, with the one leftover that has another copy, and then all but that.
    await store.locator(".group-row input").click();
    assert.equal(await store.locator(".group-row input").evaluate((e) => e.checked && !e.indeterminate), true);
    assert.deepEqual(await store.locator(".twin:has(input:checked)").evaluateAll((l) => l.map((e) => e.dataset.row)), ["l4"]);
    await store.locator(".left-head input").click();
    assert.equal(await store.locator(".twin input:checked").count(), 0);
    await store.locator("[data-row=l3]").click();
    assert.equal(await store.locator(".left-head input").evaluate((e) => e.indeterminate), true);
    await dock(page).getByRole("button", { name: "恢复默认" }).click();
    assert.equal(await store.locator(".twin input:checked").count(), 0, "none of them is ticked to begin with");
    assert.match(await dock(page).textContent(), new RegExp(`已选 ${before} 项`));
    for (const id of ["l2", "l3"]) await store.locator(`[data-row=${id}] input`).click();
    await dock(page).getByRole("button", { name: /^放进回收站 1\.7 GB/ }).click();
    await sheet(page).locator(".danger").click();
    await store.locator("[data-row=l3]").getByText("已放进回收站").waitFor();
    await card(page).getByText("已放进回收站 1 项，1.4 GB").waitFor();
    assert.match(await store.locator("[data-row=l2]").textContent(), /没有动：检查后有改动/);
    assert.equal(await store.getByText("AI 剩余 2 项").count(), 1);
    assert.equal(await store.locator(".group-head .num").textContent(), "4.2 GB");
    assert.equal(server.calls.some((c) => c.name === "clean"), false);
    // It stays folded in, whatever is drawn anew.
    await fold.click();
    await page.waitForFunction(() => document.querySelector(".left-part .fold").getBoundingClientRect().height < 1);
    assert.equal(await store.locator(".left-part .lines").evaluate((e) => e.inert), true);
    await page.locator(".listbar .seg").nth(1).locator("button").nth(1).click();
    await store.locator(".left-part").waitFor();
    assert.equal(await fold.getAttribute("aria-expanded"), "false");
    await page.locator(".facts .more", { hasText: "AI 还剩下" }).click();
    await project(page, "ledger-engine").locator(".left-part.open [data-row=l1]").waitFor(); // the project with the most
  } finally { await done(); }
});

test("a box for several ticks only what has another copy, and a recording ticked by hand is said to be gone for good", async () => {
  const { page, server, done } = await visit(joined({ left: { found: () => {
    const r = leftResult(["c:\\users\\sam\\CODE\\storefront", there("/Users/sam/code/ledger-engine")]);
    r.units.push({ ...r.units[1], id: "l6", path: `${r.units[1].root}\\temp\\takes`, signs: ["film", "redo"], mentioned: 0, mentions: [], bytes: 3.5e9, rested: true });
    r.units.push({ ...r.units[1], id: "l8", path: `${r.units[1].root}\\temp\\takes-2`, signs: ["undone", "redo"], mentioned: 0, mentions: [], bytes: 1e8 });
    r.units.push({ ...r.units[3], id: "l7", path: `${r.units[1].root}\\a.mp4`, keep: `${r.units[1].root}\\参考\\a.mp4`, kind: "file", why: "earlier", mentioned: 7, mentions: ["1.csv", "2.csv", "3.csv", "4.csv", "5.csv"] });
    return r;
  } } }));
  try {
    const store = project(page, "storefront"), on = () => store.locator(".twin:has(input:checked)").evaluateAll((l) => l.map((e) => e.dataset.row).sort());
    await store.getByText("AI 剩余 6 项").waitFor();
    await store.locator(".group-head").click();
    await store.getByRole("button", { name: /^AI 干活剩下的/ }).click();
    assert.match(await store.locator("[data-row=l6]").textContent(), /^takes删了要重录成片已做好 · temp3\.5 GB/);
    assert.match(await store.locator("[data-row=l7]").textContent(), /^a\.mp4参考 里还有一份1\.csv、2\.csv、3\.csv 等 7 个文件 提到它/);
    await store.locator(".left-head input").click();
    assert.deepEqual(await on(), ["l4", "l7"], "no trial, no build output and no recording: those are guessed");
    assert.equal(await store.locator(".left-head input").evaluate((e) => e.checked && !e.indeterminate), true);
    // Nor does the one for the project. It says that it is full, and one ticked by hand makes no difference to that.
    await store.locator(".left-head input").click();
    await store.locator(".group-row input").click();
    if (!(await on()).length) await store.locator(".group-row input").click();
    assert.deepEqual(await on(), ["l4", "l7"]);
    for (const box of [".left-head input", ".group-row input"]) assert.equal(await store.locator(box).evaluate((e) => e.checked && !e.indeterminate), true, box);
    assert.match(await store.locator(".group-head").first().textContent(), /(\d+)\/(?!\1\b)\d+/, "some of them are not ticked, and the numbers say so");
    await store.locator("[data-row=l8] input").click();
    assert.equal(await store.locator(".left-head input").evaluate((e) => e.checked && !e.indeterminate), true);
    await store.locator(".left-head input").click();
    assert.equal(await store.locator(".twin input:checked").count(), 0);
    await store.locator("[data-row=l6]").click();
    assert.equal(await store.locator(".left-head input").evaluate((e) => e.indeterminate), true);
    await dock(page).getByRole("button", { name: /^放进回收站 3\.5 GB/ }).click();
    await sheet(page).getByText("录屏 1 项（3.5 GB），删了要重录。").waitFor();
    assert.equal(await sheet(page).locator(".pairs").getByText("成片已做好 · 删了要重录").count(), 1);
    await sheet(page).locator(".danger").click();
    await store.locator("[data-row=l6]").getByText("已放进回收站").waitFor();
    assert.deepEqual(server.calls.filter((c) => c.name === "left/clean").map((c) => c.body.picks.map((p) => p.id)), [["l6"]]);
  } finally { await done(); }
});

test("a project stays while it holds leftovers, and a project of nothing else can be ticked", async () => {
  const found = () => { const r = three(); r.units.push({ ...r.units[3], id: "l9", root: "D:\\film", path: "D:\\film\\sdk.zip", keep: "D:\\film\\sdk", bytes: 21e6 }); return r; };
  const { page, done } = await visit(joined({ left: { found } }));
  try {
    const engine = project(page, "ledger-engine"), film = project(page, "film");
    await engine.getByText("AI 剩余 1 项").waitFor();
    await film.locator(".group-row input").click();
    assert.match(await dock(page).textContent(), /放进回收站 21\.0 MB…/);
    await film.locator(".group-row input").click();
    assert.equal(await dock(page).getByRole("button", { name: /^放进回收站/ }).isVisible(), false);
    await dock(page).getByRole("button", { name: "全不选" }).click();
    await engine.locator(".group-head").click();
    await engine.locator(".item:not(.twin) input").first().click();
    await dock(page).getByRole("button", { name: "清理…" }).click();
    await sheet(page).locator(".danger").click();
    await page.waitForFunction(() => /^(?!.*· AI).*AI 剩余 1 项/.test([...document.querySelectorAll("[data-row=junk] .group-head")].find((e) => e.textContent.includes("ledger-engine"))?.textContent || ""));
    assert.equal(await engine.isVisible(), true);
  } finally { await done(); }
});

test("when leftovers arrive nobody loses their place, and the search finds them", async () => {
  const { page, done } = await visit(joined({ left: { readMs: 1500 } }));
  try {
    const store = project(page, "storefront");
    await store.locator(".group-head").click();
    await store.locator(".group-head").focus();
    await store.locator(".left-part").waitFor();
    assert.match(await page.evaluate(() => document.activeElement.textContent), /^storefront/);
    await page.locator("#search").fill("frames");
    await page.waitForFunction(() => document.querySelectorAll(".lists .twin").length === 1);
    assert.equal(await page.getByText("没有符合条件的项").count(), 0);
    assert.equal(await card(page).isVisible(), false);
    await page.locator("#search").fill("take-1");
    await project(page, "film").waitFor();
    assert.equal(await page.locator(".lists [data-row=junk] .group").count(), 1);
    await page.locator("#search").fill("no such thing");
    await page.getByText("没有符合条件的项").waitFor();
    await page.locator(".listbar .seg").first().locator("button").nth(1).click();
    assert.equal(await card(page).isVisible(), false, "it does not say that nothing was found");
    await page.locator("#search").fill("");
    await card(page).getByText("5 项", { exact: true }).waitFor();
  } finally { await done(); }
});

test("leftovers fit into a project in a narrow window, and warnings are not hidden", async () => {
  const long = "一个没有空格也没有标点的很长的文件夹名字".repeat(4);
  for (const lang of ["zh", "en"]) {
    const { page, done } = await visit(windows({}, { lang, left: { found: () => { const r = leftResult(); r.units[1].path = `${r.units[1].root}\\${long}\\${long}`; r.warnings = ["读不出这个会话，相关的项目没有列出: J:\\talks\\s.jsonl"]; return r; } } }), { viewport: { width: 420, height: 700 } });
    try {
      await project(page, "素材整理").locator(".group-head").click();
      await project(page, "素材整理").locator(".twin").first().waitFor(); // it holds nothing else, so they show at once
      const spill = await page.evaluate(() => Math.max(...[...document.querySelectorAll("main *")].map((e) => e.getBoundingClientRect().right)) - innerWidth);
      assert.ok(spill <= 1, lang);
      assert.match(await card(page).textContent(), lang === "en" ? /4 items, listed with their projects/ : /4 项，列在各个项目里 · 读不出这个会话，相关的项目没有列出：J:/);
    } finally { await done(); }
  }
});

test("a leftover that some file names says so, in the list and before it goes", async () => {
  const { page, done } = await visit(windows({}, { left: { found: leftResult } }));
  try {
    await openCard(page);
    const row = (id) => card(page).locator(`[data-row=${id}]`);
    assert.match(await row("l2").textContent(), /make\.py、tools\\cut\.py 提到它/);
    assert.doesNotMatch(await row("l3").textContent(), /提到它/);
    for (const id of ["l2", "l3"]) await row(id).locator("input").click();
    await dock(page).getByRole("button", { name: /^放进回收站/ }).click();
    assert.equal(await sheet(page).getByText("make.py、tools\\cut.py 提到它").count(), 1);
  } finally { await done(); }
});

test("a project where a conversation was not read to the end says so, and who worked there", async () => {
  for (const [lang, words] of [["zh", "有 AI 的对话没读全，只列了有另一份的：J:\\film (这里用过 Cursor、Gemini CLI)"], ["en", "Not all conversations could be read, so only copies are listed: J:\\film (Cursor, Gemini CLI worked here)"]]) {
    const found = () => ({ ...leftResult(), warnings: ["有 AI 的对话没读全，只列了有另一份的: J:\\film；用过 cursor、gemini"] });
    const { page, done } = await visit(windows({}, { lang, left: { found } }));
    try {
      await card(page).getByText(words, { exact: false }).waitFor();
    } finally { await done(); }
  }
});

test("a yes is given to the list that was shown, not to a later one", async () => {
  const { page, server, done } = await visit(windows({}, { left: { found: leftResult } }));
  try {
    await openCard(page);
    await card(page).locator("[data-row=l3] input").click();
    await dock(page).getByRole("button", { name: /^放进回收站/ }).click();
    await sheet(page).locator(".danger").waitFor();
    const shown = await page.evaluate(async () => {
      const { left } = await import("./js/left.js"), { id } = left.state;
      left.state = { ...left.state, id: "later" };
      return id;
    });
    await sheet(page).locator(".danger").click();
    await page.waitForFunction(() => !document.querySelector("dialog.sheet[open]"));
    assert.equal(server.calls.find((c) => c.name === "left/clean").body.id, shown);
  } finally { await done(); }
});

test("a clean-up in one list is seen in the other", async () => {
  const { page, server, done } = await visit(windows({ state: { ...deepResult(), id: "D0" }, takes: ["l3"] }, { left: { found: leftResult, takes: ["u1", "u2"] } }));
  try {
    await page.locator("[data-row=deep]").getByText("有 6 项存了两份").waitFor();
    await openCard(page);
    await card(page).locator("[data-row=l2] input").click();
    await dock(page).getByRole("button", { name: /^放进回收站/ }).click();
    await sheet(page).locator(".danger").click();
    await page.locator("[data-row=deep]").getByText("有 4 项存了两份").waitFor();
    await page.locator("[data-row=deep]").getByRole("button", { name: "查看结果" }).click();
    await units(page).first().locator("input").first().click();
    await page.getByRole("button", { name: /^放进回收站/ }).last().click();
    const before = lookedFor(server);
    await sheet(page).locator(".danger").click();
    await page.waitForFunction(() => !document.querySelector("dialog.sheet[open]"));
    for (let n = 0; lookedFor(server) === before && n < 50; n++) await page.waitForTimeout(100);
    await page.waitForTimeout(900);
    assert.equal(lookedFor(server), before + 1, "once, when it is done");
    await page.getByRole("button", { name: "返回清理" }).click();
    await card(page).locator("[data-row=l1]").waitFor();
    assert.equal(await card(page).locator("[data-row=l3]").count(), 0);
  } finally { await done(); }
});

test("a leftover that is wanted can be put under never clean", async () => {
  const { page, server, done } = await visit(windows({}, { left: { found: leftResult } }));
  try {
    await openCard(page);
    const row = card(page).locator("[data-row=l3]");
    await row.locator("input").click();
    await row.hover();
    await row.getByRole("button", { name: "永不清理" }).click();
    await row.waitFor({ state: "detached" });
    assert.deepEqual(server.calls.find((c) => c.name === "protect").body, { action: "add", path: "J:\\素材整理\\frames" });
    await card(page).getByText("3 项", { exact: true }).waitFor();
  } finally { await done(); }
});

test("what the bin did not keep, nothing found and a failure are each said", async () => {
  const lost = await visit(windows({}, { left: { found: leftResult, lost: ["l3"] } }));
  try {
    await openCard(lost.page);
    await lost.page.locator("[data-row=l3] input").click();
    await dock(lost.page).getByRole("button", { name: /^放进回收站/ }).click();
    await sheet(lost.page).locator(".danger").click();
    await card(lost.page).locator(".group-head", { hasText: "1 项没有进回收站，已经直接删除" }).waitFor();
    assert.doesNotMatch(await card(lost.page).textContent(), /已放进回收站/);
  } finally { await lost.done(); }
  const none = await visit(windows({}, { items: [], left: {} }));
  try {
    await card(none.page).getByText("没有发现").waitFor();
    assert.equal(await none.page.getByText("AI 还剩下").isVisible(), false);
  } finally { await none.done(); }
  const only = await visit(windows({}, { items: [], left: { found: leftResult } }));
  try {
    // That is the news then, and not that there is nothing to clean.
    await only.page.locator(".headline", { hasText: "AI 剩下 3.3 GB" }).waitFor();
    assert.equal(await only.page.locator(".summary").getByText("没有可以清理的东西").count(), 0);
    assert.match(await only.page.locator(".summary .sub").textContent(), /都没勾，看过再选/);
    await only.page.getByRole("button", { name: "去看看" }).click();
    await card(only.page).locator(".twin").first().waitFor();
    assert.equal(await only.page.locator(".dock").isVisible(), false);
    await only.page.locator("[data-row=l3] input").click();
    assert.match(await only.page.locator(".summary .sub").textContent(), /已勾 1\.4 GB，会放进回收站/);
    assert.equal(await dock(only.page).getByRole("button", { name: "清理…" }).isVisible(), false);
    await dock(only.page).getByRole("button", { name: "全不选" }).click();
    assert.equal(await only.page.locator(".dock").isVisible(), false);
    assert.equal(await card(only.page).locator("input:checked").count(), 0);
  } finally { await only.done(); }
  // Trying again looks again, even though there was no new scan.
  let tries = 0;
  const broken = await visit(windows({}, { left: { found: () => tries++ ? leftResult() : ({ ...leftResult(), status: "error", error: "配置不可读", units: [] }) } }));
  try {
    await card(broken.page).getByText("配置不可读").waitFor();
    assert.equal(tries, 1, "an error is not tried again by itself");
    await card(broken.page).getByRole("button", { name: "重试" }).click();
    await project(broken.page, "素材整理").getByText("AI 剩余 3 项").waitFor();
    assert.equal(await card(broken.page).isVisible(), false);
  } finally { await broken.done(); }
});

test("a clean-up of leftovers that breaks off can be followed by a new look", async () => {
  const { page, done } = await visit(windows({}, { left: { found: leftResult, breaks: 1 } }));
  try {
    await openCard(page);
    for (const id of ["l2", "l3"]) await card(page).locator(`[data-row=${id}] input`).click();
    await dock(page).getByRole("button", { name: /^放进回收站/ }).click();
    await sheet(page).locator(".danger").click();
    await card(page).getByText(/清理中途停止/).waitFor();
    const retry = card(page).getByRole("button", { name: "重试" }), [button, box] = [await retry.boundingBox(), await card(page).boundingBox()];
    assert.ok(button.x > box.x && button.x + button.width <= box.x + box.width - 8, "it fits the card");
    if (process.env.AJK_SHOT) await page.screenshot({ path: process.env.AJK_SHOT });
    await retry.click();
    await card(page).getByText("4 项", { exact: true }).waitFor();
    assert.equal(await retry.count(), 0);
  } finally { await done(); }
});

test("leftovers separate destroyed, unsure and refused outcomes without false success", async () => {
  const destroyedMsg = "系统没有放进回收站，已经直接删除", unsureMsg = "没能确认放进了回收站，请打开回收站看一看";
  // Project view with mixed binned + destroyed + unsure + refused.
  {
    const base = three();
    const state = {
      ...base,
      units: base.units.map((u) => (
        u.id === "l1" ? { ...u, gone: "path" }
          : u.id === "l2" ? { ...u, gone: "path", warning: destroyedMsg }
          : u.id === "l3" ? { ...u, gone: "path", warning: unsureMsg, unsure: true }
          : u.id === "l4" ? { ...u, error: "没有移入回收站: 读不出回收站里的内容" }
          : u
      )),
    };
    const { page, done } = await visit(windows({}, { left: { state } }));
    try {
      await card(page).getByText("1 项没能确认放进了回收站，请打开回收站看一看").waitFor();
      const summary = await card(page).textContent();
      assert.match(summary, /2 项，列在各个项目里/);
      assert.match(summary, /已放进回收站 1 项，1\.5 GB/);
      assert.match(summary, /1 项没有进回收站，已经直接删除/);
      assert.match(summary, /1 项没能确认放进了回收站，请打开回收站看一看/);
      assert.match(summary, /1 项没有动/);
      const store = project(page, "storefront");
      await store.locator(".group-head").click();
      await store.getByRole("button", { name: /^AI 干活剩下的/ }).click();
      assert.match(await store.locator("[data-row=l2]").textContent(), /系统没有放进回收站，已经直接删除/);
      assert.match(await store.locator("[data-row=l3]").textContent(), /没能确认放进了回收站，请打开回收站看一看/);
      assert.doesNotMatch(await store.locator("[data-row=l3]").textContent(), /已放进回收站|已经直接删除/);
      assert.match(await store.locator("[data-row=l4]").textContent(), /没有动：读不出回收站里的内容/);
    } finally { await done(); }
  }

  // All leftovers failed (destroyed + unsure, 0 binned, 0 left): never says "found nothing" or "in bin".
  for (const lang of ["zh", "en"]) {
    const base = leftResult();
    const state = {
      ...base,
      units: [
        { ...base.units[0], gone: "path", warning: destroyedMsg },
        { ...base.units[1], gone: "path", warning: unsureMsg, unsure: true },
      ],
    };
    const { page, done } = await visit(windows({}, { lang, left: { state } }));
    try {
      const want = lang === "en"
        ? /1 item was deleted for good, not kept in the recycle bin · 1 item could not be confirmed in the recycle bin\. Open the recycle bin and look/
        : /1 项没有进回收站，已经直接删除 · 1 项没能确认放进了回收站，请打开回收站看一看/;
      await card(page).getByText(want).waitFor();
      const text = await card(page).textContent();
      assert.doesNotMatch(text, lang === "en" ? /Found nothing|in the recycle bin,/ : /没有发现|已放进回收站/);
      if (lang === "en") assert.doesNotMatch(text, /[\u4e00-\u9fff]/);
    } finally { await done(); }
  }

  // Interrupted leftover clean-up keeps unsure/destroyed outcomes in sight beside the stop error.
  {
    const base = leftResult();
    const state = {
      ...base,
      status: "error",
      error: "清理中途停止: 配置不可读",
      units: [
        { ...base.units[0], gone: "path", warning: unsureMsg, unsure: true },
        { ...base.units[1], gone: "path", warning: destroyedMsg },
      ],
    };
    const { page, done } = await visit(windows({}, { left: { state } }));
    try {
      const text = await card(page).textContent();
      assert.match(text, /1 项没有进回收站，已经直接删除/);
      assert.match(text, /1 项没能确认放进了回收站，请打开回收站看一看/);
      assert.match(text, /清理中途停止：配置不可读/);
      assert.doesNotMatch(text, /已放进回收站/);
    } finally { await done(); }
  }
});

test("leftovers follow the search box, and fit a narrow window in either language", async () => {
  const long = "一个没有空格也没有标点的很长的文件夹名字".repeat(4);
  const found = () => { const r = leftResult(); r.units[1].path = `${r.units[1].root}\\${long}\\${long}`; r.warnings = ["读不出这个会话，相关的项目没有列出: J:\\talks\\s.jsonl"]; return r; };
  for (const lang of ["zh", "en"]) {
    const { page, done } = await visit(windows({}, { lang, left: { found } }), { viewport: { width: 420, height: 700 } });
    try {
      await openCard(page);
      const spill = () => page.evaluate(() => Math.max(...[...document.querySelectorAll("main *, dialog *")].map((e) => e.getBoundingClientRect().right)) - innerWidth);
      assert.ok(await spill() <= 1, lang);
      for (const box of await card(page).locator(".twin input").all()) await box.click();
      await dock(page).getByRole("button", { name: lang === "en" ? /^Recycle/ : /^放进回收站/ }).click();
      assert.equal(await sheet(page).locator(".pairs li").count(), 4);
      assert.ok(await spill() <= 1, lang + " sheet");
      await sheet(page).locator(".btn").first().click();
      await page.locator("#search").fill("frames");
      await page.waitForFunction(() => document.querySelectorAll("[data-row=left] .twin").length === 1);
      assert.doesNotMatch(await card(page).textContent(), lang === "en" ? /[\u4e00-\u9fff]{6}.*conversations could not|没有判断/ : /undefined/);
    } finally { await done(); }
  }
});

test("a project with many leftovers shows the largest first, and the rest when asked", async () => {
  const found = () => { const r = leftResult(); r.units = Array.from({ length: 30 }, (_, i) => ({ ...r.units[3], id: "m" + i, path: `${r.units[1].root}\\temp\\take-${i}`, bytes: (30 - i) * 1e7 })); return r; };
  const { page, done } = await visit(windows({}, { left: { found } }));
  try {
    await openCard(page);
    assert.equal(await card(page).locator(".twin").count(), 8);
    await card(page).locator(".group-row input").click();
    assert.match(await dock(page).getByRole("button", { name: /^放进回收站/ }).textContent(), /4\.7 GB/, "all of them, shown or not");
    await card(page).getByRole("button", { name: "另外 22 项" }).click();
    assert.equal(await card(page).locator(".twin input:checked").count(), 30);
    await card(page).locator("[data-row=m29] input").click();
    assert.equal(await card(page).locator(".group-row input").evaluate((e) => e.indeterminate), true);
  } finally { await done(); }
});

test("history names a duplicate as one", async () => {
  const { page, done } = await visit(windows({}), { path: "#history" });
  try {
    await page.route(endpoint("history/detail"), (route) => route.fulfill({ json: { items: [
      { type: "item", kind: "duplicate", path: "J:\\素材整理\\资料包第三版.zip", result: { bytes: 281e6, warning: "系统没有放进回收站，已经直接删除" } },
      { type: "item", kind: "duplicate", path: "J:\\素材整理\\a.mp4", result: { bytes: 0, error: "要留下的那份变了或不在了" } },
      { type: "item", kind: "leftover", path: "J:\\素材整理\\frames", result: { bytes: 1.4e9 } },
      { type: "item", kind: "leftover", path: "J:\\素材整理\\takes", result: { bytes: 733e6, mode: "permanent", error: "系统没有放进回收站，已经直接删除" } },
      { type: "item", kind: "leftover", path: "J:\\素材整理\\maybe", result: { bytes: 512e6, mode: "unknown", error: "没能确认放进了回收站，请打开回收站看一看" } },
    ] } }));
    await page.locator(".group-head").first().click();
    await page.getByText("重复文件 · J:\\素材整理\\资料包第三版.zip").waitFor();
    // Older versions noted it as a warning, and it is a failure since.
    assert.equal(await page.getByText("已经直接删除").count(), 2);
    assert.doesNotMatch(await page.locator(".item", { hasText: "takes" }).innerText(), /MB/);
    await page.getByText("没能确认放进了回收站，请打开回收站看一看").waitFor();
    assert.doesNotMatch(await page.locator(".item", { hasText: "maybe" }).innerText(), /MB/);
    await page.getByText("要留下的那份变了或不在了").waitFor();
    await page.getByText("AI 剩余 · J:\\素材整理\\frames").waitFor();
  } finally { await done(); }
});

const menu = (page) => page.getByRole("menu");
const entries = (page) => menu(page).getByRole("menuitem").allTextContents();
const revealed = (server) => server.calls.filter((c) => c.name.endsWith("reveal")).map((c) => [c.name, c.body.path || c.body.id]);
// Chooses from the menu of a row, and waits until the server was told.
const choose = async (page, server, row, name) => {
  const n = server.calls.length;
  await row.locator(".name").click({ button: "right" });
  await menu(page).getByRole("menuitem", { name, exact: true }).click();
  for (let i = 0; i < 100 && server.calls.length === n; i++) await page.waitForTimeout(20);
};

test("the other mouse button brings a menu, and only that opens a folder", async () => {
  const { page, server, done } = await visit(windows({}, { left: { found: leftResult, absent: ["J:\\素材整理\\frames"] } }));
  try {
    await openCard(page);
    const row = (id) => card(page).locator(`[data-row=${id}]`), two = "J:\\素材整理\\temp\\edge-profile";
    await row("l2").locator(".name").click({ button: "right" });
    assert.deepEqual(await entries(page), ["打开所在文件夹", "复制路径", "永不清理"]);
    await page.waitForTimeout(300);
    assert.deepEqual(revealed(server), [], "nothing opens before it is asked for");
    await menu(page).getByRole("menuitem", { name: "打开所在文件夹" }).click();
    await menu(page).waitFor({ state: "detached" });
    await row("l4").locator(".name").click({ button: "right" });
    assert.deepEqual(await entries(page), ["打开所在文件夹", "打开留下的那份所在文件夹", "复制路径", "永不清理"]);
    await page.keyboard.press("Escape");
    assert.equal(await menu(page).count(), 0);
    await choose(page, server, row("l4"), "打开所在文件夹");
    await choose(page, server, row("l4"), "打开留下的那份所在文件夹");
    await row("l2").hover();
    await row("l2").getByRole("button", { name: "打开所在文件夹" }).click();
    for (let i = 0; i < 100 && revealed(server).length < 4; i++) await page.waitForTimeout(20);
    assert.deepEqual(revealed(server), [["left/reveal", two], ["left/reveal", "J:\\素材整理\\downloads\\cmake.zip"], ["left/reveal", "J:\\素材整理\\tools\\cmake-4.5.0"], ["left/reveal", two]]);
    assert.equal(await card(page).locator("input:checked").count(), 0);
    await choose(page, server, row("l3"), "打开所在文件夹");
    await page.getByText("已经不在了").waitFor();
    // An ordinary row of the list has it as well.
    await page.locator(".lists [data-row=junk] .group-head").first().click();
    const item = page.locator("[data-row=junk] .group.open .item[data-row]").first(), id = await item.getAttribute("data-row");
    await choose(page, server, item, "打开所在文件夹");
    assert.deepEqual(revealed(server).at(-1), ["reveal", id]);
    await choose(page, server, row("l3"), "永不清理");
    assert.deepEqual(server.calls.at(-1).body, { action: "add", path: "J:\\素材整理\\frames" });
    await row("l3").waitFor({ state: "detached" });
  } finally { await done(); }
});

test("a click beside the menu only closes it, and another row brings its own", async () => {
  const { page, server, done } = await visit(windows({}, { left: { found: leftResult } }));
  try {
    await openCard(page);
    const row = (id) => card(page).locator(`[data-row=${id}]`), aside = async (l) => { const b = await l.boundingBox(); return [b.x + b.width - 90, b.y + b.height / 2]; }; // clear of the menu
    await still(page);
    await row("l4").evaluate((e) => e.scrollIntoView({ block: "end" }));
    await row("l2").locator(".name").click({ button: "right" });
    await page.mouse.click(...await aside(row("l3")));
    assert.equal(await menu(page).count(), 0);
    assert.equal(await card(page).locator("input:checked").count(), 0, "the row under it is not ticked");
    await row("l2").locator(".name").click({ button: "right" });
    await page.mouse.click(...await aside(row("l3")), { button: "right" });
    assert.equal(await menu(page).count(), 1);
    assert.equal(await menu(page).getAttribute("aria-label"), "frames");
    await page.mouse.move(5, 300);
    await page.mouse.wheel(0, 200);
    await menu(page).waitFor({ state: "detached" });
    // At the edge of the window it still fits in.
    await page.setViewportSize({ width: 420, height: 460 });
    await still(page); // the page hears of its new size later, and closes the menu then
    for (const [x, y] of [[418, 458], [3, 3], [200, 455]]) {
      await row("l2").evaluate((e, [clientX, clientY]) => e.dispatchEvent(new PointerEvent("contextmenu", { bubbles: true, cancelable: true, button: 2, pointerType: "mouse", clientX, clientY })), [x, y]);
      const b = await menu(page).boundingBox();
      assert.ok(b.x >= 0 && b.y >= 0 && b.x + b.width <= 420 && b.y + b.height <= 460, JSON.stringify([x, y, b]));
    }
    assert.deepEqual(server.calls.filter((c) => c.body), []);
  } finally { await done(); }
});

test("the menu goes by the keyboard, and gives the place back", async () => {
  const { page, server, done } = await visit(windows({}, { left: { found: leftResult } }));
  try {
    await openCard(page);
    const box = card(page).locator("[data-row=l4] input"), on = () => page.evaluate(() => document.activeElement.textContent), back = () => box.evaluate((e) => e === document.activeElement);
    // This is what the key for menus sends.
    await box.scrollIntoViewIfNeeded();
    const key = () => box.evaluate((e) => { e.focus(); return e.dispatchEvent(new PointerEvent("contextmenu", { bubbles: true, cancelable: true })); });
    // The page may still be moving, so both are measured at once.
    await page.evaluate(() => { addEventListener("contextmenu", () => { window.opened = ["[data-row=l4]", ".menu"].map((s) => { const b = document.querySelector(s).getBoundingClientRect(); return { y: b.y, height: b.height }; }); }, { once: true }); });
    assert.equal(await key(), false, "the browser's own menu stays away");
    assert.equal(await on(), "打开所在文件夹");
    const [r, m] = await page.evaluate(() => opened);
    assert.ok(m.y > r.y - m.height - 8 && m.y < r.y + r.height, `it opens by the row: ${JSON.stringify([r, m])}`);
    await page.keyboard.press("ArrowUp");
    assert.equal(await on(), "永不清理");
    await page.keyboard.press("ArrowDown");
    await page.keyboard.press("End");
    await page.keyboard.press("Home");
    await page.keyboard.press("ArrowDown");
    assert.equal(await on(), "打开留下的那份所在文件夹");
    await page.keyboard.press("Escape");
    assert.equal(await back(), true);
    await key();
    await page.keyboard.press("Tab");
    assert.deepEqual([await menu(page).count(), await back()], [0, true]);
    await key();
    await page.keyboard.press("ArrowDown");
    await page.keyboard.press("Enter");
    for (let i = 0; i < 100 && !revealed(server).length; i++) await page.waitForTimeout(20);
    assert.deepEqual(revealed(server), [["left/reveal", "J:\\素材整理\\tools\\cmake-4.5.0"]]);
    assert.equal(await back(), true);
  } finally { await done(); }
});

test("a path can be copied from the menu, and a marked text as ever", async () => {
  const { page, done } = await visit(windows({}, { left: { found: leftResult } }));
  try {
    await openCard(page);
    await watchCopies(page, true);
    const row = card(page).locator("[data-row=l2]"), other = card(page).locator("[data-row=l4]");
    await row.locator(".name").click({ button: "right" });
    await menu(page).getByRole("menuitem", { name: "复制路径" }).click();
    await page.locator(".toast", { hasText: "已复制" }).waitFor();
    assert.deepEqual(await page.evaluate(() => copied), ["J:\\素材整理\\temp\\edge-profile"]);
    // With a text marked, the browser's own menu comes, but only on that row.
    const native = (l, at = ".path") => l.evaluate((e, at) => { const b = e.querySelector(at).getBoundingClientRect(); return e.dispatchEvent(new PointerEvent("contextmenu", { bubbles: true, cancelable: true, button: 2, pointerType: "mouse", clientX: b.x + 5, clientY: b.y + 5 })); }, at);
    await row.locator(".path").first().evaluate((e) => getSelection().selectAllChildren(e));
    assert.deepEqual([await native(row), await menu(page).count()], [true, 0]);
    assert.deepEqual([await native(row, ".num"), await menu(page).count()], [false, 1], "beside it, it is the row they mean");
    await page.keyboard.press("Escape");
    assert.deepEqual([await native(other), await menu(page).count()], [false, 1]);
  } finally { await done(); }
});

test("in a deep check the menu leads to either copy, and to the rest that is large", async () => {
  const { page, server, done } = await visit(windows({ state: deepResult() }), { path: "#deep" });
  try {
    const at = "J:\\素材整理\\", row = page.locator(".item.twin", { hasText: "录像清单" }).first();
    await choose(page, server, row, "打开所在文件夹");
    await choose(page, server, row, "打开留下的那份所在文件夹");
    await page.locator(".duo .item").nth(1).locator(".name").click({ button: "right" });
    assert.deepEqual(await entries(page), ["打开所在文件夹", "复制路径"], "the other one has a row of its own");
    await page.keyboard.press("Escape");
    await choose(page, server, page.locator(".duo .item").nth(1), "打开所在文件夹");
    await choose(page, server, page.locator(".item.twin", { hasText: "最多的是 .unity" }), "打开所在文件夹");
    assert.deepEqual(revealed(server).map((c) => c[1]), [at + "录像清单-第二版-60帧.rar", at + "录像清单-第二版-60帧", at + "资料包第三版.zip", at + "旧工作区\\export"]);
    assert.equal(await page.locator(".twin input:checked").count(), 0);
  } finally { await done(); }
});

test("away from Windows the other button brings the menu it always did", async () => {
  const { page, server, done } = await visit();
  try {
    await page.locator(".group-head").first().click();
    assert.equal(await page.locator(".group.open .item[data-row]").first().evaluate((e) => e.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, cancelable: true }))), true);
    assert.equal(await menu(page).count(), 0);
    assert.deepEqual(server.calls, []);
  } finally { await done(); }
});

// Takes of a film: one nobody used for days, one for a day, and one that was used
// just now.
const filmed = () => {
  const r = leftResult(), of = (id, name, bytes, days, rested) => ({ ...r.units[1], id, path: `${r.units[1].root}\\temp\\${name}`, signs: ["film", "redo"], mentioned: 0, mentions: [], bytes, since: "2026-12-11T13:21:00Z", days, rested });
  r.units.push(of("t1", "takes", 3.5e9, 4, true), of("t2", "second", 700e6, 1, false), of("t3", "third", 90e6, 0, false));
  return r;
};

test("a recording is ticked by hand and in no other way, however long nobody used it", async () => {
  const left = { found: filmed };
  const { page, server, done } = await visit(windows({}, { left }));
  try {
    const store = project(page, "素材整理"), on = async () => (await store.locator(".twin").evaluateAll((l) => l.filter((e) => e.querySelector("input")?.checked).map((e) => e.dataset.row))).sort();
    const bin = dock(page).getByRole("button", { name: /^放进回收站/ });
    await store.locator(".group-head").click();
    assert.match(await store.locator(".left-head").textContent(), /6 项6\.1 GB/);
    assert.equal(await store.locator(".left-note button").count(), 0, "nothing offers to tick them");
    assert.deepEqual([await on(), await bin.isVisible()], [[], false]);
    assert.match(await store.locator("[data-row=t1]").textContent(), /^takes删了要重录成片已做好 · 4 天没用 · temp/);
    assert.match(await store.locator("[data-row=t2]").textContent(), /成片已做好 · 1 天没用 · temp/);
    assert.match(await store.locator("[data-row=t3]").textContent(), /成片已做好 · 刚用过/);
    assert.doesNotMatch(await store.locator("[data-row=l2]").textContent(), /天没用|刚用过/);
    assert.match(await store.locator("[data-row=t1] .path").getAttribute("title"), /temp\\takes\n最后用到：12月11日\n天数只算你用过 AI 的日子$/);
    const reset = dock(page).getByRole("button", { name: "恢复默认" });
    assert.equal(await reset.isDisabled(), true);
    await store.locator("[data-row=t1] input").click();
    assert.match(await store.locator(".left-head").textContent(), /6 项 · 已选 1 项/);
    assert.deepEqual([await on(), await reset.isDisabled()], [["t1"], false]);
    await dock(page).getByRole("button", { name: /^放进回收站 3\.5 GB/ }).waitFor();
    await store.locator("[data-row=t1] input").click();
    assert.deepEqual(await on(), []);

    // What the user ticked stays so after the next scan.
    await store.locator("[data-row=l2] input").click();
    left.held = true;
    await page.getByRole("button", { name: "重新扫描" }).click();
    await card(page).getByText("正在找 AI 干活剩下的").waitFor();
    assert.deepEqual(await on(), ["l2"], "nor while it goes on");
    assert.equal(await dock(page).getByRole("button", { name: /^放进回收站 298 MB/ }).isDisabled(), true, "a list that is old cleans nothing");
    assert.deepEqual(await store.locator(".group-row input").evaluate((e) => [e.indeterminate, e.disabled]), [true, true], "nor does its project, which holds nothing else");
    left.held = false;
    await store.locator("[data-row=t1] input:enabled").waitFor();
    assert.deepEqual(await on(), ["l2"]);
    await reset.click();
    assert.deepEqual([await on(), await reset.isDisabled()], [[], true]);

    // The boxes for all of them, and for the project, leave them out. The last question says how long it was.
    await store.locator(".left-head input").click();
    assert.deepEqual(await on(), ["l4"]);
    await store.locator(".left-head input").click();
    await store.locator(".group-row input").click();
    if (!(await on()).length) await store.locator(".group-row input").click();
    assert.deepEqual(await on(), ["l4"]);
    for (const id of ["t1", "t2"]) await store.locator(`[data-row=${id}] input`).click();
    await dock(page).getByRole("button", { name: /^放进回收站/ }).click();
    const asked = await sheet(page).locator(".pairs").textContent();
    assert.match(asked, /成片已做好 · 4 天没用 · 删了要重录/);
    assert.match(asked, /成片已做好 · 1 天没用 · 删了要重录/);
    assert.doesNotMatch(asked, /刚用过/);
    await sheet(page).getByRole("button", { name: "取消" }).click();
    assert.deepEqual(server.calls.filter((c) => c.name === "left/clean"), []);
  } finally { await done(); }
});

test("takes nobody touched for a week say how long that is, whether or not a film came of them", async () => {
  const since = (days) => new Date(Date.now() - (days * 24 + 1) * 36e5).toISOString();
  const alone = () => { const r = filmed(), of = (id) => r.units.find((u) => u.id === id); Object.assign(of("t2"), { rested: true, signs: ["film", "redo", "untouched"], since: since(13) }); Object.assign(of("t3"), { signs: ["undone", "redo"], since: since(7) }); return r; };
  const { page, done } = await visit(windows({}, { left: { found: alone } }));
  try {
    const store = project(page, "素材整理");
    await store.locator(".group-head").click();
    assert.match(await store.locator("[data-row=t2]").textContent(), /成片已做好 · 13 天没碰/);
    assert.match(await store.locator("[data-row=t3]").textContent(), /录了没剪完 · 7 天没碰/);
    assert.match(await store.locator("[data-row=t2] .path").getAttribute("title"), /最后用到：[^\n]+$/, "no days are shown that would need explaining");
  } finally { await done(); }
});

test("takes that are held back whatever the days say, say why", async () => {
  const held = () => { const r = filmed(), of = (id) => r.units.find((u) => u.id === id); of("t1").signs.push("spoken", "untouched"); of("t2").signs.push("asked"); of("t3").signs.push("long"); of("t1").rested = false; return r; };
  const { page, done } = await visit(windows({}, { left: { found: held } }));
  try {
    const store = project(page, "素材整理"), text = (id) => store.locator(`[data-row=${id}]`).textContent();
    await store.locator(".group-head").click();
    assert.match(await text("t1"), /成片已做好 · 你提过这些录屏/);
    assert.match(await text("t2"), /成片已做好 · 可能还要改，先放 7 天/);
    assert.match(await text("t3"), /成片已做好 · 录得很久，先看一眼/);
    assert.doesNotMatch(await store.locator("[data-row=t2] .path").getAttribute("title"), /天数只算/, "no days are shown that would need explaining");
    await store.locator("[data-row=t2] input").click();
    await dock(page).getByRole("button", { name: /^放进回收站/ }).click();
    const asked = await sheet(page).locator(".pairs").textContent();
    assert.match(asked, /成片已做好 · 1 天没用/);
    assert.doesNotMatch(asked, /先放 7 天/);
  } finally { await done(); }
});

test("takes that were used since are no longer ticked, and their row says so", async () => {
  let used = false;
  const found = () => { const r = filmed(); if (used) Object.assign(r.units.find((u) => u.id === "t1"), { rested: false, days: 0 }); return r; };
  const left = { found }, { page, done } = await visit(windows({}, { left }));
  try {
    const store = project(page, "素材整理"), row = (id) => store.locator(`[data-row=${id}]`), on = async () => (await store.locator(".twin").evaluateAll((l) => l.filter((e) => e.querySelector("input")?.checked).map((e) => e.dataset.row))).sort();
    await store.locator(".group-head").click();
    for (const id of ["t1", "t2"]) await row(id).locator("input").click();
    assert.deepEqual(await on(), ["t1", "t2"]);
    used = left.held = true;
    await page.getByRole("button", { name: "重新扫描" }).click();
    await page.locator(".facts .more", { hasText: "正在找 AI 剩余…" }).waitFor();
    left.held = false;
    await row("t1").getByText("刚用过").waitFor();
    assert.deepEqual(await on(), ["t2"], "what they ticked knowing that it was used lately stays so");
  } finally { await done(); }
});

test("a take used again since it was ticked needs a fresh choice even if it is rested", async () => {
  let used = false;
  const found = () => {
    const r = filmed();
    if (used) Object.assign(r.units.find((u) => u.id === "t1"), { rested: true, since: new Date().toISOString(), days: 0 });
    return r;
  };
  const left = { found }, { page, done } = await visit(windows({}, { left }));
  try {
    const store = project(page, "素材整理"), row = store.locator("[data-row=t1]"), on = async () => await store.locator(".twin input:checked").count();
    await store.locator(".group-head").click();
    await row.locator("input").click();
    assert.equal(await on(), 1);
    used = left.held = true;
    await page.getByRole("button", { name: "重新扫描" }).click();
    await page.locator(".facts .more", { hasText: "正在找 AI 剩余…" }).waitFor();
    assert.equal(await on(), 1, "keep the old choice while the scan is still reading");
    left.held = false;
    await row.locator("input:enabled").waitFor();
    assert.equal(await on(), 0, "the newer since date invalidates the old choice");
  } finally { await done(); }
});

test("a take reselected after only its since date changed stays ticked on the next scan", async () => {
  let since = "2026-12-11T13:21:00Z";
  const found = () => { const r = filmed(); r.units.find((u) => u.id === "t1").since = since; return r; };
  const left = { found }, { page, done } = await visit(windows({}, { left }));
  try {
    const store = project(page, "素材整理"), row = store.locator("[data-row=t1]"), on = async () => await store.locator(".twin input:checked").count();
    await store.locator(".group-head").click();
    await row.locator("input").click();
    assert.equal(await on(), 1);

    since = new Date().toISOString();
    left.held = true;
    await page.getByRole("button", { name: "重新扫描" }).click();
    await page.locator(".facts .more", { hasText: "正在找 AI 剩余…" }).waitFor();
    left.held = false;
    await row.locator("input:enabled").waitFor();
    assert.equal(await on(), 0, "the previous choice expires when since alone changes");

    await row.locator("input").click();
    assert.equal(await on(), 1);
    left.held = true;
    await page.getByRole("button", { name: "重新扫描" }).click();
    await page.locator(".facts .more", { hasText: "正在找 AI 剩余…" }).waitFor();
    left.held = false;
    await row.locator("input:enabled").waitFor();
    assert.equal(await on(), 1, "a fresh choice uses the new since date");
  } finally { await done(); }
});

test("a box that can tick none of them says why", async () => {
  const early = () => { const r = filmed(), root = r.units[1].root; r.units = r.units.filter((u) => u.root !== root || ["l2", "t2", "t3"].includes(u.id)); r.units.find((u) => u.id === "t3").signs.push("unclear"); r.units.find((u) => u.id === "t2").signs.push("offered"); return r; };
  const { page, done } = await visit(windows({}, { left: { found: early } }));
  try {
    const store = project(page, "素材整理"), box = store.locator(".left-head input"), said = () => box.evaluate((e) => [e.disabled, e.indeterminate, e.title]);
    await store.locator(".group-head").first().click();
    await box.waitFor();
    assert.deepEqual(await said(), [true, false, "没有另一份，要清就逐项勾"]);
    assert.deepEqual(await store.locator(".group-row input").evaluate((e) => [e.disabled, e.title]), [true, "没有另一份，要清就逐项勾"], "nor can its project, which holds nothing else");
    assert.match(await store.locator("[data-row=t3]").textContent(), /成片已做好 · 有句话没听懂，先看一眼/);
    assert.match(await store.locator("[data-row=t2]").textContent(), /成片已做好 · 问过要不要删，还没定/);
    await store.locator("[data-row=t2] input").click();
    assert.deepEqual(await said(), [false, false, ""], "one was ticked by hand, and can be taken back with it");
    await box.click();
    assert.deepEqual([await store.locator(".twin input:checked").count(), (await said())[0]], [0, true]);
  } finally { await done(); }
});

test("nothing stays ticked once a clean-up was tried", async () => {
  const { page, server, done } = await visit(windows({}, { left: { found: filmed, refused: { t1: "没有移入回收站: 检查后有改动" } } }));
  try {
    const store = project(page, "素材整理");
    await store.locator(".group-head").click();
    await store.locator("[data-row=t1] input").click();
    await dock(page).getByRole("button", { name: /^放进回收站 3\.5 GB/ }).click();
    await sheet(page).locator(".danger").click();
    await store.locator("[data-row=t1]").getByText("没有动").waitFor();
    assert.equal(await store.locator(".twin input:checked").count(), 0);
    // It is said where nobody has to unfold a project to see it.
    await page.locator(".toast.bad", { hasText: "1 项没有动" }).waitFor();
    assert.match(await card(page).textContent(), /1 项没有动/);
    assert.deepEqual(server.calls.filter((c) => c.name === "left/clean").map((c) => c.body.picks.map((p) => p.id)), [["t1"]]);
  } finally { await done(); }
});

test("the number at the top is what is ticked, for the recycle bin as well", async () => {
  const left = { found: filmed, held: true };
  const { page, done } = await visit(windows({}, { left }));
  try {
    const lead = page.locator(".summary .lead"), said = async (pattern) => { await lead.filter({ hasText: pattern }).waitFor(); await still(page); return (await lead.textContent()).replace(/\s+/g, ""); };
    const alone = await said(/可以放心清理/), rebuilt = alone.match(/(\d+)项能重新生成/)[1];
    left.held = false;
    await page.locator(".facts .more", { hasText: /^AI 还剩下/ }).waitFor();
    assert.equal(await said(/可以放心清理/), alone, "what was found is not counted before it is ticked");
    await project(page, "素材整理").locator(".group-head").click();
    await project(page, "素材整理").locator("[data-row=t1] input").click();
    const both = await said(/已选中/), sum = async () => (await dock(page).locator("strong").textContent()).replace(/\s+/g, "");
    assert.ok(both.includes(await sum()), `${both} is what the line below says: ${await sum()}`);
    assert.ok(both.includes(`${rebuilt}项能重新生成·1项放进回收站`), both);
    // It does not shrink and grow again because of another scan.
    left.held = true;
    await page.getByRole("button", { name: "重新扫描" }).click();
    await page.locator(".facts .more", { hasText: "正在找 AI 剩余…" }).waitFor();
    assert.ok((await said(/已选中/)).includes("1项放进回收站"));
    left.held = false;
    await page.locator(".facts .more", { hasText: /已勾 3\.5 GB$/ }).waitFor();
    await project(page, "素材整理").locator("[data-row=t2] input").click();
    assert.ok((await said(/已选中/)).includes("2项放进回收站"));
  } finally { await done(); }
});

test("a double click does what one does, and marked text never eats a click", async () => {
  const { page, done } = await visit(windows({}, { left: { found: leftResult } }));
  try {
    await openCard(page);
    await card(page).evaluate((e) => e.scrollIntoView());
    await still(page);
    const row = (id) => card(page).locator(`[data-row=${id}]`), on = () => card(page).locator(".twin input:checked").evaluateAll((l) => l.map((e) => e.closest("[data-row]").dataset.row));
    const twice = async (x, y) => { await page.mouse.move(x, y); for (const clickCount of [1, 2]) { await page.mouse.down({ clickCount }); await page.mouse.up({ clickCount }); await page.waitForTimeout(60); } };
    // The second half hits whatever lies below the menu.
    await row("l2").locator(".name").click({ button: "right" });
    const b = await menu(page).getByRole("menuitem", { name: "打开所在文件夹" }).boundingBox();
    await twice(b.x + 40, b.y + b.height / 2);
    assert.deepEqual([await menu(page).count(), await on()], [0, []]);
    await page.waitForTimeout(550);
    const box = await row("l3").boundingBox();
    await twice(box.x + box.width - 200, box.y + box.height / 2);
    assert.deepEqual(await on(), ["l3"]);
    await row("l3").locator("input").click();
    // Marking a path ticks nothing. The next click anywhere else counts again.
    const p = await row("l2").locator(".path").first().boundingBox();
    await page.mouse.move(p.x + 2, p.y + 8);
    await page.mouse.down();
    await page.mouse.move(p.x + 90, p.y + 8, { steps: 4 });
    await page.mouse.up();
    assert.notEqual(await page.evaluate(() => getSelection().toString()), "");
    assert.deepEqual(await on(), []);
    await row("l3").locator(".name").click();
    assert.deepEqual([await on(), await page.evaluate(() => getSelection().toString())], [["l3"], ""]);
  } finally { await done(); }
});

test("the key for menus opens it by the row, and the keyboard never gets lost", async () => {
  const many = () => { const r = leftResult(), u = r.units[1]; r.units = Array.from({ length: 20 }, (_, i) => ({ ...u, id: `m${i}`, path: `J:\\素材整理\\temp\\take-${i}`, bytes: 1e9 - i * 1e6 })); return r; };
  const { page, done } = await visit(windows({}, { left: { found: many } }));
  try {
    const store = project(page, "素材整理"), at = () => page.evaluate(() => [document.activeElement.tagName, document.activeElement.closest("[data-row]")?.dataset.row]);
    await store.locator(".group-head").click();
    await still(page);
    await store.locator("[data-row=m1] input").focus();
    if (engine === "webkit") await store.locator("[data-row=m1] input").dispatchEvent("contextmenu"); // it has no such key
    else await page.keyboard.press("ContextMenu");
    assert.equal(await page.evaluate(() => document.activeElement.textContent), "打开所在文件夹", "it stands on the first entry");
    await page.keyboard.press("Escape");
    assert.deepEqual(await at(), ["INPUT", "m1"]);
    await store.getByRole("button", { name: /^另外 12 项/ }).press("Enter");
    assert.deepEqual(await at(), ["INPUT", "m8"]);
    // What is put under never clean is gone, and the next one takes its place.
    await store.locator("[data-row=m1]").getByRole("button", { name: "永不清理" }).press("Enter");
    await store.locator("[data-row=m1]").waitFor({ state: "detached" });
    assert.equal((await at())[1], "m2");
    // Leaving the page takes the menu along.
    await store.locator("[data-row=m2] .name").click({ button: "right" });
    await page.evaluate(() => { location.hash = "history"; });
    await menu(page).waitFor({ state: "detached" });
  } finally { await done(); }
});

test("what is ticked stays in sight under a filter, and in the numbers", async () => {
  const { page, done } = await visit(windows({}, { left: { found: filmed } }));
  try {
    const hint = page.locator(".facts .more", { hasText: "AI 还剩下" });
    await project(page, "素材整理").locator(".group-head").click();
    await project(page, "素材整理").locator("[data-row=t1] input").click();
    await hint.getByText("已勾 3.5 GB").waitFor();
    const key = page.locator(".legend .key", { hasText: "依赖" });
    await key.click();
    await card(page).getByText("已选 1 项").waitFor();
    await dock(page).getByRole("button", { name: "全不选" }).click();
    assert.doesNotMatch(await hint.textContent(), /已勾/);
    await key.click();
    await project(page, "素材整理").waitFor();
    await key.click();
    assert.equal(await card(page).count(), 0, "with nothing ticked they are of no kind");
  } finally { await done(); }
});
