// prop: which prop account is yours — the firm, then its programmes, the phase
// and the size, each list holding only what the one before it leaves. The prop
// panel sets the account up with it and moves it to the next phase; the
// profile dialog fills a profile with it, or takes rules typed by hand.
import { open, tally, sleep } from "./lib.mjs";

const { check, print } = tally();
const b = await open({ port: 19310, width: 1280, height: 900 });
const js = b.js;
const api = (path, opts = {}) => js(`fetch(${JSON.stringify(path)}, ${JSON.stringify({ headers: { "Content-Type": "application/json" }, ...opts })}).then(async (r) => ({ status: r.status, body: await r.json().catch(() => null) }))`);
const state = () => js(`({ more: document.getElementById('prop-more').open, name: document.getElementById('prop-name').value,
  sum: [...document.querySelectorAll('#prop-sum .pc-rule')].map((r) => r.textContent), note: !document.getElementById('prop-note-row').hidden, picker: !document.getElementById('prop-picker').hidden,
  open: document.getElementById('prop-dialog').open })`);
// choose picks from a list inside root, or presses a chip of a row; root is
// the panel or the dialog. steps is what the choices stand at.
const PANEL = "#guard-pop", DIALOG = "#prop-dialog";
const choose = async (root, cls, value) => { await js(`(() => { const s = document.querySelector('${root} .${cls}'); s.value = ${JSON.stringify(value)}; s.dispatchEvent(new Event('change', { bubbles: true })); })()`); await sleep(150); };
const chip = async (root, row, text) => { await js(`[...document.querySelectorAll('${root} .pp [aria-label="${row}"] button')].find((x) => x.textContent.startsWith(${JSON.stringify(text)}))?.click()`); await sleep(150); };
const steps = (root) => js(`(() => { const r = document.querySelector('${root}'), f = r.querySelector('.pp-firm'), p = r.querySelector('.pp-program'), vis = (x) => !!x && x.getClientRects().length > 0;
  return { firm: f.value, groups: [...f.querySelectorAll('optgroup')].map((g) => g.label + ' ' + g.children.length), programs: [...p.options].map((o) => o.textContent), program: p.value, locked: p.disabled,
    rows: [...r.querySelectorAll('.pp-row')].map((x) => x.firstChild.textContent), on: [...r.querySelectorAll('.pp .on')].map((x) => x.innerText.replace(/\\s+/g, ' ')),
    note: vis(r.querySelector('.pp-note')) ? r.querySelector('.pp-note').textContent : '', link: r.querySelector('.pp-note a')?.href || '',
    sum: [...r.querySelectorAll('.prop-sum .pc-rule')].filter(vis).map((x) => x.textContent), balance: vis(r.querySelector('#guard-balance')) ? r.querySelector('#guard-balance').value : null }; })()`);
const ready = async (root) => { for (let i = 0; i < 40 && !(await js(`document.querySelectorAll('${root} .pp-firm optgroup').length > 0`)); i++) await sleep(150); };
const press = async (root, text) => { await js(`[...document.querySelectorAll('${root} button')].find((x) => x.textContent === ${JSON.stringify(text)})?.click()`); await sleep(400); };
const panel = () => js(`document.getElementById('guard-pop').innerText.replace(/\\s+/g, ' ')`);

