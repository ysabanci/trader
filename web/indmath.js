// Indicator maths and the catalogue the chart offers.
//
// Pure functions over bar arrays and no DOM, so they are tested on their own:
//
//   deno run --allow-read web/tests/indicators_test.js
//
// Every series comes back as long as its input, NaN where the indicator is not
// defined yet (or not at all, as at a flat stochastic range) — the chart simply
// leaves those points out. Where a definition has more than one convention the
// one TradingView uses is taken, since that is the number a trader compares
// against: Wilder smoothing for RSI and ATR, SMA-seeded EMAs.

import { nyOffsetHours } from "./sessions.js";

/* ── inputs ─────────────────────────────────────────────────────────── */

export const closes = (bars) => bars.map((b) => b.close);

// source picks the price an average or oscillator is computed from.
export function source(bars, src = "close") {
  switch (src) {
    case "open": return bars.map((b) => b.open);
    case "high": return bars.map((b) => b.high);
    case "low": return bars.map((b) => b.low);
    case "hl2": return bars.map((b) => (b.high + b.low) / 2);
    case "hlc3": return bars.map((b) => (b.high + b.low + b.close) / 3);
    case "ohlc4": return bars.map((b) => (b.open + b.high + b.low + b.close) / 4);
    default: return closes(bars);
  }
}

const nan = (n) => new Array(n).fill(NaN);

/* ── averages ───────────────────────────────────────────────────────── */

// sma is NaN wherever its window holds a NaN, so chained indicators (a %D of
// a %K that starts late) and gaps both come out right.
export function sma(xs, n) {
  const out = nan(xs.length);
  let sum = 0, bad = 0;
  for (let i = 0; i < xs.length; i++) {
    if (Number.isFinite(xs[i])) sum += xs[i]; else bad++;
    if (i >= n) {
      if (Number.isFinite(xs[i - n])) sum -= xs[i - n]; else bad--;
    }
    if (i >= n - 1 && bad === 0) out[i] = sum / n;
  }
  return out;
}

// seeded runs a recursive average from the first n defined values, seeded with
// their mean. A NaN after the seed holds the previous value rather than ending
// the line: a missing tick is not a reason to restart a 200-bar average.
function seeded(xs, n, step) {
  const out = nan(xs.length);
  let start = 0;
  while (start < xs.length && !Number.isFinite(xs[start])) start++;
  if (xs.length - start < n) return out;
  let seed = 0;
  for (let i = start; i < start + n; i++) seed += xs[i];
  out[start + n - 1] = seed / n;
  for (let i = start + n; i < xs.length; i++) {
    out[i] = Number.isFinite(xs[i]) ? step(out[i - 1], xs[i]) : out[i - 1];
  }
  return out;
}

export function ema(xs, n) {
  const k = 2 / (n + 1);
  return seeded(xs, n, (prev, x) => (x - prev) * k + prev);
}

// rma is Wilder's average, the smoothing of RSI and ATR: an EMA with 1/n.
export function rma(xs, n) {
  return seeded(xs, n, (prev, x) => (prev * (n - 1) + x) / n);
}

export function wma(xs, n) {
  const out = nan(xs.length);
  const denom = (n * (n + 1)) / 2;
  for (let i = n - 1; i < xs.length; i++) {
    let s = 0;
    for (let j = 0; j < n; j++) s += xs[i - j] * (n - j);
    if (Number.isFinite(s)) out[i] = s / denom;
  }
  return out;
}

/* ── bands ──────────────────────────────────────────────────────────── */

// bollinger uses the population deviation, as TradingView does.
export function bollinger(xs, n, k) {
  const mid = sma(xs, n);
  const up = nan(xs.length), low = nan(xs.length);
  for (let i = n - 1; i < xs.length; i++) {
    if (!Number.isFinite(mid[i])) continue;
    let ss = 0;
    for (let j = i - n + 1; j <= i; j++) ss += (xs[j] - mid[i]) ** 2;
    const sd = Math.sqrt(ss / n);
    up[i] = mid[i] + k * sd;
    low[i] = mid[i] - k * sd;
  }
  return { mid, up, low };
}

export function trueRange(bars) {
  return bars.map((b, i) => {
    if (i === 0) return b.high - b.low;
    const pc = bars[i - 1].close;
    return Math.max(b.high - b.low, Math.abs(b.high - pc), Math.abs(b.low - pc));
  });
}

