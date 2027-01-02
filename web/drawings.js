// The drawing layer that sits over the chart.
//
// Objects are stored as {time, price} anchors, never pixels, so they stay put
// through panning, zooming and a page reload. Pointer events are inspected in
// the capture phase on the stage: if the gesture belongs to a drawing we take
// it, otherwise it falls through untouched and the chart pans and zooms as
// normal. That keeps chart navigation intact without a mode switch.

import { api, put, del, uid, toast, guard, css, claimTouch, inSample, grouped, currentTheme } from "./core.js";
import { TOOLS, DEFAULT_STYLE, boxEnd, lookOf, tradeFrom, tradeWith } from "./tools.js";
import { paintTags } from "./labels.js";
// logicalFromTime is fractional between bars and past the last one; the
// library's own conversion answers 0 there (coords.js).
import { logicalToX } from "./coords.js";

const LINE = 7;     // px tolerance for hitting a line
const HANDLE = 5;   // px radius a control handle is caught in
const MAGNET = 12;  // px within which a position's lines hold on to a bar's price
const RING = 4;     // and drawn at
const CROSS = 9;    // px the crosshair's price reaches either side of it on the axis

let guestTold = false; // the sample account's note was shown

export class DrawingLayer {
  // interactive false makes a view-only layer: it paints the objects but takes
  // no presses — the companion charts of a multi-chart layout, where editing
  // happens on the main chart.
  // under is a canvas behind the chart's own, whose ground is clear: what is
  // washed there has the candles over it. Without one it goes on the top one.
  constructor({ canvas, under, stage, chart, series, space, onCountChange, onToolDone, onChange, interactive = true }) {
    this.interactive = interactive;
    this.hover = null;      // the object under the pointer, its anchors shown faintly
    this.ownCursor = false; // the stage's cursor is one this layer set
    this.canvas = canvas;
    // Which chart these objects belong to. Empty is the one drawn on by hand;
    // the detector owns a named one, and the two never see each other.
    this.space = space || "";
    this.stage = stage;
    this.chart = chart;
    this.series = series;
    this.ctx = canvas.getContext("2d");
    this.under = under?.getContext("2d") || null;
    // Android Chrome takes a backgrounded tab's canvas away and gives it back
    // blank and reset; it is drawn again at once rather than at the next tick.
    for (const c of [canvas, under]) c?.addEventListener("contextrestored", () => this.resize());
    this.onCountChange = onCountChange || (() => {});
    this.onToolDone = onToolDone || (() => {});
    // onChange fires after anything about the objects changed — added, moved,
    // restyled, hidden — so a list of them can stay in step without polling.
    this.onChange = onChange || (() => {});

    // {id, tool, points:[{time,price}], style, visible, hidden, locked, z}
    //   visible  timeframes the object shows on; null is every one
    //   hidden   kept but not painted (the object list can bring it back)
    //   locked   selectable, so it can be unlocked, but never dragged
    //   z        paint order; bring-to-front / send-to-back move it
    this.items = [];
    this.asked = null;           // the stored set on its way; no other answer is taken
    this.saveTimers = new Map(); // id -> pending debounced save
    this.times = [];        // sorted bar times, for logical<->time mapping
    this.barSeconds = 60;
    this.symbol = "";
    this.interval = "";

    this.tool = null;       // active tool key while placing
    this.pending = [];      // points placed so far
    this.cursor = null;     // last pointer position, for the rubber band
    this.selected = null;   // selected item id
    this.drag = null;
    this.magnet = false;
    // hidden clears the objects off the chart without deleting them; locked
    // keeps them visible but refuses selection, so a careless drag cannot move
    // a level that was placed deliberately.
    this.hidden = false;
    this.locked = false;
    this.candles = [];
    this.undoStack = [];
    this.redoStack = [];
    // fillCache remembers, per zone-drawing id, the search progress and (once
    // found) the bar that traded back through it — so a redraw does not rescan
    // history it already ruled out. Keyed by id rather than held on the item so
    // it survives item array replacement without extra bookkeeping.
    this.fillCache = new Map();
    this.following = false;   // a pointer gesture is moving the scales
    this.pendingFrame = 0;
    // snapshot is set while a saved chart's own objects stand in for the live
    // ones — {name, at}. They are a record of what was seen, so none of them
    // can be changed and nothing is stored until the live ones come back.
    this.snapshot = null;
    this.plotHeight = null; // the price pane's height when panes sit below it
    this.tagged = [];       // the heights the axis's prices took, [from, to]
    this.cross = null;      // the crosshair's height, while the pointer is on the prices

    this._bind();
  }

  /* ── data plumbing ───────────────────────────────────────────────── */

  setData(candles, intervalSeconds) {
    this.candles = candles;
    this.times = candles.map((c) => c.time);
    this.barSeconds = intervalSeconds || 60;
    // Fill searches remember how far they got as a bar index, and older
    // history arriving in front of the bars moves every index along.
    this.fillCache.clear();
    this.redraw();
  }

  // syncTimes is the live-tick counterpart of setData. The caller mutates the
  // candle array in place, so the time index only has to be rebuilt when a bar
  // was actually appended — replacing the forming bar leaves it valid. Mapping
  // ten thousand times a second would be pure waste.
  syncTimes() {
    if (this.times.length !== this.candles.length) {
      this.times = this.candles.map((c) => c.time);
    }
    this.redraw();
  }

  async setContext(symbol, interval) {
    // A saved chart's objects belong to its symbol: they stay through a
    // timeframe change, which is how a record is checked on another timeframe,
    // and give way to the live objects the moment the symbol changes.
    if (symbol !== this.symbol) this.snapshot = null;
    const sameSymbol = symbol === this.symbol && (this.items.length > 0 || !!this.snapshot);
    this.symbol = symbol;
    this.interval = interval;
    this.selected = null;
    this.cancel();
    // Every object of a symbol is already in hand whatever the timeframe, so a
    // timeframe change only changes which of them show. Reloading would also
    // have thrown away the undo history on every timeframe click — exactly
    // when one goes looking at another timeframe to check what was just drawn.
    if (sameSymbol) {
      // Fill searches were indexed against the old timeframe's bars.
      this.fillCache.clear();
      this.changed();
      return;
    }
    await this.load();
  }

  async load() {
    if (!this.symbol) return;
    // Gone before the answer, not with it: an answer that never came left the
    // last symbol's objects on this one's chart, and one of them changed in the
    // meantime would be saved among this one's.
    this.snapshot = null;
    this.items = [];
    this.undoStack = [];
    this.redoStack = [];
    const asked = this.asked = {};
    const rows = await api(`/api/drawings?${this.query()}`);
    if (this.asked !== asked) return; // another set has been asked for since
    // What was drawn while the answer was on its way is here as it is now; the
    // answer has it as it was, or has one that is gone again.
    const since = new Set([...this.undoStack, ...this.redoStack].flatMap(touched));
    this.items = sortByZ([...(rows || []).map(fromRow).filter((i) => !since.has(i.id)), ...this.items]);
    this.fillCache.clear();
    this.changed();
  }

  async save(item) {
    clearTimeout(this.saveTimers.get(item.id));
    this.saveTimers.delete(item.id);
    // The last line behind readOnly: a record's objects never reach the live
    // set, whatever path an edit found.
    if (this.snapshot || this.guestNote()) return;
    await put(`/api/drawings?${this.spaceParam()}`, {
      id: item.id,
      symbol: this.symbol,
      // Where it was drawn, kept for reference only: which timeframes show the
      // object is decided by its own `visible` list, not by this column.
      interval: this.interval,
      tool: item.tool,
      data: JSON.stringify(toData(item)),
    });
  }

