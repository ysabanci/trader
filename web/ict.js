// ChartGo's ICT layer: one reading over three timeframes — the one the
// direction comes from, the one setups form on, and the chart's own, where an
// entry is timed — found by the server (internal/ict) and drawn over ChartGo
// in three views that add up: Yön, Kurulum, Tam.
//
// What an object shows as is decided by the timeframe it was found on, not by
// its name. An MSS on the daily is the bias: it is on the card, with the
// level that would turn it. On the hour it is a setup, drawn thick and
// labelled 1h. On five minutes it is a trigger, drawn thin — and in the strict
// view only when it formed inside a killzone at one of the setup timeframe's
// zones. A trigger against the bias is drawn faded rather than hidden.
//
// Nothing here is stored or editable. It is a reading, redone at every bar
// close and at every replay step, and it only exists while ChartGo is open:
// the live chart stays the trader's own.
//
//   deno run --allow-read web/tests/ict_test.js

import { el, api, css, onTheme } from "./core.js";
import { logicalToX } from "./coords.js";
import { layoutLabels } from "./keylevels.js";

/* ── preferences ────────────────────────────────────────────────────── */

export const MODES = [
  { key: "bias", label: "Yön", title: "Yalnız yön: okuma kartı, denge (EQ) çizgisi, NY 00:00 açılışı ve yönü bozacak seviye" },
  { key: "setup", label: "Kurulum", title: "Yön + kurulum periyodu: CRT, doğru yarıdaki FVG'ler, likidite, IPDA ve hedef — kalın, periyot etiketli" },
  { key: "entry", label: "Tam", title: "Kurulum + grafiğin kendi periyodunda giriş tetikleri: süpürme, CISD, MSS, FVG, SMT — ince" },
];
const RANK = { bias: 1, setup: 2, entry: 3 };

// LAYERS are what each view is made of, each one switchable in the settings.
export const LAYERS = [
  { key: "eq", layer: "bias", label: "Denge (EQ)", title: "Yön periyodunun dealing range'inin ortası: altı discount, üstü premium" },
  { key: "midnight", layer: "bias", label: "NY 00:00", title: "New York gece yarısı açılışı: günün premium/discount çapası" },
  { key: "invalid", layer: "bias", label: "Geçersiz seviye", title: "Yön periyodunda ötesinde kapanış yönü çevirecek swing" },
  { key: "sfvg", layer: "setup", label: "FVG / IFVG", title: "Kurulum periyodunun açık boşlukları: yön varken yalnız onun yönünde ve doğru yarıda, fiyata en yakın dördü" },
  { key: "sliq", layer: "setup", label: "Likidite", title: "Kurulum periyodunun alınmamış BSL/SSL'i: fiyatın üstünde ve altında en yakın ikişer" },
  { key: "crt", layer: "setup", label: "CRT", title: "Kurulum periyodunda mum aralığı: 2. mum 1.'nin bir ucunu süpürüp içeride kapanır; hedef öbür uç" },
  { key: "sstruct", layer: "setup", label: "MSS / BOS", title: "Kurulum periyodunun son yapı kırılımı" },
  { key: "ipda", layer: "setup", label: "IPDA 20/40/60", title: "Son 20, 40, 60 işlem gününün tepe ve dipleri" },
  { key: "target", layer: "setup", label: "Hedef", title: "Yönün çektiği en yakın alınmamış likidite" },
  { key: "sweep", layer: "entry", label: "Süpürme", title: "Likiditeyi aşıp aynı barda geri kapanan mumlar" },
  { key: "cisd", layer: "entry", label: "CISD", title: "Teslimat değişimi: son uca taşıyan mum dizisinin açılışının ötesinde kapanış — MSS'ten önce gelen erken uyarı" },
  { key: "mss", layer: "entry", label: "MSS", title: "Trendin tersine yapı kırılımı — teyit" },
  { key: "efvg", layer: "entry", label: "FVG / IFVG", title: "Grafik periyodunun boşlukları" },
  { key: "smt", layer: "entry", label: "SMT", title: "Eşiyle uyumsuzluk: iki ardışık tepede (dipte) biri yenisini yapar, öteki yapamaz" },
  { key: "bos", layer: "entry", label: "BOS", title: "Trend yönünde yapı kırılımı", def: false },
  { key: "eliq", layer: "entry", label: "Likidite", title: "Grafik periyodunun alınmamış BSL/SSL'i", def: false },
];

// CRT_FRAMES are the choices for the candle-range timeframe; auto is the
// ladder's setup rung.
export const CRT_FRAMES = [["auto", "Otomatik"], ["15m", "15 dakika"], ["1h", "1 saat"], ["4h", "4 saat"], ["1d", "Günlük"], ["1w", "Haftalık"], ["off", "Kapalı"]];

export const OPTION_DEFAULTS = { swing: 5, equalAtr: 0.1, minGapAtr: 0.1, displaceAtr: 1, htfSwing: 3 };
export const OPTION_RANGES = {
  swing: [2, 20, 1], equalAtr: [0.02, 0.5, 0.01], minGapAtr: [0.01, 1, 0.01], displaceAtr: [0.3, 3, 0.1], htfSwing: [1, 10, 1],
};

export const DEFAULTS = {
  mode: "entry",
  strict: true,      // entries only in a killzone at a setup zone
  history: false,
  show: Object.fromEntries(LAYERS.map((l) => [l.key, l.def !== false])),
  opts: { ...OPTION_DEFAULTS },
  crtFrame: "auto",
  smtWith: "",       // empty: the instrument's natural pair
  smtInverse: false, // only for a pair named by hand
  bias: {},          // a direction set by hand, by symbol
  // The card opens folded to one line: unfolded it covers the newest bars
  // under the session table, which is where the eye needs to be.
  card: false,
};

