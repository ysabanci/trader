// The replay journal: trades recorded by hand while stepping through history,
// scored in R and — with a firm profile selected — put through the same rule
// engine a simulation goes through.

import { $, el, api, post, del, toast, guard, money, num0, ok, ticker, venue, venueTag, ask, signed, facts, refill } from "./core.js";
import { profileName } from "./proppick.js";
import { renderPropReport } from "./prop.js";
import { loadSpec, recalc, showQuote, currentSize } from "./ticket.js";

const OUTCOME_LABEL = {
  open: "Açık", target: "Hedef", stop: "Stop", manual: "Elle",
};

let trades = [];
let editingID = 0;
// dialogBase is the trade as it was, or the new one's book: the form carries
// only its own fields, and saving it must not wipe the ones it does not show
// (the Journal page's columns, the backtest's).
let dialogBase = {};

/* ── time helpers ───────────────────────────────────────────────────── */

// A datetime-local input speaks local wall time with no zone. These convert
// against UTC explicitly so a trade recorded at 14:00 UTC does not come back
// shifted by the browser's offset.
function toLocalInput(iso) {
  if (!iso) return "";
  const d = new Date(iso);
  if (isNaN(d)) return "";
  const p = (n) => String(n).padStart(2, "0");
  return `${d.getUTCFullYear()}-${p(d.getUTCMonth() + 1)}-${p(d.getUTCDate())}` +
    `T${p(d.getUTCHours())}:${p(d.getUTCMinutes())}:${p(d.getUTCSeconds())}`;
}

function fromLocalInput(v) {
  if (!v) return null;
  // Appending Z reads the typed value as UTC, matching toLocalInput.
  const d = new Date(v.length === 16 ? `${v}:00Z` : `${v}Z`);
  return isNaN(d) ? null : d.toISOString();
}

/* ── loading ────────────────────────────────────────────────────────── */

/* ── symbol suggestions ─────────────────────────────────────────────── */

// A symbol had to be known by heart and spelled exactly, provider prefix and
// all. It is offered instead: the watchlist first, because those are the
// instruments actually being traded, then whatever the search turns up.

let watched = [];

let symHits = [];
let symCursor = -1;

// The field shows the readable ticker; the canonical reference it stands for
// rides along in a data attribute. Storing "XAUUSD" would not resolve — the
// provider needs GC=F — and showing "yahoo:GC=F" is not what anybody calls it.
// Typing clears the reference, so a hand-edited field can never keep pointing
// at the symbol that was picked before it.
function symbolRef() {
  const node = $("#jr-symbol");
  return (node.dataset.ref || node.value).trim();
}

// canonicalise turns a hand-typed name into the reference a provider will
// actually serve. Asking /api/resolve is not enough: it answers "XAUUSD" with
// yahoo:XAUUSD, a symbol that looks right and fetches nothing, because Yahoo
// only carries gold as the futures contract GC=F. The search index is the one
// place that knows the difference, so the typed text is matched against it and
// only an unambiguous hit is adopted.
async function canonicalise(text) {
  const q = text.trim();
  if (!q) return q;
  const hits = await api(`/api/symbols?q=${encodeURIComponent(q)}&limit=25`).catch(() => []);
  const low = q.toLowerCase();
  const exact = (hits || []).filter((m) =>
    m.symbol.toLowerCase() === low ||
    ticker(m.symbol).toLowerCase() === low ||
    (m.alias || "").toLowerCase() === low);
  // Anything else is left as typed: that is how the field behaved before it
  // offered suggestions, and a guess here would be worse than a plain refusal
  // from the provider later.
  return exact.length === 1 ? exact[0].symbol : q;
}

function fillSymbols(matches) {
  symHits = matches;
  symCursor = matches.length ? 0 : -1;
  renderSymbols();
}