  // guestNote keeps a drawing on the sample account on the page alone: every tool
  // works there, and what they draw goes when the page does. Said
  // once, rather than refused by the server at every stroke.
  guestNote() {
    if (!inSample()) return false;
    if (!guestTold) toast("Çizimin bu sayfada kalır; kaydetmek için kayıt ol.");
    guestTold = true;
    return true;
  }

  // saveSoon coalesces the saves a slider fires on every step of a drag into
  // one, a moment after it settles.
  saveSoon(item) {
    clearTimeout(this.saveTimers.get(item.id));
    this.saveTimers.set(item.id, setTimeout(() => {
      this.saveTimers.delete(item.id);
      this.save(item).catch((e) => toast(e.message, true));
    }, 350));
  }

  // query and spaceParam keep the space on every request. Leaving it off any
  // one of them would let a write land in the wrong chart, which is the single
  // thing this separation exists to prevent. No interval: every object of the
  // symbol comes back, and shown() decides which belong on this timeframe.
  query() {
    return new URLSearchParams({ symbol: this.symbol, space: this.space });
  }

  // shown reports whether an object belongs on the timeframe being viewed.
  shown(item) {
    return !item.hidden && (!item.visible || item.visible.includes(this.interval));
  }

  changed() {
    this.onCountChange(this.items.length);
    this.onChange();
    this.redraw();
  }

  spaceParam() {
    return new URLSearchParams({ space: this.space });
  }

  /* ── coordinate mapping ──────────────────────────────────────────── */

  // logicalFromTime finds a fractional bar index, extrapolating past either end
  // so a box can extend into the future where there are no bars yet.
  logicalFromTime(time) {
    const t = this.times;
    if (!t.length) return 0;
    if (time <= t[0]) return (time - t[0]) / this.barSeconds;
    if (time >= t[t.length - 1]) return t.length - 1 + (time - t[t.length - 1]) / this.barSeconds;
    let lo = 0, hi = t.length - 1;
    while (hi - lo > 1) {
      const mid = (lo + hi) >> 1;
      if (t[mid] <= time) lo = mid; else hi = mid;
    }
    const span = t[hi] - t[lo] || this.barSeconds;
    return lo + (time - t[lo]) / span;
  }

  timeFromLogical(l) {
    const t = this.times;
    if (!t.length) return Math.round(l * this.barSeconds);
    if (l <= 0) return Math.round(t[0] + l * this.barSeconds);
    if (l >= t.length - 1) return Math.round(t[t.length - 1] + (l - (t.length - 1)) * this.barSeconds);
    const i = Math.floor(l);
    const frac = l - i;
    return Math.round(t[i] + (t[i + 1] - t[i]) * frac);
  }

  toXY(p) {
    const ts = this.chart.timeScale();
    const x = logicalToX(ts, this.logicalFromTime(p.time));
    const y = this.series.priceToCoordinate(p.price);
    return { x: x === null ? NaN : x, y: y === null ? NaN : y };
  }

  toPoint(x, y) {
    const ts = this.chart.timeScale();
    const l = ts.coordinateToLogical(x);
    const price = this.series.coordinateToPrice(y);
    return { time: this.timeFromLogical(l ?? 0), price: price ?? 0 };
  }

  // snap pulls a point onto the nearest open/high/low/close when magnet is on,
  // which is what makes a level land exactly on a wick instead of near it.
  // snap holds a point to the nearest price of its bar while the magnet is on;
  // reach is how many pixels away that may be. Past the last bar there is nothing
  // to hold on to: a point put there stays there.
  snap(pt, reach = Infinity) {
    if (!this.magnet || !this.candles.length) return pt;
    const c = this.candles[Math.round(this.logicalFromTime(pt.time))];
    if (!c) return pt;
    let best = pt.price, dist = Infinity;
    for (const v of [c.open, c.high, c.low, c.close]) {
      const d = Math.abs(v - pt.price);
      if (d < dist) { dist = d; best = v; }
    }
    const y = (price) => this.series.priceToCoordinate(price);
    if (Math.abs(y(best) - y(pt.price)) > reach) return pt;
    return { time: c.time, price: best };
  }

  /* ── rendering ───────────────────────────────────────────────────── */

  resize() {
    const r = this.stage.getBoundingClientRect();
    const dpr = window.devicePixelRatio || 1;
    for (const c of [this.ctx, this.under]) {
      if (!c) continue;
      c.canvas.width = Math.max(1, Math.round(r.width * dpr));
      c.canvas.height = Math.max(1, Math.round(r.height * dpr));
      c.setTransform(dpr, 0, 0, dpr, 0, 0);
    }
    this.w = r.width;
    this.h = r.height;
    this.redraw();
  }

  // setPlotHeight confines the layer to the price pane when oscillator panes
  // sit below it — objects are priced in the candles' scale and have no
  // business over an RSI — and null gives it the whole chart again. Presses
  // below that line belong to the panes and are left to the chart. The canvas
  // covers them all the same: the time axis under them is written on too.
  setPlotHeight(h) {
    const next = h ? Math.round(h) : null;
    if (next === this.plotHeight) return;
    this.plotHeight = next;
    this.redraw();
  }

  // paneH is where the panes below begin, or the foot of the chart.
  get paneH() { return this.plotHeight || this.h; }

  env() {
    const f = grouped(this.priceDigits ?? 2);
    return {
      w: this.w, h: this.h, plot: this.plot(),
      tags: [],   // what goes on the price axis, written last (labels.js)
      after: [],  // what is written once every line is drawn: their labels
      labels: [], // where the alerts' labels stand, for the demo's to keep off
      leftClear: [0, this.plot().h], rightClear: [0, this.plot().h], // where labels may stand (chart.js)
      // Prices as the axis writes them: 89,920.11, not 89920.11.
      fmt: (v) => (isFinite(v) ? f.format(v) : "—"),
      font: css("--sans"),
      bg: css("--chart-bg"),
      dpr: window.devicePixelRatio || 1,
      priceAt: (y) => this.series.coordinateToPrice(y) ?? 0,
      yAt: (price) => this.series.priceToCoordinate(price),
      timeAt: (x) => this.timeFromLogical(this.chart.timeScale().coordinateToLogical(x) ?? 0),
      barsBetween: (x0, x1) => {
        const ts = this.chart.timeScale();
        return Math.round((ts.coordinateToLogical(x1) ?? 0) - (ts.coordinateToLogical(x0) ?? 0));
      },
      regression: (x0, x1) => this.regression(x0, x1),
      chipBg: css("--surface-2"),
      up: css("--up"),
      down: css("--down"),
      ink: css("--accent"),
      muted: css("--text-muted"),
      platform: currentTheme() === "tradingview", // it keeps the platform's own colours
      under: this.under,
    };
  }

  // plot is the part of the stage the candles are in: the rest is the two
  // axes, whose numbers no drawing may cross, and the panes below, which stand
  // between it and the time axis.
  plot() {
    const ts = this.chart.timeScale();
    return { w: Math.min(ts.width?.() || this.w, this.w), h: this.plotHeight || Math.max(0, this.h - (ts.height?.() || 0)) };
  }

