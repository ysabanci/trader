// ChartGo's ICT layer: one view, no switches. The ICT objects nearest price,
// each drawn only where it is what ICT calls it (internal/ict/REFERANS.md):
// the gaps with their consequent encroachment, the liquidity ICT names (equal
// and intermediate highs and lows) and today's sweeps of it, the latest
// market structure shift — liquidity run, then a displaced close through the
// swing the run started from — and break of structure, the order blocks'
// open and mean threshold, and from the hour up the optimal trade entry.
//
// Found by the server (internal/ict); nothing here is stored or editable. It
// is a reading, redone at every bar close and replay step, and only exists
// while ChartGo is open.
//
//   deno run --allow-read web/tests/ict_test.js

import { el, api, css, onTheme } from "./core.js";
import { logicalToX } from "./coords.js";
import { labelBoard } from "./labels.js";

/* ── preferences ────────────────────────────────────────────────────── */

export const OPTION_DEFAULTS = { swing: 5, equalAtr: 0.1, minGapAtr: 0.1, displaceAtr: 1, htfSwing: 3 };
export const OPTION_RANGES = {
  swing: [2, 20, 1], equalAtr: [0.02, 0.5, 0.01], minGapAtr: [0.01, 1, 0.01], displaceAtr: [0.3, 3, 0.1], htfSwing: [1, 10, 1],
};