export function donchian(bars, n) {
  const up = nan(bars.length), low = nan(bars.length), mid = nan(bars.length);
  for (let i = n - 1; i < bars.length; i++) {
    let hi = -Infinity, lo = Infinity;
    for (let j = i - n + 1; j <= i; j++) {
      if (bars[j].high > hi) hi = bars[j].high;
      if (bars[j].low < lo) lo = bars[j].low;
    }
    up[i] = hi; low[i] = lo; mid[i] = (hi + lo) / 2;
  }
  return { up, mid, low };
}

// keltner: an EMA of the close with the EMA of the true range either side.
export function keltner(bars, n, mult) {
  const mid = ema(closes(bars), n);
  const range = ema(trueRange(bars), n);
  return {
    mid,
    up: mid.map((m, i) => m + mult * range[i]),
    low: mid.map((m, i) => m - mult * range[i]),
  };
}

/* ── days ───────────────────────────────────────────────────────────── */

// dayKey numbers the trading day a bar belongs to.
//   utc   midnight UTC — crypto's day
//   ny0   midnight New York — the ICT "true day" open
//   ny17  17:00 New York — the forex and metals rollover, the broker's day
export function dayKey(t, anchor = "utc") {
  if (anchor === "utc") return Math.floor(t / 86400);
  const shift = nyOffsetHours(t) * 3600 + (anchor === "ny17" ? 7 * 3600 : 0);
  return Math.floor((t + shift) / 86400);
}

// vwap restarts at each day boundary. Without volume (forex from the public
// feeds) there is nothing to weight by, and the line is left out rather than
// drawn as something it is not.
export function vwap(bars, anchor = "utc") {
  const out = nan(bars.length);
  let pv = 0, vol = 0, key = null;
  bars.forEach((b, i) => {
    const k = dayKey(b.time, anchor);
    if (k !== key) { key = k; pv = 0; vol = 0; }
    const typical = (b.high + b.low + b.close) / 3;
    pv += typical * (b.volume || 0);
    vol += b.volume || 0;
    out[i] = vol > 0 ? pv / vol : NaN;
  });
  return out;
}

// adr is the average daily range over the n days completed before each bar's
// day, beside how far the day in progress has ranged so far — the pair a prop
// trader reads to judge how much move is left.
export function adr(bars, n, anchor = "ny17") {
  const avg = nan(bars.length), today = nan(bars.length);
  const ranges = []; // completed days, oldest first
  let key = null, hi = -Infinity, lo = Infinity;
  bars.forEach((b, i) => {
    const k = dayKey(b.time, anchor);
    if (k !== key) {
      if (key !== null) ranges.push(hi - lo);
      key = k; hi = -Infinity; lo = Infinity;
    }
    if (b.high > hi) hi = b.high;
    if (b.low < lo) lo = b.low;
    today[i] = hi - lo;
    if (ranges.length >= n) {
      let s = 0;
      for (let j = ranges.length - n; j < ranges.length; j++) s += ranges[j];
      avg[i] = s / n;
    }
  });
  return { adr: avg, today };
}

/* ── oscillators ────────────────────────────────────────────────────── */

export function rsi(xs, n) {
  const gain = nan(xs.length), loss = nan(xs.length);
  for (let i = 1; i < xs.length; i++) {
    const d = xs[i] - xs[i - 1];
    gain[i] = d > 0 ? d : 0;
    loss[i] = d < 0 ? -d : 0;
  }
  const up = rma(gain, n), down = rma(loss, n);
  return up.map((u, i) => {
    const d = down[i];
    if (!Number.isFinite(u) || !Number.isFinite(d)) return NaN;
    if (d === 0) return 100;
    if (u === 0) return 0;
    return 100 - 100 / (1 + u / d);
  });
}

export function macd(xs, fast, slow, signal) {
  const f = ema(xs, fast), s = ema(xs, slow);
  const line = f.map((v, i) => v - s[i]);
  const sig = ema(line, signal);
  return { macd: line, signal: sig, hist: line.map((v, i) => v - sig[i]) };
}

// stoch: %K is where the close sits in the last n bars' range, smoothed; %D
// is %K smoothed again. A range of zero has no position and is left undefined.
export function stoch(bars, n, smoothK, smoothD) {
  const raw = nan(bars.length);
  for (let i = n - 1; i < bars.length; i++) {
    let hi = -Infinity, lo = Infinity;
    for (let j = i - n + 1; j <= i; j++) {
      if (bars[j].high > hi) hi = bars[j].high;
      if (bars[j].low < lo) lo = bars[j].low;
    }
    if (hi > lo) raw[i] = (100 * (bars[i].close - lo)) / (hi - lo);
  }
  const k = sma(raw, smoothK);
  return { k, d: sma(k, smoothD) };
}

