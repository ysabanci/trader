// Whose commission the demo account pays. It follows the firm of the prop
// account being tracked, so that practising costs what the evaluation will;
// another firm's can be charged instead, or nobody's.

import { $, el, refill, figures, post, guard, placeMenu } from "./core.js";
import { loadPresets, costText, costList, swapText, leverList, SECONDHAND } from "./proppick.js";

const NONE = "none"; // store.DemoNoFees
const MARKETS = [["forex", "Forex ve CFD"], ["crypto", "Kripto"]];

// feeLabel is the button's text: whose commission is charged.
export function feeLabel(view) {
  const f = view?.fees;
  return f?.firm && costText(f.costs) && !f.free ? `Komisyon: ${f.firm}` : "Komisyon yok";
}

// choices is the firms to pick from; one whose programmes cost differently
// stands once for each cost.
function choices(presets, market) {
  const out = [];
  for (const p of presets) {
    if (p.market !== market || !costText(p.costs)) continue;
    const text = JSON.stringify(p.costs), twin = out.find((o) => o.firm === p.firm && o.text === text);
    if (twin) twin.programs.push(p.program);
    else out.push({ firm: p.firm, text, programs: [p.program], value: `${p.firm}|${p.program}` });
  }
  for (const o of out) o.name = out.some((x) => x !== o && x.firm === o.firm) ? `${o.firm} · ${o.programs.join(", ")}` : o.firm;
  return out;
}

// about says what is taken and what the number leaves out, then what is lent.
const about = (f, setting) => [...taken(f, setting), ...lent(f.leverage)];
function taken(f, setting) {
  if (setting === NONE) return ["Demo işlemlerinden komisyon ve swap kesilmiyor."];
  if (!f.firm) return ["Prop panelinde hesabını seçersen firmanın komisyonu buradan da kesilir. Şimdilik komisyon yok."];
  if (!f.costs) return [`${f.firm} komisyonunu açık bir sayfada yazmıyor; bu yüzden kesilmiyor.`, ...nights(f)];
  const line = costText(f.costs);
  return [
    line ? costList(f.costs) : f.costs.note ? null : `${f.firm} komisyon almıyor.`,
    f.free ? "Bunu yalnız fonlanmış hesapta alıyor; değerlendirmede olduğun için kesilmiyor." : null,
    f.costs.note || null,
    f.costs.secondhand ? "Bu sayı firmayı inceleyen sitelerden; kendi panelinle karşılaştır." : null,
    line && !f.free ? "Açılış ve kapanış toplamıdır; yeni açılan işlemlerden, açılışta kesilir." : null,
    ...nights(f),
  ].filter(Boolean);
}

// lent says what a position may be worth: no more opens than the leverage carries.
const lent = (l) => [
  el("p", {}, figures(l ? `Kaldıraç (${l.firm}): ${leverList(l.of).map((x) => x.join(" ")).join(", ")}. Demo, bunun yetmediği lotu açmaz.`
    : "Kaldıraç kriptoda 1:10, endekste 1:200, diğerlerinde 1:100. Demo, bunun yetmediği lotu açmaz.")),
  l?.note, l?.secondhand ? SECONDHAND : null,
].filter(Boolean);

// nights says what a position held overnight pays.
function nights(f) {
  if (!f.swap) return [];
  if (f.swapFree) return ["Gecelik swap: swapsız hesap, kesilmiyor."];
  return [`Gecelik swap: ${swapText(f.swap).join(", ")}.${f.swap.takes ? " Yeni açılan işlemlerden, her gece New York 17:00'de kesilir." : ""}`, f.swap.note].filter(Boolean);
}

// openFees opens the choice beside its button. got is handed the account's new
// setting once it is saved.
export async function openFees(anchor, view, got) {
  const presets = await loadPresets();
  $("#demo-fees")?.remove(); // pressed twice, it is still one
  const pick = el("select", { id: "df-firm" });
  const text = el("div", { class: "df-about" });
  // An account free of swap, of a firm that sells one.
  const free = el("input", { type: "checkbox", role: "switch", class: "lk-switch", id: "df-swapfree" });
  const freeRow = el("label", { class: "df-free" }, [el("span", { text: "Swapsız hesap" }), free]);
  const close = () => { node.remove(); document.removeEventListener("pointerdown", outside, true); };
  const outside = (ev) => { if (!node.contains(ev.target) && !anchor.contains(ev.target)) close(); };
  const node = el("div", { class: "popover demo-fees", id: "demo-fees", role: "dialog", "aria-label": "Komisyon ve kaldıraç", onkeydown: (ev) => { if (ev.key === "Escape") { close(); anchor.focus(); } } }, [
    el("div", { class: "pop-head" }, [el("span", { text: "Komisyon ve kaldıraç" }), el("button", { type: "button", class: "ghost small", title: "Kapat", "aria-label": "Kapat", text: "✕", onclick: close })]),
    el("div", { class: "df-body" }, [el("label", {}, [view.account.rules ? "Kimin komisyonu kesilsin" : "Kimin komisyonu ve kaldıracı", pick]), text, freeRow]),
  ]);
  const own = view.account.fees === "" ? view.fees.firm : "";
  refill(pick,
    el("option", { value: "", text: own ? `Prop hesabımın firması (${own})` : "Prop hesabımın firması" }),
    el("option", { value: NONE, text: "Komisyonsuz" }),
    ...MARKETS.map(([id, label]) => el("optgroup", { label }, choices(presets, id).map((o) => el("option", { value: o.value, text: o.name })))));
  const show = (fees, setting) => { freeRow.hidden = !fees.swap?.sellsFree; free.checked = !!fees.swapFree; refill(text, ...about(fees, setting).map((t) => (typeof t === "string" ? el("p", { text: t }) : !Array.isArray(t) ? t
    : el("div", { class: "df-costs" }, t.map(([name, cost]) => el("div", {}, [el("span", { text: name }), " ", el("span", {}, figures(cost))])))))); };
  // A programme priced like another of its firm is chosen by that one's name.
  const all = MARKETS.flatMap(([id]) => choices(presets, id)), [firm, program] = view.account.fees.split("|");
  pick.value = view.account.fees.includes("|") ? all.find((o) => o.firm === firm && o.programs.includes(program))?.value || "" : view.account.fees;
  show(view.fees, view.account.fees);
  const choose = guard(async (more) => {
    const setting = pick.value, fees = await post("/api/demo/fees", { demo: view.account.id, fees: setting, ...more });
    show(fees, setting);
    got(setting, fees);
  });
  pick.addEventListener("change", () => choose());
  free.addEventListener("change", () => choose({ swapFree: free.checked }));
  document.body.append(node);
  placeMenu(node, anchor);
  setTimeout(() => document.addEventListener("pointerdown", outside, true), 0);
  pick.focus();
}
