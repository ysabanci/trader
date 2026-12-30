// The dashboard (Pano): what a trader checks before opening the chart, on
// one quiet page — what the account is worth, the prop account's room to its
// floors, the next release, the watchlist, the demo account, the last alerts
// and the latest news. Each section leads to where the thing lives.

import { $, el, amend, paced, api, guard, onLive, quotes, money, signed, ticker, ago, hhmm, extLink, NUM_LOCALE, markChange, whoAmI, goTo, pageLang, standRow, facts } from "./core.js";
import { nextReleases } from "./calendar.js";
import { rows, account, equityDays, latestAccount } from "./bookmath.js";
import { balanceLine } from "./bookcharts.js";
import { price } from "./chart.js";
import { setPane, isPhone } from "./sidebar.js";
import { demoName, locked, tallyText } from "./demotrials.js";
import { openDemo, showDemo, tradeOnChart, atQuotes } from "./demo.js";
import { openPosition } from "./positions.js";
import { openAlertTab } from "./alerts.js";
import { fromDemo, inUse, measure, holds } from "./propguard.js";

const state = { go: null, timer: 0, watch: [], wired: false };

const pct = (v) => (Number.isFinite(v) ? signed(v, (a) => `${a.toFixed(2)}%`) : "—");
const usd = (v) => (Number.isFinite(v) ? `${signed(v, money)} $` : "—");
const cls = (v) => (v > 0 ? "pos" : v < 0 ? "neg" : "");

// The figures that go with the price of an open trade. moves draws one from the
// demo d and keeps how to write it again; move does so for all of them.
let moving = [];

function moves(d, build) {
  let node = build(d);
  moving.push((now) => {
    const next = build(now);
    if (!amend(node, next)) { node.replaceWith(next); node = next; } // it has another shape now
  });
  return node;
}

const move = paced(() => {
  const now = atQuotes(state.last?.demo);
  for (const again of moving) again(now);
});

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
    root.replaceChildren(el("div", { class: "skel", style: "height:320px" }), el("div", { class: "skel", style: "height:240px" }));
  }
  if (!state.wired) {
    state.wired = true;
    onLive("quote", (q) => {
      if ($("#view-home").hidden) return;
      paintWatch();
      if (holds(state.last?.demo, q.symbol) || holds(state.last?.prop, q.symbol)) move();
    });
    onLive("demo", () => { if (!$("#view-home").hidden) loadHome(); });
    onLive("alert", () => { if (!$("#view-home").hidden) loadHome(); });
    onLive("resync", () => { if (!$("#view-home").hidden) loadHome(); });
    onLive("prop", () => { if (!$("#view-home").hidden) loadHome(); });
    document.addEventListener("prop-changed", () => { if (!$("#view-home").hidden) loadHome(); });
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
  moving = [];
  demo = atQuotes(demo);
  root.replaceChildren(
    hero(trades, settings, demo),
    // Three columns, each its own stack: a long watchlist leaves no hole
    // beside it.
    el("div", { class: "home-cols" }, [
      [card("Prop hesabı", "Ayrıntı", () => $("#guard-pill")?.click(), propBody(prop === undefined ? undefined : inUse(prop, fromDemo(demo)))),
        isPhone() ? card("Demo hesap", "Pozisyonlar", openDemo, demoBody(demo)) : card("Demo hesap", "Grafiğe git", () => state.go("chart"), demoBody(demo))],
      [card("Sıradaki haber", "Takvim", () => $("#cal-pill")?.click(), releasesBody()),
        // A phone's list opens over this page, and closing it leaves it here.
        card("Son çalan alarmlar", "Alarmlar", () => { if (isPhone()) openAlertTab("list", true); else { state.go("chart"); setTimeout(() => $("#btn-alerts")?.click(), 50); } }, alertsBody(alerts))],
      [card("İzleme listesi", "Grafik", () => state.go("chart"), el("div", { id: "home-watch" }))],
    ].map((cards) => el("div", { class: "home-col" }, cards))),
    card("Son haberler", "Tüm haberler", () => state.go("news"), newsBody(news)),
  );
  paintWatch();
}

