// Economic calendar: the countdown to the next release that matters, the
// week's list, and the badges those releases leave on the chart.
//
// The server downloads the calendar and sends the phone its warning
// (internal/calendar). Everything here is the part that needs a screen: the
// pill in the top bar counts down, turns amber inside the warning time and red
// inside the stand-aside window prop firms put around red-folder news.

import { $, el, api, post, toast, guard, onLive, css, extLink, facts } from "./core.js";
import { logicalToX } from "./coords.js";
import { chime, pushOnHere } from "./alerts.js";
import { onPane, togglePane, sidePane } from "./sidebar.js";

const IMPACT_LABEL = { high: "Yüksek etkili", medium: "Orta etkili", low: "Düşük etkili", holiday: "Tatil" };
const VIEW_KEY = "calendar.view";

const state = {
  events: [],       // every stored event near now, earliest first
  prefs: null,
  currencies: [],
  updated: null,
  error: "",
  source: "",
  phone: false,     // the account's messages reach Telegram or a browser's notifications
  view: readView(), // the list's grade filter: high | medium | all
  settings: false,  // the settings strip is open
  scrollToNext: false,
  tz: () => -new Date().getTimezoneOffset(),
  groups: [],       // matching timed events, one entry per moment
  badges: [],       // where the last frame put each moment's mark
  lastTick: Date.now(),
  warned: new Set(),
  onChange: () => {},
};

function readView() {
  try {
    const v = localStorage.getItem(VIEW_KEY);
    return v === "high" || v === "all" ? v : "medium";
  } catch { return "medium"; }
}

/* ── wiring ─────────────────────────────────────────────────────────── */

// initCalendar starts the countdown. tz supplies the chart's clock (minutes
// east of UTC), so times read the same here as on the chart's axis; onChange
// is told when the chart lines need repainting.
export function initCalendar({ tz, onChange } = {}) {
  if (tz) state.tz = tz;
  if (onChange) state.onChange = onChange;
  $("#cal-pill")?.addEventListener("click", (ev) => {
    // On the chart the calendar is a pane beside it; elsewhere a popover.
    if (!$("#view-chart")?.hidden) togglePane("calendar");
    else toggle(ev.currentTarget);
  });
  onPane("calendar", (open) => {
    if (!open) return;
    const pop = $("#cal-pop");
    if (pop) pop.hidden = true;
    state.scrollToNext = true;
    render();
    load();
  });
  onLive("calendar", () => load());
  load();
  // The server re-downloads hourly and says so; this covers a missed event and
  // a laptop waking from sleep.
  setInterval(load, 30 * 60 * 1000);
  document.addEventListener("visibilitychange", () => { if (!document.hidden) load(); });
  setInterval(tick, 1000);
}

const load = guard(async () => {
  const res = await api("/api/calendar");
  state.events = (res?.events || []).map((e) => ({ ...e, ms: Date.parse(e.time) }));
  state.prefs = res?.prefs || null;
  state.currencies = res?.currencies || [];
  state.updated = res?.updated ? Date.parse(res.updated) : null;
  state.error = res?.error || "";
  state.source = res?.source || "";
  state.phone = !!res?.phone;
  regroup();
  tick();
  if (isOpen()) render();
});

// matches mirrors calendar.Prefs.Matches on the server, which decides what the
// phone is warned of: both must agree on what "counts".
function matches(e, p = state.prefs) {
  if (!p) return false;
  if (e.impact !== "high" && !(e.impact === "medium" && p.impact === "medium")) return false;
  if (!p.currencies?.length || e.currency === "ALL") return true;
  return p.currencies.includes(e.currency);
}

const timed = (e) => !e.allDay && !e.tentative;

function regroup() {
  const out = [];
  for (const e of state.events) {
    if (!timed(e) || !matches(e)) continue;
    const last = out[out.length - 1];
    if (last && last.ms === e.ms) last.events.push(e);
    else out.push({ ms: e.ms, events: [e] });
  }
  state.groups = out;
  state.onChange();
}

/* ── countdown ──────────────────────────────────────────────────────── */

const windowMs = () => (state.prefs?.windowMin || 0) * 60000;
const leadMs = () => (state.prefs?.leadMin || 0) * 60000;

