// What is known of each prop firm and what is not, for the administrator: a line to a
// firm, by name, with a mark for every kind of thing that is looked for on its pages. A
// firm unfolds into what was found and where, and each of them can be held to its page by
// hand: it is right, or a note says what is. Loaded when it is first opened from the
// account menu; the server (prop/facts.go) weighs the marks and answers only an
// administrator.

import { el, refill, api, post, del, guard, extLink, facts } from "./core.js";
import { CALLED, MODE_LABEL, costList, marketList, resetText, swapText } from "./proppick.js";
import { payText, payTerms } from "./payout.js";
import { openPropRules, priced, rulesLine, sizesLine } from "./proprules.js";

/* ── what a programme says of each kind, all that a mark is made on ──── */

const row = (...parts) => parts.filter(Boolean).join(" · ");
const inK = (balance) => `${balance / 1000}K`;

// alike puts together those that say the same: what they say, a line each, and their
// names where the others say otherwise. Those with nothing to say are left out.
export function alike(list, say, name = (p) => p.program) {
  const by = new Map();
  for (const x of list) {
    const lines = say(x).filter(Boolean), key = JSON.stringify(lines);
    if (!by.has(key)) by.set(key, { lines, names: [] });
    by.get(key).names.push(name(x));
  }
  return [...by.values()].filter((x) => x.lines.length).map((x) => ({ ...x, names: by.size > 1 ? x.names : [] }));
}

// rulesSaid is a programme's rules: its targets and limits, the sizes that have limits of
// their own, what else holds, and what a phase is asked for that the others are not.
export function rulesSaid(p) {
  const r = p.rules, named = (x) => row(`${x.names.join(", ")}: ${x.lines[0]}`, ...x.lines.slice(1));
  const limits = (x) => [x.dailyLossPct ? `günlük ${x.dailyLossPct}%` : "",
    x.maxLossPct ? `toplam ${x.maxLossPct}% ${MODE_LABEL[x.maxLossMode] || ""}`.trim() : x.maxLossMode ? `toplam ${MODE_LABEL[x.maxLossMode]}` : ""];
  const asked = (x) => [
    x.minTradingDays ? `en az ${x.minTradingDays} işlem günü` : "",
    x.minProfitableDays ? `en az ${x.minProfitableDays} kârlı gün (${r.profitableDayPct}%)` : "",
    x.bestDaySharePct ? `en iyi gün ≤ ${x.bestDaySharePct}%` : x.bestDaySharePct === 0 && r.bestDaySharePct ? "en iyi gün sınırı yok" : "",
    x.dailyPauses ? "günlük limit yalnız günü durdurur" : "",
  ];
  const sizes = alike(p.sizes, limits, (s) => inK(s.initialBalance)), phases = alike(p.phases, (x) => [...asked(x), ...limits(x)], (x) => x.phase);
  return [
    rulesLine(p),
    ...(sizes.length > 1 ? sizes.map(named) : []),
    row(...asked(r), r.dailyOfDayStart ? "günlük limit o günün açılış bakiyesinden" : "", r.trailStopsAtInitial ? "takip başlangıç bakiyesinde durur" : ""),
    ...phases.map((x) => (x.names.length ? named(x) : row(...x.lines))),
  ].filter(Boolean);
}

// leverSaid puts what shares a leverage together, an instrument by its own name.
export function leverSaid(of) {
  const by = new Map();
  for (const k of [...Object.keys(CALLED).filter((k) => k in of), ...Object.keys(of).filter((k) => !(k in CALLED))]) by.set(of[k], [...(by.get(of[k]) || []), CALLED[k] || k]);
  return row(...[...by].map(([v, names]) => `${names.join(", ")} 1:${v}`));
}
const where = (w) => [w.funded ? "fonlanınca" : "", w.from ? `${inK(w.from)} ve üstü` : ""].filter(Boolean).join(", ");

function paySaid(p) {
  const lines = [row(...payText(p.payout)), ...payTerms(p.payout)];
  return lines.some((x) => x.includes("$")) ? [...lines, `tutarlar ${inK(p.sizes[0].initialBalance)} hesap için`] : lines;
}

