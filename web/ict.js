// ChartGo's ICT layer: fair value gaps and their inversions, buy- and
// sell-side liquidity with equal highs and lows, the sweeps that take it, and
// breaks of structure — found by the server (internal/ict) on the chart's own
// timeframe and drawn over ChartGo.
//
// Nothing here is stored or editable. It is a reading, redone at every bar
// close and at every replay step, and it only exists while ChartGo is open:
// the live chart stays the trader's own.
//
//   deno run --allow-read web/tests/ict_test.js

import { el, api, css, onTheme } from "./core.js";
import { logicalToX } from "./coords.js";

/* ── preferences ────────────────────────────────────────────────────── */

export const KINDS = [
  { key: "fvg", label: "FVG", title: "Açık adil değer boşlukları" },
  { key: "ifvg", label: "IFVG", title: "Kapanışla geçilip yön değiştirmiş boşluklar (ters FVG)" },
  { key: "liq", label: "Likidite", title: "Alınmamış BSL/SSL: swing tepe ve diplerin ötesindeki stoplar; EQH/EQL eşit tepe ve dipler" },
  { key: "sweep", label: "Süpürme", title: "Likiditeyi aşıp aynı barda geri kapanan mumlar" },
  { key: "structure", label: "Yapı", title: "Yapı kırılımları: BOS trend yönünde, MSS trendin tersine" },
  { key: "crt", label: "CRT", title: "Mum aralığı: üst periyotta 2. mum 1.'nin bir ucunu süpürüp aralığın içinde kapanır; hedef öbür uç" },
  { key: "smt", label: "SMT", title: "Eşiyle uyumsuzluk: iki ardışık tepede (dipte) biri yenisini yapar, öteki yapamaz" },
];

// CRT_FRAMES are the choices for the higher timeframe; auto follows the chart.
export const CRT_FRAMES = [["auto", "Otomatik"], ["1h", "1 saat"], ["4h", "4 saat"], ["1d", "Günlük"], ["off", "Kapalı"]];

export const OPTION_DEFAULTS = { swing: 5, equalAtr: 0.1, minGapAtr: 0.1, displaceAtr: 1 };
export const OPTION_RANGES = {
  swing: [2, 20, 1], equalAtr: [0.02, 0.5, 0.01], minGapAtr: [0.01, 1, 0.01], displaceAtr: [0.3, 3, 0.1],
};

export const DEFAULTS = {
  show: { fvg: true, ifvg: true, liq: true, sweep: true, structure: true, crt: true, smt: true },
  history: false,
  opts: { ...OPTION_DEFAULTS },
  crtFrame: "auto",
  smtWith: "",       // empty: the instrument's natural pair
  smtInverse: false, // only for a pair named by hand
};

const STORE = "ict.v1";

export function readPrefs(raw) {
  let saved = raw;
  if (saved === undefined) {
    try { saved = JSON.parse(localStorage.getItem(STORE) || "null"); } catch { saved = null; }
  }
  const p = structuredClone(DEFAULTS);
  if (!saved || typeof saved !== "object") return p;
  for (const k of Object.keys(p.show)) if (typeof saved.show?.[k] === "boolean") p.show[k] = saved.show[k];
  if (typeof saved.history === "boolean") p.history = saved.history;
  if (CRT_FRAMES.some(([k]) => k === saved.crtFrame)) p.crtFrame = saved.crtFrame;
  if (typeof saved.smtWith === "string" && /^[\w:.=^-]{0,40}$/.test(saved.smtWith)) p.smtWith = saved.smtWith;
  if (typeof saved.smtInverse === "boolean") p.smtInverse = saved.smtInverse;
  for (const [k, [lo, hi]] of Object.entries(OPTION_RANGES)) {
    const v = Number(saved.opts?.[k]);
    if (Number.isFinite(v) && v >= lo && v <= hi) p.opts[k] = v;
  }
  return p;
}

/* ── what to draw ───────────────────────────────────────────────────── */