// status says where now stands against the releases: inside a window, waiting
// for the next one, or with nothing ahead.
export function calendarStatus(now = Date.now()) {
  const w = windowMs();
  for (const g of state.groups) {
    if (w && now >= g.ms - w && now <= g.ms + w) return { mode: "block", group: g };
    if (g.ms > now) return { mode: leadMs() && g.ms - now <= leadMs() ? "soon" : "next", group: g };
  }
  return { mode: "idle", group: null };
}

function tick() {
  const now = Date.now();
  const st = calendarStatus(now);
  paintPill(st, now);
  warn(state.lastTick, now);
  state.lastTick = now;
  if (isOpen()) updateCountdowns(now);
}

function headline(g) {
  const e = g.events[0];
  const more = g.events.length > 1 ? ` (+${g.events.length - 1})` : "";
  return `${e.currency} ${e.title}${more}`;
}

function paintPill(st, now) {
  const pill = $("#cal-pill");
  if (!pill) return;
  const g = st.group;
  pill.className = `cal-pill ${st.mode}` + (g?.events.some((e) => e.impact === "high") ? "" : g ? " medium" : "");
  const dot = el("span", { class: "cp-dot" });
  if (!g) {
    pill.replaceChildren(dot, el("span", { class: "cp-label", text: "Takvim" }));
    pill.title = state.error ? `Ekonomik takvim · son indirme hatası: ${state.error}` : "Ekonomik takvim · yaklaşan önemli haber yok";
    return;
  }
  let time, short;
  let label = headline(g);
  if (st.mode === "block") {
    // Before the print it counts to the release, after it to the end of the
    // window: either way, the time left before a trade may be opened again.
    short = time = now < g.ms ? `−${clock(g.ms - now)}` : `+${clock(g.ms + windowMs() - now)}`;
    label = (now < g.ms ? "⛔ " : "⛔ yayımlandı · ") + label;
  } else {
    time = countdown(g.ms - now);
    short = about(g.ms - now);
  }
  pill.replaceChildren(dot, el("span", { class: "cp-label", text: label }), el("span", { class: "cp-time" }, [
    el("span", { class: "cp-full", text: time }), el("span", { class: "cp-about", text: short })]));
  pill.title = `${g.events.map((e) => `${e.currency} · ${e.title}`).join("\n")}\n${stamp(g.ms)} (${tzLabel()})` +
    (state.prefs?.windowMin ? `\nİşlem açma: ±${state.prefs.windowMin} dk` : "");
}

// clock is m:ss, for the last minutes.
function clock(ms) {
  const s = Math.max(0, Math.ceil(ms / 1000));
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;
}

function countdown(ms) {
  if (ms < 3600e3) return clock(ms);
  const m = Math.floor(ms / 60000);
  const d = Math.floor(m / 1440), h = Math.floor((m % 1440) / 60), mm = m % 60;
  return d ? `${d} g ${h} sa` : `${h} sa ${mm} dk`;
}

// about is the countdown for a phone's bar, which keeps its room for the page's
// name: to the nearest hour or day, and to the second in the last hour.
function about(ms) {
  if (ms < 3600e3) return clock(ms);
  const h = Math.round(ms / 3600e3);
  return h < 24 ? `~${h} sa` : `~${Math.round(ms / 86400e3)} g`;
}

// warn tells the page once when a release enters its warning time and once
// when its window opens. Only crossings that happen while the page is open
// count: a page opened ten minutes before CPI shows it in the pill rather than
// announcing a warning that is no longer news.
function warn(from, to) {
  if (!state.prefs || to - from > 10000) return; // asleep, or just loaded
  for (const g of state.groups) {
    const lead = leadMs(), w = windowMs();
    if (lead && cross(g.ms - lead, from, to)) {
      announce(`📅 ${Math.round(lead / 60000)} dk sonra: ${headline(g)}`, g, "lead");
    }
    if (w && cross(g.ms - w, from, to)) {
      announce(`⛔ Haber penceresi: ${headline(g)} · ${state.prefs.windowMin} dk işlem açma`, g, "window");
    }
  }
}

const cross = (at, from, to) => at > from && at <= to;

