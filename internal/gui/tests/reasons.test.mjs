// The backend says in Chinese why something is left alone. Here its sources are
// read, so that a new reason without words on the page is noticed: add them to
// `plain` in i18n.js. What never gets to the page is listed below. What only
// Windows says is not looked at here: it is worked on by itself.
import test from "node:test";
import assert from "node:assert/strict";
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { blobWhy, dictionaries, reason, setLang, storeNote, t, undoWhy } from "../assets/js/i18n.js";
import { movedAlong, ownError } from "../assets/js/model.js";
import { sample } from "./usage.mjs";

globalThis.document ??= { documentElement: {} };
const root = fileURLToPath(new URL("../../../", import.meta.url)), han = /[\u4e00-\u9fff]/;
const sources = (dir) => readdirSync(join(root, dir), { recursive: true }).filter((f) => f.endsWith(".go") && !/_(test|windows)\.go$/.test(f)).map((f) => join(dir, f));

// A Go string, with the names it is put together with. A name becomes a value
// that it may have, and so does what fmt fills in.
const values = { label: "Cursor", name: "MERGE_HEAD", n: "yarn.lock", other: "notes.txt", rel: "notes.txt" };
const word = String.raw`"(?:[^"\\\n]|\\.)*"`, named = String.raw`[A-Za-z_][\w.]*`, plus = String.raw`\s?\+\s?`;
const texts = new RegExp(`(?:${named}${plus})*${word}(?:${plus}(?:${word}|${named}))*`, "g");
const spoken = (code) => code.match(new RegExp(`${word}|${named}`, "g")).map((part) => (part[0] !== '"' ? values[part] || "X" : part.slice(1, -1).replace(/\\(.)/g, "$1").replace(/%q/g, '"X"').replace(/%d/g, "3").replace(/%[a-z]/g, "X"))).join("");
function strings(files) {
  const all = [];
  for (const file of files) for (const [n, line] of readFileSync(join(root, file), "utf8").split("\n").entries()) {
    if (/^\s*\/\//.test(line)) continue;
    for (const [code] of line.matchAll(texts)) if (han.test(code)) all.push({ text: spoken(code), line, at: `${file}:${n + 1}` });
  }
  return all;
}

// These are only said together with another one.
const crate = ["源码与下载包不一致", "缺少可核实的下载包", "下载包损坏、格式异常或超过核对上限", "核对超时或被取消"];
const whole = new Map([...crate.map((why) => [why, `Cargo 包 X：${why}`]), ["Cargo 包 X：X", `Cargo 包 X：${crate[0]}`]]);
const elsewhere = new Set([
  // Names of groups and places. The page has its own.
  "Agent 程序和缓存", "开发工具缓存", "默认", "用户添加", "以前见过", "家目录", "桌面、文稿和下载", "未知", "终端",
  // Notes on a kind of row the page describes by itself.
  "旧版程序，删除后无法撤销", "没有可核实的安装完成时间或本地文件清单", "OpenCode 会按需重新下载依赖，离线时可能无法使用", "X 桌面版网页缓存，退出应用后可清理", "重开 Cursor 通常也会清掉上次留下的临时文件。",
  "Cargo 需要重新下载或解包，离线时可能无法构建", "共享缓存或浏览器安装，无法安全预估移除范围", "Xcode 会重新生成构建数据和索引", "项目已不在，原路径未找到工作区", "Go 模块缓存清理后需重新下载，离线构建可能失败",
  "清理 Bun 全局存储后可能需要重新安装依赖", "仅移除未使用的缓存，实际释放量可能少于总占用，未计入预计释放量", "确认后先解除 Claude Code 遗留的锁，再移除工作区",
  " 旁文件 X", "上次没有清完的 Cursor 临时文件，仅显示占用",
  // Rows of temporary folders. The page names them by what they are.
  "uv 缓存", "npm 缓存", "pip 缓存", "Cargo 缓存", "Go 模块缓存", "Go 编译缓存", "Rust 构建产物", "前端构建产物", "X · 3 个已核验分块", "X · 3 个分块，X", "没法确认全是安装生成的，手动选中后移入废纸篓", "X 临时目录，3 个",
  "只清理临时目录中的可重建产物 · ", "只清理临时目录中的可重建产物 · X", "临时产物，确认时重新核验", "整个目录的其余部分 · X",
  // A word it looks for in what a command said.
  "截断",
  // Progress, and errors that are answered with another reason or a code.
  "正在读取 Agent 记录", "历史记录读取不完整", "缺少安装链接", "无法核实安装时间", "指定 ID 不在本次扫描结果中", "自动清理范围未知",
  // Said by the command line, and by the history when something is put back.
  "预计 X，清理后 X", "（未量到净减少，可能仍被引用或已重新生成）", "随 worktree 一起删除", "成功 X", "跳过 X", "失败 X", "，暂存路径 \"X\"",
  // What a whole worktree holds. The page says it from the numbers and paths that come along.
  '整棵工作树移入废纸篓，保留 Git 登记。未提交或未跟踪 3 个文件，未推送 3 个提交，忽略路径 "X"', "保留本地分支，未推送 3 个提交",
]);
const main = [...["internal/scan", "internal/safety", "internal/clean", "internal/trash"].flatMap(sources), ..."api cache recheck".split(" ").map((f) => `internal/gui/${f}.go`)];
// Warnings of a scan are not drawn. Of the page's own server only what it says
// about an item is one of these, and not how it answers a request.
const drawn = ({ line, at }) => !/\bwarn\(|\b[wW]arning = /.test(line) && (!at.startsWith("internal/gui/") || /Protected = "|return "|change\{|reason = "/.test(line));

test("each reason the backend can give is said on the page, in both languages", () => {
  assert.deepEqual(main.filter((file) => /_windows\.go$/.test(file)), []);
  const all = strings(main).filter(drawn), missing = [];
  assert.ok(all.length > 150, `the sources were read: ${all.length}`);
  for (const { text, at } of all) {
    if (elsewhere.has(text) || text === "其他") continue; // the row for folders that begin like no others is named on the page
    setLang("en");
    const said = reason(whole.get(text) || text).join(" ");
    if (han.test(said)) missing.push(`${at}: ${text} → ${said}`);
  }
  setLang("zh");
  assert.deepEqual(missing, [], "no English for these");
  const known = new Set(strings(main).map((s) => s.text));
  assert.deepEqual([...elsewhere, ...whole.keys()].filter((text) => !known.has(text)), [], "listed here, but not said by the backend any more");
});

test("each thing Undo can answer is said on the page, in both languages", () => {
  const lines = strings(["internal/history/undo.go", ...sources("internal/trash"), "internal/scan/branches.go"].filter((f) => existsSync(join(root, f)))).filter(({ line }) => /lines = append|errors\.New|Errorf/.test(line)).map(({ text }) => text).filter((text) => !/^(已还原 (3|X) 项|已还原 "|已还原分支|永久删除无法撤销|工作树不能撤销|请在 Windows)/.test(text));
  assert.ok(lines.length > 9, `the sources were read: ${lines.length}`);
  for (const text of lines) {
    setLang("en");
    const { said } = undoWhy(`${text}已还原 0 项，失败 1 项，没有其他可还原项`);
    assert.doesNotMatch(said.join(" "), han, text);
    assert.notDeepEqual(said, [t("his.undoOther")], `no words for ${text}`);
  }
  assert.match(readFileSync(join(root, "internal/history/undo.go"), "utf8"), /fmt\.Errorf\("已还原 %d 项，失败 %d 项，没有其他可还原项"/, "how it ends");
  setLang("zh");
});

test("what went to the Trash with its folder is known by the backend's own words", () => {
  const [, words] = /MovedWithFolder = "(.*)"/.exec(readFileSync(join(root, "internal/history/history.go"), "utf8")), item = { error: "正被占用" + words };
  assert.equal(movedAlong(item), true);
  assert.equal(ownError(item), "正被占用");
  assert.equal(movedAlong({ error: "正被占用" }), false);
  setLang("en");
  assert.doesNotMatch(reason(item.error).join(" "), han);
  setLang("zh");
});

test("what the backend tells about a place an agent keeps data in has English words", () => {
  setLang("en");
  const notes = strings([...sources("plugins"), "internal/scan/storage_darwin.go"]).filter(({ line }) => /Kind: "\w+".*Note: "/.test(line));
  assert.ok(notes.length > 20, `the sources were read: ${notes.length}`);
  for (const { text, line, at } of notes) assert.doesNotMatch(storeNote(/Kind: "(\w+)"/.exec(line)[1], text), han, at);
  assert.match(storeNote("blob", "上次没有清完的 Cursor 临时文件，仅显示占用"), /After you quit Cursor, you can delete it yourself in Finder/);
  setLang("zh");
  for (const note of ["Codex 本地数据库", "T3 项目数据库", "Agent 项目数据库"]) assert.equal(storeNote("database", note), t("store.note.database"));
  for (const end of ["wal", "shm", "journal"]) assert.doesNotMatch(storeNote("database", `Codex 本地数据库 旁文件 -${end}`), /旁文件/);
});

// Those of this round, and whether their words say the same thing.
const fresh = {
  "依赖目录最外层含脚本或笔记": [/脚本或笔记/, /scripts or notes/],
  "含数据表": [/数据表/, /spreadsheet/],
  "含登录资料或凭据": [/登录资料或凭据/, /credentials/],
  "含源码文件": [/源代码/, /source code/],
  "依赖目录最外层含数据库或旁文件": [/有数据库/, /database/],
  "虚拟环境激活脚本含密钥或密码设置": [/密钥或密码/, /key or a password/],
  "内部产物统计不完整": [/没量完/, /in full/],
  "内部产物路径已变化": [/变了，或者不见了/, /changed or went away/],
  "没有 Agent 使用记录了": [/没有找到 Agent 的使用记录/, /No record of an agent/],
  "扫描后 HEAD 或分支变化": [/换了分支或者有了新提交/, /new commit or another branch/],
  "Git 操作进行中 rebase-merge": [/没做完的 Git 操作/, /not finished/],
  "rebase-merge 状态未知": [/看不出/, /could not tell/],
  "包含仅报告文件": [/Agent 自己写的文件/, /files an agent wrote/],
  "含可能由你保存的影音、照片或文档": [/视频、照片或文档/, /videos, pictures or documents/],
  "含数据库或旁文件": [/有数据库/, /database/],
  "无法核实 Go 模块文件权限": [/文件权限/, /permissions/],
  "Go 模块内含可写文件，可能是后来添加或改过的": [/可写文件/, /writable files/],
  "暂存失败，可能被占用: rename /a /b: resource busy": [/在用/, /using it/],
};
test("what keeps a folder out of the Trash is said in words", () => {
  setLang("zh");
  assert.deepEqual(reason("unsafe trash directory"), ["废纸篓文件夹的权限不对，没有移过去，东西还在原处"]);
  setLang("en");
  assert.match(reason("unsafe trash directory")[0], /still where it was/);
  setLang("zh");
});

test("a reason says what is wrong, plainly", () => {
  for (const [n, lang] of ["zh", "en"].entries()) {
    setLang(lang);
    for (const [why, says] of Object.entries(fresh)) {
      const [said, ...more] = reason(why);
      assert.deepEqual(more, [], why);
      assert.match(said, says[n]);
      assert.doesNotMatch(said, lang === "en" ? han : /未知|旁文件|包清单|核实|产物|指纹|暂存|工作树|rename|HEAD|rebase/, why);
    }
  }
  setLang("zh");
  // That nobody worked there is one thing, and that somebody does is another.
  assert.notEqual(reason("没有 Agent 使用记录了")[0], reason("项目正在使用")[0]);
  assert.deepEqual(reason("项目正在使用"), ["项目正在使用"]);
  // The list only says what was not found, and promises nothing for later.
  assert.deepEqual([dictionaries.zh["list.noRecord"], dictionaries.en["list.noRecord"]], ["没有 Agent 来过的记录，所以没有替你勾选", "No record of an agent here, so nothing is ticked for you"]);
});

test("what a clean-up left half done keeps its reason and what to do about it, inside a worktree too", () => {
  const inner = "依赖目录最外层含脚本或笔记", half = `这是上次没删完的目录，${inner}。请先检查并备份需要的文件，再手动处理该目录`;
  for (const lang of ["zh", "en"]) {
    setLang(lang);
    const why = reason(inner)[0], [said, ...more] = reason(half);
    assert.deepEqual(more, []);
    assert.ok(said.includes(why), "the reason is still there");
    for (const words of lang === "zh" ? [/上次没删完/, /备份/, /自己动手处理/] : [/did not finish/, /back up/, /yourself/]) assert.match(said, words);
    assert.doesNotMatch(said, lang === "zh" ? /。。|该目录/ : /[\u4e00-\u9fff]|\.\./);
    assert.deepEqual(reason("内部产物：" + half), [t("prot.inside", { why: said })]);
    assert.deepEqual(reason("占用状态未知；内部产物：" + half).length, 2);
    assert.deepEqual(reason("含登录状态，暂存目录无法改回原名：rename a b: file exists"), [t("prot.renamed", { why: reason("含登录状态")[0] })]);
    const partly = reason('工作树身份未知，可能已部分删除，主仓库 "/Users/demo/code/atlas"，工作树 "/Users/demo/trees/atlas"，分支 "fix/月报"，HEAD 0123abc');
    assert.equal(partly.length, 1);
    for (const part of ["/Users/demo/code/atlas", "fix/月报", "0123abc", reason("工作树身份未知")[0]]) assert.ok(partly[0].includes(part), part);
    assert.doesNotMatch(partly[0].replace("fix/月报", ""), lang === "en" ? han : /HEAD|工作树/);
  }
  setLang("zh");
});

test("each of the backend's reasons for temporary files is said, not only the state they are in", () => {
  const blob = sample("cursor-running").state.result.items.find((i) => i.storageKind === "blob");
  const whys = { invalid: ["临时文件目录含未识别的文件、目录或链接", "没有可核实的临时文件"], unknown: ["无法核实临时文件目录", "上次扫描的临时文件需要重新扫描", "Cursor 运行状态未知", "占用状态未知"], running: ["Cursor 正在运行"], busy: ["正被占用"], protected: ["白名单"] };
  for (const lang of ["zh", "en"]) {
    setLang(lang);
    const all = Object.entries(whys).flatMap(([blobState, list]) => list.map((why) => blobWhy({ ...blob, blobState, protected: why })));
    assert.equal(new Set(all).size, all.length, "each has words of its own");
    for (const said of all) assert.doesNotMatch(said, lang === "en" ? han : /未知|核实临时|可核实|未识别/);
    assert.match(blobWhy({ ...blob, blobState: "unknown", protected: "上次扫描的临时文件需要重新扫描" }), lang === "zh" ? /上次扫描的结果/ : /last scan/);
  }
  setLang("zh");
});

test("an unreadable trash source identity is explained in both languages", () => {
  for (const lang of ["zh", "en"]) {
    setLang(lang);
    const said = reason("trash source identity is unknown");
    assert.equal(said.length, 1);
    assert.equal(said[0], lang === "zh" ? "无法核实文件身份，未执行删除" : "Could not verify the file's identity; nothing was deleted");
  }
  setLang("zh");
});
