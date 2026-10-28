// Tests for ChartGo's ICT layer: what the one view draws, what its legend
// row and the row's tooltip say, and how saved preferences are read.
//
//   deno run --allow-read web/tests/ict_test.js

import { readPrefs, shapes, since, summary, summaryLine, summaryText, countdown, placeLabel, DEFAULTS } from "../ict.js";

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
    { dir: "down", top: 108, bottom: 107, start: 110, known: 125, state: "open" },  // second above: left out
    { dir: "down", top: 112, bottom: 111, start: 120, known: 135, state: "open" },
    { dir: "up", top: 98, bottom: 97, start: 130, known: 145, state: "open" },     // further below than the IFVG: left out
    { dir: "up", top: 95, bottom: 94, start: 140, known: 155, state: "filled", end: 300 },
    { dir: "up", top: 99.5, bottom: 99, start: 150, known: 165, state: "inverted", end: 400, inversion: { at: 400 } }, // IFVG facing down, at price
  ],
  // The chart's own swing pools are no longer drawn: only the liquidity ICT names.
  pools: [{ side: "bsl", price: 100.5, points: [190], known: 250 }],
  liquidity: [
    { kind: "ITH", side: "bsl", price: 101, points: [200], known: 260 },
    { kind: "EQH", side: "bsl", price: 105, points: [210, 220], known: 270 },  // second above: left out
    { kind: "ITH", side: "bsl", price: 105, points: [220], known: 270 },
    { kind: "EQH", side: "bsl", price: 109, points: [230, 235], known: 280 },
    { kind: "ITL", side: "ssl", price: 96, points: [240], known: 300 },
    { kind: "EQL", side: "ssl", price: 90, points: [250, 252], known: 310, takenAt: 2000, swept: true, reach: 89.5 },  // today's sweep
    { kind: "ITL", side: "ssl", price: 90.2, points: [251], known: 315, takenAt: 2000, swept: true, reach: 89.5 },    // the same bar: one mark
    { kind: "ITL", side: "ssl", price: 91, points: [255], known: 320, takenAt: 900, swept: true, reach: 90.5 },          // yesterday's
  ],
  breaks: [
    { kind: "bos", dir: "down", price: 102, from: 500, at: 600 },
    { kind: "mss", dir: "down", price: 98, from: 900, at: 1100 },   // the chart's own: not ICT's, not drawn
  ],
  mss: [
    { dir: "up", level: 97, from: 700, at: 800, took: "PDL", sweep: 750, sweepPx: 95, disp: 1.4 },
    { dir: "down", level: 101.5, from: 1500, at: 1600, took: "htf", sweep: 1550, sweepPx: 104, disp: 2.1 },
  ],
  orderBlocks: [
    { dir: "down", top: 104.2, bottom: 102.6, open: 102.8, mt: 103.5, from: 1400, known: 1600 },
    { dir: "down", top: 110, bottom: 108, open: 108.4, mt: 109, from: 300, known: 500 },      // further above
    { dir: "up", top: 97.5, bottom: 95, open: 97.2, mt: 96, from: 600, known: 800 },
  ],
  ote: [
    { dir: "up", top: 98, bottom: 97, high: 102, low: 94, from: 3000, known: 3100 },
    { dir: "down", top: 103, bottom: 102, high: 106, low: 98, from: 4000, known: 4100 },
  ],
};

/* preferences */
check("kayıt yoksa varsayılanlar", readPrefs(null), DEFAULTS);
check("eski kayıttan ayarlar taşınır, geçersizler yok sayılır", (() => { const p = readPrefs({ opts: { swing: 8, htfSwing: 0, equalAtr: 0.2 }, hidden: true, card: true, mode: "bias" }); return [p.opts.swing, p.opts.htfSwing, p.opts.equalAtr, p.hidden, "card" in p, "mode" in p]; })(), [8, 3, 0.2, true, false, false]);