  // regression fits a least-squares line to the closes inside an x range and
  // returns it in pixel space along with the standard deviation of residuals.
  regression(x0, x1) {
    const ts = this.chart.timeScale();
    const l0 = Math.round(ts.coordinateToLogical(Math.min(x0, x1)) ?? 0);
    const l1 = Math.round(ts.coordinateToLogical(Math.max(x0, x1)) ?? 0);
    const lo = Math.max(0, Math.min(l0, l1));
    const hi = Math.min(this.candles.length - 1, Math.max(l0, l1));
    const n = hi - lo + 1;
    if (n < 3) return null;
    let sx = 0, sy = 0, sxy = 0, sxx = 0;
    const pts = [];
    for (let i = lo; i <= hi; i++) {
      const x = ts.logicalToCoordinate(i);
      const y = this.series.priceToCoordinate(this.candles[i].close);
      if (x === null || y === null) continue;
      pts.push([x, y]);
      sx += x; sy += y; sxy += x * y; sxx += x * x;
    }
    const m = pts.length;
    if (m < 3) return null;
    const denom = m * sxx - sx * sx;
    if (!denom) return null;
    const b = (m * sxy - sx * sy) / denom;
    const a = (sy - b * sx) / m;
    let ss = 0;
    for (const [x, y] of pts) { const d = y - (a + b * x); ss += d * d; }
    return { a, b, dev: Math.sqrt(ss / m) };
  }

  // zoneFillTime returns the time of the first bar, after a zone tool's two
  // anchors, whose range trades back through the zone's price band — or null
  // while none has. The scan resumes from where it left off instead of
  // restarting from the anchor every redraw, and a bar found beyond what
  // replay currently shows is treated as not-yet-filled: the tool must not
  // read as resolved on information the trader has not stepped to yet.
  zoneFillTime(item) {
    const [a, b] = item.points;
    if (!a || !b || !this.candles.length) return null;
    // A drag reassigns item.points on every pointermove; rebuilding the cache
    // at that rate would rescan the whole candle set per frame. Hold the last
    // settled reading until the gesture ends instead — the one redraw right
    // after release picks up the final position.
    if (this.drag && this.drag.item === item) {
      const held = this.fillCache.get(item.id);
      return held ? held.time : null;
    }
    let cache = this.fillCache.get(item.id);
    if (!cache || cache.a.time !== a.time || cache.a.price !== a.price ||
      cache.b.time !== b.time || cache.b.price !== b.price) {
      cache = { a: { ...a }, b: { ...b }, scanned: -1, time: null };
      this.fillCache.set(item.id, cache);
    }
    const lastIdx = this.candles.length - 1;
    if (cache.time !== null) {
      return cache.time <= this.candles[lastIdx].time ? cache.time : null;
    }

    const formedAt = Math.max(a.time, b.time);
    const priceLo = Math.min(a.price, b.price), priceHi = Math.max(a.price, b.price);

    // Where the search may begin is a property of the zone, not of how far the
    // search has got, so it is recomputed rather than cached: a zone anchored
    // past the last bar — every zone drawn ahead of the replay cursor is one —
    // has no valid start index to remember, and caching the clamped one made
    // the next redraw resume *before* the zone existed and call it filled.
    let idx = Math.max(this.firstBarAfter(formedAt), cache.scanned);

    for (; idx <= lastIdx; idx++) {
      const c = this.candles[idx];
      if (c.high >= priceLo && c.low <= priceHi) {
        cache.time = c.time;
        return cache.time;
      }
    }
    // Everything below the last bar is closed and cannot change again. The last
    // bar itself may still be forming — a live tick can widen its range — so it
    // is left out of the mark and re-examined on the next call.
    cache.scanned = lastIdx;
    return null;
  }

  // firstBarAfter returns the index of the earliest bar strictly later than a
  // time, or candles.length when the time is at or past the last bar.
  firstBarAfter(time) {
    let lo = 0, hi = this.candles.length;
    while (lo < hi) {
      const mid = (lo + hi) >> 1;
      if (this.candles[mid].time <= time) lo = mid + 1; else hi = mid;
    }
    return lo;
  }

  // zoneFilledX is the pixel counterpart, for the draw call. Only the time axis
  // is mapped: toXY would also ask for the coordinate of price 0, which a
  // logarithmic scale has no answer for.
  zoneFilledX(item) {
    const t = this.zoneFillTime(item);
    if (t == null) return null;
    const x = logicalToX(this.chart.timeScale(), this.logicalFromTime(t));
    return x === null ? null : x;
  }

  // zoneUp says which way a zone is read: the price left it upwards, a floor, or
  // downwards, a ceiling. It is asked at the end of what was drawn, or now.
  zoneUp(item) {
    if (item.points.length < 2 || !this.candles.length) return true;
    const end = Math.max(...item.points.map((p) => p.time)), mid = (item.points[0].price + item.points[1].price) / 2;
    let lo = 0, hi = this.times.length - 1;
    while (lo < hi) { const at = (lo + hi + 1) >> 1; if (this.times[at] <= end) lo = at; else hi = at - 1; }
    return this.candles[lo].close >= mid;
  }

  redraw() {
    // Painting a canvas nobody is looking at costs exactly as much as painting
    // one somebody is. Live ticks keep arriving while the news or journal tab
    // is open, and each one repainted every object on a hidden chart — and,
    // through the self-heal below, read the layout to do it. Checked first for
    // that reason: it is the cheap answer to the common case.
    if (this.stage.offsetParent === null) return;

    // Self-heal instead of silently drawing nothing. The canvas is sized by a
    // ResizeObserver, so anything that paints before its first callback — or
    // while the pane was hidden and had no size — would otherwise be dropped
    // with no clue as to why: the object count goes up and the chart stays bare.
    if (!this.w || !this.h) {
      const r = this.stage.getBoundingClientRect();
      if (!r.width || !r.height) return;
      this.resize();
      return;
    }
    // The same for pixel density: a canvas sized for another density draws
    // in the right place but soft. Browsers announce a density change, but
    // not always in both directions, so the canvas is also checked here — a
    // comparison per frame, and a live chart repaints every second or so.
    const dpr = window.devicePixelRatio || 1;
    if (this.canvas.width !== Math.max(1, Math.round(this.w * dpr))) {
      this.resize();
      return;
    }

    const ctx = this.ctx;
    // The scale is set on every frame, not only on resize. A canvas Android
    // Chrome gives back after taking it from a backgrounded tab is reset,
    // scale and all, and its size is unchanged, so nothing else noticed:
    // every object then drew at 1/devicePixelRatio of its size in the top
    // left corner, frame after frame, while the candles stayed right. The
    // whole bitmap is cleared in its own pixels for the same reason.
    ctx.setTransform(1, 0, 0, 1, 0, 0);
    ctx.clearRect(0, 0, this.canvas.width, this.canvas.height);
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    const env = this.env(), under = this.under;
    if (under) {
      under.setTransform(1, 0, 0, 1, 0, 0);
      under.restore(); // the last frame's clip
      under.setTransform(1, 0, 0, 1, 0, 0);
      under.clearRect(0, 0, under.canvas.width, under.canvas.height);
      under.save();
      under.setTransform(dpr, 0, 0, dpr, 0, 0);
      under.beginPath();
      under.rect(0, 0, env.plot.w, env.plot.h);
      under.clip();
    }

    // Session shading and anything else that belongs behind the objects.
    this.within(ctx, env, this.background);
    if (this.axis) {
      ctx.save();
      try { this.axis(ctx, env); } catch (err) { console.warn(err); }
      ctx.restore();
    }

    // The objects stay inside the plot, their level chips on the axis.
    const inPlot = { ...env, ...env.plot, fullW: env.w };
    ctx.save();
    ctx.beginPath();
    ctx.rect(0, 0, inPlot.w, inPlot.h);
    ctx.clip();
    if (!this.hidden) {
      for (const item of this.items) {
        if (this.shown(item)) this.paint(ctx, item, inPlot, item.id === this.selected);
      }
    }

    // A position before it is put down: which side its stop will be on.
    if (this.tool && TOOLS[this.tool].side && this.cursor) {
      const def = TOOLS[this.tool], pts = this.tradeAt(this.cursor.x, this.cursor.y).map((p) => this.toXY(p));
      ctx.save();
      ctx.globalAlpha = 0.55;
      if (under) under.globalAlpha = 0.55;
      try { def.draw(ctx, pts, lookOf(this.style(), css), inPlot); } catch { /* mid-gesture */ }
      if (under) under.globalAlpha = 1;
      ctx.restore();
    }

    // The one being placed, plus a rubber band to the cursor.
    if (this.tool && this.pending.length) {
      const def = TOOLS[this.tool];
      const pts = this.pending.map((p) => this.toXY(p));
      if (this.cursor) pts.push(this.cursor);
      if (pts.length >= 2 || def.points === 1) {
        // A zone already takes the side it will be on when it is let go.
        const inHand = def.fillable && this.cursor
          ? { ...inPlot, zoneUp: this.zoneUp({ points: [...this.pending, this.toPoint(this.cursor.x, this.cursor.y)] }) } : inPlot;
        ctx.save();
        ctx.globalAlpha = 0.85;
        if (under) under.globalAlpha = 0.85;
        try { def.draw(ctx, padPoints(pts, def.points), lookOf(this.style(), css), inHand); } catch { /* mid-gesture */ }
        if (under) under.globalAlpha = 1;
        ctx.restore();
      }
      ctx.fillStyle = css("--accent");
      for (const p of pts) { ctx.beginPath(); ctx.arc(p.x, p.y, 3, 0, Math.PI * 2); ctx.fill(); }
    }
    ctx.restore();

    // What has to be read over any drawing: the alerts' and the demo
    // account's tags.
    this.within(ctx, env, this.foreground);
    this.within(ctx, env, () => { for (const write of env.after) write(); });
    this.tagged = paintTags(ctx, env.tags, env.plot.w, env.w, env.plot.h, env.bg);
    if (this.cross !== null) ctx.clearRect(env.plot.w, this.cross - CROSS, env.w - env.plot.w, CROSS * 2);
  }

