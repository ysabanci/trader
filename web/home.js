// The dashboard (Pano): what a trader checks before opening the chart, on
// one quiet page — what the account is worth, what is open, the prop account's room
// to its floors, the trades that ended last, the next release, the watchlist, the
// last alerts and the latest news. Each section leads to where the thing lives; what
// is over lives in the Journal.

import { $, el, amend, paced, api, guard, onLive, quotes, money, signed, minus, ticker, ago, hhmm, extLink, NUM_LOCALE, whoAmI, goTo, pageLang, standRow, facts } from "./core.js";
import { nextReleases } from "./calendar.js";
import { rows, account, equityDays, latestAccount, ended, trParts } from "./bookmath.js";
import { balanceLine } from "./bookcharts.js";
import { price } from "./chart.js";
import { setPane, isPhone } from "./sidebar.js";
import { demoName, locked, paysOf, tallyText } from "./demotrials.js";
import { earned } from "./trialmath.js";
import { earnedTip } from "./payout.js";
import { bookAccount } from "./book.js";
import { openDemo, showDemo, tradeOnChart, atQuotes, lotsText } from "./demo.js";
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
  const phone = isPhone();
  const open = phone ? card("Açık pozisyonlar", "Pozisyonlar", openDemo, openBody(demo, trades)) : card("Açık pozisyonlar", "Grafik", () => state.go("chart"), openBody(demo, trades));
  const limits = card("Prop hesabı", "Ayrıntı", () => $("#guard-pill")?.click(), propBody(prop === undefined ? undefined : inUse(prop, fromDemo(demo))));
  const last = card("Son işlemler", "Journal", () => { bookAccount(); goTo("/journal"); }, lastBody(trades, settings, demo));
  const release = card("Sıradaki haber", "Takvim", () => $("#cal-pill")?.click(), releasesBody());
  const list = card("İzleme listesi", "Grafik", () => state.go("chart"), el("div", { id: "home-watch" }));
  // A phone's list opens over this page, and closing it leaves it here.
  const rung = card("Son çalan alarmlar", "Alarmlar", () => { if (phone) openAlertTab("list", true); else { state.go("chart"); setTimeout(() => $("#btn-alerts")?.click(), 50); } }, alertsBody(alerts));
  root.replaceChildren(
    hero(trades, settings, demo),
    // Three columns, each its own stack: a long watchlist leaves no hole beside
    // it. A phone has one, in the order the boxes matter.
    el("div", { class: "home-cols" }, (phone ? [[open, limits, last, release, list, rung]] : [[open, limits, rung], [last, release], [list]])
      .map((cards) => el("div", { class: "home-col" }, cards))),
    card("Son haberler", "Tüm haberler", () => state.go("news"), newsBody(news)),
  );
  paintWatch();
}

// The kept figures are this account's alone: another sign-in on the same
// browser must never open on them, so the key carries the account and a
// sign-out clears every one (account.js).
const HOME_CACHE = "home.cache:";
const CACHE_DAYS = 7;
const CACHE_SHAPE = 4; // raised when the answers kept change shape: a new page cannot draw an old one's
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

// inHero is the demo the page opens on, null where it opens on another account: the
// one last traded. Of the demos it is the one looked at, since the one last traded may
// have been passed or lost.
function inHero(trades, demo) {
  const last = latestAccount(trades || []);
  return demo?.account && (!last || demo.starts[last]) ? demo : null;
}

// heroAccount is the account the page opens on, by its name in the Journal.
const heroAccount = (trades, demo) => inHero(trades, demo)?.account.name ?? latestAccount(trades);

const dayOf = (t) => trParts(t).date;

