// Tests for ChartGo's ICT layer: which objects a reading turns into shapes,
// what the chips count, and how saved preferences are read.
//
//   deno run --allow-read web/tests/ict_test.js

import { readPrefs, shapes, counts, DEFAULTS } from "../ict.js";

let failures = 0;
function check(name, got, want) {
  const g = JSON.stringify(got), w = JSON.stringify(want);
  if (g === w) { console.log(`  ok    ${name}`); return; }
  failures++;
  console.log(`  BAŞARISIZ  ${name}: ${g} geldi, ${w} bekleniyordu`);
}

const reading = {
  gaps: [
    { dir: "up", top: 104, bottom: 100, start: 10, known: 40, state: "open" },
    { dir: "up", top: 98, bottom: 96, start: 20, known: 50, state: "filled", end: 70 },
    { dir: "down", top: 120, bottom: 115, start: 30, known: 60, state: "inverted", end: 80, inversion: { at: 80 } },
    { dir: "up", top: 90, bottom: 88, start: 31, known: 61, state: "inverted", end: 81, inversion: { at: 81, end: 99 } },
  ],
  pools: [
    { side: "bsl", price: 130, points: [5], known: 11 },
    { side: "ssl", price: 85, points: [6, 9], known: 15 },
    { side: "bsl", price: 125, points: [7], known: 13, takenAt: 90, swept: true, reach: 126 },
    { side: "ssl", price: 80, points: [8], known: 14, takenAt: 91, swept: false, reach: 79 },
  ],
  breaks: [
    { kind: "bos", dir: "up", price: 110, from: 12, at: 30, strong: true },
    { kind: "mss", dir: "down", price: 95, from: 40, at: 60, strong: false },
  ],
  trend: "down",
};

check("kayıt yoksa varsayılanlar", readPrefs(null), DEFAULTS);
const odd = readPrefs({ show: { fvg: false, liq: "x" }, history: true, opts: { swing: 99, equalAtr: 0.2, minGapAtr: -1 } });
check("geçersiz ayar yok sayılır", [odd.show.fvg, odd.show.liq, odd.history, odd.opts.swing, odd.opts.equalAtr, odd.opts.minGapAtr], [false, true, true, 5, 0.2, 0.1]);

let s = shapes(reading, readPrefs(null));
check("geçmiş kapalı: yalnız açık FVG ve süren IFVG", s.boxes.map((b) => `${b.kind}:${b.dir}:${b.live}`), ["fvg:up:true", "ifvg:up:true"]);
check("ters dönen düşüş FVG'si yükseliş IFVG'si olur, döndüğü bardan başlar", [s.boxes[1].start, s.boxes[1].end], [80, null]);
check("yalnız alınmamış likidite, eşit dipler EQL", s.lines.map((l) => l.label), ["BSL", "EQL"]);
check("yalnız süpürmeler işaretlenir, kırılım değil", s.marks.map((m) => `${m.label}@${m.at}`), ["BSL@90"]);
check("kırılımlar adlarıyla", s.breaks.map((b) => b.label), ["BOS", "MSS"]);

s = shapes(reading, readPrefs({ history: true }));
check("geçmiş açık: dolmuş ve biten de çizilir, bitiş yerinde", s.boxes.map((b) => `${b.kind}:${b.end}`), ["fvg:null", "fvg:70", "fvg:80", "ifvg:null", "fvg:81", "ifvg:99"]);
check("geçmiş açık: alınmış likidite alındığı bara kadar", s.lines.map((l) => l.end), [null, null, 90, 91]);

s = shapes(reading, readPrefs({ show: { fvg: false, ifvg: false, liq: false, sweep: false, structure: false } }));
check("hepsi kapalı: hiçbir şey", [s.boxes.length, s.lines.length, s.marks.length, s.breaks.length], [0, 0, 0, 0]);

check("çip sayıları: açık FVG, süren IFVG, alınmamış havuz, süpürme, kırılım", counts(reading), { fvg: 1, ifvg: 1, liq: 2, sweep: 1, structure: 2 });
check("okuma yoksa sıfır", counts(null), { fvg: 0, ifvg: 0, liq: 0, sweep: 0, structure: 0 });

if (failures) { console.log(`\n${failures} kontrol başarısız`); Deno.exit(1); }
console.log("\nhepsi geçti");