// shapes turns a reading into the things to draw, in time and price; the
// painter only maps them to pixels. Live objects run to the right edge
// (end: null); finished ones, drawn only with history on, stop where they
// finished.
export function shapes(data, prefs) {
  const out = { boxes: [], lines: [], marks: [], breaks: [], ranges: [], smts: [] };
  if (!data) return out;
  const { show, history } = prefs;
  for (const g of data.gaps || []) {
    if (show.fvg && (g.state === "open" || history)) {
      out.boxes.push({
        kind: "fvg", dir: g.dir, top: g.top, bottom: g.bottom, start: g.start,
        end: g.state === "open" ? null : g.end, live: g.state === "open", label: "FVG",
      });
    }
    const inv = g.inversion;
    if (show.ifvg && inv && (!inv.end || history)) {
      out.boxes.push({
        // Support turned resistance: an inverted bullish gap faces down.
        kind: "ifvg", dir: g.dir === "up" ? "down" : "up", top: g.top, bottom: g.bottom, start: inv.at,
        end: inv.end || null, live: !inv.end, label: "IFVG",
      });
    }
  }
  for (const p of data.pools || []) {
    const eq = p.points.length > 1;
    const name = p.side === "bsl" ? (eq ? "EQH" : "BSL") : (eq ? "EQL" : "SSL");
    if (show.liq && (!p.takenAt || history)) {
      out.lines.push({ side: p.side, price: p.price, start: p.points[0], points: p.points, end: p.takenAt || null, live: !p.takenAt, label: name });
    }
    if (show.sweep && p.swept) {
      // The level that was taken, up to the bar that took it, and the wick.
      out.marks.push({ side: p.side, price: p.price, start: p.points[0], at: p.takenAt, reach: p.reach, label: name });
    }
  }
  if (show.structure) {
    for (const b of data.breaks || []) out.breaks.push({ ...b, label: b.kind === "mss" ? "MSS" : "BOS" });
  }
  if (show.crt) {
    for (const r of data.crt || []) {
      if (r.state !== "open" && !history) continue;
      const mark = { hit: " ✓", failed: " ✕", mixed: " ?" }[r.state] || "";
      out.ranges.push({ ...r, live: r.state === "open", label: `CRT ${r.frame}${mark}` });
    }
  }
  if (show.smt) {
    for (const d of data.smt || []) out.smts.push({ ...d, label: `SMT · ${shortName(d.with)}` });
  }
  return out;
}

// shortName is a pair as the label writes it: ETH, GBPUSD, SI, NDX.
export function shortName(ref) {
  const bare = String(ref || "").split(":").pop();
  return bare.replace(/^\^/, "").replace(/=X$|=F$|\.NYB$/, "").replace(/USDT$/, "") || bare;
}

// counts is what the strip's chips say: how many of each are live now.
export function counts(data) {
  const c = { fvg: 0, ifvg: 0, liq: 0, sweep: 0, structure: 0, crt: 0, smt: 0 };
  if (!data) return c;
  c.crt = (data.crt || []).filter((r) => r.state === "open").length;
  c.smt = (data.smt || []).length;
  for (const g of data.gaps || []) {
    if (g.state === "open") c.fvg++;
    if (g.inversion && !g.inversion.end) c.ifvg++;
  }
  for (const p of data.pools || []) {
    if (!p.takenAt) c.liq++;
    if (p.swept) c.sweep++;
  }
  c.structure = (data.breaks || []).length;
  return c;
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
  lastLoad: 0,
  error: "",
  host: null,      // the strip's ICT group
  env: null,
  painted: { boxes: 0, lines: 0, marks: 0, breaks: 0, ranges: 0, smts: 0 }, // for the browser tests
};

function savePrefs() {
  try { localStorage.setItem(STORE, JSON.stringify(S.prefs)); } catch { /* a preference */ }
}

// initICT wires the layer to the main chart.
//   host        the strip element the chips go in
//   symbol      () => the chart's symbol
//   interval    () => the chart's timeframe
//   barSeconds  () => its bar length
//   redraw      () => repaint the chart's overlay
//   openPanel / closePanel  the indicator set's single floating panel
export function initICT(env) {
  S.env = env;
  S.host = env.host;
  document.addEventListener("chart-symbol", () => {
    S.replayAt = null;
    if (!S.active) return;
    if (env.symbol() !== S.symbol || env.interval() !== S.interval) {
      S.data = null;
      renderStrip();
      env.redraw();
    }
    load();
  });
  onTheme(() => renderStrip());
  renderStrip();
}

