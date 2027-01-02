// The prop guard: how far the account in use is from its firm's daily and
// overall loss floors, right now. That is the demo being looked at, when it runs
// under a firm's rules, or the real account followed here; with both there, the
// one last set up, started or turned to.
//
// Of a real account, until the MT5 bridge brings the broker's own figures, the
// balance is the one the trader last read off the platform plus what the
// journal says closed after it (internal/prop, Stand), and the open journal
// trades are priced here against the live quotes — so the floors move with the
// market, tick by tick.

import { $, el, refill, amend, paced, svg, api, post, del, toast, guard, onLive, marketQuote, money, signed, ticker, ask, meterBar, nearness, standRow, lotCost } from "./core.js";
import { chime } from "./alerts.js";
import { propPicker, loadPresets, nextPhase, profileName, rulesOf, rule } from "./proppick.js";
import { asks } from "./demotrials.js";
import { standing } from "./trialmath.js";

const state = {
  view: null,      // the account shown: real or demo, whichever is in use
  real: null,      // the server's view of the followed account (/api/prop/account)
  demo: null,      // the running demo in the same shape (fromDemo)
  profiles: [],
  editing: false,  // a form is open
  choosing: false, // it asks which account, though one is tracked
  preset: null,    // the programme it opens on
  pick: 0,         // a profile typed by hand from here, to go on with
  own: false,      // one is being typed
  presets: null,   // the ready-made programmes, once asked for
  crossed: new Map(), // dayKey -> highest warning level already announced
  openDemo: () => {},  // demo.js's, handed over by app.js
  tz: () => -new Date().getTimezoneOffset(),
  drawn: "",      // whose panel stands open, to be written over in place
};

const LEVELS = [0.5, 0.8, 1]; // share of the daily limit used

/* ── wiring ─────────────────────────────────────────────────────────── */

// The profiles live here now: the setup form offers to add and edit them, and
// hears when the dialog saved one, picking a profile that was just added.
// The dialog is prop.js's; app.js hands its two ends over, so this module
// (and its test) does not load a page's worth of dialog wiring.
let openProfile = () => {}, reloadProfiles = () => {};

export function useProfiles({ open, subscribe, reload }) {
  openProfile = open;
  reloadProfiles = reload;
  subscribe((list) => {
    const known = new Set((state.profiles || []).map((p) => p.id));
    const added = list.find((p) => !known.has(p.id));
    // Rules typed by hand from the set-up are what it goes on with.
    if (added && state.own) { state.pick = added.id; state.own = false; }
    state.profiles = list;
    if (isOpen() && state.editing) render();
    if (state.real?.account) load(); // the tracked one may be what changed
  });
}

export function initPropGuard({ tz, openDemo } = {}) {
  if (tz) state.tz = tz;
  if (openDemo) state.openDemo = openDemo;
  // demo.js reads the demo; what it finds is weighed here too.
  document.addEventListener("demo-read", (ev) => {
    const best = state.demo?.best, now = fromDemo(ev.detail);
    if (now && state.demo?.standing.dayKey === now.standing.dayKey) now.best = best;
    state.demo = now;
    settle();
  });
  $("#guard-pill")?.addEventListener("click", (ev) => toggle(ev.currentTarget));
  onLive("prop", () => load());
  onLive("resync", () => load());
  // A position's value moves with its price.
  const repaint = paced(refresh);
  onLive("quote", (q) => { if ([state.real, state.demo].some((v) => holds(v, q.symbol))) repaint(); });
  load();
  // The day turns over on the server's next read; once a minute is enough.
  setInterval(load, 60 * 1000);
  document.addEventListener("visibilitychange", () => { if (!document.hidden) load(); });
}

const load = guard(async () => {
  state.real = await api("/api/prop/account");
  settle();
  document.dispatchEvent(new Event("prop-read"));
});

/* ── which account ──────────────────────────────────────────────────── */

const CHOICE = "guard.of"; // {of: "demo"|"real", when}: the tab last pressed on this device

function choice() {
  try { return JSON.parse(localStorage.getItem(CHOICE) || "null"); } catch { return null; }
}

// at is when an account was last set up, started or turned to, by the server's
// clock; when is both at once: a pressed tab holds until either is so anew.
const at = (v) => Date.parse(v?.picked || v?.account?.balanceAt) || 0;
const when = (real, demo) => `${at(real)}|${at(demo)}`;

