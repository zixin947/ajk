// Caches of Cargo and Xcode, which AJK deletes by itself, and those of Gradle and
// Playwright, which are only shown.
import test from "node:test";
import assert from "node:assert/strict";
import { card, dock, everywhere, press, sheet, still, unfold, visit } from "./browser.mjs";
import { builds, caches, fixture } from "./mock.mjs";

const all = (more) => [...fixture(), ...caches(), ...builds(undefined, undefined, more)], NONE = /(^|[^\d.])0 ?B/, XCODE = "Xcode 构建数据";
const clean = (page) => dock(page).getByRole("button", { name: "清理…" }), none = (page) => dock(page).getByRole("button", { name: "全不选" }).click();
const open = async (page, xcode = true) => { const box = card(page, "caches"); await unfold(page, box.locator(".group-head").first()); if (xcode) await unfold(page, box.locator(".items .group-head")); return box; };
const row = (page, id) => page.locator(`[data-row="${id}"]`), derived = (page, name) => row(page, `xcode-derived-${name}-abcdefghijklmnopqrstuvwxyzaa`);

test("each tool has a name and a word on what cleaning it does", async () => {
  const { page, done } = await visit({ items: all() });
  try {
    const box = await open(page);
    assert.match(await row(page, "cargo-registry-cache-cache").innerText(), /^Cargo 下载缓存\s*~\/\.cargo\/registry\/cache\s*下载过的依赖包，清掉后会重新下载\s*清掉后，离线时可能无法构建[^]*730 MB$/);
    assert.match(await row(page, "cargo-registry-src-src").innerText(), /^Cargo 依赖源码[^]*重新解包或下载\s*清掉后，离线时可能无法构建[^]*2\.4 GB$/);
    assert.match(await row(page, "cargo-checkouts-checkouts").innerText(), /^Cargo 的 Git 依赖[^]*清掉后，离线时可能无法构建[^]*350 MB$/);
    assert.match(await row(page, "gradle-caches").innerText(), /^Gradle 缓存[^]*只显示占用。所有 Gradle 项目共用[^]*5\.2 GB$/);
    assert.match(await row(page, "playwright-ms-playwright").innerText(), /^Playwright 浏览器[^]*只显示占用。[^]*别的项目可能还在用[^]*1\.3 GB$/);
    assert.equal(await box.getByText("AJK 不清理它").count(), 3, "Homebrew, Gradle and Playwright, each once");
    assert.equal(await box.locator(".item input:checked").count(), 0, "never picked for the user");
    assert.doesNotMatch(await box.innerText(), NONE);
  } finally { await done(); }
});

test("Xcode has a line for each project, and never takes a folder for one", async () => {
  const { page, done } = await visit({ items: all() });
  try {
    const box = await open(page), group = box.locator(".items .group");
    assert.match(await group.locator(".group-head").innerText(), /^Xcode 构建数据\s*4 项\s*6\.0 GB$/);
    await group.getByText("Xcode 会重新生成这些构建数据和索引，清掉后下次构建会慢一些。项目本身不会动。").waitFor();
    assert.match(await derived(page, "Lantern").innerText(), /^Lantern\s*项目在 ~\/code\/Lantern\/Lantern\.xcodeproj[^]*3\.1 GB$/);
    assert.match(await derived(page, "Tidepool").innerText(), /^Tidepool\s*项目已不在\s*项目原来在 ~\/code\/Tidepool\/Tidepool\.xcodeproj[^]*1\.7 GB$/);
    assert.match(await derived(page, "Harbor").innerText(), /^Harbor\s*项目在 [^]*最近 7 天还用过，或者看不出上次什么时候用的，所以不清理[^]*940 MB$/);
    const lost = await derived(page, "Mismatch").innerText();
    assert.match(lost, /^Mismatch-abcdefghijklmnopqrstuvwxyzaa\s*~\/Library\/Developer\/Xcode\/DerivedData\/Mismatch-abcdefghijklmnopqrstuvwxyzaa\s*核实不了它属于哪个项目，所以不清理[^]*210 MB$/);
    assert.doesNotMatch(lost, /项目在|项目原来在|项目已不在/);
    assert.deepEqual(await group.locator(".item[data-row]").evaluateAll((rows) => rows.map((r) => r.querySelectorAll("input").length)), [1, 1, 0, 0]);
  } finally { await done(); }
});

