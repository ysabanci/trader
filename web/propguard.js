// The prop guard: how far the live account is from its firm's daily and
// overall loss floors, right now.
//
// Until the MT5 bridge brings the broker's own figures, the balance is the one
// the trader last read off the platform plus what the journal says closed
// after it (internal/prop, Stand), and the open journal trades are priced here
// against the live quotes — so the floors move with the market, tick by tick.

import { $, el, svg, api, post, del, toast, guard, onLive, quotes, money, signed, ticker, ask } from "./core.js";
import { chime } from "./alerts.js";

const state = {
  view: null,      // the server's account view (/api/prop/account)
  profiles: [],
  editing: false,  // the balance form is open
  crossed: new Map(), // dayKey -> highest warning level already announced
  tz: () => -new Date().getTimezoneOffset(),
  lastPaint: 0,
  trailing: null, // a deferred repaint, at most one
};

const LEVELS = [0.5, 0.8, 1]; // share of the daily limit used

/* ── wiring ─────────────────────────────────────────────────────────── */

// The profiles live here now: the setup form offers to add and edit them, and
// hears when the dialog saved one, picking a profile that was just added.
// The dialog is prop.js's; app.js hands its two ends over, so this module
// (and its test) does not load a page's worth of dialog wiring.
let openProfile = () => {};

export function useProfiles({ open, subscribe }) {
  openProfile = open;
  subscribe((list) => {
    const known = new Set((state.profiles || []).map((p) => p.id));
    const added = list.find((p) => !known.has(p.id));
    // The first list to arrive is what there was, not what was just added.
    if (added && state.profilesSeen) state.pick = added.id;
    state.profilesSeen = true;
    state.profiles = list;
    if (isOpen() && state.editing) render();
  });
}

export function initPropGuard({ tz } = {}) {
  if (tz) state.tz = tz;
  $("#guard-pill")?.addEventListener("click", (ev) => toggle(ev.currentTarget));
  onLive("prop", () => load());
  onLive("resync", () => load());
  // A position's value moves with its price; the pill repaints at most once
  // a second however fast the quotes come.
  onLive("quote", (q) => {
    if (!state.view?.positions?.some((p) => p.symbol === q.symbol)) return;
    // A quote inside the second is not dropped but deferred to its end:
    // otherwise the last price before a quiet spell never reached the pill.
    if (state.trailing) return;
    const wait = 1000 - (Date.now() - state.lastPaint);
    const paint = () => { state.trailing = null; state.lastPaint = Date.now(); refresh(); };
    if (wait <= 0) paint();
    else state.trailing = setTimeout(paint, wait);
  });
  load();
  // The day turns over on the server's next read; once a minute is enough.
  setInterval(load, 60 * 1000);
  document.addEventListener("visibilitychange", () => { if (!document.hidden) load(); });
}

const load = guard(async () => {
  state.view = await api("/api/prop/account");
  refresh();
});

function refresh() {
  const m = measure();
  paintPill(m);
  warn(m);
  primeTicket(m);
  if (isOpen() && !state.editing) render();
}

// primeTicket puts the account's equity into the order ticket's balance, so a
// risk percentage sizes against the real account — unless the field was typed
// in, and never while the ticket is open, where it would move under the hand.
function primeTicket(m) {
  const input = $("#jr-balance");
  if (!m || !input || input.dataset.touched || $("#jr-dialog")?.open) return;
  input.value = String(Math.round(m.equity));
}
if (typeof document !== "undefined") {
  document.addEventListener("input", (ev) => {
    if (ev.target?.id === "jr-balance") ev.target.dataset.touched = "1";
  });
}

/* ── arithmetic ─────────────────────────────────────────────────────── */

// mark is the price a position would close at now: a long sells at the bid, a
// short buys back at the ask.
function mark(p) {
  const q = quotes.get(p.symbol);
  if (!q) return null;
  const px = p.side === "short" ? (q.ask || q.price) : (q.bid || q.price);
  return px > 0 ? px : null;
}

function floating(p) {
  const px = mark(p);
  if (px === null || !p.rate) return null;
  const move = p.side === "short" ? p.entry - px : px - p.entry;
  return move * p.lots * p.contractSize * p.rate;
}

