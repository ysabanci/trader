// Key levels and the session table: the period opens and previous highs and
// lows SpacemanBTC's Key Levels draws on TradingView, and the killzone
// statistics TFO's Killzones & Pivots prints in the corner — on this chart, on
// every timeframe.
//
// The server reads them (internal/keylevels): a minute chart holding a week of
// bars still has to know where the month opened, and a session's hit rate
// needs weeks of quarter hours. What happens here is the part that needs a
// screen: a line from where each period opened to a label past the last bar,
// labels that never sit on top of one another, the table, and live prices
// folded in between readings so the table never waits for the next one.
//
//   deno run --allow-read web/tests/keylevels_test.js

import { el, api, css, onTheme } from "./core.js";
import { logicalToX } from "./coords.js";
import { KILLZONES } from "./sessions.js";
import { noteLabel, noteCover, nameColumn } from "./labels.js";

/* ── catalogue ──────────────────────────────────────────────────────── */

// The periods, each with the colour its lines wear — the families
// SpacemanBTC's Key Levels draws them in on TradingView: the day light blue,
// the week yellow, the month green, the quarter red — and the colour its
// table row wears, which is the TFO table's own (blue, teal, red). The year,
// rarely switched on, takes the neutral ink.
export const FRAMES = {
  day: { token: "--kl-day", name: "Günlük", row: "PD", rowTitle: "Gün", rowColor: "#2962ff" },
  week: { token: "--kl-week", name: "Haftalık", row: "PW", rowTitle: "Hafta", rowColor: "#089981" },
  month: { token: "--kl-month", name: "Aylık", row: "PM", rowTitle: "Ay", rowColor: "#f23645" },
  quarter: { token: "--kl-quarter", name: "Çeyrek" },
  year: { token: "--kl-year", name: "Yıllık" },
  // The Asian range wears its killzone's colour, as its box does.
  asia: { token: "--kl-asia", name: "Asya" },
};

// Every line that can be drawn, in the order a merged label lists them. The
// names are the ones on TradingView, which is where they are read every day.
export const LEVELS = [
  { key: "do", frame: "day", part: "open", short: "DO", long: "Daily Open" },
  { key: "pdh", frame: "day", part: "high", short: "PDH", long: "Prev Day High", sw: "pdhl" },
  { key: "pdl", frame: "day", part: "low", short: "PDL", long: "Prev Day Low", sw: "pdhl" },
  { key: "pdm", frame: "day", part: "mid", short: "PDM", long: "Prev Day Mid" },
  { key: "wo", frame: "week", part: "open", short: "WO", long: "Weekly Open" },
  { key: "pwh", frame: "week", part: "high", short: "PWH", long: "Prev Week High", sw: "pwhl" },
  { key: "pwl", frame: "week", part: "low", short: "PWL", long: "Prev Week Low", sw: "pwhl" },
  { key: "pwm", frame: "week", part: "mid", short: "PWM", long: "Prev Week Mid" },
  { key: "mo", frame: "month", part: "open", short: "MO", long: "Monthly Open" },
  { key: "pmh", frame: "month", part: "high", short: "PMH", long: "Prev Month High", sw: "pmhl" },
  { key: "pml", frame: "month", part: "low", short: "PML", long: "Prev Month Low", sw: "pmhl" },
  { key: "pmm", frame: "month", part: "mid", short: "PMM", long: "Prev Month Mid" },
  { key: "qo", frame: "quarter", part: "open", short: "QO", long: "Quarterly Open" },
  { key: "yo", frame: "year", part: "open", short: "YO", long: "Yearly Open" },
  { key: "ash", frame: "asia", part: "high", short: "AsH", long: "Asia High", sw: "asia" },
  { key: "asl", frame: "asia", part: "low", short: "AsL", long: "Asia Low", sw: "asia" },
];

// The switches in the settings panel. A high and its low go together: one
// without the other is half a range.
export const SWITCHES = [
  { key: "do", frame: "day", label: "Açılış" },
  { key: "pdhl", frame: "day", label: "Önceki yüksek/düşük" },
  { key: "pdm", frame: "day", label: "Önceki orta" },
  { key: "wo", frame: "week", label: "Açılış" },
  { key: "pwhl", frame: "week", label: "Önceki yüksek/düşük" },
  { key: "pwm", frame: "week", label: "Önceki orta" },
  { key: "mo", frame: "month", label: "Açılış" },
  { key: "pmhl", frame: "month", label: "Önceki yüksek/düşük" },
  { key: "pmm", frame: "month", label: "Önceki orta" },
  { key: "qo", frame: "quarter", label: "Açılış" },
  { key: "yo", frame: "year", label: "Açılış" },
  { key: "asia", frame: "asia", label: "Son seansın yüksek/düşüğü" },
];

// The table's rows: four killzones by default, as on the trader's
// TradingView, then the day, week and month.
const ROWS = [
  ...KILLZONES.map((z) => ({ key: z.name, name: z.name, label: z.short, color: z.color, session: true })),
  { key: "day", frame: "day" },
  { key: "week", frame: "week" },
  { key: "month", frame: "month" },
];

