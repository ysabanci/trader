// ChartGo: the live chart, pointed at the detector's drawing space.
//
// There is no second chart engine here on purpose. ChartGo has to behave
// exactly like the live chart — same timeframes, same drawing tools, same
// indicators, same replay — and the only way to guarantee that is for it to be
// the live chart. A parallel implementation would have started drifting from
// the first change made to either one.
//
// What differs is which drawings are loaded, and this strip: the reading the
// server found, and the button that writes it — and, drawn over the chart
// while ChartGo is open, the ICT reading (ict.js).

import { $, el, api, post, toast, guard, ticker } from "./core.js";
import { chartState, setChartSpace } from "./chart.js";
import { setICTActive } from "./ict.js";

export const GO_SPACE = "go";

let levels = [];

/* ── entering and leaving ───────────────────────────────────────────── */

// enterChartGo swaps the chart over to the detector's drawings and shows the
// strip. Nothing about the chart itself changes.
export const enterChartGo = guard(async () => {
  $("#go-bar").hidden = false;
  setICTActive(true);
  await setChartSpace(GO_SPACE);
  await refreshLevels();
});

// leaveChartGo puts the chart back on the drawings made by hand.
export const leaveChartGo = guard(async () => {
  $("#go-bar").hidden = true;
  setICTActive(false);
  await setChartSpace("");
});

/* ── the reading ────────────────────────────────────────────────────── */

const refreshLevels = guard(async () => {
  const symbol = chartState().symbol;
  const host = $("#go-levels");
  if (!symbol) {
    levels = [];
    host.replaceChildren();
    $("#go-note").textContent = "Önce bir sembol aç.";
    return;
  }
  $("#go-note").textContent = "";
  const res = await api(`/api/chartgo/levels?symbol=${encodeURIComponent(symbol)}`);
  levels = res.levels || [];
  render();
});

// The strip lists what was found as compact chips. The chart already draws the
// levels; this says how many there are and which have gone, which is the part
// you cannot count at a glance.
function render() {
  const host = $("#go-levels");
  if (!levels.length) {
    host.replaceChildren(el("span", { class: "muted", text: "seviye bulunamadı" }));
    return;
  }
  host.replaceChildren(...levels.map((l) => el("span", {
    class: "go-chip" + (l.swept ? " taken" : ""),
    title: l.swept
      ? `${l.label} · süpürüldü ${stamp(l.swept)}`
      : `${l.label} · ${stamp(l.from)}'den beri duruyor`,
  }, [
    el("b", { text: l.label }),
    el("span", { text: fmt(l.price) }),
  ])));
}

const fmt = (v) => (typeof v === "number" ? v.toLocaleString("tr-TR", { maximumFractionDigits: 6 }) : "—");
const stamp = (iso) => (iso ? String(iso).slice(0, 16).replace("T", " ") : "");

/* ── rebuilding ─────────────────────────────────────────────────────── */

// Writing happens on a button rather than on opening the tab: looking at a
// chart should not change what is stored.
$("#go-rebuild").addEventListener("click", guard(async () => {
  const symbol = chartState().symbol;
  if (!symbol) return;
  const btn = $("#go-rebuild");
  btn.disabled = true;
  const was = btn.textContent;
  btn.textContent = "Oluşturuluyor…";
  try {
    const res = await post("/api/chartgo/build", { symbol });
    toast(`${ticker(symbol)}: ${res.written} seviye yazıldı`);
    await chartState().layer.load();
    await refreshLevels();
  } finally {
    btn.disabled = false;
    btn.textContent = was;
  }
}));

// The strip follows the chart: changing symbol while in ChartGo re-reads rather
// than leaving the previous instrument's levels listed under the new one.
document.addEventListener("chart-symbol", () => {
  if (!$("#go-bar").hidden) refreshLevels();
});
