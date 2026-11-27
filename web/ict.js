// ChartGo's ICT layer: one view, no switches. The ICT objects nearest price,
// each drawn only where it is what ICT calls it (internal/ict/REFERANS.md):
// the gaps with their consequent encroachment, the liquidity ICT names (equal
// and intermediate highs and lows) and today's sweeps of it, the latest
// market structure shift — liquidity run, then a displaced close through the
// swing the run started from — and break of structure, the order blocks'
// open and mean threshold, and from the hour up the optimal trade entry.
//
// Drawn as TradingView draws an indicator: thin and faint, one of each kind
// a side, their names past the newest bar where the candles are not, and the
// reading itself as a row in the legend.
//
// Found by the server (internal/ict); nothing here is stored or editable. It
// is a reading, redone at every bar close and replay step, and only exists
// while ChartGo is open.
//
//   deno run --allow-read web/tests/ict_test.js

import { el, api, css, svg, ICON } from "./core.js";
import { logicalToX } from "./coords.js";
import { labelBoard, coverOver, nameColumn } from "./labels.js";

/* ── preferences ────────────────────────────────────────────────────── */

export const OPTION_DEFAULTS = { swing: 5, equalAtr: 0.1, minGapAtr: 0.1, displaceAtr: 1, htfSwing: 3 };
export const OPTION_RANGES = {
  swing: [2, 20, 1], equalAtr: [0.02, 0.5, 0.01], minGapAtr: [0.01, 1, 0.01], displaceAtr: [0.3, 3, 0.1], htfSwing: [1, 10, 1],
};

export const DEFAULTS = {
  opts: { ...OPTION_DEFAULTS },
  // The eye on the legend row: the reading stays, its drawings go.
  hidden: false,
};

const STORE = "ict.v3";

export function readPrefs(raw) {
  let saved = raw;
  if (saved === undefined) {
    try {
      saved = JSON.parse(localStorage.getItem(STORE) || "null")
        ?? JSON.parse(localStorage.getItem("ict.v2") || "null")
        ?? JSON.parse(localStorage.getItem("ict.v1") || "null");
    } catch { saved = null; }
  }
  const p = structuredClone(DEFAULTS);
  if (!saved || typeof saved !== "object") return p;
  if (typeof saved.hidden === "boolean") p.hidden = saved.hidden;
  for (const [k, [lo, hi]] of Object.entries(OPTION_RANGES)) {
    const v = Number(saved.opts?.[k]);
    if (Number.isFinite(v) && v >= lo && v <= hi) p.opts[k] = v;
  }
  return p;
}

/* ── what to draw ───────────────────────────────────────────────────── */

const ARROW = { up: "↑", down: "↓" };
// HOUR_UP are the timeframes the optimal trade entry is drawn on: below the
// hour it measured no better than chance.
const HOUR_UP = new Set(["1h", "2h", "4h", "1d", "1w", "1M"]);

// since is where today begins for the reading: the open of the bias candle
// still forming, or a day before the reading's moment.
export function since(data) {
  const top = data.bias || data.setup;
  return top?.forming?.start ?? (data.at || 0) - 86400;
}

