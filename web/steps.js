// "İlk adımlar": what turns a new account into one in use — which prop firm it
// is held to, a symbol of one's own on the chart, an alert on it, and
// somewhere for the alert to reach. The whole list heads Pano; over the chart,
// where a card covers what is under it, only the next step stands (on a phone
// only the title) until it is opened. For an account's first two weeks, until
// all are done or it is closed. Each step opens the place it is done in;
// nothing here does it for the person.
//
// What is done is read from the account (its prop account, its alerts, its
// Telegram link, this device's notifications), so a step taken anywhere
// counts. The symbol, "no prop account" and "closed" are this device's alone.

import { $, el, toast } from "./core.js";
import { alertsState, openAlertTab } from "./alerts.js";
import { isPhone, onPaneChange, sidePane } from "./sidebar.js";
import { propAccount } from "./propguard.js";

const DAYS = 14;
const OFF = "steps.off", SYMBOL = "steps.symbol", NO_PROP = "steps.noprop";
const get = (k) => { try { return localStorage.getItem(k); } catch { return null; } };
const set = (k) => { try { localStorage.setItem(k, "1"); } catch { /* private window: for this page only */ } };

const state = { toChart: () => {}, first: "", home: true, chart: false, symbol: false, node: null };

// startSteps shows the card to a new account; me is /api/auth/me's answer.
export function startSteps(me, { toChart }) {
  state.toChart = toChart;
  state.guest = !!me.guest;
  if (me.sample || get(OFF) || !(Date.now() - new Date(me.created) < DAYS * 86400e3)) return;
  state.symbol = get(SYMBOL) === "1";
  state.home = !isPhone(); // a phone gets the line; a touch opens it
  document.addEventListener("chart-symbol", onSymbol);
  document.addEventListener("alerts-read", paint);
  document.addEventListener("prop-read", paint);
  document.addEventListener("demo-started", onDemo);
  document.addEventListener("view-shown", paint);
  onPaneChange(paint);
  paint();
}

// onSymbol: the first symbol is the one the page opened on, not a choice.
function onSymbol(ev) {
  if (!state.first) { state.first = ev.detail; return; }
  if (ev.detail === state.first || state.symbol) return;
  state.symbol = true;
  set(SYMBOL);
  paint();
}

// A demo under a firm's rules answers which firm it is as well as an account.
function onDemo() {
  set(NO_PROP);
  paint();
}

function steps() {
  const a = alertsState();
  return [
    { done: propAccount().tracked || get(NO_PROP) === "1", label: "Prop firmanı seç", note: "Prop firması, sınavını geçene kendi parasıyla işlem yaptırır. Kurallarını demoda dene; kullanmıyorsan atla.",
      anywhere: true, go: () => $("#guard-pill")?.click(), skip: { text: "Prop hesabım yok", go: () => { set(NO_PROP); paint(); } } },
    { done: state.symbol, label: "Kendi sembolünü aç", note: "Grafiğin sol üstündeki ada bas: XAUUSD, EURUSD, BTC…",
      go: () => $("#chart-symbol")?.click() },
    { done: a.count > 0, label: "Bir alarm kur", note: "Fiyat oraya gelince haber verir.", go: () => openAlertTab("list") },
    // A visitor's alarms have nowhere to go; what they lack is an account.
    state.guest ? { label: "Kayıt ol", note: "Bu deneme hesabı yarın silinir, işlemlerin yeni hesaba taşınmaz. Beğendiysen kendininkini aç.", anywhere: true, go: () => location.assign("/register") } :
    { done: a.reaches, label: a.telegram ? "Telegram'ı bağla" : "Bildirimi aç",
      note: a.telegram ? "Alarm sayfa kapalıyken de gelsin. İstersen bu cihazın bildirimini aç." : "Alarm sayfa kapalıyken de bu cihaza gelsin.",
      go: () => openAlertTab("notify") },
  ];
}

function stop() {
  set(OFF);
  document.removeEventListener("chart-symbol", onSymbol);
  document.removeEventListener("alerts-read", paint);
  document.removeEventListener("prop-read", paint);
  document.removeEventListener("demo-started", onDemo);
  state.node?.remove();
  state.node = null;
  state.off = true;
}

function paint() {
  if (state.off || !alertsState().read || !propAccount().read) return; // not before it is known what is done
  const list = steps(), done = list.filter((s) => s.done).length;
  if (done === list.length) {
    stop();
    toast("İlk adımlar tamam: alarmların artık sana ulaşıyor.");
    return;
  }
  const next = list.findIndex((s) => !s.done);
  const at = $("#view-home").hidden ? "chart" : "home", open = state[at];
  const shown = open ? list : at === "chart" && !isPhone() ? list.slice(next, next + 1) : [];
  const card = el("section", { id: "steps", class: "steps panel" + (shown.length ? " open" : ""), "aria-label": "İlk adımlar" }, [
    el("header", {}, [
      el("button", { type: "button", class: "steps-head", "aria-expanded": String(open), title: open ? null : "Bütün adımları göster", onclick: () => { state[at] = !open; paint(); } }, [
        el("b", { text: "İlk adımlar" }), el("span", { class: "muted", text: `${done}/${list.length}` })]),
      el("button", { type: "button", class: "ghost small steps-close", title: "Kapat, bir daha gösterme", "aria-label": "İlk adımları kapat", text: "×", onclick: stop }),
    ]),
    shown.length ? el("ol", {}, shown.map((s) => el("li", { class: s.done ? "done" : s === list[next] ? "next" : "" }, [
      el("button", { type: "button", disabled: s.done ? "" : null, onclick: () => { if (isPhone()) state[at] = false; if (!s.anywhere && $("#view-chart").hidden) state.toChart(); paint(); s.go(); } }, [
        el("i", { class: "steps-mark", "aria-hidden": "true", text: s.done ? "✓" : String(list.indexOf(s) + 1) }),
        el("span", {}, [el("span", { class: "steps-label", text: s.label }), s.done ? null : el("small", { class: "muted", text: s.note })]),
      ]),
      s.skip && !s.done ? el("button", { type: "button", class: "steps-skip", text: s.skip.text, onclick: s.skip.go }) : null,
    ]))) : null,
  ]);
  // Under a sheet on the phone there is no room for it.
  card.hidden = at === "chart" && isPhone() && !!sidePane();
  state.node?.remove();
  if (at === "home") $("#view-home").prepend(card); else $("#view-chart").append(card);
  state.node = card;
}
