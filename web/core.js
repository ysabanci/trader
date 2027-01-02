// Shared plumbing: DOM helpers, the API client, number formatting, the theme,
// and the live event bus every page listens on.

import { THEMES, THEME_GROUPS, DEFAULT_THEME, themeOf } from "./themes.js";

export { THEMES, THEME_GROUPS };

export const $ = (sel, root = document) => root.querySelector(sel);

export const $$ = (sel, root = document) => [...root.querySelectorAll(sel)];

export function el(tag, attrs = {}, children = []) {
  const node = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (v === null || v === undefined) continue;
    if (k === "class") node.className = v;
    else if (k === "text") node.textContent = v;
    else if (k === "html") node.innerHTML = v;
    // Through CSSOM, not the attribute: the Content-Security-Policy forbids
    // inline style attributes but not scripted style changes.
    else if (k === "style") node.style.cssText = v;
    else if (k.startsWith("on") && typeof v === "function") node.addEventListener(k.slice(2), v);
    else node.setAttribute(k, v);
  }
  for (const c of [].concat(children)) if (c !== null && c !== undefined && c !== false) node.append(c);
  return node;
}

// refill replaces what a node holds, skipping an empty part as el does: the
// browser's own replaceChildren writes a null out as the word "null".
export const refill = (node, ...parts) => node.replaceChildren(...parts.filter((c) => c !== null && c !== undefined && c !== false));

// figures is a text with its numbers in the text's own ink (<b>, .facts): they are
// what a grey line is read for, and in one grey string they are lost.
const FIGURE = /([+−±-]?[%$]?\d(?:[\d.,:/]*\d)?(?:\s?[%$€]|[KMBRZhdmw](?!\p{L}))?)/u;
// A number that belongs to a name (US30, 1INCH) is no figure.
export const figures = (text) => String(text).split(FIGURE).map((x, i, all) => (i % 2 && !/\p{L}$/u.test(all[i - 1]) && !/^\p{Lu}/u.test(all[i + 1]) ? el("b", { text: x }) : x)).filter(Boolean);

// facts takes a line of "a · b · c" apart: its pieces stand apart by room. The dots
// stay in the text, which is copied and read aloud, and are not seen (.facts > i).
export const facts = (line) => String(line).split(" · ").filter(Boolean).flatMap((part, i) => [i ? el("i", { text: " · " }) : null, el("span", {}, figures(part))]).filter(Boolean);

// amend writes into a node what a newly built one like it says differently — its
// words, class, tip and style — and leaves it standing: a tip being read or a
// press under way is lost with a node that is replaced, and figures that go with
// the price would be replaced every second. false, with nothing written, where
// the two are not built alike.
export function amend(node, like) {
  if (!alike(node, like)) return false;
  write(node, like);
  return true;
}

const alike = (a, b) => a.nodeName === b.nodeName && a.childNodes.length === b.childNodes.length
  && [...a.childNodes].every((c, i) => alike(c, b.childNodes[i]));

function write(a, b) {
  if (a.nodeType === Node.TEXT_NODE) {
    if (a.data !== b.data) a.data = b.data;
    return;
  }
  // A box is the person's: what is typed in it, and what the page has made of
  // it (textNumbers), stay.
  if (a.nodeName === "INPUT") return;
  for (const { name } of [...a.attributes]) if (name !== "style" && !b.hasAttribute(name)) a.removeAttribute(name);
  for (const { name, value } of b.attributes) if (name !== "style" && a.getAttribute(name) !== value) a.setAttribute(name, value);
  if (a.style.cssText !== b.style.cssText) a.style.cssText = b.style.cssText;
  a.childNodes.forEach((c, i) => write(c, b.childNodes[i]));
}

// paced makes of fn what may be asked for as often as the quotes come and runs
// at most once in ms. What is asked inside that is put off to its end, not
// dropped: the last price before a quiet spell is drawn too.
export function paced(fn, ms = 1000) {
  let last = 0, later = 0;
  const run = () => { later = 0; last = Date.now(); fn(); };
  return () => {
    if (later) return;
    const wait = ms - (Date.now() - last);
    if (wait <= 0) run();
    else later = setTimeout(run, wait);
  };
}

// extLink renders a feed's link, or plain text when the address is not an
// absolute http(s) URL. Links come from third-party feeds; a javascript: href
// would run in the panel's own origin when clicked. The server already drops
// such links, but rows stored before it did are still in the database.
export function extLink(url, text) {
  let ok = false;
  try {
    const u = new URL(url);
    ok = u.protocol === "https:" || u.protocol === "http:";
  } catch { /* relative or malformed: not a link we follow */ }
  return ok
    ? el("a", { href: url, target: "_blank", rel: "noopener noreferrer", text })
    : document.createTextNode(text);
}

// svg builds an icon from a path list; the rail and menus are all line art at
// the same 24-unit scale.
export function svg(paths, size = 24) {
  const ns = "http://www.w3.org/2000/svg";
  const s = document.createElementNS(ns, "svg");
  s.setAttribute("viewBox", `0 0 ${size} ${size}`);
  s.setAttribute("fill", "none");
  s.setAttribute("stroke", "currentColor");
  s.setAttribute("stroke-width", "1.5");
  s.setAttribute("stroke-linecap", "round");
  s.setAttribute("stroke-linejoin", "round");
  for (const d of [].concat(paths)) {
    const p = document.createElementNS(ns, "path");
    p.setAttribute("d", d);
    s.append(p);
  }
  return s;
}

// ICON holds the legend rows' controls: every row, an indicator's or the ICT
// reading's, hides, shows, opens its settings and closes the same way.
export const ICON = {
  eye: ["M2 12s3.6-6.5 10-6.5S22 12 22 12s-3.6 6.5-10 6.5S2 12 2 12z", "M12 14.6a2.6 2.6 0 100-5.2 2.6 2.6 0 000 5.2z"],
  eyeOff: ["M3 3l18 18", "M10.6 6.1A10 10 0 0112 6c6.4 0 10 6 10 6a17 17 0 01-3.2 3.9M6.6 6.6C3.8 8.4 2 12 2 12s3.6 6.5 10 6.5c1.6 0 3-.4 4.2-.9"],
  gear: ["M12 15a3 3 0 100-6 3 3 0 000 6z", "M19.4 15a1.7 1.7 0 00.3 1.8l.1.1a2 2 0 11-2.8 2.8l-.1-.1a1.7 1.7 0 00-1.8-.3 1.7 1.7 0 00-1 1.5V21a2 2 0 11-4 0v-.1a1.7 1.7 0 00-1.1-1.5 1.7 1.7 0 00-1.8.3l-.1.1a2 2 0 11-2.8-2.8l.1-.1a1.7 1.7 0 00.3-1.8 1.7 1.7 0 00-1.5-1H3a2 2 0 110-4h.1a1.7 1.7 0 001.5-1.1 1.7 1.7 0 00-.3-1.8l-.1-.1a2 2 0 112.8-2.8l.1.1a1.7 1.7 0 001.8.3H9a1.7 1.7 0 001-1.5V3a2 2 0 114 0v.1a1.7 1.7 0 001 1.5 1.7 1.7 0 001.8-.3l.1-.1a2 2 0 112.8 2.8l-.1.1a1.7 1.7 0 00-.3 1.8V9a1.7 1.7 0 001.5 1H21a2 2 0 110 4h-.1a1.7 1.7 0 00-1.5 1z"],
  close: ["M6 6l12 12", "M18 6L6 18"],
};

