// deno run --allow-read web/tests/tools_test.js
//
// Drawings on a recording canvas: a ladder's rung outside the view gets no
// label (so none pile up in a corner), every fill of an area goes to the canvas
// behind the candles when there is one, the theme's tokens colour a stored
// style, a zone is named past its drawn stretch, and no tool throws on odd points.
import { TOOLS, DEFAULT_STYLE, PALETTE, lookOf, tradeFrom, tradeWith } from "../tools.js";

let failed = 0;
const check = (name, ok, detail = "") => {
  if (!ok) { failed++; console.log(`✗ ${name} ${detail}`); }
};

// A canvas that remembers what it was asked to write and paint, and where.
// A fill's size is the box of the path (or rectangle) it filled.
function recorder() {
  const texts = [], strokes = [], fills = [];
  let box = null;
  const reach = (x, y) => {
    if (!box) box = { x0: x, y0: y, x1: x, y1: y };
    box.x0 = Math.min(box.x0, x); box.x1 = Math.max(box.x1, x);
    box.y0 = Math.min(box.y0, y); box.y1 = Math.max(box.y1, y);
  };
  const paths = {
    beginPath: () => { box = null; },
    moveTo: reach, lineTo: reach,
    quadraticCurveTo: (cx, cy, x, y) => { reach(cx, cy); reach(x, y); },
    arcTo: (x1, y1, x2, y2) => { reach(x1, y1); reach(x2, y2); },
    arc: (x, y, r) => { reach(x - r, y - r); reach(x + r, y + r); },
    ellipse: (x, y, rx, ry) => { reach(x - rx, y - ry); reach(x + rx, y + ry); },
    rect: (x, y, w, h) => { reach(x, y); reach(x + w, y + h); },
    roundRect: (x, y, w, h) => { reach(x, y); reach(x + w, y + h); },
  };
  const ctx = new Proxy({}, {
    get(target, k) {
      if (k === "fillText") return (text, x, y) => texts.push({ text, x, y, color: target.fillStyle });
      if (k === "measureText") return (s) => ({ width: s.length * 6 });
      if (k === "stroke") return () => strokes.push(target.strokeStyle);
      if (k === "fillRect") return (x, y, w, h) => fills.push({ style: target.fillStyle, x, y, w, h });
      if (k === "fill") return () => box && fills.push({ style: target.fillStyle, x: box.x0, y: box.y0, w: box.x1 - box.x0, h: box.y1 - box.y0 });
      if (k in paths) return paths[k];
      if (k in target) return target[k];
      return () => {};
    },
    set(target, k, v) { target[k] = v; return true; },
  });
  return { ctx, texts, strokes, fills };
}

