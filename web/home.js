// The dashboard (Pano): what a trader checks before opening the chart, on
// one quiet page — the next release, the demo account, the prop account's
// room to its floors, the watchlist, the last alerts and the latest news.
// Each card leads to where the thing lives.

import { $, el, api, guard, onLive, quotes, money, ticker, ago, extLink, NUM_LOCALE, markChange, whoAmI } from "./core.js";
import { nextReleases } from "./calendar.js";
import { rows, account, equityDays, latestAccount } from "./bookmath.js";
import { balanceLine } from "./bookcharts.js";
import { price } from "./chart.js";
import { setPane } from "./sidebar.js";

const state = { go: null, timer: 0, watch: [], wired: false };

const pct = (v) => (!Number.isFinite(v) ? "—" : Math.abs(v) < 0.005 ? "0.00%" : `${v > 0 ? "+" : "−"}${Math.abs(v).toFixed(2)}%`);
const usd = (v) => (Number.isFinite(v) ? `${v >= 0 ? "+" : "−"}${money(Math.abs(v))} $` : "—");
const cls = (v) => (v > 0 ? "pos" : v < 0 ? "neg" : "");

// initHome is told how to reach the other pages: go(view), and openSymbol.
export function initHome({ go, openSymbol }) {
  state.go = go;
  state.openSymbol = openSymbol;
}

export const loadHome = guard(async () => {
  const root = $("#home-root");
  // The first visit shows the page's shape until its data arrives; later
  // visits keep the last page up and replace it in place.
  if (!root.children.length) {
    root.replaceChildren(el("div", { class: "skel home-wide", style: "height:220px" }),
      ...Array.from({ length: 6 }, () => el("div", { class: "skel", style: "height:150px" })));
  }
  if (!state.wired) {
    state.wired = true;
    onLive("quote", () => { if (!$("#view-home").hidden) paintWatch(); });
    onLive("demo", () => { if (!$("#view-home").hidden) loadHome(); });
    onLive("alert", () => { if (!$("#view-home").hidden) loadHome(); });
    onLive("resync", () => { if (!$("#view-home").hidden) loadHome(); });
  }
  // The questions go at once, as they always did: the chart opening behind
  // Pano asks the same ones and shares their answers only while they are
  // on their way.
  // An answer that did not come stays undefined: it is not "no account", and
  // a card must not offer to open one the person already has.
  const ask = (path) => api(path).catch(() => undefined);
  const fresh = Promise.all([
    ask("/api/watchlist"), ask("/api/demo"), ask("/api/prop/account"), ask("/api/alerts"),
    ask("/api/news?limit=6"), ask("/api/journal"), ask("/api/book/settings"),
  ]);
  // Meanwhile the last figures this account saw on this device: a phone
  // stood on the skeleton for one to three seconds while the seven answers
  // came.
  const key = await cacheKey();
  const kept = state.last || (key && readCache(key)) || {};
  if (root.querySelector(":scope > .skel") && Object.keys(kept).length) paint(root, kept);
  const [watch, demo, prop, alerts, news, trades, settings] = await fresh;
  const data = { watch, demo, prop, alerts, news, trades, settings };
  // What did not come keeps the figures last seen.
  for (const k of Object.keys(data)) if (data[k] === undefined) data[k] = kept[k];
  state.last = data;
  paint(root, data);
  if (key) writeCache(key, data);
  // The countdown moves on its own; nothing else on the page needs a timer.
  clearInterval(state.timer);
  state.timer = setInterval(() => {
    if ($("#view-home").hidden) { clearInterval(state.timer); return; }
    $("#home-releases")?.replaceWith(releasesBody());
  }, 1000);
});

function paint(root, { watch, demo, prop, alerts, news, trades, settings }) {
  state.watchMissing = watch === undefined;
  state.watch = (watch?.items || watch || []).map((w) => w.symbol || w).filter(Boolean);
  root.replaceChildren(
    hero(trades, settings, demo),
    card("Prop hesabı", "Ayrıntı", () => $("#guard-pill")?.click(), propBody(prop)),
    card("Demo hesap", "Grafiğe git", () => state.go("chart"), demoBody(demo)),
    card("Sıradaki haber", "Takvim", () => $("#cal-pill")?.click(), releasesBody()),
    card("İzleme listesi", "Grafik", () => state.go("chart"), el("div", { id: "home-watch" })),
    card("Son çalan alarmlar", "Alarmlar", () => { state.go("chart"); setTimeout(() => $("#btn-alerts")?.click(), 50); }, alertsBody(alerts)),
    card("Son haberler", "Tüm haberler", () => state.go("news"), newsBody(news)),
  );
  paintWatch();
}

