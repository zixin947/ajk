// What only Windows has: what agents left behind, and the deep check of a folder.
import test from "node:test";
import assert from "node:assert/strict";
import { dock, sheet, still, visit } from "./browser.mjs";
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
  const { page, server, done } = await visit(windows({ readMs: 1600 }));
  try {
    await page.locator(".group-head", { hasText: "storefront" }).click();
    await page.getByRole("button", { name: "深入检查这个文件夹" }).click();
    await page.getByRole("progressbar", { name: "正在检查 storefront" }).waitFor();
    assert.deepEqual(asks(server), [{ path: "C:\\Users\\sam\\code\\storefront" }]);
    assert.equal(await page.getByRole("radio", { name: "清理" }).getAttribute("aria-checked"), "true", "it belongs to the clean-up page");
    await page.getByRole("button", { name: "返回清理" }).click();
    const card = page.locator("[data-row=deep]");
    await card.getByText("正在检查 storefront").waitFor();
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
    await page.route("**/api/deep", async (route) => {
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
    assert.match(await units(page).nth(1).textContent(), /系统没有放进回收站，已经直接删除549 MB$/);
    assert.doesNotMatch(await units(page).nth(1).textContent(), /已放进回收站/);
  } finally { await done(); }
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
  const stopped = "清理中途停止: 历史记录写不进去: 磁盘已满", lost = "系统没有放进回收站，已经直接删除";
  for (const [marks, label, headline, words] of [
    [[{ gone: "path" }, { gone: "path", warning: lost }, { error: "检查后有改动" }], "已放进回收站", "1.5GB", "1 项空间不会马上腾出来，清空回收站后才会。清理中途停止：历史记录写不进去：磁盘已满"],
    [[{ gone: "path", warning: lost }, { error: "检查后有改动" }], "", "1 项没有进回收站，已经直接删除", "清理中途停止：历史记录写不进去：磁盘已满"],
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
  const { page, server, done } = await visit(windows({}, { left: { found: leftResult, readMs: 900 }, scanMs: 200 }));
  try {
    await card(page).getByText("正在对照文件和对话").waitFor();
    assert.equal(await page.getByRole("button", { name: "重新扫描" }).isEnabled(), true);
    assert.equal(await page.locator(".dock").isVisible(), true, "the ordinary list can be cleaned meanwhile");
    assert.equal(await page.locator(".twin, .left-head").count(), 0);
    await project(page, "素材整理").getByText("AI 剩余 3 项").waitFor();
    assert.equal(await card(page).isVisible(), false, "all there is to say is in the projects");
    await page.getByRole("button", { name: "另有 3.3 GB 可能是 AI 剩下的" }).click();
    await project(page, "素材整理").locator(".twin").first().waitFor();
    assert.equal(await page.locator(".twin").count(), 3, "the project with the most is opened");
    assert.equal(await page.locator(".left-head input:checked, .twin input:checked").count(), 0);
    const before = lookedFor(server);
    await page.waitForTimeout(1200);
    assert.equal(lookedFor(server), before, "an answer is not asked for again");
    await page.getByRole("button", { name: "重新扫描" }).click();
    await card(page).getByText("正在对照文件和对话").waitFor();
    assert.equal(await page.locator(".twin").count(), 0);
    await project(page, "素材整理").locator(".twin").first().waitFor();
  } finally { await done(); }
});

test("a list from an earlier day is not looked into", async () => {
  const { page, server, done } = await visit(windows({}, { left: { found: leftResult }, stale: true, scanMs: 1200 }));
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
    assert.match(await row("l3").textContent(), /frames文件夹.*编译时生成的 · 后来没再用过/);
    assert.match(await row("l1").textContent(), /downloads文件夹static-analysis\\downloads.*AI 下载的安装包或压缩包 · 交付时没提到 · 后来没再用过.*1\.5 GB12 个文件/);
    assert.match(await row("l4").textContent(), /压缩包里的每个文件都已经原样解压在那里另一份留着tools\\cmake-4\.5\.0/);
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
    assert.match(words, /其中 2 项是 AJK 判断没人再用的，没有另一份留下/);
    assert.match(words, /清空回收站后才会/);
    await sheet(page).locator(".danger").click();
    await card(page).getByText("已放进回收站 2 项，1.5 GB").waitFor();
    assert.deepEqual(server.calls.filter((c) => c.name === "left/clean").map((c) => c.body.picks), [["l2", "l3", "l4"].map((id) => ({ id, side: "path" })).sort((a, b) => a.id.localeCompare(b.id))]);
    assert.match(await row("l2").textContent(), /没有动：检查后有改动/);
    assert.equal(await row("l3").locator("input").count(), 0);
    assert.equal(await card(page).locator("input:checked").count(), 0);
    await page.getByRole("button", { name: "另有 1.8 GB 可能是 AI 剩下的" }).waitFor();
  } finally { await done(); }
});

// Two of these projects hold other things to clean, and the third holds nothing else.
const joined = (extra = {}) => windows({}, { left: { found: () => {
  const r = leftResult(["c:\\users\\sam\\CODE\\storefront", there("/Users/sam/code/ledger-engine")]);
  r.units.push({ ...r.units[1], id: "l5", root: "D:\\film", path: "D:\\film\\temp\\take-1", mentioned: 0 });
  return r;
}, ...extra.left }, ...extra.more });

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
    assert.match(await fold.textContent(), /3 项 · 没有自动勾选1\.8 GB$/);
    await fold.click();
    await store.getByText("可能看错").waitFor();
    assert.deepEqual(await store.locator("[data-row]").evaluateAll((all) => all.slice(0, 4).map((e) => e.dataset.row.split(" ")[0])), ["left", "l2", "l3", "l4"], "they come first, as the rest may be long");
    assert.equal(await store.locator(".left-head input:checked, .twin input:checked").count(), 0);
    assert.equal(await store.locator(".group-row input").evaluate((e) => e.indeterminate), true, "the rest of it is ticked");
    // All of the project, and then all but the leftovers.
    await store.locator(".group-row input").click();
    assert.equal(await store.locator(".group-row input").evaluate((e) => e.checked && !e.indeterminate), true);
    assert.equal(await store.locator(".twin input:checked").count(), 3);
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
    await page.locator(".facts .more", { hasText: "可能是 AI 剩下的" }).click();
    await project(page, "ledger-engine").locator(".left-part.open [data-row=l1]").waitFor(); // the project with the most
  } finally { await done(); }
});

