// The Journal page's arithmetic: what the trader's workbook computed in its
// grey columns (Trade_Journal_v2.xlsx), from the journal's trades. Pure, so
// it is tested without a page (web/tests/bookmath_test.js).
//
// Rows run in date order, as the workbook's did, because the balance, the
// drawdown and the streaks are running figures.

export const DAYS = ["Pzt", "Sal", "Çar", "Per", "Cum", "Cmt", "Paz"];

// Türkiye keeps UTC+3 all year; the workbook's dates and hours are its.
const TR_OFFSET = 3 * 3600 * 1000;

export function trParts(iso) {
  const d = new Date(Date.parse(iso) + TR_OFFSET);
  const pad = (n) => String(n).padStart(2, "0");
  return {
    date: `${d.getUTCFullYear()}-${pad(d.getUTCMonth() + 1)}-${pad(d.getUTCDate())}`,
    time: `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}`,
    day: DAYS[(d.getUTCDay() + 6) % 7],
  };
}

// fromTR turns a Türkiye date and time back into an instant.
export function fromTR(date, time) {
  const [y, m, d] = date.split("-").map(Number);
  const [hh, mm] = (time || "00:00").split(":").map(Number);
  return new Date(Date.UTC(y, m - 1, d, hh, mm) - TR_OFFSET).toISOString();
}

// The journal's own session names as the list in use writes them: the killzones'
// where it has those (the ICT set, and the lists the first accounts began with),
// the plain ones otherwise.
const SESSION_NAMES = { "Asya": ["Asya", "Asya"], "Londra": ["London KZ", "Londra"], "NY AM": ["NY AM KZ", "New York"], "NY PM": ["NY PM", "New York"],
  "NY öğle": ["Killzone dışı", "New York"], "seans dışı": ["Killzone dışı", "Seans dışı"] };
const KILLZONES = ["London KZ", "NY AM KZ", "NY PM", "Killzone dışı"];
export const sessionOf = (t, list = []) => t.sessionTag || SESSION_NAMES[t.session]?.[list.some((n) => KILLZONES.includes(n)) ? 0 : 1] || t.session || "";

const num = (v) => (typeof v === "number" && isFinite(v) ? v : null);

// planRR is the target's distance over the stop's.
export function planRR(t) {
  const e = num(t.entryPrice), s = num(t.stopPrice), tp = num(t.targetPrice);
  if (!e || !s || !tp || e === s) return null;
  return Math.abs(tp - e) / Math.abs(e - s);
}

// resultR is K/Z over Risk ($) when both are known — the broker's figures,
// commission in — and the price move over the stop distance otherwise.
export function resultR(t) {
  const pnl = num(t.pnl), risk = num(t.riskUsd);
  if (pnl !== null && risk !== null) return risk !== 0 ? pnl / risk : null;
  const e = num(t.entryPrice), s = num(t.stopPrice), x = num(t.exitPrice);
  if (!e || !s || !x || e === s) return null;
  return (x - e) / (e - s);
}

// moveR is how far price lies from the entry in R, positive in the trade's
// favour: the MAE and MFE columns, from the worst and best prices the demo
// account measured (or the trader typed). The stop is the one the trade
// opened with, as for the result.
export function moveR(t, price) {
  const e = num(t.entryPrice), s = num(t.stopPrice), x = num(price);
  if (!e || !s || !x || e === s) return null;
  return (x - e) / (e - s);
}

// isOpen is a trade that has not ended: filed open, or imported with neither
// an exit nor a K/Z. A closed trade without a stop or a Risk ($) has no R and
// so no result, but it is not open.
export function isOpen(t) {
  return t.outcome === "open" || (!t.outcome && num(t.pnl) === null);
}

export function resultOf(r, be) {
  if (r === null) return "";
  if (r > be) return "Win";
  if (r < -be) return "Loss";
  return "BE";
}

// overnight is the trader's answer when given, else whether the exit fell on
// another Türkiye day than the entry.
export function overnightOf(t) {
  if (t.overnight) return t.overnight;
  if (!t.exitTime || String(t.exitTime).startsWith("0001-") || !(t.exitPrice > 0)) return "";
  return trParts(t.exitTime).date !== trParts(t.entryTime).date ? "Evet" : "Hayır";
}