test("what is only shown counts for nothing, and picking them all leaves it out", async () => {
  const { page, server, done } = await visit({ items: all() });
  try {
    // Go 9.4 and its modules 1.4, npx 0.42, Cargo 3.48, and the two of Xcode that can go, 4.8.
    assert.match(await page.locator(".legend").innerText(), /工具缓存\s*19\.5 GB/);
    await open(page);
    await none(page);
    await page.getByRole("checkbox", { name: "选择 开发工具缓存 的全部项" }).check();
    assert.match(await card(page, "caches").locator(".picked").innerText(), /9\/9/);
    await press(page, page.getByRole("checkbox", { name: `选择 ${XCODE} 的全部项` }), " ");
    assert.match(await card(page, "caches").locator(".picked").innerText(), /7\/9/);
    await press(page, page.getByRole("checkbox", { name: "选择 Tidepool", exact: true }), " ");
    await press(page, clean(page));
    await sheet(page).locator(".danger").waitFor();
    assert.deepEqual(server.calls[0].body.ids.filter((id) => /xcode|gradle|playwright|brew/.test(id)), ["xcode-derived-Tidepool-abcdefghijklmnopqrstuvwxyzaa"]);
    assert.deepEqual(await row(page, "gradle-caches").getByRole("button").evaluateAll((all) => all.map((b) => b.title)), ["在文件夹中显示"]);
  } finally { await done(); }
});

test("the confirmation tells what AJK deletes from what the tools clear themselves", async () => {
  const { page, done } = await visit({ items: all(), stepMs: 10 });
  try {
    await open(page);
    await none(page);
    await page.getByRole("checkbox", { name: "选择 开发工具缓存 的全部项" }).check();
    await clean(page).click();
    const way = (title) => sheet(page).locator(".way", { has: page.getByRole("heading", { name: title, exact: true }) });
    assert.match(await way("删除 Cargo 缓存").innerText(), /3\.5 GB[^]*直接删除，不能撤销。以后用到会重新下载，离线时可能无法构建。[^]*~\/\.cargo\/registry\/src/);
    assert.match(await way("删除 Xcode 构建数据").innerText(), /4\.8 GB[^]*直接删除，不能撤销。Xcode 会重新生成[^]*项目本身不会动。[^]*Lantern-abcdefghijklmnopqrstuvwxyzaa\s*3\.1 GB/);
    assert.doesNotMatch(await way("清空工具缓存").innerText(), /cargo|DerivedData/, "those are not cleared by a command");
    assert.equal(await way("直接删除").count(), 0);
    assert.doesNotMatch(await sheet(page).innerText(), NONE);
    await sheet(page).locator(".danger").click();
    await page.locator(".finished").getByText("清理了 9 项").waitFor();
  } finally { await done(); }
});

test("many projects stay behind one line until they are asked for", async () => {
  const { page, done } = await visit({ items: all(40) });
  try {
    const box = await open(page, false);
    await still(page);
    const high = await box.evaluate((e) => e.offsetHeight);
    assert.equal(await box.locator(".items > .item").count(), 10);
    assert.equal(await box.locator('[data-row^="xcode-derived"]').count(), 0);
    assert.ok(high < 900, `${high} px`);
    await press(page, box.locator(".items .group-head"));
    assert.equal(await box.locator('[data-row^="xcode-derived"]').count(), 44);
    await still(page);
    await press(page, box.locator(".items .group-head"));
    await still(page);
    assert.equal(await box.evaluate((e) => e.offsetHeight), high);
  } finally { await done(); }
});

