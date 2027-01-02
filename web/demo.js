// The demo account on screen: TradingView's trading panel over play money.
//
// The server deals (internal/demo): orders fill and stops trigger there, at
// the live bid and ask, with this page open or not. Here are the buttons to
// trade with, the account in the side panel's Demo pane, and the positions on
// the chart — entry, stop and target as lines, the stop and target dragged to
// move them, a pending order dragged to its new price.

import { $, $$, el, amend, api, reread, post, del, toast, guard, onLive, css, signed, marketQuote, shutWhy, placeMenu, money, compact, stamp, hhmm, ask, markChange, claimTouch, FINGER, onPlot, goTo, refill, lotCost, swapMade, figures as inked } from "./core.js";
import { chime } from "./alerts.js";
import { drawPart, tagBox, spread, between, priceTag, HOLDS } from "./labels.js";
import { onPane, setPane, sidePane, setRailCount, isPhone } from "./sidebar.js";
import { openPosition, openOrder } from "./positions.js";
import { costOf, lacks } from "./proppick.js";
import { feeLabel, openFees } from "./demofees.js";
import { locked, paintDemos, paintTrial, openNew, leave } from "./demotrials.js";
import { evenPrice, follow, canEven } from "./follow.js";
import { practiceDesk, asTrade } from "./replaytrade.js";
import { leverOf, marginOf, enough, mostLots } from "./margin.js";

const KEY = "demo.on";
const TAB_KEY = "demo.tab";
// One-click trading: SAT and AL on the chart deal at once, at market, with
// the lots beside them, instead of opening the ticket. Off until turned on,
// and the first time on a device it asks.
const ONE_KEY = "demo.oneclick";
const ONE_ASKED = "demo.oneclick.asked";
const SURE_KEY = "demo.closeask"; // "0" once told to close without asking
const RISK_KEY = "demo.risk"; // percent of the balance the lots are worked out from; away once lots are typed

const state = {
  ctx: null,        // what the chart hands over (attachDemo)
  view: null,       // the account shown: /api/demo, or the practice one while the chart is played back
  live: null,       // /api/demo as last read, whichever is shown
  on: false,        // the panel and the trade buttons are shown
  tab: "positions",
  specs: new Map(), // symbol -> {spec, rate}
  hits: [],         // clickable label parts painted this frame
  lines: [],        // draggable lines painted this frame
  drag: null,       // {kind, id, price, base}
  ticket: null,     // the open ticket's state
  dealing: false,   // a one-click order is on its way
  dockTimer: 0,
  turnTimer: 0,     // the firm's next day, when the limits are new
  nightTimer: 0,    // the broker's, when the next swap is taken
};

/* ── wiring ─────────────────────────────────────────────────────────── */

// attachDemo connects the module to the chart. ctx supplies the chart's
// symbol, series, stage, a redraw, the price formatter and a way to open a
// symbol.
// attachDemo gives the demo what it needs of the chart to be shown on any page;
// bindDemo, once there is a chart, the presses on its lines and labels.
export { bindPointer as bindDemo };
export function attachDemo(ctx) {
  state.ctx = ctx;
  try { state.on = localStorage.getItem(KEY) === "1"; } catch { /* private window */ }
  try { state.tab = localStorage.getItem(TAB_KEY) || "positions"; } catch { /* idem */ }
  $("#btn-demo")?.addEventListener("click", () => setOn(!state.on));
  // Opening the pane from the rail is asking to trade.
  onPane("demo", (open) => { if (open && !state.on) setOn(true); else if (open) refresh(); });
  $("#dd-close")?.addEventListener("click", () => setOn(false));
  $("#dd-reset")?.addEventListener("click", () => (practice ? practice.leave() : endDemo()));
  $("#dd-new")?.addEventListener("click", newDemo);
  $("#dd-trials")?.addEventListener("click", () => goTo("/journal/denemeler"));
  $("#dd-demo")?.addEventListener("change", (ev) => showDemo(Number(ev.target.value)));
  $("#dd-fees")?.addEventListener("click", (ev) => pickFees(ev.currentTarget));
  $("#dd-asks")?.addEventListener("click", () => { setAsksClose(true); renderFigures(); toast("Kapatmadan önce yine sorulacak"); });
  $("#pos-strip")?.addEventListener("click", () => {
    const here = onSymbol();
    if (here.length === 1) openPosition(here[0].id); else openDemo();
  });
  for (const b of $$(".dd-tab")) b.addEventListener("click", () => { state.tab = b.dataset.tab; saveTab(); renderDock(); });
  $("#dq-sell")?.addEventListener("click", (ev) => quick("short", ev.currentTarget));
  $("#dq-buy")?.addEventListener("click", (ev) => quick("long", ev.currentTarget));
  $("#dq-oneclick")?.addEventListener("click", guard(toggleOneClick));
  $("#dq-lots")?.addEventListener("input", () => paintQuick());
  paintOneClick();
  onLive("demo", onEvent);
  onLive("resync", () => refresh());
  onLive("quote", onQuote);
  onLive("snapshot", () => paintQuick());
  apply();
  refresh();
}

function saveTab() { try { localStorage.setItem(TAB_KEY, state.tab); } catch { /* private window */ } }

// Demo on puts SAT/AL on the chart and opens the account's pane; the pane
// can then give way to another one while trading stays on. Off takes both. On a
// phone the account is a page (positions.js), and this is SAT/AL alone.
export function setOn(on) {
  state.on = on;
  try { localStorage.setItem(KEY, on ? "1" : "0"); } catch { /* private window */ }
  if (!isPhone()) {
    if (on) setPane("demo");
    else if (sidePane() === "demo") setPane("");
  }
  apply();
  if (on) refresh();
}

// isOn is whether SAT/AL are on the chart; null, nobody has said yet.
export const isOn = () => { try { return localStorage.getItem(KEY) === null ? null : state.on; } catch { return state.on; } };

// openDemo goes to the demo account from any page: the pane beside the chart, or
// a phone's page of its own.
export function openDemo() {
  if (isPhone()) { goTo("/pozisyonlar"); return; }
  if ($("#view-chart").hidden) goTo("/grafik");
  setTimeout(() => setOn(true), 80);
}

// tradeOnChart goes to the chart, from any page, with SAT/AL on it.
export function tradeOnChart(symbol = "") {
  if ($("#view-chart").hidden) goTo("/grafik");
  if (symbol && symbol !== state.ctx?.symbol()) state.ctx?.open(symbol);
  if (!state.on) setOn(true);
}

// The account's own actions, for its pane and for a phone's page.
export const newDemo = () => openNew(state.view, refresh, guard(reset));
export const endDemo = guard(() => (state.view?.account.rules ? leave(state.view, refresh) : reset()));
export const pickFees = guard((anchor) => state.view && openFees(anchor, state.view, (setting, fees) => {
  state.view.account.fees = setting;
  state.view.fees = fees;
  renderFigures();
  syncTicket();
  refresh(); // what is open ties up another margin
}));

function apply() {
  $("#demo-quick").hidden = !state.on;
  $("#btn-demo")?.classList.toggle("on", state.on);
  paintStrip();
  paintQuick();
  state.ctx?.resize?.();
  state.ctx?.redraw();
}

// demoView is the account as last read, null before the first answer.
export const demoView = () => state.view;

export const refresh = reread(guard(async () => {
  if (practice) { showPractice(); return; }
  await readLive();
  if (practice) return; // begun while the answer was on its way
  state.ctx?.redraw();
  // The firm's day turns with nothing said: its limit, and whether trades are
  // taken, are asked for again as it does.
  clearTimeout(state.turnTimer);
  const next = Date.parse(state.view.trial?.nextReset || "") - Date.now();
  if (next > -60e3 && next < 26 * 3600e3) state.turnTimer = setTimeout(refresh, Math.max(0, next) + 2000);
  clearTimeout(state.nightTimer);
  const night = Date.parse(state.view.night.at) - Date.now();
  if (night > 0 && state.view.positions.some((p) => p.swap)) state.nightTimer = setTimeout(refresh, night + 3000);
}));

// readLive reads the demo and shows it, unless the chart is being played back. Who
// hears of it (demo-read) finds it in demoView already.
async function readLive() {
  const v = state.live = await api("/api/demo");
  for (const p of v.positions) state.specs.set(p.symbol, { ...state.specs.get(p.symbol), contract: p.contract, rate: p.rate });
  if (!practice) {
    state.view = v;
    renderDock();
    paintQuick();
  }
  document.dispatchEvent(new CustomEvent("demo-read", { detail: v })); // the figure in the top bar is its (propguard.js)
}

function show() {
  renderDock();
  paintQuick();
  state.ctx?.redraw();
}

// showDemo puts one of the demos before its owner, here and on the server: the
// chooser's, or one picked on another page.
export const showDemo = guard(async (id) => {
  await post("/api/demo/pick", { id });
  await refresh();
});

// demoSymbolChanged follows the chart to another instrument.
export function demoSymbolChanged() {
  paintQuick();
  paintStrip();
  if (state.ticket) closeTicket();
}

function onEvent(ev) {
  if (ev?.text) {
    toast(ev.text);
    chime();
  }
  if (practice) readLive().catch(() => {}); // the live demo goes on behind it
  else refresh();
}

/* ── playing the chart back ─────────────────────────────────────────── */

