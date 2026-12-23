"use strict";

// The scanner has already selected and deduplicated usage, and assigned each
// row a civil date in scan.zone. Never re-zone a date in the viewer's browser.
function buildReport(scan, fx) {
  const DAY = 86400000;
  const USD = 1000000000000n;
  const fields = ["input", "read", "write", "output"];
  const iso = ms => new Date(ms).toISOString().slice(0, 10);
  function midnight(date) {
    const ms = Date.parse(date + "T00:00:00Z");
    if (!Number.isFinite(ms) || iso(ms) !== date) throw new Error("用量日期无效");
    return ms;
  }
  function count(n) {
    if (!Number.isSafeInteger(n) || n < 0) throw new Error("用量计数无效或超出精度范围");
    return n;
  }

  // Accept scientific notation from JSON. Convert each source amount once to
  // picodollars. Convert to cents only after summing, including for averages.
  function ratio(value) {
    const m = /^(\d+)(?:\.(\d*))?(?:e([+-]?\d+))?$/i.exec(String(value));
    if (!m || Math.abs(Number(m[3] || 0)) > 324) throw new Error("金额或汇率无效");
    const units = BigInt(m[1] + (m[2] || ""));
    const power = Number(m[3] || 0) - (m[2] || "").length;
    return power > 0 ? [units * 10n ** BigInt(power), 1n] : [units, 10n ** BigInt(-power)];
  }
  const round = (n, d) => (n + d / 2n) / d;
  const rate = fx == null ? null : ratio(fx);
  if (rate && !rate[0]) throw new Error("汇率必须大于零");
  function price(value) {
    if (value == null) return null;
    const [n, d] = ratio(value);
    return round(n * USD, d);
  }
  function yuan(amount, divisor = 1) {
    if (amount == null || !rate || !divisor) return null;
    const cents = round(amount * rate[0] * 100n, USD * rate[1] * BigInt(divisor));
    return String(cents / 100n) + "." + String(cents % 100n).padStart(2, "0");
  }
  function empty() {
    return { input: 0, read: 0, write: 0, output: 0, total: 0, partial: 0, unpriced: 0, amount: null };
  }
  function add(sum, row) {
    for (const k of fields) sum[k] += row[k];
    sum.total = count(sum.total + row.total);
    if (row.amount == null) sum.unpriced += row.total;
    else {
      if (row.partial) sum.partial += row.total;
      sum.amount = (sum.amount ?? 0n) + row.amount;
    }
  }
  function display({amount, ...values}) {
    let usd = null;
    if (amount != null) {
      const fraction = String(amount % USD).padStart(12, "0").replace(/0+$/, "");
      usd = String(amount / USD) + (fraction ? "." + fraction : "");
    }
    return { ...values, usd, cny: yuan(amount) };
  }
  function ranked(map, field) {
    return [...map.entries()].sort(([a, x], [b, y]) => {
      if (x.amount !== y.amount) return x.amount > y.amount ? -1 : 1;
      return y.total - x.total || a.localeCompare(b, "en");
    }).map(([name, {models, ...values}]) => {
      const entry = { [field]: name, ...display(values) };
      if (models) entry.models = ranked(models, "model");
      return entry;
    });
  }

  const today = scan.generated.slice(0, 10);
  const end = midnight(today);
  const months = new Set([today.slice(0, 7)]);
  const byDate = new Map();
  for (const r of scan.rows ?? []) {
    if (midnight(r.date) > end) continue;
    const total = count(fields.reduce((sum, k) => sum + count(r[k]), 0));
    if (!byDate.has(r.date)) byDate.set(r.date, []);
    byDate.get(r.date).push({ ...r, total, amount: price(r.usd) });
    months.add(r.date.slice(0, 7));
  }

  function bill(start, stop) {
    const days = [], sum = empty();
    const known = new Map(), partlyPriced = new Map(), unknown = new Map(), volumes = new Map();
    let active = 0, streak = 0, gaps = 0, peakTokens = 0, peakDay = null;
    let nightMessages = scan.nights == null ? null : 0;
    for (let ms = start; ms <= stop; ms += DAY) {
      const day = iso(ms), daily = empty(), clients = new Map();
      const rows = byDate.get(day) || [];
      if (!rows.length) gaps++;
      for (const row of rows) {
        const {agent, model, source, total} = row;
        if (!clients.has(agent)) clients.set(agent, {source, total: 0});
        clients.get(agent).total += total;
        if (!total) continue;
        add(daily, row);
        add(sum, row);
        volumes.set(model, (volumes.get(model) || 0) + total);
        // The same agent/model can have both priced and unpriced records.
        const groups = row.amount == null ? unknown : row.partial ? partlyPriced : known;
        if (!groups.has(agent)) groups.set(agent, {...empty(), models: new Map()});
        const group = groups.get(agent);
        if (!group.models.has(model)) group.models.set(model, empty());
        add(group, row);
        add(group.models.get(model), row);
      }
      if (nightMessages != null) nightMessages = count(nightMessages + count(scan.nights[day] ?? 0));
      if (daily.total) {
        active++;
        streak++;
      } else streak = 0;
      if (daily.total > peakTokens) {
        peakTokens = daily.total;
        peakDay = day;
      }
      days.push({day, clients: Object.fromEntries(clients), ...display(daily)});
    }
    const topModel = [...volumes].sort(([a,x],[b,y]) => y - x || a.localeCompare(b, "en"))[0]?.[0] ?? null;
    return {
      first: iso(start), last: iso(stop), days, active, gaps,
      streak: byDate.has(iso(stop)) ? streak : null,
      average: yuan(sum.amount, active), peakDay, peakTokens, topModel, nightMessages,
      partlyPriced: ranked(partlyPriced, "agent"), known: ranked(known, "agent"), unknown: ranked(unknown, "agent"), ...display(sum)
    };
  }

  const bills = {"30d": bill(end - 29 * DAY, end)};
  for (const month of [...months].sort().reverse()) {
    const start = midnight(month + "-01");
    const next = midnight(iso(start + 32 * DAY).slice(0, 7) + "-01");
    bills[month] = bill(start, Math.min(next - DAY, end));
  }
  return { generated: scan.generated, zone: scan.zone, warnings: scan.warnings ?? [],
    pricing: {fx: fx == null ? null : String(fx)}, bills };
}

if (typeof module !== "undefined" && module.exports) module.exports = { buildReport };
