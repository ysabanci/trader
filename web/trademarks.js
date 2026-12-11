// Trade marks: the account's trades on the chart's symbol — the journal's,
// the demo account's closed ones among them — as arrows on the chart: a buy ↑
// under the price it filled at, a sell ↓ over it, and the exit the other way.
// Each sits on the bar its time falls in; one outside the loaded bars, or
// after the replay cursor, is not drawn.
//
// A closed trade's entry and exit are joined by a dashed line, green for a
// win and red for a loss; the pointer on an arrow or the line names the trade.
//
// The chart hands over what the marks read (attachTradeMarks), repaints the
// arrows whenever its bars change (paintTradeMarks) and the lines with every
// frame of its canvas (paintTradeLines).

import { api, money } from "./core.js";
import { logicalToX } from "./coords.js";

const KEY = "trade-marks";
const LWC = window.LightweightCharts;

let ctx = null; // { symbol, series, timeScale, bars, barSeconds, colors, price, changed, redraw }
let trades = { symbol: "", list: [] };
let marks = null; // { series, api }: the markers belong to one series
let reload = null;
let hits = []; // what the last frame drew: { x, y, buy, tr } per arrow, { x0, y0, x1, y1, tr } per line

export const tradesOn = () => localStorage.getItem(KEY) !== "0";

export function attachTradeMarks(c) {
  ctx = c;
}

const shown = () => (ctx && trades.symbol === ctx.symbol() ? trades.list : []);

export function setTradeMarks(on) {
  try { localStorage.setItem(KEY, on ? "1" : "0"); } catch { /* a preference */ }
  paintTradeMarks();
  ctx?.redraw?.();
}

export async function loadTradeMarks(symbol) {
  if (!symbol || !ctx) return;
  let list = [];
  try {
    list = await api(`/api/journal/markers?symbol=${encodeURIComponent(symbol)}`);
  } catch { /* no arrows beats a broken chart */ }
  if (symbol !== ctx.symbol()) return;
  trades = { symbol, list };
  paintTradeMarks();
  ctx.redraw?.();
}

// reloadTradeMarks follows a change to the trades: a journal edit, a closed
// demo trade, a stream back after a gap. Bursts become one request.
export function reloadTradeMarks() {
  clearTimeout(reload);
  reload = setTimeout(() => ctx && loadTradeMarks(ctx.symbol()), 1500);
}

// barAt is the index of the bar t falls in: the last one that opened at or
// before it, if t is not past that bar's end.
function barAt(bars, t, tf) {
  let lo = 0, hi = bars.length - 1, at = -1;
  while (lo <= hi) {
    const mid = (lo + hi) >> 1;
    if (bars[mid].time <= t) { at = mid; lo = mid + 1; } else hi = mid - 1;
  }
  if (at < 0) return null;
  const end = at + 1 < bars.length ? bars[at + 1].time : bars[at].time + tf;
  return t < end ? at : null;
}

const unix = (iso) => Math.floor(new Date(iso).getTime() / 1000);

export function tradeMarksShown() {
  return marks?.api.markers?.() || [];
}

export function paintTradeMarks() {
  const series = ctx?.series();
  if (!series || !LWC.createSeriesMarkers) return;
  if (!marks || marks.series !== series) {
    try { marks?.api.detach(); } catch { /* its series is already gone */ }
    marks = { series, api: LWC.createSeriesMarkers(series, []) };
  }
  const bars = ctx.bars();
  const tf = ctx.barSeconds();
  const c = ctx.colors();
  const out = [];
  const mark = (iso, px, buy, id) => {
    const at = barAt(bars, unix(iso), tf);
    if (at === null || !(px > 0)) return;
    out.push({ time: bars[at].time, id, position: buy ? "atPriceBottom" : "atPriceTop", price: px,
      shape: buy ? "arrowUp" : "arrowDown", color: buy ? c.up : c.down, size: 1 });
  };
  if (tradesOn()) {
    for (const tr of shown()) {
      const long = tr.side !== "short";
      mark(tr.entryTime, tr.entryPrice, long, `in-${tr.id}`);
      if (tr.exitTime) mark(tr.exitTime, tr.exitPrice, !long, `out-${tr.id}`);
    }
  }
  out.sort((a, b) => a.time - b.time);
  marks.api.setMarkers(out);
  ctx.changed();
}

