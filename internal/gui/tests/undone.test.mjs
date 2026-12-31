// What Undo has put back: marked where it is recorded, and no longer counted as in the Trash.
import test from "node:test";
import assert from "node:assert/strict";
import { card, endpoint, everywhere, press, sheet, still, unfold, visit } from "./browser.mjs";
import { MOVED } from "./mock.mjs";
import { few, one } from "./trees.mjs";
import * as model from "../assets/js/model.js";
import { setLang, treeWhy, undoWhy } from "../assets/js/i18n.js";

globalThis.document ??= { documentElement: {} };
const home = "/Users/sam", LOCK = "未还原：工作树登记、锁或索引缺失或已变化", end = (n, m = 1) => `已还原 ${n} 项，失败 ${m} 项，没有其他可还原项`;
const text = async (of) => (await of.innerText()).replace(/\s+/g, " ").trim();
const run = (page, id = "T1") => page.locator(`.group[data-run="${id}"]`), head = (of) => of.locator(".group-head").first();
const line = (page, path) => run(page).locator(".item", { has: page.getByTitle(path, { exact: true }) });
const tree = (name, bytes, extra = {}) => ({ type: "item", id: name, kind: "worktree", path: `${home}/.codex/worktrees/${name}/harbor`, projectRoot: `${home}/code/harbor`, plannedBytes: bytes, result: { bytes, mode: "trash", trashPath: `${home}/.Trash/${name}-harbor` }, ...extra });
const past = (items, extra = {}) => ({ runId: "T1", time: new Date().toISOString(), bytes: items.reduce((n, i) => n + (i.result.error ? 0 : i.result.bytes), 0), success: items.filter((i) => !i.result.error).length, failed: items.filter((i) => i.result.error).length, complete: true, undoable: true, items, ...extra });
const deps = { type: "item", id: "deps", kind: "dependency", path: `${home}/code/harbor/node_modules`, plannedBytes: 700e6, restoreCommand: "npm ci", restoreDir: `${home}/code/harbor`, result: { bytes: 700e6, mode: "permanent" } };
const undo = async (page) => { const sent = page.waitForResponse(endpoint("undo")); await run(page).locator(".undo").click(); await sent; };

test("what is back is taken off what is in the Trash, and what was freed stays", () => {
  for (const [undoneTrashBytes, is] of [[undefined, 0], [0, 0], [40, 40], [60, 60], [61, 60], [-1, 0], [NaN, 0], [null, 0]]) assert.equal(model.putBack({ bytes: 100, trashBytes: 60, undoneTrashBytes }), is, String(undoneTrashBytes));
  assert.equal(model.putBack({ bytes: 100, undoneTrashBytes: 40 }), 0, "nobody knows how much went there");
  assert.equal(model.putBack(undefined), 0);
});

test("all of it back: each says so, and nothing is in the Trash any more", async () => {
  for (const lang of ["zh", "en"]) {
    const zh = lang === "zh", { page, done } = await visit({ past: [past([deps, tree("3c4d", 1.5e9)])], lang }, { path: "#history" });
    try {
      await unfold(page, head(run(page)));
      assert.match(await text(head(run(page))), zh ? /2 项 · 1\.5 GB 移到废纸篓 700 MB/ : /2 items · 1\.5 GB moved to the Trash 700 MB/);
      assert.match(await text(page.locator(".summary")), zh ? /另有 1\.5 GB 移到废纸篓/ : /1\.5 GB more moved to the Trash/);
      const freed = await text(page.locator(".summary .figure"));
      await undo(page);
      await run(page).locator(".cover").waitFor();
      await still(page);
      assert.match(await text(line(page, tree("3c4d").path)), zh ? /^整个工作区 · [^ ]*harbor 预计 1\.5 GB · 已放回原处$/ : /^Whole worktree · [^ ]*harbor Estimate 1\.5 GB · Put back$/);
      assert.match(await text(line(page, deps.path)), /npm ci/, "that one was deleted, and is not back");
      assert.equal(await run(page).locator(".cover").count(), 1);
      assert.match(await text(head(run(page))), zh ? /2 项 · 已放回 1\.5 GB 700 MB/ : /2 items · 1\.5 GB put back 700 MB/);
      assert.doesNotMatch(await text(page.locator("main")), zh ? /移到废纸篓/ : /Trash/);
      assert.equal(await text(page.locator(".summary .figure")), freed);
      assert.equal(await run(page).locator(".undo, .ask").count(), 0);
      if (!zh) assert.doesNotMatch(await run(page).innerText(), /[一-鿿]/);
    } finally { await done(); }
  }
});

