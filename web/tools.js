// The drawing instrument catalogue.
//
// Every tool declares how many points it takes and how to paint itself. Points
// arrive already converted to canvas pixels; the logical {time, price} anchors
// stay with the engine so a drawing survives panning, zooming and reloading.
//
// Renderers share a small set of primitives (line, box, level ladder, label) so
// a new instrument is usually a few lines rather than a new drawing routine.

import { minus, signed } from "./core.js";
import { priceTag } from "./labels.js";

/* ── primitives ─────────────────────────────────────────────────────── */

const EXT = 1e5; // far enough past any viewport to read as "infinite"

// The drawings' look, one for all of them. A drawing is a note on the price, not
// a thing laid over it: what it washes goes under the candles (env.under), its
// lines are thin and in the theme's ink until the trader gives them a colour,
// and what it says stands on the chart's own ground.
//   style.ink   the colour is the theme's own, not one that was picked
const wash = (ctx, env) => env?.under || ctx;

// washOf is how strong a wash is: what the style panel's slider says, less of it
// for ink, which greys the ground sooner than a hue tints it.
const washOf = (style) => (style.fill ?? DEFAULT_STYLE.fill) * (style.ink ? 0.6 : 1.25);

// The style panel's 1–4, in pixels. A line between two points is drawn at LINE.
// One that runs through the whole chart, and the rim of an area, are drawn
// finer: at a trend line's weight they would be the loudest thing on it.
const LINE = [[1, 1], [1.5, 1], [2.5, 1], [3.5, 1]];
const SPAN = [[1, 0.5], [1, 0.75], [1.5, 0.95], [2.5, 1]];
const RIM = [[1, 0.3], [1, 0.5], [1.5, 0.85], [2.5, 1]];
const weigh = (style, scale) => {
  const [px, alpha] = scale[Math.max(1, Math.min(4, Math.round(style.width || 2))) - 1];
  return { ...style, px, alpha };
};

// hair is a line that only says where something ends: one pixel, unbroken.
const hair = (style, more = {}) => ({ ...style, px: 1, alpha: 1, dash: [], ...more });

// lineWidth is a line's width on whole device pixels: one between two smears
// over both and reads as soft.
function lineWidth(style) {
  const dpr = globalThis.devicePixelRatio || 1;
  return Math.max(1, Math.round((style.px || weigh(style, LINE).px) * dpr) / dpr);
}

// crisp puts a horizontal or vertical line on whole device pixels: an odd
// width centred on a pixel, an even one between two. Off the grid, a 1 px
// line is painted as two pixels at half strength.
function crisp(v, width, dpr = 1) {
  const d = Math.max(1, Math.round(width * dpr));
  return (Math.round(v * dpr - (d % 2 ? 0.5 : 0)) + (d % 2 ? 0.5 : 0)) / dpr;
}

// fontOf is the chart's own face — the axis's — at a size.
const fontOf = (env, size, weight = "") => `${weight}${size}px ${env.font || "sans-serif"}`;

// rgb reads a hex colour, #rrggbb or #rgb.
function rgb(hex) {
  const c = hex.replace("#", ""), n = c.length === 3 ? c.split("").map((x) => x + x).join("") : c;
  return [0, 2, 4].map((i) => parseInt(n.slice(i, i + 2), 16));
}

function withAlpha(hex, a) {
  return `rgba(${rgb(hex).join()},${a})`;
}

// over is a colour washed at this strength on a ground, as the solid it comes to.
function over(ground, hex, a) {
  const g = rgb(ground), c = rgb(hex);
  return `rgb(${g.map((v, i) => Math.round(v * (1 - a) + c[i] * a)).join()})`;
}

// inkOn picks white or near-black text for a badge of this colour.
function inkOn(hex) {
  const [r, g, b] = rgb(hex);
  return (0.2126 * r + 0.7152 * g + 0.0722 * b) / 255 > 0.6 ? "#131722" : "#ffffff";
}

function stroke(ctx, style, dash, alpha = 1) {
  const a = alpha * (style.alpha ?? 1);
  ctx.strokeStyle = a < 1 ? withAlpha(style.color, a) : style.color;
  ctx.lineWidth = lineWidth(style);
  ctx.lineJoin = "round";
  ctx.setLineDash(dash || style.dash || []);
  ctx.lineCap = dash?.length || (!dash && style.dash?.length) ? "butt" : "round";
}

// trace draws a line with a sliver of the chart's ground on either side of it,
// as a road is drawn on a map: it reads across candles without being thick.
function trace(ctx, style, env, path, { dash, alpha = 1 } = {}) {
  const solid = !(dash || style.dash || []).length;
  if (solid && env?.bg) {
    ctx.strokeStyle = withAlpha(env.bg, 0.6);
    ctx.lineWidth = lineWidth(style) + 2;
    ctx.lineJoin = "round";
    ctx.lineCap = "butt";
    ctx.setLineDash([]);
    ctx.beginPath(); path(ctx); ctx.stroke();
  }
  stroke(ctx, style, dash, alpha);
  ctx.beginPath(); path(ctx); ctx.stroke();
  ctx.setLineDash([]);
}

// segment draws a-b, optionally extended past either end along its own slope.
function segment(ctx, a, b, style, env, { left = false, right = false, dash, alpha } = {}) {
  const dx = b.x - a.x, dy = b.y - a.y;
  const len = Math.hypot(dx, dy) || 1;
  const ux = dx / len, uy = dy / len;
  const p0 = left ? { x: a.x - ux * EXT, y: a.y - uy * EXT } : a;
  const p1 = right ? { x: b.x + ux * EXT, y: b.y + uy * EXT } : b;
  trace(ctx, style, env, (c) => { c.moveTo(p0.x, p0.y); c.lineTo(p1.x, p1.y); }, { dash, alpha });
}

function hline(ctx, y, style, env, { dash, alpha, from = 0, to = env.w } = {}) {
  const yy = crisp(y, lineWidth(style), env.dpr);
  trace(ctx, style, env, (c) => { c.moveTo(from, yy); c.lineTo(to, yy); }, { dash, alpha });
}

function vline(ctx, x, style, env, { dash, alpha } = {}) {
  const xx = crisp(x, lineWidth(style), env.dpr);
  trace(ctx, style, env, (c) => { c.moveTo(xx, 0); c.lineTo(xx, env.h); }, { dash, alpha });
}

// box is an area: washed under the candles, a faint rim round it, its corners a
// little round.
function box(ctx, a, b, style, env, { fill = 1, dash } = {}) {
  const rim = weigh(style, RIM), lw = lineWidth(rim), dpr = env?.dpr || globalThis.devicePixelRatio || 1;
  const x0 = crisp(Math.min(a.x, b.x), lw, dpr), x1 = crisp(Math.max(a.x, b.x), lw, dpr);
  const y0 = crisp(Math.min(a.y, b.y), lw, dpr), y1 = crisp(Math.max(a.y, b.y), lw, dpr);
  const r = Math.min(3, (x1 - x0) / 3, (y1 - y0) / 3);
  if (fill) {
    const u = wash(ctx, env);
    u.fillStyle = withAlpha(style.color, washOf(style) * fill);
    roundRect(u, x0, y0, x1 - x0, y1 - y0, r);
    u.fill();
  }
  stroke(ctx, rim, dash);
  roundRect(ctx, x0, y0, x1 - x0, y1 - y0, r);
  ctx.stroke();
  ctx.setLineDash([]);
}

