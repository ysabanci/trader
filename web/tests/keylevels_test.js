// Tests for the chart's key levels and session table: which lines a reading
// turns into, how levels at one price merge, how labels step aside, how live
// prices fold in, and what the table says.
//
//   deno run --allow-read web/tests/keylevels_test.js

import { readPrefs, levelsFrom, mergeLevels, layoutLabels, foldBar, tableRows, DEFAULTS } from "../keylevels.js";

let failures = 0;
function check(name, got, want) {
  const g = JSON.stringify(got), w = JSON.stringify(want);
  if (g === w) {
    console.log(`  ok    ${name}`);
    return;
  }
  failures++;
  console.log(`  BAŞARISIZ  ${name}: ${g} geldi, ${w} bekleniyordu`);
}

// A reading shaped like the server's, for BTC at 00:51 UTC on 24 October
// 2026 — the moment of the trader's TradingView screenshot.
const reading = () => ({
  symbol: "binance:BTCUSDT", clock: "utc", at: 1792803077, refreshAt: 1792805400,
  frames: [
    { frame: "day", current: { start: 1792800000, end: 1792803077, open: 81189.44, high: 81213.64, low: 80601.99, close: 80712, until: 1792886400 },
      prev: { start: 1792713600, end: 1792800000, open: 81000, high: 82060.88, low: 80513, close: 81189 },
      stats: { n: 20, avgRange: 2120.9, medianRange: 2105.78, hitN: 20, highHits: 10, lowHits: 9 } },
    { frame: "week", current: { start: 1792368000, end: 1792803077, open: 82116, high: 84898, low: 80513, close: 80712, until: 1792972800 },
      prev: { start: 1791763200, end: 1792368000, open: 80000, high: 84352, low: 79800, close: 82116 },
      stats: { n: 20, avgRange: 6029.57, medianRange: 4914.47, hitN: 20, highHits: 9, lowHits: 9 } },
    { frame: "month", current: { start: 1790812800, end: 1792803077, open: 83623.59, high: 87220, low: 79800, close: 80712, until: 1793491200 },
      prev: { start: 1788220800, end: 1790812800, open: 87648, high: 87395.67, low: 74967.97, close: 83623.59, partial: true },
      stats: { n: 20, avgRange: 17005, medianRange: 17620, hitN: 20, highHits: 10, lowHits: 10 } },
    { frame: "quarter", current: { start: 1790812800, end: 1792803077, open: 83623.59, high: 87220, low: 57800, close: 80712, until: 1798761600 },
      stats: { n: 7, avgRange: 1, medianRange: 1, hitN: 6, highHits: 4, lowHits: 5 } },
    { frame: "year", current: { start: 1767225600, end: 1792803077, open: 87648.21, high: 97924, low: 57800, close: 80712, until: 1798761600, partial: true },
      stats: { n: 1, avgRange: 1, medianRange: 1, hitN: 0, highHits: 0, lowHits: 0 } },
  ],
  sessions: [
    { name: "Asya", from: 1200, to: 0, last: { start: 1792800000, end: 1792814400, high: 81213.64, low: 80601.99, active: true, highHit: false, lowHit: false },
      stats: { n: 20, avgRange: 926.38, medianRange: 900, hitN: 20, highHits: 16, lowHits: 15 } },
    { name: "Londra", from: 120, to: 300, last: { start: 1792735200, end: 1792746000, high: 82050, low: 81617.55, active: false, highHit: true, lowHit: true },
      stats: { n: 20, avgRange: 592.75, medianRange: 580, hitN: 20, highHits: 13, lowHits: 17 } },
    { name: "NY AM", from: 570, to: 660, last: { start: 1792762200, end: 1792767600, high: 82050, low: 81088.12, active: false, highHit: false, lowHit: true },
      stats: { n: 20, avgRange: 883.25, medianRange: 850, hitN: 20, highHits: 14, lowHits: 16 } },
    { name: "NY öğle", from: 720, to: 780, last: null, stats: { n: 0, avgRange: 0, medianRange: 0, hitN: 0, highHits: 0, lowHits: 0 } },
    { name: "NY PM", from: 810, to: 960, last: { start: 1792776600, end: 1792785600, high: 81650, low: 81218, active: false, highHit: false, lowHit: true },
      stats: { n: 20, avgRange: 525.73, medianRange: 500, hitN: 20, highHits: 18, lowHits: 15 } },
  ],
});