// hero opens the page on the one figure looked at first: what the account
// last traded is worth, how far it has come from its start, and the line that
// took it there.
function hero(trades, s, demo) {
  const fmt = (v, d = 2) => minus(v.toLocaleString(NUM_LOCALE, { minimumFractionDigits: d, maximumFractionDigits: d }));
  if (!s || trades === undefined) return el("span", { hidden: "" });
  // One account from its own start: balances of different accounts do not add up.
  const live = inHero(trades, demo), acct = heroAccount(trades, demo), running = live?.account.state === "open";
  const start = live?.account.start || s.startBalance;
  const rs = rows((trades || []).filter((t) => t.book !== "backtest" && (!acct || t.account === acct)), s, start);
  const a = account(rs, s, start);
  const days = equityDays(rs);
  const worth = (d) => (live ? d.equity : a.balance), taken = live ? live.account.taken || 0 : 0;
  const made = (d) => worth(d) + taken - start; // what was paid out was made too
  const today = dayOf(Date.now());
  // What a day made opens in the Journal, on this account.
  const traded = new Set(days.filter((d) => d.n || d.pnl !== null).map((d) => d.date));
  const toDay = (date) => { bookAccount(acct); goTo(`/journal/${date}`); };
  const toToday = () => { if (traded.has(today)) toDay(today); else { bookAccount(acct); goTo("/journal"); } };
  // Today is what closed today, whenever it was opened, as on the Journal's page of the day.
  const day = days.find((d) => d.date === today)?.pnl || 0;
  // A demo has its firm's target, none once it is funded or without a firm. What
  // is left to it goes with the net worth, as the limits do; the firm counts it
  // once the open trades are closed. One that has ended has nothing left to reach.
  const target = live ? (running && live.trial?.progress.target) || 0 : a.target, goal = start + target;
  const toGoal = (d) => {
    const left = goal - worth(d), made = left <= 0;
    return stat("Hedefe kalan", !made ? `${fmt(left)} $` : live && d.positions.length ? "kapatınca tamam" : "tamam", made ? "pos" : "",
      `Kalan = hedef − ${live ? "net değer" : "bakiye"} = ${fmt(goal)} − ${fmt(worth(d))}\nHedef ${fmt(target, 0)} $ kâr (${live ? "firmanın kuralı; açık işlemler kapanınca sayılır" : "Journal › Ayarlar"})`);
  };
  const at = (d) => new Date(`${d}T00:00:00Z`);
  const date = (o) => new Intl.DateTimeFormat("tr-TR", { timeZone: "UTC", ...o });
  const dayShort = date({ day: "numeric", month: "short" }), dayLong = date({ weekday: "short", day: "numeric", month: "long", year: "numeric" });
  // A funded demo has nothing to reach: what it has earned stands there instead.
  const pays = live && paysOf(live);
  const stat = (label, value, c = "", tip = "", open = null) => el(open ? "button" : "div", { class: "home-fig", ...(open ? { type: "button", onclick: open } : {}) },
    [el("span", { text: label }), el("b", { class: c, text: value, title: tip || null })]);
  const box = el("section", { class: "home-hero" }, [
    el("div", { class: "hh-worth" }, [
      el("span", { class: "hh-name", text: live ? demoName(live.account) : acct || "Net değer" }),
      moves(live, (d) => el("b", { class: "hh-value", "data-money": "", text: `${fmt(worth(d))} $` })),
      el("span", { class: "hh-made" }, [
        moves(live, (d) => el("span", { class: `dir ${cls(made(d))}`, "data-money": "", text: `${usd(made(d))} (${pct(made(d) / start * 100)})` })),
        taken ? el("span", { class: "muted", "data-money": "", text: ` ${fmt(taken)} $ çekildi` }) : null,
        days.length ? el("span", { class: "muted", text: ` başlangıç ${date({ day: "numeric", month: "long" }).format(at(days[0].date))}` }) : null,
      ]),
    ]),
    el("div", { class: "hh-stats" }, [
      stat("Bugün ›", usd(day), cls(day), "Bugün kapanan işlemlerin K/Z toplamı; basınca Journal'da açılır", toToday),
      live ? moves(live, (d) => stat("Açık K/Z", usd(d.float), cls(d.float), "Açık pozisyonların canlı fiyatla K/Z'si; net değere dahildir")) : null,
      target > 0 ? moves(live, toGoal) : null,
      pays ? stat("Kazancın ›", `${fmt(earned(pays))} $`, "", earnedTip(pays), () => { bookAccount(acct); goTo("/journal/istatistik"); }) : null,
    ]),
  ]);
  // The line is there from the first day on. Until two days have a result it runs
  // from where the account began to what it is worth now, level until a trade
  // moves it.
  const lived = days.filter((d) => d.pnl !== null).length > 1;
  const opened = dayOf(live?.account.created || Date.now() - 7 * 86400e3);
  const began = days[0]?.date < opened ? days[0].date : opened;
  // It ends where the figure above it stands: a demo that goes on is worth what is open
  // too, and is not where its last trade left it.
  const now = { pnl: null, n: 0, ...days.find((d) => d.date === today), date: today, balance: worth(live), now: !!live };
  const path = !lived ? [{ date: began, balance: start, pnl: null, n: 0 }, ...days.filter((d) => d.date >= began && d.date < today), now]
    : running ? [...days.filter((d) => d.date < today), now] : days;
  // since is the days a range shows. It opens on the balance it came in with,
  // the last day before it, so a week's line starts where the week did.
  const since = (range) => {
    if (!range) return path;
    const from = new Date(Date.now() - Number(range) * 86400e3).toISOString().slice(0, 10), all = lived ? path : days;
    const i = all.findIndex((d) => d.date >= from);
    return i < 0 ? [] : all.slice(Math.max(0, i - 1));
  };
  // today's line runs by the hour. A demo's comes from the server, which weighs what was
  // open by the candles of the time; of any other account only what closed is known.
  const hours = async () => {
    const at = Date.now();
    if (live) {
      const { points } = await api("/api/demo/day");
      return [...points.map(([t, v]) => ({ date: t, balance: v, worth: true })), { date: at, balance: worth(state.last?.demo?.account.id === live.account.id ? atQuotes(state.last.demo) : live), now: true }];
    }
    let sum = a.balance - day;
    const out = [{ date: Date.parse(`${today}T00:00:00+03:00`), balance: sum }];
    for (const x of rs) if (x.on === today && Number.isFinite(x.t.pnl)) out.push({ date: x.end, balance: sum }, { date: x.end, balance: sum += x.t.pnl });
    return [...out, { date: at, balance: a.balance }];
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
      door: (d) => (traded.has(d.date) ? () => toDay(d.date) : null),
    };
    const points = shown === "day" ? await hours().catch(() => null) : null;
    if (mine !== asked) return;
    if (!points || points.length < 2) { line.replaceChildren(balanceLine(since(shown === "day" ? "" : shown), all)); return; }
    const came = points[0].balance;
    line.replaceChildren(balanceLine(points, { ...all, timed: true, start: came, least: start / 400, startText: `Gün başı ${fmt(came, 0)} $`, day: (t) => hhmm(t),
      door: () => (traded.has(today) ? toToday : null) }));
  }
  // The end of the line goes with the price, as the figure does.
  if (running) moving.push((d) => line.firstChild?.lead?.(worth(d)));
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

