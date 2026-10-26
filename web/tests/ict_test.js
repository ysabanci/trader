// Tests for ChartGo's ICT layer: what the one view draws, how a formation is
// labelled, what the card and the strip say, and how saved preferences are
// read.
//
//   deno run --allow-read web/tests/ict_test.js

import { readPrefs, shapes, since, result, cardModel, cardLine, recordLine, countdown, DEFAULTS } from "../ict.js";

let failures = 0;
function check(name, got, want) {
  const g = JSON.stringify(got), w = JSON.stringify(want);
  if (g === w) { console.log(`  ok    ${name}`); return; }
  failures++;
  console.log(`  BAŞARISIZ  ${name}: ${g} geldi, ${w} bekleniyordu`);
}

// A 5m reading at 100; "today" opened at 1000.
const reading = {
  symbol: "binance:NEARUSDT", interval: "5m", at: 5000, price: 100,
  ladder: { chart: "5m", setup: "1h", bias: "1d" },
  direction: { frame: "1d", auto: "down", used: "down", position: 0.3, zone: "discount" },
  bias: { frame: "1d", breaks: [{ kind: "mss", dir: "down", price: 120, from: 10, at: 400 }], forming: { start: 1000, end: 9000 } },
  setup: { frame: "1h", forming: { start: 4800, end: 5400 } },
  invalid: { price: 120, at: 10 },
  gaps: [
    { dir: "down", top: 104, bottom: 103, start: 100, known: 115, state: "open" },
    { dir: "down", top: 108, bottom: 107, start: 110, known: 125, state: "open" },
    { dir: "down", top: 112, bottom: 111, start: 120, known: 135, state: "open" },  // third above: left out
    { dir: "up", top: 98, bottom: 97, start: 130, known: 145, state: "open" },
    { dir: "up", top: 95, bottom: 94, start: 140, known: 155, state: "filled", end: 300 },
    { dir: "up", top: 99.5, bottom: 99, start: 150, known: 165, state: "inverted", end: 400, inversion: { at: 400 } }, // IFVG facing down, at price
  ],
  pools: [
    { side: "bsl", price: 101, points: [200], known: 260 },
    { side: "bsl", price: 105, points: [210, 220], known: 270 },
    { side: "bsl", price: 109, points: [230], known: 280 },          // third above: left out
    { side: "ssl", price: 96, points: [240], known: 300 },
    { side: "ssl", price: 90, points: [250], known: 310, takenAt: 2000, swept: true, reach: 89.5 },  // today's sweep
    { side: "ssl", price: 91, points: [255], known: 320, takenAt: 900, swept: true, reach: 90.5 },   // yesterday's
  ],
  breaks: [
    { kind: "bos", dir: "down", price: 102, from: 500, at: 600 },
    { kind: "mss", dir: "up", price: 99, from: 700, at: 800 },
    { kind: "mss", dir: "down", price: 98, from: 900, at: 1100 },
  ],
  setups: [
    { model: "A", dir: "down", known: 2100, sweep: 2000, sweepPx: 106, shift: 2050, shiftPx: 102, entry: 103, stop: 106.2, target: 95, aim: "SSL", r: 2.5, kz: "Londra", state: "won", result: 2.5, filled: 2200, closed: 2600 },
    { model: "A", dir: "down", known: 3000, sweep: 2900, sweepPx: 104, shift: 2950, shiftPx: 101, entry: 102, stop: 104.5, target: 96, aim: "SSL", r: 2.4, kz: "NY AM", state: "expired", result: 0 },
    { model: "A", dir: "down", known: 4700, sweep: 4600, sweepPx: 103, shift: 4650, shiftPx: 100.5, entry: 101, stop: 103.2, target: 96, aim: "SSL", r: 2.3, kz: "NY PM", state: "pending", result: 0 },
  ],
  record: { days: 200, setups: 6, filled: 3, won: 2, lost: 1, closed: 0, sumR: 5.1, avgR: 1.7, winRate: 0.6667, maxDD: 1 },
};