// The kept figures are this account's alone: another sign-in on the same
// browser must never open on them, so the key carries the account and a
// sign-out clears every one (account.js).
const HOME_CACHE = "home.cache:";
const CACHE_DAYS = 7;
const CACHE_SHAPE = 3; // raised when the answers kept change shape: a new page cannot draw an old one's
const SHAPE = `${CACHE_SHAPE}${pageLang}`; // nor one language's page the other's words

async function cacheKey() {
  const me = await whoAmI().catch(() => null);
  return me?.email ? HOME_CACHE + me.email : null;
}

function readCache(key) {
  try {
    const kept = JSON.parse(localStorage.getItem(key) || "null");
    return kept?.shape === SHAPE && Date.now() - kept.at < CACHE_DAYS * 86400e3 ? kept.data : null;
  } catch { return null; }
}

function writeCache(key, data) {
  try { localStorage.setItem(key, JSON.stringify({ at: Date.now(), shape: SHAPE, data })); } catch { /* full: the page still works */ }
}

// How far back the balance line looks, in days; "day" is today by the hour.
const RANGES = [["day", "Gün"], ["7", "Hafta"], ["30", "Ay"], ["90", "3 Ay"], ["", "Tümü"]];
const rangeKept = () => { try { return localStorage.getItem("home.range") || ""; } catch { return ""; } };