function poly(ctx, pts, style, env, { close = false, fill = 0, line = true, alpha } = {}) {
  if (pts.length < 2) return;
  const path = (c) => {
    c.moveTo(pts[0].x, pts[0].y);
    for (let i = 1; i < pts.length; i++) c.lineTo(pts[i].x, pts[i].y);
    if (close) c.closePath();
  };
  if (fill > 0) {
    const u = wash(ctx, env);
    u.fillStyle = withAlpha(style.color, washOf(style) * fill);
    u.beginPath(); path(u); u.fill();
  }
  if (line) trace(ctx, style, env, path, { alpha });
}

// onScreen says whether a point is in the plot. What a drawing says goes with the
// drawing: pushed back in from outside, it would stand at the edge naming
// something nobody can see.
const onScreen = (x, y, env) => x >= 0 && x <= env.w && y >= 0 && y <= env.h;

// words writes on the chart itself, in a halo of its ground as wide as the gaps
// between the letters, so that a candle behind does not show through them. parts
// are [text, colour, weight] in a row; ground is what they stand on, where that
// is washed.
function words(ctx, x, y, parts, env, { size = 11, align = "left", base = "middle", ground } = {}) {
  const list = parts.filter((q) => q && q[0]);
  const font = (w) => fontOf(env, size, `${w || 500} `);
  const widths = list.map(([text, , w]) => { ctx.font = font(w); return ctx.measureText(text).width; });
  const gap = 5, w = widths.reduce((sum, v) => sum + v, 0) + gap * (list.length - 1);
  let x0 = align === "right" ? x - w : align === "center" ? x - w / 2 : x;
  if (x >= 0 && x <= env.w) x0 = Math.max(4, Math.min(x0, env.w - w - 6)); // whole, near the edges
  ctx.textBaseline = base;
  ctx.textAlign = "left";
  ctx.setLineDash([]);
  ctx.lineJoin = "round";
  ctx.lineWidth = 5;
  ctx.strokeStyle = ground || env.bg || env.chipBg;
  // Every halo first: the next word's would eat into the one before it.
  for (const write of ["strokeText", "fillText"]) {
    let left = x0;
    list.forEach(([text, color, weight], i) => {
      ctx.font = font(weight);
      ctx.fillStyle = color;
      ctx[write](text, left, y);
      left += widths[i] + gap;
    });
  }
}

// label is a word in a frame: on the chart's ground with a hairline of the
// drawing's colour, or filled with it where one figure is the drawing's point.
function label(ctx, x, y, text, style, env, align = "left", { solid = false } = {}) {
  if (!text || !onScreen(x, y, env)) return;
  const size = Math.max(11, style.fontSize || 12);
  ctx.font = fontOf(env, size, solid ? "600 " : "500 ");
  ctx.textBaseline = "middle";
  const padX = 7;
  const w = Math.ceil(ctx.measureText(text).width) + padX * 2;
  const h = size + 9, r = 5;
  let bx = align === "right" ? x - w : align === "center" ? x - w / 2 : x;
  bx = Math.round(Math.max(1, Math.min(bx, env.w - w - 1)));
  const by = Math.round(Math.max(1, Math.min(y - h / 2, env.h - h - 1)));
  ctx.setLineDash([]);
  ctx.fillStyle = solid ? style.color : withAlpha(env.bg || env.chipBg, 0.92);
  roundRect(ctx, bx, by, w, h, r);
  ctx.fill();
  if (!solid) {
    ctx.strokeStyle = withAlpha(style.color, style.ink ? 0.3 : 0.55);
    ctx.lineWidth = 1;
    roundRect(ctx, bx + 0.5, by + 0.5, w - 1, h - 1, r - 0.5);
    ctx.stroke();
  }
  ctx.fillStyle = solid ? inkOn(style.color) : style.color;
  ctx.textAlign = "left";
  ctx.fillText(text, bx + padX, by + h / 2 + 0.5);
}

// axisTag writes a level's price on the price axis, beside its line, as
// TradingView does. The axis is outside the plot a drawing is kept to, so the
// layer writes it at the end, among the other lines' (env.tags); without an
// axis it is a badge at the line's end.
function axisTag(ctx, y, style, env) {
  const text = env.fmt(env.priceAt(y));
  if (!env.tags || (env.fullW ?? env.w) - env.w < 30) { label(ctx, env.w - 2, y - 10, text, style, env, "right"); return; }
  // Left in the theme's ink it is a quiet tag: the solid one is the last price's.
  const color = style.ink ? { fill: env.chipBg, ink: style.color } : { fill: style.color, ink: inkOn(style.color) };
  env.tags.push(priceTag(y, text, color, env.font));
}

