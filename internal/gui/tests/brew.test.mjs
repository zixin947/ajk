import test from "node:test";
import assert from "node:assert/strict";
import { card, dock, press, sheet, unfold, visit } from "./browser.mjs";
import { caches } from "./mock.mjs";
import { sample } from "./usage.mjs";

for (const lang of ["zh", "en"]) {
  test("verified Homebrew downloads are estimated and confirmed separately in " + lang, async () => {
    const data = sample("empty");
    const old = caches().find((i) => i.tool === "brew");
    data.state.result.usage.projectSearch = true;
    data.state.result.items = [{
      ...old, path: old.path + "/downloads", defaultSelected: true, brewLinks: lang === "en" ? 1 : 2,
      size: { bytes: 14e6, status: "complete" }, protected: "", deleteMode: "permanent",
    }];
    const { page, done } = await visit({ usage: data, lang }, { viewport: { width: 320, height: 740 } });
    try {
      await unfold(page, card(page, "caches").locator(".group-head").first());
      const row = page.locator('[data-row="cache-brew"]');
      assert.equal(await row.locator("input").isChecked(), true);
      assert.match(await row.innerText(), /需要时会重新下载|fetches them again/);
      assert.match(await dock(page).innerText(), /14\.0 MB/);
      await press(page, dock(page).getByRole("button", { name: /^(清理|Clean)/ }));
      const dialog = sheet(page);
      await dialog.locator(".danger").waitFor();
      assert.match(await dialog.locator(".danger").innerText(), /14\.0 MB/);
      assert.match(await dialog.innerText(), /2 个链接|remove 1 link to/);
      assert.match(await dialog.innerText(), /已安装的软件保留|Installed apps stay/);
      assert.doesNotMatch(await dialog.innerText(), /工具自己的命令|tool's own command|brew cleanup/);
      assert.equal(await dialog.evaluate((el) => el.scrollWidth <= el.clientWidth), true);
    } finally { await done(); }
  });
}
