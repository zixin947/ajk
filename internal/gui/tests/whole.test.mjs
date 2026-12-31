// Next to what was checked in a temporary folder the backend lists the rest of it. That
// row moves the whole folder to the Trash. Only a tick on the row itself ever does it.
import test from "node:test";
import assert from "node:assert/strict";
import * as model from "../assets/js/model.js";
import { card, dock, endpoint, everywhere, press, sheet, still, unfold, visit } from "./browser.mjs";
import { folder, little, rest, wholes } from "./temps.mjs";

const TMP = "/private/tmp", EVIDENCE = `${TMP}/lab-evidence.Demo01`;
const late = (items = wholes()) => ({ items: [], late: { items, inventory: little() } });
const temps = (page) => card(page, "temp"), head = (box) => box.locator(".group-head").first();
const line = (page, name) => temps(page).locator(".items .group", { hasText: name });
const rows = (page) => temps(page).locator(".item:has(input)", { hasText: /整个文件夹|Whole folder/ });
const summary = (page) => page.locator(".summary");
const plans = (server) => server.calls.filter((c) => c.name === "plan").map((c) => c.body);
const ids = (items = wholes()) => items.filter(model.whole).map((i) => i.id);
async function open(page, ...names) {
  await unfold(page, head(temps(page)));
  for (const name of names) await unfold(page, head(line(page, name)));
}
async function ask(page) {
  await dock(page).locator(".btn.ink").click();
  await sheet(page).locator(".sheet-foot .btn").nth(1).waitFor();
  await still(page);
}
const confirm = async (page) => { await page.waitForTimeout(420); await sheet(page).locator(".danger").click(); };
const finished = async (page) => { await page.locator(".summary.finished").waitFor(); await still(page); };

test("no group, no default and no odd answer of the backend takes the whole of a folder along", () => {
  const items = wholes(), [one] = items.filter(model.whole);
  for (const odd of [one, { ...one, defaultSelected: true }, { ...one, deleteMode: "permanent", defaultSelected: true }]) {
    assert.equal(model.together(odd), false);
    assert.equal(model.byHand(odd), true);
    assert.equal(model.byDefault(odd), false);
    assert.equal(model.selection([odd], new Map()).size, 0);
  }
  assert.equal(model.byHand({ ...one, protected: "临时目录正在使用" }), false);
  assert.deepEqual([...model.selection(items, new Map([[one.id, true]]))].filter((id) => ids().includes(id)), [one.id], "a tick on it does");
});

test("what goes along, what is left to pick and what is in it are told without counting anything twice", () => {
  const items = wholes(), idx = model.index(items), [one, two, three] = items.filter(model.whole), sum = (of) => of.reduce((n, i) => n + i.size.bytes, 0);
  const none = model.totals(items, model.selection(items, new Map()), idx);
  assert.equal(none.more, sum([one, two, three]));
  assert.equal(none.trash, 0);
  assert.equal(none.chosen + none.more, none.all);
  const chosen = model.selection(items, new Map([[one.id, true], [items[0].id, false]])), now = model.totals(items, chosen, idx);
  assert.equal(now.trash, one.size.bytes + items[0].size.bytes, "the row, and the one cache in there that goes along");
  assert.equal(now.chosen + now.trash + now.more, now.all);
  assert.equal(now.more, sum([two, three]));
  assert.deepEqual(items.filter((i) => model.along(i, chosen, idx)).map((i) => i.id), [items[0].id]);
  assert.equal(model.totals(items.map((i) => ({ ...i, pending: true })), new Set(), idx).more, 0, "still being checked: nobody can pick it yet");
  assert.deepEqual(model.contents(one).map((c) => c.kind), ["dependencies", "environments", "build", "other"]);
  assert.deepEqual(model.contents(two).map((c) => c.kind), ["dependencies"], "what is next to nothing is left out");
  assert.deepEqual(model.contents({}), []);
  assert.deepEqual(model.holds([two, three]), ["scripts"]);
});

