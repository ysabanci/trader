// Price alerts on the chart: setting them, listing them, marking them on the
// chart, and telling the trader when one is met.
//
// The server does the watching (internal/alerts): an alert keeps working with
// this page closed and reaches the phone over Telegram, or as a notification
// on the browsers it was turned on in (sw.js). What happens here is the part
// that needs a screen.

import { $, el, refill, svg, api, reread, post, put, patch, del, toast, guard, onLive, css, placeMenu, price, ticker, undoable, claimTouch, FINGER, onPlot, quotes, marketQuote } from "./core.js";
import { menuOpen } from "./popmenu.js";
import { drawPart, tagBox, spread, between, HOLDS } from "./labels.js";
import { TOOLS } from "./tools.js";
import { onPane, setPane, togglePane, sidePane, setRailCount, sheetFull, isPhone } from "./sidebar.js";

// Tools an alert can sit on, by the shape of the condition they make.
const LEVEL_TOOLS = ["horizontal", "horizontalRay", "liquidity", "levelLine", "priceLabel"];
const LINE_TOOLS = ["trend", "ray", "extended", "infoLine", "arrow"];
const ZONE_TOOLS = ["rectangle", "fvg", "orderBlock", "breaker"];

export function canAlert(tool) {
  return LEVEL_TOOLS.includes(tool) || LINE_TOOLS.includes(tool) || ZONE_TOOLS.includes(tool);
}

const BELL = "M6 10a6 6 0 0112 0c0 5 2 6 2 6H4s2-1 2-6M10 20a2 2 0 004 0";

const state = {
  all: [],          // every alert of this account, newest first
  telegram: false,
  push: null,       // notifications: available, key to subscribe with, devices
  tg: null,         // where each kind of message goes (/api/telegram), admin only
  link: null,       // this account's Telegram: available, admin, linked, name
  linkURL: null,    // a t.me link handed out and not used yet
  levelCond: "cross", // what a new level alert waits for: a touch or a sweep
  levels: { sym: null, at: 0, list: [], loading: null }, // the symbol's levels as they stand
  ict: { data: null, watch: [], at: 0, loading: false, open: false }, // the account's ICT choice (/api/alerts/ict)
  ctx: null,       // what the chart hands over: symbol, layer, series, redraw
  scope: "symbol",  // the list shows this symbol's alerts, or all of them
  tab: readTab(),   // the pane's tab: the alerts, the automatic ones, where messages go
  pastOpen: false,  // the list's Geçmiş group is unfolded
  opened: new Set(), // rows whose note is shown whole
  help: new Set(),  // the automatic tab's sections whose "?" is open
  form: null,       // the alert form open: {box, update, inline, editing}
  gone: new Set(),  // deleted here, the server told a few seconds later (undoable)
  hits: [],         // the alert labels' parts painted this frame
  lines: [],        // the price alerts' lines painted this frame, to grab
  drag: null,       // {id, price, y0, moved, onLabel}: a line being moved
  hover: null,      // the alert under the pointer, drawn brighter
  cursor: false,    // this module set the stage's cursor
};

/* ── wiring ─────────────────────────────────────────────────────────── */

// attachAlerts connects the module to the chart. ctx supplies the chart's
// current symbol, its drawing layer and series, and a redraw.
export { bindPointer as bindAlerts };
export function attachAlerts(ctx) {
  state.ctx = ctx;
  onLive("alert", onFired);
  onLive("alerts", () => refresh());
  onLive("resync", () => refresh()); // alerts that fired while the stream was down
  onLive("telegram", (d) => {
    state.linkURL = null;
    state.ict.data = null; // whether ICT events can reach it changed
    toast(d?.linked ? `Telegram bağlandı${d.name ? ` · ${d.name}` : ""}` : "Telegram bağlantısı kaldırıldı");
    refresh();
  });
  $("#btn-alerts")?.addEventListener("click", () => openAlertList());
  onPane("alerts", (open) => { if (open) { renderList(); refresh(); } });
  onLive("quote", () => { paintDistances(); state.form?.update(); });
  refresh();
}

export const refresh = reread(async () => {
  try {
    const res = await api("/api/alerts");
    state.all = res?.alerts || [];
    state.telegram = !!res?.telegram;
    state.push = res?.push || null;
    state.link = res?.link || null;
    if (!device.checked) {
      device.checked = true;
      await checkDevice();
    }
    if (state.link?.linked) state.linkURL = null;
    // Only the admin, whose messages follow the service's chats, may see or
    // change where each kind goes; anyone else links a chat of their own.
    state.tg = state.link?.admin && state.telegram ? await api("/api/telegram").catch(() => state.tg) : null;
    state.read = true;
  } catch { /* the list stays as it was; the next event retries */ }
  updateBadge();
  state.ctx?.redraw();
  renderList();
  document.dispatchEvent(new CustomEvent("alerts-read"));
});

// alertsState is what the first steps (steps.js) ask of the alerts: how many
// there are, whether Telegram can be linked here, and whether a message
// reaches the person with the page closed.
export function alertsState() {
  const l = state.link;
  return { read: !!state.read, count: mine().length, telegram: !!l?.available,
    reaches: !!l?.linked || !!(l?.admin && state.telegram) || device.on };
}

// mine is the account's alerts as the page shows them: without those just
// deleted here, which the server still has for a few seconds.
const mine = () => state.all.filter((a) => !state.gone.has(a.id));

function forSymbol(sym) {
  return mine().filter((a) => a.symbol === sym);
}

// shown repaints whatever shows the alerts, after a change made here.
function shown() {
  updateBadge();
  state.ctx?.redraw();
  renderList();
}

// stopAlert switches an alert off; it stays in the list to be set again.
async function stopAlert(a) {
  await patch(`/api/alerts?id=${a.id}`, { active: false });
  toast("Alarm durduruldu — Alarmlar listesinden yeniden kurulur");
  await refresh();
}

// removeAlert deletes an alert at once, with a few seconds to take it back.
function removeAlert(a) {
  undoable({
    text: `Alarm silindi · ${subject(a)}`,
    apply: () => { state.gone.add(a.id); shown(); },
    revert: () => { state.gone.delete(a.id); shown(); },
    url: `/api/alerts?id=${a.id}`,
  });
}

// alertsSymbolChanged follows the chart to another instrument.
export function alertsSymbolChanged() {
  // A new alert being written in the list was for the symbol left behind.
  if (state.form?.inline && !state.form.editing) state.form = null;
  updateBadge();
  renderList();
}

function updateBadge() {
  const btn = $("#btn-alerts");
  if (!btn) return;
  const n = forSymbol(state.ctx?.symbol()).filter((a) => a.active).length;
  setRailCount("alerts", n);
  btn.classList.toggle("on", n > 0);
  btn.dataset.count = n ? String(n) : "";
  btn.title = n ? `${n} alarm kurulu · ⌥A: imleçteki fiyata alarm` : "Alarmlar · ⌥A: imleçteki fiyata alarm";
}

/* ── firing ─────────────────────────────────────────────────────────── */

function onFired(ev) {
  const text = ev.text || "";
  const [head, ...rest] = text.split("\n");
  toast(ev.test ? "Deneme bildirimi geldi ✓" : [head, rest[0]].filter(Boolean).join(" · "));
  chime();
  try {
    // With notifications on here, the server's push shows this one.
    if (!device.on && "Notification" in window && Notification.permission === "granted") {
      new Notification(head.replace(/^🔔\s*/, "") || "trader", { body: rest.join("\n"), tag: `alert-${ev.id || "test"}` });
    }
  } catch { /* notifications unavailable: the toast and the sound remain */ }
  if (!ev.test) refresh();
}

// chime is two soft notes, made on the spot rather than shipped as a file.
// Browsers keep audio locked until the page has been interacted with; until
// then this is silent, and the toast alone carries the news.
let audio = null;
export function chime() {
  try {
    audio = audio || new (window.AudioContext || window.webkitAudioContext)();
    const t = audio.currentTime;
    for (const [f, at] of [[880, 0], [1320, 0.13]]) {
      const o = audio.createOscillator(), g = audio.createGain();
      o.frequency.value = f;
      o.type = "sine";
      g.gain.setValueAtTime(0.0001, t + at);
      g.gain.exponentialRampToValueAtTime(0.12, t + at + 0.02);
      g.gain.exponentialRampToValueAtTime(0.0001, t + at + 0.35);
      o.connect(g).connect(audio.destination);
      o.start(t + at);
      o.stop(t + at + 0.4);
    }
  } catch { /* no audio: fine */ }
}

