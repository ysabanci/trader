// The themes: web/themes.css is what web/themes/build.mjs writes, every theme
// carries every token, and what is read reads — WCAG AA, 4.5:1, for each text
// on each ground it is set on, and 3:1 for the lines a chart draws.
//
//   deno run --allow-read web/tests/themes_test.js

import { readFileSync } from "node:fs";
import { BLUE, CHOSEN, TOKENS, TINT, contrast, css, over, seen, toLab } from "../themes/build.mjs";
import { THEMES, THEME_GROUPS, DEFAULT_THEME } from "../themes.js";

let failures = 0;
function check(name, bad) {
  if (!bad.length) { console.log(`  ok    ${name}`); return; }
  failures++;
  console.log(`  BAŞARISIZ  ${name}: ${bad.join(" · ")}`);
}

const file = (name) => readFileSync(new URL(`../${name}`, import.meta.url), "utf8");
check("themes.css betiğin yazdığı dosya", file("themes.css") === css() ? [] : ["node web/themes/build.mjs çalıştırılmalı"]);

const ids = THEMES.map((t) => t.id);
check("listedeki her temanın renkleri, renkleri olanın listede yeri var",
  [...ids.filter((id) => !TOKENS[id]), ...Object.keys(TOKENS).filter((id) => !ids.includes(id))]);
check("her tema bir grupta, varsayılan listede",
  [...THEMES.filter((t) => !THEME_GROUPS.some(([g]) => g === t.group)).map((t) => t.id), ...(ids.includes(DEFAULT_THEME) ? [] : [DEFAULT_THEME])]);

const names = Object.keys(TOKENS[DEFAULT_THEME]);
check("her temada aynı jetonlar", Object.entries(TOKENS).flatMap(([id, t]) =>
  [...names.filter((n) => !t[n]).map((n) => `${id} ${n} yok`), ...Object.keys(t).filter((n) => !names.includes(n)).map((n) => `${id} ${n} fazla`)]));

// A token a rule or a script asks for and no theme has draws nothing at all.
const styles = file("style.css");
const own = new Set([...styles.matchAll(/(--[a-z][a-z0-9-]*)\s*:/g)].map((m) => m[1]));
const scripted = new Set(["--c", "--a", "--b", "--s", "--d", "--weeks", "--left", "--lo", "--hi", "--zero", "--at", "--h"]); // set on an element by the page's code
check("style.css'in okuduğu her jeton tanımlı",
  [...new Set([...styles.matchAll(/var\((--[a-z][a-z0-9-]*)\s*\)/g)].map((m) => m[1]))].filter((n) => !names.includes(n) && !own.has(n) && !scripted.has(n)));

// A block is told from the page by its tone alone: a step of lightness an eye
// takes in at a glance (OKLab), unless the theme draws a line round it.
const step = (a, b) => 100 * Math.abs(toLab(a)[0] - toLab(b)[0]);
check("blok sayfadan ayrık", Object.entries(TOKENS).filter(([, t]) => t["--edge"] === "transparent")
  .map(([id, t]) => [id, step(t["--bg"], t["--surface-1"])]).filter(([, d]) => d < 3).map(([id, d]) => `${id} ${d.toFixed(1)}`));
check("dolu düğme bloktan ve sayfadan ayrık", Object.entries(TOKENS).filter(([, t]) => t["--edge"] === "transparent")
  .flatMap(([id, t]) => ["--bg", "--surface-1"].map((g) => [`${id} ${g}`, step(t["--surface-3"], t[g])])).filter(([, d]) => d < 2.6).map(([what, d]) => `${what} ${d.toFixed(1)}`));

// TradingView's colours are the platform's own, taken over as they are; its
// green and red on white, and white on them, stay under AA there too.
const measured = Object.entries(TOKENS).filter(([id]) => id !== "tradingview");
// The blue and orange choice is held to the same floors.
measured.push(...measured.map(([id, t]) => [`${id} mavi`, { ...t, ...BLUE[id] }]));
const low = (themes, pairs, floor) => themes.flatMap(([id, t]) => pairs(t)
  .map(([what, fg, bg]) => [what, contrast(fg, bg)]).filter(([, r]) => r < floor).map(([what, r]) => `${id} ${what} ${r.toFixed(2)}`));