const STORE = "ict.v2";
const OLD_STORE = "ict.v1";

export function readPrefs(raw) {
  let saved = raw;
  if (saved === undefined) {
    try {
      saved = JSON.parse(localStorage.getItem(STORE) || "null") ?? JSON.parse(localStorage.getItem(OLD_STORE) || "null");
    } catch { saved = null; }
  }
  const p = structuredClone(DEFAULTS);
  if (!saved || typeof saved !== "object") return p;
  if (MODES.some((m) => m.key === saved.mode)) p.mode = saved.mode;
  for (const k of ["strict", "history", "card", "smtInverse"]) if (typeof saved[k] === "boolean") p[k] = saved[k];
  for (const k of Object.keys(p.show)) if (typeof saved.show?.[k] === "boolean") p.show[k] = saved.show[k];
  if (CRT_FRAMES.some(([k]) => k === saved.crtFrame)) p.crtFrame = saved.crtFrame;
  if (typeof saved.smtWith === "string" && /^[\w:.=^-]{0,40}$/.test(saved.smtWith)) p.smtWith = saved.smtWith;
  for (const [k, [lo, hi]] of Object.entries(OPTION_RANGES)) {
    const v = Number(saved.opts?.[k]);
    if (Number.isFinite(v) && v >= lo && v <= hi) p.opts[k] = v;
  }
  if (saved.bias && typeof saved.bias === "object") {
    for (const [sym, d] of Object.entries(saved.bias)) if ((d === "up" || d === "down") && sym.length <= 60) p.bias[sym] = d;
  }
  return p;
}

/* ── what to draw ───────────────────────────────────────────────────── */

const ARROW = { up: "↑", down: "↓" };
const MARK = { hit: " ✓", failed: " ✕", mixed: " ?" };
const breakName = (b) => (b.kind === "mss" ? "MSS" : "BOS");
const poolName = (p) => (p.side === "bsl" ? (p.points.length > 1 ? "EQH" : "BSL") : (p.points.length > 1 ? "EQL" : "SSL"));

// passes says whether an entry object is drawn: in the strict view only what
// formed at a setup zone, and — where killzones apply — inside one.
export function passes(tag, data, strict) {
  if (!strict) return true;
  return !!tag?.zone && (!data.killzones || !!tag?.kz);
}

const against = (tag) => tag?.align === "against";

// topFrame is the rung the direction is read on: the bias rung, or the setup
// rung on a chart with nothing above that.
const topFrame = (data) => data.bias || data.setup || null;

// since is where "now" begins for the entry layer: the open of the bias
// rung's candle still forming — today, on an intraday chart. Without history,
// triggers before it are yesterday's story.
export function since(data) {
  const top = topFrame(data);
  if (top?.forming) return top.forming.start;
  const secs = { "1d": 86400, "1w": 604800, "1M": 2592000 }[top?.frame] || 86400;
  return (data.at || 0) - secs;
}

