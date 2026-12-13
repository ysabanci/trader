// Price alerts on the chart: setting them, listing them, marking them on the
// chart, and telling the trader when one is met.
//
// The server does the watching (internal/alerts): an alert keeps working with
// this page closed and reaches the phone over Telegram, or as a notification
// on the browsers it was turned on in (sw.js). What happens here is the part
// that needs a screen.

import { $, el, svg, api, post, put, patch, del, toast, guard, onLive, placeMenu, price, ticker } from "./core.js";
import { TOOLS } from "./tools.js";
import { onPane, togglePane, sidePane, setRailCount } from "./sidebar.js";

// Tools an alert can sit on, by the shape of the condition they make.
const LEVEL_TOOLS = ["horizontal", "horizontalRay", "liquidity", "levelLine", "priceLabel"];
const LINE_TOOLS = ["trend", "ray", "extended", "infoLine", "arrow"];
const ZONE_TOOLS = ["rectangle", "fvg", "orderBlock", "breaker"];

export function canAlert(tool) {
  return LEVEL_TOOLS.includes(tool) || LINE_TOOLS.includes(tool) || ZONE_TOOLS.includes(tool);
}

const BELL = "M6 10a6 6 0 0112 0c0 5 2 6 2 6H4s2-1 2-6M10 20a2 2 0 004 0";
const AMBER = "#e0a93b";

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
};

/* ── wiring ─────────────────────────────────────────────────────────── */

// attachAlerts connects the module to the chart. ctx supplies the chart's
// current symbol, its drawing layer and series, and a redraw.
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
  refresh();
}

export async function refresh() {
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
  } catch { /* the list stays as it was; the next event retries */ }
  updateBadge();
  state.ctx?.redraw();
  renderList();
}

function forSymbol(sym) {
  return state.all.filter((a) => a.symbol === sym);
}