// badge is a measuring readout: a small card on the chart's ground, what was
// measured on its first line and what goes with it under that, centred on x and
// set just past y — below it when `below`, above it otherwise.
function badge(ctx, x, y, lines, env, below) {
  const rows = lines.map(([text, color], i) => ({ text, color, font: fontOf(env, i ? 11 : 12, i ? "" : "600 ") }));
  const padX = 9, padY = 7, lh = 16;
  const w = Math.ceil(Math.max(...rows.map((r) => { ctx.font = r.font; return ctx.measureText(r.text).width; }))) + padX * 2;
  const h = rows.length * lh - 4 + padY * 2;
  if (x + w / 2 < 0 || x - w / 2 > env.w || y + h < 0 || y - h > env.h) return; // gone with what it measured
  const bx = Math.round(Math.max(1, Math.min(x - w / 2, env.w - w - 1)));
  const by = Math.round(Math.max(1, Math.min(below ? y + 7 : y - 7 - h, env.h - h - 1)));
  ctx.setLineDash([]);
  ctx.fillStyle = withAlpha(env.bg || env.chipBg, 0.94);
  roundRect(ctx, bx, by, w, h, 6);
  ctx.fill();
  ctx.strokeStyle = withAlpha(env.ink || "#ffffff", 0.18);
  ctx.lineWidth = 1;
  roundRect(ctx, bx + 0.5, by + 0.5, w - 1, h - 1, 5.5);
  ctx.stroke();
  ctx.textBaseline = "middle";
  ctx.textAlign = "center";
  rows.forEach((r, i) => {
    ctx.font = r.font;
    ctx.fillStyle = r.color;
    ctx.fillText(r.text, bx + w / 2, by + padY + lh * i + (lh - 4) / 2 + 0.5);
  });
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

// rangeTool measures price, time or both between two anchors: the box washed, an
// arrow along what is measured, the measured edges as hairlines, and a card on
// the side the move went with the change in its own colour.
function rangeTool(ctx, p, style, env, { price = true, time = true } = {}) {
  const [a, b] = p;
  const from = env.priceAt(a.y), to = env.priceAt(b.y);
  const s = hair(style), dpr = env.dpr;
  const x0 = crisp(Math.min(a.x, b.x), 1, dpr), x1 = crisp(Math.max(a.x, b.x), 1, dpr);
  const y0 = crisp(Math.min(a.y, b.y), 1, dpr), y1 = crisp(Math.max(a.y, b.y), 1, dpr);

  const u = wash(ctx, env);
  u.fillStyle = withAlpha(style.color, washOf(style));
  u.fillRect(x0, y0, x1 - x0, y1 - y0);
  stroke(ctx, s, [], 0.5);
  ctx.beginPath();
  if (price) { ctx.moveTo(x0, y0); ctx.lineTo(x1, y0); ctx.moveTo(x0, y1); ctx.lineTo(x1, y1); }
  if (time && !price) { ctx.moveTo(x0, y0); ctx.lineTo(x0, y1); ctx.moveTo(x1, y0); ctx.lineTo(x1, y1); }
  ctx.stroke();

  const mx = crisp((x0 + x1) / 2, 1, dpr), my = crisp((y0 + y1) / 2, 1, dpr);
  const arrow = (f, t) => {
    if (Math.hypot(t.x - f.x, t.y - f.y) < 4) return;
    segment(ctx, f, t, s, env, { dash: [] });
    if (Math.hypot(t.x - f.x, t.y - f.y) > 14) arrowHead(ctx, f, t, s, 5);
  };
  if (price) arrow({ x: mx, y: a.y }, { x: mx, y: b.y });
  if (time && !price) arrow({ x: a.x, y: my }, { x: b.x, y: my });

  const muted = env.muted || style.color, lines = [];
  if (price) lines.push([changeText(env, from, to), to < from ? env.down || style.color : env.up || style.color]);
  if (time) lines.push([spanText(env, a, b), price ? muted : env.ink || style.color]);
  const below = price ? b.y >= a.y : true;
  badge(ctx, (x0 + x1) / 2, below ? y1 : y0, lines, env, below);
}

// tag marks what a drawing *is*, as opposed to what it measures: small, at the
// edge of the shape. The name of a zone is worth much less than the candles.
function tag(ctx, x, y, text, style, env, align = "left") {
  if (text && onScreen(x, y, env)) words(ctx, x, y, [[text, style.color, 600]], env, { align });
}

// zone is a supply/demand area. The stretch that was drawn is washed at full
// strength; past it the wash runs on, fainter, for as long as the zone is live —
// under the candles it hides nothing — and ends at the bar that traded back
// through it. Hairlines mark its two prices. Nothing closes it on the sides: a
// zone is open until price answers it, and a closed rectangle reads as a button.
//   mid   a dotted line halfway: a gap's consequent encroachment, a block's
//         mean threshold; or the y it stands at, where the caller knows it
//   bar   an edge at its left, for a block of candles
//   edge  how strong the hairlines are
// The ICT layer (ict.js) draws the gaps it finds with it too, up to env.w.
const FILLED = 0.45, RUN_ON = 0.7; // how strong a filled zone is, and one past what was drawn
export function zone(ctx, a, b, style, env, { dash = [], filledAt, mid = false, bar = false, edge = 0.55 } = {}) {
  const x0 = Math.min(a.x, b.x), x1 = Math.max(a.x, b.x, x0 + 1);
  const y0 = Math.min(a.y, b.y), y1 = Math.max(a.y, b.y, y0 + 1);
  // A filled zone already did its job. It stays as a record, but recedes: an
  // eye scanning for what is still live lands on the others first.
  const filled = filledAt != null, k = filled ? FILLED : 1;
  const right = filled ? Math.min(filledAt, env.w) : env.w;

  const u = wash(ctx, env);
  u.fillStyle = withAlpha(style.color, washOf(style) * k);
  u.fillRect(x0, y0, x1 - x0, y1 - y0);
  if (right > x1) {
    u.fillStyle = withAlpha(style.color, washOf(style) * RUN_ON * k);
    u.fillRect(x1, y0, right - x1, y1 - y0);
  }

  const line = (from, to, y, alpha, pattern) => {
    if (to <= from) return;
    const yy = crisp(y, 1, env.dpr);
    ctx.strokeStyle = withAlpha(style.color, alpha * k);
    ctx.lineWidth = 1;
    ctx.lineCap = "butt";
    ctx.setLineDash(pattern);
    ctx.beginPath(); ctx.moveTo(from, yy); ctx.lineTo(to, yy); ctx.stroke();
  };
  ctx.save();
  for (const y of [y0, y1]) { line(x0, x1, y, edge, dash); line(x1, right, y, edge * RUN_ON, dash); }
  if (mid && y1 - y0 >= 8) line(x0, Math.max(x1, right), mid === true ? halfway(y0, y1, env) : mid, 0.6, [1, 3]);
  if (bar) {
    ctx.fillStyle = withAlpha(style.color, 0.9 * k);
    ctx.fillRect(Math.round(x0), y0, 2, y1 - y0);
  }
  ctx.restore();
}

// halfway is where the middle price of a band stands. On a logarithmic scale
// that is not the middle of its pixels.
const halfway = (y0, y1, env) => env.yAt?.((env.priceAt(y0) + env.priceAt(y1)) / 2) ?? (y0 + y1) / 2;

// zoneLook is the colour a zone takes when it was given none: the way it is to
// be traded, a floor under the price in the gains' and a ceiling in the losses'.
const zoneLook = (style, env) => (style.ink ? { ...style, ink: false, color: (env.zoneUp === false ? env.down : env.up) || style.color } : style);

// levelChip is the name and price of a reference level, set against the right
// edge where a price axis would put it.
//
// It rides the viewport rather than the drawing. A ray's origin scrolls out of
// view the moment you pan, and a name you have to scroll back to find is a name
// that is not doing its job; the price axis is where an eye already goes to
// read a level, so that is where it is written.
//
// On the axis, outside the plot the drawing itself is kept to: the layer
// writes it at the end, among the other lines' prices (env.tags).
function levelChip(ctx, y, text, style, env, faded) {
  if (env.tags) {
    const last = { ...env, tags: null, w: env.fullW ?? env.w };
    env.tags.push({ y, up: 9, down: 9, draw: (_, at) => levelChip(ctx, at, text, style, last, faded) });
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
  roundRect(ctx, x, ty - h / 2, w + padX * 2, h, 5);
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

// arrowHead is two strokes meeting at the point, as wide as the line it ends.
function arrowHead(ctx, from, to, style, size = 5 + 2 * lineWidth(style)) {
  const ang = Math.atan2(to.y - from.y, to.x - from.x);
  stroke(ctx, style, []);
  ctx.beginPath();
  ctx.moveTo(to.x - size * Math.cos(ang - 0.5), to.y - size * Math.sin(ang - 0.5));
  ctx.lineTo(to.x, to.y);
  ctx.lineTo(to.x - size * Math.cos(ang + 0.5), to.y - size * Math.sin(ang + 0.5));
  ctx.stroke();
}

// arrows draws a way through its points, every leg an arrow of its own: down to
// here, then up to there. Past a turn the next one starts a little clear of the
// head before it, so that a sharp turn stays two arrows.
function arrows(ctx, p, style, env) {
  for (let i = 0; i + 1 < p.length; i++) {
    const a = p[i], b = p[i + 1], len = Math.hypot(b.x - a.x, b.y - a.y);
    if (len < 1) continue;
    const gap = i && len > 24 ? 6 / len : 0;
    segment(ctx, { x: a.x + (b.x - a.x) * gap, y: a.y + (b.y - a.y) * gap }, b, style, env);
    if (len > 8) arrowHead(ctx, a, b, style);
  }
}

/* ── level ladders (Fibonacci and friends) ──────────────────────────── */

// The 0.705 and 0.79 rungs are here because the ICT "optimal trade entry" band
// is read off them; a plain Fibonacci set stops at 0.786.
const FIB_RETRACE = [0, 0.236, 0.382, 0.5, 0.618, 0.705, 0.79, 1];
const FIB_EXTEND = [0, 0.382, 0.618, 1, 1.272, 1.618, 2.618, 4.236];
const GANN_RATIOS = [1 / 8, 2 / 8, 3 / 8, 4 / 8, 5 / 8, 6 / 8, 7 / 8, 1];

// TradingView's Fibonacci colours, level by level: its own theme draws a ladder
// left at the default colour in them.
const FIB_COLORS = {
  0: "#787b86", 0.236: "#f23645", 0.382: "#ff9800", 0.5: "#4caf50", 0.618: "#089981",
  0.705: "#00bcd4", 0.786: "#00bcd4", 0.79: "#00bcd4", 1: "#787b86",
  1.272: "#2962ff", 1.618: "#2962ff", 2.618: "#f23645", 3.618: "#9c27b0", 4.236: "#e91e63",
};
const rainbow = (style, env) => env.platform && style.ink;
const levelColor = (style, r, env) => (rainbow(style, env) && FIB_COLORS[r]) || style.color;

// Elsewhere a ladder is one colour, and how strong a rung is says how much it
// matters: the pocket a pullback is bought in, 0.618 to 0.79, stands out of it.
const RUNGS = { 0: 0.7, 0.5: 0.55, 0.618: 1, 0.705: 0.7, 0.786: 1, 0.79: 1, 1: 0.7, 1.272: 0.6, 1.618: 1, 2.618: 0.7 };
const rungStrength = (r) => RUNGS[r] ?? 0.4;
const POCKET = [0.618, 0.79];

// ratioText writes a level as TradingView does: 0.618, 1, 1.272.
const ratioText = (r) => String(+r.toFixed(3));

// rungs draws a ladder's levels, [ratio, y], and names each at its start with its
// ratio and price: before the line where there is room, over it where it begins
// off screen. The far end is the key levels' and the alerts'. A level is named
// only when it is on screen — every one above or below the view would be pushed
// to the same edge and pile up there — and when its name clears the ones before
// it: on a short leg the ends and the pocket are named, the rest are lines.
const NAMED_FIRST = [0, 1, 0.618, 0.79, 0.5, 1.618, 0.705];
function rungs(ctx, x0, levels, style, env) {
  const at = (r) => { const i = NAMED_FIRST.indexOf(r); return i < 0 ? NAMED_FIRST.length : i; };
  const plain = rainbow(style, env), outside = x0 > 120, taken = [];
  for (const [r, y] of levels) {
    const yy = crisp(y, lineWidth(style), env.dpr);
    stroke(ctx, { ...style, color: levelColor(style, r, env) }, r === 0 || r === 1 ? [] : undefined, plain ? 1 : rungStrength(r));
    ctx.beginPath(); ctx.moveTo(x0, yy); ctx.lineTo(env.w, yy); ctx.stroke();
  }
  ctx.setLineDash([]);
  for (const [r, y] of [...levels].sort((a, b) => at(a[0]) - at(b[0]))) {
    if (!(y >= 0 && y <= env.h) || taken.some((t) => Math.abs(t - y) < 14)) continue;
    // The symbol's own line and the order box lie over the canvas: what would
    // stand under them stands beside them, or on a phone, with no room there,
    // is left to the price axis.
    const under = env.legend && y - 16 < env.legend.bottom && Math.max(0, x0 - 120) < env.legend.right;
    if (under && env.legend.right + 120 > env.w) continue;
    taken.push(y);
    const color = levelColor(style, r, env);
    const parts = [[ratioText(r), color, 600], [env.fmt(env.priceAt(y)), plain ? color : env.muted || color]];
    if (outside && !under) words(ctx, x0 - 8, y + 0.5, parts, env, { align: "right" });
    else words(ctx, Math.max(under ? env.legend.right : 0, x0) + 8, y - 4, parts, env, { base: "bottom" });
  }
}

// priceLadder paints a ladder's rungs over the leg between two anchors.
function priceLadder(ctx, a, b, style, env, ratios) {
  const x0 = Math.min(a.x, b.x), yAt = (r) => a.y + (b.y - a.y) * r;
  const u = wash(ctx, env);
  const band = (from, to, color, alpha) => {
    u.fillStyle = withAlpha(color, alpha);
    u.fillRect(x0, Math.min(yAt(from), yAt(to)), env.w - x0, Math.abs(yAt(to) - yAt(from)));
  };
  if (rainbow(style, env)) for (let i = 1; i < ratios.length; i++) band(ratios[i - 1], ratios[i], levelColor(style, ratios[i], env), washOf(style) * 1.4);
  else band(...POCKET, style.color, washOf(style) * 1.3);
  segment(ctx, a, b, hair(style), env, { dash: [2, 4], alpha: 0.6 });
  rungs(ctx, x0, ratios.map((r) => [r, yAt(r)]), style, env);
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
  route: "M3 17l5-8 5 6 7-10m0 0h-4.4M20 5v4.4",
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
  trend: t("Trend çizgisi", "Çizgiler", 2, I.trend, (c, p, s, e) => segment(c, p[0], p[1], s, e), { shortcut: "T" }),
  ray: t("Işın", "Çizgiler", 2, I.ray, (c, p, s, e) => segment(c, p[0], p[1], s, e, { right: true })),
  extended: t("Sonsuz çizgi", "Çizgiler", 2, I.ext, (c, p, s, e) => segment(c, p[0], p[1], s, e, { left: true, right: true })),
  // The price is on the axis, off the line: the level itself stays unbroken
  // and the candles under it visible.
  horizontal: t("Yatay çizgi", "Çizgiler", 1, I.hline, (c, p, s, e) => {
    hline(c, p[0].y, weigh(s, SPAN), e);
    axisTag(c, p[0].y, s, e);
  }, { shortcut: "H" }),
  horizontalRay: t("Yatay ışın", "Çizgiler", 1, I.hray, (c, p, s, e) => {
    hline(c, p[0].y, weigh(s, SPAN), e, { from: p[0].x });
    dot(c, p[0], s, e);
    axisTag(c, p[0].y, s, e);
  }),
  vertical: t("Dikey çizgi", "Çizgiler", 1, I.vline, (c, p, s, e) => vline(c, p[0].x, weigh(s, SPAN), e), { shortcut: "V" }),
  crossLine: t("Artı çizgi", "Çizgiler", 1, I.cross, (c, p, s, e) => { hline(c, p[0].y, weigh(s, SPAN), e); vline(c, p[0].x, weigh(s, SPAN), e); }),
  arrow: t("Ok", "Çizgiler", 2, I.arrow, (c, p, s, e) => { segment(c, p[0], p[1], s, e); arrowHead(c, p[0], p[1], s); }),
  route: t("Yol", "Çizgiler", -1, I.route, arrows),
  infoLine: t("Bilgi çizgisi", "Çizgiler", 2, I.info, (c, p, s, e) => {
    segment(c, p[0], p[1], s, e);
    // The move, the time it took and the slope's angle, under the line's far
    // end, out of the way of the line itself.
    const deg = Math.round(Math.atan2(p[0].y - p[1].y, p[1].x - p[0].x) * 180 / Math.PI);
    const from = e.priceAt(p[0].y), to = e.priceAt(p[1].y);
    badge(c, p[1].x, p[1].y + 4, [[changeText(e, from, to), (to < from ? e.down : e.up) || s.color], [`${spanText(e, p[0], p[1])} · ${minus(deg)}°`, e.muted || s.color]], e, true);
  }),

  /* ── channels ── */
  parallelChannel: t("Paralel kanal", "Kanallar", 3, I.channel, (c, p, s, e) => {
    const off = { x: p[2].x - p[1].x, y: p[2].y - p[1].y };
    const a2 = { x: p[0].x + off.x, y: p[0].y + off.y };
    const b2 = { x: p[1].x + off.x, y: p[1].y + off.y };
    poly(c, [p[0], p[1], b2, a2], s, e, { close: true, fill: 0.8, line: false });
    segment(c, p[0], p[1], s, e);
    segment(c, a2, b2, s, e);
    segment(c, middle(p[0], a2), middle(p[1], b2), hair(s), e, { dash: [2, 4], alpha: 0.6 });
  }),
  flatChannel: t("Düz kanal", "Kanallar", 3, I.channel, (c, p, s, e) => {
    const top = Math.min(p[0].y, p[2].y), bot = Math.max(p[0].y, p[2].y);
    box(c, { x: p[0].x, y: top }, { x: p[1].x, y: bot }, s, e);
  }),
  disjointChannel: t("Ayrık kanal", "Kanallar", 4, I.channel, (c, p, s, e) => {
    poly(c, [p[0], p[1], p[3], p[2]], s, e, { close: true, fill: 0.8, line: false });
    segment(c, p[0], p[1], s, e);
    segment(c, p[2], p[3], s, e);
  }),
  regression: t("Regresyon kanalı", "Kanallar", 2, I.regression, (c, p, s, e) => {
    const fit = e.regression(p[0].x, p[1].x);
    if (!fit) return segment(c, p[0], p[1], s, e);
    const { a, b, dev } = fit;
    const x0 = Math.min(p[0].x, p[1].x), x1 = Math.max(p[0].x, p[1].x);
    const line = (k) => [{ x: x0, y: a + b * x0 + k * dev }, { x: x1, y: a + b * x1 + k * dev }];
    const [u0, u1] = line(-2), [l0, l1] = line(2);
    poly(c, [u0, u1, l1, l0], s, e, { close: true, fill: 0.8, line: false });
    segment(c, u0, u1, hair(s), e, { alpha: 0.6 });
    segment(c, l0, l1, hair(s), e, { alpha: 0.6 });
    segment(c, ...line(0), s, e);
  }),

  /* ── pitchfork ── */
  pitchfork: t("Andrews çatalı", "Çatal", 3, I.pitchfork, (c, p, s, e) => pitchfork(c, p, s, e, "standard")),
  schiff: t("Schiff çatalı", "Çatal", 3, I.pitchfork, (c, p, s, e) => pitchfork(c, p, s, e, "schiff")),
  modifiedSchiff: t("Değiştirilmiş Schiff", "Çatal", 3, I.pitchfork, (c, p, s, e) => pitchfork(c, p, s, e, "modified")),
  insidePitchfork: t("İç çatal", "Çatal", 3, I.pitchfork, (c, p, s, e) => pitchfork(c, p, s, e, "inside")),

  /* ── fibonacci ── */
  fibRetracement: t("Fib düzeltme", "Fibonacci", 2, I.fib, (c, p, s, e) =>
    priceLadder(c, p[0], p[1], s, e, FIB_RETRACE), { shortcut: "F", style: { width: 1 } }),
  fibExtension: t("Fib uzantı", "Fibonacci", 3, I.fib, (c, p, s, e) => {
    const span = p[1].y - p[0].y;
    legs(c, p, s, e);
    rungs(c, Math.min(p[0].x, p[2].x), FIB_EXTEND.map((r) => [r, p[2].y + span * r]), s, e);
  }, { style: { width: 1 } }),
  fibProjection: t("Fib izdüşüm", "Fibonacci", 3, I.fib, (c, p, s, e) => {
    const span = p[1].y - p[0].y;
    legs(c, p, s, e);
    rungs(c, p[2].x, [0.618, 1, 1.618, 2.618].map((r) => [r, p[2].y + span * r]), s, e);
  }, { style: { width: 1 } }),
  fibFan: t("Fib yelpaze", "Fibonacci", 2, I.fibfan, (c, p, s, e) => {
    for (const r of [0.236, 0.382, 0.5, 0.618, 0.786]) {
      const y = p[0].y + (p[1].y - p[0].y) * r;
      segment(c, p[0], { x: p[1].x, y }, hair(s, { dash: s.dash }), e, { right: true, alpha: rungStrength(r) });
    }
    segment(c, p[0], p[1], s, e);
  }),
  fibArc: t("Fib yay", "Fibonacci", 2, I.fibarc, (c, p, s, e) => rings(c, p, s, e, [0.382, 0.5, 0.618, 1])),
  fibTimezone: t("Fib zaman dilimi", "Fibonacci", 2, I.fibtime, (c, p, s, e) => {
    const unit = p[1].x - p[0].x;
    if (!unit) return;
    let a = 1, b = 1;
    for (let i = 0; i < 12; i++) {
      const x = p[0].x + unit * a;
      if (x > e.w + 40) break;
      vline(c, x, hair(s, { dash: s.dash }), e, { alpha: 0.55 });
      words(c, x + 5, 12, [[String(a), s.color, 600]], e);
      [a, b] = [a + b, a];
    }
  }),
  fibChannel: t("Fib kanal", "Fibonacci", 3, I.fib, (c, p, s, e) => {
    const off = { x: p[2].x - p[1].x, y: p[2].y - p[1].y };
    for (const r of FIB_RETRACE) {
      const a = { x: p[0].x + off.x * r, y: p[0].y + off.y * r };
      const b = { x: p[1].x + off.x * r, y: p[1].y + off.y * r };
      segment(c, a, b, hair(s, { dash: r === 0 || r === 1 ? [] : s.dash }), e, { right: true, alpha: rungStrength(r) });
    }
  }),
  fibSpeedResistance: t("Fib hız direnci", "Fibonacci", 2, I.fibfan, (c, p, s, e) => {
    box(c, p[0], p[1], s, e, { fill: 0.6 });
    for (const r of [1 / 3, 0.5, 2 / 3]) {
      const y = p[0].y + (p[1].y - p[0].y) * r, x = p[0].x + (p[1].x - p[0].x) * r, thin = hair(s, { dash: s.dash });
      segment(c, p[0], { x: p[1].x, y }, thin, e, { right: true, alpha: 0.6 });
      segment(c, p[0], { x, y: p[1].y }, thin, e, { right: true, alpha: 0.6 });
    }
  }),
  fibCircle: t("Fib çember", "Fibonacci", 2, I.fibarc, (c, p, s, e) => rings(c, p, s, e, [0.236, 0.382, 0.618, 1, 1.618])),

  /* ── gann ── */
  gannBox: t("Gann kutusu", "Gann", 2, I.gann, (c, p, s, e) => {
    box(c, p[0], p[1], s, e, { fill: 0.6 });
    const thin = hair(s, { dash: s.dash });
    for (const r of GANN_RATIOS) {
      const y = p[0].y + (p[1].y - p[0].y) * r, x = p[0].x + (p[1].x - p[0].x) * r, alpha = r === 0.5 ? 0.7 : 0.3;
      segment(c, { x: p[0].x, y }, { x: p[1].x, y }, thin, e, { alpha });
      segment(c, { x, y: p[0].y }, { x, y: p[1].y }, thin, e, { alpha });
    }
  }),
  gannFan: t("Gann yelpazesi", "Gann", 2, I.gann, (c, p, s, e) => {
    const dx = p[1].x - p[0].x, dy = p[1].y - p[0].y;
    for (const [a, b] of [[1, 8], [1, 4], [1, 3], [1, 2], [1, 1], [2, 1], [3, 1], [4, 1], [8, 1]]) {
      const end = { x: p[0].x + dx * (a / Math.max(a, b)), y: p[0].y + dy * (b / Math.max(a, b)) };
      segment(c, p[0], end, a === b ? s : hair(s, { dash: s.dash }), e, { right: true, alpha: a === b ? 1 : 0.45 });
    }
  }),
  gannSquare: t("Gann karesi", "Gann", 2, I.gann, (c, p, s, e) => {
    const side = Math.min(Math.abs(p[1].x - p[0].x), Math.abs(p[1].y - p[0].y));
    const sx = Math.sign(p[1].x - p[0].x) || 1, sy = Math.sign(p[1].y - p[0].y) || 1;
    const b = { x: p[0].x + side * sx, y: p[0].y + side * sy };
    box(c, p[0], b, s, e, { fill: 0.6 });
    segment(c, p[0], b, hair(s), e, { alpha: 0.7 });
    segment(c, { x: p[0].x, y: b.y }, { x: b.x, y: p[0].y }, hair(s), e, { alpha: 0.7 });
  }),

  /* ── shapes ── */
  rectangle: t("Dikdörtgen", "Şekiller", 2, I.rect, (c, p, s, e) => box(c, p[0], p[1], s, e), { shortcut: "R" }),
  ellipse: t("Elips", "Şekiller", 2, I.ellipse, (c, p, s, e) => {
    const path = (g) => g.ellipse((p[0].x + p[1].x) / 2, (p[0].y + p[1].y) / 2, Math.abs(p[1].x - p[0].x) / 2, Math.abs(p[1].y - p[0].y) / 2, 0, 0, Math.PI * 2);
    const u = wash(c, e);
    u.fillStyle = withAlpha(s.color, washOf(s));
    u.beginPath(); path(u); u.fill();
    trace(c, weigh(s, RIM), e, path);
  }),
  triangle: t("Üçgen", "Şekiller", 3, I.triangle, (c, p, s, e) => poly(c, p, weigh(s, RIM), e, { close: true, fill: 1 })),
  polyline: t("Çoklu çizgi", "Şekiller", -1, I.polyline, (c, p, s, e) => poly(c, p, s, e)),
  path: t("Kapalı alan", "Şekiller", -1, I.polyline, (c, p, s, e) => poly(c, p, weigh(s, RIM), e, { close: true, fill: 1 })),
  curve: t("Eğri", "Şekiller", 3, I.polyline, (c, p, s, e) => trace(c, s, e, (g) => {
    g.moveTo(p[0].x, p[0].y);
    g.quadraticCurveTo(p[1].x, p[1].y, p[2].x, p[2].y);
  })),

  /* ── position & risk ── */
  // Put down with one press at the entry: side says which way it pays.
  longPosition: t("Long pozisyon", "Pozisyon", 3, I.long, position, { side: 1 }),
  shortPosition: t("Short pozisyon", "Pozisyon", 3, I.short, position, { side: -1 }),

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
      if (x >= 0) vline(c, x, hair(s, { dash: i ? s.dash : [] }), e, { alpha: i ? 0.5 : 1 });
    }
  }),
  timeCycles: t("Zaman döngüsü", "Dalga", 2, I.cycle, (c, p, s, e) => {
    const unit = Math.abs(p[1].x - p[0].x);
    if (!unit) return;
    for (let i = 0; i < 30; i++) {
      const cx = p[0].x + unit * i;
      if (cx - unit / 2 > e.w) break;
      trace(c, weigh(s, SPAN), e, (g) => g.arc(cx + unit / 2, e.h, unit / 2, Math.PI, 0));
    }
  }),

  /* ── ICT / smart money ── */
  fvg: t("FVG (adil değer boşluğu)", "ICT / SMC", 2, I.fvg, (c, p, s, e) => named(c, p, s, e, "FVG", { mid: true }), { fillable: true }),
  orderBlock: t("Order block", "ICT / SMC", 2, I.ob, (c, p, s, e) => named(c, p, s, e, "OB", { mid: true, bar: true }), { fillable: true }),
  breaker: t("Breaker block", "ICT / SMC", 2, I.ob, (c, p, s, e) => named(c, p, s, e, "BRK", { bar: true, dash: [5, 3] }), { fillable: true }),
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
    hline(c, p[0].y, hair(s), e, { from: p[0].x, dash: [5, 4], alpha: 0.8 });
    dot(c, p[0], s, e);
    tag(c, e.w - 8, p[0].y - 8, e.fmt(e.priceAt(p[0].y)), s, e, "right");
  }),
  equalLevels: t("Eşit tepe/dip", "ICT / SMC", 2, I.liquidity, (c, p, s, e) => {
    const y = (p[0].y + p[1].y) / 2;
    hline(c, y, hair(s), e, { from: p[0].x, dash: [2, 3], alpha: 0.8 });
    for (const q of p) dot(c, q, s, e);
    tag(c, e.w - 8, y - 8, "EQ", s, e, "right");
  }),
  marketStructure: t("Yapı kırılımı (BOS/CHoCH)", "ICT / SMC", 2, I.trend, (c, p, s, e) => {
    // The break's own way, unless a colour was picked; its name in the middle of
    // the line, on the side it broke to.
    const up = p[1].y < p[0].y, look = s.ink ? { ...s, ink: false, color: (up ? e.up : e.down) || s.color } : s;
    const to = { x: p[1].x, y: p[0].y };
    segment(c, p[0], to, look, e);
    dot(c, p[0], look, e);
    tag(c, (p[0].x + to.x) / 2, p[0].y + (up ? -9 : 9), "BOS", look, e, "center");
  }),

  /* ── annotations ── */
  text: t("Metin", "Not", 1, I.text, (c, p, s, e) => {
    if (p[0].y > -20 && p[0].y < e.h + 20) words(c, p[0].x, p[0].y, [[s.text || "metin", s.color, 500]], e, { size: Math.max(11, s.fontSize || 13) });
  }, { prompt: "Metin", style: { fontSize: 13 } }),
  callout: t("Balon not", "Not", 2, I.note, (c, p, s, e) => {
    segment(c, p[1], p[0], hair(s), e, { alpha: 0.7 });
    dot(c, p[0], s, e);
    label(c, p[1].x, p[1].y, s.text || "not", s, e, "center");
  }, { prompt: "Not" }),
  priceLabel: t("Fiyat etiketi", "Not", 1, I.label, (c, p, s, e) => {
    dot(c, p[0], s, e);
    label(c, p[0].x + 9, p[0].y, s.text ? `${s.text} ${e.fmt(e.priceAt(p[0].y))}` : e.fmt(e.priceAt(p[0].y)), s, e);
  }),
  flag: t("Bayrak", "Not", 1, I.flag, (c, p, s, e) => {
    const top = p[0].y - 26;
    segment(c, p[0], { x: p[0].x, y: top }, { ...s, width: 2, dash: [] }, e);
    dot(c, p[0], s, e);
    if (s.text) { label(c, p[0].x, top - 2, s.text, s, e); return; }
    c.fillStyle = s.color;
    roundRect(c, p[0].x, top, 15, 10, 2);
    c.fill();
  }, { prompt: "Etiket" }),
  brush: t("Fırça", "Not", -1, I.brush, (c, p, s, e) => trace(c, s, e, (g) => smooth(g, p)), { freehand: true }),
  // Under the candles, as a marker's ink lies under the print.
  highlighter: t("Fosforlu", "Not", -1, I.brush, (c, p, s, e) => {
    const u = wash(c, e);
    u.strokeStyle = withAlpha(s.color, 0.3);
    u.lineWidth = (s.width || 2) * 7;
    u.lineJoin = "round"; u.lineCap = "round";
    u.setLineDash([]);
    u.beginPath(); smooth(u, p); u.stroke();
  }, { freehand: true }),
};

