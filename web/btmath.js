// The Backtest and BT Analiz sheets' arithmetic, as the trader's workbook
// (Trade_Journal_v2.xlsx) computes it: net R after costs, the running R and
// drawdown, the row checks, the challenge simulation, and the analysis — is
// the edge real (Student's t), which target would have paid, how many
// challenges the backtest passes, what costs take. Pure, tested in
// web/tests/btmath_test.js.

import { trParts, resultOf, planRR, sessionOf } from "./bookmath.js";

const num = (v) => (typeof v === "number" && isFinite(v) ? v : null);
const sum = (xs) => xs.reduce((a, b) => a + b, 0);

/* ── the Backtest sheet ─────────────────────────────────────────────── */

// costKey is how the settings' cost table names a symbol: the bare pair,
// without the provider and Yahoo's "=X".
export const costKey = (sym) => String(sym || "").replace(/^[a-z]+:/, "").replace(/=X$/, "").toUpperCase();

// btGross is the trade's result before costs: the R typed in, or the price
// move over the stop distance.
export function btGross(t) {
  const m = num(t.manualR);
  if (m !== null) return m;
  const e = num(t.entryPrice), s = num(t.stopPrice), x = num(t.exitPrice);
  if (!e || !s || !x || e === s) return null;
  return (x - e) / (e - s);
}

// btCost is what spread and commission take, in R: the symbol's cost over
// the stop distance, or the flat cost for a row without prices or a symbol
// without a cost.
export function btCost(t, settings) {
  const e = num(t.entryPrice), s = num(t.stopPrice);
  const c = settings.costs?.[costKey(t.symbol)];
  if (e && s && e !== s && typeof c === "number") return c / Math.abs(e - s);
  return settings.pricelessCostR ?? 0.05;
}

// btCheck names what is wrong with a row, in the workbook's order, or "".
export function btCheck(t, gross, settings) {
  const e = num(t.entryPrice), s = num(t.stopPrice), tp = num(t.targetPrice), long = t.side !== "short";
  if (e && s && (long ? s >= e : s <= e)) return "Stop yanlış tarafta";
  if (e && tp && (long ? tp <= e : tp >= e)) return "TP yanlış tarafta";
  if (gross === null) return "Sonuç eksik (çıkış ya da manuel R)";
  const mfe = num(t.mfeR);
  if (mfe !== null && mfe < gross) return "MFE sonuçtan küçük";
  if (mfe === null) return "MFE eksik";
  if (!t.ruleVersion || !t.sample) return "Sürüm/örneklem eksik";
  if (e && s && typeof settings.costs?.[costKey(t.symbol)] !== "number") return "Sembol maliyeti yok";
  return "";
}

// btRows computes the Backtest sheet's grey columns in date order, with the
// challenge simulation: trades are played at the risk target; a trial passes
// at the profit target and fails at the total or the daily limit (the day's
// closed R, as the workbook measures it), and the next trade starts a new one.
export function btRows(trades, settings) {
  const sorted = [...trades].sort((a, b) => Date.parse(a.entryTime) - Date.parse(b.entryTime) || a.id - b.id);
  const risk = settings.riskTarget;
  let cum = 0, peak = 0, lossRun = 0, winRun = 0;
  let trial = 1, trialPct = 0, prev = null;
  const dayNet = new Map(); // trial|date -> net R so far
  return sorted.map((t, i) => {
    const tr = trParts(t.entryTime);
    const gross = btGross(t);
    const cost = gross === null ? null : btCost(t, settings);
    const net = gross === null ? null : gross - cost;
    const result = resultOf(net, settings.breakevenR);
    if (net !== null) { cum += net; peak = Math.max(peak, cum); }
    if (result) {
      lossRun = result === "Loss" ? lossRun + 1 : 0;
      winRun = result === "Win" ? winRun + 1 : 0;
    }
    if (prev && (prev.challenge === "Geçti" || prev.challenge === "Kaldı")) { trial++; trialPct = 0; }
    trialPct += (net || 0) * risk;
    const key = `${trial}|${tr.date}`;
    dayNet.set(key, (dayNet.get(key) || 0) + (net || 0));
    const dayPct = dayNet.get(key) * risk;
    let challenge = "";
    if (trialPct >= settings.profitTarget) challenge = "Geçti";
    else if (trialPct <= -settings.maxDrawdown || dayPct <= -settings.dailyLimit) challenge = "Kaldı";
    const row = {
      t, no: i + 1, ...tr, session: sessionOf(t, settings.lists?.session), planRR: planRR(t),
      gross, cost, net, result,
      cum: net === null ? null : cum, dd: net === null ? null : cum - Math.max(0, peak),
      lossRun: result ? lossRun : null, winRun: result ? winRun : null,
      check: btCheck(t, gross, settings),
      trial, trialPct, dayPct, challenge,
    };
    prev = row;
    return row;
  });
}

