// What agents keep for themselves: seen by agent and by kind, and never cleaned.
import test from "node:test";
import assert from "node:assert/strict";
import { card, dock, everywhere, press, still, unfold, visit } from "./browser.mjs";
import { fixture, stored } from "./mock.mjs";

test("what agents keep is shown by agent, by kind, and never as something to clean", async () => {
  const plain = await visit(), words = async (page) => [await page.locator(".figure").first().innerText(), await page.locator(".facts").innerText(), await page.locator(".legend").innerText(), await dock(page).innerText()];
  await still(plain.page);
  const before = await words(plain.page);
  await plain.done();
  const { page, server, done } = await visit({ items: [...fixture(), ...stored()] });
  try {
    await still(page);
    assert.deepEqual(await words(page), before, "no total knows about it");
    const box = card(page, "records");
    await box.getByText("只看不删").waitFor();
    await box.getByText("至少占用 21.8 GB，不算在可清理的里面。以后可能还要用，AJK 只显示，不会删").waitFor();
    await unfold(page, box.locator(".group-head").first());
    assert.deepEqual(await box.locator(".items .group-head .name").allInnerTexts(), ["Claude Code", "Codex", "Cursor", "T3 Code", "Gemini CLI", "OpenCode"]);
    assert.deepEqual(await box.locator(".items .group-head .num").allInnerTexts(), ["至少 15.5 GB", "4.4 GB", "1.8 GB", "90.0 MB", "46.0 MB", "大小未知"]);
    await box.getByText("虚拟机 11.2 GB · 会话 2.1 GB · 快照 至少 1.3 GB · 日志 860 MB").waitFor();
    await unfold(page, box.locator(".group-head", { hasText: "Claude Code" }), " ");
    const rows = box.locator(".item");
    assert.deepEqual(await rows.locator(".name").allInnerTexts(), ["虚拟机", "会话", "快照", "日志"]);
    assert.deepEqual(await rows.locator(".num").allInnerTexts(), ["11.2 GB", "2.1 GB", "1.3 GB\n大小未测完", "860 MB"]);
    for (const row of await rows.all()) {
      assert.ok((await row.locator(".say").innerText()).length > 8, "every one says what it is");
      assert.equal(await row.getByRole("button", { name: "在文件夹中显示" }).isVisible(), true);
    }
    assert.equal(await box.locator("input").count(), 0, "nothing to tick");
    assert.equal(await box.getByRole("button", { name: /清理|删/ }).count(), 1, "only the line itself, which says that nothing is deleted");
    // Asking for the folder draws the page again. The keyboard stays where it was.
    const button = rows.first().getByRole("button");
    await press(page, button);
    await page.waitForTimeout(300);
    assert.deepEqual(server.calls, [{ name: "reveal", body: { id: stored()[3].id } }]);
    assert.equal(await button.evaluate((e) => e === document.activeElement), true);
  } finally { await done(); }
});

test("what agents keep reads well in both languages and themes, down to a very narrow window", async () => {
  await everywhere({ items: [...fixture(), ...stored(undefined, "/Users/sam/" + "a-rather-long-folder-name/".repeat(6).slice(0, -1))] }, async (page) => {
    const box = card(page, "records");
    await box.locator(".group-head").first().click();
    for (const head of await box.locator(".items .group-head").all()) await head.click();
    return box;
  }, async (page, box, lang) => {
    assert.doesNotMatch(await box.innerText(), /(^|\s)0 B/, "not measured is not nothing");
    assert.equal(await box.locator(".name").first().evaluate((e) => e.scrollWidth > e.clientWidth || e.lastElementChild.getBoundingClientRect().right > e.getBoundingClientRect().right), false, "that it is only shown is said in full");
    assert.equal(await box.getByText(lang === "zh" ? "大小未知" : "size unknown", { exact: true }).count(), 2, "the agent, and the one thing it keeps");
    for (const button of await box.getByRole("button", { name: lang === "zh" ? "在文件夹中显示" : "Show in folder" }).all()) assert.equal(await button.isVisible(), true);
  });
});

test("what is said about a place agents keep things in stays text", async () => {
  const [sum] = stored(), nasty = `<img src=x onerror="window.hacked=1">`;
  const { page, done } = await visit({ items: [...fixture(), { ...sum, path: `/Users/sam/${nasty}`, notice: nasty, agent: nasty, storageKind: nasty }] });
  try {
    const box = card(page, "records");
    await box.locator(".group-head").first().click();
    for (const head of await box.locator(".items .group-head").all()) await head.click();
    await box.locator(".say", { hasText: nasty }).waitFor();
    assert.equal(await page.locator("main img").count(), 0);
    assert.equal(await page.evaluate(() => window.hacked), undefined);
    assert.equal(await box.locator(".name", { hasText: "其他" }).count(), 1, "a kind it does not know");
  } finally { await done(); }
});