// shapes turns a reading into the things to draw, in time and price; the
// painter only maps them to pixels. One of each kind a side of price: the
// next one is the one price meets, and two of each made a chart nobody could
// read at a glance.
export function shapes(data) {
  const out = { boxes: [], lines: [], marks: [], breaks: [], blocks: [], entries: [] };
  if (!data) return out;
  const price = data.price;
  const today = since(data);

  // The open gap nearest price on each side; a gap's consequent
  // encroachment, its middle, is the line ICT reads it by.
  const gaps = [];
  for (const g of data.gaps || []) {
    if (g.state === "open") gaps.push({ kind: "fvg", dir: g.dir, top: g.top, bottom: g.bottom, ce: (g.top + g.bottom) / 2, start: g.start, label: "FVG" });
    if (g.inversion && !g.inversion.end) {
      gaps.push({ kind: "ifvg", dir: g.dir === "up" ? "down" : "up", top: g.top, bottom: g.bottom, start: g.inversion.at, label: "IFVG" });
    }
  }
  const dist = (b) => (price >= b.bottom && price <= b.top ? 0 : Math.min(Math.abs(price - b.top), Math.abs(price - b.bottom)));
  const above = gaps.filter((b) => b.bottom > price).sort((a, b) => dist(a) - dist(b)).slice(0, 1);
  const below = gaps.filter((b) => b.bottom <= price).sort((a, b) => dist(a) - dist(b)).slice(0, 1);
  out.boxes.push(...above, ...below);

  // The liquidity ICT names, untaken, the nearest on each side of price — an
  // equal high that is also the intermediate high is one line with both
  // names — and today's sweeps of it.
  const liq = data.liquidity || [];
  const merged = new Map();
  for (const l of liq.filter((x) => !x.takenAt)) {
    const k = `${l.side}@${l.price}`;
    const m = merged.get(k);
    if (m) {
      if (!m.label.includes(l.kind)) m.label += ` · ${l.kind}`;
      if (l.points.length > m.points.length) m.points = l.points;
      m.start = Math.min(m.start, l.points[0]);
    } else {
      merged.set(k, { side: l.side, price: l.price, start: l.points[0], points: l.points, label: l.kind });
    }
  }
  const open = [...merged.values()];
  const up = open.filter((l) => l.price > price).sort((a, b) => a.price - b.price).slice(0, 1);
  const dn = open.filter((l) => l.price <= price).sort((a, b) => b.price - a.price).slice(0, 1);
  out.lines.push(...up, ...dn);
  // One bar sweeping two levels on a side — an equal high that is also the
  // intermediate high — is one mark with both names, at the outermost level.
  const swept = new Map();
  for (const l of liq.filter((x) => x.swept && x.takenAt >= today)) {
    const k = `${l.side}@${l.takenAt}`;
    const m = swept.get(k);
    if (!m) {
      swept.set(k, { side: l.side, price: l.price, start: l.points[0], at: l.takenAt, reach: l.reach, label: l.kind });
      continue;
    }
    if (!m.label.includes(l.kind)) m.label += ` · ${l.kind}`;
    if (l.side === "bsl" ? l.price > m.price : l.price < m.price) m.price = l.price;
    m.start = Math.min(m.start, l.points[0]);
  }
  out.marks.push(...[...swept.values()].sort((a, b) => a.at - b.at).slice(-2));

  // The latest market structure shift — liquidity run, then a displaced close
  // through the swing the run began from — and the latest break of structure.
  const mss = (data.mss || []).at(-1);
  if (mss) out.breaks.push({ kind: "mss", dir: mss.dir, price: mss.level, from: mss.from, at: mss.at, strong: true, took: mss.took, label: "MSS" });
  const bos = (data.breaks || []).filter((x) => x.kind === "bos").at(-1);
  if (bos) out.breaks.push({ ...bos, label: "BOS" });

  // The order blocks still standing nearest price, one each side, by their
  // open: the open and the mean threshold are what ICT trades them by.
  const obs = data.orderBlocks || [];
  const near = (b) => Math.abs(b.open - price);
  for (const side of [obs.filter((b) => b.open > price), obs.filter((b) => b.open <= price)]) {
    const b = side.sort((a, c) => near(a) - near(c))[0];
    if (b) out.blocks.push({ dir: b.dir, open: b.open, mt: b.mt, start: b.from });
  }

  // The optimal trade entry of the latest displaced leg, while it stands.
  const ote = (data.ote || []).at(-1);
  if (ote) out.entries.push({ dir: ote.dir, top: ote.top, bottom: ote.bottom, start: ote.from });
  return out;
}

/* ── the legend row ─────────────────────────────────────────────────── */

const DIR_NAME = { up: "Yükseliş", down: "Düşüş" };

// summary is what the reading says at a moment (Unix seconds): the
// direction, the break that set it, where price sits in the range, the level
// that turns it, and how long until the candles it is read on close.
export function summary(data, now) {
  if (!data) return null;
  const d = data.direction || {};
  const top = data.bias || data.setup;
  const m = { dir: d.used || "", frame: d.frame || "", turn: null, zone: "", invalid: null, closes: [] };
  // The direction frame's latest break of its own swings: what turned it, or
  // kept it. Not a market structure shift in ICT's sense — no raid is asked.
  const b = top?.breaks?.at(-1);
  if (b) m.turn = { text: `${top.frame} kırılım ${ARROW[b.dir]}`, at: b.at };
  if (d.zone) m.zone = `${d.zone} ${Math.round((d.position || 0) * 100)}%`;
  if (data.invalid && m.dir) m.invalid = { price: data.invalid.price, side: m.dir === "up" ? "altında" : "üstünde" };
  for (const r of [data.setup, data.bias]) {
    if (r?.forming && r.forming.end > now) m.closes.push({ frame: r.frame, left: r.forming.end - now });
  }
  return m;
}