test("a tick on it is for what was in there then", () => {
  const [one] = wholes().filter(model.whole), kept = (next) => { const ticks = new Map([[one.id, true]]); model.lapse(ticks, [one], next); return ticks.has(one.id); };
  assert.equal(kept([{ ...one, defaultSelected: false }]), true);
  assert.equal(kept([{ ...one, size: { ...one.size, bytes: one.size.bytes + 1 } }]), false);
  assert.equal(kept([{ ...one, lastActivity: new Date().toISOString() }]), false);
  assert.equal(kept([]), false);
});

test("every box for several leaves it out, however the page is grouped or searched", async () => {
  const items = wholes().map((i) => (model.whole(i) ? { ...i, defaultSelected: true } : i)); // the backend never says so, and it would not count
  const { page, server, done } = await visit(late(items));
  try {
    await open(page, "lab-evidence", "lab-review4", "release-dry");
    assert.equal(await rows(page).count(), 3);
    const none = async (when) => assert.deepEqual(await rows(page).locator("input").evaluateAll((all) => all.map((b) => b.checked)), [false, false, false], when);
    await none("at first");
    assert.equal(await dock(page).getByRole("button", { name: "恢复默认" }).isDisabled(), true, "that is how the page left it");
    assert.equal(await line(page, "release-dry").locator(".group-row input").count(), 0, "with nothing else in it, the folder has no box");
    for (const by of ["项目", "Agent", "类型"]) {
      await page.locator(".listbar").getByText(by, { exact: true }).click();
      await still(page);
      if (!(await rows(page).count())) await open(page, "lab-evidence", "lab-review4", "release-dry");
      for (const box of [temps(page).locator(".group-row input").first(), line(page, "lab-evidence").locator(".group-row input")]) for (const on of [false, true]) {
        await box.setChecked(on);
        await none(`${by}, ${on}`);
        assert.equal(await box.isChecked(), on, "and the box is not left half ticked for it");
      }
    }
    await page.locator("#search").fill("evidence");
    await still(page);
    await temps(page).locator(".group-row input").first().uncheck();
    await temps(page).locator(".group-row input").first().check();
    await page.locator("#search").fill("");
    await still(page);
    await none("after a search");
    await rows(page).nth(1).locator("input").check();
    await dock(page).getByRole("button", { name: "恢复默认" }).click();
    await none("as at first");
    await rows(page).nth(0).locator("input").check();
    await dock(page).getByRole("button", { name: "全不选" }).click();
    await none("nothing at all");
    await temps(page).locator(".group-row input").first().check();
    await ask(page);
    assert.equal(plans(server).at(-1).ids.length, 4);
    assert.ok(!plans(server).at(-1).ids.some((id) => ids().includes(id)));
  } finally { await done(); }
});