export const DEFAULTS = {
  levelsOn: true,
  tableOn: true,
  levels: { do: true, pdhl: true, pdm: true, wo: true, pwhl: true, pwm: true, mo: true, pmhl: false, pmm: false, qo: true, yo: false, asia: false },
  labels: "long",
  prices: false,
  rows: { "Asya": true, "Londra": true, "NY AM": true, "NY öğle": false, "NY PM": true, day: true, week: true, month: true },
  pos: "tr",
  n: 20,
};

const STORE = "keylevels.v1";
const SHORT = Object.fromEntries(KILLZONES.map((z) => [z.name, z.short]));

export function readPrefs(raw) {
  let saved = raw;
  if (saved === undefined) {
    try { saved = JSON.parse(localStorage.getItem(STORE) || "null"); } catch { saved = null; }
  }
  const p = structuredClone(DEFAULTS);
  if (!saved || typeof saved !== "object") return p;
  for (const k of ["levelsOn", "tableOn", "prices"]) if (typeof saved[k] === "boolean") p[k] = saved[k];
  if (saved.labels === "short" || saved.labels === "long") p.labels = saved.labels;
  if (["tr", "br", "bl"].includes(saved.pos)) p.pos = saved.pos;
  if ([10, 20, 30, 50].includes(saved.n)) p.n = saved.n;
  for (const k of Object.keys(p.levels)) if (typeof saved.levels?.[k] === "boolean") p.levels[k] = saved.levels[k];
  for (const k of Object.keys(p.rows)) {
    const on = saved.rows?.[SHORT[k]] ?? saved.rows?.[k];
    if (typeof on === "boolean") p.rows[k] = on;
  }
  return p;
}

// kept is the settings as they are stored: a session's row by its short name
// too, the one that is the same whichever language the page is in.
export const kept = (p) => ({ ...p, rows: { ...p.rows, ...Object.fromEntries(KILLZONES.map((z) => [z.short, p.rows[z.name]])) } });

/* ── reading the levels ─────────────────────────────────────────────── */

const frameOf = (data, f) => data?.frames?.find((x) => x.frame === f) || null;

// levelsFrom turns a reading into the lines to draw. A period the data enters
// partway through is skipped: its open is not the period's open. Daily lines
// leave the weekly chart, where they would all sit on one bar.
export function levelsFrom(data, prefs, barSeconds = 60) {
  const out = [];
  if (!data) return out;
  for (const lv of LEVELS) {
    if (!prefs.levels[lv.sw || lv.key]) continue;
    if (lv.frame === "day" && barSeconds >= 604800) continue;
    if (lv.frame === "asia") {
      // The last Asian session's range, once it has closed — the liquidity
      // London and New York reach for. A session is nothing on a daily bar.
      const run = data.sessions?.find((s) => s.name === "Asya")?.last;
      if (!run || run.active || barSeconds >= 86400) continue;
      const price = lv.part === "high" ? run.high : run.low;
      if (Number.isFinite(price)) out.push({ key: lv.key, frame: lv.frame, part: lv.part, price, start: run.end, short: lv.short, long: lv.long });
      continue;
    }
    const fr = frameOf(data, lv.frame);
    const cur = fr?.current, prev = fr?.prev;
    let price, start;
    if (lv.part === "open") {
      if (!cur || cur.partial) continue;
      price = cur.open;
      start = cur.start;
    } else {
      if (!prev || prev.partial) continue;
      price = lv.part === "high" ? prev.high : lv.part === "low" ? prev.low : (prev.high + prev.low) / 2;
      // Drawn from where the period that reads it began — the line is today's
      // reference, not yesterday's history.
      start = cur && !cur.partial ? cur.start : prev.end;
    }
    if (!Number.isFinite(price)) continue;
    out.push({ key: lv.key, frame: lv.frame, part: lv.part, price, start, short: lv.short, long: lv.long });
  }
  return out;
}

// mergeLevels folds levels at the same price into one line with one label —
// "Monthly Open / Quarterly Open" on the first of a quarter — rather than two
// labels printed over each other. Same price means same at the instrument's
// precision. The line keeps the colour of the first, and starts at the
// earliest of their starts.
export function mergeLevels(items, digits = 2) {
  const out = [];
  const key = (p) => p.toFixed(Math.max(0, Math.min(10, digits)));
  for (const it of items) {
    const twin = out.find((o) => key(o.price) === key(it.price));
    if (twin) {
      twin.short += " / " + it.short;
      twin.long += " / " + it.long;
      twin.start = Math.min(twin.start, it.start);
      twin.keys.push(it.key);
    } else {
      out.push({ ...it, keys: [it.key] });
    }
  }
  return out;
}

