// deno run --allow-read web/tests/bookmath_test.js
//
// The Journal page's grey columns against the trader's workbook: its sample
// row (XAUUSD short, risk 10 $, K/Z 9.4 $ → 0.94R, Win) and a short series
// for the running figures.
import { rows, perf, account, breakdown, trParts, fromTR, planRR, resultR, overnightOf } from "../bookmath.js";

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

console.log(failed ? `${failed} hata` : "hepsi geçti");
if (failed) Deno.exit(1);
