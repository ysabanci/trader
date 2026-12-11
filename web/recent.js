// Recent symbols: the ones opened lately on this device, newest first, behind
// the ▾ beside the chart's symbol — back to what was just looked at without a
// search.

import { el, quotes, ticker, venueTag, signClass } from "./core.js";

const KEY = "recent-symbols";
const MAX = 8;

export function recentSymbols() {
  try {
    const list = JSON.parse(localStorage.getItem(KEY) || "[]");
    return Array.isArray(list) ? list.filter((s) => typeof s === "string") : [];
  } catch { return []; }
}

export function rememberSymbol(sym) {
  if (!sym) return;
  const list = [sym, ...recentSymbols().filter((s) => s !== sym)].slice(0, MAX + 1);
  try { localStorage.setItem(KEY, JSON.stringify(list)); } catch { /* private window */ }
}

// recentMenu builds the menu's node; the chart places and closes it as it
// does its other menus. price and pct write figures the chart's way, open
// takes the symbol picked.
export function recentMenu({ current, price, pct, open }) {
  const list = recentSymbols().filter((s) => s !== current).slice(0, MAX);
  // A symbol off the watchlist has no live price on this page; its row
  // then shows only the name.
  const row = (sym) => {
    const q = quotes.get(sym);
    return el("button", { type: "button", class: "recent-row", "data-symbol": sym, onclick: () => open(sym) }, [
      el("span", { class: "rc-name", text: ticker(sym) }),
      el("span", { class: "rc-venue", text: venueTag(sym) }),
      el("span", { class: "rc-px", text: q?.price > 0 ? price(q.price, sym) : "" }),
      el("span", { class: "rc-ch " + (q ? signClass(q.changePct) : ""), text: q && Number.isFinite(q.changePct) ? pct(q.changePct) : "" }),
    ]);
  };
  return el("div", { class: "rail-menu draw-ctx recent-menu", role: "menu" }, [
    el("div", { class: "grp", text: "Son bakılanlar" }),
    ...(list.length ? list.map(row) : [el("div", { class: "rc-empty", text: "Henüz başka sembol açılmadı" })]),
  ]);
}