// setICTActive is told when ChartGo opens and closes.
export function setICTActive(on) {
  S.active = on;
  clearTimeout(S.timer);
  if (on) load();
  else { S.data = null; S.replayAt = null; }
  renderStrip();
  S.env?.redraw();
}

const load = async () => {
  clearTimeout(S.timer);
  if (!S.active || !S.env) return;
  const symbol = S.env.symbol(), interval = S.env.interval();
  if (!symbol || !interval) return;
  const seq = ++S.seq;
  const o = S.prefs.opts;
  const q = new URLSearchParams({
    symbol, interval, swing: o.swing, eq: o.equalAtr, gap: o.minGapAtr, disp: o.displaceAtr,
    crt: S.prefs.crtFrame, smt: S.prefs.smtWith || "auto",
  });
  if (S.prefs.smtWith && S.prefs.smtInverse) q.set("inv", "1");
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
  S.painted = { boxes: 0, lines: 0, marks: 0, breaks: 0, ranges: 0, smts: 0 };
  if (!S.active || !S.data || S.data.symbol !== S.env.symbol() || S.data.interval !== S.env.interval()) return;
  const sh = shapes(S.data, S.prefs);
  const ts = view.ts;
  const paneW = ts.width ? ts.width() : env.w;
  const bottom = env.h - (ts.height ? ts.height() : 26);
  const lx = (t) => logicalToX(ts, view.logicalFromTime(t));
  // A bar's own span, so a box starts at its first candle's left edge and
  // stops at its last candle's right edge.
  const left = (t) => logicalToX(ts, view.logicalFromTime(t) - 0.5);
  const right = (t) => logicalToX(ts, view.logicalFromTime(t) + 0.5);
  const y = (p) => view.series.priceToCoordinate(p);
  const up = css("--up"), down = css("--down"), liq = css("--ict-liq"), sweep = css("--ict-sweep");
  const bg = css("--chart-bg");
  // Live objects run to just past the newest bar, not to the pane's edge: the
  // space to the right is where the key levels write their names, and a
  // dashed line through them read as a strike-through.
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

  // Gaps: translucent boxes in the direction's colour, a hairline edge, and
  // their name where the box is big enough to carry it.
  for (const b of sh.boxes) {
    const x0 = left(b.start);
    const x1 = b.end === null ? now : right(b.end);
    if (x0 === null || x1 === null || !visible(x0, x1)) continue;
    const yt = y(b.top), yb = y(b.bottom);
    if (yt === null || yb === null || Math.max(yt, yb) < 0 || Math.min(yt, yb) > bottom) continue;
    const color = b.dir === "up" ? up : down;
    const top = Math.min(yt, yb), h = Math.max(1, Math.abs(yb - yt));
    const L = Math.max(0, x0), R = Math.min(paneW, x1);
    ctx.fillStyle = color + (b.live ? (b.kind === "ifvg" ? "1f" : "26") : "12");
    ctx.fillRect(L, top, R - L, h);
    if (b.live) {
      ctx.strokeStyle = color + "8c";
      ctx.lineWidth = 1;
      ctx.setLineDash(b.kind === "ifvg" ? [4, 3] : []);
      ctx.strokeRect(Math.round(L) + 0.5, Math.round(top) + 0.5, Math.round(R - L) - 1, Math.round(h) - 1);
      ctx.setLineDash([]);
      if (h >= 11 && R - L >= 34) {
        ctx.font = font(10, 600);
        ctx.textBaseline = "middle";
        ctx.fillStyle = color;
        halo(b.label, Math.max(L, x0) + 4, top + h / 2);
      }
    }
    S.painted.boxes++;
  }

  // Liquidity: a dashed line from the swing that holds it, its name at the
  // swing, a dot on each swing of equal highs or lows.
  for (const l of sh.lines) {
    const x0 = lx(l.start);
    const x1 = l.end === null ? now : lx(l.end);
    const yy = y(l.price);
    if (x0 === null || x1 === null || yy === null || !visible(x0, x1) || yy < -4 || yy > bottom + 4) continue;
    const py = Math.round(yy) + 0.5;
    ctx.strokeStyle = liq + (l.live ? "b3" : "55");
    ctx.lineWidth = 1;
    ctx.setLineDash(l.live ? [5, 3] : [2, 3]);
    ctx.beginPath();
    ctx.moveTo(Math.max(0, x0), py);
    ctx.lineTo(Math.min(paneW, x1), py);
    ctx.stroke();
    ctx.setLineDash([]);
    if (l.points.length > 1) {
      ctx.fillStyle = liq;
      for (const t of l.points) {
        const px = lx(t);
        if (px === null || px < 0 || px > paneW) continue;
        ctx.beginPath(); ctx.arc(px, py, 2.5, 0, Math.PI * 2); ctx.fill();
      }
    }
    if (l.live && x0 >= 0) {
      ctx.font = font(10, 600);
      ctx.fillStyle = liq;
      ctx.textBaseline = l.side === "bsl" ? "bottom" : "top";
      halo(l.label, x0 + 3, l.side === "bsl" ? py - 2 : py + 2);
    }
    S.painted.lines++;
  }

  // Sweeps: the taken level up to the bar that took it, and a cross on the
  // wick that went through.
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
    ctx.strokeStyle = sweep;
    ctx.lineWidth = 1.5;
    const s = 3.5;
    ctx.beginPath();
    ctx.moveTo(xa - s, yr - s); ctx.lineTo(xa + s, yr + s);
    ctx.moveTo(xa + s, yr - s); ctx.lineTo(xa - s, yr + s);
    ctx.stroke();
    ctx.font = font(10, 600);
    ctx.fillStyle = sweep;
    ctx.textBaseline = m.side === "bsl" ? "bottom" : "top";
    ctx.textAlign = "center";
    halo(m.label, xa, m.side === "bsl" ? yr - 6 : yr + 6);
    ctx.textAlign = "left";
    S.painted.marks++;
  }

  // Breaks: from the swing broken to the bar that closed through it, solid
  // when that bar was displacement, the name over the middle.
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

  // Candle ranges: the first candle's range as a dashed frame over the two
  // higher-timeframe candles, the second's run past it dotted, and the target
  // — the far end — carried on until it is reached or the read fails.
  for (const r of sh.ranges) {
    const xs = left(r.start), xe = left(r.end);
    const xt = r.at ? right(r.at) : now;
    const yh = y(r.high), yl = y(r.low), ys = y(r.sweep), yt = y(r.target);
    if (xs === null || xe === null || xt === null || yh === null || yl === null || !visible(xs, xt)) continue;
    const color = r.dir === "up" ? up : down;
    const a = r.live ? "" : "66";
    const top = Math.round(Math.min(yh, yl)) + 0.5, h = Math.round(Math.abs(yl - yh));
    ctx.fillStyle = color + "0d";
    ctx.fillRect(Math.max(0, xs), top, Math.min(paneW, xe) - Math.max(0, xs), h);
    ctx.strokeStyle = color + (a || "99");
    ctx.lineWidth = 1;
    ctx.setLineDash([3, 3]);
    ctx.strokeRect(Math.round(xs) + 0.5, top, Math.round(xe - xs), h);
    if (ys !== null) {
      const xm = left(r.mid);
      ctx.setLineDash([1, 2]);
      ctx.beginPath(); ctx.moveTo(xm ?? xs, Math.round(ys) + 0.5); ctx.lineTo(xe, Math.round(ys) + 0.5); ctx.stroke();
    }
    if (yt !== null) {
      const ty = Math.round(yt) + 0.5;
      ctx.setLineDash([6, 3]);
      ctx.lineWidth = 1.5;
      ctx.strokeStyle = color + (a || "d9");
      ctx.beginPath(); ctx.moveTo(xe, ty); ctx.lineTo(Math.min(paneW, xt), ty); ctx.stroke();
      ctx.setLineDash([]);
      ctx.font = font(10, 700);
      ctx.fillStyle = color + a;
      ctx.textBaseline = r.dir === "up" ? "bottom" : "top";
      halo(r.label, Math.max(0, xe) + 4, r.dir === "up" ? ty - 3 : ty + 3);
    }
    ctx.setLineDash([]);
    S.painted.ranges++;
  }

  // SMT: the chart's two swings joined, the pair's name where the second is.
  for (const d of sh.smts) {
    const x0 = lx(d.from), x1 = lx(d.to);
    const y0 = y(d.priceFrom), y1 = y(d.priceTo);
    if (x0 === null || x1 === null || y0 === null || y1 === null || !visible(x0, x1)) continue;
    const color = d.dir === "up" ? up : down;
    ctx.strokeStyle = color + "cc";
    ctx.lineWidth = 1.5;
    ctx.setLineDash([2, 2]);
    ctx.beginPath(); ctx.moveTo(x0, y0); ctx.lineTo(x1, y1); ctx.stroke();
    ctx.setLineDash([]);
    ctx.font = font(10, 700);
    ctx.fillStyle = color;
    ctx.textAlign = "center";
    ctx.textBaseline = d.dir === "down" ? "bottom" : "top";
    halo(d.label, x1, d.dir === "down" ? y1 - 14 : y1 + 14);
    ctx.textAlign = "left";
    S.painted.smts++;
  }
}