// askPermission asks for browser notifications on a click that set an alert —
// the one moment the question makes sense to whoever is asked.
function askPermission() {
  try {
    if ("Notification" in window && Notification.permission === "default") Notification.requestPermission();
  } catch { /* unsupported */ }
}

/* ── notifications on this device ───────────────────────────────────── */

// The server pushes an account's messages to the browsers it turned
// notifications on in (internal/server/push.go), and sw.js shows them, the
// page open or not. An iPhone allows it only to the app added to the home
// screen (iOS 16.4 and later).
const device = {
  checked: false,
  on: false, // this browser is one the account's messages reach
};

// pushOnHere reports whether this browser gets the account's notifications
// from the server, so the page need not show its own as well.
export const pushOnHere = () => device.on;

const pushable = () => "serviceWorker" in navigator && "PushManager" in window && "Notification" in window;

// inIPhoneBrowser: Safari on an iPhone or iPad, not the home-screen app —
// where notifications would work once added.
function inIPhoneBrowser() {
  const ios = /iPhone|iPad|iPod/.test(navigator.userAgent) || (navigator.platform === "MacIntel" && navigator.maxTouchPoints > 1);
  return ios && !(navigator.standalone || matchMedia("(display-mode: standalone)").matches);
}

async function deviceSub() {
  const reg = await navigator.serviceWorker.getRegistration("/");
  return reg ? reg.pushManager.getSubscription() : null;
}

// checkDevice asks the server whether this browser's subscription is one it
// sends to: the browser keeps it after signing out, when the server has
// dropped it.
async function checkDevice() {
  device.on = false;
  if (!state.push?.available || !pushable() || Notification.permission !== "granted") return;
  try {
    const sub = await deviceSub();
    if (sub) device.on = !!(await post("/api/push/here", { endpoint: sub.endpoint }))?.here;
  } catch { /* unknown: offered as off */ }
}

const keyBytes = (b64) => Uint8Array.from(atob(b64.replace(/-/g, "+").replace(/_/g, "/")), (c) => c.charCodeAt(0));
const sameBytes = (a, b) => {
  if (!a) return false;
  const x = new Uint8Array(a);
  return x.length === b.length && x.every((v, i) => v === b[i]);
};

async function turnOnHere() {
  if (!state.push?.key) throw new Error("Bildirimler bu sunucuda kapalı");
  // The worker installs alongside, but the permission is asked first, on
  // the tap itself: Safari grants it to nothing else.
  const registering = navigator.serviceWorker.register("/sw.js", { scope: "/", updateViaCache: "none" });
  registering.catch(() => {}); // awaited below; refused permission leaves it unread
  const perm = await Notification.requestPermission();
  if (perm !== "granted") throw new Error("Bildirim izni verilmedi — tarayıcının site ayarlarından açılabilir");
  const reg = await registering;
  await navigator.serviceWorker.ready;
  const key = keyBytes(state.push.key);
  try {
    await subscribeHere(reg, key);
  } catch (err) {
    if (err?.status !== 410) throw err;
    // Chrome's push service has refused a subscription it had just handed
    // out, twice in a row, and taken another made seconds later: one more,
    // after a pause, before the tap is reported as failed.
    await new Promise((r) => setTimeout(r, 2000));
    await subscribeHere(reg, key);
  }
  toast("Bildirimler bu cihazda açık — deneme gönderildi");
}

// subscribeHere registers this browser's subscription with the server and
// has a test sent to it.
async function subscribeHere(reg, key) {
  let sub = await reg.pushManager.getSubscription();
  // One made with another key (the server's was replaced) cannot be reused.
  if (sub && !sameBytes(sub.options?.applicationServerKey, key)) {
    await sub.unsubscribe();
    sub = null;
  }
  sub = sub || await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: key });
  await post("/api/push/subscribe", sub.toJSON());
  device.on = true;
  try {
    await post("/api/push/test", { endpoint: sub.endpoint });
  } catch (err) {
    // The push service no longer knows this subscription, and the server has
    // forgotten it. Kept here, the next try would offer the same one and be
    // refused the same way every time; dropped, it makes a new one.
    if (err?.status === 410) {
      device.on = false;
      await sub.unsubscribe().catch(() => {});
    }
    throw err;
  }
}

async function turnOffHere() {
  const sub = await deviceSub();
  if (sub) {
    await post("/api/push/unsubscribe", { endpoint: sub.endpoint });
    await sub.unsubscribe().catch(() => {});
  }
  device.on = false;
  toast("Bu cihaza bildirim artık gelmez");
}

// deviceStatus is the notifications line of the alerts pane.
function deviceStatus() {
  if (!state.push?.available) return null;
  if (!pushable()) {
    return inIPhoneBrowser()
      ? el("span", { class: "muted", text: "iPhone'da bildirim için: Paylaş → Ana Ekrana Ekle, sonra oradan aç" })
      : null;
  }
  if (device.on) {
    return el("span", { class: "alert-tg-link" }, [
      el("span", { class: "muted", text: "Bu cihaza bildirim açık" }),
      el("button", {
        class: "ghost small", type: "button", text: "Kapat", title: "Bu cihaz artık bildirim almaz",
        onclick: guard(async () => { await turnOffHere(); await refresh(); }),
      }),
    ]);
  }
  if (Notification.permission === "denied") {
    return el("span", { class: "muted", text: "Bildirim izni kapalı — tarayıcının site ayarlarından aç" });
  }
  return el("button", {
    class: "ghost small", type: "button", text: "Bu cihaza bildirim aç",
    title: "Alarmlar bu cihaza bildirim olarak da gelir, sayfa kapalıyken bile",
    onclick: guard(async () => { await turnOnHere(); await refresh(); }),
  });
}

// reachText says where an alert goes besides this page.
function reachText() {
  const tg = state.telegram, pushed = state.push?.devices > 0;
  if (tg && pushed) return "Telegram'a, bildirime ve bu sayfaya gelir";
  if (tg) return "Telegram'a ve bu sayfaya gelir";
  if (pushed) return "Bildirime ve bu sayfaya gelir";
  return "Telegram ya da bildirim açık değil — yalnız bu sayfada";
}

/* ── describing an alert ────────────────────────────────────────────── */

const COND = { up: "üstüne çıkarsa", down: "altına inerse", cross: "seviyesini keserse", enter: "bölgeye girerse", exit: "bölgeden çıkarsa" };
// The conditions to choose from, TradingView's: Crossing first, which fires
// whichever way the price comes; Crossing Up and Down only from below or
// from above. A zone takes Entering or Exiting.
const COND_CHOICES = {
  level: [["cross", "Keserse"], ["up", "Üstüne çıkarsa"], ["down", "Altına inerse"]],
  zone: [["enter", "Bölgeye girerse"], ["exit", "Bölgeden çıkarsa"]],
};
// condText is a condition after its subject: "Fiyat 48,000 üstüne çıkarsa",
// "Trend çizgisi kesilirse".
const condText = (kind, cond) => (kind === "line" && cond === "cross" ? "kesilirse" : COND[cond] || "");
const MODE = { once: "bir kez", every: "her seferinde" };
// The timeframes an alert can wait for a candle close on (store.CloseFrames).
const CLOSE = [["1m", "1 dk"], ["5m", "5 dk"], ["15m", "15 dk"], ["30m", "30 dk"], ["1h", "1 saatlik"], ["4h", "4 saatlik"], ["1d", "Günlük"]];
const closeName = (v) => CLOSE.find(([k]) => k === v)?.[1].toLocaleLowerCase("tr-TR") || v;
// The levels a level alert can follow (store.LevelKeys), in the pane's order.
const LEVELS = [
  ["pdh", "PDH"], ["pdl", "PDL"], ["pwh", "PWH"], ["pwl", "PWL"],
  ["asia_high", "Asya H"], ["asia_low", "Asya L"], ["london_high", "Londra H"], ["london_low", "Londra L"],
  ["dopen", "Gece yarısı açılışı"],
];
const levelLabel = (k) => LEVELS.find(([v]) => v === k)?.[1] || k;
// What a short name stands for, under it on its switch.
const LEVEL_HINT = { pdh: "dünün yükseği", pdl: "dünün düşüğü", pwh: "geçen haftanın yükseği", pwl: "geçen haftanın düşüğü" };

