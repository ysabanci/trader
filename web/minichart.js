// A companion chart in a multi-chart layout: the same instrument as the main
// chart on another timeframe (or, unlinked, another instrument), with its own
// indicators and history, showing the main chart's drawings.
//
// It is deliberately lighter than the main chart. The drawing rail, replay,
// alerts and the rest act on the main chart; a companion that needs them is
// made the main chart with one click (⤢), which swaps the two.
//
// Everything that belongs to chart.js — options, colours, timeframes, bar
// parsing — comes in through `env`, so the two modules do not import each
// other.

import { el, api, ticker, digitsFor, guard } from "./core.js";
import { DrawingLayer } from "./drawings.js";
import { IndicatorSet } from "./indicators.js";

const LWC = window.LightweightCharts;

// Link colours, Tradovate's idea: charts that wear the same colour show the
// same instrument. Blue is the main chart's own, so a blue companion follows
// it; orange and purple are groups of their own — a symbol typed into one
// moves the others of its colour; none is a chart on its own.
export const LINKS = [
  { id: "main", name: "Mavi — ana grafiği izler" },
  { id: "orange", name: "Turuncu — turuncular birlikte" },
  { id: "purple", name: "Mor — morlar birlikte" },
  { id: "", name: "Bağsız — kendi sembolü" },
];
const MARGIN = 40;            // bars left of the view that fetch the next page
const MAX_BARS = 150_000;

// candleColors dresses a cell's candles as the main chart's: the theme's
// bodies, outlines and wicks, and its last price.
function candleColors(c) {
  return {
    upColor: c.candleUp, downColor: c.candleDown,
    borderUpColor: c.edgeUp, borderDownColor: c.edgeDown,
    wickUpColor: c.edgeUp, wickDownColor: c.edgeDown,
    priceLineColor: c.last,
  };
}

export class MiniChart {
  // slot      1-based position after the main chart; keys its preferences
  // host      the grid cell to build in
  // env       {chartOptions, colors, tfSeconds, tfDays, tfHours, toBar,
  //            intervals(symbol), mainSymbol(), mainLayer(), scaleMode()}
  // link      its colour (LINKS): "main" follows the main chart, "" none
  // on        {activate(cell), announce(), crosshair(cell, time, price),
  //            relink(cell), pickLink(cell, anchor), picked(cell)}
  constructor({ slot, host, env, link = "main", on }) {
    this.slot = slot;
    this.env = env;
    this.on = on;
    this.link = LINKS.some((l) => l.id === link) ? link : "main";
    this.symbol = "";
    this.interval = "";
    this.candles = [];
    this.digits = 2;
    this.seq = 0;
    this.history = { done: false, loading: null, empty: 0, cursor: null };
    this.placing = false;
    this.build(host);
  }

  /* ── construction ──────────────────────────────────────────────── */

