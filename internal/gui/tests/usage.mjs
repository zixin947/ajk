// The five samples the backend was agreed on with: what a scan says, and what is
// answered to everything that can be asked afterwards.
import { readFileSync } from "node:fs";

export const sample = (name) => { const data = JSON.parse(readFileSync(new URL(`samples/${name}.json`, import.meta.url), "utf8")); return name === "many" ? { ...data, calls: many(data.state.result) } : data; };
export const NOW = "2026-12-28T04:05:00Z"; // a moment after they were made

const MIB = 1048576, PAGE = 25, home = "/Users/demo";
const at = (days) => new Date(Date.UTC(2026, 11, 28, 4) - days * 86400e3).toISOString().replace(".000", "");
const uuid = (n) => `00000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
const hex = (n) => n.toString(16).padStart(64, "0");

// 320 projects. The first has 58 files. A quarter was changed in the last week,
// and as many again in the last month.
function many({ scanId, scannedAt: asOf, usage }) {
  const ids = { scanId, usageId: usage.usageId }, calls = [];
  const put = (name, body, rows, more = {}) => {
    for (let offset = 0; offset === 0 || offset < rows.length; offset += PAGE) {
      const page = rows.slice(offset, offset + PAGE), next = offset + page.length, ask = { ...ids, ...body, offset, limit: PAGE };
      calls.push({ path: `/api/usage/${name}`, body: ask, status: 200, response: { ...ask, asOf, ...more, total: rows.length, nextOffset: next < rows.length ? next : null, rows: page } });
    }
  };
  let seen = 0;
  const projects = Array.from({ length: 320 }, (_, i) => {
    const name = `app-${String(i + 1).padStart(3, "0")}`, first = i === 0, days = i < 80 ? 1 : i < 160 ? 8 : 31;
    const list = Array.from({ length: first ? 58 : 4 }, (_, k) => ({
      agent: "claudecode", path: `${home}/.claude/projects/-Users-demo-code-${name}/${uuid(i * 100 + k + 1)}.jsonl`, bytes: first ? 4 * MIB : MIB, status: "complete",
      modifiedAt: at(days + (first ? k % 6 : k)), reason: null, revealId: hex(++seen),
    })).sort((a, b) => b.bytes - a.bytes || (a.modifiedAt === b.modifiedAt ? (a.path < b.path ? -1 : 1) : a.modifiedAt < b.modifiedAt ? 1 : -1));
    return { days, files: list, row: { projectId: `p-${i + 1}`, root: `${home}/code/${name}`, name, agents: ["claudecode"], bytes: list.reduce((n, f) => n + f.bytes, 0), status: "complete", files: list.length, lastModifiedAt: list[0].modifiedAt } };
  });
  const lone = { agent: "codex", path: `${home}/.codex/sessions/2026/12/27/rollout-2026-12-27T03-42-12-${uuid(93001)}.jsonl`, bytes: MIB, status: "complete", modifiedAt: at(1), reason: "no_project", revealId: hex(++seen) };
  const base = { agent: "codex", path: `${home}/.codex/state_5.sqlite`, bytes: 12 * MIB, status: "complete", modifiedAt: at(1), reason: null, revealId: hex(++seen) };
  const spot = (kind, path, bytes, files, revealId) => ({ kind, path, bytes, files, status: "complete", revealId, notice: "", cacheItemId: null, blobState: null });
  put("locations", { agent: "claudecode" }, [spot("session", `${home}/.claude/projects`, usage.agents[0].bytes, 1334, hex(90001))]);
  put("locations", { agent: "codex" }, [spot("database", base.path, base.bytes, 1, base.revealId), spot("session", `${home}/.codex/sessions`, MIB, 1, hex(90002))]);
  for (const [window, days] of [["all", Infinity], ["7d", 7], ["30d", 30]]) {
    const in_ = projects.filter((p) => p.days <= days), from = days === Infinity ? null : at(days), sum = (of) => in_.reduce((n, p) => n + p.row[of], 0);
    put("projects", { window }, in_.map((p) => p.row), {
      from, summary: { bytes: sum("bytes") + MIB, status: "complete", files: sum("files") + 1, undatedFiles: 0 },
      unassigned: { bytes: MIB, status: "complete", files: 1, reasons: [{ code: "no_project", files: 1 }] }, shared: { bytes: base.bytes, status: "complete", files: 1 },
    });
    for (const p of in_) put("files", { window, group: "project", projectId: p.row.projectId }, p.files, { from });
    put("files", { window, group: "unassigned" }, [lone], { from });
  }
  put("files", { window: "all", group: "shared" }, [base], { from: null });
  return calls;
}

// Answers the way the agreement says. ask.lag: how long that takes, ask.refuse:
// what it says no to, ask.change: does something to an answer. What a new result
// brings has ids of its own, so an old one is worth nothing.
export function answers({ calls, state }, ask, refuse) {
  let turn = 0, usage = state.result.usage;
  const mark = () => (turn ? `~${turn}` : ""), same = (a, b) => JSON.stringify(Object.entries(a).sort()) === JSON.stringify(Object.entries(b).sort());
  const bare = ({ scanId, usageId, ...rest }) => rest;
  return {
    get usage() { return usage; },
    // gone: caches that are not there any more, and take nothing.
    renew(gone = []) {
      turn++;
      usage = { ...structuredClone(usage), usageId: `usage-${turn + 100}` };
      for (const { agent, storageKind, size: { bytes } } of gone.filter((i) => i.storageKind === "blob")) {
        const of = usage.agents.find((a) => a.agent === agent);
        for (const sum of [usage, of]) sum.bytes -= bytes;
        of.kinds = of.kinds.filter((k) => k.kind !== storageKind);
        of.locations--;
        usage.agents = usage.agents.filter((a) => a.kinds.length).sort((a, b) => b.bytes - a.bytes);
      }
    },
    async read(name, body, now) {
      const wanted = { offset: 0, limit: 25, ...(name !== "locations" && { window: "all" }), ...bare(body) };
      const wait = typeof ask.lag === "function" ? ask.lag(name, wanted) : ask.lag;
      const no = ask.refuse?.(name, wanted);
      const reply = no ? null : look();
      if (wait) await new Promise((done) => setTimeout(done, wait));
      if (no) throw refuse(...no);
      return reply;
      function look() {
        if (now.cleaning) throw refuse(409, "busy", "正在清理。");
        if (body.scanId !== now.scanId || body.usageId !== usage.usageId) throw refuse(409, "usage_expired", "扫描结果已更新，请重新展开。");
        const { projectId } = wanted, known = !projectId || projectId.endsWith(mark()), plain = projectId ? { ...wanted, projectId: projectId.replace(/~.*/, "") } : wanted;
        const hit = known && calls.find((c) => c.status === 200 && c.path === `/api/usage/${name}` && same(bare(c.body), plain));
        if (!hit) throw refuse(404, "usage_not_found", "没有找到。");
        const reply = { ...structuredClone(hit.response), scanId: body.scanId, usageId: body.usageId, ...(projectId && { projectId }) };
        for (const row of reply.rows) if (row.projectId) row.projectId += mark();
        reply.rows = reply.rows.filter((r) => !r.cacheItemId || now.items.some((i) => i.id === r.cacheItemId));
        return ask.change?.(name, wanted, reply) || reply;
      }
    },
  };
}
