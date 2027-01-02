// deno run --allow-read web/tests/bookmath_test.js
//
// The Journal page's grey columns against the trader's workbook: its sample
// row (XAUUSD short, risk 10 $, K/Z 9.4 $ → 0.94R, Win) and a short series
// for the running figures.
import { rows, perf, account, breakdown, trParts, fromTR, planRR, resultR, moveR, overnightOf, dayTotals, monthGrid, monthTotals, equityDays, totalDays, accountBook, latestAccount, ended } from "../bookmath.js";

let failed = 0;
const check = (name, ok, detail = "") => {
  if (!ok) { failed++; console.log(`✗ ${name} ${detail}`); }
};
const near = (a, b, eps = 1e-9) => a !== null && Math.abs(a - b) < eps;

const settings = { startBalance: 10000, riskTarget: 0.01, dailyLimit: 0.05, maxDrawdown: 0.1, profitTarget: 0.08, breakevenR: 0.1 };

// The workbook's sample row: 14 Oct 2026, 15:05 TR.
const sample = {
  id: 1, symbol: "XAUUSD", side: "short", entryTime: fromTR("2026-10-14", "15:05"),
  entryPrice: 3718.5, stopPrice: 3723.5, targetPrice: 3708.5, exitPrice: 3713.5, exitTime: fromTR("2026-10-14", "16:00"),
  pnl: 9.4, riskUsd: 10, sessionTag: "NY AM KZ", rulesOk: "Evet",
};
const tr = trParts(sample.entryTime);
check("TR tarihi ve günü", tr.date === "2026-10-14" && tr.time === "15:05" && tr.day === "Çar", JSON.stringify(tr));
check("plan R:R 2", near(planRR(sample), 2));
check("sonuç R = K/Z ÷ risk", near(resultR(sample), 0.94));
check("fiyattan R (K/Z yokken)", near(resultR({ ...sample, pnl: null }), 1));
// Excursions in R against the opening stop (short: entry 3718.5, stop 3723.5, 5 = 1R).
check("short MAE −0.6R", near(moveR(sample, 3721.5), -0.6));
check("short MFE +2R", near(moveR(sample, 3708.5), 2));
check("long MFE +1.5R", near(moveR({ entryPrice: 100, stopPrice: 98 }, 103), 1.5));
check("fiyat ya da stop yoksa boş", moveR(sample, 0) === null && moveR({ ...sample, stopPrice: 0 }, 3710) === null);
const ex = rows([{ ...sample, maePrice: 3721.5, mfePrice: 3708.5 }], settings)[0];
check("satırda mae/mfe", near(ex.mae, -0.6) && near(ex.mfe, 2), JSON.stringify([ex.mae, ex.mfe]));
check("aynı gün kapanan gece taşınmadı", overnightOf(sample) === "Hayır");
check("ertesi gün kapanan gece taşındı", overnightOf({ ...sample, exitTime: fromTR("2026-10-15", "09:00") }) === "Evet");

const one = rows([sample], settings)[0];
check("Win", one.result === "Win");
check("risk % önceki bakiyeye göre", near(one.riskPct, 0.001));
check("bakiye", near(one.balance, 10009.4));

