// The Journal page: the trader's workbook (Trade_Journal_v2.xlsx) as a page.
// Its Journal sheet is a table over the journal's trades — blue columns typed
// in, grey ones computed (bookmath.js) — with its İstatistik and Ayarlar
// sheets beside it. Demo trades arrive on their own, prices and K/Z filled.

import { $, $$, el, api, post, del, toast, guard, onLive, money, ticker } from "./core.js";
import { rows, perf, account, breakdown, fromTR, trParts, DAYS } from "./bookmath.js";

const state = {
  tab: "journal",
  filter: "",        // the account shown; "" is every account
  trades: [],
  settings: null,
  demoStart: null,   // the demo account's own start, for the Demo filter
  drafts: [],        // new rows not yet complete enough to save
  rows: [],
};

const PAGE_KEY = "book.page";

/* ── columns ────────────────────────────────────────────────────────── */

// Each column of the Journal sheet: "in" ones are typed (blue head), "auto"
// ones computed (grey head). list names a drop-down from the settings; demo
// marks what the demo account owns and the page must not change.
const COLS = [
  { k: "no", h: "No", auto: true },
  { k: "date", h: "Tarih", type: "date", demo: true },
  { k: "day", h: "Gün", auto: true },
  { k: "time", h: "Saat (TR)", type: "time", demo: true },
  { k: "account", h: "Hesap", list: "account", demo: true },
  { k: "symbol", h: "Parite", list: "symbol", free: true, demo: true },
  { k: "session", h: "Seans / KZ", list: "session" },
  { k: "side", h: "Yön", fixed: ["Long", "Short"], demo: true },
  { k: "setup", h: "Setup", list: "setup", free: true },
  { k: "bias", h: "HTF Bias", fixed: ["Bullish", "Bearish", "Nötr"] },
  { k: "lots", h: "Lot", type: "number", demo: true },
  { k: "riskUsd", h: "Risk ($)", type: "number", demo: true },
  { k: "entryPrice", h: "Giriş", type: "number", demo: true },
  { k: "stopPrice", h: "Stop", type: "number", demo: true },
  { k: "targetPrice", h: "TP", type: "number", demo: true },
  { k: "exitPrice", h: "Çıkış", type: "number", demo: true },
  { k: "overnight", h: "Gece taşındı?", fixed: ["Evet", "Hayır"] },
  { k: "pnl", h: "K/Z ($)", type: "number", demo: true, title: "komisyon dahil" },
  { k: "planRR", h: "Plan R:R", auto: true },
  { k: "r", h: "Sonuç R", auto: true },
  { k: "result", h: "Sonuç", auto: true },
  { k: "riskPct", h: "Risk %", auto: true },
  { k: "balance", h: "Bakiye", auto: true },
  { k: "dailyPnl", h: "Günlük K/Z", auto: true },
  { k: "dd", h: "Zirveden DD %", auto: true },
  { k: "rulesOk", h: "Kurallara uydum?", fixed: ["Evet", "Hayır"] },
  { k: "emotion", h: "Duygu", list: "emotion" },
  { k: "lesson", h: "Hata / Ders", type: "text", wide: true },
  { k: "shot", h: "Ekran görüntüsü", type: "url" },
  { k: "note", h: "Not", type: "text", wide: true },
  { k: "lossRun", h: "Kayıp serisi", auto: true },
  { k: "winRun", h: "Kazanç serisi", auto: true },
];

/* ── loading ────────────────────────────────────────────────────────── */

export const loadBook = guard(async () => {
  if (!state.wired) wire();
  const [trades, settings, demo] = await Promise.all([
    api("/api/journal"),
    api("/api/book/settings"),
    api("/api/demo").catch(() => null),
  ]);
  state.trades = trades || [];
  state.settings = settings;
  state.demoStart = demo?.account?.start ?? null;
  renderFilter();
  render();
});

