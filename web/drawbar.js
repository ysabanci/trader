// The small bar over the chart while a drawing is selected, as TradingView's: its
// colour, its line, its lock and its end, without the panel or a right click. It is
// moved by its grip and stays where it was put, on every drawing.

import { canAlert, openAlertDialog } from "./alerts.js";
import { $, css, el, guard, placeMenu, svg } from "./core.js";
import { state } from "./chart.js";
import { tradeBox } from "./demo.js";
import { RAIL_ICON, deleteSelectedDrawing, openDrawingMenu, openStylePanel } from "./drawui.js";
import { closeMenu, holdMenu } from "./popmenu.js";
import { PALETTE, TOOLS } from "./tools.js";

const ICON = {
  grip: "M8 6a1 1 0 102 0 1 1 0 10-2 0M8 12a1 1 0 102 0 1 1 0 10-2 0M8 18a1 1 0 102 0 1 1 0 10-2 0M14 6a1 1 0 102 0 1 1 0 10-2 0M14 12a1 1 0 102 0 1 1 0 10-2 0M14 18a1 1 0 102 0 1 1 0 10-2 0",
  pen: "M5 19h3.5L18.5 9 15 5.5 5 15.5zM13 7.5l3.5 3.5",
  bell: "M6 10a6 6 0 0112 0c0 5 2 6 2 6H4s2-1 2-6M10 20a2 2 0 004 0",
  settings: "M4 8h9m5 0h2M4 16h2m5 0h9M15.5 10.2a2.2 2.2 0 100-4.4 2.2 2.2 0 000 4.4zM8.5 18.2a2.2 2.2 0 100-4.4 2.2 2.2 0 000 4.4z",
  bin: "M4 7h16M9 7V4h6v3M6 7l1 14h10l1-14",
  more: "M5 12a1 1 0 102 0 1 1 0 10-2 0M11 12a1 1 0 102 0 1 1 0 10-2 0M17 12a1 1 0 102 0 1 1 0 10-2 0",
};
const LINES = [["Düz", []], ["Kesik", [6, 4]], ["Nokta", [2, 3]]];
const lineOf = (dash) => LINES.find(([, d]) => JSON.stringify(d) === JSON.stringify(dash || [])) || LINES[0];

// sample is a line as it will be drawn.
const sample = (width, dash) => {
  const s = svg("M2 12h20");
  s.style.strokeWidth = String(width);
  s.style.strokeDasharray = dash.join(" ");
  return s;
};

// popFrom opens what one of the bar's buttons offers, under it.
function popFrom(anchor, cls, nodes) {
  closeMenu();
  const menu = el("div", { class: `rail-menu db-pop ${cls}` }, nodes);
  document.body.append(menu);
  placeMenu(menu, anchor);
  holdMenu(menu);
}

