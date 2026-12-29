import test from "node:test";
import assert from "node:assert/strict";
import { card, dock, press, sheet, unfold, visit } from "./browser.mjs";
import { caches } from "./mock.mjs";
import { sample } from "./usage.mjs";

for (const lang of ["zh", "en"]) {
  test("mixed cache totals fit the 320px confirmation in " + lang, async () => {
    const data = sample("empty");
    const [npm, pnpm] = caches();
    data.state.settings.manualTools = [];
    data.state.result.usage.projectSearch = true;
    data.state.result.items = [
      { ...npm, defaultSelected: true, size: { bytes: 24e6, status: "complete" } },
      { ...pnpm, tool: "pnpm-v10", extraPaths: ["/tmp/pnpm"], defaultSelected: true },
    ];
    const { page, done } = await visit({ usage: data, lang }, { viewport: { width: 320, height: 740 } });
    try {
      await unfold(page, card(page, "caches").locator(".group-head").first());
      const row = page.locator('[data-row="cache-npx"] .what');
      assert.ok(await row.evaluate(el => Math.abs(el.querySelector("button.more").getBoundingClientRect().left - el.querySelector(".name").getBoundingClientRect().left) < 1));
      await press(page, dock(page).getByRole("button", { name: /^(清理|Clean)/ }));
      const dialog = sheet(page);
      await dialog.locator(".danger").waitFor();
      const header = dialog.locator(".way-head").filter({ hasText: "pnpm" }).first();
      assert.match(await header.innerText(), /24\.0 MB/);
      assert.ok(await header.evaluate(el => el.scrollWidth <= el.clientWidth &&
        el.querySelector(".num").getBoundingClientRect().top >= el.querySelector("h3").getBoundingClientRect().bottom &&
        getComputedStyle(el.querySelector(".num")).whiteSpace !== "nowrap" &&
        el.querySelector("h3").clientHeight <= 2 * parseFloat(getComputedStyle(el.querySelector("h3")).lineHeight) + 1 &&
        el.querySelector(".num").scrollWidth <= el.clientWidth));
    } finally { await done(); }
  });
}