// rows computes the grey columns for trades in date order. start is the
// balance the account began with.
export function rows(trades, settings, start = settings.startBalance) {
  const sorted = [...trades].sort((a, b) => Date.parse(a.entryTime) - Date.parse(b.entryTime) || a.id - b.id);
  const daily = new Map();
  for (const t of sorted) {
    const d = trParts(t.entryTime).date;
    daily.set(d, (daily.get(d) || 0) + (num(t.pnl) || 0));
  }
  let cum = 0, peak = start, lossRun = 0, winRun = 0;
  return sorted.map((t, i) => {
    const tr = trParts(t.entryTime);
    const before = start + cum;
    const risk = num(t.riskUsd);
    cum += num(t.pnl) || 0;
    const balance = start + cum;
    peak = Math.max(peak, balance);
    const r = resultR(t);
    const result = resultOf(r, settings.breakevenR);
    if (result) {
      lossRun = result === "Loss" ? lossRun + 1 : 0;
      winRun = result === "Win" ? winRun + 1 : 0;
    }
    return {
      t, no: i + 1, ...tr,
      session: sessionOf(t, settings.lists?.session),
      overnight: overnightOf(t),
      planRR: planRR(t),
      r, result,
      mae: moveR(t, t.maePrice),
      mfe: moveR(t, t.mfePrice),
      riskPct: risk !== null && before > 0 ? risk / before : null,
      balance,
      dailyPnl: daily.get(tr.date),
      dd: balance / peak - 1,
      lossRun: result ? lossRun : null,
      winRun: result ? winRun : null,
    };
  });
}

/* ── the balance chart ──────────────────────────────────────────────── */

// equityDays folds computed rows (in date order, as rows() returns them) into
// the days that had a trade, for the balance chart: the balance the day
// closed on, what it made (null when none of its trades has a K/Z), its worst
// drawdown from the peak after any of its trades, and its trade count. Days
// with no trade are left out: the chart steps from one trading day to the next.
// ended is the journal's trades that are over, the last one first, each with the moment
// it ended: its exit's, or its entry's for one written down without that. The backtest
// book is left out.
export function ended(trades) {
  const end = (t) => { const at = Date.parse(t.exitTime); return at > 0 ? at : Date.parse(t.entryTime); };
  return (trades || []).filter((t) => t.book !== "backtest" && !isOpen(t)).map((t) => ({ t, end: end(t) }))
    .sort((a, b) => b.end - a.end || b.t.id - a.t.id);
}

// latestAccount is the account of the journal trade entered last (the
// backtest book left out): the one a balance is drawn for when there are
// several, since balances of different accounts do not add up.
export function latestAccount(trades) {
  let best = null;
  for (const t of trades || []) {
    if (t.book === "backtest" || !t.account) continue;
    if (!best || Date.parse(t.entryTime) > Date.parse(best.entryTime)) best = t;
  }
  return best ? best.account : null;
}

export function equityDays(rs) {
  const days = [];
  for (const x of rs) {
    let d = days.at(-1);
    if (!d || d.date !== x.date) {
      d = { date: x.date, balance: x.balance, pnl: null, dd: x.dd, n: 0 };
      days.push(d);
    }
    const pnl = num(x.t.pnl);
    if (pnl !== null) d.pnl = (d.pnl || 0) + pnl;
    d.balance = x.balance;
    d.dd = Math.min(d.dd, x.dd);
    d.n++;
  }
  return days;
}

// totalDays is equityDays for several accounts together. Their balances do not
// add up but what they made does, so the days run from nothing, and dd is how far
// in money the sum had fallen from its best.
export function totalDays(rs, start) {
  let best = 0;
  return equityDays(rs).map((d) => {
    const made = d.balance - start;
    best = Math.max(best, made);
    return { ...d, balance: made, dd: made - best };
  });
}

// accountBook lists the journal's accounts for their tabs: the running demos and
// every account a trade was filed under, the one traded last first. books are
// the demos' (/api/demo), by name.
export function accountBook(trades, books = {}) {
  const by = new Map();
  const at = (name) => by.get(name) || by.set(name, { name, n: 0, pnl: null, last: "", state: books[name]?.state || "" }).get(name);
  for (const [name, b] of Object.entries(books)) if (b.state === "open" && b.maxLimit > 0) at(name);
  for (const t of trades) {
    if (t.book === "backtest" || !t.account) continue;
    const a = at(t.account), pnl = num(t.pnl);
    a.n++;
    if (pnl !== null) a.pnl = (a.pnl || 0) + pnl;
    if (String(t.entryTime) > a.last) a.last = String(t.entryTime);
  }
  // One just started has no trade to be dated by, and is what is looked for.
  return [...by.values()].sort((a, b) => (a.last && b.last ? b.last.localeCompare(a.last) : a.last ? 1 : b.last ? -1 : 0));
}