// The desk is where orders go: the server's demo or, while the chart is played
// back, an account kept in the page (replaytrade.js) that answers to the same
// calls. It takes the demo's place in the panel, on the chart and in the
// ticket; the demo itself is not touched.
const SERVER = {
  place: (o) => post("/api/demo/orders", o),
  move: (id, o) => post(`/api/demo/orders/${id}`, o),
  cancel: (id) => del(`/api/demo/orders/${id}`),
  modify: (id, levels) => post(`/api/demo/positions/${id}`, levels),
  follow: (id, what) => post(`/api/demo/positions/${id}/follow`, what),
  close: (id, lots) => post(`/api/demo/positions/${id}/close`, lots ? { lots } : {}),
  closeAll: (demo) => post("/api/demo/close", { demo }),
};
let practice = null; // { symbol, interval, desk, calls, leave }
const desk = () => practice?.calls || SERVER;

// startPractice opens the account on the bar under the cursor, with the balance and
// the commission of the demo looked at. What a lot of the symbol is comes from
// the server: a call made before it is known waits for it.
export function startPractice({ symbol, interval, candles, at, leave: away }) {
  const lot = { symbol, contract: 1, rate: 1, lever: 0, fee: () => 0 }, own = state.live?.account;
  const known = specOf(symbol).then((s) => Object.assign(lot, { contract: s.contract, rate: s.rate || 1, lever: leverOf(state.live?.fees?.leverage?.of, s), fee: (entry) => feeAt(s, entry) }));
  known.catch(() => {}); // said to whoever trades
  const account = practiceDesk({ balance: own?.balance > 0 ? own.balance : 100000, candles, at, lot, fees: state.live?.fees ? { ...state.live.fees, rates: null } : null, say: fmt }); // no nights here
  const calls = Object.fromEntries(Object.keys(SERVER).map((k) => [k, async (...args) => { await known; return account[k](...args); }]));
  practice = { symbol, interval, desk: account, calls, leave: away };
  closeTicket();
  showPractice();
}

// stepPractice moves it to the bar of time to and says what happened on the way.
export function stepPractice(to) {
  if (!practice) return;
  const { undone, told } = practice.desk.go(to);
  showPractice();
  if (state.ticket) syncTicket();
  const last = told.at(-1), p = last?.p;
  if (undone) toast("Bu bardan sonra yaptıkların geri alındı");
  else if (last?.what === "short") toast(`${orderName(p)} emri iptal: teminat yetmedi`);
  else if (last?.what === "fill") toast(`${sideName(p.side)} ${lotsText(p.lots)} lot ${p.type} emri doldu: ${fmt(p.entry)}`);
  else if (last) toast(`${last.what === "stop" ? "SL" : "TP"}: ${usd(p.pnl)}`);
}

function showPractice() {
  state.view = practice.desk.view();
  show();
}

// endPractice puts the demo back and asks whether what was traded goes to the replay
// book, where İşlem kaydet writes during a replay.
export function endPractice() {
  if (!practice) return;
  const { interval } = practice, done = practice.desk.finish();
  practice = null;
  state.view = state.live;
  if (state.ticket) closeTicket();
  show();
  refresh();
  if (done.length) keepPractice(done, interval);
}
const keepPractice = guard(async (done, interval) => {
  const sum = done.reduce((n, p) => n + p.pnl, 0);
  const yes = await askClose(`${done.length} işlem geri oynatma defterine yazılsın mı?`, "Bu denemenin toplamı", () => sum,
    { ok: "Yaz", no: "Yazma", text: "Yazılmayan işlemler silinir. Defter: Journal › Backtest." });
  if (!yes) return;
  for (const p of done) await post("/api/journal", asTrade(p, interval));
  document.dispatchEvent(new Event("journal-changed"));
  toast(`${done.length} işlem Journal › Backtest'e yazıldı`);
});

// paintPractice names the panel and the trade buttons for what they are, and puts
// away what only the live demo has.
function paintPractice() {
  const on = !!practice;
  $("#dd-title").hidden = on;
  $("#dd-practice").hidden = !on;
  $("#dd-new").hidden = on;
  $("#dd-trials").hidden = on;
  if (on) {
    $("#dd-reset").textContent = "Bitir";
    $("#dd-reset").title = "Geri oynatmadan çık; işlemleri deftere yazmak sorulur";
  }
}

// shutAt is why a symbol cannot be dealt in now; a bar of the past always can.
const shutAt = (symbol) => (practice ? "" : shutWhy(symbol));

/* ── prices ─────────────────────────────────────────────────────────── */

const HALF = "Yarısını piyasa fiyatından kapat", WHOLE = "Piyasa fiyatından kapat";

// bidAsk is what a symbol deals at: the feed's bid and ask, or its last price
// both ways where the feed has none — the server does the same. While the chart is
// played back its symbol deals at the close of the bar under the cursor.
function bidAsk(symbol) {
  if (practice?.symbol !== symbol) return liveBidAsk(symbol);
  const px = practice.desk.price();
  return { bid: px, ask: px };
}

function liveBidAsk(symbol) {
  const q = marketQuote(symbol);
  if (!q || !(q.price > 0)) return null;
  let { bid, ask } = q;
  if (!(bid > 0) || !(ask > 0) || bid > ask) bid = ask = q.price;
  return { bid, ask };
}

const fmt = (v) => (state.ctx ? state.ctx.price(v) : String(v));
export const nameOf = (symbol) => state.ctx?.title?.(symbol) || symbol;
// Under half a cent is nothing: a float of -0.001 is not a loss to colour red.
const cent = (v) => (Math.abs(v) < 0.005 ? 0 : v);
export const usd = (v) => `${signed(cent(v), money)} $`;
export const tone = (v) => (cent(v) > 0 ? "pos" : cent(v) < 0 ? "neg" : "");
export const sideName = (s) => (s === "short" ? "Short" : "Long");
export const orderName = (o) => `${o.side === "short" ? "Sat" : "Al"} ${o.type}`;
export const lotsText = (v) => String(+v.toFixed(4));
// nightsTip says how many nights a position has been held over and what one takes.
export const nightsTip = (p) => (p.nights ? `${p.nights} gece; bir gecesi ${usd(p.swap * p.lots)}` : "Geceye kalan pozisyondan kesilen ya da ona ödenen");

// pnl is what a position makes at price, as the server books it: its
// commission, both ways, is off it from the start, and the nights as they pass.
export function pnl(p, price) {
  const move = (price - p.entry) * (p.side === "short" ? -1 : 1);
  return (move * (p.contract || 1) * (p.rate || 1) - lotCost(p)) * p.lots;
}

// feeAt is what a lot of a symbol opened at entry will pay (s: specOf's).
function feeAt(s, entry) {
  const f = state.view?.fees;
  return f?.costs && !f.free && s?.spec ? costOf(f.costs, s.spec.class, entry * s.contract * s.rate) : 0;
}

// nightOf is what a lot of a symbol opened at entry on a side pays for a night, below
// 0, or gets (s: specOf's), by the rates of the firm the demo pays.
function nightOf(s, side, entry) {
  const rates = state.view?.fees?.rates, r = rates && s?.spec && (rates[s.listed] || rates[s.market]);
  if (!r) return 0;
  const v = side === "short" ? r.short : r.long;
  return (r.pct ? entry * v / 100 : v) * s.contract * s.rate;
}

// nightTip says when the next night is taken and whose rate it is.
function nightTip(s, nights) {
  const f = state.view.fees, r = f.rates[s.listed] || f.rates[s.market];
  return [`${f.firm}: her gece ${hhmm(state.view.night.at)}'de (New York 17:00) kesilir`, nights > 1 ? `Bu gece hafta sonuyla birlikte ${nights} gecelik` : "",
    r.approx ? "Yaklaşık: firma oranını yayımlamıyor, FTMO'nun oranı" : ""].filter(Boolean).join("\n");
}

export function closePrice(p) {
  const ba = p.practice ? bidAsk(p.symbol) : liveBidAsk(p.symbol);
  if (!ba) return null;
  return p.side === "short" ? ba.ask : ba.bid;
}

function onQuote(q) {
  if (practice) return;
  if (q.symbol === state.ctx?.symbol()) paintQuick();
  if (q.symbol === state.ticket?.symbol) syncTicket(); // its prices, and the market opening meanwhile
  const v = state.view;
  if (!v?.positions.some((p) => p.symbol === q.symbol)) return;
  if (!shutWhy(q.symbol)) v.positions = v.positions.map((p) => (p.symbol === q.symbol ? follow(p, closePrice(p)) : p));
  if (!state.on) return;
  // A tick a second per symbol is plenty for the figures; the chart redraws
  // with its own candles anyway.
  if (!state.dockTimer) {
    state.dockTimer = setTimeout(() => { state.dockTimer = 0; if (!isPhone()) { renderFigures(); renderRows(); } paintStrip(); }, 250);
  }
}

/* ── the trade buttons ──────────────────────────────────────────────── */

// paintQuick shows TradingView's sell and buy buttons, each with its price.
function paintQuick() {
  if (!state.on) return;
  const sym = state.ctx?.symbol();
  const ba = sym ? bidAsk(sym) : null;
  $("#dq-bid").textContent = ba ? fmt(ba.bid) : "—";
  $("#dq-ask").textContent = ba ? fmt(ba.ask) : "—";
  const spread = ba ? ba.ask - ba.bid : 0;
  $("#dq-spread").textContent = ba && spread > 0 ? fmt(spread).replace(/^0[.,]/, ".") : "";
  const why = refused(sym), shut = shutAt(sym), on = oneClick();
  for (const [id, one, slip, past] of [["#dq-sell", "Demo: tek tıkla sat (piyasa)", "Demo: sat", "Geri oynatma: bu barın kapanışından sat"],
    ["#dq-buy", "Demo: tek tıkla al (piyasa)", "Demo: al", "Geri oynatma: bu barın kapanışından al"]]) {
    $(id).disabled = !!why || state.dealing;
    $(id).title = why || shut || (practice ? past : on ? one : slip);
  }
  $("#demo-quick").classList.toggle("practice", !!practice);
  $("#dq-past").hidden = !practice;
  paintValue(sym, ba);
}