// hero opens the page on the one figure looked at first: what the account
// last traded is worth, how far it has come from its start, and the line that
// took it there.
function hero(trades, s, demo) {
  const fmt = (v, d = 2) => v.toLocaleString(NUM_LOCALE, { minimumFractionDigits: d, maximumFractionDigits: d });
  if (!s || trades === undefined) return el("span", { hidden: "" });
  // One account, the one last traded, from its own start: balances of
  // different accounts do not add up. Of the demos it is the one looked at:
  // the one last traded may have been passed or lost since.
  const last = latestAccount(trades);
  const live = demo?.account && (!last || demo.starts[last]) ? demo : null;
  const acct = live ? demo.account.name : last;
  const start = live?.account.start || s.startBalance;
  const rs = rows((trades || []).filter((t) => t.book !== "backtest" && (!acct || t.account === acct)), s, start);
  const a = account(rs, s, start);
  const days = equityDays(rs);
  const worth = (d) => (live ? d.equity : a.balance), made = (d) => worth(d) - start;
  const dayOf = (t) => new Date(t).toLocaleDateString("sv-SE", { timeZone: "Europe/Istanbul" }), today = dayOf(Date.now());
  const day = days.find((d) => d.date === today)?.pnl ?? 0;
  // A demo has its firm's target, none once it is funded or without a firm. What
  // is left to it goes with the net worth, as the limits do; the firm counts it
  // once the open trades are closed.
  const target = live ? live.trial?.progress.target || 0 : a.target, goal = start + target;
  const toGoal = (d) => {
    const left = goal - worth(d), made = left <= 0;
    return stat("Hedefe kalan", !made ? `${fmt(left)} $` : live && d.positions.length ? "kapatınca tamam" : "tamam", made ? "pos" : "",
      `Kalan = hedef − ${live ? "net değer" : "bakiye"} = ${fmt(goal)} − ${fmt(worth(d))}\nHedef ${fmt(target, 0)} $ kâr (${live ? "firmanın kuralı; açık işlemler kapanınca sayılır" : "Journal › Ayarlar"})`);
  };
  const at = (d) => new Date(`${d}T00:00:00Z`);
  const date = (o) => new Intl.DateTimeFormat("tr-TR", { timeZone: "UTC", ...o });
  const dayShort = date({ day: "numeric", month: "short" }), dayLong = date({ weekday: "short", day: "numeric", month: "long", year: "numeric" });
  const stat = (label, value, c = "", tip = "") => el("div", { class: "home-fig" }, [el("span", { text: label }), el("b", { class: c, text: value, title: tip || null })]);
  const box = el("section", { class: "home-hero" }, [
    el("div", { class: "hh-worth" }, [
      el("span", { class: "hh-name", text: live ? demoName(live.account) : acct || "Net değer" }),
      moves(live, (d) => el("b", { class: "hh-value", "data-money": "", text: `${fmt(worth(d))} $` })),
      el("span", { class: "hh-made" }, [
        moves(live, (d) => el("span", { class: `dir ${cls(made(d))}`, "data-money": "", text: `${usd(made(d))} (${pct(made(d) / start * 100)})` })),
        days.length ? el("span", { class: "muted", text: ` başlangıç ${date({ day: "numeric", month: "long" }).format(at(days[0].date))}` }) : null,
      ]),
    ]),
    el("div", { class: "hh-stats" }, [
      stat("Bugün", usd(day), cls(day), "Bugün kapanan işlemlerin K/Z toplamı"),
      live ? moves(live, (d) => stat("Açık K/Z", usd(d.float), cls(d.float), "Açık pozisyonların canlı fiyatla K/Z'si; net değere dahildir")) : null,
      target > 0 ? moves(live, toGoal) : null,
    ]),
  ]);
  // The line is there from the first day on. Until two days have a result it runs
  // from where the account began to what it is worth now, level until a trade
  // moves it.
  const lived = days.filter((d) => d.pnl !== null).length > 1;
  const opened = dayOf(live?.account.created || Date.now() - 7 * 86400e3);
  const began = days[0]?.date < opened ? days[0].date : opened;
  const path = lived ? days : [
    { date: began, balance: start, pnl: null, n: 0 },
    ...days.filter((d) => d.date >= began && d.date < today),
    { pnl: null, n: 0, ...days.find((d) => d.date === today), date: today, balance: worth(live), now: !!live },
  ];
  // since is the days a range shows. It opens on the balance it came in with,
  // the last day before it, so a week's line starts where the week did.
  const since = (range) => {
    if (!range) return path;
    const from = new Date(Date.now() - Number(range) * 86400e3).toISOString().slice(0, 10);
    const i = days.findIndex((d) => d.date >= from);
    return i < 0 ? [] : days.slice(Math.max(0, i - 1));
  };
  // today's line runs by the hour. A demo's comes from the server, which weighs what was
  // open by the candles of the time; of any other account only what closed is known.
  const hours = async () => {
    const now = Date.now();
    if (live) {
      const { points } = await api("/api/demo/day");
      return [...points.map(([t, v]) => ({ date: t, balance: v, worth: true })), { date: now, balance: worth(live), now: true }];
    }
    const made = rs.map((x) => x.t).filter((t) => t.exitTime && Number.isFinite(t.pnl) && dayOf(t.exitTime) === today)
      .sort((x, y) => Date.parse(x.exitTime) - Date.parse(y.exitTime));
    let sum = a.balance - made.reduce((n, t) => n + t.pnl, 0);
    const out = [{ date: Date.parse(`${today}T00:00:00+03:00`), balance: sum }];
    for (const t of made) { const when = Date.parse(t.exitTime); out.push({ date: when, balance: sum }, { date: when, balance: sum += t.pnl }); }
    return [...out, { date: now, balance: a.balance }];
  };
  const line = el("div", { class: "hh-line" });
  const drawn = (range) => range === "day" || since(range).length >= 2;
  const buttons = RANGES.map(([range, label]) => el("button", {
    type: "button", text: label, disabled: drawn(range) ? null : "", "data-range": range, onclick: () => draw(range, true),
  }));
  let asked = 0; // a slow day's answer must not come over the range chosen since
  async function draw(range, chosen) {
    const shown = drawn(range) ? range : "", mine = ++asked;
    if (chosen) try { localStorage.setItem("home.range", range); } catch { /* a preference */ }
    for (const b of buttons) b.setAttribute("aria-pressed", String(b.dataset.range === shown));
    const all = {
      start, goal: target > 0 ? goal : 0, least: lived ? 0 : start / 100,
      startText: `Başlangıç ${fmt(start, 0)} $`, goalText: `Hedef ${fmt(goal, 0)} $`,
      money: (v) => `${fmt(v)} $`,
      signed: (v) => `${v > 0 ? "+" : v < 0 ? "−" : ""}${fmt(Math.abs(v))} $`,
      day: (d, long) => (long ? dayLong : dayShort).format(at(d)),
    };
    const points = shown === "day" ? await hours().catch(() => null) : null;
    if (mine !== asked) return;
    if (!points || points.length < 2) { line.replaceChildren(balanceLine(since(shown === "day" ? "" : shown), all)); return; }
    const came = points[0].balance;
    line.replaceChildren(balanceLine(points, { ...all, timed: true, start: came, least: start / 400, startText: `Gün başı ${fmt(came, 0)} $`, day: (t) => hhmm(t) }));
  }
  const kept = rangeKept();
  draw(lived || kept === "day" ? kept : "", false);
  box.append(el("div", { class: "hh-chart" }, [lived || live ? el("div", { class: "hh-ranges", role: "group", "aria-label": "Bakiye çizgisinin süresi" }, buttons) : null, line]));
  return box;
}

