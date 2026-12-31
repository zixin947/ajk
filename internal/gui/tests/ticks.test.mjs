// What is ticked, and what is checked again, once the scan behind it is another
// one. Nothing goes that was not on the page, and ticked, when "clean" was pressed.
import test from "node:test";
import assert from "node:assert/strict";
import { card, dock, endpoint, press, sheet, still, unfold, visit } from "./browser.mjs";
import { branches, fixture, spares } from "./mock.mjs";
import { sample } from "./usage.mjs";

const clean = (page) => dock(page).getByRole("button", { name: /^(清理|Clean)/ }), danger = (page) => sheet(page).locator(".danger");
const plans = (server) => server.calls.filter((c) => c.name === "plan").map((c) => c.body);
// The page looks at once instead of a few seconds later.
const heard = async (page) => { await page.evaluate(() => document.dispatchEvent(new Event("visibilitychange"))); await page.waitForTimeout(150); await still(page); };
const go = (page, to) => page.locator(`.nav [data-key="${to}"]`).click();
const open = async (page) => { await unfold(page, card(page, "own").locator(".group-head").first()); for (const row of await card(page, "own").locator(".items .group-head").all()) await unfold(page, row); };
const held = { blobState: "running", protected: "Cursor 正在运行", deleteMode: "report-only", rebuildable: false }, ready = { blobState: "ready", protected: "", deleteMode: "permanent", rebuildable: true };
const dependency = (id, more = {}) => ({ ...fixture().find((i) => i.kind === "dependency" && !i.protected), id, path: `/Users/demo/code/${id}/node_modules`, project: { root: `/Users/demo/code/${id}`, name: id, agents: [] }, defaultSelected: true, ...more });
const with_ = (...more) => { const data = sample("normal"); data.state.result.items.push(...more); return data; };
const BLOB = sample("normal").state.result.items[0].id;

test("the tick on temporary files is gone once they cannot go, wherever the user is by then", async () => {
  const lost = { running: (r) => Object.assign(r.items.find((i) => i.id === BLOB), held), gone: (r) => { r.items = r.items.filter((i) => i.id !== BLOB); } };
  const cases = Object.keys(lost).flatMap((how) => [["on the page", ""], ["on another one", "settings"], ["on the page, with everything unticked meanwhile", "", true]].map((c) => [how, ...c]));
  await Promise.all(cases.map(async ([how, name, away, none]) => {
    const { page, server, done } = await visit({ usage: with_(dependency("shop")) });
    try {
      await open(page);
      const box = page.locator(`[data-row="${BLOB}"] input`);
      await box.check();
      assert.match(await dock(page).innerText(), /已选 2 项/);
      if (away) await go(page, away);
      server.renew(lost[how]);
      await heard(page).catch((e) => { if (!away) throw e; });
      if (none) await dock(page).getByRole("button", { name: "全不选" }).click();
      server.renew((r) => { const blob = r.items.find((i) => i.id === BLOB); if (blob) Object.assign(blob, ready); });
      await heard(page).catch((e) => { if (!away) throw e; });
      if (away) { await go(page, "clean"); await still(page); }
      assert.equal(await box.isChecked(), false, `${how}, ${name}`);
      assert.match(await dock(page).innerText(), none ? /没有选中任何项/ : /已选 1 项/, `${how}, ${name}`);
      // Ticked by hand once more it is as before.
      await box.check();
      await clean(page).click();
      await danger(page).waitFor();
      assert.equal(plans(server).at(-1).ids.includes(BLOB), true);
    } finally { await done(); }
  }));
});

test("so is the tick on old programs and web caches, and the one on a project stays as it was", async () => {
  const items = [...fixture(), ...spares()], hand = items.find((i) => i.kind === "dependency" && !i.defaultSelected && !i.protected);
  const ids = ["spare-claudecode-2.1.9", "spare-claudecode-Cache"].map((id) => items.find((i) => i.id === id)?.id || items.find((i) => i.kind === (id.endsWith("Cache") ? "agent-cache" : "agent-version") && !i.protected).id);
  const { page, server, done } = await visit({ items });
  try {
    await open(page);
    await unfold(page, page.locator(`[data-row="project ${hand.project.root}"] .group-head`).first());
    const row = (id) => page.locator(`[data-row="${id}"] input`);
    for (const id of [...ids, hand.id]) await row(id).check();
    const why = (text) => (r) => { for (const i of r.items) if ([...ids, hand.id].includes(i.id)) i.protected = text; };
    server.renew(why("正被占用"));
    await heard(page);
    server.renew(why(""));
    await heard(page);
    assert.deepEqual(await Promise.all([...ids, hand.id].map((id) => row(id).isChecked())), [false, false, true]);
  } finally { await done(); }
});

