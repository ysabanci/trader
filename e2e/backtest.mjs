// backtest: the Journal tab's Backtest and BT Analiz pages — the workbook's
// sample backtest row typed into the card, a priceless row in R, the net R
// on the list and the card, the journal kept apart, and the analysis tables.
import { open, tally, sleep } from "./lib.mjs";

const { check, print } = tally();
const b = await open({ width: 1600, height: 900 });
const { js, shot, issues } = b;
const api = (path, opts = {}) => js(`fetch(${JSON.stringify(path)}, ${JSON.stringify({ headers: { "Content-Type": "application/json" }, ...opts })}).then(async (r) => ({ status: r.status, body: await r.json().catch(() => null) }))`);
const page = async (p) => { await js(`document.querySelector('#view-book [data-page="${p}"]').click()`); await sleep(600); };
// fill types into the open card: the draft, or the trade it became.
const fill = async (_sym, k, v) => {
  await js(`(() => {
    const i = document.querySelector('#bk-panel .dj-card [data-k="${k}"] input, #bk-panel .dj-card [data-k="${k}"] select'); i.value = ${JSON.stringify(v)}; i.dispatchEvent(new Event('change', { bubbles: true }));
  })()`);
  await sleep(500);
};
// The open card's head, and the selected row's cells.
const top = () => js(`document.querySelector('#bk-panel .dj-top')?.textContent || ''`);
const selRow = () => js(`(() => { const r = document.querySelector('.bk-list tbody tr.sel'); return r ? [...r.cells].map((c) => c.textContent) : null; })()`);