/* ── composite renderers ────────────────────────────────────────────── */

// middle is halfway between two points.
const middle = (a, b) => ({ x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 });

// dot marks the point a drawing hangs from.
function dot(ctx, at, style, env, r = 2.5) {
  ctx.setLineDash([]);
  ctx.fillStyle = withAlpha(env.bg || env.chipBg, 0.9);
  ctx.beginPath(); ctx.arc(at.x, at.y, r + 1.5, 0, Math.PI * 2); ctx.fill();
  ctx.fillStyle = style.color;
  ctx.beginPath(); ctx.arc(at.x, at.y, r, 0, Math.PI * 2); ctx.fill();
}

// smooth runs a hand's points into one curve through the middles between them.
function smooth(ctx, p) {
  ctx.moveTo(p[0].x, p[0].y);
  for (let i = 1; i < p.length - 1; i++) {
    const m = middle(p[i], p[i + 1]);
    ctx.quadraticCurveTo(p[i].x, p[i].y, m.x, m.y);
  }
  const last = p[p.length - 1];
  ctx.lineTo(last.x, last.y);
}

// legs are the swings a projection is measured on.
function legs(ctx, p, style, env) {
  segment(ctx, p[0], p[1], hair(style), env, { dash: [2, 4], alpha: 0.6 });
  segment(ctx, p[1], p[2], hair(style), env, { dash: [2, 4], alpha: 0.6 });
}