/* ── api ─────────────────────────────────────────────────────────────── */

// toLogin leaves the panel for the sign-in page once the session has ended —
// signed out elsewhere, expired, or the password changed.
// toLogin sends an ended session to the sign-in page, carrying the page it
// was on so signing in comes back to it.
function toLogin() {
  if (location.pathname === "/login") return;
  const here = location.pathname + location.search + location.hash;
  location.replace(`/login?expired=1${here === "/" ? "" : `&next=${encodeURIComponent(here)}`}`);
}

// checkSession asks whether the session still holds; api() sends a 401 to
// the sign-in page. It goes through api() so it joins the account menu's
// own question when the stream drops while the page opens: a bare fetch
// asked the server the same thing twice at once on a slow line. The answer
// is no-store on the server, so a joined one is as fresh as a new one.
function checkSession() {
  whoAmI().catch(() => { /* offline: the stream's own retry handles it */ });
}

// whoAmI is the session question, asked once at a time: the account menu's
// and the stream's join whichever is out. api() shares no read across a
// write, and a page opening writes (the chart announces itself): a stream
// refused then asked a second time all the same (CI, 2026-12-14). A write
// does not change whether the session holds, and the one that ends it
// (signing out) leaves the page.
let meAsk = null;
export function whoAmI() {
  meAsk ??= api("/api/auth/me").finally(() => { meAsk = null; });
  return meAsk;
}

// Someone without an account (internal/server/guest.go): in a passing one of
// their own, which starts empty and takes what they do, or in the sample, which
// takes nothing. The page carries it as a class on <html> and leaves out what
// needs an account.
export const inSample = () => document.documentElement.classList.contains("sample");
export function setGuest(me) {
  document.documentElement.classList.toggle("guest", !!me.guest);
  document.documentElement.classList.toggle("sample", !!me.sample);
}

// Privacy mode: amounts of money blur (balances, P/L in dollars, the
// balance chart's scale) for a screen shared or watched; percentages and R
// stay, they say how it goes without saying how much. The page carries it
// as a class on <html> (style.css), so nothing has to be drawn again.
const PRIVACY_KEY = "privacy";
try { if (localStorage.getItem(PRIVACY_KEY) === "1") document.documentElement.classList.add("privacy"); } catch { /* private window */ }
export const privacyOn = () => document.documentElement.classList.contains("privacy");
export function setPrivacy(on) {
  document.documentElement.classList.toggle("privacy", !!on);
  try { localStorage.setItem(PRIVACY_KEY, on ? "1" : "0"); } catch { /* private window */ }
  document.dispatchEvent(new CustomEvent("privacy", { detail: !!on }));
}

// ApiError is a failed call: the sentence to show, and the server's code
// ("not_found", "rate_limited", … — internal/server/errcode.go) to act on.
// A server-side trouble carries a short reference that is also in the log.
export class ApiError extends Error {
  constructor(message, { status = 0, code = "", ref = "", passing = false } = {}) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
    this.ref = ref;
    this.passing = passing; // trouble on the way, not an answer: worth asking again
  }
}

// Words for what the server could not say itself: no connection at all, or
// a page from nginx instead of the app's JSON (the app restarting).
const NO_NET = "Bağlantı kurulamadı; internet bağlantını kontrol et.";
const NO_APP = "Sunucuya şu an ulaşılamıyor; biraz sonra tekrar dene.";
const TOO_FAST = "Çok hızlı istek geldi; birkaç saniye sonra tekrar dene.";

// Identical plain GETs in flight together are asked once: at start the
// modules and the open page each read the watchlist, the demo, the prop
// account and the alerts, and on a phone the second round cost a fifth of a
// second before Pano could draw. Each later caller gets its own copy, taken
// before anyone can change the first. A read with options of its own (an
// abort signal) is never shared. Nothing is shared across a write: while one
// is on its way every read goes out alone, and the reads from before it are
// forgotten both when it starts and when it ends — a read that overlapped it
// may hold the state from before it.
const sharedGets = new Map();
let writing = 0;
export function api(path, opts = {}) {
  if ((opts.method && opts.method !== "GET") || opts.body) {
    writing++;
    sharedGets.clear();
    return request(path, opts).finally(() => { writing--; sharedGets.clear(); });
  }
  if (Object.keys(opts).length || writing) return request(path, opts);
  const going = sharedGets.get(path);
  if (going) return new Promise((resolve, reject) => going.joiners.push({ resolve, reject }));
  const entry = { joiners: [] };
  sharedGets.set(path, entry);
  const done = () => { if (sharedGets.get(path) === entry) sharedGets.delete(path); };
  return request(path).then((data) => {
    done();
    for (const j of entry.joiners) j.resolve(data && typeof data === "object" ? structuredClone(data) : data);
    return data;
  }, (err) => {
    done();
    for (const j of entry.joiners) j.reject(err);
    throw err;
  });
}

// A read that met a moment's trouble on the way — the line dropped, nginx
// answering for an app that is restarting, or its limit on requests — is
// asked again after each of these before anyone hears of it. What the app
// itself says (always JSON) stands, and a write is never sent twice.
const RETRY_AFTER = [700, 2000];
const pause = (ms, signal) => new Promise((resolve, reject) => {
  const t = setTimeout(resolve, ms);
  signal?.addEventListener("abort", () => { clearTimeout(t); reject(new DOMException("aborted", "AbortError")); }, { once: true });
});

async function request(path, opts = {}) {
  const read = !opts.body && (!opts.method || opts.method === "GET");
  for (const wait of RETRY_AFTER) {
    try {
      return await requestOnce(path, opts);
    } catch (err) {
      if (!read || !err.passing || opts.signal?.aborted) throw err;
    }
    await pause(wait + Math.random() * 300, opts.signal);
  }
  return requestOnce(path, opts);
}

async function requestOnce(path, opts) {
  let res;
  try {
    res = await fetch(path, {
      ...opts,
      headers: { "X-Lang": pageLang, ...(opts.body ? { "Content-Type": "application/json" } : {}), ...opts.headers },
    });
  } catch (err) {
    if (err?.name === "AbortError") throw err;
    throw new ApiError(NO_NET, { code: "network", passing: true });
  }
  if (res.status === 401) {
    toLogin();
    throw new ApiError("oturum sona erdi", { status: 401, code: "unauthenticated" });
  }
  if (res.status === 204) return null;
  const text = await res.text();
  let data = null;
  try { data = text ? JSON.parse(text) : null; } catch { /* non-JSON error body */ }
  if (!res.ok) {
    if (!data?.error) {
      if (res.status === 429) throw new ApiError(TOO_FAST, { status: 429, code: "rate_limited", passing: true });
      throw new ApiError(res.status >= 500 ? NO_APP : `İstek yapılamadı (HTTP ${res.status})`, { status: res.status, code: res.status >= 500 ? "unavailable" : "invalid", passing: res.status >= 502 });
    }
    const ref = data.ref || "";
    throw new ApiError(ref ? `${data.error} (kod ${ref})` : data.error, { status: res.status, code: data.code || "", ref });
  }
  return data;
}