const env = { w: 800, h: 400, chipBg: "#131313", fmt: (v) => v.toFixed(2), priceAt: (y) => 1000 - y };
const style = { color: "#2962ff", width: 1, dash: [4, 3] };
const rgb = (c) => String(c).match(/^rgba\((\d+),(\d+),(\d+)/)?.slice(1).join(",");

// A ladder names each rung with two words, its ratio and then its price; read
// here by ratio, whatever order they were written in.
const rungs = (texts) => texts.filter((_, i) => i % 2 === 0).map((s, i) => ({ ratio: s.text, price: texts[2 * i + 1]?.text, x: s.x, y: s.y })).sort((a, b) => a.ratio - b.ratio);
const names = (texts) => rungs(texts).map((r) => r.ratio);

{
  // 0 at the bottom of the view, 100 far above it: only the rungs that land
  // between 0 and 400 px are named.
  const { ctx, texts } = recorder();
  TOOLS.fibRetracement.draw(ctx, [{ x: -200, y: 380 }, { x: 300, y: -1200 }], style, env);
  const named = names(texts);
  check("fib: ekrandaki seviyeler yazılı", named.includes("0") && named.includes("0.236"), JSON.stringify(named));
  check("fib: ekran dışı seviye yazılmadı", !named.includes("1") && !named.includes("0.5"), JSON.stringify(named));
  check("fib: hiçbir etiket köşeye yığılmadı", texts.every((s) => s.y > 2), JSON.stringify(texts.map((s) => Math.round(s.y))));
}

{
  // Wholly on screen: every rung is named once, with the price it lands on.
  const { ctx, texts } = recorder();
  TOOLS.fibRetracement.draw(ctx, [{ x: 100, y: 350 }, { x: 300, y: 50 }], style, env);
  const got = rungs(texts);
  const want = [0, 0.236, 0.382, 0.5, 0.618, 0.705, 0.79, 1];
  check("fib: ekrandaki çizimde her seviye bir kez, ardından fiyatı", got.length === 8 && texts.length === 16 && want.every((r, i) => got[i].ratio === String(r)
    && got[i].price === env.fmt(env.priceAt(350 - 300 * r))), JSON.stringify(texts.map((s) => s.text)));
}

{
  const { ctx, texts } = recorder();
  TOOLS.fibExtension.draw(ctx, [{ x: 100, y: 300 }, { x: 200, y: 200 }, { x: 300, y: 250 }], style, env);
  // span −100: 0 → 250, 1 → 150, 2.618 → −11.8 (off), 4.236 → −173.6 (off).
  const named = names(texts);
  check("fib uzantı: ekran dışı seviye yazılmadı", named.includes("1") && !named.includes("2.618") && !named.includes("4.236"), JSON.stringify(named));
}

{
  const { ctx, texts } = recorder();
  TOOLS.fibProjection.draw(ctx, [{ x: 100, y: 300 }, { x: 200, y: 100 }, { x: 300, y: 350 }], style, env);
  // span −200: 0.618 → 226.4, 1 → 150, 1.618 → 26.4, 2.618 → −173.6 (off).
  check("fib izdüşüm: ekran dışı seviye yazılmadı", names(texts).join() === "0.618,1,1.618", JSON.stringify(texts.map((s) => s.text)));
}

{
  // On a short leg the names keep a line's height between them, the ends first;
  // every rung is still drawn.
  const { ctx, texts, strokes } = recorder();
  TOOLS.fibRetracement.draw(ctx, [{ x: 300, y: 200 }, { x: 400, y: 140 }], style, env);
  const got = rungs(texts), ys = got.map((r) => r.y).sort((a, b) => a - b);
  check("fib: kısa ayakta adlar üst üste binmez, uçlar yazılı", got.length < 8 && names(texts).includes("0") && names(texts).includes("1") && names(texts).includes("0.618")
    && ys.every((y, i) => !i || y - ys[i - 1] >= 14), JSON.stringify(got));
  check("fib: adı yazılmayan seviyenin de çizgisi var", strokes.length >= 8, String(strokes.length));
}

{
  // The symbol's line lies over the canvas: a name that would be under it
  // stands beside it.
  const { ctx, texts } = recorder();
  TOOLS.fibRetracement.draw(ctx, [{ x: 10, y: 350 }, { x: 300, y: 20 }], style, { ...env, legend: { right: 400, bottom: 40 } });
  const got = rungs(texts), top = got.find((r) => r.ratio === "1");
  check("fib: sembol satırının altına düşen ad onun yanında", top.x > 400 && got.filter((r) => r.ratio !== "1").every((r) => r.x < 100), JSON.stringify(got));
  const phone = recorder();
  TOOLS.fibRetracement.draw(phone.ctx, [{ x: 10, y: 350 }, { x: 300, y: 20 }], style, { ...env, w: 310, legend: { right: 270, bottom: 40 } });
  check("fib: yanında yer yoksa altında kalacak ad yazılmaz", !names(phone.texts).includes("1") && names(phone.texts).includes("0"), JSON.stringify(rungs(phone.texts)));
}

{
  // A colour of its own paints the whole ladder in it: rungs, wash and words.
  const { ctx, texts, strokes, fills } = recorder();
  const under = recorder();
  TOOLS.fibRetracement.draw(ctx, [{ x: 100, y: 350 }, { x: 300, y: 50 }], { ...style, color: "#ff9800" }, { ...env, under: under.ctx, platform: true });
  const mine = (c) => c === "#ff9800" || rgb(c) === "255,152,0";
  check("fib: kendi rengi verilmiş çizim tek renk", texts.every((s) => mine(s.color)) && strokes.every(mine) && under.fills.length > 0 && under.fills.every((f) => mine(f.style)),
    JSON.stringify({ texts: texts.map((s) => s.color), strokes, wash: under.fills.map((f) => f.style) }));
  check("fib: boya mumların altına gitti", fills.length === 0, JSON.stringify(fills));
}

{
  // One colour with a stronger band; TradingView's colours only on its theme.
  const ink = { ...style, color: DEFAULT_STYLE.color, ink: true };
  const one = recorder(), many = recorder(), picked = recorder();
  TOOLS.fibRetracement.draw(one.ctx, [{ x: 100, y: 350 }, { x: 300, y: 50 }], ink, env);
  check("fib: tema dışında varsayılan renk tek renk", new Set(one.texts.map((s) => s.color)).size === 1, JSON.stringify(one.texts.map((s) => s.color)));
  TOOLS.fibRetracement.draw(many.ctx, [{ x: 100, y: 350 }, { x: 300, y: 50 }], ink, { ...env, platform: true });
  const tv = ["#787b86", "#f23645", "#ff9800", "#4caf50", "#089981", "#00bcd4"];
  check("fib: TradingView temasında varsayılan renkte seviyeler TradingView'in renginde",
    new Set(many.texts.map((s) => s.color)).size >= 5 && many.texts.every((s) => tv.includes(s.color)) && ["#f23645", "#ff9800", "#4caf50", "#089981"].every((c) => many.strokes.includes(c)),
    JSON.stringify({ texts: many.texts.map((s) => s.color), strokes: many.strokes }));
  TOOLS.fibRetracement.draw(picked.ctx, [{ x: 100, y: 350 }, { x: 300, y: 50 }], { ...style, color: "#9c27b0" }, { ...env, platform: true });
  check("fib: TradingView temasında da seçilen renk geçerli", new Set(picked.texts.map((s) => s.color)).size === 1, JSON.stringify(picked.texts.map((s) => s.color)));
}

// What a drawing washes goes behind the candles, when there is a canvas for it.
{
  const fullEnv = {
    ...env, bg: "#101010", ink: "#00ffff", up: "#00ff00", down: "#ff0000", dpr: 1, plot: { w: 800, h: 400 },
    barsBetween: (a, b) => Math.round((b - a) / 10), timeAt: (x) => 1.7e9 + x * 60, regression: () => null, tags: [], after: [], labels: [],
  };
  const magenta = { ...DEFAULT_STYLE, color: "#ff00ff", fill: 0.2 };
  // The area fills are the ones in the drawing's colours (or the gains' and the
  // losses'); the labels' and the dots' are of the ground and of the ink.
  const wash = (f) => ["255,0,255", "0,255,0", "255,0,0"].includes(rgb(f.style)) && f.w * f.h > 100;
  const cases = {
    rectangle: [[{ x: 100, y: 100 }, { x: 300, y: 250 }]],
    ellipse: [[{ x: 100, y: 100 }, { x: 300, y: 250 }]],
    parallelChannel: [[{ x: 100, y: 100 }, { x: 300, y: 150 }, { x: 300, y: 250 }]],
    fvg: [[{ x: 100, y: 100 }, { x: 200, y: 160 }]],
    longPosition: [[{ x: 100, y: 200 }, { x: 250, y: 260 }, { x: 250, y: 100 }]],
    measure: [[{ x: 100, y: 100 }, { x: 300, y: 250 }]],
  };
  for (const [tool, [pts]] of Object.entries(cases)) {
    const withUnder = recorder(), top = recorder(), bare = recorder();
    TOOLS[tool].draw(top.ctx, pts, magenta, { ...fullEnv, under: withUnder.ctx });
    TOOLS[tool].draw(bare.ctx, pts, magenta, fullEnv);
    check(`${tool}: boya mumların altındaki tuvale`, withUnder.fills.some(wash) && !top.fills.some(wash), JSON.stringify({ under: withUnder.fills.length, top: top.fills.filter(wash) }));
    check(`${tool}: alt tuval yoksa yine boyar`, bare.fills.some(wash));
  }
}

// A zone left in ink is the direction's colour and runs on to the right.
{
  const zoneEnv = { ...env, up: "#00ff00", down: "#ff0000", dpr: 1 };
  const pts = [{ x: 100, y: 100 }, { x: 200, y: 160 }];
  const ink = { ...DEFAULT_STYLE, ink: true };
  const reach = (e, st = ink) => { const u = recorder(); TOOLS.fvg.draw(recorder().ctx, pts, st, { ...e, under: u.ctx }); return u.fills; };
  const live = reach({ ...zoneEnv, zoneUp: true });
  check("bölge: renksiz bölge yönün rengini alır", live.every((f) => rgb(f.style) === "0,255,0") && reach({ ...zoneEnv, zoneUp: false }).every((f) => rgb(f.style) === "255,0,0"));
  check("bölge: seçilen renk yönü yener", reach({ ...zoneEnv, zoneUp: true }, { ...DEFAULT_STYLE, color: "#ff00ff", ink: false }).every((f) => rgb(f.style) === "255,0,255"));
  check("bölge: canlı bölge sağ kenara kadar uzar", Math.max(...live.map((f) => f.x + f.w)) === 800, JSON.stringify(live));
  const filled = reach({ ...zoneEnv, zoneUp: true, zoneFilledAt: 500 });
  check("bölge: dolan bölge dolduğu mumda biter", Math.max(...filled.map((f) => f.x + f.w)) === 500, JSON.stringify(filled));
}

{
  const css = (t) => ({ "--accent": "#111111", "--up": "#00aa00", "--text-2": "#222222" })[t];
  const a = lookOf({ color: DEFAULT_STYLE.color, width: 3 }, css);
  check("lookOf: varsayılan renk temanın mürekkebi", a.color === "#111111" && a.ink === true && a.width === 3, JSON.stringify(a));
  check("lookOf: büyük harfli varsayılan da mürekkep", lookOf({ color: "#4C8DFF" }, css).ink === true);
  const green = PALETTE.find((c) => c.token === "--up").color;
  const b = lookOf({ color: green }, css);
  check("lookOf: paletteki renk temanın kendi rengi, mürekkep değil", b.color === "#00aa00" && b.ink === false, JSON.stringify(b));
  check("lookOf: palet dışı renk olduğu gibi", lookOf({ color: "#123456" }, css).color === "#123456" && lookOf({ color: "#123456" }, css).ink === false);
  check("lookOf: temada karşılığı olmayan palet rengi kendi değerinde kalır", lookOf({ color: PALETTE[1].color }, css).color === PALETTE[1].color);
  const none = [lookOf(undefined, css), lookOf(null, css), lookOf({}, css)];
  check("lookOf: stil yoksa varsayılan, hata vermez", none.every((x) => x.color === "#111111" && x.ink && x.width === DEFAULT_STYLE.width), JSON.stringify(none));
}

// A zone's name stands just past what was drawn; filled at once, it is still named.
{
  const zoneEnv = { ...env, up: "#00ff00", down: "#ff0000", dpr: 1 };
  const pts = [{ x: 100, y: 100 }, { x: 200, y: 160 }];
  for (const [tool, name] of [["fvg", "FVG"], ["orderBlock", "OB"], ["breaker", "BRK"]]) {
    const nameOf = (e) => { const r = recorder(); TOOLS[tool].draw(r.ctx, pts, { ...DEFAULT_STYLE, ink: true }, { ...zoneEnv, ...e }); return r.texts.filter((s) => s.text === name); };
    const live = nameOf({});
    check(`${name}: canlı bölgenin adı çizilen kısmın sağında`, live.length === 1 && live[0].x >= 200, JSON.stringify(live));
    const now = nameOf({ zoneFilledAt: 200 });
    check(`${name}: hemen dolan bölge de adını taşır`, now.length === 1 && now[0].x < 200, JSON.stringify(now));
    const soon = nameOf({ zoneFilledAt: 230 });
    check(`${name}: dar yer kalan bölge adını kenarında yazar`, soon.length === 1 && soon[0].x < 200, JSON.stringify(soon));
  }
}

// The slider's every step is a step: less of it never washes stronger.
{
  const alpha = (fill, ink) => { const u = recorder(); TOOLS.rectangle.draw(recorder().ctx, [{ x: 100, y: 100 }, { x: 300, y: 250 }], { ...DEFAULT_STYLE, fill, ink }, { ...env, dpr: 1, under: u.ctx }); return Number(u.fills[0]?.style.match(/,([\d.e-]+)\)$/)?.[1] ?? 0); };
  for (const ink of [true, false]) {
    const steps = Array.from({ length: 26 }, (_, i) => alpha(i * 0.02, ink));
    check(`dolgu kaydırıcısı her adımda artar (${ink ? "temanın rengi" : "seçilen renk"})`, steps.every((v, i) => !i || v > steps[i - 1]), JSON.stringify(steps));
  }
}

