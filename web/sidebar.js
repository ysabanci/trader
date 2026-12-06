// The panel at the chart's right: one pane at a time — the watchlist, the
// demo account, the alerts, the calendar — chosen on the rail at the window's
// edge, as Selcoin and TradingView keep them. Height is what a chart is short
// of and a wide screen has width to spare, so what used to sit under the chart
// or over it sits beside it. The rail's icon opens a pane, the same icon
// closes it and the chart takes the width back.

import { $, $$ } from "./core.js";

const KEY = "side.pane";
const PANES = ["watch", "demo", "alerts", "calendar"];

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
  const next = PANES.includes(name) ? name : "";
  const prev = current;
  current = next;
  const panel = $("#side-panel");
  if (panel) panel.hidden = !next;
  for (const p of $$(".sp-pane")) p.hidden = p.dataset.pane !== next;
  for (const b of $$(".sr-btn")) {
    const on = b.dataset.pane === next;
    b.classList.toggle("on", on);
    b.setAttribute("aria-pressed", String(on));
  }
  try { localStorage.setItem(KEY, next); } catch { /* private window */ }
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

// setRailCount puts a count on a pane's icon: open positions, alerts set.
export function setRailCount(name, n) {
  for (const b of $$(`.sr-btn[data-pane="${name}"], .mn-btn[data-pane="${name}"]`)) b.dataset.count = n ? String(n) : "";
}

export function initSidebar() {
  for (const b of $$(".sr-btn")) b.addEventListener("click", () => togglePane(b.dataset.pane));
  $("#sp-close")?.addEventListener("click", () => setPane(""));
  $("#sheet-scrim")?.addEventListener("click", () => setPane(""));
  dragToClose();
  let saved = "";
  try {
    saved = localStorage.getItem(KEY);
    // The watchlist used to be a panel over the chart with its own flag.
    if (saved === null) saved = localStorage.getItem("watch-open") === "1" ? "watch" : "";
  } catch { /* private window */ }
  // A sheet that opens by itself would cover the chart a phone came to see.
  setPane(isPhone() ? "" : saved || "");
}

// dragToClose lets a phone's sheet be pulled down by its handle: past a
// quarter of its height (or flicked) it closes, otherwise it springs back.
function dragToClose() {
  const grip = $("#sp-close"), panel = $("#side-panel");
  if (!grip || !panel) return;
  let y0 = 0, t0 = 0, dy = 0, id = null;
  grip.addEventListener("pointerdown", (ev) => {
    if (!isPhone()) return;
    id = ev.pointerId; y0 = ev.clientY; t0 = performance.now(); dy = 0;
    grip.setPointerCapture(id);
    panel.style.transition = "none";
  });
  grip.addEventListener("pointermove", (ev) => {
    if (ev.pointerId !== id) return;
    dy = Math.max(0, ev.clientY - y0);
    panel.style.transform = `translateY(${dy}px)`;
  });
  const end = (ev) => {
    if (ev.pointerId !== id) return;
    id = null;
    const fast = dy > 30 && dy / Math.max(1, performance.now() - t0) > 0.6;
    panel.style.transition = "";
    panel.style.transform = "";
    // A tap on the handle is a click, which closes it anyway.
    if (dy > 8 && (fast || dy > panel.getBoundingClientRect().height / 4)) setPane("");
    if (dy > 8) grip.addEventListener("click", (e) => e.stopImmediatePropagation(), { capture: true, once: true });
  };
  grip.addEventListener("pointerup", end);
  grip.addEventListener("pointercancel", end);
}
