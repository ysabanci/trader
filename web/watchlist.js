// The chart page's watchlist: the list itself (grouped, starred, live),
// the recent-symbols menu and the list's editing mode. Split out of
// chart.js, which it shares the chart's state with.

import { $, $$, api, calm, compact, css, del, el, guard, hhmm, post, quotes, refill, signClass, ticker, toast, venueTag } from "./core.js";
import { recentMenu, recentSymbols } from "./recent.js";
import { setPane, isPhone } from "./sidebar.js";
import { setTickerSymbols } from "./ticker.js";
import { loadSymbol, pct, price, state } from "./chart.js";
import { holdMenu, closeMenu } from "./popmenu.js";

/* ── watchlist ──────────────────────────────────────────────────────── */

// startOn names the instrument the chart opens on when the page was reached
// by its address (/grafik/BTCUSDT/15m), in or out of the watchlist.
let startAt = null;
export function startOn(symbol, interval) { startAt = { symbol, interval }; }
export const startsOn = () => startAt?.symbol || null;

// openFirst opens the chart's first instrument at start alongside the
// watchlist, not after it: waiting for the list put a round trip before the
// candles were even asked for, a fifth of a second on a phone. The address's
// instrument needs nothing from the list. The last session's is opened on
// trust, and the list, once in, still has the last word: one no longer on it
// gives way to the list's first, as it always did. A first start, with
// neither, waits for the list.
let trusted = null; // the last session's instrument, opened before the list confirmed it
// The chart is opened later than the page, when it is first shown (chart.js
// openChart); by then the list is mostly in, and has its word at once.
export async function openFirst() {
  if (state.symbol) return;
  if (startAt) {
    if (startAt.interval) state.interval = startAt.interval;
    const at = startAt;
    startAt = null;
    await loadSymbol(at.symbol);
    return;
  }
  if (state.watch.length) { await openListed(); return; }
  const saved = localStorage.getItem("last-symbol");
  if (!saved) return;
  const iv = localStorage.getItem("last-interval");
  if (iv) state.interval = iv;
  trusted = saved;
  await loadSymbol(saved);
}

// openListed opens the last session's instrument, or the list's first when that
// one is no longer on it.
async function openListed() {
  const saved = localStorage.getItem("last-symbol");
  const iv = localStorage.getItem("last-interval");
  if (iv) state.interval = iv;
  const first = state.watch.find((w) => w.symbol === saved) || state.watch[0];
  if (first) await loadSymbol(first.symbol);
}

export const loadWatchlist = guard(async () => {
  state.watch = await api("/api/watchlist");
  renderWatchlist();
  if (trusted) {
    const was = trusted;
    trusted = null;
    // Only while the chart is still on it: something opened since is the
    // user's own choice.
    if (state.symbol === was && state.watch.length && !state.watch.some((w) => w.symbol === was)) {
      await loadSymbol(state.watch[0].symbol);
    }
    return;
  }
  if (!state.chart || state.symbol) return; // no chart yet: it asks when it opens
  if (startAt) await openFirst();
  else await openListed();
});

// The kinds the watchlist groups its symbols under, in the order the groups
// appear, read off the symbol itself. A flat list is fine at eight symbols and
// unreadable at fifty. PAXG is gold on Binance (shown as XAUUSD), so it sits
// with the commodities; a Yahoo symbol none of the patterns claims is a share.
const KINDS = [
  { key: "crypto", label: "Kripto", test: (s) => s.startsWith("binance:") && s !== "binance:PAXGUSDT" },
  { key: "fx", label: "FX", test: (s) => s.includes("=X") },
  { key: "commodity", label: "Emtia", test: (s) => s.includes("=F") || s === "binance:PAXGUSDT" || s.startsWith("binancef:") },
  { key: "index", label: "Endeks", test: (s) => s.includes(":^") || s.includes("-Y.") || s.startsWith("hl:") },
  { key: "stock", label: "Hisse", test: (s) => s.startsWith("yahoo:") },
];
const OTHER_KIND = { key: "other", label: "Diğer" };
const kindOf = (symbol) => KINDS.find((k) => k.test(symbol)) || OTHER_KIND;

