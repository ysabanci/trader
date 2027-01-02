// The ready-made prop programmes as the administrator tends them: the Sistem
// page's "Prop firma kuralları" line opens this. A firm whose pages no longer
// say what the panel offers stands first, with what changed, and is settled
// here: take the new fee, correct a programme, or say the numbers are right.
// Loaded when it is first opened; the server answers only an administrator.

import { el, refill, api, post, put, del, toast, guard, ask, money, extLink, facts, figures } from "./core.js";
import { aims, costText, MODE_LABEL as MODE } from "./proppick.js";

const ORDER = ["changed", "failing", "due", "unread", "same", "manual"];
const STATE = {
  changed: ["warn", "değişti"], failing: ["fail", "okunamıyor"], due: ["warn", "elle bakılacak"],
  unread: ["unknown", "henüz okunmadı"], same: ["ok", "sayfasıyla aynı"], manual: ["off", "elle izleniyor"],
};

let dlg = null, list = null, head = null, data = null, zones = [];
let editing = "", poll = 0, closed = null;
const open = new Set(); // firms unfolded by hand

const keyOf = (p) => `${p.firm}|${p.program}`;
const sizeName = (balance) => `${balance / 1000}K`;
const fee = (p, v) => `${money(v).replace(/\.00$/, "")} ${{ USD: "$", EUR: "€" }[p.feeCurrency] || p.feeCurrency}`;
const plain = (v) => String(+Number(v).toFixed(4));

// since says how many days ago an instant was, "bugün" under one.
function since(iso) {
  const days = Math.floor((Date.now() - Date.parse(iso)) / 86400e3);
  return days < 1 ? "bugün" : `${days} gün önce`;
}

// openPropRules shows the dialog, unfolded at a firm if one is named; onClose is told
// when it goes, so the page under it can read its line again.
export const openPropRules = guard(async (onClose, firm) => {
  closed = onClose || null;
  if (!dlg) build();
  [data, zones] = await Promise.all([api("/api/admin/prop-rules"), api("/api/prop/zones")]);
  editing = "";
  open.clear();
  if (firm) open.add(firm);
  render();
  dlg.showModal();
  if (firm) list.querySelector(`.rl-firm[data-firm="${CSS.escape(firm)}"]`)?.scrollIntoView({ block: "start" });
});

function build() {
  list = el("div", { class: "rl-list" });
  head = el("div", { class: "panel-head" });
  dlg = el("dialog", { id: "rules-dialog", class: "dlg", "aria-label": "Prop firma kuralları" }, [head,
    el("p", { class: "dlg-note rl-note", text: "Firmaların sayfaları günde bir okunur; bizdeki sayılarla uyuşmayan firma üste çıkar. Düzelttiğin program yeni profil açan herkese hemen öyle gelir, kayıtlı profiller değişmez." }),
    list]);
  dlg.addEventListener("close", () => { clearTimeout(poll); closed?.(); });
  document.body.append(dlg);
}

// settle runs an action that answers with the list as it now is.
const settle = (run, said) => guard(async (ev) => {
  const btn = ev?.currentTarget;
  if (btn) btn.disabled = true;
  try {
    data = await run();
    if (said) toast(said);
  } finally {
    if (btn) btn.disabled = false;
  }
  render();
});

const checkAll = guard(async () => {
  await post("/api/admin/prop-rules/check", {});
  data.running = true;
  render();
});

// follow asks again while the pages are being read.
function follow() {
  clearTimeout(poll);
  if (!data.running || !dlg.open) return;
  poll = setTimeout(guard(async () => {
    data = await api("/api/admin/prop-rules");
    if (!editing) render(); else follow(); // a form being filled is left alone
  }), 2000);
}

function render() {
  const n = (state) => data.firms.filter((f) => f.state === state).length;
  const look = n("changed") + n("failing") + n("due");
  refill(head,
    el("h2", { text: "Prop firma kuralları" }),
    el("span", { class: "muted", id: "rules-summary", text: `${data.firms.length} firma · ${look ? `${look} firmaya bakılacak` : "bakılacak bir şey yok"}` }),
    el("div", { class: "panel-tools" }, [
      el("button", { type: "button", class: "ghost small", id: "rules-check", text: data.running ? "Okunuyor…" : "Hepsini oku", disabled: data.running ? "" : null, onclick: checkAll }),
      el("button", { type: "button", class: "ghost small", id: "rules-close", text: "Kapat", onclick: () => dlg.close() }),
    ]));
  const firms = [...data.firms].sort((a, b) => ORDER.indexOf(a.state) - ORDER.indexOf(b.state));
  refill(list, ...firms.map(firmNode));
  follow();
}

