// Trader panel: backtest and portfolio views over the local Go API.
// Charts are drawn on canvas with no external libraries, so the panel works
// fully offline once the page is loaded.

/* ── helpers ─────────────────────────────────────────────────────────── */

const $ = (sel, root = document) => root.querySelector(sel);
const $$ = (sel, root = document) => [...root.querySelectorAll(sel)];

const nf = (min, max) => new Intl.NumberFormat("tr-TR", { minimumFractionDigits: min, maximumFractionDigits: max });
const num2 = nf(2, 2);
const num0 = nf(0, 0);

// Prices span BTC at 60000 and forex at 1.0834, so pick decimals by magnitude.
function price(v) {
  if (v == null || !isFinite(v)) return "—";
  const a = Math.abs(v);
  if (a === 0) return "0";
  if (a >= 1000) return num2.format(v);
  if (a >= 1) return nf(2, 4).format(v);
  if (a >= 0.01) return nf(4, 6).format(v);
  return nf(6, 8).format(v);
}
// The API sends null for values JSON cannot carry (NaN, ±Inf), so guard both.
const ok = (v) => v != null && isFinite(v);
const money = (v) => (ok(v) ? num2.format(v) : "—");
const pct = (v) => (ok(v) ? `${v >= 0 ? "+" : ""}${num2.format(v)}%` : "—");
const qty = (v) => (ok(v) ? nf(0, 8).format(v) : "—");
const signClass = (v) => (v > 0 ? "pos" : v < 0 ? "neg" : "");

const dtf = new Intl.DateTimeFormat("tr-TR", { year: "numeric", month: "2-digit", day: "2-digit" });
const dtfFull = new Intl.DateTimeFormat("tr-TR", { dateStyle: "short", timeStyle: "short" });
const day = (t) => dtf.format(new Date(t));
const stamp = (t) => dtfFull.format(new Date(t));

function css(name) {
  return getComputedStyle(document.documentElement).getPropertyValue(name).trim();
}

function el(tag, attrs = {}, children = []) {
  const node = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (k === "class") node.className = v;
    else if (k === "html") node.innerHTML = v;
    else if (k === "text") node.textContent = v;
    else if (v !== null && v !== undefined) node.setAttribute(k, v);
  }
  for (const c of [].concat(children)) node.append(c);
  return node;
}

async function api(path, opts = {}) {
  const res = await fetch(path, {
    ...opts,
    headers: opts.body ? { "Content-Type": "application/json" } : undefined,
  });
  const text = await res.text();
  let data = null;
  try { data = text ? JSON.parse(text) : null; } catch { /* non-JSON error body */ }
  if (!res.ok) throw new Error(data?.error || text || `HTTP ${res.status}`);
  return data;
}

/* ── table rendering ─────────────────────────────────────────────────── */

// cols: [{key, label, cell(row) -> string|Node, cls(row) -> string}]
function renderTable(host, cols, rows, emptyText) {
  host.replaceChildren();
  if (!rows.length) {
    host.append(el("p", { class: "empty", text: emptyText }));
    return;
  }
  const thead = el("thead", {}, el("tr", {}, cols.map((c) => el("th", { text: c.label }))));
  const tbody = el("tbody", {}, rows.map((r) => el("tr", {}, cols.map((c) => {
    const v = c.cell(r);
    return el("td", { class: c.cls ? c.cls(r) : null }, typeof v === "string" ? document.createTextNode(v) : v);
  }))));
  host.append(el("table", {}, [thead, tbody]));
}

/* ── chart engine ────────────────────────────────────────────────────── */

const PAD = { top: 14, right: 14, bottom: 26, left: 66 };

// niceTicks returns ~count round values covering [lo, hi].
function niceTicks(lo, hi, count = 5) {
  if (!(hi > lo)) return [lo];
  const raw = (hi - lo) / count;
  const mag = Math.pow(10, Math.floor(Math.log10(raw)));
  const norm = raw / mag;
  const step = (norm >= 5 ? 10 : norm >= 2 ? 5 : norm >= 1 ? 2 : 1) * mag;
  const out = [];
  for (let v = Math.ceil(lo / step) * step; v <= hi + step * 1e-9; v += step) out.push(v);
  return out;
}