// The kept figures are this account's alone: another sign-in on the same
// browser must never open on them, so the key carries the account and a
// sign-out clears every one (account.js).
const HOME_CACHE = "home.cache:";
const CACHE_DAYS = 7;

async function cacheKey() {
  const me = await whoAmI().catch(() => null);
  return me?.email ? HOME_CACHE + me.email : null;
}

function readCache(key) {
  try {
    const kept = JSON.parse(localStorage.getItem(key) || "null");
    return kept && Date.now() - kept.at < CACHE_DAYS * 86400e3 ? kept.data : null;
  } catch { return null; }
}

function writeCache(key, data) {
  try { localStorage.setItem(key, JSON.stringify({ at: Date.now(), data })); } catch { /* full: the page still works */ }
}

// hero opens the page on the one figure looked at first: what the account
// last traded is worth, how far it has come from its start, and the line that
// took it there. The panels with the limits are İstatistik's.
function hero(trades, s, demo) {
  const fmt = (v, d = 2) => v.toLocaleString(NUM_LOCALE, { minimumFractionDigits: d, maximumFractionDigits: d });
  if (!s || trades === undefined) return el("span", { hidden: "" });
  // One account, the one last traded, from its own start: balances of
  // different accounts do not add up.
  const acct = latestAccount(trades) || (demo?.account ? "Demo" : null);
  const live = acct === "Demo" && demo?.account ? demo : null;
  const start = live?.account.start || s.startBalance;
  const rs = rows((trades || []).filter((t) => t.book !== "backtest" && (!acct || t.account === acct)), s, start);
  const a = account(rs, s, start);
  const days = equityDays(rs);
  const worth = live ? live.equity : a.balance, made = worth - start;
  const today = new Date().toLocaleDateString("sv-SE", { timeZone: "Europe/Istanbul" });
  const day = days.find((d) => d.date === today)?.pnl ?? 0;
  const left = Math.max(0, a.target - made);
  const dayShort = new Intl.DateTimeFormat("tr-TR", { day: "numeric", month: "short", timeZone: "UTC" });
  const dayLong = new Intl.DateTimeFormat("tr-TR", { weekday: "short", day: "numeric", month: "long", year: "numeric", timeZone: "UTC" });
  const stat = (label, value, c = "", tip = "") => el("div", { class: "home-fig" }, [el("span", { text: label }), el("b", { class: c, text: value, title: tip || null })]);
  const box = el("section", { class: "home-hero home-wide" }, [
    el("div", { class: "hh-worth" }, [
      el("span", { class: "hh-name", text: acct ? `${acct} hesabı` : "Hesabın" }),
      el("b", { class: "hh-value", "data-money": "", text: `${fmt(worth)} $` }),
      el("span", { class: `hh-made dir ${cls(made)}`, "data-money": "", text: `${usd(made)} (${pct(made / start * 100)})` }),
      el("div", { class: "hh-stats" }, [
        stat("Bugün", usd(day), cls(day), "Bugün kapanan işlemlerin K/Z toplamı"),
        live ? stat("Açık K/Z", usd(live.float), cls(live.float), "Açık pozisyonların canlı fiyatla K/Z'si; yukarıdaki tutara dahildir") : null,
        a.target > 0 ? stat("Hedefe kalan", left > 0 ? `${fmt(left, 0)} $` : "tamam", left > 0 ? "" : "pos", `Kâr hedefi ${fmt(a.target, 0)} $ (Journal › Ayarlar)`) : null,
      ]),
    ]),
  ]);
  const priced = days.filter((d) => d.pnl !== null).length;
  box.append(priced < 2
    ? el("div", { class: "hh-empty" }, [
      el("p", { class: "home-empty", text: "Bakiye çizgisi, K/Z'si girilmiş ikinci işlem gününden sonra burada görünür." }),
      cta("Journal'a işlem ekle", () => state.go("book")),
    ])
    : balanceLine(days, {
      start, money: (v) => `${fmt(v)} $`,
      signed: (v) => `${v > 0 ? "+" : v < 0 ? "−" : ""}${fmt(Math.abs(v))} $`,
      day: (d, long) => (long ? dayLong : dayShort).format(new Date(`${d}T00:00:00Z`)),
    }));
  return box;
}