// A band too thin to hold its name has it on the side the price is not.
{
  const thin = (up) => { const r = recorder(); TOOLS.fvg.draw(r.ctx, [{ x: 100, y: 100 }, { x: 200, y: 106 }], { ...DEFAULT_STYLE, ink: true }, { ...env, up: "#00ff00", down: "#ff0000", dpr: 1, zoneUp: up }); return r.texts[0]; };
  check("ince bölge: ad fiyatın olmadığı yanda", thin(true)?.y > 106 && thin(false)?.y < 100, JSON.stringify([thin(true), thin(false)]));
}

// Beside a position at the right edge the entry is named before the box, not
// over the ratio in its middle.
{
  const at = (x0, x1) => { const r = recorder(); TOOLS.shortPosition.draw(r.ctx, [{ x: x0, y: 200 }, { x: x1, y: 120 }, { x: x1, y: 300 }], { ...DEFAULT_STYLE, ink: true }, { ...env, up: "#00ff00", down: "#ff0000", ink: "#ffffff", dpr: 1 }); return r.texts; };
  const entry = (list) => list.find((s) => s.text === "Giriş"), ratio = (list) => list.find((s) => /R$/.test(s.text));
  const mid = at(200, 400), edge = at(600, 780), wide = at(40, 780);
  check("pozisyon: giriş kutunun yanında, oranın üstünde değil", entry(mid)?.x >= 400 && entry(edge)?.x < 600 && !entry(wide) && [mid, edge, wide].every(ratio), JSON.stringify([entry(mid), entry(edge), entry(wide)]));
}

