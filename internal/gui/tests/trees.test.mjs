// Whole worktrees on macOS. Git removes some of them. Those with something in them that Git
// does not have only go to the Trash, and only by a tick on that very row.
import test from "node:test";
import assert from "node:assert/strict";
import * as model from "../assets/js/model.js";
import { reason, setLang, treeHolds, treeWhy, undoWhy } from "../assets/js/i18n.js";
import { card, dock, endpoint, everywhere, press, sheet, still, unfold, visit, widen } from "./browser.mjs";
import { few, inside, many, one, plain, toBin } from "./trees.mjs";
import { fixture } from "./mock.mjs";
import { wholes } from "./temps.mjs";

globalThis.document ??= { documentElement: {} };
const group = (page, name) => card(page, "junk").locator(`.group[data-row="project /Users/sam/code/${name}"]`), head = (box) => box.locator(".group-head").first();
const row = (page, id) => page.locator(`.item[data-row="${id}"]`), summary = (page) => page.locator(".summary");
const bundle = (page) => page.locator('.group[data-row^="trees "]'), box = (of) => of.locator(".group-row input").first();
const plans = (server) => server.calls.filter((c) => c.name === "plan").map((c) => c.body);
const ask = async (page) => { await dock(page).locator(".btn.ink").click(); await sheet(page).locator(".sheet-foot .btn").nth(1).waitFor(); await still(page); };
const confirm = async (page) => { await page.waitForTimeout(420); await sheet(page).locator(".danger").click(); }; // the button takes no click right after it appears
const finished = async (page) => { await page.locator(".summary.finished").waitFor(); await still(page); };
const text = (of) => of.innerText();

test("one for the Trash is never ticked by itself, by a group or by a tick for another", () => {
  const [, , , mixed] = few(), direct = few()[1];
  assert.equal(model.toTrash(mixed), true);
  assert.equal(model.toTrash(direct), false);
  for (const odd of [mixed, { ...mixed, defaultSelected: true }]) {
    assert.equal(model.together(odd), false);
    assert.equal(model.byHand(odd), true);
    assert.equal(model.byDefault(odd), false);
    assert.equal(model.selection([odd], new Map()).size, 0);
  }
  assert.equal(model.byHand({ ...mixed, protected: "正被占用" }), false);
  assert.equal(model.together(direct), true, "what Git removes goes with its group, as before");
  const kept = (next) => { const ticks = new Map([[mixed.id, true]]); model.lapse(ticks, [mixed], next); return ticks.has(mixed.id); };
  assert.equal(kept([{ ...mixed }]), true);
  for (const change of [{ deleteMode: "git-worktree-remove" }, { size: { bytes: 1.6e9, status: "complete" } }, { lastActivity: new Date().toISOString() }, { notice: "整棵工作树移入废纸篓" }]) assert.equal(kept([{ ...mixed, ...change }]), false, JSON.stringify(change));
  assert.equal(kept([]), false);
  const ticks = new Map([[direct.id, true]]);
  model.lapse(ticks, [direct], [{ ...direct, deleteMode: "trash" }]);
  assert.equal(ticks.has(direct.id), false, "it was ticked as something else");
});