function subject(a) {
  const name = TOOLS[a.tool]?.name;
  switch (a.kind) {
    case "price": return `${name || "Fiyat"} ${price(a.price)}`;
    case "line": return name || "Çizgi";
    case "zone": {
      const [p, q] = a.points || [];
      return `${name || "Bölge"} ${price(Math.min(p.price, q.price))}–${price(Math.max(p.price, q.price))}`;
    }
    case "sweep": return "ChartGo süpürme";
    case "level": return levelLabel(a.level);
  }
  return a.kind;
}

// told is an alert in one line: what it is about and when it goes off.
function told(a) {
  if (a.kind === "sweep") return `${subject(a)} seviye süpürülünce`;
  if (a.kind === "level") return `${subject(a)} ${touched(a)}`;
  const what = subject(a), cond = condText(a.kind, a.cond);
  return `${what} ${cond}` + (a.close ? ` · ${closeName(a.close)} kapanışta` : "");
}
const touched = (a) => (a.cond === "sweep" ? "süpürüp dönünce" : "dokununca");

function when(iso) {
  const d = new Date(iso);
  const now = new Date();
  const sameDay = d.toDateString() === now.toDateString();
  const hm = d.toLocaleTimeString("tr-TR", { hour: "2-digit", minute: "2-digit" });
  return sameDay ? hm : `${d.toLocaleDateString("tr-TR", { day: "numeric", month: "short" })} ${hm}`;
}

/* ── setting an alert ───────────────────────────────────────────────── */

// openAlertDialog sets an alert on a drawing, or on a price when there is no
// drawing; given an alert, it edits that one. anchor is anything placeMenu
// can measure. inline puts the form at the top of the pane's list, where it
// was asked for, instead of a popover over it.
export function openAlertDialog({ symbol, drawing = null, space = "", at = null, anchor, alert = null, inline = false }) {
  const layer = state.ctx.layer();
  const editing = !!alert;
  if (editing) symbol = alert.symbol;
  const tool = editing ? alert.tool : drawing?.tool;
  const kind = editing ? alert.kind
    : !drawing ? "price" : ZONE_TOOLS.includes(tool) ? "zone" : LINE_TOOLS.includes(tool) ? "line" : "price";
  const isZone = kind === "zone";
  // Only a free price alert has a price to type: one on a drawing goes where
  // the drawing goes.
  const typed = editing ? movable(alert) : !drawing;
  const fmt = state.ctx.price || price;
  // A new price alert opens at the level under the pointer (⌥A, a right
  // click) or the one last clicked on the chart, never at the price now,
  // where it would go off at once; with neither, the field is empty and its
  // placeholder says the price now.
  const clicked = !editing && !drawing && at == null && symbol === state.ctx.symbol() ? state.ctx.clickedPrice?.() : null;
  let level = editing ? alert.price : at ?? drawing?.points?.[0]?.price ?? clicked ?? null;
  const shape = editing ? alert : { kind, tool, price: level, points: drawing?.points };

  const form = {
    cond: alert?.cond || (isZone ? "enter" : "cross"),
    mode: alert?.mode || "once",
    close: alert?.close || "",
    days: alert?.expires ? "keep" : 0,
  };
  const days = [[0, "Süresiz"], [1, "1 gün"], [7, "1 hafta"], [30, "1 ay"]];
  if (form.days === "keep") days.unshift(["keep", `bitiş ${when(alert.expires)}`]);

  const hint = typed ? el("div", { class: "alert-hint muted" }) : null;
  const sum = el("p", { class: "alert-sum" });
  // sentence is the alert in one line, as it will be set: what, which way,
  // how often, how long and where it goes.
  const sentence = () => {
    const now = nowPrice(symbol);
    const lv = typed ? level : kind === "line" ? levelOf(shape) : kind === "price" ? level : null;
    let cond = condText(kind, form.cond);
    // Crossing fires whichever way the price comes; one that fires once
    // crosses the way the price has to go to reach it.
    if (form.cond === "cross" && form.mode === "once" && lv > 0 && now) cond = lv >= now ? COND.up : COND.down;
    const what = typed ? `${ticker(symbol)} ${lv > 0 ? fmt(lv) : "…"} ${cond}` : `${ticker(symbol)} · ${subject(shape)} ${cond}`;
    return [
      what,
      form.close ? `${closeName(form.close)} mum kapanışıyla` : null,
      MODE[form.mode],
      form.days === "keep" ? `bitiş ${when(alert.expires)}` : form.days ? `${days.find(([v]) => v === form.days)?.[1]} boyunca` : "süresiz",
      reachShort(),
    ].filter(Boolean).join(" · ");
  };
  const update = () => {
    if (hint) {
      const now = nowPrice(symbol);
      hint.textContent = level > 0 && now ? `şu andan ${distanceText(level, now)}` : "Grafikte bir seviyeye tıkla ya da fiyatı yaz";
    }
    sum.textContent = sentence();
  };

  const chips = (key, options) => el("div", { class: "tf-chips" }, options.map(([v, label]) => el("button", {
    type: "button", class: "tf-chip" + (form[key] === v ? " on" : ""), text: label,
    onclick: (ev) => {
      form[key] = v;
      ev.currentTarget.parentElement.querySelectorAll(".tf-chip").forEach((b) => b.classList.remove("on"));
      ev.currentTarget.classList.add("on");
      update();
    },
  })));

  const current = nowPrice(symbol);
  const priceInput = typed ? el("input", {
    type: "number", step: "any", inputmode: "decimal", value: level > 0 ? String(+level.toPrecision(8)) : "",
    placeholder: current ? `şu an ${fmt(current)}` : "Fiyat", "aria-label": "Fiyat",
    class: "alert-price", oninput: (ev) => { level = Number(ev.target.value); update(); },
  }) : null;
  const note = el("input", { type: "text", class: "alert-note", maxlength: "200", value: alert?.note || "", placeholder: "Not (isteğe bağlı)" });

  const close = () => {
    state.form = null;
    if (inline) renderList();
    else popover().hidden = true;
  };
  const submit = guard(async () => {
    if (editing) {
      if (typed && !(level > 0)) throw new Error("Geçerli bir fiyat gir");
      // Saving sets a stopped or spent alert going again, as on TradingView.
      const body = { cond: form.cond, mode: form.mode, close: form.close, note: note.value.trim(), active: true };
      if (typed) body.price = level;
      if (form.days === 0 && alert.expires) body.noExpiry = true;
      if (form.days > 0) body.expires = new Date(Date.now() + form.days * 864e5).toISOString();
      await patch(`/api/alerts?id=${alert.id}`, body);
      close();
      toast(alert.active ? "Alarm güncellendi" : "Alarm güncellendi ve yeniden kuruldu");
      await refresh();
      return;
    }
    const body = { symbol, mode: form.mode, note: note.value.trim() };
    if (form.close) body.close = form.close;
    if (form.days) body.expires = new Date(Date.now() + form.days * 864e5).toISOString();
    if (drawing) {
      Object.assign(body, { drawingId: drawing.id, space, cond: form.cond });
    } else {
      if (!(level > 0)) throw new Error("Geçerli bir fiyat gir");
      Object.assign(body, { kind: "price", price: level, cond: form.cond });
    }
    askPermission();
    await post("/api/alerts", body);
    close();
    toast(`Alarm kuruldu${state.telegram ? " · Telegram'a da gelecek" : state.push?.devices ? " · bildirim olarak da gelecek" : ""}`);
    await refresh();
  });

  const conds = isZone ? COND_CHOICES.zone : COND_CHOICES.level;
  const actions = editing ? [
    el("button", { class: "ghost small danger", type: "button", text: "Sil", onclick: () => { close(); removeAlert(alert); } }),
    alert.active ? el("button", { class: "ghost small", type: "button", text: "Durdur", onclick: guard(async () => { close(); await stopAlert(alert); }) }) : null,
    el("button", { class: "primary small", type: "button", text: alert.active ? "Kaydet" : "Kaydet ve kur", onclick: submit }),
  ] : [el("button", { class: "primary small", type: "button", text: "Kur", onclick: submit })];

  // The condition and the trigger are the advanced part: the direction comes
  // from the price, and the sentence above Kur says it. Open when an edited
  // alert has either set.
  const advanced = editing && (form.cond !== (isZone ? "enter" : "cross") || !!form.close);
  const content = [
    el("div", { class: "pop-head" }, [
      el("span", { text: `${editing ? "Alarmı düzenle" : "Alarm"} · ${ticker(symbol)}` }),
      el("button", { class: "ghost small", type: "button", text: "✕", "aria-label": "Kapat", onclick: close }),
    ]),
    el("div", { class: "style-grid alert-form" }, [
      el("span", { text: typed ? "Fiyat" : isZone ? "Bölge" : "Çizim" }),
      typed ? el("div", { class: "alert-price-box" }, [priceInput, hint]) : el("span", { class: "alert-subject", text: subject(shape) }),
      el("span", { text: "Tekrar" }),
      chips("mode", [["once", "Bir kez"], ["every", "Her seferinde"]]),
      el("span", { text: "Süre" }),
      chips("days", days),
      el("span", { text: "Not" }),
      note,
    ]),
    el("details", { class: "alert-adv", open: advanced ? "" : null }, [
      el("summary", { text: "Gelişmiş: koşul ve tetik" }),
      el("div", { class: "style-grid alert-form" }, [
        el("span", { text: "Koşul" }),
        el("select", {
          class: "alert-cond", "aria-label": "Koşul",
          title: isZone
            ? "Bölgeye girerse: fiyat dışarıdan bölgeye girince. Bölgeden çıkarsa: içeriden dışarı çıkınca."
            : "Keserse: fiyat seviyeyi hangi yönden geçerse geçsin. Üstüne çıkarsa yalnız aşağıdan yukarı, altına inerse yalnız yukarıdan aşağı geçince çalar.",
          onchange: (ev) => { form.cond = ev.target.value; update(); },
        }, conds.map(([v, label]) => el("option", { value: v, text: label, selected: form.cond === v ? "" : null }))),
        el("span", { text: "Tetik" }),
        el("select", {
          class: "alert-close", "aria-label": "Tetik",
          title: "Dokununca: fiyat seviyeye gelince. Kapanış: o periyodun mumu seviyenin ötesinde kapanınca.",
          onchange: (ev) => { form.close = ev.target.value; update(); },
        }, [
          el("option", { value: "", text: "Dokununca" }),
          ...CLOSE.map(([v, label]) => el("option", { value: v, text: `${label} mum kapanışı`, selected: form.close === v ? "" : null })),
        ]),
      ]),
    ]),
    sum,
    el("div", { class: "alert-foot" }, [el("span", { class: "alert-foot-acts" }, actions)]),
  ];

  let box;
  if (inline) {
    const pop = $("#alert-pop");
    if (pop) pop.hidden = true;
    box = el("div", { class: "alert-inline" }, content);
    state.form = { box, update, inline: true, editing };
    pickTab("list");
    // On a phone the form needs the sheet's whole height.
    sheetFull(true);
    box.scrollIntoView?.({ block: "nearest" });
  } else {
    box = popover();
    box.dataset.mode = "dialog";
    box.replaceChildren(...content);
    placeMenu(box, anchor, 2);
    state.form = { box, update, inline: false, editing };
  }
  update();
  (priceInput || note).focus();
  const onKey = (e) => { if (e.key === "Enter") submit(); if (e.key === "Escape") close(); e.stopPropagation(); };
  box.querySelectorAll("input").forEach((i) => i.addEventListener("keydown", onKey));
  layer?.redraw();
}