function announce(text, g, kind) {
  const key = `${g.ms}:${kind}`;
  if (state.warned.has(key)) return;
  state.warned.add(key);
  toast(text);
  chime();
  try {
    // The server's warning comes as this browser's notification already.
    const pushed = pushOnHere() && state.prefs?.telegram;
    if (!pushed && "Notification" in window && Notification.permission === "granted") {
      new Notification(text, { body: g.events.map((e) => `${e.currency} · ${e.title}`).join("\n"), tag: `cal-${key}` });
    }
  } catch { /* the toast and the sound remain */ }
}

/* ── times on the chart's clock ─────────────────────────────────────── */

const DAYS = ["Pazar", "Pazartesi", "Salı", "Çarşamba", "Perşembe", "Cuma", "Cumartesi"];
const MONTHS = ["Ocak", "Şubat", "Mart", "Nisan", "Mayıs", "Haziran", "Temmuz", "Ağustos", "Eylül", "Ekim", "Kasım", "Aralık"];
const pad = (n) => String(n).padStart(2, "0");

// zoned turns an instant into a Date whose UTC fields read as the chart's
// clock — the same trick the axis uses.
const zoned = (ms) => new Date(ms + state.tz() * 60000);

function tzLabel() {
  const m = state.tz();
  const h = Math.trunc(m / 60), r = Math.abs(m % 60);
  return `UTC${m >= 0 ? "+" : "−"}${Math.abs(h)}${r ? ":" + pad(r) : ""}`;
}

const hm = (ms) => { const d = zoned(ms); return `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}`; };
const dayKey = (ms) => zoned(ms).toISOString().slice(0, 10);

function stamp(ms) {
  const d = zoned(ms);
  return `${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]} ${DAYS[d.getUTCDay()]} ${hm(ms)}`;
}

function dayTitle(key) {
  const today = dayKey(Date.now());
  const tomorrow = dayKey(Date.now() + 86400e3);
  const d = new Date(`${key}T00:00:00Z`);
  const name = `${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]} ${DAYS[d.getUTCDay()]}`;
  return key === today ? `Bugün · ${name}` : key === tomorrow ? `Yarın · ${name}` : name;
}

/* ── the list ───────────────────────────────────────────────────────── */

function popover() {
  let pop = $("#cal-pop");
  if (!pop) {
    pop = el("div", { id: "cal-pop", class: "popover cal-pop", hidden: "", role: "dialog", "aria-label": "Ekonomik takvim" });
    document.body.append(pop);
    document.addEventListener("pointerdown", (ev) => {
      if (!pop.hidden && !pop.contains(ev.target) && !ev.target.closest?.("#cal-pill")) pop.hidden = true;
    }, true);
    document.addEventListener("keydown", (ev) => {
      if (ev.key === "Escape" && !pop.hidden) pop.hidden = true;
    });
  }
  return pop;
}

// target is where the list is shown: the popover when it is up (opened from
// another page), else the side panel's pane when that is open.
function target() {
  const pop = $("#cal-pop");
  if (pop && !pop.hidden) return pop;
  return sidePane() === "calendar" ? $("#sp-cal") : null;
}

const isOpen = () => !!target();

function toggle(anchor) {
  const pop = popover();
  if (!pop.hidden) { pop.hidden = true; return; }
  pop.hidden = false;
  state.scrollToNext = true;
  render();
  // Below the pill, kept on screen.
  const a = anchor.getBoundingClientRect();
  const w = pop.getBoundingClientRect().width;
  pop.style.top = `${Math.round(a.bottom + 6)}px`;
  pop.style.left = `${Math.round(Math.max(8, Math.min(a.right - w, innerWidth - w - 8)))}px`;
  load();
}

function shownInList(e) {
  const p = state.prefs;
  if (p?.currencies?.length && e.currency !== "ALL" && !p.currencies.includes(e.currency)) return false;
  if (state.view === "high") return e.impact === "high";
  if (state.view === "medium") return e.impact === "high" || e.impact === "medium";
  return true;
}

// weekRows is the week as the list shows it: a heading a day, its events
// under it, and a line that says why when there are none.
function weekRows(now, st, shown) {
  const list = state.events.filter(shown);

  const days = new Map();
  for (const e of list) {
    const k = dayKey(e.ms);
    if (!days.has(k)) days.set(k, []);
    days.get(k).push(e);
  }
  const today = dayKey(now);

  const body = [];
  for (const [k, evs] of days) {
    body.push(el("div", { class: "cal-day" + (k === today ? " today" : ""), text: dayTitle(k) }));
    for (const e of evs) body.push(row(e, now, st));
  }
  if (!body.length) {
    body.push(el("div", { class: "muted cal-empty", text: state.events.length
      ? "Bu süzgeçle gösterilecek olay yok."
      : state.error ? `Takvim indirilemedi: ${state.error}` : "Takvim henüz indirilmedi; birkaç dakika içinde gelir." }));
  }
  return body;
}