  // crossAt keeps the crosshair's own price in sight, null when it has none.
  // The library writes it, under this canvas: the tags are cut away there.
  crossAt(y) {
    if (y === this.cross) return;
    const hides = (at) => at !== null && this.tagged.some(([from, to]) => at + CROSS > from && at - CROSS < to);
    const was = hides(this.cross);
    this.cross = y;
    if (was || hides(y)) this.scheduleRedraw();
  }

  // within runs a painter that may write across the plot and its price axis but
  // not below them: a stop under the prices in view is not a line on the RSI.
  within(ctx, env, painter) {
    if (!painter) return;
    ctx.save();
    ctx.beginPath();
    ctx.rect(0, 0, env.w, env.plot.h);
    ctx.clip();
    try { painter(ctx, env); } catch (err) { console.warn(err); }
    ctx.restore();
  }

  paint(ctx, item, env, selected) {
    const def = TOOLS[item.tool];
    if (!def) return;
    const pts = this.corners(item);
    if (pts.some((p) => !isFinite(p.x) || !isFinite(p.y))) return;
    ctx.save();
    try {
      const zoneEnv = def.fillable ? { ...env, zoneFilledAt: this.zoneFilledX(item), zoneUp: this.zoneUp(item) } : env;
      def.draw(ctx, pts, lookOf(item.style, css), zoneEnv);
    } catch (err) {
      console.warn("çizim hatası", item.tool, err);
    }
    ctx.restore();
    // TradingView's anchors: hollow rings in the accent colour on the chart's
    // background, shown on the selected object and, fainter, on the one the
    // pointer rests on — what can be grabbed is seen before it is pressed. A
    // locked object's are grey and smaller: it can be reached through the
    // menu, but nothing suggests it can be dragged.
    const hovered = !selected && item.id === this.hover && this.interactive && !this.tool;
    if (selected || hovered) {
      ctx.save();
      ctx.fillStyle = css("--chart-bg");
      ctx.strokeStyle = item.locked ? css("--text-muted") : css("--accent");
      ctx.globalAlpha = selected ? 1 : 0.7;
      ctx.lineWidth = 1.5;
      const r = item.locked ? RING - 1 : RING;
      for (const p of pts) {
        ctx.beginPath();
        ctx.arc(p.x, p.y, r, 0, Math.PI * 2);
        ctx.fill();
        ctx.stroke();
      }
      ctx.restore();
    }
  }

  style() {
    // A tool's own defaults sit between the common ones and what it was last
    // given: a Fibonacci starts with thin lines, a trend line with 2 px.
    return { ...DEFAULT_STYLE, ...(TOOLS[this.tool]?.style || {}), ...(this.activeStyle || {}) };
  }

  /* ── tool lifecycle ──────────────────────────────────────────────── */

  setTool(key) {
    if (key && this.readOnly()) key = null;
    this.cancel();
    // Each tool starts with the look it was last given: an order block drawn
    // the way the previous one was finished, not reset to the default blue.
    this.activeStyle = key ? recallStyle(key) : null;
    this.tool = key;
    this.stage.style.cursor = key ? "crosshair" : "";
    this.stage.classList.toggle("placing", !!key);
  }

  cancel() {
    this.tool = null;
    this.pending = [];
    this.cursor = null;
    this.stage.classList.remove("placing");
    this.redraw();
  }

  async commit(points) {
    const def = TOOLS[this.tool];
    const item = {
      id: uid(),
      tool: this.tool,
      points,
      style: this.style(),
      visible: null, hidden: false, locked: false,
      z: this.topZ() + 1,
    };
    const finished = this.tool;
    if (def.prompt) {
      // Typed in place, at the anchor, rather than in a browser dialog that
      // covers the chart and cannot be edited afterwards. The tool is put down
      // first: a click elsewhere while the box is open closes the box, and it
      // must not also be taken as the first point of another object.
      this.tool = null;
      this.pending = [];
      this.stage.classList.remove("placing");
      const at = this.toXY(points[0]);
      const text = await this.askText(at, "", def.prompt);
      if (text === null || !text.trim()) { this.cancel(); this.onToolDone(finished); return; }
      item.style = { ...item.style, text: text.trim() };
    }
    this.items.push(item);
    this.record({ op: "remove", id: item.id });
    this.selected = item.id;
    this.cancel();
    this.changed();
    this.onToolDone(finished);
    try {
      await this.save(item);
    } catch (err) {
      toast(`Çizim kaydedilemedi: ${err.message}`, true);
    }
  }

  // askText puts a text box on the chart at a point and resolves with what was
  // typed: Enter or leaving the box keeps it, Escape gives null.
  askText(at, value, placeholder) {
    return new Promise((resolve) => {
      const input = document.createElement("input");
      input.className = "draw-text-edit";
      input.value = value || "";
      input.placeholder = placeholder || "Metin";
      input.maxLength = 200;
      input.spellcheck = false;
      const x = isFinite(at.x) ? at.x : this.w / 2;
      const y = isFinite(at.y) ? at.y : this.h / 2;
      input.style.left = `${Math.max(4, Math.min((this.w || 300) - 190, x))}px`;
      input.style.top = `${Math.max(4, Math.min((this.paneH || 200) - 32, y - 14))}px`;
      let done = false;
      const finish = (v) => {
        if (done) return;
        done = true;
        input.remove();
        resolve(v);
      };
      input.addEventListener("keydown", (e) => {
        e.stopPropagation(); // the page's own shortcuts must not fire while typing
        if (e.key === "Enter") finish(input.value);
        else if (e.key === "Escape") finish(null);
      });
      input.addEventListener("blur", () => finish(input.value));
      this.stage.append(input);
      input.focus();
      input.select();
    });
  }

  topZ() {
    return this.items.reduce((m, i) => Math.max(m, i.z || 0), 0);
  }

  /* ── hit testing ─────────────────────────────────────────────────── */

