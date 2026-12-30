import test from "node:test";
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import * as model from "../assets/js/model.js";
import { blobNote, blobWhy, cacheNote, dictionaries, fullName, itemName, reason, setLang, spot, storeName, storeNote, t, toolName, toolNote } from "../assets/js/i18n.js";
import { AWKWARD, caches, deepResult, fixture, spares, stored, strays } from "./mock.mjs";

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

test("what agents keep is summed once, though sessions and logs are also listed one by one", () => {
  const all = [...items, ...stored()], byAgent = Object.fromEntries(model.stores(all).map((a) => [a.agent, a]));
  assert.deepEqual(model.stores(all).map((a) => [a.agent, a.bytes, a.status]), [["claudecode", 15.46e9, "partial"], ["codex", 4.37e9, "complete"], ["cursor", 1.805e9, "complete"], ["t3", 90e6, "complete"], ["gemini", 46e6, "complete"], ["opencode", 0, "unknown"]]);
  assert.deepEqual(byAgent.claudecode.kinds.map((k) => k.kind), ["vm", "session", "snapshot", "log"], "the largest first");
  // In none of the sums, so they still have a line of their own.
  assert.deepEqual(byAgent.cursor.rows.map((r) => [r.kind, r.files, r.bytes]), [["database", undefined, 1.8e9], ["session", 2, 5e6]]);
  assert.equal(byAgent.cursor.rows[1].item.path.endsWith("2d/meta.json"), true, "the larger one is the one to look at");
  // A search leaves the sum out. Its files do not come back on their own then.
  assert.deepEqual(model.stores(all, all.filter((i) => model.matches(i, "rollout"))), []);
  // A place that only shares the start of its name holds nothing of the other.
  const [sum] = stored(), near = { ...items.find((i) => i.kind === "agent-session"), agent: "pi", path: sum.path + "-old/1.jsonl" };
  assert.equal(model.stores([sum, near]).length, 2);
});

test("nothing agents keep can be chosen, or is part of a total", () => {
  const all = [...items, ...stored()], stray = { ...stored()[0], id: "stray", protected: "", deleteMode: "permanent", defaultSelected: true }, everything = [...all, stray];
  const chosen = model.selection(everything, new Map(everything.map((i) => [i.id, true])));
  assert.equal(everything.some((i) => i.kind === "agent-storage" && chosen.has(i.id)), false, "not even when it is sent without a word of protection");
  assert.deepEqual(model.totals(everything, chosen, model.index(everything)), model.totals(items, chosen, idx));
});

test("temporary files can only be picked by hand, and only once they are ready", () => {
  const blob = { id: "b", kind: "agent-cache", agent: "cursor", storageKind: "blob", blobState: "ready", path: "/Users/demo/Library/Application Support/Cursor/blob_storage", project: { root: "/Users/demo", name: "" }, size: { status: "complete", bytes: 5 }, deleteMode: "permanent", defaultSelected: true };
  assert.equal(model.selectable(blob), true);
  assert.equal(model.selection([blob], new Map()).size, 0, "whatever the backend would have ticked");
  assert.deepEqual([...model.selection([blob], new Map([["b", true]]))], ["b"]);
  for (const blobState of ["running", "busy", "unknown", "invalid", "protected", "unverified", "later", undefined]) assert.equal(model.selection([{ ...blob, blobState }], new Map([["b", true]])).size, 0, blobState);
  assert.equal(model.selectable({ ...blob, protected: "Cursor 正在运行" }), false);
  assert.equal(model.selectable({ ...blob, deleteMode: "report-only" }), false);
  // Any other cache of a desktop app is as it was.
  const { blobState, storageKind, ...cache } = blob;
  assert.deepEqual([...model.selection([cache], new Map())], ["b"]);
});

test("a sum of what was only half measured says so", () => {
  const part = (bytes, status) => ({ bytes, status });
  assert.equal(model.measured([part(1, "complete"), part(0, "complete")]), "complete");
  assert.equal(model.measured([part(1, "complete"), part(0, "unknown")]), "partial");
  assert.equal(model.measured([part(0, "complete"), part(0, "unknown")]), "unknown", "nothing known is not nothing there");
});