// summaryLine is the row's value: the direction, its frame and where price
// sits in the range — what a glance needs; the rest is in its tooltip.
export function summaryLine(m) {
  if (!m) return "";
  return [`${m.dir ? ARROW[m.dir] : "–"} ${m.frame}`.trim(), m.zone].filter(Boolean).join(" · ");
}

// summaryText is the whole reading, a line a part, for the row's tooltip.
//   when (t) => a moment as the chart writes it
//   fmt  (v) => a price as the chart writes it
export function summaryText(m, when, fmt) {
  if (!m) return "";
  const lines = [`Yön: ${m.dir ? `${ARROW[m.dir]} ${DIR_NAME[m.dir]}` : "yok"}${m.frame ? ` · ${m.frame}` : ""}`];
  const why = [m.turn && `${m.turn.text} · ${when(m.turn.at)}`, m.zone].filter(Boolean);
  if (why.length) lines.push(`Neden: ${why.join(" · ")}`);
  if (m.invalid) lines.push(`Geçersiz: ${fmt(m.invalid.price)} ${m.invalid.side} ${m.frame} kapanışı`);
  if (m.closes.length) lines.push(`Kapanış: ${m.closes.map((c) => `${c.frame} ${countdown(c.left)}`).join(" · ")}`);
  return lines.join("\n");
}

// countdown writes a span of seconds as the row does: 2 sa 14 dk, 23 dk.
export function countdown(secs) {
  const min = Math.floor(secs / 60);
  if (min < 1) return "<1 dk";
  const d = Math.floor(min / 1440), h = Math.floor((min % 1440) / 60), mm = min % 60;
  if (d) return `${d} g ${h} sa`;
  return h ? `${h} sa ${mm} dk` : `${mm} dk`;
}

/* ── state ──────────────────────────────────────────────────────────── */

const S = {
  prefs: readPrefs(),
  active: false,   // ChartGo is open
  symbol: null,
  interval: null,
  data: null,
  replayAt: null,
  seq: 0,
  timer: 0,
  replayTimer: 0,
  clock: 0,        // the tooltip's countdown
  lastLoad: 0,
  error: "",
  host: null,      // the legend's ICT row
  sum: null,       // the row's value, whose tooltip the clock keeps current
  env: null,
  flush: null,     // the frame's labels, written by paintICTLabels
  painted: { boxes: 0, lines: 0, marks: 0, breaks: 0, blocks: 0, entries: 0, labels: 0, dropped: 0 }, // for the browser tests
};

function savePrefs() {
  try { localStorage.setItem(STORE, JSON.stringify(S.prefs)); } catch { /* a preference */ }
}

// current is the reading when it is the chart's: a symbol or timeframe
// change leaves the last one in place until the next arrives.
const current = () => (S.data && S.data.symbol === S.env.symbol() && S.data.interval === S.env.interval() ? S.data : null);

// initICT wires the layer to the main chart.
//   host        the legend element the ICT row goes in
//   symbol      () => the chart's symbol
//   interval    () => the chart's timeframe
//   redraw      () => repaint the chart's overlay
//   fmt         (v) => a price as the chart writes it
//   openPanel / closePanel  the indicator set's single floating panel
export function initICT(env) {
  S.env = env;
  S.host = env.host;
  document.addEventListener("chart-symbol", () => {
    S.replayAt = null;
    if (!S.active) return;
    if (env.symbol() !== S.symbol || env.interval() !== S.interval) {
      S.data = null;
      renderRow();
      env.redraw();
    }
    load();
  });
  renderRow();
}

