// Several charts at once: the layout menu, the side charts and what
// follows the main one (symbol, crosshair, time). Split out of chart.js,
// which it shares the chart's state with.

import { $, el, guard, placeMenu, post, ticker, toast } from "./core.js";
import { LINKS, MiniChart } from "./minichart.js";
import { PHONE } from "./sidebar.js";
import { TF_DAYS, TF_HOURS, TF_SECONDS, chartOptions, indexAtOrBefore, intervalsFor, loadSymbol, seriesColors, state, toBar } from "./chart.js";
import { holdMenu, closeMenu } from "./popmenu.js";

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

// The tables are read when asked for, not here: this module loads before
// chart.js has made them (each imports the other).
const cellEnv = {
  chartOptions: () => chartOptions(),
  colors: () => seriesColors(),
  get tfSeconds() { return TF_SECONDS; },
  get tfDays() { return TF_DAYS; },
  get tfHours() { return TF_HOURS; },
  toBar,
  intervals: (symbol) => intervalsFor(symbol),
  mainLayer: () => state.layer,
  scaleMode: () => state.scaleMode || "normal",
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
  holdMenu(menu);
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

export function applyLayout(name) {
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
export function followMainSymbol() {
  state.cells.forEach((c, i) => {
    if (!c.linked) { c.mirrorFrom(state.layer); return; }
    if (c.symbol !== state.symbol || !c.candles.length) {
      guard(() => c.load(state.symbol, c.interval || defaultCellInterval(i + 1)))();
    } else {
      c.mirrorFrom(state.layer);
    }
  });
}

export function mirrorCells() {
  for (const c of state.cells) c.mirrorFrom(state.layer);
}

// announceCharts tells the server every chart on screen, so each gets its
// live candles. Companions load at their own pace, so the calls are gathered.
let announceTimer = 0;
export function announceCharts() {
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
export function followSoon() {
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

export function openLayoutMenu(anchor) {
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
  holdMenu(menu);
}