class Chart {
  constructor(canvas, tip) {
    this.canvas = canvas;
    this.tip = tip;
    this.ctx = canvas.getContext("2d");
    this.spec = null;
    this.hover = -1;

    this.ro = new ResizeObserver(() => this.draw());
    this.ro.observe(canvas);
    matchMedia("(prefers-color-scheme: dark)").addEventListener("change", () => this.draw());

    canvas.addEventListener("pointermove", (e) => this.onMove(e));
    canvas.addEventListener("pointerleave", () => { this.hover = -1; this.tip.hidden = true; this.draw(); });
  }

  // spec: {type:'line'|'candle', points, series:[{key,color,label}], yFormat, tooltip(i)}
  setSpec(spec) { this.spec = spec; this.hover = -1; this.tip.hidden = true; this.draw(); }

  layout() {
    const r = this.canvas.getBoundingClientRect();
    return { w: r.width, h: r.height, x0: PAD.left, x1: r.width - PAD.right, y0: PAD.top, y1: r.height - PAD.bottom };
  }

  // xAt places bar i at the centre of its slot, so candles and lines align.
  xAt(i, L) {
    const n = this.spec.points.length;
    const step = (L.x1 - L.x0) / Math.max(1, n);
    return L.x0 + step * (i + 0.5);
  }

  indexAt(px, L) {
    const n = this.spec.points.length;
    const step = (L.x1 - L.x0) / Math.max(1, n);
    return Math.max(0, Math.min(n - 1, Math.floor((px - L.x0) / step)));
  }

  domain() {
    const { type, points, series } = this.spec;
    let lo = Infinity, hi = -Infinity;
    for (const p of points) {
      if (type === "candle") { lo = Math.min(lo, p.low); hi = Math.max(hi, p.high); }
      else for (const s of series) {
        const v = p[s.key];
        if (isFinite(v)) { lo = Math.min(lo, v); hi = Math.max(hi, v); }
      }
    }
    if (!isFinite(lo) || !isFinite(hi)) return [0, 1];
    if (lo === hi) { lo -= 1; hi += 1; }
    const pad = (hi - lo) * 0.06;
    return [lo - pad, hi + pad];
  }

  onMove(e) {
    if (!this.spec?.points.length) return;
    const rect = this.canvas.getBoundingClientRect();
    const L = this.layout();
    const x = e.clientX - rect.left;
    this.hover = this.indexAt(x, L);
    this.draw();
    this.showTip(x, e.clientY - rect.top, L);
  }

  showTip(x, y, L) {
    const html = this.spec.tooltip(this.hover);
    if (!html) { this.tip.hidden = true; return; }
    this.tip.innerHTML = html;
    this.tip.hidden = false;
    const box = this.tip.getBoundingClientRect();
    let left = x + 14;
    if (left + box.width > L.w - 4) left = x - box.width - 14;
    this.tip.style.left = `${Math.max(4, left)}px`;
    this.tip.style.top = `${Math.min(Math.max(4, y - box.height / 2), L.h - box.height - 4)}px`;
  }

  draw() {
    const spec = this.spec;
    const ctx = this.ctx;
    const L = this.layout();
    if (!L.w || !L.h) return;

    const dpr = window.devicePixelRatio || 1;
    this.canvas.width = Math.round(L.w * dpr);
    this.canvas.height = Math.round(L.h * dpr);
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, L.w, L.h);
    if (!spec || !spec.points.length) return;

    const C = {
      grid: css("--grid"), text: css("--text-muted"), surface: css("--surface-1"),
      up: css("--up"), down: css("--down"), strong: css("--border-strong"),
    };
    const [lo, hi] = this.domain();
    const yAt = (v) => L.y1 - ((v - lo) / (hi - lo)) * (L.y1 - L.y0);

    // Recessive grid + y labels.
    ctx.font = "11px ui-sans-serif, -apple-system, sans-serif";
    ctx.textBaseline = "middle";
    ctx.lineWidth = 1;
    for (const t of niceTicks(lo, hi, 5)) {
      const y = Math.round(yAt(t)) + 0.5;
      ctx.strokeStyle = C.grid;
      ctx.beginPath(); ctx.moveTo(L.x0, y); ctx.lineTo(L.x1, y); ctx.stroke();
      ctx.fillStyle = C.text;
      ctx.textAlign = "right";
      ctx.fillText(spec.yFormat(t), L.x0 - 8, y);
    }

