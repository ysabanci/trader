// Trading while the chart is played back: an account kept in the page and dealt
// on the bars that have been shown, so that a past day can be practised on
// without touching the demo. Nothing here touches the page or the server
// (demo.js shows it, and writes what came of it to the replay book).
//
// What was done is a log, each entry with the time of the bar it was done on;
// all the rest is worked out from the log and the bars (run). Going back drops
// what came after, so the account is always the one of that bar.
//
// A market order and a close deal at the close of the bar under the cursor, both
// ways at one price: candles have no bid and ask. An order, a stop and a target
// are tried on each bar that follows, as the server does with the candles it was
// not there for (internal/demo/bars.go).

import { follow } from "./follow.js";
import { marginOf, enough, mostLots } from "./margin.js";

const up = (p) => p.side !== "short";
const round2 = (v) => Math.round(v * 100) / 100;
const iso = (bar) => new Date(bar.time * 1000).toISOString();

// worth is what lots of p make at price with its commission off, as the demo
// reckons it.
const worth = (p, price, lots) => ((price - p.entry) * (up(p) ? 1 : -1) * p.contract * p.rate - p.fee) * lots;

// reached says a price stands at a level or beyond it, on p's losing side.
const reached = (p, price, level) => (up(p) ? price <= level : price >= level);

// filledAt is where a bar filled a waiting order, null where it did not: at the
// order's price, or at the bar's open where the market had jumped past it.
export function filledAt(o, bar) {
  const falls = up(o) === (o.type === "limit"); // it waits under the price
  if (falls) return bar.low <= o.price ? Math.min(o.price, bar.open) : null;
  return bar.high >= o.price ? Math.max(o.price, bar.open) : null;
}

// endedIn is how a bar ended an open position, null while it did not. A bar does
// not tell which of a stop and a target it met first: the stop is taken, as the
// one that flatters nobody. Its open is the one price known to come first.
export function endedIn(p, bar) {
  const worst = up(p) ? bar.low : bar.high, best = up(p) ? bar.high : bar.low;
  if (p.stop > 0 && reached(p, bar.open, p.stop)) return { price: bar.open, outcome: "stop" };
  if (p.target > 0 && reached(p, p.target, bar.open)) return { price: bar.open, outcome: "target" };
  if (p.stop > 0 && reached(p, worst, p.stop)) return { price: p.stop, outcome: "stop" };
  if (p.target > 0 && reached(p, p.target, best)) return { price: p.target, outcome: "target" };
  return null;
}

// endedAfterFill is endedIn for the bar an order was filled in, of which only a
// part came after the fill: its close, and for a limit order, which the price
// went through, how far it went on.
function endedAfterFill(p, type, bar) {
  const far = type === "limit" ? (up(p) ? bar.low : bar.high) : bar.close;
  if (p.stop > 0 && reached(p, far, p.stop)) return { price: up(p) ? Math.min(p.stop, p.entry) : Math.max(p.stop, p.entry), outcome: "stop" };
  if (p.target > 0 && reached(p, p.target, bar.close)) return { price: up(p) ? Math.max(p.target, p.entry) : Math.min(p.target, p.entry), outcome: "target" };
  return null;
}

// followedIn moves a stop that follows the price after a bar's best one, which the
// bar was held to the old stop for first. A bar that ended past where that put the
// stop went through it on the way back: it ended the position there.
function followedIn(p, bar) {
  const best = up(p) ? bar.high : bar.low, { stop, evenAt } = follow(p, best);
  if (stop === p.stop && evenAt === p.evenAt) return null;
  Object.assign(p, { stop, evenAt });
  if (!reached(p, bar.close, stop)) return null;
  stretch(p, best);
  return { price: stop, outcome: "stop" };
}

function stretch(p, ...prices) {
  p.mae = up(p) ? Math.min(p.mae, ...prices) : Math.max(p.mae, ...prices);
  p.mfe = up(p) ? Math.max(p.mfe, ...prices) : Math.min(p.mfe, ...prices);
}

