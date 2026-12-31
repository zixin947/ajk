// Worktrees AJK leaves alone but has something to say about: the main
// repository is gone, only Git's entry is left, or someone locked it.
import test from "node:test";
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { existsSync, mkdirSync, mkdtempSync, realpathSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { card, dock, everywhere, press, sheet, unfold, visit, watchCopies } from "./browser.mjs";
import { AWKWARD, fixture, leftover, strays } from "./mock.mjs";

const all = () => [...fixture(), ...strays()], COPY = { name: "复制命令" }, SHOW = { name: "在文件夹中显示" };
const row = (page, path) => card(page, "held").locator(".item", { has: page.getByTitle(path, { exact: true }) });
const at = (page, id) => row(page, strays().find((i) => i.id === `stray-${id}`).path);
const open = async (page) => { await unfold(page, card(page, "held").locator(".group-head")); return card(page, "held"); };

test("each state says what it is and what can be done, ahead of what is merely protected", async () => {
  const { page, done } = await visit({ items: all() });
  try {
    const box = await open(page);
    assert.match(await box.locator(".group-head").innerText(), /受保护，不会清理\s*7 项/, "the two that were always here, and five more");
    assert.deepEqual(await box.locator(".item").evaluateAll((rows) => rows.map((r) => r.classList.contains("tell"))), [true, true, true, true, true, false, false]);
    assert.match(await at(page, "orphan").innerText(), /atlas[^]*~\/\.codex\/worktrees\/c19a\/atlas[^]*1\.2 GB[^]*找不到它的主仓库了[^]*可能有唯一一份没提交的代码，先打开看看，把要留的复制出来/);
    assert.doesNotMatch(await at(page, "orphan").innerText(), /git |~\/code\/atlas|删除|运行/, "no command, and not a word on where the repository was");
    assert.match(await at(page, "entry").innerText(), /大小未知[^]*文件夹已经不在了，只剩 Git 里的一条登记[^]*在 ~\/code\/ledger-engine 里运行[^]*同样的登记会一起清掉[^]*git worktree prune/);
    assert.doesNotMatch(await at(page, "entry").innerText(), /(^|\s)0 B/, "not measured is not nothing");
    assert.match(await at(page, "busy").innerText(), /640 MB[^]*被锁住了[^]*锁的原因：claude session 7f3a[^]*正在用它，先别解锁/);
    assert.match(await at(page, "idle").innerText(), /310 MB[^]*锁的原因：keep until review[^]*没有发现程序在用它。确认没人在用，再到 ~\/code\/storefront 里运行/);
    assert.match(await at(page, "odd").innerText(), /95\.0 MB\s*大小未测完[^]*未提交[^]*加锁时没有写原因[^]*看不出有没有程序在用它，先别解锁/);
    assert.doesNotMatch(await box.innerText(), /已退出|工作树/);
    assert.deepEqual(await Promise.all(["orphan", "entry", "busy", "idle", "odd"].map((id) => at(page, id).getByRole("button", SHOW).count())), [1, 0, 1, 1, 1], "there is no folder to show for a mere entry");
  } finally { await done(); }
});

test("what keeps something inside a worktree is said in plain words, and not twice", async () => {
  const [orphan, , , idle] = strays(), GIT = "；内部产物：Git 状态未知";
  const items = [...fixture(), { ...orphan, protected: orphan.protected + GIT }, { ...orphan, id: "both", path: `${orphan.path}-2`, protected: `${orphan.protected}${GIT}；内部产物：密钥或环境文件` }, { ...idle, protected: `工作树已锁定${GIT}` }];
  for (const [lang, git, keys] of [["zh", "里面有东西不能清理：Git 状态未知", "里面有东西不能清理：密钥或环境文件"], ["en", "Something inside cannot be cleaned: Could not read Git status", "Something inside cannot be cleaned: Contains keys or an .env file"]]) {
    const { page, done } = await visit({ items, lang });
    try {
      const box = await open(page), why = (path) => row(page, path).locator(".why").allInnerTexts();
      assert.deepEqual(await why(orphan.path), [], "that the repository is gone says it already");
      assert.deepEqual(await why(`${orphan.path}-2`), [keys]);
      assert.deepEqual(await why(AWKWARD), [git], "a lock is no reason for it");
      assert.doesNotMatch(await box.innerText(), lang === "en" ? /[一-鿿]/ : /内部产物/);
    } finally { await done(); }
  }
});

test("nothing unlocks a worktree that is in use, or may be", async () => {
  const [, , busy, idle] = strays();
  for (const programState of ["running", "unknown", undefined, "", "asleep"]) {
    const { page, done } = await visit({ items: [...fixture(), { ...idle, programState }, { ...busy, holders: undefined }] });
    try {
      const box = await open(page);
      assert.equal(await box.locator(".item.tell").count(), 2);
      assert.equal(await box.getByRole("button", COPY).count(), 0, String(programState));
      assert.doesNotMatch(await box.innerText(), /git worktree|没有发现/);
      assert.equal(await box.getByText("先别解锁").count(), 2);
    } finally { await done(); }
  }
});

test("they can be neither ticked nor cleaned, and count for nothing", async () => {
  const before = await visit({ items: fixture() }), after = await visit({ items: all() });
  try {
    for (const part of [".legend", ".figure"]) assert.equal(await after.page.locator(part).first().innerText(), await before.page.locator(part).first().innerText());
    const box = await open(after.page);
    assert.equal(await box.locator("input").count(), 0);
    assert.equal(await box.getByRole("button", { name: /清理|删/ }).count(), 1, "only the line itself, which says they are not cleaned");
    for (const item of await box.locator(".item.tell .name").all()) await item.click();
    await dock(after.page).getByRole("button", { name: "清理…" }).click();
    await sheet(after.page).locator(".danger").waitFor();
    assert.equal(after.server.calls[0].body.ids.some((id) => id.startsWith("stray-")), false);
  } finally { await before.done(); await after.done(); }
});

test("a command is copied as it is shown, by keyboard and without a clipboard too", async () => {
  for (const modern of [true, false]) {
    const { page, server, done } = await visit({ items: all() });
    try {
      await open(page);
      await watchCopies(page, modern);
      const copy = at(page, "idle").getByRole("button", COPY);
      await press(page, copy);
      await page.getByText("已复制。在终端里进入那个文件夹，粘贴后按回车").waitFor();
      await press(page, at(page, "entry").getByRole("button", COPY), " ");
      await page.waitForFunction(() => window.copied.length === 2);
      assert.deepEqual(await page.evaluate(() => window.copied), [await at(page, "idle").locator(".command").textContent(), "git worktree prune"]);
      assert.deepEqual(server.calls, [], "copying runs nothing");
      // From the card's line on, Tab gets to every button, and the page being drawn again leaves the keyboard where it is.
      await card(page, "held").locator(".group-head").focus();
      const met = [];
      for (let i = 0; i < 6; i++) { await page.keyboard.press("Tab"); met.push(await page.evaluate(() => document.activeElement.textContent || document.activeElement.title)); }
      assert.deepEqual(met, ["在文件夹中显示", "在文件夹中显示", "在文件夹中显示", "复制命令", "在文件夹中显示", "复制命令"]);
      await card(page, "caches").locator(".group-head").evaluate((e) => e.click());
      await page.waitForTimeout(300);
      assert.equal(await at(page, "entry").getByRole("button", COPY).evaluate((e) => e === document.activeElement), true);
    } finally { await done(); }
  }
});

test("the copied commands do to a real repository what the page says", { skip: process.platform === "win32" }, async () => {
  const home = realpathSync(mkdtempSync(join(tmpdir(), "ajk-worktrees-"))), root = join(home, "main repo"), tree = join(home, AWKWARD), gone = join(home, "gone");
  const env = { PATH: process.env.PATH, HOME: home, GIT_CONFIG_NOSYSTEM: "1", GIT_CONFIG_GLOBAL: "/dev/null" };
  const git = (...args) => execFileSync("git", args, { cwd: root, env, encoding: "utf8", stdio: "pipe" });
  try {
    mkdirSync(root); mkdirSync(dirname(tree), { recursive: true });
    git("init", "-q");
    writeFileSync(join(root, "a"), "a");
    git("add", "a");
    git("-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-qm", "a");
    git("worktree", "add", "-q", "--detach", tree); git("worktree", "add", "-q", "--detach", gone);
    git("worktree", "lock", "--reason", "$(touch hacked)", tree);
    rmSync(gone, { recursive: true });
    const [, entry, , idle] = strays(), project = { root, name: "main repo", agents: [] };
    const { page, done } = await visit({ items: [{ ...entry, project, path: gone }, { ...idle, project, path: tree, lockReason: "$(touch hacked)" }] });
    try {
      await open(page);
      await watchCopies(page, true);
      for (const path of [tree, gone]) await row(page, path).getByRole("button", COPY).click();
      await page.waitForFunction(() => window.copied.length === 2);
      const [unlock, prune] = await page.evaluate(() => window.copied), listed = () => git("worktree", "list", "--porcelain");
      assert.match(listed(), /^locked/m);
      execFileSync("/bin/sh", ["-c", unlock], { cwd: root, env, stdio: "pipe" });
      assert.doesNotMatch(listed(), /^locked/m);
      assert.equal(listed().includes(gone), true);
      execFileSync("/bin/sh", ["-c", prune], { cwd: root, env, stdio: "pipe" });
      assert.equal(listed().includes(gone), false);
      assert.equal(existsSync(join(tree, "a")), true, "the worktree itself is untouched");
      assert.equal(existsSync(join(root, "hacked")), false);
    } finally { await done(); }
  } finally { rmSync(home, { recursive: true, force: true }); }
});

test("what a lock or a path says stays text, and never gets into the command", async () => {
  const [orphan, , , idle] = strays(), nasty = `<img src=x onerror="window.hacked=1">'; rm -rf ~ #`;
  const { page, done } = await visit({ items: [...fixture(), { ...idle, lockReason: nasty }, { ...orphan, path: `/Users/sam/${nasty}`, project: { root: "/Users/sam/x", name: nasty, agents: [] } }] });
  try {
    const box = await open(page);
    assert.equal(await box.locator("bdi").textContent(), nasty);
    assert.equal(await box.locator(".name", { hasText: nasty }).count(), 1);
    assert.equal(await page.locator("main img").count(), 0);
    assert.equal(await page.evaluate(() => window.hacked), undefined);
    assert.doesNotMatch(await row(page, AWKWARD).locator(".command").textContent(), /rm -rf|img/);
  } finally { await done(); }
});

test("they read well in both languages and themes, down to a very narrow window", async () => {
  const deep = "/Users/sam/" + "a-rather-long-folder-name/".repeat(6).slice(0, -1);
  const long = strays(undefined, deep).map((i) => (i.lockReason ? { ...i, lockReason: "waiting-for-the-review-" + "x".repeat(137) } : i));
  await everywhere({ items: [...fixture(), ...long] }, open, async (page, box, lang) => {
    assert.equal(await box.getByText(lang === "zh" ? "大小未知" : "size unknown", { exact: true }).count(), 1);
    assert.equal(await box.getByText(lang === "zh" ? "大小未测完" : "size incomplete", { exact: true }).count(), 1);
    assert.doesNotMatch(await box.innerText(), /(^|\s)0 B/);
    for (const text of await box.locator(".tell .path, .tell .name").all()) assert.equal(await text.evaluate((e) => e.scrollWidth > e.clientWidth + 1), false, "names and paths are all there");
    for (const button of await box.getByRole("button", { name: lang === "zh" ? "复制命令" : "Copy command" }).all()) assert.equal(await button.isVisible(), true);
  });
});

const LEFT = "选择 worktrees/coupon", tick = (page, name = LEFT) => page.getByRole("checkbox", { name, exact: true });
const project = (page) => page.locator('.card[data-row="junk"] .group-head', { hasText: "storefront" });

test("a lock Claude Code left behind can be ticked, and is said to come off first", async () => {
  const { page, server, done } = await visit({ items: [...all(), leftover()], stepMs: 20 });
  try {
    await unfold(page, project(page));
    const trees = page.locator('.group[data-row^="trees "] .group-head');
    assert.match(await trees.innerText(), /工作区\s+2 个能直接清 · 3 个现在不能清/, "five of them share one line");
    await unfold(page, trees);
    const line = page.locator('[data-row="left"]');
    assert.match(await line.innerText(), /worktrees\/coupon[^]*已合并到 main[^]*Claude Code 留下的锁，程序已经退出。清理时会先解锁，再移除[^]*540 MB/);
    assert.equal(await line.getByRole("button", COPY).count(), 0, "no command where a tick will do");
    assert.equal(await tick(page).isChecked(), false, "never picked for the user");
    const box = await open(page);
    assert.equal(await box.locator(".item.tell").count(), 5, "the others stay as they were");
    assert.equal(await box.getByText("coupon").count(), 0);
    await dock(page).getByRole("button", { name: "全不选" }).click();
    await press(page, tick(page), " ");
    await press(page, dock(page).getByRole("button", { name: "清理…" }));
    const way = sheet(page).locator(".way", { hasText: "移除工作区" });
    await way.getByText("这 1 个还锁着。锁是 Claude Code 留下的，程序已经退出。确认后会先解锁，再移除。").waitFor();
    assert.match(await way.locator("li").innerText(), /coupon\s*先解锁 · 540 MB/);
    assert.deepEqual(server.calls.at(-1).body.ids, ["left"]);
    assert.equal(await page.evaluate(() => document.activeElement.textContent), "取消");
    await page.waitForTimeout(450); // the button takes no click before that
    await press(page, sheet(page).locator(".danger"));
    await page.locator(".finished").getByText("清理了 1 项").waitFor();
  } finally { await done(); }
});

test("together with others the confirmation says which of them are locked", async () => {
  const plain = fixture().find((i) => i.kind === "worktree" && !i.protected);
  for (const [lang, all, some, first] of [["zh", "清理…", /其中 1 个还锁着[^]*先解锁，再移除。提交仍在仓库里/, "先解锁 · 540 MB"], ["en", "Clean up…", /1 of them is still locked[^]*unlocked first and then removed\. Commits stay/, "unlock first · 540 MB"]]) {
    const { page, done } = await visit({ items: [{ ...plain, defaultSelected: true }, { ...leftover(), defaultSelected: true }], lang });
    try {
      await dock(page).getByRole("button", { name: all }).click();
      const way = sheet(page).locator(".way.care");
      await way.waitFor();
      assert.match(await way.innerText(), some);
      assert.deepEqual(await way.locator("li .num").allInnerTexts(), ["1.6 GB", first]);
      if (lang === "en") assert.doesNotMatch(await sheet(page).innerText(), /[一-鿿]/);
    } finally { await done(); }
  }
});

test("if any one of the three is missing, the lock stands and nothing can be ticked", async () => {
  const one = leftover();
  for (const change of [{ unlockable: false }, { unlockable: undefined }, { unlockable: "true" }, { protected: "正被占用" }, { protected: "工作树已锁定；存在未提交或未跟踪改动" }, { deleteMode: "report-only" }, { deleteMode: "permanent" }, { workspaceState: "something-newer" }]) {
    const { page, done } = await visit({ items: [...fixture(), { ...one, defaultSelected: true, ...change }] }), what = JSON.stringify(change);
    try {
      await project(page).click();
      assert.equal(await tick(page).count(), 0, what);
      await open(page);
      const line = row(page, one.path);
      await line.waitFor();
      assert.equal(await line.locator("input").count(), 0, what);
      assert.equal(await page.getByText("Claude Code 留下的锁").count(), 0, what);
      await dock(page).getByRole("button", { name: "清理…" }).click();
      await sheet(page).locator(".danger").waitFor();
      assert.equal(await sheet(page).getByText("解锁").count(), 0, what);
    } finally { await done(); }
  }
});

test("a lock that changed in the meantime is left alone, and said to be", async () => {
  for (const [lang, clean, said] of [["zh", "清理…", "它的锁在扫描之后变了，所以没有动它。重新扫描再看"], ["en", "Clean up…", "Its lock has changed since the scan, so it was left alone. Scan again"]]) {
    const { page, done } = await visit({ items: [{ ...leftover(), defaultSelected: true }], why: { left: "工作树锁已变化" }, lang, stepMs: 20 });
    try {
      await dock(page).getByRole("button", { name: clean }).click();
      await sheet(page).locator(".danger").click();
      await page.locator(".skips").getByText(said).waitFor();
    } finally { await done(); }
  }
});

test("a lock that can come off reads well everywhere, in the list and before it goes", async () => {
  const deep = "/Users/sam/" + "a-rather-long-folder-name/".repeat(4).slice(0, -1), nasty = `<img src=x onerror="window.hacked=1">`;
  const options = { items: [...fixture(), { ...leftover(undefined, deep), lockReason: nasty, size: { bytes: 540e6, status: "partial" }, defaultSelected: true }] };
  await everywhere(options, async (page) => { for (const line of await project(page).all()) await line.click(); return page.locator('.card[data-row="junk"]'); }, async (page, box, lang) => {
    assert.match(await page.locator('[data-row="left"] .num').innerText(), lang === "zh" ? /540 MB\s*大小未测完/ : /540 MB\s*size incomplete/);
    assert.equal(await page.locator("main img").count(), 0);
  });
  await everywhere(options, async (page, lang) => { await dock(page).getByRole("button", { name: lang === "zh" ? "清理…" : "Clean up…" }).click(); await sheet(page).locator(".danger").waitFor(); return sheet(page); });
});
