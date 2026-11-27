// Prop firm profiles: the rule sets an account is judged against, and the
// verdict a simulation gets when one is selected.

import { $, el, api, post, del, toast, guard, money, num0, ok } from "./core.js";

const MODE_LABEL = {
  static: "statik",
  trailing_eod: "gün sonu takipli",
  trailing_live: "anlık takipli",
};

let profiles = [];
let presets = [];
let editingID = 0;

const F = {
  name: "prop-name", firm: "prop-firm", balance: "prop-balance", currency: "prop-currency",
  target: "prop-target", daily: "prop-daily", hour: "prop-hour", zone: "prop-zone",
  max: "prop-max", mode: "prop-mode", trail: "prop-trail",
  mindays: "prop-mindays", minprofit: "prop-minprofit", profitpct: "prop-profitpct",
  bestday: "prop-bestday", note: "prop-note",
};

const val = (k) => $(`#${F[k]}`).value;
const setVal = (k, v) => { $(`#${F[k]}`).value = v ?? ""; };

/* ── loading ────────────────────────────────────────────────────────── */

export const loadProfiles = guard(async () => {
  profiles = await api("/api/prop/profiles");
  renderList();
  renderSelect();
  onProfiles(profiles);
});

// The journal page keeps its own profile picker; it is fed from here so the two
// lists cannot fall out of step after a profile is added or deleted.
let onProfiles = () => {};

export function subscribeProfiles(fn) {
  onProfiles = fn;
  if (profiles.length) fn(profiles);
}

export const initProp = guard(async () => {
  const [zones, preset] = await Promise.all([
    api("/api/prop/zones"),
    api("/api/prop/presets"),
  ]);
  presets = preset;
  $("#prop-zone").replaceChildren(...zones.map((z) =>
    el("option", { value: z.id, text: z.label })));
  $("#prop-preset").replaceChildren(
    el("option", { value: "", text: "— boş profil —" }),
    ...presets.map((p, i) => el("option", { value: String(i), text: `${p.firm} · ${p.name}` })),
  );
  await loadProfiles();
});

/* ── list ───────────────────────────────────────────────────────────── */

function renderList() {
  const host = $("#prop-list");
  if (!profiles.length) {
    host.replaceChildren(el("p", { class: "empty", text: "Henüz profil yok. Hazır bir firmadan başlayabilirsin." }));
    return;
  }
  host.replaceChildren(...profiles.map((p) =>
    el("article", { class: "prop-card" }, [
      el("div", { class: "pc-head" }, [
        el("span", { class: "pc-name", text: p.name }),
        el("span", { class: "pc-firm", text: p.firm || "—" }),
      ]),
      el("div", { class: "pc-rules" }, [
        rule("Bakiye", `${money(p.initialBalance)} ${p.currency}`),
        p.profitTargetPct > 0 ? rule("Hedef", `${p.profitTargetPct}%`) : null,
        p.dailyLossPct > 0
          ? rule("Günlük", `${p.dailyLossPct}% · ${String(p.resetHour).padStart(2, "0")}:00 ${p.resetZone}`)
          : null,
        p.maxLossPct > 0
          ? rule("Toplam", `${p.maxLossPct}% · ${MODE_LABEL[p.maxLossMode] || p.maxLossMode}`)
          : null,
        p.minTradingDays > 0 ? rule("Asgari gün", num0(p.minTradingDays)) : null,
        p.minProfitableDays > 0 ? rule("Kârlı gün", `${num0(p.minProfitableDays)} × ${p.profitableDayPct}%`) : null,
        p.bestDaySharePct > 0 ? rule("Tutarlılık", `en iyi gün ≤ ${p.bestDaySharePct}%`) : null,
      ]),
      p.note ? el("p", { class: "pc-note", text: p.note }) : null,
      el("div", { class: "pc-actions" }, [
        el("button", { class: "ghost small", type: "button", text: "Düzenle", onclick: () => openDialog(p) }),
        el("button", {
          class: "ghost small danger", type: "button", text: "Sil",
          onclick: guard(async () => {
            if (!confirm(`"${p.name}" profili silinsin mi?`)) return;
            await del(`/api/prop/profiles/${p.id}`);
            toast("Profil silindi");
            await loadProfiles();
          }),
        }),
      ]),
    ])));
}