/* preferences */
check("kayıt yoksa varsayılanlar", readPrefs(null), DEFAULTS);
check("eski kayıttan ayarlar taşınır, geçersizler yok sayılır", (() => { const p = readPrefs({ opts: { swing: 8, htfSwing: 0, equalAtr: 0.2 }, card: true, mode: "bias" }); return [p.opts.swing, p.opts.htfSwing, p.opts.equalAtr, p.card, "mode" in p]; })(), [8, 3, 0.2, true, false]);

/* the ground */
const s = shapes(reading);
check("bugün yön mumunun açılışından başlar", since(reading), 1000);
check("fiyata en yakın açık boşluklar, iki yukarıda iki aşağıda, IFVG dahil", s.boxes.map((b) => `${b.label}:${b.top}`), ["FVG:104", "FVG:108", "IFVG:99.5", "FVG:98"]);
check("en yakın alınmamış likidite ikişer, eşit tepeler EQH", s.lines.map((l) => `${l.label}@${l.price}`), ["BSL@101", "EQH@105", "SSL@96"]);
check("yalnız bugünün süpürmeleri", s.marks.map((m) => `${m.label}@${m.at}`), ["SSL@2000"]);
check("son MSS ve son BOS", s.breaks.map((b) => `${b.label}@${b.at}`), ["MSS@1100", "BOS@600"]);

/* formations */
check("formasyonlar sırayla, etiketiyle", s.positions.map((p) => p.label), ["short · 2,5R · ✓ +2,5R", "short · 2,4R · dolmadı", "short · 2,3R · bekliyor"]);
check("canlı olan sağ kenara, biten bittiği yerde, dolmayan emir süresinde biter", s.positions.map((p) => p.end), [2600, 3000 + 12 * 300, null]);
check("sonuç yazımı", [result({ state: "lost", result: -1 }), result({ state: "closed", result: 0.5 }), result({ state: "open" })], ["✕ −1,0R", "+0,5R süre", "açık"]);

/* the card and the strip */
let m = cardModel(reading, 5000);
check("kart: yön, neden", [m.dir, m.frame, m.why.map((r) => r.text)], ["down", "1d", ["1d MSS ↓", "discount %30"]]);
check("kart: oyundaki formasyon bekleyen olan", [m.setup.known, m.last], [4700, null]);
check("kart: kapanışa kalan süre", m.closes.map((c) => `${c.frame}:${c.left}`), ["1h:400", "1d:4000"]);
check("katlı kart tek satır", cardLine(m, (v) => `${v}`, (t) => `@${t}`), "↓ 1d · short 101 → 96 · bekliyor · sicil 3 işlem +1,70R");
m = cardModel({ ...reading, setups: reading.setups.slice(0, 2) }, 5000);
check("canlı yoksa son formasyon", cardLine(m, (v) => `${v}`, (t) => `@${t}`), "↓ 1d · son formasyon @3000 dolmadı · sicil 3 işlem +1,70R");
check("hiç yoksa söyler, sicil ölçülürken yazılmaz", cardLine(cardModel({ ...reading, setups: [], record: null, recordPending: true }, 5000)), "↓ 1d · formasyon yok");
check("sicil satırı", recordLine(reading.record), "200 gün: 3 işlem · isabet %67 · ort. +1,70R");
check("dolmamış sicil", recordLine({ days: 200, setups: 4, filled: 0 }), "200 gün: 4 formasyon, hiçbiri dolmadı");
check("geri sayım", [countdown(30), countdown(23 * 60 + 5), countdown(2 * 3600 + 14 * 60), countdown(26 * 3600)], ["<1 dk", "23 dk", "2 sa 14 dk", "1 g 2 sa"]);

if (failures) { console.log(`\n${failures} kontrol başarısız`); Deno.exit(1); }
console.log("\nhepsi geçti");