test("its row says what it does, what is in there and what may be worth keeping", async () => {
  const more = "这个目录还有别的情况。";
  const items = [...wholes(), ...rest(`${TMP}/shots.p1`, "", 2, { other: 900e6 }, ["reports", "nestedApp"]), ...rest(`${TMP}/bare.p2`, "", 2, { build: 0 }, [], { notice: more })];
  for (const [lang, [app, ...says]] of Object.entries({
    zh: ["含应用或浏览器资料，请先检查。", [/^整个文件夹\s*移到废纸篓/, /缓存之外还有依赖 9\.1 GB、虚拟环境 2\.4 GB、构建产物 1\.2 GB、其他文件 700 MB/, /里面可能有报告或笔记、脚本、数据库、密钥、Git 提交，先打开看看再决定。/, /勾上会把整个文件夹移到废纸篓，包括没单独清的缓存。大小是估计的，清空后才腾出。/], [/里面有构建产物 4\.2 GB、依赖 1\.6 GB/], /可能有/, "把整个 lab-evidence.Demo01 文件夹移到废纸篓，13.4 GB", /展开可勾整个文件夹 · 构建产物、依赖/],
    en: ["It holds an app or browser data. Check that first.", [/^Whole folder\s*To the Trash/, /Besides the caches: dependencies 9\.1 GB, virtual environments 2\.4 GB, build output 1\.2 GB, other files 700 MB/, /There may be reports or notes, scripts, databases, keys, Git commits in it\. Take a look before you decide\./, /This moves the whole folder to the Trash, with any caches in it that are not cleaned on their own\./], [/Holds build output 4\.2 GB, dependencies 1\.6 GB/], /There may be/, "Move the whole folder lab-evidence.Demo01 to the Trash, 13.4 GB", /open it to pick the whole folder · build output, dependencies/],
  })) {
    const { page, done } = await visit({ ...late(items), lang });
    try {
      await open(page, "lab-evidence", "release-dry", "shots.p1", "bare.p2");
      const row = (name) => line(page, name).locator(".item:has(input)").last();
      const first = await row("lab-evidence").innerText();
      for (const words of says[0]) assert.match(first, words);
      assert.ok(!first.includes(app));
      assert.match(first, /13\.4 GB/);
      assert.equal(await row("lab-evidence").locator("input").getAttribute("aria-label"), says[3]);
      assert.equal(await row("lab-evidence").locator(".path").first().getAttribute("title"), EVIDENCE, "where that is");
      const plain = await row("release-dry").innerText();
      assert.match(plain, says[1][0]);
      assert.doesNotMatch(plain, says[2], "nothing is said where nothing was seen");
      assert.match(await head(line(page, "release-dry")).innerText(), says[4]);
      assert.ok((await row("shots.p1").locator(".why").innerText()).endsWith(app), "what the backend says of this one stands with what to look out for");
      assert.match(await row("shots.p1").locator(".say").innerText(), says[0][3], "and the rest as with the others");
      assert.ok((await row("bare.p2").innerText()).includes(more), "what the page has no words for is there as it came");
      assert.ok((await row("bare.p2").innerText()).includes(`${TMP}/bare.p2`), "with no word of what is in it, it says where it is");
      for (const name of ["lab-evidence", "shots.p1", "bare.p2"]) await row(name).locator("input").check();
      await ask(page);
      const said = await sheet(page).innerText();
      for (const words of [app, more]) assert.equal(said.split(words).length, 2, "before it goes, too, and once");
      assert.match(said, says[0][2]);
    } finally { await done(); }
  }
});

test("how much more could go is said at the top and on the card, and follows the ticks", async () => {
  const { page, done } = await visit(late());
  try {
    assert.match(await summary(page).innerText(), /还有 26\.7 GB 可以手动移到废纸篓/, "before anything is opened");
    assert.match(await head(temps(page)).innerText(), /3 个临时目录，能重新生成，另有 26\.7 GB 没勾，可以整个文件夹移到废纸篓/);
    assert.match(await summary(page).locator(".figure").innerText(), /9\.8\s+GB/, "it is not in what is freed");
    await open(page, "lab-evidence", "lab-review4", "release-dry");
    await rows(page).nth(0).locator("input").check();
    await still(page);
    assert.match(await summary(page).innerText(), /另有 13\.4 GB 移到废纸篓，清空后才腾出\s+还有 13\.3 GB 可以手动移到废纸篓/);
    assert.match(await head(temps(page)).innerText(), /另有 13\.3 GB 没勾/);
    assert.match(await head(line(page, "lab-evidence")).innerText(), /整个文件夹移到废纸篓 · /);
    assert.match(await dock(page).innerText(), /9\.8 GB\s+另有 13\.4 GB 移到废纸篓，清空后才腾出/);
    for (const n of [1, 2]) await rows(page).nth(n).locator("input").check();
    await still(page);
    assert.doesNotMatch(await summary(page).innerText(), /可以手动/);
    assert.doesNotMatch(await head(temps(page)).innerText(), /没勾/);
    assert.match(await head(temps(page)).innerText(), /4\/4 \+3/);
  } finally { await done(); }
  const { page: other, done: over } = await visit(late(rest(`${TMP}/only.p3`, "", 4, { dependencies: 2e9 })));
  try {
    assert.match(await summary(other).innerText(), /还有 2\.0 GB 可以手动移到废纸篓/, "also where nothing else is there");
    assert.match(await head(temps(other)).innerText(), /1 项 · 另有 2\.0 GB 没勾/);
    assert.equal(await temps(other).locator(".group-row input").count(), 0);
  } finally { await over(); }
});

