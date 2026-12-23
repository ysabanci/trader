// The drawing instrument catalogue.
//
// Every tool declares how many points it takes and how to paint itself. Points
// arrive already converted to canvas pixels; the logical {time, price} anchors
// stay with the engine so a drawing survives panning, zooming and reloading.
//
// Renderers share a small set of primitives (line, box, level ladder, label) so
// a new instrument is usually a few lines rather than a new drawing routine.

import { signed } from "./core.js";

/* ── primitives ─────────────────────────────────────────────────────── */

const EXT = 1e5; // far enough past any viewport to read as "infinite"

// lineWidth is a whole number of pixels, as TradingView's 1–4: a line 1.5 px
// wide smears over two or three device pixels and reads as soft. Older
// drawings stored with half widths round to the next whole one.
const lineWidth = (style) => Math.max(1, Math.round(style.width || 2));

// crisp puts a horizontal or vertical line on whole device pixels: an odd
// width centred on a pixel, an even one between two. Off the grid, a 1 px
// line is painted as two pixels at half strength.
function crisp(v, width, dpr = 1) {
  const d = Math.max(1, Math.round(width * dpr));
  return (Math.round(v * dpr - (d % 2 ? 0.5 : 0)) + (d % 2 ? 0.5 : 0)) / dpr;
}

// fontOf is the chart's own face — the axis's — at a size.
const fontOf = (env, size, weight = "") => `${weight}${size}px ${env.font || "sans-serif"}`;

// inkOn picks white or near-black text for a badge of this colour.
function inkOn(hex) {
  const c = hex.replace("#", "");
  const n = c.length === 3 ? c.split("").map((x) => x + x).join("") : c;
  const [r, g, b] = [0, 2, 4].map((i) => parseInt(n.slice(i, i + 2), 16) / 255);
  return 0.2126 * r + 0.7152 * g + 0.0722 * b > 0.6 ? "#131722" : "#ffffff";
}

function stroke(ctx, style, dash) {
  ctx.strokeStyle = style.color;
  ctx.lineWidth = lineWidth(style);
  ctx.setLineDash(dash || style.dash || []);
}

// segment draws a-b, optionally extended past either end along its own slope.
function segment(ctx, a, b, style, { left = false, right = false, dash } = {}) {
  const dx = b.x - a.x, dy = b.y - a.y;
  const len = Math.hypot(dx, dy) || 1;
  const ux = dx / len, uy = dy / len;
  const p0 = left ? { x: a.x - ux * EXT, y: a.y - uy * EXT } : a;
  const p1 = right ? { x: b.x + ux * EXT, y: b.y + uy * EXT } : b;
  stroke(ctx, style, dash);
  ctx.beginPath();
  ctx.moveTo(p0.x, p0.y);
  ctx.lineTo(p1.x, p1.y);
  ctx.stroke();
  ctx.setLineDash([]);
}

function hline(ctx, y, style, env, dash) {
  stroke(ctx, style, dash);
  const yy = crisp(y, ctx.lineWidth, env.dpr);
  ctx.beginPath();
  ctx.moveTo(0, yy);
  ctx.lineTo(env.w, yy);
  ctx.stroke();
  ctx.setLineDash([]);
}

function vline(ctx, x, style, env, dash) {
  stroke(ctx, style, dash);
  const xx = crisp(x, ctx.lineWidth, env.dpr);
  ctx.beginPath();
  ctx.moveTo(xx, 0);
  ctx.lineTo(xx, env.h);
  ctx.stroke();
  ctx.setLineDash([]);
}

function box(ctx, a, b, style, { fill = true, dash, env } = {}) {
  stroke(ctx, style, dash);
  const lw = ctx.lineWidth, dpr = env?.dpr || globalThis.devicePixelRatio || 1;
  const x0 = crisp(Math.min(a.x, b.x), lw, dpr), x1 = crisp(Math.max(a.x, b.x), lw, dpr);
  const y0 = crisp(Math.min(a.y, b.y), lw, dpr), y1 = crisp(Math.max(a.y, b.y), lw, dpr);
  if (fill) {
    ctx.fillStyle = withAlpha(style.color, style.fill ?? 0.12);
    ctx.fillRect(x0, y0, x1 - x0, y1 - y0);
  }
  ctx.strokeRect(x0, y0, x1 - x0, y1 - y0);
  ctx.setLineDash([]);
}

function poly(ctx, pts, style, { close = false, fill = 0 } = {}) {
  if (pts.length < 2) return;
  ctx.beginPath();
  ctx.moveTo(pts[0].x, pts[0].y);
  for (let i = 1; i < pts.length; i++) ctx.lineTo(pts[i].x, pts[i].y);
  if (close) ctx.closePath();
  if (fill > 0) {
    ctx.fillStyle = withAlpha(style.color, fill);
    ctx.fill();
  }
  stroke(ctx, style);
  ctx.stroke();
}

// label carries a number the drawing measures, written as TradingView writes
// one: a solid rounded badge in the drawing's colour, the text in white (or
// black on a light colour). It reads over any candle without a frame.
function label(ctx, x, y, text, style, env, align = "left") {
  if (!text) return;
  const size = Math.max(11, style.fontSize || 12);
  ctx.font = fontOf(env, size);
  ctx.textBaseline = "middle";
  const padX = 6;
  const w = Math.ceil(ctx.measureText(text).width) + padX * 2;
  const h = size + 8;
  let bx = align === "right" ? x - w : align === "center" ? x - w / 2 : x;
  bx = Math.round(Math.max(1, Math.min(bx, env.w - w - 1)));
  const by = Math.round(Math.max(1, Math.min(y - h / 2, env.h - h - 1)));
  ctx.setLineDash([]);
  ctx.fillStyle = style.color;
  roundRect(ctx, bx, by, w, h, 3);
  ctx.fill();
  ctx.fillStyle = inkOn(style.color);
  ctx.textAlign = "left";
  ctx.fillText(text, bx + padX, by + h / 2 + 0.5);
}

// axisTag writes a level's price on the price axis, beside its line, as
// TradingView does. The axis is outside the plot a drawing is kept to, so the
// layer paints it after the drawings (env.chips); without an axis it is a
// badge at the line's end.
function axisTag(ctx, y, style, env) {
  const text = env.fmt(env.priceAt(y));
  const from = env.w, to = env.fullW ?? env.w;
  if (!env.chips || to - from < 30) { label(ctx, env.w - 2, y - 10, text, style, env, "right"); return; }
  if (y < 0 || y > env.h) return;
  env.chips.push(() => {
    ctx.font = fontOf(env, 12);
    ctx.textBaseline = "middle";
    ctx.textAlign = "left";
    ctx.fillStyle = style.color;
    roundRect(ctx, from, Math.round(y) - 10, to - from - 2, 20, 2);
    ctx.fill();
    ctx.fillStyle = inkOn(style.color);
    ctx.fillText(text, from + 6, Math.round(y) + 0.5);
  });
}

