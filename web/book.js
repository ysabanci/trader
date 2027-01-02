// The Journal page: the trader's workbook (Trade_Journal_v2.xlsx) as a page.
// Its Journal opens on a month of days, each with what it made; a day opens
// that day's page, its trades as cards to fill in. The workbook's sheet — blue
// columns typed in, grey ones computed (bookmath.js) — is still there as the
// list, with the İstatistik and Ayarlar sheets beside it. Demo trades arrive
// on their own, prices and K/Z filled.

import { $, $$, el, refill, api, post, del, toast, guard, onLive, money, ticker, placeMenu, NUM_LOCALE, undoable, markChange, minus, signed, isSet, standBar, facts } from "./core.js";
import { rows, perf, account, accountBook, breakdown, fromTR, trParts, DAYS, dayTotals, monthGrid, monthTotals, equityDays, totalDays, latestAccount, isOpen, ruled } from "./bookmath.js";
import { balanceChart } from "./bookcharts.js";
import { SETS, isOn, turned } from "./booksets.js";
import { openDialog as openTradeDialog } from "./journal.js";
import { btRows, btGroup, edge, btTargets, btChallenges, btCosts } from "./btmath.js";
import { PHONE } from "./sidebar.js";
import { demoName } from "./demotrials.js";
import { earningsCard } from "./payout.js";
import { renderTrials } from "./trialstats.js";

const state = {
  tab: "journal",
  filter: "",        // the account shown; "" is every account
  trades: [],
  settings: null,
  demoStarts: {},    // what each demo began with, by the account its trades carry
  demoBooks: {},     // how it stands and the firm's limits, by the same
  tabs: false,       // there is more than one account to choose from
  drafts: [],        // new rows not yet complete enough to save
  sel: null,         // the trade the list's side panel shows (its id)
  selDraft: null,    // or the draft it shows
  all: [],           // the shown trades computed, with what the demos made without one here (Trade.Gone)
  rows: [],          // the trades among them
  view: "calendar",  // the Journal page: "calendar", "day" or "list"
  month: "",         // the calendar's month, YYYY-MM
  day: "",           // the day page's date, YYYY-MM-DD
};

const PAGE_KEY = "book.page";
const VIEW_KEY = "book.view";

/* ── columns ────────────────────────────────────────────────────────── */

// Each column of the Journal sheet: "in" ones are typed (blue head), "auto"
// ones computed (grey head). list names a drop-down from the settings; demo
// marks what the demo account owns and the page must not change.
const COLS = [
  { k: "no", h: "No", auto: true },
  { k: "date", h: "Tarih", type: "date", demo: true },
  { k: "day", h: "Gün", auto: true },
  { k: "time", h: "Saat (TR)", type: "time", demo: true },
  { k: "account", h: "Hesap", list: "account", demo: true },
  { k: "symbol", h: "Sembol", list: "symbol", free: true, demo: true },
  { k: "session", h: "Seans / KZ", list: "session" },
  { k: "side", h: "Yön", fixed: ["Long", "Short"], demo: true },
  { k: "setup", h: "Setup", list: "setup", free: true },
  { k: "bias", h: "Üst zaman yönü", fixed: ["Bullish", "Bearish", "Nötr"], shown: ["Yükseliş", "Düşüş", "Yatay"] },
  { k: "lots", h: "Lot", type: "number", demo: true },
  { k: "riskUsd", h: "Risk ($)", type: "number", demo: true },
  { k: "entryPrice", h: "Giriş", type: "number", demo: true },
  { k: "stopPrice", h: "Stop", type: "number", demo: true },
  { k: "targetPrice", h: "TP", type: "number", demo: true },
  { k: "exitPrice", h: "Çıkış", type: "number", demo: true },
  { k: "overnight", h: "Gece taşındı?", fixed: ["Evet", "Hayır"] },
  { k: "pnl", h: "K/Z ($)", type: "number", demo: true, title: "komisyon dahil" },
  { k: "planRR", h: "Plan R:R", auto: true },
  { k: "r", h: "Sonuç R", auto: true },
  { k: "result", h: "Sonuç", auto: true },
  { k: "mae", h: "MAE (R)", auto: true, title: "Açıkken gidilen en kötü nokta, R olarak: (en kötü fiyat − giriş) ÷ (giriş − stop)\nDemo işlemlerinde sunucu ölçer (long bid'le, short ask'le)" },
  { k: "mfe", h: "MFE (R)", auto: true, title: "Açıkken gidilen en iyi nokta, R olarak: (en iyi fiyat − giriş) ÷ (giriş − stop)\nSonuç R'den büyükse aradaki fark masada kalan" },
  { k: "riskPct", h: "Risk %", auto: true },
  { k: "balance", h: "Bakiye", auto: true },
  { k: "dailyPnl", h: "Günlük K/Z", auto: true },
  { k: "dd", h: "Zirveden drawdown %", auto: true },
  { k: "rulesOk", h: "Kurallara uydum?", fixed: ["Evet", "Hayır"] },
  { k: "emotion", h: "Duygu", list: "emotion" },
  { k: "lesson", h: "Hata / Ders", type: "text", wide: true },
  { k: "shot", h: "Ekran görüntüsü", type: "url" },
  { k: "note", h: "Not", type: "text", wide: true },
  { k: "lossRun", h: "Zarar serisi", auto: true },
  { k: "winRun", h: "Kazanç serisi", auto: true },
];

// The Backtest sheet: replay trades, scored in net R after costs.
const BT_COLS = [
  { k: "no", h: "No", auto: true },
  { k: "date", h: "Tarih", type: "date" },
  { k: "day", h: "Gün", auto: true },
  { k: "time", h: "Saat (TR)", type: "time" },
  { k: "symbol", h: "Sembol", list: "symbol", free: true },
  { k: "session", h: "Seans / KZ", list: "session" },
  { k: "side", h: "Yön", fixed: ["Long", "Short"] },
  { k: "setup", h: "Setup", list: "setup", free: true },
  { k: "bias", h: "Üst zaman yönü", fixed: ["Bullish", "Bearish", "Nötr"], shown: ["Yükseliş", "Düşüş", "Yatay"] },
  { k: "interval", h: "Giriş TF", list: "tf" },
  { k: "ruleVersion", h: "Kural sürümü", list: "version" },
  { k: "sample", h: "Örneklem", fixed: ["Geliştirme", "Kör test"] },
  { k: "entryPrice", h: "Giriş", type: "number" },
  { k: "stopPrice", h: "Stop", type: "number" },
  { k: "targetPrice", h: "TP", type: "number" },
  { k: "exitPrice", h: "Çıkış", type: "number" },
  { k: "manualR", h: "Manuel R", type: "number", title: "fiyatsız işlemde sonuç, R olarak" },
  { k: "mfeR", h: "MFE (R)", type: "number", title: "stop vurulana kadar (en geç gün sonu) lehine gidilen en uzak nokta" },
  { k: "planRR", h: "Plan R:R", auto: true },
  { k: "gross", h: "Brüt R", auto: true },
  { k: "cost", h: "Maliyet (R)", auto: true },
  { k: "net", h: "Net R", auto: true },
  { k: "result", h: "Sonuç", auto: true },
  { k: "cum", h: "Kümülatif net R", auto: true },
  { k: "btdd", h: "Drawdown (R)", auto: true },
  { k: "rulesOk", h: "Tüm kurallar sağlandı?", fixed: ["Evet", "Hayır"] },
  { k: "shot", h: "Ekran görüntüsü", type: "url" },
  { k: "note", h: "Not", type: "text", wide: true },
  { k: "lossRun", h: "Zarar serisi", auto: true },
  { k: "winRun", h: "Kazanç serisi", auto: true },
  { k: "check", h: "Kontrol", auto: true },
  { k: "trial", h: "Deneme no", auto: true },
  { k: "trialPct", h: "Deneme K/Z %", auto: true },
  { k: "dayPct", h: "Gün K/Z % (deneme içi)", auto: true },
  { k: "challenge", h: "Challenge", auto: true },
];

const isBT = () => state.tab === "backtest" || state.tab === "analysis";

/* ── loading ────────────────────────────────────────────────────────── */

export const loadBook = guard(async () => {
  if (!state.wired) wire();
  // The first visit shows the page's shape until the trades arrive; later
  // visits keep the last page up while it refreshes.
  if (!state.settings) {
    paintHead();
    const block = (name, n = 1) => Array.from({ length: n }, () => el("div", { class: `skel ${name}` }));
    $("#bk-body").replaceChildren(state.tab === "journal" && state.view !== "list"
      ? el("div", { class: "skel-month" }, [...block("accounts"), ...block("figures"), ...block("day", 35)])
      : el("div", { class: "skel-list" }, [...block("head"), ...block("row", 8)]));
  }
  const [trades, settings, demo] = await Promise.all([
    api("/api/journal"),
    api("/api/book/settings"),
    api("/api/demo").catch(() => null),
  ]);
  state.trades = trades || [];
  state.settings = settings;
  state.demoStarts = demo?.starts || {};
  state.demoBooks = demo?.books || {};
  render();
  // The page it opened on (the last one used, unless an address said) is
  // now known: the address follows it.
  moved("replace");
});

// Where the Journal is — its page, its view, the month or day shown, the
// trade picked — has an address (/journal/2026-11-05, /journal/liste/42).
// The app hears of each move here, "push" for a move to another place and
// "replace" for a step within one, and can open a place from an address.
let routeHook = () => {};
export function onBookRoute(fn) { routeHook = fn; }
// A move to another place also closes a phone's open trade (panelSheet).
const moved = (how) => { if (how === "push") panelSheet(false); routeHook(how); };

// On a phone the list's selected trade opens over the list, full screen, when
// it is picked (not when the list picks its first row by itself); "← Liste"
// or a move elsewhere puts it away.
const onPhone = () => matchMedia(PHONE).matches;
function panelSheet(open) {
  $("#view-book")?.classList.toggle("bk-sheet-open", !!open && onPhone());
}
export const bookRoute = () => ({ page: state.tab, view: state.view, month: state.month, day: state.day, sel: state.sel });
const PAGES = ["journal", "backtest", "stats", "trials", "analysis", "settings"];
function place(r) {
  if (PAGES.includes(r.page)) {
    state.tab = r.page;
    // Settings are looked at and left: the Journal does not open on them.
    try { if (r.page !== "settings") localStorage.setItem(PAGE_KEY, r.page); } catch { /* private window */ }
  }
  if (r.view) state.view = r.view;
  if (r.month) state.month = r.month;
  if (r.day) state.day = r.day;
  if (r.sel !== undefined) { state.sel = r.sel; state.selDraft = null; }
  state.fromAddress = true;
}
export function openBookRoute(r) {
  place(r);
  // What was asked for can be newer than the trades held here, and would give way to
  // another account or trade: it is drawn once they are read again, as the page is shown.
  const here = (ok) => state.trades.some(ok), { filter } = state;
  if (state.settings && (!filter || filter in state.demoBooks || here((t) => t.account === filter)) && (!r.sel || here((t) => t.id === r.sel))) render();
}

function wire() {
  state.wired = true;
  if (!state.fromAddress) {
    try { state.tab = localStorage.getItem(PAGE_KEY) || "journal"; } catch { /* private window */ }
    try { state.view = localStorage.getItem(VIEW_KEY) === "list" ? "list" : "calendar"; } catch { /* idem */ }
  }
  for (const b of $$("#bk-mode button")) b.addEventListener("click", () => {
    state.view = b.dataset.mode;
    try { localStorage.setItem(VIEW_KEY, state.view); } catch { /* private window */ }
    render();
    moved("push");
  });
  $("#bk-excel").addEventListener("click", (ev) => openExcelMenu(ev.currentTarget));
  for (const b of $$(".bk-tab, #bk-bt button, #bk-settings")) b.addEventListener("click", () => {
    place({ page: b.dataset.page });
    if (state.settings) render();
    moved("push");
  });
  $("#bk-new").addEventListener("click", addDraft);
  $("#bk-import-file").addEventListener("change", guard(pickImport));
  $("#bk-import-cancel").addEventListener("click", () => $("#bk-import-dialog").close());
  $("#bk-import-settings").addEventListener("change", importButton);
  $("#bk-import-form").addEventListener("submit", (ev) => { ev.preventDefault(); guard(commitImport)(); });
  $("#bk-import-dialog").addEventListener("close", () => { state.importing = null; });
  // The list by keyboard: ↑/↓ pick the row above or below, Enter goes into
  // its card, Esc from the card comes back to the row. Typing in a field or
  // an open dialog keeps the keys for themselves.
  document.addEventListener("keydown", (ev) => {
    if ($("#view-book").hidden || !$("#bk-list-body") || document.querySelector("dialog[open]")) return;
    const typing = ev.target.closest?.("input, select, textarea");
    if (ev.key === "Escape" && typing && ev.target.closest("#bk-panel")) {
      ev.target.blur();
      $("#bk-list-body tr.sel")?.focus();
      return;
    }
    if (typing || ev.metaKey || ev.ctrlKey || ev.altKey) return;
    if (ev.key === "ArrowDown" || ev.key === "ArrowUp") {
      ev.preventDefault();
      const rows = $$("#bk-list-body tr.bk-row");
      const at = rows.findIndex((r) => r.classList.contains("sel"));
      const next = rows[Math.max(0, Math.min(rows.length - 1, at + (ev.key === "ArrowDown" ? 1 : -1)))];
      if (!next) return;
      next.click();
      const row = $("#bk-list-body tr.sel");
      row?.focus({ preventScroll: true });
      row?.scrollIntoView({ block: "nearest" });
    } else if (ev.key === "Enter" && !ev.target.closest("button")) {
      const first = $("#bk-panel .dj-card input, #bk-panel .dj-card select");
      if (first) { ev.preventDefault(); first.focus(); }
    }
  });
  // A demo fill or close, or a trade saved elsewhere, changes the sheet.
  onLive("demo", () => { if (!$("#view-book").hidden) softReload(); });
  onLive("prop", () => { if (!$("#view-book").hidden) softReload(); });
  onLive("resync", () => { if (!$("#view-book").hidden) softReload(); });
}

// softReload re-reads the trades without disturbing a cell being typed into.
let reloadTimer = 0;
function softReload() {
  clearTimeout(reloadTimer);
  reloadTimer = setTimeout(async () => {
    if ($("#bk-body")?.contains(document.activeElement)) { softReload(); return; }
    try {
      const [trades, demo] = await Promise.all([api("/api/journal"), api("/api/demo")]);
      Object.assign(state, { trades: trades || [], demoStarts: demo.starts || {}, demoBooks: demo.books || {} });
      render();
    } catch { /* the next event retries */ }
  }, 600);
}