// A series: win, loss, loss, BE on two days; then a big loss on day three.
const t = (id, date, time, pnl, risk = 100) => ({ id, symbol: "EURUSD", side: "long", entryTime: fromTR(date, time), pnl, riskUsd: risk, rulesOk: id === 3 ? "Hayır" : "Evet" });
const series = [
  t(2, "2026-10-20", "10:00", -100), t(1, "2026-10-20", "09:30", 200),
  t(3, "2026-10-21", "16:00", -100), t(4, "2026-10-21", "17:00", 5),
  t(5, "2026-10-22", "10:00", -600, 300),
];
const rs = rows(series, settings);
check("tarih sırasına dizilir", rs.map((x) => x.t.id).join() === "1,2,3,4,5", rs.map((x) => x.t.id).join());
check("sonuçlar", rs.map((x) => x.result).join() === "Win,Loss,Loss,BE,Loss", rs.map((x) => x.result).join());
check("kayıp serisi BE'de sıfırlanır", rs.map((x) => x.lossRun).join() === "0,1,2,0,1", rs.map((x) => x.lossRun).join());
check("günlük K/Z", near(rs[0].dailyPnl, 100) && near(rs[2].dailyPnl, -95) && near(rs[4].dailyPnl, -600));
// Peak 10200 after the first; 9405 at the end: 9405/10200 − 1.
check("zirveden düşüş", near(rs[4].dd, 9405 / 10200 - 1), String(rs[4].dd));

// The balance chart's days: one per trading day, the balance it closed on,
// its K/Z and its worst drawdown (day one dips to 10100/10200 after its loss).
const ed = equityDays(rs);
check("bakiye grafiği: 3 işlem günü", ed.length === 3 && ed.map((d) => d.n).join() === "2,2,1", JSON.stringify(ed.map((d) => d.n)));
check("gün sonu bakiyesi ve K/Z", near(ed[0].balance, 10100) && near(ed[0].pnl, 100) && near(ed[1].pnl, -95) && near(ed[2].balance, 9405));
check("günün en kötü drawdown'ı", near(ed[0].dd, 10100 / 10200 - 1) && near(ed[2].dd, 9405 / 10200 - 1), JSON.stringify(ed.map((d) => d.dd)));
const noPnl = equityDays(rows([{ ...series[0], pnl: null }], settings));
check("K/Z'siz gün boş K/Z taşır", noPnl.length === 1 && noPnl[0].pnl === null);

// The account a balance is drawn for: the journal trade entered last, the
// backtest book and trades with no account left out.
check("son hesap", latestAccount([
  { account: "Demo", entryTime: fromTR("2026-11-02", "10:00") },
  { account: "Challenge", entryTime: fromTR("2026-11-05", "10:00") },
  { account: "", entryTime: fromTR("2026-11-09", "10:00") },
  { account: "BT", book: "backtest", entryTime: fromTR("2026-11-10", "10:00") },
]) === "Challenge");
check("hesap yoksa boş", latestAccount([]) === null);

const p = perf(rs);
check("win rate (BE hariç)", near(p.winRate, 0.25), String(p.winRate));
check("beklenti", near(p.expectancy, (2 - 1 - 1 + 0.05 - 2) / 5), String(p.expectancy));
check("profit factor", near(p.pf, 2.05 / 4), String(p.pf));
check("maks ardışık kayıp", p.maxLossRun === 2);
check("kurallara uyunca / bozunca", near(p.winRateRuled, 1 / 3) && near(p.winRateBroke, 0));

const a = account(rs, settings);
check("bakiye ve getiri", near(a.balance, 9405) && near(a.ret, -0.0595));
check("en kötü gün ve günlük limit", near(a.worstDay, -600) && near(a.dailyLimit, 500));
check("günlük limit aşıldı", a.status === "Günlük limit aşıldı", a.status);
// 100 $ on ~10,000 is 1%, inside the 1.05% tolerance; 300 $ on 10,005 is not.
check("risk hedefini aşan", a.overRisk === 1, String(a.overRisk));

const by = breakdown(rs, (x) => x.day);
check("gün bazında", by.length === 3 && by.find((g) => g.name === "Sal")?.n === 2, JSON.stringify(by));

