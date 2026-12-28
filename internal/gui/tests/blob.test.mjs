// The temporary files a desktop app leaves behind. They can only be ticked by
// hand, in one place, and only once the backend says that nothing uses them.
import test from "node:test";
import assert from "node:assert/strict";
import { card, dock, everywhere, press, sheet, still, unfold, visit } from "./browser.mjs";
import { fixture } from "./mock.mjs";
import { sample } from "./usage.mjs";

const own = (page) => card(page, "own"), box = (page) => card(page, "records"), head = (of) => of.locator(".group-head").first();
const blobs = (page) => page.locator('.item[data-row^="bbbb"]'), clean = (page) => dock(page).getByRole("button", { name: /^(清理|Clean)/ });
const item = (data) => data.state.result.items[0];
const hero = (page) => page.locator(".summary");
const spot = (page) => box(page).locator(".item.tell", { hasText: "blob_storage" });
const places = async (page) => { await unfold(page, head(box(page))); await unfold(page, box(page).locator('[data-row="records cursor"] .group-head')); await spot(page).waitFor(); await still(page); };
const see = async (page) => { await unfold(page, head(own(page))); await unfold(page, own(page).locator(".items .group-head").first()); };
// The sample with that row in another state, the way the backend would tell it.
const states = { ready: "", running: "Cursor 正在运行", busy: "文件正被占用", unknown: "无法检查", invalid: "结构异常", protected: "白名单保护", unverified: "版本未核实" };
function as(state, change = {}) {
  const data = sample("normal"), ready = state === "ready";
  Object.assign(item(data), { blobState: state, protected: states[state], deleteMode: ready ? "permanent" : "report-only", rebuildable: ready, ...change });
  for (const c of data.calls) for (const r of c.response.rows || []) if (r.cacheItemId) r.blobState = state;
  return data;
}

test("it is ticked by hand only, in one place, and says what that means", async () => {
  // Not even a backend that would have it ticked gets it ticked.
  for (const change of [{}, { defaultSelected: true }]) {
    const { page, done } = await visit({ usage: as("ready", change) });
    try {
      await see(page);
      assert.match(await head(own(page)).innerText(), /^Agent 的旧版本和缓存\s*可以清理\s*1 项 · 直接删除，不能撤销\s*83\.9 MB$/);
      const words = await blobs(page).innerText();
      assert.match(words, /^临时文件（blob_storage）\s*~\/Library\/Application Support\/Cursor\/blob_storage\s*Cursor 显示图片时存下的临时文件。重开 Cursor 通常也会自己清掉\s*直接删除，不能撤销。先退出 Cursor 才能清\s*\S.*\s*83\.9 MB$/);
      assert.equal(await page.locator("main input:checked").count(), 0);
      assert.equal(await clean(page).isDisabled(), true);
      assert.match(await page.locator("main").innerText(), /暂时没有默认要清理的/);
      await places(page);
      assert.equal(await blobs(page).count(), 1, "one row of it");
      assert.equal(await box(page).locator("input").count(), 0, "and no box in the card that is only for looking");
      assert.match(await spot(page).innerText(), /256 个文件\s*83\.9 MB\s*Cursor 显示图片时存下的临时文件。重开 Cursor 通常也会自己清掉\s*可以手动清，在“Agent 的旧版本和缓存”里勾选 去勾选$/);
      await press(page, blobs(page).locator("input"), " ");
      assert.match(await dock(page).innerText(), /已选 1 项/);
      assert.match(await head(box(page)).innerText(), /310 MB$/, "ticking takes nothing off yet");
      await dock(page).getByRole("button", { name: /恢复|默认/ }).click();
      assert.equal(await page.locator("main input:checked").count(), 0, "as usual means not ticked");
    } finally { await done(); }
  }
});

test("the card that is only for looking leads to the row, from anywhere", async () => {
  const { page, done } = await visit({ usage: sample("normal") });
  try {
    await places(page);
    await press(page, spot(page).getByRole("button", { name: "去勾选" }));
    await still(page);
    assert.equal(await blobs(page).locator("input").evaluate((e) => e === document.activeElement), true);
    assert.equal(await blobs(page).evaluate((e) => { const at = e.getBoundingClientRect(), main = document.querySelector("main").getBoundingClientRect(); return at.top >= main.top && at.bottom <= main.bottom; }), true);
    assert.equal(await blobs(page).locator("input").isChecked(), false, "it only leads there");
    await page.keyboard.press("Space");
    assert.equal(await blobs(page).locator("input").isChecked(), true);
    // A search would hide the row, so it is over then.
    await page.locator('input[type="search"]').fill("cursor");
    await still(page);
    await box(page).getByRole("button", { name: "去勾选" }).click();
    await still(page);
    assert.equal(await page.locator('input[type="search"]').inputValue(), "");
    assert.equal(await blobs(page).locator("input").isChecked(), true, "what was ticked stays ticked");
  } finally { await done(); }
});