function firmNode(f) {
  const [dot, word] = STATE[f.state] || ["unknown", f.state];
  const wide = f.state === "changed" || open.has(f.firm) || f.programs.some((p) => keyOf(p) === editing);
  const when = f.checked && !f.manual ? `okundu: ${since(f.checked)}` : `bakıldı: ${since(f.confirmed)}`;
  const node = el("details", { class: "rl-firm", "data-firm": f.firm, "data-state": f.state, open: wide ? "" : null }, [
    el("summary", {}, [
      el("span", { class: `sys-dot ${dot}`, "aria-hidden": "true" }),
      el("b", { text: f.firm }),
      el("span", { class: `said ${dot}`, text: f.state === "changed" ? `değişti: ${changes(f)}` : f.state === "failing" ? f.error : word }),
      el("span", { class: "when", text: when }),
    ]),
    el("div", { class: "rl-body" }, [...reportNodes(f), actions(f), programs(f)]),
  ]);
  node.addEventListener("toggle", () => { if (node.open) open.add(f.firm); else open.delete(f.firm); });
  return node;
}

function changes(f) {
  const r = f.report, n = (r.added?.length || 0) + (r.removed?.length || 0);
  return [r.gone && `${r.gone.length} ücret`, r.new && `${r.new.length} yeni fiyat`, n && `${n} kural satırı`, r.costs && "komisyon"].filter(Boolean).join(", ");
}

// reportNodes is what differs, each part only when there is something in it.
function reportNodes(f) {
  const r = f.report, out = [];
  for (const g of r.gone || []) {
    for (const p of f.programs) {
      for (const s of p.sizes) {
        if (s.fee !== g.fee) continue;
        out.push(el("div", { class: "rl-fee" }, [
          el("span", { text: `${p.program} ${sizeName(s.initialBalance)}` }),
          el("s", { text: fee(p, s.fee) }),
          ...(g.near || []).map((v) => el("button", { type: "button", class: "primary small rl-take", title: "Yeni ücreti programa yaz",
            text: `${fee(p, v)} yap`, onclick: settle(() => put("/api/admin/prop-rules/program", { ...p, sizes: p.sizes.map((x) => (x === s ? { ...x, fee: v } : x)) }), "Ücret güncellendi") })),
          g.near ? null : el("span", { class: "muted", text: "sayfada artık yok; aşağıdan düzelt" }),
        ]));
      }
    }
  }
  if (r.new) out.push(el("p", { class: "rl-line", text: `Fiyatların arasında yeni: ${r.new.map((v) => money(v).replace(/\.00$/, "")).join(", ")}. Bir boyutun ücreti değişmiş ya da yeni bir boyut gelmiş olabilir.` }));
  const lines = (label, cls, mark, arr) => (arr?.length ? el("div", { class: "rl-lines" }, [
    el("span", { class: "muted", text: label }),
    el("ul", {}, [...arr.slice(0, 20).map((t) => el("li", { class: cls, text: `${mark} ${t}` })),
      arr.length > 20 ? el("li", { class: "muted", text: `${arr.length - 20} satır daha` }) : null]),
  ]) : null);
  out.push(lines("Sayfada artık yazmıyor", "gone", "−", r.removed), lines("Sayfada yeni yazıyor", "came", "+", r.added),
    lines("Komisyon sayfasında artık yazmıyor", "gone", "−", r.costs));
  if (f.manual) out.push(el("p", { class: "rl-line", text: `Bu firmaya elle bakılıyor: ${f.manual}. Sayfayı aç, aşağıdaki sayılarla karşılaştır.` }));
  else if (r.unread) out.push(el("p", { class: "rl-line", text: `Sayfanın düz halinde görünmeyen ${r.unread.length} ücret var; onlara ayda bir elle bak.` }));
  if (f.error && f.state !== "failing") out.push(el("p", { class: "rl-line", text: `Son okuma olmadı: ${f.error}` }));
  return out.filter(Boolean);
}