// shapes turns a reading into the things to draw, in time and price, layer by
// layer; the painter only maps them to pixels. Live objects run to the right
// edge (end: null).
export function shapes(data, prefs) {
  const out = { boxes: [], lines: [], marks: [], breaks: [], ranges: [], smts: [], cisds: [], targets: [] };
  if (!data) return out;
  const { show, history, strict } = prefs;
  const rank = RANK[prefs.mode] || 3;
  const dir = data.direction?.used || "";
  const top = topFrame(data);
  const price = data.price;

  /* Yön: where the range's middle is, the day's open, and the level that
     would turn the direction — and a turn the forming candle is making. */
  if (show.eq && top?.range) {
    const r = top.range;
    out.lines.push({ layer: "bias", tone: "eq", price: r.eq, start: Math.min(r.highAt, r.lowAt), label: `${top.frame} EQ`, dash: [6, 4], width: 1 });
  }
  if (show.midnight && data.midnight) {
    out.lines.push({ layer: "bias", tone: "eq", price: data.midnight.price, start: data.midnight.at, label: "NY 00:00", dash: [1, 3], width: 1.25 });
  }
  if (show.invalid && data.invalid && dir) {
    out.lines.push({
      layer: "bias", tone: dir === "up" ? "down" : "up", price: data.invalid.price, start: data.invalid.at,
      label: `${data.direction.frame} geçersiz`, dash: [8, 4], width: 1.5,
    });
  }
  if (top?.forming?.break) {
    const b = top.forming.break;
    out.breaks.push({ ...b, layer: "bias", candidate: true, label: `${top.frame} ${breakName(b)} adayı ${ARROW[b.dir]}` });
  }
  if (rank < 2) return out;

  /* Kurulum: the setup rung's objects, thick and named with their frame. */
  const s = data.setup;
  if (s) {
    if (show.sfvg) {
      const eq = top?.range?.eq;
      const cands = [];
      for (const g of s.gaps || []) {
        if (g.state === "open") cands.push({ kind: "fvg", dir: g.dir, top: g.top, bottom: g.bottom, start: g.start, label: `${s.frame} FVG` });
        const inv = g.inversion;
        if (inv && !inv.end) cands.push({ kind: "ifvg", dir: g.dir === "up" ? "down" : "up", top: g.top, bottom: g.bottom, start: inv.at, label: `${s.frame} IFVG` });
      }
      // With a direction, the arrays to enter from: its way, in its half of
      // the range — discount for longs, premium for shorts.
      const right = cands.filter((b) => !dir || (b.dir === dir && (eq == null || (dir === "up" ? b.bottom <= eq : b.top >= eq))));
      const dist = (b) => (price >= b.bottom && price <= b.top ? 0 : Math.min(Math.abs(price - b.top), Math.abs(price - b.bottom)));
      right.sort((a, b) => dist(a) - dist(b));
      for (const b of right.slice(0, 4)) out.boxes.push({ ...b, layer: "setup", end: null, live: true });
    }
    if (show.sliq) {
      const open = (s.pools || []).filter((p) => !p.takenAt);
      const above = open.filter((p) => p.price > price).sort((a, b) => a.price - b.price).slice(0, 2);
      const below = open.filter((p) => p.price <= price).sort((a, b) => b.price - a.price).slice(0, 2);
      for (const p of [...above, ...below]) {
        out.lines.push({ layer: "setup", tone: "liq", price: p.price, start: p.points[0], points: p.points, side: p.side, label: `${s.frame} ${poolName(p)}`, dash: [5, 3], width: 1.5, atStart: true });
      }
    }
    if (show.sstruct) {
      const b = (s.breaks || []).at(-1);
      if (b) out.breaks.push({ ...b, layer: "setup", label: `${s.frame} ${breakName(b)}` });
      const f = s.forming?.break;
      if (f && s !== top) out.breaks.push({ ...f, layer: "setup", candidate: true, label: `${s.frame} ${breakName(f)} adayı ${ARROW[f.dir]}` });
    }
  }
  if (show.crt) {
    const all = data.crt || [];
    for (const r of all) {
      if (r.state === "open") out.ranges.push({ ...r, layer: "setup", live: true, label: `${r.frame} CRT` });
    }
    if (history) {
      for (const r of all) if (r.state !== "open") out.ranges.push({ ...r, layer: "setup", live: false, label: `${r.frame} CRT${MARK[r.state] || ""}` });
    }
    if (data.crtForming) out.ranges.push({ ...data.crtForming, layer: "setup", live: true, candidate: true, label: `${data.crtForming.frame} CRT adayı` });
  }
  if (show.ipda) {
    const merged = [];
    for (const l of data.ipda || []) {
      // A lookback extreme price has already traded through today is
      // liquidity taken: it is no longer drawn.
      for (const [side, p, at, taken] of [["bsl", l.high, l.highAt, l.highTaken], ["ssl", l.low, l.lowAt, l.lowTaken]]) {
        if (taken) continue;
        const m = merged.find((x) => x.price === p && x.side === side);
        if (m) m.days.push(l.days);
        else merged.push({ side, price: p, at, days: [l.days] });
      }
    }
    for (const m of merged) {
      out.lines.push({ layer: "setup", tone: "muted", price: m.price, start: m.at, side: m.side, label: `IPDA ${m.days.join("·")} ${m.side === "bsl" ? "tepe" : "dip"}`, dash: [1, 3], width: 1 });
    }
  }
  if (show.target && dir && data.draws?.length) {
    out.targets.push({ ...data.draws[0], dir });
  }
  if (rank < 3) return out;

  /* Giriş: the chart's own triggers, filtered, faded when against the bias.
     Without history only today's — since the bias candle opened. */
  const from = history ? -Infinity : since(data);
  const ok = (tag) => passes(tag, data, strict);
  if (show.efvg) {
    for (const g of data.gaps || []) {
      if (ok(g.tag) && (g.state === "open" || (history && g.known >= from))) {
        out.boxes.push({
          kind: "fvg", layer: "entry", dir: g.dir, top: g.top, bottom: g.bottom, start: g.start,
          end: g.state === "open" ? null : g.end, live: g.state === "open", dim: against(g.tag), label: "FVG", tag: g.tag,
        });
      }
      const inv = g.inversion;
      if (inv && ok(inv.tag) && (!inv.end || history)) {
        out.boxes.push({
          kind: "ifvg", layer: "entry", dir: g.dir === "up" ? "down" : "up", top: g.top, bottom: g.bottom, start: inv.at,
          end: inv.end || null, live: !inv.end, dim: against(inv.tag), label: "IFVG", tag: inv.tag,
        });
      }
    }
  }
  for (const p of data.pools || []) {
    if (show.eliq && !p.takenAt) {
      out.lines.push({ layer: "entry", tone: "liq", price: p.price, start: p.points[0], points: p.points, side: p.side, label: poolName(p), dash: [5, 3], width: 1, atStart: true });
    }
    if (show.sweep && p.swept && p.takenAt >= from && ok(p.tag)) {
      out.marks.push({ side: p.side, price: p.price, start: p.points[0], at: p.takenAt, reach: p.reach, label: poolName(p), dim: against(p.tag), tag: p.tag });
    }
  }
  for (const b of data.breaks || []) {
    if (b.at < from || !ok(b.tag) || !(b.kind === "mss" ? show.mss : show.bos)) continue;
    out.breaks.push({ ...b, layer: "entry", dim: against(b.tag), label: breakName(b) });
  }
  if (show.cisd) {
    for (const c of data.cisd || []) {
      if (c.at >= from && ok(c.tag)) out.cisds.push({ ...c, dim: against(c.tag), label: "CISD" });
    }
  }
  if (show.smt) {
    for (const d of data.smt || []) {
      if (d.to >= from && ok(d.tag)) out.smts.push({ ...d, dim: against(d.tag), label: `SMT · ${shortName(d.with)}` });
    }
  }
  return out;
}

// shortName is a pair as the label writes it: ETH, GBPUSD, SI, NDX.
export function shortName(ref) {
  const bare = String(ref || "").split(":").pop();
  return bare.replace(/^\^/, "").replace(/=X$|=F$|\.NYB$/, "").replace(/USDT$/, "") || bare;
}

