import test from "node:test";
import assert from "node:assert/strict";
import * as model from "../assets/js/model.js";
import { dictionaries, reason, setLang, t, toolName, toolNote } from "../assets/js/i18n.js";
import { fixture } from "./mock.mjs";

globalThis.document ??= { documentElement: {} };
const items = fixture();
const idx = model.index(items);
const find = (part) => items.find((i) => i.path.endsWith(part));
const tree = items.find((i) => i.kind === "worktree" && !i.protected);
const nested = items.find((i) => i.path === tree.path + "/node_modules");

test("a byte inside a worktree is counted once", () => {
  assert.equal(idx.parent.get(nested.id), tree.id);
  assert.equal(idx.own.get(tree.id) + idx.own.get(nested.id), tree.size.bytes);
  const both = model.totals(items, new Set([tree.id, nested.id]), idx);
  const alone = model.totals(items, new Set([tree.id]), idx);
  assert.equal(both.chosen, tree.size.bytes);
  assert.equal(alone.chosen, tree.size.bytes);
  assert.equal(both.count, 1);
});

test("a folder that only shares a prefix is not inside", () => {
  assert.equal(model.within("/a/b", "/a/bc"), false);
  assert.equal(model.within("/a/b", "/a/b"), false);
  assert.equal(model.within("/a/b", "/a/b/c"), true);
  assert.equal(model.within("C:\\a\\b", "C:\\a\\b\\c"), true);
});

test("protected and report-only items can never be chosen", () => {
  const all = new Map(items.map((i) => [i.id, true]));
  const chosen = model.selection(items, all);
  for (const item of items) if (item.protected || item.kind === "agent-file") assert.equal(chosen.has(item.id), false, item.path);
});

test("worktrees are off until picked, and a hand-made choice wins over the default", () => {
  const start = model.selection(items, new Map());
  assert.equal(start.has(tree.id), false);
  assert.equal(start.has(find("target").id), true);
  assert.equal(model.selection(items, new Map([[find("target").id, false]])).has(find("target").id), false);
});

test("sessions are summed by agent, never chosen, and never part of a total", () => {
  assert.deepEqual(model.records(items).map((r) => [r.agent, r.files, r.bytes]), [["claudecode", 2, 216e6], ["codex", 3, 6e6]]);
  const everything = model.selection(items, new Map(items.map((i) => [i.id, true])));
  assert.equal(items.some((i) => model.kindOf(i) === "session" && everything.has(i.id)), false);
  assert.equal(model.totals(items, everything, idx).byKind.has("session"), false);
});

test("search looks at project, path, agent and branch, all words together", () => {
  assert.equal(model.matches(tree, "storefront rounding"), true);
  assert.equal(model.matches(tree, "storefront ledger"), false);
});

test("both languages say the same things", () => {
  assert.deepEqual(Object.keys(dictionaries.en).sort(), Object.keys(dictionaries.zh).sort());
  for (const key of Object.keys(dictionaries.zh)) {
    const holes = (s) => [...s.matchAll(/\{(\w+)\}/g)].map((m) => m[1]).sort();
    assert.deepEqual(holes(dictionaries.en[key]), holes(dictionaries.zh[key]), key);
  }
  setLang("en");
  assert.equal(t("list.items", { n: 1 }), "1 item");
  assert.deepEqual(reason('正被占用；忽略的非产物 ".env"'), ["In use by a running program", "Has ignored files that may be your only copy: .env"]);
  assert.deepEqual(reason('含非编译生成的文件 "Debug/orders.db"'), ["Holds a file no build made: Debug/orders.db"]);
  assert.deepEqual(reason("不在 Git 仓库里，可能有你自己放的文件"), ["Not in a Git repository, so it may hold files of your own"]);
  for (const why of ["没有被 Git 忽略，可能有你自己放的文件", "含打包资源", "没有编译清单，无法核对文件", "含用户脚本", "含源码文件", "含录像或登录状态", "产物依据已变化"]) assert.doesNotMatch(reason(why).join(), /[一-鿿]/);
  for (const why of ["不在 Git 仓库里，删前请确认能重新编译，也没有别的项目引用它", "删除后需要按原来的参数重新运行 cmake", "部分字节码找不到源文件"]) assert.doesNotMatch(reason(why).join(), /[一-鿿]/);
  assert.deepEqual(reason("以后新增的原因"), ["以后新增的原因"]);
  setLang("zh");
  assert.equal(toolName("pnpm-v10"), "pnpm 存储 v10");
  assert.equal(toolName("some-new-tool"), "some-new-tool");
  assert.match(toolNote("pnpm-v10"), /没有项目在用/);
  assert.equal(toolNote("npm"), "");
});

test("private size includes zero and falls back to content size", () => {
  const rows = [0, 7, undefined].map((freeable, id) => ({ id, kind: "build", size: { bytes: 12, freeable } }));
  assert.equal(model.totals(rows, new Set([0, 1, 2]), model.index(rows)).chosen, 19);
});

test("a disk is only short of room when little is left both in share and in amount", () => {
  const feel = (free, total) => model.mood(model.strain({ free: free * 1e9, total: total * 1e9 }));
  assert.equal(feel(212, 494), "fine");
  assert.equal(feel(300, 4000), "fine", "a small share of a large disk is still a lot");
  assert.equal(feel(40, 128), "fine", "a third of a small disk is enough");
  assert.equal(feel(60, 494), "tight");
  assert.equal(feel(12, 494), "full");
  assert.equal(feel(0, 494), "full");
  for (const unknown of [null, undefined, {}, { free: 0, total: 0 }, { free: -1, total: 494e9 }]) assert.equal(model.strain(unknown), 0);
  assert.equal(model.strain({ free: 74e9, total: 494e9 }, 8e9), 1, "how it was before a clean-up");
});
