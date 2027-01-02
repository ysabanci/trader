// The demo account on a phone: a page of its own (/pozisyonlar), and a sheet for
// one position, one order or the demos to choose from, over whatever page it was
// asked for on. A wide screen has the pane beside the chart instead (demo.js);
// both show one account and act through the same calls.
//
// Colour says one thing here: what makes money and what loses it. Which way a
// position faces is a word.

import { $, el, refill, amend, paced, post, del, toast, guard, onLive, goTo, money, num0, signed, day, hhmm, shutWhy, swapMade } from "./core.js";
import {
  demoView, refresh, showDemo, atQuotes, closePrice, pnl, usd, tone, sideName, orderName, lotsText, fmtFor, nameOf,
  nightsTip, closeWhole, closeHalf, closeAll, asksClose, setAsksClose, breakeven, inProfit, evenPrice, canEven, setFollow, trails, evens, isOn, setOn, tradeOnChart, openDemo, newDemo, endDemo, pickFees,
} from "./demo.js";
import { demoName, locked, measures, paysOf, result, standingOf, tallyText, endedAs } from "./demotrials.js";
import { feeLabel } from "./demofees.js";
import { setPane, sidePane, onPane, isPhone } from "./sidebar.js";

const state = {
  tab: "open",
  id: 0,     // the position or the order its sheet is about
  typed: {}, // a level being written in the sheet, not sent yet
  wired: false,
};

const at = (t) => `${day(t)} ${hhmm(t)}`;
const lots = (n) => `${lotsText(n)} lot`;
const dollars = (v) => `${money(v)} $`;
// worth is money beside a price: to the dollar once it is a hundred of them.
const worth = (v) => (Math.abs(v) < 100 ? usd(v) : `${signed(v, num0)} $`);

// facts is a row of figures, each under its name.
const facts = (list) => el("div", { class: "pz-facts" }, list.filter(Boolean).map(([name, value, attrs = {}]) =>
  el("span", {}, [el("i", { text: name }), el("b", { ...attrs, text: value })])));

/* ── the page ───────────────────────────────────────────────────────── */

// loadPositions shows the page. The first visit puts SAT / AL on the chart:
// they are how a position is opened.
export async function loadPositions() {
  wire();
  paintPage();
  if (isOn() === null) setOn(true);
  await refresh();
  if (!demoView()) refill($("#positions-root"), el("div", { class: "pz" }, [
    el("p", { class: "pz-none", text: "Şu an yüklenemedi." }),
    el("button", { type: "button", class: "ghost", text: "Yeniden dene", onclick: () => loadPositions() }),
  ]));
}

function wire() {
  if (state.wired) return;
  state.wired = true;
  // Read again, the account is drawn anew; with the price only its figures are
  // written over, so a press or a scroll under way is not lost.
  document.addEventListener("demo-read", () => { paintPage(); paintSheet(); });
  const tick = paced(() => { paintPage(true); paintSheet(true); }, 500);
  onLive("quote", (q) => {
    const v = demoView();
    if (v?.positions.some((p) => p.symbol === q.symbol) || sidePane() === "order") tick();
  });
  for (const pane of Object.keys(SHEET)) onPane(pane, (open) => { if (open) paintSheet(); });
}

function paintPage(live = false) {
  const root = $("#positions-root"), v = demoView();
  if ($("#view-positions").hidden) return;
  if (!v) { refill(root, el("div", { class: "skel", style: "height:320px" })); return; }
  const next = page(atQuotes(v));
  if (live && root.firstChild && amend(root.firstChild, next)) return;
  const onTab = document.activeElement?.closest?.(".pz-tabs");
  refill(root, next);
  if (onTab) root.querySelector('.pz-tabs [aria-selected="true"]')?.focus({ preventScroll: true });
}

