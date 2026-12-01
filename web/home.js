// The dashboard (Pano): what a trader checks before opening the chart, on
// one quiet page — the next release, the demo account, the prop account's
// room to its floors, the watchlist, the last alerts and the latest news.
// Each card leads to where the thing lives.

import { $, el, api, guard, onLive, quotes, money, ticker, ago, extLink } from "./core.js";
import { nextReleases } from "./calendar.js";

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
  if (!state.wired) {
    state.wired = true;
    onLive("quote", () => { if (!$("#view-home").hidden) paintWatch(); });
    onLive("demo", () => { if (!$("#view-home").hidden) loadHome(); });
    onLive("alert", () => { if (!$("#view-home").hidden) loadHome(); });
  }
  const [watch, demo, prop, alerts, news] = await Promise.all([
    api("/api/watchlist").catch(() => []),
    api("/api/demo").catch(() => null),
    api("/api/prop/account").catch(() => null),
    api("/api/alerts").catch(() => null),
    api("/api/news?limit=6").catch(() => []),
  ]);
  state.watch = (watch?.items || watch || []).map((w) => w.symbol || w).filter(Boolean);
  root.replaceChildren(
    card("Sıradaki haber", "Takvim", () => $("#cal-pill")?.click(), releasesBody()),
    card("Demo hesap", "Grafiğe git", () => state.go("chart"), demoBody(demo)),
    card("Prop hesabı", "Ayrıntı", () => $("#guard-pill")?.click(), propBody(prop)),
    card("İzleme listesi", "Grafik", () => state.go("chart"), el("div", { id: "home-watch" })),
    card("Son alarmlar", "Alarmlar", () => { state.go("chart"); setTimeout(() => $("#btn-alerts")?.click(), 50); }, alertsBody(alerts)),
    card("Son haberler", "Tüm haberler", () => state.go("news"), newsBody(news)),
  );
  paintWatch();
  // The countdown moves on its own; nothing else on the page needs a timer.
  clearInterval(state.timer);
  state.timer = setInterval(() => {
    if ($("#view-home").hidden) { clearInterval(state.timer); return; }
    $("#home-releases")?.replaceWith(releasesBody());
  }, 1000);
});

function card(title, action, run, body) {
  return el("section", { class: "home-card" }, [
    el("header", {}, [el("h3", { text: title }), el("button", { type: "button", class: "ghost small", text: `${action} →`, onclick: run })]),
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
      el("span", { class: "home-main", text: `${e.currency} ${e.title}${g.events.length > 1 ? ` +${g.events.length - 1}` : ""}` }),
      el("b", { class: "home-num", text: g.left }),
    ]));
  }
  return box;
}

function demoBody(v) {
  if (!v?.account) return el("p", { class: "home-empty", text: "Demo hesap açılmamış. Grafikte alt çubuktaki Demo hesap düğmesiyle başla." });
  const a = v.account;
  const total = v.equity - a.start;
  return el("div", {}, [
    el("div", { class: "home-figs" }, [
      fig("Bakiye", `${money(a.balance)} $`, "", "Bakiye = başlangıç + kapanan işlemlerin K/Z'si"),
      fig("Equity", `${money(v.equity)} $`, "", `Equity = bakiye + açık K/Z\n= ${money(a.balance)} ${usd(v.float)}`),
      fig("Açık K/Z", usd(v.float), cls(v.float), "Açık pozisyonların canlı fiyatla K/Z'si; long bid'le, short ask'le"),
      fig("Toplam", `${usd(total)} (${pct(total / a.start * 100)})`, cls(total),
        `Toplam = equity − başlangıç = ${money(v.equity)} − ${money(a.start)}\nYüzde: toplam ÷ başlangıç`),
    ]),
    ...(v.positions || []).slice(0, 3).map((p) => el("div", { class: "home-row" }, [
      el("span", { class: `home-side ${p.side === "short" ? "neg" : "pos"}`, text: p.side === "short" ? "Short" : "Long" }),
      el("button", { type: "button", class: "home-link", text: ticker(p.symbol), onclick: () => state.openSymbol(p.symbol) }),
      el("b", { class: `home-num ${cls(p.float)}`, text: usd(p.float) }),
    ])),
    v.positions?.length ? null : el("p", { class: "home-empty", text: "Açık pozisyon yok." }),
  ]);
}

function propBody(v) {
  const st = v?.standing;
  if (!st) return el("p", { class: "home-empty", text: v?.error || "Prop hesabı tanımlı değil. Üst çubuktaki Prop düğmesinden bakiyeni gir." });
  const room = (floor) => (floor == null ? null : st.balance - floor);
  const daily = room(st.dailyFloor), max = room(st.maxFloor);
  return el("div", { class: "home-figs" }, [
    fig("Bakiye", `${money(st.balance)} $`, "", "Bakiye = girdiğin bakiye + sonra Journal'da kapanan lotlu işlemlerin K/Z'si"),
    fig("Bugün", usd(st.today), cls(st.today), "Bu prop gününde (sıfırlamadan beri) kapanan işlemlerin K/Z toplamı"),
    fig("Günlük limite", daily == null ? "—" : `${money(daily)} $`, daily != null && daily < st.dailyLimit * 0.25 ? "bad" : "",
      daily == null ? "" : `Günlük limite = bakiye − günlük taban = ${money(st.balance)} − ${money(st.dailyFloor)}` +
        `\nGünlük taban = gün başı bakiye ${money(st.dayStart)} − günlük limit ${money(st.dailyLimit)}` +
        "\nAçık pozisyonlar sayılmaz; canlı hali üst çubuktaki Prop panelinde"),
    fig("Toplam limite", max == null ? "—" : `${money(max)} $`, "",
      max == null ? "" : `Toplam limite = bakiye − toplam taban = ${money(st.balance)} − ${money(st.maxFloor)}`),
  ]);
}

function alertsBody(res) {
  const all = res?.alerts || [];
  const fired = all.filter((a) => a.triggered).sort((a, b) => Date.parse(b.triggered) - Date.parse(a.triggered)).slice(0, 5);
  const active = all.filter((a) => a.active).length;
  const box = el("div", { class: "home-list" }, [el("p", { class: "home-sub", text: `${active} alarm kurulu` })]);
  if (!fired.length) box.append(el("p", { class: "home-empty", text: "Henüz tetiklenen alarm yok." }));
  for (const a of fired) {
    const what = a.kind === "price" ? `${a.cond === "up" ? "↑" : a.cond === "down" ? "↓" : "↕"} ${+Number(a.price).toPrecision(10)}` : a.kind;
    box.append(el("div", { class: "home-row" }, [
      el("button", { type: "button", class: "home-link", text: ticker(a.symbol), onclick: () => state.openSymbol(a.symbol) }),
      el("span", { class: "home-main", text: a.note || what }),
      el("span", { class: "home-num muted", text: ago(a.triggered) }),
    ]));
  }
  return box;
}

function newsBody(items) {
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
    if (!state.watch.length) { box.replaceChildren(el("p", { class: "home-empty", text: "İzleme listen boş." })); return; }
    box.replaceChildren(...state.watch.slice(0, 10).map((sym) => {
      const q = quotes.get(sym);
      return el("div", { class: "home-row" }, [
        el("button", { type: "button", class: "home-link", text: ticker(sym), onclick: () => state.openSymbol(sym) }),
        el("span", { class: "home-main" }),
        el("b", { class: "home-num", text: q?.price ? String(+q.price.toPrecision(8)) : "—" }),
        el("span", { class: `home-num dir ${cls(q?.changePct)}`, text: pct(q?.changePct) }),
      ]);
    }));
  });
}
