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
  const b = $(`.sr-btn[data-pane="${name}"]`);
  if (b) b.dataset.count = n ? String(n) : "";
}

export function initSidebar() {
  for (const b of $$(".sr-btn")) b.addEventListener("click", () => togglePane(b.dataset.pane));
  let saved = "";
  try {
    saved = localStorage.getItem(KEY);
    // The watchlist used to be a panel over the chart with its own flag.
    if (saved === null) saved = localStorage.getItem("watch-open") === "1" ? "watch" : "";
  } catch { /* private window */ }
  setPane(saved || "");
}