try {
  // A new account: the panel under the top bar's shield asks which one it is.
  await api("/api/prop/account", { method: "DELETE" });
  for (const p of (await api("/api/prop/profiles")).body || []) await api(`/api/prop/profiles/${p.id}`, { method: "DELETE" });
  await js(`location.reload()`); await sleep(3000);
  await js(`document.getElementById('guard-pill').click()`); await ready(PANEL);
  let s = await steps(PANEL);
  check("P0 Prop paneli önce firmayı soruyor: firmalar türüne göre ayrılmış, program firma seçilene kadar kapalı",
    /^Forex ve CFD \d\d,Kripto \d,Vadeli \(futures\) \d$/.test(s.groups.join()) && s.locked && s.programs.join() === "Önce firmanı seç" && !s.rows.length && s.balance === null, JSON.stringify(s));
  await choose(PANEL, "pp-firm", "FundedNext");
  s = await steps(PANEL);
  check("P0b firma seçilince yalnız onun programları gelir, hiçbiri kendiliğinden seçilmez",
    !s.locked && s.program === "" && s.programs.join() === "Programını seç,Stellar 2-Step · hedef 8% + 5%,Stellar 1-Step · hedef 10%,Stellar Lite · hedef 8% + 4%" && !s.rows.length, JSON.stringify(s));
  await choose(PANEL, "pp-program", "Stellar 2-Step");
  const mid = await steps(PANEL);
  await chip(PANEL, "Boyut", "25K");
  s = await steps(PANEL);
  const ways = await js(`[...document.querySelectorAll('${PANEL} .guard-ways button')].filter((x) => x.getClientRects().length).map((x) => x.textContent).join()`);
  await press(PANEL, "Gerçek hesabımı izle");
  const real = await steps(PANEL);
  check("P0c program aşamayı ve boyutu açar; boyut seçilince kurallar hazır, demo mu gerçek mi sorulur; bakiye yalnız gerçek hesapta",
    mid.rows.join() === "Aşama,Boyut" && mid.on.join() === "Faz 1" && ways === "Demo başlat,Gerçek hesabımı izle" && s.on.join() === "Faz 1,25K 199.99 $" && s.balance === null && real.balance === "25000" && s.sum.length === 4 && /199\.99 \$, tek sefer/.test(s.note) && s.link.startsWith("https://fundednext.com/"), JSON.stringify({ mid, s, ways, real: real.balance }));
  await b.shot("prop_panel_pick");
  // One name for a place, here as in the dialog.
  await choose(PANEL, "pp-firm", "FTMO"); await choose(PANEL, "pp-program", "1-Step"); await chip(PANEL, "Boyut", "10K");
  const byName = await js(`[...document.querySelectorAll('${PANEL} .pp-firm optgroup')].map((g) => [...g.children].map((o) => o.textContent))`);
  const cost = await js(`document.querySelector('${PANEL} .pp-note')?.textContent || ''`);
  check("P0c1 firmalar ada göre sıralı; seçilen programın işlem komisyonu ve gecelik swap'ı yazıyor", byName.flat().length > 40 && byName.every((g) => g.every((x, i) => !i || g[i - 1].toLowerCase() <= x.toLowerCase())) && /Komisyonforex lot başına 5 \$/.test(cost) && /Gecelik swapalıyor; kendi oranlarıylaokundu: \d+ [A-Z][a-zçğıöşü]+ 20\d\d/.test(cost) && /Kaldıraçforex 1:66\.67–1:100metal 1:50/.test(cost),
    JSON.stringify({ n: byName.map((g) => g.length), cost: cost.slice(-260) }));
  check("P0c2 sıfırlama yeri tek adla: Prag", (await steps(PANEL)).sum.some((t) => /00:00 Prag$/.test(t)), JSON.stringify((await steps(PANEL)).sum));
  // Another firm takes the place of all of it; one programme alone is taken.
  await choose(PANEL, "pp-firm", "Topstep");
  const top = await steps(PANEL);
  await choose(PANEL, "pp-firm", "FundedNext");
  const again = await steps(PANEL);
  check("P0d firma değişince eski seçimler kalkar; tek programlı firmada program seçili gelir", top.program === "Trading Combine" && top.balance === null && top.rows.join() === "Aşama,Boyut" && top.on.join() === "Değerlendirme" && again.program === "" && !again.rows.length && again.balance === null, JSON.stringify({ top, again }));

  await choose(PANEL, "pp-program", "Stellar 2-Step"); await chip(PANEL, "Boyut", "25K"); await press(PANEL, "Gerçek hesabımı izle");
  await js(`document.getElementById('guard-start').click()`); await sleep(1200);
  let acct = (await api("/api/prop/account")).body;
  check("P0e Takibi başlat: profil ve hesap tek adımda kurulur", acct.profile?.name === "FundedNext Stellar 2-Step 25K · Faz 1" && acct.profile.program === "Stellar 2-Step" && acct.profile.phase === "Faz 1" && acct.standing?.balance === 25000 && /FundedNext Stellar 2-Step 25K · Faz 1/.test(await panel()), JSON.stringify(acct.profile));

  // The phase passed: the same account's next one, its balance starting again.
  await js(`document.getElementById('guard-pill').click()`); await sleep(200); await js(`document.getElementById('guard-pill').click()`); await sleep(900);
  await press(PANEL, "Bakiye"); await press(PANEL, "Faz 2'ye geçtim"); await ready(PANEL); await sleep(300);
  s = await steps(PANEL);
  await js(`document.getElementById('guard-start').click()`); await sleep(1200);
  acct = (await api("/api/prop/account")).body;
  check("P0f Faz 2'ye geçtim: aynı program ve boyut, ikinci aşama, bakiye baştan", s.firm === "FundedNext" && s.program === "Stellar 2-Step" && s.on.join() === "Faz 2,25K 199.99 $" && s.balance === "25000" && acct.profile.phase === "Faz 2" && acct.profile.profitTargetPct === 5, JSON.stringify({ s, p: acct.profile }));
  await press(PANEL, "Bakiye");
  const last = await js(`[...document.querySelectorAll('#guard-pop .guard-acct button')].map((x) => x.textContent)`);
  await press(PANEL, "Hesabı değiştir"); await ready(PANEL);
  const kept = await js(`[...document.querySelectorAll('.guard-saved .tf-chip')].map((x) => x.textContent)`);
  await js(`document.querySelector('.guard-saved .tf-chip').click()`); await sleep(200);
  await press(PANEL, "Gerçek hesabımı izle");
  s = await steps(PANEL);
  check("P0g Hesabı değiştir kayıtlı profilleri de sunar; seçilince kuralları ve bakiyesi hazır", last.join() === "Hesabı değiştir,Kuralları düzenle,Fonlandım" && kept.join() === "FundedNext Stellar 2-Step 25K · Faz 1,FundedNext Stellar 2-Step 25K · Faz 2" && s.balance === "25000" && s.sum.length === 4, JSON.stringify({ last, kept, s }));
  await press(PANEL, "Vazgeç");

  // A firm that is not on the list: its rules are typed, and the set-up goes
  // on with them. A press inside the dialog does not close the panel.
  await press(PANEL, "Bakiye"); await press(PANEL, "Hesabı değiştir"); await ready(PANEL);
  await choose(PANEL, "pp-firm", "own"); await sleep(300);
  let d = await state();
  const r = await js(`(() => { const x = document.getElementById('prop-name').getBoundingClientRect(); return { x: x.x + 20, y: x.y + 10 }; })()`);
  for (const type of ["mousePressed", "mouseReleased"]) await b.send("Input.dispatchMouseEvent", { type, ...r, button: "left", clickCount: 1 });
  await js(`document.getElementById('prop-name').value = 'Kendi firmam'; document.getElementById('prop-balance').value = '40000'; document.getElementById('prop-save').click()`); await sleep(1200);
  const mine = await js(`({ open: !document.getElementById('guard-pop').hidden, on: document.querySelector('.guard-saved .on')?.textContent, balance: document.getElementById('guard-balance')?.value })`);
  check("P0h listede olmayan firma: kurallar elle girilir, kurulum onunla sürer", d.open && !d.picker && d.more && mine.open && mine.on === "Kendi firmam" && mine.balance === "40000", JSON.stringify({ d, mine }));
  await js(`document.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true }))`);

  // The same rules on the demo: from the followed account's panel, and from the
  // choice itself. Either starts it at the size and goes to its pane, and
  // neither touches the account that is followed.
  const demo = async () => { await sleep(1800); const v = (await api("/api/demo")).body; return { name: v.account.name, balance: v.account.balance, day: v.trial?.dayFloor, at: await js(`location.pathname`), pane: await js(`!document.getElementById('demo-dock').hidden`), shut: await js(`document.getElementById('guard-pop').hidden`), firm: (await api("/api/prop/account")).body.profile?.name }; };
  await b.send("Page.navigate", { url: `${process.env.E2E_BASE || "http://127.0.0.1:18750"}/pano` }); await sleep(3500);
  await js(`document.getElementById('guard-pill').click()`); await sleep(900);
  await press(PANEL, "Bu kurallarla demo başlat");
  const one = await demo();
  check("P0i izlenen hesabın panelinden demo: aynı kurallar, temiz bakiye, grafikte bölmesi açık", one.name === "FundedNext Stellar 2-Step 25K · Faz 2" && one.balance === 25000 && one.day === 23750 && one.at.startsWith("/grafik") && one.pane && one.shut && one.firm === one.name, JSON.stringify(one));
  await js(`document.getElementById('dd-new').click()`); await ready("#demo-new"); await sleep(700);
  const chosen = await steps("#demo-new");
  await js(`document.getElementById('demo-new').close()`);
  check("P0j Yeni demo, izlenen hesabın programı seçili açılıyor", chosen.firm === "FundedNext" && chosen.program === "Stellar 2-Step" && chosen.on.join() === "Faz 2,25K 199.99 $", JSON.stringify(chosen.on));
  // The demo just started is what the bar and the panel are about now; the
  // followed account is the other tab.
  const bar = () => js(`({ label: document.querySelector('#guard-pill .gp-label').textContent, left: document.querySelector('#guard-pill .gp-val').textContent, tip: document.getElementById('guard-pill').title.split('\\n')[0] })`);
  const own = await bar();
  await js(`document.getElementById('guard-pill').click()`); await sleep(900);
  const shown = await panel();
  await press(PANEL, "Gerçek hesap");
  const other = { ...(await bar()), text: await panel(), note: await js(`document.querySelector('${PANEL} .guard-sub')?.title || ''`) };
  check("P0j2 üst çubuk demoyu izliyor; panelde Demo ve Gerçek hesap sekmeleri, seçilen üst çubukta", own.label === "demo günlük" && own.left === "1,250.00" && /^Demo · /.test(own.tip) && /demo hesabın/.test(shown) && /Demo Gerçek hesap/.test(shown)
    && other.label === "gerçek günlük" && /gerçek hesabın/.test(other.text) && /demo işlemlerin buna sayılmaz/.test(other.note), JSON.stringify({ own, other: { ...other, text: other.text.slice(0, 120) }, shown: shown.slice(0, 160) }));
  // Turning to a demo in its pane brings it back up there, on every device.
  await js(`(() => { const s = document.getElementById('dd-demo'); s.dispatchEvent(new Event('change', { bubbles: true })); })()`); await sleep(1500);
  const back = await bar();
  check("P0j3 demo bölmesinden demoya dönülünce üst çubuk da döner", back.label === "demo günlük" && back.left === own.left, JSON.stringify(back));
  await press(PANEL, "Gerçek hesap");
  await press(PANEL, "Bakiye"); await press(PANEL, "Hesabı değiştir"); await ready(PANEL);
  await choose(PANEL, "pp-firm", "Breakout"); await choose(PANEL, "pp-program", "1-Step Turbo"); await chip(PANEL, "Boyut", "5K");
  await b.shot("prop_panel_where");
  await press(PANEL, "Demo başlat");
  const two = await demo();
  check("P0k firma seçilince Demo başlat: 5K temiz demo, izlenen hesap değişmedi", two.name === "Breakout 1-Step Turbo 5K" && two.balance === 5000 && two.pane && two.shut && two.firm === one.firm, JSON.stringify(two));
  for (const d of (await api("/api/demo")).body.demos.filter((d) => d.name !== "Demo")) await api("/api/demo/leave", { method: "POST", body: JSON.stringify({ id: d.id }) });
  await api("/api/prop/account", { method: "DELETE" });
  for (const p of (await api("/api/prop/profiles")).body || []) await api(`/api/prop/profiles/${p.id}`, { method: "DELETE" });
  await js(`location.reload()`); await sleep(3000);

  // The profile dialog, from the backtest page: own rules are open, and a
  // firm's programme fills them.
  await js(`document.getElementById('prop-new').click()`); await ready(DIALOG);
  s = await state();
  check("P1 yeni profil: alanlar açık, özet varsayılan kurallar, not gizli, seçici aynı", s.open && s.more && s.sum.length === 3 && !s.note && s.picker, JSON.stringify(s));
  const rules = () => js(`({ name: document.getElementById('prop-name').value, balance: document.getElementById('prop-balance').value, target: document.getElementById('prop-target').value, daily: document.getElementById('prop-daily').value,
    max: document.getElementById('prop-max').value, reset: document.getElementById('prop-reset').value, zone: document.getElementById('prop-zone').value, mode: document.getElementById('prop-mode').value, pauses: document.getElementById('prop-pauses').checked, ofday: document.getElementById('prop-ofday').checked,
    note: document.querySelector('#prop-dialog .pp-note').textContent })`);
  const pick = async (firm, program, size, phase) => { await choose(DIALOG, "pp-firm", firm); await choose(DIALOG, "pp-program", program); if (phase) await chip(DIALOG, "Aşama", phase); await chip(DIALOG, "Boyut", size); return rules(); };
  let f = await pick("FundedNext", "Stellar 2-Step", "100K");
  s = await state();
  check("P2 program seçilince ad ve kurallar dolar, alanlar katlanır, özet ve kaynak görünür", f.name === "FundedNext Stellar 2-Step 100K · Faz 1" && !s.more && s.sum.some((t) => t.startsWith("Hedef")) && /549\.99 \$, tek sefer/.test(f.note) && /fundednext\.com · okundu: \d+ \p{L}+ 20\d\d/u.test(f.note), JSON.stringify({ ...s, ...f }));
  f = await pick("FundedNext", "Stellar 2-Step", "25K", "Faz 2");
  check("P2b aşama ve boyut hedefi, bakiyeyi ve adı değiştirir", f.name === "FundedNext Stellar 2-Step 25K · Faz 2" && f.target === "5" && f.balance === "25000", JSON.stringify(f));
  // Rules that differ by size, a day that turns at half past, a limit that
  // only stops the day, and a site whose numbers came from a copy.
  const large = await pick("The5ers", "High Stakes", "100K"), small = await pick("The5ers", "High Stakes", "25K");
  const brk = await pick("Breakout", "1-Step Classic", "50K"), hyper = await pick("The5ers", "Hyper Growth", "10K");
  check("P2c boyuta göre limit, 00:30 sıfırlama, günü durduran limit, kopyadan okunan site", large.daily + "/" + large.max === "4/8" && small.daily + "/" + small.max === "5/10" && brk.reset === "00:30" && brk.zone === "UTC" && brk.ofday && /arama motorundaki kopyasından/.test(brk.note) && hyper.pauses && !brk.pauses, JSON.stringify({ large, small, brk, hyper }));
  await pick("FundedNext", "Stellar 2-Step", "100K");
  await b.shot("prop_dialog_preset");

  await js(`(() => { document.getElementById('prop-more').open = true; const t = document.getElementById('prop-target'); t.value = '8'; t.dispatchEvent(new Event('input', { bubbles: true })); })()`); await sleep(150);
  s = await state();
  check("P3 alan değişince özet güncellenir", s.sum.some((t) => /^Hedef\s*8%$/.test(t)), JSON.stringify(s.sum));

  await js(`document.getElementById('prop-note-add').click()`); await sleep(100);
  s = await state();
  check("P4 + Not ekle notu açar", s.note && (await js(`document.getElementById('prop-note-add').hidden`)), JSON.stringify(s));

  await js(`document.getElementById('prop-name').value = 'E2E prop'; document.getElementById('prop-save').click()`); await sleep(1200);
  const list = (await api("/api/prop/profiles")).body || [];
  const saved = list.find((p) => p.name === "E2E prop");
  check("P5 kaydedildi: pencere kapandı, hedef 8, öteki kurallar hazır profilden", !(await state()).open && saved && saved.profitTargetPct === 8 && saved.dailyLossPct === 5 && saved.resetHour === 17 && saved.resetZone === "America/New_York", JSON.stringify(saved || list.map((p) => p.name)));
  // The backtest page's list has it; Düzenle opens it without the picker and
  // with Sil, which removes it.
  await js(`[...document.querySelectorAll('#prop-list .prop-card')].find((c) => c.textContent.includes('E2E prop')).querySelector('button').click()`); await sleep(500);
  const edit = await state();
  check("P6 Düzenle profili açar; seçici yalnız yenisinde", edit.open && edit.name === "E2E prop" && !edit.picker && edit.more, JSON.stringify(edit));
  const del = await js(`!document.getElementById('prop-delete').hidden && document.getElementById('prop-name').value`);
  // The page asks in its own dialog, not the browser's confirm.
  await js(`window.confirm = () => { throw new Error('confirm çağrıldı'); }; document.getElementById('prop-delete').click()`); await sleep(400);
  const asked = await js(`(() => { const d = document.querySelector('.ask-dlg'); return d && d.open ? d.querySelector('h3').textContent : null; })()`);
  await js(`document.querySelector('.ask-dlg button[value="ok"]').click()`); await sleep(1200);
  check("P7a silme uygulamanın kendi penceresinde soruluyor", asked === "Profil silinsin mi?", String(asked));
  const left = ((await api("/api/prop/profiles")).body || []).filter((p) => p.name === "E2E prop").length;
  check("P7 Düzenle → Sil profili siler", del === "E2E prop" && left === 0 && !(await state()).open, JSON.stringify({ del, left }));
} catch (err) {
  check("betik", false, err.message);
}
print(b.issues);
b.close();