function buttons(item) {
  const L = state.layer, def = TOOLS[item.tool] || {}, look = item.style || {};
  const set = (patch) => guard(async () => { closeMenu(); await L.restyleSelected(patch); renderDrawBar(); })();
  const button = (name, icon, onclick, on) => el("button", {
    type: "button", class: "db-btn" + (on ? " on" : ""), title: name, "aria-label": name,
    "aria-pressed": on === undefined ? null : String(on), onclick,
  }, icon);
  const width = Math.max(1, Math.round(look.width || 2)), [lineName, dash] = lineOf(look.dash);
  // A position is drawn in the colours of a gain and a loss, and a text has no line.
  const coloured = !def.side, lined = coloured && !def.prompt;
  const ink = PALETTE.find((c) => c.color === look.color);
  return [
    def.side ? button("Bu kutunun girişi, SL'i ve TP'siyle demo emri", el("span", { class: "db-w", text: "Emir ver" }),
      (ev) => tradeBox(def.side > 0 ? "long" : "short", item.points.map((p) => p.price), ev.currentTarget)) : null,
    coloured ? button("Renk", [svg(ICON.pen), el("i", { class: "db-ink", style: `background:${ink ? css(ink.token) : look.color}` })],
      (ev) => popFrom(ev.currentTarget, "db-colours", PALETTE.map((c) => el("button", {
        type: "button", class: c === ink ? "on" : "", style: `background:${css(c.token)}`, title: c.name, "aria-label": c.name, onclick: () => set({ color: c.color }),
      })))) : null,
    lined ? button("Kalınlık", el("span", { class: "db-w", text: `${width}px` }),
      (ev) => popFrom(ev.currentTarget, "", [1, 2, 3, 4].map((n) => el("button", { type: "button", class: n === width ? "on" : "", onclick: () => set({ width: n }) },
        [sample(n, []), el("span", { text: `${n}px` })])))) : null,
    lined && !def.freehand ? button(`Çizgi: ${lineName}`, sample(2, dash),
      (ev) => popFrom(ev.currentTarget, "", LINES.map(([name, d]) => el("button", { type: "button", class: name === lineName ? "on" : "", onclick: () => set({ dash: d }) },
        [sample(2, d), el("span", { text: name })])))) : null,
    canAlert(item.tool) ? button("Alarm kur", svg(ICON.bell), (ev) => openAlertDialog({ symbol: state.symbol, drawing: item, space: L.space, anchor: ev.currentTarget })) : null,
    button(item.locked ? "Kilidi aç" : "Kilitle", svg(item.locked ? RAIL_ICON.lock : RAIL_ICON.unlock),
      guard(async () => { await L.update(item.id, { locked: !item.locked }); renderDrawBar(); }), !!item.locked),
    button("Ayarlar", svg(ICON.settings), (ev) => openStylePanel(ev.currentTarget)),
    button("Sil", svg(ICON.bin), guard(deleteSelectedDrawing)),
    button("Diğer", svg(ICON.more), (ev) => { const r = ev.currentTarget.getBoundingClientRect(); openDrawingMenu(item, r.left, r.bottom + 4); }),
  ];
}

/* ── where it stands ────────────────────────────────────────────────── */

// The place is a share of the room the chart leaves it, so that it is inside the
// chart at every size of either.
const KEY = "draw-bar";
const share = (v) => Math.min(1, Math.max(0, v));

function place(bar, x, y) {
  bar.style.setProperty("--bar-x", share(x).toFixed(4));
  bar.style.setProperty("--bar-y", share(y).toFixed(4));
}

function grip(bar) {
  const node = el("span", { class: "db-grip", title: "Çubuğu taşı" }, svg(ICON.grip));
  let from = null;
  node.addEventListener("pointerdown", (ev) => {
    ev.preventDefault();
    const r = bar.getBoundingClientRect();
    from = { x: ev.clientX - r.left, y: ev.clientY - r.top };
    node.setPointerCapture(ev.pointerId);
  });
  node.addEventListener("pointermove", (ev) => {
    if (!from) return;
    const s = bar.parentElement.getBoundingClientRect(), r = bar.getBoundingClientRect();
    place(bar, (ev.clientX - from.x - s.left) / Math.max(1, s.width - r.width), (ev.clientY - from.y - s.top) / Math.max(1, s.height - r.height));
  });
  const drop = () => {
    if (!from) return;
    from = null;
    try { localStorage.setItem(KEY, JSON.stringify(["--bar-x", "--bar-y"].map((k) => Number(bar.style.getPropertyValue(k))))); } catch { /* a preference */ }
  };
  node.addEventListener("pointerup", drop);
  node.addEventListener("pointercancel", drop);
  return node;
}

function make() {
  const bar = el("div", { id: "draw-bar", class: "draw-bar", role: "toolbar", "aria-label": "Seçili çizim", hidden: "" });
  let at = null;
  try { at = JSON.parse(localStorage.getItem(KEY)); } catch { /* where it is by default */ }
  if (Array.isArray(at) && at.every(Number.isFinite)) place(bar, ...at);
  bar.append(grip(bar), el("div", { class: "db-row" }));
  $("#chart-stage").append(bar);
  return bar;
}

// renderDrawBar shows the bar for the selected drawing, or puts it away.
export function renderDrawBar() {
  const L = state.layer, item = L && !L.tool && !L.hidden && !L.snapshot ? L.selectedItem() : null;
  const on = !!item && L.shown(item);
  let bar = $("#draw-bar");
  if (!on) { if (bar) bar.hidden = true; return; }
  bar ??= make();
  bar.querySelector(".db-row").replaceChildren(...buttons(item).filter(Boolean));
  bar.hidden = false;
}