  // tradeAt is a position as the tool in hand would put it down there: a tenth of
  // the pane at risk, wide enough to take hold of. With pulled the press has
  // been drawn on to that point, which says its stop or its target.
  tradeAt(x, y, pulled = null) {
    const { side } = TOOLS[this.tool ?? this.drag?.item.tool], h = this.paneH || this.plot().h;
    const entry = this.snap(this.toPoint(x, y), MAGNET), at = this.toXY(entry).y;
    const reach = Math.max(28, Math.min(90, h * 0.1)), wide = Math.max(110, Math.min(240, this.plot().w * 0.2));
    const risk = Math.abs(this.toPoint(x, at + reach).price - entry.price);
    const far = pulled && Math.abs(pulled.x - x) > 60 ? Math.max(pulled.x, x + 60) : x + wide;
    return tradeFrom(entry, side, risk, this.toPoint(far, y).time, pulled ? this.snap(this.toPoint(pulled.x, pulled.y), MAGNET).price : null);
  }

  // tick is the smallest step of the symbol's price.
  tick() { return 10 ** -(this.priceDigits ?? 2); }

  // corners are an object's points on the screen, where its rings stand: a
  // position's stop and target at the end of the box as it is drawn.
  corners(item) {
    const pts = item.points.map((p) => this.toXY(p));
    if (!TOOLS[item.tool]?.side || pts.length < 3) return pts;
    const x = boxEnd(pts);
    return [pts[0], { ...pts[1], x }, { ...pts[2], x }];
  }

  hitHandle(item, x, y, by = 0) {
    const pts = this.corners(item), near = HANDLE + 2 + by;
    for (let i = 0; i < pts.length; i++) {
      if (Math.abs(pts[i].x - x) <= near && Math.abs(pts[i].y - y) <= near) return i;
    }
    return -1;
  }

  // edgeOf reports which side of a box the pointer is over, as the axis that
  // side is allowed to move on and the anchor that owns it.
  //
  // Dragging a corner moves both axes at once, which is the wrong instrument
  // when the intent is "leave the levels alone, just start it earlier" — or the
  // reverse. A side answers exactly one of those questions, so it is
  // constrained to one axis. Corners are checked first and keep their freedom.
  edgeOf(item, x, y) {
    if (TOOLS[item.tool]?.side) return this.lineOf(item, x, y);
    if (!isBox(item.tool) || item.points.length < 2) return null;
    const [a, b] = item.points.map((p) => this.toXY(p));
    if (!isFinite(a.x) || !isFinite(b.x)) return null;
    const x0 = Math.min(a.x, b.x), x1 = Math.max(a.x, b.x);
    const y0 = Math.min(a.y, b.y), y1 = Math.max(a.y, b.y);
    const spanX = x >= x0 - LINE && x <= x1 + LINE;
    const spanY = y >= y0 - LINE && y <= y1 + LINE;
    // Which anchor sits on the top edge, and which on the left.
    const top = a.y <= b.y ? 0 : 1;
    const left = a.x <= b.x ? 0 : 1;
    if (spanX && Math.abs(y - y0) <= LINE) return { axis: "price", index: top };
    if (spanX && Math.abs(y - y1) <= LINE) return { axis: "price", index: 1 - top };
    if (spanY && Math.abs(x - x0) <= LINE) return { axis: "time", index: left };
    if (spanY && Math.abs(x - x1) <= LINE) return { axis: "time", index: 1 - left };
    return null;
  }

  // lineOf is the line of a position under the pointer: its stop or its target,
  // which move in price, or either end of the box, which moves in time. The entry
  // moves the whole of it.
  lineOf(item, x, y, by = 0) {
    const [entry, stop, target] = this.corners(item);
    if (!target || !isFinite(entry.x) || !isFinite(stop.x)) return null;
    const near = LINE + by, on = (a, b) => Math.abs(a - b) <= near, within = (v, a, b) => v >= Math.min(a, b) - near && v <= Math.max(a, b) + near;
    if (within(x, entry.x, stop.x)) {
      if (on(y, entry.y)) return { axis: "all", index: 0 };
      if (on(y, stop.y)) return { axis: "price", index: 1 };
      if (on(y, target.y)) return { axis: "price", index: 2 };
    }
    if (within(y, stop.y, target.y)) {
      if (on(x, stop.x)) return { axis: "time", index: 1 };
      if (on(x, entry.x)) return { axis: "time", index: 0 };
    }
    return null;
  }

  // hitItem is the topmost object under a point; by is how much further from it a
  // finger may land.
  hitItem(x, y, by = 0) {
    const HIT = LINE + by;
    // Hidden or locked objects are not grabbable: the point of both switches is
    // that a click goes to the chart instead.
    if (this.hidden || this.locked) return null;
    // Topmost first, so the most recently drawn object wins an overlap.
    for (let i = this.items.length - 1; i >= 0; i--) {
      const item = this.items[i];
      // Not on this timeframe, or put away: it is not there to be clicked.
      if (!this.shown(item)) continue;
      const pts = item.points.map((p) => this.toXY(p));
      if (pts.some((p) => !isFinite(p.x))) continue;
      if (this.hitHandle(item, x, y, by) >= 0) return item;

      const def = TOOLS[item.tool];
      if (def?.side) {
        if (this.lineOf(item, x, y, by)) return item;
        continue;
      }
      // Horizontal-only tools are grabbed by their level anywhere across the pane.
      if (def && (item.tool === "horizontal" || item.tool === "liquidity" || item.tool === "horizontalRay")) {
        if (Math.abs(pts[0].y - y) <= HIT) return item;
        continue;
      }
      if (item.tool === "vertical" && Math.abs(pts[0].x - x) <= HIT) return item;

      if (pts.length === 1) {
        if (Math.hypot(pts[0].x - x, pts[0].y - y) <= HIT * 2) return item;
        continue;
      }
      // Boxes are grabbed on their edges; their fill stays click-through so a
      // large zone does not swallow every click inside it.
      if (isBox(item.tool)) {
        const x0 = Math.min(pts[0].x, pts[1].x), x1 = Math.max(pts[0].x, pts[1].x);
        const y0 = Math.min(pts[0].y, pts[1].y), y1 = Math.max(pts[0].y, pts[1].y);
        const nearX = x >= x0 - HIT && x <= x1 + HIT;
        const nearY = y >= y0 - HIT && y <= y1 + HIT;
        if (nearX && (Math.abs(y - y0) <= HIT || Math.abs(y - y1) <= HIT)) return item;
        if (nearY && (Math.abs(x - x0) <= HIT || Math.abs(x - x1) <= HIT)) return item;
        continue;
      }
      for (let k = 0; k + 1 < pts.length; k++) {
        if (distToSegment({ x, y }, pts[k], pts[k + 1]) <= HIT) return item;
      }
    }
    return null;
  }

  /* ── pointer handling ────────────────────────────────────────────── */

  // coarsePointer is true on a touchscreen. The objects still render there;
  // what stops is editing them. A line is caught within seven pixels and a
  // handle is nine across — figures chosen for a cursor, and nowhere near a
  // fingertip. Rather than intercepting gestures it cannot serve well, the
  // layer stands back and lets the chart have them, which is also what makes
  // the page scroll instead of fighting the drag.
  get coarsePointer() {
    return window.matchMedia?.("(pointer: coarse)").matches ?? false;
  }

  _bind() {
    this._bindFollow();
    if (!this.coarsePointer && this.interactive) this._bindPointer();
  }

