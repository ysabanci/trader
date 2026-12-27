// The live chart page: chart engine, indicators, session shading, replay and
// snapshots. The watchlist (watchlist.js), the drawing tools' controls
// (drawui.js) and several charts at once (layout.js) live in their own files
// and read this one's state; none of them touches it while loading, as each
// imports the other.

import {
  $, $$, el, refill, svg, api, post, css, toast, guard, onLive, quotes, opensOn,
  signed, digitsFor, compact, ticker, onBinance, venueTag, venueName, signClass, placeMenu, ICON, ask,
  claimTouch, guardTouch, onPlot, touchSettling, fingerDown, THEMES, THEME_GROUPS, currentTheme, setTheme, grouped, marketQuote,
} from "./core.js";

// The chart page writes prices the way the chart's axis does (80,712.04), so
// the watchlist, the header and the axis never show one number two ways.
export const price = (v, symbol = state.symbol) => (Number.isFinite(v) ? chartPrice(v, digitsOf(symbol, v)) : "—");
export const pct = (v) => (Number.isFinite(v) ? signed(v, (a) => `${a.toFixed(2)}%`) : "—");
import { TOOLS, DEFAULT_STYLE } from "./tools.js";
import { DrawingLayer } from "./drawings.js";
import { Extremes } from "./extremes.js";
import { killzoneAt } from "./sessions.js";
import { logicalToX } from "./coords.js";
import { attachAlerts, bindAlerts, paintAlerts, openAlertDialog, alertsSymbolChanged, alertTipAt } from "./alerts.js";
import { attachDemo, bindDemo, paintDemo, demoSymbolChanged, demoTipAt, demoReach } from "./demo.js";
import { setPane, sidePane, isPhone, PHONE } from "./sidebar.js";
import { rememberSymbol } from "./recent.js";
import {
  attachTradeMarks, tradesOn, setTradeMarks, loadTradeMarks, reloadTradeMarks, paintTradeMarks, tradeMarksShown,
  paintTradeLines, tradeTipAt,
} from "./trademarks.js";
import { IndicatorSet, closePanel as closeIndicatorPanel, openPanel as openIndicatorPanel } from "./indicators.js";
import { sma } from "./indmath.js";
import { paintCalendar, calendarAt, calendarFlags, setCalendarFlags } from "./calendar.js";
import {
  initKeyLevels, keyLevelsExtras, keyLevelsChanged, paintKeyLevels,
  keyLevelsBar, keyLevelsQuote, keyLevelsReplay, sessionShown,
  keyLevelsLayer, setKeyLevelsLayer, tableBox,
} from "./keylevels.js";
import { tipAt } from "./tips.js";
import { initICT, paintICT, paintICTLabels, ictBarClosed, ictReplay } from "./ict.js";
import { clearLabels, priceTag, tagBox, HOLDS } from "./labels.js";
import { RAIL_ICON, activeTool, bindDrawingMenu, buildRail, copyDrawing, deleteSelectedDrawing, drawClipboard, lastPointer, pointAnchor, renderDrawList, setActiveTool, toggleDrawList } from "./drawui.js";
import { announceCharts, applyLayout, followMainSymbol, followSoon, mirrorCells, openLayoutMenu } from "./layout.js";
import { openFirst, startOn, startsOn, toggleWatchEditing, loadWatchlist, openRecentMenu, renderWatchlist, toggleFav, updateWatchRow } from "./watchlist.js";
export { loadWatchlist, startOn } from "./watchlist.js";
import { holdMenu, closeMenu, menuOpen } from "./popmenu.js";

import { LWC, loadLWC } from "./lwc.js";

export const TF_SECONDS = { "1s": 1, "1m": 60, "5m": 300, "15m": 900, "30m": 1800, "1h": 3600, "4h": 14400, "1d": 86400, "1w": 604800 };
// How much history to pull per timeframe: enough to scroll back through without
// asking for years of minute bars. "1s" is Binance-only (see refreshIntervals)
// and the backend's `days` query param is a positive integer, so 1 day is the
// smallest window — already ~86k bars, plenty to scroll.
export const TF_DAYS = { "1s": 1, "1m": 7, "5m": 30, "15m": 60, "30m": 90, "1h": 240, "4h": 500, "1d": 1500, "1w": 3000 };

// TF_HOURS overrides the day count where a whole day is too much to be useful.
// A day of one-second bars is 86 400 of them and a nine-megabyte download, and
// nobody reads a day at that resolution — they zoom into minutes. Six hours is
// already more than the eye can use and costs a quarter of the payload.
export const TF_HOURS = { "1s": 6 };

export const state = {
  symbol: null,
  interval: "15m",
  type: "candles",
  chart: null,
  main: null,
  volume: null,
  layer: null,
  candles: [],
  barsOf: "", // "symbol|interval" the candles belong to, once a load has put them in
  ind: null, // the indicators on this chart — see indicators.js
  // Off unless asked for, as on TradingView: the bars took a quarter of the
  // pane on every chart, whether or not anyone was reading them.
  volumeOn: localStorage.getItem("volume") === "1",
  hovering: false, // the crosshair is on a bar, so the legend reads that bar
  reading: false, // a finger put the crosshair up, and the next ones move it
  // Multi-chart: the companion charts beside this one, the layout they sit
  // in, and whether the crosshair and the scroll position are shared.
  cells: [],
  layout: localStorage.getItem("layout") || "1",
  syncCross: localStorage.getItem("sync-cross") !== "0",
  syncTime: localStorage.getItem("sync-time") !== "0",
  killzones: localStorage.getItem("kz") !== "0",
  settings: readChartSettings(),
  log: false,
  // Minutes east of UTC. Bars stay in UTC internally; only the labels move, so
  // a drawing keeps its anchor when the display timezone changes.
  tz: Number(localStorage.getItem("tz") ?? 180),
  volumeMA: true,
  replay: null,
  watch: [],
  intervals: Object.keys(TF_SECONDS),
  digits: 2,
  history: freshHistory(),
  placing: false, // new bars are going in and the view is not placed yet
};