/* ── the card ───────────────────────────────────────────────────────── */

// cardModel is what the reading card says, worked out from a reading at a
// moment (Unix seconds): the direction and why, how the three rungs line up,
// where price is drawn, the latest trigger, what would turn it, and how long
// until the candles that decide the candidates close.
export function cardModel(data, now) {
  if (!data) return null;
  const d = data.direction || {};
  const dir = d.used || "";
  const top = topFrame(data);
  const s = data.setup;
  const m = { dir, frame: d.frame || "", manual: !!d.manual, auto: d.auto || "", why: "", checks: [], grade: "", target: null, trigger: null, invalid: null, closes: [], pending: [] };

  const lastBreak = top?.breaks?.at(-1);
  const reasons = [];
  if (lastBreak) reasons.push({ text: `${top.frame} ${breakName(lastBreak)} ${ARROW[lastBreak.dir]}`, at: lastBreak.at });
  if (d.zone) reasons.push({ text: `${d.zone} %${Math.round((d.position || 0) * 100)}` });
  m.why = reasons;

  // The latest trigger anywhere today that passes the strict filter.
  const today = since(data);
  const triggers = [
    ...(data.cisd || []).map((c) => ({ kind: "CISD", dir: c.dir, at: c.at, tag: c.tag })),
    ...(data.breaks || []).filter((b) => b.kind === "mss").map((b) => ({ kind: "MSS", dir: b.dir, at: b.at, tag: b.tag })),
  ].filter((t) => passes(t.tag, data, true)).sort((a, b) => a.at - b.at);
  const trig = triggers.at(-1) || null;
  if (trig) m.trigger = { ...trig, frame: data.interval, today: trig.at >= today };

  if (dir) {
    const setupWith = !!s && (s.trend === dir || (data.crt || []).some((r) => r.state === "open" && r.dir === dir));
    m.checks = [
      { frame: m.frame, ok: true, title: "yön" },
      ...(s && s !== top ? [{ frame: s.frame, ok: setupWith, title: "kurulum" }] : []),
      { frame: data.interval, ok: !!m.trigger && m.trigger.today && m.trigger.dir === dir, title: "tetik" },
    ];
    const n = m.checks.filter((c) => c.ok).length;
    m.grade = n === m.checks.length ? "A+" : n === m.checks.length - 1 ? "B" : "C";
  }
  if (data.draws?.length && dir) {
    const t = data.draws[0];
    m.target = { ...t, pct: data.price ? (t.price - data.price) / data.price * 100 : 0 };
  }
  if (data.invalid && dir) m.invalid = { price: data.invalid.price, side: dir === "up" ? "altında" : "üstünde" };

  for (const r of [s, data.bias]) {
    if (r?.forming && r.forming.end > now) m.closes.push({ frame: r.frame, left: r.forming.end - now });
  }
  for (const r of [data.bias, s]) {
    const b = r?.forming?.break;
    if (b) m.pending.push(`${r.frame} ${breakName(b)} ${ARROW[b.dir]} adayı`);
  }
  if (data.crtForming) m.pending.push(`${data.crtForming.frame} CRT ${ARROW[data.crtForming.dir]} adayı`);
  return m;
}

// cardLine is the card folded to one line: the direction and its grade,
// where price is drawn, and the latest trigger with its time.
export function cardLine(m, fmt = String, when = String) {
  if (!m) return "";
  const parts = [`${m.dir ? ARROW[m.dir] : "–"} ${m.frame}${m.grade ? ` ${m.grade}` : ""}`];
  if (m.target) parts.push(`Hedef ${fmt(m.target.price)}`);
  if (m.trigger) parts.push(`${m.trigger.frame} ${m.trigger.kind} ${ARROW[m.trigger.dir]} ${when(m.trigger.at)}`);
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
  clock: 0,        // the card's countdown
  lastLoad: 0,
  error: "",
  host: null,      // the strip's ICT group
  card: null,      // the reading card
  env: null,
  painted: { boxes: 0, lines: 0, marks: 0, breaks: 0, ranges: 0, smts: 0, cisds: 0, targets: 0 }, // for the browser tests
};

function savePrefs() {
  try { localStorage.setItem(STORE, JSON.stringify(S.prefs)); } catch { /* a preference */ }
}

// initICT wires the layer to the main chart.
//   host        the strip element the controls go in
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
  const q = new URLSearchParams({
    symbol, interval, swing: o.swing, eq: o.equalAtr, gap: o.minGapAtr, disp: o.displaceAtr, htf: o.htfSwing,
    crt: S.prefs.crtFrame, smt: S.prefs.smtWith || "auto",
  });
  if (S.prefs.smtWith && S.prefs.smtInverse) q.set("inv", "1");
  if (S.prefs.bias[symbol]) q.set("bias", S.prefs.bias[symbol]);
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

