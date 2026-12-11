// Trade marks: the account's trades on the chart's symbol — the journal's,
// the demo account's closed ones among them — as arrows on the chart: a buy ↑
// under the price it filled at, a sell ↓ over it, and the exit the other way.
// Each sits on the bar its time falls in; one outside the loaded bars, or
// after the replay cursor, is not drawn.
//
// The chart hands over what the marks read (attachTradeMarks), and repaints
// them whenever its bars change (paintTradeMarks).

import { api } from "./core.js";

const KEY = "trade-marks";
const LWC = window.LightweightCharts;

let ctx = null; // { symbol, series, bars, barSeconds, colors, changed }
let trades = { symbol: "", list: [] };
let marks = null; // { series, api }: the markers belong to one series
let reload = null;

export const tradesOn = () => localStorage.getItem(KEY) !== "0";

export function attachTradeMarks(c) {
  ctx = c;
}

const shown = () => (ctx && trades.symbol === ctx.symbol() ? trades.list : []);

export function setTradeMarks(on) {
  try { localStorage.setItem(KEY, on ? "1" : "0"); } catch { /* a preference */ }
  paintTradeMarks();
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