test("takes of a finished film go with all the rest, and are said to be gone for good", async () => {
  const { page, server, done } = await visit(joined({ left: { found: () => {
    const r = leftResult(["c:\\users\\sam\\CODE\\storefront", there("/Users/sam/code/ledger-engine")]);
    r.units.push({ ...r.units[1], id: "l6", path: `${r.units[1].root}\\temp\\takes`, signs: ["made", "film", "redo"], mentioned: 0, mentions: [], bytes: 3.5e9 });
    r.units.push({ ...r.units[3], id: "l7", path: `${r.units[1].root}\\a.mp4`, keep: `${r.units[1].root}\\参考\\a.mp4`, kind: "file", why: "earlier", mentioned: 7, mentions: ["1.csv", "2.csv", "3.csv", "4.csv", "5.csv"] });
    return r;
  } } }));
  try {
    const store = project(page, "storefront"), on = (id) => store.locator(`[data-row=${id}] input`).isChecked();
    await store.getByText("AI 剩余 5 项").waitFor();
    await store.locator(".group-head").click();
    await store.getByRole("button", { name: /^AI 干活剩下的/ }).click();
    assert.match(await store.locator("[data-row=l6]").textContent(), /成片已经做好，这是做它用过的录制片段或画面删了只能重新录制或重新生成3\.5 GB/);
    assert.match(await store.locator("[data-row=l7]").textContent(), /多出来的一份，另一份更早就在这里另一份留着参考\\a\.mp41\.csv、2\.csv、3\.csv 等 7 个文件 里写着它的路径/);
    await store.locator(".left-head input").click();
    assert.deepEqual([await on("l2"), await on("l6"), await on("l7")], [true, true, true]);
    assert.equal(await store.locator(".left-head input").evaluate((e) => e.checked && !e.indeterminate), true);
    await store.locator(".left-head input").click();
    assert.equal(await store.locator(".twin input:checked").count(), 0);
    await store.locator("[data-row=l6]").click();
    assert.equal(await store.locator(".left-head input").evaluate((e) => e.indeterminate), true);
    await dock(page).getByRole("button", { name: /^放进回收站 3\.5 GB/ }).click();
    await sheet(page).getByText("其中 1 项（3.5 GB）是做成片用过的录制片段，删了只能重录。").waitFor();
    assert.equal(await sheet(page).locator(".pairs").getByText("删了只能重新录制或重新生成").count(), 1);
    await sheet(page).locator(".danger").click();
    await store.locator("[data-row=l6]").getByText("已放进回收站").waitFor();
    assert.deepEqual(server.calls.filter((c) => c.name === "left/clean").map((c) => c.body.picks.map((p) => p.id)), [["l6"]]);
  } finally { await done(); }
});

test("a project stays while it holds leftovers, and a project of nothing else can be ticked", async () => {
  const { page, done } = await visit(joined());
  try {
    const engine = project(page, "ledger-engine"), film = project(page, "film");
    await engine.getByText("AI 剩余 1 项").waitFor();
    await film.locator(".group-row input").click();
    assert.match(await dock(page).textContent(), /放进回收站 298 MB…/);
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
    await card(page).getByText("5 项 · 没有自动勾选").waitFor();
  } finally { await done(); }
});