// layoutLabels spreads labels that would overlap. ys are the lines' pixel
// heights; each label is pushed down past the one above it, then the stack is
// lifted back if it ran off the bottom. Lines stay where their prices are.
export function layoutLabels(ys, gap = 13, bottom = Infinity) {
  const order = ys.map((y, i) => [y, i]).sort((a, b) => a[0] - b[0]);
  const out = new Array(ys.length);
  let prev = -Infinity;
  for (const [y, i] of order) {
    const at = Math.max(y, prev + gap);
    out[i] = at;
    prev = at;
  }
  // Lift from the bottom up: anything past the floor moves up, and pushes the
  // one above it up in turn when they would meet.
  let floor = bottom;
  for (let k = order.length - 1; k >= 0; k--) {
    const i = order[k][1];
    if (out[i] > floor) out[i] = floor;
    floor = out[i] - gap;
  }
  return out;
}

/* ── live folding ───────────────────────────────────────────────────── */

// foldBar folds the span [t0, t1) with its high and low into a reading, in
// place, and reports whether the reading has gone out of date — a period or a
// killzone ended after it was fetched (fetchedAt, Unix seconds) — so the
// caller can ask the server for a fresh one. A price tick is the span [t, t].
//
// Periods take what lies inside them by the calendar: Sunday evening's first
// FX ticks must not reach Friday's high. A finished killzone counts as taken
// the moment price trades through its high or low.
//
// A reading fetched after the boundary is already the server's last word: gold
// keeps ticking all weekend on Binance while Friday stays the day, and asking
// again on every tick would ask all weekend.
export function foldBar(data, t0, t1, hi, lo, fetchedAt = 0) {
  let stale = false;
  if (!data) return { changed: false, stale };
  let changed = false;
  for (const fr of data.frames || []) {
    const c = fr.current;
    if (!c || c.partial || !c.until) continue;
    if (t0 >= c.until) { stale ||= fetchedAt < c.until; continue; }
    if (t0 < c.start || t1 > c.until) continue;
    if (hi > c.high) { c.high = hi; changed = true; }
    if (lo < c.low) { c.low = lo; changed = true; }
  }
  for (const s of data.sessions || []) {
    const r = s.last;
    if (!r) continue;
    if (r.active) {
      if (t0 >= r.end) { stale ||= fetchedAt < r.end; continue; }
      if (t0 < r.start || t1 > r.end) continue;
      if (hi > r.high) { r.high = hi; changed = true; }
      if (lo < r.low) { r.low = lo; changed = true; }
    } else if (t0 >= r.end) {
      if (!r.highHit && hi > r.high) { r.highHit = true; changed = true; }
      if (!r.lowHit && lo < r.low) { r.lowHit = true; changed = true; }
    }
  }
  return { changed, stale };
}

/* ── the table ──────────────────────────────────────────────────────── */

const pctOf = (hits, n) => (n > 0 ? Math.round((hits / n) * 100) : null);
const NY = (min) => `${String(Math.floor(min / 60)).padStart(2, "0")}:${String(min % 60).padStart(2, "0")}`;

// tableRows works out what the table says: one row per killzone and period,
// each with the range, the two hit rates, and which cells to light — the
// latest session's (or the current period's) high or low has been taken, or
// its range has reached the average. color resolves a theme token.
export function tableRows(data, prefs, fmt = (v) => String(v)) {
  const rows = [];
  if (!data) return rows;
  for (const def of ROWS) {
    if (!prefs.rows[def.key]) continue;
    if (def.session) {
      const s = data.sessions?.find((x) => x.name === def.key);
      if (!s) continue;
      rows.push(sessionRow(def, s, fmt));
    } else {
      const fr = frameOf(data, def.frame);
      if (!fr) continue;
      rows.push(frameRow(def, fr, fmt, FRAMES[def.frame].rowColor));
    }
  }
  return rows;
}

// Counts are written "13 kez" rather than with a case ending: Turkish suffixes
// follow the number's sound, and a wrong one reads worse than none.
function sessionRow(def, s, fmt) {
  const st = s.stats || {};
  const r = s.last;
  const range = r ? r.high - r.low : null;
  const over = r && st.n >= 3 && range >= st.avgRange;
  const window = `${NY(s.from)}–${NY(s.to)} NY`;
  const avg = st.n ? `Son ${st.n} seans: ortalama ${fmt(st.avgRange)} · medyan ${fmt(st.medianRange)}` : "Henüz yeterli geçmiş yok.";
  const rate = (hits, side) => (st.hitN
    ? `Son ${st.hitN} seansta ${hits} kez seansın ${side} seans bittikten sonra, bir sonraki ${def.name} başlamadan alındı (%${pctOf(hits, st.hitN)}).`
    : "Henüz yeterli geçmiş yok.");
  const now = (hit, side, price) => (!r ? "" : r.active
    ? `\nSeans sürüyor (${side} şimdilik ${fmt(price)}); alınıp alınmadığı seans bitince sayılır.`
    : `\nBu seansın ${side} ${fmt(price)}: ${hit ? "alındı ✓" : "henüz alınmadı"}.`);
  return {
    key: def.key, label: def.label, color: def.color, active: !!r?.active,
    title: `${def.name} · ${window}${r?.active ? " · şu an sürüyor" : ""}`,
    range: { text: range === null ? "–" : fmt(range), on: !!over,
      title: `${r?.active ? "Süren" : "Son"} ${def.name} seansının aralığı: ${range === null ? "–" : fmt(range)}\n${avg}${over ? "\nBu seans ortalamanın üstünde." : ""}` },
    high: { text: pctText(st.highHits, st.hitN), on: !!(r && !r.active && r.highHit),
      title: rate(st.highHits, "yükseği") + now(r?.highHit, "yükseği", r?.high) },
    low: { text: pctText(st.lowHits, st.hitN), on: !!(r && !r.active && r.lowHit),
      title: rate(st.lowHits, "düşüğü") + now(r?.lowHit, "düşüğü", r?.low) },
  };
}