// refused is why no new trade can be dealt in a symbol: the demo has ended or rests
// today, or the firm it is held to does not have it. What the symbol is listed as is asked for
// once; until it is known nothing is said, and the server refuses by itself.
function refused(sym) {
  if (practice) return "";
  const why = locked(state.view), markets = state.view?.markets;
  if (why || !markets || !sym) return why;
  const known = state.specs.get(sym);
  if (!known?.spec && !asked.has(sym)) {
    asked.add(sym);
    specOf(sym).then(() => { paintQuick(); if (state.ticket) syncTicket(); }).catch(() => asked.delete(sym));
  }
  const what = known?.spec && lacks(markets, known);
  return what ? `${state.view.account.rules.firm} hesabında ${what} yok` : "";
}
const asked = new Set();

// paintValue writes, while one-click is on, what the lots in the box are
// worth: a click there deals them at once, and 1 lot is a whole bitcoin. Past what
// the margin is enough for, it says how many that is instead.
let specAsked = "";
function paintValue(sym, ba) {
  const v = $("#dq-value");
  if (!v) return;
  v.hidden = !oneClick();
  if (v.hidden) return;
  const lots = Number($("#dq-lots").value);
  const s = sym ? state.specs.get(sym) : null;
  if (sym && !s?.spec && specAsked !== sym) {
    specAsked = sym;
    specOf(sym).then(() => paintQuick()).catch(() => {});
  }
  if (!ba || !(lots > 0) || !(s?.contract > 0) || !(s.rate > 0)) {
    v.textContent = "";
    v.title = "";
    return;
  }
  const mid = (ba.bid + ba.ask) / 2, value = mid * lots * s.contract * s.rate;
  const bal = state.view?.account?.balance || 0, can = carries(s, mid), over = !enough(can.free, can.lot, lots);
  v.textContent = over ? mostText(can, can.free) : `≈${compact(value)} $`;
  v.classList.toggle("over", over);
  if (over) { v.title = `${shortText(can, can.free)}\n${marginTip(can)}`; return; }
  const fee = feeAt(s, mid) * lots;
  v.title = `${lotsText(lots)} lot ≈ ${money(value)} $ değerinde` + (bal > 0 ? ` · bakiyeye oranı %${Math.round((value / bal) * 100)}` : "")
    + (fee > 0 ? ` · komisyon ${money(fee)} $` : "");
}

async function specOf(symbol) {
  if (state.specs.has(symbol) && state.specs.get(symbol).spec) return state.specs.get(symbol);
  const res = await api(`/api/instrument?symbol=${encodeURIComponent(symbol)}`);
  const v = { spec: res.spec, market: res.market, listed: res.listed, contract: res.spec.contractSize, rate: res.quoteToAccount || 0 };
  state.specs.set(symbol, v);
  return v;
}

// carries is the margin a lot of a symbol opened at entry takes (s: specOf's), and what the
// demo has of it: free now, and all, which is what an order that waits is held to.
function carries(s, entry) {
  const lends = state.view?.fees?.leverage, lever = leverOf(lends?.of, s), v = atQuotes(state.view);
  if (!v?.account) return { lot: 0 }; // not read yet
  return { lever, firm: lends?.firm, lot: marginOf(s, lever, entry, 1), all: v.equity, free: v.equity - (v.margin || 0) };
}
// mostText is how many lots that is, of a cheap coin in thousands, cut and not rounded.
function mostText(can, has) {
  const n = mostLots(has, can.lot), unit = n >= 1e6 ? 1e5 : 100;
  return `en çok ${n < 1e4 ? lotsText(n) : compact(Math.floor(n / unit) * unit)}`;
}
const shortText = (can, has) => `teminat yetmiyor: ${mostText(can, has)} lot açılabilir`;
const marginTip = (can) => `1 lot ${money(can.lot)} $ teminat ister, boşta ${money(Math.max(0, can.free))} $ var\nKaldıraç 1:${can.lever}${can.firm ? ` (${can.firm})` : ""}`;

/* ── one-click trading ───────────────────────────────────────────────── */

const oneClick = () => localStorage.getItem(ONE_KEY) === "1";

function paintOneClick() {
  const on = oneClick();
  const b = $("#dq-oneclick");
  if (!b) return;
  b.classList.toggle("on", on);
  b.setAttribute("aria-pressed", on ? "true" : "false");
  b.title = on ? "Tek tıkla işlem: açık — SAT/AL anında piyasadan işler" : "Tek tıkla işlem: kapalı — SAT/AL emir fişini açar";
  $("#demo-quick")?.classList.toggle("armed", on);
  paintQuick();
}

async function toggleOneClick() {
  const on = !oneClick();
  if (on && localStorage.getItem(ONE_ASKED) !== "1") {
    const yes = await ask({
      title: "Tek tıkla işlem açılsın mı?",
      text: "Açıkken grafikteki SAT ve AL, emir fişini açmadan, yanındaki lot kadar piyasadan anında işlem açar; SL ve TP olmadan. "
        + "Yalnız demo hesapta çalışır. ⚡ ile istediğin an kapatırsın.",
      ok: "Aç",
    });
    if (!yes) return;
    try { localStorage.setItem(ONE_ASKED, "1"); } catch { /* private window */ }
  }
  try { localStorage.setItem(ONE_KEY, on ? "1" : "0"); } catch { /* private window */ }
  paintOneClick();
  toast(on ? "Tek tıkla işlem açık" : "Tek tıkla işlem kapalı");
}

// In a closed market there is nothing to deal at once: the ticket takes an order
// that waits for the open.
function quick(side, anchor) {
  if (oneClick() && !shutAt(state.ctx?.symbol())) quickOrder(side);
  else openTicket(side, anchor);
}

// quickOrder deals at market with the bar's lots, no stop or target: those
// go on afterwards by dragging the position's line.
const quickOrder = guard(async (side) => {
  const symbol = state.ctx?.symbol();
  if (!symbol) return;
  const lots = Number($("#dq-lots").value);
  if (!(lots > 0)) throw new Error("lot gir");
  if (state.dealing) return; // the last one is still on its way
  state.dealing = true;
  paintQuick();
  let got;
  try {
    got = await desk().place({ demo: state.view?.account.id, symbol, side, type: "market", lots, price: 0, stop: 0, target: 0 });
  } finally {
    state.dealing = false;
    paintQuick();
  }
  const name = state.ctx.title?.(symbol) || symbol;
  if (!practice) toast(`Demo ${side === "short" ? "SAT" : "AL"} ${lotsText(lots)} ${name}${got?.entry > 0 ? ` @ ${fmt(got.entry)}` : ""}`);
  await refresh();
});

/* ── the ticket ─────────────────────────────────────────────────────── */

function openTicket(side, anchor, at = {}) {
  closeTicket();
  const symbol = state.ctx?.symbol();
  if (!symbol) return;
  const t = state.ticket = { symbol, side, type: at.type || (shutAt(symbol) ? "limit" : "market"), node: null };
  const lots = Number($("#dq-lots").value) || 1;
  const node = t.node = el("div", { class: "popover demo-ticket", id: "demo-ticket", role: "dialog", "aria-label": "Demo emir" });
  node.innerHTML = `
    <div class="pop-head"><span>Demo emir · <b class="dt-sym"></b></span><button class="ghost small" data-act="close" title="Kapat">✕</button></div>
    <div class="dt-body">
      <div class="dt-sides">
        <button type="button" class="dt-side sell" data-side="short"><span>SAT</span><b class="dt-bid">—</b></button>
        <button type="button" class="dt-side buy" data-side="long"><span>AL</span><b class="dt-ask">—</b></button>
      </div>
      <div class="dt-types" role="group" aria-label="Emir türü">
        <button type="button" data-type="market">Piyasa</button>
        <button type="button" data-type="limit">Limit</button>
        <button type="button" data-type="stop">Stop</button>
      </div>
      <label class="dt-row dt-price">Fiyat<input type="number" step="any" id="dt-price"></label>
      <label class="dt-row"><span>Lot <small id="dt-most"></small></span><input type="number" step="any" min="0" id="dt-lots"></label>
      <label class="dt-row">Risk %<input type="number" step="any" min="0" id="dt-risk" placeholder="SL gir" title="Stop vurursa bakiyenin yüzde kaçı gitsin: yazınca lotu stop'a göre hesaplar"></label>
      <label class="dt-row">Stop loss<input type="number" step="any" min="0" id="dt-stop" placeholder="yok"></label>
      <label class="dt-row">Take profit<input type="number" step="any" min="0" id="dt-target" placeholder="yok"></label>
      <div class="dt-read facts" id="dt-read"></div>
      <button type="button" class="primary dt-go" id="dt-go"></button>
    </div>`;
  document.body.append(node);
  if (practice) $(".pop-head span", node).firstChild.textContent = "Geri oynatma · ";
  $(".dt-sym", node).textContent = state.ctx.title?.(symbol) || symbol;
  $("#dt-lots", node).value = lots;
  const from = at.price || (t.type === "market" ? 0 : bidAsk(symbol)?.bid);
  if (from) $("#dt-price", node).value = +from.toPrecision(10);
  for (const [id, level] of [["#dt-stop", at.stop], ["#dt-target", at.target]]) if (level > 0) $(id, node).value = +level.toPrecision(10);
  t.risk = riskKept();
  $("#dt-risk", node).value = t.risk || "";
  node.addEventListener("click", (ev) => {
    const b = ev.target.closest("button");
    if (!b) return;
    if (b.dataset.act === "close") closeTicket();
    if (b.dataset.side) { t.side = b.dataset.side; syncTicket(); }
    if (b.dataset.type) {
      t.type = b.dataset.type;
      const p = $("#dt-price", node);
      if (t.type !== "market" && !p.value) {
        const ba = bidAsk(symbol);
        if (ba) p.value = +((ba.bid + ba.ask) / 2).toPrecision(10);
      }
      syncTicket();
    }
  });
  node.addEventListener("input", (ev) => {
    if (ev.target.id === "dt-risk") keepRisk(t, Number(ev.target.value));
    if (ev.target.id === "dt-lots") keepRisk(t, 0);
    syncTicket();
  });
  node.addEventListener("keydown", (ev) => {
    if (ev.key === "Escape") closeTicket();
    if (ev.key === "Enter") { ev.preventDefault(); submit(); }
  });
  $("#dt-go", node).addEventListener("click", submit);
  placeMenu(node, anchor);
  specOf(symbol).then((s) => {
    if (state.ticket !== t) return;
    t.spec = s;
    const lotsIn = $("#dt-lots", node);
    lotsIn.step = String(s.spec.lotStep || "any");
    lotsIn.min = String(s.spec.lotMin || 0);
    syncTicket();
  }).catch(() => {});
  syncTicket();
  setTimeout(() => document.addEventListener("pointerdown", outside, true), 0);
  $("#dt-lots", node).focus();
}

