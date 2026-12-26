"use strict";

const test = require("node:test");
const assert = require("node:assert/strict");
const {buildReport} = require("./aggregate.js");

// All fixtures here are synthetic. No desktop home directory is needed.
function row(date, extra = {}) {
  return {date, agent:"codex", model:"alpha", input:20, read:60, write:5, output:15,
          usd:0.1, source:"Tokscale", ...extra};
}
function scan(rows, extra = {}) {
  return {generated:"2024-03-01 00:03", zone:"Asia/Shanghai", rows, ...extra};
}

test("rolling range includes today, covers leap day, omits future and months with no data", () => {
  const report = buildReport(scan([
    row("2023-12-31"), row("2024-01-31"), row("2024-02-01"), row("2024-02-29"),
    row("2024-03-01"), row("2024-03-02"), row("2024-04-01")
  ], {nights:{"2024-01-31":30,"2024-02-29":7,"2024-03-01":2,"2024-03-02":15}}), "7");
  const bills = report.bills;
  assert.deepEqual(Object.keys(bills), ["30d", "2024-03", "2024-02", "2024-01", "2023-12"]);
  const b = bills["30d"];
  assert.equal(b.first, "2024-02-01");
  assert.equal(b.last, "2024-03-01");
  assert.equal(b.days.length, 30);
  assert.equal(b.total, 300);
  assert.equal(b.active, 3);
  assert.equal(b.gaps, 27);
  assert.equal(b.streak, 2);
  assert.equal(b.peakDay, "2024-02-01");
  assert.equal(b.nightMessages, 9);
  assert.equal(bills["2024-03"].days.length, 1);
  assert.equal(bills["2024-02"].last, "2024-02-29");
  assert.equal(bills["2024-02"].nightMessages, 7);
  assert.equal(bills["2023-12"].last, "2023-12-31");
  assert.equal(bills["2023-12"].nightMessages, 0);
});

test("client, model and daily totals balance, including the unpriced part of a model", () => {
  const report = buildReport(scan([
    row("2024-02-28", {usd:null, agent:"WorkBuddy", read:200}),
    row("2024-02-29", {usd:0.3, agent:"WorkBuddy"}),
    row("2024-02-29", {usd:0.2, model:"beta", output:172}),
    row("2024-03-01", {usd:0.1, agent:"Claude Code"}),
    row("2024-03-01", {usd:0.1})
  ]), "6.70595023");
  const b = report.bills["30d"];
  assert.equal(b.total, 797);
  assert.equal(b.usd, "0.7");
  assert.equal(b.cny, "4.69");
  assert.equal(b.average, "1.56");
  assert.equal(b.unpriced, 240);
  assert.equal(b.topModel, "alpha");
  assert.equal(b.peakDay, "2024-02-29");
  assert.equal(b.peakTokens, 357);
  assert.equal(b.nightMessages, null);
  assert.equal(b.unknown[0].agent, "WorkBuddy");
  assert.equal(b.unknown[0].models[0].usd, null);
  assert.deepEqual(b.days[28].clients.codex, {source:"Tokscale",total:257});
  for (const entry of Object.values(report.bills)) {
    const groups = entry.known.concat(entry.partlyPriced, entry.unknown);
    for (const field of ["input","read","write","output","total","partial","unpriced"]) {
      const sum = rows => rows.reduce((n,r) => n + r[field], 0);
      assert.equal(entry[field], sum(entry.days));
      assert.equal(entry[field], sum(groups));
      for (const g of groups) assert.equal(g[field], sum(g.models));
    }
    assert.equal(entry.total, entry.input + entry.read + entry.write + entry.output);
    for (const d of entry.days) {
      assert.equal(d.total, Object.values(d.clients).reduce((n,c) => n + c.total, 0));
    }
  }
  assert.deepEqual(JSON.parse(JSON.stringify(report)), report);
});