    // X labels, thinned to avoid collisions.
    const n = spec.points.length;
    const every = Math.max(1, Math.ceil(n / Math.max(2, Math.floor(L.w / 110))));
    ctx.textAlign = "center";
    ctx.fillStyle = C.text;
    for (let i = 0; i < n; i += every) {
      const x = this.xAt(i, L);
      if (x > L.x1 - 20) break;
      ctx.fillText(day(spec.points[i].time), x, L.y1 + 13);
    }

    if (spec.type === "candle") this.drawCandles(ctx, L, yAt, C);
    else this.drawLines(ctx, L, yAt);

    this.drawMarkers(ctx, L, yAt, C);

    // Crosshair sits above the marks but below nothing else.
    if (this.hover >= 0 && this.hover < n) {
      const x = Math.round(this.xAt(this.hover, L)) + 0.5;
      ctx.strokeStyle = C.strong;
      ctx.setLineDash([3, 3]);
      ctx.beginPath(); ctx.moveTo(x, L.y0); ctx.lineTo(x, L.y1); ctx.stroke();
      ctx.setLineDash([]);
      if (spec.type === "line") {
        for (const s of spec.series) {
          const v = spec.points[this.hover][s.key];
          if (!isFinite(v)) continue;
          ctx.fillStyle = css(s.color);
          ctx.strokeStyle = C.surface;
          ctx.lineWidth = 2;
          ctx.beginPath(); ctx.arc(x, yAt(v), 4.5, 0, Math.PI * 2); ctx.fill(); ctx.stroke();
        }
      }
    }
  }

  drawLines(ctx, L, yAt) {
    ctx.lineWidth = 2;
    ctx.lineJoin = "round";
    ctx.lineCap = "round";
    for (const s of this.spec.series) {
      ctx.strokeStyle = css(s.color);
      ctx.beginPath();
      let started = false;
      this.spec.points.forEach((p, i) => {
        const v = p[s.key];
        if (!isFinite(v)) { started = false; return; }
        const x = this.xAt(i, L), y = yAt(v);
        if (started) ctx.lineTo(x, y);
        else { ctx.moveTo(x, y); started = true; }
      });
      ctx.stroke();
    }
  }

  drawCandles(ctx, L, yAt, C) {
    const n = this.spec.points.length;
    const slot = (L.x1 - L.x0) / Math.max(1, n);
    const body = Math.max(1, Math.min(14, slot - 2)); // 2px surface gap between bars
    this.spec.points.forEach((p, i) => {
      const x = this.xAt(i, L);
      const color = p.close >= p.open ? C.up : C.down;
      ctx.strokeStyle = color;
      ctx.fillStyle = color;
      ctx.lineWidth = 1;
      const xc = Math.round(x) + 0.5;
      ctx.beginPath(); ctx.moveTo(xc, yAt(p.high)); ctx.lineTo(xc, yAt(p.low)); ctx.stroke();
      const yo = yAt(p.open), yc = yAt(p.close);
      ctx.fillRect(x - body / 2, Math.min(yo, yc), body, Math.max(1, Math.abs(yc - yo)));
    });
  }

  drawMarkers(ctx, L, yAt, C) {
    for (const m of this.spec.markers || []) {
      if (m.index < 0 || m.index >= this.spec.points.length) continue;
      const x = this.xAt(m.index, L);
      const up = m.dir === "up";
      const y = yAt(m.value) + (up ? 12 : -12);
      const s = 5.5; // ≥8px overall marker
      ctx.beginPath();
      if (up) { ctx.moveTo(x, y - s); ctx.lineTo(x + s, y + s); ctx.lineTo(x - s, y + s); }
      else { ctx.moveTo(x, y + s); ctx.lineTo(x + s, y - s); ctx.lineTo(x - s, y - s); }
      ctx.closePath();
      ctx.fillStyle = css(m.color);
      ctx.fill();
      ctx.lineWidth = 2;             // surface ring keeps overlapping marks readable
      ctx.strokeStyle = C.surface;
      ctx.stroke();
    }
  }
}