function outside(ev) {
  if (state.ticket && !state.ticket.node.contains(ev.target) && !ev.target.closest?.(".demo-quick")) closeTicket();
}

function closeTicket() {
  state.ticket?.node.remove();
  state.ticket = null;
  document.removeEventListener("pointerdown", outside, true);
  state.ctx?.redraw();
}

// ticketOrder reads the ticket into the order the server takes.
function ticketOrder() {
  const t = state.ticket, n = t.node;
  const num = (id) => { const v = Number($(id, n).value); return isFinite(v) && v > 0 ? v : 0; };
  return {
    demo: state.view?.account.id, symbol: t.symbol, side: t.side, type: t.type, lots: num("#dt-lots"),
    price: t.type === "market" ? 0 : num("#dt-price"), stop: num("#dt-stop"), target: num("#dt-target"),
  };
}

// The risk last sized by is kept on the device: who trades one percent does so
// every time. Typing lots lets go of it.
const riskKept = () => { try { return Number(localStorage.getItem(RISK_KEY)) || 0; } catch { return 0; } };
function keepRisk(t, percent) {
  t.risk = percent > 0 && percent <= 100 ? percent : 0;
  try { if (t.risk) localStorage.setItem(RISK_KEY, String(t.risk)); else localStorage.removeItem(RISK_KEY); } catch { /* private window */ }
}

// sizeTicket keeps the ticket's lots and risk in step: the one typed last holds,
// and the other follows from what a lot loses at the stop, the commission in it, up to
// the most the margin is enough for. It says what is in the way: no stop to measure by,
// a lot too large for it, or the margin.
function sizeTicket(t, entry, stop, most) {
  const lotsIn = $("#dt-lots", t.node), riskIn = $("#dt-risk", t.node), bal = state.view?.account?.balance || 0, s = t.spec;
  const lost = s && s.rate > 0 && entry > 0 && stop > 0
    ? -pnl({ side: t.side, entry, lots: 1, contract: s.contract, rate: s.rate, fee: feeAt(s, entry) }, stop) : 0;
  if (!(lost > 0) || !(bal > 0)) {
    if (!t.risk && riskIn !== document.activeElement) riskIn.value = "";
    return t.risk ? "risk için stop gir" : "";
  }
  if (!t.risk) {
    if (riskIn !== document.activeElement) riskIn.value = +(Number(lotsIn.value) * lost / bal * 100).toFixed(2) || "";
    return "";
  }
  const { lotStep, lotMin } = s.spec, step = lotStep > 0 ? lotStep : 0.01, least = lotMin > 0 ? lotMin : step;
  const lots = Math.floor(bal * t.risk / 100 / lost / step + 1e-9) * step;
  lotsIn.value = +Math.max(Math.min(lots, most), least).toFixed(8);
  if (lots < least) return `en küçük lot (${lotsText(least)}) bile bu riski aşar`;
  return lots > most && most >= least ? `teminat en çok ${lotsText(most)} lota yetiyor, risk ${(most * lost / bal * 100).toFixed(2)}% olur` : "";
}

// syncTicket redraws the ticket from its inputs: the side and type chosen,
// the prices, and what the stop and target would make.
function syncTicket() {
  const t = state.ticket;
  if (!t) return;
  const n = t.node;
  const ba = bidAsk(t.symbol);
  $(".dt-bid", n).textContent = ba ? fmt(ba.bid) : "—";
  $(".dt-ask", n).textContent = ba ? fmt(ba.ask) : "—";
  for (const b of $$(".dt-side", n)) b.classList.toggle("on", b.dataset.side === t.side);
  const shut = shutAt(t.symbol);
  for (const b of $$(".dt-types button", n)) {
    b.classList.toggle("on", b.dataset.type === t.type);
    if (b.dataset.type === "market") { b.disabled = !!shut; b.title = shut; }
  }
  $(".dt-price", n).hidden = t.type === "market";
  let o = ticketOrder();
  const entry = o.type === "market" ? (ba ? (o.side === "short" ? ba.bid : ba.ask) : 0) : o.price;
  const can = t.spec?.rate > 0 && entry > 0 ? carries(t.spec, entry) : { lot: 0 }, has = o.type === "market" ? can.free : can.all;
  const sizing = sizeTicket(t, entry, o.stop, mostLots(has, can.lot));
  o = ticketOrder();
  const over = can.lot > 0 && !enough(has, can.lot, o.lots), label = $("#dt-most", n);
  label.textContent = can.lot > 0 ? mostText(can, has) : "";
  label.title = can.lot > 0 ? marginTip(can) : "";
  const no = refused(t.symbol);
  const parts = [], say = (text, cls = "", tip = null) => parts.push(el("span", { class: cls, title: tip }, inked(text)));
  if (no) say(no, "warn");
  else if (shut) say(`${shut}; limit ve stop emri açılışı bekler.`, "warn");
  if (sizing) say(sizing, "warn");
  if (over) say(shortText(can, has), "warn");
  else if (can.lot > 0 && !enough(can.free, can.lot, o.lots)) say(`boştaki teminat şimdi ${lotsText(mostLots(can.free, can.lot))} lota yetiyor; dolarken de yetmezse emir iptal olur`, "warn");
  if (t.spec && entry > 0 && o.lots > 0 && t.spec.rate > 0) {
    const pos = { side: o.side, entry, lots: o.lots, contract: t.spec.contract, rate: t.spec.rate, fee: feeAt(t.spec, entry) };
    const bal = state.view?.account?.balance || 0;
    const share = (v) => (bal > 0 ? ` (${(Math.abs(v) / bal * 100).toFixed(2)}%)` : "");
    if (o.stop) { const v = pnl(pos, o.stop); say(`SL'de ${usd(v)}${share(v)}`, "neg"); }
    if (o.target) { const v = pnl(pos, o.target); say(`TP'de ${usd(v)}${share(v)}`, "pos"); }
    if (o.stop && o.target) say(`R ${(Math.abs(o.target - entry) / Math.abs(entry - o.stop)).toFixed(2)}`);
    // What a move costs says more about a size than its value does.
    const worth = entry * o.lots * t.spec.contract * t.spec.rate;
    say(`değer ${money(worth)} $`);
    say(`fiyat %1 oynarsa ±${money(worth / 100)} $`);
    const night = nightOf(t.spec, o.side, entry) * o.lots, nights = state.view.night?.counts[t.spec.market] || 1;
    if (night) say(`geceye kalırsa ${usd(night * nights)}${nights > 1 ? ` (${nights} gece)` : ""}`, "", nightTip(t.spec, nights));
    if (pos.fee > 0) say(`komisyon ${money(pos.fee * o.lots)} $`, "", `${state.view.fees.firm}: açılış ve kapanış toplamı; SL ve TP sonuçlarından düşüldü`);
  }
  refill($("#dt-read", n), ...parts);
  const go = $("#dt-go", n);
  if (!t.sending) go.disabled = !!no || over;
  const verb = o.side === "short" ? "SAT" : "AL";
  go.textContent = o.type === "market"
    ? `${verb} ${lotsText(o.lots || 0)} · piyasa`
    : `${orderName(o)} ${lotsText(o.lots || 0)} @ ${o.price ? fmt(o.price) : "—"}`;
  go.classList.toggle("sell", o.side === "short");
}

const submit = guard(async () => {
  const t = state.ticket;
  if (!t) return;
  const o = ticketOrder();
  if (!(o.lots > 0)) throw new Error("lot gir");
  t.sending = $("#dt-go", t.node).disabled = true;
  try {
    await desk().place(o);
  } finally {
    t.sending = false;
    if (state.ticket === t) $("#dt-go", t.node).disabled = false;
  }
  $("#dq-lots").value = o.lots;
  closeTicket();
  await refresh();
});