// renderFilter draws the accounts as tabs: the total of them all, then one for
// each demo and each other account, with how it stands: under a firm's rules a
// mark before its name and its place between losing and passing. A journal of
// one account needs none.
const DEMO_STATE = { open: "sürüyor", passed: "geçti", failed: "kaldı", left: "bırakıldı" };
const MARK = { open: '<circle cx="8" cy="8" r="2.6"/>', passed: '<path d="m5 8.3 2.1 2.1L11 6"/>', failed: '<path d="m5.7 5.7 4.6 4.6m0-4.6-4.6 4.6"/>', left: '<path d="M5.4 8h5.2"/>' };
// stateWord is that in a word: a funded account has no test to fail, it is closed.
const stateWord = (name, kind) => (kind === "failed" && state.demoBooks[name]?.pays ? "kapandı" : DEMO_STATE[kind]);
const mark = (kind, word) => el("span", { class: `bk-mark ${kind}`, role: "img", "aria-label": word, html: `<svg viewBox="0 0 16 16" aria-hidden="true">${MARK[kind]}</svg>` });

// placeOf is that place, null for an account nothing holds to a rule. One that
// ended stands at the end it reached, whatever its last trade made of it.
function placeOf(a) {
  const b = state.demoBooks[a.name], start = state.demoStarts[a.name];
  if (!start || !ruled(b)) return null;
  const floor = b.floor || start - (b.maxLimit || b.dayLimit || 0), target = b.target > 0 ? start + b.target : 0;
  const now = a.state === "failed" ? floor : a.state === "passed" && target ? target : start + (a.pnl || 0) - a.taken;
  return standBar({ floor, start, target, now }, true);
}

function renderFilter() {
  // The Journal opens on one account, the one last traded or that of the trade its
  // address names, when there are several: balances and drawdowns of different
  // accounts do not add up.
  if (!state.filterInit) {
    state.filterInit = true;
    const named = state.trades.find((t) => t.id === state.sel);
    if (accountBook(state.trades, state.demoBooks).length > 1) state.filter = (named ? named.account : latestAccount(state.trades)) || "";
  }
  // A demo asked for by name is shown though none of its trades is kept here.
  const list = accountBook(state.trades, state.demoBooks, state.filter);
  if (!list.some((a) => a.name === state.filter)) state.filter = "";
  const all = state.trades.filter((t) => t.book !== "backtest"), made = all.filter((t) => typeof t.pnl === "number");
  const tab = (name, text, parts, kind = "", place = null) => el("button", {
    type: "button", class: "bk-acct" + (name === state.filter ? " on" : ""), "data-account": name, "data-state": kind || null, "aria-pressed": String(name === state.filter),
    title: kind ? `${text} · ${stateWord(name, kind)}` : null, onclick: () => { state.filter = name; render(); },
  }, [el("b", {}, [kind ? mark(kind, stateWord(name, kind)) : null, text]), el("small", {}, parts.filter(Boolean)), place]);
  const sum = (v) => (v === null ? null : el("span", { class: sign(cents(v)), "data-money": "", text: usdText(v) }));
  state.tabs = list.length > 1;
  refill($("#bk-accounts"),
    tab("", "Toplam", [`${all.filter((t) => !t.gone).length} işlem `, sum(made.length ? made.reduce((n, t) => n + t.pnl, 0) : null)]),
    ...list.map((a) => {
      const place = placeOf(a), text = nameOf(a.name);
      return place && MARK[a.state] ? tab(a.name, text, [sum(a.pnl) || (a.n ? `${a.n} açık` : "işlem yok")], a.state, place) : tab(a.name, text, [`${a.n} işlem `, sum(a.pnl)]);
    }));
  $("#bk-accounts .on")?.scrollIntoView({ block: "nearest", inline: "nearest" });
}

/* ── rendering ──────────────────────────────────────────────────────── */

// shown is the trades of the open page: the backtest's, or the journal's
// under the account filter.
function shown() {
  if (isBT()) return state.trades.filter((t) => t.book === "backtest");
  return state.trades.filter((t) => t.book !== "backtest" && (!state.filter || t.account === state.filter));
}

function computeRows() {
  if (isBT()) return (state.all = btRows(shown(), state.settings));
  state.all = rows(shown(), settingsNow(), startFor());
  // What a trade put at risk is a share of its own account, not of several together.
  if (mixed()) {
    for (const name of accountsShown()) {
      const own = rows(shown().filter((t) => t.account === name), state.settings, state.demoStarts[name] || state.settings.startBalance);
      const risk = new Map(own.map((x) => [x.t, x.riskPct]));
      for (const x of state.all) if (risk.has(x.t)) x.riskPct = risk.get(x.t);
    }
  }
  return state.all.filter((x) => !x.t.gone);
}

// goneSums is what the demos shown made without a trade here: said under the trades of a
// day or a list, since the sums have it and stand as the demo itself does.
function goneSums(all) {
  const of = (kind) => all.filter((x) => x.t.gone === kind), cut = of("deleted"), part = of("part");
  const line = (text, xs, tip) => (xs.length ? { text, tip, made: xs.reduce((n, x) => n + x.t.pnl, 0) } : null);
  return [
    line(`Journal'dan silinen ${cut.length} işlem`, cut, "Silmek demonun bakiyesini değiştirmez; bu yüzden toplamlara girer"),
    line("Açık işlemden alınan kısım", part, "Kısmi kapanışların K/Z'si; kalanı kapanınca işlemin kendisine yazılır"),
  ].filter(Boolean);
}
const goneLines = (all) => goneSums(all).map(({ text, tip, made }) => el("div", { class: "bk-kv bk-gone" },
  [el("span", { text }), el("b", { class: sign(cents(made)), text: usdText(made), title: tip, "data-money": "" })]));

// takenLine is what the payouts took out of the account shown: no loss, but why its
// balance is lower than what it made.
function takenLine(all) {
  const paid = all.filter((x) => x.t.gone === "payout"), sum = paid.reduce((n, x) => n + x.t.taken, 0);
  return paid.length ? el("div", { class: "bk-kv" }, [el("span", { text: "Çekilen ödeme" }),
    el("b", { text: `${fmtN(sum)} $`, title: "Fonlanmış hesaptan alınan ödeme: bakiyeden düşer, zarar sayılmaz", "data-money": "" })]) : null;
}

// fundedShown is the funded demos among the accounts shown, with what they have paid: a
// running one is there before its first trade.
function fundedShown() {
  const names = new Set(accountsShown());
  if (!state.filter) for (const [name, b] of Object.entries(state.demoBooks)) if (b.state === "open") names.add(name);
  return [...names].filter((name) => state.demoBooks[name]?.pays).map((name) => ({ name, text: nameOf(name), book: state.demoBooks[name] }));
}

// bookAccount has the Journal open on one account's trades, for a page that leads to
// one of them (Pano); without a name, on all of them.
export function bookAccount(name = "") {
  Object.assign(state, { filter: name, filterInit: true });
}

// showAccount opens the Journal's list on one account's trades.
function showAccount(name) {
  Object.assign(state, { filter: name, tab: "journal", view: "list", sel: null });
  render();
  moved("push");
}

// accountsShown is the account picked, or the named ones among the shown trades.
function accountsShown() {
  return new Set(state.filter ? [state.filter] : shown().map((t) => t.account).filter(Boolean));
}

// nameOf is what an account is called: a free demo as on every other page.
const nameOf = (name) => (state.demoBooks[name] ? demoName({ name }) : name);

// demoShown is the demo everything shown belongs to, held to a firm's rules; null
// where there are several accounts, or one nothing holds.
function demoShown() {
  const [one, more] = accountsShown(), book = state.demoBooks[one];
  return !more && ruled(book) ? book : null;
}

// overDay is whether date broke the daily limit. A demo's firm counts its own day, and
// what is open: the demo says on which one it ended. Where the limit only stops the
// day's trading, the day's own trades have to say.
function overDay(date, pnl = null) {
  const demo = demoShown(), limit = dayLimit();
  if (demo && !demo.dayPauses) return demo.reason === "daily" && trParts(demo.ended).date === date;
  return pnl !== null && limit > 0 && pnl <= -limit;
}

// startFor is the balance the shown rows run from: a demo's own when the
// trades shown are all of that demo — picked or not; the total of a
// demo-only journal ran 100,000 $ of trades from a 10,000 $ start and drew
// −113.9% — and the settings' otherwise.
function startFor() {
  const [one, more] = accountsShown();
  return (!more && state.demoStarts[one]) || state.settings.startBalance;
}

// settingsNow is the rules the shown trades are held to: the firm's, when they
// are all of one demo run under it, and the settings' otherwise.
function settingsNow() {
  const b = demoShown(), start = startFor();
  if (!b) return state.settings;
  return { ...state.settings, profitTarget: (b.target || 0) / start, dailyLimit: (b.dayLimit || 0) / start, maxDrawdown: b.maxLimit / start };
}

// mixed is several accounts shown together. Their trades add up but their
// balances do not, so the return, the drawdown and the limits, all taken
// against one start, wait for an account to be picked.
function mixed() {
  return !isBT() && accountsShown().size > 1;
}

// dayLimit is the daily loss limit in dollars, 0 when there is none to hold
// the shown trades to.
function dayLimit() {
  return mixed() ? 0 : startFor() * settingsNow().dailyLimit;
}

// paintHead says which page this is and shows its tools: known before the
// trades are, so it does not change under the eye when they come.
function paintHead() {
  // The analysis of the replays is a side of their book, not a page beside it.
  for (const b of $$(".bk-tab")) b.classList.toggle("on", b.dataset.page === (state.tab === "analysis" ? "backtest" : state.tab));
  for (const b of $$("#bk-bt button")) { b.classList.toggle("on", b.dataset.page === state.tab); b.setAttribute("aria-pressed", String(b.dataset.page === state.tab)); }
  $("#bk-bt").hidden = !isBT();
  $("#bk-settings").classList.toggle("on", state.tab === "settings");
  $("#bk-new").hidden = state.tab !== "journal" && state.tab !== "backtest";
  $("#bk-excel").hidden = state.tab === "stats" || state.tab === "trials" || state.tab === "analysis";
  // The count belongs to a sheet; the month and the day carry their own.
  $("#bk-count").hidden = !(state.tab === "backtest" || (state.tab === "journal" && state.view === "list"));
  $("#bk-mode").hidden = state.tab !== "journal";
  for (const b of $$("#bk-mode button")) b.classList.toggle("on", b.dataset.mode === (state.view === "list" ? "list" : "calendar"));
}

function render() {
  if (!state.settings) return;
  renderFilter();
  paintHead();
  $("#bk-accounts").hidden = !state.tabs || (state.tab !== "journal" && state.tab !== "stats");
  state.rows = computeRows();
  const body = $("#bk-body");
  // A new page (another tab, view, day or account) settles in; a refresh of
  // the same page is drawn in place, with nothing moving.
  const key = `${state.tab}|${state.view}|${state.day}|${state.filter}`;
  if (key !== state.pageKey) {
    state.pageKey = key;
    body.classList.remove("bk-swap");
    void body.offsetWidth; // restart the animation
    body.classList.add("bk-swap");
  }
  body.classList.toggle("bk-fill", state.tab === "journal" && state.view !== "list");
  if (state.tab === "journal" && state.view === "day" && state.day) renderDay(body);
  else if (state.tab === "journal" && state.view !== "list") renderCalendar(body);
  else if (state.tab === "journal" || state.tab === "backtest") renderSheet(body);
  else if (state.tab === "stats") renderStats(body);
  else if (state.tab === "trials") guard(renderTrials)(body, () => state.tab === "trials", showAccount);
  else if (state.tab === "analysis") renderAnalysis(body);
  else renderSettings(body);
  $("#bk-count").textContent = `${state.rows.length} işlem`;
}

const fmtN = (v, d = 2) => (v === null || v === undefined || !isFinite(v) ? "" : minus(v.toLocaleString(NUM_LOCALE, { minimumFractionDigits: d, maximumFractionDigits: d })));
const fmtPct = (v, d = 2) => (v === null || v === undefined || !isFinite(v) ? "" : minus(`${(v * 100).toFixed(d)}%`));
const sign = (v) => (v > 0 ? "pos" : v < 0 ? "neg" : "");
const cents = (v) => Math.round(v * 100); // as it is written: 0.00 is neither

// cellValue is what an input shows for a column of a row.
function inputValue(c, x) {
  const t = x.t;
  switch (c.k) {
    case "date": return x.date;
    case "time": return x.time;
    case "symbol": return t.symbol ? ticker(t.symbol) : "";
    case "side": return t.side === "short" ? "Short" : t.side === "long" ? "Long" : "";
    case "session": return x.session;
    case "overnight": return x.overnight;
    default: {
      const v = t[c.k];
      const zeroIsValue = c.k === "pnl" || c.k === "manualR" || c.k === "mfeR";
      return v === null || v === undefined || v === 0 && c.type === "number" && !zeroIsValue ? "" : String(v);
    }
  }
}

function optionsFor(c) {
  if (c.fixed) return c.fixed;
  const list = state.settings.lists[c.list] || [];
  return c.k === "account" ? list.filter((a) => !state.demoBooks[a]) : list; // a demo files its trades itself
}

// textOf is how a choice is read, where the journal keeps another word for it.
const textOf = (c, v) => (c.k === "account" ? nameOf(v) : c.shown?.[c.fixed.indexOf(v)] || v);