// measure is everything the pill and the panel show, from one reading of the
// quotes. null when no account is set.
export function measure(view = state.view) {
  const st = view?.standing;
  if (!st || !view.profile) return null;
  let open = 0, unpriced = 0, ifStops = 0, unstopped = 0;
  for (const p of view.positions || []) {
    const f = floating(p);
    if (f === null) unpriced++;
    else open += f;
    if (p.stopLoss) ifStops += p.stopLoss;
    else unstopped++;
  }
  const equity = st.balance + open;
  const daily = st.dailyFloor === null || st.dailyFloor === undefined ? null : {
    floor: st.dailyFloor, limit: st.dailyLimit,
    left: equity - st.dailyFloor,
    used: Math.max(0, (st.dayStart - equity) / st.dailyLimit),
    afterStops: st.balance + ifStops - st.dailyFloor,
  };
  const overall = st.maxFloor === null || st.maxFloor === undefined ? null : {
    floor: st.maxFloor, limit: st.maxLimit,
    left: equity - st.maxFloor,
    used: Math.max(0, (st.maxFloor + st.maxLimit - equity) / st.maxLimit),
    afterStops: st.balance + ifStops - st.maxFloor,
  };
  // The floor that is nearer is the one that ends the account first.
  const binding = !daily ? overall : !overall ? daily : (daily.left <= overall.left ? daily : overall);
  const initial = view.profile.initialBalance;
  const target = st.target ? {
    level: st.target, left: st.target - equity,
    done: Math.max(0, Math.min(1, (equity - initial) / (st.target - initial))),
  } : null;
  return { st, equity, open, unpriced, ifStops, unstopped, daily, overall, binding, target, kind: binding === daily ? "günlük" : "toplam" };
}

// propRisk tells the order ticket what a stop would do to the account: the
// share of today's remaining loss it spends. null without an account.
export function propRisk(amount) {
  const m = measure();
  if (!m?.binding || !(amount > 0)) return null;
  const left = m.binding.left;
  return { left, share: left > 0 ? amount / left : Infinity, kind: m.kind };
}

/* ── pill ───────────────────────────────────────────────────────────── */

function level(m) {
  if (!m?.binding) return "idle";
  const b = m.binding;
  if (b.left <= 0) return "breach";
  const frac = b.left / b.limit;
  return frac < 0.2 ? "danger" : frac < 0.5 ? "warn" : "ok";
}

const pausesDay = (m) => m.binding === m.daily && !!state.view.profile.dailyPauses;

function paintPill(m) {
  const pill = $("#guard-pill");
  if (!pill) return;
  const lv = level(m);
  const was = state.lastLevel;
  state.lastLevel = lv;
  pill.className = `guard-pill ${lv}`;
  if (was && was !== lv && lv !== "idle") { void pill.offsetWidth; pill.classList.add("gp-pulse"); }
  const shield = svg("M12 3l7 3v5.5c0 4.4-3 8-7 9.5-4-1.5-7-5.1-7-9.5V6z");
  shield.classList.add("gp-icon");
  if (!m) {
    const why = state.view?.error;
    pill.replaceChildren(shield, el("span", { class: "gp-label", text: "Prop" }));
    pill.title = why || "Prop hesabı: günlük ve toplam zarar limitine kalan. Kurmak için tıkla.";
    return;
  }
  // A limit that only stops the day is no breach: the account lives on.
  const text = lv !== "breach" ? money(m.binding.left) : pausesDay(m) ? "BUGÜN DUR" : "İHLAL";
  // How much of the nearer limit is left, as a bar under the figure: the
  // room is read at a glance, the colour says how worried to be.
  const left = Math.max(0, Math.min(1, m.binding.limit > 0 ? m.binding.left / m.binding.limit : 0));
  pill.replaceChildren(shield,
    el("span", { class: "gp-label", text: m.kind }),
    el("span", { class: "gp-val", text }),
    el("span", { class: "gp-bar", "aria-hidden": "true" }, [el("i", { style: `width:${(left * 100).toFixed(1)}%` })]));
  pill.title = [
    `${m.st && state.view.profile.name}`,
    `Net değer ${money(m.equity)}`,
    m.daily ? `Günlük kalan ${money(m.daily.left)} (taban ${money(m.daily.floor)})` : null,
    m.overall ? `Toplam kalan ${money(m.overall.left)} (taban ${money(m.overall.floor)})` : null,
  ].filter(Boolean).join("\n");
}