/* ── Student's t, without a library ─────────────────────────────────── */

// The regularized incomplete beta, by Lentz's continued fraction.
function betacf(a, b, x) {
  const EPS = 1e-12, FPMIN = 1e-300;
  let c = 1, d = 1 - (a + b) * x / (a + 1);
  if (Math.abs(d) < FPMIN) d = FPMIN;
  d = 1 / d;
  let h = d;
  for (let m = 1; m <= 300; m++) {
    const m2 = 2 * m;
    let aa = m * (b - m) * x / ((a + m2 - 1) * (a + m2));
    d = 1 + aa * d; if (Math.abs(d) < FPMIN) d = FPMIN;
    c = 1 + aa / c; if (Math.abs(c) < FPMIN) c = FPMIN;
    d = 1 / d; h *= d * c;
    aa = -(a + m) * (a + b + m) * x / ((a + m2) * (a + m2 + 1));
    d = 1 + aa * d; if (Math.abs(d) < FPMIN) d = FPMIN;
    c = 1 + aa / c; if (Math.abs(c) < FPMIN) c = FPMIN;
    d = 1 / d;
    const del = d * c;
    h *= del;
    if (Math.abs(del - 1) < EPS) break;
  }
  return h;
}

function lgamma(x) {
  const g = [76.18009172947146, -86.50532032941677, 24.01409824083091, -1.231739572450155, 0.1208650973866179e-2, -0.5395239384953e-5];
  let y = x, tmp = x + 5.5;
  tmp -= (x + 0.5) * Math.log(tmp);
  let ser = 1.000000000190015;
  for (const c of g) ser += c / ++y;
  return -tmp + Math.log(2.5066282746310005 * ser / x);
}

function ibeta(a, b, x) {
  if (x <= 0) return 0;
  if (x >= 1) return 1;
  const bt = Math.exp(lgamma(a + b) - lgamma(a) - lgamma(b) + a * Math.log(x) + b * Math.log(1 - x));
  return x < (a + 1) / (a + b + 2) ? bt * betacf(a, b, x) / a : 1 - bt * betacf(b, a, 1 - x) / b;
}

// tCdf is Student's t distribution function with df degrees of freedom.
export function tCdf(t, df) {
  const x = df / (df + t * t);
  const tail = 0.5 * ibeta(df / 2, 0.5, x);
  return t >= 0 ? 1 - tail : tail;
}

// tInv2 is Excel's TINV(p, df): the two-tailed critical value.
export function tInv2(p, df) {
  const target = 1 - p / 2;
  let lo = 0, hi = 1000;
  for (let i = 0; i < 200; i++) {
    const mid = (lo + hi) / 2;
    if (tCdf(mid, df) < target) lo = mid; else hi = mid;
  }
  return (lo + hi) / 2;
}

/* ── BT Analiz ──────────────────────────────────────────────────────── */

