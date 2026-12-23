// deno run --allow-read web/tests/btmath_test.js
//
// The Backtest and BT Analiz arithmetic against the workbook's sample row
// and against values worked by hand: net R after costs, the checks, the
// challenge simulation, Student's t, the target replay and the cost share.
import { btRows, btGross, btCost, btGroup, edge, btTargets, btChallenges, btCosts, tInv2, tCdf, costKey } from "../btmath.js";
import { fromTR } from "../bookmath.js";

let failed = 0;
const check = (name, ok, detail = "") => {
  if (!ok) { failed++; console.log(`✗ ${name} ${detail}`); }
};
const near = (a, b, eps = 1e-6) => a !== null && a !== undefined && Math.abs(a - b) < eps;

const settings = { riskTarget: 0.01, dailyLimit: 0.05, maxDrawdown: 0.1, profitTarget: 0.08, breakevenR: 0.1, pricelessCostR: 0.05, costs: { XAUUSD: 0.35 } };

// The workbook's sample: XAUUSD long, stop 5.5 away, exit at the target.
const sample = {
  id: 1, symbol: "XAUUSD", side: "long", entryTime: fromTR("2026-09-16", "15:10"),
  entryPrice: 3712.4, stopPrice: 3706.9, targetPrice: 3723.4, exitPrice: 3723.4, mfeR: 2.6, ruleVersion: "v1", sample: "Geliştirme",
};
const [row] = btRows([sample], settings);
check("brüt R 2", near(row.gross, 2));
check("maliyet 0,35 ÷ 5,5", near(row.cost, 0.35 / 5.5));
check("net R", near(row.net, 2 - 0.35 / 5.5));
check("Win, kontrol temiz", row.result === "Win" && row.check === "", `${row.result} ${row.check}`);
check("maliyeti tanımsız parite: fiyatsız maliyet", near(btCost({ ...sample, symbol: "binance:ETHUSDT" }, settings), 0.05));
check("manuel R fiyatın önünde", btGross({ ...sample, manualR: -1 }) === -1);

// edge, by hand: mean 0.6, sd √2.3, t(4) at 95% 2.7764, so ±1.8831.
const e = edge([1, -1, 2, -1, 2]);
check("beklenen değer ve %95 aralığı", near(e.mean, 0.6) && Math.abs(e.low + 1.2831) < 1e-3 && Math.abs(e.high - 2.4831) < 1e-3 && Math.abs(e.t - 0.8847) < 1e-3, JSON.stringify(e));
check("aralığın sıfırı geçmesi için gereken işlem", e.need === 25, String(e.need));
check("tek işlemde karar yok; eksi ortalamada hedef sayı yok", edge([1]) === null && edge([-1, -1, 1]).need === null);
check("sıfırın üstündeki aralık artık sayı istemez", edge([1, 1.1, 0.9, 1, 1.05]).low > 0 && edge([1, 1.1, 0.9, 1, 1.05]).need === null);
check("parite anahtarı", costKey("yahoo:EURUSD=X") === "EURUSD" && costKey("binance:BTCUSDT") === "BTCUSDT");

// The checks, in the workbook's order.
const chk = (t) => btRows([{ ...sample, ...t }], settings)[0].check;
check("stop yanlış tarafta", chk({ stopPrice: 3713 }) === "Stop yanlış tarafta");
check("TP yanlış tarafta", chk({ targetPrice: 3700 }) === "TP yanlış tarafta");
check("sonuç eksik", chk({ exitPrice: 0 }) === "Sonuç eksik (çıkış ya da manuel R)");
check("MFE sonuçtan küçük", chk({ mfeR: 1.5 }) === "MFE sonuçtan küçük");
check("MFE eksik", chk({ mfeR: null }) === "MFE eksik");
check("sürüm eksik", chk({ ruleVersion: "" }) === "Sürüm/örneklem eksik");
check("maliyet yok", chk({ symbol: "GBPJPY" }) === "Sembol maliyeti yok");