// badge is TradingView's measuring readout: a solid rounded box in the
// drawing's colour, one line per quantity, centred on x and set just past y —
// below it when `below`, above it otherwise.
function badge(ctx, x, y, lines, color, env, below) {
  const size = 12, lh = size + 4, padX = 8, padY = 5;
  ctx.font = fontOf(env, size);
  ctx.textBaseline = "middle";
  ctx.textAlign = "center";
  const w = Math.ceil(Math.max(...lines.map((l) => ctx.measureText(l).width))) + padX * 2;
  const h = lines.length * lh - 4 + padY * 2;
  const bx = Math.round(Math.max(1, Math.min(x - w / 2, env.w - w - 1)));
  const by = Math.round(Math.max(1, Math.min(below ? y + 6 : y - 6 - h, env.h - h - 1)));
  ctx.setLineDash([]);
  ctx.fillStyle = color;
  roundRect(ctx, bx, by, w, h, 4);
  ctx.fill();
  ctx.fillStyle = inkOn(color);
  lines.forEach((l, i) => ctx.fillText(l, bx + w / 2, by + padY + lh * i + (lh - 4) / 2 + 0.5));
  ctx.textAlign = "left";
}

// durText writes a span of time short: 45dk, 3sa 15dk, 2g 4sa.
export function durText(sec) {
  const s = Math.abs(sec);
  const d = Math.floor(s / 86400), h = Math.floor((s % 86400) / 3600), m = Math.floor((s % 3600) / 60);
  if (d) return h ? `${d}g ${h}sa` : `${d}g`;
  if (h) return m ? `${h}sa ${m}dk` : `${h}sa`;
  return `${m}dk`;
}

// changeText is a move in price as TradingView's ranges write it: the change
// and its share of where it started.
function changeText(env, from, to) {
  const d = to - from;
  const pc = from ? (d / from) * 100 : 0;
  return `${signed(d, env.fmt)} (${signed(pc, (a) => `${a.toFixed(2)}%`)})`;
}

// spanText is a stretch of time: the bars it covers and how long that is.
const spanText = (env, a, b) =>
  `${Math.abs(env.barsBetween(a.x, b.x))} bar, ${durText(env.timeAt(b.x) - env.timeAt(a.x))}`;

// rangeTool is TradingView's price range, date range and the two together:
// the box between the anchors washed in the drawing's colour, an arrow from
// the first anchor to the second along what is measured, the measured edges
// drawn as lines, and a badge on the side the move went. A fall is red.
function rangeTool(ctx, p, style, env, { price = true, time = true } = {}) {
  const [a, b] = p;
  const from = env.priceAt(a.y), to = env.priceAt(b.y);
  const color = price && to < from && style.color === DEFAULT_STYLE.color ? (env.down || "#f23645") : style.color;
  const s = { ...style, color, width: 1 };
  const lw = 1, dpr = env.dpr;
  const x0 = crisp(Math.min(a.x, b.x), lw, dpr), x1 = crisp(Math.max(a.x, b.x), lw, dpr);
  const y0 = crisp(Math.min(a.y, b.y), lw, dpr), y1 = crisp(Math.max(a.y, b.y), lw, dpr);

  ctx.fillStyle = withAlpha(color, 0.16);
  ctx.fillRect(x0, y0, x1 - x0, y1 - y0);
  stroke(ctx, s, []);
  ctx.beginPath();
  if (price && !time) { ctx.moveTo(x0, y0); ctx.lineTo(x1, y0); ctx.moveTo(x0, y1); ctx.lineTo(x1, y1); }
  if (time && !price) { ctx.moveTo(x0, y0); ctx.lineTo(x0, y1); ctx.moveTo(x1, y0); ctx.lineTo(x1, y1); }
  ctx.stroke();

  const mx = crisp((x0 + x1) / 2, lw, dpr), my = crisp((y0 + y1) / 2, lw, dpr);
  const arrow = (f, t) => {
    if (Math.hypot(t.x - f.x, t.y - f.y) < 4) return;
    stroke(ctx, s, []);
    ctx.beginPath(); ctx.moveTo(f.x, f.y); ctx.lineTo(t.x, t.y); ctx.stroke();
    if (Math.hypot(t.x - f.x, t.y - f.y) > 14) arrowHead(ctx, f, t, s, 8);
  };
  if (price) arrow({ x: mx, y: a.y }, { x: mx, y: b.y });
  if (time) arrow({ x: a.x, y: my }, { x: b.x, y: my });

  const lines = [];
  if (price) lines.push(changeText(env, from, to));
  if (time) lines.push(spanText(env, a, b));
  const below = price ? b.y >= a.y : true;
  badge(ctx, (x0 + x1) / 2, below ? y1 : y0, lines, color, env, below);
}

// levelText names a level on its line, as TradingView's Fibonacci labels: the
// level's colour, no box, edged in the chart's background so a wick behind it
// does not cut the letters.
function levelText(ctx, x, y, text, color, env, size = 11) {
  ctx.font = fontOf(env, size);
  ctx.textBaseline = "bottom";
  ctx.textAlign = "left";
  ctx.setLineDash([]);
  ctx.lineJoin = "round";
  ctx.lineWidth = 3;
  ctx.strokeStyle = withAlpha(env.bg || env.chipBg, 0.85);
  ctx.strokeText(text, x, y - 2);
  ctx.fillStyle = color;
  ctx.fillText(text, x, y - 2);
}

// tag marks what a drawing *is*, as opposed to what it measures. Kept small and
// quiet, and pushed to the edge of the shape: the name of a zone is worth much
// less than the candles a full-size chip would hide behind it.
function tag(ctx, x, y, text, style, env, align = "left") {
  if (!text) return;
  const size = 10;
  ctx.font = fontOf(env, size, "500 ");
  ctx.textBaseline = "middle";
  const spaced = "letterSpacing" in ctx;
  if (spaced) ctx.letterSpacing = "0.06em";
  const w = ctx.measureText(text).width;
  let tx = align === "right" ? x - w : x;
  tx = Math.max(2, Math.min(tx, env.w - w - 2));
  const ty = Math.max(size, Math.min(y, env.h - size));
  // Just enough backdrop to survive a wick crossing behind it, no more.
  ctx.fillStyle = withAlpha(env.chipBg, 0.7);
  ctx.fillRect(tx - 2, ty - size / 2 - 2, w + 4, size + 4);
  ctx.fillStyle = withAlpha(style.color, 0.9);
  ctx.textAlign = "left";
  ctx.fillText(text, tx, ty);
  if (spaced) ctx.letterSpacing = "0px"; // never leak into the next drawing
}