export const post = (p, body) => api(p, { method: "POST", body: JSON.stringify(body) });
export const put = (p, body) => api(p, { method: "PUT", body: JSON.stringify(body) });
export const patch = (p, body) => api(p, { method: "PATCH", body: JSON.stringify(body) });
export const del = (p) => api(p, { method: "DELETE" });

// reread wraps a read that every change asks for. Asked for while one is on its
// way, it reads once more when that is in, for all who asked meanwhile: the
// answer under way may have left before the change (and api() gives two asking
// at once the one answer), which kept an order just placed off the page.
export function reread(read) {
  let now = null, next = null;
  const run = () => (now = Promise.resolve(read()).finally(() => { now = null; }));
  return () => (now ? next ||= now.catch(() => {}).then(() => { next = null; return run(); }) : run());
}

/* ── formatting ──────────────────────────────────────────────────────── */

// Numbers are written the way the chart writes them, and every trading
// platform: 78,312.50, 1.23%. The page used to write them the Turkish way
// (78.312,50) beside a chart that did not, so the same price read two ways.
// Dates and times stay Turkish: they are words, not figures.
export const NUM_LOCALE = "en-US";

// Number boxes too. Chrome draws <input type=number> in the browser's own
// language whatever the page says — a lot of 0.1 showed as "0,1" on a
// Turkish machine, lang="en" on the box notwithstanding. So every number box,
// those added later included, becomes a text box that opens the number pad
// (data-num): it shows the value as written. A comma typed is the decimal
// point a Turkish keyboard offers and becomes one; ↑ and ↓ still step.
function textNumbers(root) {
  const boxes = root.matches?.('input[type="number"]') ? [root] : [...(root.querySelectorAll?.('input[type="number"]') || [])];
  for (const b of boxes) {
    b.type = "text";
    b.inputMode = "decimal";
    b.autocomplete = "off";
    b.spellcheck = false;
    b.dataset.num = "";
  }
}

// cleanNumber turns what was typed into what Number() reads: "0,5" is 0.5,
// and in "1,234.5", pasted from a page, the comma only groups.
export function cleanNumber(s) {
  s = String(s);
  return s.includes(",") && s.includes(".") ? s.replace(/,/g, "") : s.replace(/,/g, ".");
}

function stepBox(box, dir) {
  const v = Number(cleanNumber(box.value)) || 0;
  const attr = Number(box.getAttribute("step"));
  // step="any": a step of the value's own last decimal place.
  const places = (cleanNumber(box.value).split(".")[1] || "").length;
  const step = attr > 0 ? attr : Math.pow(10, -places);
  let next = +(v + dir * step).toFixed(Math.max(places, (String(step).split(".")[1] || "").length));
  const min = box.getAttribute("min"), max = box.getAttribute("max");
  if (min !== null && min !== "" && next < Number(min)) next = Number(min);
  if (max !== null && max !== "" && next > Number(max)) next = Number(max);
  box.value = String(next);
  box.dispatchEvent(new Event("input", { bubbles: true }));
  box.dispatchEvent(new Event("change", { bubbles: true }));
}

if (typeof document !== "undefined" && typeof MutationObserver !== "undefined") {
  textNumbers(document);
  new MutationObserver((changes) => {
    for (const c of changes) for (const n of c.addedNodes) if (n.nodeType === 1) textNumbers(n);
  }).observe(document.documentElement, { childList: true, subtree: true });
  document.addEventListener("input", (ev) => {
    const b = ev.target;
    if (!b?.dataset || !("num" in b.dataset) || !b.value.includes(",")) return;
    const at = b.selectionStart, before = b.value.length;
    b.value = cleanNumber(b.value);
    const pos = Math.max(0, at - (before - b.value.length));
    b.setSelectionRange?.(pos, pos);
  }, true);
  document.addEventListener("keydown", (ev) => {
    const b = ev.target;
    if (!b?.dataset || !("num" in b.dataset) || (ev.key !== "ArrowUp" && ev.key !== "ArrowDown") || ev.altKey || ev.metaKey || ev.ctrlKey) return;
    ev.preventDefault();
    stepBox(b, ev.key === "ArrowUp" ? 1 : -1);
  }, true);
}
const nf = (min, max) => new Intl.NumberFormat(NUM_LOCALE, { minimumFractionDigits: min, maximumFractionDigits: max });

// grouped is the price axis's number style, by decimal places: 89,920.11, not
// 89920.11. Kept, as a figure is written again on every tick.
const byDigits = new Map();
export function grouped(digits) {
  if (!byDigits.has(digits)) byDigits.set(digits, nf(digits, digits));
  return byDigits.get(digits);
}
const n0 = nf(0, 0), n1 = nf(0, 1), n2 = nf(2, 2);

// minus writes a formatted figure's sign as a minus and not a hyphen, which
// is half its width: the same loss was −1.90% on one page and -1.90% on the
// next. Every figure shown goes through here or is signed by signed().
// What rounds to nothing has no sign: −0.001 is 0.00.
export const minus = (text) => String(text).replace(/^-(?=0(\.0+)?%?$)/, "").replace(/^-/, "−");
// signed puts a figure's sign before it, and none before a zero: text writes
// the size (money, a percentage), v says which way.
export const signed = (v, text) => {
  const size = text(Math.abs(v));
  return /[1-9]/.test(size) ? (v > 0 ? "+" : "−") + size : size;
};

export const ok = (v) => v !== null && v !== undefined && isFinite(v);

// price picks decimals by magnitude: BTC at 64000 and EURUSD at 1.0834 cannot
// share a format.
export function price(v) {
  if (!ok(v)) return "—";
  const a = Math.abs(v);
  if (a === 0) return "0";
  if (a >= 1000) return n2.format(v);
  if (a >= 1) return nf(2, 5).format(v);
  if (a >= 0.01) return nf(4, 6).format(v);
  return nf(6, 8).format(v);
}

// digitsFor mirrors price() as a decimal count, for the chart's own formatter.
export function digitsFor(v) {
  const a = Math.abs(v || 0);
  if (a >= 1000) return 2;
  if (a >= 1) return 5;
  if (a >= 0.01) return 6;
  return 8;
}