test("leftovers fit into a project in a narrow window, and warnings are not hidden", async () => {
  const long = "一个没有空格也没有标点的很长的文件夹名字".repeat(4);
  for (const lang of ["zh", "en"]) {
    const { page, done } = await visit(windows({}, { lang, left: { found: () => { const r = leftResult(); r.units[1].path = `${r.units[1].root}\\${long}\\${long}`; r.warnings = ["有 2 个会话读不出来，这次什么也没有列出"]; return r; } } }), { viewport: { width: 420, height: 700 } });
    try {
      await project(page, "素材整理").locator(".group-head").click();
      await project(page, "素材整理").locator(".twin").first().waitFor(); // it holds nothing else, so they show at once
      const spill = await page.evaluate(() => Math.max(...[...document.querySelectorAll("main *")].map((e) => e.getBoundingClientRect().right)) - innerWidth);
      assert.ok(spill <= 1, lang);
      assert.match(await card(page).textContent(), lang === "en" ? /4 items, listed with their projects/ : /4 项，列在各个项目里 · 有 2 个会话读不出来/);
    } finally { await done(); }
  }
});

test("a leftover that some file names says so, in the list and before it goes", async () => {
  const { page, done } = await visit(windows({}, { left: { found: leftResult } }));
  try {
    await openCard(page);
    const row = (id) => card(page).locator(`[data-row=${id}]`);
    assert.match(await row("l2").textContent(), /make\.py、tools\\cut\.py 里写着它的路径，清理后那里会找不到它/);
    assert.doesNotMatch(await row("l3").textContent(), /写着它的路径/);
    for (const id of ["l2", "l3"]) await row(id).locator("input").click();
    await dock(page).getByRole("button", { name: /^放进回收站/ }).click();
    assert.equal(await sheet(page).getByText("make.py、tools\\cut.py 里写着它的路径").count(), 1);
  } finally { await done(); }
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
    await card(page).getByText("3 项 · 没有自动勾选").waitFor();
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
    await card(none.page).getByText("没有发现干完活留下的东西").waitFor();
    assert.equal(await none.page.getByText("可能是 AI 剩下的").isVisible(), false);
  } finally { await none.done(); }
  const only = await visit(windows({}, { items: [], left: { found: leftResult } }));
  try {
    await only.page.getByRole("button", { name: "另有 3.3 GB 可能是 AI 剩下的" }).click();
    await card(only.page).locator(".twin").first().waitFor();
    assert.equal(await only.page.locator(".dock").isVisible(), false);
    await only.page.locator("[data-row=l3] input").click();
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
    await card(page).getByText("4 项 · 没有自动勾选").waitFor();
    assert.equal(await retry.count(), 0);
  } finally { await done(); }
});

test("leftovers follow the search box, and fit a narrow window in either language", async () => {
  const long = "一个没有空格也没有标点的很长的文件夹名字".repeat(4);
  const found = () => { const r = leftResult(); r.units[1].path = `${r.units[1].root}\\${long}\\${long}`; r.warnings = ["有 2 个会话读不出来，这次什么也没有列出"]; return r; };
  for (const lang of ["zh", "en"]) {
    const { page, done } = await visit(windows({}, { lang, left: { found } }), { viewport: { width: 420, height: 700 } });
    try {
      await openCard(page);
      const spill = () => page.evaluate(() => Math.max(...[...document.querySelectorAll("main *, dialog *")].map((e) => e.getBoundingClientRect().right)) - innerWidth);
      assert.ok(await spill() <= 1, lang);
      await card(page).locator(".group-row input").click();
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
  const found = () => { const r = leftResult(); r.units = Array.from({ length: 30 }, (_, i) => ({ ...r.units[1], id: "m" + i, path: `${r.units[1].root}\\temp\\take-${i}`, bytes: (30 - i) * 1e7 })); return r; };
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
    await page.route("**/api/history/detail", (route) => route.fulfill({ json: { items: [{ type: "item", kind: "duplicate", path: "J:\\素材整理\\资料包第三版.zip", result: { bytes: 281e6, warning: "系统没有放进回收站，已经直接删除" } }, { type: "item", kind: "duplicate", path: "J:\\素材整理\\a.mp4", result: { bytes: 0, error: "要留下的那份变了或不在了" } }, { type: "item", kind: "leftover", path: "J:\\素材整理\\frames", result: { bytes: 1.4e9 } }] } }));
    await page.locator(".group-head").first().click();
    await page.getByText("重复文件 · J:\\素材整理\\资料包第三版.zip").waitFor();
    await page.getByText("已经直接删除").waitFor();
    await page.getByText("要留下的那份变了或不在了").waitFor();
    await page.getByText("AI 剩余 · J:\\素材整理\\frames").waitFor();
  } finally { await done(); }
});