// Which groups are folded, kept across visits: folding is how a group the
// trader is not following gets out of the way.
const FOLD_KEY = "watch-folded";
const folded = new Set((() => { try { return JSON.parse(localStorage.getItem(FOLD_KEY) || "[]"); } catch { return []; } })());
const saveFolded = () => { try { localStorage.setItem(FOLD_KEY, JSON.stringify([...folded])); } catch { /* private window */ } };

// Which group each listed symbol is drawn under, so a tick can repaint that
// group's average without redrawing the list.
const watchGroupOf = new Map();

// Which rows have their detail panel open. Kept for the session only: it is a
// glance, not a setting worth restoring.
const expanded = new Set();
let editingWatch = false;

// toggleWatchEditing turns the list's editing mode on or off (the chart's
// "Düzenle" button) and draws the list again.
export function toggleWatchEditing() {
  editingWatch = !editingWatch;
  renderWatchlist();
  return editingWatch;
}

// groupAverage is the mean change of the group's symbols that have a price.
function groupAverage(symbols) {
  const xs = symbols.map((s) => quotes.get(s)?.changePct).filter((v) => Number.isFinite(v));
  return xs.length ? xs.reduce((a, v) => a + v, 0) / xs.length : null;
}

function paintGroupAverage(node, symbols) {
  const avg = groupAverage(symbols);
  node.textContent = avg === null ? "" : pct(avg);
  node.className = "wg-avg dir " + (avg === null ? "" : signClass(avg));
  node.title = avg === null ? "" : `Gruptaki ${symbols.length} sembolün ortalama değişimi`;
}

export function renderWatchlist() {
  const host = $("#watch-list");
  if (!host) return;
  // Editing lists every symbol and shows no prices, so the price header would
  // be naming columns that are not on screen.
  const cols = $("#watch-cols");
  if (cols) cols.hidden = editingWatch;
  host.replaceChildren();
  watchGroupOf.clear();
  setTickerSymbols(state.watch, price);
  paintFav();
  paintNow();
  if (editingWatch) return renderWatchEditor(host);

  // Favourites first, as their own group; the rest under their kind.
  const groups = [];
  const favs = state.watch.filter((w) => w.favorite);
  if (favs.length) groups.push({ key: "fav", label: "Favoriler", rows: favs });
  for (const k of [...KINDS, OTHER_KIND]) {
    const rows = state.watch.filter((w) => !w.favorite && kindOf(w.symbol) === k);
    if (rows.length) groups.push({ key: k.key, label: k.label, rows });
  }

  for (const g of groups) {
    const shut = folded.has(g.key);
    const symbols = g.rows.map((w) => w.symbol);
    const avg = el("span", { class: "wg-avg" });
    paintGroupAverage(avg, symbols);
    host.append(el("button", {
      class: "watch-group" + (shut ? " folded" : ""),
      type: "button",
      "data-group": g.key,
      "aria-expanded": String(!shut),
      title: shut ? `${g.label} grubunu aç` : `${g.label} grubunu katla`,
      onclick: () => {
        if (folded.has(g.key)) folded.delete(g.key);
        else folded.add(g.key);
        saveFolded();
        renderWatchlist();
      },
    }, [
      el("span", { class: "wg-car", "aria-hidden": "true", text: shut ? "▸" : "▾" }),
      el("span", { class: "wg-name", text: g.label }),
      el("span", { class: "wg-n", text: String(g.rows.length) }),
      avg,
    ]));
    for (const s of symbols) watchGroupOf.set(s, { node: avg, symbols });
    if (shut) continue;
    for (const w of g.rows) {
      host.append(watchRow(w));
      if (expanded.has(w.symbol)) host.append(watchDetail(w));
    }
  }

  if (!state.watch.length) {
    host.append(el("p", { class: "empty", text: "İzleme listesi boş. + ile sembol ekle." }));
  }
  const hidden = groups.filter((g) => folded.has(g.key)).reduce((n, g) => n + g.rows.length, 0);
  $("#watch-foot").textContent = hidden
    ? `${state.watch.length} sembol · ${hidden} katlı grupta`
    : `${state.watch.length} sembol`;
}

