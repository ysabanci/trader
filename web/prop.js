// Prop firm profiles: the rule sets an account is judged against, and the
// verdict a simulation gets when one is selected.

import { $, el, api, post, del, toast, guard, money, num0, ok, ask, extLink, refill } from "./core.js";

const MODE_LABEL = {
  static: "statik",
  trailing_eod: "gün sonu takipli",
  trailing_balance: "bakiye takipli",
  trailing_live: "anlık takipli",
};

let profiles = [];
let presets = [];
// pick is the programme the form was filled from: its place in presets, its
// phase and its size.
let pick = null;
let editingID = 0;
// zoneNames gives a reset zone its short name ("Prag" for Europe/Prague),
// from the labels the server sends ("Prag (CE(S)T) — FTMO").
let zoneNames = {};

const F = {
  name: "prop-name", firm: "prop-firm", balance: "prop-balance", currency: "prop-currency",
  target: "prop-target", daily: "prop-daily", reset: "prop-reset", zone: "prop-zone",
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

// Other pickers (the prop panel's, the trade ticket's) are fed from here, so
// no list falls out of step after a profile is added, changed or deleted.
const listeners = [];
const onProfiles = (list) => listeners.forEach((fn) => fn(list));

export function subscribeProfiles(fn) {
  listeners.push(fn);
  if (profiles.length) fn(profiles);
}

// openProfile opens the profile dialog: a new profile, or the one given.
export function openProfile(profile) {
  openDialog(profile || null);
}

// The firms' ready-made rules are only for the profile form: they load the
// first time it opens, not with every start.
let presetsReady = null;
function ensurePresets() {
  presetsReady ??= api("/api/prop/presets").then((list) => {
    presets = list;
    $("#prop-preset").replaceChildren(
      el("option", { value: "", text: "Kendi kurallarım" }),
      // A firm's programmes stand together under its name.
      ...[...new Set(presets.map((p) => p.firm))].map((firm) => el("optgroup", { label: firm },
        presets.map((p, i) => (p.firm === firm ? el("option", { value: String(i), text: `${firm} ${p.program}` }) : null)))),
    );
  }).catch((err) => { presetsReady = null; throw err; });
  return presetsReady;
}

export const initProp = guard(async () => {
  const zones = await api("/api/prop/zones");
  zoneNames = Object.fromEntries(zones.map((z) => [z.id, z.label.split(" (")[0].split(" — ")[0].trim()]));
  $("#prop-zone").replaceChildren(...zones.map((z) =>
    el("option", { value: z.id, text: z.label })));
  $("#prop-preset").replaceChildren(el("option", { value: "", text: "Kendi kurallarım" }));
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
        ...rulesOf(p).map(([k, v]) => rule(k, v)),
      ]),
      p.note ? el("p", { class: "pc-note", text: p.note }) : null,
      el("div", { class: "pc-actions" }, [
        el("button", { class: "ghost small", type: "button", text: "Düzenle", onclick: () => openDialog(p) }),
        el("button", {
          class: "ghost small danger", type: "button", text: "Sil",
          onclick: guard(async () => {
            if (!(await ask({ title: "Profil silinsin mi?", text: p.name, ok: "Sil", danger: true }))) return;
            await del(`/api/prop/profiles/${p.id}`);
            toast("Profil silindi");
            await loadProfiles();
          }),
        }),
      ]),
    ])));
}

// rulesOf says a profile's rules the way the card and the dialog's summary
// both show them: only the ones that are set.
function rulesOf(p) {
  const out = [];
  if (p.profitTargetPct > 0) out.push(["Hedef", `${p.profitTargetPct}%`]);
  if (p.dailyLossPct > 0) out.push(["Günlük", `${p.dailyLossPct}%${p.dailyPauses ? " (günü durdurur)" : ""} · ${resetTime(p)} ${zoneNames[p.resetZone] || p.resetZone}`]);
  if (p.maxLossPct > 0) out.push(["Toplam", `${p.maxLossPct}% · ${MODE_LABEL[p.maxLossMode] || p.maxLossMode}`]);
  if (p.minTradingDays > 0) out.push(["Asgari gün", num0(p.minTradingDays)]);
  if (p.minProfitableDays > 0) out.push(["Kârlı gün", `${num0(p.minProfitableDays)} × ${p.profitableDayPct}%`]);
  if (p.bestDaySharePct > 0) out.push(["Tutarlılık", `en iyi gün ≤ ${p.bestDaySharePct}%`]);
  return out;
}

