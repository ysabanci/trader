// The demos beside each other, and the rules one of them is held to: which is
// looked at, how far it stands from its limits and its target, what comes once
// it has ended, and a new one under a firm's programme. The server weighs every
// price (internal/demo/trial.go) whether this page is open or not.

import { $, el, refill, amend, api, post, guard, ask, toast, money, signed, stamp, hhmm, goTo, standRow } from "./core.js";
import { propPicker } from "./proppick.js";
import { standing, earned } from "./trialmath.js";
import { payStrip } from "./payout.js";

const usd = (v) => `${signed(Math.abs(v) < 0.005 ? 0 : v, money)} $`;
const cash = (v) => `${money(v)}\u00a0$`; // never broken before its sign
const FREE = /^Demo(?= #\d+$|$)/; // store.DemoName: the one without rules, "Demo #2" once it has been started over
const ENDED = { passed: "geçti", failed: "kaldı", left: "bırakıldı" };

export const demoName = (d) => d.name.replace(FREE, "Serbest demo");

// paysOf is what a demo has paid its trader, nothing for one that is not funded, and
// nextOf the phase a passed one can go on with.
export const paysOf = (view, d = view.account) => view.books?.[d.name]?.pays;
const nextOf = (view) => view.books?.[view.account.name]?.next || "";

// endedAs is how a demo ended, in a word, "" while it runs. A funded one has no test to
// fail: it is closed.
export const endedAs = (view, d = view.account) => (d.state === "failed" && paysOf(view, d) ? "kapandı" : ENDED[d.state] || "");

// locked says why the demo takes no trade now, "" when it does.
export function locked(view) {
  if (!view) return "";
  if (view.account.state !== "open") return nextOf(view) ? "Bu demo geçti; işlem için sıradaki hesabını aç" : `Bu demo ${endedAs(view)}; yeni işlem için yeni demo başlat`;
  return view.trial?.paused ? "Günlük zarar limiti doldu; bugün yeni işlem yok" : "";
}

// tallyText says how many trials have been passed and failed, "" before the
// first has ended.
export const tallyText = (view) => (view.passed || view.failed ? `${view.passed} geçti · ${view.failed} kaldı` : "");

// paintDemos lists the demos to choose from. The free one alone needs no list.
export function paintDemos(view) {
  const pick = $("#dd-demo");
  pick.hidden = view.demos.length < 2 && !view.account.rules;
  refill(pick, ...view.demos.map((d) => el("option", {
    value: String(d.id), text: [demoName(d), d.open ? `${d.open} açık` : "", endedAs(view, d)].filter(Boolean).join(" · "),
  })));
  pick.value = String(view.account.id);
  const end = $("#dd-reset"), ruled = !!view.account.rules;
  end.hidden = view.account.state !== "open";
  end.textContent = ruled ? "Bırak" : "Sıfırla";
  end.title = paysOf(view) ? "Bu hesabı kapat" : ruled ? "Bu denemeyi sonuçsuz bitir" : "Bakiyeyi baştan başlat";
  $("#dd-trials").textContent = `${tallyText(view) || "Denemeler"} ›`;
}

/* ── where it stands ────────────────────────────────────────────────── */

// asks lists what the phase wants beside the profit, with how far that is.
export function asks(view) {
  const r = view.account.rules, p = view.trial.progress;
  return [
    r.minTradingDays ? `işlem günü ${p.tradingDays}/${r.minTradingDays}` : "",
    r.minProfitableDays ? `kârlı gün ${p.profitableDays}/${r.minProfitableDays}` : "",
    r.bestDaySharePct && p.bestDayPct ? `en iyi gün payı ${Math.round(p.bestDayPct)}%, en çok ${r.bestDaySharePct}%` : "",
  ].filter(Boolean);
}

// highest is the best net worth of the demo since the page began to watch it: a
// limit that trails it live has gone up with it (trialmath.js). What was paid out is
// gone from it.
let high = { of: "", equity: 0 };
function highest(view, equity) {
  const of = `${view.account.id}|${view.account.taken || 0}`;
  if (high.of !== of) high = { of, equity };
  high.equity = Math.max(high.equity, equity);
  return high.equity;
}

// measures is the demo against its rules with equity on it: the floors that end
// it today and for good, the target ("waits" for an open position to close), and
// what is left of each in words.
export function measures(view, equity) {
  const t = view.trial, s = standing(view, equity, highest(view, equity)), out = {};
  if (s.day) out.day = { floor: s.day.floor, tip: `Günlük limite kalan: ${cash(Math.max(0, s.day.left))} (yenilenme ${hhmm(t.nextReset)})` };
  if (s.most) out.most = { floor: s.most.floor, tip: `Toplam limite kalan: ${cash(Math.max(0, s.most.left))}` };
  if (s.goal) out.goal = { target: s.goal.target, waits: s.goal.left <= 0 && !t.progress.missing?.length && view.positions.length > 0, notes: asks(view),
    tip: `Hedefe kalan: ${cash(s.goal.left)}` };
  return out;
}

// standingOf is where the demo stands, drawn: the pane's and the page's. after rereads
// the account.
export function standingOf(view, equity, after) {
  const m = measures(view, equity), { name, start, taken } = view.account, t = view.trial, pays = paysOf(view);
  return el("div", {}, [
    t.paused ? el("p", { class: "dd-paused", text: `Günlük zarar limiti doldu. ${stamp(t.nextReset)} itibarıyla yeniden işlem açılabilir.` }) : null,
    standRow({ floor: m.most?.floor, start, target: m.goal && start + m.goal.target, now: equity, taken, day: m.day?.floor },
      [m.day?.tip, m.most?.tip, m.goal?.tip].filter(Boolean).join("\n"), m.goal?.waits ? ["açık pozisyon kapanınca geçer"] : m.goal?.notes),
    pays?.due ? payStrip(name, pays, after) : null,
  ]);
}

let built = ""; // which demo's box it is

// paintTrial draws the demo's standing with equity on it, or its result.
// after rereads the account.
export function paintTrial(view, equity, after) {
  const box = $("#dd-trial"), a = view.account, t = view.trial;
  box.hidden = a.state === "open" && !t;
  const key = [a.id, a.state, t?.paused, nextOf(view), a.rules?.phase].join("|"), fresh = built !== key;
  built = key;
  if (box.hidden) { if (fresh) box.replaceChildren(); return; }
  if (a.state !== "open") { if (fresh) refill(box, result(view, after)); return; }
  const now = standingOf(view, equity, after);
  if (fresh || !box.firstChild || !amend(box.firstChild, now)) refill(box, now);
}

let starting = false; // two presses in a row start one demo

// result is what stands in the place of the limits once the demo has ended:
// how, and the step that follows.
export function result(view, after) {
  const a = view.account, r = a.rules, next = nextOf(view), pays = paysOf(view);
  const run = (path, body) => guard(async () => {
    if (starting) return;
    starting = true;
    try {
      toast(`${(await post(path, body)).name} başladı`);
    } finally {
      starting = false;
      await after();
    }
  });
  const why = a.state === "failed" ? `${a.reason === "daily" ? "Günlük" : "Toplam"} zarar limiti doldu.`
    : a.state === "left" ? "Sonuçsuz bitirildi."
    : next ? `${r.phase} tamam.` : `${r.phase} tamam, sıradaki hesabı açıldı.`;
  return el("div", { class: `dd-over ${a.state}` }, [
    el("div", { class: "dd-over-head" }, [
      el("b", { text: pays ? "Kapandı" : { passed: "Geçti", failed: "Kaldı", left: "Bırakıldı" }[a.state] }),
      el("span", { "data-money": "", text: usd(a.balance + (a.taken || 0) - a.start) }),
    ]),
    el("p", { text: `${why} ${stamp(a.ended)} itibarıyla bu demo yeni işlem almıyor.` }),
    pays ? el("p", {}, ["Kazancın", " ", el("b", { "data-money": "", text: cash(earned(pays)) })]) : null,
    el("div", { class: "dd-over-acts" }, [
      next ? el("button", { type: "button", class: "primary small", text: nextText(next), onclick: run("/api/demo/next", { id: a.id }) }) : null,
      a.state === "failed" ? el("button", { type: "button", class: "primary small", title: "Aynı firma, program ve boyut; ilk aşamadan", text: "Baştan başla",
        onclick: run("/api/demo/start", { firm: r.firm, program: r.program, size: a.start }) }) : null,
    ]),
  ]);
}

// nextText names the step from a passed demo to the one after it.
export const nextText = (next) => (next === "Fonlanmış" ? "Fonlanmış hesabı aç" : `${next} aşamasını başlat`);

/* ── starting and leaving ───────────────────────────────────────────── */

let dlg = null;

// openNew asks which firm's programme the new demo runs under. The trades
// already made in the free demo can be counted into it, where that began with
// the same balance. free starts the one without rules over.
export function openNew(view, after, free) {
  dlg?.remove();
  let picked = null;
  const old = view?.demos.find((d) => FREE.test(d.name) && d.state === "open" && d.trades > 0);
  const tick = el("input", { type: "checkbox", id: "dn-count" });
  const count = old && el("label", { class: "check-line", hidden: "", title: "Sırayla kurallara vurulur: hedefi tutturduğu ya da limiti aştığı yerde o deneme biter, sonraki işlemler yeni denemeye yazılır." }, [tick, el("span", {}, [
    `Serbest demomdaki ${old.trades} işlemi de bu kurallarla say`,
    el("small", { class: "dlg-note", text: "Serbest demonun yerini bunlar alır." }),
  ])]);
  const go = el("button", { type: "submit", class: "primary", disabled: "", text: "Başlat" });
  const picker = propPicker({ onPick: (p) => {
    picked = p;
    go.disabled = !p;
    if (!count) return;
    count.hidden = p?.initialBalance !== old.start;
    if (count.hidden) tick.checked = false;
  } });
  // The account being tracked is the likeliest: its programme stands chosen.
  Promise.all([api("/api/prop/account"), picker.ready]).then(([v]) => { if (v.profile && picker.untouched()) picker.set(v.profile); }).catch(() => {});
  const form = el("form", {}, [
    el("h3", { text: "Yeni demo" }),
    el("p", { class: "dlg-note", text: "Demo o firmanın limitleri, hedefi ve komisyonuyla başlar: limit aşılınca kalır, hedef tamamlanınca geçer. Son aşamadan sonra fonlanmış hesabını açarsın." }),
    picker.node, picker.note, count,
    el("div", { class: "dlg-actions" }, [
      el("button", { type: "button", class: "linkish", text: "Kuralsız, serbest demo", onclick: () => { dlg.close(); free(); } }),
      el("span", { class: "dlg-spacer" }),
      el("button", { type: "button", class: "ghost", text: "Vazgeç", onclick: () => dlg.close() }), go,
    ]),
  ]);
  form.addEventListener("submit", (ev) => {
    ev.preventDefault();
    if (!picked) return;
    go.disabled = true;
    guard(async () => {
      try {
        const res = await post(tick.checked ? "/api/demo/count" : "/api/demo/start", { firm: picked.firm, program: picked.program, phase: picked.phase, size: picked.initialBalance });
        dlg.close();
        toast(tick.checked ? `${old.trades} işlem sayıldı: ${res.passed} geçti, ${res.failed} kaldı` : `${res.name} başladı`);
        await after();
      } finally {
        go.disabled = false;
      }
    })();
  });
  dlg = el("dialog", { class: "dlg", id: "demo-new", "aria-label": "Yeni demo" }, [form]);
  dlg.addEventListener("close", () => { dlg.remove(); dlg = null; });
  document.body.append(dlg);
  dlg.showModal();
}

// leave ends a trial without a result, once asked. The server keeps one that
// has traded and drops one that never did.
export async function leave(view, after) {
  if (view.positions.length) throw new Error("Önce açık pozisyonları kapat.");
  const left = paysOf(view)?.due?.pays;
  const yes = await ask({
    title: paysOf(view) ? "Bu hesap bırakılsın mı?" : "Bu deneme bırakılsın mı?",
    text: (view.history.length ? `${view.account.name} biter ve yeniden açılmaz. İşlemleri Journal'da, kendisi Denemeler'de "bırakıldı" diye kalır.`
      : `${view.account.name} hiç işlem açılmadığı için silinir.`) + (left > 0 ? ` İçinde bekleyen ${cash(left)} payın ödenmez.` : ""),
    ok: "Bırak", danger: true,
  });
  if (!yes) return;
  await post("/api/demo/leave", { id: view.account.id });
  await after();
}
