// Logical-index to pixel conversion that survives fractional indices.
//
// lightweight-charts 4.2.3's timeScale().logicalToCoordinate answers integer
// indices correctly — including negative ones and ones past the last bar — but
// returns 0 for any fractional index (measured: 5700 -> 882px, 5700.5 -> 0).
// Fractions are routine here: a bar edge is i - 0.5, a drawing made on 5m and
// viewed on 15m sits between two bars, a projection past the last bar lands
// wherever the clock puts it. Each of those silently collapsed onto the left
// edge of the pane.
//
// Integer indices map linearly, so a fraction is interpolated between its two
// integer neighbours. That relies only on integer indices, so it stays exact
// on 5.x whatever the library does with fractions there.
//
//   deno run --allow-read web/tests/coords_test.js

export function logicalToX(ts, logical) {
  if (logical === null || logical === undefined || !Number.isFinite(logical)) return null;
  const lo = Math.floor(logical);
  const x0 = ts.logicalToCoordinate(lo);
  if (x0 === null) return null;
  const frac = logical - lo;
  if (frac === 0) return x0;
  const x1 = ts.logicalToCoordinate(lo + 1);
  if (x1 === null) return null;
  return x0 + (x1 - x0) * frac;
}