// The list (Journal and Backtest): a table to read, newest first, and the
// selected trade's card beside it, where it is edited. The workbook's every
// column stays in the Excel import and export; on screen a row is what tells
// trades apart, and a card is where one is filled in. k is the column's name to
// style.css: the heading is worded anew and translated.
const LIST_COLS = {
  journal: [
    { k: "date", h: "Tarih", v: (x) => `${dayShort(x.on)} ${trParts(x.end).time}`, tip: (x) => (x.on === x.date ? "" : `Açılış ${dayShort(x.date)} ${x.time}`) },
    { k: "account", h: "Hesap", v: (x) => nameOf(x.t.account) || "—", all: true },
    { k: "symbol", h: "Sembol", v: (x) => (x.t.symbol ? ticker(x.t.symbol) : "—") },
    { k: "side", h: "Yön", v: (x) => sideText(x.t.side), c: (x) => sideCls(x.t.side) },
    { k: "setup", h: "Setup", v: (x) => x.t.setup || "—", wide: true },
    { k: "session", h: "Seans", v: (x) => x.session || "—", c: () => "muted" },
    { k: "r", h: "R", r: true, v: (x) => (typeof x.r === "number" ? rText(x.r) : "—"), c: (x) => sign(x.r) },
    { k: "pnl", h: "K/Z", r: true, v: (x) => (typeof x.t.pnl === "number" ? usdText(x.t.pnl) : "—"), c: (x) => sign(x.t.pnl) },
    { k: "rules", h: "Kural", v: (x) => (x.t.rulesOk === "Evet" ? "✓" : x.t.rulesOk === "Hayır" ? "✕" : "—"), c: (x) => (x.t.rulesOk === "Evet" ? "pos" : x.t.rulesOk === "Hayır" ? "neg" : "muted") },
  ],
  backtest: [
    { k: "date", h: "Tarih", v: (x) => `${dayShort(x.date)} ${x.time || ""}` },
    { k: "symbol", h: "Sembol", v: (x) => (x.t.symbol ? ticker(x.t.symbol) : "—") },
    { k: "setup", h: "Setup", v: (x) => x.t.setup || "—", wide: true },
    { k: "session", h: "Seans", v: (x) => x.session || "—", c: () => "muted" },
    { k: "version", h: "Sürüm", v: (x) => x.t.ruleVersion || "—" },
    { k: "sample", h: "Örneklem", v: (x) => x.t.sample || "—", c: () => "muted" },
    { k: "net", h: "Net R", r: true, v: (x) => (typeof x.net === "number" ? rText(x.net) : "—"), c: (x) => sign(x.net) },
    { k: "mfe", h: "MFE", r: true, v: (x) => (typeof x.t.mfeR === "number" ? `${fmtN(x.t.mfeR)}R` : "—"), c: () => "muted" },
    { k: "check", h: "", v: (x) => (x.check ? "!" : ""), c: (x) => (x.check ? "bk-alarm" : ""), tip: (x) => x.check || "" },
  ],
};
const sideText = (s) => (s === "short" ? "Short" : s === "long" ? "Long" : "—");
const sideCls = (s) => (s === "short" ? "neg" : s === "long" ? "pos" : "muted");
const listCols = () => LIST_COLS[state.tab === "backtest" ? "backtest" : "journal"].filter((c) => !c.all || !state.filter);
// listed is the trades in the list's order: the open ones, then the last to end first.
const listed = () => (isBT() ? [...state.rows].reverse() : [...state.rows].reverse().sort((a, b) => isOpen(b.t) - isOpen(a.t)));

function renderSheet(body) {
  body.innerHTML = "";
  // The selection survives a redraw while its trade is still listed.
  if (state.sel !== null && !state.rows.some((x) => x.t.id === state.sel)) state.sel = null;
  if (state.selDraft && !state.drafts.includes(state.selDraft)) state.selDraft = null;
  if (state.sel === null && !state.selDraft && state.rows.length) state.sel = listed()[0].t.id;
  for (const name of ["symbol", "setup"]) {
    const dl = el("datalist", { id: `bk-dl-${name}` });
    for (const v of state.settings.lists[name] || []) dl.append(el("option", { value: v }));
    body.append(dl);
  }
  if (!state.rows.length && !state.drafts.length) {
    body.append(el("div", { class: "bk-blank" }, [
      el("p", { text: isBT() ? "Henüz backtest işlemi yok." : "Henüz işlem yok." }),
      el("button", { type: "button", class: "primary small", text: isBT() ? "+ Backtest işlemi" : "+ İşlem", onclick: addDraft }),
    ]));
    return;
  }
  const table = el("table", { class: "bk-list" }, [
    el("thead", {}, [el("tr", {}, listCols().map((c) => el("th", { class: (c.r ? "r" : "") + (c.wide ? " wide" : ""), text: c.h })))]),
    el("tbody", { id: "bk-list-body" }),
    el("tfoot", { id: "bk-list-gone" }),
  ]);
  const panel = el("aside", { class: "bk-panel", id: "bk-panel" });
  body.append(el("div", { class: "bk-split" }, [el("div", { class: "bk-list-wrap" }, [table]), panel]));
  fillList();
  fillPanel();
}

// fillList draws the table's rows: drafts first, then the trades.
function fillList() {
  const tb = $("#bk-list-body");
  if (!tb) return;
  const cs = listCols();
  const rowsOut = [];
  for (const d of state.drafts) {
    rowsOut.push(el("tr", { class: "bk-row bk-draft" + (state.selDraft === d ? " sel" : ""), onclick: () => { state.selDraft = d; state.sel = null; fillList(); fillPanel(); panelSheet(true); } },
      [el("td", { colspan: String(cs.length), class: "muted", text: `Yeni işlem · ${d.symbol || "sembol, yön ve giriş bekleniyor"}` })]));
  }
  for (const x of listed()) {
    const tr = el("tr", { class: "bk-row" + (x.t.source === "demo" ? " bk-demo" : "") + (state.sel === x.t.id ? " sel" : ""), "data-id": String(x.t.id), tabindex: "0" },
      cs.map((c) => el("td", { class: [c.r ? "r" : "", c.c ? c.c(x) : "", c.wide ? "wide" : ""].join(" ").trim(), text: c.v(x), title: c.tip ? c.tip(x) : null, "data-c": c.k })));
    const pick = () => { state.sel = x.t.id; state.selDraft = null; fillList(); fillPanel(); moved("replace"); panelSheet(true); };
    tr.addEventListener("click", pick);
    tr.addEventListener("keydown", (ev) => { if (ev.key === "Enter") pick(); });
    rowsOut.push(tr);
  }
  tb.replaceChildren(...rowsOut);
  const cols = listCols(), at = cols.findIndex((c) => c.k === "pnl");
  $("#bk-list-gone").replaceChildren(...goneSums(state.all).map(({ text, tip, made }) => el("tr", { title: tip },
    [el("td", { colspan: at, text }), el("td", { class: `r ${sign(cents(made))}`, "data-c": "pnl", text: usdText(made) }), el("td", { colspan: cols.length - at - 1 })])));
}

// fillPanel shows the selected trade's card, the one place it is edited.
function fillPanel() {
  const panel = $("#bk-panel");
  if (!panel) return;
  const x = state.selDraft ? draftRow(state.selDraft) : state.rows.find((y) => y.t.id === state.sel);
  if (!x) {
    panel.replaceChildren(el("p", { class: "muted bk-panel-empty", text: "Ayrıntısını görmek ve düzenlemek için bir işlem seç." }));
    return;
  }
  // The bar only a phone shows (style.css): back to the list.
  const bar = el("div", { class: "bk-panel-bar" }, [
    el("button", { type: "button", class: "ghost bk-panel-back", text: "← Liste", onclick: () => panelSheet(false) }),
  ]);
  panel.replaceChildren(bar, cardNode(x, state.selDraft || null));
}

function draftRow(d) {
  return { t: d, no: "", date: d.date, time: d.time, day: DAYS[(new Date(d.date + "T12:00:00Z").getUTCDay() + 6) % 7], session: d.sessionTag || "", overnight: d.overnight || "", draft: true };
}

function inputFor(c, x, draft) {
  const v = inputValue(c, x);
  let node;
  if (c.fixed || (c.list && !c.free)) {
    node = el("select", {}, [el("option", { value: "", text: "" }), ...optionsFor(c).map((o) => el("option", { value: o, text: textOf(c, o) }))]);
    if (v && !optionsFor(c).includes(v)) node.append(el("option", { value: v, text: textOf(c, v) }));
    node.value = v;
  } else {
    const type = c.type === "number" ? "number" : c.type === "date" ? "date" : c.type === "time" ? "time" : c.type === "url" ? "url" : "text";
    node = el("input", { type, value: v, step: type === "number" ? "any" : null, list: c.free ? `bk-dl-${c.list}` : null, placeholder: c.k === "shot" ? "https://…" : "" });
  }
  node.className = "bk-in" + (c.wide ? " wide" : "");
  // Each field saves on its own; a brief ✓ beside it says it did, a red
  // edge that it did not (the value goes back and the error is shown).
  node.addEventListener("change", guard(async () => {
    const raw = node.value, field = () => (node.isConnected ? node.closest(".dj-f") : fieldOf(x.t.id, c.k));
    try {
      await edit(x, c, raw, draft);
      const now = field()?.querySelector(".bk-in");
      if (now && now !== node && now !== document.activeElement) now.value = raw;
      flashField(field(), "saved");
    } catch (err) {
      flashField(field(), "failed");
      throw err;
    }
  }));
  return node;
}

// fieldOf is where a trade's field stands now: saving a draft redraws its card.
const fieldOf = (id, k) => $(`#bk-body .dj-card[data-id="${id}"] .dj-f[data-k="${k}"]`);

// keepTyping redraws the page under a field that is being typed in and puts the
// typing back into the field's new self, which saves when it is left as the old
// one would have. id is the trade's, for a draft that has just become one.
function keepTyping(redraw, id = null) {
  const from = document.activeElement, f = from?.closest?.("#bk-body .dj-card .dj-f");
  const typed = from?.value, trade = id ?? f?.closest(".dj-card").dataset.id;
  redraw();
  const to = f && !from.isConnected && fieldOf(trade, f.dataset.k)?.querySelector(".bk-in");
  if (!to) return;
  to.focus();
  if (to.value === typed) return;
  to.value = typed;
  const left = () => to.dispatchEvent(new Event("change"));
  to.addEventListener("blur", left, { once: true });
  to.addEventListener("change", () => to.removeEventListener("blur", left), { once: true });
}

function flashField(field, cls) {
  if (!field?.isConnected) return;
  field.classList.remove("saved", "failed");
  void field.offsetWidth; // restart the animation
  field.classList.add(cls);
  setTimeout(() => field.classList.remove(cls), 1600);
}

/* ── editing ────────────────────────────────────────────────────────── */

// apply writes one typed cell into a trade, the way the journal stores it.
function apply(t, c, raw) {
  const v = raw.trim();
  const n = v === "" ? null : Number(v.replace(",", "."));
  switch (c.k) {
    case "date": case "time": {
      const now = trParts(t.entryTime);
      const date = c.k === "date" ? v : now.date;
      const time = c.k === "time" ? v : now.time;
      if (!date) return;
      // An exit nobody timed stands at the entry and goes with it: the trade counts there.
      const untimed = isSet(t.exitTime) && Date.parse(t.exitTime) === Date.parse(t.entryTime);
      t.entryTime = fromTR(date, time || "00:00");
      if (untimed || (isSet(t.exitTime) && Date.parse(t.exitTime) < Date.parse(t.entryTime))) t.exitTime = t.entryTime;
      return;
    }
    case "symbol": t.symbol = v.toUpperCase(); return;
    case "side": t.side = v === "Short" ? "short" : v === "Long" ? "long" : ""; return;
    case "session": t.sessionTag = v; return;
    case "pnl": case "riskUsd": case "manualR": case "mfeR": t[c.k] = n === null || !isFinite(n) ? null : n; return;
    case "lots": case "entryPrice": case "stopPrice": case "targetPrice":
      t[c.k] = n === null || !isFinite(n) ? 0 : n; return;
    case "exitPrice": {
      t.exitPrice = n === null || !isFinite(n) ? 0 : n;
      if (t.exitPrice > 0) {
        // How it ended, as the journal names it: at the target, at the stop,
        // or anywhere else by hand.
        t.outcome = t.exitPrice === t.targetPrice ? "target" : t.exitPrice === t.stopPrice ? "stop" : "manual";
        if (!isSet(t.exitTime) || Date.parse(t.exitTime) < Date.parse(t.entryTime)) t.exitTime = t.entryTime;
      } else {
        t.outcome = "open";
        t.exitTime = null;
      }
      return;
    }
    default: t[c.k] = v;
  }
}

// Cells are saved one at a time: one typed while the last is on its way starts
// from what that one made of the trade, or it would undo it, and save a draft
// twice.
let saving = Promise.resolve();
function edit(...cell) {
  const next = () => save(...cell);
  return (saving = saving.then(next, next));
}

async function save(x, c, raw, draft) {
  if (draft && !draft.id) {
    if (c.k === "date") draft.date = raw;
    if (c.k === "time") draft.time = raw;
    apply(draft, c, raw);
    // Complete enough to save: a symbol, a side and an entry — or, on the
    // backtest, a result typed in as R.
    if (draft.symbol && draft.side && (draft.entryPrice > 0 || (draft.book === "backtest" && typeof draft.manualR === "number"))) {
      const { date, time, ...t } = draft;
      const saved = await post("/api/journal", t);
      document.dispatchEvent(new Event("journal-changed")); // the chart's trade arrows
      // The trade being typed stays a form once it is saved.
      editingCards.add(String(saved.id));
      draft.id = saved.id; // what is typed into its old card from here on is the trade's
      state.drafts = state.drafts.filter((d) => d !== draft);
      if (state.selDraft === draft) { state.selDraft = null; state.sel = saved.id; }
      state.trades.push(saved);
      if (state.filter && saved.book !== "backtest") state.filter = saved.account; // the trade stays in sight
      keepTyping(render, saved.id);
      toast("İşlem kaydedildi");
    }
    return;
  }
  // The trade as last saved, not as it was when the row was drawn: two cells
  // typed one after the other must not have the second undo the first.
  const t = structuredClone(state.trades.find((y) => y.id === x.t.id) || x.t);
  apply(t, c, raw);
  try {
    const saved = await post("/api/journal", t);
    document.dispatchEvent(new Event("journal-changed")); // the chart's trade arrows
    state.trades = state.trades.map((y) => (y.id === saved.id ? saved : y));
  } catch (err) {
    keepTyping(render); // put the cell back as it was
    throw err;
  }
  if (c.k === "account" || c.k === "pnl") renderFilter();
  refreshAuto();
}

// refreshAuto recomputes the grey columns in place, leaving the inputs, and
// whatever has focus, alone.
function refreshAuto() {
  state.rows = computeRows();
  if (state.tab === "journal" && state.view === "day") return refreshDay();
  if ($("#bk-list-body")) {
    fillList();
    const x = state.rows.find((y) => y.t.id === state.sel);
    const top = $("#bk-panel .dj-top");
    if (x && top) top.replaceChildren(...topParts(x, null).filter(Boolean));
    $("#bk-count").textContent = `${state.rows.length} işlem`;
  }
}

// handAccount is where a trade written by hand starts: the account shown, the one last
// written in, or the first of the list. Never a demo's, whose trades come on their own.
function handAccount() {
  if (state.filter && !state.demoBooks[state.filter]) return state.filter;
  return latestAccount(state.trades.filter((t) => t.source !== "demo")) || optionsFor({ k: "account", list: "account" })[0] || "";
}

