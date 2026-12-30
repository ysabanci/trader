// e2e_book: the Journal tab's list — a table to read beside the selected
// trade's card — the demo trade arriving filled in, typing a new trade in
// the card, the computed figures, the statistics and the settings.
import { open, tally, sleep } from "./lib.mjs";

const { check, print } = tally();
const b = await open({ width: 1600, height: 900 });
const { js, shot, issues } = b;
const api = (path, opts = {}) => js(`fetch(${JSON.stringify(path)}, ${JSON.stringify({ headers: { "Content-Type": "application/json" }, ...opts })}).then(async (r) => ({ status: r.status, body: await r.json().catch(() => null) }))`);
const setFilter = async (v) => { await js(`[...document.querySelectorAll('#bk-accounts .bk-acct')].find((b) => b.dataset.account === ${JSON.stringify(v)})?.click()`); await sleep(400); };
const card = () => js(`(() => { const c = document.querySelector('#bk-panel .dj-card'); if (!c) return null;
  return { id: c.dataset.id, draft: c.classList.contains('bk-draft'), demo: c.classList.contains('bk-demo'), top: c.querySelector('.dj-top').textContent }; })()`);

try {
  // Clean: remove hand-written trades left by an earlier run.
  for (const t of (await api("/api/journal")).body || []) {
    if (t.source !== "demo" && /^(XAUUSD|EURUSD)$/.test(t.symbol)) await api(`/api/journal/${t.id}`, { method: "DELETE" });
  }
  await api("/api/book/settings", { method: "POST", body: JSON.stringify({ startBalance: 10000, riskTarget: 0.01, dailyLimit: 0.05, maxDrawdown: 0.1, profitTarget: 0.08, breakevenR: 0.1,
    lists: { account: ["Demo", "Challenge Faz 1"], symbol: ["XAUUSD", "EURUSD"], session: ["London KZ", "NY AM KZ"], setup: ["Sweep + CHoCH + FVG"], emotion: ["Sakin", "FOMO"], tf: ["5m"], version: ["v1"] }, costs: { XAUUSD: 0.35 } }) });

  await js(`document.querySelector('.tab[data-view="book"]').click()`); await sleep(1500);
  await js(`document.querySelector('.bk-tab[data-page="journal"]').click()`); await sleep(400);
  await js(`document.querySelector('#bk-mode [data-mode="list"]').click()`); await sleep(500);
  await setFilter("");
  const heads = await js(`[...document.querySelectorAll('.bk-list thead th')].map((t) => t.textContent)`);
  check("B1 okuma tablosu: 9 sütun (hepsi seçiliyken Hesap da)", heads.join() === "Tarih,Hesap,Sembol,Yön,Setup,Seans,R,K/Z,Kural", heads.join());
  const fits = await js(`(() => { const w = document.querySelector('.bk-list-wrap'); return { over: w.scrollWidth - w.clientWidth, inputs: w.querySelectorAll('input, select').length }; })()`);
  check("B2 yatay kaydırma yok, tabloda yazı kutusu yok", fits.over <= 1 && fits.inputs === 0, JSON.stringify(fits));

  // The demo trade: its card shows the dealt prices locked, the notes open.
  await js(`document.querySelector('.bk-list tr.bk-demo')?.click()`); await sleep(300);
  const demo = await js(`(() => { const c = document.querySelector('#bk-panel .dj-card'); if (!c || !c.classList.contains('bk-demo')) return null;
    const f = (k) => c.querySelector('[data-k="' + k + '"]'); return { acct: f('account').textContent, lock: !!f('entryPrice').querySelector('.dj-lock'), setup: !!f('setup').querySelector('input'), more: !!c.querySelector('.bk-more') }; })()`);
  check("B3 demo işlemi kartta: hesap Demo, fiyat kilitli, setup yazılabilir", demo && /Demo/.test(demo.acct) && demo.lock && demo.setup, JSON.stringify(demo));

  // A new trade: the workbook's sample row, typed into the card.
  await js(`document.getElementById('bk-new').click()`); await sleep(400);
  check("B4a + İşlem taslağı kartta açar", (await card())?.draft === true, JSON.stringify(await card()));
  const fill = async (k, v) => {
    await js(`(() => { const i = document.querySelector('#bk-panel .dj-card [data-k="${k}"] input, #bk-panel .dj-card [data-k="${k}"] select'); i.value = ${JSON.stringify(v)}; i.dispatchEvent(new Event('change', { bubbles: true })); })()`);
    await sleep(500);
  };
  await fill("date", "2026-10-14"); await fill("time", "15:05"); await fill("account", "Challenge Faz 1");
  await fill("symbol", "XAUUSD"); await fill("side", "Short");
  await fill("entryPrice", "3718.5"); // saved here: symbol, side and entry are in
  await sleep(800);
  let list = (await api("/api/journal")).body;
  let gold = list.find((t) => t.symbol === "XAUUSD");
  const after = await card();
  check("B4 parite+yön+giriş girilince kaydedildi, kart kayıtlı işleme döndü", !!gold && gold.side === "short" && gold.account === "Challenge Faz 1" && after && !after.draft && after.id === String(gold.id),
    JSON.stringify({ gold: gold && gold.id, after }));
  for (const [k, v] of [["stopPrice", "3723.5"], ["targetPrice", "3708.5"], ["exitPrice", "3713.5"], ["lots", "0.02"], ["riskUsd", "10"], ["pnl", "9.4"], ["session", "NY AM KZ"], ["setup", "Sweep + CHoCH + FVG"], ["rulesOk", "Evet"], ["emotion", "Sakin"], ["lesson", "TP'ye gelmeden erken kapattım"], ["shot", "https://www.tradingview.com/x/abc/"]]) await fill(k, v);
  await sleep(800);
  gold = (await api("/api/journal")).body.find((t) => t.symbol === "XAUUSD");
  check("B5 alanlar kaydedildi", gold.pnl === 9.4 && gold.riskUsd === 10 && gold.outcome === "manual" && gold.sessionTag === "NY AM KZ" && gold.setup === "Sweep + CHoCH + FVG" && gold.rulesOk === "Evet" && gold.shot.startsWith("https://"), JSON.stringify(gold).slice(0, 300));
  // The direction of the higher timeframe is read by one name and kept by another.
  const bias = await js(`(() => { const i = document.querySelector('#bk-body .dj-card .dj-f[data-k="bias"] select'); if (!i) return null; const names = [...i.options].map((o) => o.text).join(); i.value = 'Bullish'; i.dispatchEvent(new Event('change', { bubbles: true })); return { names, head: i.closest('.dj-f').querySelector('span').textContent, now: i.selectedOptions[0].text }; })()`); await sleep(900);
  const kept = (await api("/api/journal")).body.find((t) => t.id === gold.id)?.bias;
  check("B5b Üst zaman yönü: Yükseliş diye okunuyor, eski değeriyle saklanıyor", bias?.names === ",Yükseliş,Düşüş,Yatay" && bias.head === "Üst zaman yönü" && bias.now === "Yükseliş" && kept === "Bullish", JSON.stringify({ bias, kept }));

  // ✎ opens a typed trade in the trade ticket (where the candles give its
  // outcome); a demo trade's card has none, the demo account dealt it.
  await js(`document.querySelector('#bk-panel .bk-more')?.click()`); await sleep(500);
  const ticket = await js(`({ open: document.getElementById('jr-dialog').open, sym: document.getElementById('jr-symbol').value })`);
  await js(`document.getElementById('jr-dialog').close()`);
  check("B5b ✎ elle girilen işlemi biletle açar, demo kartında yok", ticket.open && /XAU/.test(ticket.sym) && demo && demo.more === false, JSON.stringify({ ticket, demoMore: demo?.more }));

  // A field that saved says so beside its label.
  await fill("note", "klavye öncesi not");
  const savedCue = await js(`document.querySelector('#bk-panel [data-k="note"]')?.classList.contains('saved')`);
  check("B5c alan kaydedilince ✓ kaydedildi", savedCue === true, String(savedCue));

  // The list by keyboard: ↓ picks the next row, Enter goes into the card,
  // Esc comes back to the row.
  const key = async (k, code, vk) => {
    for (const type of ["rawKeyDown", "keyUp"]) await b.send("Input.dispatchKeyEvent", { type, key: k, code, windowsVirtualKeyCode: vk });
    await sleep(250);
  };
  await js(`(() => { const r = document.querySelector('#bk-list-body tr.bk-row'); r.click(); r.focus(); })()`); await sleep(200);
  const first = await js(`document.querySelector('#bk-list-body tr.sel')?.dataset.id`);
  await key("ArrowDown", "ArrowDown", 40);
  const second = await js(`document.querySelector('#bk-list-body tr.sel')?.dataset.id`);
  const panelFollows = await js(`document.querySelector('#bk-panel .dj-card')?.dataset.id`);
  await key("Enter", "Enter", 13);
  const inCard = await js(`!!document.activeElement.closest('#bk-panel')`);
  await key("Escape", "Escape", 27);
  const backOnRow = await js(`document.activeElement.matches('#bk-list-body tr.sel')`);
  check("B5d ↓ sonraki satır ve kartı, Enter karta, Esc satıra", first && second && first !== second && panelFollows === second && inCard && backOnRow,
    JSON.stringify({ first, second, panelFollows, inCard, backOnRow }));

  // The computed figures: on the row (R, K/Z, rules) and in the card's head.
  await setFilter("Challenge Faz 1");
  const row = await js(`(() => { const r = [...document.querySelectorAll('.bk-list tbody tr')].find((tr) => tr.textContent.includes('XAUUSD')); return r ? [...r.cells].map((c) => c.textContent) : null; })()`);
  const top = (await card())?.top || "";
  check("B6 satırda +0.94R, +9.40 $, ✓; kartta Kazanç, plan 2.00R, risk 0.10%", row && row.includes("+0.94R") && row.includes("+9.40 $") && row.includes("✓") && /Kazanç/.test(top) && /plan 2\.00R/.test(top) && /risk 0\.10%/.test(top), JSON.stringify({ row, top }));
  const on = await js(`document.querySelector('#bk-panel [data-k="overnight"] select')?.value`);
  check("B7 gece taşındı kendiliğinden Hayır", on === "Hayır", String(on));
  const link = await js(`document.querySelector('#bk-panel [data-k="shot"] a')?.getAttribute('href')`);
  check("B8 ekran görüntüsü bağlantısı", link === "https://www.tradingview.com/x/abc/", link);
  await shot("book_list");

  // Statistics for the filtered account.
  await js(`document.querySelector('.bk-tab[data-page="stats"]').click()`); await sleep(500);
  const stats = await js(`[...document.querySelectorAll('.bk-kv')].map((k) => k.textContent)`);
  check("B9 istatistik: 1 işlem, win rate 100%, bakiye", stats.some((s) => /R'li işlem1$/.test(s)) && stats.some((s) => /Kazanma oranı \(BE hariç\)100(\.0)?%/.test(s)) && stats.some((s) => /Güncel bakiye10,009\.40/.test(s)), stats.slice(0, 4).join(" | "));
  const cuts = await js(`[...document.querySelectorAll('.bk-card h3')].map((h) => h.textContent)`);
  check("B10 kırılımlar", ["Seans bazında", "Sembol bazında", "Setup bazında", "Gün bazında", "Yön bazında"].every((h) => cuts.includes(h)), cuts.join(","));
  await shot("book_stats");

  // Settings: change the start balance; the balance follows.
  await js(`document.querySelector('.bk-tab[data-page="settings"]').click()`); await sleep(500);
  await js(`(() => { const i = document.getElementById('bs-start'); i.value = '25000'; i.dispatchEvent(new Event('change', { bubbles: true })); })()`); await sleep(1000);
  const s = (await api("/api/book/settings")).body;
  check("B11 ayarlar kaydedildi", s.startBalance === 25000 && s.lists.account.includes("Challenge Faz 1"), JSON.stringify(s).slice(0, 120));
  await js(`document.querySelector('.bk-tab[data-page="stats"]').click()`); await sleep(500);
  const bal = await js(`[...document.querySelectorAll('.bk-kv')].map((k) => k.textContent).find((t) => t.startsWith('Güncel bakiye'))`);
  check("B12 bakiye yeni başlangıçtan", bal === "Güncel bakiye25,009.40 $", bal);
  const head = await js(`({ kpis: [...document.querySelectorAll('#bk-stats-kpis .bk-kpi > span')].map((x) => x.textContent), fold: !!document.getElementById('bk-fold-stats'), open: document.getElementById('bk-fold-stats')?.open })`);
  check("B12b İstatistik 5 sayıyla açılır, ayrıntılar katlı", head.kpis.join("|") === "Net K/Z|Kazanma oranı|Kâr faktörü|Toplam R|Maks. drawdown" && head.fold && head.open === false, JSON.stringify(head));

  // A trade closed without a stop has a K/Z but no R: the R cards say how
  // many they leave out, and it is not counted open (ux-rapor 1.1).
  const noStop = (await api("/api/journal", { method: "POST", body: JSON.stringify({ symbol: "EURUSD", side: "long", account: "Challenge Faz 1",
    entryTime: "2026-10-15T09:00:00Z", entryPrice: 1.1, exitTime: "2026-10-15T10:00:00Z", exitPrice: 1.101, outcome: "manual", pnl: 100 }) })).body;
  // The page rereads the journal each time it is opened.
  await js(`document.querySelector('.tab[data-view="home"]').click()`); await sleep(500);
  await js(`document.querySelector('.tab[data-view="book"]').click()`); await sleep(1500);
  await js(`document.querySelector('.bk-tab[data-page="stats"]').click()`); await sleep(500);
  const kpiText = () => js(`Object.fromEntries([...document.querySelectorAll('#bk-stats-kpis .bk-kpi')].map((k) => [k.querySelector('span').textContent, k.querySelector('small')?.textContent || '']))`);
  const sub = await kpiText();
  check("B12c stop'suz işlem R'siz sayılır: R'li 1 / 2", /1 R'siz$/.test(sub["Kazanma oranı"]) && sub["Kâr faktörü"] === "R'li 1 / 2 işlem", JSON.stringify(sub));
  // Every account at once: their balances do not add up, what they made does.
  await setFilter(""); await sleep(400);
  const all = await kpiText();
  const acct = await js(`[...document.querySelectorAll('.bk-card h3')].find((h) => h.textContent === 'Hesap durumu')?.parentElement.textContent || ''`);
  const line = await js(`document.querySelector('.bc-head h3')?.textContent || ''`);
  check("B12d Toplam: K/Z'ler toplanır, çizgisi sıfırdan; hesap durumu bir hesap ister", /^\d+ hesabın toplamı$/.test(all["Net K/Z"]) && all["Zirveden düşüş"] === "hesaplar birlikte" && /^Toplam K\/Z · \d+ hesap$/.test(line) && /bir hesap seç/.test(acct), JSON.stringify({ all, line, acct: acct.slice(0, 80) }));
  await setFilter("Challenge Faz 1");
  if (noStop?.id) await api(`/api/journal/${noStop.id}`, { method: "DELETE" });

  // Settings save themselves: a chip added and removed, a cost added.
  await js(`document.querySelector('.bk-tab[data-page="settings"]').click()`); await sleep(500);
  await js(`(() => { const i = document.querySelector('#bs-list-setup .bk-chip-add'); i.value = 'E2E Setup'; i.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true })); })()`); await sleep(900);
  const added = (await api("/api/book/settings")).body.lists.setup;
  await js(`[...document.querySelectorAll('#bs-list-setup .bk-chip')].find((c) => c.textContent.startsWith('E2E Setup')).querySelector('button').click()`); await sleep(900);
  const removed = (await api("/api/book/settings")).body.lists.setup;
  await js(`document.getElementById('bs-cost-sym').value = 'e2eusd'; document.getElementById('bs-cost-val').value = '0.7'; document.getElementById('bs-cost-add').click()`); await sleep(900);
  const costs = (await api("/api/book/settings")).body.costs;
  const ui = await js(`({ textareas: document.querySelectorAll('.bk-settings textarea').length, submit: !!document.querySelector('.bk-settings button[type=submit]'), status: document.getElementById('bs-status').textContent, row: !!document.querySelector('#bs-costs tr[data-sym="E2EUSD"]') })`);
  await shot("book_settings");
  check("B12c Ayarlar: etiket eklendi/çıkarıldı, maliyet eklendi, kendiliğinden kaydedildi",
    added.includes("E2E Setup") && !removed.includes("E2E Setup") && costs.E2EUSD === 0.7 && ui.textareas === 0 && !ui.submit && ui.status === "✓ Kaydedildi" && ui.row,
    JSON.stringify({ added: added.slice(-2), removed: removed.slice(-2), cost: costs.E2EUSD, ui }));

  // The ready-made names by way of trading: a press puts them on the list, another
  // takes back those nobody uses.
  const sets = () => js(`[...document.querySelectorAll('#bs-sets button')].map((b) => b.textContent + (b.getAttribute('aria-pressed') === 'true' ? '+' : '')).join()`);
  const pick = (name) => js(`[...document.querySelectorAll('#bs-sets button')].find((b) => b.textContent === ${JSON.stringify(name)}).click()`);
  const lists = async () => (await api("/api/book/settings")).body.lists;
  const seen = [await sets()], was = await lists();
  await pick("Fibonacci"); await sleep(900);
  seen.push(await sets());
  const fib = (await lists()).setup, chips = await js(`[...document.querySelectorAll('#bs-list-setup .bk-chip span')].map((x) => x.textContent)`);
  await shot("book_sets");
  await pick("Fibonacci"); await sleep(900);
  await pick("ICT"); await sleep(900);
  await pick("ICT"); await sleep(900);
  seen.push(await sets());
  const left = await lists();
  check("B12e hazır set: adları listeye ekleniyor ve kaydediliyor; kapatınca yalnız kullanılmayanlar çıkıyor",
    seen[0] === "Genel,Destek-direnç,İndikatör,SMC,ICT,Fibonacci" && seen[1] === seen[0] + "+" && seen[2] === seen[0]
      && ["61.8 geri çekilme", "78.6 geri çekilme", "Uzatma hedefi"].every((n) => fib.includes(n) && chips.includes(n) && !left.setup.includes(n))
      && was.setup.every((n) => fib.includes(n)) && left.setup.includes("Sweep + CHoCH + FVG") && !left.setup.includes("MMXM Buy Model") && left.session.length > 0,
    JSON.stringify({ seen, was, left }));

  // Delete the trade from its card.
  await js(`document.querySelector('.bk-tab[data-page="journal"]').click()`); await sleep(500);
  await js(`[...document.querySelectorAll('.bk-list tbody tr')].find((tr) => tr.textContent.includes('XAUUSD'))?.click()`); await sleep(300);
  // Deleting is immediate on the page, undoable for a few seconds, and only
  // then reaches the server; no browser confirm.
  const listed = () => js(`[...document.querySelectorAll('.bk-list tbody tr')].some((tr) => tr.textContent.includes('XAUUSD'))`);
  await js(`window.confirm = () => { throw new Error('confirm çağrıldı'); }; document.querySelector('#bk-panel .bk-del').click()`); await sleep(300);
  const undoShown = await js(`(() => { const t = document.getElementById('toast'); return !t.hidden && !!t.querySelector('button') && t.textContent.includes('Geri al'); })()`);
  const goneNow = !(await listed());
  await js(`document.querySelector('#toast button').click()`); await sleep(300);
  const back = await listed();
  check("B13a sil → satır hemen gitti, Geri al çıktı; Geri al → satır döndü", goneNow && undoShown && back, JSON.stringify({ goneNow, undoShown, back }));
  await js(`[...document.querySelectorAll('.bk-list tbody tr')].find((tr) => tr.textContent.includes('XAUUSD'))?.click()`); await sleep(200);
  await js(`document.querySelector('#bk-panel .bk-del').click()`); await sleep(5800);
  list = (await api("/api/journal")).body;
  check("B13 işlem birkaç saniye sonra sunucudan silindi", !list.some((t) => t.symbol === "XAUUSD"), String(list.length));
  await api("/api/book/settings", { method: "POST", body: JSON.stringify({ ...s, startBalance: 10000 }) });
} catch (err) {
  check("betik", false, err.message);
}
print(issues);
b.close();
