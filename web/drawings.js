// The drawing layer that sits over the chart.
//
// Objects are stored as {time, price} anchors, never pixels, so they stay put
// through panning, zooming and a page reload. Pointer events are inspected in
// the capture phase on the stage: if the gesture belongs to a drawing we take
// it, otherwise it falls through untouched and the chart pans and zooms as
// normal. That keeps chart navigation intact without a mode switch.

import { api, put, del, uid, toast, guard, css } from "./core.js";
import { TOOLS, DEFAULT_STYLE } from "./tools.js";
// logicalFromTime is fractional between bars and past the last one; the
// library's own conversion answers 0 there (coords.js).
import { logicalToX } from "./coords.js";

const HIT = 7;      // px tolerance for hitting a line
const HANDLE = 4.5; // px half-size of a control handle

export class DrawingLayer {
  constructor({ canvas, stage, chart, series, space, onCountChange, onToolDone }) {
    this.canvas = canvas;
    // Which chart these objects belong to. Empty is the one drawn on by hand;
    // the detector owns a named one, and the two never see each other.
    this.space = space || "";
    this.stage = stage;
    this.chart = chart;
    this.series = series;
    this.ctx = canvas.getContext("2d");
    this.onCountChange = onCountChange || (() => {});
    this.onToolDone = onToolDone || (() => {});

    this.items = [];        // {id, tool, points:[{time,price}], style}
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

    this._bind();
  }

  /* ── data plumbing ───────────────────────────────────────────────── */

  setData(candles, intervalSeconds) {
    this.candles = candles;
    this.times = candles.map((c) => c.time);
    this.barSeconds = intervalSeconds || 60;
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
    this.symbol = symbol;
    this.interval = interval;
    this.selected = null;
    this.cancel();
    await this.load();
  }

  async load() {
    if (!this.symbol) return;
    const rows = await api(`/api/drawings?${this.query()}`);
    this.items = (rows || []).map((r) => {
      const data = typeof r.data === "string" ? JSON.parse(r.data) : r.data;
      return { id: r.id, tool: r.tool, points: data.points || [], style: { ...DEFAULT_STYLE, ...(data.style || {}) } };
    });
    this.undoStack = [];
    this.redoStack = [];
    this.fillCache.clear();
    this.redraw();
    this.onCountChange(this.items.length);
  }

  async save(item) {
    await put(`/api/drawings?${this.spaceParam()}`, {
      id: item.id,
      symbol: this.symbol,
      // Tools that mark a specific bar range only make sense on the timeframe
      // they were drawn on; a level is meant to hold across all of them.
      interval: allTimeframes(item.tool) ? "" : this.interval,
      tool: item.tool,
      data: JSON.stringify({ points: item.points, style: item.style }),
    });
  }