// The star beside the symbol. A favourite is on the price strip and at the
// top of the watchlist; starring a symbol not on the watchlist adds it there
// first, and unstarring keeps it listed.
function favOf(symbol) {
  const w = state.watch.find((x) => x.symbol === symbol), on = !!w?.favorite;
  return { on, title: on ? "Favorilerden çıkar" : w ? "Favorilere ekle" : "İzleme listesine ve favorilere ekle" };
}

function paintFav() {
  const b = $("#chart-fav");
  if (!b) return;
  const { on, title } = favOf(state.symbol);
  b.hidden = !state.symbol;
  b.classList.toggle("on", on); // the outline fills in: see .sym-fav.on
  b.setAttribute("aria-pressed", String(on));
  b.title = title;
  b.setAttribute("aria-label", title);
}

// paintNow heads a phone's list with what stands beside the symbol on a wide
// screen: the open one's star, and the ones opened lately.
function paintNow() {
  const host = $("#watch-now");
  if (!host) return;
  host.hidden = !isPhone() || !state.symbol || editingWatch;
  if (host.hidden) return;
  const { on, title } = favOf(state.symbol), lately = recentSymbols().filter((s) => s !== state.symbol).slice(0, 8);
  refill(host,
    el("button", { type: "button", class: "wn-open" + (on ? " on" : ""), "aria-pressed": String(on), title, onclick: () => toggleFav() }, [el("b", { text: ticker(state.symbol) }), el("span", { "aria-hidden": "true", text: on ? "★" : "☆" })]),
    lately.length ? el("p", { text: "Son bakılanlar" }) : null,
    lately.length ? el("div", { class: "wn-recent" }, lately.map((s) => el("button", { type: "button", title: s, text: ticker(s), onclick: () => { setPane(""); loadSymbol(s, state.interval); } }))) : null);
}

export const toggleFav = guard(async () => {
  const sym = state.symbol;
  if (!sym) return;
  const w = state.watch.find((x) => x.symbol === sym);
  if (!w) await post("/api/watchlist", { symbol: sym });
  await post("/api/watchlist/favorite", { symbol: sym, favorite: !w?.favorite });
  await loadWatchlist();
  toast(w?.favorite ? `${ticker(sym)} favorilerden çıkarıldı` : `${ticker(sym)} favorilere eklendi`);
});

/* ── recent symbols ─────────────────────────────────────────────────── */

export function openRecentMenu(anchor) {
  closeMenu();
  const menu = recentMenu({
    current: state.symbol, price, pct,
    open: (sym) => { closeMenu(); loadSymbol(sym, state.interval); },
  });
  document.body.append(menu);
  // Under the button, not beside it as the rail's menus open.
  const a = anchor.getBoundingClientRect();
  menu.style.left = `${Math.max(8, Math.min(a.left, innerWidth - menu.offsetWidth - 8))}px`;
  menu.style.top = `${a.bottom + 4}px`;
  holdMenu(menu);
}

/* ── watchlist editing ──────────────────────────────────────────────── */

// renderWatchEditor lists every symbol flat, in stored order, ignoring the
// class tabs and the favourites grouping. Dragging has to mean one
// unambiguous thing, and it cannot while a filter hides rows and favourites
// float above the order actually being saved.
function renderWatchEditor(host) {
  if (!state.watch.length) {
    host.append(el("p", { class: "empty", text: "İzleme listesi boş. + ile sembol ekle." }));
    $("#watch-foot").textContent = "0 sembol";
    return;
  }
  host.append(el("p", { class: "watch-hint", text: "Sürükleyerek sırala, − ile çıkar. Tüm liste gösteriliyor." }));
  state.watch.forEach((w, i) => host.append(watchEditRow(w, i)));
  $("#watch-foot").textContent = `${state.watch.length} sembol · düzenleniyor`;
}

let dragFrom = null;

const clearDropMarks = () => {
  for (const n of $$(".watch-edit-row")) n.classList.remove("drop-above", "drop-below");
};