const rule = (k, v) => el("div", { class: "pc-rule" }, [
  el("span", { class: "k", text: k }),
  el("span", { class: "v", text: v }),
]);

function renderSelect() {
  const sel = $("#bt-prop");
  const keep = sel.value;
  sel.replaceChildren(
    el("option", { value: "", text: "değerlendirme yok" }),
    ...profiles.map((p) => el("option", { value: String(p.id), text: `${p.firm ? p.firm + " · " : ""}${p.name}` })),
  );
  // A profile that survived the reload keeps the selection; one that was deleted
  // falls back to "no evaluation" rather than silently pointing at nothing.
  sel.value = profiles.some((p) => String(p.id) === keep) ? keep : "";
}

/* ── dialog ─────────────────────────────────────────────────────────── */

function openDialog(profile) {
  editingID = profile?.id || 0;
  $("#prop-dlg-title").textContent = editingID ? "Profili düzenle" : "Yeni prop firma profili";
  $("#prop-preset").value = "";
  $("#prop-preset").parentElement.hidden = !!editingID;
  $("#prop-error").hidden = true;
  fill(profile || blank());
  $("#prop-dialog").showModal();
}

const blank = () => ({
  name: "", firm: "", initialBalance: 100000, currency: "USD",
  profitTargetPct: 10, dailyLossPct: 5, resetHour: 0, resetZone: "Europe/Prague",
  maxLossPct: 10, maxLossMode: "static", trailStopsAtInitial: false,
  minTradingDays: 0, minProfitableDays: 0, profitableDayPct: 0,
  bestDaySharePct: 0, note: "",
});

function fill(p) {
  setVal("name", p.name);
  setVal("firm", p.firm);
  setVal("balance", p.initialBalance);
  setVal("currency", p.currency || "USD");
  setVal("target", p.profitTargetPct);
  setVal("daily", p.dailyLossPct);
  setVal("hour", p.resetHour);
  setVal("max", p.maxLossPct);
  setVal("mindays", p.minTradingDays);
  setVal("minprofit", p.minProfitableDays);
  setVal("profitpct", p.profitableDayPct);
  setVal("bestday", p.bestDaySharePct);
  setVal("note", p.note || "");
  $("#prop-mode").value = p.maxLossMode || "static";
  $("#prop-trail").checked = !!p.trailStopsAtInitial;
  const zone = $("#prop-zone");
  // An unknown zone would leave the select on its first entry and silently
  // change the profile's reset, so it is added rather than dropped.
  if (p.resetZone && ![...zone.options].some((o) => o.value === p.resetZone)) {
    zone.append(el("option", { value: p.resetZone, text: p.resetZone }));
  }
  zone.value = p.resetZone || "UTC";
  syncTrailRow();
}

// syncTrailRow hides the trail cap for a static profile, where it means nothing.
function syncTrailRow() {
  $("#prop-trail-row").hidden = $("#prop-mode").value === "static";
}

function collect() {
  return {
    id: editingID,
    name: val("name").trim(),
    firm: val("firm").trim(),
    note: val("note").trim(),
    initialBalance: Number(val("balance")),
    currency: val("currency").trim() || "USD",
    profitTargetPct: Number(val("target")) || 0,
    dailyLossPct: Number(val("daily")) || 0,
    resetHour: Number(val("hour")) || 0,
    resetZone: val("zone"),
    maxLossPct: Number(val("max")) || 0,
    maxLossMode: $("#prop-mode").value,
    trailStopsAtInitial: $("#prop-trail").checked,
    minTradingDays: Number(val("mindays")) || 0,
    minProfitableDays: Number(val("minprofit")) || 0,
    profitableDayPct: Number(val("profitpct")) || 0,
    bestDaySharePct: Number(val("bestday")) || 0,
  };
}

/* ── report ─────────────────────────────────────────────────────────── */