  // query and spaceParam keep the space on every request. Leaving it off any
  // one of them would let a write land in the wrong chart, which is the single
  // thing this separation exists to prevent.
  query() {
    return new URLSearchParams({ symbol: this.symbol, interval: this.interval, space: this.space });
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
  snap(pt) {
    if (!this.magnet || !this.candles.length) return pt;
    const idx = Math.round(this.logicalFromTime(pt.time));
    const c = this.candles[Math.max(0, Math.min(this.candles.length - 1, idx))];
    if (!c) return pt;
    let best = pt.price, dist = Infinity;
    for (const v of [c.open, c.high, c.low, c.close]) {
      const d = Math.abs(v - pt.price);
      if (d < dist) { dist = d; best = v; }
    }
    return { time: c.time, price: best };
  }

  /* ── rendering ───────────────────────────────────────────────────── */

  resize() {
    const r = this.stage.getBoundingClientRect();
    const dpr = window.devicePixelRatio || 1;
    this.canvas.width = Math.max(1, Math.round(r.width * dpr));
    this.canvas.height = Math.max(1, Math.round(r.height * dpr));
    this.ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    this.w = r.width;
    this.h = r.height;
    this.redraw();
  }

  env() {
    const fmtDigits = this.priceDigits ?? 2;
    return {
      w: this.w, h: this.h,
      fmt: (v) => (isFinite(v) ? v.toFixed(fmtDigits) : "—"),
      priceAt: (y) => this.series.coordinateToPrice(y) ?? 0,
      timeAt: (x) => this.timeFromLogical(this.chart.timeScale().coordinateToLogical(x) ?? 0),
      barsBetween: (x0, x1) => {
        const ts = this.chart.timeScale();
        return Math.round((ts.coordinateToLogical(x1) ?? 0) - (ts.coordinateToLogical(x0) ?? 0));
      },
      regression: (x0, x1) => this.regression(x0, x1),
      chipBg: css("--surface-2"),
      up: css("--up"),
      down: css("--down"),
    };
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

    const ctx = this.ctx;
    ctx.clearRect(0, 0, this.w, this.h);
    const env = this.env();

    // Session shading and anything else that belongs behind the objects.
    if (this.background) {
      ctx.save();
      try { this.background(ctx, env); } catch (err) { console.warn(err); }
      ctx.restore();
    }

    if (!this.hidden) {
      for (const item of this.items) this.paint(ctx, item, env, item.id === this.selected);
    }

    // The one being placed, plus a rubber band to the cursor.
    if (this.tool && this.pending.length) {
      const def = TOOLS[this.tool];
      const pts = this.pending.map((p) => this.toXY(p));
      if (this.cursor) pts.push(this.cursor);
      if (pts.length >= 2 || def.points === 1) {
        ctx.save();
        ctx.globalAlpha = 0.85;
        try { def.draw(ctx, padPoints(pts, def.points), this.style(), env); } catch { /* mid-gesture */ }
        ctx.restore();
      }
      ctx.fillStyle = css("--accent");
      for (const p of pts) { ctx.beginPath(); ctx.arc(p.x, p.y, 3, 0, Math.PI * 2); ctx.fill(); }
    }
  }

  paint(ctx, item, env, selected) {
    const def = TOOLS[item.tool];
    if (!def) return;
    const pts = item.points.map((p) => this.toXY(p));
    if (pts.some((p) => !isFinite(p.x) || !isFinite(p.y))) return;
    ctx.save();
    try {
      const zoneEnv = def.fillable ? { ...env, zoneFilledAt: this.zoneFilledX(item) } : env;
      def.draw(ctx, pts, item.style, zoneEnv);
    } catch (err) {
      console.warn("çizim hatası", item.tool, err);
    }
    ctx.restore();
    if (selected) {
      ctx.fillStyle = css("--surface-1");
      ctx.strokeStyle = css("--accent");
      ctx.lineWidth = 1.5;
      for (const p of pts) {
        ctx.beginPath();
        ctx.rect(p.x - HANDLE, p.y - HANDLE, HANDLE * 2, HANDLE * 2);
        ctx.fill();
        ctx.stroke();
      }
    }
  }

  style() {
    return { ...DEFAULT_STYLE, ...(this.activeStyle || {}) };
  }

  /* ── tool lifecycle ──────────────────────────────────────────────── */

  setTool(key) {
    this.cancel();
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
    };
    if (def.prompt) {
      const text = window.prompt(def.prompt + ":", "");
      if (text === null) { this.cancel(); return; }
      item.style = { ...item.style, text };
    }
    this.items.push(item);
    this.pushUndo({ type: "add", id: item.id });
    this.selected = item.id;
    const finished = this.tool;
    this.cancel();
    this.onCountChange(this.items.length);
    this.redraw();
    this.onToolDone(finished);
    try {
      await this.save(item);
    } catch (err) {
      toast(`Çizim kaydedilemedi: ${err.message}`, true);
    }
  }

  /* ── hit testing ─────────────────────────────────────────────────── */