// reachShort is where an alert goes, for the form's sentence.
function reachShort() {
  const to = [state.telegram && "Telegram", state.push?.devices > 0 && "bildirim"].filter(Boolean);
  return to.length ? `${to.join(" + ")} + bu sayfa` : "yalnız bu sayfa";
}

/* ── the list ───────────────────────────────────────────────────────── */

function popover() {
  let pop = $("#alert-pop");
  if (!pop) {
    pop = el("div", { id: "alert-pop", class: "popover alert-pop", hidden: "" });
    document.body.append(pop);
    // Clicking outside closes it, as the other chart popovers do.
    document.addEventListener("pointerdown", (ev) => {
      if (!pop.hidden && !pop.contains(ev.target) && !ev.target.closest?.("#btn-alerts, .draw-ctx")) pop.hidden = true;
    }, true);
  }
  return pop;
}

// The list is the side panel's Alarmlar pane; the bell opens and closes it. A
// phone's bell is the open chart's, so it opens on that symbol's.
export function openAlertList() {
  if (isPhone()) state.scope = "symbol";
  togglePane("alerts");
}

// openAlertTab opens the pane on one of its tabs, on every symbol's with all.
export function openAlertTab(tab, all = false) {
  if (all) state.scope = "all";
  pickTab(tab);
  setPane("alerts");
}

// The pane's three jobs, a tab each: the alerts themselves; the ones set by a
// switch (levels, sweeps, ICT events); and where the messages go. The tab
// last used is the one that opens.
const TABS = [["list", "Alarmlar"], ["auto", "Otomatik"], ["notify", "Bildirimler"]];
const TAB_KEY = "alerts.tab";
function readTab() {
  try { return localStorage.getItem(TAB_KEY) || "list"; } catch { return "list"; }
}
function pickTab(tab) {
  state.tab = tab;
  try { localStorage.setItem(TAB_KEY, tab); } catch { /* the tab is still picked for this page */ }
  renderList();
}

// The price an alert's symbol trades at now: the chart's own for its symbol,
// the live quotes' for any other.
function nowPrice(sym) {
  if (sym === state.ctx?.symbol()) {
    const p = Number(state.ctx.lastPrice?.());
    if (p > 0) return p;
  }
  const q = Number(marketQuote(sym)?.price);
  return q > 0 ? q : null;
}

// levelNow is the level an alert waits at, where it has one now.
function levelNow(a) {
  if (a.kind === "level") {
    return state.levels.sym === a.symbol ? state.levels.list.find((l) => l.kind === a.level)?.price || null : null;
  }
  return editable(a) ? levelOf(a) || null : null;
}

// distance says how far the level is from the price, and which way: ▲ when
// the price has to rise to it.
function distance(a) {
  const lv = levelNow(a), p = nowPrice(a.symbol);
  return lv > 0 && p ? distanceText(lv, p) : "";
}
function distanceText(lv, p) {
  const d = ((lv - p) / p) * 100;
  const abs = Math.abs(d);
  return `${d >= 0 ? "▲" : "▼"} ${abs.toFixed(abs < 1 ? 2 : 1)}%`;
}

// paintDistances follows the live prices in the open list without drawing
// it again.
function paintDistances() {
  if (sidePane() !== "alerts" || state.tab !== "list") return;
  for (const s of document.querySelectorAll("#sp-alerts [data-dist]")) {
    const a = byId(s.dataset.dist);
    if (a) s.textContent = distance(a);
  }
}

// status is the alert's state in words, beside the dot that colours it.
function status(a) {
  if (a.active) return "aktif";
  return a.triggered ? `çaldı · ${when(a.triggered)}` : "durdu";
}

function renderList() {
  const pop = $("#sp-alerts");
  if (!pop || sidePane() !== "alerts") return;
  if (!TABS.some(([v]) => v === state.tab)) state.tab = "list";
  const sym = state.ctx.symbol();
  const add = el("button", { type: "button", class: "primary small alert-add", text: "+ Fiyat alarmı",
    onclick: () => openAlertDialog({ symbol: sym, anchor: add, inline: true }) });
  const body = state.tab === "auto" ? autoTab(sym) : state.tab === "notify" ? notifyTab() : listTab(sym);
  refill(pop,
    el("div", { class: "pop-head" }, [el("span", { text: "Alarmlar" }), add]),
    warnStrip(),
    el("div", { class: "alert-tabs", role: "tablist" }, TABS.map(([v, label]) => el("button", {
      type: "button", role: "tab", class: "alert-tab" + (state.tab === v ? " on" : ""), text: label,
      "aria-selected": String(state.tab === v), "data-alert-tab": v,
      onclick: () => pickTab(v),
    }))),
    el("div", { class: "alert-body", role: "tabpanel" }, body),
  );
}

// warnStrip heads the pane when an alert would reach no one: no Telegram, no
// device with notifications, so only a page left open hears it. Where the
// browser can still be asked, the strip asks.
function warnStrip() {
  if (state.telegram || state.push?.devices > 0 || device.on) return null;
  const strip = (text, action = null) => el("div", { class: "alert-warn", role: "status" }, [el("span", { text }), action]);
  const lead = "Alarmlar şu an yalnız bu sayfa açıkken gelir.";
  if (state.push?.available && pushable()) {
    if (Notification.permission === "denied") {
      return strip(`${lead} Tarayıcı bildirimleri engelliyor: adres çubuğundaki site ayarlarından Bildirimler → İzin ver.`);
    }
    return strip(lead, el("button", {
      type: "button", class: "small", text: "İzin ver",
      title: "Bu cihaza bildirim açar; alarmlar sayfa kapalıyken de gelir",
      onclick: guard(async () => { await turnOnHere(); await refresh(); }),
    }));
  }
  if (state.push?.available && inIPhoneBrowser()) return strip(`${lead} iPhone'da bildirim için: Paylaş → Ana Ekrana Ekle, sonra oradan aç.`);
  return strip(lead, el("button", { type: "button", class: "small", text: "Bildirimler", onclick: () => pickTab("notify") }));
}