function addDraft() {
  const now = new Date(Date.now() + 3 * 3600 * 1000);
  const pad = (n) => String(n).padStart(2, "0");
  let date = `${now.getUTCFullYear()}-${pad(now.getUTCMonth() + 1)}-${pad(now.getUTCDate())}`;
  const time = `${pad(now.getUTCHours())}:${pad(now.getUTCMinutes())}`;
  // On the calendar a new trade goes on a day's page: the one open, or today.
  if (state.tab === "journal" && state.view !== "list") {
    if (state.view === "day" && state.day) date = state.day;
    state.view = "day";
    state.day = date;
  }
  state.drafts.push({
    date, time, entryTime: fromTR(date, time), symbol: "", side: "", entryPrice: 0, stopPrice: 0, targetPrice: 0,
    exitPrice: 0, outcome: "open", lots: 0, pnl: null, riskUsd: null,
    ...(state.tab === "backtest"
      ? { book: "backtest", account: "", ruleVersion: state.settings.lists.version?.[0] || "", sample: "Geliştirme", manualR: null, mfeR: null }
      : { account: handAccount() }),
  });
  if (state.view === "list" || state.tab === "backtest") { state.selDraft = state.drafts.at(-1); state.sel = null; }
  render();
  if (state.selDraft) panelSheet(true);
  toast(state.tab === "backtest" ? "Sembol, yön ve giriş fiyatı (ya da manuel R) girilince kaydedilir" : "Sembol, yön ve giriş fiyatı girilince kaydedilir");
  const last = $$("#bk-body .dj-card.bk-draft").pop();
  last?.querySelector('[data-k="symbol"] input')?.focus();
}

async function removeRow(x, draft) {
  if (draft) {
    state.drafts = state.drafts.filter((d) => d !== draft);
    render();
    return;
  }
  // Gone at once, with a few seconds to take it back; the server hears of it
  // after that. What a demo's trade made stays on the demo's balance, and in the
  // sums; with the last one kept of a demo that has ended, the demo goes too.
  const trade = x.t, demo = trade.source === "demo";
  const what = `${ticker(trade.symbol)} ${trade.side === "short" ? "Short" : "Long"}`;
  const own = demo ? state.trades.filter((t) => t.source === "demo" && t.account === trade.account) : [];
  const whole = demo && state.demoBooks[trade.account]?.state !== "open" && !own.some((t) => !t.gone && t.id !== trade.id);
  const out = whole ? own : [trade], left = demo && !whole && typeof trade.pnl === "number" ? [{ ...trade, id: 0, gone: "deleted" }] : [];
  undoable({
    text: whole ? `${what} silindi; ${nameOf(trade.account)} Journal'dan çıktı` : demo ? `${what} Journal'dan silindi; demonun bakiyesi aynı` : `${what} işlemi silindi`,
    url: `/api/journal/${trade.id}`,
    apply: () => {
      state.trades = [...state.trades.filter((t) => !out.includes(t)), ...left];
      if (state.sel === trade.id) state.sel = null;
      render();
    },
    revert: () => {
      state.trades = state.trades.filter((t) => !left.includes(t));
      if (!state.trades.some((t) => t.id === trade.id)) state.trades.push(...out);
      state.sel = trade.id;
      render();
    },
  });
}

/* ── the calendar ───────────────────────────────────────────────────── */

// The Journal opens on a month: each day what it made, in dollars where
// the trades carry a K/Z and in R otherwise, with its trade count, and the
// week's total at the end of the row. A day opens its own page.

const pad2 = (n) => String(n).padStart(2, "0");
const todayTR = () => trParts(new Date().toISOString()).date;
const usdText = (v) => (v === null || v === undefined ? "—" : `${signed(v, fmtN)} $`);
const rText = (v) => `${signed(v, (a) => a.toFixed(2))}R`;
// The same, short enough for a phone's calendar cell: +846, −1.9K, −0.4R.
const signOf = (v) => (v > 0 ? "+" : v < 0 ? "−" : "");
const shortUsd = (v) => {
  const a = Math.abs(v);
  return signOf(v) + (a >= 1000 ? `${(a / 1000).toFixed(a >= 10000 ? 0 : 1)}K` : a >= 10 ? String(Math.round(a)) : a.toFixed(1));
};
const shortR = (v) => `${signOf(v)}${Math.abs(v).toFixed(1)}R`;
const utcDay = (date) => Date.UTC(...date.split("-").map((n, i) => Number(n) - (i === 1 ? 1 : 0)));
const monthTitle = (month) => new Intl.DateTimeFormat("tr-TR", { month: "long", year: "numeric", timeZone: "UTC" }).format(utcDay(`${month}-01`));
const dayTitle = (date) => new Intl.DateTimeFormat("tr-TR", { weekday: "long", day: "numeric", month: "long", year: "numeric", timeZone: "UTC" }).format(utcDay(date));
const dayShort = (date) => new Intl.DateTimeFormat("tr-TR", { day: "numeric", month: "short", weekday: "short", timeZone: "UTC" }).format(utcDay(date));
function shiftMonth(month, k) {
  const [y, m] = month.split("-").map(Number);
  const d = new Date(Date.UTC(y, m - 1 + k, 1));
  return `${d.getUTCFullYear()}-${pad2(d.getUTCMonth() + 1)}`;
}
function shiftDay(date, k) {
  const d = new Date(utcDay(date) + k * 86400e3);
  return `${d.getUTCFullYear()}-${pad2(d.getUTCMonth() + 1)}-${pad2(d.getUTCDate())}`;
}

// How the Journal's figures are worked out, for their tips (cTrader's
// balance strip explains each value under the pointer the same way).
// A result as the page names it; the workbook's own word stays in the file.
const RESULT = { Win: "Kazanç", Loss: "Zarar", BE: "BE" };

const TIP = {
  r: "R = K/Z ÷ risk ($); ikisi de yoksa (çıkış − giriş) ÷ (giriş − stop)",
  result: (be) => `Kazanç: R > ${fmtN(be)} · zarar: R < −${fmtN(be)} · arası BE (Ayarlar'daki BE eşiği)`,
  noR: "R'siz: stop'u da Risk ($)'ı da olmayan kapanmış işlem. R'si ve sonucu yok, kazanma oranına ve R toplamlarına girmez; K/Z'si Net K/Z'ye girer.",
  mixed: "Birden çok hesabın işlemi birlikte gösteriliyor. K/Z'leri toplanır ama bakiyeleri toplanmaz: getiri, drawdown ve limitler için üstteki sekmelerden bir hesap seç.",
};

// counts is a set of trades by result, as a line under a figure: 3K / 1Z /
// 2BE, then the open ones and the closed ones without an R, which have none.
function counts(c) {
  return `${c.wins}K / ${c.losses}Z${c.be ? ` / ${c.be}BE` : ""}${c.open ? ` · ${c.open} açık` : ""}${c.noR ? ` · ${c.noR} R'siz` : ""}`;
}

function kpi(label, value, cls = "", sub = "", tip = "") {
  const b = el("b", { class: cls, text: value, title: tip || null });
  // A figure an edit changed lights up for a moment; the same month or day
  // drawn again with the same figure does not.
  markChange(b, `kpi|${state.tab}|${state.view === "day" ? state.day : state.month}|${state.filter}|${label}`, value);
  if (/\$/.test(value)) b.dataset.money = "";
  const small = sub ? el("small", { class: "facts" }, typeof sub === "string" ? facts(sub) : [sub]) : null;
  if (small && /\$/.test(small.textContent)) small.dataset.money = "";
  return el("div", { class: "bk-kpi" }, [el("span", { text: label }), b, small]);
}

function openDay(date) {
  state.day = date;
  state.view = "day";
  render();
  moved("push");
}

function renderCalendar(body) {
  body.innerHTML = "";
  const today = todayTR();
  if (!state.month) state.month = today.slice(0, 7);
  const days = dayTotals(state.all);
  const weeks = monthGrid(state.month, days);
  const m = monthTotals(state.month, days);
  // The month's biggest day, won or lost, is drawn strongest.
  const sizes = [...days.values()].filter((d) => d.date.startsWith(state.month) && d.pnl !== null).map((d) => Math.abs(d.pnl));
  const scale = Math.max(1, ...sizes);
  const go = (month) => () => { state.month = month; render(); moved("replace"); };

  const head = el("div", { class: "cal-head" }, [
    el("button", { type: "button", class: "ghost small cal-nav", "aria-label": "Önceki ay", title: "Önceki ay", text: "‹", onclick: go(shiftMonth(state.month, -1)) }),
    el("h2", { class: "cal-title", text: monthTitle(state.month) }),
    el("button", { type: "button", class: "ghost small cal-nav", "aria-label": "Sonraki ay", title: "Sonraki ay", text: "›", onclick: go(shiftMonth(state.month, 1)) }),
    el("button", { type: "button", class: "ghost small", text: "Bugün", onclick: go(today.slice(0, 7)) }),
  ]);
  const kpis = el("div", { class: "bk-kpis" }, [
    kpi("Ay K/Z", usdText(m.pnl), sign(m.pnl), "", "Bu ay kapanan işlemlerin K/Z toplamı (K/Z'si yazılı olanlar)"),
    kpi("Toplam R", m.scored ? rText(m.r) : "—", sign(m.r), m.noR ? `${m.noR} işlem R'siz` : "", `Bu ayın işlemlerinin R toplamı\n${TIP.r}\n${TIP.noR}`),
    kpi("Kazanma oranı", m.winRate === null ? "—" : `${(m.winRate * 100).toFixed(0)}%`, "",
      `${m.n} işlem · ${counts(m)}`,
      `Kazanma oranı = kazanç ÷ (kazanç + zarar), BE sayılmaz\n${TIP.result(state.settings.breakevenR)}\n${TIP.noR}`),
    kpi("En iyi gün", m.best ? usdText(m.best.pnl) : "—", m.best ? sign(m.best.pnl) : "", m.best ? el("span", { text: dayShort(m.best.date) }) : ""),
    kpi("En kötü gün", m.worst ? usdText(m.worst.pnl) : "—", m.worst ? sign(m.worst.pnl) : "", m.worst ? el("span", { text: dayShort(m.worst.date) }) : ""),
  ]);

  // A day whose trades are all still open has no result yet, not a zero one.
  const waiting = (d) => d.open > 0 && d.open === d.n && d.pnl === null;
  const made = (x) => (x.pnl !== null ? usdText(x.pnl) : x.scored ? rText(x.r) : "—");
  const grid = el("div", { class: "cal-grid", role: "grid", "aria-label": monthTitle(state.month), style: `--weeks: ${weeks.length}` });
  for (const name of [...DAYS, "Hafta"]) grid.append(el("div", { class: "cal-dow", role: "columnheader", text: name }));
  for (const w of weeks) {
    for (const c of w.cells) {
      const d = c.day;
      const main = d ? (d.pnl !== null ? d.pnl : d.r) : null;
      const cls = ["cal-d", c.inMonth ? "" : "out", c.weekend ? "we" : "", c.date === today ? "today" : "", d ? "has " + sign(main) : "",
        d && overDay(c.date, d.pnl) ? "breach" : ""].filter(Boolean).join(" ");
      const strength = d ? (d.pnl !== null ? 0.08 + 0.2 * Math.min(1, Math.abs(d.pnl) / scale) : 0.1) : 0;
      const flags = d ? [d.broke ? el("i", { class: "cd-broke", text: "!", title: "Bir kural bozuldu" }) : null,
        d.noted ? el("i", { class: "cd-note", text: "✎", title: "Not ya da ders var" }) : null,
        d.open ? el("i", { class: "cd-open", text: "●", title: `${d.open} açık işlem` }) : null] : [];
      grid.append(el("button", {
        type: "button", class: cls, "data-date": c.date, role: "gridcell", style: `--a: ${strength.toFixed(2)}`,
        title: (d ? `${dayShort(c.date)}${d.n ? ` · ${d.n} işlem` : ""}${d.pnl !== null ? ` · ${usdText(d.pnl)}` : ""}${d.scored ? ` · ${rText(d.r)}` : ""}` : dayShort(c.date)) + (/breach/.test(cls) ? "\nGünlük zarar limiti aşıldı" : ""),
        onclick: () => openDay(c.date),
      }, [
        el("span", { class: "cd-top" }, [el("span", { class: "cd-n", text: String(c.dom) }), el("span", { class: "cd-flags" }, flags)]),
        d ? el("b", { class: "cd-pnl", text: waiting(d) ? "açık" : made(d), "data-short": waiting(d) ? "açık" : d.pnl !== null ? shortUsd(d.pnl) : d.scored ? shortR(d.r) : "—" }) : null,
        d?.n ? el("span", { class: "cd-sub", text: `${d.pnl !== null && d.scored ? rText(d.r) + " · " : ""}${d.n} işlem` }) : null,
      ]));
    }
    const some = w.n > 0 || w.pnl !== null;
    grid.append(el("div", { class: "cal-w" + (some ? " has " + sign(w.pnl !== null ? w.pnl : w.r) : ""), role: "gridcell" }, some ? [
      el("b", { text: w.cells.every((c) => !c.inMonth || !c.day || waiting(c.day)) ? "açık" : made(w) }),
      w.n ? el("span", { text: `${w.pnl !== null && w.scored ? rText(w.r) + " · " : ""}${w.n} işlem` }) : null,
    ] : [el("span", { class: "muted", text: "—" })]));
  }
  // What a mark means is its own tip, and the guide's.
  body.append(el("div", { class: "cal" }, [head, kpis, grid]));
}

/* ── a day's page ───────────────────────────────────────────────────── */

// One day on one screen: what it made, how much of the daily limit it used,
// the balance it closed on, and its trades as cards with every field of the
// sheet — the same inputs, saved the same way.

const DAY_FIELDS = ["date", "time", "symbol", "side", "account", "session", "setup", "bias", "lots", "riskUsd",
  "entryPrice", "stopPrice", "targetPrice", "exitPrice", "pnl", "overnight", "rulesOk", "emotion"];
const NOTE_FIELDS = ["lesson", "note", "shot"];
const COL = Object.fromEntries(COLS.map((c) => [c.k, c]));

const dayRows = () => state.rows.filter((x) => x.on === state.day);

