// The Journal's Denemeler page: every evaluation run on the demo, and what
// they say together — which firm's were passed, what was done differently in
// the ones that failed, which limit they broke, what they would have cost and
// what the funded ones paid. A demo is one phase, so one row here is one phase
// tried. The sums are trialmath.js's; the free demo is held to nothing and is not
// here.

import { $, el, refill, api, post, del, ask, guard, toast, money, num0, signed, day, ticker, meterBar, nearness } from "./core.js";
import { openDemo, showDemo } from "./demo.js";
import { nextText } from "./demotrials.js";
import { isPhone } from "./sidebar.js";
import { costOfAll, byFirm, habits, apart, whyFailed, linePoints, passedOf, failedOf, earned, ENOUGH } from "./trialmath.js";
const usd = (v) => `${signed(Math.abs(v) < 0.005 ? 0 : v, money)} $`;
const tone = (v) => (v > 0.005 ? "pos" : v < -0.005 ? "neg" : "");
const share = (v, digits = 0) => (v === null ? "—" : `${(v * 100).toFixed(digits)}%`);
const cash = (v) => `${money(v)} $`;
const STATE = { open: ["", "sürüyor"], passed: ["pos", "geçti"], failed: ["bad", "kaldı"], left: ["", "bırakıldı"] };
const SIGN = { EUR: "€", USD: "$", GBP: "£" };
const whole = (v) => money(v).replace(/\.00$/, "");
const costText = (sums) => (sums.length ? sums.map(([cur, v]) => `${whole(v)} ${SIGN[cur] || cur}`).join(" + ") : "—");

let rows = null, again = null; // again reads the page that is open once more
// renderTrials draws the page into body from what was last read, then reads it
// again. stays says whether the page is still the one open by then; toJournal
// opens the Journal on one demo's trades.
export async function renderTrials(body, stays, toJournal) {
  again = () => (stays() ? renderTrials(body, stays, toJournal) : null);
  if (rows) paint(body, toJournal);
  else refill(body, el("div", { class: "skel-list" }, [el("div", { class: "skel head" }), ...Array.from({ length: 5 }, () => el("div", { class: "skel row" }))]));
  rows = await api("/api/demo/trials");
  if (stays()) paint(body, toJournal);
}

function paint(body, toJournal) {
  if (!rows.length) {
    refill(body, el("div", { class: "bk-blank" }, [
      el("p", { text: "Henüz deneme yok." }),
      el("button", { type: "button", class: "primary small", text: "Yeni demo başlat", onclick: () => { openDemo(); setTimeout(() => $("#dd-new").click(), 120); } }),
    ]));
    return;
  }
  const of = (state) => rows.filter((t) => t.state === state);
  const passed = passedOf(rows), failed = failedOf(rows), open = of("open"), over = passed.length + failed.length;
  const funded = rows.filter((t) => t.pays), paid = funded.reduce((n, t) => n + t.pays.paid, 0);
  const why = whyFailed(rows), cost = costOfAll(rows);
  refill(body,
    el("div", { class: "bk-kpis", id: "tr-kpis" }, [
      tile("Geçen", String(passed.length), over ? `${over} biten denemeden${over >= 5 ? ` · ${share(passed.length / over)}` : ""}` : "henüz biten yok"),
      tile("Kalan", String(failed.length), [why.daily ? `${why.daily} günlük` : "", why.max ? `${why.max} toplam` : ""].filter(Boolean).join(", ") + (why.n ? " limitten" : "")),
      tile("Süren", String(open.length), of("left").length ? `${of("left").length} bırakıldı` : ""),
      tile("Gerçekte ödeyeceğin", costText(cost.sums), `liste fiyatı${cost.unknown ? ` · ${cost.unknown} denemenin fiyatı bilinmiyor` : ""}`,
        "Bu denemeleri firmalardan alsaydın ödeyeceğin toplam; indirimler hariç. Aylık ücret alan firmada başlayan her ay ayrı sayılır. Sıradaki aşamalar için ayrıca ücret alınmaz."),
      funded.length ? tile("Fonlanmıştan kazancın", cash(funded.reduce((n, t) => n + earned(t.pays), 0)), `eline geçen ${cash(paid)}`,
        "Fonlanmış hesapların kârından firma kurallarıyla sana düşen: alınan ödemeler ve hesapta bekleyen payın. Journal › İstatistik'te hesap hesap yazar.") : null,
    ].filter(Boolean)),
    el("div", { class: "bk-stats" }, [firmCard(), over ? sidesCard(habits(passed), habits(failed)) : null, why.n ? whyCard(why) : null].filter(Boolean)),
    el("section", { class: "bk-card tr-all" }, [el("h3", { text: "Bütün denemeler" }), el("div", { class: "tr-list" }, rows.map((t) => rowOf(t, why, toJournal)))]),
  );
}

function tile(label, value, sub = "", tip = "") {
  const cash = /[$€£]/.test(value);
  return el("div", { class: "bk-kpi" }, [el("span", { text: label }), el("b", { text: value, title: tip || null, "data-money": cash ? "" : null }), sub ? el("small", { text: sub }) : null]);
}

