// ChartGo's ICT layer: one view, no switches. Under the price, the reading a
// chart can be read by — the gaps and the liquidity nearest price, the latest
// breaks, today's sweeps. Over it, formations: the whole story of model A
// (liquidity run, a break the other way, a gap to enter from), drawn as a
// position with its entry, stop and target, and only when it passed the
// filter that held up over months of bars — in a killzone, with the daily
// bias of its time, from the right half of the previous day's range. Beside
// them, the same rules' measured record on this symbol and timeframe: a
// formation means what its record says, no more.
//
// Found by the server (internal/ict, setups.go); nothing here is stored or
// editable. It is a reading, redone at every bar close and replay step, and
// only exists while ChartGo is open.
//
//   deno run --allow-read web/tests/ict_test.js

import { el, api, css, onTheme } from "./core.js";
import { logicalToX } from "./coords.js";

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
const SIDE = { up: "long", down: "short" };
const breakName = (b) => (b.kind === "mss" ? "MSS" : "BOS");
const poolName = (p) => (p.side === "bsl" ? (p.points.length > 1 ? "EQH" : "BSL") : (p.points.length > 1 ? "EQL" : "SSL"));

// STATE names what came of a formation, as its label says it.
export const STATE = {
  pending: "bekliyor", open: "açık", won: "hedef", lost: "stop", closed: "süre doldu", missed: "dolmadı", void: "bozuldu", expired: "dolmadı",
};
export const live = (s) => s.state === "pending" || s.state === "open";

// since is where today begins for the reading: the open of the bias candle
// still forming, or a day before the reading's moment.
export function since(data) {
  const top = data.bias || data.setup;
  return top?.forming?.start ?? (data.at || 0) - 86400;
}

// result writes a formation's outcome as its label ends: ✓ +2,8R, ✕ −1R.
export function result(s) {
  const r = (v) => `${v >= 0 ? "+" : "−"}${Math.abs(v).toFixed(1).replace(".", ",")}R`;
  if (s.state === "won") return `✓ ${r(s.result)}`;
  if (s.state === "lost") return `✕ ${r(s.result)}`;
  if (s.state === "closed") return `${r(s.result)} süre`;
  return STATE[s.state] || s.state;
}

// shapes turns a reading into the things to draw, in time and price; the
// painter only maps them to pixels.
export function shapes(data) {
  const out = { boxes: [], lines: [], marks: [], breaks: [], positions: [] };
  if (!data) return out;
  const price = data.price;
  const today = since(data);

  // The open gaps nearest price, two each side.
  const gaps = [];
  for (const g of data.gaps || []) {
    if (g.state === "open") gaps.push({ kind: "fvg", dir: g.dir, top: g.top, bottom: g.bottom, start: g.start, label: "FVG" });
    if (g.inversion && !g.inversion.end) {
      gaps.push({ kind: "ifvg", dir: g.dir === "up" ? "down" : "up", top: g.top, bottom: g.bottom, start: g.inversion.at, label: "IFVG" });
    }
  }
  const dist = (b) => (price >= b.bottom && price <= b.top ? 0 : Math.min(Math.abs(price - b.top), Math.abs(price - b.bottom)));
  const above = gaps.filter((b) => b.bottom > price).sort((a, b) => dist(a) - dist(b)).slice(0, 2);
  const below = gaps.filter((b) => b.bottom <= price).sort((a, b) => dist(a) - dist(b)).slice(0, 2);
  out.boxes.push(...above, ...below);

  // The liquidity nearest price, two each side, and today's sweeps.
  const open = (data.pools || []).filter((p) => !p.takenAt);
  const up = open.filter((p) => p.price > price).sort((a, b) => a.price - b.price).slice(0, 2);
  const dn = open.filter((p) => p.price <= price).sort((a, b) => b.price - a.price).slice(0, 2);
  for (const p of [...up, ...dn]) out.lines.push({ side: p.side, price: p.price, start: p.points[0], points: p.points, label: poolName(p) });
  const swept = (data.pools || []).filter((p) => p.swept && p.takenAt >= today).sort((a, b) => a.takenAt - b.takenAt).slice(-3);
  for (const p of swept) out.marks.push({ side: p.side, price: p.price, start: p.points[0], at: p.takenAt, reach: p.reach, label: poolName(p) });

  // The latest break of each kind.
  const brs = data.breaks || [];
  for (const kind of ["mss", "bos"]) {
    const b = brs.filter((x) => x.kind === kind).at(-1);
    if (b) out.breaks.push({ ...b, label: breakName(b) });
  }

  // Formations, newest last: live ones run to the right edge; finished ones
  // stop where they ended — an entry that never came, where its order lapsed.
  const bar = BAR_SECONDS[data.interval] || 300;
  for (const s of data.setups || []) {
    out.positions.push({
      ...s, live: live(s), end: live(s) ? null : s.closed || s.known + ENTRY_BARS * bar,
      label: `${SIDE[s.dir]} · ${s.r.toFixed(1).replace(".", ",")}R · ${result(s)}`,
    });
  }
  return out;
}

