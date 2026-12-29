import test from "node:test";
import assert from "node:assert/strict";
import { card, dock, press, sheet, still, unfold, visit } from "./browser.mjs";
import { caches } from "./mock.mjs";
import { sample } from "./usage.mjs";

for (const lang of ["zh", "en"]) {
  test("busy tools stay selected but are excluded from confirmation in " + lang, async () => {
    const data = sample("empty");
    const item = (tool, bytes, busy) => ({
      ...caches()[0], id: tool, tool, path: "/Users/demo/" + tool,
      size: { bytes, status: "complete" }, toolBusy: busy, protected: "", defaultSelected: true,
    });
    const held = item("go", 32e6, true), free = item("npm", 12e6, false);
    data.state.result.usage.projectSearch = true;
    data.state.result.items = [held, free];
    const { page, done } = await visit({ usage: data, lang }, { viewport: { width: 320, height: 740 } });
    try {
      await still(page);
      await unfold(page, card(page, "caches").locator(".group-head").first());
      const go = page.locator('[data-row="go"]');
      assert.equal(await go.locator("input").isChecked(), true);
      assert.match(await go.innerText(), /正在编译或安装|Building or installing/);
      assert.match(await dock(page).innerText(), /44\.0 MB/);
      let all = false;
      await page.route("**/api/plan*", (route) => route.fulfill({ json: {
        planId: "busy", plannedBytes: all ? 0 : 12e6, permanentBytes: all ? 0 : 12e6,
        items: all ? [] : [free], protected: all ? [held, { ...free, toolBusy: true }] : [held],
      } }));
      const open = () => press(page, dock(page).getByRole("button", { name: /^(清理|Clean)/ }));
      await open();
      const dialog = sheet(page);
      await dialog.locator(".skipped-tools").waitFor();
      assert.match(await dialog.locator(".skipped-tools").innerText(), /少腾 32\.0 MB|32\.0 MB less/);
      assert.match(await dialog.locator(".danger").innerText(), /12\.0 MB/);
      assert.equal(await dialog.evaluate((el) => el.scrollWidth <= el.clientWidth), true);
      await page.keyboard.press("Escape");
      await still(page);
      all = true;
      await open();
      await dialog.locator(".skipped-tools").waitFor();
      assert.equal(await dialog.locator(".danger").count(), 0);
      assert.match(await dialog.innerText(), /44\.0 MB/);
    } finally { await done(); }
  });
}

test("the result link shares the text baseline", async () => {
  const data = sample("empty");
  data.state.result.usage.projectSearch = true;
  data.state.result.items = [{ ...caches()[0], defaultSelected: true }];
  const { page, done } = await visit({ usage: data, stepMs: 10 });
  try {
    await press(page, dock(page).getByRole("button", { name: /^清理/ }));
    await sheet(page).locator(".danger").waitFor();
    await page.waitForTimeout(450);
    await press(page, sheet(page).locator(".danger"));
    await page.locator(".finished .review-items").waitFor();
    await still(page);
    const tops = await page.locator(".finished .sub").evaluate((line) =>
      [line.firstChild, line.querySelector(".review-items span").firstChild].map((node) => {
        const text = document.createRange();
        text.selectNodeContents(node);
        return text.getBoundingClientRect().top;
      }));
    assert.ok(Math.abs(tops[0] - tops[1]) < 1.5, `text tops: ${tops.join(", ")}`);
  } finally { await done(); }
});
