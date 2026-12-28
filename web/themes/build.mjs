// Writes web/themes.css: every theme's colour tokens, from the palettes below.
//
//   node web/themes/build.mjs
//
// A palette is the dozen colours a theme was designed in. The tokens the
// panel reads — the raised grounds, the text that has to stay legible on
// them, the ink on a filled button, the indicators' lines — are worked out
// from those, so a theme cannot forget one or drift from the others.
// web/tests/themes_test.js holds the result to WCAG AA and the file to this
// script. Not embedded: only themes.css ships.
import { writeFileSync } from "node:fs";
import { DEFAULT_THEME } from "../themes.js";

/* ── colour ──────────────────────────────────────────────────────────── */

const channels = (hex) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255);
const linear = (v) => (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4);
const gamma = (v) => (v <= 0.0031308 ? 12.92 * v : 1.055 * v ** (1 / 2.4) - 0.055);
const luminance = (hex) => { const [r, g, b] = channels(hex).map(linear); return 0.2126 * r + 0.7152 * g + 0.0722 * b; };

// contrast is WCAG's ratio of two colours, 1 to 21.
export function contrast(a, b) {
  const [x, y] = [luminance(a), luminance(b)].sort((p, q) => q - p);
  return (x + 0.05) / (y + 0.05);
}

// over is a colour laid on a ground at a strength, as color-mix paints it.
export const over = (color, ground, alpha) => hexOf(channels(color).map((v, i) => v * alpha + channels(ground)[i] * (1 - alpha)));
const hexOf = (rgb) => "#" + rgb.map((v) => Math.round(Math.min(1, Math.max(0, v)) * 255).toString(16).padStart(2, "0")).join("");

// OKLCH: lightness steps that look even, which sRGB's do not.
export function toLab(hex) {
  return labOf(channels(hex).map(linear));
}
function labOf([r, g, b]) {
  const l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b);
  const m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b);
  const s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b);
  const A = 1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s;
  const B = 0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s;
  return [0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s, A, B];
}
function toLch(hex) {
  const [L, a, b] = toLab(hex);
  return { L, C: Math.hypot(a, b), H: Math.atan2(b, a) };
}
// seen is a colour as an eye without red or without green cones takes it
// (Viénot 1999), in the same space.
const CONES = { protan: [[0.11238, 0.88762, 0], [0.11238, 0.88762, 0], [0.00401, -0.00401, 1]], deutan: [[0.29275, 0.70725, 0], [0.29275, 0.70725, 0], [-0.02234, 0.02234, 1]] };
export function seen(hex, kind) {
  const c = channels(hex).map(linear);
  return labOf(CONES[kind].map((row) => Math.max(0, row.reduce((sum, k, i) => sum + k * c[i], 0))));
}
function fromLch({ L, C, H }) {
  const a = C * Math.cos(H), b = C * Math.sin(H);
  const l = (L + 0.3963377774 * a + 0.2158037573 * b) ** 3;
  const m = (L - 0.1055613458 * a - 0.0638541728 * b) ** 3;
  const s = (L - 0.0894841775 * a - 1.291485548 * b) ** 3;
  return [4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s, -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s, -0.0041960771 * l - 0.7034186147 * m + 1.707614701 * s];
}
// paint is an OKLCH colour as hex, its chroma let down until sRGB holds it.
function paint(c) {
  for (let C = c.C; ; C -= 0.004) {
    const rgb = fromLch({ ...c, C: Math.max(0, C) });
    if (C <= 0 || rgb.every((v) => v > -0.0005 && v < 1.0005)) return hexOf(rgb.map((v) => gamma(Math.min(1, Math.max(0, v)))));
  }
}
const lift = (hex, by) => { const c = toLch(hex); return paint({ ...c, L: Math.min(1, Math.max(0, c.L + by)) }); };