// The list may know of it as well, or only the check does.
for (const alone of [false, true]) test(`temporary files found in use by the check itself are not ticked any more${alone ? ", even if the list does not say so" : ""}`, async () => {
  const { page, server, done } = await visit({ usage: with_(dependency("shop")), unfit: alone ? {} : { [BLOB]: "Cursor 正在运行" } });
  try {
    if (alone) await page.route(endpoint("plan"), async (route) => {
      const response = await route.fetch(), plan = await response.json(), blob = plan.items.find((i) => i.id === BLOB);
      await route.fulfill({ response, json: { ...plan, items: plan.items.filter((i) => i !== blob), protected: [{ ...blob, protected: "Cursor 正在运行" }] } });
    });
    await open(page);
    const box = page.locator(`[data-row="${BLOB}"] input`);
    await box.check();
    await clean(page).click();
    await danger(page).waitFor();
    assert.match(await sheet(page).innerText(), /重新检查后，1 项不再清理[^]*Cursor 正在运行/);
    await sheet(page).getByRole("button", { name: "取消" }).click();
    server.renew((r) => Object.assign(r.items.find((i) => i.id === BLOB), ready));
    await heard(page);
    assert.equal(await box.isChecked(), false);
    assert.match(await dock(page).innerText(), /已选 1 项/);
  } finally { await done(); }
});

test("with another scan only what was picked is checked, and what is missing is named", async () => {
  for (const [lang, words] of [["zh", [/重新检查后，2 项不再清理/, /Cursor 正在运行/, /已经不在了/]], ["en", [/2 items will be left alone/, /Cursor is running/, /already gone/]]]) {
    const { page, server, done } = await visit({ usage: with_(dependency("shop"), dependency("lab")), lang });
    try {
      await open(page);
      await page.locator(`[data-row="${BLOB}"] input`).check();
      // The page has not heard of the new one yet. In it one is busy, one is gone, and one is new and ticked by itself.
      server.renew((r) => { Object.assign(r.items.find((i) => i.id === BLOB), held); r.items = [...r.items.filter((i) => i.id !== "lab"), dependency("fresh", { size: { bytes: 5e9, status: "complete" } })]; });
      await clean(page).click();
      await danger(page).waitFor();
      assert.deepEqual(plans(server).map((b) => [...b.ids].sort()), [[BLOB, "shop", "lab"].sort(), ["shop"]]);
      assert.equal(plans(server)[1].scanId, server.state.result.scanId);
      const said = await sheet(page).innerText();
      for (const word of words) assert.match(said, word);
      assert.match(said, /1\.4 GB/);
      assert.doesNotMatch(said, /fresh|6\.4 GB/);
      if (lang === "en") assert.doesNotMatch(said, /[一-鿿]/);
    } finally { await done(); }
  }
});

test("with nothing left of what was picked it says so there, and asks for nothing", async () => {
  for (const lang of ["zh", "en"]) for (const more of [[], [dependency("fresh")]]) {
    const { page, server, done } = await visit({ usage: sample("normal"), lang });
    try {
      await open(page);
      await page.locator(`[data-row="${BLOB}"] input`).check();
      server.renew((r) => { Object.assign(r.items.find((i) => i.id === BLOB), held); r.items.push(...more); });
      await clean(page).click();
      await sheet(page).getByText(lang === "zh" ? "选中的项现在都不能清理" : "None of the selected items can be cleaned now").waitFor();
      assert.deepEqual(plans(server).map((b) => b.ids), [[BLOB]], "no second one, with other things in it or empty");
      const said = await sheet(page).innerText();
      assert.match(said, lang === "zh" ? /临时文件[^]*Cursor 正在运行/ : /Temporary files[^]*Cursor is running/);
      if (lang === "en") assert.doesNotMatch(said, /[一-鿿]/);
      assert.equal(await danger(page).count(), 0);
      assert.equal(await sheet(page).getByRole("button", { name: /重试|again/ }).count(), 0);
      await sheet(page).getByRole("button", { name: /关闭|Close/ }).click();
      await sheet(page).waitFor({ state: "detached" });
    } finally { await done(); }
  }
});