const BAR_SECONDS = { "1s": 1, "1m": 60, "5m": 300, "15m": 900, "30m": 1800, "1h": 3600 };
// ENTRY_BARS is how long a formation's entry order works (SetupDefaults.Fill).
const ENTRY_BARS = 12;

/* ── the card ───────────────────────────────────────────────────────── */

// cardModel is what the reading card says at a moment (Unix seconds): the
// direction and why, the formation in play — or the last one — and the
// record of the rules that found it.
export function cardModel(data, now) {
  if (!data) return null;
  const d = data.direction || {};
  const top = data.bias || data.setup;
  const m = { dir: d.used || "", frame: d.frame || "", why: [], setup: null, last: null, record: data.record || null, pending: !!data.recordPending, invalid: null, closes: [] };
  const b = top?.breaks?.at(-1);
  if (b) m.why.push({ text: `${top.frame} ${breakName(b)} ${ARROW[b.dir]}`, at: b.at });
  if (d.zone) m.why.push({ text: `${d.zone} %${Math.round((d.position || 0) * 100)}` });
  const ss = data.setups || [];
  m.setup = ss.filter(live).at(-1) || null;
  m.last = m.setup ? null : ss.at(-1) || null;
  if (data.invalid && m.dir) m.invalid = { price: data.invalid.price, side: m.dir === "up" ? "altında" : "üstünde" };
  for (const r of [data.setup, data.bias]) {
    if (r?.forming && r.forming.end > now) m.closes.push({ frame: r.frame, left: r.forming.end - now });
  }
  return m;
}

// recordLine writes a record as the strip and the card say it.
export function recordLine(rec, pct = (v) => `%${Math.round(v * 100)}`) {
  if (!rec) return "";
  if (!rec.filled) return `${rec.days} gün: ${rec.setups} formasyon, hiçbiri dolmadı`;
  const avg = `${rec.avgR >= 0 ? "+" : "−"}${Math.abs(rec.avgR).toFixed(2).replace(".", ",")}R`;
  return `${rec.days} gün: ${rec.filled} işlem · isabet ${pct(rec.winRate)} · ort. ${avg}`;
}

