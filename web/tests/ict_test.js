// Tests for ChartGo's ICT layer: which objects each view draws, what the
// strict filter lets through, what the card says, and how saved preferences
// are read.
//
//   deno run --allow-read web/tests/ict_test.js

import { readPrefs, shapes, passes, since, cardModel, cardLine, countdown, shortName, DEFAULTS } from "../ict.js";

let failures = 0;
function check(name, got, want) {
  const g = JSON.stringify(got), w = JSON.stringify(want);
  if (g === w) { console.log(`  ok    ${name}`); return; }
  failures++;
  console.log(`  BAŞARISIZ  ${name}: ${g} geldi, ${w} bekleniyordu`);
}

// A 5m chart reading: bias 1d (down), setup 1h. "Today" opened at 1000.
const inKZ = (zone = "1h FVG", align = "with") => ({ kz: "NY AM", zone, align });
const reading = {
  symbol: "binance:BTCUSDT", interval: "5m", at: 5000, price: 100, killzones: true,
  ladder: { chart: "5m", setup: "1h", bias: "1d" },
  direction: { frame: "1d", auto: "down", used: "down", position: 0.3, zone: "discount" },
  bias: {
    frame: "1d", trend: "down", breaks: [{ kind: "mss", dir: "down", price: 120, from: 10, at: 400, strong: true }],
    forming: { start: 1000, end: 9000, close: 100, break: { kind: "mss", dir: "up", price: 104, from: 600, at: 1000, strong: false } },
    range: { high: 130, highAt: 300, low: 90, lowAt: 500, eq: 110 },
  },
  setup: {
    frame: "1h", trend: "down", forming: { start: 4800, end: 5400, close: 100 },
    gaps: [
      { dir: "down", top: 118, bottom: 115, start: 700, known: 800, state: "open" },  // premium, short: kept
      { dir: "down", top: 108, bottom: 106, start: 710, known: 810, state: "open" },  // discount: not the right half
      { dir: "up", top: 98, bottom: 96, start: 720, known: 820, state: "open" },      // against the bias
      { dir: "up", top: 125, bottom: 122, start: 730, known: 830, state: "inverted", end: 900, inversion: { at: 900 } }, // IFVG facing down, premium
    ],
    pools: [
      { side: "bsl", price: 103, points: [100], known: 200 },
      { side: "bsl", price: 106, points: [110, 120], known: 210 },
      { side: "bsl", price: 140, points: [130], known: 220 },
      { side: "ssl", price: 95, points: [140], known: 230 },
      { side: "ssl", price: 99, points: [150], known: 240, takenAt: 3000 },
    ],
    breaks: [{ kind: "bos", dir: "down", price: 101, from: 2000, at: 3000, strong: false }],
  },
  crtFrame: "1h",
  crt: [
    { dir: "down", frame: "1h", start: 3600, mid: 4000, end: 4400, high: 104, low: 99, sweep: 105, target: 99, state: "open" },
    { dir: "up", frame: "1h", start: 100, mid: 200, end: 300, high: 120, low: 105, sweep: 104, target: 120, state: "hit", at: 600 },
  ],
  crtForming: { dir: "up", frame: "1h", start: 4400, mid: 4800, end: 5400, high: 101, low: 98, sweep: 97, target: 101, state: "forming" },
  midnight: { price: 102, at: 1200 },
  invalid: { price: 120, at: 10, known: 50 },
  ipda: [{ days: 20, high: 130, highAt: 300, low: 90, lowAt: 500 }, { days: 40, high: 135, highAt: 50, low: 90, lowAt: 500 }],
  draws: [{ price: 95, label: "1h SSL · PDL", side: "ssl", at: 140 }],
  gaps: [
    { dir: "down", top: 101, bottom: 100.5, start: 3000, known: 3015, state: "open", tag: inKZ() },
    { dir: "up", top: 99, bottom: 98, start: 3100, known: 3115, state: "open", tag: { zone: "1h FVG", align: "against" } }, // outside a killzone
    { dir: "down", top: 103, bottom: 102, start: 500, known: 515, state: "filled", end: 900, tag: inKZ() },
  ],
  pools: [
    { side: "bsl", price: 104, points: [3200], known: 3300, takenAt: 3500, swept: true, reach: 104.5, tag: inKZ("1h BSL") },
    { side: "ssl", price: 97, points: [3250], known: 3350 },
  ],
  breaks: [
    { kind: "mss", dir: "down", price: 101, from: 3400, at: 3600, strong: true, tag: inKZ() },
    { kind: "bos", dir: "down", price: 100, from: 3700, at: 3800, strong: false, tag: inKZ() },
    { kind: "mss", dir: "up", price: 99, from: 400, at: 600, strong: false, tag: inKZ("1h FVG", "against") }, // yesterday
  ],
  cisd: [
    { dir: "up", level: 99.5, from: 3700, extreme: 98, extremeAt: 3750, at: 3900, tag: inKZ("1h SSL", "against") },
    { dir: "down", level: 100.5, from: 4000, extreme: 104.5, extremeAt: 4100, at: 4200, tag: inKZ("1h BSL") },
    { dir: "up", level: 100.2, from: 4300, extreme: 99, extremeAt: 4350, at: 4400, tag: { align: "against" } }, // no zone
  ],
  smtWith: "binance:ETHUSDT",
  smt: [{ dir: "down", with: "binance:ETHUSDT", from: 3200, to: 3500, priceFrom: 103, priceTo: 104.5, known: 3600, tag: inKZ("1h BSL") }],
};