// zone paints a supply/demand style area. Only the stretch that was actually
// drawn is filled; past it the two price boundaries carry on as bare lines.
//
// That split is the whole point. The zone has to run forward — the level stays
// live until price comes back to it — but a fill that runs with it is paint
// laid over candles, and fading that fill out only turns it into a smudge.
// Two crisp lines say exactly the same thing at full contrast and hide nothing.
//
// Verticals are left off: the fill's own edges already mark where the zone
// starts and stops, and a closed rectangle reads as a button.
function zone(ctx, a, b, style, env, { dash, filledAt } = {}) {
  const x0 = Math.min(a.x, b.x), x1 = Math.max(a.x, b.x);
  const y0 = Math.min(a.y, b.y), y1 = Math.max(a.y, b.y);
  const h = Math.max(1, y1 - y0);
  const w = Math.max(1, x1 - x0);

  // A filled zone already did its job — price came back and traded through it.
  // It stays on the chart as a record, but recedes so an eye scanning for what
  // is still live lands on the unfilled ones first.
  const filled = filledAt != null;
  const alpha = filled ? 0.45 : 1;

  ctx.fillStyle = withAlpha(style.color, (style.fill ?? 0.1) * alpha);
  ctx.fillRect(x0, y0, w, h);

  const width = Math.min(style.width || 1.5, 1.25);
  ctx.save();
  ctx.strokeStyle = withAlpha(style.color, alpha);
  ctx.lineWidth = width;
  ctx.setLineDash(dash || []);
  ctx.beginPath();
  ctx.moveTo(x0, y0); ctx.lineTo(x1, y0);
  ctx.moveTo(x0, y1); ctx.lineTo(x1, y1);
  ctx.stroke();

  // The projection: dashed so it reads as "still open" rather than as part of
  // the drawing, but at nearly full strength so it stays legible. A filled zone
  // stops projecting at the bar that closed it — past that point the level has
  // nothing left to say, and running it on to the chart's edge would claim it
  // is still live when it is not.
  const right = filled ? Math.min(filledAt, env.w) : env.w;
  if (x1 < right) {
    ctx.strokeStyle = withAlpha(style.color, 0.8 * alpha);
    ctx.lineWidth = Math.min(width, 1);
    ctx.setLineDash([4, 4]);
    ctx.beginPath();
    ctx.moveTo(x1, y0); ctx.lineTo(right, y0);
    ctx.moveTo(x1, y1); ctx.lineTo(right, y1);
    ctx.stroke();
  }
  ctx.restore();
  ctx.setLineDash([]);
}

// zoneTagY keeps the name out of the way: inside the top edge when the band is
// tall enough to hold it, just above it when the gap is a thin one.
const zoneTagY = (y0, y1) => (y1 - y0 >= 20 ? y0 + 8 : y0 - 7);

// levelChip is the name and price of a reference level, set against the right
// edge where a price axis would put it.
//
// It rides the viewport rather than the drawing. A ray's origin scrolls out of
// view the moment you pan, and a name you have to scroll back to find is a name
// that is not doing its job; the price axis is where an eye already goes to
// read a level, so that is where it is written.
//
// On the axis, outside the plot the drawing itself is kept to: the layer
// collects the chips (env.chips) and paints them after every drawing.
function levelChip(ctx, y, text, style, env, faded) {
  if (env.chips) {
    env.chips.push(() => levelChip(ctx, y, text, style, { ...env, chips: null, w: env.fullW ?? env.w }, faded));
    return;
  }
  const size = 10;
  ctx.font = fontOf(env, size, "500 ");
  ctx.textBaseline = "middle";
  const w = ctx.measureText(text).width;
  const padX = 5, h = size + 7;
  const x = env.w - w - padX * 2 - 3;
  const ty = Math.max(h / 2 + 1, Math.min(y, env.h - h / 2 - 1));

  ctx.fillStyle = withAlpha(env.chipBg, faded ? 0.6 : 0.86);
  roundRect(ctx, x, ty - h / 2, w + padX * 2, h, 2);
  ctx.fill();
  ctx.fillStyle = withAlpha(style.color, faded ? 0.55 : 0.95);
  ctx.textAlign = "left";
  ctx.fillText(text, x + padX, ty);
}

function roundRect(ctx, x, y, w, h, r) {
  ctx.beginPath();
  if (ctx.roundRect) {
    ctx.roundRect(x, y, w, h, r);
    return;
  }
  ctx.moveTo(x + r, y);
  ctx.arcTo(x + w, y, x + w, y + h, r);
  ctx.arcTo(x + w, y + h, x, y + h, r);
  ctx.arcTo(x, y + h, x, y, r);
  ctx.arcTo(x, y, x + w, y, r);
  ctx.closePath();
}

function withAlpha(hex, a) {
  const c = hex.replace("#", "");
  const n = c.length === 3 ? c.split("").map((x) => x + x).join("") : c;
  const r = parseInt(n.slice(0, 2), 16), g = parseInt(n.slice(2, 4), 16), b = parseInt(n.slice(4, 6), 16);
  return `rgba(${r},${g},${b},${a})`;
}

function arrowHead(ctx, from, to, style, size = 6 + 2.5 * lineWidth(style)) {
  const ang = Math.atan2(to.y - from.y, to.x - from.x);
  ctx.fillStyle = style.color;
  ctx.beginPath();
  ctx.moveTo(to.x, to.y);
  ctx.lineTo(to.x - size * Math.cos(ang - 0.4), to.y - size * Math.sin(ang - 0.4));
  ctx.lineTo(to.x - size * Math.cos(ang + 0.4), to.y - size * Math.sin(ang + 0.4));
  ctx.closePath();
  ctx.fill();
}

/* ── level ladders (Fibonacci and friends) ──────────────────────────── */

// The 0.705 and 0.79 rungs are here because the ICT "optimal trade entry" band
// is read off them; a plain Fibonacci set stops at 0.786.
const FIB_RETRACE = [0, 0.236, 0.382, 0.5, 0.618, 0.705, 0.79, 1];
const FIB_EXTEND = [0, 0.382, 0.618, 1, 1.272, 1.618, 2.618, 4.236];
const GANN_RATIOS = [1 / 8, 2 / 8, 3 / 8, 4 / 8, 5 / 8, 6 / 8, 7 / 8, 1];

// rungLabel labels a ladder's rung only when the rung is on screen. label()
// keeps a chip inside the chart, which is right for a shape's own name but
// wrong here: every rung above or below the view would be pushed to the same
// edge and pile up there, over the legend, naming lines nobody can see.
function rungLabel(ctx, x, y, text, style, env) {
  if (!(y >= 0 && y <= env.h)) return;
  levelText(ctx, x, y, text, style.color, env, style.fontSize || 11);
}

