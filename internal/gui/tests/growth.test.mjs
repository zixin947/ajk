// How much more, or less, agents keep for themselves than before. It is told in
// the history, and none of it can be cleaned.
import test from "node:test";
import assert from "node:assert/strict";
import { everywhere, visit } from "./browser.mjs";
import { agentTrend, onlyAgents, trend } from "./mock.mjs";
import { sample } from "./usage.mjs";

const path = "#history", both = { ...trend(), agents: agentTrend() };
const line = (page, name) => page.locator(".agents .grew", { hasText: name });

test("each agent says how much it takes now, how that changed, and mostly why", async () => {
  const { page, done } = await visit({ grown: both }, { path });
  try {
    const block = page.locator(".block", { has: page.locator(".agents") });
    assert.match(await block.locator(".block-head").innerText(), /^Agent 自己的数据\s*会话、日志、快照这类数据的变化。只给你看，AJK 不会删，也不算在可清理的里面。$/);
    assert.deepEqual((await page.locator(".agents .grew").allInnerTexts()).map((l) => l.split(/\n+/)), [
      ["Codex涨得很快", "现在 140 GB · 涨的主要是日志", "1 天涨了 32.2 GB"],
      ["Claude Code涨得很快", "现在 6.4 GB · 涨的主要是虚拟机", "1 天涨了 2.1 GB"],
      ["Gemini CLI", "现在 7.5 GB · 涨的主要是其他数据", "3 天涨了 1.1 GB"],
      ["OpenCode", "现在 310 MB"],
      ["Cursor", "现在 7.5 GB", "2 天少了 1.1 GB"],
    ]);
    assert.equal(await block.locator("input, button, a, [tabindex]").count(), 0, "nothing here can be pressed");
    // Only what grew unusually fast has the colour of a warning.
    const colours = await page.locator(".agents .num").evaluateAll((all) => all.map((e) => getComputedStyle(e).color));
    assert.equal(colours[0], colours[1]);
    assert.equal(colours[2], colours[3]);
    assert.notEqual(colours[0], colours[2]);
    // What was there before is still there, and comes first.
    assert.equal(await page.locator(".chart").count(), 1);
    assert.deepEqual(await page.locator(".block h2").allInnerTexts(), ["涨得最多的", "Agent 自己的数据", "清理记录"]);
  } finally { await done(); }
});

test("agents are told of on their own, before projects have anything to compare", async () => {
  const { page, server, done } = await visit({ grown: onlyAgents() }, { path });
  try {
    await line(page, "Codex").waitFor();
    assert.equal(await page.locator(".agents .grew").count(), 5);
    assert.equal(await page.locator(".chart, .summary").count(), 0);
    assert.doesNotMatch(await page.locator("main").innerText(), /0 天|没有新增|(^|[^\d.])0 ?B/);
    assert.equal(await page.locator(".block .group-head").count(), 2, "the runs follow");
    Object.assign(server.state, { history: [] });
    await page.reload();
    await page.getByText("还没有清理记录").waitFor();
    assert.equal(await page.locator(".agents .grew").count(), 5);
    await page.locator(".nav").getByText("清理", { exact: true }).click();
    await page.locator(".facts").waitFor();
    assert.equal(await page.locator(".facts .more").count(), 0, "nothing on the clean-up page counts it");
  } finally { await done(); }
});

test("without anything to compare the page is as it was", async () => {
  for (const grown of [null, onlyAgents([]), { ...onlyAgents(), agents: undefined }]) {
    const { page, done } = await visit({ grown }, { path });
    try {
      await page.getByText("累计腾出约").waitFor();
      assert.equal(await page.locator(".grew, .chart, .agents").count(), 0);
      assert.doesNotMatch(await page.locator("main").innerText(), /涨|0 天/);
    } finally { await done(); }
  }
  const { page, done } = await visit({ grown: trend() }, { path });
  try {
    await page.locator(".chart").waitFor();
    assert.equal(await page.locator(".agents").count(), 0, "an older backend only knows of projects");
    assert.equal(await page.locator(".grew").count(), 4);
  } finally { await done(); }
});

test("no change is no growth of 0, and what shrank is not blamed on a kind", async () => {
  const [one] = agentTrend();
  const rows = [{ ...one, net: 0 }, { ...one, agent: "cursor", net: undefined, days: undefined }, { ...one, agent: "gemini", net: -5e9 }, { ...one, agent: "opencode", bytes: undefined, net: 3e9, storageKind: undefined, spike: undefined }];
  for (const [lang, now, less, more] of [["zh", "现在 140 GB", "1 天少了 5.0 GB", "1 天涨了 3.0 GB"], ["en", "now 140 GB", "down 5.0 GB in 1 day", "up 3.0 GB in 1 day"]]) {
    const { page, done } = await visit({ grown: onlyAgents(rows), lang }, { path });
    try {
      assert.deepEqual((await page.locator(".agents .grew").allInnerTexts()).map((l) => l.trim().split(/\n+/)), [["Codex", now], ["Cursor", now], ["Gemini CLI", now, less], ["OpenCode", more]]);
      assert.equal(await page.locator(".agents .care").count(), 0);
    } finally { await done(); }
  }
});

