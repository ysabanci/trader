// chartGO: the detector's chart.
//
// It shows the same candles as the live chart and the levels the server found
// on them — previous day and week extremes, and the Asian session's range. The
// objects live in their own drawing space, so this chart and the one drawn on
// by hand can be compared without either one editing the other.
//
// Read-only by design. Nothing here is placed by a person, so there are no
// tools, no selection and no undo: what you do here is look, and then go back
// to the live chart and draw your own conclusion.

import { $, el, api, post, toast, guard, ticker, css } from "./core.js";
import { DrawingLayer } from "./drawings.js";

const LWC = window.LightweightCharts;

// The detector measures on 15 minutes; showing the same bars means a level and
// the wick that swept it line up instead of nearly lining up.
const INTERVAL = "15m";
const DAYS = 14;

const state = {
  chart: null,
  series: null,
  layer: null,
  symbol: "",
  levels: [],
};

/* ── construction ───────────────────────────────────────────────────── */

function options() {
  return {
    layout: {
      background: { type: "solid", color: css("--surface-1") },
      textColor: css("--text-muted"),
      fontFamily: "ui-monospace, SF Mono, Menlo, monospace",
      fontSize: 11,
      attributionLogo: false,
    },
    grid: {
      vertLines: { color: css("--grid") },
      horzLines: { color: css("--grid") },
    },
    crosshair: { mode: LWC.CrosshairMode.Normal },
    rightPriceScale: { borderColor: css("--border"), scaleMargins: { top: 0.1, bottom: 0.1 } },
    timeScale: {
      borderColor: css("--border"),
      timeVisible: true,
      secondsVisible: false,
      rightOffset: 6,
      barSpacing: 6,
    },
  };
}

function build() {
  if (state.chart) return;
  const host = $("#go-host");
  state.chart = LWC.createChart(host, options());
  state.series = state.chart.addCandlestickSeries({
    upColor: css("--up"), downColor: css("--down"),
    borderUpColor: css("--up"), borderDownColor: css("--down"),
    wickUpColor: css("--up"), wickDownColor: css("--down"),
  });

  state.layer = new DrawingLayer({
    canvas: $("#go-layer"),
    stage: $("#go-stage"),
    chart: state.chart,
    series: state.series,
    space: "go",
  });
  // Nothing on this chart was placed by hand, so nothing on it should be
  // draggable. Locking says that plainly rather than letting a stray drag move
  // a level and leave the reading quietly wrong.
  state.layer.locked = true;

  new ResizeObserver(() => {
    const r = host.getBoundingClientRect();
    if (!r.width || !r.height) return;
    state.chart.applyOptions({ width: r.width, height: r.height });
    state.layer.resize();
  }).observe(host);
}

/* ── loading ────────────────────────────────────────────────────────── */

// openChartGo draws the detector's reading of a symbol. It is called with
// whatever the live chart is showing, so switching there and coming back here
// compares the same instrument.
export const openChartGo = guard(async (symbol) => {
  if (!symbol) {
    $("#go-note").textContent = "Önce canlı chart'ta bir sembol aç.";
    return;
  }
  build();
  state.symbol = symbol;
  $("#go-symbol").textContent = ` · ${ticker(symbol)} · ${INTERVAL}`;

  const q = new URLSearchParams({ symbol, interval: INTERVAL, days: String(DAYS) });
  const [candles, found] = await Promise.all([
    api(`/api/candles?${q}`),
    api(`/api/chartgo/levels?symbol=${encodeURIComponent(symbol)}`),
  ]);

  const bars = (candles.candles || candles || []).map((c) => ({
    time: Math.floor(new Date(c.time).getTime() / 1000),
    open: c.open, high: c.high, low: c.low, close: c.close,
  }));
  state.series.setData(bars);
  state.layer.priceDigits = digitsFor(bars.length ? bars[bars.length - 1].close : 0);
  state.layer.setData(bars, 15 * 60);

  state.levels = found.levels || [];
  await state.layer.setContext(found.symbol || symbol, INTERVAL);
  renderLevels();
  state.chart.timeScale().fitContent();
});

const digitsFor = (p) => (p >= 100 ? 2 : p >= 1 ? 4 : 6);

/* ── the reading, as a list ─────────────────────────────────────────── */

// The chart shows where the levels are; the list says what they are and which
// of them have already been taken. Both come from the same response, so the
// panel cannot describe a level the chart is not drawing.
function renderLevels() {
  const host = $("#go-levels");
  if (!state.levels.length) {
    host.replaceChildren(el("p", { class: "empty", text: "Seviye bulunamadı." }));
    return;
  }
  const rows = state.levels.map((l) => el("div", { class: "go-row" + (l.swept ? " taken" : "") }, [
    el("span", { class: "k", text: l.label }),
    el("span", { class: "v", text: fmt(l.price) }),
    el("span", {
      class: "s",
      text: l.swept ? `süpürüldü ${stamp(l.swept)}` : `${stamp(l.from)}'den beri`,
    }),
  ]));
  host.replaceChildren(
    el("div", { class: "go-side-head", text: "Bulunan seviyeler" }),
    ...rows,
    el("p", {
      class: "dlg-note",
      text: "Süpürüldü: fiyat seviyenin ötesine geçip mum içeri kapandı. " +
        "Sadece değmek sayılmaz.",
    }),
  );
}

const fmt = (v) => (typeof v === "number" ? v.toLocaleString("tr-TR", { maximumFractionDigits: 6 }) : "—");
const stamp = (iso) => (iso ? String(iso).slice(0, 16).replace("T", " ") : "");

/* ── rebuilding ─────────────────────────────────────────────────────── */

// The build is what writes into the drawings table. It is a button rather than
// something that happens on open, because writing to storage on a page view is
// a surprise: looking at a chart should not change what is saved.
$("#go-rebuild").addEventListener("click", guard(async () => {
  if (!state.symbol) return;
  const btn = $("#go-rebuild");
  btn.disabled = true;
  const was = btn.textContent;
  btn.textContent = "Oluşturuluyor…";
  try {
    const res = await post("/api/chartgo/build", { symbol: state.symbol });
    toast(`${res.written} seviye chartGO'ya yazıldı`);
    await openChartGo(state.symbol);
  } finally {
    btn.disabled = false;
    btn.textContent = was;
  }
}));