// legible keeps a colour when it reads on every ground given, and otherwise
// moves its lightness — away from the ground, no further than it has to.
function legible(hex, grounds, target, dark) {
  const c = toLch(hex);
  for (let L = c.L; L >= 0 && L <= 1; L += dark ? 0.004 : -0.004) {
    const out = L === c.L ? hex : paint({ ...c, L });
    if (grounds.every((g) => contrast(out, g) >= target)) return out;
  }
  throw new Error(`${hex}: ${target}:1 tutmuyor (${grounds.join(", ")})`);
}
// hue is a line's colour on a ground: the hue given, as strong as sRGB holds
// it at the lightness that reaches the contrast.
function hue(deg, C, bg, target, dark) {
  for (let L = dark ? 0.5 : 0.85; ; L += dark ? 0.004 : -0.004) {
    const out = paint({ L, C, H: (deg * Math.PI) / 180 });
    if (contrast(out, bg) >= target) return out;
  }
}
// inkOn is the text a filled button or badge takes: whichever reads better.
const inkOn = (fill, choices) => choices.reduce((best, c) => (contrast(c, fill) > contrast(best, fill) ? c : best));

/* ── palettes ────────────────────────────────────────────────────────── */

// bg what is written on: a block, a pane, the chart · ink its text · mid, t2,
// t3 quieter text · hair, dash its lines · grid the chart's · edge a drawn
// box's outline · up, down, live · page the ground the blocks stand on, s2, s3
// the raised ones, where they are not worked out · chart its own, where it is
// not bg · outlined for a theme that draws a line round a block, not a tone.
const P = (dark, bg, ink, mid, t2, t3, hair, dash, grid, edge, up, down, live, more = {}) =>
  ({ dark, bg, ink, mid, t2, t3, hair, dash, grid, edge, up, down, live, ...more });

export const PALETTES = {
  kagit: P(false, "#ffffff", "#111214", "#3f3f46", "#52525b", "#6b6b73", "#e7e7e4", "#cfcfcb", "#f0f0ee", "#a1a1aa", "#06806b", "#cc2f3c", "#b26a00", { page: "#f1f1ee", s2: "#f6f6f4", s3: "#e4e4e0" }),
  krem: P(false, "#f5efe4", "#0f0c0a", "#3a3530", "#524e47", "#6c6660", "#dfd9d2", "#c4beb7", "#eae4dd", "#b0aaa3", "#007455", "#ac181f", "#be7500"),
  tas: P(false, "#eceef1", "#080a0d", "#31363a", "#4a4e53", "#62676c", "#d4d9df", "#b9bec4", "#dfe4ea", "#a5aab0", "#007354", "#aa171e", "#bc7400"),
  adacayi: P(false, "#edf1ea", "#0b0d0a", "#333830", "#4b5049", "#646961", "#d6dcd3", "#bcc1b9", "#e1e7de", "#a7ada5", "#007455", "#ac191f", "#be7500"),
  pudra: P(false, "#f8eff0", "#120d0e", "#3e3536", "#574d4e", "#716666", "#e5d8d9", "#cabebe", "#f0e3e4", "#b6a9aa", "#007556", "#ad1a20", "#bf7600"),
  sepya: P(false, "#f2e8d5", "#36291b", "#4b3e30", "#5f5244", "#726456", "#e1d1c1", "#c6b7a7", "#ecdccc", "#b2a494", "#007152", "#ab171e", "#b97000"),
  los: P(true, "#23272d", "#d5d8dd", "#bac1c7", "#a1a8ae", "#8b9197", "#30363b", "#42474d", "#292f34", "#50565b", "#45c99f", "#fb5757", "#e6a53b"),
  // Lamplight: amber ink and little blue light, the indicators' lines
  // included — their hues come from the warm half of the wheel.
  kehribar: P(true, "#16110a", "#f5bc75", "#d3a76e", "#b49369", "#957d61", "#332d26", "#3e3730", "#332d26", "#4c463e", "#a0b340", "#d8592f", "#6cad7a",
    { hues: { blue: 95, orange: 55, violet: 15, cyan: 150, lime: 122 } }),
  kontrast: P(false, "#ffffff", "#000000", "#262627", "#363637", "#505051", "#8f8f90", "#8f8f90", "#d2d2d3", "#767677", "#006446", "#9e0012", "#ad6500", { page: "#ffffff", outlined: true }),
  grafit: P(true, "#1a1b1d", "#efeff1", "#c9cacd", "#a6a8aa", "#87898b", "#2d2e30", "#3c3e40", "#2d2e30", "#4b4c4e", "#4fd1a6", "#f04c4e", "#f2af48"),
  gece: P(true, "#141311", "#e9e7e4", "#c7c2be", "#a5a19c", "#86837e", "#302d2a", "#3c3935", "#302d2a", "#4a4743", "#46caa0", "#e94649", "#eba840"),
  lacivert: P(true, "#0e1628", "#e3ebf6", "#bac7d9", "#98a5b7", "#7b8698", "#242e3d", "#313c4b", "#242e3d", "#3f4a59", "#4acda2", "#ec484b", "#edab42"),
  orman: P(true, "#0f1914", "#e4ede7", "#bacac0", "#98a89e", "#7a8a81", "#24312a", "#313e36", "#24312a", "#3f4d45", "#4acda2", "#ec494b", "#eeab43"),
  murdum: P(true, "#1a1220", "#efe7f0", "#cdc1d0", "#ab9fae", "#8d818f", "#342a36", "#413743", "#342a36", "#4f4552", "#49cca1", "#eb474a", "#ecaa41"),
  // The page and the chart, which fill the screen, stay black: a black pixel is
  // one that is off. Only what stands on them is lit.
  oled: P(true, "#111111", "#e8e8e8", "#b8b8b8", "#989898", "#7b7b7b", "#2e2e2e", "#313131", "#2e2e2e", "#404040", "#38bf95", "#de3b40", "#df9d32",
    { page: "#000000", chart: "#000000" }),
};

