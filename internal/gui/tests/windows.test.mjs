import test from "node:test";
import assert from "node:assert/strict";
import { binned } from "../assets/js/model.js";
import { deepResult } from "./mock.mjs";

// boot.js sets the platform before the language module loads in the app.
globalThis.document ??= { documentElement: {} };
globalThis.AJK = { platform: "windows" };
const { dictionaries, reason, setLang, t } = await import("../assets/js/i18n.js");

test("an unconfirmed Windows move counts neither as recycled nor as permanently deleted", () => {
  const units = deepResult().units.map((u, i) => ({
    ...u,
    gone: ["path", "path", "path", "keep"][i] || "",
    warning: i === 1 ? "系统没有放进回收站，已经直接删除" : i === 2 ? "没能确认放进了回收站，请打开回收站看一看" : "",
    unsure: i === 2,
  }));
  const { count, bytes, lost, unsure } = binned(units);
  assert.deepEqual([count, bytes, lost.map((u) => u.id), unsure.map((u) => u.id)], [2, 1.52e9 + 281e6, ["u2"], ["u3"]]);
  assert.equal(binned([{ ...units[2], warning: "" }]).count, 0);
});

test("Windows review labels and safety messages are available in both languages", () => {
  assert.deepEqual(Object.keys(dictionaries.en).sort(), Object.keys(dictionaries.zh).sort());
  const holes = (s) => [...s.matchAll(/\{(\w+)\}/g)].map((m) => m[1]).sort();
  for (const key of Object.keys(dictionaries.zh).filter((k) => /^(review|left|deep)\./.test(k))) {
    assert.deepEqual(holes(dictionaries.en[key]), holes(dictionaries.zh[key]), key);
  }
  setLang("en");
  assert.equal(t("review.title"), "Possible AI working files");
  for (const why of ["读不出回收站的设置", "读不出回收站里的内容", "已在普通清理列表里", "含数据或模型文件", "无法读取工具报告的缓存路径", "无法核对恢复依据：清单或锁文件在读取期间发生变化"]) {
    assert.doesNotMatch(reason(why).join(), /[一-鿿]/, why);
  }
  assert.deepEqual(reason("没有移入回收站: 读不出回收站里的内容"), ["Not moved to the recycle bin: What is in the recycle bin could not be read"]);
  assert.deepEqual(reason("没能确认放进了回收站，请打开回收站看一看"), ["Could not confirm that it went to the recycle bin. Open the recycle bin and look"]);
  assert.deepEqual(reason("trash source identity is unknown"), ["Could not verify the file's identity; nothing was deleted"]);
  assert.equal(t("deep.unsure", { n: 1 }), "1 item could not be confirmed in the recycle bin. Open the recycle bin and look");
  assert.equal(t("deep.unsure", { n: 2 }), "2 items could not be confirmed in the recycle bin. Open the recycle bin and look");
  setLang("zh");
  assert.equal(t("review.title"), "AI 过程文件线索");
  assert.deepEqual(reason("没有移入回收站: 读不出回收站里的内容"), ["没有移入回收站：读不出回收站里的内容"]);
  assert.deepEqual(reason("没有移入回收站: trash source changed"), ["没有移入回收站：检查后有改动"]);
  assert.deepEqual(reason("trash source identity is unknown"), ["无法核实文件身份，未执行删除"]);
  assert.equal(t("deep.unsure", { n: 1 }), "1 项没能确认放进了回收站，请打开回收站看一看");
});