test("before it goes it is said once more, and afterwards everything is counted anew", async () => {
  const { page, server, done } = await visit({ usage: sample("normal"), stepMs: 400 });
  try {
    await unfold(page, head(box(page)));
    await press(page, page.locator('[data-keep="choose project"]'));
    const atlas = page.locator('[data-row="records in /Users/demo/code/atlas"]');
    await atlas.waitFor();
    await still(page);
    await unfold(page, atlas.locator(".group-head"));
    await atlas.locator(".item .name").first().waitFor();
    await see(page);
    await blobs(page).locator("input").check();
    await clean(page).click();
    await sheet(page).locator(".danger").waitFor();
    const words = await sheet(page).innerText();
    assert.match(words, /删除 Agent 的旧版本和缓存/);
    assert.match(words, /直接删除，不能撤销。先退出 Cursor 才能删临时文件。重开通常也会自己清掉。/);
    assert.doesNotMatch(words, /缓存以后会重新下载或生成/);
    assert.deepEqual(server.calls.findLast((c) => c.name === "plan").body.ids, [item(sample("normal")).id]);
    const asked = () => server.calls.filter((c) => c.name.startsWith("usage/"));
    const was = asked().length;
    await sheet(page).locator(".danger").click();
    await page.locator(".finished").waitFor();
    await page.waitForFunction(() => !document.querySelector('[data-row="records"] .items > [inert]') && document.querySelector(".told")?.innerText.startsWith("全部会话"));
    await still(page);
    assert.equal(await blobs(page).count(), 0);
    assert.match(await head(box(page)).innerText(), /226 MB$/);
    // What was open is open, and read from the new result. Nothing is asked for while it cleans.
    assert.equal(await atlas.locator(".item .name").count(), 4);
    const now = server.state.result.usage.usageId;
    assert.deepEqual(asked().slice(was).map((c) => [c.name, c.body.usageId]), [["usage/projects", now], ["usage/files", now]]);
    await press(page, page.locator('[data-keep="choose agent"]'));
    await still(page);
    assert.match(await box(page).locator('[data-row="records cursor"]').innerText(), /31\.5 MB$/);
    await unfold(page, box(page).locator('[data-row="records cursor"] .group-head'));
    await box(page).locator('[data-row="records cursor"] .item.tell').first().waitFor();
    assert.equal(await spot(page).count(), 0);
  } finally { await done(); }
});

test("while something is being cleaned nobody can ask, and that is said", async () => {
  const { page, server, done } = await visit({ usage: sample("normal"), stepMs: 1500 });
  try {
    await see(page);
    await unfold(page, head(box(page)));
    await blobs(page).locator("input").check();
    await clean(page).click();
    await sheet(page).locator(".danger").click();
    await page.waitForFunction(() => document.querySelector("main .locked, main.locked"));
    const asked = () => server.calls.filter((c) => c.name.startsWith("usage/")).length, was = asked();
    await page.locator('[data-keep="choose project"]').evaluate((e) => e.click());
    await box(page).getByText("正在清理，清完就能看").waitFor();
    assert.equal(asked(), was);
    assert.equal(await box(page).getByRole("button", { name: "重试" }).isVisible(), false);
    await page.locator(".finished").waitFor();
    // Then it is read without anyone asking for it.
    await page.waitForFunction(() => document.querySelector(".told").innerText.startsWith("全部会话"));
  } finally { await done(); }
});

test("each reason why it cannot go is said in plain words, in both languages", async () => {
  const says = {
    zh: { running: /Cursor 正在运行/, busy: /正在用|正被占用/, unknown: /看不出|没量完|无法/, invalid: /不像临时文件/, protected: /永不清理/, unverified: /还没核实过这个版本的 Cursor/ },
    en: { running: /Cursor is running/, busy: /using/, unknown: /could not/, invalid: /not look like|your own/i, protected: /Never clean/i, unverified: /version of Cursor/ },
  };
  await Promise.all(["zh", "en"].map(async (lang) => {
    for (const [state, words] of Object.entries(says[lang])) {
      const { page, done } = await visit({ usage: as(state), lang });
      try {
        await see(page);
        assert.equal(await own(page).locator("input:enabled").count(), 0, state);
        assert.equal(await blobs(page).locator("input").count(), 0, state);
        assert.match(await blobs(page).innerText(), words);
        assert.match(await blobs(page).innerText(), /83\.9 MB$/, "how much it takes is still said");
        await places(page);
        assert.match(await spot(page).innerText(), words);
        assert.equal(await spot(page).getByRole("button", { name: lang === "zh" ? "去看那一项" : "Go to it" }).count(), 1);
        if (lang === "en") for (const of of [blobs(page), spot(page)]) assert.doesNotMatch(await of.innerText(), /[一-鿿]/, state);
      } finally { await done(); }
    }
  }));
});