test("uv and Homebrew have a size, but nothing is promised for them", () => {
  const all = [...items, ...caches()], [npx, uv, brew] = caches(), index = model.index(all);
  const chosen = model.selection(all, new Map([npx, uv, brew].map((i) => [i.id, true]))), sums = model.totals(all, chosen, index), before = model.totals(items, model.selection(items, new Map()), idx);
  assert.deepEqual([chosen.has(npx.id), chosen.has(uv.id), chosen.has(brew.id)], [true, true, false]);
  assert.equal(sums.chosen - before.chosen, npx.size.bytes);
  assert.equal(sums.all - before.all, npx.size.bytes);
  assert.equal(sums.count - before.count, 2);
  assert.deepEqual([sums.unknown, before.unknown], [["uv"], []]);
  assert.deepEqual([npx, uv, brew].map((i) => model.takes(i)), [420e6, 3.2e9, 1.1e9]);
  assert.deepEqual([npx, uv, brew].map(model.later), [false, true, false]);
  assert.equal(model.selection(all, new Map()).has(uv.id), false, "never picked for the user");
  const [group] = model.sortGroups(model.groupBy(caches(), "project"), "size", model.index(caches()));
  assert.equal(group.bytes, 4.72e9);
  assert.deepEqual(group.items.map((i) => i.tool), ["uv", "brew", "npx"]);
  // Elsewhere a 0 is what it says: everything in it is shared with others.
  assert.equal(model.takes({ kind: "tool-cache", tool: "pnpm-v10", size: { bytes: 5, freeable: 0 } }), 0);
});

test("why a cache was left alone is said plainly, in both languages", () => {
  const whys = ["uv 正在运行或占用状态未知", "npx 副本正在使用或占用状态未知", "不支持 npx 清理命令", "npm 不可用或不支持清理 npx 副本", "找不到所属工具", "incomplete measurement"];
  for (const lang of ["zh", "en"]) {
    setLang(lang);
    for (const why of whys) {
      assert.notEqual(reason(why)[0], why);
      assert.doesNotMatch(reason(why)[0], lang === "en" ? /[一-鿿]/ : /占用状态未知|incomplete/);
    }
    for (const id of ["npx", "npx-t3", "npx-t3-codex", "uv", "brew"]) { assert.notEqual(toolName(id), id === "uv" ? "" : id); assert.ok(toolNote(id).length > 10, id); }
  }
  setLang("zh");
  assert.equal(toolNote("npx-t3"), toolNote("npx"));
  assert.equal(toolName("npx-t3"), "npx 副本（T3 自带）");
});

test("why something of an agent's own was left alone is said plainly, and whole", () => {
  const whys = ["Claude 正在运行", "OpenCode 正在运行", "Cursor 运行状态未知", "旧版本正在使用", "旧版本占用状态未知", "Codex 发行包正在使用或占用未知", "Codex 正在更新或安装锁不可用", "无法核对 Codex 安装锁", "程序版本、入口或缓存目录已变化", "Agent 已停用", "原位置已重新生成", "暂存项被占用或占用未知", "暂存期间程序版本或缓存位置变化", "含可能的用户数据", "未知发行包内容", "网页缓存含不认识的文件、目录或链接", "Codex 发行目录含不认识的文件、目录或链接", "Codex 发行目录含安装后新增或改动的文件", "无法核实 Cursor 旧版目录是否改动", "无法恢复原名：rename /a /b: file exists", "锁状态已变化", "工作树锁已变化", "工作区正在使用或占用状态未知", "恢复工作树锁失败：exit status 128"];
  for (const lang of ["zh", "en"]) {
    setLang(lang);
    for (const why of whys) {
      const [said, ...more] = reason(why);
      assert.deepEqual(more, []);
      assert.notEqual(said, why);
      assert.doesNotMatch(said, lang === "en" ? /[一-鿿]/ : /占用未知|状态未知|暂存|rename|exit status/, why);
    }
    assert.match(reason("Codex 正在运行")[0], /Codex/, "it says which one to quit");
  }
  setLang("zh");
});