// listTab is the alerts, the armed ones first and the rest folded under
// Geçmiş.
function listTab(sym) {
  const items = (state.scope === "symbol" ? forSymbol(sym) : mine()).filter((a) => a.kind !== "sweep" || state.scope === "all");
  const armed = items.filter((a) => a.active), past = items.filter((a) => !a.active);
  const scope = el("div", { class: "alert-scope tf-chips" }, [["symbol", sym ? ticker(sym) : "Bu sembol"], ["all", "Hepsi"]].map(([v, label]) => el("button", {
    type: "button", class: "tf-chip" + (state.scope === v ? " on" : ""), text: label,
    onclick: () => { state.scope = v; renderList(); },
  })));
  if (!items.length) {
    return [state.form?.inline ? state.form.box : null, scope, el("div", { class: "muted alert-empty", text: "Alarm yok. + Fiyat alarmı ile kur; grafikte çizime sağ tıkla → Alarm kur, ya da imleç bir fiyattayken ⌥A." })];
  }

  const row = (a) => {
    const open = state.opened.has(a.id);
    const fold = a.note ? () => { open ? state.opened.delete(a.id) : state.opened.add(a.id); renderList(); } : null;
    return el("div", { class: "alert-row" + (a.active ? "" : " off") + (open ? " open" : "") }, [
      el("span", { class: "alert-dot" + (a.active ? " on" : a.triggered ? " fired" : ""), "aria-hidden": "true" }),
      el("div", {
        class: "alert-text" + (fold ? " foldable" : ""),
        role: fold ? "button" : null, tabindex: fold ? "0" : null, "aria-expanded": fold ? String(open) : null,
        title: fold ? (open ? "Notu kısalt" : "Notun tamamı") : null,
        onclick: fold, onkeydown: fold ? (ev) => { if (ev.key === "Enter" || ev.key === " ") { ev.preventDefault(); fold(); } } : null,
      }, [
        el("div", { class: "alert-main" }, [
          el("span", { class: "alert-what", text: `${state.scope === "all" ? ticker(a.symbol) + " · " : ""}${told(a)}` }),
          el("span", { class: "alert-dist", "data-dist": a.id, title: "Şu anki fiyattan uzaklık: ▲ fiyat yükselip gelecek, ▼ düşüp gelecek", text: distance(a) }),
        ]),
        el("div", { class: "alert-meta", text: [
          a.active ? null : status(a), // the armed ones stand under "Aktif"
          a.kind === "level" && a.mode === "every" ? "her yeni seviyede" : MODE[a.mode],
          a.active && a.triggered ? `son ${when(a.triggered)}` : null,
          a.expires && a.active ? `bitiş ${when(a.expires)}` : null,
        ].filter(Boolean).join(" · ") }),
        a.note ? el("div", { class: "alert-note-text", text: a.note }) : null,
      ]),
      editable(a) ? el("button", {
        type: "button", class: "dl-btn alert-edit", title: "Düzenle", "aria-label": "Düzenle",
        onclick: (ev) => openAlertDialog({ alert: a, anchor: ev.currentTarget.closest(".alert-row"), inline: true }),
      }, svg("M4 20h4L19 9l-4-4L4 16v4zM14 6l4 4")) : null,
      el("button", {
        type: "button", class: "dl-btn" + (a.active ? " on" : ""), title: a.active ? "Durdur" : "Yeniden kur",
        onclick: guard(async () => { await patch(`/api/alerts?id=${a.id}`, { active: !a.active }); await refresh(); }),
      }, svg(a.active ? "M8 5v14M16 5v14" : "M7 4l13 8-13 8z")),
      el("button", {
        type: "button", class: "dl-btn", title: "Sil",
        onclick: () => removeAlert(a),
      }, svg("M6 6l12 12M18 6L6 18")),
    ]);
  };

  return [
    state.form?.inline ? state.form.box : null,
    scope,
    el("div", { class: "alert-group-head", text: `Aktif (${armed.length})` }),
    ...(armed.length ? armed.map(row) : [el("div", { class: "muted alert-empty", text: "Kurulu alarm yok." })]),
    past.length ? el("details", {
      class: "alert-past", open: state.pastOpen ? "" : null,
      ontoggle: (ev) => { state.pastOpen = ev.currentTarget.open; },
    }, [el("summary", { class: "alert-group-head", text: `Geçmiş (${past.length})` }), ...past.map(row)]) : null,
  ];
}

// The automatic tab's sections each carry a "?": a tap opens what its terms
// mean, where a touch screen shows no tooltip.
const HELP = {
  sweep: "Süpürme: fiyatın bir seviyeyi kısa süreliğine aşıp geri dönmesi; oradaki stoplar alınmıştır. Kutu işaretliyse bu sembolün dünkü ve geçen haftaki yüksek/düşüğünden ya da son Asya seansının yüksek/düşüğünden biri süpürülünce haber gelir.",
  levels: "PDH / PDL: dünün yükseği ve düşüğü. PWH / PWL: geçen haftanınki. Asya ve Londra: o seansın yükseği (H) ve düşüğü (L). Gece yarısı açılışı: New York 00:00 fiyatı. Dokununca: fiyat seviyeye gelince çalar. Süpürüp dönünce: seviyenin ötesine geçip 15 dakikalık mumla geri kapanınca. Alarm her gün yeni seviyeye kendisi geçer.",
  ict: "MSS: likidite alındıktan sonra kısa vadeli swing'in güçlü bir mumla kırılması (piyasa yapısı kırılımı). CISD: fiyatı son tepeye (dibe) taşıyan mum dizisinin açılışının ötesinde kapanış; yön değişiminin ilk işareti. SMT: BTC ile ETH'den biri yeni tepe (dip) yapar, öteki yapmaz. CRT: bir mum öncekinin tepesini (dibini) süpürüp içeride kapanır. Killzone: işlemlerin yoğunlaştığı seans saatleri; seçersen olaylar yalnız o saatlerde gelir. Bu alarmlar Telegram'a ve bildirime gelir.",
};

function section(id, title, ...rest) {
  const open = state.help.has(id);
  return el("div", { class: "alert-sec" }, [
    el("div", { class: "alert-sec-head" }, [
      el("span", { class: "alert-sec-title", text: title }),
      el("button", {
        type: "button", class: "alert-q" + (open ? " on" : ""), text: "?", title: "Ne demek?", "aria-label": `${title}: ne demek?`,
        "aria-expanded": String(open),
        onclick: () => { open ? state.help.delete(id) : state.help.add(id); renderList(); },
      }),
    ]),
    open ? el("p", { class: "alert-help", text: HELP[id] }) : null,
    ...rest,
  ]);
}

// autoTab is what a switch sets: a sweep alert, the level alerts and the
// account's ICT events.
function autoTab(sym) {
  const sweep = forSymbol(sym).find((a) => a.kind === "sweep");
  return [
    section("sweep", "Süpürme", el("label", { class: "alert-sweep" }, [
      el("input", {
        type: "checkbox", checked: sweep?.active ? "" : null,
        onchange: guard(async (ev) => {
          if (ev.target.checked) {
            askPermission();
            if (sweep) await patch(`/api/alerts?id=${sweep.id}`, { active: true });
            else await post("/api/alerts", { symbol: sym, kind: "sweep", mode: "every" });
          } else if (sweep) {
            await del(`/api/alerts?id=${sweep.id}`);
          }
          await refresh();
        }),
      }),
      el("span", { text: `${ticker(sym)}: PDH/PDL, Asya ve hafta seviyeleri süpürülünce haber ver` }),
    ])),
    section("levels", "Seviye alarmları", levelSwitches(sym)),
    section("ict", "ICT alarmları", ictSection()),
  ];
}