// The calendar: November 2026 starts on a Sunday, so its first week runs
// from Monday 26 October; two trades on the 3rd, one on the 4th.
{
  const t = (id, date, time, pnl, risk, extra = {}) => ({ id, symbol: "BTCUSDT", side: "long", entryTime: fromTR(date, time), entryPrice: 100, stopPrice: 99, pnl, riskUsd: risk, ...extra });
  const rs = rows([
    t(1, "2026-11-03", "10:00", 20, 10), t(2, "2026-11-03", "15:00", -10, 10, { rulesOk: "Hayır" }),
    t(3, "2026-11-04", "11:00", 30, 10, { lesson: "sabırlı" }), t(4, "2026-10-30", "11:00", 5, 10),
  ], settings);
  const days = dayTotals(rs);
  const d3 = days.get("2026-11-03");
  check("gün toplamı: K/Z, R, işlem, kazanç/kayıp, kural", d3.pnl === 10 && near(d3.r, 1) && d3.n === 2 && d3.wins === 1 && d3.losses === 1 && d3.broke && !d3.noted, JSON.stringify(d3));
  check("gün sonu bakiye (30 Ekim'in +5'i dahil)", d3.balance === 10015, String(d3.balance));
  check("ders yazılan gün işaretli", days.get("2026-11-04").noted);
  const weeks = monthGrid("2026-11", days);
  check("Kasım 2026: 6 hafta, ilk hücre 26 Ekim Pzt", weeks.length === 6 && weeks[0].cells[0].date === "2026-10-26" && !weeks[0].cells[0].inMonth, JSON.stringify(weeks[0].cells[0]));
  check("1 Kasım Pazar, ilk haftanın son günü", weeks[0].cells[6].date === "2026-11-01" && weeks[0].cells[6].weekend && weeks[0].cells[6].inMonth);
  check("ayın dışındaki gün haftaya sayılmaz", weeks[0].pnl === null && weeks[0].n === 0, JSON.stringify(weeks[0]));
  check("hafta toplamı", weeks[1].pnl === 40 && near(weeks[1].r, 4) && weeks[1].n === 3, JSON.stringify({ pnl: weeks[1].pnl, r: weeks[1].r, n: weeks[1].n }));
  check("Şubat 2027 dört haftaya sığar (Pzt başlar)", monthGrid("2027-02", new Map()).length === 4);
  const m = monthTotals("2026-11", days);
  check("ay toplamı: K/Z, işlem, en iyi/kötü gün, win rate", m.pnl === 40 && m.n === 3 && m.best.date === "2026-11-04" && m.worst.date === "2026-11-03" && near(m.winRate, 2 / 3) && m.tradingDays === 2, JSON.stringify({ ...m, best: m.best?.date, worst: m.worst?.date }));
}

// A demo journal: positions closed without a stop have a K/Z but no R, and
// are neither open nor left out of the money (ux-rapor 1.1: +20,039 $ beside
// a 0% win rate, and the calendar's ● open on closed trades).
{
  const t = (id, time, extra) => ({ id, symbol: "BTCUSDT", side: "long", entryTime: fromTR("2026-12-10", time), entryPrice: 100, account: "Demo", ...extra });
  const trades = [
    t(1, "10:00", { outcome: "manual", exitPrice: 160, pnl: 6000, riskUsd: null, stopPrice: 0 }),
    t(2, "11:00", { outcome: "stop", exitPrice: 99, pnl: -100, riskUsd: 100, stopPrice: 99 }),
    t(3, "12:00", { outcome: "open", pnl: null, riskUsd: 100, stopPrice: 99 }),
    t(4, "13:00", { outcome: "", pnl: -16500, riskUsd: null, stopPrice: 0 }), // imported: a K/Z, no exit
  ];
  const rs = rows(trades, settings);
  const d = dayTotals(rs).get("2026-12-10");
  check("açık ve R'siz ayrı sayılır", d.open === 1 && d.noR === 2 && d.losses === 1 && d.n === 4, JSON.stringify(d));
  const m = monthTotals("2026-12", dayTotals(rs));
  check("ay toplamı açık ve R'sizi taşır", m.open === 1 && m.noR === 2, JSON.stringify({ open: m.open, noR: m.noR }));
  const p = perf(rs);
  check("perf: R'li 1, R'siz 2 (açık sayılmaz)", p.n === 1 && p.noR === 2, JSON.stringify({ n: p.n, noR: p.noR }));
  // 10,000 + 6,000 − 100 − 16,500 = −600: the start is too small for these trades.
  const small = account(rs, settings);
  check("bakiye sıfırın altında: başlangıç küçük", small.belowZero && small.maxDD < -1, JSON.stringify({ belowZero: small.belowZero, dd: small.maxDD }));
  const big = account(rows(trades, settings, 100000), settings, 100000);
  check("demo'nun kendi başlangıcıyla gerçek drawdown", !big.belowZero && big.maxDD > -0.2 && big.maxDD < 0, JSON.stringify({ belowZero: big.belowZero, dd: big.maxDD }));
}