function renderDay(body) {
  body.innerHTML = "";
  const rs = dayRows();
  const drafts = state.drafts.filter((d) => d.date === state.day);
  const step = (k) => () => { state.day = shiftDay(state.day, k); render(); moved("replace"); };
  const head = el("div", { class: "dj-head" }, [
    el("button", { type: "button", class: "ghost small", text: "← Takvim", onclick: () => { state.view = "calendar"; state.month = state.day.slice(0, 7); render(); moved("push"); } }),
    el("button", { type: "button", class: "ghost small cal-nav", "aria-label": "Önceki gün", title: "Önceki gün", text: "‹", onclick: step(-1) }),
    el("h2", { class: "cal-title", text: dayTitle(state.day) }),
    el("button", { type: "button", class: "ghost small cal-nav", "aria-label": "Sonraki gün", title: "Sonraki gün", text: "›", onclick: step(1) }),
  ]);
  const kpis = el("div", { class: "bk-kpis", id: "dj-kpis" });
  fillDayKpis(kpis);
  const list = el("div", { class: "dj-list" });
  if (editingDay !== state.day) { editingCards.clear(); editingDay = state.day; }
  for (const x of rs) list.append(dayCard(x));
  for (const d of drafts) list.append(cardNode(draftRow(d), d));
  const today = state.all.filter((x) => x.on === state.day), gone = [...goneLines(today), takenLine(today)].filter(Boolean);
  if (gone.length) list.append(el("section", { class: "bk-card" }, gone));
  else if (!rs.length && !drafts.length) list.append(el("p", { class: "bk-empty", text: "Bu gün işlem yok." }));
  for (const name of ["symbol", "setup"]) {
    const dl = el("datalist", { id: `bk-dl-${name}` });
    for (const v of state.settings.lists[name] || []) dl.append(el("option", { value: v }));
    body.append(dl);
  }
  body.append(el("div", { class: "dj" }, [head, kpis, list]));
}

// The day page reads first: a saved trade's card shows what was filled in,
// and Düzenle turns it into the form (Bitti turns it back). Drafts, and the
// list's side panel, are always the form.
const editingCards = new Set();
let editingDay = null;
const READ_FIELDS = ["account", "session", "setup", "bias", "lots", "riskUsd", "entryPrice", "stopPrice", "targetPrice", "exitPrice", "overnight", "rulesOk", "emotion"];

function dayTop(x) {
  const id = String(x.t.id);
  const on = editingCards.has(id);
  const parts = topParts(x, null);
  parts.splice(parts.length - 2, 0, el("button", { type: "button", class: (on ? "primary" : "ghost") + " small dj-edit", text: on ? "Bitti" : "Düzenle",
    "aria-pressed": String(on), title: on ? "Okuma görünümüne dön" : "Bu işlemi düzenle", onclick: () => toggleEdit(id) }));
  return parts.filter(Boolean);
}

function toggleEdit(id) {
  if (editingCards.has(id)) editingCards.delete(id); else editingCards.add(id);
  const x = dayRows().find((y) => String(y.t.id) === id);
  const old = $(`#bk-body .dj-card[data-id="${CSS.escape(id)}"]`);
  if (!x || !old) { render(); return; }
  const node = dayCard(x);
  old.replaceWith(node);
  (editingCards.has(id) ? node.querySelector(".dj-fields .bk-in") : node.querySelector(".dj-edit"))?.focus();
}

function dayCard(x) {
  if (!editingCards.has(String(x.t.id))) return readCard(x);
  const card = cardNode(x);
  card.classList.add("dj-editing");
  card.querySelector(".dj-top").replaceChildren(...dayTop(x));
  // Esc in the form is Bitti.
  card.addEventListener("keydown", (ev) => { if (ev.key === "Escape" && !ev.defaultPrevented) { ev.preventDefault(); toggleEdit(String(x.t.id)); } });
  return card;
}

function readCard(x) {
  const t = x.t;
  const show = (c) => { const v = inputValue(c, x); return c.type === "number" && v !== "" ? fmtN(Number(v), c.k === "lots" ? 2 : undefined) : textOf(c, v); };
  const pairs = READ_FIELDS.map((k) => [COL[k], show(COL[k])]).filter(([, v]) => v !== "");
  const notes = ["lesson", "note"].filter((k) => t[k]);
  const shot = /^https?:\/\//i.test(t.shot || "") ? t.shot : "";
  const card = el("article", { class: "dj-card dj-read" + (t.source === "demo" ? " bk-demo" : ""), "data-id": String(t.id) });
  card.append(el("header", { class: "dj-top" }, dayTop(x)));
  if (pairs.length) {
    card.append(el("dl", { class: "dj-rgrid" }, pairs.map(([c, v]) => el("div", { class: "dj-f dj-rf" + (c.k === "rulesOk" && v === "Hayır" ? " bk-alarm" : ""), "data-k": c.k }, [
      el("dt", { text: c.h }), el("dd", { text: v }),
    ]))));
  }
  for (const k of notes) card.append(el("div", { class: "dj-rnote", "data-k": k }, [el("span", { text: COL[k].h }), el("p", { text: t[k] })]));
  if (shot) card.append(el("a", { class: "bk-link dj-rshot", href: shot, target: "_blank", rel: "noopener noreferrer", text: "Ekran görüntüsü ↗" }));
  // A double click anywhere on the card is Düzenle as well.
  card.addEventListener("dblclick", (ev) => { if (!ev.target.closest("button, a")) toggleEdit(String(t.id)); });
  return card;
}

function fillDayKpis(box) {
  const d = dayTotals(state.all).get(state.day) || null;
  const limit = dayLimit(), over = !!demoShown() && overDay(state.day);
  const used = d && d.pnl !== null && d.pnl < 0 && limit > 0 ? -d.pnl / limit : null;
  const many = mixed();
  box.replaceChildren(
    kpi("Günün K/Z", d ? usdText(d.pnl) : "—", d ? sign(d.pnl) : "", "", "Bu gün kapanan işlemlerin K/Z toplamı (K/Z'si yazılı olanlar)"),
    kpi("Toplam R", d && d.scored ? rText(d.r) : "—", d ? sign(d.r) : "", "", `Bu günün işlemlerinin R toplamı\n${TIP.r}\n${TIP.noR}`),
    kpi("İşlemler", d ? String(d.n) : "0", "", d ? counts(d) : ""),
    many
      ? kpi("Günlük limit", "—", "", "hesap seç", TIP.mixed)
      : kpi("Günlük limit", over ? "aşıldı" : used === null ? "—" : `${(used * 100).toFixed(0)}%`, over ? "bad" : used === null ? "" : used >= 1 ? "bad" : used >= 0.5 ? "warn" : "",
        `zarar limiti ${fmtN(limit)} $`,
        over ? "Demo bu gün günlük limitten kaldı. Firma kendi gününe ve açık işlemlere de bakar; günün K/Z'si bundan farklı olabilir." : `Kullanılan = günün zararı ÷ günlük zarar limiti\nLimit = başlangıç bakiyesi ${fmtN(startFor())} × %${fmtN(settingsNow().dailyLimit * 100)} = ${fmtN(limit)} $`),
    many
      ? kpi("Gün sonu bakiye", "—", "", "hesap seç", TIP.mixed)
      : kpi("Gün sonu bakiye", d && d.balance !== null ? fmtN(d.balance) : "—", "", "",
        `Başlangıç bakiyesi ${fmtN(startFor())} + o günün son işlemine kadar bütün K/Z${demoShown()?.pays?.taken ? " − çekilen ödemeler" : ""}`),
  );
}

// topParts is a card's head: the trade in a line and its result, computed.
function topParts(x, draft) {
  const t = x.t;
  const bits = [x.on && x.on !== x.date ? `${dayShort(x.date)} ${x.time}` : x.time, typeof x.r === "number" ? rText(x.r) : null, typeof x.net === "number" ? `net ${rText(x.net)}` : null, x.planRR ? `plan ${fmtN(x.planRR)}R` : null,
    typeof x.riskPct === "number" ? `risk ${fmtPct(x.riskPct)}` : null].filter(Boolean);
  return [
    el("b", { class: "dj-sym", text: t.symbol ? ticker(t.symbol) : "Yeni işlem" }),
    t.side ? el("span", { class: "dj-side " + (t.side === "short" ? "neg" : "pos"), text: t.side === "short" ? "Short" : "Long" }) : null,
    x.result ? el("span", { class: "dj-res " + ({ Win: "bk-win", Loss: "bk-loss", BE: "bk-be" }[x.result] || ""), text: RESULT[x.result] || x.result }) : null,
    el("span", { class: "dj-sum facts" }, facts(bits.join(" · "))),
    el("b", { class: "dj-pnl " + sign(t.pnl), text: typeof t.pnl === "number" ? usdText(t.pnl) : "" }),
    detailBtn(x, draft),
    el("button", { type: "button", class: "ghost small bk-del", title: draft ? "Taslağı sil" : "İşlemi sil", text: "✕", onclick: guard(() => removeRow(x, draft)) }),
  ];
}

// detailBtn opens a saved trade in the trade ticket: its chart interval, and
// the outcome, exit and worst price read off the candles. A demo trade has
// none of that to find (the demo account dealt it), and a draft is not saved.
function detailBtn(x, draft) {
  if (draft || !x.t.id || x.t.source === "demo" || x.t.book === "backtest") return null;
  return el("button", { type: "button", class: "ghost small bk-more", title: "Ayrıntı: sonucu mumlardan bul, periyot, en kötü fiyat", text: "✎", onclick: () => openTradeDialog(x.t) });
}

const COL_BT = Object.fromEntries(BT_COLS.map((c) => [c.k, c]));
const BT_NOTES = ["note", "shot"];
const BT_FIELDS = BT_COLS.filter((c) => !c.auto && !BT_NOTES.includes(c.k)).map((c) => c.k);

function cardNode(x, draft = null) {
  const locked = x.t.source === "demo";
  const bt = state.tab === "backtest";
  const col = bt ? COL_BT : COL;
  const card = el("article", { class: "dj-card" + (draft ? " bk-draft" : "") + (locked ? " bk-demo" : ""), "data-id": draft ? "" : String(x.t.id) });
  card.append(el("header", { class: "dj-top" }, topParts(x, draft)));
  card.append(el("div", { class: "dj-fields" }, (bt ? BT_FIELDS : DAY_FIELDS).map((k) => fieldNode(col[k], x, draft, locked))));
  card.append(el("div", { class: "dj-notes" }, (bt ? BT_NOTES : NOTE_FIELDS).map((k) => fieldNode(col[k], x, draft, locked))));
  return card;
}

function fieldNode(c, x, draft, locked) {
  const f = el("label", { class: "dj-f", "data-k": c.k }, [el("span", { text: c.h, title: c.title || "" })]);
  if (locked && c.demo) {
    const v = inputValue(c, x);
    f.append(el("b", { class: "dj-lock", text: c.type === "number" && v !== "" ? fmtN(Number(v), c.k === "lots" ? 2 : undefined) : v }));
  } else {
    f.append(inputFor(c, x, draft));
    if (c.k === "shot" && x.t.shot) f.append(el("a", { href: x.t.shot, target: "_blank", rel: "noopener noreferrer", class: "bk-link", text: "↗", title: "Aç" }));
  }
  if (c.k === "rulesOk" && x.t.rulesOk === "Hayır") f.classList.add("bk-alarm");
  return f;
}

// refreshDay redraws the computed parts after a save, leaving the inputs,
// and whatever has focus, alone; a trade moved to another day or time is a
// new page.
function refreshDay() {
  const rs = dayRows();
  const cards = $$("#bk-body .dj-card[data-id]:not([data-id=''])");
  if (rs.map((x) => String(x.t.id)).join() !== cards.map((c) => c.dataset.id).join()) { keepTyping(render); return; }
  const kp = $("#dj-kpis");
  if (kp) fillDayKpis(kp);
  const byId = new Map(rs.map((x) => [String(x.t.id), x]));
  for (const c of cards) {
    const x = byId.get(c.dataset.id);
    c.querySelector(".dj-top").replaceChildren(...dayTop(x));
    c.querySelector('[data-k="rulesOk"]')?.classList.toggle("bk-alarm", x.t.rulesOk === "Hayır");
  }
  $("#bk-count").textContent = `${state.rows.length} işlem`;
}

/* ── the Excel menu ─────────────────────────────────────────────────── */

let excelMenu = null;
function closeExcelMenu() {
  excelMenu?.remove();
  excelMenu = null;
  document.removeEventListener("pointerdown", outsideExcelMenu, true);
}
function outsideExcelMenu(ev) {
  if (excelMenu && !excelMenu.contains(ev.target) && !ev.target.closest?.("#bk-excel")) closeExcelMenu();
}

function openExcelMenu(anchor) {
  if (excelMenu) { closeExcelMenu(); return; }
  const row = (text, hint, run) => el("button", { type: "button", role: "menuitem", onclick: () => { closeExcelMenu(); run(); } },
    [el("span", { text }), el("span", { class: "kbd", text: hint })]);
  excelMenu = el("div", { class: "rail-menu draw-ctx", role: "menu", id: "bk-excel-menu" }, [
    row("Excel'den al…", "içe aktar", () => $("#bk-import-file").click()),
    // The server writes the workbook and names it; the browser saves it.
    row("Excel'e aktar", ".xlsx indir", () => {
      const a = el("a", { href: "/api/book/export" });
      document.body.append(a);
      a.click();
      a.remove();
    }),
  ]);
  document.body.append(excelMenu);
  placeMenu(excelMenu, anchor, 4);
  setTimeout(() => document.addEventListener("pointerdown", outsideExcelMenu, true), 0);
}

/* ── Excel import ───────────────────────────────────────────────────── */

// The trader's workbook, read by the server: first what it holds — new
// rows, rows already here, rows it cannot read and why — then, on the
// trader's word, recorded. Rows already in the journal are never doubled,
// so the same workbook can be brought in again as it grows.

const IMPORT_MAX = 10 * 1024 * 1024;

function toBase64(file) {
  return new Promise((resolve, reject) => {
    const r = new FileReader();
    r.onload = () => resolve(String(r.result).slice(String(r.result).indexOf(",") + 1));
    r.onerror = () => reject(new Error("dosya okunamadı"));
    r.readAsDataURL(file);
  });
}

async function pickImport(ev) {
  const file = ev.target.files?.[0];
  ev.target.value = ""; // so that choosing the same file again is a change
  if (!file) return;
  if (file.size > IMPORT_MAX) throw new Error("dosya en fazla 10 MB olabilir");
  const data = await toBase64(file);
  const rep = await post("/api/book/import", { file: data, commit: false });
  state.importing = { data, name: file.name, rep };
  showImport();
}

const importCount = (rep) => rep.sheets.reduce((n, s) => n + s.new, 0);