test("with a worktree ticked, what is in it is not counted again, and goes the same way", () => {
  const items = few(), idx = model.index(items), sums = (...on) => model.totals(items, model.selection(items, new Map(on.map((id) => [id, true]))), idx);
  const none = sums(), bin = sums("mixed"), both = sums("mixed", "clean");
  assert.deepEqual([none.chosen, none.trash, none.free, none.more], [1.7e9, 0, 500e6, 900e6], "less what is ticked in them already");
  assert.deepEqual([bin.chosen, bin.trash, bin.free, bin.more], [1.1e9, 1.5e9, 500e6, 0], "what is in it is not freed now");
  assert.deepEqual([both.chosen, both.trash, both.free, both.more], [1.6e9, 1.5e9, 0, 0]);
  assert.equal(both.count, 3);
  assert.equal(both.sure, 2);
  // What is said to be left is what ticking it adds.
  for (const list of [few(), many(), [...few(), ...many(), ...wholes()]]) {
    const at = model.index(list), chosen = model.selection(list, new Map()), left = model.unpicked(list, chosen, at), was = model.totals(list, chosen, at);
    const all = model.totals(list, new Set(list.filter(model.selectable).map((i) => i.id)), at), free = model.totals(list, new Set([...chosen, ...list.filter(model.together).map((i) => i.id)]), at);
    assert.equal(free.chosen - was.chosen, left.free);
    assert.equal(all.chosen + all.trash - was.chosen - was.trash, left.free + left.trash);
  }
  const stay = many().filter((i) => i.id.startsWith("stay"));
  assert.deepEqual(model.unpicked(stay, new Set(), model.index(stay)), { free: 0, trash: 0 }, "nothing of what has to stay");
  const loose = [few()[3], { ...few()[4], defaultSelected: false }];
  assert.deepEqual(model.unpicked(loose, new Set(), model.index(loose)), { free: 600e6, trash: 900e6 }, "the group can pick the child alone, leaving only the balance for the Trash");
  assert.deepEqual(model.unpicked([loose[1]], new Set(), model.index(loose)), { free: 600e6, trash: 0 }, "but by itself where only that is shown");
});

test("the first line says how much more could go, and each project says its part", async () => {
  for (const [lang, top, harbor, lantern, notes, after] of [
    ["zh", "还有 7.8 GB 工作区可以手动清，3.0 GB 可以手动移到废纸篓", "还能手动清 500 MB、移到废纸篓 900 MB", "还能手动清 8.4 GB、移到废纸篓 2.1 GB", "还能手动清 874 MB", "还有 7.3 GB 工作区可以手动清，2.1 GB 可以手动移到废纸篓"],
    ["en", "If you pick them, 7.8 GB of worktrees can still be cleaned and 3.0 GB can go to the Trash", "500 MB more to pick, 900 MB for the Trash", "8.4 GB more to pick, 2.1 GB for the Trash", "874 MB more to pick", "If you pick them, 7.3 GB of worktrees can still be cleaned and 2.1 GB can go to the Trash"],
  ]) {
    const { page, done } = await visit({ items: [...few(), ...many(), ...fixture().slice(0, 5)], lang });
    try {
      await still(page);
      assert.ok((await text(summary(page))).includes(top), await text(summary(page)));
      for (const [name, said] of [["harbor", harbor], ["lantern", lantern], ["notes-app", notes]]) assert.ok((await text(head(group(page, name)))).includes(said), await text(head(group(page, name))));
      assert.doesNotMatch(await text(head(group(page, "storefront"))), /手动|to pick/, "all of it is ticked");
      const total = await text(group(page, "lantern").locator(".num").first());
      await head(group(page, "harbor")).click();
      await row(page, "mixed").locator("input").check();
      await row(page, "clean").locator("input").check();
      await still(page);
      assert.ok((await text(summary(page))).includes(after), await text(summary(page)));
      assert.doesNotMatch(await text(head(group(page, "harbor"))), /手动|to pick/);
      assert.equal(await text(group(page, "lantern").locator(".num").first()), total);
      assert.match(await text(dock(page)), lang === "zh" ? /另有 1\.5 GB 移到废纸篓/ : /1\.5 GB more goes to the Trash/);
    } finally { await done(); }
  }
  for (const [items, said, not] of [
    [[few()[1]], "还有 900 MB 工作区可以手动清", "废纸篓"], [[few()[3]], "还有 1.5 GB 可以手动移到废纸篓", "手动清"],
    [[plain("a", "a", "node_modules", 1e9, 20), ...many().filter((i) => i.id.startsWith("stay"))], "可以放心清理", "可以手动"],
  ]) {
    const { page, done } = await visit({ items });
    try {
      await still(page);
      assert.ok((await text(summary(page))).includes(said), said);
      assert.ok(!(await text(summary(page))).includes(not), said);
      assert.doesNotMatch(await text(summary(page)), /最近都有改动/, "they have been idle");
    } finally { await done(); }
  }
});

