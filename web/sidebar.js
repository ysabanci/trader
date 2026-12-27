// The panel at the chart's right: one pane at a time — the watchlist, the
// demo account, the alerts, the calendar — chosen on the rail at the window's
// edge, as Selcoin and TradingView keep them. Height is what a chart is short
// of and a wide screen has width to spare, so what used to sit under the chart
// or over it sits beside it. The rail's icon opens a pane, the same icon
// closes it and the chart takes the width back.

import { $, $$ } from "./core.js";

const KEY = "side.pane";
const PANES = ["watch", "demo", "alerts", "calendar"];
// A phone's alone (positions.js): a position, an order, and the demos to choose
// from. Each is as tall as what it holds, where a list takes half the screen.
const SHEETS = ["position", "order", "account"];

let current = "";
const listeners = new Map(); // pane → Set of fn(open)
const watchers = new Set();   // fn(pane) on every change

// A phone — narrow, or touched and short (held sideways) — gets the app's
// phone shell; the stylesheet's media query is the same. It shows the panel
// as a sheet over the chart.
export const PHONE = "(max-width: 720px), (pointer: coarse) and (max-height: 500px)";
export const isPhone = () => matchMedia(PHONE).matches;

// onPaneChange calls fn with the open pane ("" for none) whenever it changes.
export function onPaneChange(fn) { watchers.add(fn); }

export const sidePane = () => current;

// onPane calls fn with true when the pane opens and false when it closes.
export function onPane(name, fn) {
  if (!listeners.has(name)) listeners.set(name, new Set());
  listeners.get(name).add(fn);
}

export function setPane(name) {
  // On a phone the demo account is a page.
  const known = isPhone() ? [...PANES.filter((p) => p !== "demo"), ...SHEETS] : PANES;
  const next = known.includes(name) ? name : "";
  const prev = current;
  current = next;
  const panel = $("#side-panel");
  if (panel) panel.hidden = !next;
  panel?.classList.toggle("fit", SHEETS.includes(next));
  // A sheet opens at half again once it has been closed.
  if (!next) sheetFull(false);
  for (const p of $$(".sp-pane")) p.hidden = p.dataset.pane !== next;
  for (const b of $$(".sr-btn")) {
    const on = b.dataset.pane === next;
    b.classList.toggle("on", on);
    b.setAttribute("aria-pressed", String(on));
  }
  if (!SHEETS.includes(next)) try { localStorage.setItem(KEY, next); } catch { /* private window */ }
  const scrim = $("#sheet-scrim");
  if (scrim) scrim.hidden = !next;
  for (const fn of watchers) { try { fn(next); } catch (err) { console.error(err); } }
  if (prev === next) return;
  // One pane's failure must not keep the others from hearing.
  const tell = (name, open) => {
    for (const fn of listeners.get(name) || []) {
      try { fn(open); } catch (err) { console.error(err); }
    }
  };
  tell(prev, false);
  tell(next, true);
  // The chart's width changed; its observer is asynchronous, and the drawings
  // would sit at the old scale until something else moved.
  requestAnimationFrame(() => window.dispatchEvent(new Event("resize")));
}

export const togglePane = (name) => setPane(current === name ? "" : name);

// setRailCount puts a count on a pane's icon: open positions, alerts set. A
// phone's bar has the positions' as well.
export function setRailCount(name, n) {
  for (const b of $$(`.sr-btn[data-pane="${name}"], .mn-btn[data-counts="${name}"]`)) b.dataset.count = n ? String(n) : "";
}

// settle puts the panel where it belongs: beside the chart, or on a phone over
// whatever page is open, since the alerts and a position are asked for from any.
function settle() {
  const parts = [$("#sheet-scrim"), $("#side-panel")];
  if (isPhone()) document.body.append(...parts);
  else $("#side-rail").before(...parts);
  if (!isPhone() && SHEETS.includes(current)) setPane("");
}