/* ── preferences ─────────────────────────────────────────────────────── */

check("kayıt yoksa varsayılanlar", readPrefs(null), DEFAULTS);
const odd = readPrefs({ labels: "dev", pos: "üst", n: 7, levels: { do: "evet", pmhl: true }, rows: { "NY öğle": true }, prices: true });
check("bozuk değerler yok sayılır, geçerliler alınır", [odd.labels, odd.pos, odd.n, odd.levels.do, odd.levels.pmhl, odd.rows["NY öğle"], odd.prices], ["long", "tr", 20, true, true, true, true]);

/* ── lines ───────────────────────────────────────────────────────────── */

const prefs = readPrefs(null);
const lines = levelsFrom(reading(), prefs, 900);
check("varsayılan çizgiler (kısmi ay ve yıl çizilmez, PM kapalı)", lines.map((l) => l.short),
  ["DO", "PDH", "PDL", "PDM", "WO", "PWH", "PWL", "PWM", "MO", "QO"]);
check("önceki gün ortası", lines.find((l) => l.key === "pdm").price, (82060.88 + 80513) / 2);
check("önceki seviyeler bugünün başından çizilir", lines.find((l) => l.key === "pdh").start, 1792800000);
check("haftalık grafikte günlük çizgi yok", levelsFrom(reading(), prefs, 604800).some((l) => l.frame === "day"), false);
const off = readPrefs({ levels: { pdhl: false, pwm: false } });
check("yüksek/düşük birlikte kapanır", levelsFrom(reading(), off, 900).map((l) => l.short).filter((s) => /^P[DW][HLM]$/.test(s)), ["PDM", "PWH", "PWL"]);
check("veri yoksa çizgi yok", levelsFrom(null, prefs), []);
const asiaOn = readPrefs({ levels: { asia: true } });
check("Asya H/L sürerken çizilmez", levelsFrom(reading(), asiaOn, 900).some((l) => l.frame === "asia"), false);
const closedAsia = reading();
closedAsia.sessions[0].last.active = false;
check("Asya H/L seans kapanınca, kapandığı andan", levelsFrom(closedAsia, asiaOn, 900).filter((l) => l.frame === "asia").map((l) => `${l.short}:${l.price}:${l.start}`),
  ["AsH:81213.64:1792814400", "AsL:80601.99:1792814400"]);
check("Asya H/L varsayılan kapalı, günlükte yok", [levelsFrom(closedAsia, prefs, 900).some((l) => l.frame === "asia"), levelsFrom(closedAsia, asiaOn, 86400).some((l) => l.frame === "asia")], [false, false]);

const merged = mergeLevels(lines, 2);
const mq = merged.find((m) => m.keys.includes("mo"));
check("aynı fiyattaki aylık ve çeyrek açılış tek etiket", [mq.long, mq.short, mq.keys], ["Monthly Open / Quarterly Open", "MO / QO", ["mo", "qo"]]);
check("birleşince çizgi sayısı azalır", merged.length, lines.length - 1);
check("hassasiyet: 2 basamakta eşit, 4 basamakta ayrı", [
  mergeLevels([{ key: "a", price: 1.10004, start: 1, short: "A", long: "A" }, { key: "b", price: 1.10001, start: 2, short: "B", long: "B" }], 2).length,
  mergeLevels([{ key: "a", price: 1.10004, start: 1, short: "A", long: "A" }, { key: "b", price: 1.10001, start: 2, short: "B", long: "B" }], 5).length,
], [1, 2]);

/* ── labels ──────────────────────────────────────────────────────────── */

check("ayrık etiketler yerinde kalır", layoutLabels([10, 40, 80]), [10, 40, 80]);
check("üst üste binen etiket aşağı itilir", layoutLabels([50, 52, 54]), [50, 63, 76]);
check("sıra korunur (giriş sırası karışık)", layoutLabels([54, 50, 52]), [76, 50, 63]);
check("tabana taşan yığın yukarı kalkar", layoutLabels([95, 96, 97], 13, 100), [74, 87, 100]);