test("no box for several takes one that goes to the Trash, and the defaults leave it out", async () => {
  const { page, server, done } = await visit({ items: [...few(), ...many()] }), bins = [...few(), ...many()].filter(model.toTrash).filter(model.selectable).map((i) => i.id);
  const none = async (when) => { await still(page); assert.doesNotMatch(await text(dock(page)), /废纸篓/, when); for (const id of bins) if (await row(page, id).count()) assert.equal(await row(page, id).locator("input").isChecked(), false, `${when}: ${id}`); };
  try {
    for (const name of ["lantern", "harbor"]) { await head(group(page, name)).click(); }
    await head(bundle(page)).click();
    await none("as found");
    for (const name of ["lantern", "harbor"]) { await box(group(page, name)).check(); await none(`all of ${name}`); }
    assert.equal(await box(group(page, "harbor")).evaluate((e) => e.indeterminate), false, "what it does not take leaves nothing half ticked");
    await box(bundle(page)).uncheck();
    await box(bundle(page)).check();
    await none("all worktrees");
    for (const by of ["Agent", "类型"]) {
      await page.getByRole("radio", { name: by }).click();
      for (const each of await card(page, "junk").locator(":scope > .group > .group-row input").all()) await each.check();
      await none(by);
    }
    await page.getByRole("radio", { name: "项目" }).click();
    await row(page, "mixed").locator("input").check();
    await still(page);
    assert.match(await text(dock(page)), /另有 1\.5 GB 移到废纸篓，清空后才腾出/);
    await dock(page).getByRole("button", { name: "恢复默认" }).click();
    await none("as at first");
    await row(page, "bin-3").locator("input").check();
    await dock(page).getByRole("button", { name: "全不选" }).click();
    await none("nothing at all");
    await box(bundle(page)).check();
    await ask(page);
    assert.deepEqual(plans(server).at(-1).ids.toSorted(), many().filter((i) => i.id.startsWith("free") && !i.id.endsWith("deps")).map((i) => i.id).toSorted(), "one tick takes all that can go at once, and nothing that is in one of them twice");
  } finally { await done(); }
});

test("dozens of them stand in one line, what can go at once first and what has to stay last", async () => {
  const order = (page) => page.evaluate(() => [...document.querySelectorAll(".item[data-row]")].filter((e) => e.offsetParent && !e.closest("[inert]")).map((e) => e.dataset.row.split("-")[0]));
  const once = (all) => all.filter((x, n) => x !== all[n - 1]);
  const { page, done } = await visit({ items: many() });
  try {
    await unfold(page, head(group(page, "lantern")));
    assert.match(await text(head(bundle(page))), /工作区\s+30 个能直接清 · 9 个能移到废纸篓 · 7 个现在不能清\s+9\.5 GB/);
    assert.equal(await box(bundle(page)).getAttribute("aria-label"), "选择能直接清的 30 个工作区，7.3 GB");
    await unfold(page, head(bundle(page)));
    assert.deepEqual(once(await order(page)), ["free", "bin", "stay", "lantern", "bin", "free"], "then the rest of the project");
    const heads = await bundle(page).locator(".hint").allInnerTexts();
    assert.match(heads[0], /能直接清的 30 个，共 7\.3 GB。移除后不能撤销，本地分支会留着。/);
    assert.match(heads[1], /能移到废纸篓的 9 个，共 2\.2 GB。里面有没存进 Git 的东西，要清就逐个勾。/);
    assert.match(heads[2], /现在不能清的 7 个，共 350 MB。/);
    const sizes = async (lot) => (await page.locator(`.item[data-row^="${lot}-"]:has(> .num)`).evaluateAll((all) => all.map((e) => parseFloat(e.querySelector(".num").innerText)))).slice(0, 9);
    const some = await sizes("bin");
    assert.deepEqual(some, some.toSorted((a, b) => b - a), "the largest first, in each of them");
    assert.equal(await row(page, "stay-3").locator("input").count(), 0);
    await row(page, "bin-3").locator("input").check();
    await still(page);
    assert.match(await text(head(bundle(page))), /另外逐个勾了 1 项/);
    assert.match(await text(group(page, "lantern").locator(".group-row").first()), /3\/34 \+1/);
    // Only worktrees: then there is no line for them, and the same order.
    await page.getByRole("radio", { name: "类型" }).click();
    await still(page);
    const kinds = card(page, "junk").locator('[data-row="kind worktree"]');
    await unfold(page, head(kinds));
    assert.equal(await bundle(page).count(), 0);
    assert.deepEqual(once(await order(page)), ["free", "bin", "stay"]);
    assert.equal(await kinds.locator(".hint").count(), 3);
    await page.getByRole("radio", { name: "项目" }).click();
    await page.locator(".key", { hasText: "临时工作区" }).click();
    await still(page);
    assert.deepEqual(once(await order(page)), ["free", "bin", "stay"], "and so where only they are shown");
  } finally { await done(); }
  const { page: other, done: over } = await visit({ items: few() });
  try {
    await head(group(other, "harbor")).click();
    await still(other);
    assert.equal(await bundle(other).count(), 0, "a few stand with the rest");
    assert.equal((await order(other)).at(-1), "mixed", "what only goes to the Trash comes last");
  } finally { await over(); }
});

