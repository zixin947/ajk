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
  assert.deepEqual(reason('虚拟环境含额外内容 "notes"'), ["The virtual environment holds something it was not made with: notes"]);
  assert.deepEqual(reason("不在 Git 仓库里，可能有你自己放的文件"), ["Not in a Git repository, so it may hold files of your own"]);
  for (const why of ["没有被 Git 忽略，可能有你自己放的文件", "含打包资源", "没有编译清单，无法核对文件", "虚拟环境内容未知", "含用户脚本", "含源码文件", "含录像或登录状态", "产物依据已变化"]) assert.doesNotMatch(reason(why).join(), /[一-鿿]/);
  for (const why of ["不在 Git 仓库里，删前请确认能重新编译，也没有别的项目引用它", "删除后需要按原来的参数重新运行 cmake", "部分字节码找不到源文件"]) assert.doesNotMatch(reason(why).join(), /[一-鿿]/);
  assert.deepEqual(reason("以后新增的原因"), ["以后新增的原因"]);
  const checks = ["恢复依据已变化或不可读，请重新扫描并重新确认", "操作未确认完成，请核对原路径和目标位置", "无法核对恢复依据：清单或锁文件与扫描结果不一致", "无法核对恢复依据：目录不可读或范围异常", "暂存目录清理不完整: unlinkat .dist.ajk-deleting-A/x: no such file or directory", '改回失败，工作树位于 "/a/.ajk-probe-A": rename: permission denied'];
  const named = [["无法核对恢复依据：无法读取 package.json", "package.json"], ["无法核对恢复依据：requirements dev.txt 超过 64 MiB", "requirements dev.txt"], ["无法核对恢复依据：pnpm-lock.yaml 不可读或读取期间发生变化", "pnpm-lock.yaml"], ["无法核对恢复依据：pyvenv.cfg 不可读或已变化", "pyvenv.cfg"]];
  for (const lang of ["en", "zh"]) {
    setLang(lang);
    for (const why of [...checks, ...named.map(([why]) => why)]) {
      const [said] = reason(why);
      assert.doesNotMatch(said, lang === "en" ? /[一-鿿]/ : /恢复依据|暂存|范围异常|unlinkat|rename|已经不在了/, why);
      assert.notEqual(said, why);
    }
    for (const [why, file] of named) assert.ok(reason(why)[0].startsWith(file + " "), why);
    assert.equal(new Set([...checks, ...named.map(([why]) => why)].map((why) => reason(why)[0])).size, 10, "each says something of its own");
  }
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

test("the mark goes by the backend's number, and is at ease without one", () => {
  assert.deepEqual([0, 0.1, 0.4, 0.95, 1].map((n) => model.mood(model.strain(n))), ["fine", "fine", "tight", "full", "full"]);
  assert.deepEqual([undefined, null, NaN, -3, 7].map(model.strain), [0, 0, 0, 0, 1]);
});

test("a chart is marked at round amounts, never more than five", () => {
  assert.deepEqual(model.ticks(27.8e9), [0, 10e9, 20e9]);
  assert.deepEqual(model.ticks(43.6e9), [0, 20e9, 40e9]);
  assert.deepEqual(model.ticks(99e9), [0, 50e9]);
  assert.deepEqual(model.ticks(0), [0]);
  for (let high = 1; high < 1e13; high *= 1.07) {
    const marks = model.ticks(high);
    assert.ok(marks.length >= 2 && marks.length <= 5 && marks.at(-1) <= high * (1 + 1e-9), String(high));
  }
});

test("of several drives the shortest of room are named, in the order of their letters", () => {
  const drive = (name, free, strain) => ({ name, free, strain });
  const all = [drive("C:", 300e9, 0), drive("D:", 12e9, 0.97), drive("E:", 200e9, 0), drive("F:", 60e9, 0.4), drive("J:", 4e9, 1)];
  assert.deepEqual(model.tightest(all).map((d) => d.name), ["D:", "F:", "J:"]);
  assert.deepEqual(model.tightest(all.slice(0, 3), 2).map((d) => d.name), ["D:", "E:"], "with room enough on both, the one with less");
  assert.equal(all[0].name, "C:", "the list itself stays as it was");
});

test("a clean-up speaks of the drives it made a difference on", () => {
  const before = [{ name: "C:", free: 4e9 }, { name: "D:", free: 9e9 }, { name: "J:", free: 63e9 }];
  assert.deepEqual(model.eased(before, [{ name: "C:", free: 4.01e9 }, { name: "J:", free: 70e9 }]), [{ name: "J:", a: 63e9, b: 70e9 }]);
  assert.deepEqual(model.eased([], [{ name: "C:", free: 1 }]), []);
});
