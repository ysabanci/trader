// "İlk adımlar": three things that turn a new account into one in use — a
// symbol of one's own on the chart, an alert on it, and somewhere for the
// alert to reach. A card at the head of Pano and a small one on the chart, for
// an account's first two weeks, until all three are done or it is closed. Each step opens the place
// it is done in; nothing here does it for the person.
//
// What is done is read from the account (its alerts, its Telegram link, this
// device's notifications), so a step taken anywhere counts. The symbol and
// "closed" are this device's alone.

import { $, el, toast } from "./core.js";
import { alertsState, openAlertTab } from "./alerts.js";
import { isPhone, onPaneChange, sidePane } from "./sidebar.js";

const DAYS = 14;
const OFF = "steps.off", SYMBOL = "steps.symbol";
const get = (k) => { try { return localStorage.getItem(k); } catch { return null; } };
const set = (k) => { try { localStorage.setItem(k, "1"); } catch { /* private window: for this page only */ } };

const state = { toChart: () => {}, first: "", open: true, symbol: false, node: null };

// startSteps shows the card to a new account; me is /api/auth/me's answer.
export function startSteps(me, { toChart }) {
  state.toChart = toChart;
  if (me.guest || get(OFF) || !(Date.now() - new Date(me.created) < DAYS * 86400e3)) return;
  state.symbol = get(SYMBOL) === "1";
  state.open = !isPhone(); // a phone gets the line; a touch opens it
  document.addEventListener("chart-symbol", onSymbol);
  document.addEventListener("alerts-read", paint);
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

function steps() {
  const a = alertsState();
  return [
    { done: state.symbol, label: "Kendi sembolünü aç", note: "Grafiğin sol üstündeki ada bas: XAUUSD, EURUSD, BTC…",
      go: () => $("#chart-symbol")?.click() },
    { done: a.count > 0, label: "Bir alarm kur", note: "Fiyat oraya gelince haber verir.", go: () => openAlertTab("list") },
    { done: a.reaches, label: a.telegram ? "Telegram'ı bağla" : "Bildirimi aç",
      note: a.telegram ? "Alarm sayfa kapalıyken de gelsin. İstersen bu cihazın bildirimini aç." : "Alarm sayfa kapalıyken de bu cihaza gelsin.",
      go: () => openAlertTab("notify") },
  ];
}

function stop() {
  set(OFF);
  document.removeEventListener("chart-symbol", onSymbol);
  document.removeEventListener("alerts-read", paint);
  state.node?.remove();
  state.node = null;
  state.off = true;
}

function paint() {
  if (state.off || !alertsState().read) return; // not before it is known what is done
  const list = steps(), done = list.filter((s) => s.done).length;
  if (done === list.length) {
    stop();
    toast("İlk adımlar tamam: alarmların artık sana ulaşıyor.");
    return;
  }
  const next = list.findIndex((s) => !s.done);
  const card = el("section", { id: "steps", class: "steps panel" + (state.open ? " open" : ""), "aria-label": "İlk adımlar" }, [
    el("header", {}, [
      el("button", { type: "button", class: "steps-head", "aria-expanded": String(state.open), onclick: () => { state.open = !state.open; paint(); } }, [
        el("b", { text: "İlk adımlar" }), el("span", { class: "muted", text: `${done}/${list.length}` })]),
      el("button", { type: "button", class: "ghost small steps-close", title: "Kapat, bir daha gösterme", "aria-label": "İlk adımları kapat", text: "×", onclick: stop }),
    ]),
    state.open ? el("ol", {}, list.map((s, i) => el("li", { class: s.done ? "done" : i === next ? "next" : "" }, [
      el("button", { type: "button", disabled: s.done ? "" : null, onclick: () => { if (isPhone()) state.open = false; if ($("#view-chart").hidden) state.toChart(); paint(); s.go(); } }, [
        el("i", { class: "steps-mark", "aria-hidden": "true", text: s.done ? "✓" : String(i + 1) }),
        el("span", {}, [el("span", { class: "steps-label", text: s.label }), s.done ? null : el("small", { class: "muted", text: s.note })]),
      ]),
    ]))) : null,
  ]);
  // Under a sheet on the phone there is no room for it.
  const home = !$("#view-home").hidden;
  card.hidden = !home && isPhone() && !!sidePane();
  state.node?.remove();
  if (home) $("#view-home").prepend(card); else $("#view-chart").append(card);
  state.node = card;
}