function wire() {
  state.wired = true;
  try { state.tab = localStorage.getItem(PAGE_KEY) || "journal"; } catch { /* private window */ }
  for (const b of $$(".bk-tab")) b.addEventListener("click", () => {
    state.tab = b.dataset.page;
    try { localStorage.setItem(PAGE_KEY, state.tab); } catch { /* private window */ }
    render();
  });
  $("#bk-filter").addEventListener("change", (ev) => { state.filter = ev.target.value; render(); });
  $("#bk-new").addEventListener("click", addDraft);
  // A demo fill or close, or a trade saved elsewhere, changes the sheet.
  onLive("demo", () => { if (!$("#view-book").hidden) softReload(); });
  onLive("prop", () => { if (!$("#view-book").hidden) softReload(); });
}

// softReload re-reads the trades without disturbing a cell being typed into.
let reloadTimer = 0;
function softReload() {
  clearTimeout(reloadTimer);
  reloadTimer = setTimeout(async () => {
    if ($("#bk-body")?.contains(document.activeElement)) { softReload(); return; }
    try { state.trades = await api("/api/journal"); render(); } catch { /* the next event retries */ }
  }, 600);
}

function renderFilter() {
  const sel = $("#bk-filter");
  const seen = new Set(state.settings.lists.account || []);
  for (const t of state.trades) if (t.account) seen.add(t.account);
  const keep = state.filter;
  sel.innerHTML = "";
  sel.append(el("option", { value: "", text: "Tüm hesaplar" }));
  for (const a of seen) sel.append(el("option", { value: a, text: a }));
  sel.value = [...seen].includes(keep) ? keep : "";
  state.filter = sel.value;
}

/* ── rendering ──────────────────────────────────────────────────────── */

function shown() {
  return state.trades.filter((t) => !state.filter || t.account === state.filter);
}

// startFor is the balance the shown rows run from: the demo account's own
// when only demo trades are shown, the settings' otherwise.
function startFor() {
  if (state.filter === "Demo" && state.demoStart) return state.demoStart;
  return state.settings.startBalance;
}

function render() {
  if (!state.settings) return;
  for (const b of $$(".bk-tab")) b.classList.toggle("on", b.dataset.page === state.tab);
  $("#bk-new").hidden = state.tab !== "journal";
  state.rows = rows(shown(), state.settings, startFor());
  const body = $("#bk-body");
  if (state.tab === "journal") renderSheet(body);
  else if (state.tab === "stats") renderStats(body);
  else renderSettings(body);
  $("#bk-count").textContent = `${state.rows.length} işlem`;
}

const fmtN = (v, d = 2) => (v === null || v === undefined || !isFinite(v) ? "" : v.toLocaleString("tr-TR", { minimumFractionDigits: d, maximumFractionDigits: d }));
const fmtPct = (v, d = 2) => (v === null || v === undefined || !isFinite(v) ? "" : `%${(v * 100).toFixed(d)}`);
const sign = (v) => (v > 0 ? "pos" : v < 0 ? "neg" : "");

// cellValue is what an input shows for a column of a row.
function inputValue(c, x) {
  const t = x.t;
  switch (c.k) {
    case "date": return x.date;
    case "time": return x.time;
    case "symbol": return t.symbol ? ticker(t.symbol) : "";
    case "side": return t.side === "short" ? "Short" : t.side === "long" ? "Long" : "";
    case "session": return x.session;
    case "overnight": return x.overnight;
    default: {
      const v = t[c.k];
      return v === null || v === undefined || v === 0 && c.type === "number" && c.k !== "pnl" ? "" : String(v);
    }
  }
}

// autoCell writes a grey column, with the workbook's colours.
function autoCell(c, x) {
  const s = state.settings;
  switch (c.k) {
    case "no": return [String(x.no), ""];
    case "day": return [x.day, ""];
    case "planRR": return [fmtN(x.planRR), ""];
    case "r": return [fmtN(x.r), sign(x.r)];
    case "result": return [x.result, { Win: "bk-win", Loss: "bk-loss", BE: "bk-be" }[x.result] || ""];
    case "riskPct": return [fmtPct(x.riskPct), x.riskPct > s.riskTarget * 1.05 ? "bk-alarm" : ""];
    case "balance": return [fmtN(x.balance), ""];
    case "dailyPnl": return [fmtN(x.dailyPnl), x.dailyPnl <= -startFor() * s.dailyLimit ? "bk-alarm" : sign(x.dailyPnl)];
    case "dd": return [fmtPct(x.dd), x.dd <= -s.maxDrawdown ? "bk-alarm" : x.dd < 0 ? "neg" : ""];
    case "lossRun": return [x.lossRun ?? "", ""];
    case "winRun": return [x.winRun ?? "", ""];
  }
  return ["", ""];
}