// readChartSettings reads the chart's own settings: TradingView's canvas and
// scale options, cut to what this chart draws. Grid lines and the high and
// low labels start off, as on the trader's TradingView; the bar countdown
// starts on.
function readChartSettings() {
  let s = {};
  try { s = JSON.parse(localStorage.getItem("chart.settings") || "{}") || {}; } catch { /* a preference */ }
  // Candle colours are the trader's own or null, the theme's.
  const colour = (v) => (typeof v === "string" && /^#[0-9a-f]{6}$/i.test(v) ? v.toLowerCase() : null);
  return {
    grid: s.grid === true, extremes: s.extremes === true, countdown: s.countdown !== false,
    candleUp: colour(s.candleUp), candleDown: colour(s.candleDown),
  };
}

/* ── theme-aware chart options ──────────────────────────────────────── */

// The chart speaks the page's typography and TradingView's number style: a
// proportional face with tabular figures, and prices grouped the way every
// platform prints them (80,712.04). It is the page's own face, Inter, so the
// axis and the frame around it read as one.
export const CHART_FONT = '"Inter", -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif';

export function chartPrice(v, digits = state.digits) {
  return Number.isFinite(v) ? grouped(digits).format(v) : "—";
}

// An instrument's precision is TradingView's: the exchange's tick, not a
// guess from the price's size — that wrote CADUSD to six places and NEAR to
// five. Binance sends its prices on the tick, so the places the bars use are
// the tick's; forex is quoted to a tenth of a pip (a thousandth of a yen);
// indices and futures to the cent. Once a chart has read an instrument, the
// watchlist and the header write it the same way.
const symbolDigits = new Map(); // symbol -> digits, from its bars

function chartDigits(symbol, bars) {
  if (!onBinance(symbol) || !bars.length) return guessDigits(symbol, bars.at(-1)?.close);
  let d = 0;
  for (const b of bars.slice(-300)) for (const v of [b.open, b.high, b.low, b.close]) d = Math.max(d, placesOf(v));
  return Math.min(8, d);
}

function guessDigits(symbol, v) {
  const sym = String(symbol || "").split(":").pop();
  const fx = /^[A-Z]{3}([A-Z]{3})=X$/.exec(sym);
  if (fx) return fx[1] === "JPY" ? 3 : 5;
  if (/^\^|=F$/.test(sym)) return 2;
  return digitsFor(v);
}

function placesOf(v) {
  const s = String(v);
  const dot = s.indexOf(".");
  return dot < 0 || s.includes("e") ? 0 : s.length - dot - 1;
}

// A Binance instrument the chart has not opened yet takes its places from its
// quote: the exchange sends the price, the day's open, high and low and the
// book on the tick, so the longest of them is the tick's — the watchlist
// wrote XAGUSDT 57.30000 by its size until its chart was opened. The places
// only grow, so a price that happens to end in a zero keeps its column.
const quoteDigits = new Map(); // symbol -> digits, from its quotes

function digitsFromQuote(symbol) {
  if (!onBinance(symbol)) return null;
  let d = quoteDigits.get(symbol) ?? 0;
  const q = quotes.get(symbol);
  if (q) for (const v of [q.price, q.open, q.high, q.low, q.bid, q.ask]) if (v > 0) d = Math.max(d, placesOf(v));
  d = Math.min(8, d);
  if (!d) return null;
  quoteDigits.set(symbol, d);
  return d;
}

const digitsOf = (symbol, v) => symbolDigits.get(symbol) ?? digitsFromQuote(symbol) ?? guessDigits(symbol, v);

// chartRange writes a distance in price the way TradingView's tables do:
// grouped, to the instrument's precision, without trailing zeros — 4,385 and
// 432.45 side by side.
const rangeFormats = new Map(); // digits -> Intl.NumberFormat
function chartRange(v, digits = state.digits) {
  if (!Number.isFinite(v)) return "—";
  let f = rangeFormats.get(digits);
  if (!f) {
    f = new Intl.NumberFormat("en-US", { minimumFractionDigits: 0, maximumFractionDigits: digits });
    rangeFormats.set(digits, f);
  }
  return f.format(v);
}

export function chartOptions() {
  return {
    layout: {
      background: { type: "solid", color: "transparent" }, // the stage's ground, and what is washed on it (.under-layer)
      textColor: css("--chart-text"),
      fontFamily: CHART_FONT,
      fontSize: 12,
      attributionLogo: false,
      // Oscillator panes are divided by a hairline in the border colour and
      // can be resized by dragging it.
      panes: { separatorColor: css("--chart-border"), separatorHoverColor: css("--chart-grid"), enableResize: true },
    },
    grid: {
      vertLines: { color: css("--chart-grid"), visible: state.settings.grid },
      horzLines: { color: css("--chart-grid"), visible: state.settings.grid },
    },
    crosshair: {
      mode: LWC.CrosshairMode.Normal,
      vertLine: { color: css("--chart-crosshair"), width: 1, style: 3, labelBackgroundColor: css("--chart-label") },
      horzLine: { color: css("--chart-crosshair"), width: 1, style: 3, labelBackgroundColor: css("--chart-label") },
    },
    rightPriceScale: { borderColor: css("--chart-border"), scaleMargins: { top: 0.08, bottom: volumeShown() ? 0.24 : 0.08 } },
    timeScale: {
      borderColor: css("--chart-border"),
      timeVisible: true,
      secondsVisible: false,
      rightOffset: DEFAULT_RIGHT_OFFSET,
      barSpacing: DEFAULT_BAR_SPACING,
      // TradingView's wheel zoom keeps the right edge where it is; zooming on
      // the bar under the pointer is Ctrl/⌘ + wheel (bindNavigation).
      rightBarStaysOnScroll: true,
      tickMarkFormatter: (time, tickType) => tzLabel(time, tickType),
    },
    handleScroll: { mouseWheel: true, pressedMouseMove: true },
    // The time axis is driven by hand below so the drag direction is ours to
    // choose; the price axis keeps the library's own behaviour.
    handleScale: {
      mouseWheel: true,
      pinch: true,
      axisPressedMouseMove: { time: false, price: true },
    },
    localization: {
      locale: "en-US",
      priceFormatter: (v) => chartPrice(v),
      timeFormatter: (time) => tzStamp(time),
    },
  };
}

/* ── timezone ───────────────────────────────────────────────────────── */

// The offsets a trader here actually switches between. UTC+3 is the default
// because that is the clock the user places orders on. Killzones are on the
// New York clock (sessions.js) whichever label is chosen here.
const TIMEZONES = [
  { min: 0, label: "UTC" },
  { min: 180, label: "UTC+3 (TR)" },
  { min: -300, label: "UTC-5 (NY)" },
  { min: -240, label: "UTC-4 (NY yaz)" },
  { min: 60, label: "UTC+1 (LDN)" },
  { min: 120, label: "UTC+2" },
  { min: 240, label: "UTC+4" },
  { min: 480, label: "UTC+8" },
  { min: 540, label: "UTC+9 (TYO)" },
];

// shifted turns a UTC bar time into a Date whose UTC fields read as local time
// in the chosen zone, so the standard getUTC* accessors format it directly.
function shifted(time) {
  return new Date((time + state.tz * 60) * 1000);
}

// barSeconds is where a bar's time is read for its label. A bar of a day or
// longer is named by its trading date, whatever the zone, as TradingView names
// it: the broker's day opens at 17:00 New York the evening before (22:00 UTC),
// a Tokyo index's at 15:00 UTC, crypto's at midnight — half a day on, each is
// on its date. Shorter bars read on the chosen zone's clock.
function barSeconds(time) {
  if ((TF_SECONDS[state.interval] || 0) >= 86400) return Math.floor((time + 43200) / 86400) * 86400;
  return time + state.tz * 60;
}
const barDate = (time) => new Date(barSeconds(time) * 1000);

const pad = (n) => String(n).padStart(2, "0");

const MONTHS = ["Oca", "Şub", "Mar", "Nis", "May", "Haz", "Tem", "Ağu", "Eyl", "Eki", "Kas", "Ara"];
const WEEKDAYS = ["Paz", "Pzt", "Sal", "Çar", "Per", "Cum", "Cmt"];

// tzLabel formats an axis tick as TradingView does: a new year is the year,
// a new month its name, a new day only its number, everything else a clock.
// The library sets the larger of these in bold.
function tzLabel(time, tickType) {
  const d = barDate(time);
  switch (tickType) {
    case 0: return String(d.getUTCFullYear());
    case 1: return MONTHS[d.getUTCMonth()];
    case 2: return String(d.getUTCDate());
    default: return `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}`;
  }
}

// tzStamp is the crosshair's full timestamp, TradingView's way: Çar 28 Eki
// '26  21:00, the clock left off where a bar is a day or longer.
function tzStamp(time) {
  const d = barDate(time);
  const day = `${WEEKDAYS[d.getUTCDay()]} ${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]} '${String(d.getUTCFullYear()).slice(2)}`;
  if ((TF_SECONDS[state.interval] || 0) >= 86400) return day;
  return `${day}  ${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}`;
}

// zoneClock is the time now on the chart's clock, for the bottom bar's and, on
// the pages without one, the top bar's.
export function zoneClock() {
  const d = shifted(Date.now() / 1000);
  return `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}:${pad(d.getUTCSeconds())} ${tzSuffix()}`;
}

// zoneDay is the day it is on that clock, for the top bar.
const dayName = new Intl.DateTimeFormat("tr-TR", { timeZone: "UTC", weekday: "long", day: "numeric", month: "long" });
export const zoneDay = () => dayName.format(shifted(Date.now() / 1000));

function tzSuffix() {
  const t = TIMEZONES.find((z) => z.min === state.tz);
  return t ? t.label.split(" ")[0] : "UTC";
}

export function seriesColors() {
  // Colours the trader picked (Grafik ayarları) dress body, outline and
  // wick alike, on any theme.
  const up = state.settings?.candleUp, down = state.settings?.candleDown;
  return {
    up: css("--up"),
    down: css("--down"),
    accent: css("--accent"),
    // What says up and down where a candle has no body to fill: a bar, a
    // hollow candle's outline, the settings' swatches.
    rise: up || css("--up"),
    fall: down || css("--down"),
    // The candles' own (themes.css), TradingView's with black outlines and
    // wicks; a rising one is hollow, what is washed under it showing through,
    // when the trader asked for it (core.js setLook).
    candleUp: up || css("--candle-up"),
    candleDown: down || css("--candle-down"),
    edgeUp: up || css("--candle-edge-up"),
    edgeDown: down || css("--candle-edge-down"),
    // The last price's line, label and countdown.
    last: css("--last-price"),
  };
}

const VOL_MA = ["--series-2", "--series-1"]; // the volume averages, fast and slow

/* ── chart construction ─────────────────────────────────────────────── */

// lastOpen is the instrument the chart will open on: the last session's.
const lastOpen = () => ({ symbol: localStorage.getItem("last-symbol") || state.watch?.[0]?.symbol || null, interval: localStorage.getItem("last-interval") || state.interval });

// wireChart is what the other pages need of the chart before there is one: which
// instrument it is on, and what a price of it looks like.
export function wireChart() {
  attachAlerts({
    symbol: () => state.symbol || lastOpen().symbol,
    layer: () => state.layer,
    series: () => state.main,
    redraw: () => state.layer?.redraw(),
    lastPrice: () => marketQuote(state.symbol)?.price ?? state.candles[state.candles.length - 1]?.close,
    demoReach,
    clickedPrice: () => (state.clicked?.symbol === state.symbol ? state.clicked.price : null),
    axisWidth: () => state.chart.priceScale("right").width(),
    stage: () => $("#chart-stage"),
    round: (v) => Number(v.toFixed(state.digits)),
    price: (v) => chartPrice(v),
    font: CHART_FONT,
  });
  attachDemo({
    symbol: () => state.symbol || lastOpen().symbol,
    series: () => state.main,
    stage: () => $("#chart-stage"),
    redraw: () => state.layer?.redraw(),
    axisWidth: () => state.chart.priceScale("right").width(),
    price: (v, s) => price(v, s || state.symbol),
    round: (v) => Number(v.toFixed(state.digits)),
    title: (s) => ticker(s),
    open: (s) => loadSymbol(s, state.chart ? state.interval : lastOpen().interval),
    font: CHART_FONT,
  });
}

// openChart draws the chart the first time a page shows it, and is the same
// promise from then on. Whoever opens an instrument meanwhile (loadSymbol) has it
// opened first; otherwise it is the last session's (openFirst).
let opening = null;
export function openChart() {
  return opening ||= (async () => {
    const name = $("#chart-symbol"), first = startsOn() || lastOpen().symbol;
    if (name.textContent === "—" && first) name.textContent = ticker(first);
    await loadLWC();
    initChart();
    restoreIndicators();
    renderWatchlist();
    await openFirst();
  })().catch((err) => {
    if (!state.chart) opening = null; // the library did not come: the next visit asks again
    toast(state.chart ? `Grafik başlatılamadı: ${err.message}` : err.message, true);
    console.error(err);
  });
}

function initChart() {
  $("#chart-fav")?.addEventListener("click", toggleFav);
  $("#chart-recent")?.addEventListener("click", (ev) => {
    const btn = ev.currentTarget;
    if (menuOpen()?.classList.contains("recent-menu")) { closeMenu(); return; }
    openRecentMenu(btn);
  });
  const host = $("#chart-host");
  state.chart = LWC.createChart(host, chartOptions());
  // A canvas does not wait for a web font: what is drawn before Inter has
  // arrived is drawn in the fallback, so the chart draws again once it has.
  document.fonts?.load('12px "Inter"').then(() => {
    state.chart?.applyOptions({ layout: { fontFamily: CHART_FONT } });
    state.layer?.redraw();
  }).catch(() => { /* the fallback face stays */ });

  buildMainSeries();

  state.volume = state.chart.addSeries(LWC.HistogramSeries, {
    priceFormat: { type: "volume" },
    priceScaleId: "vol",
    priceLineVisible: false,
    lastValueVisible: false,
  });
  state.chart.priceScale("vol").applyOptions({
    scaleMargins: { top: 0.82, bottom: 0 },
    borderVisible: false,
  });

  // Two averages over the volume bars: a single bar says little on its own, the
  // pair says whether participation is picking up or drying out.
  state.volMA = [10, 30].map((n, i) => ({
    period: n,
    series: state.chart.addSeries(LWC.LineSeries, {
      priceScaleId: "vol",
      color: css(VOL_MA[i]),
      lineWidth: 1,
      priceLineVisible: false,
      lastValueVisible: false,
      crosshairMarkerVisible: false,
    }),
  }));

  // Bound before the drawing layer so a drag that starts on the time axis is
  // claimed here first, rather than being read as a click on the canvas.
  bindTimeAxisDrag($("#chart-stage"));

  state.layer = new DrawingLayer({
    canvas: $("#draw-layer"),
    under: $("#under-layer"),
    stage: $("#chart-stage"),
    chart: state.chart,
    series: state.main,
    onCountChange: (n) => {
      $("#draw-count").textContent = n ? `${n} çizim` : "";
      $("#btn-clear-draw").hidden = !n;
    },
    onToolDone: () => setActiveTool(null),
    onChange: () => { renderDrawList(); renderSnapshotBanner(); mirrorCells(); },
  });
  bindDrawingMenu($("#chart-stage"));
  bindCanvasTips($("#chart-stage"));
  // After the drawing layer: its capture listener decides first whether a
  // press is an object's.
  bindNavigation($("#chart-stage"));
  // A finger one of the above took (a line, a drawing, the time axis) is
  // kept from the library, which would pan the chart under it as well. One on
  // the plot may be about to read a price, unless the crosshair is up
  // already: that one moves with the finger from the first pixel.
  guardTouch(host, {
    stop: () => {
      const ts = state.chart.timeScale();
      ts.scrollToPosition(ts.scrollPosition(), false);
    },
    waits: (ev) => !state.reading && onPlot(ev)
      && ev.touches[0].clientX - host.getBoundingClientRect().left < state.chart.timeScale().width(),
  });
  // Safari reads a two-finger pinch as its own gesture as well: the chart
  // zooms itself, so the page must not (touch-action: none in style.css is
  // the same for engines that honour it).
  $("#chart-stage").addEventListener("gesturestart", (ev) => ev.preventDefault());
  state.ind = new IndicatorSet({
    chart: state.chart,
    stage: $("#chart-stage"),
    legend: $("#ind-legend"),
    bars: visibleCandles,
    digits: () => state.digits,
    onLayout: (h) => state.layer?.setPlotHeight(h),
    onChange: () => { applyVolume(); renderLegend(); keyLevelsChanged(); },
    extras: [...keyLevelsExtras({ openPanel: openIndicatorPanel, closePanel: closeIndicatorPanel }), {
      key: "volume", name: "Hacim", title: "Hacim çubukları ve 10/30 ortalaması", group: "Hacim",
      on: () => state.volumeOn,
      available: () => state.hasVolume,
      set: (on) => {
        state.volumeOn = on;
        try { localStorage.setItem("volume", on ? "1" : "0"); } catch { /* a preference */ }
        applyVolume();
      },
    }],
  });
  bindAlerts();
  bindDemo();
  initKeyLevels({
    stage: $("#chart-stage"),
    bars: visibleCandles,
    barSeconds: () => TF_SECONDS[state.interval] || 60,
    digits: () => state.digits,
    fmt: (v, digits) => chartRange(v, digits),
    axisWidth: () => state.chart.priceScale("right").width(),
    timeHeight: () => state.chart.timeScale().height(),
    allHidden: () => !!state.ind?.allHidden,
    redraw: () => state.layer?.redraw(),
  });
  cleanStart();
  attachTradeMarks({
    symbol: () => state.symbol,
    series: () => state.main,
    timeScale: () => state.chart.timeScale(),
    bars: visibleCandles,
    barSeconds: () => TF_SECONDS[state.interval] || 60,
    colors: seriesColors,
    price: (v) => price(v),
    changed: () => syncLayersButton(),
    redraw: () => state.layer?.redraw(),
  });
  initICT({
    host: $("#ict-legend"),
    symbol: () => state.symbol,
    interval: () => state.interval,
    redraw: () => state.layer?.redraw(),
    fmt: (v) => chartPrice(v),
    openPanel: openIndicatorPanel,
    closePanel: closeIndicatorPanel,
  });
  state.layer.background = (ctx, env) => {
    readLegendBox(env);
    clearLabels();
    paintSessions(ctx, env);
    paintICT(ctx, env, {
      ts: state.chart.timeScale(),
      series: state.main,
      logicalFromTime: (t) => state.layer.logicalFromTime(t),
      lastIndex: (state.replay === null ? state.candles.length : state.replay) - 1,
      font: CHART_FONT,
    });
    paintKeyLevels(ctx, env, {
      ts: state.chart.timeScale(),
      series: state.main,
      logicalFromTime: (t) => state.layer.logicalFromTime(t),
      lastIndex: (state.replay === null ? state.candles.length : state.replay) - 1,
      barSeconds: TF_SECONDS[state.interval] || 60,
      digits: state.digits,
      font: CHART_FONT,
      fmt: (v) => chartPrice(v),
    });
    // The ICT layer's names go last, around the session and key level names.
    paintICTLabels();
    paintCalendar(ctx, env, {
      timeScale: state.chart.timeScale(),
      logicalFromTime: (t) => state.layer.logicalFromTime(t),
      barSeconds: TF_SECONDS[state.interval],
    });
    if (state.settings.extremes) paintExtremes(ctx, env);
    paintTradeLines(ctx);
    placeSettingsButton();
  };
  state.layer.axis = paintFutureTimes;
  state.layer.foreground = (ctx, env) => {
    paintAlerts(ctx, env);
    paintDemo(ctx, env);
    tagLastPrice(env);
  };

  const ro = new ResizeObserver(() => {
    const r = $("#chart-stage").getBoundingClientRect();
    state.chart.applyOptions({ width: r.width, height: r.height });
    state.layer.resize();
  });
  ro.observe($("#chart-stage"));
  // Pixel density changes without any size change — the window moved to a
  // Retina screen, or the page was zoomed — and the observer above never
  // hears of it. The drawing canvas then kept its old resolution and every
  // object turned soft. A media query on the current density fires exactly
  // then; it is re-armed for the new density each time.
  // The query object is kept: a MediaQueryList nothing refers to can be
  // garbage collected, and its listener with it — it worked once and then,
  // on the way back to the first screen, never again.
  const watchDensity = () => {
    try {
      state.densityQuery = matchMedia(`(resolution: ${devicePixelRatio}dppx)`);
      state.densityQuery.addEventListener("change", () => {
        state.layer.resize();
        watchDensity();
      }, { once: true });
    } catch { /* no matchMedia: the size observer still covers resizes */ }
  };
  watchDensity();

  // Older history is fetched as the view nears the left edge of what is
  // loaded, so scrolling back reads as one continuous chart.
  state.chart.timeScale().subscribeVisibleLogicalRangeChange(pageIfNearEdge);
  state.chart.timeScale().subscribeVisibleLogicalRangeChange(followSoon);
  // Size it now as well: the observer's first callback is asynchronous, and
  // anything drawn before it would land on a canvas that still has no size.
  state.layer.resize();

  state.chart.subscribeCrosshairMove(onCrosshair);
  state.chart.subscribeClick(onChartClick);

  buildRail();
  // The list comes back the way it was left; closed unless opened before.
  try { if (localStorage.getItem("draw-list") === "1") toggleDrawList(true); } catch { /* storage unavailable */ }
  buildTimeframes();
  buildRanges();
  bindToolbar();
  bindKeys();
  startBarTimer();
  startChartClock();

  onLive("quote", onQuote);
  onLive("bar", onBar);
  onLive("snapshot", () => renderWatchlist());
  onLive("resync", catchUp);
  // The server forgets a chart whose page went quiet for minutes (a phone
  // put away, a laptop asleep): it is told again, or its live candles and
  // its price stay off after the return.
  onLive("resync", announceCharts);
  // A closed demo trade lands in the journal: its exit arrow follows.
  onLive("demo", reloadTradeMarks);
  onLive("resync", reloadTradeMarks);
  document.addEventListener("journal-changed", reloadTradeMarks);
  setInterval(sweepFreshness, 5000);

  applyLayout(state.layout);
  // A window narrowed to phone width drops to one chart, and gets the
  // layout back when it widens again.
  try { matchMedia(PHONE).addEventListener("change", () => applyLayout(state.layout)); } catch { /* old engine */ }
}

function buildMainSeries() {
  if (state.main) state.chart.removeSeries(state.main);
  const c = seriesColors();
  // TradingView's last price line is dotted. Its price is written with the other
  // lines' (tagLastPrice), a percentage by the library.
  const common = { priceLineWidth: 1, priceLineStyle: 1, priceLineColor: c.last, lastValueVisible: state.scaleMode === "pct" };
  switch (state.type) {
    case "line":
      state.main = state.chart.addSeries(LWC.LineSeries, { ...common, color: c.accent, lineWidth: 2 });
      break;
    case "area":
      state.main = state.chart.addSeries(LWC.AreaSeries, {
        ...common, lineColor: c.accent, topColor: c.accent + "55", bottomColor: c.accent + "05", lineWidth: 2,
      });
      break;
    case "baseline":
      state.main = state.chart.addSeries(LWC.BaselineSeries, {
        ...common, topLineColor: c.up, bottomLineColor: c.down,
        topFillColor1: c.up + "44", topFillColor2: c.up + "05",
        bottomFillColor1: c.down + "05", bottomFillColor2: c.down + "44",
      });
      break;
    case "bars":
      state.main = state.chart.addSeries(LWC.BarSeries, { ...common, ...candleOptions(c), thinBars: false });
      break;
    case "hollow":
      state.main = state.chart.addSeries(LWC.CandlestickSeries, { ...common, ...candleOptions(c) });
      break;
    default:
      state.main = state.chart.addSeries(LWC.CandlestickSeries, { ...common, ...candleOptions(c), borderVisible: true });
  }
  if (state.layer) state.layer.series = state.main;
}

// candleOptions is the main series' colours for its type, or null for a
// line, which wears the accent.
function candleOptions(c) {
  switch (state.type) {
    case "line": case "area": case "baseline":
      return null;
    case "bars":
      return { upColor: c.rise, downColor: c.fall };
    case "hollow":
      // A hollow candle is its outline, so the outline is what says up.
      return {
        upColor: "transparent", downColor: c.fall,
        borderUpColor: c.rise, borderDownColor: c.fall, wickUpColor: c.rise, wickDownColor: c.fall,
      };
    default:
      return {
        upColor: c.candleUp, downColor: c.candleDown,
        borderUpColor: c.edgeUp, borderDownColor: c.edgeDown, wickUpColor: c.edgeUp, wickDownColor: c.edgeDown,
      };
  }
}

/* ── time axis zoom ─────────────────────────────────────────────────── */

// AXIS_BAND is the strip at the bottom of the pane that counts as the time
// axis. The library draws it there but does not expose its height.
const AXIS_BAND = 28;

// bindTimeAxisDrag zooms by dragging along the bottom axis: pulling right packs
// the bars together, pulling left spreads them apart. The library's own axis
// drag is switched off in chartOptions so only this runs.
function bindTimeAxisDrag(stage) {
  let drag = null;

  const onAxis = (ev) => {
    const r = stage.getBoundingClientRect();
    return ev.clientY - r.top >= r.height - AXIS_BAND;
  };

  stage.addEventListener("pointerdown", (ev) => {
    if (ev.button !== 0 || !onAxis(ev)) return;
    ev.preventDefault();
    ev.stopPropagation();
    claimTouch(ev);
    drag = { x: ev.clientX, spacing: state.chart.timeScale().options().barSpacing };
    stage.setPointerCapture?.(ev.pointerId);
    stage.style.cursor = "ew-resize";
  }, true);

  stage.addEventListener("pointermove", (ev) => {
    if (!drag) {
      if (onAxis(ev) && !state.layer?.tool) stage.style.cursor = "ew-resize";
      return;
    }
    ev.preventDefault();
    ev.stopPropagation();
    // Exponential so the feel is the same whether the bars start packed or wide;
    // a linear step would crawl when zoomed out and jump when zoomed in.
    const next = drag.spacing * Math.pow(0.99, ev.clientX - drag.x);
    state.chart.timeScale().applyOptions({ barSpacing: Math.min(140, Math.max(0.4, next)) });
    state.layer?.redraw();
  }, true);

  const end = (ev) => {
    if (!drag) return;
    drag = null;
    stage.style.cursor = "";
    stage.releasePointerCapture?.(ev.pointerId);
    ev.stopPropagation();
  };
  stage.addEventListener("pointerup", end, true);
  stage.addEventListener("pointercancel", end, true);

  // Double click on the axis puts the default spacing back.
  stage.addEventListener("dblclick", (ev) => {
    if (!onAxis(ev)) return;
    ev.preventDefault();
    ev.stopPropagation();
    resetView();
    state.layer?.redraw();
  }, true);
}

/* ── navigation, as TradingView does it ─────────────────────────────── */

// TradingView's chart is moved in every direction by dragging; the price scale
// follows a vertical drag by leaving auto. The wheel zooms on the right edge,
// Ctrl/⌘ + wheel (and a trackpad pinch, which arrives as one) on the pointer,
// Shift + wheel scrolls. These are the gestures a trader's hand already knows.
//
// The empty space right of the newest bar is where the key levels and the ICT
// objects write their names, as TradingView's level indicators do: thirty
// bars, a sixth of a fresh view, holds the longest of them clear of the
// candles.
const DEFAULT_RIGHT_OFFSET = 30;
const DEFAULT_BAR_SPACING = 8;
// A vertical drag shorter than this is the hand's wobble on a sideways one,
// not a request to move the price scale.
const VERTICAL_DRAG_PX = 6;

function bindNavigation(stage) {
  const ts = () => state.chart.timeScale();
  const scale = () => state.chart.priceScale("right");
  const inPane = (ev) => {
    const r = stage.getBoundingClientRect();
    const x = ev.clientX - r.left, y = ev.clientY - r.top;
    return x >= 0 && x < ts().width() && y >= 0 && y < (state.layer?.h || r.height) && y < r.height - AXIS_BAND;
  };

  // Drag: the library scrolls the price scale with the pointer but only once
  // auto is off. TradingView switches it off as soon as the drag goes up or
  // down, so a vertical move moves the chart instead of doing nothing.
  let press = null;
  stage.addEventListener("pointerdown", (ev) => {
    press = null;
    if (ev.button !== 0 || !inPane(ev) || ev.target.closest?.(".realtime-btn")) return;
    // The drawing layer listens first; a press it took is an object being
    // moved or placed, not the chart.
    const L = state.layer;
    if (L?.tool || L?.drag || L?.freehand) return;
    press = { y: ev.clientY, x: ev.clientX };
  }, true);
  stage.addEventListener("pointermove", (ev) => {
    if (!press || !(ev.buttons & 1)) return;
    // A finger moving the crosshair reads prices; it does not pan.
    if (ev.pointerType === "touch" && (touchSettling() || state.reading)) return;
    stage.classList.add("panning");
    if (Math.abs(ev.clientY - press.y) < VERTICAL_DRAG_PX) return;
    if (scale().options().autoScale) {
      scale().applyOptions({ autoScale: false });
      syncAutoButton();
    }
  }, true);
  const release = () => {
    press = null;
    stage.classList.remove("panning");
    // Dragging the price axis takes the scale off auto too, inside the library.
    setTimeout(syncAutoButton, 0);
  };
  stage.addEventListener("pointerup", release, true);
  stage.addEventListener("pointercancel", release, true);
  // A double click on the price axis puts auto back, inside the library.
  stage.addEventListener("dblclick", () => setTimeout(syncAutoButton, 0), true);

  // Wheel. Seen before the library, which does the work: only the anchor and
  // the axis change.
  stage.addEventListener("wheel", (ev) => {
    if (ev.shiftKey && Math.abs(ev.deltaY) > Math.abs(ev.deltaX)) {
      // Shift + wheel scrolls through time. Browsers that turn it into a
      // horizontal wheel already do; the others send it as vertical, which
      // the library would read as a zoom.
      ev.preventDefault();
      ev.stopPropagation();
      const px = ev.deltaMode === 1 ? ev.deltaY * 16 : ev.deltaY;
      ts().scrollToPosition(ts().scrollPosition() - px / ts().options().barSpacing, false);
      return;
    }
    if (ev.ctrlKey || ev.metaKey) {
      ts().applyOptions({ rightBarStaysOnScroll: false });
      setTimeout(() => ts().applyOptions({ rightBarStaysOnScroll: true }), 0);
    }
  }, { capture: true, passive: false });

  // The way back to the present when the newest bar has gone off the right —
  // or when it is on screen with a third of the chart empty beside it, a
  // stretch of future a drag or a zoom left behind.
  const live = $("#btn-realtime");
  ts().subscribeVisibleLogicalRangeChange((r) => {
    const n = state.candles.length;
    const gap = r ? r.to - (n - 1) : 0;
    const wide = r && gap > Math.max(freshView().right * 2, (r.to - r.from) / 3);
    live.hidden = !r || !n || state.replay !== null || (r.to >= n - 1 && !wide);
    if (live.hidden) return;
    // Just inside the corner the axes make, where TradingView puts it.
    live.style.right = `${scale().width() + 10}px`;
    live.style.bottom = `${(ts().height ? ts().height() : AXIS_BAND) + 10}px`;
  });
  live.addEventListener("click", () => scrollToNow());

  $("#btn-auto").addEventListener("click", () => {
    scale().applyOptions({ autoScale: !scale().options().autoScale });
    syncAutoButton();
  });
  syncAutoButton();
}

function syncAutoButton() {
  const on = !!state.chart?.priceScale("right").options().autoScale;
  $("#btn-auto")?.classList.toggle("on", on);
}

// scrollToNow glides to the newest bar. Not the library's scrollToRealTime:
// its animation stops a bar short of the edge on this version.
function scrollToNow() {
  const ts = state.chart.timeScale();
  const from = ts.scrollPosition(), to = freshView().right;
  const t0 = performance.now(), ms = 260;
  const step = (now) => {
    const k = Math.min(1, (now - t0) / ms);
    const e = 1 - Math.pow(1 - k, 3);
    ts.scrollToPosition(from + (to - from) * e, false);
    if (k < 1) requestAnimationFrame(step);
  };
  requestAnimationFrame(step);
}

// nudge moves the view by whole bars: positive is towards the present.
function nudge(bars) {
  const ts = state.chart.timeScale();
  ts.scrollToPosition(ts.scrollPosition() + bars, false);
}

// zoomBy changes the bar width around the right edge, as the wheel does.
function zoomBy(factor) {
  const ts = state.chart.timeScale();
  const next = Math.min(140, Math.max(0.4, ts.options().barSpacing * factor));
  ts.applyOptions({ barSpacing: next });
  state.layer?.redraw();
}

// resetChart is Alt+R: auto scale, the default width, the present.
function resetChart() {
  state.chart.timeScale().applyOptions({ barSpacing: DEFAULT_BAR_SPACING });
  resetView();
  syncAutoButton();
}

/* ── data ───────────────────────────────────────────────────────────── */

// Loading a symbol is three round trips and a full re-render, and clicking down
// a watchlist starts a new one before the last has finished. Left alone they
// overlap: each one repaints the whole chart, and — worse — they finish in
// whatever order the network returns them, so a slow symbol clicked first can
// land after a cached one clicked second and leave you looking at neither the
// one you chose nor the one on screen.
//
// So a load carries a sequence number. A newer one makes every older one give
// up at its next step, and aborts its request rather than leaving it to
// finish into nothing.
let loadSeq = 0;
let inFlight = null;
// loading is the load under way and what it loads. Asked for the same again —
// a second click on a pair that is slow to come — it is waited on, not started
// over: starting over cancelled the request it was waiting for.
let loading = null;

// loadSymbol shows that bars are on their way when they take a moment — a
// cold week of minute bars takes seconds — so the old bars under the new
// timeframe's name are not taken for the new ones. The newest load owns the
// sign: one superseded leaves it to its successor.
export const loadSymbol = guard(async (symbol, interval) => {
  if (!state.chart) { startOn(symbol, interval); return openChart(); }
  const key = `${symbol}|${interval || state.interval}`;
  if (loading?.key === key) return loading.done;
  const mine = loadSeq + 1;
  const sign = $("#chart-loading");
  const shown = setTimeout(() => { if (sign && loadSeq === mine) sign.hidden = false; }, 300);
  const done = loadSymbolNow(symbol, interval);
  loading = { key, done };
  try {
    await done;
  } finally {
    if (loading?.done === done) loading = null;
    clearTimeout(shown);
    if (sign && loadSeq === mine) sign.hidden = true;
  }
});

async function loadSymbolNow(symbol, interval) {
  const seq = ++loadSeq;
  const superseded = () => seq !== loadSeq;
  // A timeframe change on the same instrument keeps the moment being read; a
  // new instrument starts at its present.
  const anchor = symbol === state.symbol && interval && interval !== state.interval ? viewAnchor() : null;

  inFlight?.abort();
  const ctl = new AbortController();
  inFlight = ctl;

  if (interval) state.interval = interval;
  state.symbol = symbol;
  // The page's first symbol is named at once; a later one with its bars, so
  // the last one's bars never stand under its name.
  if ($("#chart-symbol").textContent === "—") $("#chart-symbol").textContent = ticker(symbol);
  state.replay = null;
  $("#btn-replay").classList.remove("on");

  // The first page is asked for alongside the symbol's timeframes, not after
  // them: that wait was a round trip on every first open of a symbol, most of
  // a fifth of a second on a phone. Only a symbol without this timeframe asks
  // again, for the one it does have.
  const asked = state.interval;
  const early = intervalCache.has(symbol) ? null : new AbortController();
  if (early) ctl.signal.addEventListener("abort", () => early.abort());
  const earlyPage = early && firstPage(symbol, asked, early.signal);
  earlyPage?.catch(() => {}); // read below, or dropped
  await refreshIntervals(symbol, ctl.signal);
  if (superseded()) return;
  const useEarly = earlyPage && state.interval === asked;
  if (early && !useEarly) early.abort();

  let res;
  try {
    res = await (useEarly ? earlyPage : firstPage(symbol, state.interval, ctl.signal));
  } catch (err) {
    // An abort is this function's own doing, not a failure to report.
    if (err.name === "AbortError" || superseded()) return;
    throw err;
  }
  if (superseded()) return;

  state.symbol = res.symbol;
  state.candles = (res.candles || []).map(toBar);
  state.barsOf = `${state.symbol}|${state.interval}`;
  state.history = freshHistory();

  if (state.candles.length) {
    state.digits = chartDigits(state.symbol, state.candles);
    symbolDigits.set(state.symbol, state.digits);
    state.main.applyOptions({
      priceFormat: { type: "price", precision: state.digits, minMove: Math.pow(10, -state.digits) },
    });
  }

  // Between the new bars going in and the view being placed, the chart applies
  // the old scroll position to them — often far to the left — and announces
  // it. That passing view must not fetch a page nobody asked for.
  //
  // The indicators are rebuilt before the view is placed, not after. The chart
  // numbers its bars across every series together, and an indicator still
  // holding the previous timeframe's times adds months of extra slots: a view
  // placed by bar index then lands far from the moment it was aimed at.
  let placed;
  state.placing = true;
  try {
    applySeriesData();
    recomputeIndicators();
    placed = anchor ? placeAnchor(anchor) : (resetView(), true);
  } finally {
    state.placing = false;
  }

  // The name goes up with the bars: what follows asks the server for more,
  // and one answer that failed left the chart without a name.
  $("#chart-symbol").textContent = ticker(state.symbol);
  await state.layer.setContext(state.symbol, state.interval)
    .catch((err) => { if (!superseded()) toast(`Çizimler yüklenemedi: ${err.message}`, true); });
  if (superseded()) return;
  alertsSymbolChanged();
  demoSymbolChanged();
  // Drawing labels format prices themselves; without this a EURUSD level would
  // be rounded to two decimals and read 1.16 instead of 1.15734.
  state.layer.priceDigits = state.digits;
  state.layer.setData(state.candles, TF_SECONDS[state.interval] || 60);
  rebuildBlocks();
  // The moment was before this timeframe's first page: fetch back to it, then
  // go there. Done after the chart is up, so the switch itself is not held.
  if (!placed) {
    const reached = await ensureHistoryTo(anchor.time);
    if (superseded()) return;
    placeAnchor(anchor, true);
    if (!reached) toast(`${state.interval} için o tarihte veri yok — en eski veri gösteriliyor`);
  }

  // A short history placed at the left edge would otherwise wait for the
  // first scroll to fill in.
  pageIfNearEdge();
  state.ind?.values();
  renderLegend();

  renderWatchlist();
  loadTradeMarks(state.symbol);
  updateHeaderQuote();

  // Tell the collectors which chart is open so its candle stream is live.
  announceCharts();
  followMainSymbol();
  localStorage.setItem("last-symbol", state.symbol);
  localStorage.setItem("last-interval", state.interval);
  rememberSymbol(state.symbol);
  // Anything reading alongside the chart — the ChartGo strip, for one — needs
  // to know the instrument moved, without this module having to know who is
  // listening for it.
  document.dispatchEvent(new CustomEvent("chart-symbol", { detail: state.symbol }));
}

// VISIBLE_BARS is how much history a freshly opened chart shows. Fitting the
// whole download instead would squeeze a week of minute bars into the pane and
// land you nowhere near the current price.
const VISIBLE_BARS = 160;

// freshView is how many bars of history and of empty space a fresh view
// holds in a pane this wide: 160 and 30 where they get 4.5 px or more each,
// fewer in a narrower pane with the same sixth left empty. A phone's 320 px
// drew those 190 bars 1.7 px apart, a line rather than candles; it now
// opens on some 60.
const MIN_BAR_PX = 4.5;
export function freshView() {
  // The pane is measured before the new prices have widened the price axis
  // (a phone's read 330 px, then 308), or before it has any width at all:
  // the stage's width less a priced axis, some 80 px, bounds it.
  const guess = ($("#chart-stage")?.clientWidth || innerWidth) - 80;
  const pane = state.chart?.timeScale().width() || 0;
  const width = pane ? Math.min(pane, guess) : guess;
  const full = VISIBLE_BARS + DEFAULT_RIGHT_OFFSET;
  const total = Math.max(40, Math.min(full, Math.floor(width / MIN_BAR_PX)));
  const right = Math.round((total * DEFAULT_RIGHT_OFFSET) / full);
  return { history: total - right, right };
}

// resetView re-frames the chart for a newly loaded instrument.
//
// The price scale is the part that matters: lightweight-charts stops
// auto-scaling as soon as the price axis has been dragged, and that sticks
// across a symbol change. Going from SOL at 75 to BTC at 64000 then leaves the
// candles far above the visible window, so the chart looks empty and the price
// has to be hunted for. Re-arming autoScale on every load is what keeps a
// symbol switch landing on the price.
function resetView() {
  state.chart.priceScale("right").applyOptions({ autoScale: true });
  syncAutoButton();
  const ts = state.chart.timeScale();
  const n = state.candles.length;
  const view = freshView();
  if (n > view.history) ts.setVisibleLogicalRange({ from: n - view.history, to: n - 1 + view.right });
  else ts.fitContent();
}

// viewAnchor is what a timeframe change keeps: the moment in the middle of the
// view and how many bars wide the view is — or, when the newest bar is on
// screen, that the view follows the present, which the next timeframe should
// then do as well.
function viewAnchor() {
  const n = state.candles.length;
  const r = state.chart.timeScale().getVisibleLogicalRange();
  if (!n || !r) return null;
  const width = r.to - r.from;
  // A couple of bars of slack: a pan back to the present rarely stops exactly
  // on the newest bar, and the chart's own scroll to it stops a bar short.
  if (r.to >= n - 3) return { live: true, width, offset: Math.max(0, r.to - (n - 1)) };
  const i = Math.max(0, Math.min(n - 1, Math.round((r.from + r.to) / 2)));
  return { time: state.candles[i].time, width };
}

// placeAnchor puts the view back on an anchor at the same width in bars, which
// is the same bar spacing: a higher timeframe shows more time around the same
// moment, a lower one less. It reports false when the moment is older than the
// bars loaded, so the caller can fetch back to it first; force places it at
// the oldest bar there is instead.
function placeAnchor(anchor, force = false) {
  state.chart.priceScale("right").applyOptions({ autoScale: true });
  syncAutoButton();
  const ts = state.chart.timeScale();
  const n = state.candles.length;
  if (!n) return true;
  // Five thousand minute bars wide is fine on a minute chart; on a weekly one
  // with four hundred bars it would squeeze them all against the right edge.
  anchor = { ...anchor, width: Math.min(anchor.width, n + 10) };
  if (anchor.live) {
    const to = n - 1 + anchor.offset;
    ts.setVisibleLogicalRange({ from: to - anchor.width, to });
    return true;
  }
  // Older than the bars loaded: the view is left where it is — sending it to
  // the left edge would start a page of its own alongside the fetch that is
  // about to bring the moment in.
  if (!force && anchor.time < state.candles[0].time && !state.history.done) return false;
  const i = indexAtOrBefore(anchor.time);
  const half = anchor.width / 2;
  // Never past the present: a moment near it lands with the newest bar where
  // a fresh view puts it rather than with empty future filling half the pane.
  const to = Math.min(i + half, n - 1 + DEFAULT_RIGHT_OFFSET);
  ts.setVisibleLogicalRange({ from: to - anchor.width, to });
  return true;
}

// indexAtOrBefore finds the last bar opening at or before a time, or the
// first bar when the time is earlier than all of them.
export function indexAtOrBefore(time) {
  const c = state.candles;
  let lo = 0, hi = c.length - 1;
  if (!c.length || time <= c[0].time) return 0;
  while (lo < hi) {
    const mid = (lo + hi + 1) >> 1;
    if (c[mid].time <= time) lo = mid; else hi = mid - 1;
  }
  return lo;
}

/* ── history paging ─────────────────────────────────────────────────── */

// The first load is enough to read the present. Everything before it arrives
// a page at a time as the chart is scrolled towards the left edge of what is
// loaded — the same page size the first load used, so a page is never a
// download anyone waits on.
const HISTORY_MARGIN = 40;        // bars left of the view that start the next page
const HISTORY_MAX_BARS = 150_000; // a ceiling for the page, not for any one chart

// history: done — nothing older exists (or the ceiling is reached); loading —
// the page in flight, shared by everyone who asks meanwhile; retryAt — after a
// failure, when to try again; empty/cursor — how many pages in a row came back
// empty, and where the next one ends.
function freshHistory() {
  return { done: false, loading: null, retryAt: 0, empty: 0, cursor: null };
}

// pageIfNearEdge is the trigger: the view has come within a few bars of the
// oldest one loaded. The chart announces some range changes a frame late —
// after a load, first the old scroll position applied to the new bars, then
// the view actually placed — so the decision waits a moment and reads the
// range as it is then, not as an event said it was. The wait does not restart
// on every event, so a long drag still pages as it goes.
let pageTimer = 0;
function pageIfNearEdge() {
  if (pageTimer) return;
  pageTimer = setTimeout(() => {
    pageTimer = 0;
    if (state.placing || !state.chart) return;
    const r = state.chart.timeScale().getVisibleLogicalRange();
    if (r && r.from < HISTORY_MARGIN) loadOlder();
  }, 100);
}

function pageSeconds() {
  const hours = TF_HOURS[state.interval];
  return hours ? hours * 3600 : (TF_DAYS[state.interval] || 365) * 86400;
}

// firstPage asks for a chart's opening bars: its timeframe's usual span.
function firstPage(symbol, interval, signal) {
  // The server counts days as whole numbers, so a shorter window is asked for
  // as an explicit start rather than a fraction it would reject.
  const q = new URLSearchParams({ symbol, interval });
  const hours = TF_HOURS[interval];
  if (hours) q.set("start", new Date(Date.now() - hours * 3600e3).toISOString());
  else q.set("days", String(TF_DAYS[interval] || 365));
  return api(`/api/candles?${q}`, { signal });
}

// loadOlder fetches the page before the oldest loaded bar — or, given a start,
// everything back to it in one request — and puts it in front of the series
// without moving the view.
function loadOlder(start) {
  const h = state.history;
  if (h.loading) return h.loading;
  if (h.done || state.replay !== null || !state.candles.length || Date.now() < h.retryAt) return Promise.resolve(false);
  if (state.candles.length >= HISTORY_MAX_BARS) { h.done = true; return Promise.resolve(false); }

  const seq = loadSeq;
  const first = state.candles[0].time;
  const end = start ? first : (h.cursor ?? first);
  const from = start ?? end - pageSeconds();
  const q = new URLSearchParams({
    symbol: state.symbol,
    interval: state.interval,
    start: new Date(from * 1000).toISOString(),
    end: new Date(end * 1000).toISOString(),
  });
  h.loading = (async () => {
    try {
      const res = await api(`/api/candles?${q}`);
      // Anything that replaced the bars meanwhile — another symbol, another
      // timeframe — makes this page belong to a chart no longer on screen.
      if (seq !== loadSeq || state.candles[0]?.time !== first) return false;
      const older = (res.candles || []).map(toBar).filter((b) => b.time < first);
      if (!older.length) {
        // An empty page is a closed market as often as the start of history —
        // a long holiday on a minute chart. One more page further back tells
        // the two apart; an explicit start has no further back to try.
        h.empty++;
        h.cursor = from;
        if (start || h.empty >= 2) h.done = true;
        return false;
      }
      h.empty = 0;
      h.cursor = null;
      prependBars(older);
      return true;
    } catch {
      h.retryAt = Date.now() + 15_000;
      return false;
    } finally {
      h.loading = null;
      // An empty or short page can leave the view still at the edge, with
      // nothing to scroll that would ask again.
      if (state.history === h && !start) pageIfNearEdge();
    }
  })();
  return h.loading;
}

// prependBars puts older bars in front of the series while the bars on screen
// stay exactly where they are. The chart mostly keeps its view across a
// setData by itself, but not always — a view placed a moment before was seen
// to stay at its old indexes and land months back — so the view is moved on by
// the number of bars that arrived, which is right in every case.
function prependBars(older) {
  const ts = state.chart.timeScale();
  const r = ts.getVisibleLogicalRange();
  state.placing = true;
  try {
    state.candles = older.concat(state.candles);
    if (state.replay !== null) state.replay += older.length;
    applySeriesData();
    state.layer.setData(state.candles, TF_SECONDS[state.interval] || 60);
    rebuildBlocks();
    recomputeIndicators();
    if (r) ts.setVisibleLogicalRange({ from: r.from + older.length, to: r.to + older.length });
  } finally {
    state.placing = false;
  }
}

// ensureHistoryTo fetches back to a moment in one request — a saved chart from
// last month, a date kept across a timeframe change — rather than paging
// towards it, with a little of what came before for context. It reports
// whether the bars now reach that far.
const LEAD_BARS = 200;
async function ensureHistoryTo(time) {
  const reached = () => state.candles.length > 0 && state.candles[0].time <= time;
  for (let tries = 0; tries < 3 && !reached() && !state.history.done; tries++) {
    if (!state.candles.length) return false;
    const sec = TF_SECONDS[state.interval] || 60;
    const start = time - LEAD_BARS * sec;
    if ((state.candles[0].time - start) / sec + state.candles.length > HISTORY_MAX_BARS) return false;
    await loadOlder(start);
  }
  return reached();
}

export function toBar(c) {
  return {
    time: Math.floor(new Date(c.time).getTime() / 1000),
    open: c.open, high: c.high, low: c.low, close: c.close, volume: c.volume,
  };
}

// visibleCandles honours replay: everything after the cursor is hidden so the
// past can be walked forward bar by bar without knowing what came next.
function visibleCandles() {
  if (state.replay === null) return state.candles;
  return state.candles.slice(0, state.replay);
}

function applySeriesData() {
  const bars = visibleCandles();
  const c = seriesColors();
  const src = state.type === "heikin" ? heikinAshi(bars) : bars;
  // Anchor the Heikin Ashi chain on the second-to-last bar: the last one may
  // still be forming, and a live tick has to be able to re-derive it.
  state.haPrev = state.type === "heikin" && src.length > 1 ? src[src.length - 2] : null;
  state.haLast = state.type === "heikin" && src.length ? src[src.length - 1] : null;

  if (["line", "area", "baseline"].includes(state.type)) {
    state.main.setData(src.map((b) => ({ time: b.time, value: b.close })));
  } else {
    state.main.setData(src);
  }
  // Forex from the public feeds carries no volume at all. Drawing it anyway
  // left an empty panel with its averages as a flat line along the bottom —
  // furniture that says nothing — so an instrument without volume has none.
  state.hasVolume = bars.some((b) => b.volume > 0);
  applyVolume(bars);
  if (state.layer) state.layer.setData(bars, TF_SECONDS[state.interval] || 60);
  updateFlatWarning();
  paintTradeMarks();
}

// volumeShown: there is volume to show, it is switched on, and the indicators
// have not all been put away.
const volumeShown = () => state.hasVolume && state.volumeOn && !state.ind?.allHidden;

// applyVolume (re)writes the volume bars and their averages, or clears them.
function applyVolume(bars = visibleCandles()) {
  if (!state.volume) return;
  const c = seriesColors();
  const on = volumeShown();
  state.volume.setData(on ? bars.map((b) => ({
    time: b.time,
    value: b.volume,
    color: (b.close >= b.open ? c.up : c.down) + "40",
  })) : []);
  const vols = bars.map((b) => b.volume || 0);
  for (const m of state.volMA || []) {
    const avg = sma(vols, m.period);
    m.series.setData(on ? bars
      .map((b, i) => ({ time: b.time, value: avg[i] }))
      .filter((p) => isFinite(p.value)) : []);
  }
  // The candles keep the room the bars would take only while the bars show.
  state.chart.priceScale("right").applyOptions({ scaleMargins: { top: 0.08, bottom: on ? 0.24 : 0.08 } });
}

function heikinAshi(bars) {
  const out = [];
  let prev = null;
  for (const b of bars) {
    const close = (b.open + b.high + b.low + b.close) / 4;
    const open = prev ? (prev.open + prev.close) / 2 : (b.open + b.close) / 2;
    const ha = {
      time: b.time, open, close,
      high: Math.max(b.high, open, close),
      low: Math.min(b.low, open, close),
    };
    out.push(ha);
    prev = ha;
  }
  return out;
}

/* ── live updates ───────────────────────────────────────────────────── */

// catchUp puts in the bars the stream missed while it was down (the machine
// slept, the network dropped), each as a live bar would go in, so the view
// stays where the reader left it. A gap too long to feed bar by bar reloads
// the chart instead.
const CATCHUP_MAX = 500;
const catchUp = guard(async () => {
  if (state.replay !== null || !state.symbol || !state.candles.length) return;
  const { symbol, interval } = state;
  const last = state.candles[state.candles.length - 1].time;
  const missed = (Date.now() / 1000 - last) / (TF_SECONDS[interval] || 60);
  if (missed < 2) return; // only the forming bar: the stream carries it
  if (missed > CATCHUP_MAX) { await loadSymbol(symbol, interval); return; }
  const q = new URLSearchParams({ symbol, interval, start: new Date(last * 1000).toISOString() });
  const res = await api(`/api/candles?${q}`);
  if (symbol !== state.symbol || interval !== state.interval) return;
  for (const c of res.candles || []) onBar({ ...c, symbol, interval });
});

function onBar(bar) {
  for (const c of state.cells) c.onBar(bar);
  if (bar.symbol !== state.symbol || bar.interval !== state.interval) return;
  // state.symbol names the chart being loaded before its bars are in: a live
  // bar then went into an empty chart (or the last instrument's bars), the
  // pager read that lone bar as the left edge and fetched a page before it,
  // thrown away when the real page landed — on a phone, most opens raced a
  // second 15m page (138 KB, most of a second on its line) against the first.
  if (state.barsOf !== `${bar.symbol}|${bar.interval}`) return;
  if (state.replay !== null) return; // replay owns the view

  const t = Math.floor(new Date(bar.time).getTime() / 1000);
  const b = { time: t, open: bar.open, high: bar.high, low: bar.low, close: bar.close, volume: bar.volume };
  const last = state.candles[state.candles.length - 1];
  const opened = !last || t > last.time;
  if (last && last.time === t) state.candles[state.candles.length - 1] = b;
  else if (opened) state.candles.push(b);
  else return;
  keyLevelsBar(b, TF_SECONDS[state.interval]);
  // A new bar means the one before it closed: the ICT reading can change.
  if (opened && last) ictBarClosed();

  // Everything below is deliberately incremental. setData is a full replace: on
  // a per-second tick it would re-ingest the whole series — six indicator lines
  // over ten thousand bars each — where update() touches one point.
  if (state.type === "heikin") {
    // The anchor moves when a new bar opens, not when one is marked closed. A
    // polled chart sends the same closed bar again on later rounds, and moving
    // it on "closed" re-derived that bar from itself.
    if (opened && state.haLast) state.haPrev = state.haLast;
    const ha = heikinNext(b);
    state.haLast = ha;
    state.main.update(ha);
  } else if (["line", "area", "baseline"].includes(state.type)) {
    state.main.update({ time: t, value: b.close });
  } else {
    state.main.update(b);
  }
  const c = seriesColors();
  if (!state.hasVolume && b.volume > 0) {
    applySeriesData(); // volume turned up: the panel comes back with the history
  } else if (volumeShown()) {
    state.volume.update({ time: t, value: b.volume, color: (b.close >= b.open ? c.up : c.down) + "40" });
    updateVolumeMA();
  }
  syncBlocks();
  state.layer.syncTimes();
  updateIndicatorsLast();
  if (!state.hovering) renderLegend();
}

// The watchlist is painted once a frame with the latest quote of each
// symbol, not on every message: a frame that would show two prices for one
// row shows the second, and a hidden page paints nothing until it is back.
const watchDue = new Map();
let watchFrame = 0;
function paintWatchDue() {
  watchFrame = 0;
  for (const q of watchDue.values()) updateWatchRow(q);
  watchDue.clear();
}

function onQuote(q) {
  lastSeen.set(q.symbol, Date.now());
  watchDue.set(q.symbol, q);
  if (!watchFrame) watchFrame = requestAnimationFrame(paintWatchDue);
  if (q.symbol === state.symbol) {
    updateHeaderQuote();
    keyLevelsQuote(q);
  }
}

function updateHeaderQuote() {
  const q = quotes.get(state.symbol);
  const px = $("#chart-price"), ch = $("#chart-change");
  if (!q) { px.textContent = "—"; ch.textContent = ""; return; }
  const d = digitsOf(state.symbol, q.price);
  px.textContent = chartPrice(q.price, d);
  // The amount in its own span: a narrow toolbar drops it and keeps the
  // percentage (style.css).
  ch.replaceChildren(
    el("span", { class: "chg-abs", text: `${signed(q.change || 0, (a) => chartPrice(a, d))} ` }),
    `(${pct(Number(q.changePct || 0))})`,
  );
  ch.className = "sym-chg dir " + signClass(q.changePct);
  px.className = "sym-price " + signClass(q.changePct);
  updateHeaderFreshness();
}

/* ── freshness ──────────────────────────────────────────────────────── */

// How long a quote may go without an update before the panel stops presenting
// it as live. Binance ticks about once a second; the poller runs every 15s, so
// it is allowed four missed rounds before anyone is told.
const STALE_AFTER = { binance: 30_000, other: 70_000 };

// lastSeen holds when each symbol's quote actually reached this page. It is a
// local clock on purpose: comparing the server's timestamp to the browser's
// would drift the moment the panel is opened from another machine.
const lastSeen = new Map();

function staleAfter(symbol) {
  return onBinance(symbol) ? STALE_AFTER.binance : STALE_AFTER.other;
}

// quoteAge returns milliseconds since the quote arrived, falling back to the
// server's own stamp for the snapshot that paints the first frame.
function quoteAge(symbol) {
  const seen = lastSeen.get(symbol);
  if (seen) return Date.now() - seen;
  const q = quotes.get(symbol);
  if (q?.received) return Date.now() - new Date(q.received).getTime();
  return Infinity;
}

const isStale = (symbol) => quoteAge(symbol) > staleAfter(symbol);

// ageText is the short form a trader can read at a glance.
function ageText(ms) {
  if (!isFinite(ms)) return "veri yok";
  const s = Math.floor(ms / 1000);
  if (s < 60) return `${s} sn`;
  if (s < 3600) return `${Math.floor(s / 60)} dk`;
  return `${Math.floor(s / 3600)} sa`;
}

// sweepFreshness re-checks every row on a timer. Staleness is the absence of
// events, so nothing else would ever trigger the repaint.
function sweepFreshness() {
  for (const row of $$(".watch-row")) {
    const sym = row.dataset.symbol;
    const stale = isStale(sym);
    row.classList.toggle("stale", stale);
    const chg = row.querySelector(".chg");
    if (!chg) continue;
    if (stale) {
      chg.textContent = ageText(quoteAge(sym));
      chg.className = "chg age";
    } else {
      const q = quotes.get(sym);
      chg.textContent = q ? pct(q.changePct) : "—";
      chg.className = "chg dir " + (q ? signClass(q.changePct) : "");
    }
  }
  updateHeaderFreshness();
}

function updateHeaderFreshness() {
  const box = $("#chart-stale");
  if (!box || !state.symbol) return;
  // In the broker's weekend the chart stands at Friday's close, and over a
  // holiday at the last one before it. A price that moves meanwhile is the
  // perpetual's, and is named as such beside it.
  const shut = !!quotes.get(state.symbol)?.closed;
  box.classList.toggle("shut", shut);
  if (shut) {
    const moves = !state.symbol.startsWith("yahoo:"), on = opensOn(state.symbol);
    box.hidden = false;
    if (on) {
      box.textContent = "piyasa kapalı";
      box.title = moves
        ? `Piyasa kapalı. Bu fiyat tatilde de süren vadeli kontratın. Grafik, alarmlar ve demo emirleri son kapanışta durur, ${on} 17:00'de (New York) yeniden başlar.`
        : `Piyasa ${on} 17:00'de (New York) açılır.`;
      return;
    }
    box.textContent = moves ? "hafta sonu fiyatı" : "piyasa kapalı";
    box.title = moves
      ? "Piyasa kapalı. Bu fiyat hafta sonu da süren vadeli kontratın. Grafik, alarmlar ve demo emirleri cuma kapanışında durur, pazar 17:00'de (New York) yeniden başlar."
      : "Piyasa pazar 17:00'de (New York) açılır.";
    return;
  }
  box.title = "";
  if (isStale(state.symbol)) {
    // A symbol no quote has reached yet has no age to give.
    const age = quoteAge(state.symbol);
    box.hidden = false;
    box.textContent = isFinite(age) ? `⚠ ${ageText(age)} önce güncellendi` : "⚠ canlı fiyat yok";
  } else {
    box.hidden = true;
  }
}

// Some providers (Yahoo's free forex feed at 1m/5m, notably) repeat the last
// quote instead of reporting a fresh OHLC when nothing new came in. A
// candlestick chart built from that has no wicks or bodies to show — it looks
// broken rather than merely quiet, so flag it instead of leaving the reader to
// wonder if the chart failed to load.
const FLAT_WARN_THRESHOLD = 0.5;
// Measured 2026-12-05: Yahoo sends EURUSD, GBPUSD, AUDUSD and NZDUSD at one
// minute as one price a bar (99.8–100 % flat; AUD and NZD at two minutes
// too), and their inverses (EUR=X…) are the same series turned over, so
// there is nothing to rebuild the minute from. At fifteen minutes under 1 %
// of bars are flat on every pair. The flag says where the moves are and
// takes the chart there.
const FLAT_BETTER = "15m";

// Driven from applySeriesData, which is the one place the visible series
// changes — a load, a timeframe switch, a replay step. Running it off the
// quote timer instead would recount a full one-second day every five seconds
// for an answer that cannot have moved: a price tick does not reshape bars
// that have already closed.
function updateFlatWarning() {
  const box = $("#chart-flat");
  if (!box) return;
  const bars = visibleCandles();
  if (bars.length < 10) { box.hidden = true; return; }
  let flat = 0;
  for (const b of bars) {
    if (b.open === b.high && b.high === b.low && b.low === b.close) flat++;
  }
  const ratio = flat / bars.length;
  if (ratio >= FLAT_WARN_THRESHOLD) {
    const pct = Math.round(ratio * 100);
    const better = state.intervals.includes(FLAT_BETTER) &&
      (TF_SECONDS[state.interval] || 0) < TF_SECONDS[FLAT_BETTER] ? FLAT_BETTER : "";
    box.hidden = false;
    box.classList.toggle("act", !!better);
    // The share in brackets, not with a case ending: Turkish suffixes follow
    // the number's sound (%99'u, %100'ü), and a wrong one reads worse.
    box.textContent = better
      ? `⚠ ${state.interval} barlar düz (%${pct}) · ${better}'ye geç`
      : `⚠ barlar düz geldi (%${pct})`;
    box.title = better
      ? `Sağlayıcı bu sembolü ${state.interval}'de bar başına tek fiyatla veriyor: fitil ve gövde yok. ${better} ve üstünde barlar gerçek hareketi taşır. Tıkla: ${better}'ye geç.`
      : FLAT_TITLE;
    const go = better ? () => loadSymbol(state.symbol, better) : null;
    box.onclick = go;
    box.onkeydown = go && ((ev) => {
      if (ev.key === "Enter" || ev.key === " ") { ev.preventDefault(); go(); }
    });
    if (go) {
      box.tabIndex = 0;
      box.setAttribute("role", "button");
    } else {
      box.removeAttribute("tabindex");
      box.removeAttribute("role");
    }
  } else {
    box.hidden = true;
  }
}
const FLAT_TITLE = "Görünen barların çoğu sağlayıcıdan gövdesiz/fitilsiz (O=H=L=C) geldi — bu periyotta gerçek fiyat hareketi kaybolmuş olabilir";

/* ── timeframes ─────────────────────────────────────────────────────── */

// A symbol's timeframe list does not change, so it is asked for once and then
// remembered: on a second visit that is a round trip saved off the front of
// every switch.
const intervalCache = new Map();

// intervalsFor answers a symbol's timeframes for a companion chart, from the
// same cache, without touching the main chart's buttons.
export async function intervalsFor(symbol) {
  let ivs = intervalCache.get(symbol);
  if (!ivs) {
    try {
      const res = await api(`/api/resolve?symbol=${encodeURIComponent(symbol)}`);
      ivs = res?.intervals?.length ? res.intervals : null;
      if (ivs) intervalCache.set(symbol, ivs);
    } catch { /* fall back to the full list */ }
  }
  return ivs || Object.keys(TF_SECONDS);
}

async function refreshIntervals(symbol, signal) {
  try {
    let ivs = intervalCache.get(symbol);
    if (!ivs) {
      const res = await api(`/api/resolve?symbol=${encodeURIComponent(symbol)}`, { signal });
      ivs = res?.intervals?.length ? res.intervals : null;
      if (ivs) intervalCache.set(symbol, ivs);
    }
    if (ivs) state.intervals = ivs;
  } catch { /* fall back to the full list */ }
  if (!state.intervals.includes(state.interval)) state.interval = state.intervals.includes("15m") ? "15m" : state.intervals[0];
  buildTimeframes();
}

// FAVOURITE_TFS are the timeframes on the toolbar, as TradingView keeps its
// favourites there; the rest are one click away under the caret. A chosen
// timeframe that is not a favourite shows while it is on.
const FAVOURITE_TFS = ["1m", "5m", "15m", "1h", "4h", "1d"];
const TF_NAMES = { "1s": "1 saniye", "1m": "1 dakika", "5m": "5 dakika", "15m": "15 dakika", "30m": "30 dakika", "1h": "1 saat", "4h": "4 saat", "1d": "1 gün", "1w": "1 hafta" };

function buildTimeframes() {
  const host = $("#tf-group");
  const extras = state.intervals.filter((iv) => !FAVOURITE_TFS.includes(iv));
  host.replaceChildren(...state.intervals.map((iv) =>
    el("button", {
      class: "tf" + (iv === state.interval ? " on" : "") + (FAVOURITE_TFS.includes(iv) || iv === state.interval ? "" : " tf-extra"),
      text: iv,
      title: TF_NAMES[iv] || iv,
      // Alone on a narrow chart's bar, the one in use opens the list.
      onclick: (ev) => (iv === state.interval && ev.currentTarget.offsetWidth * 2 > host.offsetWidth ? openTimeframeMenu(ev.currentTarget) : loadSymbol(state.symbol, iv)),
    })),
  // Without others it waits for a bar too narrow for these.
  el("button", {
    type: "button", class: "tf tf-more" + (extras.length ? "" : " tf-lone"), title: "Diğer periyotlar", "aria-label": "Diğer periyotlar",
    onclick: (ev) => openTimeframeMenu(ev.currentTarget),
  }, [svg(["M8 10l4 4 4-4"])]));
}

function openTimeframeMenu(anchor) {
  closeMenu();
  const menu = el("div", { class: "rail-menu draw-ctx" }, [
    el("div", { class: "grp", text: "Periyot" }),
    ...state.intervals.map((iv) => el("button", {
      type: "button", class: iv === state.interval ? "on" : "",
      onclick: () => { closeMenu(); loadSymbol(state.symbol, iv); },
    }, [el("span", { text: TF_NAMES[iv] || iv }), el("span", { class: "kbd", text: iv })])),
  ]);
  document.body.append(menu);
  placeMenu(menu, anchor, 2);
  holdMenu(menu);
}

/* ── layers ─────────────────────────────────────────────────────────── */

// LAYERS are everything drawn over the candles that is not the trader's own
// drawing: one menu turns each on or off, so the toolbar keeps one button.
export { tradeMarksShown };

export const LAYERS = [
  { key: "levels", label: "Anahtar seviyeler", hint: "Önceki gün/hafta yüksek-düşük, açılışlar",
    on: () => keyLevelsLayer("levels"), set: (v) => setKeyLevelsLayer("levels", v) },
  { key: "table", label: "Seans tablosu", hint: "Asya, Londra, NY aralıkları ve istatistikleri",
    on: () => keyLevelsLayer("table"), set: (v) => setKeyLevelsLayer("table", v) },
  { key: "killzones", label: "Seans kutuları", hint: "ICT killzone kutuları, 30 dakika ve altında",
    on: () => state.killzones, set: (v) => setKillzones(v) },
  { key: "news", label: "Haber bayrakları", hint: "Yüksek etkili haberler grafiğin altında",
    on: () => calendarFlags(), set: (v) => setCalendarFlags(v) },
  { key: "indicators", label: "Göstergeler", hint: "Eklediğin bütün göstergeler (⌥H)",
    on: () => !state.ind?.allHidden, set: (v) => state.ind?.setAllHidden(!v) },
  { key: "trades", label: "İşlem okları", hint: "Journal'daki ve demo hesaptaki işlemlerinin giriş ve çıkışları",
    on: () => tradesOn(), set: (v) => setTradeMarks(v) },
];

function setKillzones(on) {
  state.killzones = on;
  try { localStorage.setItem("kz", on ? "1" : "0"); } catch { /* a preference */ }
  $("#btn-killzone")?.classList.toggle("on", on);
  state.layer?.redraw();
}

export function toggleLayer(key) {
  const l = LAYERS.find((x) => x.key === key);
  if (l) l.set(!l.on());
  syncLayersButton();
  state.layer?.redraw();
}

function syncLayersButton() {
  // Indicators and trade arrows count only when there are some: an empty
  // set is not a layer showing anything.
  const n = LAYERS.filter((l) => l.on() && (l.key !== "indicators" || state.ind?.list.length)
    && (l.key !== "trades" || tradeMarksShown().length)).length;
  const btn = $("#btn-layers");
  if (!btn) return;
  btn.classList.toggle("on", n > 0);
  btn.dataset.count = n ? String(n) : "";
}

function openLayersMenu(anchor) {
  closeMenu();
  const row = (l) => el("label", { class: "lay-opt layer-row", title: l.hint }, [
    el("input", { type: "checkbox", checked: l.on() ? "checked" : null, onchange: (ev) => { l.set(ev.target.checked); syncLayersButton(); state.layer?.redraw(); } }),
    el("span", { text: l.label }),
  ]);
  const menu = el("div", { class: "rail-menu draw-ctx layers-menu" }, [
    el("div", { class: "grp", text: "Katmanlar" }),
    ...LAYERS.map(row),
  ]);
  document.body.append(menu);
  placeMenu(menu, anchor, 2);
  holdMenu(menu);
}

// cleanStart turns the layers off once, for the simpler chart: a returning
// trader turns back on what they use from the layers menu.
function cleanStart() {
  try {
    if (localStorage.getItem("layers.v1")) return;
    localStorage.setItem("layers.v1", "1");
  } catch { return; }
  setKeyLevelsLayer("levels", false);
  setKeyLevelsLayer("table", false);
  state.killzones = false;
  try { localStorage.setItem("kz", "0"); } catch { /* a preference */ }
}

/* ── the overflow menu ──────────────────────────────────────────────── */

// addMorePages names the pages the "…" menu leads to: fn answers [name, run]
// for each (app.js, on a phone).
let morePages = () => [];
export function addMorePages(fn) { morePages = fn; }

function openMoreMenu(anchor) {
  closeMenu();
  const row = (text, kbd, run) => el("button", { type: "button", onclick: () => { closeMenu(); run(); } },
    [el("span", { text }), kbd ? el("span", { class: "kbd", text: kbd }) : null]);
  const menu = el("div", { class: "rail-menu draw-ctx" }, [
    row("Çoklu grafik düzeni", "", () => openLayoutMenu(anchor)),
    row(chartFocused() ? "Odak modundan çık" : "Odak modu", "⇧F", () => setFocus(!chartFocused())),
    row("Grafiği kaydet (ekran görüntüsü)", "", () => $("#btn-screenshot").click()),
    row("Bu bardan işlem kaydet", "J", () => $("#btn-journal").click()),
    el("div", { class: "menu-sep" }),
    ...morePages().map(([name, run]) => row(name, "", run)),
    row("Grafik ayarları", "", () => openChartSettings(anchor)),
    row("Komut çubuğu", "⌘K", () => import("./palette.js").then((m) => m.open())),
  ]);
  document.body.append(menu);
  placeMenu(menu, anchor, 2);
  holdMenu(menu);
}

/* ── hover names on the canvas ──────────────────────────────────────── */

// bindCanvasTips names what the pointer rests on among the things painted on
// the canvas — a drawing, a demo order's label — which have no element of
// their own to carry a title.
function bindCanvasTips(stage) {
  stage.addEventListener("pointermove", (ev) => {
    if (ev.buttons || state.layer?.tool || state.layer?.drag) { tipAt("", 0, 0); return; }
    const r = stage.getBoundingClientRect();
    const x = ev.clientX - r.left, y = ev.clientY - r.top;
    let text = alertTipAt(x, y) || demoTipAt(x, y) || tradeTipAt(x, y);
    if (!text && y <= (state.layer?.h ?? r.height)) {
      const item = state.layer?.hitItem(x, y);
      if (item) text = `${TOOLS[item.tool]?.name || "Çizim"} · sürükle: taşı · sağ tık: seçenekler`;
    }
    tipAt(text, ev.clientX, ev.clientY);
  });
  stage.addEventListener("pointerleave", () => tipAt("", 0, 0));
}

/* ── date ranges (bottom bar) ───────────────────────────────────────── */

// RANGES are TradingView's: a span of time, shown at the timeframe that fits
// it — a day at one minute, a year at one day. The timeframe changes with the
// range, as it does there, and each pairing stays inside what TF_DAYS loads.
const RANGES = [
  { label: "1G", title: "1 gün (1m)", days: 1, iv: "1m" },
  { label: "5G", title: "5 gün (5m)", days: 5, iv: "5m" },
  { label: "1A", title: "1 ay (30m)", days: 30, iv: "30m" },
  { label: "3A", title: "3 ay (1h)", days: 91, iv: "1h" },
  { label: "6A", title: "6 ay (4h)", days: 182, iv: "4h" },
  { label: "YTD", title: "Yılbaşından bugüne (1d)", ytd: true, iv: "1d" },
  { label: "1Y", title: "1 yıl (1d)", days: 365, iv: "1d" },
  { label: "Tümü", title: "Yüklenen bütün geçmiş (1w)", all: true, iv: "1w" },
];

function buildRanges() {
  const host = $("#range-group");
  if (!host) return;
  host.replaceChildren(...RANGES.map((r) => el("button", {
    type: "button", class: "rng", text: r.label, title: r.title, onclick: () => applyRange(r),
  })));
}

const applyRange = guard(async (r) => {
  if (!state.symbol) return;
  // A provider without the paired timeframe gets the nearest longer one.
  const order = Object.keys(TF_SECONDS);
  const iv = state.intervals.includes(r.iv) ? r.iv
    : state.intervals.find((x) => order.indexOf(x) > order.indexOf(r.iv)) || state.interval;
  if (iv !== state.interval) await loadSymbol(state.symbol, iv);
  // The view is placed a frame after the data lands; the range goes on top.
  await new Promise((res) => requestAnimationFrame(() => requestAnimationFrame(res)));
  const bars = state.candles;
  if (!bars.length) return;
  const now = bars[bars.length - 1].time + (TF_SECONDS[state.interval] || 60);
  let from = now - (r.days || 0) * 86400;
  if (r.ytd) from = Date.UTC(new Date().getUTCFullYear(), 0, 1) / 1000;
  if (r.all) from = bars[0].time;
  state.chart.timeScale().setVisibleRange({ from: Math.max(from, bars[0].time), to: now });
});

// The clock in the bottom bar reads the chart's own zone, so a bar's time
// and the time now are read off the same dial.
function startChartClock() {
  const node = $("#chart-clock");
  if (!node) return;
  const tick = () => {
    if (document.hidden || !chartShown()) return;
    node.textContent = zoneClock();
  };
  tick();
  setInterval(tick, 1000);
}

/* ── indicators ─────────────────────────────────────────────────────── */

function recomputeIndicators() {
  state.ind?.recompute();
}

// updateIndicatorsLast is the live-tick path: see IndicatorSet.updateLast.
function updateIndicatorsLast() {
  state.ind?.updateLast();
}

function updateVolumeMA() {
  const bars = visibleCandles();
  if (!bars.length) return;
  const t = bars[bars.length - 1].time;
  const vols = bars.map((b) => b.volume || 0);
  for (const m of state.volMA || []) {
    const avg = sma(vols, m.period);
    const v = avg[avg.length - 1];
    if (isFinite(v)) m.series.update({ time: t, value: v });
  }
}

// heikinNext derives the newest Heikin Ashi bar so a live tick does not rebuild
// the whole transformed series.
//
// The anchor is the last *closed* bar, never the forming one. Each HA open is
// the average of the previous HA bar's open and close, so anchoring to the bar
// being drawn would feed its own output back in and drift a little further on
// every tick of the same candle.
function heikinNext(b) {
  const prev = state.haPrev;
  const close = (b.open + b.high + b.low + b.close) / 4;
  const open = prev ? (prev.open + prev.close) / 2 : (b.open + b.close) / 2;
  return {
    time: b.time, open, close,
    high: Math.max(b.high, open, close),
    low: Math.min(b.low, open, close),
  };
}

/* ── killzones ──────────────────────────────────────────────────────── */

// paintExtremes marks the highest and lowest price in view. Reading the range
// off the axis means eyeballing it; naming the two numbers makes the swing you
// are actually looking at explicit.
/* ── range extremes ─────────────────────────────────────────────────── */

// Summarised once per data change so the visible extremes cost a few hundred
// steps per frame instead of one per bar in view. See web/extremes.js.
const extremes = new Extremes();
const rebuildBlocks = () => extremes.rebuild(state.candles);
const syncBlocks = () => extremes.sync(state.candles);

function paintExtremes(ctx, env) {
  const bars = state.candles;
  if (!bars.length) return;
  const ts = state.chart.timeScale();
  const range = ts.getVisibleLogicalRange();
  if (!range) return;
  // Replay hides the future, so the search stops at the cursor rather than at
  // the end of what was downloaded. Reading the array directly — instead of
  // asking for the visible slice — keeps this off the allocation path: the
  // slice would be copied afresh on every frame of every pan.
  const last = (state.replay === null ? bars.length : state.replay) - 1;
  const lo = Math.max(0, Math.ceil(range.from));
  const hi = Math.min(last, Math.floor(range.to));
  if (hi <= lo) return;

  const found = extremes.range(lo, hi);
  if (!found) return;
  const { topIdx, bottomIdx } = found;

  const mark = (idx, price, above) => {
    const x = ts.logicalToCoordinate(idx);
    const y = state.main.priceToCoordinate(price);
    if (x === null || y === null) return;
    const text = chartPrice(price);
    ctx.font = `11px ${CHART_FONT}`;
    ctx.textBaseline = "middle";
    const w = ctx.measureText(text).width;
    let ty = above ? y - 14 : y + 14;
    ctx.strokeStyle = env.chipBg;
    ctx.fillStyle = css("--text-muted");
    ctx.beginPath();
    ctx.moveTo(x, above ? y - 4 : y + 4);
    ctx.lineTo(x, above ? y - 9 : y + 9);
    ctx.strokeStyle = css("--text-muted");
    ctx.lineWidth = 1;
    ctx.stroke();
    let bx = Math.max(2, Math.min(x - w / 2 - 3, env.w - w - 8));
    // Under the legend the label moves beside the wick instead of behind the
    // instrument line, where neither could be read.
    if (legendBottom() > ty - 8 && bx < legendRight()) { bx = x + 6; ty = y; }
    if (legendBottom() > ty - 8 && bx < legendRight()) return; // still under it: the axis says it
    tagBox(ctx, bx, ty - 8, w + 6, 16, { fill: env.chipBg });
    ctx.fillStyle = css("--text-2");
    ctx.fillText(text, bx + 3, ty);
  };
  mark(topIdx, bars[topIdx].high, true);
  mark(bottomIdx, bars[bottomIdx].low, false);
}

// paintSessions draws each ICT session as a box from its first bar to its
// last and from its high to its low — the way TradingView's killzone
// indicator does — rather than a band down the whole pane. A box says where
// the session's range sits, which is the thing a trader reads it for; a band
// only said when it was. Unnamed, as there: the session table's rows carry
// the colours' names.
function paintSessions(ctx, env) {
  if (!state.killzones || !state.candles.length) return;
  const sec = TF_SECONDS[state.interval] || 60;
  // Above half an hour a session is a few bars, and the boxes cover the
  // chart rather than mark it: the killzone indicator stops there too.
  if (sec > 1800) return;
  const ts = state.chart.timeScale();
  const range = ts.getVisibleLogicalRange();
  if (!range) return;
  // The full array with a cursor, not a copy: visibleCandles() slices, and this
  // runs on every frame of every pan.
  const bars = state.candles;
  const last = (state.replay === null ? bars.length : state.replay) - 1;
  if (last < 0) return;
  const paneW = ts.width ? ts.width() : env.w;
  // TradingView fills them at 40% with a firmer edge. Elsewhere the box is a
  // light tint with a faint one. Both lie under the candles (env.under).
  const strong = currentTheme() === "tradingview";
  const fill = strong ? "66" : "18", edge = strong ? "8c" : "38";
  ctx = env.under || ctx;
  // Two bars of the same session belong to one box only if nothing but the
  // bar length separates them; a gap in the data ends the box.
  const same = (a, b, zone) => b && killzoneAt(b.time) === zone && b.time - a.time <= sec;

  // A session cut by the left edge is walked back to its start, so its box
  // keeps the session's real high and low rather than the visible part's.
  let i = Math.max(0, Math.min(last, Math.floor(range.from)));
  const first = killzoneAt(bars[i].time);
  if (first) while (i > 0 && same(bars[i - 1], bars[i], first)) i--;
  const end = Math.min(last, Math.ceil(range.to));

  while (i <= end) {
    const zone = killzoneAt(bars[i].time);
    if (!zone || !sessionShown(zone.name)) { i++; continue; }
    let j = i, hi = bars[i].high, lo = bars[i].low;
    while (j + 1 <= last && same(bars[j], bars[j + 1], zone)) {
      j++;
      if (bars[j].high > hi) hi = bars[j].high;
      if (bars[j].low < lo) lo = bars[j].low;
    }
    // Box edges sit between bars. logicalToX, not logicalToCoordinate: the
    // library answers 0 for a fractional index (see coords.js).
    const x0 = logicalToX(ts, i - 0.5);
    const x1 = logicalToX(ts, j + 0.5);
    const y0 = state.main.priceToCoordinate(hi);
    const y1 = state.main.priceToCoordinate(lo);
    if (x0 !== null && x1 !== null && y0 !== null && y1 !== null && x1 > 0 && x0 < paneW) {
      const left = Math.max(0, x0), right = Math.min(paneW, x1);
      const h = Math.max(1, y1 - y0);
      ctx.fillStyle = zone.color + fill;
      ctx.fillRect(left, y0, right - left, h);
      ctx.strokeStyle = zone.color + edge;
      ctx.lineWidth = 1;
      ctx.strokeRect(Math.round(left) + 0.5, Math.round(y0) + 0.5, Math.round(right - left) - 1, Math.round(h) - 1);
    }
    i = j + 1;
  }
}

// onChartClick keeps the price last clicked on the price pane: a new price
// alert opens there (alerts.js), not at the price now, where it would fire
// at once.
function onChartClick(param) {
  if (!param.point || !state.main || param.point.y > (state.layer?.h ?? Infinity)) return;
  const p = state.main.coordinateToPrice(param.point.y);
  if (p > 0) state.clicked = { symbol: state.symbol, price: p };
}

/* ── crosshair readout ──────────────────────────────────────────────── */

function onCrosshair(param) {
  // reading: the crosshair a still finger put up. The library keeps it after
  // the finger lifts, for the next ones to move, until a tap takes it down.
  // A repaint reports it too, with no event behind it: nothing changes then.
  if (!param.point) state.reading = false;
  else if (param.sourceEvent) state.reading = fingerDown();
  state.layer?.crossAt(param.point && !param.paneIndex ? param.point.y : null);
  const readout = $("#chart-hover");
  const bar = param.time && param.seriesData ? param.seriesData.get(state.main) : null;
  if (param.sourceEvent && state.syncCross && state.cells.length) {
    const price = bar && param.point ? state.main.coordinateToPrice(param.point.y) : null;
    for (const c of state.cells) c.showCrosshair(bar ? param.time : null, c.symbol === state.symbol ? price : null);
  }
  state.hovering = !!bar;
  state.ind?.setHover(bar ? param.time : null);
  renderLegend(bar);
  // A release's badge under the pointer is named here, where TradingView
  // opens its event card: the future past the newest bar has no bar to read.
  const release = param.point ? calendarAt(param.point.x, param.point.y) : "";
  if (!bar) { readout.textContent = release; return; }

  const vol = param.seriesData.get(state.volume);
  readout.innerHTML = "";
  readout.append(
    el("span", { text: `${tzStamp(param.time)} ${tzSuffix()}` }),
    el("span", { text: vol ? `  ·  hacim ${compact(vol.value)}` : "" }),
    el("span", { text: release ? `  ·  ${release}` : "" }),
  );
}

// renderLegend writes the instrument line and the bar's OHLC — the bar under
// the crosshair, or the newest one, so the legend is never empty when looked
// at. The indicators' rows below it are written by the indicator set.
function renderLegend(bar = null) {
  const host = $("#legend-main");
  if (!host || !state.symbol) return;
  const pointed = !!bar;
  if (!bar) bar = state.type === "heikin" ? state.haLast : visibleCandles().at(-1);
  if (!bar) { host.replaceChildren(); return; }
  const o = bar.open ?? bar.value, c = bar.close ?? bar.value;
  const chg = o ? ((c - o) / o) * 100 : 0;
  const cls = c >= o ? "pos" : "neg";
  const any = state.ind && !state.ind.allHidden && (state.ind.list.length > 0 || volumeShown());

  // One line, as TradingView writes it: the instrument, then each figure with
  // its letter muted and its value in the bar's colour.
  const v = (k, val, c = "") => el("span", { class: "lg-v" + c }, [el("i", { text: k }), el("span", { class: cls, text: val })]);
  const move = (c ?? 0) - (o ?? 0);
  host.replaceChildren(
    el("span", { class: "row" + (pointed ? " pointed" : "") }, [
      el("span", { class: "lg-title" }, [
        el("b", { text: ticker(state.symbol) }),
        el("span", { class: "lg-sep", text: "·" }),
        el("span", { text: state.interval }),
        el("span", { class: "lg-sep", text: "·" }),
        el("span", { class: "lg-venue", text: venueName(state.symbol) }),
      ]),
      v("A", fmt(bar.open), " lg-ohl"), v("Y", fmt(bar.high), " lg-ohl"), v("D", fmt(bar.low), " lg-ohl"), v("K", fmt(bar.close ?? bar.value)),
      el("i", { class: "lg-bar", text: "Bu bar" }),
      el("span", { class: cls, text: `${signed(move, fmt)} (${pct(chg)})` }),
      any ? el("button", {
        type: "button", class: "ind-act ind-hide-all", title: "Göstergeleri gizle (⌥H)", "aria-label": "Göstergeleri gizle",
        onclick: () => toggleAllIndicators(),
      }, [svg(ICON.eyeOff)]) : null,
    ]),
  );
}

// toggleAllIndicators puts every indicator away, volume with them, or brings
// them back: the chart on its own in one press.
function toggleAllIndicators() {
  state.ind?.setAllHidden(!state.ind.allHidden);
}

const fmt = (v) => chartPrice(Number(v));

/* ── bar countdown ──────────────────────────────────────────────────── */

// The seconds to the next bar close: traders time entries off it, and no chart
// that calls itself live should make you compute it in your head. It sits
// under the last-price label on the axis, where TradingView puts it, instead
// of in a box of its own over the chart.
const NEW_BAR_WITHIN = 90_000; // a polled market's new bar is here by then
function barLeft() {
  const sec = TF_SECONDS[state.interval];
  if (!sec || !state.candles.length || state.replay !== null) return null;
  const last = state.candles[state.candles.length - 1].time;
  let end = last + sec;
  // The broker's week opens on Sunday's 17:00 New York and shuts on Friday's:
  // five days, not seven. (Every other week opens on a Monday.)
  if (state.interval === "1w" && new Date(last * 1000).getUTCDay() === 0) end -= 2 * 86400;
  // Long past its end with no new bar: the market is shut, and a count stuck
  // at 00:00 would say a bar is about to open.
  if (Date.now() - end * 1000 > NEW_BAR_WITHIN) return null;
  const left = Math.max(0, Math.floor((end * 1000 - Date.now()) / 1000));
  const h = Math.floor(left / 3600), m = Math.floor((left % 3600) / 60), s = left % 60;
  const pad = (n) => String(n).padStart(2, "0");
  return h ? `${pad(h)}:${pad(m)}:${pad(s)}` : `${pad(m)}:${pad(s)}`;
}

// tagLastPrice writes the last price on the axis with the countdown under it,
// one box, for which the other lines' prices make way. On the percentage scale
// the library writes how far it has come, and the box under it holds the price.
function tagLastPrice(env) {
  const bar = state.type === "heikin" ? state.haLast : state.candles[(state.replay === null ? state.candles.length : state.replay) - 1];
  const y = bar ? state.main.priceToCoordinate(bar.close) : null;
  if (y === null) return;
  const under = (state.settings.countdown && barLeft()) || "", pct = state.scaleMode === "pct";
  env.tags.push(priceTag(y, fmt(bar.close), { fill: css("--last-price"), ink: css("--on-last") }, CHART_FONT, { under, weight: HOLDS, below: pct ? 17 : 0 }));
}

// startBarTimer repaints once a second so the count runs between ticks too —
// a quiet market sends no price to redraw on.
// chartShown: the chart page is the one open (not the Journal, Pano, …).
function chartShown() { return !$("#view-chart")?.hidden; }

function startBarTimer() {
  // Only while the chart is on screen: on another page it would be drawing
  // a canvas no one sees, a second at a time — a phone's battery.
  let counted = null;
  setInterval(() => {
    if (document.hidden || !chartShown()) return;
    const left = barLeft();
    if (left || counted) state.layer?.redraw(); // once more when the count goes
    counted = left;
  }, 1000);
}

/* ── the future on the time axis ────────────────────────────────────── */

// The library labels its time axis only under bars, which left the space
// right of the newest one without dates. TradingView carries the axis on into
// the future; these are its labels there, picked the way the library picks
// its own: the weightiest boundaries first, never closer together than the
// library's own labels, drawn on its label line in its font, the weightiest
// in bold.
const TICK_GAP = 80; // the library's spacing for 12px labels

// tickWeight ranks a time against the one before it as the library's time
// axis does: a new year over a new month over a new day, then round hours
// and minutes. It returns the weight and the tick type tzLabel formats. Plain
// arithmetic within a day: it runs for every bar in view on every frame.
function tickWeight(t, prev) {
  const s = barSeconds(t), p = barSeconds(prev);
  if (Math.floor(s / 86400) !== Math.floor(p / 86400)) {
    const a = new Date(s * 1000), b = new Date(p * 1000);
    if (a.getUTCFullYear() !== b.getUTCFullYear()) return [70, 0];
    if (a.getUTCMonth() !== b.getUTCMonth()) return [60, 1];
    return [50, 2];
  }
  const sod = ((s % 86400) + 86400) % 86400;
  const h = Math.floor(sod / 3600), m = Math.floor((sod % 3600) / 60);
  if (m === 0) return [h % 12 === 0 ? 33 : h % 6 === 0 ? 32 : h % 3 === 0 ? 31 : 30, 3];
  return [m % 30 === 0 ? 22 : m % 5 === 0 ? 21 : 20, 3];
}

// The weightiest boundary among the bars in view: the library sets its labels
// of that weight in bold, and the future's are set to match. Kept for the
// view it was read in, as the painter runs on every frame of a pan.
let viewWeight = { key: "", w: 0 };
function heaviestInView(from, to) {
  const key = `${from}:${to}:${state.tz}:${state.interval}`;
  if (viewWeight.key === key) return viewWeight.w;
  let w = 0;
  for (let i = Math.max(1, from); i <= to; i++) w = Math.max(w, tickWeight(state.candles[i].time, state.candles[i - 1].time)[0]);
  viewWeight = { key, w };
  return w;
}

// timeAxisTop is where the library's time axis begins, read off it when the
// chart's measures change: the lines between panes move it by a pixel each.
let axisAt = { key: "", y: 0 };
function timeAxisTop(env, axisH) {
  const key = `${env.w}:${env.h}:${env.plot.h}:${axisH}`;
  if (axisAt.key !== key) {
    const row = $("#chart-host tr:last-child")?.getBoundingClientRect();
    axisAt = { key, y: row?.height ? row.top - $("#chart-stage").getBoundingClientRect().top : env.h - axisH };
  }
  return axisAt.y;
}

function paintFutureTimes(ctx, env) {
  const bars = state.candles;
  const sec = TF_SECONDS[state.interval];
  const last = (state.replay === null ? bars.length : state.replay) - 1;
  if (last < 1 || !sec) return;
  const ts = state.chart.timeScale();
  const paneW = ts.width(), axisH = ts.height();
  const lastX = logicalToX(ts, last);
  const range = ts.getVisibleLogicalRange();
  if (lastX === null || !range || !axisH || lastX > paneW - TICK_GAP) return;
  // A slot for every bar to come, up to the axis. The library's last label
  // is at the newest bar at the latest, and no wider than a clock: a label
  // here starts clear of that.
  ctx.font = `bold 12px ${CHART_FONT}`;
  const clear = lastX + ctx.measureText("00:00").width / 2 + 8;
  const marks = [];
  for (let k = 1, prev = bars[last].time; ; k++) {
    const t = bars[last].time + k * sec;
    const x = logicalToX(ts, last + k);
    if (x === null || x > paneW - 16) break;
    const [w, type] = tickWeight(t, prev);
    prev = t;
    if (x - ctx.measureText(tzLabel(t, type)).width / 2 >= clear) marks.push({ t, x, w, type });
  }
  const picked = [];
  for (const m of marks.sort((a, b) => b.w - a.w || a.x - b.x)) {
    if (picked.every((p) => Math.abs(p.x - m.x) >= TICK_GAP)) picked.push(m);
  }
  if (!picked.length) return;
  const bold = Math.max(heaviestInView(Math.max(0, Math.ceil(range.from)), last), ...picked.map((m) => m.w));
  const y = timeAxisTop(env, axisH) + 15.5; // the library's: border, tick, padding, half the type
  ctx.save();
  ctx.textAlign = "center";
  ctx.textBaseline = "middle";
  ctx.fillStyle = css("--chart-text");
  for (const m of picked) {
    ctx.font = `${m.w >= bold ? "bold " : ""}12px ${CHART_FONT}`;
    ctx.fillText(tzLabel(m.t, m.type), m.x, y);
  }
  ctx.restore();
}

/* ── chart settings ─────────────────────────────────────────────────── */

// The gear sits in the corner the two axes make, where TradingView keeps
// its own, sized to the corner as the axes' widths change.
function placeSettingsButton() {
  const b = $("#btn-chart-settings");
  if (!b) return;
  const w = `${Math.round(state.chart.priceScale("right").width())}px`;
  const h = `${Math.round(state.chart.timeScale().height())}px`;
  if (b.style.width !== w) b.style.width = w;
  if (b.style.height !== h) b.style.height = h;
}

function openChartSettings(anchor) {
  closeIndicatorPanel();
  const row = (key, label, title) => el("label", { class: "cs-row", title }, [
    el("input", { type: "checkbox", checked: state.settings[key] ? "" : null, onchange: (ev) => setChartSetting(key, ev.target.checked) }),
    el("span", { text: label }),
  ]);
  const panel = el("div", { class: "popover ind-settings chart-settings" }, [
    el("div", { class: "pop-head" }, [
      el("span", { text: "Grafik ayarları" }),
      el("button", { type: "button", class: "ghost", text: "✕", "aria-label": "Kapat", onclick: () => closeIndicatorPanel() }),
    ]),
    el("div", { class: "cs-list" }, [
      row("grid", "Izgara çizgileri", "Grafiğin arkasındaki yatay ve dikey çizgiler"),
      row("extremes", "En yüksek ve en düşük fiyat", "Ekrandaki en yüksek ve en düşük fiyatın etiketi"),
      row("countdown", "Bar kapanış sayacı", "Son fiyatın altında, barın kapanmasına kalan süre"),
    ]),
    candleColorRows(),
    viewRows(),
  ]);
  openIndicatorPanel(panel, anchor);
}

// viewRows: the theme and the time zone, where a chart's settings are looked
// for. Each is the same switch as the account menu's theme and the status
// bar's time zone, so the two places never disagree.
function viewRows() {
  const theme = el("select", { "aria-label": "Tema", onchange: (ev) => setTheme(ev.target.value) },
    THEME_GROUPS.map(([group, label]) => el("optgroup", { label }, THEMES.filter((t) => t.group === group)
      .map((t) => el("option", { value: t.id, text: t.name, selected: currentTheme() === t.id ? "" : null })))));
  const bar = $("#tz-select");
  const tz = el("select", {
    "aria-label": "Saat dilimi",
    onchange: (ev) => { bar.value = ev.target.value; bar.dispatchEvent(new Event("change")); },
  }, [...bar.options].map((o) => el("option", { value: o.value, text: o.text, selected: o.value === bar.value ? "" : null })));
  return el("div", { class: "cs-list cs-view" }, [
    el("div", { class: "cs-sub", text: "Görünüm" }),
    el("label", { class: "cs-row cs-pick" }, [el("span", { text: "Tema" }), theme]),
    el("label", { class: "cs-row cs-pick" }, [el("span", { text: "Saat dilimi" }), tz]),
  ]);
}

// candleColorRows: the candles' two colours, each a swatch that opens the
// system's colour picker, and a way back to the theme's. A picked colour
// dresses body, outline and wick; it stays on this device, like the rows
// above.
function candleColorRows() {
  const swatch = (key, label) => {
    const input = el("input", {
      type: "color", value: hexColour(key === "candleUp" ? seriesColors().rise : seriesColors().fall),
      "aria-label": `${label} mum rengi`,
      oninput: (ev) => setCandleColor(key, ev.target.value),
    });
    return { input, row: el("label", { class: "cs-row cs-colour" }, [input, el("span", { text: label })]) };
  };
  const up = swatch("candleUp", "Yükselen"), down = swatch("candleDown", "Düşen");
  const reset = el("button", {
    type: "button", class: "ghost small cs-reset", text: "Temanın renkleri",
    onclick: () => {
      setCandleColor("candleUp", null);
      setCandleColor("candleDown", null);
      const c = seriesColors();
      up.input.value = hexColour(c.rise);
      down.input.value = hexColour(c.fall);
    },
  });
  return el("div", { class: "cs-list cs-candles" }, [el("div", { class: "cs-sub", text: "Mum renkleri" }), up.row, down.row, reset]);
}

function setCandleColor(key, value) {
  state.settings[key] = value;
  try { localStorage.setItem("chart.settings", JSON.stringify(state.settings)); } catch { /* a preference */ }
  // In place: rebuilding the series would drop what hangs on it.
  const o = candleOptions(seriesColors());
  if (o) state.main?.applyOptions(o);
  for (const c of state.cells) c.refreshTheme();
  state.layer?.redraw();
}

// hexColour is a colour as a colour input takes it, #rrggbb.
function hexColour(v) {
  const s = String(v || "").trim().toLowerCase();
  if (/^#[0-9a-f]{6}$/.test(s)) return s;
  if (/^#[0-9a-f]{3}$/.test(s)) return "#" + [...s.slice(1)].map((ch) => ch + ch).join("");
  const m = s.match(/^rgba?\((\d+)[,\s]+(\d+)[,\s]+(\d+)/);
  return m ? "#" + m.slice(1, 4).map((n) => Number(n).toString(16).padStart(2, "0")).join("") : "#808080";
}

function setChartSetting(key, on) {
  state.settings[key] = on;
  try { localStorage.setItem("chart.settings", JSON.stringify(state.settings)); } catch { /* a preference */ }
  if (key === "grid") state.chart.applyOptions({ grid: { vertLines: { visible: on }, horzLines: { visible: on } } });
  state.layer?.redraw();
}

// legendBox is where the legend sits over the chart, read once per frame so
// labels painted under it can step aside. Its lines end before the session
// table where that stands beside them, and before the price axis always.
let legendBox = { right: 0, bottom: 0 };
function readLegendBox(env) {
  const lg = $("#chart-legend"), st = $("#chart-stage");
  if (!lg || !st) return;
  const table = tableBox(), plotW = env.plot.w, high = table && table.top < env.plot.h / 2;
  const room = `${Math.max(120, Math.round(table && table.top < 20 && table.left > 60 ? Math.min(table.left, plotW) : plotW) - 18)}px`;
  if (lg.style.getPropertyValue("--legend-room") !== room) lg.style.setProperty("--legend-room", room);
  const a = lg.getBoundingClientRect(), b = st.getBoundingClientRect();
  // The SAT/AL box is wider than the legend's own lines on a phone.
  const quick = $("#demo-quick"), q = quick?.offsetWidth ? quick.getBoundingClientRect() : a;
  legendBox = { right: Math.max(a.right, q.right) - b.left, bottom: Math.max(a.bottom, q.bottom) - b.top };
  // What is left clear for the lines' labels: the demo's start under the legend,
  // the alerts' end beside the axis, where the table may stand. A phone's SAT /
  // AL reaches under those as well.
  env.legend = legendBox;
  env.leftClear = [legendBox.bottom + 2, env.plot.h];
  env.rightClear = isPhone() ? env.leftClear : !table || table.left < plotW / 2 ? [0, env.plot.h] : high ? [table.bottom + 2, env.plot.h] : [0, table.top - 2];
}
const legendBottom = () => legendBox.bottom;
const legendRight = () => legendBox.right;

/* ── toolbar wiring ─────────────────────────────────────────────────── */

/* ── the watchlist column ───────────────────────────────────────────── */

// The watchlist is a pane of the side panel (sidebar.js), beside the chart
// rather than over it.
function setWatchOpen(open) {
  if (open) setPane("watch");
  else if (watchIsOpen()) setPane("");
}

const watchIsOpen = () => sidePane() === "watch";

/* ── focus ──────────────────────────────────────────────────────────── */

// Focus gives the chart the window: the app's bar, ChartGo's strip and the
// bottom bar step aside, and the browser goes full screen when it allows —
// on a laptop the frames around the chart were taking as much room as the
// chart. It is a moment, not a setting: leaving the chart, a reload or
// Escape ends it, and the browser leaving full screen ends it too.
let focusFullscreen = false;

export const chartFocused = () => document.body.classList.contains("chart-focus");

export function setFocus(on) {
  document.body.classList.toggle("chart-focus", on);
  const btn = $("#btn-focus");
  btn?.classList.toggle("on", on);
  btn?.setAttribute("aria-pressed", String(on));
  const root = document.documentElement;
  try {
    if (on && !document.fullscreenElement && root.requestFullscreen) {
      root.requestFullscreen().then(() => { focusFullscreen = true; }, () => {});
    } else if (!on && document.fullscreenElement && focusFullscreen) {
      focusFullscreen = false;
      document.exitFullscreen().catch(() => {});
    }
  } catch { /* a browser without the API keeps the window as it is */ }
  // The chart's observer is asynchronous; the drawings follow the new size.
  requestAnimationFrame(() => window.dispatchEvent(new Event("resize")));
}

document.addEventListener("fullscreenchange", () => {
  if (document.fullscreenElement || !focusFullscreen) return;
  focusFullscreen = false;
  if (chartFocused()) setFocus(false);
});

const SCALE_KEY = "scale-mode";

export function setScaleMode(mode) {
  if (!["normal", "log", "pct"].includes(mode)) mode = "normal";
  state.scaleMode = mode;
  state.log = mode === "log";
  state.chart.priceScale("right").applyOptions({
    mode: mode === "log" ? LWC.PriceScaleMode.Logarithmic
      : mode === "pct" ? LWC.PriceScaleMode.Percentage : LWC.PriceScaleMode.Normal,
  });
  state.main?.applyOptions({ lastValueVisible: mode === "pct" });
  for (const c of state.cells || []) c.setScaleMode(mode); // one choice for every chart on screen
  $("#btn-log")?.classList.toggle("on", mode === "log");
  $("#btn-pct")?.classList.toggle("on", mode === "pct");
  try { localStorage.setItem(SCALE_KEY, mode); } catch { /* a preference */ }
  state.layer?.redraw();
}

function bindToolbar() {

  $("#chart-type").addEventListener("change", (ev) => {
    state.type = ev.target.value;
    buildMainSeries();
    applySeriesData();
    recomputeIndicators();
    // Heikin Ashi and a line series cover different ranges than candles do.
    state.chart.priceScale("right").applyOptions({ autoScale: true });
    syncAutoButton();
    localStorage.setItem("chart-type", state.type);
  });
  const savedType = localStorage.getItem("chart-type");
  if (savedType) {
    state.type = savedType;
    $("#chart-type").value = savedType;
    buildMainSeries();
  }

  $("#btn-indicators").addEventListener("click", (ev) => state.ind.openSearch(ev.currentTarget));
  $("#btn-layout").addEventListener("click", (ev) => openLayoutMenu(ev.currentTarget));

  $("#btn-killzone").addEventListener("click", () => { setKillzones(!state.killzones); syncLayersButton(); });
  $("#btn-killzone").classList.toggle("on", state.killzones);
  $("#btn-layers").addEventListener("click", (ev) => openLayersMenu(ev.currentTarget));
  $("#btn-more").addEventListener("click", (ev) => openMoreMenu(ev.currentTarget));
  syncLayersButton();
  $("#btn-chart-settings").addEventListener("click", (ev) => openChartSettings(ev.currentTarget));

  $("#btn-magnet").addEventListener("click", (ev) => {
    state.layer.magnet = !state.layer.magnet;
    ev.currentTarget.classList.toggle("on", state.layer.magnet);
  });

  $("#btn-hide-draw").addEventListener("click", (ev) => {
    state.layer.hidden = !state.layer.hidden;
    ev.currentTarget.classList.toggle("on", state.layer.hidden);
    ev.currentTarget.replaceChildren(svg(state.layer.hidden ? RAIL_ICON.eyeOff : RAIL_ICON.eye));
    state.layer.redraw();
    mirrorCells();
  });

  $("#btn-lock-draw").addEventListener("click", (ev) => {
    state.layer.locked = !state.layer.locked;
    ev.currentTarget.classList.toggle("on", state.layer.locked);
    ev.currentTarget.replaceChildren(svg(state.layer.locked ? RAIL_ICON.lock : RAIL_ICON.unlock));
    if (state.layer.locked) state.layer.selected = null;
    state.layer.redraw();
  });

  const tz = $("#tz-select");
  tz.replaceChildren(...TIMEZONES.map((z) => el("option", { value: String(z.min), text: z.label })));
  tz.value = String(state.tz);
  tz.addEventListener("change", (ev) => {
    state.tz = Number(ev.target.value);
    localStorage.setItem("tz", String(state.tz));
    // The formatters read state.tz, so the axis only needs to be told to redraw.
    state.chart.applyOptions(chartOptions());
    state.layer.redraw();
  });

  // The price scale: plain, logarithmic, or percent from the first bar on
  // screen. One at a time, remembered on this device.
  $("#btn-log").addEventListener("click", () => setScaleMode(state.scaleMode === "log" ? "normal" : "log"));
  $("#btn-pct").addEventListener("click", () => setScaleMode(state.scaleMode === "pct" ? "normal" : "pct"));
  setScaleMode(localStorage.getItem(SCALE_KEY) || "normal");

  $("#btn-replay").addEventListener("click", (ev) => toggleReplay(ev.currentTarget));
  $("#btn-screenshot").addEventListener("click", guard(takeSnapshot));
  $("#btn-focus").addEventListener("click", () => setFocus(!chartFocused()));
  $("#btn-clear-draw").addEventListener("click", guard(async () => {
    const n = state.layer.items.length;
    if (!n || state.layer.readOnly()) return;
    if (!(await ask({ title: `${n} çizim silinsin mi?`, text: `${ticker(state.symbol)} üzerindeki bütün çizimler, bütün periyotlarda. ⌘Z hepsini geri getirir.`, ok: "Hepsini sil", danger: true }))) return;
    const gone = await state.layer.clearAll();
    toast(`${gone} çizim silindi · geri al ⌘Z`);
  }));

  bindSymbolSearch();
}

/* ── symbol search ──────────────────────────────────────────────────── */

// openSymbolSearch is the chart's own search, as TradingView's: from the
// instrument's name or from a letter typed on the chart, and a pick opens
// it on the chart without adding it to the watchlist, which the list's +
// does. The name toggles it; a typed letter starts it afresh.
export function openSymbolSearch(anchor, seed = "") {
  const was = closeIndicatorPanel();
  if (was?.kind === "symbol-search" && !seed) return;
  const input = el("input", { type: "search", class: "ind-q", placeholder: "Sembol ara — BTC, EURUSD, altın…", autocomplete: "off", spellcheck: "false", "aria-label": "Sembol ara" });
  input.value = seed;
  const results = el("div", { class: "ind-results" });
  let hits = [], active = 0, timer = null, asked = 0;
  const pick = guard(async (m) => { closeIndicatorPanel(); await loadSymbol(m.symbol); });
  const draw = () => {
    results.replaceChildren(...(hits.length
      ? hits.map((m, i) => el("button", { type: "button", class: "ind-item" + (i === active ? " active" : ""), onclick: () => pick(m) }, [
        el("b", { text: ticker(m.symbol) }),
        el("span", { class: "muted", text: m.label }),
        el("span", { class: "ind-badge", text: venueTag(m.symbol) }),
      ]))
      : [el("div", { class: "muted ind-empty", text: "Eşleşen sembol yok" })]));
  };
  // Answers can cross: only the latest question's is drawn.
  const search = async () => {
    const n = ++asked;
    const found = await api(`/api/symbols?q=${encodeURIComponent(input.value.trim())}&limit=25`).catch(() => []);
    if (n !== asked) return;
    hits = found || [];
    active = 0;
    draw();
  };
  input.addEventListener("input", () => { clearTimeout(timer); timer = setTimeout(search, 120); });
  input.addEventListener("keydown", (ev) => {
    if (ev.key === "ArrowDown" || ev.key === "ArrowUp") {
      ev.preventDefault();
      if (!hits.length) return;
      active = (active + (ev.key === "ArrowDown" ? 1 : hits.length - 1)) % hits.length;
      draw();
      results.children[active]?.scrollIntoView({ block: "nearest" });
    } else if (ev.key === "Enter") {
      ev.preventDefault();
      if (hits[active]) pick(hits[active]);
    }
  });
  const panel = el("div", { class: "popover ind-search sym-search", "data-kind": "symbol-search" }, [
    el("div", { class: "pop-head" }, [input]),
    results,
    el("div", { class: "ind-hint muted", text: "↵ aç · ↑↓ seç · Esc kapat · listeye eklemek için izleme listesinin +'sı" }),
  ]);
  openIndicatorPanel(panel, anchor);
  input.focus();
  search();
}

// The watchlist search: type any part of a name and pick from the results.
// Binance's own pair list backs the crypto side, so a symbol never has to be
// recalled exactly or looked up on the exchange first.
function bindSymbolSearch() {
  const addBtn = $("#watch-add-btn");
  const form = $("#watch-add-form");
  const input = $("#watch-add-input");
  const results = $("#watch-results");
  let hits = [];
  let cursor = -1;
  let timer;

  const close = () => { results.hidden = true; hits = []; cursor = -1; };

  const render = () => {
    if (!hits.length) {
      results.replaceChildren(el("div", { class: "no-hit", text: "eşleşme yok" }));
      results.hidden = false;
      return;
    }
    results.replaceChildren(...hits.map((m, i) =>
      el("div", {
        class: "hit" + (i === cursor ? " on" : ""),
        onmouseenter: () => { cursor = i; render(); },
        onclick: () => choose(m),
      }, [
        el("span", { class: "s", text: ticker(m.symbol) }),
        el("span", { class: "l", text: m.label }),
        el("span", { class: "v", text: venueTag(m.symbol) }),
      ])));
    results.hidden = false;
  };

  const choose = guard(async (m) => {
    close();
    input.value = "";
    form.hidden = true;
    await post("/api/watchlist", { symbol: m.symbol });
    await loadWatchlist();
    await loadSymbol(m.symbol);
    toast(`${ticker(m.symbol)} eklendi`);
  });

  const search = guard(async (q) => {
    hits = await api(`/api/symbols?q=${encodeURIComponent(q)}&limit=25`);
    cursor = hits.length ? 0 : -1;
    render();
  });

  addBtn.addEventListener("click", () => {
    form.hidden = !form.hidden;
    if (form.hidden) return close();
    input.focus();
    search("");
  });

  const editBtn = $("#watch-edit-btn");
  editBtn?.addEventListener("click", () => {
    const editing = toggleWatchEditing();
    editBtn.classList.toggle("on", editing);
    editBtn.textContent = editing ? "Bitti" : "Düzenle";
  });

  input.addEventListener("input", () => {
    clearTimeout(timer);
    timer = setTimeout(() => search(input.value.trim()), 160);
  });

  input.addEventListener("keydown", (ev) => {
    if (ev.key === "ArrowDown" || ev.key === "ArrowUp") {
      ev.preventDefault();
      if (!hits.length) return;
      cursor = (cursor + (ev.key === "ArrowDown" ? 1 : hits.length - 1)) % hits.length;
      render();
      return;
    }
    if (ev.key === "Escape") { close(); form.hidden = true; }
  });

  form.addEventListener("submit", guard(async (ev) => {
    ev.preventDefault();
    // Enter takes the highlighted result, or whatever was typed if the search
    // found nothing — a hand-typed "yahoo:XAUUSD=X" should still work.
    if (cursor >= 0 && hits[cursor]) return choose(hits[cursor]);
    const raw = input.value.trim();
    if (!raw) return;
    await post("/api/watchlist", { symbol: raw });
    input.value = "";
    form.hidden = true;
    close();
    await loadWatchlist();
    toast("Eklendi");
  }));

  document.addEventListener("pointerdown", (ev) => {
    if (!form.contains(ev.target) && ev.target !== addBtn) close();
  });
}

/* ── replay ─────────────────────────────────────────────────────────── */

// Replay hides the future and steps forward one bar at a time. It is the tool
// that makes "kayıtlı chart" review honest: you re-read the setup without
// already knowing how it resolved.
function toggleReplay(btn) {
  if (state.replay !== null) {
    state.replay = null;
    btn.classList.remove("on");
    $("#draw-hint").hidden = true;
    applySeriesData();
    recomputeIndicators();
    keyLevelsReplay(null);
    ictReplay(null);
    return;
  }
  const range = state.chart.timeScale().getVisibleLogicalRange();
  state.replay = Math.max(10, Math.min(state.candles.length, Math.round(range ? range.to : state.candles.length)));
  btn.classList.add("on");
  const hint = $("#draw-hint");
  hint.hidden = false;
  hint.textContent = "Geri oynatma: → ileri, ← geri, Esc çık";
  applySeriesData();
  recomputeIndicators();
  keyLevelsReplay(replayMoment());
  ictReplay(replayMoment());
}

function stepReplay(delta) {
  if (state.replay === null) return;
  state.replay = Math.max(2, Math.min(state.candles.length, state.replay + delta));
  applySeriesData();
  recomputeIndicators();
  keyLevelsReplay(replayMoment());
  ictReplay(replayMoment());
}

// replayMoment is when the bar at the replay cursor closed: everything the
// key levels read must have happened by then.
function replayMoment() {
  const bar = state.candles[state.replay - 1];
  return bar ? bar.time + (TF_SECONDS[state.interval] || 60) : null;
}

/* ── snapshot ───────────────────────────────────────────────────────── */

async function takeSnapshot() {
  if (!state.symbol) return;
  // The chart paints itself; the drawings live on our own canvas. Compose both
  // so a saved picture shows the analysis, not a bare price series.
  const base = state.chart.takeScreenshot();
  const out = document.createElement("canvas");
  out.width = base.width;
  out.height = base.height;
  const ctx = out.getContext("2d");
  const under = $("#under-layer");
  ctx.fillStyle = css("--chart-bg");
  ctx.fillRect(0, 0, out.width, out.height);
  ctx.drawImage(under, 0, 0, out.width, under.height * (out.width / under.width));
  ctx.drawImage(base, 0, 0);
  // Scaled by width only: the library rounds the picture's height its own way,
  // and stretching the layer to it would move every object off its price.
  const overlay = $("#draw-layer");
  const scale = out.width / overlay.width;
  ctx.drawImage(overlay, 0, 0, out.width, overlay.height * scale);

  // A stamp keeps the picture self-describing once it is out of context.
  ctx.font = `600 13px ${CHART_FONT}`;
  ctx.fillStyle = css("--text");
  ctx.textBaseline = "bottom";
  const stampText = `${ticker(state.symbol)} · ${state.interval} · ${new Date().toISOString().slice(0, 16).replace("T", " ")} UTC`;
  const w = ctx.measureText(stampText).width;
  tagBox(ctx, 8, out.height - 26, w + 12, 20, { fill: css("--surface-2") });
  ctx.fillStyle = css("--text");
  ctx.fillText(stampText, 14, out.height - 10);

  const dataURL = out.toDataURL("image/png");
  const range = state.chart.timeScale().getVisibleRange();

  $("#save-preview").src = dataURL;
  $("#save-name").value = `${ticker(state.symbol)} ${state.interval} ${new Date().toLocaleDateString("tr-TR")}`;
  $("#save-note").value = "";
  $("#save-tags").value = "";
  const dlg = $("#save-dialog");
  dlg.returnValue = "";
  dlg.showModal();

  $("#save-cancel").onclick = () => dlg.close("cancel");
  $("#save-form").onsubmit = guard(async (ev) => {
    ev.preventDefault();
    await post("/api/snapshots", {
      name: $("#save-name").value.trim(),
      symbol: state.symbol,
      interval: state.interval,
      note: $("#save-note").value.trim(),
      tags: $("#save-tags").value.split(",").map((s) => s.trim()).filter(Boolean),
      from: range ? new Date(range.from * 1000).toISOString() : "",
      to: range ? new Date(range.to * 1000).toISOString() : "",
      drawings: JSON.stringify(state.layer.exportItems()),
      image: dataURL,
    });
    dlg.close("saved");
    toast("Chart kaydedildi");
    document.dispatchEvent(new CustomEvent("snapshots-changed"));
  });
}

/* ── keyboard ───────────────────────────────────────────────────────── */

function bindKeys() {
  document.addEventListener("keydown", (ev) => {
    if ($("#view-chart").hidden) return;
    const typing = /^(INPUT|TEXTAREA|SELECT)$/.test(ev.target.tagName);
    if (typing) return;

    if (ev.key === "w" || ev.key === "W") {
      ev.preventDefault();
      setWatchOpen(!watchIsOpen());
      return;
    }

    if (ev.key === "Escape") {
      if (state.replay !== null) return toggleReplay($("#btn-replay"));
      // Focus is the largest thing on screen, so it goes last: only once no
      // tool or style panel is left to put away.
      if (chartFocused() && !activeTool && $("#style-pop").hidden) return setFocus(false);
      setActiveTool(null);
      closeMenu();
      $("#style-pop").hidden = true;
      closeIndicatorPanel();
      return;
    }
    if (state.replay !== null && (ev.key === "ArrowRight" || ev.key === "ArrowLeft")) {
      ev.preventDefault();
      stepReplay(ev.key === "ArrowRight" ? 1 : -1);
      return;
    }
    // TradingView's keys for moving through the chart: ←/→ a bar, with Ctrl/⌘
    // a stretch of the screen; Ctrl/⌘ + ↑/↓ zoom; Alt+R (by code: on a Mac
    // keyboard Option+R types "®") resets.
    const ctrl = ev.metaKey || ev.ctrlKey;
    if ((ev.key === "ArrowLeft" || ev.key === "ArrowRight") && !ev.altKey) {
      ev.preventDefault();
      const r = state.chart.timeScale().getVisibleLogicalRange();
      const far = r ? Math.max(10, Math.round((r.to - r.from) / 5)) : 10;
      nudge((ev.key === "ArrowRight" ? 1 : -1) * (ctrl ? far : 1));
      return;
    }
    if (ctrl && (ev.key === "ArrowUp" || ev.key === "ArrowDown")) {
      ev.preventDefault();
      zoomBy(ev.key === "ArrowUp" ? 1.25 : 0.8);
      return;
    }
    if (ev.altKey && !ctrl && ev.code === "KeyR") {
      ev.preventDefault();
      resetChart();
      return;
    }
    // Backspace stays: on a Mac keyboard it *is* the delete key. What makes a
    // stray press harmless is the toast naming the object and the undo that
    // brings it back.
    if (ev.key === "Delete" || ev.key === "Backspace") {
      if (state.layer.selected) {
        ev.preventDefault();
        deleteSelectedDrawing();
      }
      return;
    }
    const mod = ev.metaKey || ev.ctrlKey;
    const k = ev.key.toLowerCase();
    if (mod && ((k === "z" && ev.shiftKey) || k === "y")) {
      ev.preventDefault();
      state.layer.redo();
      return;
    }
    if (mod && k === "z") {
      ev.preventDefault();
      state.layer.undo();
      return;
    }
    // Copy only takes over when a drawing is selected and no text is: with
    // text highlighted on the page, ⌘C must still copy the text.
    if (mod && k === "c" && state.layer.selected && !window.getSelection()?.toString()) {
      if (copyDrawing()) ev.preventDefault();
      return;
    }
    if (mod && k === "v" && drawClipboard) {
      ev.preventDefault();
      guard(() => state.layer.paste(drawClipboard))();
      return;
    }
    if (mod && k === "d" && state.layer.selected) {
      ev.preventDefault(); // the browser's own ⌘D bookmarks the page
      guard(() => state.layer.cloneSelected())();
      return;
    }
    // ⌥A: an alert at the price under the pointer. By code, not key: on a Mac
    // keyboard Option+A types "å".
    if (ev.altKey && !mod && ev.code === "KeyA") {
      ev.preventDefault();
      const stage = $("#chart-stage").getBoundingClientRect();
      const p = lastPointer || { x: stage.left + stage.width / 2, y: stage.top + stage.height / 2 };
      // Below the price pane the pointer is over an oscillator, whose scale is
      // not a price.
      const at = p.y - stage.top <= state.layer.h ? state.main.coordinateToPrice(p.y - stage.top) : null;
      openAlertDialog({ symbol: state.symbol, at: at > 0 ? at : undefined, anchor: pointAnchor(p.x, p.y) });
      return;
    }
    // ⌥H: every indicator off the chart and back. By code, as ⌥A.
    if (ev.altKey && !mod && ev.code === "KeyH") {
      ev.preventDefault();
      toggleAllIndicators();
      return;
    }
    if (ev.altKey || mod) return;

    // ⇧F: focus, TradingView's full-screen key. Ahead of the tools: F alone
    // is the Fibonacci retracement, and Shift+F would otherwise pick it.
    if (ev.shiftKey && ev.code === "KeyF") {
      ev.preventDefault();
      setFocus(!chartFocused());
      return;
    }

    // Single-letter shortcuts for the tools that get reached for constantly.
    const key = ev.key.toUpperCase();
    const hit = Object.entries(TOOLS).find(([, d]) => d.shortcut === key);
    if (hit) {
      ev.preventDefault();
      setActiveTool(hit[0]);
      return;
    }
    // Any other letter or digit starts a symbol search with it, as on
    // TradingView; W, J and the tools' letters above keep their keys.
    if (/^[a-z0-9]$/i.test(ev.key) && key !== "J" && !document.querySelector("dialog[open]")) {
      ev.preventDefault();
      openSymbolSearch($("#chart-symbol"), ev.key.toUpperCase());
    }
  });
}

/* ── theme refresh ──────────────────────────────────────────────────── */

export function refreshChartTheme() {
  if (!state.chart) return;
  state.chart.applyOptions(chartOptions());
  state.volMA?.forEach((m, i) => m.series.applyOptions({ color: css(VOL_MA[i]) }));
  buildMainSeries();
  applySeriesData();
  state.ind?.remount();
  state.layer.redraw();
  for (const c of state.cells) c.refreshTheme();
}

export function restoreIndicators() {
  state.ind?.restore();
}

export function chartState() { return state; }

// setChartSpace points this chart at a different set of drawings.
//
// ChartGo is the same chart as the live one — the same engine, timeframes,
// tools and indicators — reading a different drawing space. Building a second
// chart to get the same features would have meant maintaining two of
// everything, and the second would have started falling behind immediately.
export const setChartSpace = guard(async (space) => {
  if (!state.layer) { if (!space) return; await openChart(); if (!state.layer) return; }
  if (state.layer.space === space) return;
  state.layer.space = space;
  state.layer.selected = null;
  state.layer.cancel();
  await state.layer.load();
});

// liveQuote is the ticket's source for bid and ask: a ticket that shows one
// price hides the spread, which is a real cost of entering.
export function liveQuote(symbol) { return quotes.get(symbol || state.symbol) || null; }

// openSaved reopens a saved chart on live data: same symbol, timeframe and
// window, with the objects that were on it when it was saved — not today's,
// which may have moved or gone since. The live objects come back from the
// banner, or by themselves on the next symbol.
export const openSaved = guard(async (snap) => {
  const full = snap.id ? await api(`/api/snapshots/${snap.id}`) : snap;
  // loadSymbol takes the next sequence number before its first await; any
  // other number afterwards means a later click has the chart now.
  const seq = loadSeq + 1;
  await loadSymbol(full.symbol, full.interval);
  if (loadSeq !== seq) return;
  // An unsaved window comes back as the zero time, far before 1970.
  const from = Math.floor(new Date(full.from || 0).getTime() / 1000);
  const to = Math.floor(new Date(full.to || 0).getTime() / 1000);
  if (from > 0 && to > from) {
    const reached = await ensureHistoryTo(from);
    if (loadSeq !== seq) return;
    state.chart.timeScale().setVisibleRange({ from, to });
    if (!reached) toast(`${state.interval} verisi kaydın başına kadar uzanmıyor — en eski veri gösteriliyor`);
  }
  state.layer.showSnapshot(snapshotItems(full.drawings), { name: full.name, at: full.created || "" });
});

// snapshotItems reads a saved chart's objects. They were posted as a JSON
// string, which the server keeps verbatim, so they come back as one.
function snapshotItems(raw) {
  try {
    let v = raw;
    for (let i = 0; i < 2 && typeof v === "string"; i++) v = JSON.parse(v);
    return Array.isArray(v) ? v : [];
  } catch {
    return [];
  }
}

export const leaveSnapshot = guard(async () => {
  await state.layer.load();
  toast("Canlı çizimler geri geldi");
});

// renderSnapshotBanner says, while a saved chart's objects are on screen, that
// they are a record and not the live set — otherwise an edit refused, or a
// level missing that was drawn yesterday, would look like a fault.
function renderSnapshotBanner() {
  const host = $("#snap-banner");
  if (!host) return;
  const snap = state.layer?.snapshot;
  host.hidden = !snap;
  if (!snap) { host.replaceChildren(); return; }
  const when = snap.at ? new Date(snap.at) : null;
  const date = when && !isNaN(when) ? when.toLocaleDateString("tr-TR", { day: "numeric", month: "short", year: "numeric" }) : "";
  refill(host,
    el("span", { class: "snap-dot" }),
    el("span", { text: "Kayıtlı görünüm" }),
    snap.name ? el("b", { text: snap.name }) : null,
    date ? el("span", { class: "muted", text: date }) : null,
    el("button", { type: "button", class: "snap-leave", text: "Canlı çizimlere dön", onclick: leaveSnapshot }),
  );
}