// TradingView's Fibonacci colours, level by level. A drawing left at the
// default colour takes them; one given a colour of its own is drawn in it.
const FIB_COLORS = {
  0: "#787b86", 0.236: "#f23645", 0.382: "#ff9800", 0.5: "#4caf50", 0.618: "#089981",
  0.705: "#00bcd4", 0.786: "#00bcd4", 0.79: "#00bcd4", 1: "#787b86",
  1.272: "#2962ff", 1.618: "#2962ff", 2.618: "#f23645", 3.618: "#9c27b0", 4.236: "#e91e63",
};
const levelColor = (style, r) => (style.color === DEFAULT_STYLE.color && FIB_COLORS[r]) || style.color;

// ratioText writes a level as TradingView does: 0.618, 1, 1.272.
const ratioText = (r) => String(+r.toFixed(3));

// priceLadder paints horizontal rungs between two anchors, each labelled
// with its ratio and the price it lands on, the band between two rungs
// washed in the upper one's colour.
function priceLadder(ctx, a, b, style, env, ratios, { extendRight = true } = {}) {
  const x0 = Math.min(a.x, b.x), x1 = Math.max(a.x, b.x);
  const right = extendRight ? env.w : x1;
  const yAt = (r) => a.y + (b.y - a.y) * r;
  const wash = style.color === DEFAULT_STYLE.color ? 0.1 : (style.fill ?? 0.06);
  for (let i = 1; i < ratios.length; i++) {
    const ya = yAt(ratios[i - 1]), yb = yAt(ratios[i]);
    ctx.fillStyle = withAlpha(levelColor(style, ratios[i]), wash);
    ctx.fillRect(x0, Math.min(ya, yb), right - x0, Math.abs(yb - ya));
  }
  for (const r of ratios) {
    const s = { ...style, color: levelColor(style, r) };
    stroke(ctx, s, r === 0 || r === 1 ? [] : style.dash);
    const y = crisp(yAt(r), ctx.lineWidth, env.dpr);
    ctx.beginPath();
    ctx.moveTo(x0, y);
    ctx.lineTo(right, y);
    ctx.stroke();
  }
  ctx.setLineDash([]);
  for (const r of ratios) {
    const y = yAt(r);
    rungLabel(ctx, x0 + 4, y, `${ratioText(r)} (${env.fmt(env.priceAt(y))})`, { ...style, color: levelColor(style, r) }, env);
  }
}

/* ── tool definitions ───────────────────────────────────────────────── */

// icon paths are drawn on a 24-unit grid.
const I = {
  trend: "M4 19L20 6",
  ray: "M4 19l10-8M20 6l-3 1m3-1l-1 3",
  ext: "M2 20L22 5",
  hline: "M3 12h18",
  hray: "M4 12h16m-3-2l3 2-3 2",
  vline: "M12 3v18",
  cross: "M3 12h18M12 3v18",
  arrow: "M5 19L18 7m0 0h-5m5 0v5",
  info: "M4 18L20 7M6 6h4M6 6v4",
  channel: "M3 17L17 5M7 21L21 9",
  regression: "M3 20l6-4 5 3 7-9M3 13l18-6",
  pitchfork: "M4 4l8 8m0 0l8-8M12 12v9",
  fib: "M3 6h18M3 10h18M3 14h18M3 18h18",
  fibfan: "M4 20L20 4M4 20h17M4 20l14 10M4 20L16 3",
  fibarc: "M4 20a16 16 0 0116-16M4 20a11 11 0 0111-11M4 20a6 6 0 016-6",
  fibtime: "M4 4v16M9 4v16M17 4v16",
  gann: "M3 21L21 3M3 21h18V3M3 12h9v9",
  rect: "M4 6h16v12H4z",
  ellipse: "M12 6c4.4 0 8 2.7 8 6s-3.6 6-8 6-8-2.7-8-6 3.6-6 8-6z",
  triangle: "M12 5l8 14H4z",
  polyline: "M3 18l5-7 4 4 4-8 5 5",
  brush: "M4 20c3-1 4-3 6-6s5-6 8-9c1 3-1 6-4 9s-6 5-10 6z",
  long: "M4 16h16M4 16V9m0 7v5m16-12v12M8 9h8",
  short: "M4 8h16M4 8v7m0-7V3m16 12V3M8 15h8",
  ruler: "M3 15L15 3l6 6L9 21z M7 11l2 2M10 8l2 2M13 5l2 2",
  range: "M4 12h16m-4-4l4 4-4 4M8 8L4 12l4 4",
  elliott: "M3 19l4-6 3 4 4-10 3 6 4-3",
  cycle: "M4 12a4 4 0 018 0 4 4 0 008 0M4 20v-4M20 20v-4",
  fvg: "M4 8h16v3H4zM4 14h16v3H4z",
  ob: "M5 9h14v7H5z M5 9V6h14v3",
  liquidity: "M3 9h18M3 15h18M6 9v6M18 9v6",
  text: "M5 6h14M12 6v13",
  note: "M5 4h14v12l-4 4H5z M15 20v-4h4",
  flag: "M6 3v18M6 4h12l-3 4 3 4H6",
  label: "M4 8h12l4 4-4 4H4z",
};

// tool(key, def) keeps the table readable.
function t(name, group, points, icon, draw, extra = {}) {
  return { name, group, points, icon, draw, ...extra };
}