const sideOf = (side) => el("span", { class: `home-side ${side === "short" ? "neg" : "pos"}`, text: side === "short" ? "Short" : "Long" });

// openBody is what is open in the demo looked at, and the others to go to. What it is
// worth stands at the top of the page.
const OPEN_SHOWN = 4;
function openBody(v, trades) {
  if (v === undefined) return missing();
  if (!v?.account) return el("div", {}, [
    el("p", { class: "home-empty", text: "Sanal parayla canlı fiyattan işlem dene; gerçek para gerekmez." }),
    cta("Demo hesabı aç", openDemo),
  ]);
  const a = v.account, others = v.demos.filter((d) => d.id !== a.id), more = (v.positions?.length || 0) - OPEN_SHOWN;
  return el("div", {}, [
    // The page opens on this demo's name, unless another account was traded last.
    inHero(trades, v) ? null : el("p", { class: "home-sub home-who", text: demoName(a) }),
    ...(v.positions || []).slice(0, OPEN_SHOWN).map((p, i) => el("div", { class: "home-row" }, [
      sideOf(p.side),
      el("button", { type: "button", class: "home-link", text: ticker(p.symbol), onclick: () => (isPhone() ? openPosition(p.id) : state.openSymbol(p.symbol)) }),
      el("span", { class: "home-main", text: `${lotsText(p.lots)} lot` }),
      moves(v, (d) => el("b", { class: `home-num ${cls(d.positions[i].float)}`, text: usd(d.positions[i].float) })),
    ])),
    more > 0 ? el("div", { class: "home-row" }, [el("button", { type: "button", class: "home-link", text: `${more} pozisyon daha`, onclick: openDemo })]) : null,
    v.positions?.length ? null : el("div", { class: "home-line" }, [
      el("p", { class: "home-empty", text: locked(v) || "Açık pozisyon yok." }),
      locked(v) ? cta("Demoya git", openDemo) : cta("Grafikte işlem aç", () => (isPhone() ? tradeOnChart() : openDemo())),
    ]),
    ...others.map((d) => el("div", { class: "home-row" }, [
      el("button", { type: "button", class: "home-link", text: demoName(d), title: "Bu demoyu öne al ve grafikte aç", onclick: async () => { await showDemo(d.id); openDemo(); } }),
      el("span", { class: "home-main" }),
      el("b", { class: "home-num", "data-money": "", text: `${money(d.equity)} $` }),
    ])),
  ]);
}

