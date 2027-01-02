// What a funded demo has earned its trader by its firm's rules, what its next payout
// waits for, and the dialog that takes one. The server weighs the rules
// (internal/prop/payouts.go) and a page only says what it found; the split alone is
// worked out here too (trialmath.js), to follow the amount being typed.

import { el, refill, api, post, guard, toast, money, day, hhmm, facts, extLink } from "./core.js";
import { earned, sharedOf, splitOf, roomAfter } from "./trialmath.js";

const cash = (v) => `${money(v)}\u00a0$`; // never broken before its sign
const pct = (v) => `%${+Number(v).toFixed(1)}`;
const SIGN = { EUR: "€", USD: "$", GBP: "£" };
const inMoney = (v, currency) => `${money(v)}\u00a0${SIGN[currency] || currency || "$"}`;
const daysText = (ask) => (ask.weekdays ? `${ask.days} iş günü` : `${ask.days} gün`);
const fromText = (due) => (new Date(due.from).toDateString() === new Date().toDateString() ? `bugün ${hhmm(due.from)}` : day(due.from));

// payText is how a funded account pays, in a few words each.
export function payText(rule) {
  const often = (ask) => (ask.days === 1 ? "her gün" : ask.days && ask.weekdays ? `${ask.days} iş gününde bir` : ask.days ? `${ask.days} günde bir`
    : ask.traded ? `${ask.traded} işlem gününde bir` : ask.won ? `${ask.won} kârlı günde bir` : "istediğin zaman");
  const after = (ask) => (ask.days ? `${daysText(ask)} sonra` : ask.traded ? `${ask.traded} işlem gününden sonra` : ask.won ? `${ask.won} kârlı günden sonra` : "istediğin zaman");
  return [
    rule.until ? `ilk ${cash(rule.until)} için ${pct(rule.untilPct)}, sonra ${pct(rule.sharePct)}` : [...(rule.steps || []), rule.sharePct].map(pct).join(", sonra "),
    often(rule),
    rule.first && after(rule.first) !== after(rule) ? `ilk ödeme ${after(rule.first)}` : "",
    rule.costPct ? `${pct(rule.costPct)} kesinti` : rule.cost ? `${cash(rule.cost)} kesinti` : "",
    rule.refundOn === 1 ? "ücretin ilk ödemede geri" : rule.refundOn ? `ücretin ${rule.refundOn}. ödemede geri` : "",
  ].filter(Boolean);
}

// payTerms is the rest of a rule: what every payout is held to, what the first ones are
// held to instead, and what a payout does to the floor of the overall limit.
export function payTerms(rule) {
  const held = (ask, also) => [
    ask.days && ask.fromStart ? "süre hesabın açılışından" : ask.days && ask.fromTrade ? "süre ödemeden sonraki ilk işlemden" : "",
    ask.traded && (ask.days || also) ? `${ask.traded} işlem günü` : "",
    ask.won && (ask.days || ask.traded || ask.wonMin || also) ? (ask.wonMin ? `${ask.won} kârlı gün (en az ${cash(ask.wonMin)})` : `${ask.won} kârlı gün`) : "",
    ask.profit ? `kâr en az ${cash(ask.profit)}` : "",
    ask.bestPct ? (ask.bestOfWins ? `en iyi gün kârlı günlerin en çok ${pct(ask.bestPct)} kadarı` : `en iyi gün kârın en çok ${pct(ask.bestPct)} kadarı`) : "",
    ask.buffer ? `${cash(ask.buffer)} tampon hesapta kalır` : "",
    ask.partPct ? `kârın en çok ${pct(ask.partPct)} kadarı çekilir` : "",
    ask.min ? `ödeme en az ${cash(ask.min)}` : "",
    ask.minNet ? `eline geçen en az ${cash(ask.minNet)}` : "",
    ask.max ? `ödeme en çok ${cash(ask.max)}` : "",
  ].filter(Boolean);
  const first = rule.first ? held(rule.first, true).join(", ") : "", name = rule.firsts > 1 ? `ilk ${rule.firsts} ödeme` : "ilk ödeme";
  return [
    held(rule).join(" · "),
    rule.first && first !== held(rule, true).join(", ") ? `${name}: ${first || "koşulsuz"}` : "",
    { start: `ödemeden sonra toplam limitin tabanı ${cash(rule.floorAt || 0)}`, down: "ödemeden sonra toplam limitin tabanı alınan kadar iner", reset: "ödemeden sonra toplam limit kalandan yeniden ölçülür" }[rule.floor] || "",
  ].filter(Boolean);
}