test("ticked alone it says before and after that the caches in there go along", async () => {
  const { page, server, done } = await visit({ ...late(), stepMs: Infinity });
  try {
    await dock(page).getByRole("button", { name: "全不选" }).click();
    await open(page, "lab-evidence");
    await rows(page).first().locator("input").check();
    await still(page);
    assert.match(await dock(page).innerText(), /已选 1 项\s+另有 20\.0 GB 移到废纸篓/, "with the caches that go along, as it will be from here on");
    const caches = line(page, "lab-evidence").locator(".item:has(input)", { hasNotText: "整个文件夹移到废纸篓，" }).filter({ hasText: /uv 缓存|npm 缓存/ });
    assert.equal(await line(page, "lab-evidence").getByText("跟着整个文件夹移到废纸篓").count(), 2);
    assert.equal(await caches.first().locator("input").isEnabled(), true, "and one can still be cleaned for good before that");
    await ask(page);
    assert.deepEqual(plans(server).at(-1).ids, [ids()[0]], "the id is sent back as it came, whatever it looks like");
    const said = await sheet(page).innerText();
    assert.match(said, /^把 1 个文件夹整个移到废纸篓？/);
    assert.match(said, /把整个文件夹移到废纸篓\s+20\.0 GB\s+文件夹里的全部内容都会移走，清空废纸篓后才会真正腾出空间。里面没勾的 2 项缓存也会一起移走，6\.6 GB 已算在内。/);
    assert.match(said, /lab-evidence\.Demo01 · 整个文件夹\s+20\.0 GB/);
    assert.match(said, /里面可能有报告或笔记、脚本、数据库、密钥、Git 提交/);
    assert.match(await sheet(page).locator(".danger").innerText(), /^移到废纸篓$/, "no space is promised");
    await confirm(page);
    await page.locator(".summary.working").waitFor();
    server.step();
    await page.waitForFunction(() => /正在移到废纸篓/.test(document.querySelector(".summary").innerText) && /20\.0/.test(document.querySelector(".summary .figure").innerText));
    await line(page, "lab-evidence").waitFor({ state: "hidden" }); // the caches in it, too: they are not there any more
    server.step();
    await finished(page);
    assert.match(await summary(page).innerText(), /20\.0\s+GB/);
    assert.match(await summary(page).innerText(), /清空废纸篓后才会真正腾出空间/);
    assert.equal(await line(page, "lab-evidence").count(), 0, "nothing of it is on the list any more");
    // Another clean-up of the same list does not bring it back.
    await page.getByRole("button", { name: "完成" }).click();
    await unfold(page, head(line(page, "uv-check-7")));
    await line(page, "uv-check-7").locator(".item input").check();
    await ask(page);
    await confirm(page);
    await page.locator(".summary.working").waitFor();
    for (let n = 0; n < 3; n++) server.step();
    await finished(page);
    assert.equal(await line(page, "lab-evidence").count(), 0);
    await page.evaluate(() => { location.hash = "history"; });
    await page.locator("main button[aria-expanded]", { hasText: "20.0 GB 移到废纸篓" }).click();
    await page.getByText(`整个文件夹 · ${EVIDENCE}`).waitFor();
  } finally { await done(); }
});