function optionsFor(c) {
  if (c.fixed) return c.fixed;
  return state.settings.lists[c.list] || [];
}

function renderSheet(body) {
  body.innerHTML = "";
  const table = el("table", { class: "bk-sheet" });
  const head = el("tr");
  for (const c of COLS) head.append(el("th", { class: c.auto ? "auto" : "in", text: c.h, title: c.title || "" }));
  head.append(el("th", { class: "auto" }));
  table.append(el("thead", {}, [head]));
  const tb = el("tbody");
  for (const x of state.rows) tb.append(rowNode(x));
  for (const d of state.drafts) tb.append(rowNode(draftRow(d), d));
  table.append(tb);
  // Shared drop-downs for the free columns: a list to pick from, any text allowed.
  for (const name of ["symbol", "setup"]) {
    const dl = el("datalist", { id: `bk-dl-${name}` });
    for (const v of state.settings.lists[name] || []) dl.append(el("option", { value: v }));
    body.append(dl);
  }
  if (!state.rows.length && !state.drafts.length) {
    body.append(el("p", { class: "bk-empty", text: "Henüz işlem yok. “+ İşlem” ile ekle; demo hesapta açtığın işlemler buraya kendiliğinden düşer." }));
  }
  body.append(el("div", { class: "bk-scroll" }, [table]));
  body.append(el("p", { class: "bk-legend", text: "Mavi başlık: sen doldurursun · Gri başlık: kendisi hesaplar · Demo işlemlerin fiyatları kilitli; seans, setup, bias, duygu ve notlar senin." }));
}

function draftRow(d) {
  return { t: d, no: "", date: d.date, time: d.time, day: DAYS[(new Date(d.date + "T12:00:00Z").getUTCDay() + 6) % 7], session: d.sessionTag || "", overnight: d.overnight || "", draft: true };
}

function rowNode(x, draft = null) {
  const tr = el("tr", { "data-id": draft ? "" : String(x.t.id), class: draft ? "bk-draft" : x.t.source === "demo" ? "bk-demo" : "" });
  const locked = x.t.source === "demo";
  for (const c of COLS) {
    const td = el("td", { "data-k": c.k });
    if (c.auto) {
      const [text, cls] = autoCell(c, x);
      td.textContent = text;
      td.className = "auto " + cls;
    } else if (locked && c.demo) {
      td.className = "lock";
      const v = inputValue(c, x);
      td.textContent = c.type === "number" && v !== "" ? fmtN(Number(v), c.k === "lots" ? 2 : undefined) : v;
      if (c.k === "pnl" && v !== "" && sign(Number(v))) td.classList.add(sign(Number(v)));
    } else {
      td.append(inputFor(c, x, draft));
      if (c.k === "rulesOk" && x.t.rulesOk === "Hayır") td.classList.add("bk-alarm");
      if (c.k === "pnl" && typeof x.t.pnl === "number" && sign(x.t.pnl)) td.classList.add(sign(x.t.pnl));
      if (c.k === "shot" && x.t.shot) {
        td.append(el("a", { href: x.t.shot, target: "_blank", rel: "noopener noreferrer", class: "bk-link", text: "↗", title: "Aç" }));
      }
    }
    tr.append(td);
  }
  const act = el("td", { class: "auto" });
  act.append(el("button", { type: "button", class: "ghost small bk-del", title: draft ? "Taslağı sil" : "İşlemi sil", text: "✕", onclick: guard(() => removeRow(x, draft)) }));
  tr.append(act);
  return tr;
}