test("part of it back: the page reads again though Undo was refused, says which, and counts the rest", async () => {
  const items = () => [tree("3c4d", 1.5e9), tree("7a8b", 500e6)];
  for (const lang of ["zh", "en"]) {
    const zh = lang === "zh", { page, server, done } = await visit({ past: [past(items())], half: [items()[1].path], stays: `已还原 "${items()[0].path}"；${LOCK}${end(1)}`, lang }, { path: "#history" });
    try {
      await undo(page); // while it is folded
      await run(page).locator(".ask").waitFor();
      await run(page).locator(".cover").waitFor();
      await still(page);
      assert.match(await text(run(page).locator(".ask")), zh ? /^只放回了一部分 这个工作区没有放回去/ : /^Only some of it was put back This worktree was not put back/);
      assert.match(await text(line(page, items()[0].path)), zh ? /已放回原处$/ : /Put back$/);
      assert.match(await text(line(page, items()[1].path)), zh ? /预计 500 MB · 移到废纸篓，清空后才腾出$/ : /Estimate 500 MB · [^·]*Trash[^·]*$/);
      assert.match(await text(head(run(page))), zh ? /2 项 · 500 MB 移到废纸篓 · 已放回 1\.5 GB$/ : /2 items · 500 MB moved to the Trash · 1\.5 GB put back$/);
      assert.match(await text(page.locator(".summary")), zh ? /另有 500 MB 移到废纸篓/ : /500 MB more moved to the Trash/);
      // The same answer once more: it is read again all the same, and one is still back.
      const reads = () => server.calls.filter((c) => c.name === "history/detail").length, before = reads();
      await undo(page);
      await page.waitForFunction((n) => document.querySelectorAll('.group[data-run="T1"] .cover').length === n, 1);
      for (let i = 0; i < 40 && reads() === before; i++) await page.waitForTimeout(50);
      assert.ok(reads() > before, "what there is now was asked for again");
      await still(page);
      assert.match(await text(run(page).locator(".ask")), zh ? /^只放回了一部分/ : /^Only some of it/);
      assert.equal(await run(page).locator(".undo").isEnabled(), true);
      if (!zh) assert.doesNotMatch(await run(page).innerText(), /[一-鿿]/);
    } finally { await done(); }
  }
});

test("nothing is back on a second try, and what came back on the first still counts", async () => {
  const items = [tree("3c4d", 1.5e9, { undone: true }), tree("7a8b", 500e6)];
  const { page, done } = await visit({ past: [past(items, { undoneTrashBytes: 1.5e9 })], stays: LOCK + end(0) }, { path: "#history" });
  try {
    await undo(page);
    await run(page).locator(".ask").waitFor();
    await still(page);
    assert.match(await text(run(page).locator(".ask")), /^只放回了一部分/, "not that nothing is back");
  } finally { await done(); }
});

test("a branch is back without a size, and so is what went along with its folder", async () => {
  const folder = { ...tree("whole", 900e6, { movedIds: ["cache"], undone: true }), kind: "build", path: "/private/tmp/probe", projectRoot: "/private/tmp/probe" };
  const cache = { type: "item", id: "cache", kind: "build", path: "/private/tmp/probe/pip-cache", projectRoot: "/private/tmp/probe", plannedBytes: 0, result: { bytes: 0, mode: "permanent", error: "正被占用" + MOVED } };
  const branch = { type: "item", id: "b", kind: "branch", branch: "feature/old", repo: `${home}/code/harbor`, undone: true, restoreCommand: "git branch feature/old 9f2c1e7", result: { bytes: 0, mode: "branch-delete" } };
  for (const lang of ["zh", "en"]) {
    const zh = lang === "zh", { page, done } = await visit({ past: [past([folder, cache, branch], { undoneTrashBytes: 900e6, undoable: false })], lang }, { path: "#history" });
    try {
      await unfold(page, head(run(page)));
      const all = await text(run(page));
      assert.match(all, zh ? /已恢复这个分支/ : /Branch restored/);
      assert.doesNotMatch(all, /git branch/, "nothing is left to do for it");
      assert.match(all, zh ? /已随整个文件夹放回原处/ : /It is back with the whole folder/);
      assert.doesNotMatch(all, zh ? /移到废纸篓/ : /Trash/);
      if (!zh) assert.doesNotMatch(all, /[一-鿿]/);
    } finally { await done(); }
  }
});