test("why a cache AJK deletes by itself was left alone is said plainly, and whole", () => {
  const whys = ["Cargo 正在运行", "Xcode 正在运行", "Xcode 运行状态未知", "仅显示占用", "仅报告项不可删除", "无法核实 Xcode 工作区路径", "最近七天仍有使用或时间未知", "Xcode 构建数据最近七天有变化", "缓存目录跨设备", "Cargo 缓存外层含未知文件或目录", "Cargo 包目录外有额外文件", "Cargo 下载缓存含非 crate 文件", "无法核实 Cargo Git 检出标记", "无法核实 Cargo 包解包标记或清单", "无法确认 Swift 包目录", "包目录不是本地真实目录", "包目录含符号链接", "包目录跨设备或含非普通文件", "包目录跨设备", "包目录含非普通文件", "包内容核对超时，无法确认安全", "无法核实包的 Git 检出状态", "Swift 检出目录含额外内容", "包检出有未提交改动或额外文件", "检出含本地提交或缺少远端跟踪依据", "嵌套 Git 仓库", "同步盘", "不是普通目录", "无法核实 Xcode 项目目录", "Xcode 项目目录含不认识的文件或目录", "lstat /Users/sam/.cargo/registry/src: permission denied", "open /Users/sam/.cargo/registry/src: operation not permitted", "context deadline exceeded"];
  for (const lang of ["zh", "en"]) {
    setLang(lang);
    for (const why of whys) {
      assert.notEqual(reason(why)[0], why);
      assert.doesNotMatch(reason(why)[0], lang === "en" ? /[一-鿿]/ : /状态未知|检出|跨设备|远端|嵌套|普通目录|普通文件|核对|denied|permitted|deadline/, why);
    }
    for (const id of ["cargo-registry-cache", "cargo-registry-src", "cargo-checkouts", "gradle", "playwright"]) { assert.notEqual(toolName(id), id); assert.ok(toolNote(id).length > 10, id); }
    assert.notEqual(toolName("xcode-derived"), "xcode-derived");
  }
  setLang("zh");
});

test("a package whose source is not what was downloaded is named, and each reason has words of its own", () => {
  const whys = ["源码与下载包不一致", "缺少可核实的下载包", "下载包损坏、格式异常或超过核对上限", "核对超时或被取消"];
  for (const lang of ["zh", "en"]) for (const name of ["serde_json-1.0.145", "wasi-0.11.1+wasi-snapshot-preview1", `<img src=x onerror="hacked=1">$&-1.0.0`]) {
    setLang(lang);
    const said = whys.map((why) => reason(`Cargo 包 ${name}：${why}`));
    assert.deepEqual(said.map((s) => s.length), [1, 1, 1, 1]);
    assert.equal(new Set(said.flat()).size, whys.length);
    for (const [line] of said) {
      assert.ok(line.includes(name), line);
      assert.doesNotMatch(line.replace(name, ""), lang === "en" ? /[一-鿿]/ : /核对|核实|不一致|异常|上限/);
    }
    for (const [line] of said.slice(0, 3)) assert.match(line, lang === "en" ? /you changed|You may have changed/ : /你(可能)?改过|被你改过/, line);
    assert.match(said[1][0], lang === "en" ? /Do not clear “Cargo downloads” first/ : /先别清“Cargo 下载缓存”/);
  }
  setLang("zh");
});

test("an old version that is only shown counts as found, never as something to clean", () => {
  const old = spares().filter((i) => i.agent === "cursor"), sums = model.totals(old, new Set(old.map((i) => i.id)), model.index(old));
  assert.equal(old.length, 1);
  assert.equal(old.some(model.selectable), false);
  assert.equal(model.selection(old, new Map(old.map((i) => [i.id, true]))).size, 0, "not even when it is asked for");
  assert.deepEqual([sums.all, sums.byKind.get("agent").all], [158e6, 158e6], "the same as while it was scanning");
});

test("what the backend says about a place is put plainly, in both languages", () => {
  for (const lang of ["zh", "en"]) {
    setLang(lang);
    for (const { storageKind, notice } of stored().filter((i) => i.storageKind)) {
      const said = storeNote(storageKind, notice);
      if (lang === "en") assert.doesNotMatch(said, /[一-鿿]/, notice);
      assert.doesNotMatch(said, /预写日志|调试日志|磁盘块/, notice);
    }
    assert.match(storeNote("session", stored()[0].notice), /cleanupPeriodDays/);
  }
  assert.equal(storeNote("other", "以后新增的说明"), "Other data it keeps for itself", "words it cannot translate are left out");
  setLang("zh");
  assert.equal(storeNote("other", "以后新增的说明"), "以后新增的说明");
  assert.equal(storeNote("vm"), t("store.note.vm"));
});