function inputFor(c, x, draft) {
  const v = inputValue(c, x);
  let node;
  if (c.fixed || (c.list && !c.free)) {
    node = el("select", {}, [el("option", { value: "", text: "" }), ...optionsFor(c).map((o) => el("option", { value: o, text: o }))]);
    if (v && !optionsFor(c).includes(v)) node.append(el("option", { value: v, text: v }));
    node.value = v;
  } else {
    const type = c.type === "number" ? "number" : c.type === "date" ? "date" : c.type === "time" ? "time" : c.type === "url" ? "url" : "text";
    node = el("input", { type, value: v, step: type === "number" ? "any" : null, list: c.free ? `bk-dl-${c.list}` : null, placeholder: c.k === "shot" ? "https://…" : "" });
  }
  node.className = "bk-in" + (c.wide ? " wide" : "");
  node.addEventListener("change", guard(() => edit(x, c, node.value, draft)));
  return node;
}

/* ── editing ────────────────────────────────────────────────────────── */

// isSet tells a real time from Go's zero time, which is how the server writes
// an exit that has not happened.
const isSet = (ts) => !!ts && !String(ts).startsWith("0001-");

// apply writes one typed cell into a trade, the way the journal stores it.
function apply(t, c, raw) {
  const v = raw.trim();
  const n = v === "" ? null : Number(v.replace(",", "."));
  switch (c.k) {
    case "date": case "time": {
      const now = trParts(t.entryTime);
      const date = c.k === "date" ? v : now.date;
      const time = c.k === "time" ? v : now.time;
      if (!date) return;
      t.entryTime = fromTR(date, time || "00:00");
      if (isSet(t.exitTime) && Date.parse(t.exitTime) < Date.parse(t.entryTime)) t.exitTime = t.entryTime;
      return;
    }
    case "symbol": t.symbol = v.toUpperCase(); return;
    case "side": t.side = v === "Short" ? "short" : v === "Long" ? "long" : ""; return;
    case "session": t.sessionTag = v; return;
    case "pnl": case "riskUsd": t[c.k] = n === null || !isFinite(n) ? null : n; return;
    case "lots": case "entryPrice": case "stopPrice": case "targetPrice":
      t[c.k] = n === null || !isFinite(n) ? 0 : n; return;
    case "exitPrice": {
      t.exitPrice = n === null || !isFinite(n) ? 0 : n;
      if (t.exitPrice > 0) {
        // How it ended, as the journal names it: at the target, at the stop,
        // or anywhere else by hand.
        t.outcome = t.exitPrice === t.targetPrice ? "target" : t.exitPrice === t.stopPrice ? "stop" : "manual";
        if (!isSet(t.exitTime) || Date.parse(t.exitTime) < Date.parse(t.entryTime)) t.exitTime = t.entryTime;
      } else {
        t.outcome = "open";
        t.exitTime = null;
      }
      return;
    }
    default: t[c.k] = v;
  }
}

async function edit(x, c, raw, draft) {
  if (draft) {
    if (c.k === "date") draft.date = raw;
    if (c.k === "time") draft.time = raw;
    apply(draft, c, raw);
    if (draft.symbol && draft.side && draft.entryPrice > 0) {
      const { date, time, ...t } = draft;
      const saved = await post("/api/journal", t);
      state.drafts = state.drafts.filter((d) => d !== draft);
      state.trades.push(saved);
      renderFilter();
      render();
      toast("İşlem kaydedildi");
    }
    return;
  }
  // The trade as last saved, not as it was when the row was drawn: two cells
  // typed one after the other must not have the second undo the first.
  const t = structuredClone(state.trades.find((y) => y.id === x.t.id) || x.t);
  apply(t, c, raw);
  try {
    const saved = await post("/api/journal", t);
    state.trades = state.trades.map((y) => (y.id === saved.id ? saved : y));
  } catch (err) {
    render(); // put the cell back as it was
    throw err;
  }
  if (c.k === "account") renderFilter();
  refreshAuto();
}