/* ── the strip ──────────────────────────────────────────────────────── */

const ARROW = { up: "↑", down: "↓" };

function renderStrip() {
  const host = S.host;
  if (!host) return;
  const n = counts(S.data);
  const chip = (k) => {
    const on = S.prefs.show[k.key];
    let text = k.label;
    if (S.data) {
      if (k.key === "structure") text += S.data.trend ? ` ${ARROW[S.data.trend]}` : "";
      else if (k.key !== "sweep") text += ` ${n[k.key]}`;
    }
    return el("button", {
      type: "button", class: `go-ict-chip${on ? " on" : ""}`, "data-kind": k.key,
      "aria-pressed": on ? "true" : "false", title: chipTitle(k, n), text,
      onclick: () => {
        S.prefs.show[k.key] = !S.prefs.show[k.key];
        savePrefs();
        renderStrip();
        S.env?.redraw();
      },
    });
  };
  host.replaceChildren(
    el("span", { class: "go-ict-tag", text: "ICT", title: S.data ? `${S.data.interval} · son ${S.data.bars} kapanmış bar okundu${S.data.replay ? " · geri oynatılan an" : ""}` : "" }),
    ...KINDS.map(chip),
    el("button", {
      type: "button", class: "go-ict-gear", title: "ICT ayarları", "aria-label": "ICT ayarları",
      onclick: (ev) => openSettings(ev.currentTarget),
    }, [gearIcon()]),
    ...(S.error ? [el("span", { class: "go-ict-err", text: S.error })] : []),
  );
}