/* ── lines and names ─────────────────────────────────────────────────── */

const won = (tr) => (tr.pnl != null ? tr.pnl >= 0 : (tr.side === "short" ? tr.exitPrice <= tr.entryPrice : tr.exitPrice >= tr.entryPrice));

// paintTradeLines joins each closed trade's entry and exit on the chart's
// canvas, and notes where the arrows are for tradeTipAt.
export function paintTradeLines(cx) {
  hits = [];
  if (!ctx || !tradesOn()) return;
  const series = ctx.series(), ts = ctx.timeScale();
  const bars = ctx.bars();
  const tf = ctx.barSeconds();
  const c = ctx.colors();
  const at = (iso, px) => {
    const i = barAt(bars, unix(iso), tf);
    if (i === null) return null;
    const x = logicalToX(ts, i), y = series.priceToCoordinate(px);
    return x === null || y === null ? null : { x, y };
  };
  cx.save();
  cx.lineWidth = 1;
  cx.setLineDash([4, 3]);
  for (const tr of shown()) {
    const long = tr.side !== "short";
    const a = at(tr.entryTime, tr.entryPrice);
    if (a) hits.push({ ...a, buy: long, tr });
    if (!tr.exitTime) continue;
    const b = at(tr.exitTime, tr.exitPrice);
    if (b) hits.push({ ...b, buy: !long, tr });
    if (!a || !b) continue;
    cx.strokeStyle = won(tr) ? c.up : c.down;
    cx.globalAlpha = 0.8;
    cx.beginPath();
    cx.moveTo(a.x, a.y);
    cx.lineTo(b.x, b.y);
    cx.stroke();
    hits.push({ x0: a.x, y0: a.y, x1: b.x, y1: b.y, tr });
  }
  cx.restore();
}

// Arrows hang off the price: a buy's below it, a sell's above, about a
// marker's height long.
const ARROW = 18, NEAR = 4;

function onSegment(h, x, y) {
  const dx = h.x1 - h.x0, dy = h.y1 - h.y0;
  const len = dx * dx + dy * dy;
  const t = len ? Math.max(0, Math.min(1, ((x - h.x0) * dx + (y - h.y0) * dy) / len)) : 0;
  return Math.hypot(x - (h.x0 + t * dx), y - (h.y0 + t * dy)) <= NEAR;
}

function hitAt(x, y) {
  const arrow = hits.find((h) => h.x !== undefined && Math.abs(x - h.x) <= 7
    && (h.buy ? y >= h.y - 2 && y <= h.y + ARROW : y <= h.y + 2 && y >= h.y - ARROW));
  return arrow || hits.find((h) => h.x0 !== undefined && onSegment(h, x, y)) || null;
}

const OUTCOME = { open: "Açık", target: "Hedef", stop: "Stop", manual: "Elle" };

// tradeName is the hover text: side, size and account; the prices; the
// result where there is one.
export function tradeName(tr) {
  const fmt = ctx?.price || String;
  const head = [tr.side === "short" ? "Short" : "Long"];
  if (tr.lots > 0) head.push(`${+tr.lots.toFixed(4)} lot`);
  const where = tr.source === "demo" ? "Demo" : tr.account;
  if (where) head.push(where);
  const lines = [head.join(" · ")];
  lines.push(tr.exitTime ? `${fmt(tr.entryPrice)} → ${fmt(tr.exitPrice)}` : `Giriş ${fmt(tr.entryPrice)} · açık`);
  const res = [];
  if (tr.exitTime && tr.pnl != null) res.push(`${tr.pnl >= 0 ? "+" : "−"}${money(Math.abs(tr.pnl))} $`);
  if (tr.r != null) res.push(`${tr.r >= 0 ? "+" : "−"}${Math.abs(tr.r).toFixed(2)}R`);
  if (tr.exitTime && tr.outcome) res.push(OUTCOME[tr.outcome] || tr.outcome);
  if (res.length) lines.push(res.join(" · "));
  return lines.join("\n");
}

export function tradeTipAt(x, y) {
  const h = hitAt(x, y);
  return h ? tradeName(h.tr) : "";
}
