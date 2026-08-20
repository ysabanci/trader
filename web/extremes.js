// Range extremes over a candle series, cheap enough to ask for on every frame.
//
// The chart wants the highest high and lowest low currently in view, and it
// wants them again the moment anything moves. Walking the visible bars costs as
// much as the view is wide: zoomed out on a one-second chart that is 86 400
// bars per frame, which is the difference between a chart that pans and one
// that stutters.
//
// So the series is summarised in fixed blocks. A query walks the summaries plus
// the partial block at either end, which turns tens of thousands of steps into
// a few hundred — and the answer stays exact rather than sampled, because the
// block holding the extreme is opened to find which bar it was.

const BLOCK = 512;

export class Extremes {
  constructor(block = BLOCK) {
    this.block = block;
    this.hi = [];
    this.lo = [];
    this.bars = [];
  }

  // rebuild summarises a series from scratch. Called when the data is replaced.
  rebuild(bars) {
    this.bars = bars || [];
    const count = Math.ceil(this.bars.length / this.block);
    this.hi = new Array(count);
    this.lo = new Array(count);
    for (let b = 0; b < count; b++) this.fill(b);
  }

  // sync updates the summary in place after a live tick. Only the last bar can
  // have changed, so only the block holding it is recomputed — unless the
  // series grew past a block boundary, which adds one.
  sync(bars) {
    if (bars) this.bars = bars;
    const count = Math.ceil(this.bars.length / this.block);
    if (count !== this.hi.length) {
      this.rebuild(this.bars);
      return;
    }
    if (this.bars.length) this.fill(Math.floor((this.bars.length - 1) / this.block));
  }

  fill(b) {
    const start = b * this.block;
    const end = Math.min(start + this.block, this.bars.length);
    let hi = -Infinity, lo = Infinity;
    for (let i = start; i < end; i++) {
      const c = this.bars[i];
      if (c.high > hi) hi = c.high;
      if (c.low < lo) lo = c.low;
    }
    this.hi[b] = hi;
    this.lo[b] = lo;
  }

  // range returns the indices of the highest high and lowest low in [lo, hi],
  // or null when the range is empty. Both ends are inclusive.
  range(lo, hi) {
    const bars = this.bars;
    if (!bars.length) return null;
    lo = Math.max(0, lo);
    hi = Math.min(bars.length - 1, hi);
    if (hi < lo) return null;

    let topIdx = lo, bottomIdx = lo;
    let top = bars[lo].high, bottom = bars[lo].low;

    const scan = (from, to) => {
      for (let i = from; i <= to; i++) {
        if (bars[i].high > top) { top = bars[i].high; topIdx = i; }
        if (bars[i].low < bottom) { bottom = bars[i].low; bottomIdx = i; }
      }
    };

    const firstFull = Math.ceil(lo / this.block);
    const lastFull = Math.floor((hi + 1) / this.block) - 1;
    if (lastFull < firstFull) {
      scan(lo, hi); // the range does not cover a whole block
      return { topIdx, bottomIdx };
    }

    scan(lo, firstFull * this.block - 1);
    scan((lastFull + 1) * this.block, hi);

    // Whole blocks are consulted by their summary; the one that turns out to
    // hold the extreme is then opened to find which bar it was. A negative
    // index marks "a block, not a bar yet".
    for (let b = firstFull; b <= lastFull; b++) {
      if (this.hi[b] > top) { top = this.hi[b]; topIdx = -b - 1; }
      if (this.lo[b] < bottom) { bottom = this.lo[b]; bottomIdx = -b - 1; }
    }
    if (topIdx < 0) topIdx = this.find(-topIdx - 1, top, true);
    if (bottomIdx < 0) bottomIdx = this.find(-bottomIdx - 1, bottom, false);
    return { topIdx, bottomIdx };
  }

  find(b, value, isHigh) {
    const start = b * this.block;
    const end = Math.min(start + this.block, this.bars.length);
    for (let i = start; i < end; i++) {
      if (isHigh ? this.bars[i].high === value : this.bars[i].low === value) return i;
    }
    return start;
  }
}