// KINDS is what is looked for: its name over the column, what a programme says of it, and
// what that leaves out.
const KINDS = {
  rules: ["Kurallar", rulesSaid, (p) => p.rules.note],
  fees: ["Ücret", (p) => [row(sizesLine(p), p.monthly ? "her ay" : "tek sefer")]],
  reset: ["Sıfırlama", (p) => [resetText(p.rules)]],
  markets: ["Piyasalar", (p) => (p.markets ? marketList(p.markets) : [])],
  costs: ["Komisyon", (p) => (p.costs ? [row(...costList(p.costs).map((x) => x.join(" ")), p.costs.fundedOnly ? "yalnız fonlanınca" : "") || "komisyon almıyor"] : []), (p) => p.costs?.note],
  leverage: ["Kaldıraç", (p) => (p.leverage ? [leverSaid(p.leverage.of), ...(p.leverage.where || []).map((w) => `${where(w)}: ${leverSaid(w.of)}`)] : []), (p) => p.leverage?.note],
  swap: ["Swap", (p) => [row(...swapText(p.swap))], (p) => p.swap?.note],
  payout: ["Ödeme", paySaid, (p) => p.payout?.note],
};
const STATE = { found: ["✓", "bulundu"], partly: ["", "kısmen"], missing: ["✕", "bulunamadı"], none: ["–", "gerekmiyor"] };
const SEARCH = { rules: "rules", fees: "challenge price", reset: "daily loss reset time", markets: "instruments", costs: "commission", leverage: "leverage", swap: "swap fee", payout: "payout" };

let dlg = null, head = null, list = null, firms = [];
let lacking = false; // only the firms with something not found
const open = new Set(), drafts = new Map(); // the firms unfolded; the notes being written, by firm and kind

/* ── the list ────────────────────────────────────────────────────────── */

const lacks = (firm) => firm.facts.some((f) => f.state === "missing");
const dayOf = (iso) => new Date(iso).toLocaleDateString("tr-TR", { day: "numeric", month: "long", year: new Date(iso).getFullYear() === new Date().getFullYear() ? undefined : "numeric" });

// openFirmFacts shows the list.
export const openFirmFacts = guard(async () => {
  if (!dlg) build();
  firms = (await api("/api/admin/prop-rules")).firms;
  open.clear();
  render();
  dlg.showModal();
  list.scrollTop = 0;
});

// correct opens the firm's programmes to be put right, and takes what that has changed.
const correct = (firm, f) => openPropRules(guard(async () => {
  firms = (await api("/api/admin/prop-rules")).firms;
  const top = list.scrollTop;
  render();
  hand(firm, f.kind, ".ff-acts button");
  list.scrollTop = top;
}), firm.firm);

function build() {
  head = el("div", { class: "ff-head" });
  list = el("div", { class: "ff-list" });
  dlg = el("dialog", { id: "firms-dialog", class: "dlg", "aria-label": "Firma bilgileri" }, [
    el("div", { class: "panel-head" }, [
      el("h2", { text: "Firma bilgileri" }),
      el("div", { class: "panel-tools" }, [el("button", { type: "button", class: "ghost small", id: "firms-close", text: "Kapat", onclick: () => dlg.close() })]),
    ]), head, list]);
  document.body.append(dlg);
}

function render() {
  renderHead();
  refill(list,
    el("div", { class: "ff-cols", "aria-hidden": "true" }, [el("span"), ...Object.values(KINDS).map(([name]) => el("span", {}, [el("i", { text: name })]))]),
    ...firms.filter((f) => !lacking || lacks(f)).map(firmNode));
}

// renderHead has the two lists to choose from, and what the marks mean with how many
// there are of each.
function renderHead() {
  const all = firms.flatMap((f) => f.facts), count = (state) => all.filter((f) => f.state === state).length;
  const chip = (on, name, n) => el("button", { type: "button", class: "tf-chip" + (lacking === on ? " on" : ""), "aria-pressed": String(lacking === on),
    onclick: () => { lacking = on; render(); head.querySelector(".on").focus(); } }, [`${name} `, el("b", { text: String(n) })]);
  refill(head,
    el("div", { class: "tf-chips", role: "group", "aria-label": "Firmalar" }, [chip(false, "Hepsi", firms.length), chip(true, "Bulunamayan", firms.filter(lacks).length)]),
    el("div", { class: "ff-key" }, [
      ...Object.entries(STATE).map(([state, [, word]]) => el("span", {}, [glyph(state), el("b", { text: String(count(state)) }), ` ${word}`])),
      el("span", {}, [el("i", { class: "ff-dot" }), el("b", { text: String(all.filter((f) => f.mark).length) }), " elle baktın"]),
    ]));
}