// warn announces, once per prop day, the moments today's loss passes half,
// four fifths and all of the daily limit. A level already passed when the page
// loads is not news and is only shown.
function warn(m) {
  if (!m?.daily) return;
  const key = m.st.dayKey;
  const reached = LEVELS.filter((l) => m.daily.used >= l).length;
  if (!state.crossed.has(key)) {
    state.crossed.set(key, reached);
    return;
  }
  const before = state.crossed.get(key);
  if (reached <= before) return;
  state.crossed.set(key, reached);
  const l = LEVELS[reached - 1];
  const text = l >= 1
    ? state.view.profile.dailyPauses
      ? "⛔ Günlük zarar limiti doldu: firma bugünlük işlemi durdurur, hesap açık kalır"
      : `⛔ Günlük zarar limiti aşıldı: net değer ${money(m.equity)}, taban ${money(m.daily.floor)}`
    : `⚠ Günlük zarar limitinin %${Math.round(l * 100)}${l === 0.5 ? "'si" : "'i"} kullanıldı · kalan ${money(m.daily.left)}`;
  toast(text, l >= 1);
  chime();
  try {
    if ("Notification" in window && Notification.permission === "granted") {
      new Notification(text, { tag: `guard-${key}-${reached}` });
    }
  } catch { /* the toast and the sound remain */ }
}

/* ── panel ──────────────────────────────────────────────────────────── */

function popover() {
  let pop = $("#guard-pop");
  if (!pop) {
    pop = el("div", { id: "guard-pop", class: "popover guard-pop", hidden: "", role: "dialog", "aria-label": "Prop hesabı" });
    document.body.append(pop);
    document.addEventListener("pointerdown", (ev) => {
      if (!pop.hidden && !pop.contains(ev.target) && !ev.target.closest?.("#guard-pill")) { pop.hidden = true; state.editing = false; }
    }, true);
    document.addEventListener("keydown", (ev) => {
      if (ev.key === "Escape" && !pop.hidden) { pop.hidden = true; state.editing = false; }
    });
  }
  return pop;
}

const isOpen = () => !!$("#guard-pop") && !$("#guard-pop").hidden;

const toggle = guard(async (anchor) => {
  const pop = popover();
  if (!pop.hidden) { pop.hidden = true; state.editing = false; return; }
  state.profiles = await api("/api/prop/profiles").catch(() => []);
  state.editing = !state.view?.standing;
  pop.hidden = false;
  render();
  const a = anchor.getBoundingClientRect();
  const w = pop.getBoundingClientRect().width;
  pop.style.top = `${Math.round(a.bottom + 6)}px`;
  pop.style.left = `${Math.round(Math.max(8, Math.min(a.right - w, innerWidth - w - 8)))}px`;
  load();
});

const pad = (n) => String(n).padStart(2, "0");
function clock(iso) {
  const d = new Date(Date.parse(iso) + state.tz() * 60000);
  return `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}`;
}
const change = (v) => signed(v, money);
const cls = (v) => (v > 0 ? "pos" : v < 0 ? "neg" : "");