test("each says in one sentence what is only in there, and what happens to it", async () => {
  const nasty = `<img src=x onerror="window.hacked=1">/`, long = "a-folder-with-a-name-that-does-not-end-".repeat(4) + "/";
  const items = [...few(), toBin("ignored", "harbor", ".codex/worktrees/7a8b/harbor", 1e9, 4, { ignoredPaths: [nasty, long] }), toBin("bare", "harbor", ".codex/worktrees/9c0d/harbor", 2e9, 4, { dirtyFiles: 1 })];
  const says = {
    zh: { mixed: /移到废纸篓\s+分支 feature\/mixed\s+有 3 个没提交的文件、2 个没推送的提交，还有被 Git 忽略的 \.verify、output、notes 等 5 个，会整个移到废纸篓，可以撤销/, bare: /有 1 个没提交的文件，会整个移到废纸篓，可以撤销/, ignored: /有被 Git 忽略的 <img src=x[^]*>、a-folder/, clean: /有 2 个没推送的提交，本地分支会留着/, fresh: /最近一天动过，里面还有没存进 Git 的东西。闲置满一天后重新扫描再看/, label: "选择 3c4d/harbor，1.5 GB，整个移到废纸篓", along: "随工作区一起移到废纸篓", with: "随工作区一起删除" },
    en: { mixed: /To the Trash\s+branch feature\/mixed\s+Holds 3 uncommitted files, 2 unpushed commits, and what Git ignores: \.verify, output, notes and more, 5 in all\. All of it goes to the Trash, and you can undo that/, bare: /Holds 1 uncommitted file\. All of it goes/, ignored: /Holds what Git ignores: <img src=x[^]*>, a-folder/, clean: /2 unpushed commits\. The local branch is kept/, fresh: /It changed in the last day and holds things that are not in Git\. Scan again once it has been idle for a day/, label: "Select 3c4d/harbor, 1.5 GB, all of it moved to the Trash", along: "Goes to the Trash with its worktree", with: "Removed with its worktree" },
  };
  for (const [lang, said] of Object.entries(says)) {
    const { page, done } = await visit({ items, lang });
    try {
      await head(group(page, "harbor")).click();
      await unfold(page, head(bundle(page)));
      for (const id of ["mixed", "bare", "ignored", "clean", "fresh"]) assert.match(await text(row(page, id)), said[id]);
      for (const id of ["mixed", "bare"]) assert.doesNotMatch(await text(row(page, id)), /整棵|工作树|登记/, "not in the backend's words");
      assert.equal(await row(page, "mixed").locator("input").getAttribute("aria-label"), said.label);
      assert.equal(await page.locator("main img").count(), 0);
      assert.equal(await page.evaluate(() => window.hacked), undefined);
      await row(page, "mixed").locator("input").check();
      await row(page, "clean").locator("input").check();
      await still(page);
      assert.equal(await text(row(page, "mixed-deps").locator(".cover")), said.along);
      assert.equal(await text(row(page, "clean-deps").locator(".cover")), said.with);
      assert.equal(await row(page, "mixed-deps").locator("input").isDisabled(), true);
    } finally { await done(); }
  }
});