function choose(of) {
  try { localStorage.setItem(CHOICE, JSON.stringify({ of, when: when(state.real, state.demo) })); } catch { /* private window */ }
  settle();
  changed(); // the Pano's card is about the same one
}

// inUse is the account the guard is about, of the real one followed and the
// demo: the only one there is, or the one last set up, started or turned to.
export function inUse(real, demo, chosen = choice()) {
  if (!demo) return real;
  if (!real?.standing) return demo;
  if (chosen?.when === when(real, demo)) return chosen.of === "real" ? real : demo;
  return at(real) > at(demo) ? real : demo;
}

// fromDemo is a demo's view (/api/demo) in the shape of a followed account, null
// for one that is held to no rules or has ended.
export function fromDemo(v) {
  const a = v?.account, t = v?.trial, p = a?.rules;
  if (!t || a.state !== "open") return null;
  const made = (x, price) => ((x.side === "short" ? x.entry - price : price - x.entry) * x.contract * x.rate - lotCost(x)) * x.lots;
  return {
    trial: v, equity: v.equity, profile: { ...p, name: a.name }, account: { balance: a.start }, taken: a.taken || 0, funded: !!v.books?.[a.name]?.pays, picked: a.picked,
    standing: {
      dayKey: `${a.id}|${t.nextReset}`, nextReset: t.nextReset, balance: a.balance, dayStart: t.dayStart, today: t.today,
      dailyFloor: t.dayFloor, dailyLimit: t.dayFloor === null ? 0 : t.dayStart - t.dayFloor,
      maxFloor: t.maxFloor, maxLimit: p.initialBalance * p.maxLossPct / 100,
      target: t.progress.target > 0 ? a.start + t.progress.target : null,
    },
    positions: v.positions.map((x) => ({ ...x, contractSize: x.contract, stopLoss: x.stop > 0 ? made(x, x.stop) : 0 })),
  };
}

function settle() {
  state.view = inUse(state.real, state.demo);
  refresh();
}

// propAccount says whether it is known yet if an account is followed or a
// demo runs under a firm's rules, and if one does: the first steps ask
// (steps.js).
export const propAccount = () => ({ read: !!state.real, tracked: !!state.real?.account || !!state.demo });

function refresh() {
  paintPill(measure());
  // Whichever is shown, the other one's limit is not to be passed in silence.
  for (const v of [state.real, state.demo]) warn(v);
  primeTicket(measure(state.real));
  if (!isOpen() || state.editing) return;
  if (state.view?.standing) render();
  else close(); // the demo it showed has ended
}

// primeTicket puts the account's equity into the order ticket's balance, so a
// risk percentage sizes against the real account — unless the field was typed
// in, and never while the ticket is open, where it would move under the hand.
// The ticket writes to the Journal, which a demo is not kept in by hand.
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

// holds says if an account's worth moves with a symbol's price.
export const holds = (view, symbol) => !!view?.positions?.some((p) => p.symbol === symbol);

// mark is the price a position would close at now: a long sells at the bid, a
// short buys back at the ask.
function mark(p) {
  const q = marketQuote(p.symbol);
  if (!q) return null;
  const px = p.side === "short" ? (q.ask || q.price) : (q.bid || q.price);
  return px > 0 ? px : null;
}

function floating(p) {
  const px = mark(p);
  if (px === null || !p.rate) return p.float ?? null; // a demo's comes priced
  const move = p.side === "short" ? p.entry - px : px - p.entry;
  return (move * p.contractSize * p.rate - lotCost(p)) * p.lots;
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
    if (p.stop > 0 && p.rate > 0) ifStops += p.stopLoss; // 0 for one moved to the entry
    else unstopped++;
  }
  const equity = st.balance + open;
  // A demo is weighed by the sums its own pane shows (demotrials.js), so that
  // the two never say different things.
  if (view.trial) {
    view.best = Math.max(view.best ?? equity, equity);
    const s = standing(view.trial, equity, view.best);
    const room = (x) => x && { ...x, afterStops: st.balance + ifStops - x.floor };
    const day = room(s.day), most = room(s.most);
    const nearer = !day ? most : !most ? day : day.left <= most.left ? day : most;
    return { st, equity, open, unpriced, ifStops, unstopped, daily: day, overall: most, binding: nearer,
      target: s.goal && { level: st.target, left: s.goal.left, done: s.goal.done }, kind: nearer === day ? "günlük" : "toplam" };
  }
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