  build(host) {
    this.linkBtn = el("button", {
      type: "button", class: "ghost cell-link", "aria-haspopup": "menu",
      onclick: (ev) => this.on.pickLink(this, ev.currentTarget),
    });
    this.symInput = el("input", {
      type: "text", class: "cell-sym-input", spellcheck: "false", autocomplete: "off", "aria-label": "Sembol",
      onkeydown: (ev) => {
        if (ev.key === "Enter") {
          ev.preventDefault();
          const sym = ev.target.value.trim();
          guard(async () => { await this.load(sym, this.interval); this.on.picked(this); })();
          ev.target.blur();
        }
        if (ev.key === "Escape") { ev.target.value = ticker(this.symbol); ev.target.blur(); }
      },
    });
    this.symLabel = el("span", { class: "cell-sym" });
    this.tfSelect = el("select", {
      class: "cell-tf", "aria-label": "Periyot",
      onchange: (ev) => guard(() => this.load(this.symbol, ev.target.value))(),
    });
    this.legendMain = el("div", { class: "legend-main" });
    this.indLegend = el("div", { class: "ind-legend" });
    this.hostEl = el("div", { class: "chart-host" });
    this.canvas = el("canvas", { class: "draw-layer" });
    this.under = el("canvas", { class: "under-layer" });
    this.stage = el("div", { class: "chart-stage cell-stage" }, [
      this.under, this.hostEl, this.canvas, el("div", { class: "chart-legend" }, [this.legendMain, this.indLegend]),
    ]);
    this.root = el("div", { class: "chart-cell", "data-slot": String(this.slot) }, [
      el("div", { class: "cell-head", ondblclick: (ev) => { if (!ev.target.closest("input, select, button")) this.on.activate(this); } }, [
        this.linkBtn, this.symLabel, this.symInput, this.tfSelect,
        el("span", { class: "spacer" }),
        el("button", {
          type: "button", class: "ghost cell-ind", "data-ind-toggle": "", title: "Gösterge ekle",
          text: "ƒx", onclick: (ev) => this.ind.openSearch(ev.currentTarget),
        }),
        el("button", {
          type: "button", class: "ghost cell-main", title: "Ana grafik yap — çizim araçları burada çalışsın (başlığa çift tık)",
          text: "⤢", onclick: () => this.on.activate(this),
        }),
      ]),
      this.stage,
    ]);
    host.append(this.root);

    this.chart = LWC.createChart(this.hostEl, { ...this.env.chartOptions(), autoSize: true });
    this.main = this.chart.addSeries(LWC.CandlestickSeries, { ...candleColors(this.env.colors()), priceLineVisible: true, priceLineStyle: 1 });
    this.setScaleMode(this.env.scaleMode?.() || "normal");
    this.layer = new DrawingLayer({ canvas: this.canvas, under: this.under, stage: this.stage, chart: this.chart, series: this.main, interactive: false });
    this.ind = new IndicatorSet({
      chart: this.chart, stage: this.stage, legend: this.indLegend,
      bars: () => this.candles, digits: () => this.digits,
      store: `indicators.cell${this.slot}`,
      onLayout: (h) => this.layer.setPlotHeight(h),
    });
    this.ind.restore();

    this.chart.subscribeCrosshairMove((p) => {
      const bar = p.time && p.seriesData ? p.seriesData.get(this.main) : null;
      this.ind.setHover(bar ? p.time : null);
      this.renderLegend(bar);
      // Only a move made here is passed on: positions set by the sync come
      // back through this callback too, and echoing them would loop.
      if (p.sourceEvent) this.on.crosshair(this, bar ? p.time : null, bar && p.point ? this.main.coordinateToPrice(p.point.y) : null);
    });
    this.chart.timeScale().subscribeVisibleLogicalRangeChange(() => this.pageSoon());
    this.observer = new ResizeObserver(() => this.layer.resize());
    this.observer.observe(this.stage);
    this.renderHead();
  }

  destroy() {
    this.seq++;
    this.observer.disconnect();
    this.ind.observer.disconnect();
    for (const inst of this.ind.list) this.ind.unmount(inst);
    this.chart.remove();
    this.root.remove();
  }

  renderHead() {
    const l = LINKS.find((x) => x.id === this.link);
    this.linkBtn.replaceChildren(el("i", { class: `link-dot link-${this.link || "none"}` }));
    this.linkBtn.title = `Bağlantı rengi: ${l.name}. Değiştirmek için tıkla`;
    this.linkBtn.setAttribute("aria-label", `Bağlantı rengi: ${l.name}`);
    this.linkBtn.classList.toggle("on", this.link !== "");
    this.root.dataset.link = this.link || "none";
    this.symLabel.hidden = !this.linked;
    this.symInput.hidden = this.linked;
    this.symLabel.textContent = ticker(this.symbol);
    this.symInput.value = ticker(this.symbol);
  }

  // linked: whether it follows the main chart.
  get linked() { return this.link === "main"; }

  setLink(link) {
    if (link === this.link) return;
    this.link = link;
    this.renderHead();
    this.on.relink(this);
  }

  async fillIntervals() {
    const ivs = await this.env.intervals(this.symbol);
    if (!ivs.includes(this.interval)) this.interval = ivs.includes("1h") ? "1h" : ivs[0];
    this.tfSelect.replaceChildren(...ivs.map((iv) => el("option", { value: iv, text: iv, selected: iv === this.interval ? "selected" : null })));
  }

  /* ── data ──────────────────────────────────────────────────────── */