function open(s, o, price, bar, lot) {
  const p = {
    id: o.id, practice: true, symbol: lot.symbol, side: o.side, lots: o.lots, entry: price, entryTime: iso(bar),
    stop: o.stop, target: o.target, firstStop: o.stop, contract: lot.contract, rate: lot.rate, fee: lot.fee(price),
    mae: price, mfe: price, closedLots: 0, closedSum: 0, realized: 0, of: s.balance,
  };
  s.positions.push(p);
  return p;
}

function close(s, p, lots, price, bar, outcome) {
  const part = lots > 0 && lots < p.lots * (1 - 1e-9), booked = round2(worth(p, price, part ? lots : p.lots));
  s.balance = round2(s.balance + booked);
  if (part) {
    p.lots = +(p.lots - lots).toFixed(8);
    p.closedLots += lots;
    p.closedSum += price * lots;
    p.realized = round2(p.realized + booked);
    return p;
  }
  stretch(p, price);
  const all = +(p.lots + p.closedLots).toFixed(8);
  s.positions = s.positions.filter((x) => x !== p);
  const done = { ...p, lots: all, exit: (p.closedSum + price * p.lots) / all, exitTime: iso(bar), outcome, pnl: round2(p.realized + booked) };
  s.history.unshift(done);
  return done;
}

// tied is the margin that what is open ties up, of the equity there is at price.
const tied = (s, lot) => s.positions.reduce((sum, p) => sum + marginOf(lot, lot.lever, p.entry, p.lots), 0);
const equity = (s, price) => s.positions.reduce((sum, p) => sum + worth(p, price, p.lots), s.balance);

// tell keeps what the bars did on their own, for the page to say.
const tell = (s, bar, what, p) => s.told.push({ time: bar.time, what, p });

function onBar(s, bar, lot) {
  for (const p of s.positions) {
    const end = endedIn(p, bar) || followedIn(p, bar);
    if (end) tell(s, bar, end.outcome, close(s, p, 0, end.price, bar, end.outcome));
    else stretch(p, bar.low, bar.high);
  }
  const waiting = s.orders;
  s.orders = [];
  for (const o of waiting) {
    const at = filledAt(o, bar);
    if (at === null) { s.orders.push(o); continue; }
    if (!enough(equity(s, at) - tied(s, lot), marginOf(lot, lot.lever, at, 1), o.lots)) { tell(s, bar, "short", o); continue; }
    const p = open(s, o, at, bar, lot);
    tell(s, bar, "fill", { ...p, type: o.type });
    const end = endedAfterFill(p, o.type, bar);
    if (end) tell(s, bar, end.outcome, close(s, p, 0, end.price, bar, end.outcome));
    else stretch(p, bar.close);
  }
}

// far is how far a position's stop stands behind price, and oneR where it is ahead by
// what its first stop risked, 0 for one whose first stop was not on the losing side.
const far = (p, price) => +((price - p.stop) * (up(p) ? 1 : -1)).toPrecision(10);
const oneR = (p) => ((p.entry - p.firstStop) * (up(p) ? 1 : -1) > 0 && p.firstStop > 0 ? +(2 * p.entry - p.firstStop).toPrecision(10) : 0);