// Two demos and a real account side by side: the total runs from nothing, and
// each has its tab, the one just started first.
{
  const t = (id, account, day, pnl, more = {}) => ({ id, account, symbol: "X", side: "long", entryTime: fromTR(day, "10:00"), exitTime: fromTR(day, "11:00"), entryPrice: 100, pnl, ...more });
  const list = [t(1, "A", "2026-12-01", 100), t(2, "B", "2026-12-02", -300), t(3, "A", "2026-12-03", 50), t(4, "", "2026-12-04", 10), t(5, "C", "2026-12-05", 5, { book: "backtest" })];
  const days = totalDays(rows(list.filter((x) => x.book !== "backtest"), settings, 10000));
  check("toplam sıfırdan başlar, düşüş para cinsinden", days.map((d) => d.balance).join() === "100,-200,-150,-140" && days.map((d) => d.dd).join() === "0,-300,-250,-240", JSON.stringify(days));
  const tabs = accountBook(list, { "Yeni": { state: "open", maxLimit: 150 }, Demo: { state: "open" }, B: { state: "failed", maxLimit: 150 } });
  check("her hesabın sekmesi, son işlem yapılan önde", tabs.map((a) => `${a.name}:${a.n}:${a.pnl}:${a.state}`).join(" ") === "Yeni:0:null:open A:2:150: B:1:-300:failed", JSON.stringify(tabs));
  const none = account(rows([list[0]], settings, 10000), { ...settings, dailyLimit: 0, maxDrawdown: 0, profitTarget: 0 }, 10000);
  check("limiti ve hedefi olmayan hesap yalnız sürer", none.status === "Devam", none.status);
}

// What is over, the last to end first: one held overnight ends the day it closed.
{
  const at = (d, h) => `2026-12-${d}T${h}:00:00Z`, none = "0001-01-01T00:00:00Z";
  const list = [
    { id: 1, entryTime: at(30, 18), exitTime: at(30, 22), outcome: "manual", pnl: 256 },
    { id: 2, entryTime: at(29, 9), exitTime: at(29, 10), outcome: "stop", pnl: -5 },
    { id: 3, entryTime: at(30, 20), exitTime: at(30, 21), outcome: "manual", pnl: -14 },
    { id: 4, entryTime: at(30, 23), exitTime: none, outcome: "open", pnl: 0 },
    { id: 5, entryTime: at(30, 12), exitTime: none, outcome: "", pnl: 20 },
    { id: 6, entryTime: at(31, 1), exitTime: at(31, 2), outcome: "stop", pnl: 1, book: "backtest" },
  ];
  check("bitenler: son kapanan önce, açık ve backtest dışarıda", ended(list).map((x) => x.t.id).join() === "1,3,5,2", ended(list).map((x) => x.t.id).join());
  check("çıkış saati yazılmamış işlem girişinde durur", ended(list)[2].end === Date.parse(at(30, 12)));
  check("işlem yokken boş", ended(undefined).length === 0);
}

