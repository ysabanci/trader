// Bootstrap: page routing, the news page, the saved-chart gallery and the
// research tab. The chart page lives in chart.js because it is a machine of its
// own.

import {
  $, $$, el, refill, extLink, api, post, patch, del, toast, guard, onLive, placeMenu,
  initTheme, onTheme, setTheme, THEMES, connectLive, startClock,
  price, pct, money, num0, num1, signClass, ago, stamp, isSet, ticker, ok, undoable,
  privacyOn, setPrivacy, whoAmI, startLook, pageLang, setLang, LANGS, goTo,
} from "./core.js";
import { wireChart, openChart, loadWatchlist, refreshChartTheme, openSaved, chartState, liveQuote, chartFocused, setFocus, loadSymbol, LAYERS, toggleLayer, startOn, openSymbolSearch, addMorePages, zoneClock, zoneDay } from "./chart.js";
import { initTips } from "./tips.js";
import { initPalette, registerCommands } from "./palette.js";
import { enterChartGo, leaveChartGo } from "./chartgo.js";
import { initProp, renderPropReport, subscribeProfiles, openProfile, loadProfiles } from "./prop.js";
import { loadJournal, openDialog as openTradeDialog, fillPropSelect } from "./journal.js";
import { loadBook, onBookRoute, bookRoute, openBookRoute } from "./book.js";
import { initHome, loadHome } from "./home.js";
import { initAccount } from "./account.js";
import { loadProfile } from "./profile.js";
import { showLook } from "./look.js";
import { initCalendar, calendarWeek } from "./calendar.js";
import { initPropGuard, useProfiles } from "./propguard.js";
import { openDemo, tradeOnChart } from "./demo.js";
import { loadPositions } from "./positions.js";
import { initSidebar, togglePane, setPane, sidePane, isPhone, PHONE } from "./sidebar.js";
import { initTicker, toggleTicker } from "./ticker.js";
import { startSteps } from "./steps.js";

/* ── routing ────────────────────────────────────────────────────────── */

const VIEWS = ["home", "news", "chart", "chartgo", "saved", "positions", "journal", "book", "research", "profile", "look", "guide"];

// ChartGo renders in the chart section rather than one of its own: it is the
// same chart reading a different drawing space, so giving it a second section
// would have meant a second chart to keep in step with the first.
const SECTION = { home: "home", news: "news", chart: "chart", chartgo: "chart", saved: "saved", positions: "positions", journal: "journal", book: "book", research: "research", profile: "profile", look: "look", guide: "guide" };
const SECTIONS = [...new Set(Object.values(SECTION))];
let current = "chart";

// GROUPS are the tabs and the pages inside each, the first its own. Positions
// are a page on a phone alone: elsewhere they are the pane beside the chart.
const GROUPS = {
  chart: [["chart", "Canlı grafik"], ["chartgo", "ChartGo"], ["saved", "Kayıtlı grafikler"]],
  positions: [["positions", "Pozisyonlar"]],
  book: [["book", "Journal"]],
  home: [["home", "Pano"], ["news", "Haberler"]],
};
const GROUP_NAMES = { chart: "Grafik", book: "Journal", home: "Pano" };
const groupOf = (view) => Object.keys(GROUPS).find((g) => GROUPS[g].some(([v]) => v === view)) || null;
const lastIn = {};

function syncTabs(view) {
  const g = groupOf(view);
  for (const t of $$(".tab")) {
    const on = t.dataset.group ? t.dataset.group === g : t.dataset.view === view;
    t.setAttribute("aria-selected", String(on));
    if (!t.dataset.group) continue;
    // The tab names the page inside it when that is not its own.
    const first = GROUPS[t.dataset.group][0][0];
    const name = GROUP_NAMES[t.dataset.group];
    const sub = on && view !== first ? GROUPS[t.dataset.group].find(([v]) => v === view)?.[1] : "";
    t.querySelector(".tab-label").textContent = sub ? `${name} · ${sub}` : name;
  }
}

function openGroupMenu(tab) {
  document.querySelector(".group-menu")?.remove();
  const menu = el("div", { class: "rail-menu draw-ctx group-menu" }, GROUPS[tab.dataset.group].map(([v, name]) => el("button", {
    type: "button", class: v === current ? "on" : "",
    onclick: () => { menu.remove(); show(v); },
  }, [el("span", { text: name })])));
  document.body.append(menu);
  placeMenu(menu, tab, 2);
  const off = (ev) => { if (!menu.contains(ev.target) && ev.target !== tab && !tab.contains(ev.target)) { menu.remove(); document.removeEventListener("pointerdown", off, true); } };
  setTimeout(() => document.addEventListener("pointerdown", off, true), 0);
}

// Every page has an address, and the places inside it too, so the browser's
// back and forward move between them, a reload stays where it was, and any of
// them can be linked:
//   /pano  /haberler  /pozisyonlar  /profil  /gorunum
//   /grafik/BTCUSDT/15m  /chartgo/yahoo%3A%5EGSPC/1h
//   /journal  /journal/takvim/2026-11  /journal/2026-11-05
//   /journal/liste/42  /journal/backtest/7  /journal/istatistik …
//   /kayitli/12  /kilavuz/demo-hesap
// A move to another place is a new history entry ("push"); a step within one
// — another month, another day, a trade picked, another timeframe — rewrites
// the current entry ("replace"), so Back does not walk through every click.
const SLUG = { home: "pano", news: "haberler", chart: "grafik", chartgo: "chartgo", saved: "kayitli", positions: "pozisyonlar", book: "journal", profile: "profil", look: "gorunum", guide: "kilavuz" };
const VIEW_OF = Object.fromEntries(Object.entries(SLUG).map(([v, s]) => [s, v]));
const BOOK_SLUG = { backtest: "backtest", stats: "istatistik", trials: "denemeler", analysis: "bt-analiz", settings: "ayarlar" };
const BOOK_OF = Object.fromEntries(Object.entries(BOOK_SLUG).map(([p, s]) => [s, p]));
const DAY = /^\d{4}-\d{2}-\d{2}$/, MONTH = /^\d{4}-\d{2}$/;

// A Binance symbol is written bare (BTCUSDT); any other keeps its source.
// Binance spot reads bare (/grafik/BTCUSDT), a Binance perpetual as
// TradingView writes one (/grafik/XAUUSDT.P), a Hyperliquid one with its
// venue (/grafik/SP500.HL), a currency pair by its name (/grafik/EURUSD),
// anything else as its reference.
const PAIR = /^(EUR|USD|GBP|JPY|CHF|CAD|AUD|NZD|TRY){2}$/;
const symbolSlug = (sym) =>
  sym.startsWith("binance:") && !PAIR.test(sym.slice(8)) ? sym.slice(8)
  : sym.startsWith("yahoo:") && sym.endsWith("=X") && PAIR.test(sym.slice(6, -2)) ? sym.slice(6, -2)
  : sym.startsWith("binancef:") ? `${sym.slice(9)}.P`
  : sym.startsWith("hl:") ? `${sym.slice(3)}.HL`
  : encodeURIComponent(sym);
const symbolOf = (slug) => {
  const s = decodeURIComponent(slug);
  if (s.includes(":")) return s;
  if (/^[A-Z0-9]+\.HL$/.test(s)) return `hl:${s.slice(0, -3)}`;
  if (PAIR.test(s)) return `yahoo:${s}=X`;
  return /^[A-Z0-9]+\.P$/.test(s) ? `binancef:${s.slice(0, -2)}` : `binance:${s}`;
};

