// While one item takes long, crumbs keep flying into the mark. The page's clock is
// the test's, so half a minute passes in no time, and an item is under way until
// the test ends it with server.step().
import test from "node:test";
import assert from "node:assert/strict";
import { dock, endpoint, sheet, unfold, visit } from "./browser.mjs";
import { fixture } from "./mock.mjs";
import { folder } from "./temps.mjs";

// Notes every piece as it sets off, and counts the answers the page has dealt with.
const watch = (page) => page.evaluate(() => {
  window.flown = []; window.answers = 0; window.atEnd = null;
  const real = window.fetch;
  window.fetch = async (...args) => {
    const answer = await real(...args), json = answer.json.bind(answer);
    answer.json = async () => { const data = await json(), next = new MessageChannel(); next.port1.onmessage = () => { window.answers++; }; next.port2.postMessage(0); return data; };
    return answer;
  };
  new MutationObserver((all) => {
    for (const el of all.flatMap((m) => [...m.addedNodes])) {
      const of = (e) => e.getAnimations()[0].effect, start = (e) => Number(of(e).getKeyframes()[0].transform.match(/\((-?[\d.]+)px/)[1]), side = parseFloat(el.firstChild.style.width);
      window.flown.push({ crumb: el.matches(".crumb"), at: performance.now() + of(el).getTiming().delay, x: start(el) + side / 2, y: start(el.firstChild) + side / 2, side, colour: el.firstChild.style.getPropertyValue("--k") });
    }
  }).observe(document.querySelector(".pour"), { childList: true });
  const top = document.querySelector(".summary");
  new MutationObserver(() => { if (!top.matches(".working")) window.atEnd ??= document.querySelectorAll(".crumb").length; }).observe(top, { childList: true, attributes: true });
});
const flown = (page) => page.evaluate(() => window.flown);
const crumbs = (page) => page.locator(".crumb").count();
// ms go by, in which the page asks once more, and it has dealt with the answer.
async function ask(page, times = 1, ms = 350) {
  for (let n = 0; n < times; n++) {
    const before = await page.evaluate(() => window.answers);
    await page.clock.runFor(ms);
    await page.waitForFunction((n) => window.answers > n, before);
  }
}
// Time goes by until a crumb is in the air.
async function some(page) {
  for (let n = 0; n < 12 && !(await crumbs(page)); n++) await ask(page);
  assert.ok(await crumbs(page), "crumbs are in the air");
}
async function cleaning(options, view, before = () => {}) {
  const it = await visit({ stepMs: Infinity, ...options }, { clock: true, ...view }), { page } = it;
  await before(page);
  await dock(page).getByRole("button", { name: "清理…" }).click();
  await sheet(page).locator(".danger").click();
  await page.locator(".summary.working").waitFor();
  await sheet(page).waitFor({ state: "detached" });
  await watch(page);
  await page.clock.pauseAt(await page.evaluate(() => Date.now() + 2000)); // it cannot go back, and a slow machine takes a while to get here
  await ask(page);
  return it;
}
// What the page says about how far it is.
const told = (page) => page.evaluate(() => {
  const top = document.querySelector(".summary"), bar = top.querySelector(".progress i"), face = top.querySelector(".face");
  return JSON.stringify([top.innerText, bar.style.width, face.style.getPropertyValue("--strain"), document.querySelector(".lists").innerText]);
});
// What went has folded away, and nothing is in the air. That takes as long as it takes, whatever the page's clock says.
const landed = (page) => page.waitForFunction(() => !document.getAnimations().some((a) => a.playState === "running" && a.effect.getComputedTiming().iterations !== Infinity));
// What goes on without end on the mark, and what it changes.
const breath = (page) => page.evaluate(() => document.querySelector(".summary .face .mark").getAnimations().filter((a) => a.effect.getComputedTiming().iterations === Infinity).map((a) => [a.playState, [...new Set(a.effect.getKeyframes().flatMap(Object.keys))].filter((k) => !/offset|easing|composite/i.test(k)).join()]));
const cut = async (page) => { await page.route(endpoint("progress"), (route) => route.abort()); await page.clock.runFor(350); await page.getByText("连不上 AJK").waitFor(); };
const mend = async (page) => { await page.unroute(endpoint("progress")); await page.clock.runFor(3000); await page.getByText("连不上 AJK").waitFor({ state: "hidden" }); };
const middle = (page, of) => page.locator(of).evaluate((e) => { const at = e.getBoundingClientRect(); return { x: at.left + at.width / 2, y: at.top + at.height / 2, wide: at.width }; });

test("while one item takes 26 seconds crumbs of it keep coming, and nothing says it got any further", async () => {
  const { page, server, done } = await cleaning();
  try {
    for (let n = 0; n < 3; n++) { server.step(); await ask(page); }
    await ask(page, 3); // the number has counted up, and what went has flown
    const from = await middle(page, '[data-row="project /Users/sam/code/ledger-engine"] .meter');
    const before = await told(page), begun = await page.evaluate(() => { window.flown = []; return performance.now(); });
    assert.match(before, /3 \/ 8 项/);
    for (let ms = 0; ms < 26000; ms += 350) {
      await ask(page);
      assert.equal(await told(page), before, `after ${ms} ms`);
    }
    const all = await flown(page), gaps = all.map((p, n) => p.at - (n ? all[n - 1].at : begun));
    assert.deepEqual(all.filter((p) => !p.crumb), [], "nothing flies as if an item were gone");
    assert.ok(all.length > 20, `${all.length} crumbs`);
    assert.ok(Math.max(...gaps, begun + 26000 - all.at(-1).at) < 1600, `a gap of ${Math.max(...gaps)} ms`);
    assert.ok(new Set(gaps.map((ms) => Math.round(ms / 50))).size > 4, "they do not keep time like a machine");
    for (const p of all) assert.ok(Math.abs(p.x - from.x) <= 60 && Math.abs(p.y - from.y) < 1 && p.colour === "var(--k-build)", `not from where the item is: ${JSON.stringify(p)}`);
    // Once it is gone, that is still another sight, and it has the air to itself.
    server.step();
    await ask(page);
    const piece = (await flown(page)).find((p) => !p.crumb);
    assert.ok(piece.side > 2 * Math.max(...all.map((p) => p.side)), `${piece.side} px`);
    assert.notEqual(await told(page), before);
    await ask(page, 6);
    const next = (await flown(page)).filter((p) => p.at > piece.at);
    assert.ok(next.length && next.every((p) => p.crumb && p.at >= piece.at + 850), "crumbs of the next one come after it");
  } finally { await done(); }
});

test("even the largest crumb is smaller than the piece of the smallest item", async () => {
  const items = fixture();
  items[0].size.bytes = 1e6;
  const { page, server, done } = await cleaning({ items });
  try {
    await page.evaluate(() => { Math.random = () => 0.999; window.flown = []; });
    await ask(page, 8);
    server.step();
    await ask(page, 8); // the piece of the first item, then crumbs of the second
    const all = await flown(page), pieces = all.filter((p) => !p.crumb), at = all.indexOf(pieces[0]);
    assert.equal(pieces.length, 1);
    assert.ok(at > 0 && at < all.length - 1, "crumbs before it and after it");
    assert.ok(Math.max(...all.filter((p) => p.crumb).map((p) => p.side)) < pieces[0].side, JSON.stringify(all.map((p) => [p.crumb, p.side])));
  } finally { await done(); }
});

test("crumbs stop the moment the run ends, however it does, and leave nothing behind", async () => {
  const ends = {
    done: (server) => { while (server.state.run.status === "running") server.step(); },
    failed: (server) => { Object.assign(server.state.run, { status: "error", error: "清理中途停止: input/output error" }); server.state.rev++; },
    cancelled: (server) => { server.state.run = null; server.state.rev++; },
  };
  for (const [how, end] of Object.entries(ends)) {
    const { page, server, done } = await cleaning();
    try {
      server.step();
      await some(page);
      end(server);
      await page.clock.runFor(350);
      await page.waitForFunction(() => window.atEnd !== null);
      assert.equal(await page.evaluate(() => window.atEnd), 0, `${how}: some were still in the air`);
      const { length } = await flown(page);
      await page.clock.runFor(8000);
      assert.equal((await flown(page)).length, length, `${how}: more came afterwards`);
      await page.waitForFunction(() => !document.querySelector(".pour").childElementCount);
    } finally { await done(); }
  }
});

test("items that go one after the other leave no room for crumbs", async () => {
  const { page, server, done } = await cleaning();
  try {
    server.step();
    await ask(page);
    await page.evaluate(() => { window.flown = []; });
    for (let n = 0; n < 7; n++) { server.step(); await ask(page); }
    await ask(page, 8); // all are gone, and the backend is only tidying up
    assert.deepEqual((await flown(page)).map((p) => p.crumb), Array(7).fill(false));
  } finally { await done(); }
});

test("crumbs come from the item whose turn it is, also when two have changed places", async () => {
  const { page, server, done } = await cleaning({}, {}, (page) => page.locator(".group-head", { hasText: "storefront" }).click());
  const from = async (id) => {
    await ask(page, 2);
    await landed(page);
    await page.evaluate(() => { window.flown = []; });
    await ask(page, 8);
    const row = await middle(page, `.item[data-row="${id}"]`), all = await flown(page);
    assert.ok(all.length > 1);
    for (const p of all) assert.ok(p.crumb && Math.abs(p.x - row.x) <= 60 && Math.abs(p.y - row.y) < 1, `${id}: ${JSON.stringify([p, row])}`);
  };
  try {
    await from("id-1");
    server.step();
    await from("id-2");
    // The backend took the third before the second.
    const { run } = server.state;
    run.recent.push({ ...run.recent[0], seq: 2, id: "id-3" });
    run.done = 2;
    server.state.rev++;
    await from("id-2");
  } finally { await done(); }
});

test("with more of the same row to come, crumbs come from that row, whatever was first on the page", async () => {
  const root = "/private/tmp/probe", items = folder(root, "claudecode", 3, [["go", 900e6, "gocache", 2], ["npm-content", 400e6, "npm/_cacache", 3]]);
  const unfolded = async (page) => { await unfold(page, page.locator('.card[data-row="temp"] .group-head').first()); await unfold(page, page.locator('.card[data-row="temp"] .items .group-head').first()); };
  // The backend starts with two of the three in the second row.
  const { page, server, done } = await cleaning({ items: [], late: { items, inventory: [] }, turns: ([a, b, c, d, e]) => [c, d, a, b, e] }, {}, unfolded);
  try {
    for (const [steps, id] of [[2, items[1].id], [1, items[0].id], [1, items[1].id]]) {
      for (let n = 0; n < steps; n++) server.step();
      await ask(page, 2);
      await landed(page);
      await page.evaluate(() => { window.flown = []; });
      await ask(page, 8);
      const row = await middle(page, `.item[data-row="${id}"]`), all = await flown(page);
      assert.ok(all.length > 1);
      for (const p of all) assert.ok(p.crumb && Math.abs(p.x - row.x) <= 60 && Math.abs(p.y - row.y) < 1, `${id}: ${JSON.stringify([p, row])}`);
    }
  } finally { await done(); }
});

test("a page opened while a run is on does not guess which item it is at", async () => {
  const { page, server, done } = await cleaning();
  try {
    server.step();
    await page.reload();
    await page.locator(".summary.working").waitFor();
    await watch(page);
    await ask(page, 8);
    const all = await flown(page), { x, wide } = await middle(page, ".summary .face");
    assert.ok(all.some((p) => p.crumb));
    for (const p of all.filter((p) => p.crumb)) assert.ok(p.colour === "var(--ink-3)" && Math.abs(p.x - (x - wide / 2 - 260)) <= 60 && Math.abs(p.y - 720) < 0.01, JSON.stringify(p));
  } finally { await done(); }
});

test("nothing flies while the window is hidden, on another page, or without an answer", async () => {
  const { page, server, done } = await cleaning();
  const quiet = async (why, pass) => {
    assert.equal(await crumbs(page), 0, `${why}: some were still in the air`);
    const { length } = await flown(page);
    await pass();
    assert.equal((await flown(page)).length, length, why);
  };
  // How many were in the air right before, and right after, with no time in between.
  const hide = (away) => page.evaluate((away) => {
    const count = () => document.querySelectorAll(".crumb").length, before = count();
    Object.defineProperty(document, "hidden", { configurable: true, value: away });
    document.dispatchEvent(new Event("visibilitychange"));
    return [before, count()];
  }, away);
  try {
    server.step();
    let before = 0, after;
    while (!before) { // on a slow machine it may have landed by then
      await hide(false);
      await some(page);
      [before, after] = await hide(true);
    }
    assert.equal(after, 0, "they are gone at once, and not with the next answer");
    await quiet("hidden", () => ask(page, 10));
    await hide(false);
    await some(page);
    await page.evaluate(() => { window.layer = document.querySelector(".pour"); location.hash = "history"; });
    await page.locator("#view:not(.clean)").waitFor();
    assert.equal(await page.evaluate(() => window.layer.querySelectorAll(".crumb").length), 0);
    await quiet("another page", () => ask(page, 10));
    await page.evaluate(() => { location.hash = "clean"; });
    await some(page);
    // Whoever cannot ask does not know whether it is still at it.
    await cut(page);
    await page.waitForFunction(() => !document.querySelector(".crumb"));
    await quiet("no answer", () => page.clock.runFor(9000));
    await mend(page);
    await some(page);
  } finally { await done(); }
});

test("coming back to the page without an answer sends none out, and the next answer does", async () => {
  const { page, server, done } = await cleaning();
  const go = async (name, view) => {
    await page.evaluate((name) => { location.hash = name; }, name);
    await page.locator(view).waitFor();
    await page.clock.runFor(1000); // longer than they wait after they were taken back
  };
  try {
    server.step();
    await some(page);
    await cut(page);
    const { length } = await flown(page);
    for (let n = 0; n < 3; n++) {
      await go("history", "#view:not(.clean)");
      await go("clean", "#view.clean");
      assert.equal((await flown(page)).length, length, "what it shows is from before, and nobody knows whether it is still at it");
    }
    await page.getByText("连不上 AJK").waitFor();
    await mend(page);
    await some(page);
  } finally { await done(); }
});

test("with reduced motion nothing flies, and the mark fades in and out for as long as it takes", async () => {
  const { page, server, done } = await cleaning({}, { reducedMotion: "reduce" });
  try {
    server.step();
    await ask(page, 2);
    const before = await told(page);
    await ask(page, 30);
    assert.equal(await told(page), before);
    assert.deepEqual(await flown(page), []);
    assert.deepEqual(await breath(page), [["running", "opacity"]], "it goes on, and nothing changes its place");
    for (const now of [(v) => v < 0.5, (v) => v > 0.9]) await page.waitForFunction(`(${now})(Number(getComputedStyle(document.querySelector(".summary .face .mark")).opacity))`);
    while (server.state.run.status === "running") server.step();
    await page.clock.runFor(350);
    await page.getByText("清理了 8 项").waitFor();
    assert.deepEqual(await breath(page), []);
  } finally { await done(); }
  const usual = await cleaning();
  try { assert.deepEqual(await breath(usual.page), [], "only then"); } finally { await usual.done(); }
});

test("with reduced motion the mark stops fading without an answer, and goes on only if the run does", async () => {
  const { page, server, done } = await cleaning({}, { reducedMotion: "reduce" });
  const on = [["running", "opacity"]], shade = () => page.evaluate(() => getComputedStyle(document.querySelector(".summary .face .mark")).opacity);
  try {
    server.step();
    await ask(page, 2);
    assert.deepEqual(await breath(page), on);
    await cut(page);
    assert.deepEqual(await breath(page), [], "nobody knows whether it is still at it");
    await page.clock.runFor(9000);
    assert.deepEqual(await breath(page), []);
    assert.equal(await shade(), "1", "it is not left half faded");
    await mend(page);
    assert.deepEqual(await breath(page), on, "it is still at it");
    await cut(page);
    while (server.state.run.status === "running") server.step();
    await mend(page);
    await page.getByText("清理了 8 项").waitFor();
    assert.deepEqual(await breath(page), []);
  } finally { await done(); }
});