function page(v) {
  const elsewhere = v.demos.filter((d) => d.id !== v.account.id && d.open > 0);
  return el("div", { class: "pz" }, [
    el("div", { class: "pz-whose" }, [
      el("span", { text: "Net değer ·" }),
      el("button", { type: "button", class: "pz-account", "aria-haspopup": "dialog", onclick: () => setPane("account") }, [el("span", { text: demoName(v.account) })]),
    ]),
    el("div", { class: "pz-worth" }, [
      el("b", { "data-money": "", text: dollars(v.equity) }),
      v.positions.length ? el("span", {}, ["açık", " ", el("b", { "data-money": "", class: tone(v.float), text: usd(v.float) })]) : null,
    ]),
    v.account.state !== "open" ? result(v, refresh) : v.trial ? el("div", { class: "pz-limits" }, [standingOf(v, v.equity, refresh)]) : null,
    el("div", { class: "pz-tabs", role: "tablist", "aria-label": "Demo hesap" }, TABS.map(([id, name, count]) => el("button", {
      type: "button", role: "tab", "aria-selected": String(state.tab === id), onclick: () => { state.tab = id; paintPage(); },
      text: name + (count(v) ? ` ${count(v)}` : ""),
    }))),
    ...LIST[state.tab](v),
    // A position in another demo is as open as these are, and its firm's limits
    // as near: the bar's count has it, so the page says where it is.
    elsewhere.length ? el("div", { class: "pz-others" }, [
      el("p", { text: "Öteki demolar" }),
      ...elsewhere.map((d) => el("button", { type: "button", class: "pz-row", onclick: guard(() => showDemo(d.id)) }, [
        el("span", { text: demoName(d) }), el("span", { text: `${d.open} açık ›` })])),
    ]) : null,
  ]);
}

const TABS = [
  ["open", "Açık", (v) => v.positions.length],
  ["orders", "Emirler", (v) => v.orders.length],
  ["history", "Geçmiş", () => 0],
];

// card is a position, an order or a closed trade in two or three lines, a tap
// from the rest of it.
const card = (symbol, what, figure, lines, open) => el(open ? "button" : "div", { class: "pz-card", ...(open ? { type: "button", onclick: open } : {}) }, [
  el("span", { class: "pz-top" }, [el("b", { text: nameOf(symbol) }), el("span", { text: what }), figure]),
  ...lines,
]);
const made = (v) => el("b", { "data-money": "", class: tone(v), text: usd(v) });
// pair is two figures side by side, each after its name; one that is a level
// says what it would close at.
const pair = (...two) => el("span", { class: "pz-pair" }, two.map(([name, value, money]) => el("span", {}, [
  el("i", { text: `${name} ` }), value, money ? el("small", { "data-money": "", text: ` (${money})` }) : null])));
const level = (p, key) => {
  const name = key === "stop" ? "SL" : "TP";
  return p[key] ? [name, fmtFor(p.symbol, p[key]), worth(pnl(p, p[key]))] : [name, "yok"];
};
const none = (text, more = null) => [el("p", { class: "pz-none", text }), more];

const LIST = {
  open: (v) => (v.positions.length ? [...v.positions.map((p) => {
    const px = closePrice(p);
    return card(p.symbol, `${sideName(p.side)} ${lots(p.lots)}`, made(p.float || 0), [
      pair(["Giriş", fmtFor(p.symbol, p.entry)], ["Şimdi", px ? fmtFor(p.symbol, px) : "—"]),
      p.stop || p.target ? pair(level(p, "stop"), level(p, "target")) : el("span", { class: "pz-bare", text: "SL ve TP yok" }),
    ], () => openPosition(p.id));
  }), v.positions.length > 1 ? el("button", { type: "button", class: "pz-all", text: "Hepsini kapat", onclick: closeAll }) : null] : none(locked(v) || "Açık pozisyon yok.", locked(v) ? null
    : el("button", { type: "button", class: "primary", text: "Grafikte işlem aç", onclick: () => tradeOnChart() }))),

  orders: (v) => (v.orders.length ? v.orders.map((o) => card(o.symbol, `${orderName(o)} ${lots(o.lots)}`, el("b", { text: fmtFor(o.symbol, o.price) }), [
    pair(["SL", o.stop ? fmtFor(o.symbol, o.stop) : "yok"], ["TP", o.target ? fmtFor(o.symbol, o.target) : "yok"]),
  ], () => openOrder(o.id))) : none("Bekleyen emir yok.")),

  history: (v) => (v.history.length ? v.history.map((p) => card(p.symbol, `${sideName(p.side)} ${lots(p.lots)}`, made(p.pnl), [
    pair(["Giriş", fmtFor(p.symbol, p.entry)], [p.closedLots ? "Ort. çıkış" : "Çıkış", fmtFor(p.symbol, p.exit)]),
    el("span", { class: "pz-note", text: [HOW[p.outcome] || p.outcome, p.closedLots ? "kısmi" : "", p.exitTime ? at(p.exitTime) : ""].filter(Boolean).join(" · ") }),
  ], p.journalId ? () => goTo(`/journal/liste/${p.journalId}`) : null)) : none("Kapanmış işlem yok.")),
};
const HOW = { stop: "SL", target: "TP", manual: "Elle" };

/* ── the sheets ─────────────────────────────────────────────────────── */