test("with the caches ticked as well each amount is said once, up to the history", async () => {
  const { page, server, done } = await visit({ ...late(), stepMs: Infinity });
  try {
    await open(page, "lab-evidence");
    await rows(page).first().locator("input").check();
    await ask(page);
    const said = await sheet(page).innerText();
    assert.match(said, /^清理 5 项，马上腾出约 9\.8 GB？/);
    assert.match(said, /删除临时测试缓存\s+9\.8 GB/);
    assert.match(said, /把整个文件夹移到废纸篓\s+13\.4 GB/);
    assert.doesNotMatch(said, /一起移走/, "they go by themselves");
    assert.match(await sheet(page).locator(".danger").innerText(), /^清理 9\.8 GB$/);
    await confirm(page);
    await page.locator(".summary.working").waitFor();
    const total = server.state.run.total;
    for (let n = 1; n < total; n++) server.step();
    await page.waitForFunction(() => /9\.8/.test(document.querySelector(".summary .figure").innerText));
    assert.doesNotMatch(await summary(page).innerText(), /移到废纸篓/, "that comes last");
    server.step();
    await page.waitForFunction(() => /另有 13\.4 GB 移到(了)?废纸篓/.test(document.querySelector(".summary").innerText));
    assert.match(await summary(page).locator(".figure").innerText(), /9\.8/);
    server.step();
    await finished(page);
    assert.match(await summary(page).innerText(), /9\.8\s+GB[^]*另有 13\.4 GB 移到了废纸篓/);
    await page.evaluate(() => { location.hash = "history"; });
    await page.locator("main button[aria-expanded]").first().waitFor();
    assert.match(await page.locator("main").innerText(), /累计腾出约\s+17\.8\s+GB\s+3 次清理 · 另有 13\.4 GB 移到废纸篓[^]*10 项 · 13\.4 GB 移到废纸篓\s+9\.8 GB/);
  } finally { await done(); }
});

test("a cache that could not be cleaned by itself went along after all, and is not said to be where it was", async () => {
  const uv = `temp ${EVIDENCE} 0`, npm = `temp ${EVIDENCE} 1`;
  for (const [lang, skip, said, why, past] of [
    ["zh", {}, /3 项没能直接删除，已随整个文件夹移到废纸篓[^]*正被占用/, /没有清理|还在原来的位置|后来/, /正被占用 后来已随整个文件夹移到废纸篓/],
    ["en", { [`${uv}:1`]: "恢复依据已变化或不可读，请重新扫描并重新确认" }, /3 items could not be deleted by themselves and went to the Trash with their folder/, /not cleaned|where they were|later/, /It went to the Trash later, with the whole folder/],
  ]) {
    const { page, server, done } = await visit({ ...late(), lang, fail: [`${uv}:0`, `${uv}:1`, `${npm}:1`], why: skip });
    try {
      await open(page, "lab-evidence");
      await rows(page).first().locator("input").check();
      await ask(page);
      await confirm(page);
      await finished(page);
      const now = await summary(page).innerText();
      assert.match(now, said);
      assert.doesNotMatch(now, why, "none of them stayed");
      // 13.4 GB, half of 3.6 and half of 3 went to the Trash, and the rest of 9.8 is freed.
      assert.match(now, lang === "zh" ? /6\.5\s+GB[^]*另有 16\.7 GB 移到了废纸篓/ : /6\.5\s+GB[^]*16\.7 GB/);
      assert.equal(server.state.run.trashBytes, 13.4e9 + 1.8e9 + 1.5e9);
      assert.equal(await line(page, "lab-evidence").count(), 0);
      await page.evaluate(() => { location.hash = "history"; });
      await page.locator("main button[aria-expanded]", { hasText: "16.7 GB" }).click();
      await page.getByText(past).first().waitFor();
    } finally { await done(); }
  }
});