export const TOOLS = {
  /* ── lines ── */
  trend: t("Trend çizgisi", "Çizgiler", 2, I.trend, (c, p, s) => segment(c, p[0], p[1], s), { shortcut: "T" }),
  ray: t("Işın", "Çizgiler", 2, I.ray, (c, p, s) => segment(c, p[0], p[1], s, { right: true })),
  extended: t("Sonsuz çizgi", "Çizgiler", 2, I.ext, (c, p, s) => segment(c, p[0], p[1], s, { left: true, right: true })),
  // The price is on the axis, off the line: the level itself stays unbroken
  // and the candles under it visible.
  horizontal: t("Yatay çizgi", "Çizgiler", 1, I.hline, (c, p, s, e) => {
    hline(c, p[0].y, s, e);
    axisTag(c, p[0].y, s, e);
  }, { shortcut: "H" }),
  horizontalRay: t("Yatay ışın", "Çizgiler", 1, I.hray, (c, p, s, e) => {
    stroke(c, s);
    c.beginPath(); c.moveTo(p[0].x, p[0].y); c.lineTo(e.w, p[0].y); c.stroke();
    axisTag(c, p[0].y, s, e);
  }),
  vertical: t("Dikey çizgi", "Çizgiler", 1, I.vline, (c, p, s, e) => vline(c, p[0].x, s, e), { shortcut: "V" }),
  crossLine: t("Artı çizgi", "Çizgiler", 1, I.cross, (c, p, s, e) => { hline(c, p[0].y, s, e); vline(c, p[0].x, s, e); }),
  arrow: t("Ok", "Çizgiler", 2, I.arrow, (c, p, s) => { segment(c, p[0], p[1], s); arrowHead(c, p[0], p[1], s); }),
  infoLine: t("Bilgi çizgisi", "Çizgiler", 2, I.info, (c, p, s, e) => {
    segment(c, p[0], p[1], s);
    // TradingView's readout: the move, the time it took, the slope's angle —
    // under the line's far end, out of the way of the line itself.
    const deg = Math.round(Math.atan2(p[0].y - p[1].y, p[1].x - p[0].x) * 180 / Math.PI);
    const lines = [changeText(e, e.priceAt(p[0].y), e.priceAt(p[1].y)), spanText(e, p[0], p[1]), `${deg}°`];
    badge(c, p[1].x, p[1].y + 4, lines, s.color, e, true);
  }),

  /* ── channels ── */
  parallelChannel: t("Paralel kanal", "Kanallar", 3, I.channel, (c, p, s) => {
    const off = { x: p[2].x - p[1].x, y: p[2].y - p[1].y };
    const a2 = { x: p[0].x + off.x, y: p[0].y + off.y };
    const b2 = { x: p[1].x + off.x, y: p[1].y + off.y };
    poly(c, [p[0], p[1], b2, a2], s, { close: true, fill: s.fill ?? 0.08 });
    segment(c, p[0], p[1], s);
    segment(c, a2, b2, s);
  }),
  flatChannel: t("Düz kanal", "Kanallar", 3, I.channel, (c, p, s) => {
    const top = Math.min(p[0].y, p[2].y), bot = Math.max(p[0].y, p[2].y);
    box(c, { x: p[0].x, y: top }, { x: p[1].x, y: bot }, s);
  }),
  disjointChannel: t("Ayrık kanal", "Kanallar", 4, I.channel, (c, p, s) => {
    poly(c, [p[0], p[1], p[3], p[2]], s, { close: true, fill: s.fill ?? 0.08 });
  }),
  regression: t("Regresyon kanalı", "Kanallar", 2, I.regression, (c, p, s, e) => {
    const fit = e.regression(p[0].x, p[1].x);
    if (!fit) return segment(c, p[0], p[1], s);
    const { a, b, dev } = fit;
    const x0 = Math.min(p[0].x, p[1].x), x1 = Math.max(p[0].x, p[1].x);
    const line = (k) => [{ x: x0, y: a + b * x0 + k * dev }, { x: x1, y: a + b * x1 + k * dev }];
    const [u0, u1] = line(-2), [l0, l1] = line(2);
    poly(c, [u0, u1, l1, l0], s, { close: true, fill: s.fill ?? 0.07 });
    const [m0, m1] = line(0);
    segment(c, m0, m1, s);
  }),

  /* ── pitchfork ── */
  pitchfork: t("Andrews çatalı", "Çatal", 3, I.pitchfork, (c, p, s) => pitchfork(c, p, s, "standard")),
  schiff: t("Schiff çatalı", "Çatal", 3, I.pitchfork, (c, p, s) => pitchfork(c, p, s, "schiff")),
  modifiedSchiff: t("Değiştirilmiş Schiff", "Çatal", 3, I.pitchfork, (c, p, s) => pitchfork(c, p, s, "modified")),
  insidePitchfork: t("İç çatal", "Çatal", 3, I.pitchfork, (c, p, s) => pitchfork(c, p, s, "inside")),

  /* ── fibonacci ── */
  fibRetracement: t("Fib düzeltme", "Fibonacci", 2, I.fib, (c, p, s, e) =>
    priceLadder(c, p[0], p[1], s, e, FIB_RETRACE), { shortcut: "F", style: { width: 1 } }),
  fibExtension: t("Fib uzantı", "Fibonacci", 3, I.fib, (c, p, s, e) => {
    const span = p[1].y - p[0].y;
    for (const r of FIB_EXTEND) {
      const y = p[2].y + span * r;
      const sr = { ...s, color: levelColor(s, r) };
      stroke(c, sr, r === 0 ? [] : s.dash);
      c.beginPath(); c.moveTo(Math.min(p[0].x, p[2].x), y); c.lineTo(e.w, y); c.stroke();
      rungLabel(c, p[2].x + 4, y, `${ratioText(r)} (${e.fmt(e.priceAt(y))})`, sr, e);
    }
    c.setLineDash([]);
    segment(c, p[0], p[1], { ...s, width: 1 }, { dash: [2, 3] });
    segment(c, p[1], p[2], { ...s, width: 1 }, { dash: [2, 3] });
  }, { style: { width: 1 } }),
  fibProjection: t("Fib izdüşüm", "Fibonacci", 3, I.fib, (c, p, s, e) => {
    const span = p[1].y - p[0].y;
    for (const r of [0.618, 1, 1.618, 2.618]) {
      const y = p[2].y + span * r;
      const sr = { ...s, color: levelColor(s, r) };
      stroke(c, sr, s.dash);
      c.beginPath(); c.moveTo(p[2].x, y); c.lineTo(e.w, y); c.stroke();
      rungLabel(c, p[2].x + 4, y, `${ratioText(r)} (${e.fmt(e.priceAt(y))})`, sr, e);
    }
    c.setLineDash([]);
  }, { style: { width: 1 } }),
  fibFan: t("Fib yelpaze", "Fibonacci", 2, I.fibfan, (c, p, s, e) => {
    for (const r of [0.236, 0.382, 0.5, 0.618, 0.786]) {
      const y = p[0].y + (p[1].y - p[0].y) * r;
      segment(c, p[0], { x: p[1].x, y }, s, { right: true, dash: s.dash });
    }
    segment(c, p[0], p[1], s);
  }),
  fibArc: t("Fib yay", "Fibonacci", 2, I.fibarc, (c, p, s) => {
    const r0 = Math.hypot(p[1].x - p[0].x, p[1].y - p[0].y);
    for (const r of [0.382, 0.5, 0.618, 1]) {
      stroke(c, s, r === 1 ? [] : s.dash);
      c.beginPath();
      c.arc(p[0].x, p[0].y, r0 * r, 0, Math.PI * 2);
      c.stroke();
    }
    c.setLineDash([]);
  }),
  fibTimezone: t("Fib zaman dilimi", "Fibonacci", 2, I.fibtime, (c, p, s, e) => {
    const unit = p[1].x - p[0].x;
    if (!unit) return;
    let a = 1, b = 1;
    for (let i = 0; i < 12; i++) {
      const x = p[0].x + unit * a;
      if (x > e.w + 40) break;
      vline(c, x, s, e, s.dash);
      label(c, x + 2, 12, String(a), s, e);
      [a, b] = [a + b, a];
    }
  }),
  fibChannel: t("Fib kanal", "Fibonacci", 3, I.fib, (c, p, s) => {
    const off = { x: p[2].x - p[1].x, y: p[2].y - p[1].y };
    for (const r of FIB_RETRACE) {
      const a = { x: p[0].x + off.x * r, y: p[0].y + off.y * r };
      const b = { x: p[1].x + off.x * r, y: p[1].y + off.y * r };
      segment(c, a, b, s, { right: true, dash: r === 0 || r === 1 ? [] : s.dash });
    }
  }),
  fibSpeedResistance: t("Fib hız direnci", "Fibonacci", 2, I.fibfan, (c, p, s) => {
    for (const r of [1 / 3, 0.5, 2 / 3]) {
      const y = p[0].y + (p[1].y - p[0].y) * r;
      segment(c, p[0], { x: p[1].x, y }, s, { right: true, dash: s.dash });
      const x = p[0].x + (p[1].x - p[0].x) * r;
      segment(c, p[0], { x, y: p[1].y }, s, { right: true, dash: s.dash });
    }
    box(c, p[0], p[1], { ...s, fill: 0.04 });
  }),
  fibCircle: t("Fib çember", "Fibonacci", 2, I.fibarc, (c, p, s) => {
    const r0 = Math.hypot(p[1].x - p[0].x, p[1].y - p[0].y);
    for (const r of [0.236, 0.382, 0.618, 1, 1.618]) {
      stroke(c, s, s.dash);
      c.beginPath(); c.arc(p[0].x, p[0].y, r0 * r, 0, Math.PI * 2); c.stroke();
    }
    c.setLineDash([]);
  }),

  /* ── gann ── */
  gannBox: t("Gann kutusu", "Gann", 2, I.gann, (c, p, s, e) => {
    box(c, p[0], p[1], { ...s, fill: 0.04 });
    for (const r of GANN_RATIOS) {
      const y = p[0].y + (p[1].y - p[0].y) * r;
      const x = p[0].x + (p[1].x - p[0].x) * r;
      stroke(c, s, s.dash);
      c.beginPath(); c.moveTo(Math.min(p[0].x, p[1].x), y); c.lineTo(Math.max(p[0].x, p[1].x), y); c.stroke();
      c.beginPath(); c.moveTo(x, Math.min(p[0].y, p[1].y)); c.lineTo(x, Math.max(p[0].y, p[1].y)); c.stroke();
    }
    c.setLineDash([]);
  }),
  gannFan: t("Gann yelpazesi", "Gann", 2, I.gann, (c, p, s) => {
    const dx = p[1].x - p[0].x, dy = p[1].y - p[0].y;
    for (const [a, b] of [[1, 8], [1, 4], [1, 3], [1, 2], [1, 1], [2, 1], [3, 1], [4, 1], [8, 1]]) {
      const end = { x: p[0].x + dx * (a / Math.max(a, b)), y: p[0].y + dy * (b / Math.max(a, b)) };
      segment(c, p[0], end, s, { right: true, dash: a === b ? [] : s.dash });
    }
  }),
  gannSquare: t("Gann karesi", "Gann", 2, I.gann, (c, p, s) => {
    const side = Math.min(Math.abs(p[1].x - p[0].x), Math.abs(p[1].y - p[0].y));
    const sx = Math.sign(p[1].x - p[0].x) || 1, sy = Math.sign(p[1].y - p[0].y) || 1;
    const b = { x: p[0].x + side * sx, y: p[0].y + side * sy };
    box(c, p[0], b, { ...s, fill: 0.04 });
    segment(c, p[0], b, s);
    segment(c, { x: p[0].x, y: b.y }, { x: b.x, y: p[0].y }, s);
  }),

  /* ── shapes ── */
  rectangle: t("Dikdörtgen", "Şekiller", 2, I.rect, (c, p, s) => box(c, p[0], p[1], s), { shortcut: "R" }),
  ellipse: t("Elips", "Şekiller", 2, I.ellipse, (c, p, s) => {
    const cx = (p[0].x + p[1].x) / 2, cy = (p[0].y + p[1].y) / 2;
    c.beginPath();
    c.ellipse(cx, cy, Math.abs(p[1].x - p[0].x) / 2, Math.abs(p[1].y - p[0].y) / 2, 0, 0, Math.PI * 2);
    c.fillStyle = withAlpha(s.color, s.fill ?? 0.1); c.fill();
    stroke(c, s); c.stroke();
  }),
  triangle: t("Üçgen", "Şekiller", 3, I.triangle, (c, p, s) => poly(c, p, s, { close: true, fill: s.fill ?? 0.1 })),
  polyline: t("Çoklu çizgi", "Şekiller", -1, I.polyline, (c, p, s) => poly(c, p, s)),
  path: t("Kapalı alan", "Şekiller", -1, I.polyline, (c, p, s) => poly(c, p, s, { close: true, fill: s.fill ?? 0.1 })),
  curve: t("Eğri", "Şekiller", 3, I.polyline, (c, p, s) => {
    stroke(c, s);
    c.beginPath();
    c.moveTo(p[0].x, p[0].y);
    c.quadraticCurveTo(p[1].x, p[1].y, p[2].x, p[2].y);
    c.stroke();
  }),

  /* ── position & risk ── */
  longPosition: t("Long pozisyon", "Pozisyon", 3, I.long, (c, p, s, e) => position(c, p, s, e, 1)),
  shortPosition: t("Short pozisyon", "Pozisyon", 3, I.short, (c, p, s, e) => position(c, p, s, e, -1)),

  /* ── measurement ── */
  measure: t("Ölçüm", "Ölçüm", 2, I.ruler, (c, p, s, e) => rangeTool(c, p, s, e), { shortcut: "M" }),
  priceRange: t("Fiyat aralığı", "Ölçüm", 2, I.range, (c, p, s, e) => rangeTool(c, p, s, e, { time: false })),
  dateRange: t("Tarih aralığı", "Ölçüm", 2, I.range, (c, p, s, e) => rangeTool(c, p, s, e, { price: false })),
  dataRange: t("Tarih + fiyat", "Ölçüm", 2, I.range, (c, p, s, e) => rangeTool(c, p, s, e)),

  /* ── elliott & cycles ── */
  elliottImpulse: t("Elliott itki (1-5)", "Dalga", 6, I.elliott, (c, p, s, e) =>
    waveLabels(c, p, s, e, ["0", "1", "2", "3", "4", "5"])),
  elliottCorrection: t("Elliott düzeltme (ABC)", "Dalga", 4, I.elliott, (c, p, s, e) =>
    waveLabels(c, p, s, e, ["0", "A", "B", "C"])),
  elliottTriangle: t("Elliott üçgen (ABCDE)", "Dalga", 6, I.elliott, (c, p, s, e) =>
    waveLabels(c, p, s, e, ["0", "A", "B", "C", "D", "E"])),
  cycleLines: t("Döngü çizgileri", "Dalga", 2, I.cycle, (c, p, s, e) => {
    const unit = p[1].x - p[0].x;
    if (!unit) return;
    for (let i = 0; i < 40; i++) {
      const x = p[0].x + unit * i;
      if (x > e.w) break;
      if (x >= 0) vline(c, x, s, e, i ? s.dash : []);
    }
  }),
  timeCycles: t("Zaman döngüsü", "Dalga", 2, I.cycle, (c, p, s, e) => {
    const unit = Math.abs(p[1].x - p[0].x);
    if (!unit) return;
    stroke(c, s, s.dash);
    for (let i = 0; i < 30; i++) {
      const cx = p[0].x + unit * i;
      if (cx - unit / 2 > e.w) break;
      c.beginPath();
      c.arc(cx + unit / 2, e.h, unit / 2, Math.PI, 0);
      c.stroke();
    }
    c.setLineDash([]);
  }),

  /* ── ICT / smart money ── */
  fvg: t("FVG (adil değer boşluğu)", "ICT / SMC", 2, I.fvg, (c, p, s, e) => {
    zone(c, p[0], p[1], { ...s, fill: s.fill ?? 0.1 }, e, { filledAt: e.zoneFilledAt });
    const y0 = Math.min(p[0].y, p[1].y), y1 = Math.max(p[0].y, p[1].y);
    tag(c, Math.min(p[0].x, p[1].x) + 4, zoneTagY(y0, y1), e.zoneFilledAt != null ? "FVG · dolu" : "FVG", s, e);
  }, { fillable: true }),
  orderBlock: t("Order block", "ICT / SMC", 2, I.ob, (c, p, s, e) => {
    zone(c, p[0], p[1], { ...s, fill: s.fill ?? 0.11 }, e, { filledAt: e.zoneFilledAt });
    const y0 = Math.min(p[0].y, p[1].y), y1 = Math.max(p[0].y, p[1].y);
    tag(c, Math.min(p[0].x, p[1].x) + 4, zoneTagY(y0, y1), e.zoneFilledAt != null ? "OB · dolu" : "OB", s, e);
  }, { fillable: true }),
  breaker: t("Breaker block", "ICT / SMC", 2, I.ob, (c, p, s, e) => {
    zone(c, p[0], p[1], { ...s, fill: s.fill ?? 0.09 }, e, { dash: [5, 3], filledAt: e.zoneFilledAt });
    const y0 = Math.min(p[0].y, p[1].y), y1 = Math.max(p[0].y, p[1].y);
    tag(c, Math.min(p[0].x, p[1].x) + 4, zoneTagY(y0, y1), e.zoneFilledAt != null ? "BRK · dolu" : "BRK", s, e);
  }, { fillable: true }),
  // levelLine is what the detector draws. It is deliberately quieter than the
  // tools a person reaches for: these lines are not analysis, they are the
  // furniture analysis is done against, and a chart where the furniture shouts
  // louder than the candles is a worse chart. Hairline weight, held well under
  // full strength, with the name set against the price axis instead of laid
  // over the bars.
  levelLine: t("Seviye", "ICT / SMC", 1, I.hray, (c, p, s, e) => {
    const faded = !!s.faded;
    const y = p[0].y;
    const x0 = Math.max(0, Math.min(p[0].x, e.w));

    c.save();
    c.strokeStyle = withAlpha(s.color, faded ? 0.3 : 0.55);
    c.lineWidth = 1;
    c.setLineDash(s.dash && s.dash.length ? s.dash : []);
    c.beginPath();
    c.moveTo(x0, y);
    c.lineTo(e.w, y);
    c.stroke();

    // A short lead-in to the left of where the level was set, so the line reads
    // as beginning somewhere rather than being clipped by the viewport edge.
    if (x0 > 0) {
      c.strokeStyle = withAlpha(s.color, faded ? 0.12 : 0.2);
      c.setLineDash([1, 3]);
      c.beginPath();
      c.moveTo(Math.max(0, x0 - 46), y);
      c.lineTo(x0, y);
      c.stroke();
    }
    c.restore();
    c.setLineDash([]);

    const name = s.text || "";
    levelChip(c, y, name ? `${name}  ${e.fmt(e.priceAt(y))}` : e.fmt(e.priceAt(y)), s, e, faded);
  }, { generated: true }),

  liquidity: t("Likidite (BSL/SSL)", "ICT / SMC", 1, I.liquidity, (c, p, s, e) => {
    stroke(c, { ...s, width: Math.min(s.width || 1.5, 1.25) }, [5, 4]);
    c.beginPath(); c.moveTo(p[0].x, p[0].y); c.lineTo(e.w, p[0].y); c.stroke();
    c.setLineDash([]);
    tag(c, e.w - 3, p[0].y - 8, `≡ ${e.fmt(e.priceAt(p[0].y))}`, s, e, "right");
  }),
  equalLevels: t("Eşit tepe/dip", "ICT / SMC", 2, I.liquidity, (c, p, s, e) => {
    const y = (p[0].y + p[1].y) / 2;
    stroke(c, { ...s, width: Math.min(s.width || 1.5, 1.25) }, [2, 3]);
    c.beginPath(); c.moveTo(p[0].x, y); c.lineTo(e.w, y); c.stroke();
    c.setLineDash([]);
    for (const q of p) {
      c.fillStyle = withAlpha(s.color, 0.9);
      c.beginPath(); c.arc(q.x, q.y, 2.5, 0, Math.PI * 2); c.fill();
    }
    tag(c, e.w - 3, y - 8, "EQ", s, e, "right");
  }),
  marketStructure: t("Yapı kırılımı (BOS/CHoCH)", "ICT / SMC", 2, I.trend, (c, p, s, e) => {
    segment(c, { x: p[0].x, y: p[0].y }, { x: p[1].x, y: p[0].y }, s, { dash: [5, 3] });
    arrowHead(c, { x: p[0].x, y: p[0].y }, { x: p[1].x, y: p[0].y }, s, 6);
    // Above the level rather than across it: the break line is the statement,
    // the letters only name it.
    tag(c, p[1].x + 5, p[0].y - 8, p[1].y < p[0].y ? "BOS ↑" : "BOS ↓", s, e);
  }),

  /* ── annotations ── */
  text: t("Metin", "Not", 1, I.text, (c, p, s, e) => {
    label(c, p[0].x, p[0].y, s.text || "metin", { ...s, fontSize: s.fontSize || 13 }, e);
  }, { prompt: "Metin" }),
  callout: t("Balon not", "Not", 2, I.note, (c, p, s, e) => {
    segment(c, p[1], p[0], { ...s, width: 1 });
    arrowHead(c, p[1], p[0], s, 7);
    label(c, p[1].x, p[1].y, s.text || "not", { ...s, fontSize: s.fontSize || 12 }, e);
  }, { prompt: "Not" }),
  priceLabel: t("Fiyat etiketi", "Not", 1, I.label, (c, p, s, e) => {
    c.fillStyle = s.color;
    c.beginPath(); c.arc(p[0].x, p[0].y, 3.5, 0, Math.PI * 2); c.fill();
    label(c, p[0].x + 6, p[0].y, s.text ? `${s.text} ${e.fmt(e.priceAt(p[0].y))}` : e.fmt(e.priceAt(p[0].y)), s, e);
  }),
  flag: t("Bayrak", "Not", 1, I.flag, (c, p, s, e) => {
    stroke(c, s);
    c.beginPath(); c.moveTo(p[0].x, p[0].y); c.lineTo(p[0].x, p[0].y - 22); c.stroke();
    c.fillStyle = withAlpha(s.color, 0.85);
    c.beginPath();
    c.moveTo(p[0].x, p[0].y - 22); c.lineTo(p[0].x + 20, p[0].y - 17); c.lineTo(p[0].x, p[0].y - 12);
    c.closePath(); c.fill();
    if (s.text) label(c, p[0].x + 23, p[0].y - 17, s.text, s, e);
  }, { prompt: "Etiket" }),
  brush: t("Fırça", "Not", -1, I.brush, (c, p, s) => {
    stroke(c, s);
    c.lineJoin = "round"; c.lineCap = "round";
    c.beginPath();
    c.moveTo(p[0].x, p[0].y);
    for (let i = 1; i < p.length; i++) c.lineTo(p[i].x, p[i].y);
    c.stroke();
  }, { freehand: true }),
  highlighter: t("Fosforlu", "Not", -1, I.brush, (c, p, s) => {
    c.strokeStyle = withAlpha(s.color, 0.35);
    c.lineWidth = (s.width || 1.5) * 8;
    c.lineJoin = "round"; c.lineCap = "round";
    c.beginPath();
    c.moveTo(p[0].x, p[0].y);
    for (let i = 1; i < p.length; i++) c.lineTo(p[i].x, p[i].y);
    c.stroke();
  }, { freehand: true }),
};