// refreshAuto recomputes the grey columns in place, leaving the inputs, and
// whatever has focus, alone.
function refreshAuto() {
  state.rows = rows(shown(), state.settings, startFor());
  const tb = $("#bk-body tbody");
  if (!tb) return;
  const byId = new Map(state.rows.map((x) => [String(x.t.id), x]));
  const order = state.rows.map((x) => String(x.t.id));
  const current = [...tb.querySelectorAll("tr[data-id]:not([data-id=''])")].map((r) => r.dataset.id);
  // A changed date can move a row; then the table is drawn again.
  if (order.join() !== current.join()) { render(); return; }
  for (const tr of tb.querySelectorAll("tr[data-id]")) {
    const x = byId.get(tr.dataset.id);
    if (!x) continue;
    for (const c of COLS) {
      if (!c.auto) continue;
      const td = tr.querySelector(`td[data-k="${c.k}"]`);
      const [text, cls] = autoCell(c, x);
      td.textContent = text;
      td.className = "auto " + cls;
    }
    const pnlCell = tr.querySelector('td[data-k="pnl"]');
    if (pnlCell && !pnlCell.classList.contains("lock")) {
      pnlCell.classList.remove("pos", "neg");
      if (typeof x.t.pnl === "number" && sign(x.t.pnl)) pnlCell.classList.add(sign(x.t.pnl));
    }
    const rulesCell = tr.querySelector('td[data-k="rulesOk"]');
    rulesCell?.classList.toggle("bk-alarm", x.t.rulesOk === "Hayır");
  }
}

function addDraft() {
  const now = new Date(Date.now() + 3 * 3600 * 1000);
  const pad = (n) => String(n).padStart(2, "0");
  const date = `${now.getUTCFullYear()}-${pad(now.getUTCMonth() + 1)}-${pad(now.getUTCDate())}`;
  const time = `${pad(now.getUTCHours())}:${pad(now.getUTCMinutes())}`;
  state.drafts.push({
    date, time, entryTime: fromTR(date, time), symbol: "", side: "", entryPrice: 0, stopPrice: 0, targetPrice: 0,
    exitPrice: 0, outcome: "open", lots: 0, account: state.filter || state.settings.lists.account?.[0] || "",
    pnl: null, riskUsd: null,
  });
  render();
  toast("Parite, yön ve giriş fiyatı girilince kaydedilir");
  const last = $$("#bk-body tr.bk-draft").pop();
  last?.querySelector('td[data-k="symbol"] input')?.focus();
}

async function removeRow(x, draft) {
  if (draft) {
    state.drafts = state.drafts.filter((d) => d !== draft);
    render();
    return;
  }
  const what = `${x.date} ${ticker(x.t.symbol)} ${x.t.side === "short" ? "Short" : "Long"}`;
  if (!confirm(`${what} işlemi silinsin mi?${x.t.source === "demo" ? "\nDemo hesaptaki kaydı kalır, yalnız Journal satırı silinir." : ""}`)) return;
  await del(`/api/journal/${x.t.id}`);
  state.trades = state.trades.filter((t) => t.id !== x.t.id);
  render();
}

/* ── İstatistik ─────────────────────────────────────────────────────── */

