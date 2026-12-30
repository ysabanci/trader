// The sums over the demos run under a firm's rules: where the running one
// stands against its limits, and what the ended ones add up to — by firm, the
// passed against the failed, why they failed and what they would have cost.
// Nothing here touches the page (demotrials.js and trialstats.js draw it).

const DAY = 86400e3;
const clamp = (v) => Math.max(0, Math.min(1, v));

// standing is what equity leaves of each limit and of the target, null for one
// the phase does not have. The target counts what has been closed: a profit
// still open passes nothing. best is the highest equity the page has seen since
// the server last said where the floors are: one that trails it live has gone up
// with it (prop.MaxFloor).
export function standing(view, equity, best = equity) {
  const a = view.account, t = view.trial, limits = a.rules;
  const room = (floor, limit) => (floor === null || floor === undefined ? null
    : { floor, limit, left: equity - floor, used: clamp(1 - (equity - floor) / limit) });
  // The target is measured like the limits, by the net worth: what is left to it
  // goes with an open trade. The firm counts it once the trade is closed.
  const target = t.progress.target, made = equity - a.start, limit = limits.initialBalance * limits.maxLossPct / 100;
  const climbed = limits.trailStopsAtInitial ? Math.min(best - limit, limits.initialBalance) : best - limit;
  return {
    day: room(t.dayFloor, t.dayStart - t.dayFloor),
    most: room(limits.maxLossMode === "trailing_live" && t.maxFloor !== null ? Math.max(t.maxFloor, climbed) : t.maxFloor, limit),
    goal: target > 0 ? { target, made, left: Math.max(0, target - made), done: clamp(made / target) } : null,
  };
}

// priceOf is what a trial would have been bought for: a monthly price is paid
// again for each month begun until it ended.
export function priceOf(t, now = Date.now()) {
  if (!(t.price > 0)) return 0;
  const days = ((t.ended ? Date.parse(t.ended) : now) - Date.parse(t.created)) / DAY;
  return t.price * (t.priceMonthly ? Math.max(1, Math.ceil(days / 30)) : 1);
}

// costOfAll adds the prices up by currency, the largest first. A phase after
// the first comes with the one passed before it and has no price of its own;
// unknown counts the first phases whose firm shows none.
export function costOfAll(rows, now = Date.now()) {
  const by = {};
  let unknown = 0;
  for (const t of rows) {
    const v = priceOf(t, now);
    if (v > 0) by[t.priceCurrency] = (by[t.priceCurrency] || 0) + v;
    else if (t.unpriced) unknown++;
  }
  return { sums: Object.entries(by).sort((a, b) => b[1] - a[1]), unknown };
}

// byFirm groups the trials, the firm tried most first.
export function byFirm(rows) {
  const out = new Map();
  for (const t of rows) {
    if (!out.has(t.firm)) out.set(t.firm, { firm: t.firm, passed: 0, failed: 0, open: 0, left: 0, pnl: 0, rows: [] });
    const f = out.get(t.firm);
    f[t.state]++;
    f.pnl += t.pnl;
    f.rows.push(t);
  }
  return [...out.values()].sort((a, b) => b.rows.length - a.rows.length || a.firm.localeCompare(b.firm, "tr"));
}

// habits is how the trades of some trials were taken: every figure is over all
// their trades together, null where there is nothing to work it out from.
export function habits(rows) {
  const sum = (of) => rows.reduce((a, t) => a + (of(t) || 0), 0);
  const trades = sum((t) => t.trades), days = sum((t) => t.tradingDays), bare = sum((t) => t.noStop), stopped = trades - bare;
  return {
    n: rows.length, trades,
    risk: stopped > 0 ? sum((t) => (t.riskPct || 0) * (t.trades - (t.noStop || 0))) / stopped : null,
    perDay: days > 0 ? trades / days : null,
    winRate: trades > 0 ? sum((t) => t.wins) / trades : null,
    noStop: trades > 0 ? bare / trades : null,
    days: rows.length ? sum((t) => t.tradingDays) / rows.length : null,
  };
}

// ENOUGH is how many ended trials a side needs before the two are compared in
// words: under it the difference is as likely to be chance.
export const ENOUGH = 3;

// apart lists the habits (habits()) in which the failed and the passed stand
// well apart: by half as much again, or by ten points for a share.
export function apart(passed, failed) {
  if (passed.n < ENOUGH || failed.n < ENOUGH) return null;
  const ratio = (a, b) => a > 0 && b > 0 && Math.max(a, b) / Math.min(a, b) >= 1.5;
  return [
    ratio(passed.risk, failed.risk) ? "risk" : "", ratio(passed.perDay, failed.perDay) ? "perDay" : "",
    passed.noStop !== null && failed.noStop !== null && Math.abs(passed.noStop - failed.noStop) >= 0.1 ? "noStop" : "",
  ].filter(Boolean);
}

// whyFailed counts the limits the failed ones broke, how often one trade alone
// took half of it or more, and the symbols those trades were in.
export function whyFailed(rows) {
  const failed = rows.filter((t) => t.state === "failed");
  const share = (t) => { const limit = t.reason === "daily" ? t.dayLimit : t.maxLimit; return t.loss && limit > 0 ? -t.loss.pnl / limit : 0; };
  const symbols = new Map();
  for (const t of failed) if (t.loss) symbols.set(t.loss.symbol, (symbols.get(t.loss.symbol) || 0) + 1);
  return {
    n: failed.length,
    daily: failed.filter((t) => t.reason === "daily").length,
    max: failed.filter((t) => t.reason === "max").length,
    single: failed.filter((t) => share(t) >= 0.5).length,
    symbols: [...symbols].sort((a, b) => b[1] - a[1]),
    share,
  };
}

// linePoints places a trial's profit curve in a w × h box whose top edge is the
// phase's target and bottom edge its overall limit, so that one line can be
// held against another; what goes past an edge widens the box.
export function linePoints(t, w, h) {
  const c = t.curve?.length > 1 ? t.curve : [0, t.pnl || 0];
  const top = Math.max(t.target || 0, ...c), bottom = Math.min(-(t.maxLimit || 0), ...c);
  const y = (v) => (top === bottom ? h / 2 : (top - v) / (top - bottom) * h);
  return { points: c.map((v, i) => [i / (c.length - 1) * w, y(v)]), zero: y(0) };
}