  // _bindFollow keeps the objects on the candles while the chart moves, on a
  // touchscreen and on a companion chart as well, where nothing is edited.
  _bindFollow() {
    // At once, not on the next frame: the library reports its glide from its
    // own frame, and the next one would leave the objects a frame behind. A
    // gesture has its repaint this frame already (below).
    this.chart.timeScale().subscribeVisibleLogicalRangeChange(() => {
      if (this.following) this.scheduleRedraw();
      else this.redraw();
    });

    // The time scale is the only thing the chart lets us subscribe to, but the
    // price scale moves too — dragging it, or zooming with the wheel, changes
    // where every object belongs without firing that callback. On the live
    // chart incoming ticks hide the gap by repainting now and then; between
    // them the objects stay behind while the candles move under them.
    //
    // Only while a gesture is in progress, and coalesced into one frame, so
    // this costs a repaint per frame of an actual drag rather than one per
    // mouse move.
    const follow = () => this.scheduleRedraw();
    const end = () => {
      if (!this.following) return;
      this.following = false;
      follow(); // one last frame, after the scale has settled
    };
    this.stage.addEventListener("pointerdown", () => { this.following = true; });
    window.addEventListener("pointerup", end);
    window.addEventListener("pointercancel", end);
    this.stage.addEventListener("pointermove", () => { if (this.following) follow(); });
    this.stage.addEventListener("wheel", follow, { passive: true });
  }

  _bindPointer() {
    const local = (ev) => {
      const r = this.canvas.getBoundingClientRect();
      return { x: ev.clientX - r.left, y: ev.clientY - r.top };
    };

    // Controls the layer puts over the chart (the text box, the object list)
    // sit inside the stage, so its capture listeners see their clicks first.
    // Those belong to the control, not to the chart.
    const onControl = (ev) => !!ev.target?.closest?.(".draw-text-edit, .draw-list, .draw-bar, .draw-ctx, .realtime-btn");

    // Capture phase: decide before the chart sees the event.
    this.stage.addEventListener("pointerdown", (ev) => {
      if (ev.button !== 0 || onControl(ev)) return;
      const { x, y } = local(ev);
      if (y > this.paneH) return; // an oscillator pane's press

      if (this.tool) {
        ev.preventDefault();
        ev.stopPropagation();
        claimTouch(ev);
        const def = TOOLS[this.tool];
        if (def.freehand) {
          this.freehand = [this.toPoint(x, y)];
          this.pending = this.freehand;
          this.stage.setPointerCapture?.(ev.pointerId);
          return;
        }
        if (def.side) {
          // It is there at the first press; drawn on before it is let go, the
          // press takes the stop with it.
          const points = this.tradeAt(x, y);
          guard(() => this.commit(points))();
          this.drag = { item: this.items.at(-1), start: { x, y }, placing: true, moved: false };
          this.stage.setPointerCapture?.(ev.pointerId);
          this.redraw();
          return;
        }
        // Pressed again where the last point is, an open-ended one is done: the
        // second press of a double click.
        const last = this.pressed;
        this.pressed = { x, y };
        if (def.points < 0 && this.pending.length && Math.hypot(last.x - x, last.y - y) <= 5) {
          this.finishPending();
          return;
        }
        this.pending.push(this.snap(this.toPoint(x, y)));
        if (def.points > 0 && this.pending.length >= def.points) {
          guard(() => this.commit(this.pending.slice()))();
        }
        this.redraw();
        return;
      }

      const item = this.hitItem(x, y);
      if (!item) {
        if (this.selected) { this.selected = null; this.redraw(); this.onChange(); }
        return; // let the chart pan
      }
      if (item.locked) {
        // Selected, so its menu can unlock it — but the press still goes to
        // the chart, which pans as if the object were not there.
        if (this.selected !== item.id) { this.selected = item.id; this.redraw(); this.onChange(); }
        return;
      }
      ev.preventDefault();
      ev.stopPropagation();
      // A touchscreen whose main pointer is a mouse (a laptop's) keeps the
      // layer bound: a finger on an object there moves the object alone.
      claimTouch(ev);
      this.selected = item.id;
      this.onChange();
      const handle = this.hitHandle(item, x, y);
      this.drag = {
        item,
        handle,
        // Only consulted when the grab missed a corner.
        edge: handle >= 0 ? null : this.edgeOf(item, x, y),
        start: { x, y },
        before: item.points.map((p) => ({ ...p })),
        state: stateOf(item),
        moved: false,
      };
      this.stage.setPointerCapture?.(ev.pointerId);
      this.redraw();
    }, true);

    this.stage.addEventListener("pointermove", (ev) => {
      if (onControl(ev) && !this.drag && !this.freehand) return;
      const { x, y } = local(ev);

      if (this.freehand) {
        ev.stopPropagation();
        this.freehand.push(this.toPoint(x, y));
        this.scheduleRedraw();
        return;
      }

      if (this.drag) {
        ev.preventDefault();
        ev.stopPropagation();
        const item = this.drag.item;
        if (this.drag.placing) {
          const { start } = this.drag;
          if (!this.drag.moved && Math.hypot(x - start.x, y - start.y) < 6) return; // the press itself
          this.drag.moved = true;
          item.points = this.tradeAt(start.x, start.y, { x, y });
          this.scheduleRedraw();
          return;
        }
        this.drag.moved = true;
        const part = this.drag.handle >= 0 ? this.drag.handle : this.drag.edge;
        if (TOOLS[item.tool]?.side && part !== null && part.axis !== "all") {
          item.points = tradeWith(this.drag.before, part, this.snap(this.toPoint(x, y), MAGNET), this.tick());
        } else if (this.drag.handle >= 0) {
          item.points[this.drag.handle] = this.snap(this.toPoint(x, y));
        } else if (this.drag.edge && this.drag.edge.axis !== "all") {
          // One axis follows the cursor, the other keeps the value it was
          // drawn with — rebuilt from `before` each time so a slow drag cannot
          // accumulate rounding.
          const { axis, index } = this.drag.edge;
          const at = this.snap(this.toPoint(x, y));
          item.points = this.drag.before.map((p, i) => {
            if (i !== index) return { ...p };
            return axis === "price" ? { ...p, price: at.price } : { ...p, time: at.time };
          });
        } else {
          // Move the whole object by the delta in logical/price space, so it
          // keeps its shape rather than being re-fitted to the cursor.
          const from = this.toPoint(this.drag.start.x, this.drag.start.y);
          const to = this.toPoint(x, y);
          const dt = to.time - from.time;
          const dp = to.price - from.price;
          item.points = this.drag.before.map((p) => ({ time: p.time + dt, price: p.price + dp }));
        }
        this.scheduleRedraw();
        return;
      }

      if (y > this.paneH) {
        if (!this.tool) this.stage.style.cursor = "";
        return;
      }

      if (this.tool) {
        this.cursor = { x, y };
        this.scheduleRedraw();
        return;
      }

      // Hovering a drawing hints that it is grabbable, and on a box which way
      // that side will go — so the constraint is visible before the drag.
      const over = this.hitItem(x, y);
      if ((over?.id ?? null) !== this.hover) {
        this.hover = over?.id ?? null;
        this.scheduleRedraw();
      }
      if (!over) {
        // Only the cursor this layer set is taken back: the demo account's
        // and the alerts' lines set their own over the same stage.
        if (this.ownCursor) this.stage.style.cursor = "";
        this.ownCursor = false;
      } else if (this.hitHandle(over, x, y) >= 0) {
        this.stage.style.cursor = "move";
        this.ownCursor = true;
      } else {
        const edge = this.edgeOf(over, x, y);
        this.stage.style.cursor = edge && edge.axis !== "all"
          ? (edge.axis === "price" ? "ns-resize" : "ew-resize")
          : "move";
        this.ownCursor = true;
      }
    }, true);
    this.stage.addEventListener("pointerleave", () => {
      if (this.hover === null) return;
      this.hover = null;
      this.scheduleRedraw();
    });

    const finish = (ev) => {
      if (this.freehand) {
        const pts = this.freehand;
        this.freehand = null;
        if (pts.length > 2) guard(() => this.commit(pts))();
        else this.cancel();
        ev?.stopPropagation();
        return;
      }
      if (this.drag) {
        const { item, state, moved, placing } = this.drag;
        this.drag = null;
        ev?.stopPropagation();
        if (moved) {
          // Sized as it was put down, one step back takes it away.
          if (!placing) this.record({ op: "set", id: item.id, state });
          guard(() => this.save(item))();
          this.onChange();
        }
      }
    };
    this.stage.addEventListener("pointerup", finish, true);
    this.stage.addEventListener("pointercancel", finish, true);

    // Double click opens a text object's text for editing in place; the one that
    // has just finished an open-ended object (finishPending) says nothing more.
    this.stage.addEventListener("dblclick", (ev) => {
      if (onControl(ev)) return;
      if (this.tool || performance.now() - (this.finished ?? -1000) < 600) return;
      const { x, y } = local(ev);
      if (y > this.paneH) return;
      const item = this.hitItem(x, y);
      if (item && TOOLS[item.tool]?.prompt) {
        ev.preventDefault();
        ev.stopPropagation();
        guard(() => this.editText(item.id))();
      }
    }, true);
  }