// notifyTab is where the messages go: this device, Telegram, the test, and
// the admin's table of which go where.
function notifyTab() {
  const here = deviceStatus();
  return [
    // Where an alert goes, unless the strip above already says it goes
    // nowhere.
    warnStrip() ? null : el("p", { class: "alert-reach muted", text: reachText() }),
    here ? el("div", { class: "alert-device" }, [here]) : null,
    el("div", { class: "alert-foot" }, [
      telegramStatus(),
      el("button", {
        class: "ghost small", type: "button", text: "Deneme bildirimi",
        onclick: guard(async () => {
          askPermission();
          const r = await post("/api/alerts/test", {});
          const to = [r?.telegram && (r.group ? "Telegram'da sana ve gruba" : "Telegram'a"), r?.push && "bildirim olarak"].filter(Boolean);
          toast(to.length ? `Deneme ${to.join(" ve ")} gönderildi` : "Bu sayfaya gönderildi; Telegram ya da bildirim açık değil");
        }),
      }),
    ]),
    weeklySwitch(),
    state.tg ? telegramRoutes() : null,
  ];
}

// weeklySwitch is for an account with a chat of its own: whether it is told on
// Sunday how its week went. The admin's is a row of the table.
function weeklySwitch() {
  const l = state.link;
  if (!l?.linked || l.admin) return null;
  return el("label", { class: "alert-sweep" }, [
    el("input", { type: "checkbox", checked: l.weekly ? "" : null, onchange: guard(async (ev) => {
      try { state.link = { ...state.link, ...await put("/api/telegram/weekly", { on: ev.target.checked }) }; } finally { renderList(); }
    }) }),
    el("span", { text: "Haftalık özet: pazar 20:00'de o haftanın işlemleri" }),
  ]);
}

// levelSwitches sets an alert on one of the symbol's levels in one click. The
// alert follows the level as the day or week turns, so it is set once, not
// every morning; clicking a lit switch removes it.
function levelSwitches(sym) {
  const lv = state.levels;
  if (lv.sym !== sym || Date.now() - lv.at > 60e3) loadLevels(sym);
  const mine = forSymbol(sym).filter((a) => a.kind === "level" && a.active);
  const now = new Map(lv.sym === sym ? lv.list.map((l) => [l.kind, l]) : []);
  return el("div", { class: "alert-levels" }, [
    el("div", { class: "alert-levels-head" }, [
      el("span", { class: "muted", text: "Çalsın:" }),
      el("div", { class: "tf-chips" }, [["cross", "Dokununca"], ["sweep", "Süpürüp dönünce"]].map(([v, label]) => el("button", {
        type: "button", class: "tf-chip" + (state.levelCond === v ? " on" : ""), text: label,
        title: v === "sweep" ? "Seviyenin ötesine geçip geri kapanınca (15 dk mumla)" : "Fiyat seviyeye gelince",
        onclick: () => { state.levelCond = v; renderList(); },
      }))),
    ]),
    el("div", { class: "tf-chips lv-chips" }, LEVELS.map(([key, label]) => {
      const on = mine.find((a) => a.level === key);
      const l = now.get(key);
      const cannot = !on && key === "dopen" && state.levelCond === "sweep";
      // Two lines, for a touch screen that shows no tip: the name, then what
      // it is and where it stands.
      const sub = [LEVEL_HINT[key], l ? price(l.price) : "henüz yok"].filter(Boolean).join(" · ");
      return el("button", {
        type: "button", class: "tf-chip lv-chip" + (on ? " on" : ""), "data-level": key,
        disabled: cannot ? "" : null,
        title: [
          l ? `Şu an ${price(l.price)}` : "Bugün henüz oluşmadı",
          l?.swept ? "süpürüldü" : null,
          cannot ? "Açılış süpürülmez; Dokununca ile kur"
            : on ? `Kurulu: ${touched(on)} · tıkla, kaldır` : "Tıkla, kur · her gün yeni seviyeye geçer",
        ].filter(Boolean).join(" · "),
        onclick: guard(async () => {
          if (on) {
            await del(`/api/alerts?id=${on.id}`);
          } else {
            askPermission();
            await post("/api/alerts", { symbol: sym, kind: "level", level: key, cond: state.levelCond, mode: "every" });
          }
          await refresh();
        }),
      }, [el("b", { text: label }), el("small", { text: sub })]);
    })),
  ]);
}

const ICT_KINDS = [["mss", "MSS"], ["cisd", "CISD"], ["smt", "SMT"], ["crt", "CRT"]];

// ictSection is the account's choice of ICT events for Telegram: which of its
// watched symbols, on which timeframes, which events, and optionally only in
// some killzones. Folded to one line of what is on; each click is saved.
function ictSection() {
  const st = state.ict;
  if (!st.data) {
    if (!st.loading && Date.now() - st.at > 5e3) loadICT();
    return el("div", { class: "alert-ict" }, [el("span", { class: "muted", text: "Yükleniyor…" })]);
  }
  const d = st.data;
  const p = d.prefs;
  const save = guard(async (next) => {
    const r = await put("/api/alerts/ict", next);
    st.data = { ...d, prefs: r.prefs, chosen: true };
    renderList();
  });
  const toggle = (list, v) => (list.includes(v) ? list.filter((x) => x !== v) : [...list, v]);
  const chip = (label, on, onclick) => el("button", { type: "button", class: "tf-chip" + (on ? " on" : ""), text: label, onclick });
  const symbols = [...new Set([...st.watch, ...p.symbols])];
  const kindsOn = p.kinds.length ? p.kinds : ICT_KINDS.map(([k]) => k);
  const summary = p.symbols.length && p.frames.length
    ? [p.symbols.map(ticker).join(", "), p.frames.join(" "),
      p.kinds.length ? p.kinds.map((k) => k.toUpperCase()).join(" ") : "tüm olaylar",
      p.zones.length ? p.zones.join(", ") : null].filter(Boolean).join(" · ")
    : "kapalı";
  return el("details", { class: "alert-ict", open: st.open ? "" : null, ontoggle: (ev) => { st.open = ev.currentTarget.open; } }, [
    el("summary", {}, [el("span", { text: "Seçim" }), el("span", { class: "muted alert-ict-sum", text: summary })]),
    el("div", { class: "alert-ict-body" }, [
      d.phone ? null : el("div", { class: "muted", text: "Telegram ya da bildirim açık değil — ICT alarmları yalnız oralara gelir." }),
      el("span", { class: "muted", text: `Semboller · izleme listen, en fazla ${d.max}` }),
      el("div", { class: "tf-chips" }, symbols.length ? symbols.map((s) => chip(ticker(s), p.symbols.includes(s), () => {
        if (!p.symbols.includes(s) && p.symbols.length >= d.max) return toast(`En fazla ${d.max} sembol`);
        save({ ...p, symbols: toggle(p.symbols, s) });
      })) : [el("span", { class: "muted", text: "İzleme listen boş" })]),
      el("span", { class: "muted", text: "Periyot" }),
      el("div", { class: "tf-chips" }, d.frames.map((f) => chip(f, p.frames.includes(f), () => save({ ...p, frames: toggle(p.frames, f) })))),
      el("span", { class: "muted", text: "Olaylar" }),
      el("div", { class: "tf-chips" }, ICT_KINDS.map(([k, label]) => chip(label, kindsOn.includes(k), () => {
        const next = toggle(kindsOn, k);
        if (!next.length) return toast("En az bir olay seç");
        save({ ...p, kinds: next.length === ICT_KINDS.length ? [] : next });
      }))),
      el("span", { class: "muted", text: "Killzone · seçmezsen her saat" }),
      el("div", { class: "tf-chips" }, d.zones.map((z) => chip(z, p.zones.includes(z), () => save({ ...p, zones: toggle(p.zones, z) })))),
    ]),
  ]);
}

async function loadICT() {
  const st = state.ict;
  st.loading = true;
  try {
    const [data, watch] = await Promise.all([api("/api/alerts/ict"), api("/api/watchlist").catch(() => [])]);
    st.data = data;
    st.watch = (watch || []).map((w) => w.symbol).filter(Boolean);
  } catch { /* shown as loading; asked again in a few seconds */ }
  st.loading = false;
  st.at = Date.now();
  renderList();
}

async function loadLevels(sym) {
  if (state.levels.loading === sym) return;
  state.levels.loading = sym;
  let list = [];
  try {
    list = (await api(`/api/alerts/levels?symbol=${encodeURIComponent(sym)}`))?.levels || [];
  } catch { /* the switches still work; only the prices in their titles are missing */ }
  state.levels = { sym, at: Date.now(), list, loading: null };
  if (state.ctx?.symbol() === sym) renderList();
}

