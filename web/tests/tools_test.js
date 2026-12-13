// deno run --allow-read web/tests/tools_test.js
//
// Ladder drawings (Fibonacci, Gann) on a recording canvas: a rung outside the
// view gets no label, so rungs above or below it cannot pile up in a corner.
import { TOOLS, DEFAULT_STYLE } from "../tools.js";

let failed = 0;
const check = (name, ok, detail = "") => {
  if (!ok) { failed++; console.log(`✗ ${name} ${detail}`); }
};

// A canvas that remembers what text it was asked to write, and where.
function recorder() {
  const texts = [];
  const ctx = new Proxy({}, {
    get(target, k) {
      if (k === "fillText") return (text, x, y) => texts.push({ text, x, y, color: target.fillStyle });
      if (k === "measureText") return (s) => ({ width: s.length * 6 });
      if (k in target) return target[k];
      return () => {};
    },
    set(target, k, v) { target[k] = v; return true; },
  });
  return { ctx, texts };
}

const env = { w: 800, h: 400, chipBg: "#131313", fmt: (v) => v.toFixed(2), priceAt: (y) => 1000 - y };
const style = { color: "#2962ff", width: 1, dash: [4, 3] };
const ratio = (s) => s.text.split(/\s+/)[0];

{
  // 0 at the bottom of the view, 100 far above it: only the rungs that land
  // between 0 and 400 px are named.
  const { ctx, texts } = recorder();
  TOOLS.fibRetracement.draw(ctx, [{ x: -200, y: 380 }, { x: 300, y: -1200 }], style, env);
  const names = texts.map(ratio);
  check("fib: ekrandaki seviyeler yazılı", names.includes("0") && names.includes("0.236"), JSON.stringify(names));
  check("fib: ekran dışı seviye yazılmadı", !names.includes("1") && !names.includes("0.5"), JSON.stringify(names));
  check("fib: hiçbir etiket köşeye yığılmadı", texts.every((s) => s.y > 2), JSON.stringify(texts.map((s) => Math.round(s.y))));
}

{
  // Wholly on screen: every rung is named.
  const { ctx, texts } = recorder();
  TOOLS.fibRetracement.draw(ctx, [{ x: 100, y: 350 }, { x: 300, y: 50 }], style, env);
  check("fib: ekrandaki çizimde 8 etiket", texts.length === 8, String(texts.length));
}

{
  const { ctx, texts } = recorder();
  TOOLS.fibExtension.draw(ctx, [{ x: 100, y: 300 }, { x: 200, y: 200 }, { x: 300, y: 250 }], style, env);
  // span −100: 0 → 250, 1 → 150, 2.618 → −11.8 (off), 4.236 → −173.6 (off).
  const names = texts.map(ratio);
  check("fib uzantı: ekran dışı seviye yazılmadı", names.includes("1") && !names.includes("2.618") && !names.includes("4.236"), JSON.stringify(names));
}

{
  const { ctx, texts } = recorder();
  TOOLS.fibProjection.draw(ctx, [{ x: 100, y: 300 }, { x: 200, y: 100 }, { x: 300, y: 350 }], style, env);
  // span −200: 0.618 → 226.4, 1 → 150, 1.618 → 26.4, 2.618 → −173.6 (off).
  check("fib izdüşüm: ekran dışı seviye yazılmadı", texts.length === 3 && !texts.some((s) => ratio(s) === "2.618"), JSON.stringify(texts.map((s) => s.text)));
}

{
  // A level is written as TradingView writes it: the ratio, then the price.
  const { ctx, texts } = recorder();
  TOOLS.fibRetracement.draw(ctx, [{ x: 100, y: 350 }, { x: 300, y: 50 }], style, env);
  check("fib: etiket 0.618 (fiyat) biçiminde", texts.some((s) => /^0\.618 \(\d+\.\d{2}\)$/.test(s.text)), JSON.stringify(texts.map((s) => s.text)));
  check("fib: kendi rengi verilmiş çizim tek renk", new Set(texts.map((s) => s.color)).size === 1, JSON.stringify(texts.map((s) => s.color)));
}

{
  // Left at the default colour, each level takes TradingView's colour.
  const { ctx, texts } = recorder();
  TOOLS.fibRetracement.draw(ctx, [{ x: 100, y: 350 }, { x: 300, y: 50 }], { ...style, color: DEFAULT_STYLE.color }, env);
  check("fib: varsayılan renkte seviyeler renkli", new Set(texts.map((s) => s.color)).size >= 5, JSON.stringify(texts.map((s) => s.color)));
}

console.log(failed ? `${failed} hata` : "hepsi geçti");
if (failed) Deno.exit(1);