// cta is the one button an empty card offers: the step that fills it.
const cta = (text, run) => el("button", { type: "button", class: "primary small home-cta", text, onclick: run });

function card(title, action, run, body) {
  return el("section", { class: "home-card" }, [
    el("header", {}, [el("h3", { text: title }), el("button", { type: "button", class: "home-more", text: `${action} ›`, onclick: run })]),
    body,
  ]);
}

// releasesBody is the next release and how long there is, then the few
// after it.
function releasesBody() {
  const [next, ...rest] = nextReleases(4);
  const box = el("div", { id: "home-releases" });
  if (!next) {
    box.append(el("p", { class: "home-empty", text: "Yaklaşan önemli haber yok." }));
    return box;
  }
  const name = (g) => `${g.events[0].title}${g.events.length > 1 ? ` · +${g.events.length - 1} haber` : ""}`;
  const e = next.events[0];
  const when = new Intl.DateTimeFormat("tr-TR", { weekday: "long", hour: "2-digit", minute: "2-digit" }).format(new Date(next.ms));
  box.append(el("div", { class: "hr-next" }, [
    el("b", { class: "hr-left", text: next.left }),
    el("span", { class: "hr-title", text: name(next) }),
    el("span", { class: "hr-meta facts" }, [
      el("i", { class: `home-dot ${next.high ? "high" : "medium"}` }), ...facts(`${next.high ? "Yüksek" : "Orta"} etki · ${e.currency} · ${when}`),
    ]),
    e.forecast || e.previous ? el("span", { class: "hr-nums" }, [
      e.forecast ? el("span", {}, ["Beklenti ", el("b", { text: e.forecast })]) : null,
      e.previous ? el("span", {}, ["Önceki ", el("b", { text: e.previous })]) : null,
    ]) : null,
  ]));
  if (rest.length) box.append(el("div", { class: "home-list" }, rest.map((g) => el("div", { class: "home-row" }, [
    el("i", { class: `home-dot ${g.high ? "high" : "medium"}`, title: g.high ? "Yüksek etkili" : "Orta etkili" }),
    el("span", { class: "home-main", text: `${g.events[0].currency} ${name(g)}` }),
    el("span", { class: "home-num muted", text: g.left }),
  ]))));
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
  const a = v.account, others = v.demos.filter((d) => d.id !== a.id);
  return el("div", {}, [
    others.length || a.rules ? el("p", { class: "home-sub home-who", text: demoName(a) }) : null,
    el("div", { class: "home-figs" }, [
      markFig(fig("Bakiye", `${money(a.balance)} $`, "", "Bakiye = başlangıç + kapanan işlemlerin K/Z'si"), "home.demo.balance", a.balance),
      moves(v, (d) => fig("Net değer", `${money(d.equity)} $`, "", `Net değer = bakiye + açık K/Z\n= ${money(a.balance)} ${usd(d.float)}`)),
      moves(v, (d) => fig("Açık K/Z", usd(d.float), cls(d.float), "Açık pozisyonların canlı fiyatla K/Z'si; long bid'le, short ask'le")),
    ]),
    ...(v.positions || []).slice(0, 3).map((p, i) => el("div", { class: "home-row" }, [
      el("span", { class: `home-side ${p.side === "short" ? "neg" : "pos"}`, text: p.side === "short" ? "Short" : "Long" }),
      el("button", { type: "button", class: "home-link", text: ticker(p.symbol), onclick: () => (isPhone() ? openPosition(p.id) : state.openSymbol(p.symbol)) }),
      moves(v, (d) => el("b", { class: `home-num ${cls(d.positions[i].float)}`, text: usd(d.positions[i].float) })),
    ])),
    v.positions?.length ? null : el("div", { class: "home-line" }, [
      el("p", { class: "home-empty", text: locked(v) || "Açık pozisyon yok." }),
      locked(v) ? cta("Demoya git", openDemo) : cta("Grafikte işlem aç", () => (isPhone() ? tradeOnChart() : openDemo())),
    ]),
    ...others.map((d) => el("div", { class: "home-row" }, [
      el("button", { type: "button", class: "home-link", text: demoName(d), title: "Bu demoyu öne al ve grafikte aç", onclick: async () => { await showDemo(d.id); openDemo(); } }),
      el("span", { class: "home-main" }),
      el("b", { class: "home-num", "data-money": "", text: `${money(d.equity)} $` }),
    ])),
    tallyText(v) ? el("div", { class: "home-row" }, [
      el("button", { type: "button", class: "home-link", text: "Denemeler", title: "Firma kurallarıyla başlattığın demoların sonuçları", onclick: () => goTo("/journal/denemeler") }),
      el("span", { class: "home-main" }),
      el("span", { class: "home-num muted", text: tallyText(v) }),
    ]) : null,
  ]);
}