function legend(host, items) {
  host.replaceChildren(...items.map((it) =>
    el("span", { class: "item" }, [
      el("span", { class: `swatch ${it.line ? "line" : ""}`, style: `background:${css(it.color)}` }),
      document.createTextNode(it.label),
    ])));
}

/* ── theme ───────────────────────────────────────────────────────────── */

const savedTheme = localStorage.getItem("trader-theme");
if (savedTheme) document.documentElement.dataset.theme = savedTheme;
$("#theme-toggle").addEventListener("click", () => {
  const dark = document.documentElement.dataset.theme
    ? document.documentElement.dataset.theme === "dark"
    : matchMedia("(prefers-color-scheme: dark)").matches;
  const next = dark ? "light" : "dark";
  document.documentElement.dataset.theme = next;
  localStorage.setItem("trader-theme", next);
  charts.forEach((c) => c.draw());
  refreshLegends();
  if (state.portfolio) renderAllocation(state.portfolio);
});

/* ── tabs ────────────────────────────────────────────────────────────── */

$$(".tab").forEach((tab) => tab.addEventListener("click", () => {
  $$(".tab").forEach((t) => t.setAttribute("aria-selected", String(t === tab)));
  $("#view-backtest").hidden = tab.dataset.view !== "backtest";
  $("#view-portfolio").hidden = tab.dataset.view !== "portfolio";
  if (tab.dataset.view === "portfolio") loadPortfolio().catch(showPortfolioError);
  charts.forEach((c) => c.draw());
}));

$$("[data-table-toggle]").forEach((btn) => btn.addEventListener("click", () => {
  const host = $(`#${btn.dataset.tableToggle}-table`);
  host.hidden = !host.hidden;
  btn.textContent = host.hidden ? "Tablo" : "Grafik";
}));

/* ── state ───────────────────────────────────────────────────────────── */

const state = { meta: null, result: null, portfolio: null };
const eqChart = new Chart($("#eq-chart"), $("#eq-tip"));
const pxChart = new Chart($("#px-chart"), $("#px-tip"));
const charts = [eqChart, pxChart];

function refreshLegends() {
  if (!state.result) return;
  legend($("#eq-legend"), [
    { label: "Strateji", color: "--series-1", line: true },
    { label: "Al ve tut", color: "--series-2", line: true },
  ]);
  legend($("#px-legend"), [
    { label: "Yükselen bar", color: "--up" },
    { label: "Düşen bar", color: "--down" },
  ]);
}

/* ── backtest view ───────────────────────────────────────────────────── */

async function loadMeta() {
  state.meta = await api("/api/meta");

  $("#symbol-list").replaceChildren(...state.meta.examples.map((e) =>
    el("option", { value: e.symbol, label: e.label })));

  setIntervals(state.meta.intervals, "1d");
  $("#bt-symbol").addEventListener("change", syncIntervals);
  syncIntervals();

  const stSel = $("#bt-strategy");
  stSel.replaceChildren(...state.meta.strategies.map((s) => el("option", { value: s.key, text: s.label })));
  stSel.value = "sma_cross";
  stSel.addEventListener("change", renderParams);
  renderParams();
}

// setIntervals rebuilds the bar-size menu, keeping the current choice when the
// new provider still offers it.
function setIntervals(list, fallback) {
  const sel = $("#bt-interval");
  const wanted = sel.value || fallback;
  sel.replaceChildren(...list.map((i) => el("option", { value: i, text: i })));
  sel.value = list.includes(wanted) ? wanted : (list.includes(fallback) ? fallback : list[0]);
}

// syncIntervals asks the server which provider owns the typed symbol and offers
// only the bar sizes that provider actually serves — Yahoo has no 4h bar, and
// letting the menu offer one only produces a failed request.
async function syncIntervals() {
  const symbol = $("#bt-symbol").value.trim();
  const hint = $("#bt-symbol-hint");
  if (!symbol) return;
  try {
    const info = await api(`/api/resolve?symbol=${encodeURIComponent(symbol)}`);
    setIntervals(info.intervals, "1d");
    hint.textContent = `${info.symbol} · sağlayıcı: ${info.provider}`;
  } catch {
    // Half-typed symbols fail constantly; keep the full list and stay quiet.
    setIntervals(state.meta.intervals, "1d");
    hint.textContent = "Kripto doğrudan (BTCUSDT), diğerleri yahoo: önekiyle";
  }
}