// setICTActive is told when ChartGo opens and closes.
export function setICTActive(on) {
  S.active = on;
  clearTimeout(S.timer);
  clearInterval(S.clock);
  if (on) {
    load();
    S.clock = setInterval(() => { if (S.replayAt === null) retitle(); }, 30_000);
  } else {
    S.data = null;
    S.replayAt = null;
  }
  renderRow();
  S.env?.redraw();
}

const load = async () => {
  clearTimeout(S.timer);
  if (!S.active || !S.env) return;
  const symbol = S.env.symbol(), interval = S.env.interval();
  if (!symbol || !interval) return;
  const seq = ++S.seq;
  const o = S.prefs.opts;
  const q = new URLSearchParams({ symbol, interval, swing: o.swing, eq: o.equalAtr, gap: o.minGapAtr, disp: o.displaceAtr, htf: o.htfSwing, smt: "off" });
  if (S.replayAt !== null) q.set("at", String(S.replayAt));
  S.lastLoad = Date.now();
  let res;
  try {
    res = await api(`/api/ict?${q}`);
  } catch (err) {
    if (seq !== S.seq) return;
    S.error = err.message || "okunamadı";
    renderRow();
    return;
  }
  if (seq !== S.seq || !S.active || res.symbol !== S.env.symbol() || res.interval !== S.env.interval()) return;
  S.error = "";
  S.data = res;
  S.symbol = res.symbol;
  S.interval = res.interval;
  renderRow();
  S.env.redraw();
};

// ictBarClosed is told when a new bar opened on the chart: the one before it
// has closed, and that is when the reading can change. The source needs a
// moment to settle the bar it just closed; second bars are read at most every
// five seconds.
export function ictBarClosed() {
  if (!S.active || S.replayAt !== null) return;
  clearTimeout(S.timer);
  const wait = Math.max(1500, 5000 - (Date.now() - S.lastLoad));
  S.timer = setTimeout(load, wait);
}

// ictReplay follows the replay cursor, as the key levels do.
export function ictReplay(at) {
  clearTimeout(S.replayTimer);
  if (at === null) {
    if (S.replayAt === null) return;
    S.replayAt = null;
    load();
    return;
  }
  S.replayAt = at;
  if (S.active) S.replayTimer = setTimeout(load, 250);
}

/* ── painting ───────────────────────────────────────────────────────── */

// placeLabel finds where a label's box r can go without covering one placed
// before it: where it is, or moved up or down by step, once or twice. It
// keeps the box it took and returns the move — null when every place
// collides, and the label is better left out than written over another.
export function placeLabel(taken, r, step) {
  for (const dy of [0, -step, step, -2 * step, 2 * step]) {
    const b = { x0: r.x0, x1: r.x1, y0: r.y0 + dy, y1: r.y1 + dy };
    if (!taken.some((t) => b.x0 < t.x1 && t.x0 < b.x1 && b.y0 < t.y1 && t.y0 < b.y1)) {
      taken.push(b);
      return dy;
    }
  }
  return null;
}

// Label priorities: what is placed first keeps its spot.
const PRIO = { break: 0, sweep: 1, liquidity: 2, block: 3, gap: 4, ote: 5 };

