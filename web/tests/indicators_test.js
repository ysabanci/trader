// deno run --allow-read web/tests/indicators_test.js
//
// Each indicator is checked two ways: against values that can be worked out
// by hand, and against a deliberately naive second implementation — loops
// that recompute everything from scratch — over a few thousand random bars.
import {
  sma, ema, rma, wma, bollinger, rsi, macd, stoch, atr, cci, donchian, keltner, vwap, adr,
  dayKey, trueRange, defaultParams, cleanParams, searchIndicators, migrateLegacy, fold, matchScore, INDICATORS,
} from "../indmath.js";

let failed = 0;
const check = (name, ok, detail = "") => {
  if (!ok) { failed++; console.log(`✗ ${name} ${detail}`); }
};
const close = (a, b, eps = 1e-9) => (Number.isNaN(a) && Number.isNaN(b)) || Math.abs(a - b) <= eps * Math.max(1, Math.abs(b));
const same = (name, got, want, eps) => {
  if (got.length !== want.length) return check(name, false, `uzunluk ${got.length} ≠ ${want.length}`);
  for (let i = 0; i < want.length; i++) {
    if (!close(got[i], want[i], eps)) return check(name, false, `#${i}: ${got[i]} ≠ ${want[i]}`);
  }
};

/* ── hand-checked values ─────────────────────────────────────────────── */

same("sma 3", sma([1, 2, 3, 4, 5], 3), [NaN, NaN, 2, 3, 4]);
same("sma boşluğu taşır", sma([1, NaN, 3, 4, 5], 2), [NaN, NaN, NaN, 3.5, 4.5]);
same("ema 3, SMA tohumlu", ema([1, 2, 3, 4, 5], 3), [NaN, NaN, 2, 3, 4]);
same("rma 2", rma([2, 4, 6], 2), [NaN, 3, 4.5]);
same("wma 3", wma([1, 2, 3], 3), [NaN, NaN, (1 + 4 + 9) / 6]);
same("rsi hep yükselen = 100", rsi([1, 2, 3, 4, 5, 6], 3).slice(3), [100, 100, 100]);
same("rsi hep düşen = 0", rsi([6, 5, 4, 3, 2, 1], 3).slice(3), [0, 0, 0]);
same("rsi düz = 100 (TradingView)", rsi([5, 5, 5, 5], 2).slice(2), [100, 100]);
const flat = Array.from({ length: 40 }, () => 7);
check("macd düz seride 0", macd(flat, 12, 26, 9).hist.slice(34).every((v) => v === 0));
const bars = (rows) => rows.map(([o, h, l, c, v = 0], i) => ({ time: 1767225600 + i * 3600, open: o, high: h, low: l, close: c, volume: v }));
same("true range: boşluk dahil", trueRange(bars([[10, 11, 9, 10], [15, 16, 14, 15]])), [2, 6]);
same("atr sabit aralık", atr(bars(Array.from({ length: 5 }, () => [10, 11, 9, 10])), 3).slice(2), [2, 2, 2]);
same("stoch: kapanış tepede = 100", stoch(bars([[1, 2, 0, 1], [1, 3, 0, 2], [2, 4, 1, 4]]), 3, 1, 1).k.slice(2), [100]);
check("stoch: düz aralık tanımsız", Number.isNaN(stoch(bars([[5, 5, 5, 5], [5, 5, 5, 5]]), 2, 1, 1).k[1]));
same("donchian", donchian(bars([[1, 3, 1, 2], [2, 5, 2, 4], [4, 4, 0, 1]]), 2).up, [NaN, 5, 5]);
same("vwap hacimle", vwap(bars([[1, 2, 0, 1, 1], [1, 4, 2, 3, 3]]), "utc"), [1, (1 * 1 + 3 * 3) / 4]);
check("vwap hacimsiz boş", vwap(bars([[1, 2, 0, 1], [1, 2, 0, 1]]), "utc").every(Number.isNaN));