// calendarWeek is the Haberler page's column: from today on, the releases of
// medium and high impact in the currencies followed. It is read once a
// minute; the countdown to the second is the top bar's.
export function calendarWeek() {
  const now = Date.now(), today = dayKey(now);
  const mine = state.prefs?.currencies;
  return weekRows(now, calendarStatus(now), (e) => dayKey(e.ms) >= today && (e.impact === "high" || e.impact === "medium")
    && (!mine?.length || e.currency === "ALL" || mine.includes(e.currency)));
}

function render() {
  const pop = target();
  if (!pop) return;
  const now = Date.now();
  const st = calendarStatus(now);
  const body = weekRows(now, st, shownInList);

  // A re-render while open (a refresh, a filter) keeps the reader's place; the
  // first one after opening goes to what is coming up next.
  const kept = pop.querySelector(".cal-body")?.scrollTop;
  pop.replaceChildren(...[
    el("div", { class: "pop-head cal-head" }, [
      el("div", {}, [
        el("div", { text: "Ekonomik takvim" }),
        el("div", { class: "cal-sub", text: subline(now) }),
      ]),
      el("button", {
        type: "button", class: "ghost small" + (state.settings ? " on" : ""), title: "Uyarı ayarları", text: "⚙",
        onclick: () => { state.settings = !state.settings; render(); },
      }),
    ]),
    state.settings ? settings() : null,
    el("div", { class: "cal-filters" }, [
      el("div", { class: "tf-chips", role: "group", "aria-label": "Etki" }, [["high", "Yüksek"], ["medium", "Orta ve yüksek"], ["all", "Hepsi"]].map(([v, label]) => el("button", {
        type: "button", class: "tf-chip" + (state.view === v ? " on" : ""), text: label,
        title: "Listede gösterilecek etki düzeyi (yalnız bu liste)",
        onclick: () => { state.view = v; try { localStorage.setItem(VIEW_KEY, v); } catch { /* a preference */ } render(); },
      }))),
      currencyChips(),
    ]),
    el("div", { class: "cal-body" }, body),
    // A legend in the rows' own marks; when the next week arrives is a tip.
    el("div", { class: "cal-foot muted", title: "Takvim haftalık yayımlanır; gelecek haftanınki pazar günü gelir." }, [
      el("span", { class: "cal-row imp-high cal-key" }, [el("span", { class: "cal-imp" }), "yüksek etki"]),
      el("span", { class: "cal-row imp-medium cal-key" }, [el("span", { class: "cal-imp" }), "orta etki"]),
    ]),
  ].filter(Boolean));
  const scroller = pop.querySelector(".cal-body");
  if (state.scrollToNext) {
    state.scrollToNext = false;
    const next = pop.querySelector(".cal-row.next") || pop.querySelector(".cal-row.future") || pop.querySelector(".cal-day.today");
    if (next) scroller.scrollTop = Math.max(0, next.offsetTop - scroller.offsetTop - 40);
    else scroller.scrollTop = scroller.scrollHeight;
  } else if (kept !== undefined) {
    scroller.scrollTop = kept;
  }
}

function subline(now) {
  const parts = [state.source || "takvim"];
  if (state.updated) parts.push(`güncellendi ${ago(now - state.updated)}`);
  parts.push(`saatler ${tzLabel()}`);
  if (state.error) parts.push(`son deneme: ${state.error}`);
  return parts.join(" · ");
}

function ago(ms) {
  const m = Math.round(ms / 60000);
  if (m < 1) return "az önce";
  if (m < 60) return `${m} dk önce`;
  const h = Math.round(m / 60);
  return h < 48 ? `${h} sa önce` : `${Math.round(h / 24)} gün önce`;
}