// paintICT draws the reading under the drawings and over the session boxes.
//   view.ts, view.series, view.logicalFromTime, view.font
//   view.lastIndex  the newest bar on screen (replay-aware)
export function paintICT(ctx, env, view) {
  S.painted = { boxes: 0, lines: 0, marks: 0, breaks: 0, blocks: 0, entries: 0, labels: 0, dropped: 0 };
  S.flush = null;
  if (!S.active || S.prefs.hidden || !S.env || !current()) return;
  const sh = shapes(S.data);
  const ts = view.ts;
  const paneW = ts.width ? ts.width() : env.w;
  const bottom = env.h - (ts.height ? ts.height() : 26);
  const lx = (t) => logicalToX(ts, view.logicalFromTime(t));
  const left = (t) => logicalToX(ts, view.logicalFromTime(t) - 0.5);
  const y = (p) => view.series.priceToCoordinate(p);
  const up = css("--up"), down = css("--down"), liq = css("--ict-liq"), sweep = css("--ict-sweep");
  const bg = css("--chart-bg");
  // Live objects run past the newest bar up to their names, which stand in
  // the key levels' column (labels.js): the candles stay clear.
  const names = nameColumn(logicalToX(ts, view.lastIndex), ts.options?.().barSpacing || 8, paneW);
  const now = Math.min(paneW, names - 5);
  const visible = (x0, x1) => x1 >= 0 && x0 <= paneW;
  const font = (px, weight = 500) => `${weight} ${px}px ${view.font}`;
  const halo = (text, x, yy) => {
    ctx.lineJoin = "round";
    ctx.lineWidth = 3;
    ctx.strokeStyle = bg;
    ctx.strokeText(text, x, yy);
    ctx.fillText(text, x, yy);
  };
  // Labels are written last, over every shape, in PRIO order (see below).
  const labels = [];
  const label = (text, x, yy, o) => labels.push({ text, x, y: yy, align: "left", base: "middle", px: 10, weight: 600, ...o });
  // A live object's name, at its right end.
  const tag = (text, yy, o) => label(text, names, Math.max(7, Math.min(bottom - 7, yy)), { end: true, ...o });

  // Gaps: faint boxes in the direction's colour up to the newest bar, the
  // consequent encroachment dotted across. An inverted gap keeps a dashed
  // frame: the same box, read the other way.
  for (const b of sh.boxes) {
    const x0 = left(b.start);
    if (x0 === null || !visible(x0, now)) continue;
    const yt = y(b.top), yb = y(b.bottom);
    if (yt === null || yb === null || Math.max(yt, yb) < 0 || Math.min(yt, yb) > bottom) continue;
    const color = b.dir === "up" ? up : down;
    const top = Math.min(yt, yb), h = Math.max(1, Math.abs(yb - yt));
    const L = Math.max(0, x0), R = now;
    ctx.fillStyle = color + "1f";
    ctx.fillRect(L, top, R - L, h);
    ctx.lineWidth = 1;
    if (b.kind === "ifvg") {
      ctx.strokeStyle = color + "66";
      ctx.setLineDash([4, 3]);
      ctx.strokeRect(Math.round(L) + 0.5, Math.round(top) + 0.5, Math.round(R - L) - 1, Math.round(h) - 1);
    }
    const yc = b.ce === undefined ? null : y(b.ce);
    if (yc !== null && h >= 6) {
      const py = Math.round(yc) + 0.5;
      ctx.strokeStyle = color + "80";
      ctx.setLineDash([2, 3]);
      ctx.beginPath(); ctx.moveTo(L, py); ctx.lineTo(R, py); ctx.stroke();
    }
    ctx.setLineDash([]);
    tag(b.label, top + h / 2, { color, prio: PRIO.gap });
    S.painted.boxes++;
  }

  // Liquidity: a dashed line from the swing that holds it.
  for (const l of sh.lines) {
    const x0 = lx(l.start);
    const yy = y(l.price);
    if (x0 === null || yy === null || !visible(x0, now) || yy < -4 || yy > bottom + 4) continue;
    const py = Math.round(yy) + 0.5;
    ctx.strokeStyle = liq + "99";
    ctx.lineWidth = 1;
    ctx.setLineDash([4, 4]);
    ctx.beginPath(); ctx.moveTo(Math.max(0, x0), py); ctx.lineTo(now, py); ctx.stroke();
    ctx.setLineDash([]);
    if (l.points.length > 1) {
      ctx.fillStyle = liq;
      for (const t of l.points) {
        const px = lx(t);
        if (px === null || px < 0 || px > paneW) continue;
        ctx.beginPath(); ctx.arc(px, py, 2, 0, Math.PI * 2); ctx.fill();
      }
    }
    tag(l.label, py, { color: liq, prio: PRIO.liquidity });
    S.painted.lines++;
  }

  // Sweeps: the taken level up to the bar that took it, a cross on the wick.
  for (const m of sh.marks) {
    const x0 = lx(m.start), xa = lx(m.at);
    const yp = y(m.price), yr = y(m.reach);
    if (x0 === null || xa === null || yp === null || yr === null || !visible(Math.min(x0, xa), xa)) continue;
    const py = Math.round(yp) + 0.5;
    ctx.strokeStyle = sweep + "80";
    ctx.lineWidth = 1;
    ctx.setLineDash([2, 3]);
    ctx.beginPath(); ctx.moveTo(Math.max(0, x0), py); ctx.lineTo(xa, py); ctx.stroke();
    ctx.setLineDash([]);
    cross(ctx, xa, yr, sweep);
    label(m.label, xa, m.side === "bsl" ? yr - 6 : yr + 6, { px: 9.5, color: sweep, align: "center", base: m.side === "bsl" ? "bottom" : "top", prio: PRIO.sweep });
    S.painted.marks++;
  }

  // Breaks: from the swing broken to the bar that closed through it.
  for (const b of sh.breaks) {
    const x0 = lx(b.from), x1 = lx(b.at);
    const yy = y(b.price);
    if (x0 === null || x1 === null || yy === null || !visible(x0, x1) || yy < -4 || yy > bottom + 4) continue;
    const color = b.dir === "up" ? up : down;
    const py = Math.round(yy) + 0.5;
    ctx.strokeStyle = color + (b.strong ? "d9" : "80");
    ctx.lineWidth = b.strong ? 1.5 : 1;
    ctx.setLineDash(b.strong ? [] : [4, 3]);
    ctx.beginPath(); ctx.moveTo(x0, py); ctx.lineTo(x1, py); ctx.stroke();
    ctx.setLineDash([]);
    label(b.label, (x0 + x1) / 2, b.dir === "up" ? py - 2 : py + 2, {
      color, weight: b.kind === "mss" ? 700 : 600, align: "center", base: b.dir === "up" ? "bottom" : "top", prio: PRIO.break,
    });
    S.painted.breaks++;
  }

  // Order blocks: from the run's first candle to the newest bar, its open as
  // a line and its mean threshold dashed — the two levels ICT trades it by.
  for (const b of sh.blocks) {
    const x0 = left(b.start);
    const yo = y(b.open), ym = y(b.mt);
    if (x0 === null || yo === null || ym === null || !visible(x0, now)) continue;
    if (Math.max(yo, ym) < -4 || Math.min(yo, ym) > bottom + 4) continue;
    const color = b.dir === "up" ? up : down;
    const L = Math.max(0, x0);
    ctx.lineWidth = 1;
    for (const [yy, dash, name] of [[yo, [], "OB"], [ym, [4, 3], "MT"]]) {
      const py = Math.round(yy) + 0.5;
      ctx.strokeStyle = color + (name === "OB" ? "b3" : "80");
      ctx.setLineDash(dash);
      ctx.beginPath(); ctx.moveTo(L, py); ctx.lineTo(now, py); ctx.stroke();
      ctx.setLineDash([]);
      tag(name, py, { px: 9.5, weight: 700, color, prio: PRIO.block });
    }
    S.painted.blocks++;
  }

  // The optimal trade entry: 62–79% back into the latest displaced leg, a
  // faint band from the leg's end on.
  for (const e of sh.entries) {
    const x0 = left(e.start);
    const yt = y(e.top), yb = y(e.bottom);
    if (x0 === null || yt === null || yb === null || !visible(x0, now)) continue;
    if (Math.max(yt, yb) < 0 || Math.min(yt, yb) > bottom) continue;
    const color = e.dir === "up" ? up : down;
    const top = Math.min(yt, yb), h = Math.max(1, Math.abs(yb - yt));
    const L = Math.max(0, x0);
    ctx.fillStyle = color + "0f";
    ctx.fillRect(L, top, now - L, h);
    ctx.strokeStyle = color + "4d";
    ctx.lineWidth = 1;
    ctx.setLineDash([6, 4]);
    ctx.strokeRect(Math.round(L) + 0.5, Math.round(top) + 0.5, Math.round(now - L) - 1, Math.round(h) - 1);
    ctx.setLineDash([]);
    tag("OTE", top + h / 2, { color, prio: PRIO.ote });
    S.painted.entries++;
  }

  // Labels last, over every shape and after the key levels have written
  // theirs (paintICTLabels): the more important first, each moved off the
  // names already on the chart, or left out where there is no room — two
  // names on one spot read as neither. A name past the newest bar that would
  // run into the price axis — the newest bar scrolled off, or no room after
  // it — goes back against the axis instead, and one the session table would
  // cover steps out to its left, as the key levels' do.
  S.flush = () => {
    const taken = labelBoard();
    for (const q of labels.sort((a, b) => a.prio - b.prio)) {
      ctx.font = font(q.px, q.weight);
      const w = ctx.measureText(q.text).width, h = q.px + 2;
      const y0 = q.base === "top" ? q.y : q.base === "bottom" ? q.y - h : q.y - h / 2;
      let x = q.x, align = q.align;
      if (q.end && x + w > paneW - 4) { x = paneW - 4; align = "right"; }
      const cover = q.end && coverOver({ x0: (align === "right" ? x - w : x) - 3, y0, x1: (align === "right" ? x : x + w) + 3, y1: y0 + h });
      if (cover) { x = cover.x0 - 8; align = "right"; }
      const x0 = align === "right" ? x - w : align === "center" ? x - w / 2 : x;
      // A little air either side: names that touch read as one.
      const dy = placeLabel(taken, { x0: x0 - 3, y0, x1: x0 + w + 3, y1: y0 + h }, h);
      if (dy === null) { S.painted.dropped++; continue; }
      ctx.fillStyle = q.color;
      ctx.textAlign = align;
      ctx.textBaseline = q.base;
      halo(q.text, x, q.y + dy);
      S.painted.labels++;
    }
    ctx.textAlign = "left";
  };
}

