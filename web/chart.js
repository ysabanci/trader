// The live chart page: watchlist, chart engine, indicators, drawing rail,
// session shading, replay and snapshots.

import {
  $, $$, el, svg, api, post, del, css, toast, guard, onLive, quotes,
  digitsFor, compact, ticker, onBinance, venueTag, venueName, signClass, hhmm, placeMenu, ICON, ask
} from "./core.js";

// The chart page writes prices the way the chart's axis does (80,712.04), so
// the watchlist, the header and the axis never show one number two ways.
const price = (v, symbol = state.symbol) => (Number.isFinite(v) ? chartPrice(v, digitsOf(symbol, v)) : "—");
const pct = (v) => (Number.isFinite(v) ? `${v >= 0 ? "+" : ""}${v.toFixed(2)}%` : "—");
import { TOOLS, TOOL_GROUPS, PALETTE, DEFAULT_STYLE } from "./tools.js";
import { DrawingLayer } from "./drawings.js";
import { Extremes } from "./extremes.js";
import { killzoneAt } from "./sessions.js";
import { logicalToX } from "./coords.js";
import { attachAlerts, paintAlerts, openAlertDialog, canAlert, alertsSymbolChanged } from "./alerts.js";
import { attachDemo, paintDemo, demoSymbolChanged, demoMenuItems, demoTipAt } from "./demo.js";
import { setPane, sidePane, PHONE } from "./sidebar.js";
import { setTickerSymbols } from "./ticker.js";
import { IndicatorSet, closePanel as closeIndicatorPanel, openPanel as openIndicatorPanel } from "./indicators.js";
import { sma } from "./indmath.js";
import { MiniChart, LINKS } from "./minichart.js";
import { paintCalendar, calendarAt, calendarFlags, setCalendarFlags } from "./calendar.js";
import {
  initKeyLevels, keyLevelsExtras, keyLevelsChanged, paintKeyLevels,
  keyLevelsBar, keyLevelsQuote, keyLevelsReplay, sessionShown,
  keyLevelsLayer, setKeyLevelsLayer,
} from "./keylevels.js";
import { tipAt } from "./tips.js";
import { initICT, paintICT, paintICTLabels, ictBarClosed, ictReplay } from "./ict.js";
import { clearLabels } from "./labels.js";

const LWC = window.LightweightCharts;

const TF_SECONDS = { "1s": 1, "1m": 60, "5m": 300, "15m": 900, "30m": 1800, "1h": 3600, "4h": 14400, "1d": 86400, "1w": 604800 };
// How much history to pull per timeframe: enough to scroll back through without
// asking for years of minute bars. "1s" is Binance-only (see refreshIntervals)
// and the backend's `days` query param is a positive integer, so 1 day is the
// smallest window — already ~86k bars, plenty to scroll.
const TF_DAYS = { "1s": 1, "1m": 7, "5m": 30, "15m": 60, "30m": 90, "1h": 240, "4h": 500, "1d": 1500, "1w": 3000 };

// TF_HOURS overrides the day count where a whole day is too much to be useful.
// A day of one-second bars is 86 400 of them and a nine-megabyte download, and
// nobody reads a day at that resolution — they zoom into minutes. Six hours is
// already more than the eye can use and costs a quarter of the payload.
const TF_HOURS = { "1s": 6 };

const state = {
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
  return { grid: s.grid === true, extremes: s.extremes === true, countdown: s.countdown !== false };
}

/* ── theme-aware chart options ──────────────────────────────────────── */

// The chart speaks the page's typography and TradingView's number style: a
// proportional face with tabular figures, and prices grouped the way every
// platform prints them (80,712.04). It is the page's own face, Inter, so the
// axis and the frame around it read as one.
export const CHART_FONT = '"Inter", -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif';