// host lets the journal page reuse this renderer, so the two places that judge
// an account against a firm's rules cannot describe them differently.
export function renderPropReport(rep, host = $("#prop-report")) {
  if (!rep) {
    host.hidden = true;
    host.replaceChildren();
    return;
  }
  host.hidden = false;

  const verdict = el("div", { class: `prop-verdict ${rep.passed ? "pass" : "fail"}` }, [
    el("span", { class: "pv-mark", text: rep.passed ? "✓" : "✕" }),
    el("div", {}, [
      el("div", { class: "pv-title", text: rep.passed ? "Kurallar sağlandı" : "Hesap kuralları ihlal etti" }),
      el("div", { class: "pv-sub", text: rep.profile.name }),
    ]),
  ]);

  const parts = [
    el("div", { class: "panel-head" }, [
      el("h2", { text: "Prop firma değerlendirmesi" }),
      el("span", { class: "muted", text: `${num0(rep.days?.length || 0)} işlem günü` }),
    ]),
    verdict,
  ];

  if (rep.breach) {
    parts.push(el("div", { class: "prop-breach" }, [
      el("div", { class: "pb-rule", text: rep.breach.label }),
      el("div", { class: "pb-detail", text: rep.breach.detail }),
      el("div", { class: "pb-when", text: new Date(rep.breach.time).toLocaleString("tr-TR") }),
    ]));
  }

  parts.push(el("div", { class: "prop-objectives" },
    (rep.objectives || []).map((o) => el("div", { class: `po ${o.ok ? "ok" : (o.hard ? "bad" : "warn")}` }, [
      el("div", { class: "po-head" }, [
        el("span", { class: "po-label", text: o.label }),
        el("span", { class: "po-mark", text: o.ok ? "✓" : (o.hard ? "✕" : "!") }),
      ]),
      el("div", { class: "po-val", text: objectiveValue(o) }),
      el("div", { class: "po-detail", text: o.detail }),
    ]))));

  parts.push(el("div", { class: "prop-summary" }, [
    rule("Son bakiye", money(rep.finalBalance)),
    rule("Zirve özsermaye", money(rep.peakEquity)),
    rule("İşlem günü", num0(rep.tradingDays)),
    rule("Kârlı gün", num0(rep.profitableDays)),
  ]));

  host.replaceChildren(...parts);
}

// objectiveValue reads a count as a count and everything else as money or a
// percentage, because "4 / 4 gün" and "%9.83 / %10" are both objectives.
function objectiveValue(o) {
  if (o.key === "min_trading_days" || o.key === "min_profitable_days") {
    return `${num0(o.value)} / ${num0(o.limit)} gün`;
  }
  if (o.key === "profit_target" || o.key === "consistency") {
    return `${fmt(o.value)}% / ${fmt(o.limit)}%`;
  }
  return `${money(o.value)} / ${money(o.limit)}`;
}

const fmt = (v) => (ok(v) ? v.toFixed(2) : "—");

/* ── wiring ─────────────────────────────────────────────────────────── */

$("#prop-new").addEventListener("click", () => openDialog(null));
$("#prop-mode").addEventListener("change", syncTrailRow);

$("#prop-preset").addEventListener("change", (ev) => {
  const i = ev.target.value;
  if (i === "") return;
  const p = presets[Number(i)];
  if (p) fill({ ...p, id: 0 });
});

$("#prop-form").addEventListener("submit", async (ev) => {
  const action = ev.submitter?.value;
  if (action !== "save") return; // cancel closes without touching anything
  const body = collect();
  if (!body.name) {
    ev.preventDefault();
    showError("Profil adı boş olamaz");
    return;
  }
  // The dialog is kept open until the server accepts it, so a rejected rule set
  // is corrected in place instead of being lost.
  ev.preventDefault();
  try {
    await post("/api/prop/profiles", body);
    $("#prop-dialog").close();
    toast(editingID ? "Profil güncellendi" : "Profil kaydedildi");
    await loadProfiles();
  } catch (err) {
    showError(err.message);
  }
});

function showError(msg) {
  const box = $("#prop-error");
  box.textContent = msg;
  box.hidden = false;
}