function renderSymbols() {
  const box = $("#jr-sym-results");
  if (!symHits.length) {
    box.hidden = true;
    box.replaceChildren();
    return;
  }
  box.replaceChildren(...symHits.map((m, i) => {
    const name = ticker(m.symbol);
    return el("div", {
      class: "hit" + (i === symCursor ? " on" : ""),
      onmouseenter: () => { symCursor = i; renderSymbols(); },
      // pointerdown rather than click: the field's blur lands first on a click
      // and would close the list before the choice registered.
      onpointerdown: (ev) => { ev.preventDefault(); chooseSymbol(m); },
    }, [
      el("span", { class: "s", text: name }),
      el("span", { class: "l", text: m.label && m.label !== name ? m.label : "" }),
      el("span", { class: "v", text: venueTag(m.symbol) }),
    ]);
  }));
  box.hidden = false;
}

function closeSymbols() {
  symHits = [];
  symCursor = -1;
  renderSymbols();
}

function chooseSymbol(m) {
  const node = $("#jr-symbol");
  node.value = ticker(m.symbol);
  node.dataset.ref = m.symbol;
  closeSymbols();
  loadSpec(m.symbol);
  recalc();
}

const searchSymbols = guard(async (q) => {
  fillSymbols(q ? await api(`/api/symbols?q=${encodeURIComponent(q)}&limit=25`) : watched);
});

let symbolTimer = null;
$("#jr-symbol").addEventListener("input", () => {
  delete $("#jr-symbol").dataset.ref;
  clearTimeout(symbolTimer);
  const q = $("#jr-symbol").value.trim();
  symbolTimer = setTimeout(() => searchSymbols(q), 160);
});

$("#jr-symbol").addEventListener("focus", () => searchSymbols($("#jr-symbol").value.trim()));
$("#jr-symbol").addEventListener("blur", () => setTimeout(closeSymbols, 120));

$("#jr-symbol").addEventListener("keydown", (ev) => {
  if (ev.key === "ArrowDown" || ev.key === "ArrowUp") {
    if (!symHits.length) return;
    ev.preventDefault();
    symCursor = (symCursor + (ev.key === "ArrowDown" ? 1 : symHits.length - 1)) % symHits.length;
    renderSymbols();
    return;
  }
  if (ev.key === "Enter" && symCursor >= 0 && symHits[symCursor]) {
    // Without this the keystroke reaches the form and saves the trade half
    // filled in, which is the opposite of what picking a symbol means.
    ev.preventDefault();
    chooseSymbol(symHits[symCursor]);
    return;
  }
  if (ev.key === "Escape" && symHits.length) {
    ev.preventDefault(); // keep the dialog open; only the list closes
    ev.stopPropagation();
    closeSymbols();
  }
});

export const loadJournal = guard(async () => {
  const [list, setups, watchlist] = await Promise.all([
    api("/api/journal?limit=500"),
    api("/api/journal/setups"),
    // Failing to load suggestions must not fail the journal: the field still
    // takes a typed symbol, which is how it worked before there was a list.
    api("/api/watchlist").catch(() => []),
  ]);
  watched = (watchlist || []).map((w) => ({ symbol: w.symbol }));
  trades = list;
  $("#jr-setup-list").replaceChildren(...setups.map((s) => el("option", { value: s })));
  $("#jr-count").textContent = `${trades.length} işlem`;
  renderTable();
  await loadSummary();
});

const loadSummary = guard(async () => {
  const q = new URLSearchParams();
  const pid = $("#jr-prop").value;
  if (pid) q.set("propProfileId", pid);
  q.set("riskPct", String(Number($("#jr-risk").value) || 1));

  const res = await api(`/api/journal/summary?${q}`);
  renderStats(res.summary.overall);
  renderCuts(res.summary);

  // The prop verdict shares one renderer with the backtest, so the two pages
  // cannot drift into describing the same rules differently.
  const host = $("#jr-prop-report");
  if (res.prop) {
    renderPropReport(res.prop, host);
  } else {
    host.hidden = true;
    host.replaceChildren();
  }
});

/* ── stats ──────────────────────────────────────────────────────────── */

