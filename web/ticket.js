// The order ticket: direction, volume, levels, and what the whole thing costs.
//
// A platform's ticket earns its space by answering the question a trader would
// otherwise answer on paper — how many lots is 1% here, what is a pip worth,
// what does the stop cost — and by refusing to let the arithmetic be guessed.

import { $, $$, el, api, post, guard, money, ok } from "./core.js";
import { propRisk } from "./propguard.js";

let spec = null;          // contract terms for the current symbol
let rate = 1;             // quote currency -> account currency
let rateSource = "";
let lastSize = null;
let suppress = false;     // guards the price <-> pips echo

export function currentSize() { return lastSize; }
export function currentSpec() { return spec; }

const num = (id) => { const v = Number($(`#${id}`).value); return isFinite(v) ? v : 0; };
const side = () => $("#jr-side").value;
const mode = () => ($$("input[name=jr-size-mode]").find((r) => r.checked) || {}).value || "risk";

/* ── contract terms ─────────────────────────────────────────────────── */

// loadSpec fetches the contract for a symbol. Everything else on the ticket is
// meaningless until it lands: a lot is not a quantity, it is a quantity of a
// particular contract.
export const loadSpec = guard(async (symbol) => {
  if (!symbol) return;
  const res = await api(`/api/instrument?symbol=${encodeURIComponent(symbol)}`);
  spec = res.spec;
  rate = res.quoteToAccount || 0;
  rateSource = res.rateSource || "";

  $("#jr-lots").step = String(spec.lotStep);
  $("#jr-lots").min = String(spec.lotMin);
  const bits = [
    spec.class,
    `sözleşme ${money(spec.contractSize)}`,
    `pip ${spec.pipSize}`,
    `lot ${spec.lotMin}–${spec.lotMax} adım ${spec.lotStep}`,
    `${spec.quoteCurrency} · 1:${spec.leverage}`,
  ];
  $("#jr-spec").textContent = bits.join("  ·  ");
  recalc();
});

/* ── price <-> pips ─────────────────────────────────────────────────── */

// Levels can be typed either way round. A platform lets you say "30 pips" as
// readily as a price, and the two views stay in step.
function pipsFromPrice(price, entry, isStop) {
  if (!spec || !price || !entry) return "";
  const away = Math.abs(price - entry) / spec.pipSize;
  return round(away, 1);
}

function priceFromPips(pips, entry, isStop) {
  if (!spec || !pips || !entry) return "";
  const long = side() === "long";
  // A stop sits against the trade, a target with it.
  const down = isStop ? long : !long;
  const raw = entry + (down ? -1 : 1) * pips * spec.pipSize;
  return round(raw, spec.digits);
}

const round = (v, d) => Number(v.toFixed(Math.max(0, d)));

function syncPipsFromPrices() {
  if (suppress || !spec) return;
  suppress = true;
  const entry = num("jr-entry");
  $("#jr-sl-pips").value = pipsFromPrice(num("jr-stop"), entry, true);
  $("#jr-tp-pips").value = pipsFromPrice(num("jr-target"), entry, false);
  suppress = false;
}

function syncPricesFromPips() {
  if (suppress || !spec) return;
  suppress = true;
  const entry = num("jr-entry");
  const sl = num("jr-sl-pips"), tp = num("jr-tp-pips");
  if (sl) $("#jr-stop").value = priceFromPips(sl, entry, true);
  if (tp) $("#jr-target").value = priceFromPips(tp, entry, false);
  suppress = false;
}

/* ── sizing ─────────────────────────────────────────────────────────── */

let pending = null;

// recalc is debounced because it is bound to keystrokes; the arithmetic is
// cheap but the request behind it is not.
export function recalc() {
  clearTimeout(pending);
  pending = setTimeout(runSize, 120);
}

// summarise keeps the collapsed sizing section honest: the section can be shut,
// but what the trade risks should not disappear with it.
function summarise(size) {
  const node = $("#jr-size-sum");
  if (!node) return;
  if (!size || !size.lots) {
    node.textContent = "";
    return;
  }
  node.textContent = `${size.lots.toFixed(2)} lot · ${money(size.riskAmount)} risk`;
}