function actions(f) {
  return el("div", { class: "rl-act" }, [
    // A new fee to take is the likelier step while there is one.
    el("button", { type: "button", class: "small rl-ok" + ((f.state === "changed" && !f.report.gone) || f.state === "due" ? " primary" : " ghost"), text: "Sayılar doğru",
      title: "Sayfaya baktım; bizdeki sayılar doğru", onclick: settle(() => post("/api/admin/prop-rules/confirm", { firm: f.firm }), `${f.firm} onaylandı`) }),
    f.manual ? null : el("button", { type: "button", class: "ghost small rl-read", text: "Şimdi oku", onclick: settle(() => post("/api/admin/prop-rules/check", { firm: f.firm })) }),
    el("span", { class: "rl-pages" }, [...f.pages, f.costPage].filter(Boolean).map((u) => extLink(u, u.replace(/^https:\/\/(www\.)?/, "").replace(/\/$/, "")))),
  ]);
}

function programs(f) {
  return el("div", { class: "rl-programs" }, f.programs.map((p) => (keyOf(p) === editing ? editor(p) : el("div", { class: "rl-program", "data-program": p.program }, [
    el("div", {}, [
      el("b", { text: p.program }),
      p.edited ? el("span", { class: "rl-edited", text: `düzeltildi ${since(p.read)}` }) : null,
      el("div", { class: "muted facts" }, facts(rulesLine(p))),
      el("div", { class: "muted facts" }, priced(sizesLine(p))),
      p.costs ? el("div", { class: "muted facts" }, figures(`Komisyon: ${costText(p.costs) || "yok"}`)) : null,
    ]),
    el("div", { class: "rl-tools" }, [
      el("button", { type: "button", class: "ghost small", text: "Düzelt", onclick: () => { editing = keyOf(p); open.add(f.firm); render(); list.querySelector(".rl-edit input")?.focus(); } }),
      p.edited ? el("button", { type: "button", class: "linkish", text: "İlk haline dön", onclick: guard(async () => {
        if (!(await ask({ title: "Düzeltme geri alınsın mı?", text: `${p.firm} ${p.program} programın kendi sayılarına döner.`, ok: "Geri al" }))) return;
        await settle(() => del(`/api/admin/prop-rules/program?firm=${encodeURIComponent(p.firm)}&program=${encodeURIComponent(p.program)}`), "İlk haline döndü")();
      }) }) : null,
    ]),
  ]))));
}

// sizesLine is a programme's sizes with their fees, "?" for one the firm keeps to its
// checkout.
export const sizesLine = (p) => p.sizes.map((s) => `${sizeName(s.initialBalance)} ${s.fee ? fee(p, s.fee) : "?"}`).join(" · ");

// priced takes that line apart like facts, with the price alone in ink.
export const priced = (line) => line.split(" · ").flatMap((x, i) => {
  const at = x.indexOf("K ") + 2;
  return [i ? el("i", { text: " · " }) : null, el("span", {}, at > 1 ? [x.slice(0, at), el("b", { text: x.slice(at) })] : [x])];
}).filter(Boolean);

// rulesLine is a programme's rules in a line; limits that change with the size say
// both ends.
export function rulesLine(p) {
  const span = (k) => { const v = [...new Set(p.sizes.map((s) => s[k]))]; return v.length > 1 ? `${plain(Math.min(...v))}–${plain(Math.max(...v))}%` : v[0] ? `${plain(v[0])}%` : "yok"; };
  return [aims(p), `günlük ${span("dailyLossPct")}`, `toplam ${span("maxLossPct")} ${MODE[p.rules.maxLossMode] || ""}`].join(" · ");
}

/* ── correcting a programme ─────────────────────────────────────────── */

const num = (value, label, extra = {}) => el("input", { type: "number", min: "0", step: "any", inputmode: "decimal", value: value ? plain(value) : value === 0 ? "0" : "", "aria-label": label, ...extra });

// table is a set of rows of four fields that can grow and shrink. read gives
// them back.
function table(cls, columns, rows, fresh, addText) {
  const body = el("div", { class: "rl-rows" });
  const add = (row) => {
    const inputs = columns.map(([key, label, text]) => (text ? el("input", { type: "text", maxlength: "30", value: row[key] || "", "aria-label": label }) : num(row[key], label)));
    const line = el("div", { class: "rl-row" }, [...inputs, el("button", { type: "button", class: "ghost small", text: "✕", title: "Satırı çıkar", "aria-label": "Satırı çıkar", onclick: () => line.remove() })]);
    // What the row holds beside its columns (a phase's own limits) stays.
    line.read = () => ({ ...row, ...Object.fromEntries(columns.map(([key, , text], i) => [key, text ? inputs[i].value.trim() : Number(inputs[i].value) || 0])) });
    body.append(line);
  };
  rows.forEach(add);
  const read = () => [...body.children].map((line) => line.read());
  return { read, node: el("div", { class: `rl-table ${cls}` }, [
    el("div", { class: "rl-row rl-cols" }, columns.map(([, label]) => el("span", { text: label }))),
    body,
    el("button", { type: "button", class: "linkish", text: addText, onclick: () => { add(fresh(read())); body.lastElementChild.querySelector("input").focus(); } }),
  ]) };
}