function renderStats(st) {
  const host = $("#jr-stats");
  // Trades recorded without a stop are real but unmeasurable. Leaving them out
  // of the arithmetic silently would make every figure here narrower than it
  // looks, so the count is carried alongside them — and when they are all there
  // is, that is the answer rather than an empty panel.
  const unscored = st.unscored
    ? stat("Puanlanmayan", num0(st.unscored), "stop yok, R'ye girmedi")
    : null;

  if (!st.closed) {
    host.hidden = !unscored;
    host.replaceChildren(...[unscored].filter(Boolean));
    return;
  }
  host.hidden = false;
  const pf = st.hasProfitFactor ? st.profitFactorR.toFixed(2) : (st.wins ? "∞" : "—");
  host.replaceChildren(...[
    stat("Beklenti", `${sign(st.expectancy)}R`, "kapanan işlem başına", cls(st.expectancy)),
    stat("Toplam R", `${sign(st.totalR)}R`, `${num0(st.closed)} kapalı işlem`, cls(st.totalR)),
    stat("Kazanma oranı", `${st.winRatePct.toFixed(1)}%`, `${num0(st.wins)}K / ${num0(st.losses)}Z / ${num0(st.breakeven)}B`),
    stat("Ort. kazanç", `${sign(st.avgWinR)}R`, `ort. zarar ${sign(st.avgLossR)}R`),
    stat("Kâr faktörü", pf, "R cinsinden"),
    stat("En iyi / en kötü", `${sign(st.bestR)}R / ${sign(st.worstR)}R`, "tek işlem"),
    stat("En uzun zarar serisi", num0(st.maxLossStreak), "üst üste"),
    unscored,
  ].filter(Boolean));
}

const sign = (v) => (ok(v) ? signed(v, (a) => a.toFixed(2)) : "—");
const cls = (v) => (v > 0 ? "pos" : v < 0 ? "neg" : "");

function stat(k, v, sub, extra) {
  return el("div", { class: "stat" }, [
    el("div", { class: "k", text: k }),
    el("div", { class: `v ${extra || ""}`, text: v }),
    sub ? el("div", { class: "s", text: sub }) : null,
  ]);
}

function renderCuts(summary) {
  const host = $("#jr-cuts");
  const grid = $("#jr-cuts-grid");
  const cuts = [
    ["Setup", summary.bySetup],
    ["Seans", summary.bySession],
    ["Sembol", summary.bySymbol],
  ].filter(([, rows]) => rows && rows.length);

  if (!cuts.length) {
    host.hidden = true;
    return;
  }
  host.hidden = false;
  grid.replaceChildren(...cuts.map(([label, rows]) =>
    el("div", { class: "jr-cut" }, [
      el("div", { class: "jr-cut-head", text: label }),
      el("table", {}, [
        el("thead", {}, el("tr", {}, [
          el("th", { text: "" }), el("th", { class: "r", text: "İşlem" }),
          el("th", { class: "r", text: "Kazanma" }), el("th", { class: "r", text: "Beklenti" }),
          el("th", { class: "r", text: "Toplam R" }),
        ])),
        el("tbody", {}, rows.map((b) => el("tr", {}, [
          el("td", { text: b.key }),
          el("td", { class: "r", text: num0(b.stats.closed) }),
          el("td", { class: "r", text: b.stats.closed ? `${b.stats.winRatePct.toFixed(0)}%` : "—" }),
          el("td", { class: `r ${cls(b.stats.expectancy)}`, text: b.stats.closed ? `${sign(b.stats.expectancy)}R` : "—" }),
          el("td", { class: `r ${cls(b.stats.totalR)}`, text: b.stats.closed ? `${sign(b.stats.totalR)}R` : "—" }),
        ]))),
      ]),
    ])));
}

/* ── table ──────────────────────────────────────────────────────────── */