/* what is drawn */
const s = shapes(reading);
check("bugün yön mumunun açılışından başlar", since(reading), 1000);
check("fiyata en yakın açık boşluk, biri yukarıda biri aşağıda, IFVG dahil", s.boxes.map((b) => `${b.label}:${b.top}`), ["FVG:104", "IFVG:99.5"]);
check("FVG'nin CE'si ortası; IFVG'de yok", s.boxes.map((b) => b.ce ?? null), [103.5, null]);
check("ICT likiditesi: alınmamış en yakın, biri yukarıda biri aşağıda", s.lines.map((l) => `${l.label}@${l.price}`), ["ITH@101", "ITL@96"]);
check("aynı tepe tek çizgi, iki adla", shapes({ ...reading, liquidity: reading.liquidity.filter((l) => l.price !== 101) }).lines.map((l) => `${l.label}@${l.price}`), ["EQH · ITH@105", "ITL@96"]);
check("yalnız bugünün süpürmeleri; aynı barda aynı taraf tek işaret, iki adla, en dıştaki seviyede", s.marks.map((m) => `${m.label}@${m.at}:${m.price}`), ["EQL · ITL@2000:90"]);
check("MSS yalnız ICT'nin listesinden, son olanı; BOS grafiğin son BOS'u", s.breaks.map((b) => `${b.label}@${b.at}:${b.price}`), ["MSS@1600:101.5", "BOS@600:102"]);
check("order block: fiyatın iki yanında açılışı en yakın olan", s.blocks.map((b) => `${b.dir}:${b.open}/${b.mt}@${b.start}`), ["down:102.8/103.5@1400", "up:97.2/96@600"]);
check("OTE: son olan", s.entries.map((e) => `${e.dir}:${e.bottom}-${e.top}@${e.start}`), ["down:102-103@4000"]);
check("boş okuma", shapes(null), { boxes: [], lines: [], marks: [], breaks: [], blocks: [], entries: [] });

/* labels never written over one another */
{
  const taken = [], box = { x0: 10, y0: 50, x1: 40, y1: 62 };
  const moves = [0, 1, 2, 3, 4, 5].map(() => placeLabel(taken, box, 12));
  check("aynı yere gelen etiket önce yukarı, sonra aşağı kayar; yer kalmayınca çizilmez", moves, [0, -12, 12, -24, 24, null]);
  check("çakışmayan etiket yerinde kalır", placeLabel(taken, { x0: 41, y0: 50, x1: 60, y1: 62 }, 12), 0);
}

/* the legend row */
const m = summary(reading, 5000);
check("okuma: yön, neden", [m.dir, m.frame, m.turn?.text, m.zone], ["down", "1d", "1d kırılım ↓", "discount %30"]);
check("okuma: kapanışa kalan süre", m.closes.map((c) => `${c.frame}:${c.left}`), ["1h:400", "1d:4000"]);
check("satır: yön, periyot, aralıktaki yer", summaryLine(m), "↓ 1d · discount %30");
check("yön yoksa", summaryLine(summary({ ...reading, direction: {}, bias: null, setup: null }, 5000)), "–");
check("ipucu: okumanın tamamı", summaryText(m, (t) => `t${t}`, String).split("\n"), [
  "Yön: ↓ Düşüş · 1d",
  "Neden: 1d kırılım ↓ · t400 · discount %30",
  "Geçersiz: 120 üstünde 1d kapanışı",
  "Kapanış: 1h 6 dk · 1d 1 sa 6 dk",
]);
check("geri sayım", [countdown(30), countdown(23 * 60 + 5), countdown(2 * 3600 + 14 * 60), countdown(26 * 3600)], ["<1 dk", "23 dk", "2 sa 14 dk", "1 g 2 sa"]);

if (failures) { console.log(`\n${failures} kontrol başarısız`); Deno.exit(1); }
console.log("\nhepsi geçti");