// paintICT draws the reading under the drawings and over the session boxes.
//   view.ts, view.series, view.logicalFromTime, view.font
//   view.lastIndex  the newest bar on screen (replay-aware)
export function paintICT(ctx, env, view) {
  S.painted = { boxes: 0, lines: 0, marks: 0, breaks: 0, ranges: 0, smts: 0, cisds: 0, targets: 0 };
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
  const up = css("--up"), down = css("--down"), liq = css("--ict-liq"), sweep = css("--ict-sweep"), eqc = css("--ict-eq");
  const tone = (t) => ({ up, down, liq, eq: eqc, muted: liq, sweep }[t] || liq);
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
  // The setup rung is drawn heavier than the chart's own: the eye should find
  // the zone first and the trigger inside it second.
  const heavy = (o) => o.layer === "setup" || o.layer === "bias";
  const fade = (o, a) => (o.dim ? "4d" : a);
  // Labels written at the right edge are spread so none sits on another.
  const edge = [];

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
    ctx.fillStyle = color + (b.dim ? "0d" : b.live ? (heavy(b) ? "2e" : b.kind === "ifvg" ? "1a" : "1f") : "12");
    ctx.fillRect(L, top, R - L, h);
    if (b.live) {
      ctx.strokeStyle = color + fade(b, heavy(b) ? "cc" : "8c");
      ctx.lineWidth = heavy(b) ? 1.5 : 1;
      ctx.setLineDash(b.kind === "ifvg" ? [4, 3] : []);
      ctx.strokeRect(Math.round(L) + 0.5, Math.round(top) + 0.5, Math.round(R - L) - 1, Math.round(h) - 1);
      ctx.setLineDash([]);
      if (h >= 11 && R - L >= 34) {
        ctx.font = font(heavy(b) ? 10.5 : 10, heavy(b) ? 700 : 600);
        ctx.textBaseline = "middle";
        ctx.fillStyle = color + fade(b, "");
        halo(b.label, Math.max(L, x0) + 4, top + h / 2);
      }
    }
    S.painted.boxes++;
  }

  // Levels: liquidity, the range's middle, the day's open, the invalidation
  // and the IPDA extremes. A pool's name sits at its swing; the others are
  // named at the right edge, where the eye reads a level's price.
  for (const l of sh.lines) {
    const x0 = lx(l.start);
    const x1 = l.end == null ? now : lx(l.end);
    const yy = y(l.price);
    if (x0 === null || x1 === null || yy === null || !visible(x0, x1) || yy < -4 || yy > bottom + 4) continue;
    const py = Math.round(yy) + 0.5;
    const color = tone(l.tone);
    ctx.strokeStyle = color + (l.tone === "muted" ? "8c" : "c0");
    ctx.lineWidth = l.width || 1;
    ctx.setLineDash(l.dash || []);
    ctx.beginPath();
    ctx.moveTo(Math.max(0, x0), py);
    ctx.lineTo(Math.min(paneW, x1), py);
    ctx.stroke();
    ctx.setLineDash([]);
    if (l.points?.length > 1) {
      ctx.fillStyle = color;
      for (const t of l.points) {
        const px = lx(t);
        if (px === null || px < 0 || px > paneW) continue;
        ctx.beginPath(); ctx.arc(px, py, 2.5, 0, Math.PI * 2); ctx.fill();
      }
    }
    if (l.atStart && x0 >= 0) {
      ctx.font = font(10, heavy(l) ? 700 : 600);
      ctx.fillStyle = color;
      ctx.textBaseline = l.side === "bsl" ? "bottom" : "top";
      halo(l.label, x0 + 3, l.side === "bsl" ? py - 2 : py + 2);
    } else {
      edge.push({ y: py, x: Math.min(paneW, x1), text: l.label, color, weight: heavy(l) ? 700 : 600 });
    }
    S.painted.lines++;
  }

  // The target: a short heavy stroke at the right edge in the direction's
  // colour, so where price is drawn reads at a glance.
  for (const t of sh.targets) {
    const yy = y(t.price);
    if (yy === null || yy < -4 || yy > bottom + 4) continue;
    const py = Math.round(yy) + 0.5;
    const color = t.dir === "up" ? up : down;
    ctx.strokeStyle = color;
    ctx.lineWidth = 2.5;
    ctx.beginPath(); ctx.moveTo(Math.max(0, now - 46), py); ctx.lineTo(now, py); ctx.stroke();
    edge.push({ y: py, x: now - 50, text: `Hedef · ${t.label.split(" · ")[0]}`, color, weight: 700 });
    S.painted.targets++;
  }

  // Sweeps: the taken level up to the bar that took it, and a cross on the
  // wick that went through.
  for (const m of sh.marks) {
    const x0 = lx(m.start), xa = lx(m.at);
    const yp = y(m.price), yr = y(m.reach);
    if (x0 === null || xa === null || yp === null || yr === null || !visible(Math.min(x0, xa), xa)) continue;
    const py = Math.round(yp) + 0.5;
    ctx.strokeStyle = sweep + fade(m, "99");
    ctx.lineWidth = 1;
    ctx.setLineDash([2, 3]);
    ctx.beginPath(); ctx.moveTo(Math.max(0, x0), py); ctx.lineTo(xa, py); ctx.stroke();
    ctx.setLineDash([]);
    ctx.strokeStyle = sweep + fade(m, "");
    ctx.lineWidth = 1.5;
    const s = 3.5;
    ctx.beginPath();
    ctx.moveTo(xa - s, yr - s); ctx.lineTo(xa + s, yr + s);
    ctx.moveTo(xa + s, yr - s); ctx.lineTo(xa - s, yr + s);
    ctx.stroke();
    ctx.font = font(10, 600);
    ctx.fillStyle = sweep + fade(m, "");
    ctx.textBaseline = m.side === "bsl" ? "bottom" : "top";
    ctx.textAlign = "center";
    halo(m.label, xa, m.side === "bsl" ? yr - 6 : yr + 6);
    ctx.textAlign = "left";
    S.painted.marks++;
  }

  // Breaks: from the swing broken to the bar that closed through it, solid
  // when that bar was displacement, the name over the middle. A candidate —
  // a close the forming candle has not made yet — runs dashed to the edge.
  for (const b of sh.breaks) {
    const x0 = lx(b.from), x1 = b.candidate ? now : lx(b.at);
    const yy = y(b.price);
    if (x0 === null || x1 === null || yy === null || !visible(x0, x1) || yy < -4 || yy > bottom + 4) continue;
    const color = b.dir === "up" ? up : down;
    const py = Math.round(yy) + 0.5;
    const hv = heavy(b);
    ctx.strokeStyle = color + fade(b, b.strong && !b.candidate ? "e6" : "99");
    ctx.lineWidth = hv ? 2 : b.strong ? 1.5 : 1;
    ctx.setLineDash(b.candidate ? [3, 3] : b.strong ? [] : [4, 3]);
    ctx.beginPath(); ctx.moveTo(Math.max(0, x0), py); ctx.lineTo(Math.min(paneW, x1), py); ctx.stroke();
    ctx.setLineDash([]);
    ctx.font = font(hv ? 10.5 : 10, b.kind === "mss" || hv ? 700 : 600);
    ctx.fillStyle = color + fade(b, "");
    ctx.textAlign = "center";
    ctx.textBaseline = b.dir === "up" ? "bottom" : "top";
    halo(b.label, (Math.max(0, x0) + Math.min(paneW, x1)) / 2, b.dir === "up" ? py - 2 : py + 2);
    ctx.textAlign = "left";
    S.painted.breaks++;
  }

  // CISDs: the open of the run that was turned, from the run's first candle
  // to the close through it.
  for (const c of sh.cisds) {
    const x0 = lx(c.from), x1 = lx(c.at);
    const yy = y(c.level);
    if (x0 === null || x1 === null || yy === null || !visible(x0, x1) || yy < -4 || yy > bottom + 4) continue;
    const color = c.dir === "up" ? up : down;
    const py = Math.round(yy) + 0.5;
    ctx.strokeStyle = color + fade(c, "b3");
    ctx.lineWidth = 1;
    ctx.setLineDash([3, 2]);
    ctx.beginPath(); ctx.moveTo(x0, py); ctx.lineTo(x1, py); ctx.stroke();
    ctx.setLineDash([]);
    ctx.beginPath(); ctx.arc(x1, py, 2.5, 0, Math.PI * 2); ctx.fillStyle = color + fade(c, ""); ctx.fill();
    ctx.font = font(9.5, 600);
    ctx.textAlign = "center";
    ctx.textBaseline = c.dir === "up" ? "top" : "bottom";
    halo(c.label, (x0 + x1) / 2, c.dir === "up" ? py + 2 : py - 2);
    ctx.textAlign = "left";
    S.painted.cisds++;
  }

  // Candle ranges: the first candle's range as a dashed frame over the two
  // higher-timeframe candles, the second's run past it dotted, and the target
  // — the far end — carried on until it is reached or the read fails. One the
  // forming candle is making is drawn fainter, its frame open to the right.
  for (const r of sh.ranges) {
    const xs = left(r.start), xe = r.candidate ? now : left(r.end);
    const xt = r.at ? right(r.at) : now;
    const yh = y(r.high), yl = y(r.low), ys = y(r.sweep), yt = y(r.target);
    if (xs === null || xe === null || xt === null || yh === null || yl === null || !visible(xs, Math.max(xe, xt))) continue;
    const color = r.dir === "up" ? up : down;
    const a = r.live ? "" : "66";
    const top = Math.round(Math.min(yh, yl)) + 0.5, h = Math.round(Math.abs(yl - yh));
    ctx.fillStyle = color + (r.candidate ? "08" : "0d");
    ctx.fillRect(Math.max(0, xs), top, Math.min(paneW, xe) - Math.max(0, xs), h);
    ctx.strokeStyle = color + (a || (r.candidate ? "73" : "99"));
    ctx.lineWidth = 1.5;
    ctx.setLineDash(r.candidate ? [2, 4] : [3, 3]);
    ctx.strokeRect(Math.round(xs) + 0.5, top, Math.round(xe - xs), h);
    if (ys !== null) {
      const xm = left(r.mid);
      ctx.setLineDash([1, 2]);
      ctx.beginPath(); ctx.moveTo(xm ?? xs, Math.round(ys) + 0.5); ctx.lineTo(xe, Math.round(ys) + 0.5); ctx.stroke();
    }
    if (yt !== null && !r.candidate) {
      const ty = Math.round(yt) + 0.5;
      ctx.setLineDash([6, 3]);
      ctx.lineWidth = 2;
      ctx.strokeStyle = color + (a || "d9");
      ctx.beginPath(); ctx.moveTo(xe, ty); ctx.lineTo(Math.min(paneW, xt), ty); ctx.stroke();
      ctx.setLineDash([]);
      ctx.font = font(10.5, 700);
      ctx.fillStyle = color + a;
      ctx.textBaseline = r.dir === "up" ? "bottom" : "top";
      halo(r.label, Math.max(0, xe) + 4, r.dir === "up" ? ty - 3 : ty + 3);
    } else if (r.candidate) {
      ctx.setLineDash([]);
      ctx.font = font(10, 600);
      ctx.fillStyle = color + "b3";
      ctx.textBaseline = "bottom";
      halo(r.label, Math.max(0, xs) + 4, top - 2);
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
    ctx.strokeStyle = color + fade(d, "cc");
    ctx.lineWidth = 1.5;
    ctx.setLineDash([2, 2]);
    ctx.beginPath(); ctx.moveTo(x0, y0); ctx.lineTo(x1, y1); ctx.stroke();
    ctx.setLineDash([]);
    ctx.font = font(10, 700);
    ctx.fillStyle = color + fade(d, "");
    ctx.textAlign = "center";
    ctx.textBaseline = d.dir === "down" ? "bottom" : "top";
    halo(d.label, x1, d.dir === "down" ? y1 - 14 : y1 + 14);
    ctx.textAlign = "left";
    S.painted.smts++;
  }

  // The right-edge names, spread apart, each just above its own line.
  if (edge.length) {
    const ys = layoutLabels(edge.map((e) => e.y - 2), 12, bottom - 2);
    ctx.textAlign = "right";
    ctx.textBaseline = "bottom";
    edge.forEach((e, i) => {
      ctx.font = font(10, e.weight);
      ctx.fillStyle = e.color;
      halo(e.text, e.x - 4, ys[i]);
    });
    ctx.textAlign = "left";
  }
}