// Blue up and orange down, for an eye that does not tell green from red: the
// pair stays apart in every kind of colour blindness (themes_test.js).
const BLUE_ORANGE = {
  kagit: ["#156ec0", "#b95500"], krem: ["#0164b6", "#af4a00"], tas: ["#0063b5", "#ae4900"], adacayi: ["#0164b6", "#af4a00"],
  pudra: ["#0365b7", "#b04b00"], sepya: ["#0060b1", "#aa4600"], los: ["#66b8ff", "#df7617"], kehribar: ["#63b5ff", "#d56e00"],
  kontrast: ["#0057a6", "#9c3900"], gece: ["#64b6ff", "#d66f01"], lacivert: ["#67b9ff", "#d97109"], grafit: ["#6cbdff", "#dd7413"],
  orman: ["#67b9ff", "#d97109"], murdum: ["#66b8ff", "#d87006"], oled: ["#57a9ff", "#cb6500"],
};

/* ── tokens ──────────────────────────────────────────────────────────── */

// TINT is how strong a gain's or a loss's own colour is laid behind it
// (style.css .bk-win); the text on it has to read all the same.
export const TINT = 0.12;
// CHOSEN is how strong the ink is laid behind what is picked (--accent-dim).
export const CHOSEN = 0.08;

function tokensOf(p) {
  const { dark, bg } = p, chart = p.chart || bg;
  // Blocks are told apart by their tone and not by a line round them: the page
  // lies a step under them, a control in one is filled a step or two over it.
  const page = p.page || lift(bg, dark ? -0.034 : -0.036);
  const s2 = p.s2 || lift(bg, dark ? 0.038 : -0.024), s3 = p.s3 || lift(bg, dark ? 0.08 : -0.066);
  const read = (c, grounds, target = 4.5) => legible(c, grounds, target, dark);
  // A chosen row or the next release is laid with the ink, faintly: what is
  // written on it stays as it is anywhere else, so it has to read there too.
  const both = [bg, page], grounds = [...both, s2, s3, ...both.map((g) => over(p.ink, g, CHOSEN))];
  // A gain and a loss are read on all of those and on their own tint.
  const signal = (c) => { let out = c; for (let i = 0; i < 6; i++) out = read(out, [...grounds, ...both.map((g) => over(out, g, TINT))]); return out; };
  const up = signal(p.up), down = signal(p.down);
  // On a light theme an alert's label is dark enough for white: black on
  // that amber read as brown on brown.
  const alert = dark ? p.live : legible(p.live, ["#ffffff"], 4.5, false);
  const h = { blue: 255, orange: 58, violet: 312, cyan: 210, lime: 128, ...p.hues };
  const line = (deg, C = 0.14, target = dark ? 6 : 4.5) => hue(deg, C, bg, target, dark);
  const hair = p.outlined ? p.hair : over(p.hair, bg, 0.66);
  const on = (fill) => inkOn(fill, [bg, p.ink, "#ffffff", "#0b0c0e"]);
  return {
    "color-scheme": dark ? "dark" : "light",
    "--bg": page, "--surface-1": bg, "--surface-2": s2, "--surface-3": s3,
    // border parts what lies in one block; edge is a block's or a filled
    // control's own outline, which only the high contrast theme draws.
    "--border": hair, "--border-2": p.dash, "--edge": p.outlined ? p.hair : "transparent",
    // The two greys stand well over AA's 4.5: at it a page of them reads as faded.
    "--text": p.ink, "--text-2": read(p.t2, grounds, 6.6), "--text-muted": read(p.t3, grounds, 5),
    // One ink instead of a brand colour: what is chosen, focused or primary
    // is the text's own colour, and green, red and amber keep their meaning.
    "--accent": p.ink, "--on-accent": bg, "--accent-dim": p.ink + Math.round(CHOSEN * 255).toString(16),
    "--link-line": "underline",
    "--up": up, "--on-up": on(up), "--down": down, "--on-down": on(down),
    "--buy": up, "--on-buy": on(up), "--sell": down, "--on-sell": on(down),
    "--warn": read(p.live, grounds), "--alert": alert, "--on-alert": on(alert),
    "--grid": p.grid,
    "--shadow": dark ? "0 8px 28px #00000080" : "0 8px 28px #0000001f",
    // Behind an iPhone app's clock and battery, which are always white.
    "--status": dark ? page : p.ink,
    "--bar": page, "--tip": p.ink, "--on-tip": bg,
    "--head-in": dark ? p.edge : p.mid, "--on-head-in": inkOn(dark ? p.edge : p.mid, [bg, p.ink, "#ffffff"]),
    "--chart-bg": chart, "--chart-text": read(p.t2, [chart]), "--chart-grid": p.grid, "--chart-border": p.hair,
    "--chart-crosshair": p.t3, "--chart-label": dark ? p.edge : p.mid,
    // Both candles are filled; Görünüm has the rising one hollow for whoever
    // would tell them apart by shape (style.css, data-candle).
    "--candle-up": up, "--candle-down": down, "--candle-edge-up": up, "--candle-edge-down": down,
    "--last-price": p.ink, "--on-last": bg,
    "--series-1": line(h.blue), "--series-2": line(h.orange), "--series-3": up, "--series-4": line(h.violet),
    "--series-5": down, "--series-6": line(h.cyan), "--series-7": line(h.lime), "--series-8": read(p.t3, [bg]),
    "--link-main": line(255), "--link-orange": line(58), "--link-purple": line(312, 0.18),
    "--kl-day": line(h.cyan, 0.13), "--kl-week": line(95, 0.13), "--kl-month": line(158), "--kl-quarter": line(22, 0.17),
    "--kl-year": read(p.t2, [bg]), "--kl-asia": line(p.hues ? 70 : 268, 0.04), "--kl-line": dark ? p.edge : p.mid,
    "--ict-liq": line(p.hues ? 80 : 255, 0.05), "--ict-sweep": line(45, 0.19), "--ict-eq": read(p.t3, [bg]),
  };
}