function renderTable() {
  const host = $("#jr-table");
  if (!trades.length) {
    host.replaceChildren(el("p", {
      class: "empty",
      text: "Henüz işlem yok. Grafikte geri oynatmayı açıp ✎ ile o bardan işlem kaydedebilirsin.",
    }));
    return;
  }
  const cols = ["Giriş", "Sembol", "Yön", "Setup", "Seans", "Giriş", "Stop", "Çıkış", "R", "Plan", "Sonuç", ""];
  host.replaceChildren(el("table", {}, [
    el("thead", {}, el("tr", {}, cols.map((c) => el("th", { text: c })))),
    el("tbody", {}, trades.map((t) => el("tr", {}, [
      el("td", { text: t.entryTime.slice(0, 16).replace("T", " ") }),
      el("td", { text: t.symbol }),
      el("td", { class: t.side === "long" ? "pos" : "neg", text: t.side === "long" ? "Long" : "Short" }),
      el("td", { text: t.setup || "—" }),
      el("td", { text: t.session || "—" }),
      el("td", { class: "r", text: fmtPrice(t.entryPrice) }),
      el("td", { class: "r", text: fmtPrice(t.stopPrice) }),
      el("td", { class: "r", text: t.exitPrice ? fmtPrice(t.exitPrice) : "—" }),
      el("td", {
        class: `r ${t.scored ? cls(t.r) : ""}`,
        // A trade with no stop has no R. Showing "0R" would read as a
        // breakeven, which is a different thing from unmeasured.
        text: t.scored ? (t.outcome === "open" ? "—" : `${sign(t.r)}R`) : "R yok",
        title: t.scored ? "" : "Stop girilmediği için R hesaplanamıyor",
      }),
      el("td", { class: "r", text: t.plannedR ? `${t.plannedR.toFixed(1)}R` : "—" }),
      el("td", { text: OUTCOME_LABEL[t.outcome] || t.outcome }),
      el("td", {}, [
        el("button", { class: "ghost small", type: "button", text: "✎", title: "Düzenle", onclick: () => openDialog(t) }),
        el("button", {
          class: "ghost small danger", type: "button", text: "✕", title: "Sil",
          onclick: guard(async () => {
            if (!(await ask({ title: "Bu işlem silinsin mi?", ok: "Sil", danger: true }))) return;
            await del(`/api/journal/${t.id}`);
            document.dispatchEvent(new Event("journal-changed")); // the chart's trade arrows
            toast("İşlem silindi");
            await loadJournal();
          }),
        }),
      ]),
    ]))),
  ]));
}

const fmtPrice = (v) => (ok(v) && v ? String(v) : "—");

/* ── dialog ─────────────────────────────────────────────────────────── */

const V = (id) => $(`#${id}`).value.trim();
const N = (id) => { const v = Number($(`#${id}`).value); return isFinite(v) ? v : 0; };

export function openDialog(trade, prefill) {
  editingID = trade?.id || 0;
  dialogBase = trade ? structuredClone(trade) : { book: prefill?.book || "" };
  $("#jr-dlg-title").textContent = editingID ? "İşlemi düzenle" : "İşlem kaydet";
  $("#jr-error").hidden = true;

  const t = trade || Object.assign({
    side: "long", symbol: "", interval: "", entryPrice: "", stopPrice: "",
    targetPrice: "", entryTime: "", exitTime: "", exitPrice: "", outcome: "open",
    maePrice: "", riskPct: "", setup: "", note: "",
  }, prefill || {});

  $("#jr-side").value = t.side || "long";
  // Shown by its readable name, remembered by its canonical reference — the
  // same split the dropdown maintains.
  const symNode = $("#jr-symbol");
  symNode.value = t.symbol ? ticker(t.symbol) : "";
  if (t.symbol) symNode.dataset.ref = t.symbol;
  else delete symNode.dataset.ref;
  $("#jr-interval").value = t.interval || "";
  $("#jr-entry").value = t.entryPrice || "";
  $("#jr-stop").value = t.stopPrice || "";
  $("#jr-target").value = t.targetPrice || "";
  // A trade needs a time, but making someone type one they already know is
  // friction for nothing: an entry recorded now defaults to now.
  $("#jr-entry-time").value = toLocalInput(t.entryTime) || toLocalInput(new Date().toISOString());
  $("#jr-outcome").value = t.outcome || "open";
  $("#jr-exit").value = t.exitPrice || "";
  $("#jr-exit-time").value = toLocalInput(t.exitTime);
  $("#jr-mae").value = t.maePrice || "";
  $("#jr-riskpct").value = t.riskPct || "";
  $("#jr-setup").value = t.setup || "";
  $("#jr-note").value = t.note || "";

  closeSymbols();
  $("#jr-context").textContent = prefill?.context || "Zamanlar UTC'dir.";
  $("#jr-lots").value = t.lots || "";
  // The contract terms decide what a lot and a pip mean here, so they are
  // fetched before the ticket shows any figure derived from them.
  loadSpec(t.symbol || "");
  if (prefill?.quote) showQuote(prefill.quote);
  recalc();
  $("#jr-resolved").textContent = "";
  $("#jr-outcome").dispatchEvent(new Event("change"));
  updatePreview();
  $("#jr-dialog").showModal();
}

