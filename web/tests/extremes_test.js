// Tests for the block summary behind the chart's visible-range extremes.
//
// The whole point of the structure is to skip work, which is also the whole
// risk: an index that skips the wrong run returns a plausible number rather
// than an obviously broken one. So every case here is checked against the
// straightforward walk it replaced.
//
//   deno run --allow-read web/tests/extremes_test.js

import { Extremes } from "../extremes.js";

let failures = 0;
function check(name, got, want) {
  const ok = JSON.stringify(got) === JSON.stringify(want);
  if (ok) {
    console.log(`  ok    ${name}`);
    return;
  }
  failures++;
  console.log(`  BAŞARISIZ  ${name}: ${JSON.stringify(got)} geldi, ${JSON.stringify(want)} bekleniyordu`);
}

// brute is the obvious implementation: the one the index has to agree with.
function brute(bars, lo, hi) {
  lo = Math.max(0, lo);
  hi = Math.min(bars.length - 1, hi);
  if (hi < lo) return null;
  let topIdx = lo, bottomIdx = lo;
  for (let i = lo; i <= hi; i++) {
    if (bars[i].high > bars[topIdx].high) topIdx = i;
    if (bars[i].low < bars[bottomIdx].low) bottomIdx = i;
  }
  return { topIdx, bottomIdx };
}

// A deterministic pseudo-random series, so a failure can be reproduced.
function series(n, seed = 1) {
  let x = seed;
  const rnd = () => {
    x = (x * 1103515245 + 12345) & 0x7fffffff;
    return x / 0x7fffffff;
  };
  const out = [];
  let p = 100;
  for (let i = 0; i < n; i++) {
    p += (rnd() - 0.5) * 4;
    const hi = p + rnd() * 2;
    const lo = p - rnd() * 2;
    out.push({ time: 1700000000 + i * 60, open: p, high: hi, low: lo, close: p });
  }
  return out;
}

/* ── agreement with the obvious implementation ──────────────────────── */

{
  const bars = series(5000, 7);
  const ix = new Extremes();
  ix.rebuild(bars);

  // Ranges chosen to land on every awkward alignment: inside one block, exactly
  // on a boundary, spanning many, and the whole series.
  const cases = [
    [0, 0], [0, 1], [0, 511], [0, 512], [511, 512], [512, 1023],
    [100, 200], [500, 1500], [1, 4998], [0, 4999], [4999, 4999],
    [3000, 3001], [2047, 2048], [2048, 2049], [1536, 3584],
  ];
  let bad = 0;
  for (const [lo, hi] of cases) {
    const got = ix.range(lo, hi);
    const want = brute(bars, lo, hi);
    if (JSON.stringify(got) !== JSON.stringify(want)) {
      bad++;
      console.log(`    [${lo},${hi}] ${JSON.stringify(got)} != ${JSON.stringify(want)}`);
    }
  }
  check("seçilmiş aralıklar kaba kuvvetle aynı", bad, 0);
}

// A thousand random ranges over a series that does not divide evenly into
// blocks — the alignment most likely to expose an off-by-one.
{
  const bars = series(4321, 99);
  const ix = new Extremes();
  ix.rebuild(bars);
  let bad = 0;
  let x = 5;
  const rnd = (n) => {
    x = (x * 1103515245 + 12345) & 0x7fffffff;
    return x % n;
  };
  for (let k = 0; k < 1000; k++) {
    const a = rnd(bars.length), b = rnd(bars.length);
    const lo = Math.min(a, b), hi = Math.max(a, b);
    if (JSON.stringify(ix.range(lo, hi)) !== JSON.stringify(brute(bars, lo, hi))) bad++;
  }
  check("1000 rastgele aralık kaba kuvvetle aynı", bad, 0);
}

/* ── keeping up with live data ──────────────────────────────────────── */

// A tick rewrites the forming bar. The summary has to follow, or the chart
// marks an extreme that is no longer there.
{
  const bars = series(1000, 3);
  const ix = new Extremes();
  ix.rebuild(bars);

  bars[bars.length - 1].high = 9999;
  ix.sync(bars);
  check("canlı tick son barı yükseltince", ix.range(0, 999).topIdx, 999);

  bars[bars.length - 1].low = -9999;
  ix.sync(bars);
  check("canlı tick son barı düşürünce", ix.range(0, 999).bottomIdx, 999);
}

// A new bar can push the series over a block boundary, which adds a block
// rather than only changing one.
{
  const bars = series(512, 11);
  const ix = new Extremes();
  ix.rebuild(bars);
  bars.push({ time: 1, open: 1, high: 50000, low: 1, close: 1 });
  ix.sync(bars);
  check("blok sınırını aşan yeni bar", ix.range(0, bars.length - 1).topIdx, 512);
}

/* ── edges ──────────────────────────────────────────────────────────── */

{
  const ix = new Extremes();
  ix.rebuild([]);
  check("boş seri", ix.range(0, 10), null);

  const one = series(1, 2);
  ix.rebuild(one);
  check("tek bar", ix.range(0, 0), { topIdx: 0, bottomIdx: 0 });
  check("ters aralık", ix.range(5, 2), null);
  check("aralık seriden taşarsa kırpılır", ix.range(-5, 900), { topIdx: 0, bottomIdx: 0 });
}

// Ties must resolve the same way the walk did — the first bar holding the
// value — or the marker jumps between equal highs as you pan.
{
  const bars = series(2000, 21);
  for (const i of [300, 1400]) bars[i].high = 12345;
  const ix = new Extremes();
  ix.rebuild(bars);
  check("eşit tepelerde ilki seçilir", ix.range(0, 1999).topIdx, brute(bars, 0, 1999).topIdx);
}

console.log(failures ? `\n${failures} başarısız` : "\nhepsi geçti");
if (failures) Deno.exit(1);