function showImport() {
  const { name, rep } = state.importing;
  $("#bk-import-name").textContent = name;
  const box = $("#bk-import-summary");
  box.innerHTML = "";
  const head = el("tr", {}, ["Sayfa", "Yeni", "Zaten var", "Okunamadı"].map((h, i) => el("th", { class: i ? "r" : "", text: h })));
  const body = rep.sheets.map((s) => el("tr", {}, s.found
    ? [el("td", { text: s.name }), el("td", { class: "r", text: String(s.new) }), el("td", { class: "r", text: String(s.dup) }), el("td", { class: "r" + (s.failed ? " neg" : ""), text: String(s.failed) })]
    : [el("td", { text: s.name }), el("td", { colspan: "3", class: "muted", text: "sayfa yok" })]));
  box.append(el("table", { class: "bk-cut" }, [el("thead", {}, [head]), el("tbody", {}, body)]));

  const samples = rep.sheets.reduce((n, s) => n + s.sample, 0);
  if (samples) box.append(el("p", { class: "bk-im-note", text: `Şablonun örnek satırı atlandı (${samples}).` }));
  const issues = [];
  for (const s of rep.sheets) {
    for (const e of s.errors) issues.push(el("li", { class: "err", text: `${s.name}${e.row ? ` ${e.row}. satır` : ""}: ${e.msg}` }));
    for (const w of s.warnings) issues.push(el("li", { text: `${s.name} ${w.row}. satır: ${w.msg}` }));
    const hidden = s.failed - s.errors.filter((e) => e.row).length;
    if (hidden > 0) issues.push(el("li", { class: "err", text: `${s.name}: ${hidden} satır daha okunamadı` }));
  }
  if (issues.length) {
    box.append(el("p", { class: "bk-im-note", text: "Okunamayan satırlar aktarılmaz; Excel'de düzeltip dosyayı yeniden seçebilirsin." }));
    box.append(el("ul", { class: "bk-im-issues" }, issues));
  }
  if (rep.settingsError) box.append(el("p", { class: "bk-im-note neg", text: `Ayarlar okunamadı: ${rep.settingsError}` }));

  $("#bk-import-settings-row").hidden = !rep.settings;
  $("#bk-import-settings").checked = false;
  importButton();
  const dlg = $("#bk-import-dialog");
  if (!dlg.open) dlg.showModal();
}

function importButton() {
  const rep = state.importing?.rep;
  if (!rep) return;
  const n = importCount(rep);
  const withSettings = $("#bk-import-settings").checked;
  const go = $("#bk-import-go");
  go.disabled = n === 0 && !withSettings;
  go.textContent = n ? `${n} işlemi aktar${withSettings ? " + ayarlar" : ""}` : withSettings ? "Ayarları al" : "Aktarılacak yeni işlem yok";
}

async function commitImport() {
  const im = state.importing;
  if (!im) return;
  const settings = $("#bk-import-settings").checked && !!im.rep.settings;
  const go = $("#bk-import-go");
  go.disabled = true;
  let rep;
  try {
    rep = await post("/api/book/import", { file: im.data, commit: true, settings });
  } finally {
    go.disabled = false;
  }
  $("#bk-import-dialog").close();
  const [trades, s] = await Promise.all([api("/api/journal"), api("/api/book/settings")]);
  state.trades = trades || [];
  state.settings = s;
  state.drafts = [];
  render();
  const to = { Journal: "Journal'a", Backtest: "Backtest'e" };
  const parts = rep.sheets.filter((x) => x.new).map((x) => `${to[x.name] || x.name} ${x.new}`);
  toast(parts.length ? `${parts.join(", ")} işlem aktarıldı${rep.settingsSaved ? "; ayarlar alındı" : ""}` : "Ayarlar alındı");
}

/* ── İstatistik ─────────────────────────────────────────────────────── */

// fold is the "Ayrıntılar" of a page: the headline stays in view, the full
// tables wait one click away, and the page remembers having been opened.
function fold(key, label, inside, kids) {
  const d = el("details", { class: "bk-fold bk-more", id: `bk-fold-${key}` }, [
    el("summary", {}, [el("span", {}, [el("b", { text: label }), el("small", { text: inside })])]), el("div", { class: "bk-stats" }, kids),
  ]);
  d.open = localStorage.getItem(`book.more.${key}`) === "1";
  d.addEventListener("toggle", () => localStorage.setItem(`book.more.${key}`, d.open ? "1" : "0"));
  return d;
}

function renderStats(body) {
  const rs = state.all, demo = demoShown(), funded = fundedShown();
  const earnings = funded.length ? earningsCard(funded, state.filter ? null : (name) => { state.filter = name; render(); }, loadBook) : null;
  // With no trade there is nothing to measure: one line and the step that
  // starts it, rather than cards of dashes.
  if (!rs.length) {
    body.replaceChildren(earnings || "", el("div", { class: "bk-blank" }, [
      el("p", { text: state.filter ? `${nameOf(state.filter)} hesabında henüz işlem yok.` : "Henüz işlem yok." }),
      state.demoBooks[state.filter] ? "" : el("button", { type: "button", class: "primary small", text: "İlk işlemini ekle", onclick: () => {
        document.querySelector('.bk-tab[data-page="journal"]')?.click();
        setTimeout(() => $("#bk-new")?.click(), 50);
      } }),
    ]));
    return;
  }
  const p = perf(rs);
  const a = account(rs, settingsNow(), startFor(), demo);
  const many = mixed();
  const R = (v) => (v === null ? "—" : `${fmtN(v)}R`);
  const P = (v) => (v === null ? "—" : fmtPct(v, 1));
  const $v = (v) => (v === null ? "—" : `${fmtN(v)} $`);
  const line = (k, v, cls = "", tip = "") => el("div", { class: "bk-kv" }, [el("span", { text: k }), el("b", { class: cls, text: v, title: tip || null, "data-money": /\$/.test(v) ? "" : null })]);
  const s = settingsNow();
  const perfBox = el("section", { class: "bk-card" }, [
    el("h3", { text: "Performans" }),
    line("R'li işlem", String(p.n), "", "Aşağıdaki bütün oranlar ve R'ler bu işlemlerden"),
    p.noR ? line("R'siz kapanmış işlem", String(p.noR), "", TIP.noR) : null,
    line("Kazanç / zarar / BE", `${p.win} / ${p.loss} / ${p.be}`),
    line("Kazanma oranı (BE hariç)", P(p.winRate), "", `Kazanç ÷ (kazanç + zarar)\n${TIP.result(s.breakevenR)}`),
    line("Ortalama kazanç", R(p.avgWin), p.avgWin === null ? "" : "pos", "Kazanan işlemlerin R ortalaması"),
    line("Ortalama zarar", R(p.avgLoss), p.avgLoss === null ? "" : "neg", "Kaybeden işlemlerin R ortalaması"),
    line("Beklenti (işlem başı)", R(p.expectancy), sign(p.expectancy), `Beklenti = toplam R ÷ işlem sayısı (BE dahil)\n${TIP.r}`),
    line("Toplam R", R(p.totalR), sign(p.totalR), `R sonucu olan bütün işlemlerin toplamı\n${TIP.r}`),
    line("Kâr faktörü", p.pf === null ? "—" : fmtN(p.pf), "", "Kâr faktörü = artı R toplamı ÷ eksi R toplamı (mutlak)\n1'in üstü: kazançlar zararlardan büyük"),
    line("En büyük kazanç / zarar", `${R(p.best)} / ${R(p.worst)}`),
    line("Maks. ardışık zarar / kazanç", `${p.maxLossRun} / ${p.maxWinRun}`),
    line("Kurallara uyulan işlem", P(p.rulesShare)),
    line("Kazanma oranı — kurallara uyunca", P(p.winRateRuled)),
    line("Kazanma oranı — kuralı bozunca", P(p.winRateBroke)),
  ]);
  // Under zero a percentage says nothing. An account kept by hand began with more than
  // was written down; a demo's start is its own, and it lost more than it had.
  const own = !many && !!state.demoStarts[[...accountsShown()][0]], under = !a.belowZero ? "" : own ? "bakiye sıfırın altında" : "başlangıç küçük";
  const over = !!demo && demo.state !== "open"; // nothing left to reach, or to lose
  const statusCls = a.status === "Devam" || a.status === "Bırakıldı" ? "" : a.status === "Kâr hedefi tamam" ? "pos" : "bk-alarm";
  const acctBox = many ? el("section", { class: "bk-card" }, [
    el("h3", { text: "Hesap durumu" }),
    el("p", { class: "muted", text: `${TIP.mixed} (${[...accountsShown()].map(nameOf).join(", ")})` }),
    ...goneLines(rs),
  ]) : el("section", { class: "bk-card" }, [
    el("h3", { text: `Hesap durumu${state.filter ? " · " + nameOf(state.filter) : ""}` }),
    line("Başlangıç bakiyesi", $v(a.start)),
    line("Toplam K/Z", usdText(a.total), sign(a.total), "Bütün işlemlerin K/Z toplamı"),
    ...goneLines(rs),
    takenLine(rs),
    line("Güncel bakiye", $v(a.balance), "", `Güncel bakiye = başlangıç + toplam K/Z${a.taken ? " − çekilen ödeme" : ""}`),
    line("Getiri", P(a.ret), sign(a.ret), "Getiri = toplam K/Z ÷ başlangıç bakiyesi"),
    !a.target ? null : over ? line("Kâr hedefi", $v(a.target)) : line("Kâr hedefi / kalan", `${$v(a.target)} / ${$v(a.toTarget)}`, "", `Hedef = başlangıç × %${fmtN(s.profitTarget * 100)}\nKalan = hedef − toplam K/Z (en az 0)`),
    line("Maks. drawdown (zirveden)", under ? `— (${under})` : P(a.maxDD), !under && a.maxDD < 0 ? "neg" : "", "Her işlemden sonra: bakiye ÷ o ana kadarki en yüksek bakiye − 1\nBunların en kötüsü"),
    over ? null : line("Drawdown limitine kalan", P(a.toDDLimit), "", demo ? `Limit ${$v(demo.floor)} bakiyede\nKalan = (bakiye − ${$v(demo.floor)}) ÷ başlangıç` : `Drawdown limitine kalan = %${fmtN(s.maxDrawdown * 100)} limit − şu anki drawdown`),
    demo ? line("En kötü gün", $v(a.worstDay), "", "Takvim gününe göre. Firma günlük limiti kendi gününde ve açık işlemlerle birlikte sayar.")
      : line("En kötü gün / günlük limit", `${$v(a.worstDay)} / −${$v(a.dailyLimit)}`, a.worstDay !== null && a.dailyLimit > 0 && a.worstDay <= -a.dailyLimit ? "bk-alarm" : ""),
    line("Ortalama risk / işlem", P(a.avgRisk), "", "Her işlemde: risk ($) ÷ işlemden önceki bakiye; bunların ortalaması"),
    line("Risk hedefini aşan işlem", String(a.overRisk), a.overRisk ? "bk-alarm" : "", `Riski %${fmtN(s.riskTarget * 100)} hedefinin %5 fazlasını aşan işlemler`),
    line("Kazanma oranı — gece taşınan / gün içi", `${P(a.winRateOvernight)} / ${P(a.winRateIntraday)}`),
    line("Durum", a.status, statusCls),
  ]);
  const cut = (title, key) => {
    const g = breakdown(rs, key);
    const t = el("table", { class: "bk-cut" }, [el("thead", {}, [el("tr", {}, [
      el("th", { text: title }), el("th", { class: "r", text: "İşlem" }), el("th", { class: "r", text: "Kazanma" }),
      el("th", { class: "r", text: "Toplam R" }), el("th", { class: "r", text: "Ort. R" }),
    ])])]);
    const tb = el("tbody");
    for (const x of g) {
      tb.append(el("tr", {}, [el("td", { text: x.name }), el("td", { class: "r", text: String(x.n) }), el("td", { class: "r", text: P(x.winRate) }),
        el("td", { class: "r " + sign(cents(x.totalR)), text: fmtN(x.totalR) }), el("td", { class: "r " + sign(cents(x.avgR)), text: fmtN(x.avgR) })]));
    }
    if (!g.length) tb.append(el("tr", {}, [el("td", { colspan: "5", class: "muted", text: "—" })]));
    t.append(tb);
    return el("section", { class: "bk-card" }, [el("h3", { text: `${title} bazında` }), t]);
  };
  const dayFmt = new Intl.DateTimeFormat("tr-TR", { day: "numeric", month: "short", timeZone: "UTC" });
  const dayLong = new Intl.DateTimeFormat("tr-TR", { weekday: "short", day: "numeric", month: "long", year: "numeric", timeZone: "UTC" });
  // A balance belongs to one account: several shown together are drawn as what
  // they made, from nothing, since that does add up.
  const paper = {
    money: (v) => `${fmtN(v)} $`,
    signed: (v) => `${v > 0 ? "+" : v < 0 ? "−" : ""}${fmtN(Math.abs(v))} $`,
    compact: (v) => fmtN(v, 0),
    day: (d, long) => (long ? dayLong : dayFmt).format(utcDay(d)),
  };
  const days = many ? totalDays(rs) : equityDays(rs);
  const chart = many
    ? balanceChart(days, { ...paper, sum: true, title: `Toplam K/Z · ${accountsShown().size} hesap`, start: 0, pct: (v) => `${fmtN(v, 0)} $` })
    : balanceChart(days, {
      ...paper, title: state.filter ? `Bakiye ve drawdown · ${nameOf(state.filter)}` : null,
      start: a.start, target: a.target, dailyLimit: a.dailyLimit, maxDD: s.maxDrawdown, pct: (v) => fmtPct(v, 1),
    });
  // Five figures answer "how am I doing"; everything else is a click away.
  // The R figures count only the trades with an R; when some have none the
  // card says how many of the closed ones it speaks for.
  const scope = p.noR ? `R'li ${p.n} / ${p.n + p.noR} işlem` : `${p.n} işlem`;
  const ddKpi = many
    ? kpi("Zirveden düşüş", usdText(Math.min(0, ...days.map((d) => d.dd))), days.some((d) => d.dd < 0) ? "neg" : "", "hesaplar birlikte", "Toplam K/Z'nin en yüksek yerinden en derin düşüşü. Yüzde olarak drawdown bir hesabın kendisine göredir: üstteki sekmelerden bir hesap seç.")
    : under
      ? kpi("Maks. drawdown", "—", "", under, own ? "" : `Bakiye sıfırın altına indi: başlangıç bakiyesi ${fmtN(a.start)} $ bu işlemlere göre küçük. Journal ayarlarından düzelt.`)
      : kpi("Maks. drawdown", P(a.maxDD), a.maxDD < 0 ? "neg" : "", a.toDDLimit === null || over ? "" : `Limite kalan ${P(a.toDDLimit)}`, "Zirveden en derin düşüş: her işlemden sonra bakiye ÷ o ana kadarki en yüksek bakiye − 1");
  const kpis = el("div", { class: "bk-kpis", id: "bk-stats-kpis" }, [
    kpi("Net K/Z", usdText(a.total), sign(a.total), many ? `${accountsShown().size} hesabın toplamı` : `Getiri ${P(a.ret)}`,
      `Bütün işlemlerin K/Z toplamı · Getiri = toplam K/Z ÷ başlangıç bakiyesi${many ? `\n${TIP.mixed}` : ""}`),
    kpi("Kazanma oranı", P(p.winRate), "", counts({ wins: p.win, losses: p.loss, be: p.be, noR: p.noR }), `Kazanç ÷ (kazanç + zarar), BE sayılmaz\n${TIP.result(s.breakevenR)}\n${TIP.noR}`),
    kpi("Kâr faktörü", p.pf === null ? "—" : fmtN(p.pf), p.pf === null ? "" : p.pf >= 1 ? "pos" : "neg", scope, `Artı R toplamı ÷ eksi R toplamı (mutlak); 1'in üstü: kazançlar zararlardan büyük\n${TIP.noR}`),
    kpi("Toplam R", p.totalR === null ? "—" : rText(p.totalR), sign(p.totalR), p.expectancy === null ? "" : `İşlem başı ${rText(p.expectancy)}`, `R sonucu olan işlemlerin toplamı; işlem başı = toplam ÷ işlem sayısı (BE dahil)\n${TIP.r}\n${TIP.noR}`),
    ddKpi,
  ]);
  // What needs attention is never folded away. An account's rules hold for
  // one account: with several shown, or a start the trades went below, their
  // breaches would be the sum's or the start's, not the trader's.
  const flags = [];
  if (!many && under && !own) {
    flags.push([`Bakiye sıfırın altına indi: başlangıç bakiyesi (${fmtN(a.start)} $) bu işlemlere göre küçük. Journal ayarlarından düzelt.`, "bad"]);
  } else if (!many) {
    if (a.status && a.status !== "Devam") flags.push([a.status, statusCls === "pos" ? "pos" : "bad"]);
    if (!demo && a.worstDay !== null && a.dailyLimit > 0 && a.worstDay <= -a.dailyLimit) flags.push([`Günlük zarar limiti aşıldı: en kötü gün ${$v(a.worstDay)}`, "bad"]);
    if (a.overRisk) flags.push([`${a.overRisk} işlemde risk hedefi (%${fmtN(s.riskTarget * 100)}) aşıldı`, "bad"]);
  }
  body.innerHTML = "";
  const rsR = rs.map((x) => x.r).filter((v) => v !== null && Number.isFinite(v));
  const hero = edgeCard(rsR);
  body.append(
    hero ? el("div", { class: "bk-edge" }, [hero, kpis]) : kpis,
    flags.length ? el("div", { class: "bk-flags" }, flags.map(([t, c]) => el("span", { class: `bk-flag ${c}`, text: t }))) : "",
    earnings || "",
    el("div", { class: "bk-stats bk-charts" }, [chart, rsR.length > 4 ? spreadCard(rsR) : null].filter(Boolean)),
    fold("stats", "Ayrıntılar", "Performans, hesap, seans, sembol, setup, gün ve yön kırılımı", [
      perfBox, acctBox,
      cut("Seans", (x) => x.session), cut("Sembol", (x) => ticker(x.t.symbol)), cut("Setup", (x) => x.t.setup),
      cut("Giriş günü", (x) => x.day), cut("Yön", (x) => (x.t.side === "short" ? "Short" : "Long")),
    ]),
  );
}