const on = (t, fgs, bgs) => fgs.flatMap((f) => bgs.map((b) => [`${f} / ${b}`, t[f], t[b]]));

// A corner is one of the scale's six steps, square, a pill or a dot: 17 values
// had gathered there, no two pages alike.
check("köşeler tek ölçekten", [...new Set([...styles.matchAll(/border-radius:\s*([^;}]+)/g)].flatMap((m) => m[1].trim().split(/\s+/)))]
  .filter((v) => !/^(var\(--r(-xs|-s|-m|-l|-xl)?\)|0|1px|50%|999px)$/.test(v)));

// The page, and the blocks that stand on it.
const GROUNDS = ["--bg", "--surface-1"];

check("yazı her zeminde ≥ 4.5:1", low(Object.entries(TOKENS), (t) => [
  ...on(t, ["--text", "--text-2", "--text-muted"], ["--bg", "--surface-1", "--surface-2", "--surface-3"]),
  ...on(t, ["--warn"], ["--surface-1", "--surface-2"]),
  ...on(t, ["--chart-text"], ["--chart-bg"]),
], 4.5));
check("kâr ve zarar yazısı zeminde ve kendi tonunda ≥ 4.5:1", low(measured, (t) => ["--up", "--down"].flatMap((c) => [
  ...on(t, [c], ["--bg", "--surface-1", "--surface-2", "--surface-3"]), ...GROUNDS.map((g) => [`${c} / ${g} tonu`, t[c], over(t[c], t[g], TINT)])]), 4.5));
check("takvimin en koyu gününde mürekkep ≥ 4.5:1", low(Object.entries(TOKENS), (t) => ["--up", "--down"].map((c) => [`--text / ${c}`, t["--text"], over(t[c], t["--surface-1"], 0.28)]), 4.5));
check("seçili satırın üstünde yazı ≥ 4.5:1", low(measured, (t) => ["--text", "--text-2", "--text-muted", "--up", "--down", "--warn"].flatMap((c) => GROUNDS.map((g) => [`${c} / ${g} seçili`, t[c], over(t["--text"], t[g], CHOSEN)])), 4.5));
check("dolu düğme ve rozet üstünde yazı ≥ 4.5:1", low(measured, (t) =>
  ["accent", "up", "down", "buy", "sell", "alert", "tip", "head-in", "last"].map((n) => [`--on-${n}`, t[`--on-${n}`], t[n === "last" ? "--last-price" : `--${n}`]]), 4.5));
check("iPhone uygulamasında saatin beyazı zemininde ≥ 4.5:1", low(Object.entries(TOKENS), (t) => [["beyaz / --status", "#ffffff", t["--status"]]], 4.5));
check("grafiğin çizgileri zemininde ≥ 3:1", low(measured, (t) => on(t,
  names.filter((n) => /^--(series-|link-(main|orange|purple)|kl-(day|week|month|quarter|year|asia)|ict-)/.test(n)).concat("--candle-edge-up", "--candle-edge-down", "--last-price"), ["--chart-bg"]), 3));

// ΔE in OKLab, ×100: under about 10 two colours are hard to tell apart.
const apart = (a, b, kind) => { const [p, q] = [seen(a, kind), seen(b, kind)]; return 100 * Math.hypot(...p.map((v, i) => v - q[i])); };
check("mavi · turuncu renk körlüğünde ayrık", Object.entries(TOKENS).flatMap(([id, t]) => ["protan", "deutan"].map((kind) => {
  const { "--up": up, "--down": down } = { ...t, ...BLUE[id] };
  return [`${id} ${kind}`, apart(up, down, kind)];
})).filter(([, d]) => d < 20).map(([what, d]) => `${what} ${d.toFixed(1)}`));

console.log(failures ? `\n${failures} denetim başarısız` : "\nhepsi geçti");
if (failures) (globalThis.Deno ? Deno.exit : process.exit)(1);