/* ── the account panel ──────────────────────────────────────────────── */

// atQuotes is a demo's view with its open trades at the price they would close at
// now; one without a quote keeps the server's figure.
export function atQuotes(v) {
  if (!v?.account) return v;
  const positions = (v.positions || []).map((p) => {
    const px = closePrice(p);
    return px ? { ...p, float: pnl(p, px) } : p;
  });
  const float = positions.reduce((sum, p) => sum + (p.float || 0), 0);
  return { ...v, positions, float, equity: v.account.balance + float };
}

function figures() {
  if (!state.view) return null;
  const { account: a, float, equity } = atQuotes(state.view);
  return { bal: a.balance, float, equity, taken: a.taken || 0, total: equity + (a.taken || 0) - a.start, start: a.start };
}

function renderFigures() {
  const f = figures();
  const box = $("#dd-figs");
  if (!box || !f) return;
  const share = f.total / f.start * 100;
  const shareText = signed(share, (a) => a.toFixed(2));
  // Built once and then updated in place: it is redrawn on every tick, and
  // a figure that just changed keeps its tint instead of being replaced.
  if (!box.querySelector("[data-f]")) {
    box.innerHTML = `
    <span>Bakiye <b data-f="bal"></b></span>
    <span>Net değer <b data-f="equity" title="Net değer = bakiye + açık K/Z"></b></span>
    <span>Açık K/Z <b data-f="float" title="Açık pozisyonların canlı fiyatla K/Z'si; long bid'le, short ask'le, komisyon düşülmüş"></b></span>
    <span>Toplam <b data-f="total"></b> <i data-f="share"></i></span>`;
  }
  const put = (k, text, toneOf) => {
    const n = box.querySelector(`[data-f="${k}"]`);
    if (n.textContent !== text) n.textContent = text;
    if (toneOf !== undefined) n.classList.toggle("pos", tone(toneOf) === "pos"), n.classList.toggle("neg", tone(toneOf) === "neg");
    return n;
  };
  const out = f.taken ? `${money(f.taken)} $` : ""; // what a funded one has paid out
  markChange(put("bal", money(f.bal)), "demo.balance", Math.round(f.bal * 100) / 100);
  box.querySelector('[data-f="bal"]').title = `Bakiye = başlangıç + kapanan işlemlerin K/Z'si${out ? ` − çekilen ${out}` : ""}`;
  put("equity", money(f.equity));
  put("float", usd(f.float), f.float);
  put("total", usd(f.total), f.total).title = `Toplam = net değer ${out ? `+ çekilen ${out} ` : ""}− başlangıç (${money(f.start)} $)\nYüzde: toplam ÷ başlangıç`;
  put("share", `${shareText}%`);
  const fees = $("#dd-fees");
  if (fees) {
    fees.textContent = feeLabel(state.view);
    fees.hidden = !!practice || state.view.account.state !== "open";
  }
  const asks = $("#dd-asks");
  if (asks) asks.hidden = asksClose();
  paintTrial(state.view, f.equity, refresh);
}

function renderDock() {
  if (!state.view) return;
  const v = state.view;
  if (!practice) setRailCount("demo", v.demos.reduce((n, d) => n + d.open, 0));
  paintStrip();
  if (isPhone()) return; // its page draws itself (positions.js)
  $("#dd-n-pos").textContent = v.positions.length || "";
  $("#dd-n-ord").textContent = v.orders.length || "";
  paintDemos(v);
  paintPractice();
  for (const b of $$(".dd-tab")) b.classList.toggle("on", b.dataset.tab === state.tab);
  renderFigures();
  renderRows();
}

// onSymbol is what is open on the chart's symbol.
const onSymbol = () => (state.view?.positions || []).filter((p) => p.symbol === state.ctx?.symbol());

// paintStrip is a phone's line under the chart: what is open on this symbol
// and what it makes now, a tap from its sheet. Nothing open, no line. Colour
// says one thing, whether it makes or loses; which way it faces is a word.
function paintStrip() {
  const box = $("#pos-strip");
  if (!box) return;
  const here = state.on ? onSymbol() : [];
  if (box.hidden !== !here.length) { box.hidden = !here.length; dispatchEvent(new Event("resize")); }
  if (!here.length) return;
  const made = here.reduce((sum, p) => { const px = closePrice(p); return sum + (px ? pnl(p, px) : p.float || 0); }, 0);
  const what = here.length > 1 ? `${here.length} pozisyon` : `${sideName(here[0].side)} ${lotsText(here[0].lots)} lot`;
  const [name, sum] = box.children;
  if (name.textContent !== what) name.textContent = what;
  sum.textContent = usd(made);
  sum.className = tone(made);
}

function renderRows() {
  const v = state.view, body = $("#dd-body");
  if (!v || !body) return;
  // Keep a level being typed into: a tick must not wipe it.
  if (body.contains(document.activeElement) && document.activeElement.tagName === "INPUT") {
    for (const p of v.positions) {
      const cell = body.querySelector(`[data-float="${p.id}"]`);
      const px = closePrice(p);
      if (cell && px) { const x = pnl(p, px); cell.textContent = usd(x); cell.className = "dd-pnl " + tone(x); }
    }
    return;
  }
  const sym = (s) => `<button class="dd-sym" data-open="${s}">${nameOf(s)}</button>`;
  const side = (s, text) => `<span class="dd-side ${s === "short" ? "neg" : "pos"}">${text}</span>`;
  const field = (label, value, cls = "") => `<div class="dd-f ${cls}"><span>${label}</span><b>${value}</b></div>`;
  // What its nights have taken or given, once there has been one.
  const nights = (p) => (cent(swapMade(p)) ? `<div class="dd-f"><span>Swap</span><b class="${tone(swapMade(p))}" title="${nightsTip(p)}">${usd(swapMade(p))}</b></div>` : "");
  // Each position, order or closed trade is a card: what and which way with
  // its result on top, the figures under it, what can be done at the foot.
  const card = (kind, top, fields, foot = "", more = "") =>
    `<div class="dd-card" data-row="${kind}"><div class="dd-top">${top}</div><div class="dd-fields">${fields}</div>${more}${foot ? `<div class="dd-foot">${foot}</div>` : ""}</div>`;
  let html = "";
  if (state.tab === "positions") {
    if (!v.positions.length) html = `<p class="dd-empty">Açık pozisyon yok.</p>`;
    if (v.positions.length > 1) html = `<div class="dd-all"><button class="ghost small" data-all>Hepsini kapat</button></div>`;
    for (const p of v.positions) {
      const px = closePrice(p), x = px ? pnl(p, px) : p.float, shut = shutAt(p.symbol), off = shut ? " disabled" : "";
      const chip = (what, name, on, tip) => `<button class="dd-chip" data-follow="${what}" data-id="${p.id}" aria-pressed="${!!on}" title="${tip}">${name}${on ? ` <b>${on}</b>` : ""}</button>`;
      const follows = !(p.stop > 0) ? "" : '<div class="dd-follow">'
        + chip("trail", "Takip eden stop", trails(p), "Fiyat lehine gittikçe stop, şimdiki uzaklığıyla arkasından gelir; geri dönmez")
        + (canEven(p) ? chip("even", "1R'de başabaş", evens(p), "Kâr, ilk stop'un riski kadar olunca (1R) stop başabaşa gelir") : "") + "</div>";
      const level = (lv, val) => `<label class="dd-f"><span>${lv === "stop" ? "SL" : "TP"}</span><input class="dd-lv" data-pos="${p.id}" data-lv="${lv}" type="number" step="any" value="${val || ""}" placeholder="—"></label>`;
      html += card("position",
        `${sym(p.symbol)}${side(p.side, sideName(p.side))}<b class="dd-pnl ${tone(x)}" data-float="${p.id}">${usd(x || 0)}</b>`,
        field("Lot", lotsText(p.lots)) + field("Giriş", fmtFor(p.symbol, p.entry)) + field("Fiyat", px ? fmtFor(p.symbol, px) : "—") + level("stop", p.stop) + level("target", p.target)
          + (p.fee ? field("Komisyon", `${money(p.fee * (p.lots + (p.closedLots || 0)))} $`) : "") + nights(p)
          + (p.realized ? `<div class="dd-f"><span>Alınan</span><b class="${tone(p.realized)}" title="Kısmi kapatılan ${lotsText(p.closedLots || 0)} lotun K/Z'si; bakiyeye işlendi">${usd(p.realized)}</b></div>` : ""),
        `<span>Açılış ${stamp(p.entryTime)}</span><span class="dd-act">`
          + `<button class="ghost small" data-be="${p.id}" title="Stop'u başabaşa çek: giriş, komisyon varsa onu da çıkaran fiyat">BE</button>`
          + `<button class="ghost small" data-half="${p.id}" title="${shut || HALF}"${off}>½</button>`
          + `<button class="ghost small" data-close="${p.id}" title="${shut || WHOLE}"${off}>Kapat</button></span>`,
        follows);
    }
  } else if (state.tab === "orders") {
    if (!v.orders.length) html = `<p class="dd-empty">Bekleyen emir yok.</p>`;
    for (const o of v.orders) {
      html += card("order",
        `${sym(o.symbol)}${side(o.side, orderName(o))}<b class="dd-pnl dd-px">${fmtFor(o.symbol, o.price)}</b>`,
        field("Lot", lotsText(o.lots)) + field("SL", o.stop ? fmtFor(o.symbol, o.stop) : "—") + field("TP", o.target ? fmtFor(o.symbol, o.target) : "—"),
        `<span>Verildi ${stamp(o.created)}</span><button class="ghost small" data-cancel="${o.id}">İptal</button>`);
    }
  } else {
    if (!v.history.length) html = `<p class="dd-empty">Kapanmış işlem yok.</p>`;
    const how = { stop: "SL", target: "TP", manual: "Elle" };
    for (const p of v.history) {
      html += card("history",
        `${sym(p.symbol)}${side(p.side, sideName(p.side))}<b class="dd-pnl ${tone(p.pnl)}">${usd(p.pnl)}</b>`,
        field("Lot", lotsText(p.lots)) + field("Giriş", fmtFor(p.symbol, p.entry))
          + field(p.closedLots ? "Ort. çıkış" : "Çıkış", fmtFor(p.symbol, p.exit))
          + field("Sonuç", (how[p.outcome] || p.outcome) + (p.closedLots ? " · kısmi" : ""))
          + (p.mae ? field("En kötü", fmtFor(p.symbol, p.mae)) + field("En iyi", fmtFor(p.symbol, p.mfe)) : "")
          + (p.fee ? field("Komisyon", `${money(p.fee * p.lots)} $`) : "") + nights(p),
        p.exitTime ? `<span>Kapanış ${stamp(p.exitTime)}</span>` : "");
    }
  }
  // Written into the rows that stand (amend): this is drawn with every price, and a
  // tip over a button, or a press on it, is lost with a button that is replaced.
  const next = body.cloneNode(false);
  next.innerHTML = html;
  if (!amend(body, next)) { body.replaceChildren(...next.childNodes); return; }
  const boxes = $$(".dd-lv", body); // amend leaves boxes alone; none is being typed in here
  $$(".dd-lv", next).forEach((n, i) => {
    Object.assign(boxes[i].dataset, { pos: n.dataset.pos, lv: n.dataset.lv });
    if (boxes[i].value !== n.value) boxes[i].value = n.value;
  });
}