function table(head, lines) {
  return el("table", { class: "bk-cut" }, [
    el("thead", {}, [el("tr", {}, head.map((h, i) => el("th", { class: i ? "r" : null, text: h })))]),
    el("tbody", {}, lines),
  ]);
}

function firmCard() {
  return el("section", { class: "bk-card", id: "tr-firms" }, [
    el("h3", { text: "Firma bazında" }),
    table(["Firma", "Geçen", "Kalan", "Süren", "K/Z", "Ücret"], byFirm(rows).map((f) => el("tr", {}, [
      el("td", { text: f.firm }), el("td", { class: "r", text: String(f.passed) }), el("td", { class: "r", text: String(f.failed) }), el("td", { class: "r", text: String(f.open) }),
      el("td", { class: `r ${tone(f.pnl)}`, "data-money": "", text: `${signed(Math.round(f.pnl), num0)} $` }),
      el("td", { class: "r", "data-money": "", text: costText(costOfAll(f.rows).sums) }),
    ]))),
  ]);
}

// sidesCard sets the habits of the passed beside those of the failed, and says
// in words where they stand apart, once there is enough on both sides.
function sidesCard(p, f) {
  const n1 = (v) => (v === null ? "—" : v.toFixed(1)), risk = (v) => (v === null ? "—" : `${v.toFixed(2)}%`);
  const line = (label, of, tip) => el("tr", {}, [el("td", { text: label, title: tip }), el("td", { class: "r", text: of(p) }), el("td", { class: "r", text: of(f) })]);
  const gaps = apart(p, f);
  const say = {
    risk: `Kaldıklarında işlem başına ${risk(f.risk)} risk almışsın, geçtiklerinde ${risk(p.risk)}.`,
    perDay: `Kaldıklarında günde ${n1(f.perDay)} işlem açmışsın, geçtiklerinde ${n1(p.perDay)}.`,
    noStop: `Kaldıklarında işlemlerin ${share(f.noStop)} kadarı stopsuz, geçtiklerinde ${share(p.noStop)}.`,
  };
  const words = (gaps || []).map((k) => say[k]).join(" ");
  return el("section", { class: "bk-card", id: "tr-sides" }, [
    el("h3", { text: "Geçenler ve kalanlar", title: gaps ? null : `Kıyas için iki taraftan da en az ${ENOUGH} biten deneme gerekir; şimdiki fark şans olabilir.` }),
    table(["", `Geçen (${p.n})`, `Kalan (${f.n})`], [
      line("İşlem başına risk", (x) => risk(x.risk), "Stoplu işlemlerde giriş ile stop arası, hesabın yüzdesi olarak"),
      line("Günde işlem", (x) => n1(x.perDay), "İşlem sayısı ÷ işlem yapılan gün"),
      line("Kazanma oranı", (x) => share(x.winRate), "Kârla kapanan işlemler ÷ bütün işlemler"),
      line("Stopsuz işlem", (x) => share(x.noStop), "Kapanırken stopu olmayan işlemler"),
      line("İşlem günü", (x) => n1(x.days), "Deneme başına, işlem yapılan gün"),
    ]),
    words ? el("p", { class: "tr-say", text: words }) : null,
  ]);
}

function whyCard(why) {
  const line = (k, v, tip = "") => el("div", { class: "bk-kv" }, [el("span", { text: k, title: tip || null }), el("b", { text: v })]);
  const [first] = why.symbols;
  return el("section", { class: "bk-card", id: "tr-why" }, [
    el("h3", { text: "Neden kaldın" }),
    line("Günlük zarar limiti", String(why.daily)), line("Toplam zarar limiti", String(why.max)),
    line("Limitin yarısını tek işlem götürdü", `${why.single} / ${why.n}`, "Kalan denemelerde en büyük tek zararın, dolan limitteki payı yarıya ulaşanlar"),
    first ? line("En ağır zararın sembolü", `${ticker(first[0])}${why.n > 1 ? ` (${first[1]} / ${why.n})` : ""}`) : null,
  ]);
}

// drop deletes a trial that has ended, once asked: its trades go with it, so that
// nothing adds them up any more.
async function drop(t) {
  const yes = await ask({
    title: `${t.name} silinsin mi?`,
    text: t.trades ? `${t.trades} işlemi ve notlarıyla birlikte Denemeler'den, Journal'dan ve Pano'dan kalkar. Geri alınamaz.` : "Denemeler'den ve Pano'dan kalkar. Geri alınamaz.",
    ok: "Sil", danger: true,
  });
  if (!yes) return;
  await del(`/api/demo/trials/${t.id}`);
  rows = rows.filter((x) => x.id !== t.id);
  document.dispatchEvent(new Event("journal-changed")); // the chart's trade arrows
  toast(`${t.name} silindi`);
  await again();
}