// openPosition and openOrder show one of them whole, from the chart's label or
// the line under it, from the page or from Pano.
const opener = (pane) => (id) => {
  if (!isPhone()) { openDemo(); return; }
  wire();
  state.id = id;
  state.typed = {};
  setPane(pane);
  paintSheet();
};
export const openPosition = opener("position");
export const openOrder = opener("order");

function paintSheet(live = false) {
  const pane = sidePane(), v = demoView();
  if (!SHEET[pane] || !v) return;
  const host = $(`#sp-${pane}`), next = SHEET[pane](atQuotes(v));
  if (!next) { setPane(""); return; } // closed or filled meanwhile
  const typing = host.contains(document.activeElement) && document.activeElement.tagName === "INPUT";
  if ((live || typing) && host.firstChild && (amend(host.firstChild, next) || typing)) {
    // amend leaves the boxes alone; one nobody writes in goes on with a stop that follows.
    const boxes = host.querySelectorAll("input");
    if (!typing) next.querySelectorAll("input").forEach((n, i) => { if (boxes[i].value !== n.value) boxes[i].value = n.value; });
    return;
  }
  refill(host, next);
}

const head = (symbol, what, figure) => el("div", { class: "pz-head" }, [el("h2", { text: nameOf(symbol) }), el("span", { text: what }), figure]);

function positionSheet(v) {
  const p = v.positions.find((x) => x.id === state.id);
  if (!p) return null;
  const px = closePrice(p), onChart = !$("#view-chart").hidden, shut = shutWhy(p.symbol);
  // Whatever the server says, the account is read again: a position its stop
  // closed while the page slept answers 409, and its sheet should go.
  const act = (fn) => guard(async () => { try { await fn(); } finally { state.typed = {}; await refresh(); } });
  const field = (key, name) => {
    const typed = state.typed[key], to = typed === undefined ? p[key] : Number(typed) || 0;
    return el("label", {}, [name,
      el("input", {
        type: "number", step: "any", inputmode: "decimal", value: p[key] || "", placeholder: "yok",
        oninput: (ev) => { state.typed[key] = ev.target.value; paintSheet(true); },
        onchange: (ev) => {
          const now = demoView().positions.find((x) => x.id === p.id), price = Number(ev.target.value) || 0;
          ev.target.blur();
          if (now) act(() => post(`/api/demo/positions/${p.id}`, { [key]: price }))();
        },
      }),
      to > 0 ? el("small", { "data-money": "", class: tone(pnl(p, to)), text: `kapanırsa ${usd(pnl(p, to))}` })
        : el("small", { class: key === "stop" ? "warn" : "", text: key === "stop" ? "zarar sınırsız" : "hedef yok" }),
    ]);
  };
  const toggle = (what, name, on) => el("button", { type: "button", class: "pz-row", role: "switch", "aria-checked": String(!!on), onclick: act(() => setFollow(p.id, what)) },
    [el("span", { text: name }), el("span", { text: on || "kapalı" })]);
  return el("div", { class: "pz-sheet" }, [
    head(p.symbol, `${sideName(p.side)} ${lots(p.lots)}`, made(p.float || 0)),
    facts([["Giriş", fmtFor(p.symbol, p.entry)], ["Şimdi", px ? fmtFor(p.symbol, px) : "—"], ["Açılış", at(p.entryTime)]]),
    p.fee || p.realized || swapMade(p) ? facts([
      p.fee && ["Komisyon", dollars(p.fee * (p.lots + (p.closedLots || 0))), { "data-money": "" }],
      swapMade(p) && ["Swap", usd(swapMade(p)), { "data-money": "", class: tone(swapMade(p)), title: nightsTip(p) }],
      p.realized && ["Alınan", usd(p.realized), { "data-money": "", class: tone(p.realized), title: `Kısmi kapatılan ${lotsText(p.closedLots || 0)} lotun K/Z'si; bakiyeye işlendi` }],
    ]) : null,
    el("div", { class: "pz-levels" }, [field("stop", "SL"), field("target", "TP")]),
    p.stop > 0 ? el("div", { class: "pz-follow" }, [
      toggle("trail", "Takip eden stop", trails(p)),
      canEven(p) ? toggle("even", "1R'de başabaş", evens(p)) : null,
    ]) : null,
    el("div", { class: "pz-acts" }, [
      el("button", { type: "button", disabled: inProfit(p) && p.stop !== evenPrice(p) ? null : "", text: "Başabaşa çek",
        onclick: act(async () => { await breakeven(p.id); toast("Stop başabaşa çekildi"); }) }),
      el("button", { type: "button", disabled: shut ? "" : null, text: "Yarısını kapat", onclick: act(() => closeHalf(p.id)) }),
      el("button", { type: "button", class: "danger", disabled: shut ? "" : null, text: "Pozisyonu kapat", onclick: act(async () => {
        const done = await closeWhole(p.id);
        if (!done) return;
        setPane("");
        toast(`${nameOf(p.symbol)} kapandı: ${usd(done.pnl)}`);
      }) }),
    ]),
    shut ? el("p", { class: "pz-shut", text: `${shut}. Değeri kapanış fiyatında durur, SL ve TP açılışı bekler.` }) : null,
    el("button", { type: "button", class: "pz-link", text: onChart ? "Bütün pozisyonlar ›" : "Grafikte aç ›", onclick: () => (onChart ? openDemo() : tradeOnChart(p.symbol)) }),
  ]);
}