// DO is what each entry of the log does to the account at its bar.
const DO = {
  place(s, e, bar, lot) {
    if (e.type === "market") open(s, e, bar.close, bar, lot);
    else s.orders.push({ id: e.id, symbol: lot.symbol, side: e.side, type: e.type, lots: e.lots, price: e.price, stop: e.stop, target: e.target, created: iso(bar) });
  },
  move(s, e) { Object.assign(s.orders.find((o) => o.id === e.id) || {}, { price: e.price, stop: e.stop, target: e.target }); },
  cancel(s, e) { s.orders = s.orders.filter((o) => o.id !== e.id); },
  modify(s, e, bar) {
    const p = s.positions.find((x) => x.id === e.id);
    if (!p) return;
    const moved = e.stop !== p.stop;
    Object.assign(p, { stop: e.stop, target: e.target, firstStop: p.firstStop || e.stop });
    if (!(p.stop > 0)) Object.assign(p, { trail: 0, evenAt: 0 });
    else if (p.trail > 0 && moved) p.trail = far(p, bar.close);
  },
  follow(s, e, bar) {
    const p = s.positions.find((x) => x.id === e.id);
    if (!p) return;
    p.trail = !e.trail ? 0 : p.trail || far(p, bar.close);
    p.evenAt = !e.even ? 0 : p.evenAt || oneR(p);
  },
  close(s, e, bar) {
    const p = s.positions.find((x) => x.id === e.id);
    if (p) close(s, p, e.lots, bar.close, bar, "manual");
  },
};

// run is the account at the bar of time to: the log played over the bars since
// from. What stood before a bar meets it first; what was done on it comes after.
export function run({ log, bars, from, to, balance, lot }) {
  const s = { balance, positions: [], orders: [], history: [], told: [] };
  let k = 0;
  for (const bar of bars) {
    if (bar.time < from) continue;
    if (bar.time > to) break;
    if (bar.time > from) onBar(s, bar, lot);
    for (; k < log.length && log[k].time <= bar.time; k++) DO[log[k].do](s, log[k], bar, lot);
  }
  return s;
}

const WRONG = {
  longlimit: "buy limit fiyatın altında olmalı", longstop: "buy stop fiyatın üstünde olmalı",
  shortlimit: "sell limit fiyatın üstünde olmalı", shortstop: "sell stop fiyatın altında olmalı",
};