// What a drawing says leaves the view with it instead of standing at the edge.
{
  const seen = (s) => s.x + s.text.length * 6 > 0 && s.x < env.w && s.y > 0 && s.y < env.h;
  const far = { ...env, bg: "#101010", up: "#00ff00", down: "#ff0000", dpr: 1, barsBetween: () => 3, timeAt: (x) => 1.7e9 + x * 60, regression: () => null };
  for (const tool of ["text", "callout", "priceLabel", "flag", "measure", "infoLine", "longPosition", "marketStructure", "horizontal", "liquidity", "fvg"]) {
    const kept = [[-3000, -900], [4000, -900], [-3000, 1500]].flatMap(([x, y]) => {
      const r = recorder(); TOOLS[tool].draw(r.ctx, [0, 1, 2].slice(0, TOOLS[tool].points).map((i) => ({ x: x + i * 60, y: y + i * 20 })), { ...DEFAULT_STYLE, text: "not" }, { ...far, zoneFilledAt: x + 200 }); return r.texts.filter(seen);
    });
    check(`${tool}: ekrandan çıkan çizimin yazısı kenarda kalmaz`, kept.length === 0, JSON.stringify(kept));
  }
}

// No tool throws on points that a gesture or a stale price can leave.
{
  const dense = {
    ...env, bg: "#101010", ink: "#00ffff", up: "#00ff00", down: "#ff0000", muted: "#888888", dpr: 2, plot: { w: 800, h: 400 },
    barsBetween: (a, b) => Math.round((b - a) / 10), timeAt: (x) => 1.7e9 + x * 60, tags: [], after: [], labels: [],
    regression: (x0, x1) => (x0 === x1 ? null : { a: 200, b: 0.1, dev: 10 }),
  };
  const looks = [{ ...DEFAULT_STYLE, ink: true }, { ...DEFAULT_STYLE, color: "#ff00ff", dash: [4, 3], width: 4 }];
  const at = (n, x, y) => Array.from({ length: n }, () => ({ x, y }));
  const spread = (n, x, y) => Array.from({ length: n }, (_, i) => ({ x: x + (i % 2) * 1e7, y: y - i * 1e7 }));
  for (const [id, def] of Object.entries(TOOLS)) {
    const many = def.points < 0;
    const counts = many ? [1, 2, 3, 6] : [def.points];
    const sets = [];
    for (const n of counts) sets.push(["eş noktalar", at(n, 300, 200)], ["ekran dışı", spread(n, -1e9, 1e9)], ["çok uzak", spread(n, 1e12, -1e12)]);
    const errs = [];
    for (const [what, pts] of sets) {
      for (const fx of [dense, { ...dense, under: recorder().ctx }]) {
        for (const st of looks) {
          try { def.draw(recorder().ctx, pts, st, fx); } catch (e) { errs.push(`${what} (${pts.length} nokta): ${String(e?.stack || e).split("\n").slice(0, 2).join(" | ")}`); }
        }
      }
    }
    check(`${id}: eş, ekran dışı ve eksik noktalarda hata vermez`, errs.length === 0, errs[0]);
  }
}