/* ── the calendar ───────────────────────────────────────────────────── */

// dayTotals folds computed rows into their Türkiye days: what each day made
// in dollars (only trades with a K/Z count; null when none had one) and in
// R, its trades, wins, losses and breakevens, the open ones and the closed
// ones without an R, whether a rule was broken or a lesson written, and the
// balance it closed on.
export function dayTotals(rs) {
  const days = new Map();
  for (const x of rs) {
    let d = days.get(x.date);
    if (!d) {
      d = { date: x.date, pnl: null, r: 0, scored: 0, n: 0, wins: 0, losses: 0, be: 0, open: 0, noR: 0, broke: false, noted: false, balance: null };
      days.set(x.date, d);
    }
    d.n++;
    const pnl = num(x.t.pnl);
    if (pnl !== null) d.pnl = (d.pnl || 0) + pnl;
    if (x.r !== null && x.r !== undefined) { d.r += x.r; d.scored++; }
    if (x.result === "Win") d.wins++;
    else if (x.result === "Loss") d.losses++;
    else if (x.result === "BE") d.be++;
    else if (isOpen(x.t)) d.open++;
    else d.noR++;
    if (x.t.rulesOk === "Hayır") d.broke = true;
    if (x.t.lesson || x.t.note) d.noted = true;
    d.balance = x.balance;
  }
  return days;
}

// monthGrid lays a month out in weeks from Monday, as Turkish calendars
// run: each week its seven dates (those of the neighbouring months marked
// out) and its totals from the days given.
export function monthGrid(month, days) {
  const [y, m] = month.split("-").map(Number);
  const first = new Date(Date.UTC(y, m - 1, 1));
  const lead = (first.getUTCDay() + 6) % 7;
  const start = Date.UTC(y, m - 1, 1 - lead);
  const pad = (n) => String(n).padStart(2, "0");
  const weeks = [];
  for (let w = 0; w < 6; w++) {
    const cells = [];
    let pnl = null, r = 0, n = 0;
    for (let i = 0; i < 7; i++) {
      const d = new Date(start + (w * 7 + i) * 86400e3);
      const date = `${d.getUTCFullYear()}-${pad(d.getUTCMonth() + 1)}-${pad(d.getUTCDate())}`;
      const inMonth = d.getUTCMonth() === m - 1;
      const day = days.get(date) || null;
      if (day && inMonth) {
        if (day.pnl !== null) pnl = (pnl || 0) + day.pnl;
        r += day.r;
        n += day.n;
      }
      cells.push({ date, dom: d.getUTCDate(), inMonth, weekend: i >= 5, day });
    }
    // A week wholly in the next month is not drawn: a February that
    // starts on a Monday is four weeks.
    if (w >= 4 && !cells.some((c) => c.inMonth)) break;
    weeks.push({ cells, pnl, r, n });
  }
  return weeks;
}

// monthTotals sums a month's days for the strip above the calendar.
export function monthTotals(month, days) {
  const t = { pnl: null, r: 0, n: 0, wins: 0, losses: 0, be: 0, open: 0, noR: 0, best: null, worst: null, tradingDays: 0 };
  for (const d of days.values()) {
    if (!d.date.startsWith(month)) continue;
    t.tradingDays++;
    t.n += d.n; t.wins += d.wins; t.losses += d.losses; t.be += d.be; t.r += d.r;
    t.open += d.open; t.noR += d.noR;
    if (d.pnl !== null) {
      t.pnl = (t.pnl || 0) + d.pnl;
      if (!t.best || d.pnl > t.best.pnl) t.best = d;
      if (!t.worst || d.pnl < t.worst.pnl) t.worst = d;
    }
  }
  t.winRate = t.wins + t.losses ? t.wins / (t.wins + t.losses) : null;
  return t;
}

/* ── statistics ─────────────────────────────────────────────────────── */

const sum = (xs) => xs.reduce((a, b) => a + b, 0);
const mean = (xs) => (xs.length ? sum(xs) / xs.length : null);