function watchEditRow(w, index) {
  const row = el("div", {
    class: "watch-edit-row",
    draggable: "true",
    "data-index": String(index),
    ondragstart: (ev) => {
      dragFrom = index;
      ev.dataTransfer.effectAllowed = "move";
      // Firefox refuses to begin a drag unless the transfer carries something.
      ev.dataTransfer.setData("text/plain", w.symbol);
      row.classList.add("dragging");
    },
    ondragend: () => {
      dragFrom = null;
      row.classList.remove("dragging");
      clearDropMarks();
    },
    ondragover: (ev) => {
      if (dragFrom === null || dragFrom === index) return;
      ev.preventDefault(); // without this the drop event never fires
      ev.dataTransfer.dropEffect = "move";
      clearDropMarks();
      row.classList.add(index < dragFrom ? "drop-above" : "drop-below");
    },
    ondrop: guard(async (ev) => {
      ev.preventDefault();
      clearDropMarks();
      const from = dragFrom;
      dragFrom = null;
      if (from === null || from === index) return;
      const next = state.watch.slice();
      const [moved] = next.splice(from, 1);
      next.splice(index, 0, moved);
      // Moved on screen first so the drag feels immediate, then saved. If the
      // save fails the list is pulled back from the server, because a sidebar
      // showing an order that was never stored is worse than no reorder at all.
      state.watch = next;
      renderWatchlist();
      try {
        await post("/api/watchlist/order", { symbols: next.map((x) => x.symbol) });
      } catch (err) {
        await loadWatchlist();
        throw err;
      }
    }),
  }, [
    el("span", { class: "grip", "aria-hidden": "true", text: "⠿" }),
    el("span", { class: "tick", text: ticker(w.symbol), title: w.symbol }),
    el("span", { class: "venue", text: venueTag(w.symbol) }),
    el("button", {
      class: "rm",
      title: `${ticker(w.symbol)} sembolünü listeden çıkar`,
      text: "−",
      onclick: guard(async () => {
        await del(`/api/watchlist?symbol=${encodeURIComponent(w.symbol)}`);
        state.watch = state.watch.filter((x) => x.symbol !== w.symbol);
        expanded.delete(w.symbol);
        renderWatchlist();
      }),
    }),
  ]);
  return row;
}

function watchRow(w) {
  const q = quotes.get(w.symbol);
  const row = el("div", {
    class: "watch-row" + (w.symbol === state.symbol ? " active" : ""),
    "data-symbol": w.symbol,
    onclick: (ev) => {
      if (ev.target.closest("button")) return;
      // The list stays open: it sits beside the chart, not over it.
      loadSymbol(w.symbol);
    },
  }, [
    el("button", {
      class: "fav" + (w.favorite ? " on" : ""),
      title: w.favorite ? "Favoriden çıkar" : "Favorile",
      text: w.favorite ? "★" : "☆",
      onclick: guard(async (ev) => {
        ev.stopPropagation();
        await post("/api/watchlist/favorite", { symbol: w.symbol, favorite: !w.favorite });
        w.favorite = !w.favorite;
        renderWatchlist();
      }),
    }),
    // No venue tag: the group heading above says what kind of symbol it is.
    el("div", { class: "name" }, [
      el("span", { class: "tick", text: ticker(w.symbol), title: w.symbol }),
    ]),
    el("span", { class: "last", text: q ? price(q.price, w.symbol) : "—" }),
    el("span", { class: "chg dir " + (q ? signClass(q.changePct) : ""), text: q ? pct(q.changePct) : "—" }),
    el("button", {
      class: "exp" + (expanded.has(w.symbol) ? " on" : ""),
      title: expanded.has(w.symbol) ? "Ayrıntıyı kapat" : "Ayrıntıyı aç",
      "aria-expanded": String(expanded.has(w.symbol)),
      text: expanded.has(w.symbol) ? "▾" : "▸",
      onclick: (ev) => {
        ev.stopPropagation();
        if (expanded.has(w.symbol)) expanded.delete(w.symbol);
        else expanded.add(w.symbol);
        renderWatchlist();
      },
    }),
  ]);
  row.title = w.symbol;
  return row;
}

