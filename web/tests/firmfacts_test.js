// deno run --allow-read web/tests/firmfacts_test.js
//
// What the administrator's list says of a programme, and that it leaves nothing out of
// what a mark is made on: two that differ anywhere are told apart in words.
import { alike, leverSaid, rulesSaid } from "../firmfacts.js";

let failed = 0;
const same = (name, got, want) => { if (JSON.stringify(got) !== JSON.stringify(want)) { failed++; console.log(`✗ ${name}: ${JSON.stringify(got)}`); } };

const size = (k, d, m) => ({ initialBalance: k * 1000, fee: 100, dailyLossPct: d, maxLossPct: m });
const base = {
  rules: { dailyLossPct: 5, maxLossPct: 10, maxLossMode: "static", profitableDayPct: 0.5 }, sizes: [size(10, 5, 10), size(25, 5, 10)],
  phases: [{ phase: "Faz 1", profitTargetPct: 8, minTradingDays: 4 }, { phase: "Faz 2", profitTargetPct: 5, minTradingDays: 4 }, { phase: "Fonlanmış", profitTargetPct: 0, minTradingDays: 0 }],
};
same("hedefler, limitler, aşamanın istediği", rulesSaid(base), ["hedef 8% + 5% · günlük 5% · toplam 10% statik", "Faz 1, Faz 2: en az 4 işlem günü"]);
same("bütün aşamalar aynısını isteyince ad söylenmez", rulesSaid({ ...base, phases: base.phases.slice(0, 2) })[1], "en az 4 işlem günü");
same("limiti boyuta göre değişen", rulesSaid({ ...base, sizes: [size(10, 5, 10), size(25, 5, 10), size(100, 3, 6)] }).slice(0, 3),
  ["hedef 8% + 5% · günlük 3–5% · toplam 6–10% statik", "10K, 25K: günlük 5% · toplam 10%", "100K: günlük 3% · toplam 6%"]);
same("aşamanın kendi limitleri ve kuralları", rulesSaid({ ...base, rules: { ...base.rules, bestDaySharePct: 40, dailyOfDayStart: true, trailStopsAtInitial: true, maxLossMode: "trailing_eod" },
  phases: [{ phase: "Değerlendirme", profitTargetPct: 10 }, { phase: "Fonlanmış", profitTargetPct: 0, minProfitableDays: 3, bestDaySharePct: 0, dailyLossPct: 3, dailyPauses: true, maxLossPct: 6, maxLossMode: "static" }] }),
["hedef 10% · günlük 5% · toplam 10% gün sonu takipli", "en iyi gün ≤ 40% · günlük limit o günün açılış bakiyesinden · takip başlangıç bakiyesinde durur",
  "Fonlanmış: en az 3 kârlı gün (0.5%) · en iyi gün sınırı yok · günlük limit yalnız günü durdurur · günlük 3% · toplam 6% statik"]);

same("aşamanın yalnız limit türü başka", rulesSaid({ ...base, phases: [{ phase: "Değerlendirme", profitTargetPct: 8 }, { phase: "Fonlanmış", profitTargetPct: 0, maxLossMode: "trailing_live" }] })[1], "Fonlanmış: toplam anlık takipli");

const programs = [{ program: "A", x: "bir" }, { program: "B", x: "iki" }, { program: "C", x: "bir" }, { program: "D", x: "" }];
same("aynısını diyen programlar bir arada, adlarıyla; boş olan söylenmez", alike(programs, (p) => [p.x]), [{ lines: ["bir"], names: ["A", "C"] }, { lines: ["iki"], names: ["B"] }]);
same("hepsi aynı deyince ad yok", alike(programs.slice(0, 1), (p) => [p.x]), [{ lines: ["bir"], names: [] }]);
same("kaldıraç: sınıflar sırasıyla, sonra tek tek semboller", leverSaid({ XAGUSD: 10, crypto: 2, forex: 100, indices: 20, metals: 100 }), "forex, metal 1:100 · endeks 1:20 · kripto 1:2 · XAGUSD 1:10");

console.log(failed ? `${failed} hata` : "hepsi geçti");
if (failed) Deno.exit(1);