test("one that has changed or is in use is named as left alone, with the reason", async () => {
  const [id] = ids(), CASES = { "临时目录内有打开的文件或进程工作目录": [/有程序正在用里面的文件/, /Something has files in it open/], "扫描后目录内容有变化": [/扫描之后，里面的内容又有变化/, /What is in it has changed since the scan/], "整目录已变化、不存在或无法重新核对": [/这个文件夹有变化、已经不在了/, /The folder has changed, is gone/] };
  for (const [why, words] of Object.entries(CASES)) for (const [n, lang] of ["zh", "en"].entries()) {
    const { page, server, done } = await visit({ ...late(), lang, unfit: { [id]: why } });
    try {
      await open(page, "lab-evidence");
      await rows(page).first().locator("input").check();
      await ask(page);
      const said = await sheet(page).innerText();
      assert.match(said, words[n]);
      assert.match(said, n ? /1 item will be left alone after the new check[^]*lab-evidence\.Demo01 · Whole folder/ : /重新检查后，1 项不再清理[^]*lab-evidence\.Demo01 · 整个文件夹/);
      assert.doesNotMatch(said, /把整个文件夹移到废纸篓|Move whole folders to the Trash/);
      await sheet(page).getByRole("button", { name: n ? "Cancel" : "取消" }).click();
      await still(page);
      assert.equal(await line(page, "lab-evidence").locator(".item input").count(), 2, "it is not offered again before there is another scan");
      server.refit((items) => [...items, ...wholes().filter((i) => i.id === id)]);
      await rows(page).first().waitFor();
      assert.equal(await rows(page).first().locator("input").isChecked(), false, "and then nobody has ticked it");
    } finally { await done(); }
  }
  // Alone there is nothing left to clean.
  const { page, server, done } = await visit({ ...late(), unfit: { [id]: "临时目录正在使用" } });
  try {
    await dock(page).getByRole("button", { name: "全不选" }).click();
    await open(page, "lab-evidence");
    await rows(page).first().locator("input").check();
    await dock(page).locator(".btn.ink").click();
    await sheet(page).getByText("选中的项现在都不能清理").waitFor();
    assert.match(await sheet(page).innerText(), /lab-evidence\.Demo01 · 整个文件夹\s+临时目录正在使用，用完再扫描/);
    assert.equal(server.calls.filter((c) => c.name === "clean").length, 0);
  } finally { await done(); }
});

// Two folders of one name and one size, and one of another name.
const twins = () => [TMP, "/private/var/folders/q7/x1y2z3/T"].flatMap((base) => [
  ...folder(`${base}/demo`, "", 5, [["npm-content", 3e8, "npm/_cacache/content-v2", 2]]), ...rest(`${base}/demo`, "", 5, { dependencies: 2e9 }),
]).concat(folder(`${TMP}/uv-check-7`, "", 9, [["uv-wheel", 250e6, "cache/archive-v0", 2]]));

test("folders of the same name are told apart by where they are, for a screen reader and in the sheet", async () => {
  assert.deepEqual([...model.namesakes(twins())], [`${TMP}/demo`, "/private/var/folders/q7/x1y2z3/T/demo"]);
  assert.equal(model.namesakes(wholes()).size, 0);
  const places = [TMP, "/private/var/folders/q7/x1y2z3/T"];
  for (const [lang, at, names] of [
    ["zh", (p) => `demo（${p}）`, (d) => [`选择 ${d} 里能重新生成的 1 项，300 MB，直接删除`, `选择 ${d} 里的 npm 缓存，300 MB，直接删除`, `把整个 ${d} 文件夹移到废纸篓，2.0 GB`]],
    ["en", (p) => `demo (${p})`, (d) => [`Select the 1 item in ${d} that can be made again, 300 MB, deleted for good`, `Select npm cache in ${d}, 300 MB, deleted for good`, `Move the whole folder ${d} to the Trash, 2.0 GB`]],
  ]) for (const width of [1080, 320]) {
    const { page, done } = await visit({ ...late(twins()), lang }, { viewport: { width, height: 740 } });
    try {
      await unfold(page, head(temps(page)));
      for (const n of [0, 1]) await unfold(page, head(line(page, "demo").nth(n)));
      const said = await temps(page).locator("input").evaluateAll((all) => all.map((b) => b.getAttribute("aria-label")));
      assert.equal(new Set(said).size, said.length, "each says something else");
      for (const p of places) for (const words of names(at(p))) assert.ok(said.includes(words), `${words}\n${said.join("\n")}`);
      assert.ok(said.some((words) => words.includes("uv-check-7") && !words.includes(TMP)), "one of a kind needs no more than its name");
      for (const n of [0, 1]) await rows(page).nth(n).locator("input").check();
      await line(page, "demo").first().locator(".item input").first().uncheck();
      await ask(page);
      const all = await sheet(page).locator(".paths .path").evaluateAll((of) => of.map((e) => ({ text: e.textContent, whole: e.scrollWidth <= e.clientWidth })));
      const wholeName = lang === "zh" ? "整个文件夹" : "Whole folder";
      for (const p of places) assert.ok(all.some((r) => r.text === `${at(p)} · ${wholeName}` && r.whole), `${width} ${JSON.stringify(all)}`);
      assert.ok(all.some((r) => r.text.startsWith("uv-check-7 · ")));
      assert.equal(new Set(all.map((r) => r.text)).size, all.length);
    } finally { await done(); }
  }
});