function orderSheet(v) {
  const o = v.orders.find((x) => x.id === state.id);
  if (!o) return null;
  const px = closePrice(o);
  return el("div", { class: "pz-sheet" }, [
    head(o.symbol, `${orderName(o)} ${lots(o.lots)}`, el("b", { text: fmtFor(o.symbol, o.price) })),
    facts([["Şimdi", px ? fmtFor(o.symbol, px) : "—"], ["Uzaklık", px ? `${(Math.abs(o.price / px - 1) * 100).toFixed(2)}%` : "—"], ["Verildi", at(o.created)]]),
    facts([["SL", o.stop ? fmtFor(o.symbol, o.stop) : "yok"], ["TP", o.target ? fmtFor(o.symbol, o.target) : "yok"]]),
    el("div", { class: "pz-acts" }, [el("button", { type: "button", class: "danger", text: "Emri iptal et", onclick: guard(async () => {
      try {
        await del(`/api/demo/orders/${o.id}`);
        setPane("");
        toast("Emir iptal edildi");
      } finally { await refresh(); }
    }) })]),
  ]);
}

// accountSheet is the demos to choose from, what the one looked at is made of,
// and what can be done with it.
function accountSheet(v) {
  const a = v.account, open = a.state === "open", m = open && v.trial ? measures(v, v.equity) : {};
  const row = (name, value, onclick, attrs = {}) => el("button", { type: "button", class: "pz-row", onclick, ...attrs }, [el("span", { text: name }), value ? el("span", { text: value }) : null]);
  const total = v.equity + (a.taken || 0) - a.start;
  return el("div", { class: "pz-sheet" }, [
    el("div", { class: "pz-head" }, [el("h2", { text: "Demo hesaplar" })]),
    ...v.demos.map((d) => el("button", {
      type: "button", class: "pz-row pz-demo", "aria-pressed": String(d.id === a.id),
      onclick: guard(async () => { setPane(""); if (d.id !== a.id) await showDemo(d.id); }),
    }, [
      el("span", {}, [demoName(d), el("small", { text: [endedAs(v, d), d.open ? `${d.open} açık` : ""].filter(Boolean).join(" · ") })]),
      el("span", { "data-money": "", text: dollars(d.id === a.id ? v.equity : d.equity) }),
    ])),
    facts([["Başlangıç", money(a.start), { "data-money": "" }], ["Bakiye", money(a.balance), { "data-money": "" }], ["Toplam", usd(total), { "data-money": "", class: tone(total) }]]),
    a.taken ? facts([["Çekilen", money(a.taken), { "data-money": "" }]]) : null,
    m.day || m.most ? facts([
      m.day && ["Günlük taban", money(m.day.floor), { "data-money": "" }],
      m.most && ["Toplam taban", money(m.most.floor), { "data-money": "" }],
      m.goal && ["Hedef", money(a.start + m.goal.target), { "data-money": "" }],
    ]) : null,
    row("Yeni demo başlat", "", newDemo),
    open ? row(feeLabel(v), "", (ev) => pickFees(ev.currentTarget)) : null,
    row("Denemeler", tallyText(v), () => goTo("/journal/denemeler")),
    row("Grafikte SAT / AL", isOn() ? "görünüyor" : "gizli", () => { setOn(!isOn()); paintSheet(); }, { role: "switch", "aria-checked": String(!!isOn()) }),
    row("Kapatmadan önce", asksClose() ? "soruyor" : "sormuyor", () => { setAsksClose(!asksClose()); paintSheet(); }, { role: "switch", "aria-checked": String(asksClose()) }),
    open ? row(paysOf(v) ? "Hesabı bırak" : a.rules ? "Denemeyi bırak" : "Demoyu sıfırla", "", endDemo, { class: "pz-row danger" }) : null,
  ]);
}

const SHEET = { position: positionSheet, order: orderSheet, account: accountSheet };