const two = (v) => String(v || 0).padStart(2, "0");
const resetTime = (p) => `${two(p.resetHour)}:${two(p.resetMinute)}`;

const rule = (k, v) => el("div", { class: "pc-rule" }, [
  el("span", { class: "k", text: k }),
  el("span", { class: "v", text: v, "data-money": /bakiye|net değer/i.test(k) ? "" : null }),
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
  if (!profile) ensurePresets().catch(() => {}); // a new profile offers them
  editingID = profile?.id || 0;
  $("#prop-dlg-title").textContent = editingID ? "Profili düzenle" : "Yeni prop firma profili";
  $("#prop-preset").value = "";
  $("#prop-preset").parentElement.hidden = !!editingID;
  pick = null;
  paintPick();
  $("#prop-error").hidden = true;
  $("#prop-delete").hidden = !editingID;
  fill(profile || blank());
  // Own rules and an edit are about the rules, so they open on them; a firm
  // picked from the list closes them again (the summary says what it set).
  $("#prop-more").open = true;
  syncNote();
  $("#prop-dialog").showModal();
}

// syncNote shows the note when there is one, and the link that adds it when not.
function syncNote() {
  const note = !!val("note");
  $("#prop-note-row").hidden = !note;
  $("#prop-note-add").hidden = note;
}

// syncSummary writes the rules the fields now hold as one line.
function syncSummary() {
  const rs = rulesOf(collect());
  $("#prop-sum").replaceChildren(...(rs.length
    ? rs.map(([k, v]) => rule(k, v))
    : [el("span", { class: "muted", text: "Kural yok: hedef ve limitler 0." })]));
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
  setVal("reset", resetTime(p));
  setVal("max", p.maxLossPct);
  setVal("mindays", p.minTradingDays);
  setVal("minprofit", p.minProfitableDays);
  setVal("profitpct", p.profitableDayPct);
  setVal("bestday", p.bestDaySharePct);
  setVal("note", p.note || "");
  $("#prop-mode").value = p.maxLossMode || "static";
  $("#prop-trail").checked = !!p.trailStopsAtInitial;
  $("#prop-ofday").checked = !!p.dailyOfDayStart;
  $("#prop-pauses").checked = !!p.dailyPauses;
  const zone = $("#prop-zone");
  // An unknown zone would leave the select on its first entry and silently
  // change the profile's reset, so it is added rather than dropped.
  if (p.resetZone && ![...zone.options].some((o) => o.value === p.resetZone)) {
    zone.append(el("option", { value: p.resetZone, text: p.resetZone }));
  }
  zone.value = p.resetZone || "UTC";
  syncTrailRow();
  syncSummary();
}

// syncTrailRow hides the trail cap for a static profile, where it means nothing.
function syncTrailRow() {
  $("#prop-trail-row").hidden = $("#prop-mode").value === "static";
}

function collect() {
  const [hour, minute] = val("reset").split(":").map(Number);
  return {
    id: editingID,
    name: val("name").trim(),
    firm: val("firm").trim(),
    note: val("note").trim(),
    initialBalance: Number(val("balance")),
    currency: val("currency").trim() || "USD",
    profitTargetPct: Number(val("target")) || 0,
    dailyLossPct: Number(val("daily")) || 0,
    dailyOfDayStart: $("#prop-ofday").checked,
    dailyPauses: $("#prop-pauses").checked,
    resetHour: hour || 0,
    resetMinute: minute || 0,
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
    rule("Zirve net değer", money(rep.peakEquity)),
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
  const p = i === "" ? null : presets[Number(i)];
  // Opens on 100K, the size most programmes are known by, or the largest.
  const at = p ? p.sizes.findIndex((s) => s.initialBalance === 100000) : 0;
  pick = p ? { i: Number(i), phase: 0, size: at < 0 ? p.sizes.length - 1 : at } : null;
  $("#prop-more").open = !p;
  if (p) fillPick(); else paintPick();
});

// fillPick puts the picked programme's phase and size in the form: its rules,
// the profile's name, and the rules' fields folded away behind the summary.
// The server lays them over one another the same way (prop.Preset.At).
function fillPick() {
  const p = presets[pick.i], phase = p.phases[pick.phase], size = p.sizes[pick.size];
  fill({ ...p.rules, ...phase, ...size, id: 0,
    name: `${p.firm} ${p.program} ${sizeName(size)}${p.phases.length > 1 ? ` · ${phase.phase}` : ""}` });
  syncNote();
  paintPick();
}

const sizeName = (s) => `${s.initialBalance / 1000}K`;
const dayText = (iso) => new Date(iso).toLocaleDateString("tr-TR", { day: "numeric", month: "long", year: "numeric" });
const feeText = (p, fee) => `${money(fee).replace(/\.00$/, "")} ${{ USD: "$", EUR: "€" }[p.feeCurrency] || p.feeCurrency}`;

function paintPick() {
  const box = $("#prop-pick"), note = $("#prop-preset-note"), p = pick ? presets[pick.i] : null;
  box.hidden = note.hidden = !p;
  if (!p) return;
  const row = (label, key, list, text) => (list.length < 2 ? null : el("div", { class: "prop-pick-row" }, [
    el("span", { text: label }),
    el("div", { class: "tf-chips", role: "group", "aria-label": label }, list.map((x, i) => el("button", {
      type: "button", class: "tf-chip" + (pick[key] === i ? " on" : ""), "aria-pressed": String(pick[key] === i),
      onclick: () => { pick[key] = i; fillPick(); $(`#prop-pick [aria-label="${label}"]`)?.children[i]?.focus(); },
    }, text(x)))),
  ]));
  refill(box,
    row("Aşama", "phase", p.phases, (x) => x.phase),
    row("Boyut", "size", p.sizes, (x) => [el("b", { text: sizeName(x) }), x.fee ? el("small", { text: feeText(p, x.fee) }) : null]));
  const fee = p.sizes[pick.size].fee;
  refill(note,
    fee ? `Liste ücreti ${feeText(p, fee)}${p.monthly ? ", her ay" : ", tek sefer"}; indirimler hariç. ` : "Ücretini yalnız ödeme sayfasında gösteriyor. ",
    `Kurallar ${dayText(p.read)}'da okundu${p.checked ? `, ${dayText(p.checked)}'da hâlâ aynıydı` : ""}: `, extLink(p.source, new URL(p.source).hostname.replace(/^www\./, "")), ". ",
    p.changed ? el("b", { class: "warn", text: "Firma sayfasını o günden sonra değiştirdi, bu sayılar eskimiş olabilir. " }) : null,
    p.assumedReset ? "Sıfırlama saatini yazmıyor; sunucunun gece yarısı varsayıldı, panelinden kontrol et. " : null,
    p.copied ? "Bu site otomatik okumaya kapalı, sayılar arama motorundaki kopyasından; satın almadan önce karşılaştır. " : null,
    "Geçerli olan her zaman firmanın kendi panelidir.");
}
$("#prop-form").addEventListener("input", (ev) => {
  if (ev.target.id !== "prop-preset" && ev.target.id !== "prop-note") syncSummary();
});
$("#prop-delete").addEventListener("click", guard(async () => {
  const name = val("name") || "Bu profil";
  if (!editingID || !(await ask({ title: "Profil silinsin mi?", text: name, ok: "Sil", danger: true }))) return;
  await del(`/api/prop/profiles/${editingID}`);
  $("#prop-dialog").close();
  toast("Profil silindi");
  await loadProfiles();
}));
$("#prop-note-add").addEventListener("click", () => {
  $("#prop-note-add").hidden = true;
  $("#prop-note-row").hidden = false;
  $("#prop-note").focus();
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