test("every place says what it is and why it stays, each kind that is not known too", () => {
  const known = [["codex", "other", ".codex/rollout-images"], ["opencode", "other", ".local/share/opencode/tool-output"], ["gemini", "other", ".gemini/tmp"], ["codex", "database", ".codex/state_5.sqlite"], ["codex", "database", ".codex/state_5.sqlite-wal"], ["cursor", "database", "Library/Application Support/Cursor/User/globalStorage/state.vscdb"]];
  const said = { zh: new Set(), en: new Set() };
  for (const lang of ["zh", "en"]) {
    setLang(lang);
    for (const [agent, kind, path] of known) {
      const [name, why] = spot({ kind, path: `/Users/demo/${path}` }, agent), plain = spot({ kind, path: "/Users/demo/somewhere" }, agent);
      assert.notEqual(name, plain[0], path);
      said[lang].add(name);
      if (lang === "en") assert.doesNotMatch(name + why, /[一-鿿]/); else assert.match(why, /AJK 不删$/);
    }
    for (const kind of ["session", "log", "snapshot", "vm", "database", "other", "later"]) {
      const [name, why] = spot({ kind, path: "/Users/demo/somewhere" }, "newcomer");
      assert.doesNotMatch(name + why, /^(store|keep)\.|undefined/);
      assert.ok(name && why, kind);
    }
  }
  assert.deepEqual([said.zh.size, said.en.size], [known.length, known.length]);
  setLang("zh");
  assert.deepEqual([storeName("blob"), storeName("later")], ["临时文件", storeName("other")]);
});