function row(e, now, st) {
  const past = timed(e) ? e.ms + windowMs() < now : dayKey(e.ms) < dayKey(now);
  const isNext = !!st.group && st.group.ms === e.ms && matches(e);
  const cls = ["cal-row", `imp-${e.impact}`, past ? "past" : "future", isNext ? "next" : "", matches(e) ? "counts" : ""].filter(Boolean).join(" ");
  const when = e.allDay ? "gün boyu" : e.tentative ? "belirsiz" : hm(e.ms);
  const nums = [e.forecast && `Beklenti ${e.forecast}`, e.previous && `Önceki ${e.previous}`].filter(Boolean).join(" · ");
  return el("div", { class: cls, "data-ms": String(e.ms) }, [
    el("span", { class: "cal-time", text: when }),
    el("span", { class: "cal-imp", title: IMPACT_LABEL[e.impact] || e.impact }),
    el("span", { class: "cal-ccy", text: e.currency === "ALL" ? "Tümü" : e.currency }),
    el("span", { class: "cal-title", title: e.title }, [e.url ? extLink(e.url, e.title) : document.createTextNode(e.title)]),
    el("span", { class: "cal-nums facts", title: "Beklenti ve önceki değer" }, facts(nums)),
    el("span", { class: "cal-left", text: isNext ? countdown(e.ms - now) : "" }),
  ]);
}

function updateCountdowns(now) {
  const st = calendarStatus(now);
  for (const node of target()?.querySelectorAll(".cal-row.next .cal-left") || []) {
    const ms = Number(node.parentElement.dataset.ms);
    node.textContent = st.group && st.group.ms === ms ? (st.mode === "block" ? "⛔" : countdown(ms - now)) : "";
  }
}

function currencyChips() {
  const p = state.prefs;
  const all = !p?.currencies?.length;
  const set = (list) => savePrefs({ currencies: list });
  return el("div", { class: "tf-chips cal-ccys", role: "group", "aria-label": "Para birimleri" }, [
    el("button", {
      type: "button", class: "tf-chip" + (all ? " on" : ""), text: "Hepsi",
      title: "Her para biriminin haberi geri sayıma girer", onclick: () => set([]),
    }),
    ...state.currencies.map((c) => el("button", {
      type: "button", class: "tf-chip" + (!all && p.currencies.includes(c) ? " on" : ""), text: c,
      title: "Bu para biriminin haberleri geri sayıma, uyarılara ve grafiğe girer",
      // Read at click time, not render time: a second click before the first
      // save came back would otherwise start from the list before it.
      onclick: () => {
        const cur = state.prefs?.currencies || [];
        set(cur.includes(c) ? cur.filter((x) => x !== c) : [...cur, c]);
      },
    })),
  ]);
}

function settings() {
  const p = state.prefs || {};
  const sel = (key, options, title) => el("select", {
    title,
    onchange: (ev) => savePrefs({ [key]: isNaN(Number(ev.target.value)) ? ev.target.value : Number(ev.target.value) }),
  }, options.map(([v, label]) => el("option", { value: String(v), text: label, selected: String(p[key]) === String(v) ? "" : null })));
  // A box that cannot take effect is shown off, whatever is stored behind it.
  const check = (key, label, title, disabled = false) => el("label", { class: "check", title }, [
    el("input", {
      type: "checkbox", checked: p[key] && !disabled ? "" : null, disabled: disabled ? "" : null,
      onchange: (ev) => savePrefs({ [key]: ev.target.checked }),
    }),
    document.createTextNode(" " + label),
  ]);
  return el("div", { class: "cal-settings" }, [
    el("label", {}, ["Geri sayım ", sel("impact", [["high", "yalnız yüksek etkili"], ["medium", "orta ve yüksek etkili"]], "Hangi haberler geri sayılır, uyarılır ve grafikte gösterilir")]),
    el("label", {}, ["Uyarı ", sel("leadMin", [[0, "kapalı"], [5, "5 dk önce"], [10, "10 dk önce"], [15, "15 dk önce"], [30, "30 dk önce"], [60, "1 saat önce"]], "Haberden ne kadar önce haber verilsin")]),
    el("label", {}, ["Yasak penceresi ", sel("windowMin", [[0, "yok"], [1, "±1 dk"], [2, "±2 dk"], [3, "±3 dk"], [5, "±5 dk"], [10, "±10 dk"], [15, "±15 dk"]], "Haberin öncesi ve sonrasında işlem açılmaması gereken süre (FTMO ve çoğu firma ±2 dk)")]),
    check("telegram", "Telefona", state.phone ? "Uyarı Telegram'a ya da bildirim olarak da gitsin" : "Telegram ya da bildirim açık değil — Alarmlar penceresinden aç", !state.phone),
    check("chartLines", "Grafikte işaret", "Haberler gün içi grafiklerin altında para birimi rozetiyle görünsün"),
  ]);
}