// Student's t against the tables.
check("t(0,975; 1) = 12,706", near(tInv2(0.05, 1), 12.7062, 1e-3), String(tInv2(0.05, 1)));
check("t(0,975; 4) = 2,776", near(tInv2(0.05, 4), 2.7764, 1e-3), String(tInv2(0.05, 4)));
check("t(0,975; 29) = 2,045", near(tInv2(0.05, 29), 2.0452, 1e-3), String(tInv2(0.05, 29)));
check("t(0,975; 1000) = 1,962", near(tInv2(0.05, 1000), 1.9623, 1e-3), String(tInv2(0.05, 1000)));
check("tCdf(0) = 0,5", near(tCdf(0, 7), 0.5));

// A group of five, by hand: mean 0.4, sd √1.8, t 0.667, lower bound −1.266.
const flat = { ...settings, pricelessCostR: 0 };
const mk = (id, r, extra = {}) => ({ id, symbol: "X", side: "long", entryTime: fromTR("2026-09-01", `1${id}:00`), manualR: r, mfeR: Math.max(0, r), ruleVersion: "v1", sample: "Kör test", ...extra });
const five = btRows([1, -1, 2, -1, 1].map((r, i) => mk(i, r)), flat);
const g = btGroup(five);
check("grup ortalama ve sd", near(g.mean, 0.4) && near(g.sd, Math.sqrt(1.8)), `${g.mean} ${g.sd}`);
check("grup t ve alt sınır", near(g.t, 0.4 / (Math.sqrt(1.8) / Math.sqrt(5)), 1e-9) && near(g.lower, 0.4 - 2.7764 * Math.sqrt(1.8) / Math.sqrt(5), 1e-3), `${g.t} ${g.lower}`);
check("az örnek kararı", g.decision === "Az örnek (5/30)", g.decision);
check("profit factor 4/2", near(g.pf, 2));
check("kümülatif ve düşüş", near(five[4].cum, 2) && near(five[3].dd, -1), `${five[4].cum} ${five[3].dd}`);

// Challenges: eight +1R days pass at 8%; five −1R on one day fail at −5%.
const day = (d, h) => fromTR(`2026-10-${String(d).padStart(2, "0")}`, `${String(h).padStart(2, "0")}:00`);
const winning = Array.from({ length: 9 }, (_, i) => ({ ...mk(i, 1), entryTime: day(i + 1, 10) }));
const w = btRows(winning, flat);
check("8 × 1R → Geçti", w[7].challenge === "Geçti" && w[6].challenge === "" && near(w[7].trialPct, 0.08), `${w[7].challenge} ${w[7].trialPct}`);
check("sonraki işlem yeni deneme", w[8].trial === 2 && near(w[8].trialPct, 0.01));
const losing = Array.from({ length: 5 }, (_, i) => ({ ...mk(i, -1), entryTime: day(1, 10 + i) }));
const l = btRows(losing, flat);
check("aynı gün 5 × −1R → Kaldı (günlük limit)", l[4].challenge === "Kaldı" && near(l[4].dayPct, -0.05), `${l[4].challenge} ${l[4].dayPct}`);
const sum = btChallenges([...w]);
check("özet: 2 deneme, 1 geçti, 1 sürüyor, 8 işlem/deneme", sum.trials === 2 && sum.passed === 1 && sum.ongoing === 1 && near(sum.passRate, 1) && near(sum.perTrial, 8), JSON.stringify(sum));

// The target replay: MFEs 0.5, 1.2, 2.5, 3.1, no cost.
const mfes = btRows([0.5, 1.2, 2.5, 3.1].map((m, i) => mk(i, 0.2, { mfeR: m })), flat);
const tp = btTargets(mfes);
const at = (h) => tp.rows.find((r) => r.target === h);
check("1R: 3 isabet, beklenti 0,5", at(1).hits === 3 && near(at(1).expectancy, 0.5));
check("2R: beklenti 0,5", near(at(2).expectancy, 0.5));
check("3R: beklenti 0", near(at(3).expectancy, 0));
check("gerçekleşenle fark", near(tp.realized, 0.2) && near(at(1).vsRealized, 0.3));
// 2.5R: two hits, (2 × 2.5 − 2) ÷ 4 = 0.75, the best.
check("2,5R beklenti 0,75 ve en iyisi", near(at(2.5).expectancy, 0.75) && tp.best === 2.5, String(tp.best));

const c = btCosts(btRows([sample], settings));
check("maliyet payı", near(c.share, (0.35 / 5.5) / 2), String(c.share));

console.log(failed ? `${failed} hata` : "hepsi geçti");
if (failed) Deno.exit(1);