// conditions is what the next payout asks for: each by its name, where the account
// stands, and whether that will do.
export function conditions(due) {
  const short = (what) => !!due.missing?.includes(what);
  return [
    due.days ? ["En erken", short("trade") ? `ilk işlemden ${daysText(due)} sonra` : fromText(due), !short("trade") && !short("wait")] : null,
    due.traded ? ["İşlem yapılan gün", `${due.daysTraded} / ${due.traded}`, !short("traded")] : null,
    due.won ? [due.wonMin ? `En az ${cash(due.wonMin)} kârlı gün` : "Kârlı gün", `${due.daysWon} / ${due.won}`, !short("won")] : null,
    due.need || short("profit") ? ["Hesaptaki kâr", due.need ? `${cash(due.made)}, en az ${cash(due.need)}` : cash(due.made), !short("profit")] : null,
    due.bestPct ? ["En iyi günün payı", `${pct(due.bestDayPct)}, en çok ${pct(due.bestPct)}`, !short("best")] : null,
    short("room") ? ["Limite uzaklık", "bakiye toplam limite fazla yakın", false] : null,
  ].filter(Boolean);
}

// waits says the same of what is still missing, in words that follow "Sıradaki ödeme".
const waits = (due) => (due.missing || []).map((what) => ({
  trade: () => `ilk işlemden ${daysText(due)} sonra`,
  wait: () => `en erken ${fromText(due)}`,
  traded: () => `${due.traded - due.daysTraded} işlem günü daha`,
  won: () => `${due.won - due.daysWon} kârlı gün daha`,
  profit: () => (due.need ? `kâr en az ${cash(due.need)} olunca` : "hesap kâra geçince"),
  best: () => `en iyi günün payı ${pct(due.bestPct)} olunca`,
  room: () => "bakiye toplam limitten uzaklaşınca",
}[what]()));

// earnedTip is what a funded demo's earnings are made of.
export const earnedTip = (pays) => `Kârdan firmanın kurallarıyla sana düşen:\neline geçen ${cash(pays.paid)}${pays.due ? `\n+ hesapta bekleyen payın ${cash(pays.due.pays)}` : ""}`;
const take = (name, after) => el("button", { type: "button", class: "primary small pay-go", text: "Ödeme al", onclick: guard(() => openPayout(name, after)) });

// payStrip stands under a funded demo's limits: what it has earned, and the next payout
// or what that waits for.
export function payStrip(name, pays, after) {
  const wait = waits(pays.due);
  return el("div", { class: "pay-strip" }, [
    el("span", {}, ["Kazancın", " ", el("b", { "data-money": "", title: earnedTip(pays), text: cash(earned(pays)) })]),
    wait.length ? el("span", { class: "pay-wait facts" }, [el("span", { text: "Sıradaki ödeme" }), ...facts(wait.join(" · "))]) : take(name, after),
  ]);
}

/* ── taking one ─────────────────────────────────────────────────────── */

let dlg = null;

// held says why less than all of the profit can go, "" where it can.
const held = (due) => (due.most > due.made - 0.005 ? "" : due.most === due.max ? `Firma bir ödemede en çok ${cash(due.max)} veriyor.`
  : due.partPct ? `Bir ödemede kârın en çok ${pct(due.partPct)} kadarı çekilebilir.`
  : due.buffer ? `Kârın ${cash(due.buffer)} kadarı tampon olarak hesapta kalır.`
  : "Kalanı çekilseydi bakiye toplam limite inerdi.");