// The words each period's row needs, case endings included.
const WORDS = {
  day: { in: "günde", prev: "önceki günün", now: "Bugün", nowOf: "bugünün", hi: "PDH", lo: "PDL" },
  week: { in: "haftada", prev: "önceki haftanın", now: "Bu hafta", nowOf: "bu haftanın", hi: "PWH", lo: "PWL" },
  month: { in: "ayda", prev: "önceki ayın", now: "Bu ay", nowOf: "bu ayın", hi: "PMH", lo: "PML" },
};

function frameRow(def, fr, fmt, color) {
  const meta = FRAMES[def.frame];
  const w = WORDS[def.frame];
  const st = fr.stats || {};
  const cur = fr.current && !fr.current.partial ? fr.current : null;
  const prev = fr.prev && !fr.prev.partial ? fr.prev : null;
  const range = cur ? cur.high - cur.low : null;
  const over = cur && st.n >= 3 && range >= st.avgRange;
  const highOn = !!(cur && prev && cur.high > prev.high);
  const lowOn = !!(cur && prev && cur.low < prev.low);
  const avg = st.n ? `Son ${st.n} ${w.in} ortalama aralık ${fmt(st.avgRange)} · medyan ${fmt(st.medianRange)}` : "Henüz yeterli geçmiş yok.";
  const rate = (hits, name, side) => (st.hitN
    ? `Son ${st.hitN} ${w.in} ${hits} kez ${w.prev} ${side} (${name}) aşıldı (%${pctOf(hits, st.hitN)}).`
    : "Henüz yeterli geçmiş yok.");
  const now = (on, name, price) => (prev ? `\n${w.now}: ${name} ${fmt(price)} ${on ? "aşıldı ✓" : "henüz aşılmadı"}.` : "");
  return {
    key: def.key, label: meta.row, color, frame: def.frame, active: false,
    title: `${meta.row} · ${w.prev} yükseği/düşüğü ve ${w.nowOf} aralığı`,
    range: { text: range === null ? "–" : fmt(range), on: !!over,
      title: `${w.now} şu ana kadarki aralık: ${range === null ? "–" : fmt(range)}\n${avg}${over ? "\nOrtalamanın üstünde." : ""}` },
    high: { text: pctText(st.highHits, st.hitN), on: highOn, title: rate(st.highHits, w.hi, "yükseği") + now(highOn, w.hi, prev?.high) },
    low: { text: pctText(st.lowHits, st.hitN), on: lowOn, title: rate(st.lowHits, w.lo, "düşüğü") + now(lowOn, w.lo, prev?.low) },
  };
}

function pctText(hits, n) {
  const p = pctOf(hits, n);
  return p === null ? "–" : `${p}%`;
}

/* ── the chart ──────────────────────────────────────────────────────── */

const S = {
  prefs: readPrefs(),
  symbol: null,
  base: null,      // the server's reading, as it came
  data: null,      // the reading with live prices folded in
  replayAt: null,  // Unix seconds being replayed, or null when live
  loadedAt: 0,
  loading: false,
  error: "",
  seq: 0,
  timer: 0,
  soonTimer: 0,
  replayTimer: 0,
  tableTimer: 0,
  host: null,      // the table's element
  env: null,       // what the chart lends: see initKeyLevels
  painted: [],     // the labels of the last frame, for the browser tests
  narrow: false,   // the chart is too narrow to keep the table open
  unfolded: false, // opened anyway on a narrow chart
};

// NARROW is the chart width below which the table folds away: a phone, or a
// small companion window.
const NARROW = 600;

const shown = () => !S.env?.allHidden?.();
const levelsShown = () => S.prefs.levelsOn && shown();
const tableShown = () => S.prefs.tableOn && shown();
const wanted = () => levelsShown() || tableShown();

function savePrefs() {
  try { localStorage.setItem(STORE, JSON.stringify(kept(S.prefs))); } catch { /* a preference */ }
}