// dayKey: 2026-07-15 is summer time in New York (UTC-4).
const t = Date.UTC(2026, 6, 15, 20, 30) / 1000; // 16:30 NY
check("gün: 16:30 NY, 17:00 dönümünden önce aynı gün", dayKey(t, "ny17") === dayKey(t - 3600, "ny17"));
check("gün: 17:00 NY yeni gün", dayKey(t + 1800, "ny17") === dayKey(t, "ny17") + 1);
check("gün: NY gece yarısı 04:00 UTC'de (yaz)", dayKey(Date.UTC(2026, 6, 16, 4) / 1000, "ny0") === dayKey(Date.UTC(2026, 6, 16, 3, 59) / 1000, "ny0") + 1);
check("gün: NY gece yarısı 05:00 UTC'de (kış)", dayKey(Date.UTC(2026, 0, 16, 5) / 1000, "ny0") === dayKey(Date.UTC(2026, 0, 16, 4, 59) / 1000, "ny0") + 1);

// adr: three UTC days with ranges 2, 4, 6; day four sees their mean.
{
  const day = (d, h, lo, hi) => ({ time: Date.UTC(2026, 0, d, h) / 1000, open: lo, high: hi, low: lo, close: hi, volume: 0 });
  const b = [day(1, 1, 0, 2), day(2, 1, 0, 4), day(3, 1, 0, 6), day(4, 1, 0, 1), day(4, 5, 0, 3)];
  const r = adr(b, 3, "utc");
  same("adr ilk üç günde tanımsız", r.adr.slice(0, 3), [NaN, NaN, NaN]);
  same("adr = önceki üç günün ortalaması", r.adr.slice(3), [4, 4]);
  same("bugünkü aralık gün içinde büyür", r.today.slice(3), [1, 3]);
}

/* ── against a naive second implementation ───────────────────────────── */

let seed = 42;
const rnd = () => ((seed = (seed * 1103515245 + 12345) % 2147483648) / 2147483648);
const random = [];
let px = 100;
for (let i = 0; i < 3000; i++) {
  const o = px, c = Math.max(1, o + (rnd() - 0.5) * 2);
  const h = Math.max(o, c) + rnd(), l = Math.min(o, c) - rnd();
  random.push({ time: 1767225600 + i * 900, open: o, high: h, low: l, close: c, volume: rnd() * 10 });
  px = c;
}
const xs = random.map((b) => b.close);

const naiveSMA = (a, n) => a.map((_, i) => (i < n - 1 ? NaN : a.slice(i - n + 1, i + 1).reduce((s, v) => s + v, 0) / n));
function naiveEMA(a, n) {
  const out = a.map(() => NaN);
  const first = a.findIndex(Number.isFinite);
  if (first < 0 || a.length - first < n) return out;
  out[first + n - 1] = a.slice(first, first + n).reduce((s, v) => s + v, 0) / n;
  for (let i = first + n; i < a.length; i++) out[i] = a[i] * (2 / (n + 1)) + out[i - 1] * (1 - 2 / (n + 1));
  return out;
}
function naiveWilder(a, n) {
  const out = a.map(() => NaN);
  const first = a.findIndex(Number.isFinite);
  out[first + n - 1] = a.slice(first, first + n).reduce((s, v) => s + v, 0) / n;
  for (let i = first + n; i < a.length; i++) out[i] = (out[i - 1] * (n - 1) + a[i]) / n;
  return out;
}

same("sma ≡ naif", sma(xs, 50), naiveSMA(xs, 50), 1e-9);
same("ema ≡ naif", ema(xs, 20), naiveEMA(xs, 20), 1e-9);