test("why one has to stay is said in plain words", () => {
  const day = 86400e3, now = { lastActivity: new Date().toISOString() }, old = { lastActivity: new Date(Date.now() - 9 * day).toISOString() }, RECENT = "存在未提交或未跟踪改动或忽略的非产物，闲置不足一天或活动未知";
  setLang("zh");
  assert.equal(treeWhy({ ...now, protected: RECENT }), "最近一天动过，里面还有没存进 Git 的东西。闲置满一天后重新扫描再看");
  assert.equal(treeWhy({ ...old, protected: RECENT }), "里面有没存进 Git 的东西，又看不出上次什么时候动过，所以不清理");
  assert.equal(treeWhy({ protected: "内部产物：密钥或环境文件；内部产物：密钥或环境文件；正被占用" }), "里面有密钥或环境文件，可能只有这一份，所以不清理 · 有程序正在用它，用完再重新扫描");
  assert.equal(treeWhy({ protected: '忽略的非产物 "notes $1/"' }), "里面的 notes $1/ 被 Git 忽略，可能只有这一份，所以不清理");
  assert.notEqual(treeWhy({ protected: "Git 状态查询超时" }), treeWhy({ protected: "Git 状态命令失败" }), "no answer and an error are not the same");
  const every = ["含打包资源", "Git 状态未知", "隐藏文件状态未知", "子模块状态未知", "包含子模块", "存在被 Git 隐藏的本地文件", "Git 操作进行中 MERGE_HEAD", "未推送状态未知", "未推送或合并状态未知", "占用状态未知", "统计不完整", "大小未知或不完整", "白名单", "含 Agent 设置或记录", "含本地登录资料、浏览器数据或 Agent 设置", "无法检查登录资料", "嵌套 Git 仓库", "同步盘", "HEAD 未知", "工作树身份未知", "工作树已锁定", "Git 状态查询超时", "Git 状态命令失败", "扫描后 HEAD 或分支变化"];
  for (const why of every) {
    setLang("zh");
    assert.doesNotMatch(treeWhy({ protected: why }), /工作树|未知|非产物/, why);
    setLang("en");
    assert.doesNotMatch(treeWhy({ protected: why }), /[一-鿿]/, why);
  }
  assert.equal(treeHolds({}), "");
  assert.equal(treeHolds({ ignoredPaths: ["a/", "b/", "c/"] }), "Holds what Git ignores: a, b, c", "three are named");
  setLang("zh");
});

test("before it goes, what is freed now and what goes to the Trash stand apart, and nothing counts twice", async () => {
  const says = {
    zh: [/^清理 3 项，马上腾出约 1\.6 GB？/, /移除工作区\s+900 MB\s+提交仍在仓库里[^]*移除后不能撤销。其中 1 个有没推送的提交，本地分支会留着。/, /把整个工作区移到废纸篓\s+1\.5 GB\s+整个文件夹都会移走，包括没提交的和被忽略的文件。Git 登记会保留。撤销移回或清空废纸篓后，需要核对锁的归属并手动解锁。\s+清空废纸篓后才会真正腾出空间。[^]*~\/\.codex\/worktrees\/3c4d\/harbor\s+1\.5 GB\s+有 3 个没提交的文件、2 个没推送的提交，还有被 Git 忽略的 \.verify、output、notes 等 5 个/, /直接删除\s+700 MB/, "清理 1.6 GB", /把 1 个工作区整个移到废纸篓？/, "移到废纸篓"],
    en: [/^Clean 3 items and free about 1\.6 GB right away\?/, /Remove worktrees\s+900 MB[^]*This cannot be undone\. 1 of them has unpushed commits\. Its local branch is kept\./, /Move whole worktrees to the Trash\s+1\.5 GB[^]*After restoring from History or emptying the Trash, verify the lock owner and unlock manually\.\s+Space is only freed once you empty the Trash[^]*3c4d\/harbor\s+1\.5 GB\s+Holds 3 uncommitted files, 2 unpushed commits, and what Git ignores: \.verify, output, notes and more, 5 in all/, /Delete\s+700 MB/, "Clean 1.6 GB", /Move 1 whole worktree to the Trash\?/, "Move to the Trash"],
  };
  for (const [lang, [title, direct, bin, rest, go, alone, only]] of Object.entries(says)) {
    const { page, server, done } = await visit({ items: few(), lang });
    try {
      await head(group(page, "harbor")).click();
      for (const id of ["mixed", "clean"]) await row(page, id).locator("input").check();
      await ask(page);
      const said = await text(sheet(page));
      for (const words of [title, direct, bin, rest]) assert.match(said, words);
      assert.doesNotMatch(said, /整棵|保留 Git 登记|没法全部核对|could not be checked in full/);
      assert.equal(await text(sheet(page).locator(".danger")), go);
      assert.deepEqual(plans(server).at(-1).ids.toSorted(), ["clean", "harbor-deps", "mixed"], "what is in them is not asked for besides");
      await page.keyboard.press("Escape");
      for (const id of ["clean", "harbor-deps"]) await row(page, id).locator("input").uncheck();
      await row(page, "clean-deps").locator("input").uncheck();
      await ask(page);
      assert.match(await text(sheet(page)), alone);
      assert.equal(await text(sheet(page).locator(".danger")), only, "no space is promised");
    } finally { await done(); }
  }
});