const priceFormats = new Map(); // digits -> Intl.NumberFormat
export function chartPrice(v, digits = state.digits) {
  if (!Number.isFinite(v)) return "—";
  let f = priceFormats.get(digits);
  if (!f) {
    f = new Intl.NumberFormat("en-US", { minimumFractionDigits: digits, maximumFractionDigits: digits });
    priceFormats.set(digits, f);
  }
  return f.format(v);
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

const digitsOf = (symbol, v) => symbolDigits.get(symbol) ?? guessDigits(symbol, v);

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

function chartOptions() {
  return {
    layout: {
      background: { type: "solid", color: css("--chart-bg") },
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

function tzSuffix() {
  const t = TIMEZONES.find((z) => z.min === state.tz);
  return t ? t.label.split(" ")[0] : "UTC";
}

function seriesColors() {
  const last = css("--last-price");
  return {
    up: css("--up"),
    down: css("--down"),
    accent: css("--accent"),
    // The candles' own (style.css): on a white chart softer bodies with black
    // outlines and wicks, as on the trader's TradingView.
    candleUp: css("--candle-up"),
    candleDown: css("--candle-down"),
    edgeUp: css("--candle-edge-up"),
    edgeDown: css("--candle-edge-down"),
    // The last price's line, label and countdown; null is the bar's colour.
    last: last && last !== "none" ? last : null,
  };
}

/* ── chart construction ─────────────────────────────────────────────── */

export function initChart() {
  $("#chart-fav")?.addEventListener("click", toggleFav);
  $("#chart-recent")?.addEventListener("click", (ev) => {
    const btn = ev.currentTarget;
    if (openMenu?.classList.contains("recent-menu")) { closeMenu(); return; }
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
      color: css(i === 0 ? "--series-2" : "--series-1"),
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
    stage: $("#chart-stage"),
    chart: state.chart,
    series: state.main,
    onCountChange: (n) => { $("#draw-count").textContent = n ? `${n} çizim` : ""; },
    onToolDone: () => setActiveTool(null),
    onChange: () => { renderDrawList(); renderSnapshotBanner(); mirrorCells(); },
  });
  bindDrawingMenu($("#chart-stage"));
  bindCanvasTips($("#chart-stage"));
  // After the drawing layer: its capture listener decides first whether a
  // press is an object's.
  bindNavigation($("#chart-stage"));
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
  attachAlerts({
    symbol: () => state.symbol,
    layer: () => state.layer,
    series: () => state.main,
    redraw: () => state.layer?.redraw(),
    lastPrice: () => quotes.get(state.symbol)?.price ?? state.candles[state.candles.length - 1]?.close,
    axisWidth: () => state.chart.priceScale("right").width(),
  });
  attachDemo({
    symbol: () => state.symbol,
    series: () => state.main,
    stage: () => $("#chart-stage"),
    redraw: () => state.layer?.redraw(),
    axisWidth: () => state.chart.priceScale("right").width(),
    price: (v, s) => price(v, s || state.symbol),
    round: (v) => Number(v.toFixed(state.digits)),
    title: (s) => ticker(s),
    open: (s) => loadSymbol(s, state.interval),
    font: CHART_FONT,
  });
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
    readLegendBox();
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
    paintAlerts(ctx, env);
    paintDemo(ctx, env);
    if (state.settings.countdown) paintCountdown(ctx);
    paintFutureTimes(ctx, env);
    placeSettingsButton();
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
  // TradingView's last price line is dotted.
  const common = { priceLineWidth: 1, priceLineStyle: 1, ...(c.last ? { priceLineColor: c.last } : {}) };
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
      state.main = state.chart.addSeries(LWC.BarSeries, { ...common, upColor: c.candleUp, downColor: c.candleDown, thinBars: false });
      break;
    case "hollow":
      // A hollow candle is its outline, so the outline keeps the body's colour.
      state.main = state.chart.addSeries(LWC.CandlestickSeries, {
        ...common, upColor: "transparent", downColor: c.candleDown,
        borderUpColor: c.candleUp, borderDownColor: c.candleDown, wickUpColor: c.candleUp, wickDownColor: c.candleDown,
      });
      break;
    default:
      state.main = state.chart.addSeries(LWC.CandlestickSeries, {
        ...common, upColor: c.candleUp, downColor: c.candleDown,
        borderVisible: true, borderUpColor: c.edgeUp, borderDownColor: c.edgeDown,
        wickUpColor: c.edgeUp, wickDownColor: c.edgeDown,
      });
  }
  if (state.layer) state.layer.series = state.main;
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
    const wide = r && gap > Math.max(DEFAULT_RIGHT_OFFSET * 2, (r.to - r.from) / 3);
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
  const from = ts.scrollPosition(), to = DEFAULT_RIGHT_OFFSET;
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

  await state.layer.setContext(state.symbol, state.interval);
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

  $("#chart-symbol").textContent = ticker(state.symbol);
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
  if (n > VISIBLE_BARS) ts.setVisibleLogicalRange({ from: n - VISIBLE_BARS, to: n - 1 + DEFAULT_RIGHT_OFFSET });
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
function indexAtOrBefore(time) {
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

function toBar(c) {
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

/* ── trade marks ───────────────────────────────────────────────────── */

// The account's trades on this symbol — the journal's, the demo account's
// closed ones among them — as arrows on the chart: a buy ↑ under the price it
// filled at, a sell ↓ over it, and the exit the other way. Each sits on the
// bar its time falls in; one outside the loaded bars, or after the replay
// cursor, is not drawn.
const TRADES_KEY = "trade-marks";
const tradesOn = () => localStorage.getItem(TRADES_KEY) !== "0";
let trades = { symbol: "", list: [] };
let tradeMarks = null; // { series, api }: the markers belong to one series

const shownTrades = () => (trades.symbol === state.symbol ? trades.list : []);

function setTradeMarks(on) {
  try { localStorage.setItem(TRADES_KEY, on ? "1" : "0"); } catch { /* a preference */ }
  paintTradeMarks();
}

async function loadTradeMarks(symbol) {
  if (!symbol) return;
  let list = [];
  try {
    list = await api(`/api/journal/markers?symbol=${encodeURIComponent(symbol)}`);
  } catch { /* no arrows beats a broken chart */ }
  if (symbol !== state.symbol) return;
  trades = { symbol, list };
  paintTradeMarks();
}

let tradeReload = null;
const reloadTradeMarks = () => {
  clearTimeout(tradeReload);
  tradeReload = setTimeout(() => loadTradeMarks(state.symbol), 1500);
};

// barAt is the time of the bar t falls in: the last one that opened at or
// before it, if t is not past that bar's end.
function barAt(bars, t, tf) {
  let lo = 0, hi = bars.length - 1, at = -1;
  while (lo <= hi) {
    const mid = (lo + hi) >> 1;
    if (bars[mid].time <= t) { at = mid; lo = mid + 1; } else hi = mid - 1;
  }
  if (at < 0) return null;
  const end = at + 1 < bars.length ? bars[at + 1].time : bars[at].time + tf;
  return t < end ? bars[at].time : null;
}

export function tradeMarksShown() {
  return tradeMarks?.api.markers?.() || [];
}

function paintTradeMarks() {
  if (!state.main || !LWC.createSeriesMarkers) return;
  if (!tradeMarks || tradeMarks.series !== state.main) {
    try { tradeMarks?.api.detach(); } catch { /* its series is already gone */ }
    tradeMarks = { series: state.main, api: LWC.createSeriesMarkers(state.main, []) };
  }
  const bars = visibleCandles();
  const tf = TF_SECONDS[state.interval] || 60;
  const c = seriesColors();
  const out = [];
  const mark = (iso, px, buy, id) => {
    const at = barAt(bars, Math.floor(new Date(iso).getTime() / 1000), tf);
    if (at === null || !(px > 0)) return;
    out.push({ time: at, id, position: buy ? "atPriceBottom" : "atPriceTop", price: px,
      shape: buy ? "arrowUp" : "arrowDown", color: buy ? c.up : c.down, size: 1 });
  };
  if (tradesOn()) {
    for (const tr of shownTrades()) {
      const long = tr.side !== "short";
      mark(tr.entryTime, tr.entryPrice, long, `in-${tr.id}`);
      if (tr.exitTime) mark(tr.exitTime, tr.exitPrice, !long, `out-${tr.id}`);
    }
  }
  out.sort((a, b) => a.time - b.time);
  tradeMarks.api.setMarkers(out);
  syncLayersButton();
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
    el("span", { class: "chg-abs", text: `${q.change >= 0 ? "+" : ""}${chartPrice(q.change, d)} ` }),
    `(${q.changePct >= 0 ? "+" : ""}${Number(q.changePct || 0).toFixed(2)}%)`,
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

/* ── watchlist ──────────────────────────────────────────────────────── */

// startOn names the instrument the chart opens on when the page was reached
// by its address (/grafik/BTCUSDT/15m), in or out of the watchlist.
let startAt = null;
export function startOn(symbol, interval) { startAt = { symbol, interval }; }

// openFirst opens the chart's first instrument at start alongside the
// watchlist, not after it: waiting for the list put a round trip before the
// candles were even asked for, a fifth of a second on a phone. The address's
// instrument needs nothing from the list. The last session's is opened on
// trust, and the list, once in, still has the last word: one no longer on it
// gives way to the list's first, as it always did. A first start, with
// neither, waits for the list.
let trusted = null; // the last session's instrument, opened before the list confirmed it
export function openFirst() {
  if (state.symbol) return;
  if (startAt) {
    if (startAt.interval) state.interval = startAt.interval;
    const at = startAt;
    startAt = null;
    loadSymbol(at.symbol);
    return;
  }
  const saved = localStorage.getItem("last-symbol");
  if (!saved) return;
  const iv = localStorage.getItem("last-interval");
  if (iv) state.interval = iv;
  trusted = saved;
  loadSymbol(saved);
}

export const loadWatchlist = guard(async () => {
  state.watch = await api("/api/watchlist");
  renderWatchlist();
  if (trusted) {
    const was = trusted;
    trusted = null;
    // Only while the chart is still on it: something opened since is the
    // user's own choice.
    if (state.symbol === was && state.watch.length && !state.watch.some((w) => w.symbol === was)) {
      await loadSymbol(state.watch[0].symbol);
    }
    return;
  }
  if (!state.symbol && startAt) {
    if (startAt.interval) state.interval = startAt.interval;
    const at = startAt;
    startAt = null;
    await loadSymbol(at.symbol);
    return;
  }
  if (!state.symbol) {
    const saved = localStorage.getItem("last-symbol");
    const iv = localStorage.getItem("last-interval");
    if (iv) state.interval = iv;
    const first = state.watch.find((w) => w.symbol === saved) || state.watch[0];
    if (first) await loadSymbol(first.symbol);
  }
});

// The kinds the watchlist groups its symbols under, in the order the groups
// appear, read off the symbol itself. A flat list is fine at eight symbols and
// unreadable at fifty. PAXG is gold on Binance (shown as XAUUSD), so it sits
// with the commodities; a Yahoo symbol none of the patterns claims is a share.
const KINDS = [
  { key: "crypto", label: "Kripto", test: (s) => s.startsWith("binance:") && s !== "binance:PAXGUSDT" },
  { key: "fx", label: "FX", test: (s) => s.includes("=X") },
  { key: "commodity", label: "Emtia", test: (s) => s.includes("=F") || s === "binance:PAXGUSDT" || s.startsWith("binancef:") },
  { key: "index", label: "Endeks", test: (s) => s.includes(":^") || s.includes("-Y.") || s.startsWith("hl:") },
  { key: "stock", label: "Hisse", test: (s) => s.startsWith("yahoo:") },
];
const OTHER_KIND = { key: "other", label: "Diğer" };
const kindOf = (symbol) => KINDS.find((k) => k.test(symbol)) || OTHER_KIND;

// Which groups are folded, kept across visits: folding is how a group the
// trader is not following gets out of the way.
const FOLD_KEY = "watch-folded";
const folded = new Set((() => { try { return JSON.parse(localStorage.getItem(FOLD_KEY) || "[]"); } catch { return []; } })());
const saveFolded = () => { try { localStorage.setItem(FOLD_KEY, JSON.stringify([...folded])); } catch { /* private window */ } };

// Which group each listed symbol is drawn under, so a tick can repaint that
// group's average without redrawing the list.
const watchGroupOf = new Map();

// Which rows have their detail panel open. Kept for the session only: it is a
// glance, not a setting worth restoring.
const expanded = new Set();
let editingWatch = false;

// groupAverage is the mean change of the group's symbols that have a price.
function groupAverage(symbols) {
  const xs = symbols.map((s) => quotes.get(s)?.changePct).filter((v) => Number.isFinite(v));
  return xs.length ? xs.reduce((a, v) => a + v, 0) / xs.length : null;
}

function paintGroupAverage(node, symbols) {
  const avg = groupAverage(symbols);
  node.textContent = avg === null ? "" : pct(avg);
  node.className = "wg-avg dir " + (avg === null ? "" : signClass(avg));
  node.title = avg === null ? "" : `Gruptaki ${symbols.length} sembolün ortalama değişimi`;
}

function renderWatchlist() {
  const host = $("#watch-list");
  if (!host) return;
  // Editing lists every symbol and shows no prices, so the price header would
  // be naming columns that are not on screen.
  const cols = $("#watch-cols");
  if (cols) cols.hidden = editingWatch;
  host.replaceChildren();
  watchGroupOf.clear();
  setTickerSymbols(state.watch, price);
  paintFav();
  if (editingWatch) return renderWatchEditor(host);

  // Favourites first, as their own group; the rest under their kind.
  const groups = [];
  const favs = state.watch.filter((w) => w.favorite);
  if (favs.length) groups.push({ key: "fav", label: "Favoriler", rows: favs });
  for (const k of [...KINDS, OTHER_KIND]) {
    const rows = state.watch.filter((w) => !w.favorite && kindOf(w.symbol) === k);
    if (rows.length) groups.push({ key: k.key, label: k.label, rows });
  }

  for (const g of groups) {
    const shut = folded.has(g.key);
    const symbols = g.rows.map((w) => w.symbol);
    const avg = el("span", { class: "wg-avg" });
    paintGroupAverage(avg, symbols);
    host.append(el("button", {
      class: "watch-group" + (shut ? " folded" : ""),
      type: "button",
      "data-group": g.key,
      "aria-expanded": String(!shut),
      title: shut ? `${g.label} grubunu aç` : `${g.label} grubunu katla`,
      onclick: () => {
        if (folded.has(g.key)) folded.delete(g.key);
        else folded.add(g.key);
        saveFolded();
        renderWatchlist();
      },
    }, [
      el("span", { class: "wg-car", "aria-hidden": "true", text: shut ? "▸" : "▾" }),
      el("span", { class: "wg-name", text: g.label }),
      el("span", { class: "wg-n", text: String(g.rows.length) }),
      avg,
    ]));
    for (const s of symbols) watchGroupOf.set(s, { node: avg, symbols });
    if (shut) continue;
    for (const w of g.rows) {
      host.append(watchRow(w));
      if (expanded.has(w.symbol)) host.append(watchDetail(w));
    }
  }

  if (!state.watch.length) {
    host.append(el("p", { class: "empty", text: "İzleme listesi boş. + ile sembol ekle." }));
  }
  const hidden = groups.filter((g) => folded.has(g.key)).reduce((n, g) => n + g.rows.length, 0);
  $("#watch-foot").textContent = hidden
    ? `${state.watch.length} enstrüman · ${hidden} katlı grupta`
    : `${state.watch.length} enstrüman`;
}

// The star beside the symbol. A favourite is on the price strip and at the
// top of the watchlist; starring a symbol not on the watchlist adds it there
// first, and unstarring keeps it listed.
function paintFav() {
  const b = $("#chart-fav");
  if (!b) return;
  const w = state.watch.find((x) => x.symbol === state.symbol);
  const on = !!w?.favorite;
  b.hidden = !state.symbol;
  b.classList.toggle("on", on); // the outline fills in: see .sym-fav.on
  b.setAttribute("aria-pressed", String(on));
  b.title = on ? "Favorilerden çıkar" : w ? "Favorilere ekle" : "İzleme listesine ve favorilere ekle";
  b.setAttribute("aria-label", b.title);
}

const toggleFav = guard(async () => {
  const sym = state.symbol;
  if (!sym) return;
  const w = state.watch.find((x) => x.symbol === sym);
  if (!w) await post("/api/watchlist", { symbol: sym });
  await post("/api/watchlist/favorite", { symbol: sym, favorite: !w?.favorite });
  await loadWatchlist();
  toast(w?.favorite ? `${ticker(sym)} favorilerden çıkarıldı` : `${ticker(sym)} favorilere eklendi`);
});

/* ── recent symbols ─────────────────────────────────────────────────── */

// The symbols opened lately on this device, newest first, behind the ▾
// beside the symbol: back to what was just looked at without a search.
const RECENT_KEY = "recent-symbols";
const RECENT_MAX = 8;

function recentSymbols() {
  try {
    const list = JSON.parse(localStorage.getItem(RECENT_KEY) || "[]");
    return Array.isArray(list) ? list.filter((s) => typeof s === "string") : [];
  } catch { return []; }
}

function rememberSymbol(sym) {
  if (!sym) return;
  const list = [sym, ...recentSymbols().filter((s) => s !== sym)].slice(0, RECENT_MAX + 1);
  try { localStorage.setItem(RECENT_KEY, JSON.stringify(list)); } catch { /* private window */ }
}

function openRecentMenu(anchor) {
  closeMenu();
  const list = recentSymbols().filter((s) => s !== state.symbol).slice(0, RECENT_MAX);
  // A symbol off the watchlist has no live price on this page; its row
  // then shows only the name.
  const row = (sym) => {
    const q = quotes.get(sym);
    return el("button", {
      type: "button", class: "recent-row", "data-symbol": sym,
      onclick: () => { closeMenu(); loadSymbol(sym, state.interval); },
    }, [
      el("span", { class: "rc-name", text: ticker(sym) }),
      el("span", { class: "rc-venue", text: venueTag(sym) }),
      el("span", { class: "rc-px", text: q?.price > 0 ? price(q.price, sym) : "" }),
      el("span", { class: "rc-ch " + (q ? signClass(q.changePct) : ""), text: q && Number.isFinite(q.changePct) ? pct(q.changePct) : "" }),
    ]);
  };
  const menu = el("div", { class: "rail-menu draw-ctx recent-menu", role: "menu" }, [
    el("div", { class: "grp", text: "Son bakılanlar" }),
    ...(list.length ? list.map(row) : [el("div", { class: "rc-empty", text: "Henüz başka sembol açılmadı" })]),
  ]);
  document.body.append(menu);
  // Under the button, not beside it as the rail's menus open.
  const a = anchor.getBoundingClientRect();
  menu.style.left = `${Math.max(8, Math.min(a.left, innerWidth - menu.offsetWidth - 8))}px`;
  menu.style.top = `${a.bottom + 4}px`;
  openMenu = menu;
  setTimeout(() => document.addEventListener("pointerdown", closeOnOutside, true), 0);
}

/* ── watchlist editing ──────────────────────────────────────────────── */

// renderWatchEditor lists every symbol flat, in stored order, ignoring the
// class tabs and the favourites grouping. Dragging has to mean one
// unambiguous thing, and it cannot while a filter hides rows and favourites
// float above the order actually being saved.
function renderWatchEditor(host) {
  if (!state.watch.length) {
    host.append(el("p", { class: "empty", text: "İzleme listesi boş. + ile sembol ekle." }));
    $("#watch-foot").textContent = "0 enstrüman";
    return;
  }
  host.append(el("p", { class: "watch-hint", text: "Sürükleyerek sırala, − ile çıkar. Tüm liste gösteriliyor." }));
  state.watch.forEach((w, i) => host.append(watchEditRow(w, i)));
  $("#watch-foot").textContent = `${state.watch.length} enstrüman · düzenleniyor`;
}

let dragFrom = null;

const clearDropMarks = () => {
  for (const n of $$(".watch-edit-row")) n.classList.remove("drop-above", "drop-below");
};

function watchEditRow(w, index) {
  const row = el("div", {
    class: "watch-edit-row",
    draggable: "true",
    "data-index": String(index),
    ondragstart: (ev) => {
      dragFrom = index;
      ev.dataTransfer.effectAllowed = "move";
      // Firefox refuses to begin a drag unless the transfer carries something.
      ev.dataTransfer.setData("text/plain", w.symbol);
      row.classList.add("dragging");
    },
    ondragend: () => {
      dragFrom = null;
      row.classList.remove("dragging");
      clearDropMarks();
    },
    ondragover: (ev) => {
      if (dragFrom === null || dragFrom === index) return;
      ev.preventDefault(); // without this the drop event never fires
      ev.dataTransfer.dropEffect = "move";
      clearDropMarks();
      row.classList.add(index < dragFrom ? "drop-above" : "drop-below");
    },
    ondrop: guard(async (ev) => {
      ev.preventDefault();
      clearDropMarks();
      const from = dragFrom;
      dragFrom = null;
      if (from === null || from === index) return;
      const next = state.watch.slice();
      const [moved] = next.splice(from, 1);
      next.splice(index, 0, moved);
      // Moved on screen first so the drag feels immediate, then saved. If the
      // save fails the list is pulled back from the server, because a sidebar
      // showing an order that was never stored is worse than no reorder at all.
      state.watch = next;
      renderWatchlist();
      try {
        await post("/api/watchlist/order", { symbols: next.map((x) => x.symbol) });
      } catch (err) {
        await loadWatchlist();
        throw err;
      }
    }),
  }, [
    el("span", { class: "grip", "aria-hidden": "true", text: "⠿" }),
    el("span", { class: "tick", text: ticker(w.symbol), title: w.symbol }),
    el("span", { class: "venue", text: venueTag(w.symbol) }),
    el("button", {
      class: "rm",
      title: `${ticker(w.symbol)} sembolünü listeden çıkar`,
      text: "−",
      onclick: guard(async () => {
        await del(`/api/watchlist?symbol=${encodeURIComponent(w.symbol)}`);
        state.watch = state.watch.filter((x) => x.symbol !== w.symbol);
        expanded.delete(w.symbol);
        renderWatchlist();
      }),
    }),
  ]);
  return row;
}

function watchRow(w) {
  const q = quotes.get(w.symbol);
  const row = el("div", {
    class: "watch-row" + (w.symbol === state.symbol ? " active" : ""),
    "data-symbol": w.symbol,
    onclick: (ev) => {
      if (ev.target.closest("button")) return;
      // The list stays open: it sits beside the chart, not over it.
      loadSymbol(w.symbol);
    },
  }, [
    el("button", {
      class: "fav" + (w.favorite ? " on" : ""),
      title: w.favorite ? "Favoriden çıkar" : "Favorile",
      text: w.favorite ? "★" : "☆",
      onclick: guard(async (ev) => {
        ev.stopPropagation();
        await post("/api/watchlist/favorite", { symbol: w.symbol, favorite: !w.favorite });
        w.favorite = !w.favorite;
        renderWatchlist();
      }),
    }),
    // No venue tag: the group heading above says what kind of symbol it is.
    el("div", { class: "name" }, [
      el("span", { class: "tick", text: ticker(w.symbol), title: w.symbol }),
    ]),
    el("span", { class: "last", text: q ? price(q.price, w.symbol) : "—" }),
    el("span", { class: "chg dir " + (q ? signClass(q.changePct) : ""), text: q ? pct(q.changePct) : "—" }),
    el("button", {
      class: "exp" + (expanded.has(w.symbol) ? " on" : ""),
      title: expanded.has(w.symbol) ? "Ayrıntıyı kapat" : "Ayrıntıyı aç",
      "aria-expanded": String(expanded.has(w.symbol)),
      text: expanded.has(w.symbol) ? "▾" : "▸",
      onclick: (ev) => {
        ev.stopPropagation();
        if (expanded.has(w.symbol)) expanded.delete(w.symbol);
        else expanded.add(w.symbol);
        renderWatchlist();
      },
    }),
  ]);
  row.title = w.symbol;
  return row;
}

// watchDetail is the panel the chevron opens. Everything in it comes from the
// quote already held for the row, so opening one costs no request; the figures
// were previously buried in a hover tooltip, which is unreadable on a touch
// screen and impossible to compare between two symbols at once.
function watchDetail(w) {
  const box = el("div", { class: "watch-detail", "data-detail": w.symbol });
  fillWatchDetail(box, w.symbol);
  return box;
}

function fillWatchDetail(box, symbol) {
  const q = quotes.get(symbol);
  if (!q) {
    box.replaceChildren(el("div", { class: "wd-empty", text: "Fiyat bekleniyor…" }));
    return;
  }
  const rows = [];
  const pair = (label, value, cls) => rows.push(
    el("div", { class: "wd-cell" }, [
      el("span", { class: "wd-k", text: label }),
      el("span", { class: "wd-v" + (cls ? " " + cls : ""), text: value }),
    ]));

  // The day's range as a bar: where the last price sits between the low and
  // the high says more at a glance than the two numbers on their own.
  if (q.high > q.low) {
    const posPct = Math.max(0, Math.min(100, ((q.price - q.low) / (q.high - q.low)) * 100));
    box.replaceChildren();
    box.append(
      el("div", { class: "wd-range" }, [
        el("span", { class: "wd-lo", text: price(q.low, symbol) }),
        el("span", { class: "wd-track" }, [
          el("span", { class: "wd-dot", style: `left:${posPct}%` }),
        ]),
        el("span", { class: "wd-hi", text: price(q.high, symbol) }),
      ]),
      el("div", { class: "wd-range-label", text: `Gün aralığı — dipten %${posPct.toFixed(0)} yukarıda` }),
    );
  } else {
    box.replaceChildren();
  }

  if (q.open) pair("Açılış", price(q.open, symbol));
  if (q.prevClose) pair("Önc. kapanış", price(q.prevClose, symbol));
  if (q.change) pair("Değişim", price(q.change, symbol), signClass(q.changePct));
  if (q.bid) pair("Alış", price(q.bid, symbol));
  if (q.ask) pair("Satış", price(q.ask, symbol));
  if (q.spread) pair("Makas", price(q.spread, symbol));
  if (q.volume) pair("Hacim", compact(q.volume));
  if (q.quoteVolume) pair("Hacim (kotasyon)", compact(q.quoteVolume));

  if (rows.length) box.append(el("div", { class: "wd-grid" }, rows));
  box.append(el("div", { class: "wd-foot", text: `${symbol} · ${hhmm(q.time)}` }));
}

// updateWatchRow repaints one row in place and flashes it, so a moving price is
// noticed without redrawing the whole list on every tick.
function updateWatchRow(q) {
  // An open detail panel is showing the same quote, so it moves with the row.
  const box = $(`.watch-detail[data-detail="${CSS.escape(q.symbol)}"]`);
  if (box) fillWatchDetail(box, q.symbol);
  // The group's average moves with it, folded or not.
  const g = watchGroupOf.get(q.symbol);
  if (g) paintGroupAverage(g.node, g.symbols);

  const row = $(`.watch-row[data-symbol="${CSS.escape(q.symbol)}"]`);
  if (!row) return;
  row.classList.remove("stale"); // an arriving quote is by definition fresh
  const last = row.querySelector(".last");
  const prev = parseFloat(last.dataset.v || "0");
  last.textContent = price(q.price, q.symbol);
  last.dataset.v = String(q.price);
  const chg = row.querySelector(".chg");
  chg.textContent = pct(q.changePct);
  chg.className = "chg dir " + signClass(q.changePct);
  if (prev && q.price !== prev && !calmMotion.matches) {
    row.animate([{ backgroundColor: q.price > prev ? FLASH_UP : FLASH_DOWN }, { backgroundColor: "transparent" }],
      { duration: 450, easing: "ease-out" });
  }
}

// A row's flash is started from script. Restarting a CSS animation meant
// taking its class off, reading offsetWidth and putting it back: a forced
// layout of the whole page for every quote, some twenty a second with a full
// watchlist, which a phone drawing the chart beside it felt.
const FLASH_UP = "#0899813d", FLASH_DOWN = "#f236453d";
const calmMotion = matchMedia("(prefers-reduced-motion: reduce)");

/* ── timeframes ─────────────────────────────────────────────────────── */

// A symbol's timeframe list does not change, so it is asked for once and then
// remembered: on a second visit that is a round trip saved off the front of
// every switch.
const intervalCache = new Map();

// intervalsFor answers a symbol's timeframes for a companion chart, from the
// same cache, without touching the main chart's buttons.
async function intervalsFor(symbol) {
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
      onclick: () => loadSymbol(state.symbol, iv),
    })),
  extras.length ? el("button", {
    type: "button", class: "tf tf-more", title: "Diğer periyotlar", "aria-label": "Diğer periyotlar",
    onclick: (ev) => openTimeframeMenu(ev.currentTarget),
  }, [svg(["M8 10l4 4 4-4"])]) : null);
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
  openMenu = menu;
  setTimeout(() => document.addEventListener("pointerdown", closeOnOutside, true), 0);
}

/* ── layers ─────────────────────────────────────────────────────────── */

// LAYERS are everything drawn over the candles that is not the trader's own
// drawing: one menu turns each on or off, so the toolbar keeps one button.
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
  openMenu = menu;
  setTimeout(() => document.addEventListener("pointerdown", closeOnOutside, true), 0);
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
    row("Grafik ayarları", "", () => openChartSettings(anchor)),
    row("Komut çubuğu", "⌘K", () => import("./palette.js").then((m) => m.open())),
  ]);
  document.body.append(menu);
  placeMenu(menu, anchor, 2);
  openMenu = menu;
  setTimeout(() => document.addEventListener("pointerdown", closeOnOutside, true), 0);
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
    let text = demoTipAt(x, y);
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
    const d = shifted(Date.now() / 1000);
    node.textContent = `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}:${pad(d.getUTCSeconds())} ${tzSuffix()}`;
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
    ctx.fillStyle = env.chipBg;
    ctx.fillRect(bx, ty - 8, w + 6, 16);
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
  // The trader's TradingView fills them at 40% with a firmer edge, on a white
  // chart; on a dark one the same 40% glares, so it is let down a little.
  const dark = (document.documentElement.dataset.theme || "dark") === "dark";
  const fill = dark ? "4d" : "66", edge = dark ? "73" : "8c";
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

/* ── crosshair readout ──────────────────────────────────────────────── */

function onCrosshair(param) {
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
  if (!bar) bar = state.type === "heikin" ? state.haLast : visibleCandles().at(-1);
  if (!bar) { host.replaceChildren(); return; }
  const o = bar.open ?? bar.value, c = bar.close ?? bar.value;
  const chg = o ? ((c - o) / o) * 100 : 0;
  const cls = c >= o ? "pos" : "neg";
  const any = state.ind && !state.ind.allHidden && (state.ind.list.length > 0 || volumeShown());

  // One line, as TradingView writes it: the instrument, then each figure with
  // its letter muted and its value in the bar's colour.
  const v = (k, val) => el("span", { class: "lg-v" }, [el("i", { text: k }), el("span", { class: cls, text: val })]);
  const move = (c ?? 0) - (o ?? 0);
  host.replaceChildren(
    el("div", { class: "row" }, [
      el("span", { class: "lg-title" }, [
        el("b", { text: ticker(state.symbol) }),
        el("span", { class: "lg-sep", text: "·" }),
        el("span", { text: state.interval }),
        el("span", { class: "lg-sep", text: "·" }),
        el("span", { class: "lg-venue", text: venueName(state.symbol) }),
      ]),
      v("A", fmt(bar.open)), v("Y", fmt(bar.high)), v("D", fmt(bar.low)), v("K", fmt(bar.close ?? bar.value)),
      el("span", { class: cls, text: `${move >= 0 ? "+" : ""}${fmt(move)} (${chg >= 0 ? "+" : ""}${chg.toFixed(2)}%)` }),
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
function barLeft() {
  const sec = TF_SECONDS[state.interval];
  if (!sec || !state.candles.length || state.replay !== null) return null;
  const last = state.candles[state.candles.length - 1].time;
  let end = last + sec;
  // The broker's week opens on Sunday's 17:00 New York and shuts on Friday's:
  // five days, not seven. (Every other week opens on a Monday.)
  if (state.interval === "1w" && new Date(last * 1000).getUTCDay() === 0) end -= 2 * 86400;
  const left = Math.max(0, Math.floor((end * 1000 - Date.now()) / 1000));
  const h = Math.floor(left / 3600), m = Math.floor((left % 3600) / 60), s = left % 60;
  const pad = (n) => String(n).padStart(2, "0");
  return h ? `${pad(h)}:${pad(m)}:${pad(s)}` : `${pad(m)}:${pad(s)}`;
}

function paintCountdown(ctx) {
  const text = barLeft();
  if (!text) return;
  const bar = state.candles[state.candles.length - 1];
  const y = state.main.priceToCoordinate(bar.close);
  const axisW = state.chart.priceScale("right").width();
  const paneW = state.chart.timeScale().width();
  if (y === null || !axisW) return;
  // Under the last price's label and in its colour, so the two read as one.
  const c = seriesColors();
  ctx.fillStyle = c.last || (bar.close >= bar.open ? c.candleUp : c.candleDown);
  ctx.fillRect(paneW, Math.round(y) + 10, axisW, 15);
  ctx.fillStyle = "#ffffff";
  ctx.font = `11px ${CHART_FONT}`;
  ctx.textBaseline = "middle";
  ctx.fillText(text, paneW + 6, Math.round(y) + 18);
}

// startBarTimer repaints once a second so the count runs between ticks too —
// a quiet market sends no price to redraw on.
// chartShown: the chart page is the one open (not the Journal, Pano, …).
function chartShown() { return !$("#view-chart")?.hidden; }

function startBarTimer() {
  // Only while the chart is on screen: on another page it would be drawing
  // a canvas no one sees, a second at a time — a phone's battery.
  setInterval(() => {
    if (!document.hidden && chartShown() && barLeft()) state.layer?.redraw();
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
  const y = env.h - axisH + 15; // the library's: border, tick, padding, half the type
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
  ]);
  openIndicatorPanel(panel, anchor);
}

function setChartSetting(key, on) {
  state.settings[key] = on;
  try { localStorage.setItem("chart.settings", JSON.stringify(state.settings)); } catch { /* a preference */ }
  if (key === "grid") state.chart.applyOptions({ grid: { vertLines: { visible: on }, horzLines: { visible: on } } });
  state.layer?.redraw();
}

// legendBox is where the legend sits over the chart, read once per frame so
// labels painted under it can step aside.
let legendBox = { right: 0, bottom: 0 };
function readLegendBox() {
  const lg = $("#chart-legend"), st = $("#chart-stage");
  if (!lg || !st) return;
  const a = lg.getBoundingClientRect(), b = st.getBoundingClientRect();
  legendBox = { right: a.right - b.left, bottom: a.bottom - b.top };
}
const legendBottom = () => legendBox.bottom;
const legendRight = () => legendBox.right;

/* ── drawing rail ───────────────────────────────────────────────────── */

let activeTool = null;
let openMenu = null;

function buildRail() {
  const rail = $("#draw-rail");
  rail.replaceChildren();

  rail.append(railButton({
    key: null, name: "İmleç (Esc)", icon: "M5 3l14 8-6 1.5L10 19z",
    onclick: () => setActiveTool(null),
  }));
  rail.append(el("div", { class: "rail-sep" }));

  for (const group of TOOL_GROUPS) {
    const first = group.items[0];
    const btn = railButton({
      name: group.name, icon: first.icon, menu: group,
    });
    btn.classList.add("has-menu");
    btn.dataset.group = group.name;
    rail.append(btn);
  }

  rail.append(el("div", { class: "rail-sep" }));
  rail.append(railButton({
    name: "Seçili çizimin ayarı", icon: "M12 15a3 3 0 100-6 3 3 0 000 6zM4 12h2m12 0h2M12 4v2m0 12v2",
    onclick: (ev) => openStylePanel(ev.currentTarget),
  }));
  rail.append(railButton({
    name: "Geri al (⌘Z)", icon: "M9 14L4 9l5-5M4 9h9a7 7 0 010 14H8",
    onclick: () => state.layer.undo(),
  }));
  rail.append(railButton({
    name: "İleri al (⇧⌘Z)", icon: "M15 14l5-5-5-5M20 9h-9a7 7 0 000 14h5",
    onclick: () => state.layer.redo(),
  }));
  const list = railButton({
    name: "Çizim listesi", icon: "M9 6h11M9 12h11M9 18h11M4.5 6h.01M4.5 12h.01M4.5 18h.01",
    onclick: () => toggleDrawList(),
  });
  list.id = "rail-draw-list";
  rail.append(list);
  rail.append(railButton({
    name: "Seçiliyi sil (⌫)", icon: "M4 7h16M9 7V4h6v3M6 7l1 14h10l1-14",
    onclick: () => deleteSelectedDrawing(),
  }));

  // The drawing modes sit at the foot of the rail, as on TradingView: they
  // change how every tool above behaves, so they belong with the tools.
  rail.append(el("div", { class: "rail-sep" }));
  for (const [id, name, icon] of [
    ["btn-magnet", "Mıknatıs (çizimi OHLC'ye yapıştırır)", RAIL_ICON.magnet],
    ["btn-lock-draw", "Çizimleri kilitle (kazara taşımayı engeller)", RAIL_ICON.unlock],
    ["btn-hide-draw", "Çizimleri gizle (tekrar basınca geri gelir)", RAIL_ICON.eye],
  ]) {
    const b = railButton({ name, icon });
    b.id = id;
    rail.append(b);
  }
}

// RAIL_ICON is line art at the rail's 24-unit scale.
const RAIL_ICON = {
  magnet: "M6 4v8a6 6 0 0012 0V4h-4v8a2 2 0 01-4 0V4zM6 8h4M14 8h4",
  lock: "M6 11h12v9H6zM8.5 11V8a3.5 3.5 0 017 0v3",
  unlock: "M6 11h12v9H6zM8.5 11V8a3.5 3.5 0 016.8-1.2",
  eye: "M2.5 12s3.5-6.5 9.5-6.5 9.5 6.5 9.5 6.5-3.5 6.5-9.5 6.5S2.5 12 2.5 12zM12 14.8a2.8 2.8 0 100-5.6 2.8 2.8 0 000 5.6z",
  eyeOff: "M3 3l18 18M10.6 10.6a2 2 0 002.8 2.8M9.9 5.6A9 9 0 0112 5.5c6 0 9.5 6.5 9.5 6.5a16 16 0 01-3 3.8M6.7 6.7C4.2 8.3 2.5 12 2.5 12s3.5 6.5 9.5 6.5a8.8 8.8 0 004.6-1.3",
};

// deleteSelectedDrawing says what went and how to get it back: a stray key on
// the delete key is the common way an object disappears, and the undo that
// brings it back is only useful if one knows it is there.
async function deleteSelectedDrawing() {
  const item = await state.layer.deleteSelected();
  if (item) toast(`${TOOLS[item.tool]?.name || "Çizim"} silindi · geri al ⌘Z`);
}

/* ── drawing context menu ───────────────────────────────────────────── */

// The clipboard for drawings lives in the page: a copy taken on one symbol is
// pasted on another without the system clipboard ever holding chart data.
let drawClipboard = null;

function copyDrawing() {
  const clip = state.layer.copySelected();
  if (!clip) return false;
  drawClipboard = clip;
  toast(`${TOOLS[clip.tool]?.name || "Çizim"} kopyalandı · yapıştır ⌘V`);
  return true;
}

// pointAnchor lets placeMenu put a menu at the pointer: it only ever asks its
// anchor for a rectangle.
function pointAnchor(x, y) {
  return { getBoundingClientRect: () => ({ left: x, right: x, top: y, bottom: y, width: 0, height: 0 }) };
}

function bindDrawingMenu(stage) {
  stage.addEventListener("pointermove", (ev) => { lastPointer = { x: ev.clientX, y: ev.clientY }; }, true);
  stage.addEventListener("pointerleave", () => { lastPointer = null; });
  stage.addEventListener("contextmenu", (ev) => {
    // The platform's own long press (Android's): it opens the menu, not ours.
    if (press.timer) { clearTimeout(press.timer); press.timer = 0; }
    // Ours opened it already; the browser's menu must not follow.
    if (press.opened && Date.now() - press.opened < 1000) {
      ev.preventDefault();
      ev.stopPropagation();
      return;
    }
    if (menuAt(stage, ev.clientX, ev.clientY)) {
      ev.preventDefault();
      ev.stopPropagation();
    }
  }, true);
  bindLongPress(stage);
}

// menuAt opens the chart's menu for a point on the page — a drawing's, or
// the price's on the empty plot — and reports whether there was one. Where
// there is none the browser keeps its own.
function menuAt(stage, cx, cy) {
  if (state.layer.tool) return false;
  const r = stage.getBoundingClientRect();
  const x = cx - r.left, y = cy - r.top;
  if (y > state.layer.h) return false; // an oscillator pane
  const item = state.layer.hitItem(x, y);
  if (!item) {
    // On the plot, off any object, the one thing worth offering is an alert
    // at that price. Over the axes the browser keeps its own menu.
    const axis = state.chart.priceScale("right").width();
    const timeAxis = state.chart.timeScale().height();
    if (x > r.width - axis || y > r.height - timeAxis) return false;
    const at = state.main.coordinateToPrice(y);
    if (at === null || !(at > 0)) return false;
    openPriceMenu(at, cx, cy);
    return true;
  }
  state.layer.selected = item.id;
  state.layer.redraw();
  renderDrawList();
  openDrawingMenu(item, cx, cy);
  return true;
}

// A still finger held on the chart opens the same menu as a right click.
// iPhone's Safari never sends contextmenu for a long press, so there a price
// could not be picked for an alert at all; Android sends one, which then
// wins (above). A finger that moves is panning, two are zooming.
const LONG_PRESS = 500; // ms, as long as the platforms' own
const PRESS_SLOP = 10;  // px a finger may wander and still be still
const press = { timer: 0, x: 0, y: 0, opened: 0 };
function bindLongPress(stage) {
  const cancel = () => { clearTimeout(press.timer); press.timer = 0; };
  stage.addEventListener("touchstart", (ev) => {
    cancel();
    press.opened = 0;
    if (ev.touches.length !== 1) return;
    press.x = ev.touches[0].clientX;
    press.y = ev.touches[0].clientY;
    press.timer = setTimeout(() => {
      press.timer = 0;
      if (menuAt(stage, press.x, press.y)) press.opened = Date.now();
    }, LONG_PRESS);
  }, { capture: true, passive: true });
  stage.addEventListener("touchmove", (ev) => {
    const t = ev.touches[0];
    if (ev.touches.length !== 1 || Math.hypot(t.clientX - press.x, t.clientY - press.y) > PRESS_SLOP) cancel();
  }, { capture: true, passive: true });
  // Lifting the finger that opened the menu is not a tap on what lies under
  // it now: the menu's first row.
  stage.addEventListener("touchend", (ev) => {
    cancel();
    if (press.opened && ev.cancelable) ev.preventDefault();
  }, { capture: true, passive: false });
  stage.addEventListener("touchcancel", cancel, { capture: true, passive: true });
}

function openDrawingMenu(item, x, y) {
  closeMenu();
  const L = state.layer;
  const def = TOOLS[item.tool] || {};
  const row = (text, kbd, action, cls = "") => el("button", {
    type: "button", class: cls,
    onclick: guard(async () => { closeMenu(); await action(); }),
  }, [el("span", { text }), kbd ? el("span", { class: "kbd", text: kbd }) : null]);
  const anchor = pointAnchor(x, y);
  // A saved chart's objects are a record: they can be copied onto the live
  // chart, and nothing else.
  const menu = L.snapshot ? el("div", { class: "rail-menu draw-ctx" }, [
    el("div", { class: "grp", text: def.name || item.tool }),
    row("Kopyala", "⌘C", () => copyDrawing()),
    el("div", { class: "menu-sep" }),
    row("Canlı çizimlere dön", "", () => leaveSnapshot()),
  ]) : el("div", { class: "rail-menu draw-ctx" }, [
    el("div", { class: "grp", text: def.name || item.tool }),
    canAlert(item.tool)
      ? row("Alarm kur…", "", () => openAlertDialog({ symbol: state.symbol, drawing: item, space: L.space, anchor }))
      : null,
    row("Ayarlar…", "", () => openStylePanel(anchor)),
    def.prompt ? row("Metni düzenle", "çift tık", () => L.editText(item.id)) : null,
    row("Kopyala", "⌘C", () => copyDrawing()),
    row("Çoğalt", "⌘D", () => L.cloneSelected()),
    el("div", { class: "menu-sep" }),
    row("Öne getir", "", () => L.bringToFront(item.id)),
    row("Arkaya gönder", "", () => L.sendToBack(item.id)),
    row(item.locked ? "Kilidi aç" : "Kilitle", "", () => L.update(item.id, { locked: !item.locked })),
    row("Gizle", "", () => L.update(item.id, { hidden: true })),
    el("div", { class: "menu-sep" }),
    row("Sil", "⌫", () => deleteSelectedDrawing(), "danger"),
  ]);
  document.body.append(menu);
  placeMenu(menu, anchor, 2);
  openMenu = menu;
  setTimeout(() => document.addEventListener("pointerdown", closeOnOutside, true), 0);
}

function openPriceMenu(at, x, y) {
  closeMenu();
  const anchor = pointAnchor(x, y);
  // With the demo account open, the orders a price on the chart can take.
  const orders = demoMenuItems(Number(at.toFixed(state.digits)), anchor).map((o) => el("button", {
    type: "button", onclick: () => { closeMenu(); o.run(); },
  }, [el("span", { text: o.label })]));
  const menu = el("div", { class: "rail-menu draw-ctx" }, [
    el("button", {
      type: "button",
      onclick: () => { closeMenu(); openAlertDialog({ symbol: state.symbol, at, anchor }); },
    }, [el("span", { text: `Alarm kur · ${price(at)}` }), el("span", { class: "kbd", text: "⌥A" })]),
    ...(orders.length ? [el("div", { class: "menu-sep" }), ...orders] : []),
  ]);
  document.body.append(menu);
  placeMenu(menu, anchor, 2);
  openMenu = menu;
  setTimeout(() => document.addEventListener("pointerdown", closeOnOutside, true), 0);
}

// lastPointer is where the pointer was over the chart, for ⌥A.
let lastPointer = null;

/* ── drawing list ───────────────────────────────────────────────────── */

// The list is the way back to an object that cannot be clicked: hidden, on
// another timeframe, or scrolled out of view. It floats over the chart's right
// edge rather than taking a column from it, and stays shut until asked for —
// the chart is what the screen is for.
function drawListOpen() {
  return !!$("#draw-list") && !$("#draw-list").hidden;
}

function toggleDrawList(open = !drawListOpen()) {
  let panel = $("#draw-list");
  if (!panel) {
    panel = el("div", { id: "draw-list", class: "draw-list", hidden: "" });
    $("#chart-stage").append(panel);
  }
  panel.hidden = !open;
  $("#rail-draw-list")?.classList.toggle("on", open);
  try { localStorage.setItem("draw-list", open ? "1" : "0"); } catch { /* storage unavailable */ }
  renderDrawList();
}

function itemLabel(item) {
  const def = TOOLS[item.tool];
  const text = item.style?.text;
  if (text) return `${def?.name || item.tool} · ${text}`;
  const p = item.points[0];
  return p ? `${def?.name || item.tool} · ${price(p.price)}` : (def?.name || item.tool);
}

function renderDrawList() {
  const panel = $("#draw-list");
  if (!panel || panel.hidden || !state.layer) return;
  const L = state.layer;
  const items = [...L.items].reverse(); // topmost first, as painted
  const iconBtn = (title, path, on, action) => el("button", {
    type: "button", class: "dl-btn" + (on ? " on" : ""), title,
    onclick: guard(async (ev) => { ev.stopPropagation(); await action(); }),
  }, svg(path));

  panel.replaceChildren(
    el("div", { class: "dl-head" }, [
      el("span", { text: items.length ? `Çizimler · ${items.length}` : "Çizim yok" }),
      el("button", { type: "button", class: "dl-btn", title: "Kapat", onclick: () => toggleDrawList(false) }, svg("M6 6l12 12M18 6L6 18")),
    ]),
    el("div", { class: "dl-body" }, items.map((item) => {
      const elsewhere = item.visible && !item.visible.includes(L.interval);
      return el("div", {
        class: "dl-row" + (item.id === L.selected ? " sel" : "") + (item.hidden || elsewhere ? " dim" : ""),
        title: elsewhere ? `Yalnız ${item.visible.join(", ")} periyotlarında` : "",
        onclick: () => focusDrawing(item),
      }, [
        el("span", { class: "dl-sw", style: `background:${item.style?.color || "#4c8dff"}` }),
        el("span", { class: "dl-name", text: itemLabel(item) }),
        elsewhere ? el("span", { class: "dl-tf", text: item.visible.join(" ") }) : null,
        iconBtn(item.hidden ? "Göster" : "Gizle",
          item.hidden ? "M3 3l18 18M10.6 10.6a2 2 0 002.8 2.8M9.9 5.1A9.8 9.8 0 0112 5c5 0 9 4.5 10 7a13 13 0 01-3 4.2M6.6 6.6C4.5 8 3 10 2 12c1 2.5 5 7 10 7a9.7 9.7 0 004.4-1"
            : "M2 12c1-2.5 5-7 10-7s9 4.5 10 7c-1 2.5-5 7-10 7S3 14.5 2 12zM12 15a3 3 0 100-6 3 3 0 000 6z",
          item.hidden, () => L.update(item.id, { hidden: !item.hidden })),
        iconBtn(item.locked ? "Kilidi aç" : "Kilitle",
          "M7 11V8a5 5 0 0110 0v3M5 11h14v10H5z",
          item.locked, () => L.update(item.id, { locked: !item.locked })),
        iconBtn("Sil", "M6 6l12 12M18 6L6 18", false, async () => {
          L.selected = item.id;
          await deleteSelectedDrawing();
        }),
      ]);
    })),
  );
}

// focusDrawing selects an object and brings it into view. One that is not on
// this timeframe is only selected — moving the chart to where it would be
// would show nothing there.
function focusDrawing(item) {
  const L = state.layer;
  L.selected = item.id;
  if (L.shown(item) && item.points.length) {
    const ts = state.chart.timeScale();
    const range = ts.getVisibleLogicalRange();
    const times = item.points.map((p) => p.time);
    const mid = L.logicalFromTime((Math.min(...times) + Math.max(...times)) / 2);
    if (range && isFinite(mid)) {
      const half = (range.to - range.from) / 2;
      ts.setVisibleLogicalRange({ from: mid - half, to: mid + half });
    }
  }
  L.redraw();
  renderDrawList();
}

function railButton({ name, icon, onclick, menu }) {
  const btn = el("button", { class: "rail-btn", title: name, type: "button" }, svg(icon));
  btn.addEventListener("click", (ev) => {
    if (menu) openRailMenu(btn, menu);
    else onclick?.(ev);
  });
  return btn;
}

function openRailMenu(anchor, group) {
  closeMenu();
  const menu = el("div", { class: "rail-menu" }, [
    el("div", { class: "grp", text: group.name }),
    ...group.items.map((item) =>
      el("button", {
        class: activeTool === item.key ? "on" : "",
        type: "button",
        onclick: () => { setActiveTool(item.key); closeMenu(); },
      }, [
        svg(item.icon),
        el("span", { text: item.name }),
        item.shortcut ? el("span", { class: "kbd", text: item.shortcut }) : null,
      ])),
  ]);
  document.body.append(menu);
  placeMenu(menu, anchor);
  openMenu = menu;
  setTimeout(() => document.addEventListener("pointerdown", closeOnOutside, true), 0);
}

function closeOnOutside(ev) {
  if (openMenu && !openMenu.contains(ev.target)) closeMenu();
}

function closeMenu() {
  openMenu?.remove();
  openMenu = null;
  document.removeEventListener("pointerdown", closeOnOutside, true);
}

function setActiveTool(key) {
  if (key && state.layer.readOnly()) key = null;
  activeTool = key;
  state.layer.setTool(key);
  $$(".rail-btn").forEach((b) => b.classList.remove("on"));
  const hint = $("#draw-hint");
  if (!key) { hint.hidden = true; return; }
  const def = TOOLS[key];
  const btn = $$(".rail-btn").find((b) => b.dataset.group === def.group);
  btn?.classList.add("on");
  if (btn) btn.replaceChildren(svg(def.icon));
  const n = def.points;
  hint.hidden = false;
  hint.textContent = def.freehand
    ? `${def.name}: basılı tutup çiz`
    : n === -1
      ? `${def.name}: noktaları tıkla, bitirmek için çift tıkla`
      : `${def.name}: ${n} nokta seç`;
}

/* ── style panel ────────────────────────────────────────────────────── */

function openStylePanel(anchor) {
  const item = state.layer.selectedItem();
  const pop = $("#style-pop");
  const body = $("#style-body");
  if (!item) { toast("Önce bir çizim seç"); return; }

  const apply = guard(async (patch) => {
    await state.layer.restyleSelected(patch);
    openStylePanel(anchor);
  });

  // Timeframes the object shows on. All of them is stored as "no list", so an
  // object nobody restricted keeps showing on a timeframe added later.
  const tfs = state.intervals.filter((iv) => TF_SECONDS[iv]);
  const showsOn = (iv) => !item.visible || item.visible.includes(iv);
  const setVisible = guard(async (list) => {
    const visible = !list.length || list.length === tfs.length ? null : list;
    await state.layer.update(item.id, { visible });
    if (visible && !visible.includes(state.interval)) {
      // It just left this timeframe: say where it went rather than let it
      // vanish without a word.
      toast(`Bu çizim artık yalnız ${visible.join(", ")} periyotlarında görünüyor`);
      pop.hidden = true;
      return;
    }
    openStylePanel(anchor);
  });
  const textTool = !!TOOLS[item.tool]?.prompt;

  body.replaceChildren(
    el("div", { class: "style-grid" }, [
      el("span", { text: "Renk" }),
      el("div", { class: "swatches" }, PALETTE.map((c) =>
        el("button", {
          type: "button",
          class: item.style.color === c ? "on" : "",
          style: `background:${c}`,
          title: c,
          onclick: () => apply({ color: c }),
        }))),
      el("span", { text: "Kalınlık" }),
      el("input", {
        type: "range", min: "1", max: "5", step: "0.5", value: String(item.style.width || 1.5),
        oninput: (ev) => state.layer.restyleSelected({ width: Number(ev.target.value) }),
      }),
      el("span", { text: "Çizgi" }),
      el("div", { class: "swatches" }, [["düz", []], ["kesik", [6, 4]], ["nokta", [2, 3]]].map(([nm, d]) =>
        el("button", {
          type: "button", style: "width:auto;padding:0 6px",
          class: JSON.stringify(item.style.dash || []) === JSON.stringify(d) ? "on" : "",
          text: nm,
          onclick: () => apply({ dash: d }),
        }))),
      el("span", { text: "Dolgu" }),
      el("input", {
        type: "range", min: "0", max: "0.5", step: "0.02", value: String(item.style.fill ?? 0.12),
        oninput: (ev) => state.layer.restyleSelected({ fill: Number(ev.target.value) }),
      }),
      textTool ? el("span", { text: "Yazı" }) : null,
      textTool ? el("input", {
        type: "range", min: "9", max: "22", step: "1", value: String(item.style.fontSize || 11),
        oninput: (ev) => state.layer.restyleSelected({ fontSize: Number(ev.target.value) }),
      }) : null,
      el("span", { text: "Periyot" }),
      el("div", { class: "tf-chips" }, [
        el("button", {
          type: "button", class: "tf-chip" + (!item.visible ? " on" : ""), text: "Tümü",
          title: "Her periyotta göster",
          onclick: () => setVisible([]),
        }),
        ...tfs.map((iv) => el("button", {
          type: "button",
          class: "tf-chip" + (item.visible && showsOn(iv) ? " on" : "") + (iv === state.interval ? " cur" : ""),
          text: iv,
          title: iv === state.interval ? "Şu an bakılan periyot" : "",
          onclick: () => {
            const base = item.visible ? [...item.visible] : [];
            const next = base.includes(iv) ? base.filter((x) => x !== iv) : [...base, iv];
            setVisible(tfs.filter((x) => next.includes(x)));
          },
        })),
      ]),
    ]),
    el("div", { class: "dlg-actions" }, [
      el("button", {
        class: "ghost small", type: "button", text: item.locked ? "Kilidi aç" : "Kilitle",
        onclick: guard(async () => { await state.layer.update(item.id, { locked: !item.locked }); openStylePanel(anchor); }),
      }),
      el("button", { class: "ghost small", type: "button", text: "Çoğalt", onclick: () => state.layer.cloneSelected() }),
      el("button", { class: "ghost small", type: "button", text: "Sil", onclick: () => { deleteSelectedDrawing(); pop.hidden = true; } }),
    ]),
  );
  placeMenu(pop, anchor);
}

$("#style-close")?.addEventListener("click", () => { $("#style-pop").hidden = true; });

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
    editingWatch = !editingWatch;
    editBtn.classList.toggle("on", editingWatch);
    editBtn.textContent = editingWatch ? "Bitti" : "Düzenle";
    renderWatchlist();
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
  ctx.drawImage(base, 0, 0);
  // Scaled by width only: with oscillator panes open the layer covers the
  // price pane alone, and stretching it to the whole picture would move
  // every object off its price.
  const overlay = $("#draw-layer");
  const scale = out.width / overlay.width;
  ctx.drawImage(overlay, 0, 0, out.width, overlay.height * scale);

  // A stamp keeps the picture self-describing once it is out of context.
  ctx.font = `600 13px ${CHART_FONT}`;
  ctx.fillStyle = css("--text");
  ctx.textBaseline = "bottom";
  const stampText = `${ticker(state.symbol)} · ${state.interval} · ${new Date().toISOString().slice(0, 16).replace("T", " ")} UTC`;
  const w = ctx.measureText(stampText).width;
  ctx.fillStyle = css("--surface-2");
  ctx.fillRect(8, out.height - 26, w + 12, 20);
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
    }
  });
}

/* ── multi-chart layout ─────────────────────────────────────────────── */

// The main chart is always the first cell: it carries the toolbar, the drawing
// rail and everything else. Companions (minichart.js) sit beside it, by
// default the same instrument on higher timeframes — the usual ICT read of
// one pair top-down.
const LAYOUTS = {
  "1": { cells: 0, name: "Tek grafik" },
  "2v": { cells: 1, name: "2 · yan yana" },
  "2h": { cells: 1, name: "2 · alt alta" },
  "3": { cells: 2, name: "3 · bir büyük, iki küçük" },
  "4": { cells: 3, name: "4 · 2 × 2" },
};

// The timeframes a companion opens on, for the main chart's timeframe.
const HIGHER = {
  "1s": ["1m", "5m", "15m"], "1m": ["15m", "1h", "4h"], "5m": ["1h", "4h", "1d"],
  "15m": ["1h", "4h", "1d"], "30m": ["4h", "1d", "1w"], "1h": ["4h", "1d", "1w"],
  "4h": ["1d", "1w", "1h"], "1d": ["1w", "4h", "1h"], "1w": ["1d", "4h", "1h"],
};

const cellEnv = {
  chartOptions: () => chartOptions(),
  colors: () => seriesColors(),
  tfSeconds: TF_SECONDS,
  tfDays: TF_DAYS,
  tfHours: TF_HOURS,
  toBar,
  intervals: (symbol) => intervalsFor(symbol),
  mainLayer: () => state.layer,
};

const cellHooks = {
  activate: (cell) => guard(swapWithMain)(cell),
  announce: () => { announceCharts(); followCell(); },
  crosshair: (cell, time, price) => syncCrosshairFrom(cell, time, price),
  // A chart that takes a colour takes its group's instrument: the main
  // chart's for blue, another orange's for orange.
  relink: (cell) => {
    const to = cell.linked ? state.symbol : groupSymbol(cell);
    if (to && cell.symbol !== to) guard(() => cell.load(to, cell.interval))();
    announceCharts();
  },
  pickLink: (cell, anchor) => openLinkMenu(cell, anchor),
  // A symbol typed into a coloured chart moves the rest of its colour.
  picked: (cell) => {
    if (!cell.link || cell.linked) return;
    for (const c of state.cells) {
      if (c !== cell && c.link === cell.link && c.symbol !== cell.symbol) guard(() => c.load(cell.symbol, c.interval))();
    }
    announceCharts();
  },
};

// groupSymbol is the instrument the other charts of a cell's colour show.
function groupSymbol(cell) {
  if (!cell.link) return "";
  return state.cells.find((c) => c !== cell && c.link === cell.link && c.symbol)?.symbol || "";
}

function openLinkMenu(cell, anchor) {
  closeMenu();
  const menu = el("div", { class: "rail-menu draw-ctx link-menu", role: "menu" }, [
    el("div", { class: "grp", text: "Bağlantı rengi" }),
    ...LINKS.map((l) => el("button", {
      type: "button", role: "menuitemradio", "aria-checked": String(cell.link === l.id), "data-link": l.id || "none",
      class: cell.link === l.id ? "on" : "",
      onclick: () => { closeMenu(); cell.setLink(l.id); },
    }, [el("i", { class: `link-dot link-${l.id || "none"}` }), el("span", { text: l.name })])),
    el("div", { class: "lay-note muted", text: "Aynı renkteki grafikler aynı sembolü gösterir: birinde sembolü değiştirince ötekiler de değişir." }),
  ]);
  document.body.append(menu);
  placeMenu(menu, anchor, 4);
  openMenu = menu;
  setTimeout(() => document.addEventListener("pointerdown", closeOnOutside, true), 0);
}

function readCells() {
  try { const v = JSON.parse(localStorage.getItem("layout-cells") || "[]"); return Array.isArray(v) ? v : []; } catch { return []; }
}

// saveCells remembers each companion's timeframe and colour, and its
// instrument when it is not following the main chart. Slots beyond the current layout keep what
// they had, so going from four charts to two and back loses nothing.
function saveCells() {
  const saved = readCells();
  state.cells.forEach((c, i) => { if (c.interval) saved[i] = { interval: c.interval, symbol: c.linked ? null : c.symbol, link: c.link }; });
  try { localStorage.setItem("layout-cells", JSON.stringify(saved.slice(0, 3))); } catch { /* a preference */ }
}

function applyLayout(name) {
  if (!LAYOUTS[name]) name = "1";
  // A phone gets one chart: four on a 390-pixel screen are four unreadable ones.
  // Held sideways it is still a phone (the shell says so), not a desktop.
  const narrow = window.matchMedia?.(PHONE).matches ?? false;
  const want = narrow ? 0 : LAYOUTS[name].cells;
  state.layout = name;
  try { localStorage.setItem("layout", name); } catch { /* a preference */ }
  $("#chart-grid").className = `chart-grid layout-${want ? name : "1"}`;
  const saved = readCells();
  while (state.cells.length > want) state.cells.pop().destroy();
  while (state.cells.length < want) {
    const slot = state.cells.length + 1;
    const conf = saved[slot - 1] || {};
    // Saved before colours: a chart with its own symbol was unlinked.
    const link = typeof conf.link === "string" ? conf.link : conf.symbol ? "" : "main";
    const cell = new MiniChart({ slot, host: $("#chart-grid"), env: cellEnv, link, on: cellHooks });
    state.cells.push(cell);
    const symbol = conf.symbol || state.symbol;
    if (symbol) guard(() => cell.load(symbol, conf.interval || defaultCellInterval(slot)))();
  }
  $("#btn-layout")?.classList.toggle("on", want > 0);
  announceCharts();
}

function defaultCellInterval(slot) {
  const ladder = HIGHER[state.interval] || HIGHER["15m"];
  const ok = state.intervals?.length ? ladder.filter((iv) => state.intervals.includes(iv)) : ladder;
  return ok[slot - 1] || ok[ok.length - 1] || "1h";
}

// followMainSymbol brings the linked companions to the main chart's
// instrument after it changed.
function followMainSymbol() {
  state.cells.forEach((c, i) => {
    if (!c.linked) { c.mirrorFrom(state.layer); return; }
    if (c.symbol !== state.symbol || !c.candles.length) {
      guard(() => c.load(state.symbol, c.interval || defaultCellInterval(i + 1)))();
    } else {
      c.mirrorFrom(state.layer);
    }
  });
}

function mirrorCells() {
  for (const c of state.cells) c.mirrorFrom(state.layer);
}

// announceCharts tells the server every chart on screen, so each gets its
// live candles. Companions load at their own pace, so the calls are gathered.
let announceTimer = 0;
function announceCharts() {
  clearTimeout(announceTimer);
  announceTimer = setTimeout(() => {
    if (!state.symbol) return;
    const charts = [{ symbol: state.symbol, interval: state.interval },
      ...state.cells.filter((c) => c.symbol).map((c) => ({ symbol: c.symbol, interval: c.interval }))];
    post("/api/chart/active", { charts }).catch(() => {});
    saveCells();
  }, 120);
}

// swapWithMain makes a companion the main chart: the two exchange instrument
// and timeframe, so the tools act on what was the companion's view.
async function swapWithMain(cell) {
  if (!cell.symbol) return;
  const was = { symbol: state.symbol, interval: state.interval };
  const to = { symbol: cell.symbol, interval: cell.interval };
  cell.symbol = was.symbol; // so following the main chart does not reload it twice
  await loadSymbol(to.symbol, to.interval);
  await cell.load(was.symbol, was.interval);
  cellHooks.picked(cell); // its colour's other charts come along
  toast(`${ticker(to.symbol)} ${to.interval} ana grafikte`);
}

// syncCrosshairFrom shows a companion's crosshair moment on the main chart
// and the other companions.
function syncCrosshairFrom(source, time, price) {
  if (!state.syncCross) return;
  if (time === null) state.chart.clearCrosshairPosition();
  else if (state.candles.length) {
    const bar = state.candles[indexAtOrBefore(time)];
    const same = source.symbol === state.symbol && Number.isFinite(price);
    state.chart.setCrosshairPosition(same ? price : bar.close, bar.time, state.main);
  }
  for (const c of state.cells) if (c !== source) c.showCrosshair(time, c.symbol === source.symbol ? price : null);
}

// Time sync: the companions keep their right edge where the main chart's is —
// at the present while it is there, at the same moment when it is scrolled
// back. One frame at most, however fast the scroll.
let followFrame = 0;
function followSoon() {
  if (followFrame || !state.syncTime || !state.cells.length || state.placing) return;
  followFrame = requestAnimationFrame(() => { followFrame = 0; followCells(); });
}

function mainRightEdge() {
  const r = state.chart.timeScale().getVisibleLogicalRange();
  const n = state.candles.length;
  if (!r || !n) return null;
  const live = r.to >= n - 3;
  const i = Math.max(0, Math.min(n - 1, Math.floor(r.to)));
  return { time: state.candles[i].time, live };
}

function followCells() {
  const edge = mainRightEdge();
  if (!edge) return;
  for (const c of state.cells) if (c.symbol === state.symbol || !c.linked) guard(() => c.follow(edge.time, edge.live))();
}

// followCell lines a freshly loaded companion up with the main chart.
function followCell() {
  if (state.syncTime) followSoon();
}

function openLayoutMenu(anchor) {
  closeMenu();
  const icon = (name) => el("span", { class: `lay-ico lay-${name}` }, Array.from({ length: LAYOUTS[name].cells + 1 }, () => el("i")));
  const toggle = (label, key, prop) => el("label", { class: "lay-opt" }, [
    el("input", {
      type: "checkbox", checked: state[prop] ? "checked" : null,
      onchange: (ev) => {
        state[prop] = ev.target.checked;
        try { localStorage.setItem(key, ev.target.checked ? "1" : "0"); } catch { /* a preference */ }
        if (prop === "syncTime" && state[prop]) followCells();
        if (prop === "syncCross" && !state[prop]) for (const c of state.cells) c.showCrosshair(null);
      },
    }),
    el("span", { text: label }),
  ]);
  const menu = el("div", { class: "rail-menu draw-ctx lay-menu" }, [
    el("div", { class: "grp", text: "Grafik düzeni" }),
    ...Object.entries(LAYOUTS).map(([name, l]) => el("button", {
      type: "button", class: state.layout === name ? "on" : "",
      onclick: () => { closeMenu(); applyLayout(name); },
    }, [icon(name), el("span", { text: l.name })])),
    el("div", { class: "menu-sep" }),
    toggle("İmleç eşitle", "sync-cross", "syncCross"),
    toggle("Zaman eşitle (sağ kenar)", "sync-time", "syncTime"),
    el("div", { class: "lay-note muted", text: "Yan grafiğin başlığındaki renk noktası: mavi ana grafiği izler, aynı renktekiler aynı sembolü gösterir. ⤢ ya da başlığa çift tık: o grafiği ana grafik yapar." }),
  ]);
  document.body.append(menu);
  placeMenu(menu, anchor, 4);
  openMenu = menu;
  setTimeout(() => document.addEventListener("pointerdown", closeOnOutside, true), 0);
}

/* ── theme refresh ──────────────────────────────────────────────────── */

export function refreshChartTheme() {
  if (!state.chart) return;
  state.chart.applyOptions(chartOptions());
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
  if (!state.layer || state.layer.space === space) return;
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

const leaveSnapshot = guard(async () => {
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
  host.replaceChildren(
    el("span", { class: "snap-dot" }),
    el("span", { text: "Kayıtlı görünüm" }),
    snap.name ? el("b", { text: snap.name }) : null,
    date ? el("span", { class: "muted", text: date }) : null,
    el("button", { type: "button", class: "snap-leave", text: "Canlı çizimlere dön", onclick: leaveSnapshot }),
  );
}