/* ── live folding ────────────────────────────────────────────────────── */

let d = reading();
let r = foldBar(d, 1792803100, 1792803100, 82100, 82100);
check("canlı fiyat günün ve haftanın yükseğini taşır", [d.frames[0].current.high, d.frames[1].current.high, r.changed], [82100, 84898, true]);
check("bitmiş Londra'nın yükseği zaten alınmıştı, NY AM'ninki şimdi alındı", [d.sessions[1].last.highHit, d.sessions[2].last.highHit], [true, true]);
check("süren Asya seansı genişler", d.sessions[0].last.high, 82100);
const pd = tableRows(d, prefs, String).find((x) => x.key === "day");
check("PDH aşılınca PD yüksek hücresi yanar", pd.high.on, true);

d = reading();
r = foldBar(d, 1792886400, 1792886400, 70000, 70000);
check("takvim gün bittiyse fiyat güne katılmaz, yenileme istenir", [d.frames[0].current.low, r.stale], [80601.99, true]);
d = reading();
r = foldBar(d, 1792886400, 1792886400, 70000, 70000, 1792886500);
check("gün bittikten sonra alınmış okuma için yeniden sorulmaz (hafta sonu altın)", [d.frames[0].current.low, r.stale], [80601.99, false]);
d = reading();
r = foldBar(d, 1792814400, 1792814400, 81000, 81000);
check("süren seans bitince yenileme istenir", r.stale, true);
d = reading();
r = foldBar(d, 1792803000, 1792803900, 81100, 81000);
check("içerideki bar değişiklik yapmaz", [r.changed, r.stale], [false, false]);

/* ── the table ───────────────────────────────────────────────────────── */

const rows = tableRows(reading(), prefs, (v) => v.toFixed(2));
check("satırlar TradingView'deki adlarıyla: dört killzone (öğle kapalı), PD, PW, PM", rows.map((x) => x.label), ["ASIA", "LNDN", "NYAM", "NYPM", "PD", "PW", "PM"]);
const ldn = rows.find((x) => x.key === "Londra");
check("Londra: son seansın aralığı ve oranlar", [ldn.range.text, ldn.high.text, ldn.low.text], ["432.45", "65%", "85%"]);
check("Londra: iki taraf da alındı, aralık ortalamanın altında", [ldn.high.on, ldn.low.on, ldn.range.on], [true, true, false]);
const nyam = rows.find((x) => x.key === "NY AM");
check("NY AM: aralık ortalamanın üstünde, yalnız düşük alındı", [nyam.range.text, nyam.range.on, nyam.high.on, nyam.low.on], ["961.88", true, false, true]);
const asia = rows.find((x) => x.key === "Asya");
check("süren seans: hücre yanmaz, satır canlı", [asia.active, asia.high.on, asia.low.on], [true, false, false]);
const pw = rows.find((x) => x.key === "week");
check("PW: bu haftanın aralığı, PWH aşıldı, PWL aşılmadı", [pw.range.text, pw.high.on, pw.low.on, pw.high.text], ["4385.00", true, false, "45%"]);
const pmRow = rows.find((x) => x.key === "month");
check("kısmi önceki ay: bayrak yakılmaz", [pmRow.high.on, pmRow.low.on], [false, false]);
check("PD, PW, PM satırları TFO tablosunun renklerini taşır", ["day", "week", "month"].map((k) => rows.find((x) => x.key === k).color), ["#2962ff", "#089981", "#f23645"]);
check("ipucu seansın Türkçe adını kullanır", ldn.title.startsWith("Londra · 02:00–05:00 NY"), true);
check("ipucu Türkçe ve sayısız ek yok", ldn.high.title.startsWith("Son 20 seansta 13 kez seansın yükseği seans bittikten sonra"), true);
check("geçmişi olmayan oran tire", tableRows(reading(), readPrefs({ rows: { "NY öğle": true } }), String).find((x) => x.key === "NY öğle").high.text, "–");

if (failures) {
  console.log(`\n${failures} kontrol başarısız`);
  Deno.exit(1);
}
console.log("\nhepsi geçti");