// savePrefs applies a change at once and saves it behind any save still in
// flight, so quick clicks land in order and each starts from the last one.
let saving = Promise.resolve();
function savePrefs(change) {
  const next = { ...state.prefs, ...change };
  state.prefs = next;
  regroup();
  tick();
  render();
  saving = saving
    .then(() => post("/api/calendar/prefs", next))
    .then((saved) => {
      if (state.prefs !== next) return; // a later change is already on its way
      state.prefs = saved;
      regroup();
      render();
    })
    .catch((err) => {
      toast(err.message, true);
      load(); // back to what the server holds
    });
}

/* ── chart badges ───────────────────────────────────────────────────── */

// paintCalendar marks the matching releases on an intraday chart the way
// TradingView marks its events: the country's flag in a circle at the foot
// of the pane, at the moment, ringed in the release's colour, one per
// currency and overlapping; under them, when wide enough to see, the window
// around it as a thin strip. The candles above stay clear; the flags under
// the pointer name the release (calendarAt). view supplies the chart's time
// scale, its time→index mapping (which runs past the last bar, so the rest of
// the week shows ahead of price) and bar length.
// nextReleases is the dashboard's list: the next n moments with releases the
// trader follows, each with its countdown.
export function nextReleases(n = 4, now = Date.now()) {
  return state.groups.filter((g) => g.ms > now - windowMs()).slice(0, n)
    .map((g) => ({ ms: g.ms, events: g.events, high: g.events.some((e) => e.impact === "high"), left: g.ms > now ? countdown(g.ms - now) : "şimdi" }));
}

// calendarFlags and setCalendarFlags are the chart's layers menu: the news
// flags under an intraday chart, a setting kept on the server.
export const calendarFlags = () => !!state.prefs?.chartLines;

export function setCalendarFlags(on) {
  if (state.prefs) savePrefs({ chartLines: on });
}

export function paintCalendar(ctx, env, view) {
  state.badges = [];
  if (!state.prefs?.chartLines || !state.groups.length) return;
  if (!view.barSeconds || view.barSeconds > 14400) return; // daily and up: every flag would sit on one bar
  const ts = view.timeScale;
  const range = ts.getVisibleLogicalRange();
  if (!range) return;
  const paneW = ts.width ? ts.width() : env.w;
  const bottom = env.plot.h;
  const w = windowMs() / 1000;
  const x = (sec) => logicalToX(ts, view.logicalFromTime(sec) - 0.5);
  const red = css("--down"), amber = css("--alert");
  const flags = flagsDrawn(ctx);

  let end = -Infinity;
  for (const g of state.groups) {
    const sec = g.ms / 1000;
    const lx = x(sec);
    if (lx === null || lx < -40 || lx > paneW + 40) continue;
    const high = g.events.some((e) => e.impact === "high");
    const color = high ? red : amber;
    if (w) {
      const a = x(sec - w), b = x(sec + w);
      if (a !== null && b !== null && b - a >= 2) {
        ctx.fillStyle = color + "66";
        ctx.fillRect(Math.max(0, a), bottom - 3, Math.min(paneW, b) - Math.max(0, a), 3);
      }
    }
    if (lx < 0 || lx > paneW) continue;
    // Marks that would run into the previous ones are left out; the strip
    // and the list still carry the release.
    const box = flags ? flagMarks(ctx, g, lx, bottom, paneW, color, end) : badge(ctx, g, lx, bottom, paneW, color, css(high ? "--on-down" : "--on-alert"), end);
    if (!box) continue;
    state.badges.push({ ...box, g });
    end = box.x1 + 3;
  }
  ctx.textAlign = "left";
}