// fmtFor writes a price in the chart's precision when it is the chart's
// symbol, and plainly otherwise.
export function fmtFor(symbol, v) {
  return state.ctx ? state.ctx.price(v, symbol) : String(v);
}

function bindDock() {
  const body = $("#dd-body");
  body.addEventListener("click", guard(async (ev) => {
    const b = ev.target.closest("button");
    if (!b) return;
    if (b.dataset.open) state.ctx?.open(b.dataset.open);
    if (b.dataset.all !== undefined) { await closeAll(); return; }
    const run = b.dataset.close ? () => closeWhole(Number(b.dataset.close))
      : b.dataset.half ? () => closeHalf(Number(b.dataset.half))
      : b.dataset.be ? () => breakeven(Number(b.dataset.be))
      : b.dataset.follow ? () => setFollow(Number(b.dataset.id), b.dataset.follow)
      : b.dataset.cancel ? () => desk().cancel(Number(b.dataset.cancel))
      : null;
    if (!run) return;
    // Reread whatever the answer: a position the server already closed (its
    // stop filled while the page was asleep) answers 409, and only a fresh
    // list stops its row asking to be closed again.
    try { await run(); } finally { await refresh(); }
  }));
  body.addEventListener("change", guard(async (ev) => {
    const inp = ev.target.closest(".dd-lv");
    if (!inp) return;
    const p = state.view.positions.find((x) => String(x.id) === inp.dataset.pos);
    if (!p) return;
    const v = Number(inp.value) || 0;
    try {
      await desk().modify(p.id, { [inp.dataset.lv]: v }); // alone: a stop that follows is not where it was read
    } finally {
      inp.blur();
      await refresh();
    }
  }));
}

// A close is at market and cannot be taken back, and the buttons that do it
// stand a few pixels from those that do not. Each asks first, until told not to.
export const asksClose = () => { try { return localStorage.getItem(SURE_KEY) !== "0"; } catch { return true; } };
export function setAsksClose(on) {
  try { if (on) localStorage.removeItem(SURE_KEY); else localStorage.setItem(SURE_KEY, "0"); } catch { /* private window */ }
}

// askClose is the question itself: what is closed, and what it makes, which goes
// on with the price while the question stands.
async function askClose(title, what, worth, { more = [], ok = "Kapat", ...rest } = {}) {
  const makes = el("b", { "data-money": "" });
  const tell = () => { const x = worth(); makes.textContent = usd(x); makes.className = tone(x); };
  tell();
  const live = setInterval(tell, 500);
  const yes = await ask({ title, body: [el("div", { class: "ask-close" }, [el("span", { text: what }), makes]), ...more], ok, ...rest });
  clearInterval(live);
  return yes;
}
const makesNow = (p) => { const px = closePrice(p); return px ? pnl(p, px) : p.float || 0; };

// sure asks before lots of a position are closed, unless told not to.
async function sure(p, lots) {
  if (!asksClose()) return true;
  const never = el("input", { type: "checkbox" });
  const yes = await askClose(lots < p.lots ? "Yarısı kapatılsın mı?" : "Pozisyon kapatılsın mı?",
    `${nameOf(p.symbol)} ${sideName(p.side)} ${lotsText(lots)} lot`, () => makesNow(p) * lots / p.lots,
    { more: [el("label", { class: "ask-never" }, [never, el("span", { text: "Bir daha sorma" })])] });
  if (yes && never.checked) setAsksClose(false);
  return yes;
}

// closeAll closes everything open in the demo looked at. So much at once is
// always asked about; what is in a market that is shut stays, by name.
export const closeAll = guard(async () => {
  const open = state.view?.positions.filter((p) => !shutAt(p.symbol)) || [], names = [...new Set(open.map((p) => nameOf(p.symbol)))];
  if (!open.length) throw new Error("Açık pozisyonların piyasası şu an kapalı.");
  const what = names.slice(0, 3).join(", ") + (names.length > 3 ? ` +${names.length - 3}` : "");
  if (!(await askClose(`${open.length} pozisyon kapatılsın mı?`, what, () => open.reduce((sum, p) => sum + makesNow(p), 0)))) return;
  try {
    const done = await desk().closeAll(state.view.account.id);
    const stay = [...new Set(done.left.map(nameOf))].join(", ");
    toast(`${done.closed} pozisyon kapandı: ${usd(done.pnl)}${stay ? ` · açık kalan: ${stay} (piyasası kapalı)` : ""}`);
  } finally { await refresh(); }
});

// closeWhole closes a position and gives it back as it ended, or null if it was
// let be. asked is for a press that already said what it does (demoLabel).
export async function closeWhole(id, asked = false) {
  const p = state.view?.positions.find((x) => x.id === id);
  if (p && !asked && !(await sure(p, p.lots))) return null;
  return desk().close(id);
}

// closeHalf closes half of a position, rounded down to the symbol's lot step.
export async function closeHalf(id, asked = false) {
  const p = state.view?.positions.find((x) => x.id === id);
  if (!p) return;
  const s = await specOf(p.symbol).catch(() => null);
  const step = s?.spec?.lotStep > 0 ? s.spec.lotStep : 0.01;
  const half = +(Math.floor(p.lots / 2 / step + 1e-9) * step).toFixed(8);
  if (!(half > 0)) throw new Error(`${lotsText(p.lots)} lot yarıya bölünemez (lot adımı ${lotsText(step)})`);
  if (!asked && !(await sure(p, half))) return;
  await desk().close(p.id, half);
  toast(`${lotsText(half)} lot kapatıldı, ${lotsText(p.lots - half)} lot açık`);
}

// inProfit says whether a position could close above its entry now: the only
// time a stop can go to the entry.
export function inProfit(p) {
  const px = closePrice(p);
  return !!px && (p.side === "short" ? px < evenPrice(p) : px > evenPrice(p));
}

export { evenPrice, canEven };

// setFollow turns what moves a position's stop by itself on or off: "trail" has it
// follow the price at the distance it stands from it, "even" takes it to breakeven once
// the trade is ahead by what its first stop risked. trails and evens say how, "" while off.
export async function setFollow(id, what) {
  const p = state.view?.positions.find((x) => x.id === id);
  if (p) await desk().follow(id, { trail: !!p.trail !== (what === "trail"), even: !!p.evenAt !== (what === "even") });
}
export const trails = (p) => (p.trail ? `${fmtFor(p.symbol, p.trail)} geriden` : "");
export const evens = (p) => (p.evenAt ? `${fmtFor(p.symbol, p.evenAt)} olunca` : "");

// breakeven moves a position's stop to where it would lose nothing.
export async function breakeven(id) {
  const p = state.view?.positions.find((x) => x.id === id);
  if (!p) return;
  if (!inProfit(p)) throw new Error(p.fee ? "Başabaş için fiyat, komisyonu da çıkaracak kadar lehine geçmiş olmalı" : "Başabaş için fiyat girişin lehine geçmiş olmalı");
  await desk().modify(p.id, { stop: evenPrice(p) });
}

