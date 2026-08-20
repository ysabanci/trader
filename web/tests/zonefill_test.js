// Tests for the zone-fill scan behind the FVG, order block and breaker tools.
//
// A zone is "filled" once price trades back through its band; the drawing then
// fades and stops projecting forward. Getting that wrong is invisible — the
// chart simply lies about which levels are still live — so the rules are
// pinned here rather than left to be re-derived by eye.
//
// This file lives in a subdirectory on purpose: web/embed.go embeds `*.js`,
// which matches only the top level, so a test placed beside the source would
// end up inside the binary and served to the panel.
//
//   deno run --allow-read web/tests/zonefill_test.js

// The module under test pulls in core.js, which touches the DOM at load. None
// of it is exercised here, so the shim only has to exist, not behave.
globalThis.window = { matchMedia: () => ({ addEventListener() {} }) };
globalThis.document = {
  documentElement: { style: { setProperty() {} }, getAttribute: () => null, setAttribute() {} },
  querySelector: () => null,
  querySelectorAll: () => [],
  createElement: () => ({ style: {}, setAttribute() {}, append() {}, addEventListener() {} }),
  createElementNS: () => ({ setAttribute() {}, append() {} }),
  addEventListener() {},
};
globalThis.localStorage = { getItem: () => null, setItem() {} };
globalThis.getComputedStyle = () => ({ getPropertyValue: () => "#4c8dff" });

const { DrawingLayer } = await import("../drawings.js");

/* ── harness ────────────────────────────────────────────────────────── */

// series builds one bar per minute around a price the caller chooses per index.
function series(n, priceAt) {
  const out = [];
  for (let i = 0; i < n; i++) {
    const p = priceAt(i);
    out.push({ time: 1700000000 + i * 60, open: p, high: p + 1, low: p - 1, close: p, volume: 0 });
  }
  return out;
}

// layer builds a DrawingLayer without its constructor, which wants a canvas, a
// chart and a live stage. Only the candle plumbing matters to these tests.
function layer(candles) {
  const l = Object.create(DrawingLayer.prototype);
  l.candles = candles;
  l.times = candles.map((c) => c.time);
  l.barSeconds = 60;
  l.fillCache = new Map();
  l.drag = null;
  return l;
}

// zone places a two-point drawing spanning price 99–101 at a given bar time.
const zone = (id, time) => ({
  id, tool: "fvg", points: [{ time, price: 99 }, { time, price: 101 }],
});

let failures = 0;
function check(name, got, want) {
  if (got === want) {
    console.log(`  ok    ${name}`);
    return;
  }
  failures++;
  console.log(`  BAŞARISIZ  ${name}: ${got} geldi, ${want} bekleniyordu`);
}

/* ── the anchor boundary ────────────────────────────────────────────── */

// A zone anchored past the last bar has no start index to resume from. Caching
// the clamped one made the next redraw resume *before* the zone existed and
// report it filled — and in replay, where the candle array is truncated to the
// cursor, every zone drawn ahead of the cursor is anchored past the last bar.
{
  const cs = series(50, () => 100); // price sits inside the band throughout
  const l = layer(cs);
  const item = zone("z1", cs[cs.length - 1].time + 120);
  for (let i = 1; i <= 3; i++) {
    check(`son barın ötesindeki zone dolmuş sayılmaz (çağrı ${i})`, l.zoneFillTime(item), null);
  }
}

// The same boundary from the other side: bars that printed before the zone was
// drawn cannot fill it, however well their prices line up.
{
  const cs = series(50, (i) => (i < 10 ? 100 : 500));
  const l = layer(cs);
  const item = zone("z2", cs[20].time);
  check("zone çizilmeden önceki barlar sayılmaz", l.zoneFillTime(item), null);
  check("zone çizilmeden önceki barlar sayılmaz (önbellekten)", l.zoneFillTime(item), null);
}

/* ── the ordinary readings ──────────────────────────────────────────── */

{
  const cs = series(50, (i) => (i < 30 ? 200 : 100)); // price returns at bar 30
  const l = layer(cs);
  const item = zone("z3", cs[5].time);
  check("fiyat geri döndüğü barda dolar", l.zoneFillTime(item), cs[30].time);
  check("aynı cevap önbellekten gelir", l.zoneFillTime(item), cs[30].time);
}

{
  const cs = series(50, () => 500); // price never comes back
  const l = layer(cs);
  const item = zone("z4", cs[5].time);
  for (let i = 1; i <= 3; i++) {
    check(`dokunulmamış zone açık kalır (çağrı ${i})`, l.zoneFillTime(item), null);
  }
}

/* ── the forming bar ────────────────────────────────────────────────── */

// The last bar is still open: a tick can widen its range at any moment, so it
// must never be written off as scanned.
{
  const cs = series(50, () => 500);
  const l = layer(cs);
  const item = zone("z5", cs[5].time);
  check("canlı bar henüz zone'a değmemiş", l.zoneFillTime(item), null);

  const last = cs[cs.length - 1];
  last.low = 100; // the tick that reaches back into the band
  check("canlı bar genişleyince dolum görülür", l.zoneFillTime(item), last.time);
}

/* ── replay ─────────────────────────────────────────────────────────── */

// chart.js hands the layer a prefix of the series, so the layer cannot see past
// the replay cursor even in principle. Stepping must reveal the fill exactly
// when the cursor reaches it, and hide it again on the way back.
{
  const full = series(50, (i) => (i < 30 ? 500 : 100));
  const l = layer(full.slice(0, 20));
  const item = zone("z6", full[5].time);

  check("imleç 20: dolum henüz görünmez", l.zoneFillTime(item), null);
  l.candles = full.slice(0, 25);
  check("imleç 25: hâlâ görünmez", l.zoneFillTime(item), null);
  l.candles = full.slice(0, 35);
  check("imleç 35: dolum görünür", l.zoneFillTime(item), full[30].time);
  l.candles = full.slice(0, 25);
  check("imleç geri alınınca dolum yeniden gizlenir", l.zoneFillTime(item), null);
  l.candles = full.slice(0, 35);
  check("imleç tekrar ilerleyince dolum döner", l.zoneFillTime(item), full[30].time);
}

/* ── cost ───────────────────────────────────────────────────────────── */

// The scan runs inside the paint loop, once per zone per redraw. A zone that
// never fills is the worst case: there is no early exit to save it, so without
// a resume marker a 1s chart would re-walk tens of thousands of bars on every
// pan. Reading `high` is counted to measure the work rather than time it.
{
  const n = 20000;
  const raw = series(n, () => 500);
  let reads = 0;
  const counted = raw.map((c) => ({
    time: c.time, open: c.open, low: c.low, close: c.close, volume: c.volume,
    get high() { reads++; return c.high; },
  }));
  const l = layer(counted);
  const item = zone("z7", counted[0].time);

  l.zoneFillTime(item);
  const first = reads;
  reads = 0;
  const redraws = 60;
  for (let i = 0; i < redraws; i++) l.zoneFillTime(item);

  console.log(`  bilgi  ilk tarama ${first} bar, sonraki ${redraws} yeniden çizim ${reads} bar`);
  check("ilk tarama seriyi bir kez gezer", first >= n - 1 && first <= n, true);
  // Only the still-forming last bar may be re-read: one per redraw, no more.
  check("yeniden çizimler seriyi yeniden taramaz", reads <= redraws, true);
}

console.log(failures ? `\n${failures} başarısız` : "\nhepsi geçti");
if (failures) Deno.exit(1);