test("older records say nothing of it, and read as before", async () => {
  const { page, done } = await visit({ past: [past([tree("3c4d", 1.5e9)], { undoable: false }), { ...past([tree("9c0d", 1e9)]), runId: "T0", trashBytes: undefined, undoneTrashBytes: 1e9, items: undefined }] }, { path: "#history" });
  try {
    await unfold(page, head(run(page)));
    assert.match(await text(run(page)), /1 项 · 1\.5 GB 移到废纸篓[^]*移到废纸篓，清空后才腾出/);
    assert.doesNotMatch(await text(page.locator("main")), /放回/, "that the Undo is gone does not tell");
    assert.match(await text(run(page, "T0")), /处理了 1\.0 GB/, "how much of that went there nobody knows");
  } finally { await done(); }
});

test("the page after a clean-up no longer has in the Trash what is back", async () => {
  for (const [ids, lang, before, after] of [
    [["mixed"], "zh", /^已移到废纸篓 1\.5 GB 清理了 1 项 清空废纸篓后才会真正腾出空间/, /^已放回原处 1\.5 GB (查看|磁盘|完成)/],
    [["mixed", "clean"], "zh", /^已腾出约 1\.6 GB 清理了 3 项 另有 1\.5 GB 移到了废纸篓，清空后才会腾出/, /^已腾出约 1\.6 GB 清理了 3 项 已放回 1\.5 GB/],
    [["mixed", "clean"], "en", /1\.5 GB more went to the Trash/, /1\.6 GB 3 items cleaned 1\.5 GB put back/],
  ]) {
    const { page, done } = await visit({ items: few().filter((i) => ids.length > 1 || i.id !== "harbor-deps"), lang, stepMs: 20 }), what = ids + lang;
    try {
      if (ids.length === 1) await page.locator(".dock-in").getByRole("button", { name: "全不选" }).click();
      await head(page.locator('.card[data-row="junk"] .group', { hasText: "harbor" })).click();
      for (const id of ids) await page.locator(`.item[data-row="${id}"] input`).check();
      await page.locator(".dock-in .btn.ink").click();
      await sheet(page).locator(".danger").click();
      await page.locator(".summary.finished").waitFor();
      await still(page);
      assert.match(await text(page.locator(".summary")), before, what);
      await page.locator(".nav button").nth(1).click();
      const first = page.locator(".group[data-run]").first();
      await first.locator(".undo").click();
      await first.locator(".undo").waitFor({ state: "detached" });
      await page.locator(".nav button").first().click();
      await still(page);
      assert.match(await text(page.locator(".summary")), after, what);
      assert.doesNotMatch(await text(page.locator(".summary")), lang === "zh" ? /废纸篓/ : /Trash/, what);
    } finally { await done(); }
  }
});

test("Undo that stopped since it could not be written down says that one is back", () => {
  for (const [lang, said] of [["zh", /已经放回原处，但没能记进历史，所以停在这里/], ["en", /is back where it was, but the history could not be updated/]]) {
    setLang(lang);
    for (const before of ["", '已还原 "/Users/sam/x"', "已还原分支 feature/old"]) {
      const why = undoWhy(`${before}已还原但无法记录撤销状态：write history.jsonl: no space left on device`);
      assert.deepEqual([why.lost, why.some, why.said.length], [true, true, 1], before);
      assert.match(why.said[0], said);
    }
  }
  setLang("zh");
  assert.deepEqual([undoWhy(LOCK + end(0)).lost, undoWhy("没有可还原项").said], [false, ["这次清理里没有能放回的东西"]]);
});