// lastBody is the trades that ended last, on every account, each a step from its card
// in the Journal; then how the demos under a firm's rules came out. Whose they are is
// said where any is not the account's the page opens on: its figures are not made of them.
function lastBody(trades, settings, demo) {
  if (trades === undefined) return missing();
  const done = ended(trades).slice(0, 4);
  const today = dayOf(Date.now()), short = new Intl.DateTimeFormat("tr-TR", { timeZone: "Europe/Istanbul", day: "numeric", month: "short" });
  // A trade written without a size has no amount; its R says how it went.
  const made = (t) => {
    if (Number.isFinite(t.pnl)) return el("b", { class: `home-num ${cls(t.pnl)}`, "data-money": "", text: usd(t.pnl) });
    const r = settings ? rows([t], settings)[0].r : null;
    return el("b", { class: `home-num ${cls(r)}`, text: Number.isFinite(r) ? `${signed(r, (v) => v.toFixed(2))}R` : "—" });
  };
  const tally = demo?.account ? tallyText(demo) : "";
  const mine = heroAccount(trades, demo), mixed = done.some(({ t }) => t.account && t.account !== mine);
  const whose = ({ t }, i) => (mixed && t.account !== done[i - 1]?.t.account
    ? el("p", { class: "home-sub home-who", text: (demo?.starts?.[t.account] ? demoName({ name: t.account }) : t.account) || "Hesapsız" }) : null);
  return el("div", {}, [
    done.length ? null : el("p", { class: "home-empty", text: "Biten işlem yok. Demoda kapattıkların ve elle yazdıkların burada görünür." }),
    ...done.flatMap(({ t, end }, i) => [whose({ t }, i), el("div", { class: "home-row" }, [
      sideOf(t.side),
      el("button", { type: "button", class: "home-link", text: ticker(t.symbol), title: "Journal'daki kartını aç", onclick: () => { bookAccount(t.account); goTo(`/journal/liste/${t.id}`); } }),
      el("span", { class: "home-main", text: dayOf(end) === today ? hhmm(end) : short.format(new Date(end)) }),
      made(t),
    ])]),
    tally ? el("div", { class: "home-row" }, [
      el("button", { type: "button", class: "home-link", text: "Denemeler", title: "Firma kurallarıyla başlattığın demoların sonuçları", onclick: () => goTo("/journal/denemeler") }),
      el("span", { class: "home-main" }),
      el("span", { class: "home-num muted", text: tally }),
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
      return standRow({ floor: m.overall?.floor, start, target: m.target?.level, now: m.equity, taken: v.taken, day: m.daily?.floor }, [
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
