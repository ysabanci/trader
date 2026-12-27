// The demos beside each other, and the rules one of them is held to: which is
// looked at, how far it stands from its limits and its target, what comes once
// it has ended, and a new one under a firm's programme. The server weighs every
// price (internal/demo/trial.go) whether this page is open or not.

import { $, el, refill, api, post, guard, ask, toast, money, signed, stamp, hhmm, goTo } from "./core.js";
import { propPicker } from "./proppick.js";
import { standing } from "./trialmath.js";

const usd = (v) => `${signed(Math.abs(v) < 0.005 ? 0 : v, money)} $`;
const cash = (v) => `${money(v)}\u00a0$`; // never broken before its sign
const FREE = "Demo"; // store.DemoName: the one without rules
export const ENDED = { passed: "geçti", failed: "kaldı", left: "bırakıldı" };

export const demoName = (d) => (d.name === FREE ? "Serbest demo" : d.name);

// locked says why the demo takes no trade now, "" when it does.
export function locked(view) {
  if (!view) return "";
  if (view.account.state !== "open") return `Bu demo ${ENDED[view.account.state]}; yeni işlem için yeni demo başlat`;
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
    value: String(d.id), text: [demoName(d), d.open ? `${d.open} açık` : "", ENDED[d.state]].filter(Boolean).join(" · "),
  })));
  pick.value = String(view.account.id);
  const end = $("#dd-reset"), ruled = !!view.account.rules;
  end.hidden = view.account.state !== "open";
  end.textContent = ruled ? "Bırak" : "Sıfırla";
  end.title = ruled ? "Bu denemeyi sonuçsuz bitir" : "Bakiyeyi baştan başlat";
  $("#dd-trials").textContent = `${tallyText(view) || "Denemeler"} ›`;
}

/* ── where it stands ────────────────────────────────────────────────── */

// gauge is one limit, or the target: what is left of it, a bar, and what it is
// worked out from. It is built once and written into on every tick.
function gauge(label, cls = "") {
  const word = el("i", { text: "kalan " }), sum = el("span"), left = el("span", { class: "gm-left", "data-money": "" }, [word, sum]);
  const fill = el("div", { class: "gm-fill" }), sub = el("div", { class: "gm-sub", "data-money": "" });
  let said = "";
  const node = el("div", { class: `guard-meter ${cls}` }, [
    el("div", { class: "gm-head" }, [el("span", { text: label }), left]), el("div", { class: "gm-bar" }, [fill]), sub,
  ]);
  return {
    node,
    // set writes what is left ("" once there is nothing left to do), the bar's
    // share and the notes under it.
    set(text, share, notes, tip = "", tone = "") {
      node.className = `guard-meter ${cls} ${tone}`;
      word.hidden = !text;
      if (sum.textContent !== (text || "tamam ✓")) sum.textContent = text || "tamam ✓";
      const note = notes.join("|");
      if (said !== note) { said = note; refill(sub, ...notes.map((n, i) => el("span", {}, [i ? el("i", { text: " · " }) : null, n]))); }
      left.title = tip;
      fill.style.width = `${(share * 100).toFixed(1)}%`;
    },
  };
}

const toneOf = (used) => (used >= 0.8 ? "danger" : used >= 0.5 ? "warn" : "ok");

// asks lists what the phase wants beside the profit, with how far that is.
function asks(view) {
  const r = view.account.rules, p = view.trial.progress;
  return [
    r.minTradingDays ? `işlem günü ${p.tradingDays}/${r.minTradingDays}` : "",
    r.minProfitableDays ? `kârlı gün ${p.profitableDays}/${r.minProfitableDays}` : "",
    r.bestDaySharePct && p.bestDayPct ? `en iyi gün payı ${Math.round(p.bestDayPct)}%, en çok ${r.bestDaySharePct}%` : "",
  ].filter(Boolean);
}

// highest is the best net worth of the demo since the page began to watch it: a
// limit that trails it live has gone up with it (trialmath.js).
let high = { id: 0, equity: 0 };
function highest(view, equity) {
  if (high.id !== view.account.id) high = { id: view.account.id, equity };
  high.equity = Math.max(high.equity, equity);
  return high.equity;
}

// measures is the demo against its rules with equity on it: what is left of
// each limit and of the target ("" once there is nothing left to do), the share
// of it used, what it is worked out from, and that sum in words.
export function measures(view, equity) {
  const t = view.trial, s = standing(view, equity, highest(view, equity)), out = {};
  if (s.day) out.day = {
    left: cash(Math.max(0, s.day.left)), used: s.day.used, tone: toneOf(s.day.used), floor: s.day.floor, notes: [`yenilenme ${hhmm(t.nextReset)}`],
    tip: `Kalan = net değer − günlük taban = ${money(equity)} − ${money(s.day.floor)}\nGünlük taban = gün başı ${money(t.dayStart)} − günlük limit ${money(s.day.limit)}`,
  };
  if (s.most) out.most = {
    left: cash(Math.max(0, s.most.left)), used: s.most.used, tone: toneOf(s.most.used), floor: s.most.floor, notes: [],
    tip: `Kalan = net değer − toplam taban = ${money(equity)} − ${money(s.most.floor)}`,
  };
  if (s.goal) out.goal = {
    left: s.goal.left > 0 ? cash(s.goal.left) : "", used: s.goal.done, tone: "", target: s.goal.target,
    waits: !t.progress.missing?.length && view.positions.length > 0, notes: asks(view),
    tip: `Hedef kapanan işlemlerden sayılır: ${usd(s.goal.made)} / ${money(s.goal.target)} $`,
  };
  return out;
}