// edgeCard opens İstatistik on the question the other figures only hint at:
// what the next trade is worth, and whether that is known yet or could be
// luck. The interval is drawn against zero, since clearing it is the answer.
function edgeCard(R) {
  const e = edge(R);
  if (!e) return null;
  const r = (v) => `${v > 0 ? "+" : v < 0 ? "−" : ""}${fmtN(Math.abs(v))}R`;
  const few = e.n < MIN_TRADES;
  const [head, why] = e.low > 0
    ? few ? ["Umut verici, ama erken.", `Aralık sıfırın üstünde; ${MIN_TRADES} işlemden azıyla buna güvenilmez.`]
      : ["Anlamlı.", "Aralık sıfırın üstünde: bu sonuç şansla kolay açıklanmaz."]
    : e.high < 0 ? ["Anlamlı biçimde eksi.", `Bu haliyle her işlem ortalama ${fmtN(Math.abs(e.mean))}R götürüyor.`]
    : e.mean > 0 ? ["Henüz anlamlı değil.", `Aralık sıfırı içeriyor; sonuçlar böyle giderse kenarın gerçek olduğunu söylemek için yaklaşık ${fmtN(e.need, 0)} işlem gerekir.`]
    : ["Kenar görünmüyor.", "Ortalama eksi, ama aralık sıfırı içeriyor: kötü şans da olabilir."];
  // The scale holds the interval and zero with some air round them.
  const lo = Math.min(e.low, -0.25), hi = Math.max(e.high, 0.25), pad = (hi - lo) * 0.08;
  const at = (v) => `${(((v - lo + pad) / (hi - lo + 2 * pad)) * 100).toFixed(1)}%`;
  return el("section", { class: "edge", id: "bk-edge" }, [
    el("span", { class: "edge-name", text: "İşlem başına beklenen değer" }),
    el("b", { class: `edge-value dir ${sign(e.mean)}`, text: r(e.mean) }),
    el("div", { class: "edge-bar", role: "img", "aria-label": `%95 güven aralığı ${r(e.low)} ile ${r(e.high)} arası`, style: `--lo: ${at(e.low)}; --hi: ${at(e.high)}; --zero: ${at(0)}; --at: ${at(e.mean)}` }, [
      el("i", { class: "edge-range" }), el("i", { class: "edge-zero" }), el("i", { class: "edge-mean" }), el("span", { text: "0" }),
    ]),
    el("span", { class: "edge-facts facts", title: "Ortalama ± t × standart hata. t: ortalamanın sıfırdan kaç standart hata uzakta olduğu; kabaca 2'nin üstü şansla kolay açıklanmaz." },
      facts(`%95 güven aralığı ${r(e.low)} ile ${r(e.high)} arası · ${e.n} işlem${e.t === null ? "" : ` · t = ${fmtN(e.t)}`}`)),
    el("p", { class: "edge-why" }, [el("b", { text: head }), ` ${why}`]),
  ]);
}

// spreadCard is how the results are spread: a bar per whole R, the ends
// gathering what lies beyond.
function spreadCard(R) {
  const names = ["≤ −2", "−1", "0", "+1", "+2", "≥ +3"];
  const bins = names.map(() => 0);
  for (const v of R) bins[Math.min(5, Math.max(0, Math.round(v) + 2))]++;
  const top = Math.max(...bins);
  return el("section", { class: "bk-card" }, [
    el("h3", { text: "R dağılımı" }),
    el("div", { class: "spread", role: "img", "aria-label": names.map((n, i) => `${n}R: ${bins[i]} işlem`).join(", ") }, bins.map((n, i) =>
      el("div", { class: i < 2 ? "neg" : i > 2 ? "pos" : "" }, [el("span", { text: n || "" }), el("i", { style: `--h: ${((n / top) * 100).toFixed(1)}%` }), el("small", { text: names[i] })]))),
  ]);
}

/* ── BT Analiz ──────────────────────────────────────────────────────── */

function renderAnalysis(body) {
  const rs = state.rows, s = state.settings;
  const R = (v, d = 2) => (v === null || v === undefined ? "—" : `${fmtN(v, d)}R`);
  const P = (v) => (v === null || v === undefined ? "—" : fmtPct(v, 1));
  const table = (head, lines) => el("table", { class: "bk-cut" }, [
    el("thead", {}, [el("tr", {}, head.map((h, i) => el("th", { class: i ? "r" : "", text: h })))]),
    el("tbody", {}, lines),
  ]);
  const td = (text, cls = "") => el("td", { class: cls, text });

  // 1) Reliability: is the edge real, or luck.
  const groups = [
    ["Tümü", rs],
    ["Örneklem: Geliştirme", rs.filter((x) => x.t.sample === "Geliştirme")],
    ["Örneklem: Kör test", rs.filter((x) => x.t.sample === "Kör test")],
    ["Kurallar sağlandı: Evet", rs.filter((x) => x.t.rulesOk === "Evet")],
    ["Kurallar sağlandı: Hayır", rs.filter((x) => x.t.rulesOk === "Hayır")],
    ...[...new Set(rs.map((x) => x.t.ruleVersion).filter(Boolean))].map((v) => [`Sürüm: ${v}`, rs.filter((x) => x.t.ruleVersion === v)]),
  ];
  const rel = table(["Grup", "İşlem", "Kazanma", "Ort. net R", "Toplam net R", "Kâr faktörü", "Std. sapma", "t", "%95 alt sınır", "Karar"],
    groups.map(([name, xs]) => {
      const g = btGroup(xs);
      const cls = g.decision === "Anlamlı pozitif kenar" ? "pos" : g.decision === "Kenar yok" ? "neg" : "";
      return el("tr", {}, [td(name), td(String(g.n), "r"), td(P(g.winRate), "r"), td(R(g.mean), "r " + sign(g.mean)),
        td(R(g.total), "r " + sign(g.total)), td(g.pf === null ? "—" : fmtN(g.pf), "r"), td(g.sd === null ? "—" : fmtN(g.sd), "r"),
        td(g.t === null ? "—" : fmtN(g.t), "r"), td(R(g.lower), "r " + sign(g.lower)), td(g.decision, cls)]);
    }));

  // 2) Which target would have paid.
  const tp = btTargets(rs);
  const tpTable = table(["Hedef", "İşlem", "Hedefe ulaşan", "Kazanma", "Beklenti net R", "Toplam net R", "Gerçekleşenden fark"], [
    ...tp.rows.map((r) => el("tr", { class: r.target === tp.best ? "bk-best" : "" }, [td(`${fmtN(r.target, 1)}R`), td(String(r.n), "r"), td(String(r.hits), "r"),
      td(P(r.winRate), "r"), td(R(r.expectancy), "r " + sign(r.expectancy)), td(R(r.total), "r " + sign(r.total)), td(R(r.vsRealized), "r " + sign(r.vsRealized))])),
    el("tr", {}, [td("Gerçekleşen (aynı işlemler)"), td(String(tp.rows[0]?.n ?? 0), "r"), td(""), td(""), td(R(tp.realized), "r " + sign(tp.realized)), td(""), td("")]),
  ]);

  // 3) How many challenges the backtest passes.
  const ch = btChallenges(rs);
  const line = (k, v, cls = "") => el("div", { class: "bk-kv" }, [el("span", { text: k }), el("b", { class: cls, text: v })]);
  const chBox = [
    line("İşlem başı risk", fmtPct(s.riskTarget)), line("Kâr hedefi", fmtPct(s.profitTarget)),
    line("Günlük zarar limiti", fmtPct(s.dailyLimit)), line("Toplam drawdown limiti", fmtPct(s.maxDrawdown)),
    line("Deneme sayısı", String(ch.trials)), line("Geçti", String(ch.passed), ch.passed ? "pos" : ""),
    line("Kaldı", String(ch.failed), ch.failed ? "neg" : ""), line("Sürüyor", String(ch.ongoing)),
    line("Geçme oranı (biten denemeler)", P(ch.passRate)), line("Ort. işlem / biten deneme", ch.perTrial === null ? "—" : fmtN(ch.perTrial, 1)),
  ];

  // 4) What costs take.
  const c = btCosts(rs);
  const costBox = [
    line("Ortalama brüt R", R(c.gross), sign(c.gross)), line("Ortalama maliyet (R)", R(c.cost, 3)),
    line("Ortalama net R", R(c.net), sign(c.net)),
    line("Maliyetin brüt beklentiden yediği pay", c.share === null ? (c.gross !== null && c.gross <= 0 ? "Brüt beklenti ≤ 0" : "—") : P(c.share)),
  ];

  const card = (title, note, ...kids) => el("section", { class: "bk-card bk-wide" }, [el("h3", { text: title, title: note }), ...kids]);
  body.innerHTML = "";
  body.append(verdictCard(rs), el("div", { class: "bk-kpis", id: "bt-facts" }, [
    kpi("En iyi hedef", tp.best === null ? "—" : `${fmtN(tp.best, 1)}R`, "",
      tp.best === null ? "MFE girilen işlem yok" : `Beklenti ${R(tp.rows.find((r) => r.target === tp.best)?.expectancy)} · ${tp.rows[0]?.n ?? 0} işlem`,
      "MFE'ye göre: hangi sabit hedef en yüksek net beklentiyi verirdi (TP simülasyonu)"),
    kpi("Challenge", !ch.trials ? "—" : ch.passed + ch.failed ? `${ch.passed} / ${ch.passed + ch.failed} geçti` : "Sürüyor", ch.passed ? "pos" : ch.failed ? "neg" : "",
      ch.trials ? `${ch.ongoing ? `${ch.ongoing} deneme sürüyor` : "Hepsi bitti"}${ch.passRate === null ? "" : ` · ${fmtN(ch.passRate * 100, 0)}%`}` : "",
      "Backtest sırasıyla, Ayarlar'daki risk ve kurallarla oynanan challenge denemeleri"),
    kpi("Maliyetin payı", c.share === null ? "—" : P(c.share), c.share !== null && c.share >= 0.5 ? "neg" : "",
      c.cost === null ? "" : `İşlem başı ${R(c.cost, 3)}`, "Spread + komisyonun brüt beklentiden yediği pay"),
  ]), fold("analysis", "Ayrıntılar", "Güvenilirlik testi, TP simülasyonu, Challenge simülasyonu ve maliyet etkisi", [
    card("1) Güvenilirlik — beklenti gerçek mi, şans mı?", "t: ortalama R'nin kaç standart hatayla sıfırdan uzak olduğu; kabaca t > 2 şansla açıklanmaz. %95 alt sınır: gerçek beklentinin %95 ihtimalle bundan büyük olduğu değer; 0'ın üstünde değilse kenar kanıtlanmamıştır. Asıl karar Kör test satırına göre: Geliştirme'deki sonuç her zaman iyimserdir.", rel),
    card("2) TP simülasyonu — hangi hedef en iyi?", "MFE girilen işlemler: MFE ≥ hedef ise +hedef, değilse −1R (temkinli); hepsinden maliyet düşülür. En iyi hedef yeşil. Az işlemle (≲50) çıkan en iyi hedef çoğunlukla gürültüdür; Kör testte doğrula.", tpTable),
    el("section", { class: "bk-card" }, [el("h3", { text: "3) Challenge simülasyonu", title: "Backtest sırasıyla, Ayarlar'daki risk ve kurallarla oynanır; geçince ya da kalınca yeni deneme başlar. Günlük limit gün içi kapanan K/Z ile ölçülür (işlem içi dalgalanma görünmez)." }), ...chBox]),
    el("section", { class: "bk-card" }, [el("h3", { text: "4) Maliyet etkisi" }), ...costBox]),
  ]));
}

// MIN_TRADES is where the reliability test starts to mean something.
const MIN_TRADES = 30;