{
  const ch = xs.map((v, i) => (i === 0 ? NaN : v - xs[i - 1]));
  const g = naiveWilder(ch.map((d) => (Number.isNaN(d) ? NaN : Math.max(d, 0))), 14);
  const l = naiveWilder(ch.map((d) => (Number.isNaN(d) ? NaN : Math.max(-d, 0))), 14);
  same("rsi ≡ naif Wilder", rsi(xs, 14), g.map((u, i) => (Number.isNaN(u) ? NaN : 100 - 100 / (1 + u / l[i]))), 1e-9);
}
{
  const tr = random.map((b, i) => (i === 0 ? b.high - b.low : Math.max(b.high, random[i - 1].close) - Math.min(b.low, random[i - 1].close)));
  same("atr ≡ naif", atr(random, 14), naiveWilder(tr, 14), 1e-9);
}
{
  const line = naiveEMA(xs, 12).map((v, i) => v - naiveEMA(xs, 26)[i]);
  const sig = naiveEMA(line, 9);
  const m = macd(xs, 12, 26, 9);
  same("macd ≡ naif", m.macd, line, 1e-9);
  same("macd sinyal ≡ naif", m.signal, sig, 1e-9);
  same("macd histogram ≡ naif", m.hist, line.map((v, i) => v - sig[i]), 1e-9);
}
{
  const raw = random.map((b, i) => {
    if (i < 13) return NaN;
    const w = random.slice(i - 13, i + 1);
    const hi = Math.max(...w.map((x) => x.high)), lo = Math.min(...w.map((x) => x.low));
    return (100 * (b.close - lo)) / (hi - lo);
  });
  const k = naiveSMA(raw, 3);
  const s = stoch(random, 14, 3, 3);
  same("stoch %K ≡ naif", s.k, k, 1e-9);
  same("stoch %D ≡ naif", s.d, naiveSMA(k, 3), 1e-9);
}
{
  const tp = random.map((b) => (b.high + b.low + b.close) / 3);
  const want = tp.map((v, i) => {
    if (i < 19) return NaN;
    const w = tp.slice(i - 19, i + 1);
    const m = w.reduce((s, x) => s + x, 0) / 20;
    const md = w.reduce((s, x) => s + Math.abs(x - m), 0) / 20;
    return (v - m) / (0.015 * md);
  });
  same("cci ≡ naif", cci(random, 20), want, 1e-7);
}
{
  const b = bollinger(xs, 20, 2);
  const mid = naiveSMA(xs, 20);
  const sd = xs.map((_, i) => (i < 19 ? NaN : Math.sqrt(xs.slice(i - 19, i + 1).reduce((s, v) => s + (v - mid[i]) ** 2, 0) / 20)));
  same("bollinger üst ≡ naif", b.up, mid.map((m, i) => m + 2 * sd[i]), 1e-9);
  const k = keltner(random, 20, 2);
  check("keltner ortası EMA", close(k.mid[500], naiveEMA(xs, 20)[500]));
  check("keltner simetrik", close(k.up[500] - k.mid[500], k.mid[500] - k.low[500]));
}

/* ── catalogue ───────────────────────────────────────────────────────── */

for (const [type, def] of Object.entries(INDICATORS)) {
  const p = defaultParams(type);
  const out = def.calc(random, p);
  for (const o of def.outputs) {
    const v = out[o.key];
    check(`${type}.${o.key} tam uzunlukta`, Array.isArray(v) && v.length === random.length, `${v?.length}`);
    if (type !== "vwap") check(`${type}.${o.key} sonunda tanımlı`, Number.isFinite(v[v.length - 1]), `${v[v.length - 1]}`);
  }
  check(`${type} etiketi`, typeof def.label(p) === "string" && def.label(p).length > 0);
}
check("ikinci EMA 50 alır", defaultParams("ema", [{ type: "ema", params: { length: 20 } }]).length === 50);
check("üçüncü EMA 200 alır", defaultParams("ema", [{ type: "ema", params: { length: 20 } }, { type: "ema", params: { length: 50 } }]).length === 200);
const cp = cleanParams("bb", { length: "0", mult: "abc", source: "nope" });
check("parametre temizliği", cp.length === 1 && cp.mult === 2 && cp.source === "close", JSON.stringify(cp));
check("arama: rsi", searchIndicators("rsi")[0][0] === "rsi");
check("arama: Türkçe harfsiz", searchIndicators("goreceli")[0][0] === "rsi");
check("arama: büyük İ", fold("GÖRECELİ") === "goreceli");
check("arama: ortalama hepsini bulur", ["ema", "sma", "wma"].every((k) => searchIndicators("ortalama").some(([t]) => t === k)));
check("arama: boş = hepsi", searchIndicators("").length === Object.keys(INDICATORS).length);
check("arama: 'hacim' adıyla başlayan anahtar 0, başlığında geçen VWAP 1",
  matchScore("hacim", "Hacim", ["Hacim çubukları"]) === 0 && searchIndicators("hacim").find(([t]) => t === "vwap")?.[2] === 1);
check("arama: eşleşmeyen null", matchScore("xyz", "RSI", ["göreceli güç"]) === null);
const mig = migrateLegacy(["ema20", "bb", "yok"]);
check("eski menüden göç", mig.length === 2 && mig[0].type === "ema" && mig[0].params.length === 20 && mig[1].type === "bb", JSON.stringify(mig));

if (failed) {
  console.log(`${failed} kontrol başarısız`);
  Deno.exit(1);
}
console.log("hepsi geçti");