function chipTitle(k, n) {
  const last = (list) => list?.length ? list[list.length - 1] : null;
  if (!S.data) return k.title;
  const when = (t) => new Date(t * 1000).toLocaleString("tr-TR", { day: "2-digit", month: "short", hour: "2-digit", minute: "2-digit" });
  const fmt = (v) => S.env?.fmt ? S.env.fmt(v) : String(v);
  if (k.key === "sweep") {
    const sw = (S.data.pools || []).filter((p) => p.swept).sort((a, b) => a.takenAt - b.takenAt);
    const l = last(sw);
    return `${k.title}\n${n.sweep} süpürme okundu${l ? ` · son: ${l.side === "bsl" ? "BSL" : "SSL"} ${fmt(l.price)}, ${when(l.takenAt)}` : ""}`;
  }
  if (k.key === "structure") {
    const b = last(S.data.breaks);
    return `${k.title}\n${n.structure} kırılım okundu${b ? ` · son: ${b.kind === "mss" ? "MSS" : "BOS"} ${ARROW[b.dir]} ${fmt(b.price)}, ${when(b.at)}${b.strong ? " (hareket mumuyla)" : ""}` : ""}`;
  }
  if (k.key === "crt") {
    if (!S.data.crtFrame) return `${k.title}\nBu periyotta kapalı${S.data.crtError ? ` (${S.data.crtError})` : ""}`;
    const all = S.data.crt || [];
    const hit = all.filter((r) => r.state === "hit").length, failed = all.filter((r) => r.state === "failed").length;
    return `${k.title}\n${S.data.crtFrame} mumlarında ${all.length} CRT: ${n.crt} açık, ${hit} hedefe vardı, ${failed} geçersiz oldu`;
  }
  if (k.key === "smt") {
    if (!S.data.smtWith) return `${k.title}\nBu sembolün varsayılan eşi yok; ayarlardan bir eş yaz`;
    const d = last(S.data.smt);
    return `${k.title}\nEş: ${shortName(S.data.smtWith)}${S.data.smtInverse ? " (ters)" : ""} · ${n.smt} uyumsuzluk okundu${d ? ` · son: ${d.dir === "down" ? "tepelerde" : "diplerde"}, ${when(d.to)}` : ""}${S.data.smtError ? `\n${S.data.smtError}` : ""}`;
  }
  return `${k.title}\n${n[k.key]} tane şu an açık`;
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

/* ── settings ───────────────────────────────────────────────────────── */

const FIELDS = [
  { key: "swing", label: "Swing gücü", unit: "bar", hint: "Bir tepe/dibin her iki yanında kaç bar daha alçak/yüksek olmalı. Büyüdükçe daha az ve daha önemli seviye; o kadar bar sonra bilinir." },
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
        type: "number", min: lo, max: hi, step, value: S.prefs.opts[f.key], title: f.hint,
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
  grid.append(el("label", { text: "CRT periyodu", title: "İki mumun okunduğu üst periyot. Otomatik: 1m/5m'de 1 saat, 15m/30m'de 4 saat, 1h/4h'te günlük." }));
  grid.append(el("select", {
    onchange: (ev) => { S.prefs.crtFrame = ev.target.value; savePrefs(); load(); },
  }, CRT_FRAMES.map(([k, label]) => el("option", { value: k, text: label, selected: S.prefs.crtFrame === k ? "selected" : null }))));
  const auto = S.data?.smtWith && !S.prefs.smtWith ? shortName(S.data.smtWith) : "";
  grid.append(el("label", { text: "SMT eşi", title: "Boş bırakılırsa sembolün doğal eşi: BTC↔ETH, EURUSD↔GBPUSD, altın↔gümüş, S&P↔Nasdaq, USD çiftleri↔DXY." }));
  grid.append(el("span", { class: "go-ict-field" }, [
    el("input", {
      type: "text", value: S.prefs.smtWith, placeholder: auto ? `otomatik: ${auto}` : "ör. ETHUSDT, DX-Y.NYB", spellcheck: "false",
      onchange: (ev) => {
        const v = ev.target.value.trim();
        if (!/^[\w:.=^-]{0,40}$/.test(v)) return;
        S.prefs.smtWith = v;
        savePrefs();
        load();
      },
    }),
  ]));
  grid.append(el("label", { text: "" }));
  grid.append(el("label", { class: "go-ict-check" }, [
    el("input", {
      type: "checkbox", checked: S.prefs.smtInverse ? "checked" : null,
      onchange: (ev) => { S.prefs.smtInverse = ev.target.checked; savePrefs(); if (S.prefs.smtWith) load(); },
    }),
    el("span", { text: "Ters ilişki (EURUSD'ye karşı DXY gibi)" }),
  ]));
  grid.append(el("label", { text: "Geçmiş" }));
  grid.append(el("label", { class: "go-ict-check" }, [
    el("input", {
      type: "checkbox", checked: S.prefs.history ? "checked" : null,
      onchange: (ev) => { S.prefs.history = ev.target.checked; savePrefs(); S.env.redraw(); },
    }),
    el("span", { text: "Dolmuş boşlukları ve alınmış likiditeyi soluk göster" }),
  ]));
  const panel = el("div", { class: "popover ind-settings go-ict-settings" }, [
    el("div", { class: "pop-head" }, [el("span", { text: "ICT bulucu" }), el("button", { type: "button", class: "ghost", text: "✕", "aria-label": "Kapat", onclick: close })]),
    el("div", { class: "pop-sub muted", text: "Hepsi yalnız kapanmış barlardan okunur ve sonradan değişmez; geri oynatmada imlecin anı okunur. ATR: son 14 barın ortalama gerçek aralığı." }),
    grid,
    el("div", { class: "ind-set-foot" }, [
      el("button", {
        type: "button", class: "ghost", text: "Varsayılan",
        onclick: () => {
          S.prefs.opts = { ...OPTION_DEFAULTS };
          S.prefs.history = DEFAULTS.history;
          S.prefs.crtFrame = DEFAULTS.crtFrame;
          S.prefs.smtWith = DEFAULTS.smtWith;
          S.prefs.smtInverse = DEFAULTS.smtInverse;
          savePrefs();
          load();
          S.env.redraw();
          openSettings(anchor);
        },
      }),
    ]),
  ]);
  S.env.openPanel(panel, anchor);
}

// For tests and the console.
export const _ict = { S, load };