  // finishPending ends an open-ended object where it is: a second press on its
  // last point, or Enter (chart.js).
  finishPending() {
    const def = TOOLS[this.tool];
    if (!def || def.points > 0 || def.freehand) return false;
    if (this.pending.length < 2) { this.cancel(); this.redraw(); return true; }
    this.finished = performance.now();
    guard(() => this.commit(this.pending.slice()))();
    this.redraw();
    return true;
  }

  // scheduleRedraw collapses any number of requests in one frame into a single
  // repaint.
  scheduleRedraw() {
    if (this.pendingFrame) return;
    this.pendingFrame = requestAnimationFrame(() => {
      this.pendingFrame = 0;
      this.redraw();
    });
  }

  /* ── editing ─────────────────────────────────────────────────────── */

  // Every edit records the operation that takes it back, and applying an
  // operation returns the one that takes *that* back. Undo and redo are then
  // the same walk in two directions, and a kind of edit added later — a new
  // flag, a reorder — is undoable by recording one "set", nothing more.
  //
  //   {op:"remove", id}        delete the object
  //   {op:"insert", item}      put an object back, whole
  //   {op:"set", id, state}    give an object an earlier state
  //   {op:"batch", ops}        several at once (clearing everything)
  record(op) {
    this.undoStack.push(op);
    if (this.undoStack.length > 100) this.undoStack.shift();
    this.redoStack = [];
  }

  async apply(op) {
    switch (op.op) {
      case "remove": {
        const item = this.items.find((i) => i.id === op.id);
        if (!item) return null;
        this.items = this.items.filter((i) => i.id !== op.id);
        if (this.selected === op.id) this.selected = null;
        await this.deleteRemote(op.id);
        return { op: "insert", item: copyItem(item) };
      }
      case "insert": {
        const item = copyItem(op.item);
        this.items = sortByZ([...this.items.filter((i) => i.id !== item.id), item]);
        await this.save(item).catch((e) => toast(e.message, true));
        return { op: "remove", id: item.id };
      }
      case "set": {
        const item = this.items.find((i) => i.id === op.id);
        if (!item) return null;
        const now = stateOf(item);
        Object.assign(item, copyState(op.state));
        this.items = sortByZ(this.items);
        this.fillCache.delete(item.id);
        await this.save(item).catch((e) => toast(e.message, true));
        return { op: "set", id: item.id, state: now };
      }
      case "batch": {
        const inverse = [];
        for (const o of op.ops) {
          const inv = await this.apply(o);
          if (inv) inverse.unshift(inv);
        }
        return { op: "batch", ops: inverse };
      }
    }
    return null;
  }

  async undo() { return this.walk(this.undoStack, this.redoStack); }
  async redo() { return this.walk(this.redoStack, this.undoStack); }

  async walk(from, to) {
    const op = from.pop();
    if (!op) return false;
    const inverse = await this.apply(op);
    if (inverse) to.push(inverse);
    this.changed();
    return true;
  }

  async deleteRemote(id) {
    if (this.snapshot || this.guestNote()) return;
    await del(`/api/drawings?id=${encodeURIComponent(id)}&${this.spaceParam()}`)
      .catch((e) => toast(e.message, true));
  }

  async deleteSelected() {
    const item = this.selectedItem();
    if (!item || this.readOnly()) return null;
    this.items = this.items.filter((i) => i.id !== item.id);
    this.record({ op: "insert", item: copyItem(item) });
    this.selected = null;
    this.changed();
    await this.deleteRemote(item.id);
    return item;
  }

  async cloneSelected() {
    const item = this.selectedItem();
    if (!item || this.readOnly()) return;
    const copy = {
      ...copyItem(item),
      id: uid(),
      locked: false,
      z: this.topZ() + 1,
      points: item.points.map((p) => ({ time: p.time + this.barSeconds * 3, price: p.price })),
    };
    await this.adopt(copy);
  }

  // copySelected hands back what a paste needs: the object without its
  // identity, so pasting twice makes two.
  copySelected() {
    const item = this.selectedItem();
    if (!item) return null;
    const c = copyItem(item);
    delete c.id;
    return { ...c, locked: false, hidden: false, symbol: this.symbol };
  }

  // paste places a copied object on this chart. Its times and prices are kept,
  // which is right on the same symbol and on a twin quoted at the same level
  // (XAUUSD and gold futures). On a symbol trading somewhere else entirely the
  // copy would land off-screen, so it is carried into the middle of the
  // visible range by ratio rather than by difference: a 0.6% swing on BTC stays
  // a 0.6% swing on ETH, where the same dollar distance would be several times
  // the height of the chart.
  async paste(clip) {
    if (!clip || !TOOLS[clip.tool] || this.readOnly()) return;
    let points = clip.points.map((p) => ({ ...p }));
    const top = this.series.coordinateToPrice(0);
    const bottom = this.series.coordinateToPrice(this.paneH || 0);
    if (top !== null && bottom !== null) {
      const lo = Math.min(top, bottom), hi = Math.max(top, bottom);
      const prices = points.map((p) => p.price);
      const pLo = Math.min(...prices), pHi = Math.max(...prices);
      if (pHi < lo || pLo > hi) {
        const from = (pLo + pHi) / 2, to = (lo + hi) / 2;
        points = from > 0 && to > 0
          ? points.map((p) => ({ ...p, price: p.price * (to / from) }))
          : points.map((p) => ({ ...p, price: p.price + (to - from) }));
      }
    }
    await this.adopt({ ...copyItem(clip), id: uid(), z: this.topZ() + 1, points });
  }

  // adopt adds a ready-made object (a clone, a paste) as one undoable step.
  async adopt(item) {
    if (this.readOnly()) return;
    this.items.push(item);
    this.items = sortByZ(this.items);
    this.selected = item.id;
    this.record({ op: "remove", id: item.id });
    this.changed();
    await this.save(item).catch((e) => toast(e.message, true));
  }

  // update changes an object as one undoable step. Repeated small changes to
  // the same object — every step of a slider — fold into the step already
  // recorded, so one undo takes back the whole adjustment, not its last pixel.
  async update(id, patch, { fold = false, debounce = false } = {}) {
    const item = this.items.find((i) => i.id === id);
    if (!item || this.readOnly()) return;
    const last = this.undoStack[this.undoStack.length - 1];
    const folds = fold && last && last.op === "set" && last.id === id && last.fold && Date.now() - last.at < 1500;
    if (folds) last.at = Date.now();
    else this.record({ op: "set", id, state: stateOf(item), fold, at: Date.now() });
    Object.assign(item, patch);
    if (patch.style) rememberStyle(item.tool, item.style);
    if ("z" in patch) this.items = sortByZ(this.items);
    if ("hidden" in patch && patch.hidden && this.selected === id) this.selected = null;
    this.fillCache.delete(id);
    this.changed();
    if (debounce) this.saveSoon(item);
    else await this.save(item).catch((e) => toast(e.message, true));
  }