function editor(p) {
  const r = p.rules;
  const sizes = table("rl-sizes", [["k", "Boyut (K)"], ["fee", "Ücret"], ["dailyLossPct", "Günlük %"], ["maxLossPct", "Toplam %"]],
    p.sizes.map((s) => ({ ...s, k: s.initialBalance / 1000 })), (all) => ({ ...(all.at(-1) || {}), k: "", fee: "" }), "+ Boyut");
  const phases = table("rl-phases", [["phase", "Aşama", true], ["profitTargetPct", "Hedef %"], ["minTradingDays", "Asgari gün"], ["minProfitableDays", "Kârlı gün"]],
    p.phases, () => ({ phase: "" }), "+ Aşama");
  const mode = el("select", {}, Object.entries(MODE).map(([v, text]) => el("option", { value: v, text, selected: v === (r.maxLossMode || "static") ? "" : null })));
  const zone = el("select", {}, zones.map((z) => el("option", { value: z.id, text: z.label, selected: z.id === r.resetZone ? "" : null })));
  const two = (v) => String(v || 0).padStart(2, "0");
  const time = el("input", { type: "time", required: "", value: `${two(r.resetHour)}:${two(r.resetMinute)}` });
  const box = (on) => el("input", { type: "checkbox", checked: on ? "" : null });
  const stops = box(r.trailStopsAtInitial), ofDay = box(r.dailyOfDayStart), pauses = box(r.dailyPauses);
  const best = num(r.bestDaySharePct, "En iyi gün payı"), min = num(r.profitableDayPct, "Kârlı gün eşiği");
  const note = el("textarea", { rows: "2", maxlength: "500" });
  note.value = r.note || "";
  const error = el("p", { class: "dlg-error", hidden: "" });
  const save = guard(async () => {
    const [resetHour, resetMinute] = time.value.split(":").map(Number);
    const list = sizes.read().map(({ k, ...s }) => ({ ...s, initialBalance: k * 1000 }));
    const body = { firm: p.firm, program: p.program, phases: phases.read(), sizes: list, rules: { ...r,
      dailyLossPct: list[0]?.dailyLossPct || 0, maxLossPct: list[0]?.maxLossPct || 0,
      maxLossMode: mode.value, trailStopsAtInitial: stops.checked, dailyOfDayStart: ofDay.checked, dailyPauses: pauses.checked,
      resetHour: resetHour || 0, resetMinute: resetMinute || 0, resetZone: zone.value,
      bestDaySharePct: Number(best.value) || 0, profitableDayPct: Number(min.value) || 0, note: note.value.trim() } };
    try {
      data = await put("/api/admin/prop-rules/program", body);
    } catch (err) { // what was typed stays, to be corrected
      error.textContent = err.message;
      error.hidden = false;
      return;
    }
    editing = "";
    toast(`${p.firm} ${p.program} güncellendi`);
    render();
  });
  const check = (input, text) => el("label", { class: "check-line" }, [input, text]);
  return el("div", { class: "rl-edit", "data-program": p.program }, [
    el("b", { text: `${p.firm} ${p.program}` }),
    sizes.node, phases.node,
    el("div", { class: "rl-rules" }, [
      el("label", {}, ["Toplam limitin türü", mode]), el("label", {}, ["Gün ne zaman dönüyor", el("span", { class: "rl-time" }, [time, zone])]),
      el("label", {}, ["En iyi gün payı % (0: kural yok)", best]), el("label", {}, ["Kârlı gün eşiği %", min]),
      check(stops, "Takip başlangıç bakiyesinde dursun"), check(ofDay, "Günlük limit o günün açılış bakiyesinden"), check(pauses, "Günlük limit yalnız günü durdurur"),
      el("label", { class: "wide" }, ["Not (formda görünür)", note]),
    ]),
    error,
    el("div", { class: "dlg-actions" }, [
      el("button", { type: "button", class: "ghost small", text: "Vazgeç", onclick: () => { editing = ""; render(); } }),
      el("button", { type: "button", class: "primary small rl-save", text: "Kaydet", onclick: save }),
    ]),
  ]);
}