/* ── composite renderers ────────────────────────────────────────────── */

function pitchfork(ctx, p, style, mode) {
  const [a, b, c] = p;
  const mid = { x: (b.x + c.x) / 2, y: (b.y + c.y) / 2 };
  let origin = a;
  if (mode === "schiff") origin = { x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 };
  if (mode === "modified") origin = { x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 };
  if (mode === "inside") origin = { x: a.x, y: (a.y + b.y) / 2 };

  const dir = { x: mid.x - origin.x, y: mid.y - origin.y };
  const far = (from) => ({ x: from.x + dir.x * 8, y: from.y + dir.y * 8 });

  poly(ctx, [b, far(b), far(c), c], style, { close: true, fill: style.fill ?? 0.06 });
  segment(ctx, origin, far(origin), style);           // median
  segment(ctx, b, far(b), style, { dash: style.dash });
  segment(ctx, c, far(c), style, { dash: style.dash });
  segment(ctx, b, c, { ...style, width: 1 }, { dash: [2, 3] });
}

// position paints the entry / stop / target box a trader sizes a trade with,
// and reports the reward-to-risk the levels actually imply.
function position(ctx, p, style, env, dir) {
  const entry = p[0], stop = p[1], target = p[2];
  const x0 = entry.x, x1 = Math.max(stop.x, target.x, entry.x + 60);
  const pe = env.priceAt(entry.y), ps = env.priceAt(stop.y), pt = env.priceAt(target.y);

  const green = env.up, red = env.down;
  ctx.fillStyle = withAlpha(green, 0.14);
  ctx.fillRect(x0, Math.min(entry.y, target.y), x1 - x0, Math.abs(target.y - entry.y));
  ctx.fillStyle = withAlpha(red, 0.14);
  ctx.fillRect(x0, Math.min(entry.y, stop.y), x1 - x0, Math.abs(stop.y - entry.y));

  for (const [y, col] of [[entry.y, style.color], [stop.y, red], [target.y, green]]) {
    ctx.strokeStyle = col;
    ctx.lineWidth = 1;
    ctx.beginPath(); ctx.moveTo(x0, y); ctx.lineTo(x1, y); ctx.stroke();
  }

  const risk = Math.abs(pe - ps), reward = Math.abs(pt - pe);
  const rr = risk > 0 ? (reward / risk) : 0;
  label(ctx, x1 - 2, entry.y, `Giriş ${env.fmt(pe)}`, style, env, "right");
  label(ctx, x1 - 2, stop.y, `Stop ${env.fmt(ps)}`, { ...style, color: red }, env, "right");
  label(ctx, x1 - 2, target.y, `Hedef ${env.fmt(pt)}`, { ...style, color: green }, env, "right");
  label(ctx, x0 + 2, (entry.y + target.y) / 2, `R:R ${rr.toFixed(2)}`, style, env);
  void dir;
}