test("a single project needs no line above it, and says what it is", async () => {
  const { page, done } = await visit({ items: builds().filter((i) => i.tool !== "xcode-derived" || i.project.name === "Lantern") });
  try {
    const box = await open(page, false);
    assert.equal(await box.locator(".items .group-head").count(), 0);
    assert.match(await derived(page, "Lantern").innerText(), /^Xcode 构建数据 · Lantern\s*项目在 ~\/code\/Lantern/);
  } finally { await done(); }
});

test("while the tool is running its caches wait, and say what to end first", async () => {
  for (const [lang, cargo, xcode] of [["zh", "Cargo 正在运行，编辑器里的 rust-analyzer 也算。等它结束后，再重新扫描", "Xcode 正在运行。先退出它，再重新扫描"], ["en", "Cargo is running, or rust-analyzer in your editor. Once it is done, scan again", "Xcode is running. Quit it, then scan again"]]) {
    const { page, done } = await visit({ items: builds().map((i) => (i.protected ? i : { ...i, protected: i.tool === "xcode-derived" ? "Xcode 正在运行" : "Cargo 正在运行" })), lang });
    try {
      const box = await open(page);
      assert.equal(await box.getByText(cargo).count(), 3);
      assert.equal(await box.getByText(xcode).count(), 2);
      assert.equal(await page.locator("input[type=checkbox]").count(), 0);
      assert.equal(await card(page, "held").count(), 0, "said in one place");
    } finally { await done(); }
  }
});

test("each reason the check of the packages gives stands on its row, in the language of the page", async () => {
  const whys = ["无法核实 Xcode 工作区路径", "最近七天仍有使用或时间未知", "包检出有未提交改动或额外文件", "检出含本地提交或缺少远端跟踪依据", "无法核实 Cargo 包解包标记或清单", "无法核实 Cargo Git 检出标记", "无法核实包的 Git 检出状态", "Cargo 缓存外层含未知文件或目录", "Swift 检出目录含额外内容", "包目录含符号链接", "包目录跨设备", "包目录含非普通文件", "包内容核对超时，无法确认安全", "无法核实 Xcode 项目目录", "Xcode 项目目录含不认识的文件或目录", "缓存目录跨设备", "嵌套 Git 仓库", "同步盘", "不是普通目录", "lstat /Users/sam/.cargo/registry/src: permission denied"];
  const one = builds().find((i) => i.project.name === "Lantern");
  const items = whys.map((why, n) => ({ ...one, id: `why${n}`, path: `/Users/sam/Library/Developer/Xcode/DerivedData/Lantern${n}-a`, project: { root: `/Users/sam/code/Lantern${n}.xcodeproj`, name: `Lantern${n}`, agents: null }, deleteMode: "report-only", protected: why }));
  for (const lang of ["zh", "en"]) {
    const { page, done } = await visit({ items, lang });
    try {
      const box = await open(page);
      for (const [n, why] of whys.entries()) {
        const said = await row(page, `why${n}`).locator(".why").innerText();
        assert.ok(said.length > 10, why);
        assert.doesNotMatch(said, lang === "en" ? /[一-鿿]/ : /状态未知|检出|跨设备|远端|嵌套|普通目录|普通文件|核对|denied/, why);
      }
      assert.equal(await box.locator("input[type=checkbox]").count(), 0);
    } finally { await done(); }
  }
});