// rings are the circles of a Fibonacci arc or circle, the last leg's own full.
function rings(ctx, p, style, env, ratios) {
  const r0 = Math.hypot(p[1].x - p[0].x, p[1].y - p[0].y);
  for (const r of ratios) trace(ctx, hair(style, { dash: r === 1 ? [] : style.dash }), env, (g) => g.arc(p[0].x, p[0].y, r0 * r, 0, Math.PI * 2), { alpha: rungStrength(r) });
}

// named is a zone with its name on its middle line, just past what was drawn: no
// candle stands there, or the zone would have been filled by it. One too thin to
// hold a name has it on the side the price is not. Filled too soon for either,
// it is named inside its near corner.
function named(ctx, p, style, env, name, more) {
  const look = zoneLook(style, env), filledAt = env.zoneFilledAt, k = filledAt == null ? 1 : FILLED;
  zone(ctx, p[0], p[1], look, env, { ...more, filledAt });
  const y0 = Math.min(p[0].y, p[1].y), y1 = Math.max(p[0].y, p[1].y), tall = y1 - y0 >= 14;
  const x0 = Math.max(0, Math.min(p[0].x, p[1].x)), from = Math.max(0, p[0].x, p[1].x), to = Math.min(filledAt ?? env.w, env.w);
  const past = to - from >= 44, y = !tall ? (env.zoneUp === false ? y0 - 8 : y1 + 8) : past ? halfway(y0, y1, env) : y0 + 9;
  if (to <= 0 || !onScreen(past ? from + 8 : x0 + 6, y, env)) return;
  const color = filledAt == null ? look.color : withAlpha(look.color, 0.7);
  words(ctx, past ? from + 8 : x0 + 6, y, [[name, color, 600]], env, { ground: tall && env.bg ? over(env.bg, look.color, washOf(look) * k * (past ? RUN_ON : 1)) : undefined });
}