export function atr(bars, n) {
  return rma(trueRange(bars), n);
}

export function cci(bars, n) {
  const tp = bars.map((b) => (b.high + b.low + b.close) / 3);
  const ma = sma(tp, n);
  return tp.map((v, i) => {
    if (!Number.isFinite(ma[i])) return NaN;
    let md = 0;
    for (let j = i - n + 1; j <= i; j++) md += Math.abs(tp[j] - ma[i]);
    md /= n;
    return md === 0 ? 0 : (v - ma[i]) / (0.015 * md);
  });
}

/* ── catalogue ──────────────────────────────────────────────────────── */

export const GROUPS = ["Ortalamalar", "Bantlar", "Osilatörler", "Oynaklık"];

const SOURCE = {
  key: "source", label: "Kaynak", type: "select", def: "close",
  options: [["close", "Kapanış"], ["open", "Açılış"], ["high", "Yüksek"], ["low", "Düşük"],
    ["hl2", "(Y+D)/2"], ["hlc3", "(Y+D+K)/3"], ["ohlc4", "(A+Y+D+K)/4"]],
};
const num = (key, label, def, extra = {}) => ({ key, label, type: "number", def, min: 1, max: 2000, step: 1, ...extra });
const DAY = (def) => ({
  key: "anchor", label: "Gün başı", type: "select", def,
  options: [["ny17", "17:00 New York (forex)"], ["ny0", "00:00 New York"], ["utc", "00:00 UTC (kripto)"]],
});
const srcLabel = (p) => (p.source && p.source !== "close" ? ` ${p.source}` : "");