test("what turns out unfit once it is picked is left out, and both the confirmation and the list say why", async () => {
  const unfit = { "cargo-checkouts-checkouts": "包检出有未提交改动或额外文件", "xcode-derived-Lantern-abcdefghijklmnopqrstuvwxyzaa": "包内容核对超时，无法确认安全" };
  for (const [lang, title, dropped, changed, slow] of [["zh", "清理 1 项，腾出约 730 MB？", "重新检查后，2 项不再清理", "里面有依赖包被改过", "没有核实完"], ["en", "Clean 1 item and free about 730 MB?", "2 items will be left alone after the new check", "A package in it was changed", "took too long"]]) {
    const { page, done } = await visit({ items: builds(), unfit, lang });
    try {
      const box = await open(page), ids = ["cargo-registry-cache-cache", ...Object.keys(unfit)];
      for (const id of ids) await row(page, id).locator("input").check();
      await dock(page).getByRole("button", { name: lang === "zh" ? "清理…" : "Clean up…" }).click();
      await sheet(page).locator(".danger").waitFor();
      assert.equal(await sheet(page).locator("h2").innerText(), title);
      const kept = await sheet(page).locator(".way.kept").innerText();
      for (const words of [dropped, changed, slow, "~/.cargo/git/checkouts", "Lantern-abcdefghijklmnopqrstuvwxyzaa"]) assert.ok(kept.includes(words), `${words} in ${kept}`);
      if (lang === "en") assert.doesNotMatch(await sheet(page).innerText(), /[一-鿿]/);
      await sheet(page).getByRole("button", { name: lang === "zh" ? "取消" : "Cancel" }).click();
      await sheet(page).waitFor({ state: "detached" });
      for (const [id, why] of [[ids[1], changed], [ids[2], slow]]) {
        await row(page, id).locator(".why", { hasText: why }).waitFor();
        assert.equal(await row(page, id).locator("input").count(), 0, "it cannot be ticked again");
      }
      assert.equal(await box.locator(".item input:checked").count(), 1);
      assert.match(await dock(page).innerText(), /730 MB/);
    } finally { await done(); }
  }
});

test("while the packages are compared the sheet says how far it is, and leaving it changes nothing", async () => {
  for (const [lang, go, stop, says, count] of [["zh", "清理…", "取消", "Cargo 依赖源码要逐个包对照，可能要等一会儿", " / 412"], ["en", "Clean up…", "Cancel", "The sources Cargo keeps are compared package by package, which can take a while", " of 412"]]) {
    const { page, server, done } = await visit({ items: builds(), crates: 412, lang }, lang === "en" ? { reducedMotion: "reduce" } : {});
    try {
      const box = await open(page), ticked = () => box.locator(".item input:checked").count();
      for (const id of ["cargo-registry-src-src", "cargo-registry-cache-cache"]) await row(page, id).locator("input").check();
      await dock(page).getByRole("button", { name: go }).click();
      const wait = sheet(page).locator(".checking");
      await wait.getByText(says).waitFor();
      const progress = (n) => wait.getByText(n + count, { exact: true }).waitFor();
      const width = () => wait.locator(".progress i").evaluate((e) => e.style.width);
      await progress(0);
      assert.equal(await width(), "0%");
      server.step();
      await progress(206);
      assert.equal(await width(), "50%");
      assert.equal(await sheet(page).locator(".danger").count(), 0, "nothing can be confirmed yet");
      await sheet(page).getByRole("button", { name: stop }).click();
      await sheet(page).waitFor({ state: "detached" });
      server.finish();
      await page.waitForFunction(async () => !(await (await fetch("api/progress", { headers: { "X-AJK": "1" } })).json()).check);
      assert.equal(server.calls.some((c) => c.name === "clean"), false);
      assert.equal(await ticked(), 2, "what was picked still is");
      assert.equal(await page.locator(".toast").count(), 0);
      await dock(page).getByRole("button", { name: go }).click();
      await progress(0);
      server.finish();
      await sheet(page).locator(".danger").waitFor();
    } finally { await done(); }
  }
});

test("a check that does not say how far it is shows no numbers, and no word of Cargo without its sources", async () => {
  const { page, done } = await visit({ items: builds(), planMs: 900, uncounted: true });
  try {
    await open(page);
    await row(page, "cargo-registry-cache-cache").locator("input").check();
    await clean(page).click();
    const wait = sheet(page).locator(".checking");
    await wait.waitFor();
    await page.waitForTimeout(600);
    assert.equal(await wait.locator("p").innerText(), "确认它们没有新改动，也没有被程序占用");
    assert.equal(await wait.locator(".measure").isVisible(), false);
    await sheet(page).locator(".danger").waitFor();
  } finally { await done(); }
});