// A trade moves the balance when it ends and counts on that day; a demo's money with
// no trade here to show for it (deleted, or a part taken) is in the sums and nowhere else.
{
  const at = (day, time) => fromTR(`2026-12-${day}`, time), never = "0001-01-01T00:00:00Z";
  const t = (id, from, to, pnl, more = {}) => ({ id, account: "D", symbol: "X", side: "long", entryTime: from, exitTime: to, entryPrice: 100, stopPrice: 99, pnl, riskUsd: 100, outcome: "manual", source: "demo", ...more });
  const list = [
    t(1, at(28, "09:00"), at(30, "01:00"), -500), // held over two midnights
    t(2, at(28, "10:00"), at(28, "12:00"), 1000),
    t(3, at(29, "23:00"), at(29, "23:30"), 200), // put on while the first was open
    t(4, at(30, "10:00"), never, null, { outcome: "open" }),
    t(0, at(29, "08:00"), at(29, "09:00"), -50, { gone: "deleted" }),
    t(0, at(30, "09:00"), at(30, "11:00"), 30, { gone: "part", outcome: "open" }),
  ];
  const rs = rows(list, settings, 10000), of = (id) => rs.find((x) => x.t.id === id);
  check("bakiye bitiş sırasıyla yürür", rs.map((x) => x.balance).join() === "11000,10950,11150,10650,10650,10680", rs.map((x) => x.balance).join());
  check("işlem kapandığı güne sayılır, girişi yazılı kalır", of(1).on === "2026-12-30" && of(1).date === "2026-12-28" && of(1).day === "Pzt" && of(4).on === "2026-12-30", JSON.stringify([of(1), of(4)].map((x) => [x.on, x.date, x.day])));
  check("risk %, giriş anında biten işlemlerin bakiyesine göre", near(of(1).riskPct, 100 / 10000) && near(of(2).riskPct, 100 / 10000) && near(of(3).riskPct, 100 / 10950) && near(of(4).riskPct, 100 / 10650), rs.map((x) => x.riskPct).join());
  const days = dayTotals(rs), d29 = days.get("2026-12-29"), d30 = days.get("2026-12-30");
  check("silinen ve alınan kısım güne yalnız parasıyla girer", d29.n === 1 && d29.pnl === 150 && d29.balance === 11150 && d30.n === 2 && d30.open === 1 && d30.pnl === -470 && d30.noR === 0, JSON.stringify([d29, d30]));
  const months = monthTotals("2026-12", days), chart = equityDays(rs), tab = accountBook(list, { D: { state: "open" } })[0];
  check("günler, ay, grafik ve sekme demonun bakiyesine eşit", [[...days.values()].reduce((n, d) => n + d.pnl, 0), months.pnl, chart.reduce((n, d) => n + d.pnl, 0), tab.pnl].every((v) => v === 680) && chart.at(-1).balance === 10680 && rs.at(-1).balance === 10680, JSON.stringify([months, chart, tab]));
  check("sayılar yalnız duran işlemlerin", months.n === 4 && tab.n === 4 && chart.map((d) => d.n).join() === "1,1,2" && perf(rs).n === 3 && perf(rs).noR === 0 && perf([]).totalR === null && ended(list).map((x) => x.t.id).join() === "1,3,2", JSON.stringify([months.n, tab.n, perf(rs)]));

  const book = { state: "failed", reason: "daily", maxLimit: 1000, dayLimit: 500, target: 800, floor: 9000 }, ask = (b) => account(rs, settings, 10000, b);
  check("demonun sonucu demonun kendisinden", ask(book).status === "Günlük limit aşıldı" && ask({ ...book, reason: "max" }).status === "Drawdown limiti aşıldı" && ask({ ...book, state: "passed" }).status === "Kâr hedefi tamam" && ask({ ...book, state: "left" }).status === "Bırakıldı" && ask({ ...book, state: "open" }).status === "Devam");
  check("limite kalan, demonun tabanından", near(ask(book).toDDLimit, 0.168) && near(ask(book).worstDay, -470), JSON.stringify(ask(book)));
  check("K/Z'si olmayan gün en kötü gün değildir", account(rows([t(9, at(20, "10:00"), never, null, { outcome: "open" }), t(8, at(21, "10:00"), at(21, "11:00"), 40)], settings, 10000), settings, 10000).worstDay === 40);

  const other = t(7, at(29, "12:00"), at(29, "13:00"), 5, { account: "E" });
  check("son hesap, işlemi en son biten", latestAccount([...list, other]) === "D" && accountBook([...list, other]).map((a) => a.name).join() === "D,E", accountBook([...list, other]).map((a) => a.name).join());
  check("istenen demo, Journal'da işlemi kalmasa da sekmesiyle durur", accountBook([other], { Boş: { state: "failed", maxLimit: 1 } }, "Boş").map((a) => `${a.name}:${a.n}`).join() === "Boş:0,E:1" && accountBook([other], { Boş: { state: "failed", maxLimit: 1 } }).length === 1);
}