// Each entry: name (short, for the legend), title (what it is), group, pane —
// "main" over the candles or "sub" in a pane of its own — params, outputs and
// calc(bars, params) → {outputKey: values}. presets are the lengths offered
// for a second and third copy, so EMA, EMA, EMA becomes 20, 50, 200.
export const INDICATORS = {
  ema: {
    name: "EMA", title: "Üssel hareketli ortalama", group: "Ortalamalar", pane: "main",
    aliases: ["exponential moving average", "üssel", "ortalama", "ma"],
    params: [num("length", "Uzunluk", 20), SOURCE], presets: [20, 50, 200, 100, 9],
    outputs: [{ key: "v", label: "EMA", color: "--series-1", width: 1.5 }],
    label: (p) => `EMA ${p.length}${srcLabel(p)}`,
    calc: (b, p) => ({ v: ema(source(b, p.source), p.length) }),
  },
  sma: {
    name: "SMA", title: "Basit hareketli ortalama", group: "Ortalamalar", pane: "main",
    aliases: ["simple moving average", "basit", "ortalama", "ma"],
    params: [num("length", "Uzunluk", 50), SOURCE], presets: [50, 20, 200, 100],
    outputs: [{ key: "v", label: "SMA", color: "--series-3", width: 1.5 }],
    label: (p) => `SMA ${p.length}${srcLabel(p)}`,
    calc: (b, p) => ({ v: sma(source(b, p.source), p.length) }),
  },
  wma: {
    name: "WMA", title: "Ağırlıklı hareketli ortalama", group: "Ortalamalar", pane: "main",
    aliases: ["weighted moving average", "ağırlıklı", "ortalama", "ma"],
    params: [num("length", "Uzunluk", 20), SOURCE], presets: [20, 50],
    outputs: [{ key: "v", label: "WMA", color: "--series-7", width: 1.5 }],
    label: (p) => `WMA ${p.length}${srcLabel(p)}`,
    calc: (b, p) => ({ v: wma(source(b, p.source), p.length) }),
  },
  vwap: {
    name: "VWAP", title: "Hacim ağırlıklı ortalama fiyat", group: "Ortalamalar", pane: "main",
    aliases: ["volume weighted average price", "hacim ağırlıklı"],
    params: [DAY("utc")],
    outputs: [{ key: "v", label: "VWAP", color: "--series-6", width: 1.5 }],
    label: () => "VWAP",
    calc: (b, p) => ({ v: vwap(b, p.anchor) }),
  },
  bb: {
    name: "Bollinger", title: "Bollinger bantları", group: "Bantlar", pane: "main",
    aliases: ["bollinger bands", "bb", "bant", "standart sapma"],
    params: [num("length", "Uzunluk", 20), num("mult", "Sapma çarpanı", 2, { min: 0.1, max: 10, step: 0.1 }), SOURCE],
    outputs: [
      { key: "mid", label: "Orta", color: "--series-8", width: 1 },
      { key: "up", label: "Üst", color: "--series-8", width: 1, dash: true },
      { key: "low", label: "Alt", color: "--series-8", width: 1, dash: true },
    ],
    label: (p) => `BB ${p.length} ${p.mult}`,
    calc: (b, p) => bollinger(source(b, p.source), p.length, p.mult),
  },
  kc: {
    name: "Keltner", title: "Keltner kanalı", group: "Bantlar", pane: "main",
    aliases: ["keltner channel", "kanal"],
    params: [num("length", "Uzunluk", 20), num("mult", "ATR çarpanı", 2, { min: 0.1, max: 10, step: 0.1 })],
    outputs: [
      { key: "mid", label: "Orta", color: "--series-7", width: 1 },
      { key: "up", label: "Üst", color: "--series-7", width: 1, dash: true },
      { key: "low", label: "Alt", color: "--series-7", width: 1, dash: true },
    ],
    label: (p) => `KC ${p.length} ${p.mult}`,
    calc: (b, p) => keltner(b, p.length, p.mult),
  },
  dc: {
    name: "Donchian", title: "Donchian kanalı (en yüksek/en düşük)", group: "Bantlar", pane: "main",
    aliases: ["donchian channel", "kanal", "en yüksek", "en düşük", "range"],
    params: [num("length", "Uzunluk", 20)],
    outputs: [
      { key: "up", label: "Üst", color: "--series-2", width: 1 },
      { key: "mid", label: "Orta", color: "--series-2", width: 1, dash: true },
      { key: "low", label: "Alt", color: "--series-2", width: 1 },
    ],
    label: (p) => `DC ${p.length}`,
    calc: (b, p) => donchian(b, p.length),
  },
  rsi: {
    name: "RSI", title: "Göreceli güç endeksi", group: "Osilatörler", pane: "sub",
    aliases: ["relative strength index", "göreceli güç", "momentum"],
    params: [num("length", "Uzunluk", 14), SOURCE], presets: [14, 7, 21],
    outputs: [{ key: "v", label: "RSI", color: "--series-4", width: 1.5 }],
    levels: [70, 50, 30], range: [0, 100], precision: 2,
    label: (p) => `RSI ${p.length}${srcLabel(p)}`,
    calc: (b, p) => ({ v: rsi(source(b, p.source), p.length) }),
  },
  macd: {
    name: "MACD", title: "Hareketli ortalama yakınsama/ıraksama", group: "Osilatörler", pane: "sub",
    aliases: ["moving average convergence divergence", "yakınsama", "ıraksama", "momentum"],
    params: [num("fast", "Hızlı", 12), num("slow", "Yavaş", 26), num("signal", "Sinyal", 9), SOURCE],
    outputs: [
      { key: "hist", label: "Histogram", type: "histogram", color: "--series-3", colorDown: "--series-5" },
      { key: "macd", label: "MACD", color: "--series-1", width: 1.5 },
      { key: "signal", label: "Sinyal", color: "--series-2", width: 1.5 },
    ],
    levels: [0],
    label: (p) => `MACD ${p.fast} ${p.slow} ${p.signal}`,
    calc: (b, p) => macd(source(b, p.source), p.fast, p.slow, p.signal),
  },
  stoch: {
    name: "Stoch", title: "Stokastik osilatör", group: "Osilatörler", pane: "sub",
    aliases: ["stochastic", "stokastik", "%k", "%d"],
    params: [num("length", "%K uzunluk", 14), num("smoothK", "%K yumuşatma", 3), num("smoothD", "%D", 3)],
    outputs: [
      { key: "k", label: "%K", color: "--series-1", width: 1.5 },
      { key: "d", label: "%D", color: "--series-2", width: 1.5 },
    ],
    levels: [80, 50, 20], range: [0, 100], precision: 2,
    label: (p) => `Stoch ${p.length} ${p.smoothK} ${p.smoothD}`,
    calc: (b, p) => stoch(b, p.length, p.smoothK, p.smoothD),
  },
  cci: {
    name: "CCI", title: "Emtia kanal endeksi", group: "Osilatörler", pane: "sub",
    aliases: ["commodity channel index", "kanal endeksi"],
    params: [num("length", "Uzunluk", 20)],
    outputs: [{ key: "v", label: "CCI", color: "--series-6", width: 1.5 }],
    levels: [100, 0, -100], precision: 2,
    label: (p) => `CCI ${p.length}`,
    calc: (b, p) => ({ v: cci(b, p.length) }),
  },
  atr: {
    name: "ATR", title: "Ortalama gerçek aralık", group: "Oynaklık", pane: "sub",
    aliases: ["average true range", "gerçek aralık", "volatilite", "oynaklık", "stop"],
    params: [num("length", "Uzunluk", 14)],
    outputs: [{ key: "v", label: "ATR", color: "--series-5", width: 1.5 }],
    label: (p) => `ATR ${p.length}`,
    calc: (b, p) => ({ v: atr(b, p.length) }),
  },
  adr: {
    name: "ADR", title: "Ortalama günlük aralık ve bugünkü aralık", group: "Oynaklık", pane: "sub",
    aliases: ["average daily range", "günlük aralık", "volatilite", "oynaklık", "prop"],
    params: [num("length", "Gün", 14, { max: 250 }), DAY("ny17")],
    outputs: [
      { key: "adr", label: "ADR", color: "--series-2", width: 1.5 },
      { key: "today", label: "Bugün", color: "--series-8", width: 1 },
    ],
    label: (p) => `ADR ${p.length}`,
    calc: (b, p) => adr(b, p.length, p.anchor),
  },
};