/* ── the strip ──────────────────────────────────────────────────────── */

function renderStrip() {
  const host = S.host;
  if (!host) return;
  const L = S.data?.ladder;
  const toggle = (key, label, title, on, onclick, disabled = false) => el("button", {
    type: "button", class: `go-ict-chip${on ? " on" : ""}`, "data-toggle": key, "aria-pressed": on ? "true" : "false",
    title, text: label, disabled: disabled ? "disabled" : null, onclick,
  });
  host.replaceChildren(
    el("span", {
      class: "go-ict-tag", text: "ICT",
      title: L ? `Yön ${L.bias || L.setup} → kurulum ${L.setup || "—"} → giriş ${L.chart}${S.data.replay ? " · geri oynatılan an" : ""}` : "",
    }),
    el("span", { class: "go-ict-seg", role: "group", "aria-label": "Görünüm" }, MODES.map((m) => el("button", {
      type: "button", class: `go-ict-chip${S.prefs.mode === m.key ? " on" : ""}`, "data-mode": m.key,
      "aria-pressed": S.prefs.mode === m.key ? "true" : "false", title: m.title, text: m.label,
      onclick: () => { S.prefs.mode = m.key; savePrefs(); renderStrip(); S.env?.redraw(); },
    }))),
    toggle("strict", "Sıkı", "Giriş tetikleri yalnız killzone içinde ve kurulum periyodunun bir bölgesinde (FVG, likidite, CRT) oluştuysa çizilir. Kapalıyken hepsi çizilir; yöne ters olanlar soluk.",
      S.prefs.strict, () => { S.prefs.strict = !S.prefs.strict; savePrefs(); renderStrip(); renderCard(); S.env?.redraw(); }, S.prefs.mode !== "entry"),
    toggle("history", "Geçmiş", "Açıkken bugünden önceki tetikler, dolmuş boşluklar ve sonuçlanmış CRT'ler de çizilir",
      S.prefs.history, () => { S.prefs.history = !S.prefs.history; savePrefs(); renderStrip(); S.env?.redraw(); }),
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
  const head = m.dir ? `${ARROW[m.dir]} ${DIR_NAME[m.dir]}` : "Yön yok";
  if (!S.prefs.card) {
    card.classList.add("folded");
    card.replaceChildren(el("button", {
      type: "button", class: "ict-card-pill", title: "Okuma kartını aç: neden, hiza, hedef, tetik, geçersiz seviye, kapanışa kalan süre",
      text: cardLine(m, fmt, when),
      onclick: () => { S.prefs.card = true; savePrefs(); renderCard(); },
    }));
    placeCard();
    return;
  }
  card.classList.remove("folded");
  const sym = S.data.symbol;
  const rows = [];
  const row = (label, kids, title) => rows.push(el("div", { class: "ict-row", title: title || null }, [el("span", { class: "ict-k", text: label }), el("span", { class: "ict-v" }, kids)]));
  if (m.why.length) row("Neden", [m.why.map((r) => r.at ? `${r.text} · ${when(r.at)}` : r.text).join(" · ")]);
  if (m.checks.length) {
    row("Hiza", m.checks.map((c) => el("span", { class: c.ok ? "ict-ok" : "ict-no", title: c.title, text: `${c.ok ? "✓" : "✕"} ${c.frame} ` })),
      "Yön, kurulum ve tetik periyotları aynı yönü gösteriyor mu: üçü de ✓ ise A+");
  }
  if (m.target) {
    const pct = m.target.pct;
    row("Hedef", [`${fmt(m.target.price)} · ${m.target.label.split(" · ").slice(0, 3).join(" · ")} (${pct >= 0 ? "+" : ""}${pct.toFixed(2).replace(".", ",")}%)`], m.target.label);
  }
  if (m.trigger) {
    const t = m.trigger, tag = t.tag || {};
    row("Tetik", [el("span", { class: m.dir && t.dir !== m.dir ? "ict-no" : "", text: `${t.frame} ${t.kind} ${ARROW[t.dir]} ${when(t.at)}${tag.kz ? ` · ${tag.kz}` : ""}${tag.zone ? ` · ${tag.zone}` : ""}` })],
      "Sıkı süzgeçten geçen son CISD ya da MSS");
  } else {
    row("Tetik", [el("span", { class: "muted", text: "süzgeçten geçen tetik yok" })]);
  }
  if (m.invalid) row("Geçersiz", [`${fmt(m.invalid.price)} ${m.invalid.side} ${m.frame} kapanışı`], "Yön periyodunda bu swing'in ötesinde kapanış yönü çevirir");
  if (m.closes.length) row("Kapanış", [m.closes.map((c) => `${c.frame} ${countdown(c.left)}`).join(" · ")], "Adayları kesinleştirecek mumların kapanışına kalan süre");
  if (m.pending.length) row("Aday", [el("span", { class: "ict-cand", text: `${m.pending.join(" · ")} — kapanışta kesinleşir` })]);

  const select = el("select", {
    class: "ict-bias", title: "Yön: otomatik (yön periyodunun yapısı) ya da elle",
    onchange: (ev) => {
      const v = ev.target.value;
      if (v === "auto") delete S.prefs.bias[sym]; else S.prefs.bias[sym] = v;
      savePrefs();
      load();
    },
  }, [
    el("option", { value: "auto", text: `Oto${m.auto ? ` ${ARROW[m.auto]}` : ""}`, selected: !m.manual ? "selected" : null }),
    el("option", { value: "up", text: "Elle ↑", selected: m.manual && m.dir === "up" ? "selected" : null }),
    el("option", { value: "down", text: "Elle ↓", selected: m.manual && m.dir === "down" ? "selected" : null }),
  ]);
  card.replaceChildren(
    el("div", { class: "ict-head" }, [
      el("b", { class: "ict-dir", text: head }),
      el("span", { class: "ict-frame", text: m.frame }),
      ...(m.grade ? [el("span", { class: `ict-grade g-${m.grade === "A+" ? "a" : m.grade.toLowerCase()}`, text: m.grade, title: "Hizalama notu" })] : []),
      el("span", { class: "spacer" }),
      select,
      el("button", { type: "button", class: "ict-fold", text: "–", title: "Kartı katla", "aria-label": "Kartı katla", onclick: () => { S.prefs.card = false; savePrefs(); renderCard(); } }),
    ]),
    ...rows,
  );
  placeCard();
}

/* ── settings ───────────────────────────────────────────────────────── */

const FIELDS = [
  { key: "swing", label: "Swing gücü", unit: "bar", hint: "Grafik periyodunda bir tepe/dibin her iki yanında kaç bar daha alçak/yüksek olmalı. Büyüdükçe daha az ve daha önemli seviye; o kadar bar sonra bilinir." },
  { key: "htfSwing", label: "Üst periyot swing", unit: "bar", hint: "Kurulum ve yön periyotlarında swing gücü. Orada bir bar bir seans ya da gün olduğu için daha küçük: günlükte 5 bar yönü bir hafta geç bırakırdı." },
  { key: "equalAtr", label: "Eşit tepe/dip", unit: "× ATR", hint: "İki tepe (dip) bu kadar yakınsa tek likidite havuzu (EQH/EQL) sayılır." },
  { key: "minGapAtr", label: "En küçük FVG", unit: "× ATR", hint: "Bundan küçük boşluklar gürültü sayılır, gösterilmez." },
  { key: "displaceAtr", label: "Hareket mumu", unit: "× ATR", hint: "Kırılım mumunun gövdesi en az bu kadarsa kırılım güçlü (displacement) sayılır, düz çizilir." },
];

const LAYER_TITLE = { bias: "Yön", setup: "Kurulum", entry: "Giriş" };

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
  const L = S.data?.ladder;
  grid.append(el("label", { text: "CRT periyodu", title: "İki mumun okunduğu üst periyot. Otomatik: kurulum periyodu (1m→15m, 5m→1h, 15m/30m→4h, 1h→günlük, 4h/günlük→haftalık)." }));
  grid.append(el("select", {
    onchange: (ev) => { S.prefs.crtFrame = ev.target.value; savePrefs(); load(); },
  }, CRT_FRAMES.map(([k, label]) => el("option", { value: k, text: k === "auto" && L?.setup ? `${label} (${L.setup})` : label, selected: S.prefs.crtFrame === k ? "selected" : null }))));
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
  // What each view is made of.
  const layers = el("div", { class: "go-ict-layers" });
  for (const group of ["bias", "setup", "entry"]) {
    layers.append(el("div", { class: "go-ict-layer" }, [
      el("b", { text: LAYER_TITLE[group] }),
      ...LAYERS.filter((l) => l.layer === group).map((l) => el("label", { class: "go-ict-check", title: l.title }, [
        el("input", {
          type: "checkbox", "data-layer": l.key, checked: S.prefs.show[l.key] ? "checked" : null,
          onchange: (ev) => { S.prefs.show[l.key] = ev.target.checked; savePrefs(); S.env.redraw(); },
        }),
        el("span", { text: l.label }),
      ])),
    ]));
  }
  const panel = el("div", { class: "popover ind-settings go-ict-settings" }, [
    el("div", { class: "pop-head" }, [el("span", { text: "ICT bulucu" }), el("button", { type: "button", class: "ghost", text: "✕", "aria-label": "Kapat", onclick: close })]),
    el("div", {
      class: "pop-sub muted",
      text: `${L ? `Bu grafikte yön ${L.bias || L.setup}, kurulum ${L.setup || "—"}, giriş ${L.chart}. ` : ""}Hepsi yalnız kapanmış barlardan okunur ve sonradan değişmez; adaylar (kesikli) üst periyot mumu kapanınca kesinleşir. ATR: son 14 barın ortalama gerçek aralığı.`,
    }),
    grid,
    layers,
    el("div", { class: "ind-set-foot" }, [
      el("button", {
        type: "button", class: "ghost", text: "Varsayılan",
        onclick: () => {
          const keep = S.prefs.bias;
          S.prefs = { ...structuredClone(DEFAULTS), mode: S.prefs.mode, card: S.prefs.card, bias: keep };
          savePrefs();
          load();
          renderStrip();
          S.env.redraw();
          openSettings(anchor);
        },
      }),
    ]),
  ]);
  S.env.openPanel(panel, anchor);
}

// For tests and the console.
export const _ict = { S, load, renderCard };