// initKeyLevels wires the module to the main chart.
//   stage       the chart's stage element; the table goes in it
//   symbol      () => the chart's symbol
//   bars        () => the bars on screen (replay-aware)
//   barSeconds  () => the chart's bar length
//   digits      () => the instrument's precision
//   fmt         (v, digits) => a price as the chart writes it
//   axisWidth   () => the price axis's width, so the table sits beside it
//   timeHeight  () => the time axis's height
//   allHidden   () => whether ⌥H has put the indicators away
//   redraw      () => repaint the chart's overlay
export function initKeyLevels(env) {
  S.env = env;
  S.host = el("div", { class: "kl-table", hidden: true, "aria-label": "Seans istatistikleri" });
  env.stage.append(S.host);
  new ResizeObserver(() => {
    const narrow = env.stage.clientWidth < NARROW;
    if (narrow !== S.narrow) { S.narrow = narrow; renderTable(); }
  }).observe(env.stage);
  document.addEventListener("chart-symbol", (ev) => {
    const sym = ev.detail;
    // A new instrument, or the same one after a replay ended inside the load.
    if (sym !== S.symbol || S.replayAt !== null) {
      S.symbol = sym;
      S.replayAt = null;
      S.base = S.data = null;
      renderTable();
      load();
    }
  });
  document.addEventListener("visibilitychange", () => {
    if (!document.hidden && S.replayAt === null && Date.now() - S.loadedAt > 60_000) load();
  });
  onTheme(() => renderTable());
}

// keyLevelsChanged is told when the indicators were hidden or shown.
// sessionShown says whether a killzone is on. As in the TFO indicator, one
// switch shows its box on the chart and its row in the table: NY lunch, off
// in both by default, is off on the trader's TradingView too.
export function sessionShown(name) {
  return S.prefs.rows[name] !== false;
}

// keyLevelsLayer and setKeyLevelsLayer are the chart's layers menu: the
// levels and the session table, each on or off.
export function keyLevelsLayer(name) {
  return name === "table" ? S.prefs.tableOn : S.prefs.levelsOn;
}

export function setKeyLevelsLayer(name, on) {
  if (name === "table") S.prefs.tableOn = on;
  else S.prefs.levelsOn = on;
  savePrefs();
  keyLevelsChanged();
}

export function keyLevelsChanged() {
  if (wanted() && !S.data && !S.loading) load();
  renderTable();
  S.env?.redraw();
}

const load = async () => {
  clearTimeout(S.timer);
  if (!S.symbol || !wanted()) return;
  const seq = ++S.seq;
  const q = new URLSearchParams({ symbol: S.symbol, n: String(S.prefs.n) });
  if (S.replayAt !== null) q.set("at", String(S.replayAt));
  S.loading = true;
  if (!S.data) renderTable();
  let res;
  try {
    res = await api(`/api/keylevels?${q}`);
  } catch (err) {
    if (seq !== S.seq) return;
    S.loading = false;
    S.error = err.message || "okunamadı";
    renderTable();
    S.timer = setTimeout(load, 60_000);
    return;
  }
  if (seq !== S.seq) return;
  S.loading = false;
  if (res.symbol !== S.symbol) return;
  S.error = "";
  S.base = res;
  S.data = structuredClone(res);
  S.loadedAt = Date.now();
  // Replaying a short timeframe, the server's quarter hours stop at the last
  // one that closed; the bars on screen since then are the rest of the picture.
  if (S.replayAt !== null) foldTail();
  schedule();
  renderTable();
  S.env.redraw();
};

// schedule asks again at the next boundary the server named, and every five
// minutes regardless. A period the calendar has closed but whose successor
// has not traded yet — Yahoo's FX opens an hour or two late — is asked about
// every minute until it has.
function schedule() {
  clearTimeout(S.timer);
  if (S.replayAt !== null || !S.data) return;
  const now = Date.now() / 1000;
  let next = Math.min((S.data.refreshAt || now) + 3, now + 300);
  if ((S.data.frames || []).some((f) => f.current?.until && f.current.until <= now && now - f.current.until < 6 * 3600)) next = Math.min(next, now + 60);
  S.timer = setTimeout(load, Math.max(5, next - now) * 1000);
}

function soon() {
  if (S.soonTimer) return;
  S.soonTimer = setTimeout(() => { S.soonTimer = 0; load(); }, 4000);
}

// keyLevelsReplay follows the replay cursor: the moment just after the bar at
// the cursor closed, or null when replay ends. Stepping through bars fires
// this on every key press, so the reading waits for the steps to pause.
export function keyLevelsReplay(at) {
  clearTimeout(S.replayTimer);
  if (at === null) {
    if (S.replayAt === null) return;
    S.replayAt = null;
    load();
    return;
  }
  S.replayAt = at;
  clearTimeout(S.timer);
  S.replayTimer = setTimeout(load, 250);
}