// telegramStatus says where this account's messages go. The admin's follow
// the table above. Anyone else links a chat of their own: the button opens the
// bot with a one-time code, and the page hears back (a "telegram" event) once
// Start is pressed there.
function telegramStatus() {
  const l = state.link;
  if (!l?.available) return el("span", { class: "muted", text: "Telegram bu sunucuda kurulu değil" });
  if (l.admin) return el("span", { class: "muted", text: state.telegram ? "Telegram bağlı" : "Telegram bağlı değil" });
  if (l.linked) {
    return el("span", { class: "alert-tg-link" }, [
      el("span", { class: "muted", text: `Telegram: ${l.name || "bağlı"}` }),
      el("button", {
        class: "ghost small", type: "button", text: "Ayır", title: "Bu hesabın bildirimleri artık Telegram'a gitmez",
        onclick: guard(async () => {
          await del("/api/telegram/link");
          await refresh();
        }),
      }),
    ]);
  }
  if (state.linkURL) {
    // Shown as a link too: a popup blocker may have stopped the new tab, and
    // on a phone the link opens the Telegram app.
    return el("span", { class: "alert-tg-link" }, [
      el("a", { href: state.linkURL, target: "_blank", rel: "noopener", text: "Telegram'da aç" }),
      el("span", { class: "muted", text: "→ Başlat'a bas (10 dk)" }),
    ]);
  }
  return el("button", {
    class: "ghost small", type: "button", text: "Telegram'ı bağla",
    title: "Telegram'da botu açar; Başlat'a basınca bu hesabın alarmları oraya da gelir",
    onclick: guard(async () => {
      // The tab is opened before the request: opened after it, a popup
      // blocker takes it for one the page opened on its own.
      const win = window.open("", "_blank");
      let r;
      try {
        r = await post("/api/telegram/link", {});
      } catch (err) {
        win?.close();
        throw err;
      }
      state.linkURL = r.url;
      if (win) {
        win.opener = null;
        win.location.href = r.url;
      }
      renderList();
    }),
  });
}

// The kinds of Telegram message, in the server's order (notify.Kinds).
const TG_KINDS = [
  ["alert", "Fiyat ve çizim alarmları"],
  ["sweep", "Süpürme alarmları"],
  ["ict", "ICT olayları (MSS, CISD, SMT, CRT)"],
  ["liq", "BTC likidasyon bölgeleri"],
  ["demo", "Demo hesap: dolan emir, SL, TP, geçti ya da kaldı"],
  ["week", "Haftalık özet (pazar 20:00)"],
  ["news", "Haber uyarıları"],
  ["security", "Giriş ve güvenlik"],
  ["system", "Sunucu: disk doluluğu, Sistem ekranındaki hatalar"],
];

// telegramRoutes is the admin's table of which messages reach their own chat
// and which the group. A change is saved at once and applies from the next
// message.
function telegramRoutes() {
  const t = state.tg;
  const box = (kind, to) => el("input", {
    type: "checkbox",
    checked: t.routes?.[kind]?.[to] ? "" : null,
    disabled: to === "group" && !t.group ? "" : null,
    title: to === "group" && !t.group ? "Grup ayarlı değil (sunucuda TRADER_TELEGRAM_GROUP)" : null,
    onchange: guard(async (ev) => {
      const on = ev.target.checked;
      const routes = { ...t.routes, [kind]: { ...t.routes[kind], [to]: on } };
      try {
        state.tg = await put("/api/telegram", { routes });
      } finally {
        renderList();
      }
      if (kind === "security" && to === "group" && on) {
        toast("Giriş bildirimleri e-posta ve IP içerir; gruptaki herkes görür");
      }
    }),
  });
  return el("div", { class: "alert-tg" }, [
    el("span", { class: "alert-tg-title", text: "Telegram" }),
    el("span", { class: "muted", text: "Bana" }),
    el("span", { class: "muted", text: "Grup" }),
    ...TG_KINDS.flatMap(([kind, label]) => [el("span", { text: label }), box(kind, "private"), box(kind, "group")]),
  ]);
}

/* ── on the chart ───────────────────────────────────────────────────── */

// An armed alert is drawn as TradingView draws one: a line at its level, a
// label by the price axis and the level on the axis. The label's first part
// says what the alert waits for; dragging it, or the line, moves a price
// alert, and a click opens it to edit. Its ✕ deletes. An alert on a drawing
// has the label alone: the drawing is its line, and moves it.

const NEAR = 4;            // px either side of a line that grabs it

// editable: the alerts with a level of their own, which the dialog edits.
const editable = (a) => a.kind === "price" || a.kind === "line" || a.kind === "zone";
// movable: the ones whose level is theirs to change, a drawing's being the
// drawing's.
const movable = (a) => a.kind === "price" && !a.drawingId;
const byId = (id) => mine().find((a) => a.id === id) || null;

// levelOf is where an alert's level stands now: a sloped line's moves on
// with time; a zone is marked at its top.
function levelOf(a, nowSec = Date.now() / 1000) {
  if (a.kind === "price") return a.price;
  if (a.kind === "line" && a.points?.length === 2) {
    const [p, q] = a.points;
    return p.price + (q.price - p.price) * (nowSec - p.time) / ((q.time - p.time) || 1);
  }
  if (a.kind === "zone" && a.points?.length === 2) return Math.max(a.points[0].price, a.points[1].price);
  return 0;
}

// labelText is what an alert's tag on the chart says: the level it waits at
// (the price axis is left to the axis's own prices), ▲ or ▼ when it waits for
// one way only, a zone's entry or exit, and a candle close when it waits
// for one.
function labelText(a, level, fmt) {
  const close = a.close ? CLOSE.find(([k]) => k === a.close)?.[1] : null;
  if (a.kind === "zone") return [a.cond === "exit" ? "çıkış" : "giriş", close].filter(Boolean).join(" · ");
  const way = a.cond === "up" ? "▲ " : a.cond === "down" ? "▼ " : "";
  return [way + fmt(level), close].filter(Boolean).join(" · ");
}

// paintAlerts draws this symbol's armed alerts and records where their
// labels and lines are, for the pointer.
export function paintAlerts(ctx, env) {
  state.hits = [];
  state.lines = [];
  const c = state.ctx;
  if (!c) return;
  const series = c.series();
  const axis = c.axisWidth?.() || 0;
  const right = env.w - axis;
  const fmt = c.price || price;
  const amber = css("--alert"), quiet = css("--text-muted");
  ctx.save();
  ctx.font = `11px ${c.font || "sans-serif"}`;
  ctx.textBaseline = "middle";
  // The labels wait for every line, the demo account's too; two that would lie
  // over one another are written apart (labels.js), a dragged one on its line.
  const rows = [];
  for (const a of forSymbol(c.symbol())) {
    if (!a.active || !editable(a)) continue;
    const drag = state.drag?.id === a.id && state.drag.moved ? state.drag : null;
    const level = drag ? drag.price : levelOf(a);
    const y = series.priceToCoordinate(level);
    if (y === null || !isFinite(y) || y < 0 || y > env.plot.h) continue;
    const hot = !!drag || state.hover === a.id;
    if (!a.drawingId) {
      const yr = Math.round(y) + 0.5;
      ctx.strokeStyle = amber;
      ctx.globalAlpha = hot ? 1 : 0.9;
      ctx.lineWidth = 1;
      ctx.setLineDash(hot ? [] : [4, 4]);
      ctx.beginPath();
      ctx.moveTo(0, yr);
      ctx.lineTo(right, yr);
      ctx.stroke();
      ctx.setLineDash([]);
      ctx.globalAlpha = 1;
      state.lines.push({ y, id: a.id });
    }
    rows.push({ y, up: 9, down: 10, weight: drag ? HOLDS : 1, parts: [
      { icon: true, text: labelText(a, level, fmt), fill: amber, color: css("--on-alert"), act: "edit", id: a.id },
      // A phone's label is its price alone; the form a tap opens deletes it.
      ...(isPhone() ? [] : [{ text: "✕", fill: css("--chart-bg"), color: quiet, border: hot ? amber : quiet, act: "remove", id: a.id }]),
    ] });
  }
  ctx.restore();
  env.after.push(() => {
    ctx.font = `11px ${c.font || "sans-serif"}`;
    ctx.textBaseline = "middle";
    spread(rows, ...between(rows, ...env.rightClear, env.plot.h)).forEach((y, i) => env.labels.push({ y, x0: label(ctx, right - 8, y, rows[i].parts) }));
  });
}