const glyph = (state, seen = null) => el("i", { class: `ff-mark ${state}${seen ? seen.note ? " noted" : " seen" : ""}`, "aria-hidden": "true", text: seen?.note ? "✎" : STATE[state][0] });

// told is a mark in words, for a tip and for whoever cannot see it.
const told = (f) => `${KINDS[f.kind][0]}: ${STATE[f.state][1]}${f.mark ? f.mark.note ? ", notun var" : ", elle baktın" : ""}`;

function firmNode(firm) {
  const node = el("details", { class: "ff-firm", "data-firm": firm.firm, open: open.has(firm.firm) ? "" : null }, [
    el("summary", {}, [el("b", { text: firm.firm }),
      ...firm.facts.map((f) => el("span", { title: told(f), role: "img", "aria-label": told(f) }, [glyph(f.state, f.mark)]))]),
  ]);
  const fill = () => node.append(el("div", { class: "ff-body" }, firm.facts.map((f) => factNode(firm, f))));
  if (node.open) fill();
  node.addEventListener("toggle", () => {
    if (!node.open) { open.delete(firm.firm); return; }
    open.add(firm.firm);
    if (!node.querySelector(".ff-body")) fill();
  });
  return node;
}

const lineOf = (firm) => list.querySelector(`.ff-firm[data-firm="${CSS.escape(firm.firm)}"]`);
const hand = (firm, kind, sel) => lineOf(firm)?.querySelector(`.ff-fact[data-kind="${kind}"] ${sel}`)?.focus();

// redraw puts a firm's line in the place of the old one, and the hand back on what it
// pressed.
function redraw(firm, kind, sel) {
  renderHead();
  lineOf(firm).replaceWith(firmNode(firm));
  hand(firm, kind, sel);
}

/* ── one thing known of a firm ───────────────────────────────────────── */

// ratesNode unfolds into a firm's own overnight rates, in the figures of its page.
const UNIT = { "": "puan", "year%": "yılda %", "day%": "gecede %" };
const signed = (v) => String(v).replace("-", "−");
const ratesNode = (rates) => el("details", { class: "ff-rates" }, [
  el("summary", {}, ["Kendi oranları ", el("b", { text: String(rates.length) })]),
  ...[...new Set(rates.map((r) => r.unit || ""))].flatMap((unit) => [
    el("p", { class: "ff-left", text: `${UNIT[unit]}, uzun / kısa` }),
    el("div", { class: "ff-grid" }, rates.filter((r) => (r.unit || "") === unit).map((r) => el("span", {}, [el("b", { text: CALLED[r.name] || r.name }), ` ${signed(r.long)} / ${signed(r.short)}`]))),
  ])]);

// painted is a line with its figures in ink; the names before a colon stay as they are.
function painted(line) {
  const at = line.indexOf(": ") + 2, out = facts(at > 1 ? line.slice(at) : line);
  if (at > 1) out[0].prepend(line.slice(0, at));
  return out;
}

function factNode(firm, f) {
  const [name, say, note = () => ""] = KINDS[f.kind], own = firm.programs, writing = drafts.has(keyOf(firm, f));
  // Of what was not found there is nothing to say but the hour that stands in.
  const silent = f.state === "none" || (f.state === "missing" && f.kind !== "reset");
  const changed = f.state === "partly" && (f.kind === "rules" || f.kind === "fees") && own.some((p) => p.changed);
  const said = (groups, cls, text) => groups.map((x) => el("div", { class: "ff-of" }, [x.names.length ? el("b", { class: "ff-names", text: x.names.join(", ") }) : null, ...x.lines.map((t) => el("p", { class: cls }, text(t)))]));
  return el("section", { class: "ff-fact", "data-kind": f.kind, "data-state": f.state, "aria-label": told(f) }, [
    glyph(f.state, f.mark),
    el("div", { class: "ff-said" }, [
      el("h4", {}, [name, f.state === "found" ? null : el("small", { class: f.state, text: STATE[f.state][1] })]),
      ...said(silent ? [] : alike(own, say), "facts", f.kind === "fees" ? priced : painted),
      f.rates ? ratesNode(f.rates) : null,
      ...said(alike(own, (p) => [note(p)]), "ff-left", (t) => [t]),
      f.why ? el("p", { class: "ff-left", text: f.why }) : null,
      el("p", { class: "ff-from" }, [
        ...f.pages.map((u) => extLink(u, pageName(u, f.pages.length > 1))), el("span", { text: `bakıldı: ${dayOf(f.read)}` }),
        f.state === "found" || f.state === "none" ? null : extLink(`https://www.google.com/search?q=${encodeURIComponent(`"${firm.firm}" prop firm ${SEARCH[f.kind]}`)}`, "Google'da ara"),
      ]),
      writing ? noteForm(firm, f) : f.mark?.note ? el("p", { class: "ff-note" }, [el("b", { text: "Notun" }), f.mark.note]) : null,
    ]),
    f.state === "none" || writing ? null : el("div", { class: "ff-acts" }, changed
      ? [el("button", { type: "button", class: "primary small", text: "Değişene bak", onclick: () => correct(firm, f) })]
      : f.mark ? marked(firm, f) : unmarked(firm, f)),
  ]);
}