test("an agent or a kind AJK does not know stays text", async () => {
  const nasty = `<img src=x onerror="window.hacked=1">`;
  const { page, done } = await visit({ grown: onlyAgents([{ ...agentTrend()[0], agent: nasty, storageKind: nasty }]) }, { path });
  try {
    assert.equal(await page.locator(".agents .name", { hasText: nasty }).count(), 1);
    await page.getByText("涨的主要是其他数据").waitFor();
    assert.equal(await page.locator("main img").count(), 0);
    assert.equal(await page.evaluate(() => window.hacked), undefined);
  } finally { await done(); }
});

test("the reminder says that it speaks of agents too, where it does", async () => {
  for (const [platform, lang, said, times] of [["darwin", "zh", "某个 Agent 自己的数据一天里突然变大时，也会提醒。", 1], ["darwin", "en", "You are also told when an agent’s own data suddenly grows within a day.", 1], ["windows", "zh", "突然变大", 0]]) {
    const { page, done } = await visit({ platform, lang }, { path: "#settings" });
    try {
      await page.locator(".setting").first().waitFor();
      assert.equal(await page.getByText(said).count(), times, `${platform} ${lang}`);
      assert.equal(await page.getByText(lang === "zh" ? "只提醒，不删除" : "deletes nothing").count(), 1);
    } finally { await done(); }
  }
});

test("growth by agent reads well in both languages and themes, at every width", async () => {
  for (const grown of [both, onlyAgents()]) await everywhere({ grown }, async (page) => { await page.evaluate(() => { location.hash = "history"; }); await page.locator(".agents").waitFor(); return page.locator(".block", { has: page.locator(".agents") }); }, async (page) => {
    for (const text of await page.locator(".agents .name, .agents .path").all()) assert.equal(await text.evaluate((e) => e.scrollWidth > e.clientWidth + 1), false, `${await text.innerText()} is there in full`);
  });
});

// Once the backend looks at every agent there can be as many as AJK knows of.
const crowd = () => ["claudecode", "codex", "cursor", "t3", "orca", "antigravity", "kiro", "opencode", "droid", "devin", "dsh", "hermes", "pi", "openclaw", "gemini", "copilot", "kimi", "qoder", "grok", "cline", "omp", "zcode", "workbuddy", "minimax", "stepcode", "catpaw"]
  .map((agent, i) => ({ agent, bytes: 93e9 / (i + 1), net: [93e9 / (i + 2), 0, -4e8, 6e7][i % 4], days: (i % 7) + 1, spike: i % 5 === 0, ...(i % 4 !== 1 && { storageKind: ["blob", "session", "database", "log", "vm", "snapshot", "other"][i % 7] }) }));

test("temporary files are a kind of their own, and the words fit what is summed up now", async () => {
  for (const [lang, line_, sub] of [["zh", /^Cursor\s*涨得很快\s*现在 93\.0 GB · 涨的主要是临时文件\s*1 天涨了 93\.0 GB$/, "会话、数据库、临时文件这类数据的变化。这里只显示占用，不算在可清理的里面。"], ["en", /^Cursor\s*growing fast\s*now 93\.0 GB · growth mostly from temporary files\s*up 93\.0 GB in 1 day$/, /temporary files/]]) {
    const { page, done } = await visit({ usage: sample("cursor-running"), lang }, { path });
    try {
      await line(page, "Cursor").waitFor();
      assert.match(await line(page, "Cursor").innerText(), line_);
      const said = await page.locator(".block", { has: page.locator(".agents") }).locator(".block-head p").innerText();
      if (typeof sub === "string") assert.equal(said, sub); else assert.match(said, sub);
      assert.doesNotMatch(said, /AJK 不会删|never deletes/, "one kind of it can be cleaned now");
    } finally { await done(); }
  }
});

test("only agents with something to compare are told of", async () => {
  for (const [name, count] of [["normal", 1], ["partial", 0], ["empty", 0]]) {
    const { page, done } = await visit({ usage: sample(name) }, { path });
    try {
      await page.locator("main").getByText(/清理记录|累计腾出约/).first().waitFor();
      assert.equal(await page.locator(".agents .grew").count(), count, name);
      assert.doesNotMatch(await page.locator("main").innerText(), /0 天|涨了 0|少了 0/);
    } finally { await done(); }
  }
});

test("as many agents as AJK knows stay in order, in both languages and themes, at every width", async () => {
  await everywhere({ grown: onlyAgents(crowd()) }, async (page) => { await page.evaluate(() => { location.hash = "history"; }); await page.locator(".agents").waitFor(); return page.locator(".block", { has: page.locator(".agents") }); }, async (page, box, lang) => {
    const rows = page.locator(".agents .grew");
    assert.equal(await rows.count(), 26);
    for (const text of await page.locator(".agents .name, .agents .path").all()) assert.equal(await text.evaluate((e) => e.scrollWidth > e.clientWidth + 1), false, `${await text.innerText()} is there in full`);
    // At its widest, sizes stand below one another and every line is as high as the next.
    await page.setViewportSize({ width: 1080, height: 740 });
    const at = await rows.evaluateAll((all) => all.map((r) => { const num = r.querySelector(".num"); return { high: r.offsetHeight, right: num && Math.round(num.getBoundingClientRect().right) }; }));
    assert.equal(new Set(at.map((r) => r.right).filter(Boolean)).size, 1);
    assert.ok(Math.max(...at.map((r) => r.high)) - Math.min(...at.map((r) => r.high)) <= 1, JSON.stringify(at));
    assert.equal(await rows.locator(".num").count(), 26 - Math.ceil(25 / 4), "no figure where nothing changed");
    if (lang === "zh") assert.doesNotMatch(await box.innerText(), /涨了 0|少了 0/);
  });
});