// TradingView's own: a white chart in a black frame, as the platform draws
// it, taken over as they are rather than worked out. The frame's dark tokens
// are style.css's.
const TRADINGVIEW = {
  "color-scheme": "light",
  "--bg": "#eaedf4", "--surface-1": "#ffffff", "--surface-2": "#f0f3fa", "--surface-3": "#dde0e9",
  "--border": "#e0e3eb", "--border-2": "#d1d4dc", "--edge": "transparent",
  "--text": "#131722", "--text-2": "#434651", "--text-muted": "#60636e",
  "--accent": "#2962ff", "--on-accent": "#ffffff", "--accent-dim": "#2962ff1a", "--link-line": "none",
  "--up": "#089981", "--on-up": "#ffffff", "--down": "#f23645", "--on-down": "#ffffff",
  "--buy": "#2962ff", "--on-buy": "#ffffff", "--sell": "#f23645", "--on-sell": "#ffffff",
  "--warn": "#a15f00", "--alert": "#e0a93b", "--on-alert": "#131722",
  "--grid": "#f3f5f9", "--shadow": "0 8px 28px #0d182b1f",
  "--bar": "#000000", "--status": "#000000", "--tip": "#131722", "--on-tip": "#ffffff", "--head-in": "#1f4e79", "--on-head-in": "#ffffff",
  "--chart-bg": "#ffffff", "--chart-text": "#131722", "--chart-grid": "#f3f5f9", "--chart-border": "#e0e3eb",
  "--chart-crosshair": "#9598a1", "--chart-label": "#131722",
  // The 2026 pair on white, with black outlines and wicks and a black last
  // price: the green alone reaches 3.57:1 on white, the black edge 5.4–5.9.
  "--candle-up": "#089981", "--candle-down": "#f23645", "--candle-edge-up": "#000000", "--candle-edge-down": "#000000",
  "--last-price": "#000000", "--on-last": "#ffffff",
  "--series-1": "#2962ff", "--series-2": "#ff9800", "--series-3": "#089981", "--series-4": "#9c27b0",
  "--series-5": "#f23645", "--series-6": "#00bcd4", "--series-7": "#8bc34a", "--series-8": "#787b86",
  "--link-main": "#2962ff", "--link-orange": "#ff9800", "--link-purple": "#e040fb",
  // SpacemanBTC's Key Levels colours as TradingView draws them, but for the
  // week: its pale yellow is all but invisible on white.
  "--kl-day": "#08bcd4", "--kl-week": "#d4a800", "--kl-month": "#08d48c", "--kl-quarter": "#ff5252",
  "--kl-year": "#5d606b", "--kl-asia": "#6b7a96", "--kl-line": "#131722",
  "--ict-liq": "#5a6a85", "--ict-sweep": "#d84315", "--ict-eq": "#4b5563",
};