// updatePreview shows the R the form describes before it is saved, so a stop on
// the wrong side is visible as nonsense rather than discovered on submit.
function updatePreview() {
  const side = $("#jr-side").value;
  const entry = N("jr-entry"), stop = N("jr-stop"), target = N("jr-target"), exit = N("jr-exit");
  const box = $("#jr-preview");
  if (!entry) {
    box.textContent = "";
    return;
  }
  // Recording without a stop is allowed. Saying what it costs is not: the trade
  // is kept and listed, but nothing derived from R can include it, and finding
  // that out later from a total that quietly does not add up would be worse
  // than the field being mandatory in the first place.
  if (!stop) {
    box.textContent = "Stop yok: işlem kaydedilir, R ile puanlanmaz " +
      "(beklenti, kâr faktörü ve prop değerlendirmesinin dışında kalır).";
    box.className = "jr-preview";
    return;
  }
  const unit = Math.abs(entry - stop);
  if (!unit) {
    box.textContent = "";
    return;
  }
  const wrong = (side === "long" && stop >= entry) || (side === "short" && stop <= entry);
  if (wrong) {
    box.textContent = side === "long"
      ? "Stop girişin altında olmalı."
      : "Stop girişin üstünde olmalı.";
    box.className = "jr-preview bad";
    return;
  }
  const dir = side === "short" ? -1 : 1;
  const parts = [`Risk mesafesi ${unit.toPrecision(6)}`];
  if (target) parts.push(`plan ${((target - entry) * dir / unit).toFixed(2)}R`);
  if (exit && $("#jr-outcome").value !== "open") {
    parts.push(`gerçekleşen ${((exit - entry) * dir / unit).toFixed(2)}R`);
  }
  refill(box, ...facts(parts.join(" · ")));
  box.className = "jr-preview facts";
}

function collect() {
  const outcome = $("#jr-outcome").value;
  return {
    id: editingID,
    symbol: symbolRef(),
    interval: V("jr-interval"),
    side: $("#jr-side").value,
    entryTime: fromLocalInput(V("jr-entry-time")),
    entryPrice: N("jr-entry"),
    stopPrice: N("jr-stop"),
    targetPrice: N("jr-target"),
    outcome,
    exitPrice: outcome === "open" ? 0 : N("jr-exit"),
    exitTime: outcome === "open" ? null : fromLocalInput(V("jr-exit-time")),
    maePrice: N("jr-mae"),
    riskPct: N("jr-riskpct"),
    setup: V("jr-setup"),
    note: V("jr-note"),
    lots: N("jr-lots"),
  };
}

/* ── wiring ─────────────────────────────────────────────────────────── */

for (const id of ["jr-side", "jr-entry", "jr-stop", "jr-target", "jr-exit", "jr-outcome"]) {
  $(`#${id}`).addEventListener("input", updatePreview);
}

// An open trade has no exit to fill in; hiding the inputs is less confusing
// than leaving them enabled and ignoring them.
$("#jr-outcome").addEventListener("change", () => {
  const open = $("#jr-outcome").value === "open";
  $("#jr-exit").closest("label").hidden = open;
  $("#jr-exit-time").closest("label").hidden = open;
});

/* ── resolving a trade against real candles ─────────────────────────── */