function propBody(v) {
  if (v === undefined) return missing();
  const st = v?.standing;
  if (!st) return el("div", {}, [
    el("p", { class: "home-empty", text: v?.error || "Prop hesabının günlük ve toplam zarar limitine ne kadar kaldığını burada ve üst çubukta izle." }),
    cta("Prop firmanı seç", () => $("#guard-pill")?.click()),
  ]);
  // One bar from the floor that ends the account to its target. They are the sums
  // the top bar's figure and its panel are drawn from (propguard.js), and as live.
  const start = v.profile.initialBalance;
  return el("div", { class: "hp-list" }, [
    el("p", { class: "home-sub home-who", text: `${v.trial ? "Demo" : "Gerçek hesap"} · ${v.profile.name}` }),
    moves(null, () => {
      const m = measure(v);
      return standRow({ floor: m.overall?.floor, start, target: m.target?.level, now: m.equity, day: m.daily?.floor }, [
        m.daily ? `Günlük limite kalan: ${money(m.daily.left)} $ (yenilenme ${hhmm(st.nextReset)})` : "",
        m.overall ? `Toplam limite kalan: ${money(m.overall.left)} $` : "",
        m.target ? `Hedefe kalan: ${money(Math.max(0, m.target.left))} $` : "",
      ].filter(Boolean).join("\n"));
    }),
  ]);
}

function alertsBody(res) {
  if (res === undefined) return missing();
  const all = res?.alerts || [];
  const fired = all.filter((a) => a.triggered).sort((a, b) => Date.parse(b.triggered) - Date.parse(a.triggered)).slice(0, 5);
  const active = all.filter((a) => a.active).length;
  const box = el("div", { class: "home-list" }, [el("p", { class: "home-sub", text: `${active} alarm kurulu` })]);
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
  if (!items?.length) return el("p", { class: "home-empty", text: "Haber yok." });
  const box = el("div", { class: "hn-list" });
  for (const n of items) {
    box.append(el("div", { class: "hn-item" }, [extLink(n.url, n.title), el("span", { text: `${n.source} · ${ago(n.published)}` })]));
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