  async load(symbol, interval) {
    if (!symbol) return;
    const seq = ++this.seq;
    this.symbol = symbol;
    this.interval = interval || this.interval || "1h";
    await this.fillIntervals();
    if (seq !== this.seq) return;
    const q = new URLSearchParams({ symbol: this.symbol, interval: this.interval });
    const hours = this.env.tfHours[this.interval];
    if (hours) q.set("start", new Date(Date.now() - hours * 3600e3).toISOString());
    else q.set("days", String(this.env.tfDays[this.interval] || 365));
    const res = await api(`/api/candles?${q}`);
    if (seq !== this.seq) return;
    this.symbol = res.symbol;
    this.candles = (res.candles || []).map(this.env.toBar);
    this.history = { done: false, loading: null, empty: 0, cursor: null };
    if (this.candles.length) {
      this.digits = digitsFor(this.candles[this.candles.length - 1].close);
      this.main.applyOptions({ priceFormat: { type: "price", precision: this.digits, minMove: Math.pow(10, -this.digits) } });
    }
    this.placing = true;
    try {
      this.main.setData(this.candles);
      this.ind.recompute();
      this.chart.priceScale("right").applyOptions({ autoScale: true });
      const n = this.candles.length;
      const ts = this.chart.timeScale();
      if (n > 120) ts.setVisibleLogicalRange({ from: n - 120, to: n + 4 }); else ts.fitContent();
    } finally {
      this.placing = false;
    }
    this.layer.priceDigits = this.digits;
    this.layer.interval = this.interval;
    this.layer.setData(this.candles, this.env.tfSeconds[this.interval] || 60);
    await this.loadDrawings();
    this.renderHead();
    this.renderLegend();
    this.ind.values();
    this.on.announce();
  }

  // loadDrawings shows the main chart's objects when this is the same
  // instrument, and fetches the instrument's own otherwise.
  async loadDrawings() {
    const main = this.env.mainLayer();
    if (main && main.symbol === this.symbol) {
      this.layer.mirror(main);
      return;
    }
    this.layer.snapshot = null;
    this.layer.symbol = this.symbol;
    try { await this.layer.load(); } catch { /* drawings are a nicety here */ }
  }

  // mirrorFrom is called by the main chart after its objects changed.
  mirrorFrom(main) {
    if (main.symbol === this.symbol) this.layer.mirror(main);
  }

  pageSoon() {
    if (this.pageTimer || this.placing) return;
    this.pageTimer = setTimeout(() => {
      this.pageTimer = 0;
      const r = this.chart.timeScale().getVisibleLogicalRange();
      if (r && r.from < MARGIN) this.loadOlder();
    }, 100);
  }

  // loadOlder fetches the page before the oldest bar — or back to `start` —
  // and puts it in front without moving the view.
  loadOlder(start) {
    const h = this.history;
    if (h.loading) return h.loading;
    if (h.done || !this.candles.length || this.candles.length >= MAX_BARS) return Promise.resolve(false);
    const seq = this.seq;
    const first = this.candles[0].time;
    const end = start ? first : (h.cursor ?? first);
    const hours = this.env.tfHours[this.interval];
    const from = start ?? end - (hours ? hours * 3600 : (this.env.tfDays[this.interval] || 365) * 86400);
    const q = new URLSearchParams({
      symbol: this.symbol, interval: this.interval,
      start: new Date(from * 1000).toISOString(), end: new Date(end * 1000).toISOString(),
    });
    h.loading = (async () => {
      try {
        const res = await api(`/api/candles?${q}`);
        if (seq !== this.seq || this.candles[0]?.time !== first) return false;
        const older = (res.candles || []).map(this.env.toBar).filter((b) => b.time < first);
        if (!older.length) {
          h.empty++;
          h.cursor = from;
          if (start || h.empty >= 2) h.done = true;
          return false;
        }
        h.empty = 0;
        h.cursor = null;
        const ts = this.chart.timeScale();
        const r = ts.getVisibleLogicalRange();
        this.placing = true;
        try {
          this.candles = older.concat(this.candles);
          this.main.setData(this.candles);
          this.ind.recompute();
          this.layer.setData(this.candles, this.env.tfSeconds[this.interval] || 60);
          if (r) ts.setVisibleLogicalRange({ from: r.from + older.length, to: r.to + older.length });
        } finally {
          this.placing = false;
        }
        return true;
      } catch {
        return false;
      } finally {
        h.loading = null;
      }
    })();
    return h.loading;
  }