function render() {
  const pop = $("#guard-pop");
  if (!pop) return;
  const v = state.view;
  if (state.editing || !v?.standing) {
    pop.replaceChildren(...form());
    return;
  }
  const m = measure();
  const p = v.profile;
  const st = v.standing;
  pop.replaceChildren(...[
    el("div", { class: "pop-head guard-head" }, [
      el("div", {}, [
        el("div", { text: `${p.firm ? p.firm + " · " : ""}${p.name}` }),
        el("div", { class: "guard-sub", text: `prop günü ${st.dayKey} · sıfırlama ${clock(st.nextReset)} · ${p.currency}` }),
      ]),
      el("button", { type: "button", class: "ghost small", text: "Bakiye", title: "Platformdaki bakiyeyi gir", onclick: () => { state.editing = true; render(); } }),
    ]),
    el("div", { class: "guard-figures" }, [
      figure("Net değer", money(m.equity), "", m.unpriced ? `${m.unpriced} pozisyonun fiyatı yok` : "canlı",
        `Net değer = bakiye + açık K/Z\n= ${money(st.balance)} ${plus(m.open)}`),
      figure("Bakiye", money(st.balance), "", "",
        "Bakiye = girdiğin bakiye + o andan sonra Journal'da kapanan lotlu işlemlerin K/Z'si" +
        `\n= ${money(v.account.balance)} ${plus(st.sinceAnchor || 0)}`),
      figure("Açık K/Z", change(m.open), cls(m.open), "",
        "Her açık pozisyon: (canlı fiyat − giriş) × lot × kontrat büyüklüğü × kur\nLong bid'le, short ask'le değerlenir (kapatınca alacağın fiyat)"),
      figure("Bugün kapanan", change(st.today), cls(st.today), "",
        `Bu prop gününde (${clock(st.nextReset)} sıfırlamasından beri) kapanan işlemlerin K/Z toplamı`),
    ]),
    m.daily ? meter("Günlük zarar", m.daily, `taban ${money(m.daily.floor)} · gün başı ${money(st.dayStart)}`,
      `Kalan = net değer − günlük taban = ${money(m.equity)} − ${money(m.daily.floor)}` +
      `\nGünlük taban = gün başı bakiye − ${p.dailyOfDayStart ? "gün başı bakiye" : "başlangıç"} × %${pctOf(p.dailyLossPct)} = ${money(st.dayStart)} − ${money(m.daily.limit)}` +
      `\nKullanılan = (gün başı − net değer) ÷ günlük limit`) : null,
    m.overall ? meter("Toplam zarar", m.overall, `taban ${money(m.overall.floor)} · ${modeLabel(p)}`,
      `Kalan = net değer − toplam taban = ${money(m.equity)} − ${money(m.overall.floor)}\n${floorRule(p)}`) : null,
    m.target ? el("div", { class: "guard-meter target" }, [
      el("div", { class: "gm-head" }, [
        el("span", { text: "Kâr hedefi" }),
        el("span", {
          class: "gm-left", text: m.target.left > 0 ? `kalan ${money(m.target.left)}` : "ulaşıldı ✓",
          title: `Kalan = hedef − net değer = ${money(m.target.level)} − ${money(m.equity)}`,
        }),
      ]),
      el("div", { class: "gm-bar" }, [bar(m.target.done)]),
      el("div", { class: "gm-sub", text: `hedef ${money(m.target.level)}` }),
    ]) : null,
    stopsLine(m),
    positions(v.positions),
    el("div", { class: "guard-foot muted" }, [
      el("div", { text: `Bakiye ${money(v.account.balance)}, ${stamp(v.account.balanceAt)} girildi` +
        (st.booked ? ` + sonra kapanan ${st.booked} işlem (${change(st.sinceAnchor)})` : "") }),
      v.unsized ? el("div", { class: "guard-warn", text: `${v.unsized} canlı işlemde lot yok; hesaba katılamadı.` }) : null,
      el("div", { text: "Girdiğin bakiye ve Journal'daki işlemlerin kullanılıyor; platformdan saparsa Bakiye'den düzelt." }),
    ]),
  ].filter(Boolean));
}

// plus writes the second term of a sum: "+ 120.00" or "− 80.00".
const plus = (v) => `${v < 0 ? "−" : "+"} ${money(Math.abs(v))}`;
const pctOf = (v) => String(+Number(v).toFixed(2));