let built = null; // what the box holds: {key, day, most, goal}

// paintTrial draws the demo's standing with equity on it, or its result.
// after rereads the account.
export function paintTrial(view, equity, after) {
  const box = $("#dd-trial"), a = view.account, t = view.trial;
  box.hidden = a.state === "open" && !t;
  const key = [a.id, a.state, t?.paused, t?.next, a.rules?.phase].join("|");
  const fresh = built?.key !== key;
  if (fresh) built = { key };
  if (box.hidden) { if (fresh) box.replaceChildren(); return; }
  if (a.state !== "open") { if (fresh) refill(box, result(view, after)); return; }
  const s = measures(view, equity);
  if (fresh) {
    for (const [k, label, cls] of [["day", "Günlük zarar"], ["most", "Toplam zarar"], ["goal", "Kâr hedefi", "target"]]) if (s[k]) built[k] = gauge(label, cls);
    refill(box,
      t.paused ? el("p", { class: "dd-paused", text: `Günlük zarar limiti doldu. ${stamp(t.nextReset)} itibarıyla yeniden işlem açılabilir.` }) : null,
      built.day?.node, built.most?.node, built.goal?.node,
      s.goal ? null : el("p", { class: "dd-asks", text: "Fonlanmış hesap: hedef yok, limitler geçerli." }));
  }
  if (s.day) built.day.set(s.day.left, s.day.used, [`taban ${cash(s.day.floor)}`, ...s.day.notes], s.day.tip, s.day.tone);
  if (s.most) built.most.set(s.most.left, s.most.used, [`taban ${cash(s.most.floor)}`], s.most.tip, s.most.tone);
  if (s.goal) built.goal.set(s.goal.left, s.goal.used, [s.goal.waits ? "açık pozisyon kapanınca geçer" : `hedef ${cash(s.goal.target)}`, ...s.goal.notes], s.goal.tip);
}

let starting = false; // two presses in a row start one demo

// result is what stands in the place of the limits once the demo has ended:
// how, and the step that follows.
export function result(view, after) {
  const a = view.account, r = a.rules, next = view.trial?.next;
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
    : next ? `${r.phase} tamam.` : "Son aşaması da tamam.";
  return el("div", { class: `dd-over ${a.state}` }, [
    el("div", { class: "dd-over-head" }, [
      el("b", { text: { passed: "Geçti", failed: "Kaldı", left: "Bırakıldı" }[a.state] }),
      el("span", { "data-money": "", text: usd(a.balance - a.start) }),
    ]),
    el("p", { text: `${why} ${stamp(a.ended)} itibarıyla bu demo yeni işlem almıyor.` }),
    el("div", { class: "dd-over-acts" }, [
      a.state === "passed" && next ? el("button", { type: "button", class: "primary small", text: `${next} aşamasını başlat`, onclick: run("/api/demo/next", { id: a.id }) }) : null,
      a.state === "failed" ? el("button", { type: "button", class: "primary small", title: "Aynı firma, program ve boyut; ilk aşamadan", text: "Baştan başla",
        onclick: run("/api/demo/start", { firm: r.firm, program: r.program, size: a.start }) }) : null,
    ]),
  ]);
}

/* ── starting and leaving ───────────────────────────────────────────── */

let dlg = null;

// openNew asks which firm's programme the new demo runs under. The trades
// already made in the free demo can be counted into it, where that began with
// the same balance. free starts the one without rules over.
export function openNew(view, after, free) {
  dlg?.remove();
  let picked = null;
  const old = view?.demos.find((d) => d.name === FREE && d.state === "open" && d.trades > 0);
  const tick = el("input", { type: "checkbox", id: "dn-count" });
  const count = old && el("label", { class: "check-line", hidden: "" }, [tick, el("span", {}, [
    `Serbest demomdaki ${old.trades} işlemi de bu kurallarla say`,
    el("small", { class: "dlg-note", text: "Sırayla kurallara vurulur: hedefi tutturduğu ya da limiti aştığı yerde o deneme biter, sonraki işlemler yeni denemeye yazılır. Serbest demonun yerini bunlar alır." }),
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
    el("p", { class: "dlg-note", text: "Firmanı, programını ve boyutunu seç. Demo o firmanın limitleri, hedefi ve komisyonuyla başlar: limit aşılınca kalır, hedef tamamlanınca geçer. Açık demoların da sürer." }),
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
  const yes = await ask({
    title: "Bu deneme bırakılsın mı?",
    text: view.history.length ? `${view.account.name} biter ve yeniden açılmaz. İşlemleri Journal'da, kendisi Denemeler'de "bırakıldı" diye kalır.`
      : `${view.account.name} hiç işlem açılmadığı için silinir.`,
    ok: "Bırak", danger: true,
  });
  if (!yes) return;
  await post("/api/demo/leave", { id: view.account.id });
  await after();
}