test("just opened, the sheet says that it scans again, and cleans the same once that is over", async () => {
  for (const [lang, title, failed] of [["zh", "正在重新扫描，扫描完再清这些", "扫描没有完成，重新扫描后再清这些"], ["en", "Scanning again. These can go once that is done", "The scan did not finish. Scan again to clean these"]]) {
    const { page, server, done } = await visit({ ...late(), lang, asBefore: true, scanMs: 300, untilTold: true });
    try {
      await open(page, "lab-evidence");
      await rows(page).first().locator("input").check();
      await line(page, "lab-evidence").locator(".item input").first().uncheck();
      await dock(page).locator(".btn.ink").click();
      await page.waitForFunction((words) => document.querySelector("#sheet-title")?.textContent === words, title);
      // 9.8 GB of caches, of which 3.6 GB now go along with the folder.
      assert.match(await dock(page).innerText(), /23\.1 GB/);
      assert.match(await sheet(page).innerText(), lang === "zh" ? /少腾 6\.2 GB[^]*其中 17\.0 GB 会移到废纸篓。[^]*整个文件夹\s+移到废纸篓 · 17\.0 GB/ : /6\.2 GB less[^]*17\.0 GB of it will go to the Trash\.[^]*Whole folder\s+To the Trash · 17\.0 GB/);
      assert.deepEqual(plans(server), [], "nothing is asked for that could only be refused");
      assert.equal(await sheet(page).locator(".danger").count(), 0);
      assert.equal(server.state.scan.status, "running", "and the scan goes on behind it");
      await sheet(page).locator(".sheet-foot .btn").click();
      server.finish();
      await page.locator(".coming").waitFor();
      server.finish();
      await page.locator(".coming").waitFor({ state: "detached" });
      await still(page);
      assert.deepEqual(await line(page, "lab-evidence").locator(".item input").evaluateAll((all) => all.map((b) => b.checked)), [false, true, true], "all as it was ticked");
      await ask(page);
      assert.equal(plans(server).at(-1).ids.length, 4, "the three caches and the folder");
      await sheet(page).locator(".sheet-foot .btn").first().click();
      // Another AJK was at it, so this scan came to nothing. No word of one that goes on.
      server.state.result.scanId = "cached";
      server.state.result.stale = true;
      server.state.scan = { status: "error", error: "正在扫描或清理" };
      server.state.rev++;
      await page.locator(".summary.first").waitFor();
      await dock(page).locator(".btn.ink").click();
      await page.waitForFunction((words) => document.querySelector("#sheet-title")?.textContent === words, failed);
    } finally { await done(); }
  }
});