// The sources can only be compared with the downloads.
test("clearing only what Cargo downloaded says to clear its sources along with it", async () => {
  const id = "cargo-registry-cache-cache", src = "cargo-registry-src-src";
  for (const [lang, go, stop, tip] of [["zh", "清理…", "取消", "源码要靠下载缓存核对，只清下载缓存，源码就清不掉了。想清源码的话，和它一起清。"], ["en", "Clean up…", "Cancel", "The sources are checked against the downloads. Clear only the downloads, and the sources can no longer be cleaned. To clean the sources too, clear both together."]]) {
    const { page, done } = await visit({ items: builds(), lang });
    try {
      const box = await open(page), said = box.getByText(tip, { exact: true }), ask = async () => { await dock(page).getByRole("button", { name: go }).click(); await sheet(page).locator(".danger").waitFor(); };
      const leave = async () => { await sheet(page).getByRole("button", { name: stop }).click(); await sheet(page).waitFor({ state: "detached" }); };
      assert.equal(await said.count(), 1);
      assert.equal(await row(page, id).getByText(tip, { exact: true }).isVisible(), true, "in its own row, before anything is ticked");
      await row(page, id).locator("input").check();
      await ask();
      assert.ok((await sheet(page).innerText()).includes(tip));
      await leave();
      await row(page, src).locator("input").check();
      assert.equal(await said.isVisible(), false, "nothing to say once both go");
      await ask();
      assert.ok(!(await sheet(page).innerText()).includes(tip));
      await leave();
      await row(page, src).locator("input").uncheck();
      assert.equal(await said.isVisible(), true);
      await row(page, id).locator("input").uncheck();
      await row(page, "cargo-checkouts-checkouts").locator("input").check();
      await ask();
      assert.ok(!(await sheet(page).innerText()).includes(tip), "only where the downloads go");
    } finally { await done(); }
    const bare = await visit({ items: builds().filter((i) => i.id !== src), lang });
    try {
      const box = await open(bare.page);
      await row(bare.page, id).locator("input").check();
      assert.equal(await box.getByText(tip, { exact: true }).isVisible(), false, "there are no sources");
      await dock(bare.page).getByRole("button", { name: go }).click();
      await sheet(bare.page).locator(".danger").waitFor();
      assert.ok(!(await sheet(bare.page).innerText()).includes(tip));
    } finally { await bare.done(); }
  }
});

test("sources that were ticked and turned out unfit are not asked for again in the same breath", async () => {
  const { page, done } = await visit({ items: builds(), unfit: { "cargo-registry-src-src": "Cargo 包 serde_json-1.0.145：源码与下载包不一致" } });
  try {
    await open(page);
    for (const id of ["cargo-registry-src-src", "cargo-registry-cache-cache"]) await row(page, id).locator("input").check();
    await clean(page).click();
    await sheet(page).locator(".way.kept").waitFor();
    assert.doesNotMatch(await sheet(page).innerText(), /和它一起清/);
  } finally { await done(); }
});