function currentStrategy() {
  return state.meta.strategies.find((s) => s.key === $("#bt-strategy").value);
}

function renderParams() {
  const s = currentStrategy();
  $("#bt-strategy-desc").textContent = s?.desc || "";
  $("#bt-params").replaceChildren(...(s?.params || []).map((p) =>
    el("div", { class: "field" }, [
      el("label", { for: `p-${p.name}`, text: p.label }),
      el("input", {
        id: `p-${p.name}`, type: "number", value: p.default,
        min: p.min, max: p.max, step: p.step || 1, "data-param": p.name,
      }),
    ])));
}

function collectParams() {
  const out = {};
  for (const input of $$("[data-param]")) {
    const v = Number(input.value);
    if (isFinite(v)) out[input.dataset.param] = v;
  }
  return out;
}

$("#bt-form").addEventListener("submit", async (e) => {
  e.preventDefault();
  const btn = $("#bt-run"), status = $("#bt-status");
  btn.disabled = true;
  status.className = "status";
  status.textContent = "Veri indiriliyor ve simülasyon çalışıyor…";
  try {
    const res = await api("/api/backtest", {
      method: "POST",
      body: JSON.stringify({
        symbol: $("#bt-symbol").value.trim(),
        interval: $("#bt-interval").value,
        days: Number($("#bt-days").value) || 730,
        strategy: $("#bt-strategy").value,
        params: collectParams(),
        initialCash: Number($("#bt-cash").value) || 10000,
        feeBps: Number($("#bt-fee").value) || 0,
        slippageBps: Number($("#bt-slip").value) || 0,
        allowShort: $("#bt-short").checked,
      }),
    });
    state.result = res;
    renderResult(res);
    status.textContent = `${res.metrics.bars} bar simüle edildi.`;
  } catch (err) {
    status.className = "status error";
    status.textContent = err.message;
  } finally {
    btn.disabled = false;
  }
});

function renderResult(res) {
  $("#bt-results").hidden = false;
  const m = res.metrics;
  const cash = res.config.initialCash;

  $("#eq-title").textContent = `Sermaye eğrisi — ${res.config.symbol} · ${res.config.interval}`;
  $("#eq-caption").textContent =
    `${day(m.startTime)} – ${day(m.endTime)} · başlangıç ${money(cash)} · komisyon ${res.config.feeBps} bps, kayma ${res.config.slippageBps} bps`;

  // Equity: strategy vs buy & hold. Two series, so a legend is always shown.
  const eqPoints = res.equity.map((p) => ({ time: p.time, strategy: p.equity, hold: p.buyHold }));
  eqChart.setSpec({
    type: "line",
    points: eqPoints,
    series: [{ key: "strategy", color: "--series-1" }, { key: "hold", color: "--series-2" }],
    yFormat: (v) => (Math.abs(v) >= 10000 ? num0.format(v) : num2.format(v)),
    tooltip: (i) => {
      const p = eqPoints[i];
      if (!p) return "";
      const row = (c, label, v) =>
        `<div class="t-row"><span><span class="dot" style="background:${css(c)}"></span>${label}</span><b>${money(v)}</b></div>`;
      return `<div class="t-head">${stamp(p.time)}</div>` +
        row("--series-1", "Strateji", p.strategy) +
        row("--series-2", "Al ve tut", p.hold);
    },
  });

  renderEquityTable(eqPoints);
  renderMetrics(m, res);
  renderPriceChart(res);
  renderBacktestTrades(res.trades);
  refreshLegends();
}

function renderEquityTable(points) {
  // Long series make an unusable table; sample it down to a readable size.
  const step = Math.max(1, Math.ceil(points.length / 300));
  const rows = points.filter((_, i) => i % step === 0 || i === points.length - 1);
  renderTable($("#eq-table"), [
    { label: "Tarih", cell: (r) => stamp(r.time) },
    { label: "Strateji", cell: (r) => money(r.strategy) },
    { label: "Al ve tut", cell: (r) => money(r.hold) },
  ], rows, "Veri yok.");
}