// openDemo goes to the chart with the demo account's buttons on.
function openDemo() {
  state.go("chart");
  setTimeout(() => { if (document.getElementById("demo-quick")?.hidden) document.getElementById("btn-demo")?.click(); }, 80);
}

// cta is the one button an empty card offers: the step that fills it.
const cta = (text, run) => el("button", { type: "button", class: "primary small home-cta", text, onclick: run });

function card(title, action, run, body) {
  return el("section", { class: "home-card" }, [
    el("header", {}, [el("h3", { text: title }), el("button", { type: "button", class: "ghost small", text: `${action} ›`, onclick: run })]),
    body,
  ]);
}

function releasesBody() {
  const list = nextReleases(4);
  const box = el("div", { id: "home-releases", class: "home-list" });
  if (!list.length) {
    box.append(el("p", { class: "home-empty", text: "Yaklaşan önemli haber yok." }));
    return box;
  }
  for (const g of list) {
    const e = g.events[0];
    box.append(el("div", { class: "home-row" }, [
      el("i", { class: `home-dot ${g.high ? "high" : "medium"}`, title: g.high ? "Yüksek etkili" : "Orta etkili" }),
      el("span", { class: "home-main", text: `${e.currency} ${e.title}${g.events.length > 1 ? ` · +${g.events.length - 1} haber` : ""}` }),
      el("b", { class: "home-num", text: g.left }),
    ]));
  }
  return box;
}

// missing is a card whose answer did not come and was never seen before.
const missing = () => el("div", {}, [
  el("p", { class: "home-empty", text: "Şu an yüklenemedi." }),
  el("button", { type: "button", class: "ghost small home-cta", text: "Yeniden dene", onclick: () => loadHome() }),
]);

function demoBody(v) {
  if (v === undefined) return missing();
  if (!v?.account) return el("div", {}, [
    el("p", { class: "home-empty", text: "Sanal parayla canlı fiyattan işlem dene; gerçek para gerekmez." }),
    cta("Demo hesabı aç", openDemo),
  ]);
  const a = v.account;
  return el("div", {}, [
    el("div", { class: "home-figs" }, [
      markFig(fig("Bakiye", `${money(a.balance)} $`, "", "Bakiye = başlangıç + kapanan işlemlerin K/Z'si"), "home.demo.balance", a.balance),
      fig("Equity", `${money(v.equity)} $`, "", `Equity = bakiye + açık K/Z\n= ${money(a.balance)} ${usd(v.float)}`),
      v.positions?.length > 3 ? fig("Açık K/Z", usd(v.float), cls(v.float), "Açık pozisyonların canlı fiyatla K/Z'si; long bid'le, short ask'le") : null,
    ]),
    ...(v.positions || []).slice(0, 3).map((p) => el("div", { class: "home-row" }, [
      el("span", { class: `home-side ${p.side === "short" ? "neg" : "pos"}`, text: p.side === "short" ? "Short" : "Long" }),
      el("button", { type: "button", class: "home-link", text: ticker(p.symbol), onclick: () => state.openSymbol(p.symbol) }),
      el("b", { class: `home-num ${cls(p.float)}`, text: usd(p.float) }),
    ])),
    v.positions?.length ? null : el("div", { class: "home-line" }, [
      el("p", { class: "home-empty", text: "Açık pozisyon yok." }),
      cta("Grafikte işlem aç", openDemo),
    ]),
  ]);
}