function foldTail() {
  const sec = S.env.barSeconds();
  if (!(sec < 900)) return;
  const from = S.replayAt - 900;
  for (const b of S.env.bars()) {
    if (b.time >= from && b.time + sec <= S.replayAt) foldBar(S.data, b.time, b.time + sec, b.high, b.low);
  }
}

// keyLevelsBar folds a live bar of the chart in. Only bars short enough to
// sit inside a killzone are used; anything longer straddles the boundaries
// the figures are cut at.
export function keyLevelsBar(b, sec) {
  if (S.replayAt !== null || !S.data || !(sec <= 900)) return;
  const r = foldBar(S.data, b.time, b.time + sec, b.high, b.low, S.base?.at);
  after(r);
}

// keyLevelsQuote folds a live price in, at the market's own time for it. While
// the market is shut the price is the perpetual's and in no period: the month
// goes on over a weekend, and the week over a holiday.
export function keyLevelsQuote(q) {
  if (S.replayAt !== null || !S.data || q.closed || q.symbol !== S.symbol || !Number.isFinite(q.price)) return;
  const t = q.time ? Math.floor(new Date(q.time).getTime() / 1000) : Math.floor(Date.now() / 1000);
  after(foldBar(S.data, t, t, q.price, q.price, S.base?.at));
}

function after(r) {
  if (r.stale) soon();
  if (r.changed && !S.tableTimer) {
    // Ticks arrive faster than anyone reads a table.
    S.tableTimer = setTimeout(() => { S.tableTimer = 0; renderTable(); }, 250);
  }
}

/* ── painting ───────────────────────────────────────────────────────── */

// paintKeyLevels draws the lines and their labels behind the drawings.
//   view.ts               the chart's time scale
//   view.series           the price series (for price → y)
//   view.logicalFromTime  time → fractional bar index
//   view.lastIndex        the newest bar on screen (replay-aware)
//   view.barSeconds, view.digits, view.font, view.fmt
export function paintKeyLevels(ctx, env, view) {
  // The table follows the axis's width, which changes with the prices on it,
  // and the names written after these keep out from under it.
  placeTable();
  const table = tableBox();
  if (table) noteCover(table.left, table.top, table.right, table.bottom);
  S.painted = [];
  if (!levelsShown() || !S.data) return;
  const items = mergeLevels(levelsFrom(S.data, S.prefs, view.barSeconds), view.digits);
  if (!items.length) return;
  const ts = view.ts;
  const paneW = ts.width ? ts.width() : env.w;
  const bottom = env.plot.h;
  const lastX = logicalToX(ts, view.lastIndex);
  const spacing = ts.options?.().barSpacing || 8;

  ctx.font = `500 11px ${view.font}`;
  ctx.textBaseline = "middle";
  const text = (it) => (S.prefs.labels === "short" ? it.short : it.long) + (S.prefs.prices ? `  ${view.fmt(it.price)}` : "");
  const rows = [];
  for (const it of items) {
    const y = view.series.priceToCoordinate(it.price);
    if (y === null || y < -8 || y > bottom + 8) continue;
    const t = text(it);
    rows.push({ it, y: Math.round(y) + 0.5, t, w: ctx.measureText(t).width, color: css(FRAMES[it.frame].token) });
  }
  if (!rows.length) return;

  // One column of labels, after the newest bar, far enough that the newest
  // candle is never under one — or against the axis when the bar is off to
  // the right or there is no room past it.
  const widest = Math.max(...rows.map((r) => r.w));
  const lx = Math.min(nameColumn(lastX, spacing, paneW), paneW - widest - 6);
  const ys = layoutLabels(rows.map((r) => r.y), 13, bottom - 7);
  const bg = css("--chart-bg");
  // A label the table would cover steps out to its left, and its line ends
  // there: the weekly open under the table is still read.
  rows.forEach((r, k) => {
    let x = lx;
    if (table && ys[k] + 7 > table.top - 3 && ys[k] - 7 < table.bottom + 3 && x + r.w > table.left - 4 && x < table.right) {
      x = table.left - 8 - r.w;
    }
    const x0 = Math.max(0, logicalToX(ts, view.logicalFromTime(r.it.start)) ?? 0);
    const x1 = x - 5;
    if (x1 > x0) {
      ctx.strokeStyle = r.color + (r.it.part === "open" ? "e6" : "b3");
      ctx.lineWidth = 1;
      ctx.setLineDash(r.it.part === "mid" ? [4, 3] : []);
      ctx.beginPath();
      ctx.moveTo(Math.round(x0), r.y);
      ctx.lineTo(Math.round(x1), r.y);
      ctx.stroke();
    }
    // A halo in the chart's own colour keeps the label legible over candles
    // and grid without boxing it in.
    ctx.setLineDash([]);
    ctx.lineJoin = "round";
    ctx.lineWidth = 3;
    ctx.strokeStyle = bg;
    ctx.strokeText(r.t, x, ys[k]);
    ctx.fillStyle = r.color;
    ctx.fillText(r.t, x, ys[k]);
    noteLabel(x, ys[k] - 7, x + r.w, ys[k] + 7);
    // What was drawn where, for the browser tests.
    S.painted.push({ keys: r.it.keys, text: r.t, x, y: ys[k], w: r.w, lineY: r.y, x0, x1, color: r.color });
  });
}