// openPayout asks how much to take out of the funded demo called name, and shows who
// gets what of it and what it leaves. What is due is read anew: a trade or the day may
// have moved it since.
async function openPayout(name, after) {
  const view = await api("/api/demo"), book = view.books[name], { rule, due, made, taken } = book.pays;
  if (view.demos.some((d) => d.id === book.id && d.open)) throw new Error("Önce açık pozisyonları kapat.");
  if (!due || due.missing?.length) throw new Error("Ödeme şu an alınamıyor.");
  const at = { balance: view.starts[name] + made - taken, floor: book.floor, limit: book.maxLimit };
  const input = el("input", { type: "number", step: "any", inputmode: "decimal", id: "pay-amount", value: due.most.toFixed(2) });
  const go = el("button", { type: "submit", class: "primary", text: "Ödeme al" });
  const lines = el("div", { class: "pay-lines" }), warn = el("p", { class: "dlg-note pay-warn", hidden: "" });
  const line = (label, value, cls = "") => el("div", { class: "bk-kv" }, [el("span", { text: label }), el("b", { class: cls, "data-money": "", text: value })]);
  const paint = () => {
    const amount = Number(input.value) || 0, s = splitOf(rule, amount, taken, due.nth), room = roomAfter(rule, at, amount);
    const near = room !== null && room < at.limit / 4;
    go.disabled = !(amount > 0 && amount > due.least - 0.005 && amount < due.most + 0.005);
    refill(lines,
      line("Firmanın payı", cash(s.firm)), s.cost ? line("Gönderim kesintisi", cash(s.cost)) : null,
      line("Eline geçen", cash(s.pays), "pay-net"),
      rule.refundOn === due.nth && rule.refund ? line("Ücret iadesi", inMoney(rule.refund, rule.refundCurrency)) : null,
      line("Ödemeden sonra bakiye", cash(at.balance - amount)),
      room === null ? null : line("Toplam limite kalan", cash(room), near ? "warn" : ""));
    warn.hidden = !near;
    warn.textContent = room > 0.005 ? "Zarara az yer kalıyor; bir kısmını hesapta bırakabilirsin." : "Zarara yer kalmıyor: ilk zararda hesap kapanır.";
  };
  input.addEventListener("input", paint);
  const form = el("form", {}, [
    el("h3", { text: "Ödeme al" }),
    el("p", { class: "dlg-note", text: name }),
    el("label", {}, ["Hesaptan çekilecek tutar ($)", input]),
    el("p", { class: "dlg-note" }, [due.least ? `En az ${cash(due.least)}, en çok ${cash(due.most)}. ` : `En çok ${cash(due.most)}. `, held(due)]),
    lines, warn,
    el("p", { class: "dlg-note", text: "Demo hesap: gerçek bir ödeme yapılmaz, tutar bakiyeden düşer." }),
    el("div", { class: "dlg-actions" }, [el("button", { type: "button", class: "ghost", text: "Vazgeç", onclick: () => dlg.close() }), go]),
  ]);
  form.addEventListener("submit", (ev) => {
    ev.preventDefault();
    if (go.disabled) return;
    go.disabled = true;
    guard(async () => {
      try {
        const paid = await post("/api/demo/payout", { id: book.id, amount: Number(input.value) });
        dlg.close();
        toast(`Ödeme alındı: ${cash(paid.paid)} eline geçti`);
        await after();
      } finally {
        go.disabled = false;
      }
    })();
  });
  paint();
  dlg?.remove();
  dlg = el("dialog", { class: "dlg", id: "payout", "aria-label": "Ödeme al" }, [form]);
  dlg.addEventListener("close", () => { dlg.remove(); dlg = null; });
  document.body.append(dlg);
  dlg.showModal();
}

/* ── the statistics ─────────────────────────────────────────────────── */

const dayLong = (iso) => new Date(iso).toLocaleDateString("tr-TR", { day: "numeric", month: "long", year: "numeric" });