let savedOpen = null;   // the saved chart whose detail is open
let chartPending = null; // the instrument an address asked for, while it loads
let guideAt = null;     // the guide section last opened

// routeOf reads an address (a path, or an old #address) into a place.
function routeOf(where) {
  const parts = where.replace(/^[#/]+/, "").split("/").filter(Boolean);
  const view = VIEW_OF[parts[0]];
  if (!view) return null;
  const r = { view };
  const [, x, y] = parts;
  if (view === "book") {
    if (!x) r.book = { page: "journal", view: "calendar" };
    else if (x === "takvim") r.book = { page: "journal", view: "calendar", month: MONTH.test(y || "") ? y : undefined };
    else if (DAY.test(x)) r.book = { page: "journal", view: "day", day: x };
    else if (x === "liste") r.book = { page: "journal", view: "list", sel: y ? Number(y) : undefined };
    else if (BOOK_OF[x]) r.book = { page: BOOK_OF[x], sel: x === "backtest" && y ? Number(y) : undefined };
    else r.book = { page: "journal" };
  }
  if ((view === "chart" || view === "chartgo") && x) r.chart = { symbol: symbolOf(x), interval: y || null };
  if (view === "saved" && x) r.saved = Number(x);
  if (view === "guide" && x) r.guide = x;
  return r;
}

// addressOf writes the place the page shows now.
function addressOf(view) {
  const root = SLUG[view];
  if (!root) return null;
  if (view === "book") {
    const b = bookRoute();
    if (b.page === "journal") {
      if (b.view === "day" && b.day) return `/journal/${b.day}`;
      if (b.view === "list") return `/journal/liste${b.sel ? `/${b.sel}` : ""}`;
      const thisMonth = new Date(Date.now() + 3 * 3600e3).toISOString().slice(0, 7);
      return b.month && b.month !== thisMonth ? `/journal/takvim/${b.month}` : "/journal";
    }
    return `/journal/${BOOK_SLUG[b.page]}${b.page === "backtest" && b.sel ? `/${b.sel}` : ""}`;
  }
  if (view === "chart" || view === "chartgo") {
    // While an addressed instrument loads, the address keeps naming it.
    const st = chartState();
    const sym = chartPending?.symbol || st?.symbol, iv = chartPending?.interval || st?.interval;
    return sym ? `/${root}/${symbolSlug(sym)}${iv ? `/${iv}` : ""}` : `/${root}`;
  }
  if (view === "saved") return savedOpen ? `/kayitli/${savedOpen}` : "/kayitli";
  if (view === "guide") return guideAt ? `/kilavuz/${guideAt}` : "/kilavuz";
  return `/${root}`;
}

// remember writes the open place into the address.
function remember(view, how) {
  const at = addressOf(view);
  if (!at || how === "none" || location.pathname === at) return;
  if (how === "replace") history.replaceState(null, "", at);
  else history.pushState(null, "", at);
}

// arrive opens a place read from an address, without writing history.
function arrive(r) {
  if (r.book) openBookRoute(r.book);
  if (r.chart) {
    const st = chartState();
    // Only a load that will report back leaves the address waiting on it.
    if (st?.symbol) {
      if (st.symbol !== r.chart.symbol || (r.chart.interval && st.interval !== r.chart.interval)) {
        chartPending = r.chart;
        loadSymbol(r.chart.symbol, r.chart.interval || st.interval);
      }
    } else {
      chartPending = r.chart;
      startOn(r.chart.symbol, r.chart.interval);
    }
  }
  savedOpen = r.saved || null;
  guideAt = r.guide || null;
  show(r.view, "none");
  if (r.saved) openDetail(r.saved);
  else if (r.view === "saved") $("#detail-dialog")?.open && $("#detail-dialog").close();
}

addEventListener("popstate", () => { const r = routeOf(location.pathname); if (r) arrive(r); });
onBookRoute((how) => { if (current === "book") remember("book", how); });
// The chart says when it opened another instrument (a new place) or another
// timeframe of the same one (a step within the place).
let routedSymbol = null;
document.addEventListener("chart-symbol", (ev) => {
  // An addressed instrument arriving is the same place, not a new one.
  const how = routedSymbol && routedSymbol !== ev.detail && !chartPending ? "push" : "replace";
  chartPending = null;
  routedSymbol = ev.detail;
  if (current === "chart" || current === "chartgo") remember(current, how);
});

// The top bar and the page are one ground; a line parts them only while the page
// runs under the bar (style.css .topbar.over).
const underBar = () => $(".topbar").classList.toggle("over", $(`#view-${SECTION[current]}`).scrollTop > 2);
document.addEventListener("scroll", (ev) => { if (ev.target.classList?.contains("view")) underBar(); }, { capture: true, passive: true });

function show(view, how = "push") {
  // Beside a wide screen's chart the positions are a pane, not a page.
  if (view === "positions" && !isPhone()) { show("chart", how); openDemo(); return; }
  const leavingGo = current === "chartgo" && view !== "chartgo";
  // Focus belongs to the chart: another page with the app's bar hidden would
  // have no way back.
  if (SECTION[view] !== "chart" && chartFocused()) setFocus(false);
  // A phone's sheet is about the page it was opened on: another page starts
  // without it.
  if (view !== current && isPhone() && sidePane()) setPane("");
  current = view;
  document.querySelector(".group-menu")?.remove();
  if (groupOf(view)) lastIn[groupOf(view)] = view;
  for (const s of SECTIONS) $(`#view-${s}`).hidden = s !== SECTION[view];
  syncTabs(view);
  syncMobileNav();
  delete document.documentElement.dataset.first; // themeboot.js: the page is drawn now
  document.dispatchEvent(new CustomEvent("view-shown", { detail: view }));
  remember(view, how);
  underBar();
  if (view === "home") loadHome();
  if (view === "news") loadNews();
  if (view === "positions") loadPositions();
  if (view === "saved") loadSnapshots();
  if (view === "journal") loadJournal();
  if (view === "book") loadBook();
  if (view === "research" || view === "news") loadMeta();
  if (view === "profile") loadProfile();
  if (view === "look") showLook($("#look-root"));
  // The guide's code and words load the first time it is opened, not with
  // every page.
  if (view === "guide") {
    import("./guide.js").then((m) => {
      m.renderGuide($("#guide-root"), { onSection: (id) => { guideAt = id; remember("guide", "replace"); } });
      // After the guide has drawn and settled (it focuses its search box,
      // which scrolls to the top).
      if (guideAt) setTimeout(() => m.showSection(guideAt), 120);
    }).catch((err) => toast(err.message, true));
  }
  if (SECTION[view] === "chart") { openChart(); window.dispatchEvent(new Event("resize")); }
  if (view === "chartgo") enterChartGo();
  else if (leavingGo) leaveChartGo();
}

$$(".tab").forEach((tab) => tab.addEventListener("click", (ev) => {
  const g = tab.dataset.group;
  if (!g) { show(tab.dataset.view); return; }
  // The caret, or the tab that is already open, shows the pages inside it;
  // otherwise the tab returns to the page last used in it. The Journal is one
  // page: pressed again it goes back to where that begins.
  if (GROUPS[g].length > 1 && (ev.target.closest(".tab-caret") || groupOf(current) === g)) { openGroupMenu(tab); return; }
  if (current === "book" && g === "book") { goTo("/journal"); return; }
  show(lastIn[g] || tab.dataset.view);
}));
// The phone's bottom bar (index.html #mobile-nav): pages, and nothing else. A
// button goes to the page last used in it. Pressed again it closes the sheet
// that is up, then returns to its first page, then to that page's top.
const PAGE_TITLE = { home: "Pano", news: "Haberler", chart: "Grafik", chartgo: "ChartGo", saved: "Kayıtlı", positions: "Pozisyonlar", book: "Journal", profile: "Profil", look: "Görünüm", guide: "Kılavuz" };
function syncMobileNav() {
  const g = groupOf(current), title = $("#m-title");
  if (title) title.textContent = PAGE_TITLE[current] || "";
  for (const b of $$(".mn-btn")) {
    const on = b.dataset.group === g;
    b.classList.toggle("on", on);
    if (on) b.setAttribute("aria-current", "page"); else b.removeAttribute("aria-current");
  }
}
$$(".mn-btn").forEach((b) => b.addEventListener("click", () => {
  const g = b.dataset.group, first = GROUPS[g][0][0];
  if (groupOf(current) !== g) { show(lastIn[g] || first); return; }
  if (sidePane()) { setPane(""); return; }
  if (current !== first) { show(first); return; }
  if (g === "book" && location.pathname !== "/journal") { goTo("/journal"); return; }
  $(`#view-${SECTION[current]}`).scrollTo({ top: 0, behavior: "smooth" });
}));
// What the chart's tab lists on a wide screen is in a phone's "…" menu.
addMorePages(() => (isPhone() ? GROUPS.chart.filter(([v]) => v !== current).map(([v, name]) => [name, () => show(v)]) : []));
matchMedia(PHONE).addEventListener("change", () => { if (current === "positions") show("positions", "replace"); });
// The instrument's name opens the symbol search; on a phone, the watchlist
// as a sheet, whose + searches.
$("#chart-symbol").addEventListener("click", (ev) => { if (isPhone()) togglePane("watch"); else openSymbolSearch(ev.currentTarget); });
$("#chart-symbol").addEventListener("keydown", (ev) => { if (ev.key === "Enter" || ev.key === " ") { ev.preventDefault(); ev.currentTarget.click(); } });

// The name is a link home; a plain click goes there without loading again.
$(".brand").addEventListener("click", (ev) => { if (ev.metaKey || ev.ctrlKey || ev.shiftKey || ev.button) return; ev.preventDefault(); show("home"); });
$("#help-btn").addEventListener("click", () => show("guide"));
$("#guide-menu-btn").addEventListener("click", () => { $("#account-menu").hidden = true; show("guide"); });
$("#look-menu-btn").addEventListener("click", () => { $("#account-menu").hidden = true; show("look"); });

// Privacy mode (core.js): the menu, ⌥P, ⌘K and the top bar's eye.
function syncPrivacy() {
  const on = privacyOn();
  $("#privacy-btn").hidden = !on;
  $("#privacy-menu-btn").firstChild.textContent = on ? "Tutarları göster " : "Tutarları gizle ";
}
const togglePrivacy = () => { setPrivacy(!privacyOn()); toast(privacyOn() ? "Tutarlar gizlendi (⌥P ile göster)" : "Tutarlar görünüyor"); };
$("#privacy-menu-btn").addEventListener("click", () => { $("#account-menu").hidden = true; togglePrivacy(); });
$("#privacy-btn").addEventListener("click", togglePrivacy);
document.addEventListener("privacy", syncPrivacy);
document.addEventListener("keydown", (ev) => {
  if (ev.altKey && !ev.metaKey && !ev.ctrlKey && ev.code === "KeyP") { ev.preventDefault(); togglePrivacy(); }
});
syncPrivacy();

// Full screen is the browser's own: the page with no address and no tabs round it.
// A phone has it in the account menu, where the bar has no room. An iPhone's
// browser has none to give, and an installed app nothing to put away. The chart's
// own focus mode (chart.js setFocus) keeps to itself: it leaves only what it took.
const canFill = !!document.fullscreenEnabled && !navigator.standalone && !matchMedia("(display-mode: standalone)").matches;
function toggleFull() {
  if (!canFill) return;
  $("#account-menu").hidden = true;
  if (document.fullscreenElement) { document.exitFullscreen().catch(() => { /* left already */ }); return; }
  document.documentElement.requestFullscreen({ navigationUI: "hide" }).catch(() => toast("Tarayıcı tam ekrana izin vermedi", true));
}
function syncFull() {
  const on = !!document.fullscreenElement, name = on ? "Tam ekrandan çık" : "Tam ekran", b = $("#full-btn"), item = $("#full-menu-btn");
  b.hidden = item.hidden = !canFill;
  b.title = `${name} (⌥ Enter)`;
  b.setAttribute("aria-label", name);
  b.setAttribute("aria-pressed", String(on));
  item.textContent = name;
}
$("#full-btn").addEventListener("click", toggleFull);
$("#full-menu-btn").addEventListener("click", toggleFull);
document.addEventListener("fullscreenchange", syncFull);
document.addEventListener("keydown", (ev) => {
  if (ev.key !== "Enter" || !ev.altKey || ev.metaKey || ev.ctrlKey || !canFill) return;
  if (/^(INPUT|TEXTAREA|SELECT)$/.test(document.activeElement?.tagName || "")) return;
  ev.preventDefault();
  toggleFull();
});
syncFull();

// "?" opens the guide from anywhere — but not while typing, where it is a
// question mark, and not over an open dialog.
document.addEventListener("keydown", (ev) => {
  if (ev.key !== "?" || ev.metaKey || ev.ctrlKey || ev.altKey) return;
  if (/^(INPUT|TEXTAREA|SELECT)$/.test(document.activeElement?.tagName || "")) return;
  if (document.querySelector("dialog[open]")) return;
  ev.preventDefault();
  show("guide");
});

/* ── 1 · news ───────────────────────────────────────────────────────── */

const newsFilter = { sources: new Set(), search: "", favorites: false, symbol: "" };
let newsSources = [];

// TIERS orders the source list the way the desk reads it: what an institution
// published itself outranks what a wire reported about it.
const TIERS = [
  ["birincil", "Birincil kaynak"],
  ["masa", "Piyasa masası"],
  ["ajans", "Ajans"],
  ["kripto", "Kripto"],
];

const loadNewsSources = guard(async () => {
  newsSources = await api("/api/news/sources");
  renderSourceRows();
});

function renderSourceRows() {
  const rows = [];
  for (const [tier, label] of TIERS) {
    const inTier = newsSources.filter((s) => s.tier === tier);
    if (!inTier.length) continue;
    rows.push(tierHeaderRow(label, inTier));
    rows.push(...inTier.map(sourceRow));
  }
  // A source whose tier the server does not recognise still has to appear, or
  // it would be silently unreachable from the panel.
  const rest = newsSources.filter((s) => !TIERS.some(([t]) => t === s.tier));
  if (rest.length) {
    rows.push(tierHeaderRow("Diğer", rest));
    rows.push(...rest.map(sourceRow));
  }
  $("#news-sources").replaceChildren(...rows);
}

// selected reports whether a source is currently in the filter — the empty
// set reads as "everything", same rule sourceRow's checkbox follows.
function selected(s) {
  return newsFilter.sources.size === 0 || newsFilter.sources.has(s.name);
}

// tierHeaderRow's toggle selects or clears every source in that tier at once —
// ticking every row by hand once a "Kripto" category has a dozen sources in it
// is not what anyone actually wants to do. It reads as a small text action
// rather than another checkbox, so it does not blend into the row list below it.
function tierHeaderRow(label, inTier) {
  const allOn = inTier.every(selected);
  return el("div", { class: "source-tier" }, [
    el("span", { text: label }),
    el("span", {
      class: "tier-toggle",
      text: allOn ? "Tümünü kaldır" : "Tümünü seç",
      onclick: () => {
        // Expand the implicit "all" into an explicit set first, exactly as a
        // single row's checkbox does, so the sources outside this tier keep
        // their current state instead of being swept along.
        if (newsFilter.sources.size === 0) {
          newsSources.forEach((x) => newsFilter.sources.add(x.name));
        }
        for (const s of inTier) {
          if (allOn) newsFilter.sources.delete(s.name);
          else newsFilter.sources.add(s.name);
        }
        renderSourceRows();
        loadNews();
      },
    }),
  ]);
}

const KIND_OF_NEWS = { makro: "Makro", emtia: "Emtia", forex: "Forex", kripto: "Kripto" };

// Declared, not assigned to a const: loadNewsSources above refers to it, and a
// function declaration is hoisted so the order of the two cannot matter.
function sourceRow(s) {
  // A count that stopped growing says why: the feed was switched off, or it
  // turns automated readers away and is left alone for a while.
  const state = s.enabled === false
    ? el("span", { class: "src-state", text: "kapalı", title: "Bu kaynak kapalı: yeni başlık çekilmiyor. Eldeki başlıklar 60 gün durur." })
    : s.refused
      ? el("span", { class: "src-state warn", text: "⚠ erişim yok", title: "Kaynak otomatik okuyuculara izin vermiyor (401/403). 6 saatte bir yeniden deneniyor." })
      : null;
  return el("label", { class: "source-row" + (s.enabled === false ? " off" : "") }, [
      el("input", {
        type: "checkbox",
        checked: selected(s) ? "checked" : null,
        onchange: (ev) => {
          // An empty set means "everything"; the first tick switches to an
          // explicit selection so the checkboxes read the way they look.
          if (newsFilter.sources.size === 0) {
            newsSources.forEach((x) => newsFilter.sources.add(x.name));
          }
          if (ev.target.checked) newsFilter.sources.add(s.name);
          else newsFilter.sources.delete(s.name);
          renderSourceRows();
          loadNews();
        },
      }),
      el("span", { class: "nm", text: s.name, title: s.url }),
      // Its kind, unless the group it stands in already says it.
      state ?? (s.category === s.tier ? null : el("span", { class: "cat", text: KIND_OF_NEWS[s.category] || s.category })),
      el("span", { class: "ct", text: String(s.count) }),
    ]);
}

// picked returns the sources the filter currently selects; an empty set means
// everything, which is how the checkboxes read before any of them is touched.
function picked() {
  return newsFilter.sources.size
    ? newsSources.filter((s) => newsFilter.sources.has(s.name))
    : newsSources;
}

// newsQuery builds the shared filter params. names is always sent explicitly,
// even when it lists every source, because omitting it means "no restriction"
// and the two halves of this page each need their own half of the sources.
function newsQuery(names, limit) {
  const q = new URLSearchParams({ limit: String(limit) });
  q.set("sources", names.join(","));
  if (newsFilter.search) q.set("q", newsFilter.search);
  if (newsFilter.favorites) q.set("favorites", "1");
  if (newsFilter.symbol) q.set("symbol", newsFilter.symbol);
  return q;
}

// The source list is now what tells the strip from the feed, so the page cannot
// render before it has arrived — landing straight on this tab would otherwise
// leave both halves permanently empty. Held as a promise rather than a flag so
// concurrent callers wait on one request; cleared when it yields nothing, so a
// failed first load does not stay broken.
let sourcesReady = null;

function ensureSources() {
  if (!sourcesReady) {
    sourcesReady = loadNewsSources().then(() => {
      if (!newsSources.length) sourcesReady = null;
    });
  }
  return sourcesReady;
}

// The week's releases beside the headlines, where the screen has room.
let weekTimer = 0;
function paintWeek() {
  $("#news-week-list").replaceChildren(...calendarWeek());
  clearTimeout(weekTimer);
  weekTimer = setTimeout(() => { if (!$("#view-news").hidden) paintWeek(); }, 60_000);
}

const loadNews = guard(async () => {
  paintWeek();
  await ensureSources();
  const sel = picked();
  await Promise.all([
    loadPrimaryStrip(sel.filter((s) => s.tier === "birincil")),
    loadNewsList(sel.filter((s) => s.tier !== "birincil")),
    loadTrending(),
  ]);
});

// loadTrending pools every source (not just the current filter — a mention
// count is a fact about the whole news pool, not about what happens to be
// ticked right now) and offers a one-click add for whatever came up often
// enough and is not already on the watchlist.
async function loadTrending() {
  const strip = $("#news-trending");
  const trends = await api("/api/news/trending?days=7&min=5");
  strip.hidden = trends.length === 0;
  strip.replaceChildren(...trends.map(trendChip));
}

function trendChip(t) {
  const chip = el("div", { class: "tchip" }, [
    el("span", { class: "tsym", text: ticker(t.symbol) }),
    el("span", { class: "tcount", text: `${t.count} haberde`, title: t.sample }),
    el("button", {
      class: "primary small",
      text: "Ekle",
      onclick: guard(async () => {
        await post("/api/watchlist", { symbol: t.symbol });
        await loadWatchlist();
        chip.remove();
        toast(`${ticker(t.symbol)} izleme listesine eklendi`);
      }),
    }),
  ]);
  return chip;
}

// The list comes a page at a time, the next when its end scrolls into view.
// A refresh of the same filter (a new batch arriving) asks for as many as are
// shown, up to NEWS_KEEP, so the list does not shrink under the reader.
const NEWS_PAGE = 100, NEWS_KEEP = 500;
const newsList = { gen: 0, key: "", shown: 0, more: null };

async function loadNewsList(sources) {
  const host = $("#news-list"), count = $("#news-count");
  const gen = ++newsList.gen;
  newsList.more?.disconnect();
  if (!sources.length) {
    newsList.key = "";
    count.textContent = "0 başlık";
    host.replaceChildren(el("p", { class: "empty", text: "Seçili kaynak yok." }));
    return;
  }
  const names = sources.map((s) => s.name);
  const key = newsQuery(names, 0).toString();
  const size = key === newsList.key ? Math.min(NEWS_KEEP, Math.max(NEWS_PAGE, newsList.shown)) : NEWS_PAGE;
  // Until the first page is in, the page says it is loading: an empty list
  // under the pinned strip read as "there are only six headlines".
  count.textContent = "yükleniyor…";
  if (!host.querySelector(".news-item")) host.replaceChildren(...Array.from({ length: 6 }, () => el("div", { class: "news-skel" })));
  host.classList.add("loading");
  let items;
  try {
    items = await api(`/api/news?${newsQuery(names, size)}`);
  } finally {
    if (gen === newsList.gen) host.classList.remove("loading");
  }
  if (gen !== newsList.gen) return; // a newer filter's answer is coming
  // Another filter's answer starts at its top: left where the last list was
  // scrolled to, its end would be in view and fetch a page nobody asked for.
  if (key !== newsList.key) host.scrollTop = 0;
  newsList.key = key;
  if (!items.length) {
    newsList.shown = 0;
    count.textContent = "0 başlık";
    host.replaceChildren(el("p", { class: "empty", text: "Bu filtreyle haber yok." }));
    return;
  }
  host.replaceChildren(...items.map(newsRow));
  newsPaging(host, names, items, items.length === size, gen);
}

// newsPaging shows the count and, while there may be more, puts a marker at
// the list's end that fetches the next page once it scrolls into view.
function newsPaging(host, names, items, more, gen) {
  newsList.shown = items.length;
  $("#news-count").textContent = `${items.length}${more ? "+" : ""} başlık`;
  if (!more) return;
  const end = el("div", { class: "news-more", text: "Daha eski başlıklar yükleniyor…" });
  host.append(end);
  newsList.more = new IntersectionObserver(guard(async (entries) => {
    if (!entries.some((e) => e.isIntersecting)) return;
    newsList.more.disconnect();
    const last = items[items.length - 1];
    const q = newsQuery(names, NEWS_PAGE);
    q.set("before", last.published);
    q.set("before_id", last.id);
    const next = await api(`/api/news?${q}`);
    if (gen !== newsList.gen) return;
    end.remove();
    host.append(...next.map(newsRow));
    newsPaging(host, names, items.concat(next), next.length === NEWS_PAGE, gen);
  }));
  newsList.more.observe(end);
}

// loadPrimaryStrip shows the newest headline from each primary source, in the
// configured order rather than by time: a pinned strip is only readable if each
// institution keeps its place instead of shuffling on every publication.
async function loadPrimaryStrip(sources) {
  const strip = $("#news-primary");
  if (!sources.length) {
    strip.hidden = true;
    strip.replaceChildren();
    return;
  }
  // Enough rows that every source is represented even when one of them has
  // published a burst that would otherwise fill the whole response.
  const items = await api(`/api/news?${newsQuery(sources.map((s) => s.name), 400)}`);

  const newest = new Map();
  for (const it of items) if (!newest.has(it.source)) newest.set(it.source, it);

  const cards = sources
    .filter((s) => newest.has(s.name))
    .map((s) => primaryCard(s, newest.get(s.name)));

  strip.hidden = cards.length === 0;
  strip.replaceChildren(...cards);
}

function primaryCard(source, it) {
  return el("article", { class: "pcard" }, [
    el("div", { class: "phead" }, [
      el("span", { class: "psrc", text: source.name }),
      el("span", { class: "pwhen", text: ago(it.published), title: stamp(it.published) }),
    ]),
    el("div", { class: "ptitle" },
      extLink(it.url, it.title)),
    el("button", {
      class: "star" + (it.favorite ? " on" : ""),
      title: it.favorite ? "Favoriden çıkar" : "Favorile",
      text: it.favorite ? "★" : "☆",
      onclick: guard(async (ev) => {
        await post("/api/news/favorite", { id: it.id, favorite: !it.favorite });
        it.favorite = !it.favorite;
        ev.target.textContent = it.favorite ? "★" : "☆";
        ev.target.classList.toggle("on", it.favorite);
      }),
    }),
  ]);
}

function newsRow(it) {
  return el("div", { class: "news-item" }, [
    el("span", { class: "when", text: ago(it.published), title: stamp(it.published) }),
    el("div", { class: "body" }, [
      el("div", { class: "title" },
        extLink(it.url, it.title)),
      it.summary ? el("div", { class: "sum", text: it.summary }) : null,
      el("div", { class: "meta" }, [
        el("span", { class: "src-badge", text: it.source }),
        ...(it.symbols || []).map((s) =>
          el("span", {
            class: "sym-badge", text: ticker(s), title: `${s} grafiğine git`,
            onclick: () => { show("chart"); import("./chart.js").then((m) => m.loadSymbol(s)); },
          })),
      ]),
    ]),
    el("button", {
      class: "star" + (it.favorite ? " on" : ""),
      title: it.favorite ? "Favoriden çıkar" : "Favorile",
      text: it.favorite ? "★" : "☆",
      onclick: guard(async (ev) => {
        await post("/api/news/favorite", { id: it.id, favorite: !it.favorite });
        it.favorite = !it.favorite;
        ev.target.textContent = it.favorite ? "★" : "☆";
        ev.target.classList.toggle("on", it.favorite);
      }),
    }),
  ]);
}

$("#news-fold").addEventListener("click", (ev) => {
  const open = ev.currentTarget.closest(".news-side").classList.toggle("open");
  ev.currentTarget.setAttribute("aria-expanded", String(open));
});
$("#news-refresh").addEventListener("click", guard(async (ev) => {
  // currentTarget is null once the event has been handled, after the await.
  const btn = ev.currentTarget;
  btn.disabled = true;
  try {
    const res = await post("/api/news/refresh", {});
    toast(res.added ? `${res.added} yeni başlık` : "Yeni başlık yok");
    // Refetched directly: this button exists to pick up changes, so it must not
    // be served the memoised first load.
    sourcesReady = loadNewsSources();
    await loadNews();
  } finally {
    btn.disabled = false;
  }
}));

let searchTimer;
$("#news-search").addEventListener("input", (ev) => {
  clearTimeout(searchTimer);
  const v = ev.target.value.trim();
  searchTimer = setTimeout(() => { newsFilter.search = v; loadNews(); }, 250);
});
$("#news-only-fav").addEventListener("change", (ev) => {
  newsFilter.favorites = ev.target.checked;
  loadNews();
});
$("#news-symbol").addEventListener("change", (ev) => {
  newsFilter.symbol = ev.target.value;
  loadNews();
});

// A fresh batch arriving while the page is open refreshes it in place.
onLive("news", () => { if (current === "news") loadNews(); });
onLive("resync", () => { if (current === "news") loadNews(); });

/* ── 3 · saved charts ───────────────────────────────────────────────── */

const loadSnapshots = guard(async () => {
  const q = $("#saved-search").value.trim();
  const items = await api(`/api/snapshots${q ? `?q=${encodeURIComponent(q)}` : ""}`);
  $("#saved-count").textContent = `${items.length} kayıt`;
  const host = $("#saved-grid");
  if (!items.length) {
    host.replaceChildren(el("p", { class: "empty", text: "Kayıt yok. Grafiğin resmini açıp Kayıtlı grafiklere ekle'yi seç." }));
    return;
  }
  host.replaceChildren(...items.map(snapCard));
});

// removeSnapshot takes a saved chart off the list at once, with a few
// seconds to take it back.
function removeSnapshot(s) {
  const card = $(`.snap-card[data-id="${s.id}"]`);
  undoable({
    text: `"${s.name}" silindi`,
    url: `/api/snapshots/${s.id}`,
    apply: () => { if (card) card.hidden = true; },
    revert: () => { if (card) card.hidden = false; },
  });
}

function snapCard(s) {
  return el("div", {
    class: "snap-card",
    "data-id": String(s.id),
    onclick: (ev) => {
      if (ev.target.closest("button")) return; // the card's own actions
      openDetail(s.id);
    },
  }, [
    s.hasImage
      ? el("img", { src: `/api/snapshots/${s.id}/image`, alt: s.name, loading: "lazy" })
      : el("div", { class: "empty", text: "görüntü yok" }),
    el("div", { class: "cap" }, [
      el("div", { class: "nm", text: s.name, title: s.name }),
      el("div", { class: "sub" }, [
        el("span", { text: ticker(s.symbol) }),
        el("span", { text: s.interval }),
        el("span", { text: ago(s.created) }),
      ]),
      s.tags?.length ? el("div", { class: "tags" }, s.tags.map((t) => el("span", { class: "tag", text: t }))) : null,
      // On the card rather than behind it: opening a snapshot only to press
      // one of three buttons is a dialog's worth of clicks for nothing. The
      // list row already carries symbol, interval and the saved window, so
      // "Aç" needs no extra request either.
      el("div", { class: "snap-actions" }, [
        el("button", {
          class: "ghost small", text: "Aç", title: "Canlı grafikte aç",
          onclick: () => { show("chart"); openSaved(s); },
        }),
        el("button", {
          class: "ghost small", text: "Düzenle", title: "İsim, not ve etiketleri düzenle",
          onclick: () => openDetail(s.id),
        }),
        el("button", {
          class: "ghost small danger", text: "Sil", title: "Kaydı sil",
          onclick: () => removeSnapshot(s),
        }),
      ]),
    ]),
  ]);
}

const openDetail = guard(async (id) => {
  const s = await api(`/api/snapshots/${id}`);
  const dlg = $("#detail-dialog");
  const nameInput = el("input", { value: s.name, maxlength: "120" });
  const noteInput = el("textarea", { rows: "3" });
  noteInput.value = s.note || "";
  const tagsInput = el("input", { value: (s.tags || []).join(", ") });

  // The headlines from the window the chart covers: this is the reason the
  // saved chart and the news feed share a database.
  let newsBox = null;
  const framed = isSet(s.from) && isSet(s.to);
  if (framed) {
    const q = new URLSearchParams({ since: s.from, until: s.to, limit: "40" });
    const items = await api(`/api/news?${q}`).catch(() => []);
    if (items.length) {
      newsBox = el("div", {}, [
        el("div", { class: "muted", text: `Bu aralıktaki haberler (${items.length})` }),
        el("div", { class: "detail-news" }, items.map((n) =>
          el("div", { class: "n" }, [
            el("span", { class: "w", text: stamp(n.published) }),
            el("span", {}, extLink(n.url, n.title)),
          ]))),
      ]);
    }
  }

  refill($("#detail-body"),
    el("div", { class: "detail-head" }, [
      el("h3", { text: s.name }),
      el("button", { class: "ghost small", text: "✕", onclick: () => dlg.close() }),
    ]),
    s.hasImage ? el("img", { class: "detail-img", src: `/api/snapshots/${s.id}/image`, alt: s.name }) : null,
    el("div", { class: "detail-meta" }, [
      el("span", { text: ticker(s.symbol), title: s.symbol }),
      el("span", { text: s.interval }),
      el("span", { text: `kayıt: ${stamp(s.created)}` }),
      framed ? el("span", { text: `${stamp(s.from)} → ${stamp(s.to)}` }) : null,
    ]),
    el("label", { class: "muted" }, ["İsim", nameInput]),
    el("label", { class: "muted" }, ["Not", noteInput]),
    el("label", { class: "muted" }, ["Etiketler", tagsInput]),
    newsBox,
    el("div", { class: "dlg-actions" }, [
      el("button", {
        class: "ghost", text: "Sil",
        onclick: () => { dlg.close(); removeSnapshot(s); },
      }),
      el("button", {
        class: "ghost", text: "Canlı grafikte aç",
        onclick: () => { dlg.close(); show("chart"); openSaved(s); },
      }),
      el("button", {
        class: "primary", text: "Kaydet",
        onclick: guard(async () => {
          await patch(`/api/snapshots/${s.id}`, {
            name: nameInput.value.trim(),
            note: noteInput.value.trim(),
            tags: tagsInput.value.split(",").map((t) => t.trim()).filter(Boolean),
          });
          dlg.close();
          toast("Güncellendi");
          loadSnapshots();
        }),
      }),
    ]),
  );
  dlg.showModal();
  // The open detail is part of the address (/kayitli/12) while it is open.
  savedOpen = id;
  if (current === "saved") remember("saved", "replace");
  dlg.addEventListener("close", () => {
    if (savedOpen !== id) return;
    savedOpen = null;
    if (current === "saved") remember("saved", "replace");
  }, { once: true });
});

let savedTimer;
$("#saved-search").addEventListener("input", () => {
  clearTimeout(savedTimer);
  savedTimer = setTimeout(loadSnapshots, 250);
});
document.addEventListener("snapshots-changed", () => { if (current === "saved") loadSnapshots(); });

/* ── 4 · research (backtest) ────────────────────────────────────────── */

let meta = null;

const loadMeta = guard(async () => {
  if (meta) return;
  meta = await api("/api/meta");

  $("#symbol-list").replaceChildren(...meta.examples.map((e) =>
    el("option", { value: e.symbol, label: e.label })));
  $("#news-symbol").replaceChildren(
    el("option", { value: "", text: "hepsi" }),
    ...meta.examples.map((e) => el("option", { value: e.symbol, text: e.label })));

  const iv = $("#bt-interval");
  iv.replaceChildren(...meta.intervals.map((i) => el("option", { value: i, text: i })));
  iv.value = "1d";

  const st = $("#bt-strategy");
  st.replaceChildren(...meta.strategies.map((s) => el("option", { value: s.key, text: s.label })));
  st.value = "sma_cross";
  st.addEventListener("change", renderParams);
  renderParams();
});

function currentStrategy() {
  return meta?.strategies.find((s) => s.key === $("#bt-strategy").value);
}

function renderParams() {
  const s = currentStrategy();
  $("#bt-strategy-desc").textContent = s?.desc || "";
  $("#bt-params").replaceChildren(...(s?.params || []).map((p) =>
    el("div", { class: "field" }, [
      el("label", { for: `p-${p.name}`, text: p.label }),
      el("input", {
        id: `p-${p.name}`, type: "number", value: p.default,
        min: p.min, max: p.max, step: p.step || 1, "data-param": p.name,
      }),
    ])));
}

$("#bt-form").addEventListener("submit", guard(async (ev) => {
  ev.preventDefault();
  const btn = $("#bt-run"), status = $("#bt-status");
  btn.disabled = true;
  status.className = "status";
  status.textContent = "Veri indiriliyor ve simülasyon çalışıyor…";
  try {
    const params = {};
    for (const i of $$("[data-param]")) {
      const v = Number(i.value);
      if (isFinite(v)) params[i.dataset.param] = v;
    }
    const res = await post("/api/backtest", {
      symbol: $("#bt-symbol").value.trim(),
      interval: $("#bt-interval").value,
      days: Number($("#bt-days").value) || 730,
      strategy: $("#bt-strategy").value,
      params,
      initialCash: Number($("#bt-cash").value) || 10000,
      feeBps: Number($("#bt-fee").value) || 0,
      slippageBps: Number($("#bt-slip").value) || 0,
      allowShort: $("#bt-short").checked,
      stopAtr: Number($("#bt-stop").value) || 0,
      takeProfitR: Number($("#bt-tp").value) || 0,
      riskPct: Number($("#bt-risk").value) || 0,
      maxLeverage: Number($("#bt-lev").value) || 0,
      testPct: Number($("#bt-test").value) || 0,
      propProfileId: Number($("#bt-prop").value) || 0,
    });
    renderBacktest(res);
    renderPropReport(res.prop || null);
    status.textContent = `${res.metrics.bars} bar simüle edildi.`;
  } catch (err) {
    status.className = "status error";
    status.textContent = err.message;
  } finally {
    btn.disabled = false;
  }
}));

function stat(k, v, sub, cls) {
  return el("div", { class: "stat" }, [
    el("div", { class: "k", text: k }),
    el("div", { class: `v ${cls || ""}`, text: v }),
    sub ? el("div", { class: "s", text: sub }) : null,
  ]);
}

function renderBacktest(res) {
  const m = res.metrics;
  $("#bt-metrics").hidden = false;
  $("#bt-trades-panel").hidden = false;
  const pf = m.profitFactor == null ? (m.trades > 0 ? "∞" : "—") : money(m.profitFactor);
  // replaceChildren would print a null as the text "null"; the optional cards
  // are dropped before it sees them.
  $("#bt-metrics").replaceChildren(...[
    stat("Toplam getiri", pct(m.totalReturnPct), `al-tut ${pct(m.buyHoldPct)}`, signClass(m.totalReturnPct)),
    stat("Son sermaye", money(m.finalEquity), `başlangıç ${money(res.config.initialCash)}`),
    stat("Yıllık (CAGR)", pct(m.cagrPct), null, signClass(m.cagrPct)),
    stat("Maks. düşüş", ok(m.maxDrawdownPct) ? `-${money(m.maxDrawdownPct)}%` : "—", "zirveden dip", "neg"),
    stat("Sharpe", money(m.sharpe), `Sortino ${money(m.sortino)}`),
    stat("İşlem", num0(m.trades), `kazanan ${num1(m.winRatePct)}%`),
    stat("Kâr faktörü", pf, `ort. kazanç ${money(m.avgWin)} / zarar ${money(m.avgLoss)}`),
    stat("Ödenen komisyon", money(m.feesPaid), `${num1(m.exposurePct)}% süre piyasada`),
    m.rTrades > 0
      ? stat("Beklenti", `${money(m.avgR)}R`,
        `toplam ${num1(m.totalR)}R · stop ${num0(m.stopExits)} / hedef ${num0(m.targetExits)}`,
        signClass(m.avgR))
      : null,
    ...splitStats(res.split),
  ].filter(Boolean));

  $("#bt-trade-count").textContent = `${res.trades.length} tur işlem`;
  const host = $("#bt-trades");
  if (!res.trades.length) {
    host.replaceChildren(el("p", { class: "empty", text: "Strateji hiç işlem açmadı." }));
    return;
  }
  const withR = res.trades.some((t) => t.risk > 0);
  const cols = ["Yön", "Giriş", "Çıkış", "Giriş fiyatı", "Çıkış fiyatı", "Neden", "K/Z", "Getiri",
    ...(withR ? ["R"] : []), "Bar"];
  host.replaceChildren(el("table", {}, [
    el("thead", {}, el("tr", {}, cols.map((c) => el("th", { text: c })))),
    el("tbody", {}, res.trades.map((t) => el("tr", {}, [
      el("td", { text: t.side === "long" ? "Long" : "Short" }),
      el("td", { text: stamp(t.entryTime) }),
      el("td", { text: stamp(t.exitTime) }),
      el("td", { text: price(t.entryPrice) }),
      el("td", { text: price(t.exitPrice) }),
      el("td", { text: EXIT_LABELS[t.exit] || t.exit || "—" }),
      el("td", { class: signClass(t.pnl), text: money(t.pnl) }),
      el("td", { class: signClass(t.returnPct), text: pct(t.returnPct) }),
      withR ? el("td", { class: signClass(t.r), text: t.risk > 0 ? `${money(t.r)}R` : "—" }) : null,
      el("td", { text: num0(t.bars) }),
    ]))),
  ]));
}

const EXIT_LABELS = {
  signal: "Sinyal", stop: "Stop", target: "Hedef", end: "Açık (son bar)", bust: "Hesap battı",
};

// splitStats sets the held-out test period beside the development period. The
// test card carries the verdict that matters: a result that only holds on the
// bars it was tuned on is a fit to the past, not an edge.
function splitStats(split) {
  if (!split) return [];
  const card = (label, m) => stat(label, pct(m.totalReturnPct),
    [`Sharpe ${money(m.sharpe)}`, `${num0(m.trades)} işlem`,
      m.rTrades > 0 ? `${money(m.avgR)}R ort.` : null,
      `düşüş -${money(m.maxDrawdownPct)}%`].filter(Boolean).join(" · "),
    signClass(m.totalReturnPct));
  return [
    card("Geliştirme dönemi", split.dev),
    card(`Sınav dönemi (${stamp(split.time)} sonrası)`, split.test),
  ];
}

/* ── boot ───────────────────────────────────────────────────────────── */

// Surface failures instead of swallowing them. A handler that throws leaves the
// panel looking merely inert, which is indistinguishable from a feature that was
// never wired up, and sends the search in the wrong direction.
window.addEventListener("error", (ev) => {
  console.error(ev.error || ev.message);
  toast(`Hata: ${ev.message}`, true);
});
window.addEventListener("unhandledrejection", (ev) => {
  console.error(ev.reason);
  toast(`Hata: ${ev.reason?.message || ev.reason}`, true);
});

initTheme();
onTheme(() => refreshChartTheme());
startClock(zoneClock, zoneDay);
initAccount();
whoAmI().then((me) => { startLook(me); return me; }).then((me) => startSteps(me, { toChart: () => show("chart") })).catch(() => { /* account.js says why */ });
connectLive();

// What the other pages need of the chart; it is drawn when it is first shown.
wireChart();
// The calendar reads the chart's clock and repaints its lines on it.
initCalendar({
  tz: () => chartState()?.tz ?? -new Date().getTimezoneOffset(),
  onChange: () => { chartState()?.layer?.redraw(); if (!$("#view-news").hidden) paintWeek(); },
});
// Last of the chart's parts: the panes it opens have their modules wired.
initSidebar();
initPropGuard({ tz: () => chartState()?.tz ?? -new Date().getTimezoneOffset(), openDemo });

/* ── tips, the command palette, the version ─────────────────────────── */

initTips();
// The version and the build the server runs, as /api/health reports them.
api("/api/health").then((h) => {
  $("#app-version").textContent = `Terminal v${h.version}` + (h.build && h.build !== "dev" ? ` · ${h.build}` : "");
}).catch(() => {});

// onChart runs something that needs the chart page, going there first.
const onChart = (fn) => async () => { if (current !== "chart") show("chart"); await openChart(); return fn(); };
// openOnChart goes there with an instrument, the first one if there was none.
const openOnChart = (sym) => {
  const drawn = chartState().chart;
  if (!drawn) startOn(sym, localStorage.getItem("last-interval") || "");
  if (current !== "chart") show("chart");
  if (drawn) loadSymbol(sym, chartState().interval);
};
const click = (sel) => () => $(sel)?.click();
initPalette({ openSymbol: openOnChart, current: () => chartState()?.symbol || "" });
initHome({ go: show, openSymbol: openOnChart });
initTicker({
  open: openOnChart,
  openList: onChart(() => setPane("watch")),
});
registerCommands([
  { label: "Canlı grafik", hint: "Grafik", words: "grafik chart", run: () => show("chart") },
  { label: "Pano", hint: "Sekme", words: "dashboard özet ana sayfa", run: () => show("home") },
  { label: "Fiyat şeridi", hint: "Göster / gizle", words: "ticker şerit favoriler alt çubuk", run: toggleTicker },
  { label: "Journal", hint: "Sekme", words: "işlem günlüğü istatistik", run: () => show("book") },
  { label: "Denemeler", hint: "Journal", words: "demo prop challenge değerlendirme geçti kaldı", run: () => goTo("/journal/denemeler") },
  { label: "Haberler", hint: "Sekme", words: "news haber", run: () => show("news") },
  { label: "ChartGo", hint: "Sekme", words: "ict", run: () => show("chartgo") },
  { label: "Kayıtlı grafikler", hint: "Sekme", words: "kayıt snapshot", run: () => show("saved") },
  { label: "Profil", hint: "Sekme", words: "hesap şifre oturum", run: () => show("profile") },
  { label: "Kılavuz", hint: "Yardım", keys: "?", words: "yardım guide nasıl", run: () => show("guide") },
  ...[["watch", "İzleme listesi", "watchlist liste semboller"], ["demo", "Demo hesap", "pozisyon emir geçmiş"],
    ["alerts", "Alarmlar", "alarm bildirim"], ["calendar", "Ekonomik takvim", "haber takvim"]].map(([pane, label, words]) => ({
    label: `${label} paneli`, hint: "Yan panel", words: `yan panel ${words}`, run: () => (pane === "demo" && isPhone() ? openDemo() : onChart(() => togglePane(pane))()),
  })),
  ...LAYERS.map((l) => ({ label: `${l.label}: aç / kapat`, hint: "Katman", words: `katman ${l.hint}`, run: onChart(() => toggleLayer(l.key)) })),
  ...["1m", "5m", "15m", "30m", "1h", "4h", "1d", "1w"].map((iv) => ({
    label: `Periyot ${iv}`, hint: "Grafik", words: `zaman dilimi timeframe ${iv}`,
    run: onChart(() => loadSymbol(chartState()?.symbol, iv)),
  })),
  { label: "Demo hesap: aç / kapat", hint: "Demo", words: "paper işlem al sat", run: onChart(click("#btn-demo")) },
  { label: "Yeni demo", hint: "Demo", words: "deneme prop firma challenge değerlendirme başlat", run: () => { openDemo(); setTimeout(() => $("#dd-new").click(), 120); } },
  { label: "Demo: al", hint: "Demo", words: "buy long emir", run: () => { tradeOnChart(); $("#dq-buy").click(); } },
  { label: "Demo: sat", hint: "Demo", words: "sell short emir", run: () => { tradeOnChart(); $("#dq-sell").click(); } },
  { label: "Alarmlar", hint: "Grafik", keys: "⌥A", words: "alarm bildirim telegram", run: onChart(click("#btn-alerts")) },
  { label: "Gösterge ekle", hint: "Grafik", words: "indicator rsi ema macd", run: onChart(click("#btn-indicators")) },
  { label: "Odak modu", hint: "Grafik", keys: "⇧F", words: "tam ekran focus", run: onChart(() => setFocus(!chartFocused())) },
  { label: "Grafiğin resmi", hint: "Grafik", words: "ekran görüntüsü screenshot indir kopyala paylaş kaydet", run: onChart(click("#btn-screenshot")) },
  { label: "Geri oynatma", hint: "Grafik", words: "replay", run: onChart(click("#btn-replay")) },
  { label: "Görünüm", hint: "Sekme", words: "tema renk mum koyu açık gece ayar", run: () => show("look") },
  { label: "Koyu / açık tema", hint: "Görünüm", words: "tema değiştir dark light gece gündüz", run: click("#theme-toggle") },
  ...THEMES.map((t) => ({ label: `Tema: ${t.name}`, hint: "Görünüm", words: `tema theme ${t.sub}`, run: () => setTheme(t.id) })),
  ...LANGS.filter(([code]) => code !== pageLang).map(([code, name]) => ({ label: `Dil: ${name}`, hint: "Görünüm", words: "dil language english türkçe ingilizce", run: () => setLang(code) })),
  ...(canFill ? [{ label: "Tam ekran", hint: "Görünüm", keys: "⌥ Enter", words: "fullscreen büyük pencere", run: toggleFull }] : []),
  { label: "Tutarları gizle / göster", hint: "⌥P", words: "gizlilik privacy bakiye para ekran paylaş", run: () => togglePrivacy() },
]);


/* ── recording a trade from the chart ───────────────────────────────── */

// recordFromChart opens the journal form primed with the bar under the replay
// cursor — or the last bar when replay is off. The entry is what the trader is
// looking at, so it is filled in rather than retyped; everything the chart
// cannot know is left blank.
function recordFromChart() {
  const st = chartState();
  if (!st.symbol || !st.candles.length) {
    toast("Önce bir grafik aç", true);
    return;
  }
  const idx = st.replay === null ? st.candles.length - 1 : Math.max(0, st.replay - 1);
  const bar = st.candles[idx];
  if (!bar) return;
  const when = new Date(bar.time * 1000).toISOString();
  // On a live chart the entry is the price you would actually get, so the ask
  // is used rather than the bar's close. In replay there is no live book and the
  // bar is all there is.
  const q = st.replay === null ? liveQuote(st.symbol) : null;
  openTradeDialog(null, {
    symbol: st.symbol,
    interval: st.interval,
    entryPrice: q?.ask || bar.close,
    entryTime: when,
    quote: q,
    // A trade taken in replay is a backtest's: it goes to the Backtest sheet.
    book: st.replay === null ? "" : "backtest",
    context: st.replay === null
      ? `Son bar: ${st.symbol} ${st.interval}, ${when.slice(0, 16).replace("T", " ")} UTC`
      : `Geri oynatma barı: ${st.symbol} ${st.interval}, ${when.slice(0, 16).replace("T", " ")} UTC`,
  });
}

$("#btn-journal").addEventListener("click", recordFromChart);

document.addEventListener("keydown", (ev) => {
  if (current !== "chart" || ev.metaKey || ev.ctrlKey || ev.altKey) return;
  // Never while typing: the drawing tools already learned this lesson.
  const tag = document.activeElement?.tagName;
  if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT") return;
  if (document.querySelector("dialog[open]")) return;
  if (ev.key === "j" || ev.key === "J") {
    ev.preventDefault();
    recordFromChart();
  }
});

// What only one page needs loads when that page opens: the news sources and
// the symbol list (meta) with Haberler, not with every start.
loadWatchlist();
initProp();
subscribeProfiles(fillPropSelect);
useProfiles({ open: openProfile, subscribe: subscribeProfiles, reload: loadProfiles });

// Pano is the home page: the bare address opens it, whatever was open last. A
// page of its own address opens itself, so a reload stays where it was; an
// old #address (from before paths) is read too and rewritten as a path.
const arrived = routeOf(location.pathname) || routeOf(location.hash);
if (arrived) {
  arrive(arrived);
  remember(current, "replace"); // a wide screen has no page for the positions
} else {
  show("home", "replace");
}
// Expose a little state for debugging from the console.
window.terminal = { chartState };