export function initSidebar() {
  settle();
  matchMedia(PHONE).addEventListener("change", settle);
  for (const b of $$(".sr-btn")) b.addEventListener("click", () => togglePane(b.dataset.pane));
  $("#sp-close")?.addEventListener("click", () => setPane(""));
  $("#sheet-scrim")?.addEventListener("click", () => setPane(""));
  dragSheet();
  // A turned phone has another height to fill.
  addEventListener("resize", () => { if ($("#side-panel")?.classList.contains("full")) sheetFull(true); });
  let saved = "";
  try {
    saved = localStorage.getItem(KEY);
    // The watchlist used to be a panel over the chart with its own flag.
    if (saved === null) saved = localStorage.getItem("watch-open") === "1" ? "watch" : "";
  } catch { /* private window */ }
  // A sheet that opens by itself would cover the chart a phone came to see.
  setPane(isPhone() ? "" : saved || "");
}

// Upright, a phone's pane is a sheet from the bottom with two heights: half
// the screen (style.css, min(54dvh, 480px)) and all of it between the top bar
// and the bottom bar. Held sideways it is a drawer at the right.
const bottomSheet = () => matchMedia("(max-width: 720px)").matches;
const halfHeight = () => Math.min(innerHeight * 0.54, 480);
function fullHeight() {
  const top = $(".topbar")?.getBoundingClientRect().bottom || 0;
  const bottom = $("#mobile-nav")?.getBoundingClientRect().top || innerHeight;
  return Math.max(halfHeight(), bottom - top - 8);
}

// sheetFull puts a phone's sheet at its full height, or back at half.
export function sheetFull(on) {
  const panel = $("#side-panel");
  if (!panel) return;
  const full = !!on && bottomSheet();
  if (full) panel.style.setProperty("--sheet-full", `${Math.round(fullHeight())}px`);
  panel.classList.toggle("full", full);
}

// dragSheet moves a phone's sheet by its handle between its stops: closed,
// half and full. Let go, it takes the stop nearest its height; a flick takes
// the next stop its way. A tap on the handle still closes it. One as tall as
// what it holds has no stops: it is pulled down, or springs back.
function dragSheet() {
  const grip = $("#sp-close"), panel = $("#side-panel");
  if (!grip || !panel) return;
  let y0 = 0, t0 = 0, dy = 0, h0 = 0, id = null;
  const stopped = () => bottomSheet() && !panel.classList.contains("fit");
  grip.addEventListener("pointerdown", (ev) => {
    if (!isPhone()) return;
    id = ev.pointerId; y0 = ev.clientY; t0 = performance.now(); dy = 0;
    h0 = panel.getBoundingClientRect().height;
    grip.setPointerCapture(id);
    panel.style.transition = "none";
  });
  grip.addEventListener("pointermove", (ev) => {
    if (ev.pointerId !== id) return;
    dy = ev.clientY - y0;
    if (stopped()) panel.style.height = `${Math.max(0, Math.min(fullHeight(), h0 - dy))}px`;
    else panel.style.transform = `translateY(${Math.max(0, dy)}px)`;
  });
  const end = (ev) => {
    if (ev.pointerId !== id) return;
    id = null;
    const h = h0 - dy, speed = dy / Math.max(1, performance.now() - t0); // px/ms, down is +
    panel.style.transition = "";
    panel.style.height = "";
    panel.style.transform = "";
    // A tap on the handle is a click, which closes it anyway.
    if (Math.abs(dy) <= 8) return;
    // The click a drag may end in is not a tap. A drag that ends in none
    // must not eat the next real tap, so the guard lasts only a moment.
    const swallow = (e) => e.stopImmediatePropagation();
    grip.addEventListener("click", swallow, { capture: true, once: true });
    setTimeout(() => grip.removeEventListener("click", swallow, { capture: true }), 400);
    if (!stopped()) {
      // Pulled down past a quarter, or flicked, it closes.
      if (dy > h0 / 4 || (dy > 30 && speed > 0.6)) setPane("");
      return;
    }
    const stops = [0, halfHeight(), fullHeight()];
    let at = stops.reduce((best, s, k) => (Math.abs(s - h) < Math.abs(stops[best] - h) ? k : best), 0);
    if (Math.abs(dy) > 30 && Math.abs(speed) > 0.6) {
      const from = panel.classList.contains("full") ? 2 : 1;
      at = Math.max(0, Math.min(2, from + (speed > 0 ? -1 : 1)));
    }
    if (at === 0) setPane("");
    else sheetFull(at === 2);
  };
  grip.addEventListener("pointerup", end);
  grip.addEventListener("pointercancel", end);
}