test("while it runs, at the end and in the history the two stay apart, and it can be undone", async () => {
  for (const lang of ["zh", "en"]) {
    const zh = lang === "zh", { page, server, done } = await visit({ items: few(), lang, stepMs: Infinity });
    try {
      await head(group(page, "harbor")).click();
      for (const id of ["mixed", "clean"]) await row(page, id).locator("input").check();
      await ask(page);
      await confirm(page);
      await page.locator(".summary.working").waitFor();
      server.step(); server.step(); server.step();
      await page.waitForFunction(() => /1\.6/.test(document.querySelector(".summary .figure").innerText) && /1\.5 GB/.test(document.querySelector(".summary .sub").innerText));
      for (const id of ["mixed-deps", "clean-deps", "mixed", "clean"]) await row(page, id).waitFor({ state: "hidden" });
      server.step();
      await finished(page);
      const end = await text(summary(page));
      assert.match(end, zh ? /已腾出约\s+1\.6\s+GB[^]*清理了 3 项[^]*另有 1\.5 GB 移到了废纸篓，清空后才会腾出/ : /1\.6\s+GB[^]*3 items cleaned[^]*1\.5 GB more went to the Trash/);
      assert.equal(await row(page, "mixed").count() + await row(page, "mixed-deps").count(), 0, "nothing of it is on the list any more");
      await page.locator(".nav button").nth(1).click();
      const run = page.locator(".group[data-run]").first();
      await unfold(page, head(run));
      const past = await text(run);
      assert.match(past, zh ? /3 项 · 1\.5 GB 移到废纸篓\s+1\.6 GB/ : /3 items · 1\.5 GB moved to the Trash\s+1\.6 GB/);
      assert.match(past, zh ? /整个工作区 · ~\/\.codex\/worktrees\/3c4d\/harbor/ : /Whole worktree · ~\/\.codex\/worktrees\/3c4d\/harbor/);
      assert.equal(past.split(zh ? "整个工作区" : "Whole worktree").length, 2, "Git removed the other");
      const sent = page.waitForRequest(endpoint("undo"));
      await run.locator(".undo").click();
      await sent;
      await page.locator("#toasts").getByText(zh ? "已放回原处" : "Put back", { exact: true }).waitFor();
      await run.locator(".undo").waitFor({ state: "detached" });
    } finally { await done(); }
  }
});