const TRADINGVIEW_BLUE = {
  "--up": "#2962ff", "--down": "#c75b00", "--sell": "#c75b00", "--candle-up": "#2962ff", "--candle-down": "#c75b00",
  "--series-3": "#2962ff", "--series-5": "#c75b00",
};

export const TOKENS = Object.fromEntries([...Object.entries(PALETTES).map(([id, p]) => [id, tokensOf(p)]), ["tradingview", TRADINGVIEW]]);

// BLUE is what each theme changes when up is blue and down orange.
export const BLUE = Object.fromEntries([
  ...Object.entries(PALETTES).map(([id, p]) => {
    const [up, down] = BLUE_ORANGE[id], t = tokensOf({ ...p, up, down });
    return [id, Object.fromEntries(Object.entries(t).filter(([k, v]) => v !== TOKENS[id][k]))];
  }),
  ["tradingview", TRADINGVIEW_BLUE],
]);

// css is the file. The default theme is also :root's, for a page whose
// script did not run, and comes first: :root weighs as much as an attribute,
// so after a theme it would paint over it. A theme matches wherever the
// attribute is, so an element can wear one the page does not (the picker's
// previews).
export function css() {
  const block = (sel, t) => `${sel} {\n${Object.entries(t).map(([k, v]) => `  ${k}: ${v};`).join("\n")}\n}\n`;
  const out = ["/* Written by web/themes/build.mjs — change the palettes there, then run it. */\n"];
  out.push(block(`:root, [data-theme="${DEFAULT_THEME}"]`, TOKENS[DEFAULT_THEME]));
  for (const [id, t] of Object.entries(TOKENS)) if (id !== DEFAULT_THEME) out.push(block(`[data-theme="${id}"]`, t));
  // The choice sits on the page, the theme on the page or on a preview in it.
  for (const [id, t] of Object.entries(BLUE)) out.push(block(`[data-rise="blue"][data-theme="${id}"], [data-rise="blue"] [data-theme="${id}"]`, t));
  return out.join("\n");
}

if (import.meta.main) writeFileSync(new URL("../themes.css", import.meta.url), css());