// earningsCard is what the funded demos on show have earned. An account's own page has
// what its next payout asks for and the ones it has paid; where all accounts are shown
// each has a line, and pick opens it. list is { name, text, book }.
export function earningsCard(list, pick, after) {
  const pays = list.map((x) => x.book.pays), one = pick ? null : pays[0];
  const sum = (of) => pays.reduce((n, p) => n + of(p), 0);
  const total = sum(earned), shared = sum(sharedOf), times = sum((p) => p.list.length);
  const line = (name, value, cls = "", tip = null) => el("div", { class: "bk-kv" }, [el("span", { text: name }), el("b", { class: cls, title: tip, "data-money": /\d.*[$€£]/.test(value) ? "" : null, text: value })]);
  const back = {};
  for (const p of pays) if (p.refund) back[p.rule.refundCurrency] = (back[p.rule.refundCurrency] || 0) + p.refund;
  return el("section", { class: "bk-card pay-card", id: "bk-funded" }, [
    el("h3", { text: "Fonlanmış hesap kazancı" }),
    el("div", { class: "pay-cols" }, [
      el("div", {}, [
        el("b", { class: `pay-value${total > 0 ? " pos" : ""}`, "data-money": "", text: cash(total) }),
        el("p", { class: "pay-say" }, shared > 0 ? [el("b", { "data-money": "", text: cash(shared) }), " ", "kârdan sana düşen"]
          : [pays.some((p) => p.due) ? "Hesap kâra geçince payın burada birikir." : "Ödeme alınmadan kapandı."]),
        line(times ? `Eline geçen (${times} ödeme)` : "Eline geçen", cash(sum((p) => p.paid))),
        pays.some((p) => p.due) ? line("Hesapta bekleyen payın", cash(sum((p) => p.due?.pays || 0)), "", "Hesaptaki kâr bugün çekilseydi eline geçecek olan. Hesap limitten kapanırsa ödenmez.") : null,
        ...Object.entries(back).map(([currency, v]) => line("Ücret iadesi", inMoney(v, currency))),
        one ? line("Kâr payın", payText(one.rule)[0], "", payText(one.rule).slice(1).join("\n")) : null,
      ]),
      one ? nextPart(list[0].name, one, after) : el("div", {}, [
        el("h4", { text: "Hesaplar" }),
        ...list.map((x) => el("button", { type: "button", class: "bk-kv pay-acct", onclick: () => pick(x.name) }, [
          el("span", { text: x.text }), x.book.state === "open" ? null : el("small", { text: x.book.state === "failed" ? "kapandı" : "bırakıldı" }),
          el("b", { "data-money": "", text: cash(earned(x.book.pays)) })])),
      ]),
    ]),
    one?.list.length ? paidTable(one.list) : null,
    one ? sourceLine(one.rule) : null,
  ]);
}

// nextPart is where the account stands for its next payout.
function nextPart(name, pays, after) {
  const due = pays.due;
  if (!due) return el("div", {}, [el("h4", { text: "Hesap kapandı" }),
    el("p", { class: "pay-say", text: pays.made - pays.taken > 0.005 ? `İçinde kalan ${cash(pays.made - pays.taken)} kâr ödenmez.` : "Yeni ödeme alınamaz." })]);
  const asked = conditions(due), ready = !due.missing?.length;
  return el("div", {}, [
    el("h4", {}, ["Sıradaki ödeme", ready ? el("span", { class: "bk-flag pos", text: "alınabilir" }) : null]),
    ...asked.map(([label, value, met]) => el("div", { class: "bk-kv" }, [el("span", { text: label }), el("b", { class: met ? "" : "warn", text: value })])),
    ready ? el("div", { class: "pay-acts" }, [el("span", { "data-money": "", text: `en çok ${cash(due.most)}` }), take(name, after)]) : null,
  ]);
}

const paidTable = (list) => el("table", { class: "bk-cut pay-list" }, [
  el("thead", {}, [el("tr", {}, [el("th", { text: "Ödeme" }), el("th", { class: "r", text: "Çekilen" }), el("th", { class: "r", text: "Eline geçen" })])]),
  el("tbody", {}, [...list].reverse().map((p) => el("tr", {}, [
    el("td", { text: dayLong(p.at) }), el("td", { class: "r", "data-money": "", text: cash(p.amount) }), el("td", { class: "r pos", "data-money": "", text: cash(p.paid) })]))),
]);

function sourceLine(rule) {
  if (!rule.source) return el("p", { class: "pay-note", text: "Bu hesabın ödeme kuralı yazılı değil; en yaygın olan %80 pay sayıldı." });
  return el("p", { class: "pay-note" }, [
    "Ödeme kuralları: ", extLink(rule.source, new URL(rule.source).hostname.replace(/^www\./, "")), ` (${dayLong(rule.read)})`, ". ",
    rule.secondhand ? "Firmanın kendi sayfası okunamadı, kurallar başka sitelerden. " : "", rule.assumed ? "Payı yazmıyor; en yaygın olan %80 sayıldı. " : "", rule.note || "",
  ]);
}