function pitchfork(ctx, p, style, env, mode) {
  const [a, b, c] = p;
  const mid = middle(b, c);
  let origin = a;
  if (mode === "schiff") origin = middle(a, b);
  if (mode === "modified") origin = middle(a, b);
  if (mode === "inside") origin = { x: a.x, y: (a.y + b.y) / 2 };

  const dir = { x: mid.x - origin.x, y: mid.y - origin.y };
  const far = (from) => ({ x: from.x + dir.x * 8, y: from.y + dir.y * 8 });

  poly(ctx, [b, far(b), far(c), c], style, env, { close: true, fill: 0.7, line: false });
  segment(ctx, origin, far(origin), style, env);           // median
  for (const q of [b, c]) segment(ctx, q, far(q), hair(style, { dash: style.dash }), env, { alpha: 0.6 });
  segment(ctx, b, c, hair(style), env, { dash: [2, 4], alpha: 0.6 });
}

// PAYS is what a position is put down with: a target twice as far as its stop.
const PAYS = 2;

// tradeFrom is a position as it is put down at an entry: the stop risk away on the
// side it loses, the target on the other, both ending at the same bar. Pulled to
// a price (pull) it takes that for its stop, or on the side it pays for its target.
export function tradeFrom(entry, side, risk, end, pull = null) {
  if (pull !== null) {
    const made = (pull - entry.price) * side;
    risk = made < 0 ? -made : made / PAYS;
  }
  return [{ ...entry }, { time: end, price: entry.price - side * risk }, { time: end, price: entry.price + side * risk * PAYS }];
}