// propRisk tells the order ticket what a stop would do to the real account: the
// share of today's remaining loss it spends. null without one.
export function propRisk(amount) {
  const m = measure(state.real);
  if (!m?.binding || !(amount > 0)) return null;
  const left = m.binding.left;
  return { left, share: left > 0 ? amount / left : Infinity, kind: m.kind };
}

/* ── pill ───────────────────────────────────────────────────────────── */

function level(m) {
  if (!m?.binding) return "idle";
  const b = m.binding;
  return b.left <= 0 ? "breach" : nearness(b.left / b.limit);
}

// whose names the account where there could be two.
const whose = () => (state.view.trial ? "demo " : state.demo ? "gerçek " : "");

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
  if (!m?.binding) { // no account, or a demo under no limit
    const why = state.view?.error;
    pill.replaceChildren(shield, el("span", { class: "gp-label", text: "Prop" }));
    pill.title = why || "Prop hesabı: günlük ve toplam zarar limitine kalan. Kurmak için tıkla.";
    return;
  }
  // A limit that only stops the day is no breach: the account lives on.
  const text = lv !== "breach" ? money(m.binding.left) : pausesDay(m) ? "BUGÜN DUR" : "İHLAL";
  // How much of the nearer limit is left, as a bar beside the figure: the room
  // is read at a glance, the colour says how worried to be.
  pill.replaceChildren(shield,
    el("span", { class: "gp-label", text: `${whose()}${m.kind}` }),
    el("span", { class: "gp-val", text }),
    meterBar(m.binding.limit > 0 ? m.binding.left / m.binding.limit : 0));
  pill.title = [
    `${state.view.trial ? "Demo · " : ""}${state.view.profile.name}`,
    `Net değer ${money(m.equity)}`,
    m.daily ? `Günlük kalan ${money(m.daily.left)} (taban ${money(m.daily.floor)})` : null,
    m.overall ? `Toplam kalan ${money(m.overall.left)} (taban ${money(m.overall.floor)})` : null,
  ].filter(Boolean).join("\n");
}

// news is what to announce of an account, once per prop day: the moments
// today's loss passes half, four fifths and all of the daily limit. A level
// already passed when the page loads is not news and is only shown.
export function news(v) {
  const m = measure(v);
  if (!m?.daily) return null;
  const key = m.st.dayKey;
  const reached = LEVELS.filter((l) => m.daily.used >= l).length;
  const before = state.crossed.get(key);
  if (reached <= (before ?? -1)) return null;
  state.crossed.set(key, reached);
  if (before === undefined) return null;
  const l = LEVELS[reached - 1];
  if (v.trial && l >= 1) return null; // the server ends or pauses it there, and says so itself
  const text = l >= 1
    ? v.profile.dailyPauses
      ? "⛔ Günlük zarar limiti doldu: firma bugünlük işlemi durdurur, hesap açık kalır"
      : `⛔ Günlük zarar limiti aşıldı: net değer ${money(m.equity)}, taban ${money(m.daily.floor)}`
    : `⚠ ${v.trial ? "Demo: günlük" : "Günlük"} zarar limitinin %${Math.round(l * 100)}${l === 0.5 ? "'si" : "'i"} kullanıldı · kalan ${money(m.daily.left)}`;
  return { text, bad: l >= 1, tag: `guard-${key}-${reached}` };
}

function warn(v) {
  const n = news(v);
  if (!n) return;
  toast(n.text, n.bad);
  chime();
  try {
    if ("Notification" in window && Notification.permission === "granted") new Notification(n.text, { tag: n.tag });
  } catch { /* the toast and the sound remain */ }
}

/* ── panel ──────────────────────────────────────────────────────────── */

function popover() {
  let pop = $("#guard-pop");
  if (!pop) {
    pop = el("div", { id: "guard-pop", class: "popover guard-pop", hidden: "", role: "dialog", "aria-label": "Prop hesabı" });
    document.body.append(pop);
    document.addEventListener("pointerdown", (ev) => {
      // A dialog opened from here (the rules, a question) is not outside it.
      if (!pop.hidden && !pop.contains(ev.target) && !ev.target.closest?.("#guard-pill, dialog")) close();
    }, true);
    document.addEventListener("keydown", (ev) => {
      if (ev.key === "Escape" && !pop.hidden && !document.querySelector("dialog[open]")) close();
    });
  }
  return pop;
}