function renderStats(body) {
  const rs = state.rows;
  const p = perf(rs);
  const a = account(rs, state.settings, startFor());
  const R = (v) => (v === null ? "—" : `${fmtN(v)}R`);
  const P = (v) => (v === null ? "—" : fmtPct(v, 1));
  const $v = (v) => (v === null ? "—" : `${fmtN(v)} $`);
  const line = (k, v, cls = "") => el("div", { class: "bk-kv" }, [el("span", { text: k }), el("b", { class: cls, text: v })]);
  const perfBox = el("section", { class: "bk-card" }, [
    el("h3", { text: "Performans" }),
    line("Toplam işlem", String(p.n)),
    line("Win / Loss / BE", `${p.win} / ${p.loss} / ${p.be}`),
    line("Win rate (BE hariç)", P(p.winRate)),
    line("Ortalama kazanç", R(p.avgWin), "pos"),
    line("Ortalama kayıp", R(p.avgLoss), "neg"),
    line("Beklenti (işlem başı)", R(p.expectancy), sign(p.expectancy)),
    line("Toplam R", R(p.totalR), sign(p.totalR)),
    line("Profit factor", p.pf === null ? "—" : fmtN(p.pf)),
    line("En büyük kazanç / kayıp", `${R(p.best)} / ${R(p.worst)}`),
    line("Maks. ardışık kayıp / kazanç", `${p.maxLossRun} / ${p.maxWinRun}`),
    line("Kurallara uyulan işlem", P(p.rulesShare)),
    line("Win rate — kurallara uyunca", P(p.winRateRuled)),
    line("Win rate — kuralı bozunca", P(p.winRateBroke)),
  ]);
  const statusCls = a.status === "Devam" ? "" : a.status === "Kâr hedefi tamam" ? "pos" : "bk-alarm";
  const acctBox = el("section", { class: "bk-card" }, [
    el("h3", { text: `Hesap durumu${state.filter ? " · " + state.filter : ""}` }),
    line("Başlangıç bakiyesi", $v(a.start)),
    line("Toplam K/Z", $v(a.total), sign(a.total)),
    line("Güncel bakiye", $v(a.balance)),
    line("Getiri", P(a.ret), sign(a.ret)),
    line("Kâr hedefi / kalan", `${$v(a.target)} / ${$v(a.toTarget)}`),
    line("Maks. drawdown (zirveden)", P(a.maxDD), a.maxDD < 0 ? "neg" : ""),
    line("DD limitine kalan", P(a.toDDLimit)),
    line("En kötü gün / günlük limit", `${$v(a.worstDay)} / −${$v(a.dailyLimit)}`, a.worstDay !== null && a.worstDay <= -a.dailyLimit ? "bk-alarm" : ""),
    line("Ortalama risk / işlem", P(a.avgRisk)),
    line("Risk hedefini aşan işlem", String(a.overRisk), a.overRisk ? "bk-alarm" : ""),
    line("Win rate — gece taşınan / gün içi", `${P(a.winRateOvernight)} / ${P(a.winRateIntraday)}`),
    line("Durum", a.status, statusCls),
  ]);
  const cut = (title, key) => {
    const g = breakdown(rs, key);
    const t = el("table", { class: "bk-cut" }, [el("thead", {}, [el("tr", {}, [
      el("th", { text: title }), el("th", { class: "r", text: "İşlem" }), el("th", { class: "r", text: "Win %" }),
      el("th", { class: "r", text: "Toplam R" }), el("th", { class: "r", text: "Ort. R" }),
    ])])]);
    const tb = el("tbody");
    for (const x of g) {
      tb.append(el("tr", {}, [el("td", { text: x.name }), el("td", { class: "r", text: String(x.n) }), el("td", { class: "r", text: P(x.winRate) }),
        el("td", { class: "r " + sign(x.totalR), text: fmtN(x.totalR) }), el("td", { class: "r " + sign(x.avgR), text: fmtN(x.avgR) })]));
    }
    if (!g.length) tb.append(el("tr", {}, [el("td", { colspan: "5", class: "muted", text: "—" })]));
    t.append(tb);
    return el("section", { class: "bk-card" }, [el("h3", { text: `${title} bazında` }), t]);
  };
  body.innerHTML = "";
  body.append(el("div", { class: "bk-stats" }, [
    perfBox, acctBox,
    cut("Seans", (x) => x.session), cut("Parite", (x) => ticker(x.t.symbol)), cut("Setup", (x) => x.t.setup),
    cut("Gün", (x) => x.day), cut("Yön", (x) => (x.t.side === "short" ? "Short" : "Long")),
  ]));
}

/* ── Ayarlar ────────────────────────────────────────────────────────── */

const LIST_NAMES = [
  ["account", "Hesap"], ["symbol", "Parite"], ["session", "Seans"], ["setup", "Setup"],
  ["emotion", "Duygu"], ["tf", "Giriş TF"], ["version", "Kural sürümü"],
];