// verdictCard answers the one question BT Analiz is for: is the rule set's
// edge proven. It judges the latest rule version on its blind test when
// there is one (the development sample always flatters), else on all of it.
function verdictCard(rs) {
  const last = rs.length ? rs[rs.length - 1].t.ruleVersion : "";
  const pool = last ? rs.filter((x) => x.t.ruleVersion === last) : rs;
  const blind = pool.filter((x) => x.t.sample === "Kör test");
  const basis = blind.length ? blind : pool;
  const g = btGroup(basis);
  const name = last ? `Kural seti ${last}` : "Kural seti";
  const [head, cls] = g.n < 2 ? ["Henüz karar için işlem yok", ""]
    : g.n < MIN_TRADES ? ["Henüz kanıtlanmadı", ""]
    : g.decision === "Anlamlı pozitif kenar" ? ["Kenar kanıtlandı", "pos"]
    : g.decision === "Kenar yok" ? ["Kenar yok", "neg"]
    : ["Pozitif, ama şans olabilir", "warn"];
  const R = (v) => (v === null || v === undefined ? "—" : `${fmtN(v)}R`);
  const measured = g.n ? `${g.n} işlem · ortalama ${R(g.mean)} · %95 alt sınır ${R(g.lower)}` : "";
  const why = blind.length ? "Kör teste göre." : g.n ? "Kör test işlemi yok: bu, Geliştirme dahil bütün işlemlere göre; gerçekte daha iyimser." : "";
  const progress = g.n < MIN_TRADES ? el("div", { class: "bt-progress", role: "progressbar", "aria-valuemin": "0", "aria-valuemax": String(MIN_TRADES), "aria-valuenow": String(g.n), title: `Güvenilir karar için en az ${MIN_TRADES} işlem` }, [
    el("i", { style: `width: ${Math.min(100, (g.n / MIN_TRADES) * 100).toFixed(1)}%` }),
    el("span", { text: `${g.n}/${MIN_TRADES} işlem` }),
  ]) : null;
  return el("section", { class: `bt-verdict ${cls}`, id: "bt-verdict" }, [
    el("div", { class: "bt-v-name", text: name }),
    el("h2", { class: "bt-v-head", text: head }),
    measured ? el("p", { class: "bt-v-facts facts" }, facts(measured)) : null,
    progress,
    why ? el("p", { class: "bt-v-why", text: why }) : null,
  ]);
}

/* ── Ayarlar ────────────────────────────────────────────────────────── */

const LIST_NAMES = [
  ["account", "Hesap"], ["symbol", "Sembol"], ["session", "Seans"], ["setup", "Setup"],
  ["emotion", "Duygu"], ["tf", "Giriş TF"], ["version", "Kural sürümü"],
];

// The settings page saves itself: a figure when it is left, a list or cost
// the moment it changes. Lists are chips (add, remove) and costs a table, so
// nothing is typed in a format the page has to guess back.
const settingsDraft = { lists: {}, costs: {} };

function renderSettings(body) {
  const s = state.settings, demos = Object.values(state.demoStarts);
  settingsDraft.lists = structuredClone(s.lists || {});
  settingsDraft.costs = { ...(s.costs || {}) };
  const field = (id, label, value, unit, hint) => {
    const input = el("input", { id, type: "number", step: "any", inputmode: "decimal", value, onchange: () => queueSettings(input) });
    return el("label", { class: "bk-set", title: hint }, [el("span", { text: label }), input, el("i", { text: unit })]);
  };
  const pct = (v) => +(v * 100).toFixed(4);
  const form = el("form", { class: "bk-settings", onsubmit: (ev) => ev.preventDefault() }, [
    el("p", { class: "bk-set-note", id: "bs-status", text: "Değişiklikler kendiliğinden kaydedilir." }),
    el("section", { class: "bk-card" }, [
      el("h3", { text: "Hesap ve kurallar", title: demos.length ? "Bu kurallar her hesaba ayrı ayrı uygulanır: Challenge, Funded ve diğerleri bu başlangıç bakiyesinden başlar."
        : "Bu kurallar her hesaba ayrı ayrı uygulanır; her hesap bu başlangıç bakiyesinden başlar." }),
      // Said where there is a demo: a challenge's 10,000 $ would otherwise
      // read as the demo's start.
      demos.length ? el("p", { class: "muted bk-note", id: "bs-scope", text: demos.length > 1 ? "Demoların işlemleri kendi başlangıçlarından hesaplanır."
        : `Demo hesabın işlemleri kendi başlangıcından (${fmtN(demos[0])} $) hesaplanır.` }) : null,
      field("bs-start", "Başlangıç bakiyesi", s.startBalance, "$", "Challenge ya da hesap büyüklüğün. Demo hesap bunu değil kendi başlangıcını kullanır."),
      field("bs-risk", "İşlem başı risk hedefi", pct(s.riskTarget), "%", "Bunu aşan işlemler Journal'da kırmızı görünür."),
      field("bs-daily", "Günlük maks. zarar", pct(s.dailyLimit), "%", "Firmanın kuralı; başlangıç bakiyesi üzerinden."),
      field("bs-dd", "Maks. toplam drawdown", pct(s.maxDrawdown), "%", "Zirveden."),
      field("bs-target", "Kâr hedefi", pct(s.profitTarget), "%", "Challenge fazının hedefi."),
      el("details", { class: "bk-fold bk-adv" }, [
        el("summary", { text: "Gelişmiş" }),
        field("bs-be", "Breakeven eşiği", s.breakevenR, "R", "Sonucu ±bu değerin içinde kalan işlem BE sayılır."),
        field("bs-pcost", "Fiyatsız işlem maliyeti", s.pricelessCostR ?? 0.05, "R", "Manuel R girilen ya da sembolünün maliyeti tanımsız backtest işleminden düşülür."),
      ]),
    ]),
    el("section", { class: "bk-card bk-chips-card" }, [
      el("h3", { text: "Seçenek listeleri", title: "Kartlardaki açılır listelerde çıkanlar. Yön, Üst zaman yönü ve Evet/Hayır sabittir; hesaplar onları okur." }),
      ...LIST_NAMES.flatMap(([k, label]) => [k === "session" ? el("div", { class: "bk-chips-row" }, [
        el("span", { class: "bk-chips-label", text: "Hazır setler" }),
        el("div", {}, [
          el("div", { class: "bk-chips", id: "bs-sets", role: "group", "aria-label": "Hazır setler" }),
          el("p", { class: "muted bk-note", text: "Seçtiğin yöntemin adları Setup listesine eklenir; Genel ve ICT seans adlarını da getirir." }),
        ]),
      ]) : null, el("div", { class: "bk-chips-row" }, [
        el("span", { class: "bk-chips-label", text: label }),
        el("div", { class: "bk-chips", id: `bs-list-${k}`, "data-list": k }),
      ])]),
    ]),
    el("section", { class: "bk-card" }, [
      el("h3", { text: "Sembol maliyetleri", title: "Backtest'in net R'si bunu düşer." }),
      el("p", { class: "muted bk-note", text: "Spread + komisyon, fiyat biriminde, açılış ve kapanış toplamı (XAUUSD 0.35 = 35 cent)." }),
      el("table", { class: "bk-cut bk-costs", id: "bs-costs" }, [
        el("thead", {}, [el("tr", {}, [el("th", { text: "Sembol" }), el("th", { class: "r", text: "Maliyet" }), el("th", { "aria-label": "Sil" })])]),
        el("tbody"),
        el("tfoot", {}, [el("tr", {}, [
          el("td", {}, [el("input", { id: "bs-cost-sym", placeholder: "Sembol (ör. XAUUSD)", "aria-label": "Yeni sembol", onkeydown: (ev) => { if (ev.key === "Enter") { ev.preventDefault(); addCost(); } } })]),
          el("td", { class: "r" }, [el("input", { id: "bs-cost-val", type: "number", step: "any", inputmode: "decimal", placeholder: "0.35", "aria-label": "Maliyet", onkeydown: (ev) => { if (ev.key === "Enter") { ev.preventDefault(); addCost(); } } })]),
          el("td", {}, [el("button", { type: "button", class: "ghost small", id: "bs-cost-add", text: "Ekle", onclick: () => addCost() })]),
        ])]),
      ]),
    ]),
  ]);
  body.innerHTML = "";
  body.append(form);
  for (const [k] of LIST_NAMES) drawChips(k);
  drawCosts();
}

// drawSets shows the ready-made names by way of trading, each on while all of its
// names are on the lists.
function drawSets() {
  $("#bs-sets")?.replaceChildren(...SETS.map((set) => el("button", {
    type: "button", class: "bk-pick", text: set.name, title: set.setup.join(", "), "aria-pressed": String(isOn(set, settingsDraft.lists)),
    onclick: () => pickSet(set),
  })));
}

function pickSet(set) {
  const filed = (k, v) => state.trades.some((t) => (k === "setup" ? t.setup : t.sessionTag) === v);
  const was = JSON.stringify(settingsDraft.lists);
  settingsDraft.lists = turned(settingsDraft.lists, set, filed);
  if (JSON.stringify(settingsDraft.lists) === was) { toast("Bu setin adları işlemlerinde kullanılıyor; listede kalıyor"); return; }
  for (const k of ["session", "setup"]) drawChips(k);
  [...$("#bs-sets").children].find((b) => b.textContent === set.name)?.focus();
  queueSettings($("#bs-sets"));
}

function drawChips(k) {
  if (k === "session" || k === "setup") drawSets();
  const box = $(`#bs-list-${k}`);
  if (!box) return;
  const items = settingsDraft.lists[k] || [];
  const add = el("input", { class: "bk-chip-add", placeholder: "+ Ekle", "aria-label": `${LIST_NAMES.find((x) => x[0] === k)[1]} ekle`,
    onkeydown: (ev) => {
      if (ev.key === "Enter") { ev.preventDefault(); const v = add.value; add.value = ""; addChip(k, v); }
      else if (ev.key === "Backspace" && !add.value && items.length) removeChip(k, items.length - 1);
    },
    onblur: () => { const v = add.value; add.value = ""; if (v.trim()) addChip(k, v, false); } });
  box.replaceChildren(...items.map((v, i) => el("span", { class: "bk-chip" }, [
    el("span", { text: v }),
    el("button", { type: "button", class: "bk-chip-x", text: "×", "aria-label": `${v} kaldır`, title: "Kaldır", onclick: () => removeChip(k, i) }),
  ])), add);
}

function addChip(k, raw, refocus = true) {
  const v = raw.trim();
  const list = settingsDraft.lists[k] || (settingsDraft.lists[k] = []);
  if (v && !list.some((x) => x.toLowerCase() === v.toLowerCase())) list.push(v);
  drawChips(k);
  if (refocus) $(`#bs-list-${k} .bk-chip-add`)?.focus();
  if (v) queueSettings($(`#bs-list-${k}`));
}

function removeChip(k, i) {
  settingsDraft.lists[k].splice(i, 1);
  drawChips(k);
  $(`#bs-list-${k} .bk-chip-add`)?.focus();
  queueSettings($(`#bs-list-${k}`));
}

function drawCosts() {
  const tb = $("#bs-costs tbody");
  if (!tb) return;
  const rows = Object.entries(settingsDraft.costs).sort(([a], [b]) => a.localeCompare(b));
  tb.replaceChildren(...rows.map(([sym, v]) => {
    const input = el("input", { type: "number", step: "any", inputmode: "decimal", value: v, "aria-label": `${sym} maliyeti`,
      onchange: () => { const n = Number(String(input.value).replace(",", ".")); if (Number.isFinite(n) && n >= 0) { settingsDraft.costs[sym] = n; queueSettings(input); } else flashField(input, "failed"); } });
    return el("tr", { "data-sym": sym }, [el("td", { text: sym }), el("td", { class: "r" }, [input]),
      el("td", {}, [el("button", { type: "button", class: "bk-chip-x", text: "×", "aria-label": `${sym} sil`, title: "Sil", onclick: () => { delete settingsDraft.costs[sym]; drawCosts(); queueSettings($("#bs-costs")); } })])]);
  }));
  if (!rows.length) tb.append(el("tr", {}, [el("td", { colspan: "3", class: "muted", text: "Henüz maliyet yok." })]));
}

function addCost() {
  const sym = $("#bs-cost-sym"), val = $("#bs-cost-val");
  const name = sym.value.trim().toUpperCase().replace(/\s+/g, "");
  const n = Number(String(val.value).replace(",", "."));
  if (!name) { flashField(sym, "failed"); sym.focus(); return; }
  if (val.value === "" || !Number.isFinite(n) || n < 0) { flashField(val, "failed"); val.focus(); return; }
  settingsDraft.costs[name] = n;
  sym.value = ""; val.value = "";
  drawCosts();
  sym.focus();
  queueSettings($(`#bs-costs tr[data-sym="${CSS.escape(name)}"] input`) || $("#bs-costs"));
}

// queueSettings saves after a change, one save at a time: a change made while
// one is on its way is sent right after it, with everything as it is then.
let settingsBusy = null, settingsAgain = null;
function queueSettings(field) {
  if (settingsBusy) { settingsAgain = field; return; }
  settingsBusy = saveSettings(field).finally(() => {
    settingsBusy = null;
    const next = settingsAgain;
    settingsAgain = null;
    if (next) queueSettings(next);
  });
}

async function saveSettings(field) {
  const val = (id) => Number(String($(`#${id}`).value).replace(",", "."));
  const ids = ["bs-start", "bs-risk", "bs-daily", "bs-dd", "bs-target", "bs-be", "bs-pcost"];
  const bad = ids.find((id) => $(`#${id}`).value === "" || !Number.isFinite(val(id)) || val(id) < 0);
  if (bad) { flashField($(`#${bad}`).closest(".bk-set"), "failed"); return; }
  const status = $("#bs-status");
  try {
    state.settings = await post("/api/book/settings", {
      startBalance: val("bs-start"), riskTarget: val("bs-risk") / 100, dailyLimit: val("bs-daily") / 100,
      maxDrawdown: val("bs-dd") / 100, profitTarget: val("bs-target") / 100, breakevenR: val("bs-be"), pricelessCostR: val("bs-pcost"),
      lists: settingsDraft.lists, costs: settingsDraft.costs,
    });
    flashField(field?.closest(".bk-set, .bk-chips-row, tr") || field, "saved");
    if (status?.isConnected) { status.textContent = "✓ Kaydedildi"; status.classList.add("ok"); }
  } catch (err) {
    flashField(field?.closest(".bk-set, .bk-chips-row, tr") || field, "failed");
    if (status?.isConnected) { status.textContent = `Kaydedilemedi: ${err.message}`; status.classList.remove("ok"); }
    toast(`Ayarlar kaydedilemedi: ${err.message}`, true);
  }
}