function waveLabels(ctx, p, style, env, names) {
  poly(ctx, p, style);
  p.forEach((q, i) => {
    if (i < names.length) label(ctx, q.x, q.y - 10, names[i], style, env, "center");
  });
}

/* ── grouping for the UI ────────────────────────────────────────────── */

export const TOOL_GROUPS = (() => {
  const groups = new Map();
  for (const [key, def] of Object.entries(TOOLS)) {
    // Some tools exist to render what the server produced, not to be picked up
    // and drawn with. Offering one in the toolbar would promise a gesture that
    // has nowhere to put its result.
    if (def.generated) continue;
    if (!groups.has(def.group)) groups.set(def.group, []);
    // key last: the definition carries its own "shortcut" field, and an earlier
    // version spread it over the identifier, leaving every menu entry pointing
    // at a tool that does not exist.
    groups.get(def.group).push({ ...def, key });
  }
  return [...groups.entries()].map(([name, items]) => ({ name, items }));
})();

export const DEFAULT_STYLE = { color: "#4c8dff", width: 2, dash: [], fill: 0.12, fontSize: 12 };

export const PALETTE = [
  "#4c8dff", "#26a69a", "#ef5350", "#e0a93b", "#c77dff",
  "#4dd0e1", "#a3be8c", "#e2e8f0", "#7d8b9d",
];