// defaultParams gives a new copy its defaults, taking the next preset length
// not already on the chart so a second EMA is not a duplicate of the first.
export function defaultParams(type, existing = []) {
  const def = INDICATORS[type];
  const p = Object.fromEntries(def.params.map((x) => [x.key, x.def]));
  if (def.presets) {
    const used = new Set(existing.filter((i) => i.type === type).map((i) => i.params.length));
    const next = def.presets.find((n) => !used.has(n));
    if (next !== undefined) p.length = next;
  }
  return p;
}

// cleanParams keeps a stored or typed set of params inside what each accepts,
// so a hand-edited value can never reach the maths as 0 or NaN.
export function cleanParams(type, params = {}) {
  const def = INDICATORS[type];
  const out = {};
  for (const x of def.params) {
    let v = params[x.key];
    if (x.type === "select") {
      out[x.key] = x.options.some(([k]) => k === v) ? v : x.def;
      continue;
    }
    v = Number(v);
    if (!Number.isFinite(v)) v = x.def;
    v = Math.min(x.max, Math.max(x.min, v));
    if (x.step >= 1) v = Math.round(v);
    out[x.key] = v;
  }
  return out;
}

// fold makes search forgiving about case and Turkish letters: "göreceli",
// "goreceli" and "GÖRECELİ" all find RSI.
export function fold(s) {
  return String(s).toLocaleLowerCase("tr")
    .replace(/ı/g, "i").replace(/ğ/g, "g").replace(/ü/g, "u").replace(/ş/g, "s").replace(/ö/g, "o").replace(/ç/g, "c")
    .normalize("NFD").replace(/[̀-ͯ]/g, "");
}

// matchScore ranks an entry against a folded query: 0 when its name starts
// with it, 1 when it appears anywhere in the name, title or aliases, null for
// no match. Shared with the switches (volume) so one list can be ranked.
export function matchScore(q, name, words = []) {
  if (!q) return 0;
  if (fold(name).startsWith(q)) return 0;
  return fold([name, ...words].join(" ")).includes(q) ? 1 : null;
}

// searchIndicators lists the catalogue entries matching a query, names that
// start with it first, as [type, def, score].
export function searchIndicators(query) {
  const q = fold(query.trim());
  const scored = [];
  for (const [type, def] of Object.entries(INDICATORS)) {
    const score = matchScore(q, def.name, [type, def.title, ...(def.aliases || [])]);
    if (score === null) continue;
    scored.push([type, def, type.startsWith(q) ? 0 : score]);
  }
  return scored.sort((a, b) => a[2] - b[2]);
}

// migrateLegacy turns the old fixed menu's stored keys into catalogue entries.
// The old menu gave each EMA its own colour; they keep it.
export function migrateLegacy(keys) {
  const map = {
    ema20: ["ema", { length: 20 }, {}], ema50: ["ema", { length: 50 }, { v: "--series-2" }], ema200: ["ema", { length: 200 }, { v: "--series-4" }],
    sma50: ["sma", { length: 50 }, {}], vwap: ["vwap", {}, {}], bb: ["bb", { length: 20, mult: 2 }, {}],
  };
  return (keys || []).filter((k) => map[k]).map((k) => ({ type: map[k][0], params: cleanParams(map[k][0], map[k][1]), colors: map[k][2] }));
}