test("when Undo cannot put it back, that and why stays on the page", async () => {
  const past = [{ runId: "T1", time: new Date().toISOString(), bytes: 1.5e9, trashBytes: 1.5e9, success: 1, failed: 0, complete: true, undoable: true, items: [{ type: "item", kind: "worktree", path: "/Users/sam/.codex/worktrees/3c4d/harbor", projectRoot: "/Users/sam/code/harbor", plannedBytes: 1.5e9, result: { bytes: 1.5e9, mode: "trash", trashPath: "/Users/sam/.Trash/harbor" } }] }];
  const changed = "未还原：工作树登记、锁或索引缺失或已变化", half = "目录已移回，工作树核验或解锁失败", end = (n) => `已还原 ${n} 项，失败 1 项，没有其他可还原项`;
  for (const [lang, stays, title, said] of [
    ["zh", changed + end(0), "没有放回去", /这个工作区没有放回去。它在 Git 里的登记、锁或暂存记录不见了，或者和移走时不一样。东西还在废纸篓里，请先别清空/],
    ["en", changed + end(0), "Nothing was put back", /This worktree was not put back\.[^]*still in the Trash/],
    ["zh", `已还原 "/Users/sam/x"；${half}${end(1)}`, "目录已移回，等待核验", /文件夹已经放回原处，但它在 Git 里的登记没核对上，或者没能解锁/],
    ["zh", half + "：请核对工作树登记和锁的归属，确认后手动解锁" + end(0), "目录已移回，等待核验", /手动解锁，再点撤销/],
    ["en", half + "：请核对工作树登记和锁的归属，确认后手动解锁" + end(0), "Folder put back, verification pending", /unlock manually, then retry Undo/],
    ["en", "something nobody has a word for", "Nothing was put back", /something nobody has a word for/],
    ["en", "谁也没见过的原因" + end(0), "Nothing was put back", /no reason was given/],
  ]) {
    const { page, done } = await visit({ past, stays, lang }, { path: "#history" });
    try {
      const run = page.locator('.group[data-run="T1"]');
      await press(page, run.locator(".undo"));
      await run.locator(".ask").waitFor();
      await still(page);
      const now = await text(run.locator(".ask"));
      assert.ok(now.startsWith(title), now);
      assert.match(now, said);
      assert.doesNotMatch(now, /已还原|失败 1 项|工作树/);
      if (lang === "en") assert.doesNotMatch(await text(run), /[一-鿿]/);
      assert.equal(await page.getByText(lang === "zh" ? "已放回原处" : "Put back", { exact: true }).count(), 0);
      assert.equal(await run.locator(".undo").isEnabled(), true, "it can be tried again");
      assert.equal(await run.locator(".undo").evaluate((e) => e === document.activeElement), true, "and the keyboard is still there");
      await page.locator(".nav button").first().click();
      await page.locator(".nav button").nth(1).click();
      assert.match(await text(page.locator('.group[data-run="T1"] .ask')), said, "it is there after a look elsewhere");
    } finally { await done(); }
  }
  assert.deepEqual(undoWhy(changed + "；" + changed + end(0)).said.length, 1, "the same is said once");
});

test("what is left to look at after one has gone, or stayed half way, is said with its place", async () => {
  const rest = "/Users/sam/code/harbor/.git/.ajk-deleting-ABC", staged = "/Users/sam/.codex/worktrees/1a2b/.ajk-deleting-DEF.rollback";
  for (const lang of ["zh", "en"]) {
    const { page, done } = await visit({ items: few(), lang, stepMs: 20, notes: { clean: `工作树已移除，登记残留：${rest}`, mixed: "有 3 个进程无法检查占用" } });
    try {
      await head(group(page, "harbor")).click();
      for (const id of ["mixed", "clean"]) await row(page, id).locator("input").check();
      await ask(page); await confirm(page); await finished(page);
      const notes = page.locator(".skips");
      assert.equal(await notes.count(), 1);
      assert.ok((await text(notes)).includes(rest));
      assert.doesNotMatch(await text(notes), lang === "zh" ? /工作树|残留|进程/ : /[一-鿿]/);
    } finally { await done(); }
    const { page: other, done: over } = await visit({ items: few(), lang, stepMs: 20, stuck: { clean: { path: staged, error: "工作树指针已变化\nrename: file exists；解锁失败：工作树登记、锁、HEAD 或索引不匹配" } } });
    try {
      await head(group(other, "harbor")).click();
      await row(other, "clean").locator("input").check();
      await ask(other); await confirm(other); await finished(other);
      const said = await text(other.locator(".failures"));
      assert.ok(said.includes(staged), said);
      assert.match(said, lang === "zh" ? /它在 Git 里的登记和扫描时对不上，所以没有清[^]*它在 Git 里还锁着[^]*先别删它，旁边要是有同名的 \.rollback/ : /Its entry in Git is not what it was[^]*still has it locked[^]*do not delete it/);
      if (lang === "en") assert.doesNotMatch(said, /[一-鿿]/);
    } finally { await over(); }
  }
});