/* preferences */
check("kayıt yoksa varsayılanlar", readPrefs(null), DEFAULTS);
const old = readPrefs({ show: { fvg: false }, history: true, opts: { swing: 8, equalAtr: 0.2 }, crtFrame: "4h", smtWith: "yahoo:DX-Y.NYB" });
check("v1 kaydından ayarlar, CRT ve eş taşınır", [old.history, old.opts.swing, old.opts.equalAtr, old.opts.htfSwing, old.crtFrame, old.smtWith], [true, 8, 0.2, 3, "4h", "yahoo:DX-Y.NYB"]);
const odd = readPrefs({ mode: "xx", opts: { swing: 99, htfSwing: 0 }, crtFrame: "3h", smtWith: "a b;c", bias: { "binance:BTCUSDT": "up", x: "yan" }, show: { cisd: false, eq: "x" } });
check("geçersiz ayar yok sayılır", [odd.mode, odd.opts.swing, odd.opts.htfSwing, odd.crtFrame, odd.smtWith, odd.bias, odd.show.cisd, odd.show.eq],
  ["entry", 5, 3, "auto", "", { "binance:BTCUSDT": "up" }, false, true]);
check("BOS ve grafik likiditesi varsayılan kapalı", [DEFAULTS.show.bos, DEFAULTS.show.eliq, DEFAULTS.show.mss], [false, false, true]);

/* the filter */
check("sıkı: killzone ve bölge birlikte", [passes(inKZ(), reading, true), passes({ zone: "1h FVG" }, reading, true), passes({ kz: "NY AM" }, reading, true), passes(undefined, reading, true)], [true, false, false, false]);
check("killzone geçerli değilse (4h+) bölge yeter", passes({ zone: "1w FVG" }, { killzones: false }, true), true);
check("gevşek: hepsi", passes(undefined, reading, false), true);
check("bugün yön mumunun açılışından başlar", since(reading), 1000);

/* Yön */
let s = shapes(reading, readPrefs({ mode: "bias" }));
check("yön: EQ, NY 00:00, geçersiz", s.lines.map((l) => `${l.label}@${l.price}`), ["1d EQ@110", "NY 00:00@102", "1d geçersiz@120"]);
check("yön: geçersiz çizgisi yönün tersi renginde", s.lines[2].tone, "up");
check("yön: oluşan günlük mumun MSS adayı kesikli", s.breaks.map((b) => [b.label, b.candidate]), [["1d MSS adayı ↑", true]]);
check("yön: başka hiçbir şey", [s.boxes.length, s.ranges.length, s.marks.length, s.cisds.length, s.targets.length], [0, 0, 0, 0, 0]);

/* Kurulum */
s = shapes(reading, readPrefs({ mode: "setup" }));
check("kurulum: yalnız yön yönünde ve doğru yarıda FVG/IFVG, periyot etiketli", s.boxes.map((b) => `${b.label}:${b.top}`), ["1h FVG:118", "1h IFVG:125"]);
check("kurulum: en yakın ikişer alınmamış likidite", s.lines.filter((l) => l.layer === "setup" && l.tone === "liq").map((l) => l.label + "@" + l.price), ["1h BSL@103", "1h EQH@106", "1h SSL@95"]);
check("kurulum: son yapı kırılımı kalın katmanda", s.breaks.filter((b) => b.layer === "setup").map((b) => b.label), ["1h BOS"]);
check("kurulum: açık CRT ve oluşan CRT adayı", s.ranges.map((r) => r.label), ["1h CRT", "1h CRT adayı"]);
check("kurulum: IPDA aynı fiyatta birleşir", s.lines.filter((l) => l.label.startsWith("IPDA")).map((l) => l.label), ["IPDA 20 tepe", "IPDA 20·40 dip", "IPDA 40 tepe"]);
check("kurulum: hedef yönle", s.targets.map((t) => `${t.label}:${t.dir}`), ["1h SSL · PDL:down"]);
check("kurulum: giriş katmanı yok", [s.marks.length, s.cisds.length, s.smts.length], [0, 0, 0]);
const noDir = shapes({ ...reading, direction: {}, draws: [] }, readPrefs({ mode: "setup" }));
check("yön yokken bütün açık FVG'ler (en yakın dört)", noDir.boxes.map((b) => b.top), [98, 108, 118, 125]);
check("geçmiş açık: sonuçlanan CRT işaretiyle", shapes(reading, readPrefs({ mode: "setup", history: true })).ranges.map((r) => r.label), ["1h CRT", "1h CRT ✓", "1h CRT adayı"]);

