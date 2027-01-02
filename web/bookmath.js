// The Journal page's arithmetic: what the trader's workbook computed in its
// grey columns (Trade_Journal_v2.xlsx), from the journal's trades. Pure, so
// it is tested without a page (web/tests/bookmath_test.js).
//
// Rows run in the order the trades ended, because the balance, the drawdown and
// the streaks are running figures and a trade moves them when it ends. That is its
// day too, on every page. A trade marked gone (journal.Trade.Gone) is a demo's money
// with no trade here to show for it: the sums take it in, the counts and the R do not.
// A funded account's payout is one of them: it lowers the balance and is no loss.

export const DAYS = ["Pzt", "Sal", "Çar", "Per", "Cum", "Cmt", "Paz"];

// Türkiye keeps UTC+3 all year; the workbook's dates and hours are its.
const TR_OFFSET = 3 * 3600 * 1000;

export function trParts(when) {
  const d = new Date((typeof when === "number" ? when : Date.parse(when)) + TR_OFFSET);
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
const pnlOf = (t) => num(t.pnl) || 0, takenOf = (t) => num(t.taken) || 0;

// endOf is the moment a trade counts at: its exit's, or its entry's while it is open
// and where no exit was written down.
const moment = (iso) => Math.max(0, Date.parse(iso) || 0);
export const endOf = (t) => Math.max(moment(t.exitTime), moment(t.entryTime));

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

// rows computes the grey columns, the trade that ended first at the head. start is
// the balance the account began with. date, time and day are the entry's, as in the
// workbook; on is the day the trade counts on.
export function rows(trades, settings, start = settings.startBalance) {
  const sorted = trades.map((t) => ({ t, end: endOf(t) }))
    .sort((a, b) => a.end - b.end || moment(a.t.entryTime) - moment(b.t.entryTime) || a.t.id - b.t.id);
  const daily = new Map(), after = [start]; // after[i]: the balance once i of them had ended
  for (const x of sorted) {
    x.on = trParts(x.end).date;
    daily.set(x.on, (daily.get(x.on) || 0) + pnlOf(x.t));
    after.push(after.at(-1) + pnlOf(x.t) - takenOf(x.t));
  }
  // What the account was worth when the i-th was put on: the ones over by then.
  const before = (t, i) => {
    const at = moment(t.entryTime);
    let lo = 0, hi = i;
    while (lo < hi) {
      const mid = (lo + hi) >> 1;
      if (sorted[mid].end <= at) lo = mid + 1; else hi = mid;
    }
    return after[lo];
  };
  let peak = start, made = 0, lossRun = 0, winRun = 0;
  return sorted.map(({ t, end, on }, i) => {
    const risk = t.gone ? null : num(t.riskUsd), had = risk === null ? 0 : before(t, i), balance = after[i + 1];
    peak = Math.max(peak - takenOf(t), balance); // what was paid out has not been lost
    made += pnlOf(t);
    const r = t.gone ? null : resultR(t);
    const result = resultOf(r, settings.breakevenR);
    if (result) {
      lossRun = result === "Loss" ? lossRun + 1 : 0;
      winRun = result === "Win" ? winRun + 1 : 0;
    }
    return {
      t, no: i + 1, ...trParts(t.entryTime), end, on,
      session: sessionOf(t, settings.lists?.session),
      overnight: overnightOf(t),
      planRR: planRR(t),
      r, result,
      mae: moveR(t, t.maePrice),
      mfe: moveR(t, t.mfePrice),
      riskPct: had > 0 ? risk / had : null,
      balance, made,
      dailyPnl: daily.get(on),
      dd: balance / peak - 1,
      lossRun: result ? lossRun : null,
      winRun: result ? winRun : null,
    };
  });
}

/* ── the balance chart ──────────────────────────────────────────────── */

// ended is the journal's trades that are over, the last one first, each with the
// moment it ended. The backtest book is left out.
export function ended(trades) {
  return (trades || []).filter((t) => t.book !== "backtest" && !t.gone && !isOpen(t)).map((t) => ({ t, end: endOf(t) }))
    .sort((a, b) => b.end - a.end || b.t.id - a.t.id);
}

// latestAccount is the account traded last (the backtest book left out): the one
// a balance is drawn for when there are several, since balances of different
// accounts do not add up.
export function latestAccount(trades) {
  let best = null;
  for (const t of trades || []) {
    if (t.book === "backtest" || !t.account) continue;
    if (!best || endOf(t) > endOf(best)) best = t;
  }
  return best ? best.account : null;
}

// equityDays folds computed rows (as rows() returns them) into the days something
// ended on, for the balance chart: the balance the day closed on, what it made (null
// when none of its trades has a K/Z), what was paid out of it, its worst drawdown from
// the peak after any of its trades, and its trade count. Days nothing happened on are
// left out: the chart steps from one trading day to the next.
export function equityDays(rs) {
  const days = [];
  for (const x of rs) {
    let d = days.at(-1);
    if (!d || d.date !== x.on) {
      d = { date: x.on, balance: x.balance, made: x.made, pnl: null, taken: 0, dd: x.dd, n: 0 };
      days.push(d);
    }
    const pnl = num(x.t.pnl);
    if (pnl !== null) d.pnl = (d.pnl || 0) + pnl;
    d.taken += takenOf(x.t);
    d.balance = x.balance;
    d.made = x.made;
    d.dd = Math.min(d.dd, x.dd);
    if (!x.t.gone) d.n++;
  }
  return days;
}

// totalDays is equityDays for several accounts together. Their balances do not
// add up but what they made does, so the days run from nothing, and dd is how far
// in money the sum had fallen from its best. A payout is no part of it.
export function totalDays(rs) {
  let best = 0;
  return equityDays(rs.filter((x) => x.t.gone !== "payout")).map((d) => {
    best = Math.max(best, d.made);
    return { ...d, balance: d.made, dd: d.made - best };
  });
}

// accountBook lists the journal's accounts for their tabs: the running demos and
// every account a trade was filed under, the one traded last first. books are
// the demos' (/api/demo), by name; asked is one of them that has to be there though
// nothing of it is kept in the Journal.
export function accountBook(trades, books = {}, asked = "") {
  const by = new Map();
  const at = (name) => by.get(name) || by.set(name, { name, n: 0, pnl: null, taken: 0, last: 0, state: books[name]?.state || "" }).get(name);
  for (const [name, b] of Object.entries(books)) if (name === asked || (b.state === "open" && b.maxLimit > 0)) at(name);
  for (const t of trades) {
    if (t.book === "backtest" || !t.account) continue;
    const a = at(t.account), pnl = num(t.pnl);
    if (!t.gone) a.n++;
    if (pnl !== null) a.pnl = (a.pnl || 0) + pnl;
    a.taken += takenOf(t);
    a.last = Math.max(a.last, endOf(t));
  }
  // One just started has no trade to be dated by, and is what is looked for.
  return [...by.values()].sort((a, b) => (a.last && b.last ? b.last - a.last : a.last ? 1 : b.last ? -1 : 0));
}

/* ── the calendar ───────────────────────────────────────────────────── */

// dayTotals folds computed rows into the Türkiye days they count on: what each day
// made in dollars (only trades with a K/Z count; null when none had one) and in
// R, its trades, wins, losses and breakevens, the open ones and the closed
// ones without an R, whether a rule was broken or a lesson written, and the
// balance it closed on. One opened earlier counts on the day it ended, and a payout
// is in the balance alone: it makes no day of its own.
export function dayTotals(rs) {
  const days = new Map();
  for (const x of rs) {
    let d = days.get(x.on);
    if (x.t.gone === "payout") {
      if (d) d.balance = x.balance;
      continue;
    }
    if (!d) {
      d = { date: x.on, pnl: null, r: 0, scored: 0, n: 0, wins: 0, losses: 0, be: 0, open: 0, noR: 0, broke: false, noted: false, balance: null };
      days.set(x.on, d);
    }
    const pnl = num(x.t.pnl);
    if (pnl !== null) d.pnl = (d.pnl || 0) + pnl;
    d.balance = x.balance;
    if (x.t.gone) continue;
    d.n++;
    if (x.r !== null && x.r !== undefined) { d.r += x.r; d.scored++; }
    if (x.result === "Win") d.wins++;
    else if (x.result === "Loss") d.losses++;
    else if (x.result === "BE") d.be++;
    else if (isOpen(x.t)) d.open++;
    else d.noR++;
    if (x.t.rulesOk === "Hayır") d.broke = true;
    if (x.t.lesson || x.t.note) d.noted = true;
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
    let pnl = null, r = 0, scored = 0, n = 0;
    for (let i = 0; i < 7; i++) {
      const d = new Date(start + (w * 7 + i) * 86400e3);
      const date = `${d.getUTCFullYear()}-${pad(d.getUTCMonth() + 1)}-${pad(d.getUTCDate())}`;
      const inMonth = d.getUTCMonth() === m - 1;
      const day = days.get(date) || null;
      if (day && inMonth) {
        if (day.pnl !== null) pnl = (pnl || 0) + day.pnl;
        r += day.r;
        scored += day.scored;
        n += day.n;
      }
      cells.push({ date, dom: d.getUTCDate(), inMonth, weekend: i >= 5, day });
    }
    // A week wholly in the next month is not drawn: a February that
    // starts on a Monday is four weeks.
    if (w >= 4 && !cells.some((c) => c.inMonth)) break;
    weeks.push({ cells, pnl, r, scored, n });
  }
  return weeks;
}

// monthTotals sums a month's days for the strip above the calendar.
export function monthTotals(month, days) {
  const t = { pnl: null, r: 0, scored: 0, n: 0, wins: 0, losses: 0, be: 0, open: 0, noR: 0, best: null, worst: null, tradingDays: 0 };
  for (const d of days.values()) {
    if (!d.date.startsWith(month)) continue;
    if (d.n) t.tradingDays++;
    t.n += d.n; t.wins += d.wins; t.losses += d.losses; t.be += d.be; t.r += d.r; t.scored += d.scored;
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
    noR: rs.filter((x) => x.r === null && !x.t.gone && !isOpen(x.t)).length,
    win: wins.length, loss: losses.length, be: scored.filter((x) => x.result === "BE").length,
    winRate: rate(scored),
    avgWin: mean(wins.map((x) => x.r)), avgLoss: mean(losses.map((x) => x.r)),
    expectancy: mean(R), totalR: R.length ? sum(R) : null,
    pf: neg > 0 ? pos / neg : null,
    best: R.length ? Math.max(...R) : null, worst: R.length ? Math.min(...R) : null,
    maxLossRun: Math.max(0, ...scored.map((x) => x.lossRun || 0)),
    maxWinRun: Math.max(0, ...scored.map((x) => x.winRun || 0)),
    rulesShare: ruled.length + broke.length ? ruled.length / (ruled.length + broke.length) : null,
    winRateRuled: rate(ruled), winRateBroke: rate(broke),
  };
}

// ruled is whether a demo is held to a firm's rules (its book in /api/demo).
export const ruled = (book) => !!book && (book.maxLimit > 0 || book.dayLimit > 0 || book.target > 0);

// standOf is how such a demo stands, in Hesap durumu's words. The server weighed it at
// every price, by the firm's own day and floor; its closed trades alone cannot say.
const standOf = (book) => (book.state === "failed" ? (book.reason === "daily" ? "Günlük limit aşıldı" : "Drawdown limiti aşıldı")
  : book.state === "passed" ? "Kâr hedefi tamam" : book.state === "left" ? "Bırakıldı" : "Devam");

// account is the İstatistik sheet's Hesap durumu: the balance against the firm's
// rules. book is the demo's when the rows are all of one, held to a firm's.
export function account(rs, settings, start = settings.startBalance, book = null) {
  const total = sum(rs.map((x) => pnlOf(x.t))), taken = sum(rs.map((x) => takenOf(x.t)));
  const balance = start + total - taken;
  const maxDD = rs.length ? Math.min(0, ...rs.map((x) => x.dd)) : 0;
  const days = new Map(rs.filter((x) => num(x.t.pnl) !== null).map((x) => [x.on, x.dailyPnl]));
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
  if (book) status = standOf(book);
  return {
    start, total, taken, balance, ret: total / start,
    // A balance below zero is no drawdown but a start too small for these
    // trades: a 10,000 $ start under a 100,000 $ account's trades drew
    // −113.9%.
    belowZero: rs.some((x) => x.balance < 0),
    target, toTarget: Math.max(0, target - total),
    maxDD, toDDLimit: !(settings.maxDrawdown > 0) ? null : book?.floor ? (balance - book.floor) / start : settings.maxDrawdown + lastDD,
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