test("a state nobody here knows, or none, is not one to clean", async () => {
  for (const change of [{ blobState: "later" }, { blobState: undefined }, { blobState: null }]) {
    const { page, done } = await visit({ usage: as("ready", { ...change, defaultSelected: true }) });
    try {
      await see(page);
      assert.equal(await own(page).locator("input:enabled").count(), 0);
      assert.match(await blobs(page).innerText(), /所以先不清/);
    } finally { await done(); }
  }
});

test("Claude and Codex only say how much theirs take", async () => {
  const data = sample("partial"), rows = data.calls.find((c) => c.response.rows?.some((r) => r.kind === "blob")).response;
  const [blob] = rows.rows.filter((r) => r.kind === "blob");
  for (const app of ["Claude", "Codex"]) {
    Object.assign(blob, { path: `/Users/demo/Library/Application Support/${app}/blob_storage`, notice: "" });
    const { page, done } = await visit({ usage: data });
    try {
      await places(page);
      assert.match(await spot(page).innerText(), new RegExp(`${app} 显示图片时存下的临时文件\\s*还没核实过这个版本的 ${app} 怎么用它，所以只显示大小，不清$`));
      assert.equal(await spot(page).getByRole("button", { name: /去/ }).count(), 0, "there is no row to go to");
      assert.equal(await page.locator("main input:not([type=search])").count(), 0);
    } finally { await done(); }
  }
});

test("93 GB that cannot go now are seen, and nobody is told that they can", async () => {
  const { page, done } = await visit({ usage: sample("cursor-running") });
  try {
    assert.match(await head(box(page)).innerText(), /93\.0 GB$/);
    assert.match(await hero(page).innerText(), /^暂时没有能清理的东西\s*退出 Cursor 再重新扫描，可以清掉 93\.0 GB 临时文件。\s*[^\n]+前扫描\s*重新扫描$/);
    assert.equal(await clean(page).count(), 0, "with nothing to clean there is no button for it");
    await see(page);
    assert.match(await head(own(page)).innerText(), /都不能清理，展开看原因|不能清理/);
    assert.match(await blobs(page).innerText(), /Cursor 正在运行，所以现在不能清。先退出它，再重新扫描|Cursor 正在运行。先退出它，再重新扫描/);
  } finally { await done(); }
});

test("to quit the app first is only said while it runs and nothing else can go", async () => {
  const other = fixture().find((i) => i.kind === "dependency" && !i.protected), quit = /退出 Cursor 再重新扫描/, none = /^没有可以清理的东西\s*扫描范围里没有找到/;
  const add = (data, ...more) => { data.state.result.items.push(...more); return data; };
  const cases = [
    ...["busy", "unknown", "invalid", "protected"].map((state) => [state, as(state), none]),
    ["with nothing to gain, as every file is shared", as("running", { size: { bytes: 83_900_000, freeable: 0, status: "complete" } }), none],
    ["with something else to tick", add(as("running"), { ...other, defaultSelected: false }), /^暂时没有默认要清理的/],
    ["with something else already ticked", add(as("running"), { ...other, defaultSelected: true }), /^可以放心清理/],
    ["with something that is kept anyway", add(as("running"), { ...other, defaultSelected: false, protected: "白名单" }), quit],
  ];
  await Promise.all(cases.map(async ([name, usage, words]) => {
    const { page, done } = await visit({ usage });
    try {
      const said = await hero(page).innerText();
      assert.match(said, words, name);
      if (words !== quit) assert.doesNotMatch(said, /退出/, name);
    } finally { await done(); }
  }));
  const { page, done } = await visit({ usage: sample("cursor-running"), lang: "en" });
  try { assert.match(await hero(page).innerText(), /^Nothing can be cleaned right now\s*Quit Cursor, then scan again to clean 93\.0 GB of temporary files\.\s*Scanned [^\n]+ ago\s*Scan again$/); } finally { await done(); }
});

test("the first screen reads well in both languages and themes, at every width", async () => {
  await everywhere({ usage: sample("cursor-running") }, async (page) => hero(page));
});

for (const name of ["normal", "cursor-running"]) test(`it reads well in both languages and themes, at every width: ${name}`, async () => {
  await everywhere({ usage: sample(name) }, async (page) => {
    await see(page);
    await places(page);
    if (name === "normal") await blobs(page).locator("input").check();
    await still(page);
    return own(page);
  });
});

test("the last question reads well in both languages and themes, at every width", async () => {
  await everywhere({ usage: sample("normal") }, async (page) => {
    await see(page);
    await blobs(page).locator("input").check();
    await clean(page).click();
    await sheet(page).locator(".danger").waitFor();
    await still(page);
    return sheet(page);
  });
});