// resolvePlan asks the server what the market did to this entry and stop. The
// candles are already on the server; a remembered exit price is a guess where a
// scanned one is a fact, and the worst price a trade lived through is the thing
// a person recalls least accurately of all.
const resolvePlan = guard(async () => {
  const symbol = symbolRef();
  const entryTime = fromLocalInput(V("jr-entry-time"));
  const entry = N("jr-entry"), stop = N("jr-stop");
  if (!symbol || !entryTime || !entry || !stop) {
    // The scan answers "which level was reached first", so it needs a level to
    // look for. This is the one place a stop is still required.
    showError("İleri sarma için sembol, giriş zamanı, giriş fiyatı ve stop gerekli — " +
      "tarama hangi seviyeye önce ulaşıldığına bakıyor.");
    return;
  }
  const btn = $("#jr-resolve");
  btn.disabled = true;
  const prev = btn.textContent;
  btn.textContent = "Taranıyor…";
  try {
    const r = await post("/api/journal/resolve", {
      symbol, interval: V("jr-interval") || "15m",
      side: $("#jr-side").value, entryTime,
      entryPrice: entry, stopPrice: stop, targetPrice: N("jr-target"),
    });
    applyResolution(r);
  } catch (err) {
    showError(err.message);
  } finally {
    btn.disabled = false;
    btn.textContent = prev;
  }
});

function applyResolution(r) {
  $("#jr-outcome").value = r.outcome;
  $("#jr-outcome").dispatchEvent(new Event("change"));
  $("#jr-exit").value = r.exitPrice || "";
  $("#jr-exit-time").value = toLocalInput(r.exitTime);
  $("#jr-mae").value = r.maePrice || "";
  $("#jr-error").hidden = true;

  const bits = [];
  if (r.outcome === "open") {
    bits.push("Ne stop ne hedef görüldü — işlem açık");
  } else {
    bits.push(`${OUTCOME_LABEL[r.outcome]} · ${r.bars} bar`);
  }
  if (r.maePrice) bits.push(`en kötü ${r.maePrice}`);
  if (r.mfePrice) bits.push(`en iyi ${r.mfePrice}`);
  if (r.resolvedOn) bits.push(`${r.resolvedOn} çözünürlükte`);
  const note = $("#jr-resolved");
  refill(note, ...facts(bits.join(" · ")));
  note.className = "jr-preview facts";

  if (r.ambiguous) {
    // The finest bar available still held both levels. Saying so is the only
    // honest option; the pessimistic reading is what got recorded.
    note.textContent += " — aynı bar hem stop hem hedefi içeriyor, stop varsayıldı";
    note.className = "jr-preview bad";
  }
  updatePreview();
}

$("#jr-resolve").addEventListener("click", resolvePlan);

$("#jr-new").addEventListener("click", () => openDialog(null));
$("#jr-prop").addEventListener("change", loadSummary);
$("#jr-risk").addEventListener("change", loadSummary);

// A control the browser judges invalid inside a collapsed <details> cannot be
// focused, so the submit is refused and nothing is reported: the button simply
// stops working. Open the section holding the field instead. Capture is
// required because "invalid" does not bubble.
$("#jr-form").addEventListener("invalid", (ev) => {
  const box = ev.target.closest("details");
  if (box && !box.open) box.open = true;
}, true);

$("#jr-form").addEventListener("submit", async (ev) => {
  if (ev.submitter?.value !== "save") return;
  ev.preventDefault();
  const body = { ...dialogBase, ...collect() };
  if (!body.entryTime) {
    showError("Giriş zamanı gerekli");
    return;
  }
  // Only when the field was typed rather than picked: a chosen symbol already
  // carries its reference, and a name typed by hand may be the industry one
  // rather than the provider's.
  if (!$("#jr-symbol").dataset.ref) {
    body.symbol = await canonicalise(body.symbol);
  }
  try {
    await post("/api/journal", body);
    document.dispatchEvent(new Event("journal-changed")); // the chart's trade arrows
    $("#jr-dialog").close();
    toast(editingID ? "İşlem güncellendi" : "İşlem kaydedildi");
    await loadJournal();
  } catch (err) {
    showError(err.message);
  }
});

function showError(msg) {
  const box = $("#jr-error");
  box.textContent = msg;
  box.hidden = false;
}

// fillPropSelect mirrors the profile list the research tab shows.
export function fillPropSelect(profiles) {
  const sel = $("#jr-prop");
  const keep = sel.value;
  sel.replaceChildren(
    el("option", { value: "", text: "değerlendirme yok" }),
    ...profiles.map((p) => el("option", { value: String(p.id), text: profileName(p) })),
  );
  sel.value = profiles.some((p) => String(p.id) === keep) ? keep : "";
}