// tradeWith is a position with one of its parts moved to a point: 0, 1 or 2 for the
// ring at its entry, stop or target, or { axis, index } for a line of it, which
// moves in price or in time alone. However far a line is pulled the stop stays on
// the side the trade loses and the target on the other, a tick apart at least, and
// the two end together.
export function tradeWith(points, part, to, tick) {
  const [entry, stop, target] = points.map((p) => ({ ...p }));
  const up = target.price >= entry.price ? 1 : -1;
  const ring = typeof part === "number", i = ring ? part : part.index;
  const beyond = (way) => (way > 0 ? Math.max(to.price, entry.price + tick) : Math.min(to.price, entry.price - tick));
  if (ring || part.axis === "price") {
    if (i === 0) {
      const lo = Math.min(stop.price, target.price) + tick, hi = Math.max(stop.price, target.price) - tick;
      if (lo < hi) entry.price = Math.min(hi, Math.max(lo, to.price));
    } else if (i === 1) stop.price = beyond(-up);
    else target.price = beyond(up);
  }
  if (ring || part.axis === "time") {
    const end = Math.max(stop.time, target.time);
    if (i === 0) entry.time = Math.min(to.time, end);
    else stop.time = target.time = Math.max(to.time, entry.time);
  }
  return [entry, stop, target];
}