// goOn opens what a passed one goes on with: its next phase, or the funded account.
let opening = false; // two presses in a row open one
const goOn = (t) => guard(async () => {
  if (opening) return;
  opening = true;
  try {
    toast(`${(await post("/api/demo/next", { id: t.id })).name} başladı`);
    await again();
  } finally {
    opening = false;
  }
});

/* ── one trial ──────────────────────────────────────────────────────── */

const NS = "http://www.w3.org/2000/svg";
const W = 120, H = 34;

// lineOf is how the profit went, trade by trade. The box is the phase itself:
// its top edge the target, its bottom one the overall limit, so the rows can be
// held against each other. The figures it is drawn from stand beside it.
function lineOf(t) {
  const { points, zero } = linePoints(t, W, H), node = (tag, attrs) => {
    const n = document.createElementNS(NS, tag);
    for (const [k, v] of Object.entries(attrs)) n.setAttribute(k, String(v));
    return n;
  };
  const pic = node("svg", { viewBox: `-2 -4 ${W + 8} ${H + 8}`, class: "tr-line", role: "img", "aria-label": `Kâr ve zararın gidişi, sonunda ${usd(t.pnl)}` });
  const [x, y] = points.at(-1);
  pic.append(
    node("path", { class: "edge", d: `M0 0H${W}M0 ${H}H${W}` }), node("path", { class: "zero", d: `M0 ${zero.toFixed(1)}H${W}` }),
    node("polyline", { points: points.map((p) => p.map((v) => v.toFixed(1)).join(",")).join(" ") }), node("circle", { cx: x.toFixed(1), cy: y.toFixed(1), r: 3 }),
  );
  return el("span", { class: "tr-pic", title: `Üst kenar hedef${t.target ? ` (${whole(t.target)} $)` : " (yok)"}, alt kenar toplam limit (${whole(t.maxLimit || 0)} $), kesik çizgi başlangıç` }, [pic]);
}

function rowOf(t, why, toJournal) {
  const [chip, word] = t.pays && t.state === "failed" ? ["", "kapandı"] : STATE[t.state], from = day(t.created), to = t.ended ? day(t.ended) : "";
  const fact = (said) => el("span", {}, [el("b", { text: said.split(" ", 1)[0] }), said.slice(said.indexOf(" "))]); // "4 işlem", the figure first
  // used is how much of a limit was gone at the hardest moment.
  const used = (name, share, full) => {
    const v = full ? 1 : Math.min(1, share || 0);
    return el("span", { class: `tr-use ${full ? "breach" : nearness(1 - v)}`, title: "En zorlandığı anda limitin ne kadarı gitmişti" },
      [el("span", { text: name }), meterBar(v), el("b", { text: full ? "doldu" : `${Math.round(v * 100)}%` })]);
  };
  const failed = t.state === "failed", loss = failed && t.loss;
  return el("div", { class: "tr-row", "data-id": String(t.id) }, [
    el("div", { class: "tr-what" }, [
      el("div", { class: "tr-name" }, [el("b", { text: t.name }), el("span", { class: `bk-flag ${chip}`, text: word }), el("small", { text: `${from}${to && to !== from ? ` – ${to}` : ""}` })]),
      el("div", { class: "tr-facts" }, t.trades ? [
        fact(`${t.trades} işlem`), fact(`${t.tradingDays} işlem günü`), t.pays?.list.length ? fact(`${t.pays.list.length} ödeme`) : null,
        t.pays ? el("span", { "data-money": "" }, ["kazancın", " ", el("b", { text: cash(earned(t.pays)) })]) : null,
        loss ? el("span", { "data-money": "", title: `Dolan limitin ${Math.round((why.share(t) || 0) * 100)}% kadarı` }, ["en ağır zarar", " ", el("b", { text: `${ticker(loss.symbol)} ${usd(loss.pnl)}` })]) : null,
      ] : [el("span", { text: "işlem yok" })]),
      t.trades ? el("div", { class: "tr-used" }, [used("Günlük limit", t.worstDay, failed && t.reason === "daily"), used("Toplam limit", t.worstMax, failed && t.reason !== "daily")]) : null,
    ]),
    lineOf(t),
    el("div", { class: "tr-end" }, [
      el("b", { class: `dir ${tone(t.pnl)}`, "data-money": "", text: usd(t.pnl) }),
      el("div", { class: "tr-acts" }, t.state === "open"
        ? [el("button", { type: "button", class: "ghost small", text: isPhone() ? "Pozisyonlar" : "Grafikte aç", onclick: async () => { await showDemo(t.id); openDemo(); } })]
        : [t.next ? el("button", { type: "button", class: "primary small tr-next", text: nextText(t.next), onclick: goOn(t) }) : null,
          t.trades ? el("button", { type: "button", class: "ghost small", text: "İşlemleri", title: "Bu denemenin işlemlerini Journal'da göster", onclick: () => toJournal(t.name) }) : null,
          el("button", { type: "button", class: "ghost small danger tr-del", text: "Sil", title: "Denemeyi işlemleriyle birlikte sil", onclick: guard(() => drop(t)) })]),
    ]),
  ]);
}