// tableBox is where the table sits on the stage, or null when it is not
// shown. Read from the element, which is positioned relative to the stage.
export function tableBox() {
  const h = S.host;
  if (!h || h.hidden || !h.offsetWidth) return null;
  return { left: h.offsetLeft, top: h.offsetTop, right: h.offsetLeft + h.offsetWidth, bottom: h.offsetTop + h.offsetHeight };
}

/* ── the table on screen ────────────────────────────────────────────── */

function placeTable() {
  if (!S.host || S.host.hidden || !S.env) return;
  const axis = Math.round(S.env.axisWidth() || 0);
  const time = Math.round(S.env.timeHeight() || 0);
  const pos = S.prefs.pos;
  const style = {
    right: pos === "bl" ? "" : `${axis + 8}px`,
    left: pos === "bl" ? "8px" : "",
    top: pos === "tr" ? "8px" : "",
    bottom: pos === "tr" ? "" : `${time + 8}px`,
  };
  for (const [k, v] of Object.entries(style)) if (S.host.style[k] !== v) S.host.style[k] = v;
}

function renderTable() {
  const host = S.host;
  if (!host) return;
  if (!tableShown() || !S.symbol) { host.hidden = true; return; }
  const fmt = (v) => S.env.fmt(v, S.env.digits());
  const rows = tableRows(S.data, S.prefs, fmt);
  host.hidden = false;
  if (!S.data) {
    host.replaceChildren(el("div", { class: "kl-wait", text: S.error ? `Seans tablosu: ${S.error}` : "Seans tablosu yükleniyor…" }));
    placeTable();
    return;
  }
  if (!rows.length) { host.hidden = true; return; }
  const cell = (c, color) => el("td", {
    class: c.on ? "on" : "", title: c.title, text: c.text,
    style: c.on ? `--c:${color}` : null,
  });
  host.classList.toggle("replay", !!S.base?.replay);
  host.title = S.base?.replay ? "Geri oynatılan anın okuması" : "";
  // On a narrow chart the table would cover half of it: it folds into a chip
  // until asked for, and folds back from its corner.
  const folded = S.narrow && !S.unfolded;
  host.classList.toggle("folded", folded);
  if (folded) {
    host.replaceChildren(el("button", {
      type: "button", class: "kl-chip", text: "İstatistik", title: "Seans tablosunu aç",
      onclick: () => { S.unfolded = true; renderTable(); },
    }));
    placeTable();
    return;
  }
  host.replaceChildren(el("table", {}, [
    el("thead", {}, [el("tr", {}, [
      el("th", { class: "kl-corner" }, S.narrow ? [el("button", {
        type: "button", class: "kl-fold", text: "✕", title: "Tabloyu katla", "aria-label": "Tabloyu katla",
        onclick: () => { S.unfolded = false; renderTable(); },
      })] : []),
      el("th", { text: "Range", title: "Aralık: seans satırlarında son seansın, PD/PW/PM satırlarında bugünün, bu haftanın, bu ayın aralığı" }),
      el("th", { text: "High", title: "Yükseğin sonradan alınma oranı" }),
      el("th", { text: "Low", title: "Düşüğün sonradan alınma oranı" }),
    ])]),
    el("tbody", {}, rows.map((r) => el("tr", { "data-row": r.key, class: r.active ? "live" : "" }, [
      el("th", { title: r.title, style: `--c:${r.color}` }, [r.active ? el("i", { class: "kl-dot" }) : null, r.label]),
      cell(r.range, r.color),
      cell(r.high, r.color),
      cell(r.low, r.color),
    ]))),
  ]));
  placeTable();
}

/* ── settings ───────────────────────────────────────────────────────── */

// The two switches in the indicator list and their legend rows. openPanel and
// closePanel are the indicator set's, so only one panel is ever open.
export function keyLevelsExtras({ openPanel, closePanel }) {
  const set = (k) => (on) => {
    S.prefs[k] = on;
    savePrefs();
    keyLevelsChanged();
  };
  return [
    {
      key: "keylevels", name: "Anahtar seviyeler", group: "Seviyeler",
      title: "Günlük/haftalık/aylık açılış, önceki gün ve hafta yüksek/düşük/orta",
      on: () => S.prefs.levelsOn, set: set("levelsOn"),
      settings: (anchor) => openLevelSettings(anchor, openPanel, closePanel),
    },
    {
      key: "sessiontable", name: "Seans tablosu", group: "Seviyeler",
      title: "Killzone ve gün/hafta/ay aralıkları, yüksek/düşük alınma oranları",
      on: () => S.prefs.tableOn, set: set("tableOn"),
      settings: (anchor) => openTableSettings(anchor, openPanel, closePanel),
    },
  ];
}

