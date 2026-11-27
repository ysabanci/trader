// backtest: the Journal tab's Backtest and BT Analiz pages — the workbook's
// sample backtest row typed in, a priceless row in R, the grey columns, the
// journal kept apart, and the analysis tables.
import { open, tally, sleep } from "./lib.mjs";

const { check, print } = tally();
const b = await open({ width: 1600, height: 900 });
const { js, shot, issues } = b;
const api = (path, opts = {}) => js(`fetch(${JSON.stringify(path)}, ${JSON.stringify({ headers: { "Content-Type": "application/json" }, ...opts })}).then(async (r) => ({ status: r.status, body: await r.json().catch(() => null) }))`);
const page = async (p) => { await js(`document.querySelector('.bk-tab[data-page="${p}"]').click()`); await sleep(600); };
// fill types into the last draft, or into the row holding the given symbol.
const fill = async (sym, k, v) => {
  await js(`(() => {
    const rows = [...document.querySelectorAll('.bk-sheet tbody tr')];
    const r = rows.find((tr) => tr.classList.contains('bk-draft')) || rows.find((tr) => tr.querySelector('td[data-k="symbol"] input')?.value === ${JSON.stringify(sym)});
    const i = r.querySelector('td[data-k="${k}"] input, td[data-k="${k}"] select'); i.value = ${JSON.stringify(v)}; i.dispatchEvent(new Event('change', { bubbles: true }));
  })()`);
  await sleep(500);
};
const cell = (sym, k) => js(`(() => { const r = [...document.querySelectorAll('.bk-sheet tbody tr')].find((tr) => tr.querySelector('td[data-k="symbol"] input')?.value === ${JSON.stringify(sym)}); return r ? r.querySelector('td[data-k="${k}"]').textContent : null; })()`);

try {
  for (const t of (await api("/api/journal")).body || []) if (t.book === "backtest") await api(`/api/journal/${t.id}`, { method: "DELETE" });

  await js(`document.querySelector('.tab[data-view="book"]').click()`); await sleep(1500);
  await page("backtest");
  const heads = await js(`[...document.querySelectorAll('.bk-sheet thead th')].map((t) => t.textContent)`);
  check("K1 Backtest 35 sütun", heads.length === 36 && heads[9] === "Giriş TF" && heads[21] === "Net R" && heads[34] === "Challenge", `${heads.length}: ${heads.slice(19, 23).join(",")}`);

  // The workbook's sample row.
  await js(`document.getElementById('bk-new').click()`); await sleep(400);
  await fill("", "date", "2026-09-16"); await fill("", "time", "15:10");
  await fill("", "symbol", "XAUUSD"); await fill("", "side", "Long");
  await fill("", "entryPrice", "3712.4"); await sleep(600);
  for (const [k, v] of [["stopPrice", "3706.9"], ["targetPrice", "3723.4"], ["exitPrice", "3723.4"], ["mfeR", "2.6"], ["interval", "5m"]]) await fill("XAUUSD", k, v);
  await sleep(600);
  const saved = (await api("/api/journal")).body.find((t) => t.symbol === "XAUUSD" && t.book === "backtest");
  check("K2 satır backtest defterine kaydedildi", saved && saved.ruleVersion === "v1" && saved.sample === "Geliştirme" && saved.mfeR === 2.6, JSON.stringify(saved || {}).slice(0, 200));
  const g = { gross: await cell("XAUUSD", "gross"), cost: await cell("XAUUSD", "cost"), net: await cell("XAUUSD", "net"), result: await cell("XAUUSD", "result"), check: await cell("XAUUSD", "check"), trial: await cell("XAUUSD", "trial") };
  check("K3 brüt 2.00, maliyet 0.064, net 1.94, Win, kontrol boş", g.gross === "2.00" && g.cost === "0.064" && g.net === "1.94" && g.result === "Win" && g.check === "" && g.trial === "1", JSON.stringify(g));

  // A row with no prices: the result typed in as R.
  await js(`document.getElementById('bk-new').click()`); await sleep(400);
  await fill("", "date", "2026-09-17"); await fill("", "symbol", "EURUSD"); await fill("", "side", "Short");
  await fill("", "manualR", "-1"); await sleep(600);
  await fill("EURUSD", "mfeR", "0.3"); await sleep(600);
  const p = { net: await cell("EURUSD", "net"), result: await cell("EURUSD", "result"), cum: await cell("EURUSD", "cum") };
  check("K4 fiyatsız satır: net −1.05, Loss, kümülatif 0.89", p.net === "-1.05" && p.result === "Loss" && p.cum === "0.89", JSON.stringify(p));
  await shot("backtest_sheet");

  // The journal stays the journal.
  await page("journal");
  const jrows = await js(`[...document.querySelectorAll('.bk-sheet tbody tr td[data-k="symbol"] input')].map((i) => i.value)`);
  check("K5 Journal sayfası backtest satırlarını göstermiyor", !jrows.includes("XAUUSD") && !jrows.includes("EURUSD"), JSON.stringify(jrows));

  // BT Analiz.
  await page("analysis");
  const titles = await js(`[...document.querySelectorAll('.bk-card h3')].map((h) => h.textContent)`);
  check("K6 BT Analiz dört bölüm", titles.length === 4 && titles[0].startsWith("1) Güvenilirlik") && titles[3] === "4) Maliyet etkisi", titles.join(" | "));
  const all = await js(`[...document.querySelectorAll('.bk-card')][0].querySelector('tbody tr').textContent`);
  check("K7 Tümü: 2 işlem, az örnek", /^Tümü2/.test(all) && /Az örnek \(2\/30\)/.test(all), all);
  const tpRows = await js(`[...document.querySelectorAll('.bk-card')][1].querySelectorAll('tbody tr').length`);
  const best = await js(`[...document.querySelectorAll('.bk-card')][1].querySelector('tr.bk-best td')?.textContent`);
  check("K8 TP simülasyonu 7 hedef + gerçekleşen, en iyi işaretli", tpRows === 8 && !!best, `${tpRows} satır, en iyi ${best}`);
  const ch = await js(`[...document.querySelectorAll('.bk-card')][2].textContent`);
  check("K9 challenge: 1 deneme sürüyor", /Deneme sayısı1/.test(ch) && /Sürüyor1/.test(ch), ch.slice(0, 160));
  await shot("backtest_analysis");

  for (const t of (await api("/api/journal")).body || []) if (t.book === "backtest") await api(`/api/journal/${t.id}`, { method: "DELETE" });
} catch (err) {
  check("betik", false, err.message);
}
print(issues);
b.close();