function propBody(v) {
  if (v === undefined) return missing();
  const st = v?.standing;
  if (!st) return el("div", {}, [
    el("p", { class: "home-empty", text: v?.error || "Prop hesabının günlük ve toplam zarar limitine ne kadar kaldığını burada ve üst çubukta izle." }),
    cta("Prop hesabı ekle", () => $("#guard-pill")?.click()),
  ]);
  const room = (floor) => (floor == null ? null : st.balance - floor);
  // How much of a limit is left, as a bar that empties: the figure says how
  // many dollars, the bar whether that is a lot.
  const meter = (label, left, limit, tip) => {
    if (left == null) return null;
    const share = Math.max(0, Math.min(1, left / limit || 0)), low = share < 0.25;
    return el("div", { class: `hm ${low ? "low" : ""}` }, [
      el("div", { class: "home-fig" }, [el("span", { text: label }), el("b", { class: low ? "bad" : "", text: `${money(left)} $`, title: tip })]),
      el("div", { class: "hm-bar" }, [el("i", { style: `width:${(share * 100).toFixed(1)}%` })]),
    ]);
  };
  return el("div", { class: "hm-list" }, [
    meter("Bugün kaybedebileceğin", room(st.dailyFloor), st.dailyLimit,
      `Günlük limite = bakiye − günlük taban = ${money(st.balance)} − ${money(st.dailyFloor)}` +
      `\nGünlük taban = gün başı bakiye ${money(st.dayStart)} − günlük limit ${money(st.dailyLimit)}` +
      `\nBugün kapanan: ${usd(st.today)}. Açık pozisyonlar sayılmaz; canlı hali üst çubuktaki Prop panelinde`),
    meter("Toplam kaybedebileceğin", room(st.maxFloor), st.maxLimit,
      `Toplam limite = bakiye − toplam taban = ${money(st.balance)} − ${money(st.maxFloor)}`),
    st.dailyFloor == null && st.maxFloor == null ? fig("Bakiye", `${money(st.balance)} $`) : null,
  ]);
}

function alertsBody(res) {
  if (res === undefined) return missing();
  const all = res?.alerts || [];
  const fired = all.filter((a) => a.triggered).sort((a, b) => Date.parse(b.triggered) - Date.parse(a.triggered)).slice(0, 5);
  const active = all.filter((a) => a.active).length;
  const box = el("div", { class: "home-list" }, [el("p", { class: "home-sub", text: `${active} alarm kurulu` })]);
  if (!fired.length) box.append(el("p", { class: "home-empty", text: "Henüz tetiklenen alarm yok." }));
  for (const a of fired) {
    const what = a.kind === "price" ? `${a.cond === "up" ? "↑" : a.cond === "down" ? "↓" : "↕"} ${price(Number(a.price), a.symbol)}` : a.kind;
    box.append(el("div", { class: "home-row" }, [
      el("button", { type: "button", class: "home-link", text: ticker(a.symbol), onclick: () => state.openSymbol(a.symbol) }),
      el("span", { class: "home-main", text: a.note || what }),
      el("span", { class: "home-num muted", text: ago(a.triggered) }),
    ]));
  }
  return box;
}

function newsBody(items) {
  if (items === undefined) return missing();
  const box = el("div", { class: "home-list" });
  if (!items?.length) box.append(el("p", { class: "home-empty", text: "Haber yok." }));
  for (const n of items || []) {
    box.append(el("div", { class: "home-row home-news" }, [
      extLink(n.url, n.title),
      el("span", { class: "home-num muted", text: `${n.source} · ${ago(n.published)}` }),
    ]));
  }
  return box;
}

// fig is a labelled figure; tip, when given, is how it is worked out.
// markFig tints a figure's value when it changed since the last visit.
function markFig(node, key, value) {
  markChange(node.querySelector("b"), key, value);
  return node;
}

function fig(label, value, c = "", tip = "") {
  return el("div", { class: "home-fig" }, [el("span", { text: label }), el("b", { class: c, text: value, title: tip || null })]);
}

// paintWatch writes the watchlist from the live quotes, as they arrive.
let painting = 0;
function paintWatch() {
  if (painting) return;
  painting = requestAnimationFrame(() => {
    painting = 0;
    const box = $("#home-watch");
    if (!box) return;
    if (state.watchMissing) { box.replaceChildren(missing()); return; }
    if (!state.watch.length) {
      box.replaceChildren(el("p", { class: "home-empty", text: "İzleme listen boş." }), cta("Sembol ekle", () => {
        state.go("chart");
        setPane("watch");
        setTimeout(() => { if ($("#watch-add-form")?.hidden) $("#watch-add-btn")?.click(); $("#watch-add-input")?.focus(); }, 80);
      }));
      return;
    }
    box.replaceChildren(...state.watch.slice(0, 10).map((sym) => {
      const q = quotes.get(sym);
      return el("div", { class: "home-row" }, [
        el("button", { type: "button", class: "home-link", text: ticker(sym), onclick: () => state.openSymbol(sym) }),
        el("span", { class: "home-main" }),
        el("b", { class: "home-num", text: q?.price ? price(q.price, sym) : "—" }),
        el("span", { class: `home-num dir ${cls(q?.changePct)}`, text: pct(q?.changePct) }),
      ]);
    }));
  });
}