// The currencies' countries, for their flags; a release for every currency
// takes the globe.
const FLAG = {
  USD: "🇺🇸", EUR: "🇪🇺", GBP: "🇬🇧", JPY: "🇯🇵", CAD: "🇨🇦", AUD: "🇦🇺", NZD: "🇳🇿", CHF: "🇨🇭",
  CNY: "🇨🇳", TRY: "🇹🇷", ALL: "🌐",
};
const R = 8; // a flag's radius

// flagsDrawn says whether this system draws a flag as one picture: Windows
// writes the two letters instead, and a circle of letters reads as nothing —
// there the badge with the currency's code is drawn.
let flagSupport = null;
function flagsDrawn(ctx) {
  if (flagSupport === null) {
    ctx.font = `20px ${EMOJI}`;
    flagSupport = ctx.measureText("🇺🇸").width < 1.5 * ctx.measureText("🇺").width;
  }
  return flagSupport;
}
const EMOJI = '"Apple Color Emoji", "Segoe UI Emoji", "Noto Color Emoji", sans-serif';

function flagMarks(ctx, g, lx, bottom, paneW, color, end) {
  const cur = [...new Set(g.events.map((e) => e.currency))];
  const step = R + 3; // overlapping, as TradingView stacks them
  const width = 2 * R + step * (cur.length - 1);
  const x0 = Math.round(Math.max(0, Math.min(paneW - width, lx - width / 2)));
  if (x0 < end) return null;
  const cy = bottom - 8 - R;
  cur.forEach((c, i) => {
    const cx = x0 + R + i * step;
    ctx.save();
    ctx.beginPath();
    ctx.arc(cx, cy, R, 0, Math.PI * 2);
    ctx.fillStyle = "#ffffff";
    ctx.fill();
    ctx.clip();
    if (FLAG[c]) {
      // The flag drawn larger than the circle, so the circle is all flag.
      ctx.font = `${Math.round(R * 2.6)}px ${EMOJI}`;
      ctx.textAlign = "center";
      ctx.textBaseline = "middle";
      ctx.fillText(FLAG[c], cx, cy + 1);
    } else {
      ctx.font = '600 7px -apple-system, BlinkMacSystemFont, "Trebuchet MS", Roboto, sans-serif';
      ctx.textAlign = "center";
      ctx.textBaseline = "middle";
      ctx.fillStyle = "#131722";
      ctx.fillText(c, cx, cy + 0.5);
    }
    ctx.restore();
    ctx.beginPath();
    ctx.arc(cx, cy, R, 0, Math.PI * 2);
    ctx.strokeStyle = color;
    ctx.lineWidth = 1.5;
    ctx.stroke();
  });
  return { x0, x1: x0 + width, y0: cy - R, y1: cy + R };
}

// badge is the mark where flags are not drawn: the currencies' codes on the
// release's colour.
function badge(ctx, g, lx, bottom, paneW, color, ink, end) {
  ctx.font = '600 9px -apple-system, BlinkMacSystemFont, "Trebuchet MS", Roboto, sans-serif';
  ctx.textBaseline = "middle";
  ctx.textAlign = "center";
  const text = [...new Set(g.events.map((e) => e.currency))].join(" ");
  const bw = Math.ceil(ctx.measureText(text).width) + 8, bh = 14;
  const bx = Math.round(Math.max(0, Math.min(paneW - bw, lx - bw / 2)));
  const by = bottom - 6 - bh;
  if (bx < end) return null;
  ctx.fillStyle = color + "e6";
  ctx.beginPath();
  if (ctx.roundRect) ctx.roundRect(bx, by, bw, bh, 7); else ctx.rect(bx, by, bw, bh);
  ctx.fill();
  ctx.fillStyle = ink;
  ctx.fillText(text, bx + bw / 2, by + bh / 2 + 0.5);
  return { x0: bx, x1: bx + bw, y0: by, y1: by + bh };
}

// calendarAt names the releases whose mark is under a point of the chart's
// pane, for the status bar — or says nothing.
export function calendarAt(x, y) {
  const b = state.badges.find((r) => x >= r.x0 - 2 && x <= r.x1 + 2 && y >= r.y0 - 2 && y <= r.y1 + 2);
  if (!b) return "";
  return `${hm(b.g.ms)} ${b.g.events.map((e) => `${e.currency} ${e.title}`).join(" · ")}`;
}

// For tests and the console.
export const _calendar = { state, matches, regroup, countdown, clock };
