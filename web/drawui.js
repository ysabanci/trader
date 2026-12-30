// The drawing tools' own controls on the chart page: the rail, a
// drawing's context menu and long press, the drawing list and the style
// panel. Split out of chart.js, which it shares the chart's state with.

import { alertAt, alertMenuItems, canAlert, openAlertDialog } from "./alerts.js";
import { $, $$, css, el, guard, placeMenu, svg, toast, FINGER, onPlot, touchIsClaimed } from "./core.js";
import { demoMenuItems, demoLabel, tradeBox } from "./demo.js";
import { PALETTE, TOOLS, TOOL_GROUPS, lookOf } from "./tools.js";
import { TF_SECONDS, leaveSnapshot, price, state } from "./chart.js";
import { holdMenu, closeMenu } from "./popmenu.js";
import { renderDrawBar } from "./drawbar.js";

/* ── drawing rail ───────────────────────────────────────────────────── */

export let activeTool = null;

export function buildRail() {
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
export const RAIL_ICON = {
  magnet: "M6 4v8a6 6 0 0012 0V4h-4v8a2 2 0 01-4 0V4zM6 8h4M14 8h4",
  lock: "M6 11h12v9H6zM8.5 11V8a3.5 3.5 0 017 0v3",
  unlock: "M6 11h12v9H6zM8.5 11V8a3.5 3.5 0 016.8-1.2",
  eye: "M2.5 12s3.5-6.5 9.5-6.5 9.5 6.5 9.5 6.5-3.5 6.5-9.5 6.5S2.5 12 2.5 12zM12 14.8a2.8 2.8 0 100-5.6 2.8 2.8 0 000 5.6z",
  eyeOff: "M3 3l18 18M10.6 10.6a2 2 0 002.8 2.8M9.9 5.6A9 9 0 0112 5.5c6 0 9.5 6.5 9.5 6.5a16 16 0 01-3 3.8M6.7 6.7C4.2 8.3 2.5 12 2.5 12s3.5 6.5 9.5 6.5a8.8 8.8 0 004.6-1.3",
};

// deleteSelectedDrawing says what went and how to get it back: a stray key on
// the delete key is the common way an object disappears, and the undo that
// brings it back is only useful if one knows it is there.
export async function deleteSelectedDrawing() {
  const item = await state.layer.deleteSelected();
  if (item) toast(`${TOOLS[item.tool]?.name || "Çizim"} silindi · geri al ⌘Z`);
}

/* ── drawing context menu ───────────────────────────────────────────── */

// The clipboard for drawings lives in the page: a copy taken on one symbol is
// pasted on another without the system clipboard ever holding chart data.
export let drawClipboard = null;

export function copyDrawing() {
  const clip = state.layer.copySelected();
  if (!clip) return false;
  drawClipboard = clip;
  toast(`${TOOLS[clip.tool]?.name || "Çizim"} kopyalandı · yapıştır ⌘V`);
  return true;
}

// pointAnchor lets placeMenu put a menu at the pointer: it only ever asks its
// anchor for a rectangle.
export function pointAnchor(x, y) {
  return { getBoundingClientRect: () => ({ left: x, right: x, top: y, bottom: y, width: 0, height: 0 }) };
}

export function bindDrawingMenu(stage) {
  stage.addEventListener("pointermove", (ev) => { lastPointer = { x: ev.clientX, y: ev.clientY }; }, true);
  stage.addEventListener("pointerleave", () => { lastPointer = null; });
  stage.addEventListener("contextmenu", (ev) => {
    // The platform's own long press (Android's): it opens the menu, not ours.
    if (press.timer) { clearTimeout(press.timer); press.timer = 0; }
    // Ours opened it already, or will when the finger lifts; the browser's
    // menu must not follow.
    if (press.armed || (press.opened && Date.now() - press.opened < 1000)) {
      ev.preventDefault();
      ev.stopPropagation();
      return;
    }
    // Android's long press arrives as a touch's contextmenu.
    if (menuAt(stage, ev.clientX, ev.clientY, press.down || ev.pointerType === "touch")) {
      ev.preventDefault();
      ev.stopPropagation();
    }
  }, true);
  bindLongPress(stage);
}

// menuAt opens the chart's menu for a point on the page — a drawing's, or
// the price's on the empty plot — and reports whether there was one. Where
// there is none the browser keeps its own. A finger's press takes an
// alert's line from as far as it can be dragged from, and the price's menu
// waits for it to lift (bindLongPress).
function menuAt(stage, cx, cy, finger = false) {
  if (state.layer.tool) return false;
  const r = stage.getBoundingClientRect();
  const x = cx - r.left, y = cy - r.top;
  if (y > state.layer.h) return false; // an oscillator pane
  // An alert's label or line, over whatever lies under it.
  const alert = finger ? alertAt(x, y, FINGER) : alertAt(x, y);
  if (alert) {
    const anchor = pointAnchor(cx, cy);
    openNamedMenu("Alarm", alertMenuItems(alert, anchor), anchor);
    return true;
  }
  // A demo label's sheet or buttons, for a finger: held, it may yet drag the
  // line.
  const label = finger ? demoLabel(x, y) : null;
  if (label) {
    if (press.down) press.armed = true;
    else if (label.open) label.open();
    else openNamedMenu(label.name, label.rows, pointAnchor(cx, cy));
    return true;
  }
  const item = state.layer.hitItem(x, y);
  if (!item) {
    // On the plot, off any object, the one thing worth offering is an alert
    // at that price. Over the axes the browser keeps its own menu.
    const axis = state.chart.priceScale("right").width();
    const timeAxis = state.chart.timeScale().height();
    if (x > r.width - axis || y > r.height - timeAxis) return false;
    const at = state.main.coordinateToPrice(y);
    if (at === null || !(at > 0)) return false;
    if (press.down) press.armed = true;
    else openPriceMenu(at, cx, cy);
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
//
// Held still is also how a price is read: the crosshair is up by then, and
// the menu used to open over it. So the price's menu is only armed while the
// finger is down, and opens when it lifts without having moved.
const LONG_PRESS = 500; // ms, as long as the platforms' own
const PRESS_SLOP = 10;  // px a finger may wander and still be still
const TAP = 9;          // px a finger may miss a drawing's line by, beyond a mouse's
const press = { timer: 0, x: 0, y: 0, opened: 0, down: false, armed: false };
function bindLongPress(stage) {
  const cancel = () => { clearTimeout(press.timer); press.timer = 0; press.armed = false; };
  stage.addEventListener("touchstart", (ev) => {
    cancel();
    press.opened = 0;
    press.down = true;
    if (ev.touches.length !== 1 || !onPlot(ev)) return;
    press.x = ev.touches[0].clientX;
    press.y = ev.touches[0].clientY;
    press.timer = setTimeout(() => {
      press.timer = 0;
      if (menuAt(stage, press.x, press.y, true)) press.opened = Date.now();
    }, LONG_PRESS);
  }, { capture: true, passive: true });
  stage.addEventListener("touchmove", (ev) => {
    const t = ev.touches[0];
    // A line the finger holds follows it from the first pixels: that is a
    // drag, not a press.
    const slop = touchIsClaimed() ? 3 : PRESS_SLOP;
    if (ev.touches.length !== 1 || Math.hypot(t.clientX - press.x, t.clientY - press.y) > slop) cancel();
  }, { capture: true, passive: true });
  // Lifting the finger that opened the menu is not a tap on what lies under
  // it now: the menu's first row. Lifted before the menu's time, where it
  // landed, it was a tap: a demo label answers one, a drawing is selected by it.
  stage.addEventListener("touchend", (ev) => {
    const r = stage.getBoundingClientRect();
    const asks = press.armed || (press.timer && demoLabel(press.x - r.left, press.y - r.top)), tap = !!press.timer && !asks;
    cancel();
    press.down = ev.touches.length > 0;
    if (asks && menuAt(stage, press.x, press.y, true)) press.opened = Date.now();
    if (tap) pickAt(press.x - r.left, press.y - r.top);
    if (press.opened && ev.cancelable) ev.preventDefault();
  }, { capture: true, passive: false });
  stage.addEventListener("touchcancel", () => { cancel(); press.down = false; }, { capture: true, passive: true });
}

// pickAt selects the drawing under a tap, for its bar (drawbar.js); beside them all
// it lets go of the one that was.
function pickAt(x, y) {
  const L = state.layer;
  if (L.tool || L.snapshot) return;
  const id = (y <= L.h && L.hitItem(x, y, TAP)?.id) || null;
  if (id === L.selected) return;
  L.selected = id;
  L.onChange();
  L.redraw();
}

export function openDrawingMenu(item, x, y) {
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
    def.side ? row("Demo emri ver…", "", () => tradeBox(def.side > 0 ? "long" : "short", item.points.map((p) => p.price), anchor)) : null,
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
  holdMenu(menu);
}

// openNamedMenu is one thing's own menu, under its name: an alert's, as
// TradingView's right click on an alert line, or a demo label's.
function openNamedMenu(name, rows, anchor) {
  closeMenu();
  const menu = el("div", { class: "rail-menu draw-ctx few" }, [
    el("div", { class: "grp", text: name }),
    ...rows.map((o) => el("button", {
      type: "button", class: o.danger ? "danger" : "",
      onclick: () => { closeMenu(); o.run(); },
    }, [el("span", { text: o.label })])),
  ]);
  document.body.append(menu);
  placeMenu(menu, anchor, 2);
  holdMenu(menu);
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
  holdMenu(menu);
}

// lastPointer is where the pointer was over the chart, for ⌥A.
export let lastPointer = null;

/* ── drawing list ───────────────────────────────────────────────────── */

// The list is the way back to an object that cannot be clicked: hidden, on
// another timeframe, or scrolled out of view. It floats over the chart's right
// edge rather than taking a column from it, and stays shut until asked for —
// the chart is what the screen is for.
function drawListOpen() {
  return !!$("#draw-list") && !$("#draw-list").hidden;
}

export function toggleDrawList(open = !drawListOpen()) {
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

export function renderDrawList() {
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
        el("span", { class: "dl-sw", style: `background:${lookOf(item.style, css).color}` }),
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
  holdMenu(menu);
}

export function setActiveTool(key) {
  if (key && state.layer.readOnly()) key = null;
  activeTool = key;
  state.layer.setTool(key);
  renderDrawBar();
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
    : def.side
      ? `${def.name}: giriş fiyatına tıkla, sonra stop ve hedefi sürükle`
      : n === -1
        ? `${def.name}: noktaları tıkla, bitirmek için çift tıkla ya da Enter`
        : `${def.name}: ${n} nokta seç`;
}

/* ── style panel ────────────────────────────────────────────────────── */

export function openStylePanel(anchor) {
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
          class: item.style.color === c.color ? "on" : "",
          style: `background:${css(c.token)}`,
          title: c.name, "aria-label": c.name,
          onclick: () => apply({ color: c.color }),
        }))),
      el("span", { text: "Kalınlık" }),
      el("input", {
        // Whole pixels, TradingView's 1–4: a half pixel only blurs the line.
        type: "range", min: "1", max: "4", step: "1", value: String(Math.max(1, Math.round(item.style.width || 2))),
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
        type: "range", min: "11", max: "22", step: "1", value: String(item.style.fontSize || 12),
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