test("a worktree outside the folders AJK scans cannot be picked, is not counted, and says what to do", async () => {
  const away = one("away", "harbor", "elsewhere/harbor", 2e9, 40, { protected: "不在 AJK 扫描的文件夹里", deleteMode: "report-only" });
  for (const [lang, said] of [["zh", "它不在 AJK 扫描的文件夹里，所以不清理。想清的话，先用“添加文件夹”加上它所在的文件夹"], ["en", "It is outside the folders AJK scans, so it is left alone. To clean it, first add the folder it is in with “Add folder”"]]) {
    setLang(lang);
    assert.equal(treeWhy(away), said);
    const both = treeWhy({ protected: "含 Agent 设置或记录；不在 AJK 扫描的文件夹里" });
    assert.match(both, lang === "zh" ? /对话记录，所以不清理 · 它也不在 AJK 扫描的文件夹里$/ : /left alone · It is outside the folders AJK scans, too$/, "to add the folder would not be enough");
    const { page, done } = await visit({ items: [...few(), away], lang });
    try {
      assert.match(await text(page.locator(".summary .lead")), lang === "zh" ? /还有 500 MB 工作区可以手动清，900 MB 可以手动移到废纸篓/ : /500 MB of worktrees can still be cleaned and 900 MB can go to the Trash/);
      await unfold(page, head(card(page, "held")));
      const row = card(page, "held").locator(".item", { has: page.getByTitle(away.path, { exact: true }) });
      assert.ok((await text(row)).includes(said));
      assert.equal(await row.locator("input").count(), 0);
      assert.ok(await page.getByRole("button", { name: lang === "zh" ? "添加文件夹" : "Add folder" }).count(), "there is such a button");
    } finally { await done(); }
  }
  setLang("zh");
});

test("what is back reads well everywhere, and a click or a key on Undo leaves the keyboard there", async () => {
  const long = "a-folder-with-a-name-that-does-not-end-".repeat(4), items = [tree("3c4d", 1.5e9), tree("7a8b", 500e6), { ...tree(long, 1e9), undone: true }];
  await everywhere({ past: [past(items, { undoneTrashBytes: 1e9 })], half: [items[1].path], stays: `已还原 "x"；${LOCK}${end(1)}` }, async (page) => {
    await page.locator(".nav button").nth(1).click();
    await press(page, run(page).locator(".undo"));
    await run(page).locator(".cover").nth(1).waitFor();
    assert.equal(await run(page).locator(".undo").evaluate((e) => e === document.activeElement), true);
    return page.locator(".card:has(.ask)");
  });
});

test("an unlock failure retains its specific cause in both languages", () => {
  for (const lang of ["zh", "en"]) {
    setLang(lang);
    const detail = (cause) => undoWhy("目录已移回，工作树核验或解锁失败：" + cause).said.join(" ");
    assert.match(detail("工作树指针已变化"), lang === "zh" ? /指针已变化/ : /worktree pointer changed/);
    assert.match(detail("permission denied"), /permission denied/);
    assert.match(detail("open /样本/locked: permission denied"), /样本.*permission denied/);
  }
  setLang("zh");
});

test("restoring a regular folder leaves only outstanding worktree warnings", async () => {
  for (const lang of ["zh", "en"]) {
    const { page, done } = await visit({ lang });
    try {
      const update = async (ids) => page.evaluate(async (ids) => {
        const { accept, store } = await import("/js/store.js");
        const items = ["folder", "first", "second"].map((id) => ({
          id, kind: id === "folder" ? "build" : "worktree", path: "/sample/" + id,
          bytes: 100, trashPath: "/bin/" + id, warning: id === "folder" ? "" : "保留工作树锁，清空后需手动核验：error",
        }));
        const run = { runId: "mixed", status: "done", success: 3, total: 3, bytes: 300, trashBytes: 300, items };
        accept({ ...store.state, run, history: [{ ...run, undoneIds: ids, undoneTrashBytes: ids.length * 100 }] });
      }, ids);
      await update(["folder"]);
      await page.locator(".summary.finished").waitFor();
      assert.match(await text(page.locator(".summary")), lang === "zh" ? /部分项目已放回/ : /Some items were put back/);
      const warnings = page.locator(".summary .skips li");
      assert.equal(await warnings.count(), 2);
      await update(["folder", "first"]);
      assert.equal(await warnings.count(), 1);
      assert.match(await text(warnings), /second/);
    } finally { await done(); }
  }
});

test("a later receipt preparation failure stays visible after a successful restore", () => {
  for (const lang of ["zh", "en"]) {
    setLang(lang);
    for (const join of ["", "；"]) {
      const why = undoWhy('已还原 "/sample"' + join + "无法准备撤销记录：permission denied");
      assert.equal(why.some, true);
      assert.equal(why.lost, false);
      assert.match(why.said.join(" "), lang === "zh" ? /检查历史目录的权限/ : /Check permissions/);
    }
  }
  setLang("zh");
});