export const money = (v) => (ok(v) ? minus(n2.format(v)) : "—");
export const pct = (v) => (ok(v) ? signed(v, (a) => `${n2.format(a)}%`) : "—");
export const num1 = (v) => (ok(v) ? minus(n1.format(v)) : "—");
export const num0 = (v) => (ok(v) ? minus(n0.format(v)) : "—");
export const signClass = (v) => (v > 0 ? "pos" : v < 0 ? "neg" : "");

// compact renders volume the way a market screen does: 1.2M rather than 1200000.
export function compact(v) {
  if (!ok(v)) return "—";
  const a = Math.abs(v);
  if (a >= 1e12) return n1.format(v / 1e12) + "T";
  if (a >= 1e9) return n1.format(v / 1e9) + "B";
  if (a >= 1e6) return n1.format(v / 1e6) + "M";
  if (a >= 1e3) return n1.format(v / 1e3) + "K";
  return n1.format(v);
}

const dtDay = new Intl.DateTimeFormat("tr-TR", { day: "numeric", month: "short" });
const dtFull = new Intl.DateTimeFormat("tr-TR", { day: "numeric", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit" });
const dtTime = new Intl.DateTimeFormat("tr-TR", { hour: "2-digit", minute: "2-digit" });

// isSet tells a time that was set from the server's empty one, the year 1,
// which is text like any other and reads "1 Oca 1".
export const isSet = (t) => !!t && !String(t).startsWith("0001-");

export const day = (t) => dtDay.format(new Date(t));
export const stamp = (t) => dtFull.format(new Date(t));
export const hhmm = (t) => dtTime.format(new Date(t));

// ago renders a relative age, which is how a trader reads a news timestamp.
export function ago(t) {
  const s = (Date.now() - new Date(t).getTime()) / 1000;
  if (s < 60) return "şimdi";
  if (s < 3600) return `${Math.floor(s / 60)} dk`;
  if (s < 86400) return `${Math.floor(s / 3600)} sa`;
  const d = Math.floor(s / 86400);
  return d < 7 ? `${d} gün` : day(t);
}

// Strips the provider prefix for display: "binance:BTCUSDT" reads as "BTCUSDT".
// DISPLAY_NAMES translates a provider's raw symbol into the name a MatchTrader
// (or MT4/MT5/cTrader) Market Watch panel would show. The data still comes from
// a futures contract (GC=F) or an index proxy (^GSPC) — Yahoo has no true spot
// XAUUSD ticker — but the row a trader reads should say what the instrument is
// in the industry's own vocabulary, not the data provider's.
const DISPLAY_NAMES = {
  // Metals and energy in real time are Binance's perpetuals on the spot price
  // (binancef:XAUUSDT…), within a dollar of spot gold, and they take the
  // broker's names. The exchange futures — a percent off spot in contango and
  // ten minutes late on the public feed — and the PAXG token, half a percent
  // under spot, keep names that say what they are rather than pass for XAUUSD
  // (measured 2026-12-04).
  "XAUUSDT": "XAUUSD", "XAGUSDT": "XAGUSD", "XPTUSDT": "XPTUSD", "CLUSDT": "USOIL", "BZUSDT": "UKOIL",
  "NATGASUSDT": "NATGAS", "COPPERUSDT": "COPPER",
  "PAXGUSDT": "PAXG", "GC=F": "GC·vadeli", "SI=F": "SI·vadeli", "HG=F": "HG·vadeli",
  "CL=F": "CL·vadeli", "BZ=F": "BZ·vadeli", "NG=F": "NG·vadeli",
  // US500 and NAS100 are Hyperliquid's perpetuals at the cash level, around
  // the clock; Yahoo's cash indices keep their exchange names.
  "SP500": "US500", "XYZ100": "NAS100", "^GSPC": "SPX", "^NDX": "NDX", "^DJI": "US30",
  "^GDAXI": "GER40", "^FTSE": "UK100", "^N225": "JP225",
  "^XU100.IS": "TR100", "DX-Y.NYB": "DXY", "^TNX": "US10Y",
};

export function ticker(ref) {
  const i = (ref || "").indexOf(":");
  const bare = i < 0 ? ref : ref.slice(i + 1);
  if (DISPLAY_NAMES[bare]) return DISPLAY_NAMES[bare];
  // "EURUSD=X" -> "EURUSD": Yahoo's own pairs already read like the industry
  // standard once the suffix that marks them as a Yahoo FX quote is dropped.
  return bare.endsWith("=X") ? bare.slice(0, -2) : bare;
}
export function venue(ref) {
  const i = (ref || "").indexOf(":");
  return i < 0 ? "" : ref.slice(0, i);
}
// onBinance: spot or futures — real-time streams, prices on the tick.
export const onBinance = (ref) => venue(ref) === "binance" || venue(ref) === "binancef";
// venueTag is the venue in three letters, as a list row shows it.
export const venueTag = (ref) => (onBinance(ref) ? "BIN" : venue(ref) === "hl" ? "HL" : "FX");
// venueName is the venue as a chart's legend names it. Gold's candles are Binance's
// contract's brought to spot (internal/level): its price is nobody's order book.
export const venueName = (ref) =>
  ref === "binancef:XAUUSDT" ? "Spot" : ({ binancef: "Binance vadeli", binance: "Binance", hl: "Hyperliquid" })[venue(ref)] || "Yahoo";

/* ── css tokens ──────────────────────────────────────────────────────── */

// Token values are cached because getComputedStyle forces the browser to flush
// pending style work synchronously, and the canvas paint path asks for a dozen
// tokens on every frame — while scrolling the chart that is a style recalc per
// token per frame. The values only move when the theme does, so the cache is
// cleared there rather than expiring on time.
const cssCache = new Map();

export function css(name) {
  let v = cssCache.get(name);
  if (v === undefined) {
    v = getComputedStyle(document.documentElement).getPropertyValue(name).trim();
    // An empty answer means the stylesheet is not in play yet, or the token
    // does not exist. Caching that would make a colour missing for the life of
    // the page, so leave it to be asked again.
    if (v !== "") cssCache.set(name, v);
  }
  return v;
}

// Not exported: nothing outside this file changes a token. It must run before
// anything re-reads one, so the theme switch calls it ahead of its listeners.
function clearCssCache() { cssCache.clear(); }

/* ── a finger on the chart ───────────────────────────────────────────── */

// FINGER is how far from a line a fingertip may land and still take it. A
// fingertip is some 45 px across and covers the line it aims for; past 12 px,
// as this was, the press moved the chart instead. A mouse keeps its own few
// pixels.
export const FINGER = 20;

// onPlot: the press is on the chart itself. SAT / AL, the legend's rows and the
// drawings' list stand over it inside the same box, and what is painted under
// one of them must not take the press meant for it.
export const onPlot = (ev) => ev.target.tagName === "CANVAS";

// The chart library follows a finger by its touch events. A press one of
// ours takes — an alert's line, a demo position's or order's, a drawing, the
// time axis — calls preventDefault on its pointerdown, and that holds back
// only the mouse events a press makes, not the touch events: the library
// had the finger as well and panned the chart under the line being moved.
// claimTouch marks the press as ours; guardTouch keeps its touch events
// from the library. A touch's pointerdown comes before its touchstart.
let touchClaimed = false;
let halt = () => {};

// claimTouch also stops the chart where it is. After a flick the library
// lets the chart glide for a second, until the next finger lands, and it
// never hears of this one: the chart slid on under the line being held.
export function claimTouch(ev) {
  if (ev.pointerType !== "touch") return;
  touchClaimed = true;
  halt();
}

// touchIsClaimed: the finger on the screen holds something of ours.
export const touchIsClaimed = () => touchClaimed;

// The library puts its crosshair up under a finger that stays still for
// 240 ms, and takes any 5 px before that for a pan, until the finger lifts.
// No thumb is that still: the chart twitched and the crosshair never came.
// So a finger's first moves are kept from the library while they are no more
// than SETTLE_PX from where it landed, until the crosshair is up. A swipe is
// past that in a frame or two, and catchUp gives the library what it missed.
const SETTLE_MS = 250; // just after the library's 240
const SETTLE_PX = 10;
const settle = { timer: 0, x: 0, y: 0, owed: false };
const settled = () => { clearTimeout(settle.timer); settle.timer = 0; settle.owed = false; };

// touchSettling: a finger has landed and is not yet a pan or a crosshair.
export const touchSettling = () => settle.timer !== 0;

// catchUp tells the library of the moves that began a pan. It starts one at
// the second move it hears of past 5 px; from those two, just past that and
// on the finger's way, the chart follows the finger from there, not from
// wherever the finger has got to.
function catchUp(ev) {
  const t = ev.touches[0], dx = t.clientX - settle.x, dy = t.clientY - settle.y, far = Math.hypot(dx, dy);
  if (far < 6) return; // back where it began: there is no pan to tell of
  for (const px of [5.2, 5.8]) {
    const clientX = settle.x + dx * px / far, clientY = settle.y + dy * px / far;
    const at = new Touch({ identifier: t.identifier, target: t.target, clientX, clientY, pageX: clientX + scrollX, pageY: clientY + scrollY, screenX: t.screenX, screenY: t.screenY });
    ev.target.dispatchEvent(new TouchEvent("touchmove", { bubbles: true, cancelable: true, composed: true, touches: [at], targetTouches: [at], changedTouches: [at] }));
  }
}

let touching = false;
// fingerDown: a finger is on the screen.
export const fingerDown = () => touching;

// guardTouch stands between the finger and the chart library in host. stop
// ends the library's glide; waits(ev) says whether a touch that lands may
// turn out to be a crosshair.
export function guardTouch(host, { stop, waits }) {
  halt = stop;
  // A new finger on the screen starts unclaimed (window's capture phase is
  // first, ahead of whatever claims it).
  addEventListener("pointerdown", (ev) => {
    if (ev.pointerType !== "touch") return;
    touching = true;
    if (ev.isPrimary) touchClaimed = false;
  }, true);
  // Pointer events tell of a move before touch events do, so by the time the
  // library hears of one it is known for a pan.
  addEventListener("pointermove", (ev) => {
    if (settle.timer && ev.isPrimary && Math.hypot(ev.clientX - settle.x, ev.clientY - settle.y) > SETTLE_PX) {
      settled();
      settle.owed = true;
    }
  }, true);
  const lifted = (ev) => { if (!ev.touches.length) touching = false; };
  addEventListener("touchend", lifted, { capture: true, passive: true });
  addEventListener("touchcancel", lifted, { capture: true, passive: true });

  host.addEventListener("touchstart", (ev) => {
    settled();
    if (touchClaimed) { ev.stopPropagation(); return; }
    if (ev.touches.length !== 1 || !waits(ev)) return; // two fingers zoom
    settle.x = ev.touches[0].clientX;
    settle.y = ev.touches[0].clientY;
    settle.timer = setTimeout(settled, SETTLE_MS);
  }, { capture: true, passive: true });
  host.addEventListener("touchmove", (ev) => {
    if (!touchClaimed && !settle.timer) {
      if (settle.owed) { settle.owed = false; catchUp(ev); }
      return;
    }
    ev.stopPropagation();
    // The library would have kept the page from scrolling under the finger.
    if (ev.cancelable) ev.preventDefault();
  }, { capture: true, passive: false });
  const done = (ev) => {
    settled();
    if (touchClaimed) ev.stopPropagation();
    if (!ev.touches.length) touchClaimed = false;
  };
  host.addEventListener("touchend", done, { capture: true, passive: true });
  host.addEventListener("touchcancel", done, { capture: true, passive: true });
}

/* ── a limit's bar ───────────────────────────────────────────────────── */

// meterBar is how much is left of a limit, or how much is reached of a target:
// a share from 0 to 1 (style.css .meter). The pill, Pano, the demo and the prop
// panel draw this one, so a limit does not fill on one page and empty on another.
export const meterBar = (share) => el("i", { class: "meter", "aria-hidden": "true", style: `--left:${(Math.max(0, Math.min(1, share || 0)) * 100).toFixed(1)}%` });

// nearness is how worried to be with that share of a limit left: half of it gone
// is a word of warning, four fifths of it more than that.
export const nearness = (left) => (left <= 0.2 ? "danger" : left <= 0.5 ? "warn" : "ok");

// standBar is where an account stands between losing and passing, on one bar: its
// left end is the floor that ends it, its right end the target, and the line on it
// where it started. What was made fills from that line, red to the left and green
// to the right; day, where today's own limit is nearer than the floor, is a tick.
// Levels are balances. Without a target the right end lies as far as the floor.
export function standBar({ floor, start, target, now, day }, mini = false) {
  // A floor that follows the best balance may have passed the start.
  const lo = floor > 0 ? Math.min(floor, now) : Math.min(day || start, now);
  const hi = Math.max(target || Math.max(start, lo) + (start > lo ? start - lo : start / 10), start, now);
  const at = (v) => (hi > lo ? Math.max(0, Math.min(1, (v - lo) / (hi - lo))) * 100 : 50).toFixed(1) + "%";
  const won = now > start;
  return el("i", { class: `stand${mini ? " mini" : ""}${now < start ? " neg" : won ? " pos" : ""}`, "aria-hidden": "true",
    style: `--a:${at(won ? start : now)};--b:${at(won ? now : start)};--s:${at(start)};--d:${at(day || lo)}` },
  [day > lo && !mini ? el("u") : null]);
}

// standRow is that bar with its figures: what was made so far over it, with
// beside at the line's other end, and the balances at its ends and at the start
// under it. The words are the tip's. s.taken is what the account has paid out: made, and
// in its balance no more.
export function standRow(s, tip = "", notes = [], beside = null) {
  const taken = s.taken || 0, made = s.now + taken - s.start, round = (v) => money(v).replace(/\.00$/, ""), bar = standBar(s), at = parseFloat(bar.style.getPropertyValue("--s"));
  const low = s.floor > 0 ? s.floor : s.day;
  return el("div", { class: "standing" }, [ // the tip is on what privacy covers, being money too
    el("b", { class: made >= 0.005 ? "pos" : made <= -0.005 ? "neg" : "", "data-money": "", title: tip || null, text: `${signed(Math.abs(made) < 0.005 ? 0 : made, money)} ${s.unit || "$"}` }),
    beside || (taken ? el("span", { class: "st-worth", "data-money": "", text: `${money(taken)} $ çekildi` }) : null),
    bar,
    el("div", { class: "st-ends", "data-money": "", title: tip || null }, [
      el("span", { text: low > 0 ? round(low) : "" }),
      at > 20 && at < 80 ? el("span", { class: "st-start", style: `--s:${at}%`, text: round(s.start) }) : null,
      el("span", { text: s.target > 0 ? round(s.target) : "" }),
    ]),
    notes.length ? el("small", { text: notes.join(" · ") }) : null,
  ]);
}

/* ── what a demo position has cost ───────────────────────────────────── */

// lotCost is what a lot of a demo position has paid so far: its commission, and
// the nights it was held over (a swap below 0 takes, one above it gives). swapMade
// is those nights' alone, for all of it.
export const lotCost = (p) => (p.fee || 0) - (p.swap || 0) * (p.nights || 0);
export const swapMade = (p) => (p.swapped || 0) + (p.swap || 0) * (p.nights || 0) * p.lots;

/* ── theme ───────────────────────────────────────────────────────────── */

const themeListeners = new Set();
export const onTheme = (fn) => themeListeners.add(fn);

// The unit tests load this file with no page around it.
const page = globalThis.document?.documentElement;
const media = (query) => globalThis.matchMedia?.(query) || { matches: false, addEventListener() {} };
const systemDark = media("(prefers-color-scheme: dark)");
const kept = (key) => { try { return localStorage.getItem(key); } catch { return null; } };
const keep = (key, value) => {
  try { if (value) localStorage.setItem(key, value); else localStorage.removeItem(key); } catch { /* storage blocked: it lasts as long as the page */ }
};

// The page's language is the server's doing: another one is another page. What a
// page asks for comes back in its own, whatever another tab has turned to.
export const pageLang = page?.lang || "tr";
export const LANGS = Object.entries({ tr: "Türkçe", en: "English" });
export function setLang(code) {
  const to = new URL(location.href);
  to.searchParams.set("lang", code);
  location.assign(to);
}
export const currentTheme = () => themeOf(page.dataset.theme).id;
let themeLabel = () => {};

// repaint has everything that keeps a colour read it again.
function repaint() {
  clearCssCache();
  $('meta[name="theme-color"]')?.setAttribute("content", css("--bar"));
  themeListeners.forEach((fn) => fn(currentTheme()));
  themeLabel();
}

function wear(theme) {
  page.dataset.theme = theme.id;
  keep("terminal-theme", theme.id);
  repaint();
}

// slotOf is the theme kept for the dark or for the light: what the toggle
// goes to, and what the system's own change of light brings.
export function slotOf(dark) {
  const t = themeOf(kept(dark ? "theme.dark" : "theme.light"));
  return t.dark === dark ? t : themeOf(dark ? DEFAULT_THEME : "kagit");
}
const remember = (t) => keep(t.dark ? "theme.dark" : "theme.light", t.id);
export const followsSystem = () => !!kept("theme.auto");

// setTheme puts a theme on, for the toggle and the lists alike; asking for
// one by name ends following the system. The first paint's is themeboot.js's.
export function setTheme(id) {
  const theme = themeOf(id);
  keep("theme.auto", "");
  remember(themeOf(currentTheme()));
  remember(theme);
  wear(theme);
  tellLook();
}

// pickTheme is the Görünüm page's choice: while the panel follows the
// system it fills the day's or the night's place, whichever the theme suits.
export function pickTheme(id) {
  if (!followsSystem()) { setTheme(id); return; }
  remember(themeOf(id));
  wear(slotOf(systemDark.matches));
  tellLook();
}

export function followSystem(on) {
  keep("theme.auto", on ? "1" : "");
  remember(themeOf(currentTheme()));
  if (on) wear(slotOf(systemDark.matches));
  tellLook();
}

// The choices beside the theme: which two colours say up and down, whether a
// rising candle is filled, and less movement. Each is an attribute on the
// page that the stylesheets answer to; none is the theme's own.
export const look = (key) => page.dataset[key] || "";
export function setLook(key, value) {
  if (value) page.dataset[key] = value; else delete page.dataset[key];
  keep(`look.${key}`, value);
  repaint();
  tellLook();
}

// The look is the account's (internal/server/look.go): what is chosen here is
// sent there, and what another device chose is put on here. worn is when the one
// on this page was chosen, by the server's clock, and turn counts the choices
// made here, of which only the last is sent. "look.unsent" stays behind when a
// page is closed before that; the next one sends it. A guest's stays here.
let mine = false, worn = kept("look.at"), turn = 0, sending = false;

function tellLook() {
  if (mine === null) return;
  keep("look.unsent", "1");
  const now = ++turn;
  sending = true;
  setTimeout(async () => {
    if (now !== turn) return;
    if (!mine) { sending = false; return; } // not known yet whose page this is: startLook sends it
    try {
      const { at } = await post("/api/look", globalThis.panelLook.kept());
      if (now !== turn) return;
      worn = String(at);
      keep("look.at", worn);
      keep("look.unsent", "");
    } catch { /* offline: the next page sends it */ }
    if (now === turn) sending = false;
  }, 400);
}

// wearLook puts on the account's look, unless this page wears it already or has
// a newer choice of its own on the way.
function wearLook(look) {
  if (!look || sending || String(look.at) === worn) return;
  worn = String(look.at);
  keep("look.at", worn);
  globalThis.panelLook.keep(look);
  globalThis.panelLook.wear();
  repaint();
}

// startLook settles, once it is known who this is, whose choice counts: one made
// here that never reached the account, the account's own, or, where it has none
// yet, what was chosen in this browser while a choice stayed in the browser.
export function startLook(me) {
  if (me.guest) { mine = null; keep("look.unsent", ""); return; }
  mine = true;
  const settle = ({ look }) => {
    const own = globalThis.panelLook.kept(), same = look && JSON.stringify({ ...look, at: undefined }) === JSON.stringify(own);
    if (same) { worn = String(look.at); keep("look.at", worn); keep("look.unsent", ""); return; }
    if (kept("look.unsent") || (!look && !worn && Object.keys(own).length)) tellLook();
    else wearLook(look);
  };
  settle(me);
  onLive("look", wearLook);
  onLive("resync", () => whoAmI().then(settle).catch(() => { /* the stream says it again */ }));
}

// calm says movement is unwanted, by the system's setting or the panel's.
const lessMotion = media("(prefers-reduced-motion: reduce)");
export const calm = () => lessMotion.matches || look("motion") === "less";

export function initTheme() {
  const button = $("#theme-toggle");
  const other = () => slotOf(!themeOf(currentTheme()).dark);
  themeLabel = () => {
    if (button) button.title = `${themeOf(currentTheme()).name} · tıkla: ${other().name}`;
  };
  themeLabel();
  button?.addEventListener("click", () => setTheme(other().id));
  systemDark.addEventListener("change", () => { if (followsSystem()) wear(slotOf(systemDark.matches)); });
}

/* ── toast ───────────────────────────────────────────────────────────── */

let toastTimer;
export function toast(msg, isError = false) {
  const node = $("#toast");
  if (!node) return;
  node.textContent = msg;
  delete node.dataset.undo;
  node.className = "toast" + (isError ? " error" : "");
  node.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => { node.hidden = true; }, isError ? 6000 : 2600);
}

// undoable deletes something the way a modern app does: it is gone from the
// page at once, a toast offers to take it back, and the server hears of it
// a few seconds later. apply and revert change the page; url is what is
// deleted. Leaving the page sends what is still waiting.
const pendingDeletes = new Set();
export function undoable({ text, apply, revert, url, ms = 5000 }) {
  apply();
  const node = $("#toast");
  let done = false;
  const finish = () => {
    done = true;
    pendingDeletes.delete(entry);
    clearTimeout(timer);
    if (node?.dataset.undo === id) { node.hidden = true; delete node.dataset.undo; }
  };
  const id = String(Math.random());
  const entry = { flush: () => { if (!done) { finish(); fetch(url, { method: "DELETE", keepalive: true }); } } };
  pendingDeletes.add(entry);
  const timer = setTimeout(async () => {
    if (done) return;
    finish();
    try { await del(url); } catch (err) { revert(); toast(err.message, true); }
  }, ms);
  if (!node) return;
  clearTimeout(toastTimer);
  node.className = "toast toast-undo";
  node.dataset.undo = id;
  node.replaceChildren(el("span", { text }), el("button", { type: "button", class: "ghost small", text: "Geri al", onclick: () => {
    if (done) return;
    finish();
    revert();
    toast("Geri alındı");
  } }));
  node.hidden = false;
}
addEventListener("pagehide", () => { for (const e of [...pendingDeletes]) e.flush(); });

// goTo opens one of the app's own addresses (/journal/denemeler), for a module
// that knows where it points and not who draws it; app.js follows the address.
export function goTo(path) {
  history.pushState(null, "", path);
  dispatchEvent(new PopStateEvent("popstate"));
}

// ask is the page's own question in place of the browser's confirm() and
// prompt(): a title, a line of text or the nodes of body, the action's name,
// and optionally one field. It resolves to true (or the field's value) when
// confirmed, to false (or null) otherwise.
let askDlg = null;
export function ask({ title, text = "", body = [], ok = "Tamam", no = "Vazgeç", danger = false, field = null }) {
  if (!askDlg) {
    askDlg = el("dialog", { class: "dlg ask-dlg" });
    document.body.append(askDlg);
  }
  const input = field ? el("input", { type: field.type || "text", value: field.value ?? "", step: field.type === "number" ? "any" : null, "aria-label": field.label }) : null;
  const form = el("form", { method: "dialog" }, [
    el("h3", { text: title }),
    text ? el("p", { class: "dlg-note ask-text", text }) : null,
    ...body,
    input ? el("label", {}, [field.label, input]) : null,
    el("div", { class: "dlg-actions" }, [
      el("button", { type: "submit", value: "cancel", class: "ghost", formnovalidate: "" , text: no }),
      el("button", { type: "submit", value: "ok", class: danger ? "primary danger" : "primary", text: ok }),
    ]),
  ].filter(Boolean));
  // The second half of a double click is no answer: the question may have
  // opened under the pointer.
  form.addEventListener("click", (ev) => { if (ev.detail > 1 && ev.target.closest("button")) ev.preventDefault(); });
  askDlg.replaceChildren(form);
  askDlg.returnValue = "";
  return new Promise((resolve) => {
    askDlg.addEventListener("close", () => {
      const yes = askDlg.returnValue === "ok";
      resolve(field ? (yes ? input.value : null) : yes);
    }, { once: true });
    askDlg.showModal();
    (input || form.querySelector('button[value="ok"]')).focus();
    input?.select?.();
  });
}

// guard runs an async action and surfaces failures instead of leaving the UI
// silently stuck, which is what a bare unhandled rejection does.
// markChange gives a figure a brief tint when it differs from the last value
// seen under the same key: green or red by direction for a number, neutral
// for text. The first sighting of a key shows nothing, so opening a page or
// moving to another month does not light everything up.
const lastSeen = new Map();
export function markChange(node, key, value) {
  if (!node) return;
  const prev = lastSeen.get(key);
  lastSeen.set(key, value);
  if (prev === undefined || prev === value) return;
  const dir = typeof value === "number" && typeof prev === "number" ? (value > prev ? "chg-up" : "chg-down") : "chg";
  node.classList.remove("chg", "chg-up", "chg-down");
  void node.offsetWidth; // restart the animation
  node.classList.add(dir);
}

// When the action was a button's and takes a moment, the button says it is
// working (a small spinner) and takes no second press until it is done; a
// quick one shows nothing, so nothing flickers. Nor does one that is asking:
// the time a question stands is the reader's.
export function guard(fn) {
  return (...args) => {
    const btn = args[0]?.currentTarget instanceof HTMLButtonElement ? args[0].currentTarget : null;
    const before = btn?.disabled;
    const slow = btn && setTimeout(() => { if (askDlg?.open) return; btn.classList.add("busy"); btn.disabled = true; }, 150);
    // The action runs now, not on a later tick: a handler's preventDefault
    // or stopPropagation only counts while the event is still dispatching.
    let run;
    try { run = Promise.resolve(fn(...args)); } catch (err) { run = Promise.reject(err); }
    return run
      .catch((err) => toast(err.message, true))
      .finally(() => {
        if (!btn) return;
        clearTimeout(slow);
        if (btn.classList.contains("busy")) { btn.classList.remove("busy"); btn.disabled = before; }
      });
  };
}

/* ── live event bus ──────────────────────────────────────────────────── */

const handlers = new Map(); // type -> Set<fn>

export function onLive(type, fn) {
  if (!handlers.has(type)) handlers.set(type, new Set());
  handlers.get(type).add(fn);
  return () => handlers.get(type).delete(fn);
}

function emit(type, data) {
  handlers.get(type)?.forEach((fn) => {
    try { fn(data); } catch (err) { console.error(err); }
  });
}

// The latest quote per symbol, so a page that renders later still has prices.
export const quotes = new Map();

// marketQuote is what a symbol is worth: its quote, or while it is shut what its
// market closed at. The price that still moves then is the perpetual's, and no
// stop, order or alert goes by it either (internal/live/hub.go).
export function marketQuote(symbol) {
  const q = quotes.get(symbol);
  if (!q?.closed) return q || null;
  return q.market > 0 ? { ...q, price: q.market, bid: q.market, ask: q.market } : null;
}
// opensOn is the day a market that a holiday keeps shut opens again, as New York
// counts it; "" over an ordinary weekend, whose end needs no date.
const dtOpens = new Intl.DateTimeFormat("tr-TR", { weekday: "long", day: "numeric", month: "long", timeZone: "America/New_York" });
export function opensOn(symbol) {
  const q = quotes.get(symbol);
  return q?.closed && q.opens ? dtOpens.format(new Date(q.opens)) : "";
}
// shutWhy says why nothing can be dealt in a symbol now; "" while it can.
export function shutWhy(symbol) {
  if (!quotes.get(symbol)?.closed) return "";
  const on = opensOn(symbol);
  return on ? `Piyasa kapalı; ${on} 17:00'de (New York) açılır` : "Piyasa kapalı; pazar 17:00'de (New York) açılır";
}

let source, retry = 1000, retryTimer = null, snapshots = 0;

// A machine that slept leaves the stream dead without an error, and what
// happened meanwhile — a demo stop filled on the server, an alert fired —
// never arrives: a position closed at dawn still showed at noon and refused
// five closes (2026-12-03). So the stream is opened afresh on waking (a
// timer that fires far later than set) and on coming back to a tab hidden
// for a while; every snapshot after the first is a "resync", the cue for
// each view to reread what it shows.
const WAKE_CHECK = 15_000;
const WAKE_LATE = 45_000;
const HIDDEN_LONG = 60_000;

// A phone or tablet put away leaves its page "open" for as long as the
// browser lets it, and an open stream there is radio and battery spent on
// prices no one sees. So on a touch device the stream is closed once the page
// has been hidden this long and opened again on return; the snapshot that
// opens it is a resync, so each view catches up as after a sleep. A desktop
// keeps it: a background tab there still shows the alert's notification.
const PARK_AFTER = 30_000;
const pocketDevice = () => globalThis.matchMedia?.("(hover: none) and (pointer: coarse)").matches ?? false;

function reconnect() {
  if (!source) return;
  clearTimeout(retryTimer);
  source.close();
  openLive();
}

let openLive = () => {};

export function connectLive() {
  const setState = (cls, text) => {
    const box = $("#conn-state");
    if (!box) return;
    box.className = "conn " + cls;
    $("#conn-text").textContent = text;
    // The word is hidden on narrow screens: the tip and a reader still say it.
    box.title = `Canlı bağlantı: ${text}`;
    box.setAttribute("aria-label", box.title);
  };

  const open = () => {
    source?.close(); // one stream a page, whichever path opens it again
    source = new EventSource(`/api/live?lang=${pageLang}`);

    source.onopen = () => { retry = 1000; setState("live", "canlı"); };

    source.onmessage = (ev) => {
      let msg;
      try { msg = JSON.parse(ev.data); } catch { return; }
      if (msg.type === "snapshot") {
        for (const q of msg.data.quotes || []) quotes.set(q.symbol, q);
        emit("snapshot", msg.data);
        if (snapshots++ > 0) emit("resync");
        return;
      }
      if (msg.type === "quote") quotes.set(msg.data.symbol, msg.data);
      emit(msg.type, msg.data);
    };

    source.onerror = () => {
      setState("down", "yeniden bağlanıyor…");
      source.close();
      // EventSource hides the status code, so a stream that failed because
      // the session ended looks like any network blip. Ask once; if the
      // session is gone, go to the sign-in page instead of retrying forever.
      checkSession();
      // EventSource retries on its own, but only for transport errors; an
      // explicit backoff also covers the server being restarted. A restart
      // ends every page's stream at the same instant, and a fixed backoff
      // brought them all back at the same instant too, each with a resync's
      // reads: half of each wait is random, so they come back spread out.
      clearTimeout(retryTimer);
      retryTimer = setTimeout(open, retry / 2 + Math.random() * retry / 2);
      retry = Math.min(retry * 2, 20000);
    };
  };

  openLive = open;
  open();

  // A hidden tab's timers are slowed to once a minute by the browser: there
  // lateness means nothing, and the return to the tab is checked instead.
  let tick = Date.now();
  setInterval(() => {
    const now = Date.now();
    if (now - tick > WAKE_LATE && !document.hidden) reconnect();
    tick = now;
  }, WAKE_CHECK);
  let hiddenAt = 0, parkTimer = 0, parked = false;
  const park = () => {
    if (!document.hidden || parked) return;
    parked = true;
    clearTimeout(retryTimer);
    source?.close();
    setState("down", "beklemede");
  };
  document.addEventListener("visibilitychange", () => {
    if (document.hidden) {
      hiddenAt = Date.now();
      if (pocketDevice()) parkTimer = setTimeout(park, PARK_AFTER);
      return;
    }
    clearTimeout(parkTimer);
    // The wake check would read the gap as a sleep and open it a second time.
    tick = Date.now();
    if (parked) { parked = false; openLive(); return; }
    if (hiddenAt && Date.now() - hiddenAt > HIDDEN_LONG) reconnect();
  });

  // A page left for another may be kept whole by the browser (back/forward
  // cache) with its stream still open: each page visited held a stream on
  // the server until the browser let it go, and on a plain HTTP/1.1 line
  // six of them took every connection to the server, so a request queued
  // behind them never left. The stream closes as the page goes and opens
  // again if the page comes back; that snapshot is a resync, as after a
  // sleep.
  addEventListener("pagehide", () => {
    clearTimeout(retryTimer);
    clearTimeout(parkTimer);
    source?.close();
  });
  addEventListener("pageshow", (ev) => {
    if (!ev.persisted) return;
    // Its own reopening: the wake and hidden-tab checks would read the time
    // away as a sleep and open it a second time.
    tick = Date.now();
    hiddenAt = 0;
    parked = false;
    openLive();
  });
}

/* ── clock ───────────────────────────────────────────────────────────── */

// startClock keeps the top bar's day and clock, which read the time as the chart
// does: day() and now() are their texts (chart.js zoneDay, zoneClock).
export function startClock(now, day) {
  const node = $("#top-clock"), date = $("#top-date");
  if (!node) return;
  const tick = () => {
    node.textContent = now();
    const today = day();
    if (date.textContent !== today) date.textContent = today;
  };
  tick();
  setInterval(tick, 1000);
}

/* ── misc ────────────────────────────────────────────────────────────── */

export function uid() {
  return Math.random().toString(36).slice(2, 10) + Date.now().toString(36).slice(-4);
}

// placeMenu keeps a floating panel inside the viewport near an anchor.
export function placeMenu(node, anchor, gap = 4) {
  node.hidden = false;
  const a = anchor.getBoundingClientRect();
  const m = node.getBoundingClientRect();
  let left = a.right + gap;
  if (left + m.width > innerWidth - 8) left = Math.max(8, a.left - m.width - gap);
  let top = a.top;
  if (top + m.height > innerHeight - 8) top = Math.max(8, innerHeight - m.height - 8);
  node.style.left = `${left}px`;
  node.style.top = `${top}px`;
}