function stat(k, v, sub, cls) {
  return el("div", { class: "stat" }, [
    el("div", { class: "k", text: k }),
    el("div", { class: `v ${cls || ""}`, text: v }),
    sub ? el("div", { class: "s", text: sub }) : "",
  ]);
}

function renderMetrics(m, res) {
  // null means "no losing trade", which is an infinite factor, not missing data.
  const pf = m.profitFactor == null ? (m.trades > 0 ? "∞" : "—") : num2.format(m.profitFactor);
  $("#bt-metrics").replaceChildren(
    stat("Toplam getiri", pct(m.totalReturnPct), `al-tut ${pct(m.buyHoldPct)}`, signClass(m.totalReturnPct)),
    stat("Son sermaye", money(m.finalEquity), `başlangıç ${money(res.config.initialCash)}`),
    stat("Yıllık (CAGR)", pct(m.cagrPct), null, signClass(m.cagrPct)),
    stat("Maks. düşüş", `${m.maxDrawdownPct > 0 ? "-" : ""}${money(m.maxDrawdownPct)}%`, "zirveden dip",
      m.maxDrawdownPct > 0 ? "neg" : ""),
    stat("Sharpe", money(m.sharpe), `Sortino ${money(m.sortino)}`),
    stat("Yıllık oynaklık", `${money(m.volatilityPct)}%`, `piyasada %${num1(m.exposurePct)} süre`),
    stat("İşlem", num0.format(m.trades), `kazanan %${num1(m.winRatePct)}`),
    stat("Kâr faktörü", pf, `ort. kazanç ${money(m.avgWin)} / kayıp ${money(m.avgLoss)}`),
    stat("En iyi işlem", pct(m.bestTradePct), `en kötü ${pct(m.worstTradePct)}`, signClass(m.bestTradePct)),
    stat("Ödenen komisyon", money(m.feesPaid), `${num1(m.avgBarsInTrade)} bar ort. tutuş`),
  );
}
const num1 = (v) => (ok(v) ? nf(0, 1).format(v) : "—");

function renderPriceChart(res) {
  // Candles get unreadable past a few hundred bars; show the recent window.
  const MAX = 260;
  const offset = Math.max(0, res.candles.length - MAX);
  const candles = res.candles.slice(offset);
  // Trade markers outside this window are not drawn, so the caption has to say
  // the chart is a tail view rather than the whole run.
  $("#px-caption").textContent = offset > 0
    ? `Son ${candles.length} bar gösteriliyor (toplam ${res.candles.length}); bu pencerenin dışındaki işlem işaretleri görünmez. `
      + "Yükselen ve düşen barlar renkle ve gövde yönüyle ayrılır."
    : "Yükselen ve düşen barlar renkle ve gövde yönüyle ayrılır; üçgenler alım/satım anlarıdır.";
  const byTime = new Map(candles.map((c, i) => [new Date(c.time).getTime(), i]));

  const markers = [];
  for (const t of res.trades) {
    const inIdx = byTime.get(new Date(t.entryTime).getTime());
    const outIdx = byTime.get(new Date(t.exitTime).getTime());
    if (inIdx !== undefined) {
      markers.push({ index: inIdx, value: candles[inIdx].low, dir: "up", color: t.side === "long" ? "--up" : "--down" });
    }
    if (outIdx !== undefined) {
      markers.push({ index: outIdx, value: candles[outIdx].high, dir: "down", color: t.side === "long" ? "--down" : "--up" });
    }
  }

  pxChart.setSpec({
    type: "candle",
    points: candles.map((c) => ({ time: c.time, open: c.open, high: c.high, low: c.low, close: c.close })),
    series: [],
    markers,
    yFormat: price,
    tooltip: (i) => {
      const c = candles[i];
      if (!c) return "";
      const row = (l, v) => `<div class="t-row"><span>${l}</span><b>${price(v)}</b></div>`;
      return `<div class="t-head">${stamp(c.time)}</div>` +
        row("Açılış", c.open) + row("Yüksek", c.high) + row("Düşük", c.low) + row("Kapanış", c.close);
    },
  });
}