export const DEFAULTS = {
  opts: { ...OPTION_DEFAULTS },
  // The card opens folded to one line: unfolded it covers the newest bars
  // under the session table, which is where the eye needs to be.
  card: false,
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
  if (typeof saved.card === "boolean") p.card = saved.card;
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
// painter only maps them to pixels.
export function shapes(data) {
  const out = { boxes: [], lines: [], marks: [], breaks: [], blocks: [], entries: [] };
  if (!data) return out;
  const price = data.price;
  const today = since(data);

  // The open gaps nearest price, two each side; a gap's consequent
  // encroachment, its middle, is the line ICT reads it by.
  const gaps = [];
  for (const g of data.gaps || []) {
    if (g.state === "open") gaps.push({ kind: "fvg", dir: g.dir, top: g.top, bottom: g.bottom, ce: (g.top + g.bottom) / 2, start: g.start, label: "FVG" });
    if (g.inversion && !g.inversion.end) {
      gaps.push({ kind: "ifvg", dir: g.dir === "up" ? "down" : "up", top: g.top, bottom: g.bottom, start: g.inversion.at, label: "IFVG" });
    }
  }
  const dist = (b) => (price >= b.bottom && price <= b.top ? 0 : Math.min(Math.abs(price - b.top), Math.abs(price - b.bottom)));
  const above = gaps.filter((b) => b.bottom > price).sort((a, b) => dist(a) - dist(b)).slice(0, 2);
  const below = gaps.filter((b) => b.bottom <= price).sort((a, b) => dist(a) - dist(b)).slice(0, 2);
  out.boxes.push(...above, ...below);

  // The liquidity ICT names, untaken, two each side of price — an equal high
  // that is also the intermediate high is one line with both names — and
  // today's sweeps of it.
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
  const up = open.filter((l) => l.price > price).sort((a, b) => a.price - b.price).slice(0, 2);
  const dn = open.filter((l) => l.price <= price).sort((a, b) => b.price - a.price).slice(0, 2);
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
  out.marks.push(...[...swept.values()].sort((a, b) => a.at - b.at).slice(-3));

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

/* ── the card ───────────────────────────────────────────────────────── */

// cardModel is what the reading card says at a moment (Unix seconds): the
// direction and why, the level that turns it, and how long until the candles
// it is read on close.
export function cardModel(data, now) {
  if (!data) return null;
  const d = data.direction || {};
  const top = data.bias || data.setup;
  const m = { dir: d.used || "", frame: d.frame || "", why: [], invalid: null, closes: [] };
  // The direction frame's latest break of its own swings: what turned it, or
  // kept it. Not a market structure shift in ICT's sense — no raid is asked.
  const b = top?.breaks?.at(-1);
  if (b) m.why.push({ text: `${top.frame} kırılım ${ARROW[b.dir]}`, at: b.at });
  if (d.zone) m.why.push({ text: `${d.zone} %${Math.round((d.position || 0) * 100)}` });
  if (data.invalid && m.dir) m.invalid = { price: data.invalid.price, side: m.dir === "up" ? "altında" : "üstünde" };
  for (const r of [data.setup, data.bias]) {
    if (r?.forming && r.forming.end > now) m.closes.push({ frame: r.frame, left: r.forming.end - now });
  }
  return m;
}

// cardLine is the card folded to one line.
export function cardLine(m) {
  if (!m) return "";
  return [`${m.dir ? ARROW[m.dir] : "–"} ${m.frame}`.trim(), ...m.why.map((r) => r.text)].join(" · ");
}

// countdown writes a span of seconds as the card does: 2 sa 14 dk, 23 dk.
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
  clock: 0,        // the card's countdown
  lastLoad: 0,
  error: "",
  host: null,      // the strip's ICT group
  card: null,      // the reading card
  env: null,
  flush: null,     // the frame's labels, written by paintICTLabels
  painted: { boxes: 0, lines: 0, marks: 0, breaks: 0, blocks: 0, entries: 0, labels: 0, dropped: 0 }, // for the browser tests
};

function savePrefs() {
  try { localStorage.setItem(STORE, JSON.stringify(S.prefs)); } catch { /* a preference */ }
}

// initICT wires the layer to the main chart.
//   host        the strip element the summary goes in
//   stage       the chart's stage element; the card goes in it
//   symbol      () => the chart's symbol
//   interval    () => the chart's timeframe
//   axisWidth   () => the price axis's width, so the card sits beside it
//   redraw      () => repaint the chart's overlay
//   fmt         (v) => a price as the chart writes it
//   openPanel / closePanel  the indicator set's single floating panel
export function initICT(env) {
  S.env = env;
  S.host = env.host;
  if (env.stage) {
    S.card = el("div", { class: "ict-card", hidden: true, "aria-label": "ICT okuma kartı" });
    env.stage.append(S.card);
    // The card sits under the session table when that is in the same corner.
    const ro = new ResizeObserver(() => placeCard());
    ro.observe(env.stage);
    const watch = () => {
      const kl = env.stage.querySelector(".kl-table");
      if (kl) { ro.observe(kl); new MutationObserver(() => placeCard()).observe(kl, { attributes: true }); } else setTimeout(watch, 1000);
    };
    watch();
  }
  document.addEventListener("chart-symbol", () => {
    S.replayAt = null;
    if (!S.active) return;
    if (env.symbol() !== S.symbol || env.interval() !== S.interval) {
      S.data = null;
      renderStrip();
      renderCard();
      env.redraw();
    }
    load();
  });
  onTheme(() => { renderStrip(); renderCard(); });
  renderStrip();
}

// setICTActive is told when ChartGo opens and closes.
export function setICTActive(on) {
  S.active = on;
  clearTimeout(S.timer);
  clearInterval(S.clock);
  if (on) {
    load();
    S.clock = setInterval(() => { if (S.replayAt === null) renderCard(); }, 30_000);
  } else {
    S.data = null;
    S.replayAt = null;
  }
  renderStrip();
  renderCard();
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
    renderStrip();
    return;
  }
  if (seq !== S.seq || !S.active || res.symbol !== S.env.symbol() || res.interval !== S.env.interval()) return;
  S.error = "";
  S.data = res;
  S.symbol = res.symbol;
  S.interval = res.interval;
  renderStrip();
  renderCard();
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
const PRIO = { break: 0, sweep: 1, liquidity: 2, block: 3, gap: 4, ce: 5, ote: 6 };

// paintICT draws the reading under the drawings and over the session boxes.
//   view.ts, view.series, view.logicalFromTime, view.font
//   view.lastIndex  the newest bar on screen (replay-aware)
export function paintICT(ctx, env, view) {
  S.painted = { boxes: 0, lines: 0, marks: 0, breaks: 0, blocks: 0, entries: 0, labels: 0, dropped: 0 };
  S.flush = null;
  if (!S.active || !S.data || S.data.symbol !== S.env.symbol() || S.data.interval !== S.env.interval()) return;
  const sh = shapes(S.data);
  const ts = view.ts;
  const paneW = ts.width ? ts.width() : env.w;
  const bottom = env.h - (ts.height ? ts.height() : 26);
  const lx = (t) => logicalToX(ts, view.logicalFromTime(t));
  const left = (t) => logicalToX(ts, view.logicalFromTime(t) - 0.5);
  const y = (p) => view.series.priceToCoordinate(p);
  const up = css("--up"), down = css("--down"), liq = css("--ict-liq"), sweep = css("--ict-sweep");
  const bg = css("--chart-bg");
  // Live objects run to just past the newest bar: the space to the right is
  // where the key levels write their names.
  const now = Math.min(paneW, logicalToX(ts, view.lastIndex + 1) ?? paneW);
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

  // Gaps: translucent boxes in the direction's colour to the right edge.
  for (const b of sh.boxes) {
    const x0 = left(b.start);
    if (x0 === null || !visible(x0, now)) continue;
    const yt = y(b.top), yb = y(b.bottom);
    if (yt === null || yb === null || Math.max(yt, yb) < 0 || Math.min(yt, yb) > bottom) continue;
    const color = b.dir === "up" ? up : down;
    const top = Math.min(yt, yb), h = Math.max(1, Math.abs(yb - yt));
    const L = Math.max(0, x0), R = now;
    ctx.fillStyle = color + "1c";
    ctx.fillRect(L, top, R - L, h);
    ctx.strokeStyle = color + "80";
    ctx.lineWidth = 1;
    ctx.setLineDash(b.kind === "ifvg" ? [4, 3] : []);
    ctx.strokeRect(Math.round(L) + 0.5, Math.round(top) + 0.5, Math.round(R - L) - 1, Math.round(h) - 1);
    ctx.setLineDash([]);
    // The consequent encroachment: the gap's middle, dotted across it.
    const yc = b.ce === undefined ? null : y(b.ce);
    if (yc !== null && h >= 6) {
      const py = Math.round(yc) + 0.5;
      ctx.strokeStyle = color + "b3";
      ctx.setLineDash([2, 3]);
      ctx.beginPath(); ctx.moveTo(L, py); ctx.lineTo(R, py); ctx.stroke();
      ctx.setLineDash([]);
      if (h >= 11 && R - L >= 70) label("CE", R - 3, py, { px: 9, color, align: "right", prio: PRIO.ce });
    }
    if (h >= 11 && R - L >= 34) label(b.label, L + 4, top + 1, { color, base: "top", prio: PRIO.gap });
    S.painted.boxes++;
  }

  // Liquidity: a dashed line from the swing that holds it, its name there.
  for (const l of sh.lines) {
    const x0 = lx(l.start);
    const yy = y(l.price);
    if (x0 === null || yy === null || !visible(x0, now) || yy < -4 || yy > bottom + 4) continue;
    const py = Math.round(yy) + 0.5;
    ctx.strokeStyle = liq + "b3";
    ctx.lineWidth = 1;
    ctx.setLineDash([5, 3]);
    ctx.beginPath(); ctx.moveTo(Math.max(0, x0), py); ctx.lineTo(now, py); ctx.stroke();
    ctx.setLineDash([]);
    if (l.points.length > 1) {
      ctx.fillStyle = liq;
      for (const t of l.points) {
        const px = lx(t);
        if (px === null || px < 0 || px > paneW) continue;
        ctx.beginPath(); ctx.arc(px, py, 2.5, 0, Math.PI * 2); ctx.fill();
      }
    }
    label(l.label, Math.max(0, x0) + 3, l.side === "bsl" ? py - 2 : py + 2, { color: liq, base: l.side === "bsl" ? "bottom" : "top", prio: PRIO.liquidity });
    S.painted.lines++;
  }

  // Sweeps: the taken level up to the bar that took it, a cross on the wick.
  for (const m of sh.marks) {
    const x0 = lx(m.start), xa = lx(m.at);
    const yp = y(m.price), yr = y(m.reach);
    if (x0 === null || xa === null || yp === null || yr === null || !visible(Math.min(x0, xa), xa)) continue;
    const py = Math.round(yp) + 0.5;
    ctx.strokeStyle = sweep + "99";
    ctx.lineWidth = 1;
    ctx.setLineDash([2, 3]);
    ctx.beginPath(); ctx.moveTo(Math.max(0, x0), py); ctx.lineTo(xa, py); ctx.stroke();
    ctx.setLineDash([]);
    cross(ctx, xa, yr, sweep);
    label(m.label, xa, m.side === "bsl" ? yr - 6 : yr + 6, { color: sweep, align: "center", base: m.side === "bsl" ? "bottom" : "top", prio: PRIO.sweep });
    S.painted.marks++;
  }

  // Breaks: from the swing broken to the bar that closed through it.
  for (const b of sh.breaks) {
    const x0 = lx(b.from), x1 = lx(b.at);
    const yy = y(b.price);
    if (x0 === null || x1 === null || yy === null || !visible(x0, x1) || yy < -4 || yy > bottom + 4) continue;
    const color = b.dir === "up" ? up : down;
    const py = Math.round(yy) + 0.5;
    ctx.strokeStyle = color + (b.strong ? "e6" : "99");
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
    for (const [yy, dash, name] of [[yo, [], "OB"], [ym, [5, 3], "MT"]]) {
      const py = Math.round(yy) + 0.5;
      ctx.strokeStyle = color + (name === "OB" ? "d9" : "a6");
      ctx.setLineDash(dash);
      ctx.beginPath(); ctx.moveTo(L, py); ctx.lineTo(now, py); ctx.stroke();
      ctx.setLineDash([]);
      // The name sits on the side away from the other line.
      const away = name === "OB" ? yo < ym : ym < yo;
      label(name, L + 3, away ? py - 2 : py + 2, { px: 9.5, weight: 700, color, base: away ? "bottom" : "top", prio: PRIO.block });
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
    ctx.fillStyle = color + "12";
    ctx.fillRect(L, top, now - L, h);
    ctx.strokeStyle = color + "66";
    ctx.lineWidth = 1;
    ctx.setLineDash([6, 4]);
    ctx.strokeRect(Math.round(L) + 0.5, Math.round(top) + 0.5, Math.round(now - L) - 1, Math.round(h) - 1);
    ctx.setLineDash([]);
    if (h >= 11 && now - L >= 34) label("OTE", L + 4, top + 1, { color, base: "top", prio: PRIO.ote });
    S.painted.entries++;
  }

  // Labels last, over every shape and after the key levels have written
  // theirs (paintICTLabels): the more important first, each moved off the
  // names already on the chart, or left out where there is no room — two
  // names on one spot read as neither.
  S.flush = () => {
    const taken = labelBoard();
    for (const q of labels.sort((a, b) => a.prio - b.prio)) {
      ctx.font = font(q.px, q.weight);
      const w = ctx.measureText(q.text).width, h = q.px + 2;
      const x0 = q.align === "right" ? q.x - w : q.align === "center" ? q.x - w / 2 : q.x;
      const y0 = q.base === "top" ? q.y : q.base === "bottom" ? q.y - h : q.y - h / 2;
      // A little air either side: names that touch read as one.
      const dy = placeLabel(taken, { x0: x0 - 3, y0, x1: x0 + w + 3, y1: y0 + h }, h);
      if (dy === null) { S.painted.dropped++; continue; }
      ctx.fillStyle = q.color;
      ctx.textAlign = q.align;
      ctx.textBaseline = q.base;
      halo(q.text, q.x, q.y + dy);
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
  const s = 3.5;
  ctx.strokeStyle = color;
  ctx.lineWidth = 1.5;
  ctx.beginPath();
  ctx.moveTo(x - s, yy - s); ctx.lineTo(x + s, yy + s);
  ctx.moveTo(x + s, yy - s); ctx.lineTo(x - s, yy + s);
  ctx.stroke();
}

/* ── the strip ──────────────────────────────────────────────────────── */

function renderStrip() {
  const host = S.host;
  if (!host) return;
  const d = S.data;
  let text = "", title = "";
  if (d) {
    // What the layer shows, as ICT names it; OTE only from the hour up.
    text = `FVG · CE · EQH/EQL · ITH/ITL · MSS · BOS · OB/MT${HOUR_UP.has(d.interval) ? " · OTE" : ""}`;
    title = "Her nesne ICT'nin tanımıyla çizilir. MSS: önce likidite alınmış, sonra kısa vadeli swing displacement'lı kapanışla kırılmış. Kriptoda ölçülen: PDH/PDL, ITH ve EQH değince çoğu zaman kırılır; CE ve OB'nin MT çizgisi zayıf destek/direnç verir.";
  }
  host.replaceChildren(
    el("span", {
      class: "go-ict-tag", text: "ICT",
      title: d?.ladder ? `Yön ${d.ladder.bias || d.ladder.setup} · grafik ${d.ladder.chart}${d.replay ? " · geri oynatılan an" : ""}` : "",
    }),
    ...(text ? [el("span", { class: "go-ict-rec", text, title })] : []),
    el("button", {
      type: "button", class: "go-ict-gear", title: "ICT ayarları", "aria-label": "ICT ayarları",
      onclick: (ev) => openSettings(ev.currentTarget),
    }, [gearIcon()]),
    ...(S.error ? [el("span", { class: "go-ict-err", text: S.error })] : []),
  );
}

function gearIcon() {
  const ns = "http://www.w3.org/2000/svg";
  const s = document.createElementNS(ns, "svg");
  s.setAttribute("viewBox", "0 0 24 24");
  s.setAttribute("fill", "none");
  s.setAttribute("stroke", "currentColor");
  s.setAttribute("stroke-width", "1.6");
  for (const d of ["M12 15a3 3 0 100-6 3 3 0 000 6z", "M19.4 15a1.7 1.7 0 00.3 1.8l.1.1a2 2 0 11-2.8 2.8l-.1-.1a1.7 1.7 0 00-1.8-.3 1.7 1.7 0 00-1 1.5V21a2 2 0 11-4 0v-.1a1.7 1.7 0 00-1.1-1.5 1.7 1.7 0 00-1.8.3l-.1.1a2 2 0 11-2.8-2.8l.1-.1a1.7 1.7 0 00.3-1.8 1.7 1.7 0 00-1.5-1H3a2 2 0 110-4h.1a1.7 1.7 0 001.5-1.1 1.7 1.7 0 00-.3-1.8l-.1-.1a2 2 0 112.8-2.8l.1.1a1.7 1.7 0 001.8.3H9a1.7 1.7 0 001-1.5V3a2 2 0 114 0v.1a1.7 1.7 0 001 1.5 1.7 1.7 0 001.8-.3l.1-.1a2 2 0 112.8 2.8l-.1.1a1.7 1.7 0 00-.3 1.8V9a1.7 1.7 0 001.5 1H21a2 2 0 110 4h-.1a1.7 1.7 0 00-1.5 1z"]) {
    const p = document.createElementNS(ns, "path");
    p.setAttribute("d", d);
    s.append(p);
  }
  return s;
}

/* ── the card ───────────────────────────────────────────────────────── */

const DIR_NAME = { up: "Yükseliş", down: "Düşüş" };

function placeCard() {
  const card = S.card;
  if (!card || card.hidden || !S.env) return;
  const axis = Math.round(S.env.axisWidth?.() || 0);
  let top = 8;
  const kl = S.env.stage.querySelector(".kl-table");
  // Under the session table when it holds the same corner.
  if (kl && !kl.hidden && kl.style.top) top = kl.offsetTop + kl.offsetHeight + 6;
  const style = { right: `${axis + 8}px`, top: `${top}px` };
  for (const [k, v] of Object.entries(style)) if (card.style[k] !== v) card.style[k] = v;
}

function renderCard() {
  const card = S.card;
  if (!card) return;
  if (!S.active || !S.data || S.data.symbol !== S.env.symbol() || S.data.interval !== S.env.interval()) { card.hidden = true; return; }
  const nowSec = S.replayAt ?? Math.floor(Date.now() / 1000);
  const m = cardModel(S.data, nowSec);
  const fmt = (v) => (S.env.fmt ? S.env.fmt(v) : String(v));
  const when = (t) => {
    const d = new Date(t * 1000), today = new Date(nowSec * 1000);
    const hm = d.toLocaleTimeString("tr-TR", { hour: "2-digit", minute: "2-digit" });
    return d.toDateString() === today.toDateString() ? hm : `${d.toLocaleDateString("tr-TR", { day: "numeric", month: "short" })} ${hm}`;
  };
  card.hidden = false;
  card.dataset.dir = m.dir || "none";
  card.classList.toggle("replay", !!S.data.replay);
  if (!S.prefs.card) {
    card.classList.add("folded");
    card.replaceChildren(el("button", {
      type: "button", class: "ict-card-pill", title: "Okuma kartını aç: yön, neden, geçersiz seviye",
      text: cardLine(m),
      onclick: () => { S.prefs.card = true; savePrefs(); renderCard(); },
    }));
    placeCard();
    return;
  }
  card.classList.remove("folded");
  const rows = [];
  const row = (label, kids, title) => rows.push(el("div", { class: "ict-row", title: title || null }, [el("span", { class: "ict-k", text: label }), el("span", { class: "ict-v" }, kids)]));
  if (m.why.length) row("Neden", [m.why.map((r) => (r.at ? `${r.text} · ${when(r.at)}` : r.text)).join(" · ")]);
  if (m.invalid) row("Geçersiz", [`${fmt(m.invalid.price)} ${m.invalid.side} ${m.frame} kapanışı`], "Yön periyodunda bu swing'in ötesinde kapanış yönü çevirir");
  if (m.closes.length) row("Kapanış", [m.closes.map((c) => `${c.frame} ${countdown(c.left)}`).join(" · ")]);
  card.replaceChildren(
    el("div", { class: "ict-head" }, [
      el("b", { class: "ict-dir", text: m.dir ? `${ARROW[m.dir]} ${DIR_NAME[m.dir]}` : "Yön yok" }),
      el("span", { class: "ict-frame", text: m.frame }),
      el("span", { class: "spacer" }),
      el("button", { type: "button", class: "ict-fold", text: "–", title: "Kartı katla", "aria-label": "Kartı katla", onclick: () => { S.prefs.card = false; savePrefs(); renderCard(); } }),
    ]),
    ...rows,
  );
  placeCard();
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
export const _ict = { S, load, renderCard };