// alertsSymbolChanged follows the chart to another instrument.
export function alertsSymbolChanged() {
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

const COND = { up: "yukarı keserse", down: "aşağı keserse", cross: "keserse", enter: "bölgeye girerse" };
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

function describe(a) {
  if (a.kind === "sweep") return "seviye süpürülünce";
  if (a.kind === "level") return a.cond === "sweep" ? "süpürüp dönünce" : "dokununca";
  return (COND[a.cond] || "") + (a.close ? ` · ${closeName(a.close)} kapanışta` : "");
}

function when(iso) {
  const d = new Date(iso);
  const now = new Date();
  const sameDay = d.toDateString() === now.toDateString();
  const hm = d.toLocaleTimeString("tr-TR", { hour: "2-digit", minute: "2-digit" });
  return sameDay ? hm : `${d.toLocaleDateString("tr-TR", { day: "2-digit", month: "2-digit" })} ${hm}`;
}

/* ── setting an alert ───────────────────────────────────────────────── */

// openAlertDialog sets an alert on a drawing, or on a price when there is no
// drawing. anchor is anything placeMenu can measure.
export function openAlertDialog({ symbol, drawing = null, space = "", at = null, anchor }) {
  const pop = popover();
  pop.dataset.mode = "dialog";
  const layer = state.ctx.layer();
  const tool = drawing?.tool;
  const isZone = tool && ZONE_TOOLS.includes(tool);
  const current = Number(state.ctx.lastPrice?.()) || null;
  let level = at ?? drawing?.points?.[0]?.price ?? current ?? 0;

  const form = {
    cond: isZone ? "enter" : (tool && LINE_TOOLS.includes(tool)) ? "cross"
      : current && level ? (level > current ? "up" : "down") : "cross",
    mode: "once",
    close: "",
    days: 0,
    note: "",
  };

  const chips = (key, options) => el("div", { class: "tf-chips" }, options.map(([v, label]) => el("button", {
    type: "button", class: "tf-chip" + (form[key] === v ? " on" : ""), text: label,
    onclick: (ev) => {
      form[key] = v;
      ev.currentTarget.parentElement.querySelectorAll(".tf-chip").forEach((b) => b.classList.remove("on"));
      ev.currentTarget.classList.add("on");
    },
  })));

  const priceInput = drawing ? null : el("input", {
    type: "number", step: "any", inputmode: "decimal", value: level ? String(+level.toPrecision(8)) : "",
    class: "alert-price", oninput: (ev) => { level = Number(ev.target.value); },
  });
  const note = el("input", { type: "text", maxlength: "200", placeholder: "Not (isteğe bağlı) — ör. Londra'da short ara" });

  const submit = guard(async () => {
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
    pop.hidden = true;
    toast(`Alarm kuruldu${state.telegram ? " · Telegram'a da gelecek" : state.push?.devices ? " · bildirim olarak da gelecek" : ""}`);
    await refresh();
  });

  pop.replaceChildren(
    el("div", { class: "pop-head" }, [
      el("span", { text: `Alarm · ${ticker(symbol)}` }),
      el("button", { class: "ghost small", type: "button", text: "✕", onclick: () => { pop.hidden = true; } }),
    ]),
    el("div", { class: "style-grid alert-form" }, [
      el("span", { text: "Konu" }),
      drawing ? el("span", { class: "alert-subject", text: subject({ kind: isZone ? "zone" : LINE_TOOLS.includes(tool) ? "line" : "price", tool, price: level, points: drawing.points }) })
        : priceInput,
      isZone ? null : el("span", { text: "Koşul" }),
      isZone ? null : chips("cond", [["up", "Yukarı keser"], ["down", "Aşağı keser"], ["cross", "İkisi de"]]),
      el("span", { text: "Tetik" }),
      el("select", {
        class: "alert-close", "aria-label": "Tetik",
        title: "Dokununca: fiyat seviyeye gelince. Kapanış: o periyodun mumu seviyenin ötesinde kapanınca.",
        onchange: (ev) => { form.close = ev.target.value; },
      }, [
        el("option", { value: "", text: "Dokununca" }),
        ...CLOSE.map(([v, label]) => el("option", { value: v, text: `${label} mum kapanışı` })),
      ]),
      el("span", { text: "Tekrar" }),
      chips("mode", [["once", "Bir kez"], ["every", "Her seferinde"]]),
      el("span", { text: "Süre" }),
      chips("days", [[0, "Süresiz"], [1, "1 gün"], [7, "1 hafta"], [30, "1 ay"]]),
      el("span", { text: "Not" }),
      note,
    ]),
    el("div", { class: "alert-foot" }, [
      el("span", { class: "muted", text: reachText() }),
      el("button", { class: "primary small", type: "button", text: "Kur", onclick: submit }),
    ]),
  );
  placeMenu(pop, anchor, 2);
  (priceInput || note).focus();
  const onKey = (e) => { if (e.key === "Enter") submit(); if (e.key === "Escape") pop.hidden = true; e.stopPropagation(); };
  pop.querySelectorAll("input").forEach((i) => i.addEventListener("keydown", onKey));
  layer?.redraw();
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

// The list is the side panel's Alarmlar pane; the bell opens and closes it.
export function openAlertList() {
  togglePane("alerts");
}

function renderList() {
  const pop = $("#sp-alerts");
  if (!pop || sidePane() !== "alerts") return;
  const sym = state.ctx.symbol();
  const items = state.scope === "symbol" ? forSymbol(sym) : state.all;
  const sweep = forSymbol(sym).find((a) => a.kind === "sweep");

  const row = (a) => el("div", { class: "alert-row" + (a.active ? "" : " off") }, [
    el("span", { class: "alert-dot" + (a.active ? " on" : a.triggered ? " fired" : "") }),
    el("div", { class: "alert-text" }, [
      el("div", { class: "alert-main", text: `${state.scope === "all" ? ticker(a.symbol) + " · " : ""}${subject(a)} ${describe(a)}` }),
      el("div", { class: "alert-meta", text: [
        a.kind === "level" && a.mode === "every" ? "her yeni seviyede" : MODE[a.mode],
        a.triggered ? `son ${when(a.triggered)}` : null,
        a.expires && a.active ? `bitiş ${when(a.expires)}` : null,
        a.note || null,
      ].filter(Boolean).join(" · ") }),
    ]),
    el("button", {
      type: "button", class: "dl-btn" + (a.active ? " on" : ""), title: a.active ? "Durdur" : "Yeniden kur",
      onclick: guard(async () => { await patch(`/api/alerts?id=${a.id}`, { active: !a.active }); await refresh(); }),
    }, svg(a.active ? "M8 5v14M16 5v14" : "M7 4l13 8-13 8z")),
    el("button", {
      type: "button", class: "dl-btn", title: "Sil",
      onclick: guard(async () => { await del(`/api/alerts?id=${a.id}`); await refresh(); }),
    }, svg("M6 6l12 12M18 6L6 18")),
  ]);

  // A price alert at the price now, to edit: the way to set one without a
  // drawing or a keyboard — the only way on a phone.
  const add = el("button", { type: "button", class: "primary small alert-add", text: "+ Fiyat alarmı",
    onclick: () => openAlertDialog({ symbol: sym, anchor: add }) });
  pop.replaceChildren(
    el("div", { class: "pop-head" }, [
      el("span", { text: "Alarmlar" }),
      add,
      el("div", { class: "tf-chips" }, [["symbol", ticker(sym)], ["all", "Hepsi"]].map(([v, label]) => el("button", {
        type: "button", class: "tf-chip" + (state.scope === v ? " on" : ""), text: label,
        onclick: () => { state.scope = v; renderList(); },
      }))),
    ]),
    el("div", { class: "alert-body" }, items.length ? items.filter((a) => a.kind !== "sweep" || state.scope === "all").map(row)
      : [el("div", { class: "muted alert-empty", text: "Alarm yok. + Fiyat alarmı ile kur; grafikte çizime sağ tıkla → Alarm kur, ya da imleç bir fiyattayken ⌥A." })]),
    el("label", { class: "alert-sweep" }, [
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
    ]),
    levelSwitches(sym),
    ictSection(),
    ...(state.tg ? [telegramRoutes()] : []),
    ...[deviceStatus()].filter(Boolean).map((s) => el("div", { class: "alert-device" }, [s])),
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
  );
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
      el("span", { text: "Seviye alarmları" }),
      el("div", { class: "tf-chips" }, [["cross", "Dokununca"], ["sweep", "Süpürüp dönünce"]].map(([v, label]) => el("button", {
        type: "button", class: "tf-chip" + (state.levelCond === v ? " on" : ""), text: label,
        title: v === "sweep" ? "Seviyenin ötesine geçip geri kapanınca (15 dk mumla)" : "Fiyat seviyeye gelince",
        onclick: () => { state.levelCond = v; renderList(); },
      }))),
    ]),
    el("div", { class: "tf-chips" }, LEVELS.map(([key, label]) => {
      const on = mine.find((a) => a.level === key);
      const l = now.get(key);
      const cannot = !on && key === "dopen" && state.levelCond === "sweep";
      return el("button", {
        type: "button", class: "tf-chip" + (on ? " on" : ""), text: label, "data-level": key,
        disabled: cannot ? "" : null,
        title: [
          l ? `Şu an ${price(l.price)}` : "Bugün henüz oluşmadı",
          l?.swept ? "süpürüldü" : null,
          cannot ? "Açılış süpürülmez; Dokununca ile kur"
            : on ? `Kurulu: ${describe(on)} · tıkla, kaldır` : "Tıkla, kur · her gün yeni seviyeye geçer",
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
      });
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
    return el("div", { class: "alert-ict" }, [el("span", { class: "muted", text: "ICT alarmları…" })]);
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
    el("summary", {}, [el("span", { text: "ICT alarmları" }), el("span", { class: "muted alert-ict-sum", text: summary })]),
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
  ["demo", "Demo hesap: dolan emir, SL, TP"],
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

// paintAlerts marks this symbol's armed alerts at their level: a free price
// alert as a faint dashed line with its price, an alert on a drawing as a
// small dot where the drawing is — the drawing itself already shows where.
export function paintAlerts(ctx, env) {
  const c = state.ctx;
  if (!c) return;
  const series = c.series();
  const axis = c.axisWidth?.() || 0;
  const right = env.w - axis;
  const nowSec = Date.now() / 1000;
  for (const a of forSymbol(c.symbol())) {
    if (!a.active || a.kind === "sweep" || a.kind === "level") continue;
    let level;
    if (a.kind === "price") level = a.price;
    else if (a.kind === "line" && a.points?.length === 2) {
      const [p, q] = a.points;
      level = p.price + (q.price - p.price) * (nowSec - p.time) / ((q.time - p.time) || 1);
    } else if (a.kind === "zone" && a.points?.length === 2) {
      level = Math.max(a.points[0].price, a.points[1].price);
    }
    const y = series.priceToCoordinate(level);
    if (y === null || !isFinite(y) || y < 0 || y > env.h) continue;
    ctx.save();
    ctx.strokeStyle = AMBER;
    ctx.fillStyle = AMBER;
    if (!a.drawingId) {
      ctx.globalAlpha = 0.55;
      ctx.setLineDash([3, 4]);
      ctx.lineWidth = 1;
      ctx.beginPath();
      ctx.moveTo(0, Math.round(y) + 0.5);
      ctx.lineTo(right, Math.round(y) + 0.5);
      ctx.stroke();
      ctx.setLineDash([]);
      ctx.globalAlpha = 1;
    }
    // A small bell at the right edge, by the price axis.
    ctx.translate(right - 16, y - 6);
    ctx.scale(0.5, 0.5);
    ctx.lineWidth = 2.4;
    ctx.stroke(new Path2D(BELL));
    ctx.restore();
  }
}