test("it is ticked by the keyboard, and with reduced motion", async () => {
  const { page, server, done } = await visit({ ...late(), theme: "dark" }, { reducedMotion: "reduce" });
  try {
    await press(page, head(temps(page)));
    await press(page, head(line(page, "release-dry")));
    const box = rows(page).first().locator("input");
    await page.keyboard.press("Tab");
    assert.equal(await box.evaluate((b) => b === document.activeElement), true, "the next stop after the folder");
    await page.keyboard.press("Space");
    assert.equal(await box.isChecked(), true);
    await page.keyboard.press("Space");
    assert.equal(await box.isChecked(), false);
    await page.keyboard.press("Space");
    await press(page, dock(page).locator(".btn.ink"));
    await sheet(page).locator(".danger").waitFor();
    assert.equal(await sheet(page).getByRole("button", { name: "取消" }).evaluate((b) => b === document.activeElement), true, "Return starts nothing by accident");
    await page.waitForTimeout(420);
    await press(page, sheet(page).locator(".danger"));
    await finished(page);
    assert.match(await summary(page).innerText(), /另有 5\.8 GB 移到了废纸篓/);
    assert.equal(server.state.run.items.at(-1).id, ids()[2]);
  } finally { await done(); }
});

test("the word next to a name stays in one piece in a narrow window", async () => {
  const long = [...folder(`${TMP}/lab-a-folder-with-quite-a-long-name.Demo01`, "", 5, [["build", 3e8, "packages/interface/dist"]]), ...wholes()];
  for (const lang of ["zh", "en"]) for (const width of [400, 320]) {
    const { page, done } = await visit({ ...late(long), lang }, { viewport: { width, height: 740 } });
    try {
      await open(page, "lab-evidence", "release-dry", "quite-a-long-name");
      const lines = await temps(page).locator(".name em").evaluateAll((all) => all.map((e) => { const words = document.createRange(); words.selectNodeContents(e); return words.getClientRects().length; }));
      assert.ok(lines.length >= 5);
      assert.ok(lines.every((n) => n === 1), `${lang} ${width}: ${lines}`);
    } finally { await done(); }
  }
});

test("the row reads well in both languages and themes, at every width", async () => {
  await everywhere(late(), async (page) => {
    await open(page, "lab-evidence", "release-dry");
    await line(page, "lab-evidence").locator(".item input").first().uncheck();
    await rows(page).first().locator("input").check();
    await page.mouse.move(0, 0);
    await still(page);
    return temps(page);
  });
});

test("the sheet with folders of one name reads well in both languages and themes, at every width", async () => {
  await everywhere(late(twins()), async (page) => {
    await unfold(page, head(temps(page)));
    for (const n of [0, 1]) { await unfold(page, head(line(page, "demo").nth(n))); await rows(page).nth(n).locator("input").check(); }
    await line(page, "demo").first().locator(".item input").first().uncheck();
    await ask(page);
    return sheet(page);
  });
});

test("what the sheet says while it scans again reads well in both languages and themes, at every width", async () => {
  await everywhere({ ...late(), asBefore: true, scanMs: 60000 }, async (page) => {
    await open(page, "lab-evidence");
    await rows(page).first().locator("input").check();
    await dock(page).locator(".btn.ink").click();
    await sheet(page).locator(".way").waitFor();
    await still(page);
    return sheet(page);
  });
});

test("what went along after all reads well in both languages and themes, at every width", async () => {
  await everywhere({ ...late(), fail: [`temp ${EVIDENCE} 0:0`] }, async (page) => {
    await open(page, "lab-evidence");
    await rows(page).first().locator("input").check();
    await ask(page);
    await confirm(page);
    await finished(page);
    return summary(page);
  });
});

test("the sheet for it reads well in both languages and themes, at every width", async () => {
  await everywhere(late(), async (page) => {
    await open(page, "lab-evidence", "release-dry");
    await line(page, "lab-evidence").locator(".item input").first().uncheck();
    for (const n of [0, 1]) await rows(page).nth(n).locator("input").check();
    await ask(page);
    return sheet(page);
  });
});