// alertHits is what was written where, for the browser tests.
export const alertHits = () => state.hits;

// label draws a segmented tag ending at x, as the demo account's are, records
// each part for the pointer, and answers where it starts.
function label(ctx, endX, y, parts) {
  const h = 18, pad = 6, icon = 12;
  const widths = parts.map((p) => pad * 2 + (p.icon ? icon + (p.text ? 4 : 0) : 0)
    + (p.text ? Math.ceil(ctx.measureText(p.text).width) : 0));
  const from = Math.round(endX - widths.reduce((s, w) => s + w, 0)), top = Math.round(y - h / 2);
  let x = from;
  parts.forEach((p, i) => {
    const w = widths[i];
    tagBox(ctx, x, top, w, h, p, i === 0, i === parts.length - 1);
    let tx = x + pad;
    if (p.icon) {
      ctx.save();
      ctx.translate(tx, top + 3);
      ctx.scale(0.5, 0.5);
      ctx.strokeStyle = p.color;
      ctx.lineWidth = 2.6;
      ctx.stroke(new Path2D(BELL));
      ctx.restore();
      tx += icon + 4;
    }
    if (p.text) drawPart(ctx, p.text, tx, top + h / 2, p.color);
    state.hits.push({ x, y: top, w, h, act: p.act, id: p.id });
    x += w;
  });
  return from;
}

/* ── the pointer on the chart ───────────────────────────────────────── */

function local(ev) {
  const r = state.ctx.stage().getBoundingClientRect();
  return { x: ev.clientX - r.left, y: ev.clientY - r.top };
}

function hitAt(x, y) {
  return state.hits.find((h) => x >= h.x && x <= h.x + h.w && y >= h.y && y <= h.y + h.h) || null;
}

// lineAt is the line nearest the point within `near` px of it: a finger's
// band is wide enough to take in two lines that sit close.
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

// alertAt names the alert painted at a point of the chart, by its label or
// its line, for the chart's menu; `near` is FINGER for a finger's press. A
// finger's band takes in what lies beside the line too: it goes to the
// nearer of an alert and a demo line.
export function alertAt(x, y, near = NEAR) {
  if (!state.ctx) return null;
  const hit = hitAt(x, y);
  if (hit) return byId(hit.id);
  const ln = lineAt(x, y, near);
  if (!ln || (near > NEAR && state.ctx.demoReach?.(x, y, near) < Math.abs(ln.y - y))) return null;
  return byId(ln.id);
}

// alertTipAt is the hover tip for what an alert painted at a point.
export function alertTipAt(x, y) {
  if (!state.ctx) return "";
  const h = hitAt(x, y);
  const a = alertAt(x, y);
  if (!a) return "";
  if (h?.act === "remove") return "Alarmı sil";
  const what = `Alarm · ${told(a)}`;
  return movable(a) ? `${what} · sürükle: taşı · tıkla: düzenle · sağ tık: seçenekler` : `${what} · tıkla: düzenle · sağ tık: seçenekler`;
}

// alertMenuItems are the chart menu's rows for an alert: TradingView's edit,
// stop and remove.
export function alertMenuItems(a, anchor) {
  return [
    { label: "Alarmı düzenle…", run: () => openAlertDialog({ alert: a, anchor }) },
    { label: "Durdur", run: guard(() => stopAlert(a)) },
    { label: "Sil", danger: true, run: () => removeAlert(a) },
  ];
}

// labelAnchor is the alert's label where it is on the page, for the dialog.
function labelAnchor(id) {
  const h = state.hits.find((p) => p.id === id && p.act === "edit");
  const r = state.ctx.stage().getBoundingClientRect();
  const box = h ? { left: r.left + h.x, top: r.top + h.y, width: h.w, height: h.h }
    : { left: r.right - 40, top: r.top + r.height / 2, width: 0, height: 0 };
  return { getBoundingClientRect: () => ({ ...box, right: box.left + box.width, bottom: box.top + box.height }) };
}

// bindPointer listens on the grid that holds the chart in the capture
// phase, as the demo account does, so a press on an alert's label or line
// is seen before the drawing layer and the chart's own panning take it.
function bindPointer() {
  const grid = $("#chart-grid");
  const stage = () => state.ctx.stage?.();
  if (!grid || !stage()) return;
  grid.addEventListener("pointerdown", (ev) => {
    if (ev.button !== 0 || !onPlot(ev) || !stage().contains(ev.target) || state.ctx.layer()?.tool) return;
    const { x, y } = local(ev);
    const finger = ev.pointerType === "touch";
    const hit = hitAt(x, y);
    const a = alertAt(x, y, finger ? FINGER : NEAR);
    if (!a) return;
    ev.preventDefault();
    ev.stopImmediatePropagation();
    claimTouch(ev);
    // A finger's ✕ waits for it to lift where it landed (up): it may be
    // moving the line.
    const remove = hit?.act === "remove";
    if (remove && !finger) {
      removeAlert(a);
      return;
    }
    // The line moves from where it was taken, not onto the pointer: its label
    // may stand beside it.
    const at = state.ctx.series().priceToCoordinate(levelOf(a));
    state.drag = { id: a.id, price: levelOf(a), x0: x, y0: y, off: at === null ? 0 : y - at, moved: false, swiped: false, remove };
    window.addEventListener("pointermove", move, true);
    window.addEventListener("pointerup", up, true);
    window.addEventListener("pointercancel", cancel, true);
  }, true);
  grid.addEventListener("pointermove", (ev) => {
    if (state.drag || ev.buttons) return;
    const over = stage().contains(ev.target);
    const { x, y } = local(ev);
    const hit = over ? hitAt(x, y) : null;
    const id = hit?.id ?? (over ? lineAt(x, y)?.id : null) ?? null;
    if (id !== state.hover) {
      state.hover = id;
      state.ctx.redraw();
    }
    if (id !== null) {
      const a = byId(id);
      stage().style.cursor = hit?.act === "remove" || !movable(a) ? "pointer" : "ns-resize";
      state.cursor = true;
    } else if (state.cursor) {
      stage().style.cursor = "";
      state.cursor = false;
    }
  }, true);
}

function release(ev) {
  window.removeEventListener("pointermove", move, true);
  window.removeEventListener("pointerup", up, true);
  window.removeEventListener("pointercancel", cancel, true);
  const d = state.drag;
  state.drag = null;
  ev?.preventDefault();
  ev?.stopImmediatePropagation();
  return d;
}

function move(ev) {
  const d = state.drag;
  if (!d) return;
  ev.preventDefault();
  ev.stopImmediatePropagation();
  const { x, y } = local(ev);
  // A thumb's tap on the ✕ wavers by more than a line needs to start moving.
  if (Math.abs(y - d.y0) > (d.remove ? 10 : 3)) d.moved = true;
  if (Math.abs(x - d.x0) > 10) d.swiped = true;
  const a = byId(d.id);
  if (!d.moved || !a || !movable(a)) return;
  const p = state.ctx.series().coordinateToPrice(y - d.off);
  if (p !== null && isFinite(p) && p > 0) d.price = state.ctx.round ? state.ctx.round(p) : p;
  state.ctx.redraw();
}

function cancel(ev) {
  release(ev);
  state.ctx.redraw();
}

// up ends a press: one that did not move opens the alert to edit, or with a
// finger on its ✕ deletes it; a price alert dragged goes to its new level. A
// swipe along the line is neither.
const up = guard(async (ev) => {
  const d = release(ev);
  const a = d && byId(d.id);
  if (!a) return;
  if (!d.moved || !movable(a)) {
    state.ctx.redraw();
    // A finger held still opened the alert's menu (drawui.js) while it was
    // down: lifting it leaves the menu be. A press closes any menu open
    // before it, so one open now is that press's.
    if (menuOpen() || d.swiped) return;
    if (!d.remove) openAlertDialog({ alert: a, anchor: labelAnchor(a.id) });
    else if (!d.moved) removeAlert(a);
    return;
  }
  if (d.price === a.price) return;
  const was = a.price;
  a.price = d.price; // stays where it was dropped while the server hears of it
  state.ctx.redraw();
  try {
    await patch(`/api/alerts?id=${a.id}`, { price: d.price });
    toast(`Alarm taşındı · ${price(was)} → ${price(d.price)}`);
  } finally {
    await refresh();
  }
});