// A funded account's payout lowers the balance and is no loss: it makes no day, no result
// and no drawdown of its own, and what was made stays made.
{
  const at = (day, time) => fromTR(`2026-12-${day}`, time);
  const t = (id, when, pnl) => ({ id, account: "F", symbol: "X", side: "long", entryTime: when, exitTime: when, entryPrice: 100, stopPrice: 99, pnl, riskUsd: 100, outcome: "manual", source: "demo" });
  const paid = (when, taken) => ({ id: 0, account: "F", gone: "payout", taken, entryTime: when, exitTime: when, outcome: "manual", source: "demo" });
  const list = [t(1, at(28, "12:00"), 1000), paid(at(29, "09:00"), 800), t(2, at(30, "12:00"), -102), paid(at(30, "15:00"), 48)];
  const rs = rows(list, settings, 10000);
  check("ödeme bakiyeyi düşürür, yapılanı düşürmez", rs.map((x) => x.balance).join() === "11000,10200,10098,10050" && rs.map((x) => x.made).join() === "1000,1000,898,898", rs.map((x) => [x.balance, x.made]).join(" "));
  check("ödeme drawdown değildir", rs[1].dd === 0 && near(rs[2].dd, -0.01) && near(rs[3].dd, 10050 / 10152 - 1), rs.map((x) => x.dd).join());
  const days = dayTotals(rs), chart = equityDays(rs), both = totalDays(rs), a = account(rs, settings, 10000), tab = accountBook(list, { F: { state: "open" } })[0];
  check("ödemenin kendi günü yok, günün sonundaki bakiye ondan sonraki", [...days.keys()].join() === "2026-12-28,2026-12-30" && days.get("2026-12-30").balance === 10050 && days.get("2026-12-30").pnl === -102 && days.get("2026-12-30").n === 1, JSON.stringify([...days.values()]));
  check("grafikte ödeme günü: bakiye iner, gün K/Z'siz", chart.map((d) => `${d.date.slice(8)}:${d.balance}:${d.pnl}:${d.taken}`).join() === "28:11000:1000:0,29:10200:null:800,30:10050:-102:48", JSON.stringify(chart));
  check("hesaplar birlikte: yalnız yapılan", both.map((d) => `${d.date.slice(8)}:${d.balance}:${d.dd}`).join() === "28:1000:0,30:898:-102", JSON.stringify(both));
  check("hesap durumu: bakiye = başlangıç + K/Z − çekilen", a.total === 898 && a.taken === 848 && a.balance === 10050 && a.worstDay === -102 && near(a.maxDD, rs[3].dd), JSON.stringify(a));
  check("sekme: K/Z ödemesiz, çekilen ayrı", tab.pnl === 898 && tab.taken === 848 && tab.n === 2, JSON.stringify(tab));
}

console.log(failed ? `${failed} hata` : "hepsi geçti");
if (failed) Deno.exit(1);