// reset starts the free demo over: from its own button, or as a new one.
async function reset() {
  const a = state.view?.account, here = a && !a.rules && a.state === "open";
  if (here && state.view.positions.length) throw new Error("Önce açık pozisyonları kapat.");
  const ans = await ask({
    title: here ? "Demo hesap sıfırlansın mı?" : "Serbest demo başlasın mı?",
    text: "Firma kuralı ve limiti yoktur. Bu bakiyeyle baştan başlar; önceki serbest demonun bekleyen emirleri iptal edilir, işlemleri Journal'da kalır.",
    field: { label: "Başlangıç bakiyesi ($)", type: "number", value: String((here && a.start) || 100000) },
    ok: here ? "Sıfırla" : "Başlat", danger: !!here,
  });
  if (ans === null) return;
  const balance = Number(String(ans).replace(/[^\d.]/g, ""));
  await post("/api/demo/reset", { balance });
  await refresh();
  toast(here ? "Demo hesap sıfırlandı" : "Serbest demo başladı");
}

/* ── on the chart ───────────────────────────────────────────────────── */

// paintDemo draws this symbol's positions and pending orders: the entry, the
// stop and the target as lines with TradingView's labels, and what each is
// worth. It records where the labels and lines are for the pointer.
export function paintDemo(ctx, env) {
  state.hits = [];
  state.lines = [];
  const c = state.ctx, v = state.view;
  if (!c || !v || !state.on) return;
  const sym = c.symbol();
  const series = c.series();
  const axis = c.axisWidth?.() || 0;
  const right = env.w - axis;
  const y = (p) => series.priceToCoordinate(p);
  ctx.save();
  ctx.font = `11px ${c.font || "sans-serif"}`;
  ctx.textBaseline = "middle";
  const drag = state.drag;
  // Each colour with the ink that reads on it; a part drawn as an outline
  // sits on the chart's own ground.
  const ground = css("--chart-bg"), quiet = css("--text-muted");
  const tone = (name) => ({ line: css(`--${name}`), ink: css(`--on-${name}`) });
  const entry = tone("accent"), loss = tone("down"), gain = tone("up");
  const tag = (yy, price, hue) => env.tags.push(priceTag(yy, fmt(price), { fill: hue.line, ink: hue.ink }, c.font || "sans-serif"));
  // The labels wait for every line; two that would lie over one another are
  // written apart (labels.js), a dragged one on its line. A phone's say what
  // they are and nothing more: the buttons are on the sheet a tap opens
  // (demoLabel), each by its name, and the candles are not under them.
  const rows = [], plain = isPhone();
  const label = (yy, of, parts, held) => { if (yy > -LABEL_H / 2 && yy < env.plot.h + LABEL_H / 2) rows.push({ y: yy, up: LABEL_H / 2, down: LABEL_H / 2 + 1, weight: held ? HOLDS : 1, parts: parts.map((part) => ({ ...part, of })) }); };

  for (const p of v.positions) {
    if (p.symbol !== sym) continue;
    const px = closePrice(p), of = { open: openPosition, id: p.id };
    const live = px ? pnl(p, px) : p.float || 0;
    let stop = p.stop, target = p.target;
    if (drag?.id === p.id && drag.what === "position") {
      if (drag.kind === "stop") stop = drag.price;
      if (drag.kind === "target") target = drag.price;
    }
    const ye = y(p.entry);
    if (ye !== null) {
      line(ctx, ye, right, entry.line, []);
      const parts = [
        { text: `${sideName(p.side)} ${lotsText(p.lots)}`, fill: entry.line, color: entry.ink, tip: "Demo pozisyon: yön ve lot. Düz çizgi giriş fiyatı." },
        { text: usd(live), fill: (live >= 0 ? gain : loss).line, color: (live >= 0 ? gain : loss).ink, tip: "Şu an kapatılsa kâr/zarar" },
      ];
      if (!(stop > 0)) parts.push({ text: "SL", fill: ground, color: loss.line, border: loss.line, act: "drag", kind: "stop", id: p.id, tip: "Stop loss koymak için aşağı ya da yukarı sürükle" });
      if (!(target > 0)) parts.push({ text: "TP", fill: ground, color: gain.line, border: gain.line, act: "drag", kind: "target", id: p.id, tip: "Take profit koymak için sürükle" });
      if (!plain && stop !== evenPrice(p) && inProfit(p)) parts.push({ text: "BE", fill: ground, color: entry.line, border: entry.line, act: "be", id: p.id, tip: "Stop'u başabaşa çek" });
      if (!plain) parts.push({ text: "½", fill: ground, color: quiet, border: quiet, act: "half", id: p.id, tip: "Yarısını piyasa fiyatından kapat" },
        { text: "✕", fill: ground, color: quiet, border: quiet, act: "close", id: p.id, tip: "Pozisyonu piyasa fiyatından kapat" });
      label(ye, of, parts);
      // Outlined: the last price, often beside it, is the solid one.
      env.tags.push(priceTag(ye, fmt(p.entry), { fill: ground, ink: entry.line, edge: entry.line }, c.font || "sans-serif"));
    }
    for (const [kind, lv, hue] of [["stop", stop, loss], ["target", target, gain]]) {
      if (!(lv > 0)) continue;
      const yl = y(lv);
      if (yl === null) continue;
      line(ctx, yl, right, hue.line, [4, 3]);
      const at = pnl(p, lv);
      label(yl, of, [
        { text: kind === "stop" ? "SL" : "TP", fill: hue.line, color: hue.ink, act: "drag", kind, id: p.id, tip: kind === "stop" && p.trail ? `Stop loss fiyatı ${trails(p)} takip ediyor; sürüklersen yeni uzaklığıyla devam eder` : `${kind === "stop" ? "Stop loss" : "Take profit"}: taşımak için sürükle` },
        { text: usd(at), fill: ground, color: hue.line, border: hue.line, act: "drag", kind, id: p.id, tip: "Bu seviyede kapanırsa kâr/zarar" },
        ...(plain ? [] : [{ text: "✕", fill: ground, color: quiet, border: quiet, act: "clear", kind, id: p.id, tip: `${kind === "stop" ? "Stop loss" : "Take profit"}'u kaldır` }]),
      ], drag?.id === p.id && drag.what === "position" && drag.kind === kind);
      tag(yl, lv, hue);
      state.lines.push({ y: yl, what: "position", kind, id: p.id, base: lv });
    }
  }

  for (const o of v.orders) {
    if (o.symbol !== sym) continue;
    const price = drag?.what === "order" && drag.id === o.id ? drag.price : o.price;
    const yo = y(price);
    if (yo === null) continue;
    const hue = tone(o.side === "short" ? "sell" : "buy");
    line(ctx, yo, right, hue.line, [2, 3]);
    label(yo, { open: openOrder, id: o.id }, [
      { text: `${orderName(o)} ${lotsText(o.lots)}`, fill: hue.line, color: hue.ink, act: "drag", kind: "price", id: o.id, what: "order", tip: "Bekleyen demo emir: fiyatını değiştirmek için sürükle" },
      ...(plain ? [] : [{ text: "✕", fill: ground, color: quiet, border: quiet, act: "cancel", id: o.id, tip: "Emri iptal et" }]),
    ], drag?.what === "order" && drag.id === o.id);
    tag(yo, price, hue);
    state.lines.push({ y: yo, what: "order", kind: "price", id: o.id, base: o.price });
  }

  // A new stop or target being pulled out of the entry label.
  if (drag?.fresh) {
    const yd = y(drag.price);
    if (yd !== null) {
      const hue = drag.kind === "stop" ? loss : gain;
      line(ctx, yd, right, hue.line, [4, 3]);
      tag(yd, drag.price, hue);
    }
  }
  ctx.restore();
  env.after.push(() => {
    ctx.font = `11px ${c.font || "sans-serif"}`;
    ctx.textBaseline = "middle";
    // An alert's label at the chart's other side is in the way on a narrow one.
    const left = plain ? LABEL_X_PHONE : LABEL_X;
    const reach = left + Math.max(0, ...rows.map((r) => r.parts.reduce((w, p) => w + segmentWidth(ctx, p), 0)));
    const taken = env.labels.filter((l) => l.x0 < reach).map((l) => ({ y: l.y, up: LABEL_H / 2, down: LABEL_H / 2 + 1, weight: HOLDS }));
    const all = [...rows, ...taken];
    const ys = spread(all, ...between(all, ...env.leftClear, env.plot.h));
    rows.forEach((r, i) => segments(ctx, left, ys[i], r.parts));
  });
}

function line(ctx, yy, right, color, dash) {
  const yr = Math.round(yy) + 0.5;
  ctx.strokeStyle = color;
  ctx.lineWidth = 1;
  ctx.setLineDash(dash);
  ctx.beginPath();
  ctx.moveTo(0, yr);
  ctx.lineTo(right, yr);
  ctx.stroke();
  ctx.setLineDash([]);
}

// segments draws TradingView's segmented tag on a line, left to right, and
// records the parts that act on a click.
const LABEL_X = 70, LABEL_X_PHONE = 8, LABEL_H = 18, PAD = 6;
const segmentWidth = (ctx, part) => Math.ceil(ctx.measureText(part.text).width) + PAD * 2;

function segments(ctx, x, yy, parts) {
  const h = LABEL_H;
  let cx = x;
  for (const part of parts) {
    const w = segmentWidth(ctx, part);
    const top = Math.round(yy - h / 2);
    tagBox(ctx, cx, top, w, h, part, part === parts[0], part === parts.at(-1));
    drawPart(ctx, part.text, cx + PAD, top + h / 2, part.color);
    if (part.act || part.tip) state.hits.push({ x: cx, y: top, w, h, ...part });
    cx += w;
  }
}

/* ── the pointer ────────────────────────────────────────────────────── */

const NEAR = 4; // px either side of a line that grabs it