// paintICTLabels writes the layer's names, once the other layers have
// written theirs.
export function paintICTLabels() {
  const flush = S.flush;
  S.flush = null;
  flush?.();
}

function cross(ctx, x, yy, color) {
  const s = 3;
  ctx.strokeStyle = color;
  ctx.lineWidth = 1.25;
  ctx.beginPath();
  ctx.moveTo(x - s, yy - s); ctx.lineTo(x + s, yy + s);
  ctx.moveTo(x + s, yy - s); ctx.lineTo(x - s, yy + s);
  ctx.stroke();
}

/* ── the row ────────────────────────────────────────────────────────── */

// What the layer draws and how far it was measured, for the row's tooltip.
const ABOUT = "Her nesne ICT'nin tanımıyla çizilir. MSS: önce likidite alınmış, sonra kısa vadeli swing displacement'lı kapanışla kırılmış. Kriptoda ölçülen: PDH/PDL, ITH ve EQH değince çoğu zaman kırılır; CE ve OB'nin MT çizgisi zayıf destek/direnç verir.";

// renderRow writes the reading as an indicator's row in the legend: its
// name, which opens the settings; the direction, its frame and the range
// position in the direction's colour, with the whole reading in the tooltip;
// the eye and the gear under the pointer, as every row has them.
function renderRow() {
  const host = S.host;
  if (!host) return;
  S.sum = null;
  if (!S.active) { host.replaceChildren(); return; }
  const d = S.env ? current() : null;
  let value;
  if (S.error) value = el("span", { class: "ict-err", text: S.error });
  else if (!d) value = el("span", { class: "muted", text: "okunuyor…" });
  else {
    const m = summary(d, S.replayAt ?? Math.floor(Date.now() / 1000));
    value = S.sum = el("span", { class: `ict-sum ${m.dir}`, text: summaryLine(m) });
    retitle();
  }
  const act = (icon, title, fn) => el("button", {
    type: "button", class: "ind-act", title, "aria-label": `ICT: ${title}`,
    onclick: (ev) => { ev.stopPropagation(); fn(ev); },
  }, [svg(icon)]);
  const hidden = S.prefs.hidden;
  host.replaceChildren(el("div", { class: `ind-row${hidden ? " off" : ""}`, "data-ict": "" }, [
    el("button", { type: "button", class: "ind-name", text: "ICT", title: "ICT okuması — ayarlar", onclick: (ev) => openSettings(ev.currentTarget) }),
    el("span", { class: "ind-vals" }, [value]),
    el("span", { class: "ind-acts" }, [
      act(hidden ? ICON.eyeOff : ICON.eye, hidden ? "Göster" : "Gizle", () => setHidden(!hidden)),
      act(ICON.gear, "Ayarlar", (ev) => openSettings(ev.currentTarget.closest(".ind-row"))),
    ]),
  ]));
}