test("branches are not added to either", async () => {
  const twigs = [...branches().filter((b) => b.merged === "yes" && !b.protected)], one = twigs[0], two = { ...one, id: "twig-2", name: "codex/second" }, three = { ...one, id: "twig-3", name: "codex/third" };
  const { page, server, done } = await visit({ items: fixture().map((i) => ({ ...i, defaultSelected: false })), twigs: [one, two, three] });
  try {
    await unfold(page, card(page, "branches").locator(".group-head"));
    for (const { id } of [one, two, three]) await page.locator(`[data-row="${id}"] input`).check();
    // The third cannot go when the button is pressed, and can again in the next result.
    server.renew((r) => { r.branches = [one, two, { ...three, protected: "已被其他工作树检出" }]; });
    await heard(page);
    server.renew((r) => { r.branches = [one, { ...two, protected: "已被其他工作树检出" }, three]; });
    await clean(page).click();
    await danger(page).waitFor();
    assert.deepEqual(plans(server).map((b) => b.branches), [[one.id, two.id], [one.id]]);
    const said = await sheet(page).innerText();
    assert.match(said, /删除 1 个分支？/);
    assert.match(said, /重新检查后，1 项不再清理\s*codex\/second/);
    assert.doesNotMatch(said, /third/);
    await sheet(page).getByRole("button", { name: "取消" }).click();
    // Nothing is left of them.
    server.renew((r) => { r.branches = []; });
    await clean(page).click();
    await sheet(page).getByText("选中的项现在都不能清理").waitFor();
    assert.equal(plans(server).length, 3);
    assert.match(await sheet(page).innerText(), /已经不在了/);
  } finally { await done(); }
});

test("trying again, or a plan that is too old, does not bring in anything else", async () => {
  const { page, server, done } = await visit({ usage: with_(dependency("shop")) });
  try {
    let fail = true;
    await page.route(/\/api\/plan(\?|$)/, (route) => (fail ? route.fulfill({ status: 500, json: { code: "internal", error: "出错了" } }) : route.continue()));
    await still(page);
    await clean(page).click();
    await sheet(page).getByRole("button", { name: "重试" }).waitFor();
    // A new scan is on the page by the time it is tried again.
    server.renew((r) => { r.items.push(dependency("fresh")); });
    await heard(page);
    fail = false;
    await sheet(page).getByRole("button", { name: "重试" }).click();
    await danger(page).waitFor();
    assert.deepEqual(plans(server).map((b) => b.ids), [["shop"]]);
    // The plan is refused, and by then there is one more.
    server.renew((r) => { r.items.push(dependency("later")); });
    await page.route(/\/api\/clean(\?|$)/, (route) => route.fulfill({ status: 409, json: { code: "plan_expired", error: "请重新确认计划" } }));
    await heard(page);
    const second = page.waitForResponse(/\/api\/plan(\?|$)/);
    await danger(page).click();
    await second;
    await danger(page).waitFor();
    assert.deepEqual(plans(server).at(-1).ids, ["shop"]);
    assert.equal(plans(server).length, 2);
  } finally { await done(); }
});

test("the backend saying twice that things have changed is told in the language of the page", async () => {
  for (const [lang, words] of [["zh", /扫描之后又有变化/], ["en", /changed since the scan/]]) {
    const { page, server, done } = await visit({ usage: sample("normal"), lang });
    try {
      await open(page);
      const box = page.locator(`[data-row="${BLOB}"] input`);
      await box.check();
      let n = 0;
      await page.route(/\/api\/plan(\?|$)/, (route) => { n++; return route.fulfill({ status: 409, json: { code: "scan_expired", error: "扫描范围或项目已变化" } }); });
      await clean(page).click();
      await sheet(page).getByText(words).waitFor();
      assert.equal(n, 2);
      if (lang === "en") assert.doesNotMatch(await sheet(page).innerText(), /[一-鿿]/);
      await sheet(page).getByRole("button", { name: /关闭|Close/ }).click();
      await sheet(page).waitFor({ state: "detached" });
      assert.equal(await box.isChecked(), false, "what goes for good is picked anew");
    } finally { await done(); }
  }
});