function local(ev) {
  const r = state.ctx.stage().getBoundingClientRect();
  return { x: ev.clientX - r.left, y: ev.clientY - r.top };
}

// partAt is the part of a label under a point; hitAt only one that acts. A
// finger may miss an 18 px label by a little (THUMB) and still mean it.
const THUMB = 9;
const within = (x, y, by = 0) => (h) => x >= h.x - by && x <= h.x + h.w + by && y >= h.y - by && y <= h.y + h.h + by;
const partAt = (x, y, by = 0) => state.hits.find(within(x, y)) || (by && state.hits.find(within(x, y, by))) || null;
const hitAt = (x, y) => state.hits.filter((h) => h.act).find(within(x, y)) || null;

// demoLabel is the label under a finger. On a phone a tap opens the sheet of
// what it stands for (open); on a wider touchscreen, what its buttons do, each
// by its name, to choose from (drawui.js): a ✕ 21 px wide lies under any thumb
// that means to move the chart, and it closes at market.
export function demoLabel(x, y) {
  const on = partAt(x, y, THUMB);
  if (!on) return null;
  if (isPhone()) return { open: () => on.of.open(on.of.id) };
  const parts = state.hits.filter((h) => h.y === on.y);
  return {
    name: parts[0].text,
    rows: parts.filter((h) => h.act && h.act !== "drag").map((h) => ({ label: h.tip, danger: h.text === "✕", run: () => act({ ...h, asked: true }) })),
  };
}

// demoHits is what was written where, for the browser tests.
export const demoHits = () => state.hits;

// demoTipAt names what the demo account painted at a point on the chart, for
// the hover tip: a label's part, or a line that can be dragged.
export function demoTipAt(x, y) {
  if (!state.on || !state.ctx) return "";
  const h = partAt(x, y);
  if (h?.tip) return h.tip;
  const ln = lineAt(x, y);
  if (!ln) return "";
  if (ln.what === "order") return "Bekleyen demo emir: sürükleyerek taşı";
  return ln.kind === "stop" ? "Stop loss: sürükleyerek taşı" : "Take profit: sürükleyerek taşı";
}

// lineAt is the line nearest the point within `near` px of it: a finger's
// band is wide enough to take in a stop that sits close to the entry.
function lineAt(x, y, near = NEAR) {
  const right = state.ctx.stage().clientWidth - (state.ctx.axisWidth?.() || 0);
  if (x > right) return null;
  let best = null;
  for (const l of state.lines) {
    const d = Math.abs(l.y - y);
    if (d <= near && (!best || d < Math.abs(best.y - y))) best = l;
  }
  return best;
}

// demoReach is how far a point is from what a finger there would take: 0 on a
// label, else the pixels to the nearest line within `near`.
export function demoReach(x, y, near) {
  if (!state.on || !state.ctx) return Infinity;
  if (partAt(x, y, THUMB)) return 0;
  const l = lineAt(x, y, near);
  return l ? Math.abs(l.y - y) : Infinity;
}

// bindPointer listens on the grid that holds the chart, in the capture phase,
// so a press on a demo label or line is seen before the drawing layer and the
// chart's own panning take it.
function bindPointer() {
  const grid = $("#chart-grid");
  const stage = () => state.ctx.stage();
  grid.addEventListener("pointerdown", (ev) => {
    if (!state.on || ev.button !== 0 || !onPlot(ev) || !stage().contains(ev.target)) return;
    const { x, y } = local(ev);
    const finger = ev.pointerType === "touch";
    // A finger landing on a label says nothing yet: it may be about to move
    // the chart. Lifted where it landed, it opens what the label does, by name
    // (demoLabel).
    const on = finger ? partAt(x, y) : null;
    if (on && on.act !== "drag") return;
    const hit = hitAt(x, y);
    const ln = hit ? null : lineAt(x, y, finger ? FINGER : NEAR);
    if (!hit && !ln) return;
    ev.preventDefault();
    ev.stopPropagation();
    claimTouch(ev);
    if (hit && hit.act !== "drag") {
      act(hit);
      return;
    }
    const what = hit?.what || ln?.what || "position";
    const kind = hit?.kind || ln?.kind;
    const id = hit?.id ?? ln?.id;
    const base = ln?.base ?? baseOf(what, kind, id);
    state.drag = { what, kind, id, price: base, fresh: !(base > 0), y0: y, moved: false };
    if (state.drag.fresh) {
      const p = state.view.positions.find((q) => q.id === id);
      state.drag.price = p?.entry || 0;
    }
    // The line moves from where it was taken, not onto the pointer: a label may
    // stand beside its line, a fingertip hides it, and a press that wavers does
    // not move a stop.
    const at = state.ctx.series().priceToCoordinate(state.drag.price);
    state.drag.off = at === null ? 0 : y - at;
    state.drag.slop = finger ? 4 : 2;
    stage().style.cursor = "ns-resize";
    window.addEventListener("pointermove", move, true);
    window.addEventListener("pointerup", up, true);
    window.addEventListener("pointercancel", cancel, true);
  }, true);
  grid.addEventListener("pointermove", (ev) => {
    if (!state.on || state.drag || ev.buttons) return;
    const { x, y } = local(ev);
    const hit = hitAt(x, y);
    const over = hit ? (hit.act === "drag" ? "ns-resize" : "pointer") : lineAt(x, y) ? "ns-resize" : "";
    if (over) {
      stage().style.cursor = over;
      state.hover = true;
    } else if (state.hover) {
      stage().style.cursor = "";
      state.hover = false;
    }
  }, true);
  bindDock();
}

function baseOf(what, kind, id) {
  if (what === "order") return state.view.orders.find((o) => o.id === id)?.price || 0;
  const p = state.view.positions.find((q) => q.id === id);
  return p ? p[kind] || 0 : 0;
}

function move(ev) {
  const d = state.drag;
  if (!d) return;
  ev.preventDefault();
  ev.stopPropagation();
  const { y } = local(ev);
  if (Math.abs(y - d.y0) > d.slop) d.moved = true;
  if (!d.moved) return;
  const price = state.ctx.series().coordinateToPrice(y - d.off);
  if (price !== null && isFinite(price) && price > 0) d.price = state.ctx.round(price);
  state.ctx.redraw();
}

function unlisten() {
  window.removeEventListener("pointermove", move, true);
  window.removeEventListener("pointerup", up, true);
  window.removeEventListener("pointercancel", cancel, true);
}

// cancel: the system took the finger (iOS's own gestures do). The line goes
// back where it was; without this the drag stayed armed, and the next
// press's release anywhere sent the stop to wherever the finger last was.
function cancel() {
  unlisten();
  state.drag = null;
  state.ctx.stage().style.cursor = "";
  state.ctx.redraw();
}

const up = guard(async (ev) => {
  unlisten();
  const d = state.drag;
  state.ctx.stage().style.cursor = "";
  ev.preventDefault();
  ev.stopPropagation();
  if (!d || !d.moved) {
    state.drag = null;
    state.ctx.redraw();
    return;
  }
  try {
    if (d.what === "order") {
      const o = state.view.orders.find((x) => x.id === d.id);
      if (o) await desk().move(o.id, { price: d.price, stop: o.stop, target: o.target });
    } else {
      const p = state.view.positions.find((x) => x.id === d.id);
      if (p) await desk().modify(p.id, { [d.kind]: d.price });
    }
  } finally {
    state.drag = null;
    await refresh();
  }
});

const act = guard(async (hit) => {
  try {
    if (hit.act === "close") {
      await closeWhole(hit.id, hit.asked);
    } else if (hit.act === "half") {
      await closeHalf(hit.id, hit.asked);
    } else if (hit.act === "be") {
      await breakeven(hit.id);
    } else if (hit.act === "cancel") {
      await desk().cancel(hit.id);
    } else if (hit.act === "clear") {
      const p = state.view.positions.find((x) => x.id === hit.id);
      if (p) await desk().modify(p.id, { [hit.kind]: 0 });
    }
  } finally {
    await refresh(); // as in the dock: a 409 means the list on screen is old
  }
});

// tradeBox opens the ticket with what a long or short position drawing says: its
// entry, stop and target. An entry at the price of now is dealt at once; anywhere
// else the order waits for it, on the side the menu's would.
export async function tradeBox(side, [entry, stop, target], anchor) {
  const ba = bidAsk(state.ctx?.symbol()), now = ba && (side === "short" ? ba.bid : ba.ask);
  const at = { price: entry, stop, target };
  if (now) at.type = Math.abs(entry / now - 1) < 0.0002 ? "market" : (entry < now) === (side === "long") ? "limit" : "stop";
  if (at.type === "market") delete at.price;
  if (!state.on) { setOn(true); await refresh(); }
  openTicket(side, anchor, at);
}

// demoMenuItems offers TradingView's right-click orders at a price on the
// chart: a limit on the side that waits for price to come back, a stop on
// the side that waits for it to break through.
export function demoMenuItems(price, anchor) {
  const sym = state.ctx?.symbol();
  const ba = sym ? bidAsk(sym) : null;
  if (!state.on || !ba || !(price > 0) || locked(state.view)) return [];
  const below = price < (ba.bid + ba.ask) / 2;
  return [
    { label: `Al ${below ? "limit" : "stop"} ${fmt(price)}`, run: () => openTicket("long", anchor, { type: below ? "limit" : "stop", price }) },
    { label: `Sat ${below ? "stop" : "limit"} ${fmt(price)}`, run: () => openTicket("short", anchor, { type: below ? "stop" : "limit", price }) },
  ];
}