test("the list does not move when the first scan ends, whatever can still be picked", async () => {
  // The second part has the temporary folders in it, and with them more to pick.
  for (const lang of ["zh", "en"]) for (const items of [[...few(), ...many()], few().slice(0, 1)]) await Promise.all([1080, 800, 761, 640, 400, 320].map(async (width) => {
    const { page, server, done } = await visit({ items, lang, scanned: false, scanMs: 600, untilTold: true, late: { items: wholes() } }, { viewport: { width, height: 900 } });
    try {
      await page.waitForFunction(() => { const all = [...document.querySelectorAll(".board .group")]; return all.length && all.every((g) => g.classList.contains("measured")); });
      await still(page);
      // What stands between them may break elsewhere once the sums are others, so it is left out.
      const tops = async () => { const at = []; for (const by of [0, 0.08, 0.15]) { await widen(page, by); at.push(await page.evaluate(() => Math.round(document.querySelector(".listbar").getBoundingClientRect().top - document.querySelector(".space").offsetHeight))); } await widen(page, 0); return at; };
      const before = await tops();
      server.finish();
      await page.locator(".dock-in").waitFor();
      await still(page);
      assert.deepEqual(await tops(), before, `${lang} ${width}`);
      server.finish();
      await card(page, "temp").locator("button.group-head").first().waitFor();
      await still(page);
      assert.match(await text(summary(page)), lang === "zh" ? /可以手动移到废纸篓/ : /can go to the Trash/);
      assert.deepEqual(await tops(), before, `${lang} ${width}, with the temporary folders`);
    } finally { await done(); }
  }));
});

test("the list and the question before it read well everywhere", async () => {
  const long = "a-folder-with-a-name-that-does-not-end-".repeat(4), items = [...few(), ...many().filter((_, n) => n % 4 < 2), toBin("long", "harbor", `.codex/worktrees/${long.slice(0, 39)}/harbor`, 1e9, 4, { dirtyFiles: 1234, unpushed: 88, ignoredPaths: [`${long}/`, "b/", "c/", "d/"] })].map((i) => ({ ...i, restoreCommand: "" })); // how to get one back is cut off where there is no room for it
  await everywhere({ items }, async (page) => {
    for (const name of ["lantern", "harbor"]) await head(group(page, name)).click();
    await bundle(page).nth(1).waitFor(); // all() takes what is there and does not wait
    for (const line of await bundle(page).all()) await head(line).click();
    for (const id of ["mixed", "long"]) await row(page, id).locator("input").check();
    return card(page, "junk");
  });
  await everywhere({ items }, async (page) => {
    await head(group(page, "harbor")).click();
    await bundle(page).first().waitFor();
    for (const line of await bundle(page).all()) await unfold(page, head(line));
    for (const id of ["mixed", "long", "clean"]) await row(page, id).locator("input").check();
    await ask(page);
    return sheet(page);
  });
});

test("an Undo that failed reads well everywhere", async () => {
  const long = "a-folder-with-a-name-that-does-not-end-".repeat(4);
  const past = [{ runId: "T1", time: new Date().toISOString(), bytes: 1.5e9, trashBytes: 1.5e9, success: 1, failed: 0, complete: true, undoable: true, items: [{ type: "item", kind: "worktree", path: `/Users/sam/${long}`, projectRoot: "/Users/sam/code/harbor", result: { bytes: 1.5e9, mode: "trash", trashPath: "/Users/sam/.Trash/harbor" } }] }];
  await everywhere({ past, stays: "未还原：工作树登记、锁或索引缺失或已变化已还原 0 项，失败 1 项，没有其他可还原项" }, async (page) => {
    await page.locator(".nav button").nth(1).click();
    await page.locator('[data-run="T1"] .undo').click();
    await page.locator(".ask").waitFor();
    return page.locator(".card:has(.ask)");
  });
});

test("a failed move keeps manual unlock instructions", () => {
  for (const lang of ["zh", "en"]) {
    setLang(lang);
    assert.match(reason("解锁失败：请核对工作树登记和锁的归属，确认后手动解锁").join(" "), lang === "zh" ? /锁的归属.*手动解锁/ : /lock owner.*unlocking manually/);
  }
  setLang("zh");
});