// btGroup is one line of the reliability table: is the edge real or luck.
export function btGroup(rs) {
  const xs = rs.filter((x) => x.net !== null);
  const n = xs.length;
  const R = xs.map((x) => x.net);
  const w = xs.filter((x) => x.result === "Win").length, l = xs.filter((x) => x.result === "Loss").length;
  const mean = n ? sum(R) / n : null;
  const pos = sum(R.filter((v) => v > 0)), neg = -sum(R.filter((v) => v < 0));
  const sd = n >= 2 ? Math.sqrt(Math.max(0, (sum(R.map((v) => v * v)) - n * mean * mean) / (n - 1))) : null;
  const t = sd ? mean / (sd / Math.sqrt(n)) : null;
  const lower = sd !== null ? mean - tInv2(0.05, n - 1) * sd / Math.sqrt(n) : null;
  let decision = "Veri yok";
  if (n >= 2) decision = n < 30 ? `Az örnek (${n}/30)` : lower > 0 ? "Anlamlı pozitif kenar" : mean > 0 ? "Pozitif ama şans olabilir" : "Kenar yok";
  return { n, winRate: w + l ? w / (w + l) : null, mean, total: sum(R), pf: neg > 0 ? pos / neg : null, sd, t, lower, decision };
}

// edge is what a set of R results says about the next trade: the mean, the
// 95% interval round it, and whether that interval clears zero. need is how
// many trades of this spread it would take for it to, were the mean to hold.
export function edge(R) {
  const n = R.length;
  if (n < 2) return null;
  const mean = sum(R) / n;
  const sd = Math.sqrt(Math.max(0, (sum(R.map((v) => v * v)) - n * mean * mean) / (n - 1)));
  const half = tInv2(0.05, n - 1) * sd / Math.sqrt(n);
  return { n, mean, sd, t: sd ? mean / (sd / Math.sqrt(n)) : null, low: mean - half, high: mean + half,
    need: mean > 0 && mean - half <= 0 ? Math.ceil((1.96 * sd / mean) ** 2) : null };
}

export const TP_TARGETS = [1, 1.5, 2, 2.5, 3, 4, 5];

// btTargets replays the trades with an MFE against fixed targets: a trade
// whose MFE reached the target made it, any other lost 1R — the cautious
// reading — and every one pays its cost.
export function btTargets(rs, targets = TP_TARGETS) {
  const xs = rs.filter((x) => num(x.t.mfeR) !== null && x.t.mfeR >= 0 && x.cost !== null);
  const n = xs.length;
  const avgCost = n ? sum(xs.map((x) => x.cost)) / n : 0;
  const withNet = xs.filter((x) => x.net !== null);
  const realized = withNet.length ? sum(withNet.map((x) => x.net)) / withNet.length : null;
  const rows = targets.map((h) => {
    const hits = xs.filter((x) => x.t.mfeR >= h).length;
    const exp = n ? (hits * h - (n - hits)) / n - avgCost : null;
    return { target: h, n, hits, winRate: n ? hits / n : null, expectancy: exp, total: exp === null ? null : exp * n, vsRealized: exp !== null && realized !== null ? exp - realized : null };
  });
  const best = rows.reduce((b, r) => (r.expectancy !== null && (b === null || r.expectancy > b.expectancy) ? r : b), null);
  return { rows, realized, best: best?.target ?? null };
}

// btChallenges sums up the challenge simulation run in btRows.
export function btChallenges(rs) {
  const trials = rs.length ? Math.max(...rs.map((x) => x.trial)) : 0;
  const passed = rs.filter((x) => x.challenge === "Geçti").length;
  const failed = rs.filter((x) => x.challenge === "Kaldı").length;
  const ongoing = Math.max(0, trials - passed - failed);
  const finished = passed + failed;
  const inFinished = rs.filter((x) => x.net !== null && x.trial <= trials - ongoing).length;
  return { trials, passed, failed, ongoing, passRate: finished ? passed / finished : null, perTrial: finished ? inFinished / finished : null };
}

// btCosts is what costs take out of the edge.
export function btCosts(rs) {
  const g = rs.filter((x) => x.gross !== null), c = rs.filter((x) => x.cost !== null), n = rs.filter((x) => x.net !== null);
  const gross = g.length ? sum(g.map((x) => x.gross)) / g.length : null;
  const cost = c.length ? sum(c.map((x) => x.cost)) / c.length : null;
  const net = n.length ? sum(n.map((x) => x.net)) / n.length : null;
  return { gross, cost, net, share: gross !== null && cost !== null && gross > 0 ? cost / gross : null };
}