  hitHandle(item, x, y) {
    const pts = item.points.map((p) => this.toXY(p));
    for (let i = 0; i < pts.length; i++) {
      if (Math.abs(pts[i].x - x) <= HANDLE + 2 && Math.abs(pts[i].y - y) <= HANDLE + 2) return i;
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
    if (!isBox(item.tool) || item.points.length < 2) return null;
    const [a, b] = item.points.map((p) => this.toXY(p));
    if (!isFinite(a.x) || !isFinite(b.x)) return null;
    const x0 = Math.min(a.x, b.x), x1 = Math.max(a.x, b.x);
    const y0 = Math.min(a.y, b.y), y1 = Math.max(a.y, b.y);
    const spanX = x >= x0 - HIT && x <= x1 + HIT;
    const spanY = y >= y0 - HIT && y <= y1 + HIT;
    // Which anchor sits on the top edge, and which on the left.
    const top = a.y <= b.y ? 0 : 1;
    const left = a.x <= b.x ? 0 : 1;
    if (spanX && Math.abs(y - y0) <= HIT) return { axis: "price", index: top };
    if (spanX && Math.abs(y - y1) <= HIT) return { axis: "price", index: 1 - top };
    if (spanY && Math.abs(x - x0) <= HIT) return { axis: "time", index: left };
    if (spanY && Math.abs(x - x1) <= HIT) return { axis: "time", index: 1 - left };
    return null;
  }

  hitItem(x, y) {
    // Hidden or locked objects are not grabbable: the point of both switches is
    // that a click goes to the chart instead.
    if (this.hidden || this.locked) return null;
    // Topmost first, so the most recently drawn object wins an overlap.
    for (let i = this.items.length - 1; i >= 0; i--) {
      const item = this.items[i];
      const pts = item.points.map((p) => this.toXY(p));
      if (pts.some((p) => !isFinite(p.x))) continue;
      if (this.hitHandle(item, x, y) >= 0) return item;

      const def = TOOLS[item.tool];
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
    if (this.coarsePointer) {
      this.chart.timeScale().subscribeVisibleLogicalRangeChange(() => this.scheduleRedraw());
      return;
    }
    this._bindPointer();
  }

  _bindPointer() {
    const local = (ev) => {
      const r = this.canvas.getBoundingClientRect();
      return { x: ev.clientX - r.left, y: ev.clientY - r.top };
    };

    // Capture phase: decide before the chart sees the event.
    this.stage.addEventListener("pointerdown", (ev) => {
      if (ev.button !== 0) return;
      const { x, y } = local(ev);

      if (this.tool) {
        ev.preventDefault();
        ev.stopPropagation();
        const def = TOOLS[this.tool];
        if (def.freehand) {
          this.freehand = [this.toPoint(x, y)];
          this.pending = this.freehand;
          this.stage.setPointerCapture?.(ev.pointerId);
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
        if (this.selected) { this.selected = null; this.redraw(); }
        return; // let the chart pan
      }
      ev.preventDefault();
      ev.stopPropagation();
      this.selected = item.id;
      const handle = this.hitHandle(item, x, y);
      this.drag = {
        item,
        handle,
        // Only consulted when the grab missed a corner.
        edge: handle >= 0 ? null : this.edgeOf(item, x, y),
        start: { x, y },
        before: item.points.map((p) => ({ ...p })),
        moved: false,
      };
      this.stage.setPointerCapture?.(ev.pointerId);
      this.redraw();
    }, true);

    this.stage.addEventListener("pointermove", (ev) => {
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
        this.drag.moved = true;
        const item = this.drag.item;
        if (this.drag.handle >= 0) {
          item.points[this.drag.handle] = this.snap(this.toPoint(x, y));
        } else if (this.drag.edge) {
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

      if (this.tool) {
        this.cursor = { x, y };
        this.scheduleRedraw();
        return;
      }

      // Hovering a drawing hints that it is grabbable, and on a box which way
      // that side will go — so the constraint is visible before the drag.
      const over = this.hitItem(x, y);
      if (!over) {
        this.stage.style.cursor = "";
      } else if (this.hitHandle(over, x, y) >= 0) {
        this.stage.style.cursor = "move";
      } else {
        const edge = this.edgeOf(over, x, y);
        this.stage.style.cursor = edge
          ? (edge.axis === "price" ? "ns-resize" : "ew-resize")
          : "move";
      }
    }, true);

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
        const { item, before, moved } = this.drag;
        this.drag = null;
        ev?.stopPropagation();
        if (moved) {
          this.pushUndo({ type: "move", id: item.id, before });
          guard(() => this.save(item))();
        }
      }
    };
    this.stage.addEventListener("pointerup", finish, true);
    this.stage.addEventListener("pointercancel", finish, true);

    // Double click finishes an open-ended polyline.
    this.stage.addEventListener("dblclick", (ev) => {
      if (this.tool && TOOLS[this.tool].points === -1 && this.pending.length >= 2) {
        ev.preventDefault();
        ev.stopPropagation();
        guard(() => this.commit(this.pending.slice()))();
      }
    }, true);

    this.chart.timeScale().subscribeVisibleLogicalRangeChange(() => this.redraw());

    // The time scale is the only thing the chart lets us subscribe to, but the
    // price scale moves too — dragging it, or zooming with the wheel, changes
    // where every object belongs without firing that callback. On the live
    // chart incoming ticks hide the gap by repainting constantly; on a static
    // one the objects simply stay behind while the candles move under them.
    //
    // Only while a gesture is in progress, and coalesced into one frame, so
    // this costs a repaint per frame of an actual drag rather than one per
    // mouse move.
    const follow = () => this.scheduleRedraw();
    this.stage.addEventListener("pointerdown", () => { this.following = true; });
    window.addEventListener("pointerup", () => {
      if (!this.following) return;
      this.following = false;
      follow(); // one last frame, after the scale has settled
    });
    this.stage.addEventListener("pointermove", () => { if (this.following) follow(); });
    this.stage.addEventListener("wheel", follow, { passive: true });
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

  pushUndo(entry) {
    this.undoStack.push(entry);
    if (this.undoStack.length > 80) this.undoStack.shift();
    this.redoStack = [];
  }

  async undo() {
    const entry = this.undoStack.pop();
    if (!entry) return;
    if (entry.type === "add") {
      const item = this.items.find((i) => i.id === entry.id);
      this.items = this.items.filter((i) => i.id !== entry.id);
      this.redoStack.push({ type: "removed", item });
      await del(`/api/drawings?id=${encodeURIComponent(entry.id)}&${this.spaceParam()}`).catch(() => {});
    } else if (entry.type === "move") {
      const item = this.items.find((i) => i.id === entry.id);
      if (item) {
        this.redoStack.push({ type: "move", id: item.id, before: item.points.map((p) => ({ ...p })) });
        item.points = entry.before;
        await this.save(item).catch(() => {});
      }
    } else if (entry.type === "delete") {
      this.items.push(entry.item);
      this.redoStack.push({ type: "added", id: entry.item.id });
      await this.save(entry.item).catch(() => {});
    }
    this.onCountChange(this.items.length);
    this.redraw();
  }

  async deleteSelected() {
    if (!this.selected) return;
    const item = this.items.find((i) => i.id === this.selected);
    if (!item) return;
    this.items = this.items.filter((i) => i.id !== this.selected);
    this.pushUndo({ type: "delete", item });
    this.selected = null;
    this.onCountChange(this.items.length);
    this.redraw();
    await del(`/api/drawings?id=${encodeURIComponent(item.id)}&${this.spaceParam()}`).catch((e) => toast(e.message, true));
  }

  async cloneSelected() {
    const item = this.items.find((i) => i.id === this.selected);
    if (!item) return;
    const copy = {
      id: uid(),
      tool: item.tool,
      style: { ...item.style },
      points: item.points.map((p) => ({ time: p.time + this.barSeconds * 3, price: p.price })),
    };
    this.items.push(copy);
    this.selected = copy.id;
    this.pushUndo({ type: "add", id: copy.id });
    this.onCountChange(this.items.length);
    this.redraw();
    await this.save(copy).catch((e) => toast(e.message, true));
  }

  async restyleSelected(patch) {
    const item = this.items.find((i) => i.id === this.selected);
    if (!item) return;
    item.style = { ...item.style, ...patch };
    this.redraw();
    await this.save(item).catch((e) => toast(e.message, true));
  }

  selectedItem() {
    return this.items.find((i) => i.id === this.selected) || null;
  }

  async clearAll() {
    await del(`/api/drawings?${this.query()}`);
    this.items = [];
    this.selected = null;
    this.undoStack = [];
    this.onCountChange(0);
    this.redraw();
  }

  // exportItems hands the current objects to a snapshot so a saved chart can be
  // reopened live with its analysis intact.
  exportItems() {
    return this.items.map((i) => ({ tool: i.tool, points: i.points, style: i.style }));
  }
}

/* ── helpers ──────────────────────────────────────────────────────── */

function isBox(tool) {
  return ["rectangle", "fvg", "orderBlock", "breaker", "measure", "dataRange", "priceRange", "dateRange", "flatChannel", "gannBox", "gannSquare"].includes(tool);
}

// Levels and zones are meant to hold on every timeframe; everything else is
// pinned to the one it was drawn on.
function allTimeframes(tool) {
  return ["horizontal", "horizontalRay", "liquidity", "equalLevels", "fvg", "orderBlock", "breaker", "priceLabel"].includes(tool);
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