test("round after conversion, never sum rounded amounts or divide rounded totals", () => {
  const bill = buildReport(scan([
    row("2024-02-28",{usd:0.000714285714}),
    row("2024-02-29",{usd:0.000714285714}),
    row("2024-03-01",{usd:0.000714285714})
  ]), "7").bills["30d"];
  assert.equal(bill.usd, "0.002142857142");
  assert.equal(bill.cny, "0.01");
  assert.equal(bill.average, "0.00");
  const cents = (values) => buildReport(scan(values.map(usd=>row("2024-03-01",{usd}))),"1").bills["30d"];
  assert.equal(cents([0.005]).cny, "0.01");
  assert.equal(cents([1e-12, 0.004999999999]).cny, "0.01");
  assert.equal(cents([0.1, 0.2]).usd, "0.3");
  assert.equal(cents([1e-8]).usd, "0.00000001");
  assert.equal(cents([0]).cny, "0.00");
  assert.equal(cents([null]).cny, null);
  assert.equal(cents([null]).average, null);
  const missing = buildReport(scan([row("2024-03-01")]), null).bills["30d"];
  assert.equal(missing.usd, "0.1");
  assert.equal(missing.cny, null);
});

test("missing data, zero rows, and unknown hours are distinguishable", () => {
  const empty = buildReport(scan(null, {nights:null, warnings:null}),"7");
  assert.deepEqual(Object.keys(empty.bills), ["30d","2024-03"]);
  assert.deepEqual(empty.warnings, []);
  const b = empty.bills["30d"];
  assert.equal(b.gaps, 30);
  assert.equal(b.streak, null);
  assert.equal(b.topModel, null);
  assert.equal(b.peakDay, null);
  assert.equal(b.peakTokens, 0);
  assert.equal(b.nightMessages, null);
  assert.equal(b.usd, null);
  const zero = buildReport(scan([row("2024-03-01", {input:0,read:0,write:0,output:0})]),"7").bills["30d"];
  assert.equal(zero.gaps, 29);
  assert.equal(zero.streak, 0);
  assert.equal(zero.active, 0);
  assert.deepEqual(zero.known, []);
});

test("no incidental scanner fields pass through, including prototype-like agent names", () => {
  const report = buildReport(scan([
    row("2024-03-01", {agent:"__proto__",model:"constructor", secret:"synthetic_marker"})
  ], {other:"synthetic_marker"}),"7");
  assert.equal(report.bills["30d"].days[29].clients["__proto__"].total, 100);
  assert.ok(!JSON.stringify(report).includes("synthetic_marker"));
});

test("invalid counts, amounts and dates fail visibly", () => {
  const build = extra => buildReport(scan([row("2024-03-01",extra)]),"7");
  assert.throws(()=>build({read:-1}));
  assert.throws(()=>build({output:0.5}));
  assert.throws(()=>build({input:Number.MAX_SAFE_INTEGER}));
  assert.throws(()=>build({usd:-1}));
  assert.throws(()=>build({date:"2024-02-30"}));
  assert.throws(()=>buildReport(scan([]),"0"));
});

test("partial prices retain known dollars without claiming full token coverage", () => {
  const bills = buildReport(scan([
    row("2024-02-29", {partial:true, usd:0.2}),
    row("2024-03-01"), row("2024-03-01", {usd:null})
  ]), "7").bills;
  const b = bills["30d"];
  assert.equal(b.total, 300);
  assert.equal(b.partial, 100);
  assert.equal(b.unpriced, 100);
  assert.equal(b.cny, "2.10");
  assert.equal(b.partlyPriced[0].models[0].partial, 100);
  assert.equal(b.known[0].total, 100);
  assert.equal(b.days.at(-2).partial, 100);
  assert.equal(bills["2024-03"].partial, 0);
  assert.equal(bills["2024-02"].cny, "1.40");
});

test("local month roll and exchange rate edits preserve historical usage", () => {
  const rows=[row("2026-01-02"),row("2026-01-31"),row("2026-02-01",{usd:null})];
  const before=buildReport(scan(rows,{generated:"2026-01-31 23:59"}),"7").bills;
  const after=buildReport(scan(rows,{generated:"2026-02-01 00:00"}),"8").bills;
  assert.equal(before["30d"].first,"2026-01-02");
  assert.equal(after["30d"].first,"2026-01-03");
  assert.equal(after["30d"].unpriced,100);
  assert.equal(after["2026-02"].cny,null);
  assert.equal(before["2026-01"].total,after["2026-01"].total);
  assert.equal(before["2026-01"].cny,"1.40");
  assert.equal(after["2026-01"].cny,"1.60");
});