function renderBacktestTrades(trades) {
  $("#bt-trade-count").textContent = `${trades.length} tur işlem`;
  renderTable($("#bt-trades"), [
    { label: "Yön", cell: (t) => (t.side === "long" ? "Long" : "Short") },
    { label: "Giriş", cell: (t) => stamp(t.entryTime) },
    { label: "Çıkış", cell: (t) => stamp(t.exitTime) },
    { label: "Giriş fiyatı", cell: (t) => price(t.entryPrice) },
    { label: "Çıkış fiyatı", cell: (t) => price(t.exitPrice) },
    { label: "Miktar", cell: (t) => qty(t.qty) },
    { label: "K/Z", cell: (t) => money(t.pnl), cls: (t) => signClass(t.pnl) },
    { label: "Getiri", cell: (t) => pct(t.returnPct), cls: (t) => signClass(t.returnPct) },
    { label: "Bar", cell: (t) => num0.format(t.bars) },
  ], trades, "Strateji hiç işlem açmadı.");
}

/* ── portfolio view ──────────────────────────────────────────────────── */

$("#pf-form").addEventListener("submit", async (e) => {
  e.preventDefault();
  const status = $("#pf-status");
  status.className = "status";
  status.textContent = "Kaydediliyor…";
  try {
    const local = $("#pf-time").value;
    await api("/api/trades", {
      method: "POST",
      body: JSON.stringify({
        symbol: $("#pf-symbol").value.trim(),
        side: $("#pf-side").value,
        qty: Number($("#pf-qty").value),
        price: Number($("#pf-price").value),
        fee: Number($("#pf-fee").value) || 0,
        note: $("#pf-note").value.trim(),
        // datetime-local is wall time; send it as an instant.
        time: local ? new Date(local).toISOString() : "",
      }),
    });
    $("#pf-qty").value = "";
    $("#pf-price").value = "";
    $("#pf-note").value = "";
    status.textContent = "Eklendi.";
    await loadPortfolio();
  } catch (err) {
    status.className = "status error";
    status.textContent = err.message;
  }
});

function showPortfolioError(err) {
  const status = $("#pf-status");
  status.className = "status error";
  status.textContent = `Portföy yüklenemedi: ${err.message}`;
}

async function loadPortfolio() {
  const [summary, ledger] = await Promise.all([api("/api/portfolio"), api("/api/trades")]);
  state.portfolio = summary;
  renderPortfolio(summary);
  renderLedger(ledger);
}

function renderPortfolio(s) {
  $("#pf-summary").replaceChildren(
    stat("Piyasa değeri", money(s.marketValue), `maliyet ${money(s.costBasis)}`),
    stat("Gerçekleşmemiş K/Z", money(s.unrealizedPnl), null, signClass(s.unrealizedPnl)),
    stat("Gerçekleşmiş K/Z", money(s.realizedPnl), null, signClass(s.realizedPnl)),
    stat("Toplam K/Z", money(s.totalPnl), pct(s.totalPnlPct), signClass(s.totalPnl)),
    stat("Net yatırılan", money(s.netInvested), `komisyon ${money(s.fees)}`),
    stat("Pozisyon", num0.format(s.positions.length), `${s.closed.length} kapanmış`),
  );

  $("#pf-warnings").replaceChildren(...(s.warnings || []).map((w) => el("div", { class: "warn", text: `⚠ ${w}` })));

  renderTable($("#pf-positions"), [
    { label: "Sembol", cell: (p) => p.symbol },
    { label: "Miktar", cell: (p) => qty(p.qty) },
    { label: "Ort. maliyet", cell: (p) => price(p.avgCost) },
    { label: "Son fiyat", cell: (p) => price(p.lastPrice) },
    { label: "Maliyet", cell: (p) => money(p.costBasis) },
    { label: "Değer", cell: (p) => money(p.marketValue) },
    { label: "K/Z", cell: (p) => money(p.unrealizedPnl), cls: (p) => signClass(p.unrealizedPnl) },
    { label: "Getiri", cell: (p) => pct(p.unrealizedPct), cls: (p) => signClass(p.unrealizedPct) },
    { label: "Ağırlık", cell: (p) => `${num1(p.weightPct)}%` },
  ], s.positions, "Açık pozisyon yok. Yukarıdan bir işlem ekleyin.");

  renderTable($("#pf-closed"), [
    { label: "Sembol", cell: (p) => p.symbol },
    { label: "İşlem", cell: (p) => num0.format(p.trades) },
    { label: "Komisyon", cell: (p) => money(p.fees) },
    { label: "Gerçekleşmiş K/Z", cell: (p) => money(p.realizedPnl), cls: (p) => signClass(p.realizedPnl) },
  ], s.closed, "Kapanmış pozisyon yok.");

  renderAllocation(s);
}