// retitle writes the whole reading into the row's tooltip; the countdowns in
// it run on between readings.
function retitle() {
  const d = S.env ? current() : null;
  if (!S.sum || !d) return;
  const nowSec = S.replayAt ?? Math.floor(Date.now() / 1000);
  const fmt = (v) => (S.env.fmt ? S.env.fmt(v) : String(v));
  const when = (t) => {
    const at = new Date(t * 1000), today = new Date(nowSec * 1000);
    const hm = at.toLocaleTimeString("tr-TR", { hour: "2-digit", minute: "2-digit" });
    return at.toDateString() === today.toDateString() ? hm : `${at.toLocaleDateString("tr-TR", { day: "numeric", month: "short" })} ${hm}`;
  };
  const drawn = `FVG · CE · EQH/EQL · ITH/ITL · MSS · BOS · OB/MT${HOUR_UP.has(d.interval) ? " · OTE" : ""}`;
  const lines = [summaryText(summary(d, nowSec), when, fmt)];
  if (d.replay) lines.push("Geri oynatılan anın okuması");
  lines.push("", `Çizilenler: ${drawn}`);
  if (d.ladder) lines.push(`Periyotlar: yön ${d.ladder.bias || d.ladder.setup} · grafik ${d.ladder.chart}`);
  lines.push(ABOUT);
  S.sum.title = lines.join("\n");
}