try {
  for (const t of (await api("/api/journal")).body || []) if (t.book === "backtest") await api(`/api/journal/${t.id}`, { method: "DELETE" });

  await js(`document.querySelector('.tab[data-view="book"]').click()`); await sleep(1500);
  await page("backtest");
  const heads = await js(`[...document.querySelectorAll('.bk-list thead th')].map((t) => t.textContent)`);
  const empty = await js(`!!document.querySelector('#bk-body .bk-blank')`);
  check("K1 Backtest boşken tek satır ve düğme", empty || heads.join() === "Tarih,Sembol,Setup,Seans,Sürüm,Örneklem,Net R,MFE,", `${empty} ${heads.join()}`);

  // The workbook's sample row.
  await js(`document.getElementById('bk-new').click()`); await sleep(400);
  await fill("", "date", "2026-09-16"); await fill("", "time", "15:10");
  await fill("", "symbol", "XAUUSD"); await fill("", "side", "Long");
  await fill("", "entryPrice", "3712.4"); await sleep(600);
  for (const [k, v] of [["stopPrice", "3706.9"], ["targetPrice", "3723.4"], ["exitPrice", "3723.4"], ["mfeR", "2.6"], ["interval", "5m"]]) await fill("XAUUSD", k, v);
  await sleep(600);
  const saved = (await api("/api/journal")).body.find((t) => t.symbol === "XAUUSD" && t.book === "backtest");
  check("K2 satır backtest defterine kaydedildi", saved && saved.ruleVersion === "v1" && saved.sample === "Geliştirme" && saved.mfeR === 2.6, JSON.stringify(saved || {}).slice(0, 200));
  const heads2 = await js(`[...document.querySelectorAll('.bk-list thead th')].map((t) => t.textContent)`);
  const g = { row: await selRow(), top: await top() };
  check("K3 R tablosu; satırda net +1.94R, uyarı yok; kartta sonuç ve net", heads2.join() === "Tarih,Sembol,Setup,Seans,Sürüm,Örneklem,Net R,MFE," && g.row && g.row.includes("+1.94R") && g.row.at(-1) === "" && /Kazanç/.test(g.top) && /net \+1\.94R/.test(g.top), JSON.stringify({ heads2, ...g }));

  // A row with no prices: the result typed in as R.
  await js(`document.getElementById('bk-new').click()`); await sleep(400);
  await fill("", "date", "2026-09-17"); await fill("", "symbol", "EURUSD"); await fill("", "side", "Short");
  await fill("", "manualR", "-1"); await sleep(600);
  await fill("EURUSD", "mfeR", "0.3"); await sleep(600);
  const p = { row: await selRow(), top: await top(), rows: await js(`document.querySelectorAll('.bk-list tbody tr').length`) };
  check("K4 fiyatsız satır: net −1.05R, Zarar; iki satır", p.row && p.row.includes("−1.05R") && /Zarar/.test(p.top) && p.rows === 2, JSON.stringify(p));
  await shot("backtest_list");

  // The journal stays the journal.
  await page("journal");
  await js(`document.querySelector('#bk-mode [data-mode="list"]').click()`); await sleep(400);
  const jtext = await js(`document.getElementById('bk-body').textContent`);
  check("K5 Journal sayfası backtest satırlarını göstermiyor", !/2026-09-1[67]|16 Eyl|17 Eyl/.test(jtext), jtext.slice(0, 120));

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
  const verdict = await js(`({ head: document.querySelector('#bt-verdict .bt-v-head')?.textContent, bar: document.querySelector('#bt-verdict .bt-progress span')?.textContent,
    facts: [...document.querySelectorAll('#bt-facts .bk-kpi > span')].map((x) => x.textContent), folded: document.getElementById('bk-fold-analysis')?.open === false })`);
  check("K9b BT Analiz önce hüküm: kanıtlanmadı, 2/30; üç bilgi; tablolar katlı", verdict.head === "Henüz kanıtlanmadı" && verdict.bar === "2/30 işlem" &&
    verdict.facts.join("|") === "En iyi hedef|Challenge|Maliyetin payı" && verdict.folded, JSON.stringify(verdict));
  await shot("backtest_analysis");

  // Cells typed faster than the line saves them: none undoes another, the new
  // row is saved once, and the field being typed in keeps its place.
  await b.send("Emulation.setFocusEmulationEnabled", { enabled: true });
  await page("backtest");
  await js(`document.getElementById('bk-new').click()`); await sleep(400);
  await js(`(() => {
    const at = (k) => document.querySelector('#bk-panel .dj-card [data-k="' + k + '"] input, #bk-panel .dj-card [data-k="' + k + '"] select');
    const type = (k, v) => { const i = at(k); i.value = v; i.dispatchEvent(new Event('change', { bubbles: true })); };
    type('symbol', 'GBPUSD'); type('side', 'Long'); type('entryPrice', '1.25'); type('stopPrice', '1.245'); type('targetPrice', '1.26');
    at('exitPrice').focus(); document.execCommand('insertText', false, '1.26');
  })()`);
  await sleep(1500);
  const kept = await js(`(() => { const f = document.activeElement.closest('.dj-f'); return { k: f?.dataset.k, v: document.activeElement.value, stop: document.querySelector('#bk-panel [data-k="stopPrice"] input')?.value }; })()`);
  for (const type of ["rawKeyDown", "keyUp"]) await b.send("Input.dispatchKeyEvent", { type, key: "Tab", code: "Tab", windowsVirtualKeyCode: 9 });
  await sleep(900);
  const fast = (await api("/api/journal")).body.filter((t) => t.symbol === "GBPUSD" && t.book === "backtest").map((t) => [t.entryPrice, t.stopPrice, t.targetPrice, t.exitPrice].join());
  check("K10 hızlı yazılan alanların hepsi kaydoluyor, satır bir kez; yazılan alan yerinde kalıyor", fast.length === 1 && fast[0] === "1.25,1.245,1.26,1.26" && kept.k === "exitPrice" && kept.v === "1.26" && kept.stop === "1.245", JSON.stringify({ kept, fast }));

  for (const t of (await api("/api/journal")).body || []) if (t.book === "backtest") await api(`/api/journal/${t.id}`, { method: "DELETE" });
} catch (err) {
  check("betik", false, err.message);
}
print(issues);
b.close();