const runSize = guard(async () => {
  const out = $("#jr-readout");
  const warn = $("#jr-warn");
  warn.hidden = true;
  if (!spec || !num("jr-entry") || !num("jr-stop")) {
    out.replaceChildren();
    lastSize = null;
    summarise(null);
    return;
  }
  if (!rate) {
    warn.hidden = false;
    warn.textContent =
      `${spec.quoteCurrency}/hesap kuru alınamadı — lot hesabı bu kur olmadan yanlış olur.`;
    out.replaceChildren();
    lastSize = null;
    summarise(null);
    return;
  }

  const byRisk = mode() === "risk";
  const body = {
    spec, side: side(),
    balance: num("jr-balance"),
    entryPrice: num("jr-entry"),
    stopPrice: num("jr-stop"),
    takeProfit: num("jr-target"),
    quoteToAccount: rate,
  };
  if (byRisk) body.riskPct = num("jr-riskpct") || 1;
  else body.lots = num("jr-lots");

  let size;
  try {
    size = await post("/api/instrument/size", body);
  } catch (err) {
    out.replaceChildren();
    warn.hidden = false;
    warn.textContent = err.message;
    lastSize = null;
    summarise(null);
    return;
  }
  lastSize = size;
  summarise(size);

  if (byRisk) {
    suppress = true;
    $("#jr-lots").value = size.lots;
    suppress = false;
  } else if (!num("jr-riskpct")) {
    $("#jr-riskpct").placeholder = `${size.riskPct.toFixed(2)}`;
  }

  const cur = spec.quoteCurrency === "USDT" ? "USD" : "USD";
  // With a live prop account the stop is also read against what the firm
  // still allows today: the question before every trade under a daily limit.
  const pr = propRisk(size.riskAmount);
  // Filtered rather than passed through: replaceChildren takes (Node or
  // DOMString), so a null argument is not skipped — it is stringified and lands
  // in the grid as the literal word "null". Without a target price there is no
  // reward ratio, which is the common case now that the field is optional.
  out.replaceChildren(...[
    cell("Lot", size.lots ? size.lots.toFixed(2) : "—", size.lots ? "" : "neg"),
    cell("Birim", money(size.units)),
    cell("Stop", `${size.stopPips.toFixed(1)} pip`),
    cell("Pip değeri", `${money(size.pipValue)} ${cur}`, "", "lot başına"),
    cell("Risk", `${money(size.riskAmount)} ${cur}`, "neg", `${size.riskPct.toFixed(2)}%`),
    size.rewardRatio
      ? cell("Kâr / R:R", `${money(size.reward)} ${cur}`, "pos", `${size.rewardRatio.toFixed(2)}R`)
      : null,
    pr ? cell("Limitten", pr.share >= 1 ? "AŞAR" : `${Math.round(pr.share * 100)}%`,
      pr.share >= 0.5 ? "neg" : "", `${pr.kind} kalanı ${money(pr.left)}`) : null,
    cell("Nominal", money(size.notional)),
    cell("Teminat", money(size.margin), "", `1:${spec.leverage}`),
  ].filter(Boolean));

  if (size.warnings?.length) {
    warn.hidden = false;
    warn.textContent = size.warnings.join(" · ");
  } else if (rateSource && rateSource !== "aynı para birimi") {
    warn.hidden = false;
    warn.textContent = `Kur kaynağı: ${rateSource} = ${rate.toPrecision(6)}`;
  }
});

function cell(k, v, cls, sub) {
  return el("div", { class: "tk-cell" }, [
    el("div", { class: "tk-k", text: k }),
    el("div", { class: `tk-v ${cls || ""}`, text: v }),
    sub ? el("div", { class: "tk-s", text: sub }) : null,
  ]);
}

/* ── live bid/ask ───────────────────────────────────────────────────── */

// showQuote fills the two buttons with the prices they would trade at. A ticket
// that shows one price hides the spread, which is a real cost.
export function showQuote(q) {
  if (!q) return;
  const bid = ok(q.bid) && q.bid ? q.bid : q.price;
  const ask = ok(q.ask) && q.ask ? q.ask : q.price;
  if (bid) $("#jr-px-bid").textContent = String(bid);
  if (ask) $("#jr-px-ask").textContent = String(ask);
}

/* ── wiring ─────────────────────────────────────────────────────────── */

function setSide(v) {
  $("#jr-side").value = v;
  $("#jr-side-long").classList.toggle("on", v === "long");
  $("#jr-side-short").classList.toggle("on", v === "short");
  // The levels belong to a direction; flipping it inverts which side of the
  // entry they sit on, so they are recomputed rather than left contradicting it.
  syncPricesFromPips();
  recalc();
}

$("#jr-side-long").addEventListener("click", () => setSide("long"));
$("#jr-side-short").addEventListener("click", () => setSide("short"));

for (const id of ["jr-entry", "jr-stop", "jr-target"]) {
  $(`#${id}`).addEventListener("input", () => { syncPipsFromPrices(); recalc(); });
}
for (const id of ["jr-sl-pips", "jr-tp-pips"]) {
  $(`#${id}`).addEventListener("input", () => { syncPricesFromPips(); recalc(); });
}
for (const id of ["jr-riskpct", "jr-balance", "jr-lots"]) {
  $(`#${id}`).addEventListener("input", recalc);
}
$$("input[name=jr-size-mode]").forEach((r) => r.addEventListener("change", () => {
  const byRisk = mode() === "risk";
  $("#jr-lots").readOnly = byRisk;
  recalc();
}));

$("#jr-lot-up").addEventListener("click", () => stepLots(1));
$("#jr-lot-down").addEventListener("click", () => stepLots(-1));

function stepLots(dir) {
  if (!spec) return;
  // Stepping the volume is a decision to size by hand; the mode follows rather
  // than fighting the next recalculation back to the risk figure.
  const manual = $$("input[name=jr-size-mode]").find((r) => r.value === "lots");
  if (manual && !manual.checked) {
    manual.checked = true;
    $("#jr-lots").readOnly = false;
  }
  const next = Math.max(0, num("jr-lots") + dir * spec.lotStep);
  $("#jr-lots").value = round(next, 2);
  recalc();
}

// The field displays a readable ticker but the contract belongs to the
// canonical reference behind it, which the picker leaves in the dataset.
$("#jr-symbol").addEventListener("change", () => {
  const node = $("#jr-symbol");
  loadSpec((node.dataset.ref || node.value).trim());
});
$("#jr-lots").readOnly = true;