  async restyleSelected(patch, opts = { fold: true, debounce: true }) {
    const item = this.selectedItem();
    if (!item) return;
    await this.update(item.id, { style: { ...item.style, ...patch } }, opts);
  }

  async editText(id) {
    const item = this.items.find((i) => i.id === id);
    if (!item || this.readOnly()) return;
    this.selected = id;
    this.redraw();
    const text = await this.askText(this.toXY(item.points[0]), item.style.text || "", TOOLS[item.tool]?.prompt);
    if (text === null || !text.trim() || text.trim() === item.style.text) return;
    await this.update(id, { style: { ...item.style, text: text.trim() } });
  }

  async bringToFront(id) { await this.update(id, { z: this.topZ() + 1 }); }

  async sendToBack(id) {
    const bottom = this.items.reduce((m, i) => Math.min(m, i.z || 0), 0);
    await this.update(id, { z: bottom - 1 });
  }

  selectedItem() {
    return this.items.find((i) => i.id === this.selected) || null;
  }

  // clearAll removes every object of the symbol, on every timeframe, as one
  // step that a single undo brings back.
  async clearAll() {
    if (this.readOnly()) return 0;
    const removed = this.items.map(copyItem);
    if (!this.guestNote()) await del(`/api/drawings?${this.query()}`);
    this.items = [];
    this.selected = null;
    if (removed.length) this.record({ op: "batch", ops: removed.map((item) => ({ op: "insert", item })) });
    this.changed();
    return removed.length;
  }

  // mirror shows another layer's objects — the main chart's, on a companion
  // chart of the same instrument. The items are shared, not copied: they are
  // only read here, and the owner calls this again after each change.
  mirror(from) {
    this.symbol = from.symbol;
    this.asked = null;
    this.items = from.items;
    this.snapshot = from.snapshot;
    this.hidden = from.hidden;
    this.fillCache.clear();
    this.redraw();
  }

  // exportItems hands a saved chart the objects on screen — the ones that were
  // seen, in the order they were painted. Hidden objects and those kept for
  // other timeframes were not part of the picture and are not part of the
  // record either.
  exportItems() {
    if (this.hidden) return [];
    return this.items.filter((i) => this.shown(i)).map((i) => ({ tool: i.tool, points: i.points, style: i.style }));
  }

  // showSnapshot puts a saved chart's objects on screen in place of the live
  // ones. Editing them would either change nothing that is kept or write a
  // record's lines into the live chart, so they arrive locked and every edit
  // is refused until load() brings the live objects back.
  showSnapshot(items, info) {
    this.cancel();
    this.asked = null;
    this.snapshot = info || {};
    this.selected = null;
    this.items = (items || []).filter((it) => it && TOOLS[it.tool]).map((it, i) => ({
      id: `kayit-${i}`,
      tool: it.tool,
      points: (it.points || []).map((p) => ({ ...p })),
      style: { ...DEFAULT_STYLE, ...(it.style || {}) },
      visible: null,
      hidden: false,
      locked: true,
      z: i,
    }));
    this.undoStack = [];
    this.redoStack = [];
    this.fillCache.clear();
    this.changed();
  }

  // readOnly answers every edit while a saved chart is on screen, and says why
  // nothing happened rather than leaving a click to look broken.
  readOnly() {
    if (!this.snapshot) return false;
    toast("Kayıtlı görünüm salt okunur — düzenlemek için canlı çizimlere dön");
    return true;
  }
}

/* ── helpers ──────────────────────────────────────────────────────── */

function isBox(tool) {
  return ["rectangle", "fvg", "orderBlock", "breaker", "measure", "dataRange", "priceRange", "dateRange", "flatChannel", "gannBox", "gannSquare"].includes(tool);
}

// touched names the objects a recorded edit is about.
const touched = (op) => (op.op === "batch" ? op.ops.flatMap(touched) : [op.id ?? op.item.id]);

// fromRow reads a stored object. Fields added later are absent on objects
// saved before them, and absent means the old behaviour: shown everywhere,
// not hidden, not locked, painted in the order it was saved.
function fromRow(r) {
  let data = {};
  try { data = (typeof r.data === "string" ? JSON.parse(r.data) : r.data) || {}; } catch { /* unreadable: draw nothing odd */ }
  return {
    id: r.id,
    tool: r.tool,
    points: data.points || [],
    style: { ...DEFAULT_STYLE, ...(data.style || {}) },
    visible: Array.isArray(data.visible) && data.visible.length ? data.visible : null,
    hidden: !!data.hidden,
    locked: !!data.locked,
    z: Number.isFinite(data.z) ? data.z : 0,
  };
}

// toData is what is stored. Defaults are left out so an object that was never
// touched looks exactly as it did before these fields existed.
function toData(item) {
  const d = { points: item.points, style: item.style };
  if (item.visible) d.visible = item.visible;
  if (item.hidden) d.hidden = true;
  if (item.locked) d.locked = true;
  if (item.z) d.z = item.z;
  return d;
}

// stateOf is everything about an object an edit can change.
function stateOf(item) {
  return copyState(item);
}

function copyState(s) {
  return {
    points: s.points.map((p) => ({ ...p })),
    style: { ...s.style, dash: [...(s.style?.dash || [])] },
    visible: s.visible ? [...s.visible] : null,
    hidden: !!s.hidden,
    locked: !!s.locked,
    z: s.z || 0,
  };
}

function copyItem(item) {
  return { id: item.id, tool: item.tool, ...copyState(item) };
}

// Stable: objects with the same z keep the order the server gave them, which
// is the order they were saved in.
function sortByZ(items) {
  return items
    .map((it, i) => [it, i])
    .sort((a, b) => (a[0].z || 0) - (b[0].z || 0) || a[1] - b[1])
    .map(([it]) => it);
}

/* ── per-tool style memory ────────────────────────────────────────── */

// A convenience of this browser only, so localStorage: losing it costs
// nothing but the default colour coming back. Every access is guarded —
// private windows and blocked site data throw on it.
const STYLE_KEYS = ["color", "width", "dash", "fill", "fontSize"];

function rememberStyle(tool, style) {
  try {
    const keep = {};
    for (const k of STYLE_KEYS) if (style[k] !== undefined) keep[k] = style[k];
    localStorage.setItem(`draw-style:${tool}`, JSON.stringify(keep));
  } catch { /* storage unavailable */ }
}

function recallStyle(tool) {
  try {
    const raw = localStorage.getItem(`draw-style:${tool}`);
    return raw ? JSON.parse(raw) : null;
  } catch {
    return null;
  }
}

function padPoints(pts, want) {
  if (want <= 0 || pts.length >= want) return pts;
  const out = pts.slice();
  while (out.length < want) out.push(pts[pts.length - 1]);
  return out;
}

function distToSegment(p, a, b) {
  const dx = b.x - a.x, dy = b.y - a.y;
  const len2 = dx * dx + dy * dy;
  if (!len2) return Math.hypot(p.x - a.x, p.y - a.y);
  let t = ((p.x - a.x) * dx + (p.y - a.y) * dy) / len2;
  t = Math.max(0, Math.min(1, t));
  return Math.hypot(p.x - (a.x + t * dx), p.y - (a.y + t * dy));
}