// floorRule says how the overall floor is set, in the profile's own mode
// (prop.MaxFloor on the server).
function floorRule(p) {
  const limit = `başlangıç × %${pctOf(p.maxLossPct)}`;
  if (String(p.maxLossMode).startsWith("trailing")) {
    const when = p.maxLossMode === "trailing_eod" ? "gün sonu bakiyesi" : p.maxLossMode === "trailing_balance" ? "kapanan bakiye" : "anlık bakiye";
    return `Toplam taban = en yüksek ${when} − ${limit}` + (p.trailStopsAtInitial ? "; başlangıç bakiyesine ulaşınca orada durur" : "");
  }
  return `Toplam taban = başlangıç bakiyesi − ${limit} (sabit)`;
}

function figure(k, v, c = "", sub = "", tip = "") {
  return el("div", { class: "gf" }, [
    el("div", { class: "gf-k", text: k }),
    el("div", { class: `gf-v ${c}`, text: v, title: tip || null }),
    sub ? el("div", { class: "gf-s", text: sub }) : null,
  ]);
}

function bar(frac, danger = false) {
  const b = el("div", { class: "gm-fill" + (danger ? " danger" : "") });
  b.style.width = `${Math.round(Math.max(0, Math.min(1, frac)) * 100)}%`;
  return b;
}

function meter(label, x, sub, tip = "") {
  const frac = x.used;
  const tone = x.left <= 0 ? "breach" : frac >= 0.8 ? "danger" : frac >= 0.5 ? "warn" : "ok";
  return el("div", { class: `guard-meter ${tone}` }, [
    el("div", { class: "gm-head" }, [
      el("span", { text: label }),
      el("span", { class: "gm-left", text: x.left <= 0 ? `İHLAL · ${money(-x.left)} aşıldı` : `kalan ${money(x.left)}`, title: tip || null }),
    ]),
    el("div", { class: "gm-bar" }, [bar(frac, tone !== "ok")]),
    el("div", { class: "gm-sub", text: `kullanılan %${Math.round(frac * 100)} / ${money(x.limit)} · ${sub}` }),
  ]);
}

function modeLabel(p) {
  const mode = { trailing_eod: "gün sonu takipli", trailing_balance: "bakiye takipli", trailing_live: "anlık takipli" }[p.maxLossMode];
  return mode ? mode + (p.trailStopsAtInitial ? ", başlangıçta durur" : "") : "statik";
}

// stopsLine answers the question to ask before adding a trade: if every open
// stop is hit, is the account still inside its floors?
function stopsLine(m) {
  const n = state.view.positions.length;
  if (!n || !m.binding) return null;
  const after = m.binding.afterStops;
  const text = m.unstopped
    ? `${m.unstopped} pozisyonun stopu yok — zararı sınırsız`
    : after < 0
      ? `Stoplar vurursa ${m.kind} limiti ${money(-after)} aşılır`
      : `Stoplar vurursa ${m.kind} limitine ${money(after)} kalır`;
  return el("div", { class: "guard-stops" + (m.unstopped || after < 0 ? " bad" : "") }, [text]);
}

function positions(list) {
  if (!list?.length) return el("div", { class: "guard-pos-empty muted", text: "Açık pozisyon yok (günlükte açık, lotlu işlem)." });
  return el("div", { class: "guard-pos" }, list.map((p) => {
    const f = floating(p);
    return el("div", { class: "gp-row" }, [
      el("span", { class: "gp-sym", text: ticker(p.symbol) }),
      el("span", { class: `gp-side ${p.side}`, text: p.side === "short" ? "SAT" : "AL" }),
      el("span", { class: "gp-lots", text: `${p.lots} lot @ ${p.entry}` }),
      el("span", { class: `gp-pnl ${cls(f)}`, text: f === null ? (p.rate ? "fiyat yok" : "kur yok") : change(f) }),
    ]);
  }));
}

function stamp(iso) {
  const ms = Date.parse(iso);
  const days = Math.floor((Date.now() - ms) / 86400e3);
  return days >= 1 ? `${days} gün önce ${clock(iso)}'de` : `${clock(iso)}'de`;
}

/* ── setting the account up ─────────────────────────────────────────── */