test("temporary files are named, and each state of theirs has a reason of its own", () => {
  const blob = { kind: "agent-cache", agent: "cursor", storageKind: "blob", path: "/Users/demo/Library/Application Support/Cursor/blob_storage", notice: "重开 Cursor 通常也会清掉上次留下的临时文件。", protected: "", project: {} };
  for (const lang of ["zh", "en"]) {
    setLang(lang);
    const states = ["ready", "running", "busy", "unknown", "invalid", "protected", "unverified"], all = states.map((blobState) => blobWhy({ ...blob, blobState }));
    assert.equal(new Set(all).size, states.length);
    for (const why of [...all, blobNote(blob), itemName(blob)]) assert.doesNotMatch(why, lang === "en" ? /[一-鿿]|\{/ : /\{|^blob\./);
    assert.equal(blobWhy({ ...blob, blobState: "later" }), blobWhy({ ...blob, blobState: "unknown" }));
    assert.notEqual(blobNote(blob), blobNote({ ...blob, notice: "" }), "it only promises what the backend does");
    assert.equal(cacheNote(blob), blobNote(blob));
    assert.match(fullName(blob), /^Cursor · .+blob_storage/);
  }
  setLang("zh");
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

test("a path in a command reaches the program as it is, whatever is in it", { skip: process.platform === "win32" }, () => {
  const run = (shell, path) => execFileSync(shell, ["-c", `printf %s ${model.quoted(path)}`], { encoding: "utf8" });
  const plain = ["/a/b", AWKWARD, "/a/it's", "/a/'", "/a/ $(touch x) ; rm -rf ~ | cat > y", "/a/-n *?[x]{1,2} !! ~", "/a/\\n\\", "/a/中文 名字", "/a/<b>"];
  for (const path of plain) {
    assert.match(model.quoted(path), /^'/);
    for (const shell of ["/bin/sh", "bash"]) assert.equal(run(shell, path), path);
  }
  // A line break would run what is before it as soon as it is pasted.
  for (const path of ["/a/b\nrm -rf c'd\\e", "/a/\x1b[2Jb", "/a/\tb\x7f1", "/a/\u0085f"]) {
    assert.doesNotMatch(model.quoted(path), /[\x00-\x1f\x7f-\x9f]/);
    assert.equal(run("bash", path), path);
  }
});

test("a command is only offered where it is known to be safe", () => {
  const [orphan, entry, busy, idle, odd] = strays();
  assert.deepEqual([orphan, entry, busy, idle, odd].map(model.stray), ["missing-main", "registration-only", "locked", "locked", "locked"]);
  assert.deepEqual([orphan, busy, odd].map(model.remedy), [null, null, null]);
  assert.deepEqual(model.remedy(entry), { dir: "/Users/sam/code/ledger-engine", command: "git worktree prune" });
  assert.deepEqual(model.remedy(idle), { dir: "/Users/sam/code/storefront", command: `git worktree unlock ${model.quoted(AWKWARD)}` });
  assert.equal(model.remedy({ ...idle, programState: undefined }), null, "an older backend does not say");
  assert.equal(model.remedy({ ...idle, project: { ...idle.project, root: "" } }), null, "nowhere to run it");
  assert.equal(model.stray({ ...idle, workspaceState: "something new" }), "");
  assert.equal(model.stray({ ...idle, workspaceState: undefined }), "");
  for (const item of strays()) assert.equal(model.selectable(item), false);
  const { all, chosen, count } = model.totals(strays(), new Set(strays().map((i) => i.id)), model.index(strays()));
  assert.deepEqual([all, chosen, count], [0, 0, 0]);
});

test("why a worktree is left alone is said in plain words of one language, whole", () => {
  const said = ["原位置找不到主仓库，工作区可能是唯一副本", "只剩 Git 登记，原位置找不到工作区目录", "主仓库不可访问", "只读工作区", "工作树已锁定", "工作树已锁定；存在未提交或未跟踪改动", "内部产物：Git 状态未知；内部产物：正被占用", '内部产物：忽略的非产物 "notes.txt"'];
  try {
    setLang("en");
    for (const text of said) assert.doesNotMatch(reason(text).join(" "), /[一-鿿，；]/, text);
    setLang("zh");
    for (const text of said) assert.doesNotMatch(reason(text).join(" "), /工作树|唯一副本|不可访问|只读|产物/, text);
    assert.deepEqual(reason(said.at(-1)), ["里面有东西不能清理：notes.txt 被 Git 忽略，可能是唯一的一份"]);
    assert.deepEqual(reason(said[1]), ["文件夹已经不在了，只剩 Git 里的一条登记"]);
  } finally { setLang("zh"); }
});

test("leftovers join their project, whatever the case of its path, or make one", () => {
  const item = (id, root, days, extra) => ({ id, kind: "build", path: root + "\\dist", project: { root, name: root.split("\\").pop() + "!", agents: ["codex"] }, size: { bytes: 100 }, lastActivity: new Date(Date.UTC(2026, 0, days)).toISOString(), ...extra });
  const all = [item("a", "J:\\One", 3), item("b", "J:\\Two", 1), item("c", "J:\\Held", 2, { protected: "密钥" })], by = model.index(all);
  const unit = (id, root, bytes, gone = "") => ({ id, root, path: root + "\\temp", bytes, gone });
  const units = [unit("1", "j:\\one", 50), unit("2", "J:\\one", 7, "path"), unit("3", "J:\\held", 900), unit("4", "D:\\new", 1)];
  const make = () => model.join(model.groupBy(all.filter(model.selectable), "project"), units, all);
  const size = model.sortGroups(make(), "size", by);
  assert.deepEqual(size.map((g) => [g.name, g.bytes, g.items.length, g.left?.length]), [["Held!", 900, 0, 1], ["One!", 150, 1, 2], ["Two!", 100, 1, undefined], ["new", 1, 0, 1]]);
  assert.deepEqual(size[0].agents, ["codex"]);
  assert.deepEqual(model.sortGroups(make(), "idle", by).map((g) => g.name), ["Two!", "Held!", "One!", "new"], "what nobody knows the age of comes last");
});


test("either side of a pair knows what goes with it", () => {
  const [, archive, , folder, file] = deepResult().units;
  assert.deepEqual([model.side(archive, "path").kind, model.side(archive, "keep").kind], ["archive", "dir"]);
  assert.deepEqual([model.side(folder, "keep").kind, model.side(folder, "keep").bytes], ["archive", 281e6]);
  assert.deepEqual([model.side(file, "path").mentioned, model.side(file, "keep").mentioned, model.side(file, "keep").kind], [0, 1, "file"]);
  assert.deepEqual(model.side({ path: "a", keep: "b", why: "earlier", mentions: null }, "keep").mentions, []);
  assert.deepEqual([model.inside("J:\\素材", "J:\\素材\\a\\b.mp4"), model.inside("J:\\", "J:\\a"), model.inside("J:\\素材", "J:\\素材库\\a")], ["a\\b.mp4", "a", "J:\\素材库\\a"]);
});

test("two choices can never take both copies of a thing", () => {
  const unit = (id, path, keep) => ({ id, path: "J:\\a\\" + path, keep: "J:\\a\\" + keep, gone: "" });
  const units = [unit("1", "x.mp4", "Copy\\x.mp4"), unit("2", "y.mp4", "copy\\X.MP4"), unit("3", "copy", "old"), { ...unit("4", "z.zip", "z"), keep: "J:\\a" }];
  const picks = new Map([["2", "path"]]);
  assert.equal(model.clash(units, picks, units[0], "keep").id, "2", "the other choice relies on it");
  assert.equal(model.clash(units, picks, units[0], "path"), undefined);
  assert.equal(model.clash(units, picks, units[2], "path").id, "2", "nor may the folder around it go");
  assert.equal(model.clash(units, picks, units[3], "path"), undefined, "a copy beside many others holds nothing else back");
  assert.equal(model.clash(units, new Map([["3", "path"]]), units[0], "path").id, "3");
  assert.equal(model.clash([units[0], { ...units[1], gone: "path" }], picks, units[0], "keep"), undefined, "what is over does not count");
});

test("only what the recycle bin has is counted as in it", () => {
  const units = deepResult().units.map((u, i) => ({ ...u, gone: ["path", "path", "", "keep"][i] || "", warning: i === 1 ? "系统没有放进回收站，已经直接删除" : "" }));
  const { count, bytes, lost } = model.binned(units);
  assert.deepEqual([count, bytes, lost.map((u) => u.id)], [2, 1.52e9 + 281e6, ["u2"]]);
});

test("what a deep check answers is said in the page's language", () => {
  const why = ["里面有太长的路径，回收站收不下", "回收站已停用", "这个盘的回收站已停用", "比这个盘的回收站容量大", "回收站快满了，再放会挤掉更早删除的内容，请先清空回收站", "这个位置没有回收站", "SHFileOperationW code=32 aborted=0"];
  const all = ["检查后有改动", "要留下的那份变了或不在了", "要留下的那份正被占用", "要留下的那份在可清理的目录里", ...why.map((w) => "没有移入回收站: " + w), "系统没有放进回收站，已经直接删除", "没有完全移入回收站",
    "清理中途停止: 系统找不到指定的文件。", "清理中途停止: 历史记录写不进去: 系统找不到指定的文件。", "不能检查这个文件夹: protected scan root", "不能检查这个文件夹: scan root must be a directory", "读不出这个文件夹: open J: The system cannot find the path specified.", "AJK 不能扫描这个文件夹", "Agent 数据目录", "白名单", "Git 跟踪文件", "Git 状态未知", "其他项目太多，只搜了一部分里的引用"];
  setLang("en");
  for (const text of all) assert.doesNotMatch(reason(text).join(), /[一-鿿]/, text);
  assert.deepEqual(reason("Git 没有给出答案，这个仓库里的文件都没有列出: J:\\素材\\app"), ["Git gave no answer, so nothing in this repository is listed: J:\\素材\\app"]);
  assert.deepEqual(reason("没有移入回收站: 回收站已停用"), ["Not moved to the recycle bin: The recycle bin is turned off"]);
  setLang("zh");
  for (const text of all) assert.doesNotMatch(reason(text).join().replace("AJK", "").replace("Agent", "").replace("Git", ""), /[a-z]{3}/i, text);
  assert.deepEqual(reason("没有移入回收站: SHFileOperationW code=32 aborted=0"), ["没有移入回收站：里面有文件正在使用，或者不允许删除"]);
});

test("a different ready batch does not inherit a tick even with the same size", () => {
 const a={id:"id",kind:"agent-cache",storageKind:"blob",blobState:"ready",blobBatch:"one",size:{bytes:7}};
 const m=new Map([[a.id,true]]);
 model.lapse(m,[a],[{...a}]); assert.equal(m.get(a.id),true);
 model.lapse(m,[a],[{...a,blobBatch:"two"}]);assert.equal(m.has(a.id),false);
});