// boxEnd is where a position is drawn to, in pixels: far enough past its entry to
// be read, however far out the chart is zoomed.
export const boxEnd = ([entry, stop, target]) => Math.max(stop.x, target.x, entry.x + 60);

// position paints the entry, the stop and the target a trade is sized with: the
// two sides washed under the candles, the target and the stop named past their
// own lines, where the trade has not been, with how far they are, and what it
// pays for the risk as the one figure in a frame.
function position(ctx, p, style, env) {
  const [entry, stop, target] = p;
  const x0 = entry.x, x1 = boxEnd(p), mx = (x0 + x1) / 2;
  const pe = env.priceAt(entry.y), ps = env.priceAt(stop.y), pt = env.priceAt(target.y);
  const u = wash(ctx, env), ink = env.ink || style.color;
  const far = (price) => (pe ? signed((price - pe) / pe * 100, (a) => `${a.toFixed(2)}%`) : "");
  const line = (y, color) => segment(ctx, { x: x0, y: crisp(y, 1, env.dpr) }, { x: x1, y: crisp(y, 1, env.dpr) }, hair({ ...style, color }), env);

  for (const [y, price, color, name] of [[target.y, pt, env.up || "#26a69a", "Hedef"], [stop.y, ps, env.down || "#ef5350", "Stop"]]) {
    u.fillStyle = withAlpha(color, 0.13);
    roundRect(u, x0, Math.min(entry.y, y), x1 - x0, Math.abs(y - entry.y), 3);
    u.fill();
    line(y, color);
    const past = y < entry.y ? -11 : 11, off = y + past < 8 || y + past > env.h - 8;
    if (onScreen(mx, y, env)) words(ctx, mx, off ? y - past : y + past, [[name, color, 600], [env.fmt(price), color], [far(price), env.muted || color]], env, { align: "center" });
  }
  line(entry.y, ink);
  dot(ctx, { x: x0, y: entry.y }, { color: ink }, env);
  // Beside the box, after it or else before it: between its ends is the ratio's.
  const after = x1 + 120 <= env.w, before = x0 >= 120;
  if (after || before) words(ctx, after ? x1 + 8 : x0 - 9, entry.y, [["Giriş", ink, 600], [env.fmt(pe), ink]], env, { align: after ? "left" : "right" });

  const risk = Math.abs(pe - ps), rr = risk > 0 ? Math.abs(pt - pe) / risk : 0;
  label(ctx, mx, entry.y, `${rr.toFixed(2)}R`, { color: ink }, env, "center", { solid: true });
}

// waveLabels numbers a count's turns, each in a ring on its own point.
function waveLabels(ctx, p, style, env, names) {
  poly(ctx, p, style, env);
  p.forEach((q, i) => {
    if (i >= names.length) return;
    const up = q.y <= (p[i ? i - 1 : 1]?.y ?? q.y), y = q.y + (up ? -14 : 14);
    ctx.setLineDash([]);
    ctx.fillStyle = withAlpha(env.bg || env.chipBg, 0.94);
    ctx.beginPath(); ctx.arc(q.x, y, 8.5, 0, Math.PI * 2); ctx.fill();
    ctx.strokeStyle = withAlpha(style.color, 0.6);
    ctx.lineWidth = 1;
    ctx.stroke();
    ctx.font = fontOf(env, 11, "600 ");
    ctx.textAlign = "center";
    ctx.textBaseline = "middle";
    ctx.fillStyle = style.color;
    ctx.fillText(names[i], q.x, y + 0.5);
    ctx.textAlign = "left";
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

// PALETTE is the colours a drawing is offered, by the hex it is stored under and
// the theme's token that draws it: the same green is a paper theme's green and a
// dark one's. The first is the default, the theme's ink. A colour that is not
// here is drawn as it was given.
export const PALETTE = [
  { color: "#4c8dff", token: "--accent", name: "Temanın rengi" },
  { color: "#3b82f6", token: "--series-1", name: "Mavi" },
  { color: "#26a69a", token: "--up", name: "Yeşil" },
  { color: "#ef5350", token: "--down", name: "Kırmızı" },
  { color: "#e0a93b", token: "--alert", name: "Sarı" },
  { color: "#c77dff", token: "--series-4", name: "Mor" },
  { color: "#4dd0e1", token: "--series-6", name: "Camgöbeği" },
  { color: "#a3be8c", token: "--series-7", name: "Fıstık" },
  { color: "#7d8b9d", token: "--text-muted", name: "Gri" },
];
const TOKENS = new Map([...PALETTE.map((c) => [c.color, c.token]), ["#e2e8f0", "--text-2"]]);

// lookOf is a stored style as the theme draws it; css reads a token.
export function lookOf(style, css) {
  const stored = String(style?.color || DEFAULT_STYLE.color).toLowerCase(), token = TOKENS.get(stored);
  return { ...DEFAULT_STYLE, ...style, color: (token && css(token)) || stored, ink: stored === DEFAULT_STYLE.color };
}