const keyOf = (firm, f) => `${firm.firm}|${f.kind}`;

// pageName is a page as its site's name, with the page's own where there are several.
function pageName(url, many) {
  const u = new URL(url), host = u.hostname.replace(/^www\./, "");
  return many ? `${host}/${u.pathname.split("/").filter(Boolean).at(-1) || ""}` : host;
}

const keep = (firm, f, note = "") => guard(async () => {
  f.mark = await post("/api/admin/prop-rules/mark", { firm: firm.firm, kind: f.kind, print: f.print, note });
  drafts.delete(keyOf(firm, f));
  redraw(firm, f.kind, ".ff-undo");
});

const write = (firm, f) => () => {
  drafts.set(keyOf(firm, f), f.mark?.note || "");
  redraw(firm, f.kind, "textarea");
  document.activeElement.closest(".ff-form").scrollIntoView({ block: "nearest" });
};

// A rule, a fee or an hour is put right at once in the programme itself; the rest stand in
// the panel's own tables, and a note says what to write there.
const unmarked = (firm, f) => [
  el("button", { type: "button", class: "ghost small ff-ok", text: f.state === "missing" ? "Ben de bulamadım" : "Doğru", onclick: keep(firm, f) }),
  ["rules", "fees", "reset"].includes(f.kind)
    ? el("button", { type: "button", class: "ghost small ff-fix", text: "Düzelt", onclick: () => correct(firm, f) })
    : el("button", { type: "button", class: "ghost small ff-write", text: "Not yaz", onclick: write(firm, f) }),
];

const marked = (firm, f) => [
  el("span", { class: "ff-when", text: `${f.mark.note ? "not yazdın" : "elle baktın"}: ${dayOf(f.mark.at)}` }),
  f.mark.note ? el("button", { type: "button", class: "linkish ff-write", text: "Değiştir", onclick: write(firm, f) }) : null,
  el("button", { type: "button", class: "linkish ff-undo", text: f.mark.note ? "Sil" : "Geri al", onclick: guard(async () => {
    await del(`/api/admin/prop-rules/mark?firm=${encodeURIComponent(firm.firm)}&kind=${f.kind}`);
    f.mark = null;
    redraw(firm, f.kind, ".ff-ok");
  }) }),
];

// noteForm is where a note is written. What is typed is kept until it is saved or given
// up: another value marked meanwhile draws the firm anew.
function noteForm(firm, f) {
  const box = el("textarea", { rows: "2", maxlength: "500", "aria-label": "Doğrusu ne?", placeholder: "Doğrusu ne? Gördüğün sayfayı da yaz." });
  box.value = drafts.get(keyOf(firm, f));
  box.addEventListener("input", () => drafts.set(keyOf(firm, f), box.value));
  const save = () => (box.value.trim() ? keep(firm, f, box.value.trim())() : box.focus());
  box.addEventListener("keydown", (ev) => {
    if (ev.key === "Enter" && (ev.metaKey || ev.ctrlKey)) save();
    if (ev.key === "Escape") { ev.preventDefault(); ev.stopPropagation(); cancel(); }
  });
  const cancel = () => { drafts.delete(keyOf(firm, f)); redraw(firm, f.kind, ".ff-write"); };
  return el("div", { class: "ff-form" }, [box, el("div", { class: "dlg-actions" }, [
    el("button", { type: "button", class: "ghost small", text: "Vazgeç", onclick: cancel }),
    el("button", { type: "button", class: "primary small ff-save", text: "Kaydet", onclick: save }),
  ])]);
}