function form() {
  const v = state.view;
  const acct = v?.account;
  const profiles = state.profiles || [];
  const head = el("div", { class: "pop-head guard-head" }, [
    el("div", {}, [
      el("div", { text: acct ? "Bakiyeyi güncelle" : "Prop hesabını kur" }),
      el("div", { class: "guard-sub", text: "Platformda gördüğün bakiyeyi gir; sonra kapanan işlemler Journal'dan kendiliğinden eklenir." }),
    ]),
    v?.standing ? el("button", { type: "button", class: "ghost small", text: "Vazgeç", onclick: () => { state.editing = false; render(); } }) : null,
  ]);
  if (!profiles.length) {
    return [head, el("div", { class: "guard-form" }, [
      el("p", { class: "muted", text: "Önce hesabının firmasını seç: FTMO, FundedNext, The5ers ve diğerlerinin kuralları hazır; ya da kendi kurallarını gir." }),
      el("button", { type: "button", class: "primary small", text: "+ Yeni profil", onclick: () => openProfile(null) }),
    ])];
  }
  const sel = el("select", { id: "guard-profile" }, profiles.map((p) => el("option", {
    value: String(p.id), text: `${p.firm ? p.firm + " · " : ""}${p.name}`,
    selected: (state.pick ? state.pick === p.id : acct ? acct.profileId === p.id : false) ? "" : null,
  })));
  const chosen = () => profiles.find((p) => String(p.id) === sel.value) || profiles[0];
  const num = (id, value, placeholder) => el("input", { id, type: "number", min: "0", step: "0.01", value: value ?? "", placeholder: placeholder || "" });
  const balance = num("guard-balance", acct ? acct.balance : "", "ör. 101250");
  const dayStart = num("guard-daystart", "", "boşsa: bugün ilk girişte bakiye");
  const peak = num("guard-peak", "", "boşsa: başlangıç ya da bakiye");
  const peakRow = el("label", { class: "guard-field" }, ["Zirve bakiye (takipli limit için)", peak]);
  const syncPeak = () => { peakRow.hidden = (chosen()?.maxLossMode || "static") === "static"; };
  sel.addEventListener("change", syncPeak);
  syncPeak();
  const error = el("p", { class: "login-error", hidden: "" });
  const save = guard(async () => {
    const body = {
      profileId: Number(sel.value), balance: Number(balance.value),
      dayStart: Number(dayStart.value) || 0, peak: Number(peak.value) || 0,
    };
    if (!(body.balance > 0)) { error.textContent = "Bakiye gerekli"; error.hidden = false; return; }
    try {
      state.view = await post("/api/prop/account", body);
    } catch (err) {
      error.textContent = err.message;
      error.hidden = false;
      return;
    }
    state.editing = false;
    state.crossed.clear();
    toast("Prop hesabı güncellendi");
    refresh();
    render();
  });
  for (const i of [balance, dayStart, peak]) i.addEventListener("keydown", (ev) => { if (ev.key === "Enter") save(); });
  return [head, el("div", { class: "guard-form" }, [
    el("label", { class: "guard-field" }, ["Profil", sel]),
    el("div", { class: "guard-prof" }, [
      el("button", { type: "button", class: "linkish", text: "Düzenle", onclick: () => openProfile(chosen()) }),
      el("button", { type: "button", class: "linkish", text: "+ Yeni profil", onclick: () => openProfile(null) }),
    ]),
    el("label", { class: "guard-field" }, ["Güncel bakiye", balance]),
    el("label", { class: "guard-field" }, ["Gün başı bakiye (isteğe bağlı)", dayStart]),
    peakRow,
    error,
    el("div", { class: "guard-actions" }, [
      acct ? el("button", {
        type: "button", class: "ghost small danger", text: "Hesabı kaldır",
        onclick: guard(async () => {
          if (!(await ask({ title: "Prop hesabı takibi kaldırılsın mı?", text: "Profil ve günlük kayıtları durur; yalnız takip kapanır.", ok: "Kaldır", danger: true }))) return;
          await del("/api/prop/account");
          state.view = null;
          state.editing = false;
          $("#guard-pop").hidden = true;
          load();
        }),
      }) : el("span"),
      el("button", { type: "button", class: "primary small", text: acct ? "Kaydet" : "Başlat", onclick: save }),
    ]),
  ])];
}

// For tests and the console.
export const _guard = { state, measure, level };