/* Tam */
s = shapes(reading, readPrefs(null));
check("tam/sıkı: yalnız killzone + bölgedeki FVG", s.boxes.filter((b) => b.layer === "entry").map((b) => b.top), [101]);
check("tam/sıkı: süpürme işaretlenir", s.marks.map((m) => `${m.label}@${m.at}`), ["BSL@3500"]);
check("tam/sıkı: bugünkü MSS, BOS kapalı, dünkü yok", s.breaks.filter((b) => b.layer === "entry").map((b) => `${b.label}@${b.at}`), ["MSS@3600"]);
check("tam/sıkı: bölgedeki CISD'ler, yöne ters olan soluk", s.cisds.map((c) => `${c.dir}:${c.dim}`), ["up:true", "down:false"]);
check("tam: SMT eşin kısa adıyla", s.smts.map((d) => d.label), ["SMT · ETH"]);
s = shapes(reading, readPrefs({ strict: false, show: { bos: true } }));
check("tam/gevşek: hepsi, ters olan soluk", [s.boxes.filter((b) => b.layer === "entry").map((b) => `${b.top}:${!!b.dim}`), s.cisds.length], [["101:false", "99:true"], 3]);
check("tam/gevşek: BOS açılınca çizilir", s.breaks.filter((b) => b.layer === "entry").map((b) => b.label), ["MSS", "BOS"]);
s = shapes(reading, readPrefs({ history: true }));
check("geçmiş açık: dünkü tetik ve dolmuş FVG de", [s.breaks.filter((b) => b.layer === "entry").map((b) => b.at), s.boxes.filter((b) => b.layer === "entry").map((b) => `${b.top}:${b.end}`)],
  [[3600, 600], ["101:null", "103:900"]]);

/* the card */
let m = cardModel(reading, 5000);
check("kart: yön, periyot, neden", [m.dir, m.frame, m.why.map((r) => r.text)], ["down", "1d", ["1d MSS ↓", "discount %30"]]);
check("kart: son süzgeçten geçen tetik", [m.trigger.kind, m.trigger.dir, m.trigger.at, m.trigger.today], ["CISD", "down", 4200, true]);
check("kart: üç periyot hizalı → A+", [m.checks.map((c) => `${c.frame}:${c.ok}`), m.grade], [["1d:true", "1h:true", "5m:true"], "A+"]);
check("kart: hedef ve uzaklığı", [m.target.price, Math.round(m.target.pct)], [95, -5]);
check("kart: geçersiz seviye düşüşte üstünde", m.invalid, { price: 120, side: "üstünde" });
check("kart: kapanışa kalan süre, önce kurulum", m.closes.map((c) => `${c.frame}:${c.left}`), ["1h:400", "1d:4000"]);
check("kart: adaylar", m.pending, ["1d MSS ↑ adayı", "1h CRT ↑ adayı"]);
m = cardModel({ ...reading, setup: { ...reading.setup, trend: "up" }, crt: [] }, 5000);
check("kart: kurulum ters → B", m.grade, "B");
m = cardModel({ ...reading, cisd: reading.cisd.slice(0, 1), breaks: [] }, 5000);
check("kart: tetik yöne ters → kurulum ve yön tutar, not B", [m.trigger.dir, m.grade], ["up", "B"]);
m = cardModel({ ...reading, direction: { frame: "1d" } }, 5000);
check("kart: yön yoksa not ve hedef yok", [m.dir, m.grade, m.target, m.checks.length], ["", "", null, 0]);
check("kart tek satır", cardLine(cardModel(reading, 5000), (v) => `${v}`, (t) => `@${t}`), "↓ 1d A+ · Hedef 95 · 5m CISD ↓ @4200");
const takenIPDA = shapes({ ...reading, ipda: [{ days: 20, high: 130, highAt: 300, low: 90, lowAt: 500, lowTaken: true }] }, readPrefs({ mode: "setup" }));
check("alınmış IPDA ucu çizilmez", takenIPDA.lines.filter((l) => l.label.startsWith("IPDA")).map((l) => l.label), ["IPDA 20 tepe"]);
check("geri sayım", [countdown(30), countdown(23 * 60 + 5), countdown(2 * 3600 + 14 * 60), countdown(26 * 3600)], ["<1 dk", "23 dk", "2 sa 14 dk", "1 g 2 sa"]);
check("kısa adlar", ["yahoo:GBPUSD=X", "yahoo:SI=F", "yahoo:^NDX", "yahoo:DX-Y.NYB"].map(shortName), ["GBPUSD", "SI", "NDX", "DX-Y"]);

if (failures) { console.log(`\n${failures} kontrol başarısız`); Deno.exit(1); }
console.log("\nhepsi geçti");