// cardLine is the card folded to one line.
export function cardLine(m, fmt = String, when = String) {
  if (!m) return "";
  const parts = [`${m.dir ? ARROW[m.dir] : "–"} ${m.frame}`];
  const s = m.setup || m.last;
  if (m.setup) parts.push(`${SIDE[s.dir]} ${fmt(s.entry)} → ${fmt(s.target)} · ${STATE[s.state]}`);
  else if (s) parts.push(`son formasyon ${when(s.known)} ${result(s)}`);
  else parts.push("formasyon yok");
  if (m.record) parts.push(`sicil ${m.record.filled} işlem ${m.record.avgR >= 0 ? "+" : "−"}${Math.abs(m.record.avgR).toFixed(2).replace(".", ",")}R`);
  return parts.join(" · ");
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
  recordTimer: 0,
  clock: 0,        // the card's countdown
  lastLoad: 0,
  error: "",
  host: null,      // the strip's ICT group
  card: null,      // the reading card
  env: null,
  painted: { boxes: 0, lines: 0, marks: 0, breaks: 0, positions: 0 }, // for the browser tests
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
  clearTimeout(S.recordTimer);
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
  clearTimeout(S.recordTimer);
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
  // The record is measured in the background the first time: ask again.
  if (res.recordPending) S.recordTimer = setTimeout(load, 15_000);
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

// paintICT draws the reading under the drawings and over the session boxes.
//   view.ts, view.series, view.logicalFromTime, view.font
//   view.lastIndex  the newest bar on screen (replay-aware)
export function paintICT(ctx, env, view) {
  S.painted = { boxes: 0, lines: 0, marks: 0, breaks: 0, positions: 0 };
  if (!S.active || !S.data || S.data.symbol !== S.env.symbol() || S.data.interval !== S.env.interval()) return;
  const sh = shapes(S.data);
  const ts = view.ts;
  const paneW = ts.width ? ts.width() : env.w;
  const bottom = env.h - (ts.height ? ts.height() : 26);
  const lx = (t) => logicalToX(ts, view.logicalFromTime(t));
  const left = (t) => logicalToX(ts, view.logicalFromTime(t) - 0.5);
  const right = (t) => logicalToX(ts, view.logicalFromTime(t) + 0.5);
  const y = (p) => view.series.priceToCoordinate(p);
  const up = css("--up"), down = css("--down"), liq = css("--ict-liq"), sweep = css("--ict-sweep"), ink = css("--ict-eq");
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
    if (h >= 11 && R - L >= 34) {
      ctx.font = font(10, 600);
      ctx.textBaseline = "middle";
      ctx.fillStyle = color;
      halo(b.label, L + 4, top + h / 2);
    }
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
    ctx.font = font(10, 600);
    ctx.fillStyle = liq;
    ctx.textBaseline = l.side === "bsl" ? "bottom" : "top";
    halo(l.label, Math.max(0, x0) + 3, l.side === "bsl" ? py - 2 : py + 2);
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
    ctx.font = font(10, 600);
    ctx.fillStyle = sweep;
    ctx.textBaseline = m.side === "bsl" ? "bottom" : "top";
    ctx.textAlign = "center";
    halo(m.label, xa, m.side === "bsl" ? yr - 6 : yr + 6);
    ctx.textAlign = "left";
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
    ctx.font = font(10, b.kind === "mss" ? 700 : 600);
    ctx.fillStyle = color;
    ctx.textAlign = "center";
    ctx.textBaseline = b.dir === "up" ? "bottom" : "top";
    halo(b.label, (x0 + x1) / 2, b.dir === "up" ? py - 2 : py + 2);
    ctx.textAlign = "left";
    S.painted.breaks++;
  }

  // Formations: TradingView's position tool — the reward above the entry in
  // green, the risk below it in red for a long — from the close that made it
  // to its end, the story's two marks on the bars that told it, and a label
  // saying what it is and what came of it. Finished ones are faded.
  for (const s of sh.positions) {
    const xk = left(s.known);
    const xe = s.end === null ? now : right(s.end);
    if (xk === null || xe === null || !visible(xk, Math.max(xe, xk + 40))) continue;
    const ye = y(s.entry), ys = y(s.stop), yt = y(s.target);
    if (ye === null || ys === null || yt === null) continue;
    const L = Math.max(0, xk), R = Math.min(paneW, Math.max(xe, xk + 40));
    const a = s.live ? "" : "73";
    ctx.fillStyle = up + (s.live ? "26" : "12");
    ctx.fillRect(L, Math.min(ye, yt), R - L, Math.abs(yt - ye));
    ctx.fillStyle = down + (s.live ? "26" : "12");
    ctx.fillRect(L, Math.min(ye, ys), R - L, Math.abs(ys - ye));
    ctx.lineWidth = 1;
    for (const [py, color, dash] of [[yt, up, []], [ys, down, []], [ye, ink, [4, 3]]]) {
      ctx.strokeStyle = color + (a || "cc");
      ctx.setLineDash(dash);
      ctx.beginPath(); ctx.moveTo(L, Math.round(py) + 0.5); ctx.lineTo(R, Math.round(py) + 0.5); ctx.stroke();
    }
    ctx.setLineDash([]);
    // ① the run on the stops, ② the break that turned it.
    const xs = lx(s.sweep), yx = y(s.sweepPx), xm = lx(s.shift), ym = y(s.shiftPx);
    ctx.font = font(10, 700);
    ctx.textAlign = "center";
    if (xs !== null && yx !== null && xs >= 0) {
      cross(ctx, xs, yx, sweep + a);
      ctx.fillStyle = sweep + a;
      ctx.textBaseline = s.dir === "up" ? "top" : "bottom";
      halo("①", xs, s.dir === "up" ? yx + 6 : yx - 6);
    }
    if (xm !== null && ym !== null && xm >= 0) {
      ctx.fillStyle = (s.dir === "up" ? up : down) + a;
      ctx.textBaseline = s.dir === "up" ? "bottom" : "top";
      halo("②", xm, s.dir === "up" ? ym - 3 : ym + 3);
    }
    ctx.textAlign = "left";
    ctx.font = font(10.5, 700);
    ctx.fillStyle = (s.dir === "up" ? up : down) + a;
    ctx.textBaseline = s.dir === "up" ? "bottom" : "top";
    halo(s.label, L + 4, s.dir === "up" ? Math.min(ye, yt) - 3 : Math.max(ye, yt) + 3);
    S.painted.positions++;
  }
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
    if (d.record) {
      text = `${d.interval} formasyon sicili · ${recordLine(d.record)}`;
      title = "Aynı kurallarla bu sembol ve periyotta son aylarda bulunan formasyonların sonuçları (giriş, stop, hedef bar bar izlenerek). Geçmiş sonuç, gelecek garantisi değil.";
    } else if (d.recordPending) {
      text = `${d.interval} formasyon sicili ölçülüyor…`;
    } else if (!d.killzones) {
      text = "Formasyonlar 1 saat ve altı periyotlarda okunur";
    }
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
      type: "button", class: "ict-card-pill", title: "Okuma kartını aç: yön, formasyon, sicil",
      text: cardLine(m, fmt, when),
      onclick: () => { S.prefs.card = true; savePrefs(); renderCard(); },
    }));
    placeCard();
    return;
  }
  card.classList.remove("folded");
  const rows = [];
  const row = (label, kids, title) => rows.push(el("div", { class: "ict-row", title: title || null }, [el("span", { class: "ict-k", text: label }), el("span", { class: "ict-v" }, kids)]));
  if (m.why.length) row("Neden", [m.why.map((r) => (r.at ? `${r.text} · ${when(r.at)}` : r.text)).join(" · ")]);
  const s = m.setup || m.last;
  if (m.setup) {
    row("Formasyon", [el("span", { class: s.dir === "up" ? "ict-ok" : "ict-no", text: `${SIDE[s.dir]} · ${STATE[s.state]}` }), ` · ${when(s.known)}${s.kz ? ` · ${s.kz}` : ""}`],
      "Model A: likidite süpürüldü (①), ters yönde MSS geldi (②), kırılan bacağın FVG'sinden giriş. Killzone içinde, günlük yönle, dünkü aralığın doğru yarısından.");
    row("Giriş", [`${fmt(s.entry)} · stop ${fmt(s.stop)} · hedef ${fmt(s.target)} (${s.aim}, ${s.r.toFixed(1).replace(".", ",")}R)`]);
  } else if (s) {
    row("Formasyon", [el("span", { class: "muted", text: `şu an yok · son: ${when(s.known)} ${SIDE[s.dir]} ${result(s)}` })]);
  } else {
    row("Formasyon", [el("span", { class: "muted", text: "bu pencerede kalifiye formasyon yok" })]);
  }
  if (m.record) {
    row("Sicil", [recordLine(m.record)], "Aynı kurallarla bu sembol ve periyotta son aylarda bulunan formasyonlar, bar bar izlendi: işlem = dolan giriş, isabet = hedefe varan, ort. = işlem başına R. Geçmiş sonuç, gelecek garantisi değil.");
  } else if (m.pending) {
    row("Sicil", [el("span", { class: "muted", text: "ölçülüyor…" })]);
  }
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
  { key: "swing", label: "Swing gücü", unit: "bar", hint: "Bir tepe/dibin her iki yanında kaç bar daha alçak/yüksek olmalı. Büyüdükçe daha az ve daha önemli seviye; o kadar bar sonra bilinir." },
  { key: "htfSwing", label: "Günlük swing", unit: "bar", hint: "Yönü veren günlük yapının swing gücü." },
  { key: "equalAtr", label: "Eşit tepe/dip", unit: "× ATR", hint: "İki tepe (dip) bu kadar yakınsa tek likidite havuzu (EQH/EQL) sayılır." },
  { key: "minGapAtr", label: "En küçük FVG", unit: "× ATR", hint: "Bundan küçük boşluklar gürültü sayılır, gösterilmez." },
  { key: "displaceAtr", label: "Hareket mumu", unit: "× ATR", hint: "Kırılım mumunun gövdesi en az bu kadarsa kırılım güçlü (displacement) sayılır, düz çizilir." },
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
      text: "Hepsi yalnız kapanmış barlardan okunur ve sonradan değişmez. Sicil varsayılan ayarlarla ölçülür; ayarı değiştirirsen grafikteki formasyonlar değişir, sicil değişmez.",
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