// A position is put down whole: the stop on the side it loses, the target twice as
// far on the other, ending together; pulled, it takes the price it was pulled to.
{
  const prices = (p) => p.map((q) => q.price).join(), entry = { time: 100, price: 50 };
  check("long: stop altta, hedef üstte", prices(tradeFrom(entry, 1, 5, 200)) === "50,45,60");
  check("short: stop üstte, hedef altta", prices(tradeFrom(entry, -1, 5, 200)) === "50,55,40");
  check("short yukarı çekilince stop orada, aşağı çekilince hedef orada",
    prices(tradeFrom(entry, -1, 5, 200, 58)) === "50,58,34" && prices(tradeFrom(entry, -1, 5, 200, 30)) === "50,60,30");
  const short = tradeFrom(entry, -1, 5, 200);
  check("stop girişi geçemez, bir adım üstünde kalır", prices(tradeWith(short, 1, { time: 220, price: 20 }, 0.5)) === "50,50.5,40");
  check("hedef girişi geçemez", prices(tradeWith(short, { axis: "price", index: 2 }, { time: 0, price: 70 }, 0.5)) === "50,55,49.5");
  check("giriş stop ile hedefin arasında kalır", prices(tradeWith(short, 0, { time: 90, price: 99 }, 0.5)) === "54.5,55,40");
  const ends = (p) => p.map((q) => q.time).join();
  check("çizgi yalnız fiyatta, kenar yalnız zamanda taşınır; iki uç birlikte biter",
    ends(tradeWith(short, { axis: "price", index: 1 }, { time: 999, price: 57 }, 0.5)) === "100,200,200" && ends(tradeWith(short, { axis: "time", index: 1 }, { time: 260, price: 1 }, 0.5)) === "100,260,260"
    && prices(tradeWith(short, { axis: "time", index: 1 }, { time: 260, price: 1 }, 0.5)) === "50,55,40");
  check("kutu girişinden önce bitmez", ends(tradeWith(short, 2, { time: 20, price: 41 }, 0.5)) === "100,100,100");
  // One drawn before with its stop under the entry pays upwards, whatever it is called.
  check("eski çizimde yön noktalardan okunur", prices(tradeWith([entry, { time: 200, price: 45 }, { time: 210, price: 60 }], 1, { time: 200, price: 70 }, 0.5)) === "50,49.5,60");
}

console.log(failed ? `${failed} hata` : "hepsi geçti");
if (failed) Deno.exit(1);
