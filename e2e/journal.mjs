// e2e_book: the Journal tab — its sheet with the workbook's columns, the demo
// trade arriving filled in, typing a new trade, the grey columns, the
// statistics and the settings.
import { open, tally, sleep } from "./lib.mjs";

const { check, print } = tally();
const b = await open({ width: 1600, height: 900 });
const { js, shot, issues } = b;
const api = (path, opts = {}) => js(`fetch(${JSON.stringify(path)}, ${JSON.stringify({ headers: { "Content-Type": "application/json" }, ...opts })}).then(async (r) => ({ status: r.status, body: await r.json().catch(() => null) }))`);

try {
  // Clean: remove hand-written trades left by an earlier run.
  for (const t of (await api("/api/journal")).body || []) {
    if (t.source !== "demo" && /^(XAUUSD|EURUSD)$/.test(t.symbol)) await api(`/api/journal/${t.id}`, { method: "DELETE" });
  }
  await api("/api/book/settings", { method: "POST", body: JSON.stringify({ startBalance: 10000, riskTarget: 0.01, dailyLimit: 0.05, maxDrawdown: 0.1, profitTarget: 0.08, breakevenR: 0.1,
    lists: { account: ["Demo", "Challenge Faz 1"], symbol: ["XAUUSD", "EURUSD"], session: ["London KZ", "NY AM KZ"], setup: ["Sweep + CHoCH + FVG"], emotion: ["Sakin", "FOMO"], tf: ["5m"], version: ["v1"] }, costs: { XAUUSD: 0.35 } }) });

  await js(`document.querySelector('.tab[data-view="book"]').click()`); await sleep(1500);
  await js(`document.querySelector('.bk-tab[data-page="journal"]').click()`); await sleep(500);
  const heads = await js(`[...document.querySelectorAll('.bk-sheet thead th')].map((t) => t.textContent)`);
  check("B1 34 sütun + sil (Excel 32 + MAE/MFE R)", heads.length === 35 && heads[0] === "No" && heads[17] === "K/Z ($)" && heads[21] === "MAE (R)" && heads[22] === "MFE (R)" && heads[33] === "Kazanç serisi", `${heads.length}: ${heads.slice(0, 6).join(",")}…`);
  const blue = await js(`[...document.querySelectorAll('.bk-sheet thead th.in')].length`);
  check("B2 mavi başlıklar (girilen)", blue === 21, String(blue));

  const demoRow = await js(`(() => { const r = [...document.querySelectorAll('.bk-sheet tr.bk-demo')].find((tr) => tr.querySelector('td[data-k="pnl"]').textContent !== ''); if (!r) return null;
    const c = (k) => r.querySelector('td[data-k="' + k + '"]'); return { acct: c('account').textContent, pnl: c('pnl').textContent, lock: c('entryPrice').className, r: c('r').textContent, setup: !!c('setup').querySelector('input') }; })()`);
  check("B3 demo işlemi hesap=Demo, K/Z dolu, fiyat kilitli, setup yazılabilir", demoRow && demoRow.acct === "Demo" && demoRow.pnl !== "" && demoRow.lock.includes("lock") && demoRow.setup, JSON.stringify(demoRow));

  // A new trade: the workbook's sample row.
  await js(`document.getElementById('bk-filter').value = ''; document.getElementById('bk-filter').dispatchEvent(new Event('change'))`); await sleep(300);
  await js(`document.getElementById('bk-new').click()`); await sleep(400);
  const fill = async (k, v) => {
    await js(`(() => { const r = [...document.querySelectorAll('.bk-sheet tr.bk-draft')].pop() || [...document.querySelectorAll('.bk-sheet tbody tr')].find((tr) => tr.querySelector('td[data-k="symbol"] input')?.value === 'XAUUSD' && tr.querySelector('td[data-k="entryPrice"] input')?.value === '3718.5');
      const i = r.querySelector('td[data-k="${k}"] input, td[data-k="${k}"] select'); i.value = ${JSON.stringify(v)}; i.dispatchEvent(new Event('change', { bubbles: true })); })()`);
    await sleep(500);
  };
  await fill("date", "2026-10-14"); await fill("time", "15:05"); await fill("account", "Challenge Faz 1");
  await fill("symbol", "XAUUSD"); await fill("side", "Short");
  await fill("entryPrice", "3718.5"); // saved here: symbol, side and entry are in
  await sleep(800);
  let list = (await api("/api/journal")).body;
  let gold = list.find((t) => t.symbol === "XAUUSD");
  check("B4 parite+yön+giriş girilince kaydedildi", !!gold && gold.side === "short" && gold.account === "Challenge Faz 1", JSON.stringify(gold || {}).slice(0, 160));
  for (const [k, v] of [["stopPrice", "3723.5"], ["targetPrice", "3708.5"], ["exitPrice", "3713.5"], ["lots", "0.02"], ["riskUsd", "10"], ["pnl", "9.4"], ["session", "NY AM KZ"], ["rulesOk", "Evet"], ["emotion", "Sakin"], ["lesson", "TP'ye gelmeden erken kapattım"], ["shot", "https://www.tradingview.com/x/abc/"]]) await fill(k, v);
  await sleep(800);
  gold = (await api("/api/journal")).body.find((t) => t.symbol === "XAUUSD");
  check("B5 sütunlar kaydedildi", gold.pnl === 9.4 && gold.riskUsd === 10 && gold.outcome === "manual" && gold.sessionTag === "NY AM KZ" && gold.rulesOk === "Evet" && gold.shot.startsWith("https://"), JSON.stringify(gold).slice(0, 300));

  // ✎ opens a typed trade in the trade ticket (where the candles give its
  // outcome); a demo trade has none, the demo account dealt it.
  const more = await js(`(() => { const rows = [...document.querySelectorAll('.bk-sheet tbody tr')];
    const gold = rows.find((r) => r.querySelector('td[data-k="symbol"] input')?.value === 'XAUUSD' || r.querySelector('td[data-k="symbol"]')?.textContent === 'XAUUSD');
    const demo = rows.find((r) => r.classList.contains('bk-demo'));
    return { gold: !!gold?.querySelector('.bk-more'), demo: demo ? !!demo.querySelector('.bk-more') : null }; })()`);
  await js(`[...document.querySelectorAll('.bk-sheet tbody tr')].find((r) => r.querySelector('.bk-more'))?.querySelector('.bk-more').click()`); await sleep(500);
  const ticket = await js(`({ open: document.getElementById('jr-dialog').open, sym: document.getElementById('jr-symbol').value })`);
  await js(`document.getElementById('jr-dialog').close()`);
  check("B5b ✎ elle girilen işlemi biletle açar, demo işleminde yok", more.gold && more.demo === false && ticket.open && /XAU/.test(ticket.sym), JSON.stringify({ more, ticket }));

  await js(`document.getElementById('bk-filter').value = 'Challenge Faz 1'; document.getElementById('bk-filter').dispatchEvent(new Event('change'))`); await sleep(500);
  const auto = await js(`(() => { const r = document.querySelector('.bk-sheet tbody tr'); const c = (k) => r.querySelector('td[data-k="' + k + '"]');
    return { day: c('day').textContent, rr: c('planRR').textContent, r: c('r').textContent, res: c('result').textContent, resCls: c('result').className, riskPct: c('riskPct').textContent, bal: c('balance').textContent, on: c('overnight').querySelector('select').value }; })()`);
  check("B6 gri sütunlar: Çar, R:R 2, 0.94R, Win, 0.10%, 10,009.40", auto.day === "Çar" && auto.rr === "2.00" && auto.r === "0.94" && auto.res === "Win" && auto.resCls.includes("bk-win") && auto.riskPct === "0.10%" && auto.bal === "10,009.40", JSON.stringify(auto));
  check("B7 gece taşındı kendiliğinden Hayır", auto.on === "Hayır", auto.on);
  const link = await js(`document.querySelector('.bk-sheet td[data-k="shot"] a')?.getAttribute('href')`);
  check("B8 ekran görüntüsü bağlantısı", link === "https://www.tradingview.com/x/abc/", link);
  await shot("book_sheet");

  // Statistics for the filtered account.
  await js(`document.querySelector('.bk-tab[data-page="stats"]').click()`); await sleep(500);
  const stats = await js(`[...document.querySelectorAll('.bk-kv')].map((k) => k.textContent)`);
  check("B9 istatistik: 1 işlem, win rate 100%, bakiye", stats.some((s) => /Toplam işlem1$/.test(s)) && stats.some((s) => /Win rate \(BE hariç\)100(\.0)?%/.test(s)) && stats.some((s) => /Güncel bakiye10,009\.40/.test(s)), stats.slice(0, 4).join(" | "));
  const cuts = await js(`[...document.querySelectorAll('.bk-card h3')].map((h) => h.textContent)`);
  check("B10 kırılımlar", ["Seans bazında", "Parite bazında", "Setup bazında", "Gün bazında", "Yön bazında"].every((h) => cuts.includes(h)), cuts.join(","));
  await shot("book_stats");

  // Settings: change the start balance; the balance follows.
  await js(`document.querySelector('.bk-tab[data-page="settings"]').click()`); await sleep(500);
  await js(`document.getElementById('bs-start').value = '25000'; document.querySelector('.bk-settings button[type=submit]').click()`); await sleep(1000);
  const s = (await api("/api/book/settings")).body;
  check("B11 ayarlar kaydedildi", s.startBalance === 25000 && s.lists.account.includes("Challenge Faz 1"), JSON.stringify(s).slice(0, 120));
  await js(`document.querySelector('.bk-tab[data-page="journal"]').click()`); await sleep(500);
  const bal = await js(`document.querySelector('.bk-sheet tbody tr td[data-k="balance"]').textContent`);
  check("B12 bakiye yeni başlangıçtan", bal === "25,009.40", bal);
  await shot("book_settings_applied");

  // Delete the trade from the sheet.
  await js(`window.confirm = () => true; document.querySelector('.bk-sheet tbody tr .bk-del').click()`); await sleep(1000);
  list = (await api("/api/journal")).body;
  check("B13 satır silindi", !list.some((t) => t.symbol === "XAUUSD"), String(list.length));
  await api("/api/book/settings", { method: "POST", body: JSON.stringify({ ...s, startBalance: 10000 }) });
} catch (err) {
  check("betik", false, err.message);
}
print(issues);
b.close();