// practiceDesk is the account while the chart is played back, answering to the
// calls the demo's own desk does (demo.js). candles gives the chart's bars, at is
// the one under the cursor when it opens; lot is what a lot of the symbol is, its
// contract, rate, leverage and commission; say writes a price in a message.
export function practiceDesk({ balance, candles, at, lot, fees = null, say = String }) {
  const log = [];
  let from = candles()[at].time, cursor = from, ids = 0, now = null;
  const rerun = () => (now = run({ log, bars: candles(), from, to: cursor, balance, lot }));
  const bar = () => candles().findLast((b) => b.time <= cursor);
  const add = (what, e) => { log.push({ do: what, time: cursor, ...e }); return rerun(); };
  const position = (id) => {
    const p = now.positions.find((x) => x.id === id);
    if (!p) throw new Error("emir ya da pozisyon artık açık değil");
    return p;
  };
  const levels = (side, px, stop, target) => {
    if (side === "short") {
      if (stop > 0 && stop <= px) throw new Error(`short'ta SL fiyatın (${say(px)}) üstünde olmalı`);
      if (target > 0 && target >= px) throw new Error(`short'ta TP fiyatın (${say(px)}) altında olmalı`);
      return;
    }
    if (stop > 0 && stop >= px) throw new Error(`long'da SL fiyatın (${say(px)}) altında olmalı`);
    if (target > 0 && target <= px) throw new Error(`long'da TP fiyatın (${say(px)}) üstünde olmalı`);
  };
  const waits = (side, type, price, stop, target) => {
    if (!(price > 0)) throw new Error("bekleyen emir için fiyat gerekli");
    const px = bar().close;
    if ((side !== "short") === (type === "limit") ? price >= px : price <= px) throw new Error(WRONG[side + type]);
    levels(side, price, stop, target);
  };
  rerun();
  return {
    place({ side, type, lots, price = 0, stop = 0, target = 0 }) {
      if (!(lots > 0) || lots > 1e6) throw new Error("lot sıfırdan büyük olmalı");
      if (type === "market") levels(side, bar().close, stop, target);
      else waits(side, type, price, stop, target);
      // An order that waits is held to all the equity: what is open now may be closed by
      // the time it fills, which is when it is asked again.
      const px = bar().close, atOnce = type === "market", has = equity(now, px) - (atOnce ? tied(now, lot) : 0);
      const takes = marginOf(lot, lot.lever, atOnce ? px : price, 1);
      if (!enough(has, takes, lots)) throw new Error(`teminat yetmiyor: en çok ${mostLots(has, takes)} lot açılabilir`);
      const id = ++ids;
      add("place", { id, side, type, lots, price, stop, target });
      return now.positions.find((p) => p.id === id) || now.orders.find((o) => o.id === id);
    },
    move(id, { price, stop = 0, target = 0 }) {
      const o = now.orders.find((x) => x.id === id);
      if (!o) throw new Error("emir ya da pozisyon artık açık değil");
      waits(o.side, o.type, price, stop, target);
      add("move", { id, price, stop, target });
    },
    cancel(id) { add("cancel", { id }); },
    modify(id, change) {
      const p = position(id), { stop = p.stop, target = p.target } = change;
      levels(p.side, bar().close, stop, target);
      add("modify", { id, stop, target });
    },
    follow(id, { trail = false, even = false }) {
      const p = position(id);
      if ((trail || even) && !(p.stop > 0)) throw new Error("önce SL koy: takip onun uzaklığından başlar");
      if (even && !p.evenAt && !oneR(p)) throw new Error("1R ilk stop'tan ölçülür; bu pozisyonun ilk stop'u zarar tarafında değildi");
      add("follow", { id, trail, even });
    },
    close(id, lots = 0) {
      position(id);
      add("close", { id, lots });
      return now.history.find((p) => p.id === id) || now.positions.find((p) => p.id === id);
    },
    closeAll() {
      const open = now.positions.map((p) => p.id), was = now.balance;
      for (const id of open) add("close", { id, lots: 0 });
      return { closed: open.length, pnl: round2(now.balance - was), left: [] };
    },
    // go moves the cursor to the bar of time to. Forward, it answers with what the
    // bars did meanwhile; back, with how many entries of the log went with them.
    go(to) {
      const was = cursor;
      cursor = to;
      from = Math.min(from, to);
      let undone = 0;
      while (log.length && log.at(-1).time > to) { log.pop(); undone++; }
      rerun();
      return { undone, told: now.told.filter((t) => t.time > was) };
    },
    price: () => bar().close,
    view: () => ({
      account: { id: 0, name: "Geri oynatma", state: "open", start: balance, balance: now.balance, rules: null },
      positions: now.positions, orders: now.orders, history: now.history, margin: tied(now, lot),
      demos: [], starts: {}, books: {}, fees, passed: 0, failed: 0,
    }),
    // finish closes what is open at the cursor's price and gives back the trades of
    // the session, the first one first.
    finish() {
      this.closeAll();
      return now.history.toReversed();
    },
  };
}

// asTrade is a finished trade as the replay book keeps it: what "İşlem kaydet"
// writes during a replay, with the excursions it would have to be told. Its R is
// measured from the first stop, one on the losing side of the entry.
export function asTrade(p, interval) {
  const dir = up(p) ? 1 : -1, unit = p.firstStop > 0 ? (p.entry - p.firstStop) * dir : 0;
  const risk = unit > 0 && p.of > 0 ? unit * p.contract * p.rate * p.lots / p.of * 100 : 0;
  return {
    id: 0, book: "backtest", symbol: p.symbol, interval, side: p.side, setup: "", note: "", lots: p.lots,
    entryTime: p.entryTime, entryPrice: p.entry, stopPrice: unit > 0 ? p.firstStop : 0, targetPrice: p.target || 0,
    outcome: p.outcome, exitTime: p.exitTime, exitPrice: p.exit, maePrice: p.mae, mfePrice: p.mfe,
    mfeR: unit > 0 ? round2((p.mfe - p.entry) * dir / unit) : null, riskPct: risk <= 100 ? round2(risk) : 0,
  };
}