const isOpen = () => !!$("#guard-pop") && !$("#guard-pop").hidden;

function close() {
  $("#guard-pop").hidden = true;
  Object.assign(state, { editing: false, choosing: false, preset: null, pick: 0 });
}

const toggle = guard(async (anchor) => {
  const pop = popover();
  if (!pop.hidden) { close(); return; }
  state.profiles = await api("/api/prop/profiles").catch(() => []);
  state.editing = !state.view?.standing;
  pop.hidden = false;
  render();
  const a = anchor.getBoundingClientRect();
  const w = pop.getBoundingClientRect().width;
  pop.style.top = `${Math.round(a.bottom + 6)}px`;
  pop.style.left = `${Math.round(Math.max(8, Math.min(a.right - w, innerWidth - w - 8)))}px`;
  load();
  // Which phase comes after the account's own, for the way to it.
  if (state.real?.profile?.program) {
    state.presets = await loadPresets().catch(() => null);
    if (isOpen() && !state.editing) render();
  }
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
    state.drawn = "";
    pop.replaceChildren(...form());
    return;
  }
  const m = measure();
  const p = v.profile;
  const st = v.standing, demo = !!v.trial, cash = cashOf(p);
  const tab = (of, text) => el("button", { type: "button", class: "tf-chip" + ((of === "demo") === demo ? " on" : ""), "aria-pressed": String((of === "demo") === demo), text, onclick: () => { choose(of); render(); } });
  const parts = [
    el("div", { class: "pop-head guard-head" }, [
      el("div", {}, [
        el("div", { text: demo ? p.name : profileName(p) }),
        el("div", { class: "guard-sub", title: demo ? null : "Firmadaki gerçek hesabını izler; demo işlemlerin buna sayılmaz. Platformdan saparsa Bakiye'den düzelt.", text: demo ? "demo hesabın" : "gerçek hesabın" }),
      ]),
      demo ? null : el("button", { type: "button", class: "ghost small", text: "Bakiye", title: "Platformdaki bakiyeyi gir", onclick: () => { state.editing = true; render(); } }),
    ]),
    // Both there: which one the figures, and the one in the top bar, are of.
    state.demo && state.real?.standing ? el("div", { class: "tf-chips guard-of", role: "group", "aria-label": "Hangi hesap" }, [tab("demo", "Demo"), tab("real", "Gerçek hesap")]) : null,
    // Between losing and passing on one bar, as on Pano and in the demo's pane;
    // under its two ends what is left on either side, in words.
    el("div", { class: "guard-stand" }, [
      standRow({ floor: m.overall?.floor, start: p.initialBalance, target: m.target?.level, now: m.equity, taken: v.taken, day: m.daily?.floor, unit: unitOf(p) }, "", [],
        el("span", { class: "st-worth", "data-money": "", text: `net değer ${cash(m.equity)}`, title: `Net değer = bakiye + açık K/Z\n= ${money(st.balance)} ${plus(m.open)}` })),
      m.binding || m.target ? el("div", { class: "guard-ends" }, [toLose(m, v) || el("div"), toPass(m, v)]) : null,
      !demo && m.target?.left <= 0 && nextPhase(state.presets, p) ? el("button", { type: "button", class: "primary small guard-next", text: passed(nextPhase(state.presets, p)), onclick: () => advance(p, nextPhase(state.presets, p)) }) : null,
    ]),
    el("div", { class: "guard-rows" }, [
      stopsRow(m, cash),
      otherLimit(m, v),
      row("Prop gününde kapanan", `${change(st.today)}\u00a0${unitOf(p)}`, cls(st.today),
        `Bu prop gününde (${clock(st.nextReset)} sıfırlamasından beri) kapanan işlemlerin K/Z toplamı`),
      row("Bakiye", cash(st.balance), "", demo
        ? `Bakiye = başlangıç + kapanan işlemler${v.taken ? " − çekilen" : ""}\n= ${money(v.account.balance)} ${plus(st.balance + v.taken - v.account.balance)}${v.taken ? ` ${plus(-v.taken)}` : ""}`
        : "Bakiye = girdiğin bakiye + o andan sonra Journal'da kapanan lotlu işlemlerin K/Z'si" + `\n= ${money(v.account.balance)} (${stamp(v.account.balanceAt)}) ${plus(st.sinceAnchor || 0)}`),
      v.taken ? row("Çekilen ödeme", cash(v.taken), "", "Fonlanmış hesaptan alınan ödeme: bakiyeden düşer, zarar sayılmaz") : null,
      m.unpriced ? el("div", { class: "gr warn", text: `${m.unpriced} pozisyonun fiyatı yok` }) : null,
    ]),
    positions(v.positions, m, unitOf(p)),
    el("div", { class: "guard-foot muted" }, demo ? [
      el("div", { class: "guard-links" }, [
        el("button", { type: "button", class: "linkish", text: "Demoyu aç", onclick: () => { close(); state.openDemo(); } }),
        state.real?.standing ? null : el("button", { type: "button", class: "linkish", id: "guard-follow", text: "Gerçek hesabımı izle", onclick: () => { Object.assign(state, { editing: true, choosing: true }); render(); } }),
      ]),
    ] : [
      v.unsized ? el("div", { class: "guard-warn", text: `${v.unsized} canlı işlemde lot yok; hesaba katılamadı.` }) : null,
      el("div", { class: "guard-links" }, [el("button", { type: "button", class: "linkish", id: "guard-try", text: "Bu kurallarla demo başlat", onclick: tryOnDemo(p) })]),
    ]),
  ].filter(Boolean);
  // The same account's again: only the figures have moved.
  const key = JSON.stringify([demo, p]), old = [...pop.childNodes];
  if (state.drawn === key && old.length === parts.length && parts.every((x, i) => amend(old[i], x))) return;
  state.drawn = key;
  pop.replaceChildren(...parts);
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

const unitOf = (p) => (p.currency === "USD" || !p.currency ? "$" : p.currency);
const cashOf = (p) => (v) => `${money(v)}\u00a0${unitOf(p)}`; // never broken before its sign
const trails = (p) => String(p.maxLossMode).startsWith("trailing");

// side is what is left towards one end of the bar: the figure, what comes of it,
// and a note.
const side = (tone, figure, words, note, tip) => el("div", { class: `guard-end ${tone}` }, [
  el("b", { "data-money": "", title: tip, text: figure }),
  el("span", { text: words }),
  note ? el("small", { text: note }) : null,
]);

// limitTip is how a limit's room is worked out.
function limitTip(m, v, x) {
  const p = v.profile, demo = !!v.trial, open = demo ? "gün başı" : "gün başı bakiye";
  return x === m.daily
    ? `Kalan = net değer − günlük taban = ${money(m.equity)} − ${money(x.floor)}` +
      `\nGünlük taban = ${open} − ${p.dailyOfDayStart ? open : "başlangıç"} × %${pctOf(p.dailyLossPct)} = ${money(v.standing.dayStart)} − ${money(x.limit)}`
    : `Kalan = net değer − toplam taban = ${money(m.equity)} − ${money(x.floor)}\n${floorRule(p)}`;
}

// toLose is how much may still be lost and what comes after it, by the limit that
// is nearer; null under none.
function toLose(m, v) {
  const x = m.binding, p = v.profile, cash = cashOf(p);
  if (!x) return null;
  const day = x === m.daily, over = x.left <= 0, stops = day && !!p.dailyPauses;
  return side(over ? "breach" : nearness(x.left / x.limit),
    !over ? cash(x.left) : stops ? "BUGÜN DUR" : "İHLAL",
    over ? `limit ${cash(-x.left)} aşıldı` : stops ? "kaybedersen bugünlük durursun" : v.trial && !v.funded ? "kaybedersen kalırsın" : "kaybedersen hesap kapanır",
    day ? `günlük limit, yenilenme ${clock(v.standing.nextReset)}` : trails(p) ? "toplam limit, kârla yükselir" : "toplam limit",
    limitTip(m, v, x));
}

// toPass is what is still to be made, null in a phase without a target. It goes
// with the open trades, and a demo passes once they are closed; one that asks for
// days too does not pass by it alone.
function toPass(m, v) {
  const t = m.target, cash = cashOf(v.profile);
  if (!t) return null;
  const days = v.trial?.trial.progress.missing?.some((x) => x !== "target"), open = !!v.trial && v.positions.length > 0;
  const wants = v.trial ? asks(v.trial).join(" · ") : "";
  const tip = `Kalan = hedef bakiye − net değer = ${money(t.level)} − ${money(m.equity)}`;
  if (t.left <= 0) return side("reached", "hedef tamam", days ? "firmanın istediği günler dolunca geçersin" : open ? "açık işlemler kapanınca geçersin" : "", wants, tip);
  return side("", cash(t.left), days || !v.trial ? "kazanırsan hedef dolar" : "kazanırsan geçersin", wants || (open ? "açık işlemler kapanınca sayılır" : ""), tip);
}

const row = (name, value, tone = "", tip = "") => el("div", { class: "gr" }, [
  el("span", { text: name }),
  el("b", { class: tone, "data-money": "", title: tip || null, text: value }),
]);

// otherLimit is the limit that is further off, where there are two.
function otherLimit(m, v) {
  const x = m.binding === m.daily ? m.overall : m.daily;
  if (!x || !m.binding) return null;
  return row(x === m.daily ? `Günlük limite kalan (yenilenme ${clock(v.standing.nextReset)})` : "Toplam limite kalan",
    cashOf(v.profile)(x.left), "", limitTip(m, v, x));
}

// stopsRow answers the question to ask before adding a trade: if every open stop
// is hit, is the account still inside its limits?
function stopsRow(m, cash) {
  if (!state.view.positions.length || !m.binding) return null;
  if (m.unstopped) return el("div", { class: "gr bad", text: `${m.unstopped} pozisyonun stopu yok — zararı sınırsız` });
  const after = m.binding.afterStops;
  return row("Stoplar vurursa", after < 0 ? `limit ${cash(-after)} aşılır` : `limite ${cash(after)} kalır`, after < 0 ? "bad" : "",
    `Açık işlemlerin hepsi stop olursa net değer = ${money(m.st.balance + m.ifStops)}\nYakın olan limitin tabanı ${money(m.binding.floor)}`);
}

// positions are the open trades, with their sum over them from the second on.
function positions(list, m, unit) {
  if (!list?.length) return null;
  return el("div", { class: "guard-pos" }, [
    list.length > 1 ? el("div", { class: "gr" }, [el("span", { text: "Açık işlemler" }), el("b", { class: cls(m.open), "data-money": "", text: `${change(m.open)}\u00a0${unit}`,
      title: "Her açık pozisyon: (canlı fiyat − giriş) × lot × kontrat büyüklüğü × kur − komisyon ± swap\nLong satış, short alış fiyatından değerlenir (kapatınca alacağın fiyat)" })]) : null,
    ...list.map((p) => {
      const f = floating(p);
      return el("div", { class: "gp-row" }, [
        el("span", { class: "gp-sym", text: ticker(p.symbol) }),
        el("span", { class: `gp-side ${p.side}`, text: p.side === "short" ? "SAT" : "AL" }),
        el("span", { class: "gp-lots", text: `${p.lots} lot @ ${p.entry}` }),
        el("span", { class: `gp-pnl ${cls(f)}`, text: f === null ? (p.rate ? "fiyat yok" : "kur yok") : change(f) }),
      ]);
    }),
  ]);
}

function stamp(iso) {
  const ms = Date.parse(iso);
  const days = Math.floor((Date.now() - ms) / 86400e3);
  return days >= 1 ? `${days} gün önce ${clock(iso)}` : clock(iso);
}

/* ── setting the account up ─────────────────────────────────────────── */

// form is what the panel holds while nothing is tracked or something is being
// changed: which account it is, or only its balance.
function form() {
  const v = state.real;
  return v?.account && v?.profile && !state.choosing ? balanceForm(v) : setupForm(v);
}

const formHead = (title, back) => el("div", { class: "pop-head guard-head" }, [
  el("div", { text: title }),
  back ? el("button", { type: "button", class: "ghost small", text: "Vazgeç", onclick: back }) : null,
]);

const field = (text, input, title = null) => el("label", { class: "guard-field", title }, [text, input]);

// figures is what is read off the platform. Only the balance is needed; the
// day's opening and the peak matter to an account traded before now.
function figures(balance, more = "Bu hesapta daha önce işlem yaptım") {
  const num = (id, value, placeholder) => el("input", { id, type: "number", min: "0", step: "0.01", inputmode: "decimal", value: value ?? "", placeholder });
  const now = num("guard-balance", balance, "ör. 101250");
  const dayStart = num("guard-daystart", "", "boşsa güncel bakiye");
  const peak = num("guard-peak", "", "boşsa başlangıç ya da güncel bakiye");
  const peakRow = field("Gördüğün en yüksek bakiye (takipli limit için)", peak);
  return {
    now, all: [now, dayStart, peak],
    node: el("div", { class: "guard-fields" }, [
      field("Güncel bakiye", now, "Platformda gördüğün bakiyeyi gir; sonra kapanan işlemler Journal'dan kendiliğinden eklenir."),
      el("details", { class: "guard-more" }, [
        el("summary", { text: more }),
        el("div", { class: "guard-fields" }, [field("Bugünün başındaki bakiye", dayStart), peakRow]),
      ]),
    ]),
    trails: (p) => { peakRow.hidden = (p?.maxLossMode || "static") === "static"; },
    read: () => ({ balance: Number(now.value), dayStart: Number(dayStart.value) || 0, peak: Number(peak.value) || 0 }),
  };
}

// begin has the server go on from these figures and shows the account.
async function begin(profileId, numbers, said) {
  state.real = await post("/api/prop/account", { profileId, ...numbers });
  Object.assign(state, { editing: false, choosing: false, preset: null, pick: 0 });
  state.crossed.clear();
  toast(said);
  choose("real");
  render();
}

// changed tells the rest of the page that another account is tracked, or none.
function changed() {
  document.dispatchEvent(new Event("prop-read"));
  document.dispatchEvent(new Event("prop-changed"));
}

// tryOnDemo starts a demo under p's rules: a programme just picked, or a saved
// profile with whatever was changed in it.
const tryOnDemo = (p) => guard(async () => {
  const a = await post("/api/demo/start", p.id ? { profile: p.id } : { firm: p.firm, program: p.program, phase: p.phase, size: p.initialBalance });
  close();
  toast(`${a.name} başladı`);
  document.dispatchEvent(new Event("demo-started"));
  state.openDemo();
});

// setupForm asks which account it is, then where it is traded: on the demo here,
// or on the firm's own platform. The second goes on to what stands in it; a new
// account stands at its size, so the balance is there already.
function setupForm(v) {
  const saved = state.profiles || [];
  let chosen = null, typed = false;
  const nums = figures("");
  nums.now.addEventListener("input", () => { typed = true; });
  const sum = el("div", { class: "prop-sum" });
  const error = el("p", { class: "login-error", hidden: "" });
  const say = (text) => { error.textContent = text; error.hidden = false; };
  const edit = el("button", { type: "button", class: "linkish", text: "Kuralları düzenle", onclick: () => openProfile(chosen) });

  const show = (p) => {
    chosen = p;
    tail.hidden = !p;
    follow(false);
    error.hidden = true;
    for (const b of saves.children) b.classList.toggle("on", !!p?.id && Number(b.dataset.id) === p.id);
    if (!p) return;
    refill(sum, ...rulesOf(p).map(([k, x]) => rule(k, x)));
    edit.hidden = !p.id;
    nums.trails(p);
    if (!typed) nums.now.value = p.initialBalance;
  };
  const picker = propPicker({
    onPick: show,
    onOwn: () => { state.own = true; openProfile(null, { own: true }); },
  });
  const saves = el("div", { class: "tf-chips" }, saved.map((p) => el("button", {
    type: "button", class: "tf-chip", "data-id": String(p.id), text: profileName(p), onclick: () => { picker.clear(); show(p); },
  })));

  const save = guard(async () => {
    const n = nums.read();
    if (!(n.balance > 0)) { say("Bakiye gerekli"); return; }
    try {
      let id = chosen.id;
      if (!id) {
        // The same programme picked again brings the profile it made up to date.
        const same = saved.find((p) => p.name === chosen.name);
        id = (await post("/api/prop/profiles", { ...chosen, id: same?.id || 0 })).id;
      }
      await begin(id, n, `${profileName(chosen)} takipte`);
    } catch (err) { say(err.message); return; }
    reloadProfiles();
  });
  for (const i of nums.all) i.addEventListener("keydown", (ev) => { if (ev.key === "Enter") save(); });
  const where = el("div", { class: "guard-where" }, [
    el("div", { class: "guard-ways" }, [
      el("button", { type: "button", class: "primary small", id: "guard-demo", text: "Demo başlat", title: "Demo sanal parayla ve temiz bakiyeyle başlar, bu kurallara göre geçer ya da kalır.", onclick: (ev) => tryOnDemo(chosen)(ev) }),
      el("button", { type: "button", class: "ghost small", id: "guard-real", text: "Gerçek hesabımı izle", title: "Gerçek hesabını izlemek firmadaki hesabın içindir; demo işlemlerin ona sayılmaz.", onclick: () => follow(true) }),
    ]),
  ]);
  const real = el("div", { class: "guard-fields", hidden: "" }, [nums.node, error,
    el("div", { class: "guard-actions" }, [el("span"), el("button", { type: "button", class: "primary small", id: "guard-start", text: "Takibi başlat", onclick: save })])]);
  const follow = (on) => { where.hidden = on; real.hidden = !on; };
  const tail = el("div", { class: "guard-fields", hidden: "" }, [sum, edit, picker.note, where, real]);

  // The next phase of an account that is being followed is followed too.
  if (state.preset) picker.ready.then(() => { if (state.preset) { picker.set(state.preset); follow(true); } });
  else if (state.pick) show(saved.find((p) => p.id === state.pick) || null);
  return [
    formHead(v?.account ? "Hesabı değiştir" : "Prop firmanı seç",
      state.view?.standing ? () => { Object.assign(state, { editing: false, choosing: false, preset: null }); render(); } : null),
    el("div", { class: "guard-form" }, [
      // One set up before is a press away, ahead of the questions.
      saved.length ? el("div", { class: "guard-saved" }, [el("span", { text: "Kayıtlı profillerin" }), saves]) : null,
      picker.node,
      tail,
    ]),
  ];
}

// balanceForm is the tracked account's own: its balance as the platform shows
// it, and the ways to another account or to the programme's next phase.
function balanceForm(v) {
  const p = v.profile, nums = figures(v.account.balance, "Gün başını ya da en yüksek bakiyeyi de düzelt");
  nums.trails(p);
  const error = el("p", { class: "login-error", hidden: "" });
  const save = guard(async () => {
    const n = nums.read();
    try {
      if (!(n.balance > 0)) throw new Error("Bakiye gerekli");
      await begin(p.id, n, "Bakiye güncellendi");
    } catch (err) { error.textContent = err.message; error.hidden = false; }
  });
  for (const i of nums.all) i.addEventListener("keydown", (ev) => { if (ev.key === "Enter") save(); });
  const next = nextPhase(state.presets, p);
  return [
    formHead("Bakiyeyi güncelle",
      v.standing ? () => { state.editing = false; render(); } : null),
    el("div", { class: "guard-form" }, [
      el("div", { class: "guard-acct" }, [
        el("b", { text: profileName(p) }),
        el("div", { class: "guard-prof" }, [
          el("button", { type: "button", class: "linkish", text: "Hesabı değiştir", onclick: () => { state.choosing = true; render(); } }),
          el("button", { type: "button", class: "linkish", text: "Kuralları düzenle", onclick: () => openProfile(p) }),
          next ? el("button", { type: "button", class: "linkish", text: passed(next), onclick: () => advance(p, next) }) : null,
        ]),
      ]),
      nums.node, error,
      el("div", { class: "guard-actions" }, [
        el("button", {
          type: "button", class: "ghost small danger", text: "Hesabı kaldır",
          onclick: guard(async () => {
            if (!(await ask({ title: "Prop hesabı takibi kaldırılsın mı?", text: "Profil ve günlük kayıtları durur; yalnız takip kapanır.", ok: "Kaldır", danger: true }))) return;
            await del("/api/prop/account");
            state.real = null;
            state.editing = false;
            $("#guard-pop").hidden = true;
            await load();
            changed();
          }),
        }),
        el("button", { type: "button", class: "primary small", text: "Kaydet", onclick: save }),
      ]),
    ]),
  ];
}

const passed = (next) => (next === "Fonlanmış" ? "Fonlandım" : `${next}'${/[2]$/.test(next) ? "ye" : "e"} geçtim`);

// advance opens the set-up on the programme's next phase: a new account of the
// same size, whose own balance starts again.
function advance(p, next) {
  Object.assign(state, { editing: true, choosing: true, preset: { ...p, phase: next } });
  render();
}

// For tests and the console.
export const _guard = { state, measure, level };