function renderSettings(body) {
  const s = state.settings;
  const pct = (id, label, v, hint) => el("label", { class: "bk-set" }, [
    el("span", { text: label }), el("input", { id, type: "number", step: "any", value: +(v * 100).toFixed(4) }), el("i", { text: "%" }), el("small", { text: hint }),
  ]);
  const form = el("form", { class: "bk-settings", onsubmit: (ev) => { ev.preventDefault(); saveSettings(); } }, [
    el("section", { class: "bk-card" }, [
      el("h3", { text: "Hesap ayarları" }),
      el("label", { class: "bk-set" }, [el("span", { text: "Başlangıç bakiyesi" }), el("input", { id: "bs-start", type: "number", step: "any", value: s.startBalance }), el("i", { text: "$" }), el("small", { text: "Challenge ya da hesap büyüklüğün. Demo süzgecinde demo hesabın kendi başlangıcı kullanılır." })]),
      pct("bs-risk", "İşlem başı risk hedefi", s.riskTarget, "Bunu aşan işlemler Journal'da kırmızı görünür."),
      pct("bs-daily", "Günlük maks. kayıp", s.dailyLimit, "Firmanın kuralı; başlangıç bakiyesi üzerinden."),
      pct("bs-dd", "Maks. toplam drawdown", s.maxDrawdown, "Zirveden."),
      pct("bs-target", "Kâr hedefi", s.profitTarget, "Challenge fazının hedefi."),
      el("label", { class: "bk-set" }, [el("span", { text: "Breakeven eşiği" }), el("input", { id: "bs-be", type: "number", step: "any", value: s.breakevenR }), el("i", { text: "R" }), el("small", { text: "Sonucu ±bu değerin içinde kalan işlem BE sayılır." })]),
    ]),
    el("section", { class: "bk-card" }, [
      el("h3", { text: "Açılır listeler" }),
      el("p", { class: "muted", text: "Her satıra bir seçenek. Yön, HTF Bias ve Evet/Hayır sabittir; hesaplar onları okur." }),
      el("div", { class: "bk-lists" }, LIST_NAMES.map(([k, label]) => el("label", {}, [
        el("span", { text: label }), el("textarea", { id: `bs-list-${k}`, rows: "8", text: (s.lists[k] || []).join("\n") }),
      ]))),
    ]),
    el("section", { class: "bk-card" }, [
      el("h3", { text: "Parite maliyetleri" }),
      el("p", { class: "muted", text: "Spread + komisyon, fiyat biriminde, açılış ve kapanış toplamı (XAUUSD 0.35 = 35 cent). Backtest'in net R'si bunu düşecek. Satır başına: PARİTE değer" }),
      el("textarea", { id: "bs-costs", rows: "8", text: Object.entries(s.costs || {}).map(([k, v]) => `${k} ${v}`).join("\n") }),
    ]),
    el("div", { class: "bk-save" }, [el("button", { class: "primary", type: "submit", text: "Kaydet" })]),
  ]);
  body.innerHTML = "";
  body.append(form);
}

const saveSettings = guard(async () => {
  const val = (id) => Number(String($(`#${id}`).value).replace(",", "."));
  const lists = {};
  for (const [k] of LIST_NAMES) lists[k] = $(`#bs-list-${k}`).value.split("\n").map((v) => v.trim()).filter(Boolean);
  const costs = {};
  for (const line of $("#bs-costs").value.split("\n")) {
    const m = line.trim().match(/^(\S+)\s+([\d.,]+)$/);
    if (m) costs[m[1].toUpperCase()] = Number(m[2].replace(",", "."));
  }
  state.settings = await post("/api/book/settings", {
    startBalance: val("bs-start"), riskTarget: val("bs-risk") / 100, dailyLimit: val("bs-daily") / 100,
    maxDrawdown: val("bs-dd") / 100, profitTarget: val("bs-target") / 100, breakevenR: val("bs-be"), lists, costs,
  });
  renderFilter();
  toast("Ayarlar kaydedildi");
  render();
});