  /* ── live ──────────────────────────────────────────────────────── */

  onBar(bar) {
    if (bar.symbol !== this.symbol || bar.interval !== this.interval || !this.candles.length) return;
    const b = this.env.toBar(bar);
    const last = this.candles[this.candles.length - 1];
    if (last.time === b.time) this.candles[this.candles.length - 1] = b;
    else if (b.time > last.time) this.candles.push(b);
    else return;
    this.main.update(b);
    this.ind.updateLast();
    this.layer.syncTimes();
    if (!this.hovering) this.renderLegend();
  }

  /* ── following the main chart ──────────────────────────────────── */

  indexAtOrBefore(t) {
    const c = this.candles;
    if (!c.length || t <= c[0].time) return 0;
    let lo = 0, hi = c.length - 1;
    while (lo < hi) {
      const mid = (lo + hi + 1) >> 1;
      if (c[mid].time <= t) lo = mid; else hi = mid - 1;
    }
    return lo;
  }

  // showCrosshair puts this chart's crosshair on the bar holding time t — on a
  // higher timeframe, the bar the moment falls in.
  // The legend reads that bar too, as it would under a pointer of its own.
  showCrosshair(t, price) {
    if (t === null || !this.candles.length) {
      this.chart.clearCrosshairPosition();
      this.ind.setHover(null);
      this.renderLegend();
      return;
    }
    const bar = this.candles[this.indexAtOrBefore(t)];
    this.chart.setCrosshairPosition(Number.isFinite(price) ? price : bar.close, bar.time, this.main);
    this.ind.setHover(bar.time);
    this.renderLegend(bar);
  }

  // follow keeps the right edge of this chart at the main chart's right edge:
  // the present when the main chart is at the present, the same moment when
  // it has been scrolled back. The width in bars is this chart's own.
  async follow(rightTime, live) {
    const n = this.candles.length;
    if (!n) return;
    const ts = this.chart.timeScale();
    const r = ts.getVisibleLogicalRange();
    const width = r ? r.to - r.from : 120;
    if (live) {
      ts.setVisibleLogicalRange({ from: n - 1 + 4 - width, to: n - 1 + 4 });
      return;
    }
    if (rightTime < this.candles[0].time && !this.history.done) {
      const sec = this.env.tfSeconds[this.interval] || 60;
      await this.loadOlder(rightTime - width * sec);
    }
    // The edge half a bar past the one holding the moment: that bar is the
    // last fully shown, and the next one, which starts after it, is not.
    const i = this.indexAtOrBefore(rightTime);
    this.chart.timeScale().setVisibleLogicalRange({ from: i + 0.5 - width, to: i + 0.5 });
  }

  /* ── legend ────────────────────────────────────────────────────── */

  renderLegend(bar = null) {
    this.hovering = !!bar;
    if (!bar) bar = this.candles[this.candles.length - 1];
    if (!bar) { this.legendMain.replaceChildren(); return; }
    const f = (v) => (Number.isFinite(v)
      ? v.toLocaleString("en-US", { minimumFractionDigits: this.digits, maximumFractionDigits: this.digits })
      : "—");
    const cls = bar.close >= bar.open ? "pos" : "neg";
    this.legendMain.replaceChildren(el("div", { class: `row ${cls}` }, [
      el("span", { text: `A ${f(bar.open)}` }),
      el("span", { text: `Y ${f(bar.high)}` }),
      el("span", { text: `D ${f(bar.low)}` }),
      el("span", { text: `K ${f(bar.close)}` }),
    ]));
  }

  // setScaleMode follows the main chart's price scale: plain, log or percent.
  setScaleMode(mode) {
    const m = LWC.PriceScaleMode;
    this.chart.priceScale("right").applyOptions({
      mode: mode === "log" ? m.Logarithmic : mode === "pct" ? m.Percentage : m.Normal,
    });
    this.layer?.redraw();
  }

  refreshTheme() {
    this.chart.applyOptions(this.env.chartOptions());
    this.main.applyOptions(candleColors(this.env.colors()));
    this.ind.remount();
    this.layer.redraw();
  }
}