function changed(redraw = true) {
  savePrefs();
  renderTable();
  if (redraw) S.env?.redraw();
}

const check = (label, on, onchange, swatch) => el("label", { class: "kl-check" }, [
  el("input", { type: "checkbox", checked: on ? "checked" : null, onchange: (ev) => onchange(ev.target.checked) }),
  swatch ? el("i", { class: "kl-sw", style: `background:${swatch}` }) : null,
  el("span", { text: label }),
]);

const seg = (options, value, onpick) => el("div", { class: "kl-seg", role: "group" }, options.map(([k, label]) => el("button", {
  type: "button", class: k === value ? "on" : "", text: label,
  onclick: (ev) => {
    for (const b of ev.currentTarget.parentElement.children) b.classList.toggle("on", b === ev.currentTarget);
    onpick(k);
  },
})));

function panelShell(title, sub, body, closePanel, onReset) {
  return el("div", { class: "popover ind-settings kl-settings" }, [
    el("div", { class: "pop-head" }, [el("span", { text: title }), el("button", { type: "button", class: "ghost", text: "✕", "aria-label": "Kapat", onclick: closePanel })]),
    el("div", { class: "pop-sub muted", text: sub }),
    body,
    el("div", { class: "ind-set-foot" }, [
      el("button", { type: "button", class: "ghost", text: "Varsayılan", onclick: onReset }),
    ]),
  ]);
}

function openLevelSettings(anchor, openPanel, closePanel) {
  closePanel();
  const grid = el("div", { class: "kl-grid" });
  for (const [f, meta] of Object.entries(FRAMES)) {
    const sws = SWITCHES.filter((s) => s.frame === f);
    grid.append(el("div", { class: "kl-frame", style: `--c:${css(meta.token)}`, text: meta.name }));
    grid.append(el("div", { class: "kl-opts" }, sws.map((s) => check(s.label, S.prefs.levels[s.key], (on) => {
      S.prefs.levels[s.key] = on;
      changed();
    }))));
  }
  const body = el("div", {}, [
    grid,
    el("div", { class: "style-grid" }, [
      el("label", { text: "Etiket" }),
      seg([["long", "Prev Day High"], ["short", "PDH"]], S.prefs.labels, (v) => { S.prefs.labels = v; changed(); }),
      el("label", { text: "Fiyat" }),
      check("Etikette fiyatı da yaz", S.prefs.prices, (on) => { S.prefs.prices = on; changed(); }),
    ]),
  ]);
  const sub = S.base?.clock === "ny17"
    ? "Gün NY 17:00'de başlar (forex/metal günlük mumu); hafta sonu Pazartesiye sayılır."
    : "Gün 00:00 UTC'de başlar (kriptonun günlük mumu).";
  openPanel(panelShell("Anahtar seviyeler", sub, body, closePanel, () => {
    S.prefs.levels = structuredClone(DEFAULTS.levels);
    S.prefs.labels = DEFAULTS.labels;
    S.prefs.prices = DEFAULTS.prices;
    changed();
    openLevelSettings(anchor, openPanel, closePanel);
  }), anchor);
}

function openTableSettings(anchor, openPanel, closePanel) {
  closePanel();
  const rows = el("div", { class: "kl-opts kl-rows" }, ROWS.map((r) => check(
    r.session ? `${r.label} · ${r.name}` : `${FRAMES[r.frame].row} · ${FRAMES[r.frame].rowTitle}`,
    S.prefs.rows[r.key],
    (on) => { S.prefs.rows[r.key] = on; changed(!!r.session); },
    r.session ? r.color : FRAMES[r.frame].rowColor,
  )));
  const body = el("div", {}, [
    el("div", { class: "style-grid" }, [
      el("label", { text: "Satırlar" }), rows,
      el("label", { text: "Konum" }),
      seg([["tr", "Sağ üst"], ["br", "Sağ alt"], ["bl", "Sol alt"]], S.prefs.pos, (v) => { S.prefs.pos = v; changed(false); }),
      el("label", { text: "Örnek" }),
      seg([[10, "10"], [20, "20"], [30, "30"], [50, "50"]], S.prefs.n, (v) => { S.prefs.n = v; savePrefs(); load(); }),
    ]),
  ]);
  openPanel(panelShell("Seans tablosu",
    "Aralık: son seansın / bugünün aralığı. Yüksek-Düşük: son N örnekte o seviyenin sonradan alınma oranı. Renkli hücre: bu sefer de alındı ya da aralık ortalamayı geçti.",
    body, closePanel, () => {
      S.prefs.rows = structuredClone(DEFAULTS.rows);
      S.prefs.pos = DEFAULTS.pos;
      const reload = S.prefs.n !== DEFAULTS.n;
      S.prefs.n = DEFAULTS.n;
      changed(false);
      if (reload) load();
      openTableSettings(anchor, openPanel, closePanel);
    }), anchor);
}

// For tests and the console.
export const _keylevels = { S, load, schedule };