// setHidden puts the drawings away, or brings them back; the row stays.
function setHidden(on) {
  S.prefs.hidden = on;
  savePrefs();
  renderRow();
  S.env?.redraw();
}

/* ── settings ───────────────────────────────────────────────────────── */

const FIELDS = [
  { key: "swing", label: "BOS swing gücü", unit: "bar", hint: "BOS'un kırdığı tepe/dibin her iki yanında kaç bar daha alçak/yüksek olmalı. MSS, likidite, order block ve OTE ICT tanımıyla sabittir (3 mumluk swing)." },
  { key: "htfSwing", label: "Günlük swing", unit: "bar", hint: "Yönü veren günlük yapının swing gücü." },
  { key: "minGapAtr", label: "En küçük FVG", unit: "× ATR", hint: "Bundan küçük boşluklar gürültü sayılır, gösterilmez." },
  { key: "displaceAtr", label: "Hareket mumu", unit: "× ATR", hint: "BOS mumunun gövdesi en az bu kadarsa kırılım güçlü (displacement) sayılır, düz çizilir." },
];

function openSettings(anchor) {
  const close = S.env.closePanel;
  close();
  let timer = 0;
  const apply = () => {
    clearTimeout(timer);
    // Typing "15" passes through 1; the reading is redone once it settles.
    timer = setTimeout(() => { savePrefs(); load(); }, 300);
  };
  const grid = el("div", { class: "style-grid go-ict-grid" });
  for (const f of FIELDS) {
    const [lo, hi, step] = OPTION_RANGES[f.key];
    grid.append(el("label", { text: f.label, title: f.hint }));
    grid.append(el("span", { class: "go-ict-field" }, [
      el("input", {
        type: "number", min: lo, max: hi, step, value: S.prefs.opts[f.key], title: f.hint, "data-opt": f.key,
        oninput: (ev) => {
          const v = Number(ev.target.value);
          if (!Number.isFinite(v) || v < lo || v > hi) return;
          S.prefs.opts[f.key] = v;
          apply();
        },
      }),
      el("span", { class: "muted", text: f.unit }),
    ]));
  }
  const panel = el("div", { class: "popover ind-settings go-ict-settings" }, [
    el("div", { class: "pop-head" }, [el("span", { text: "ICT okuması" }), el("button", { type: "button", class: "ghost", text: "✕", "aria-label": "Kapat", onclick: close })]),
    el("div", {
      class: "pop-sub muted",
      text: "Hepsi yalnız kapanmış barlardan okunur ve sonradan değişmez. MSS, EQH/ITH, order block ve OTE ICT'nin tanımıyla sabittir; bu ayarlar FVG, BOS ve yönü etkiler.",
    }),
    grid,
    el("div", { class: "ind-set-foot" }, [
      el("button", {
        type: "button", class: "ghost", text: "Varsayılan",
        onclick: () => {
          S.prefs.opts = { ...OPTION_DEFAULTS };
          savePrefs();
          load();
          openSettings(anchor);
        },
      }),
    ]),
  ]);
  S.env.openPanel(panel, anchor);
}

// For tests and the console.
export const _ict = { S, load, renderRow };