// Allocation is a ranked magnitude comparison, so it is a bar chart, not a pie.
// Categorical hues are assigned in fixed slot order and never cycled: past the
// eighth position the rest folds into "Diğer".
function renderAllocation(s) {
  const host = $("#pf-alloc");
  const total = s.positions.reduce((a, p) => a + Math.abs(p.marketValue), 0);
  if (!total) {
    host.replaceChildren(el("p", { class: "empty", text: "Dağılım için açık pozisyon gerekiyor." }));
    $("#alloc-table").replaceChildren();
    return;
  }
  const ranked = [...s.positions].sort((a, b) => Math.abs(b.marketValue) - Math.abs(a.marketValue));
  const shown = ranked.slice(0, 7).map((p, i) => ({
    name: p.symbol, value: Math.abs(p.marketValue), color: `--series-${i + 1}`,
  }));
  const rest = ranked.slice(7);
  if (rest.length) {
    shown.push({
      name: `Diğer (${rest.length})`,
      value: rest.reduce((a, p) => a + Math.abs(p.marketValue), 0),
      color: "--series-8",
    });
  }
  const max = Math.max(...shown.map((r) => r.value));

  host.replaceChildren(...shown.map((r) => el("div", { class: "alloc-row" }, [
    el("span", { class: "name", text: r.name, title: r.name }),
    el("div", { class: "track" }, el("div", {
      class: "bar",
      style: `width:${(r.value / max) * 100}%;background:${css(r.color)}`,
    })),
    el("span", { class: "pct", text: `${num1((r.value / total) * 100)}%` }),
  ])));

  renderTable($("#alloc-table"), [
    { label: "Sembol", cell: (r) => r.name },
    { label: "Değer", cell: (r) => money(r.value) },
    { label: "Pay", cell: (r) => `${num1((r.value / total) * 100)}%` },
  ], shown, "Veri yok.");
}

function renderLedger(rows) {
  $("#pf-ledger-count").textContent = `${rows.length} kayıt`;
  const ordered = [...rows].reverse();
  renderTable($("#pf-ledger"), [
    { label: "Tarih", cell: (t) => stamp(t.time) },
    { label: "Sembol", cell: (t) => t.symbol },
    { label: "Yön", cell: (t) => el("span", { class: "badge", text: t.side === "buy" ? "Alım" : "Satım" }) },
    { label: "Miktar", cell: (t) => qty(t.qty) },
    { label: "Fiyat", cell: (t) => price(t.price) },
    { label: "Tutar", cell: (t) => money(t.qty * t.price) },
    { label: "Komisyon", cell: (t) => money(t.fee) },
    { label: "Not", cell: (t) => t.note || "—" },
    {
      label: "", cell: (t) => {
        const b = el("button", { class: "link", text: "sil" });
        b.addEventListener("click", async () => {
          if (!confirm(`${t.symbol} işlemi silinsin mi?`)) return;
          try {
            await api(`/api/trades/${t.id}`, { method: "DELETE" });
            await loadPortfolio();
          } catch (err) {
            showPortfolioError(err);
          }
        });
        return b;
      },
    },
  ], ordered, "Henüz işlem yok.");
}

/* ── boot ────────────────────────────────────────────────────────────── */

loadMeta().catch((err) => {
  $("#bt-status").className = "status error";
  $("#bt-status").textContent = `Sunucuya bağlanılamadı: ${err.message}`;
});