test("a package that is not as it was downloaded is named once its sources are picked, and nothing goes", async () => {
  const id = "cargo-registry-src-src", nasty = `<img src=x onerror="window.hacked=1">-1.0.0`;
  for (const [name, why, lang, says] of [
    ["serde_json-1.0.145", "源码与下载包不一致", "zh", "serde_json-1.0.145 的源码和下载时的不一样，可能是你改过，或者往里面放了东西，清掉就没了，所以不清理"],
    ["serde_json-1.0.145", "缺少可核实的下载包", "en", "The download of serde_json-1.0.145 is gone, so AJK cannot tell whether you changed its source, and it is left alone. Do not clear “Cargo downloads” first: AJK needs them to compare"],
    [nasty, "下载包损坏、格式异常或超过核对上限", "zh", `${nasty} 的下载包坏了，或者太大，没法对照源码有没有被你改过，所以不清理`],
    ["wasi-0.11.1+wasi-snapshot-preview1", "核对超时或被取消", "en", "Checking wasi-0.11.1+wasi-snapshot-preview1 took too long or was stopped, so it is left alone. You can try again later"],
  ]) {
    const { page, done } = await visit({ items: builds(), unfit: { [id]: `Cargo 包 ${name}：${why}` }, lang });
    try {
      await open(page);
      await row(page, id).locator("input").check();
      await row(page, "cargo-registry-cache-cache").locator("input").check();
      await dock(page).getByRole("button", { name: lang === "zh" ? "清理…" : "Clean up…" }).click();
      await sheet(page).locator(".way.kept").waitFor();
      assert.ok((await sheet(page).locator(".way.kept").innerText()).includes(says), await sheet(page).locator(".way.kept").innerText());
      await sheet(page).getByRole("button", { name: lang === "zh" ? "取消" : "Cancel" }).click();
      await sheet(page).waitFor({ state: "detached" });
      await row(page, id).locator(".why", { hasText: says }).waitFor();
      assert.equal(await row(page, id).locator("input").count(), 0);
      assert.equal(await page.locator("main img, dialog img").count(), 0);
      assert.equal(await page.evaluate(() => window.hacked), undefined);
    } finally { await done(); }
  }
});

test("names and folders of projects stay text", async () => {
  const nasty = `<img src=x onerror="window.hacked=1">`, one = builds().find((i) => i.project.name === "Lantern");
  const { page, done } = await visit({ items: [one, { ...one, id: "odd", path: `/Users/sam/Library/Developer/Xcode/DerivedData/${nasty}-a`, project: { root: `/Users/sam/${nasty}.xcodeproj`, name: nasty, agents: null } }, { ...one, id: "why", deleteMode: "report-only", protected: nasty }] });
  try {
    const box = await open(page);
    assert.equal(await box.locator(".name", { hasText: nasty }).count(), 1);
    await box.locator(".why", { hasText: nasty }).waitFor();
    await card(page, "caches").locator(".group-row input").first().check();
    await clean(page).click();
    await sheet(page).locator(".danger").waitFor();
    assert.equal(await page.locator("main img, dialog img").count(), 0);
    assert.equal(await page.evaluate(() => window.hacked), undefined);
  } finally { await done(); }
});

test("more tool caches read well in both languages and themes, at every width", async () => {
  const deep = "/Users/sam/" + "a-rather-long-folder-name/".repeat(4).slice(0, -1), size = { "gradle-caches": { bytes: 0, status: "unknown", freeable: 0 }, "cargo-registry-src-src": { bytes: 2.4e9, status: "partial" } };
  const odd = { ...builds(undefined, deep).find((i) => i.tool === "cargo-registry-src"), id: "odd", deleteMode: "report-only", protected: `Cargo 包 ${"a_rather_long_package_name_".repeat(3)}-1.0.145+build.20260101：缺少可核实的下载包` };
  const items = [...fixture(), ...builds(undefined, deep).map((i) => ({ ...i, size: size[i.id] || i.size })), odd];
  await everywhere({ items }, (page) => open(page), async (page, box, lang) => {
    assert.equal(await row(page, "gradle-caches").locator(".num").innerText(), lang === "zh" ? "大小未知" : "size unknown");
    assert.equal(await row(page, "cargo-registry-src-src").locator(".num").innerText(), lang === "zh" ? "2.4 GB\n大小未测完" : "2.4 GB\nsize incomplete");
    assert.doesNotMatch(await box.innerText(), NONE);
    for (const name of await box.locator(".name").all()) assert.equal(await name.evaluate((e) => e.scrollWidth > e.clientWidth + 1), false, `${await name.innerText()} is there in full`);
  });
  // Without the sources, so that the word about them is there too.
  await everywhere({ items: items.map((i) => (i.kind === "tool-cache" && !i.protected && i.tool !== "cargo-registry-src" ? { ...i, defaultSelected: true } : i)) }, async (page, lang) => { await dock(page).getByRole("button", { name: lang === "zh" ? "清理…" : "Clean up…" }).click(); await sheet(page).locator(".danger").waitFor(); return sheet(page); });
});