// watchDetail is the panel the chevron opens. Everything in it comes from the
// quote already held for the row, so opening one costs no request; the figures
// were previously buried in a hover tooltip, which is unreadable on a touch
// screen and impossible to compare between two symbols at once.
function watchDetail(w) {
  const box = el("div", { class: "watch-detail", "data-detail": w.symbol });
  fillWatchDetail(box, w.symbol);
  return box;
}

function fillWatchDetail(box, symbol) {
  const q = quotes.get(symbol);
  if (!q) {
    box.replaceChildren(el("div", { class: "wd-empty", text: "Fiyat bekleniyor…" }));
    return;
  }
  const rows = [];
  const pair = (label, value, cls) => rows.push(
    el("div", { class: "wd-cell" }, [
      el("span", { class: "wd-k", text: label }),
      el("span", { class: "wd-v" + (cls ? " " + cls : ""), text: value }),
    ]));

  // The day's range as a bar: where the last price sits between the low and
  // the high says more at a glance than the two numbers on their own.
  if (q.high > q.low) {
    const posPct = Math.max(0, Math.min(100, ((q.price - q.low) / (q.high - q.low)) * 100));
    box.replaceChildren();
    box.append(
      el("div", { class: "wd-range" }, [
        el("span", { class: "wd-lo", text: price(q.low, symbol) }),
        el("span", { class: "wd-track" }, [
          el("span", { class: "wd-dot", style: `left:${posPct}%` }),
        ]),
        el("span", { class: "wd-hi", text: price(q.high, symbol) }),
      ]),
      el("div", { class: "wd-range-label", text: `Gün aralığı — dipten %${posPct.toFixed(0)} yukarıda` }),
    );
  } else {
    box.replaceChildren();
  }

  if (q.open) pair("Açılış", price(q.open, symbol));
  if (q.prevClose) pair("Önc. kapanış", price(q.prevClose, symbol));
  if (q.change) pair("Değişim", price(q.change, symbol), signClass(q.changePct));
  if (q.bid) pair("Alış", price(q.bid, symbol));
  if (q.ask) pair("Satış", price(q.ask, symbol));
  if (q.spread) pair("Makas", price(q.spread, symbol));
  if (q.volume) pair("Hacim", compact(q.volume));
  if (q.quoteVolume) pair("Hacim (kotasyon)", compact(q.quoteVolume));

  if (rows.length) box.append(el("div", { class: "wd-grid" }, rows));
  box.append(el("div", { class: "wd-foot", text: `${symbol} · ${hhmm(q.time)}` }));
}

// updateWatchRow repaints one row in place and flashes it, so a moving price is
// noticed without redrawing the whole list on every tick.
export function updateWatchRow(q) {
  // An open detail panel is showing the same quote, so it moves with the row.
  const box = $(`.watch-detail[data-detail="${CSS.escape(q.symbol)}"]`);
  if (box) fillWatchDetail(box, q.symbol);
  // The group's average moves with it, folded or not.
  const g = watchGroupOf.get(q.symbol);
  if (g) paintGroupAverage(g.node, g.symbols);

  const row = $(`.watch-row[data-symbol="${CSS.escape(q.symbol)}"]`);
  if (!row) return;
  row.classList.remove("stale"); // an arriving quote is by definition fresh
  const last = row.querySelector(".last");
  const prev = parseFloat(last.dataset.v || "0");
  last.textContent = price(q.price, q.symbol);
  last.dataset.v = String(q.price);
  const chg = row.querySelector(".chg");
  chg.textContent = pct(q.changePct);
  chg.className = "chg dir " + signClass(q.changePct);
  if (prev && q.price !== prev && !calm()) {
    row.animate([{ backgroundColor: css(q.price > prev ? "--up" : "--down") + "3d" }, { backgroundColor: "transparent" }],
      { duration: 450, easing: "ease-out" });
  }
}

// A row's flash is started from script. Restarting a CSS animation meant
// taking its class off, reading offsetWidth and putting it back: a forced
// layout of the whole page for every quote, some twenty a second with a full
// watchlist, which a phone drawing the chart beside it felt.