// perf is the İstatistik sheet's performance column for some rows. Every
// figure in it is in R, so it counts only the trades with one; noR is the
// closed trades it leaves out, whose K/Z still adds to the account's.
export function perf(rs) {
  const scored = rs.filter((x) => x.r !== null);
  const R = scored.map((x) => x.r);
  const wins = scored.filter((x) => x.result === "Win"), losses = scored.filter((x) => x.result === "Loss");
  const pos = sum(R.filter((v) => v > 0)), neg = -sum(R.filter((v) => v < 0));
  const rate = (xs) => {
    const w = xs.filter((x) => x.result === "Win").length, l = xs.filter((x) => x.result === "Loss").length;
    return w + l ? w / (w + l) : null;
  };
  const ruled = scored.filter((x) => x.t.rulesOk === "Evet"), broke = scored.filter((x) => x.t.rulesOk === "Hayır");
  return {
    n: scored.length,
    noR: rs.filter((x) => x.r === null && !isOpen(x.t)).length,
    win: wins.length, loss: losses.length, be: scored.filter((x) => x.result === "BE").length,
    winRate: rate(scored),
    avgWin: mean(wins.map((x) => x.r)), avgLoss: mean(losses.map((x) => x.r)),
    expectancy: mean(R), totalR: sum(R),
    pf: neg > 0 ? pos / neg : null,
    best: R.length ? Math.max(...R) : null, worst: R.length ? Math.min(...R) : null,
    maxLossRun: Math.max(0, ...scored.map((x) => x.lossRun || 0)),
    maxWinRun: Math.max(0, ...scored.map((x) => x.winRun || 0)),
    rulesShare: ruled.length + broke.length ? ruled.length / (ruled.length + broke.length) : null,
    winRateRuled: rate(ruled), winRateBroke: rate(broke),
  };
}

// account is the İstatistik sheet's Hesap durumu: the balance against the
// firm's rules.
export function account(rs, settings, start = settings.startBalance) {
  const total = sum(rs.map((x) => num(x.t.pnl) || 0));
  const balance = start + total;
  const maxDD = rs.length ? Math.min(0, ...rs.map((x) => x.dd)) : 0;
  const days = new Map(rs.map((x) => [x.date, x.dailyPnl]));
  const worstDay = days.size ? Math.min(...days.values()) : null;
  const risks = rs.map((x) => x.riskPct).filter((v) => v !== null);
  const target = start * settings.profitTarget;
  const dailyLimit = start * settings.dailyLimit;
  const lastDD = rs.length ? rs[rs.length - 1].dd : 0;
  const rate = (xs) => {
    const w = xs.filter((x) => x.result === "Win").length, l = xs.filter((x) => x.result === "Loss").length;
    return w + l ? w / (w + l) : null;
  };
  let status = "Devam";
  // A firm need not set each of them: 0 is no limit, and no target.
  if (worstDay !== null && dailyLimit > 0 && worstDay <= -dailyLimit) status = "Günlük limit aşıldı";
  if (settings.maxDrawdown > 0 && maxDD <= -settings.maxDrawdown) status = "Drawdown limiti aşıldı";
  else if (target > 0 && total >= target && status === "Devam") status = "Kâr hedefi tamam";
  return {
    start, total, balance, ret: total / start,
    // A balance below zero is no drawdown but a start too small for these
    // trades: a 10,000 $ start under a 100,000 $ account's trades drew
    // −113.9%.
    belowZero: rs.some((x) => x.balance < 0),
    target, toTarget: Math.max(0, target - total),
    maxDD, toDDLimit: settings.maxDrawdown + lastDD,
    worstDay, dailyLimit,
    avgRisk: mean(risks),
    overRisk: risks.filter((v) => v > settings.riskTarget * 1.05).length,
    winRateOvernight: rate(rs.filter((x) => x.overnight === "Evet")),
    winRateIntraday: rate(rs.filter((x) => x.overnight === "Hayır")),
    status,
  };
}

// breakdown groups rows by key — seans, parite, setup, gün, yön — with each
// group's count, win rate, total and average R.
export function breakdown(rs, key) {
  const groups = new Map();
  for (const x of rs) {
    if (x.r === null) continue;
    const k = key(x) || "—";
    if (!groups.has(k)) groups.set(k, []);
    groups.get(k).push(x);
  }
  return [...groups.entries()].map(([name, xs]) => {
    const p = perf(xs);
    return { name, n: p.n, winRate: p.winRate, totalR: p.totalR, avgR: p.expectancy };
  }).sort((a, b) => b.n - a.n);
}
