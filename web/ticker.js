// The price strip along the bottom of every page: the favourite symbols —
// or, with none starred, the whole watchlist — each with its live price and
// the day's change. A click opens the symbol on the chart. The quotes are the
// ones the page already streams for the watchlist; the strip costs nothing
// on the server.

import { $, el, onLive, quotes, ticker, price, pct } from "./core.js";
import { PHONE } from "./sidebar.js";

const KEY = "ticker-strip";

let open = () => {};
let format = (v) => price(v); // the chart's own, once setTickerSymbols gives it
let shown = []; // the symbols on the strip, in order
const cells = new Map(); // symbol -> { item, px, ch, last }

// wanted says whether the strip shows. On a phone it is off until asked for:
// the screen is short and the watchlist is a tap away.
function wanted() {
  const v = localStorage.getItem(KEY);
  if (v === "on") return true;
  if (v === "off") return false;
  return !matchMedia(PHONE).matches;
}

export function tickerShown() {
  return document.body.classList.contains("ticker-on");
}

function apply(on) {
  document.body.classList.toggle("ticker-on", on);
  const bar = $("#ticker");
  if (bar) bar.hidden = !on;
  const item = $("#ticker-menu-btn");
  if (item) item.textContent = on ? "Fiyat şeridini gizle" : "Fiyat şeridini göster";
  // The pages below measure themselves on resize; the chart is one of them.
  window.dispatchEvent(new Event("resize"));
  if (on) arrows();
}

// toggleTicker shows or hides the strip, remembered on this device.
export function toggleTicker() {
  const on = !tickerShown();
  try { localStorage.setItem(KEY, on ? "on" : "off"); } catch { /* private window */ }
  apply(on);
}

// setTickerSymbols takes the watchlist as it now stands, and the chart's
// way of writing a symbol's price, so the strip and the axis agree.
export function setTickerSymbols(watch, fmt) {
  if (fmt) format = fmt;
  const favs = watch.filter((w) => w.favorite);
  const label = $("#ticker-favs-label");
  if (label) label.textContent = favs.length ? "Favoriler" : "İzleme listesi";
  const next = (favs.length ? favs : watch).map((w) => w.symbol);
  if (next.join() === shown.join()) return;
  shown = next;
  render();
}

// hue gives each name a colour of its own for its badge, the same on every
// visit.
function hue(name) {
  let h = 0;
  for (const c of name) h = (h * 31 + c.charCodeAt(0)) % 360;
  return h;
}

function render() {
  const host = $("#ticker-list");
  if (!host) return;
  cells.clear();
  host.replaceChildren(...shown.map((sym) => {
    const name = ticker(sym);
    const px = el("span", { class: "tk-px" });
    const ch = el("span", { class: "tk-ch" });
    const item = el("button", {
      type: "button", class: "tk-item", "data-symbol": sym, title: `${name} — grafikte aç`,
      onclick: () => open(sym),
    }, [
      el("span", { class: "tk-badge", "aria-hidden": "true", text: name.slice(0, 1), style: `--tk-hue: ${hue(name)}` }),
      el("span", { class: "tk-name", text: name }),
      px,
      ch,
    ]);
    cells.set(sym, { item, px, ch, last: null });
    paint(sym, false);
    return item;
  }));
  if (!shown.length) host.append(el("span", { class: "tk-empty", text: "İzleme listesi boş" }));
  arrows();
}

// paint writes one symbol's price and change; flash marks a new price with a
// brief tint in the direction it moved.
function paint(sym, flash) {
  const c = cells.get(sym);
  if (!c) return;
  const q = quotes.get(sym);
  if (!q || !(q.price > 0)) {
    c.px.textContent = "—";
    c.ch.textContent = "";
    c.item.dataset.dir = "flat";
    return;
  }
  c.px.textContent = format(q.price, sym);
  const d = q.changePct;
  const dir = Number.isFinite(d) && d !== 0 ? (d > 0 ? "up" : "down") : "flat";
  c.item.dataset.dir = dir;
  c.ch.textContent = Number.isFinite(d) ? `${dir === "up" ? "↑" : dir === "down" ? "↓" : ""}${pct(d)}` : "";
  if (flash && c.last !== null && q.price !== c.last && tickerShown()) {
    c.px.classList.remove("flash-up", "flash-down");
    void c.px.offsetWidth; // restart the animation
    c.px.classList.add(q.price > c.last ? "flash-up" : "flash-down");
  }
  c.last = q.price;
}

// arrows shows the scroll buttons only when there is more in that direction.
function arrows() {
  const host = $("#ticker-list");
  if (!host) return;
  const more = host.scrollWidth - host.clientWidth;
  $("#ticker-left").hidden = host.scrollLeft <= 1;
  $("#ticker-right").hidden = more <= 1 || host.scrollLeft >= more - 1;
}

// initTicker wires the strip. open takes a symbol to the chart; openList
// shows the watchlist, where the strip's symbols are chosen.
export function initTicker({ open: openSymbol, openList }) {
  open = openSymbol;
  const host = $("#ticker-list");
  if (!host) return;
  $("#ticker-favs").addEventListener("click", openList);
  $("#ticker-menu-btn")?.addEventListener("click", toggleTicker);
  const step = (dir) => host.scrollBy({ left: dir * host.clientWidth * 0.7, behavior: "smooth" });
  $("#ticker-left").addEventListener("click", () => step(-1));
  $("#ticker-right").addEventListener("click", () => step(1));
  host.addEventListener("scroll", arrows, { passive: true });
  // A mouse wheel turns the strip: it has no other way to scroll.
  host.addEventListener("wheel", (ev) => {
    if (Math.abs(ev.deltaY) <= Math.abs(ev.deltaX)) return;
    host.scrollLeft += ev.deltaY;
    ev.preventDefault();
  }, { passive: false });
  window.addEventListener("resize", arrows);
  onLive("quote", (q) => paint(q.symbol, true));
  onLive("snapshot", () => shown.forEach((s) => paint(s, false)));
  apply(wanted());
}
