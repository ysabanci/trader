// The panel in English, as somebody who reads no Turkish meets it: every page,
// pane and form, wide and on a phone, with whatever the server puts on them. The
// dictionary's own test (internal/lang/complete_test.go) knows that each string
// has an English; this one sees what comes together on a page — an answer of the
// server's, a sentence joined from pieces, a word kept as data. An account and a
// visitor walk side by side, each in a browser of its own.
import { readFileSync, readdirSync } from "node:fs";
import { open, tally, sleep, BASE } from "./lib.mjs";

const { check, print } = tally();
// The words found on the Turkish side of the dictionary alone.
const DICT = "internal/lang/en/";
const words = (s) => s.replace(/\$\{[^}]*\}|<[^>]*>|https?:\/\/\S+/g, " ").match(/\p{L}{2,}/gu)?.map((w) => w.toLowerCase()) || [];
const tr = new Set(), en = new Set();
for (const f of readdirSync(DICT)) {
  for (const entry of readFileSync(DICT + f, "utf8").split(/\n\s*\n/)) {
    const lines = entry.split("\n").filter((l) => l && !/^##? /.test(l));
    if (lines.length > 1) words(lines[0]).forEach((w) => tr.add(w));
    if (lines.length) words(lines.at(-1)).forEach((w) => en.add(w));
  }
}
const turkish = [...tr].filter((w) => !en.has(w) && !/^(on|in|is|york|et)$/.test(w));

const seen = {}, cut = {}, answers = new Set();

// walker is a browser and what both walks do in it.
async function walker(port) {
  const b = await open({ port, width: 1440, height: 900, scale: 1 });
  const { js, send } = b;
  // What each page answers its requests with is kept, to be read for Turkish too.
  await send("Page.addScriptToEvaluateOnNewDocument", { source: `(() => {
    window.__said = []; const own = window.fetch;
    window.fetch = async (...a) => { const r = await own(...a); const u = String(a[0]?.url || a[0]);
      if (u.includes('/api/')) r.clone().text().then((t) => window.__said.push([new URL(u, location.href).pathname, t])).catch(() => 0); return r; };
  })()` });

  // left lists the Turkish on the page: the text that is drawn, and what a
  // pointer or a screen reader would be told. What is somebody else's — a
  // headline, a note — is not the page's to translate.
  const THEIRS = ".news-item, .hn-item, .ptitle, .lang-pick, #lang-btn, .lk-seg [data-value=tr], .source-row .nm, .ff-grid b";
  const left = () => js(`(() => {
    const list = new Set(${JSON.stringify(turkish)}), out = new Set();
    const isTurkish = (s) => /[çğıöşüÇĞİÖŞÜ]|K\\/Z/.test(s) || (s.match(/\\p{L}{2,}/gu) || []).some((w) => list.has(w.toLowerCase()));
    const look = (s, e, how) => { s = s.replace(/\\s+/g, ' ').replace(/\\b[A-Z0-9]{2,}(, [A-Z0-9]{2,})+/g, '').trim(); // a list of symbols is nobody's language
      if (s && isTurkish(s) && !e.closest(${JSON.stringify(THEIRS)})) out.add((e.id || e.className || e.tagName) + how + ' «' + s.slice(0, 70) + '»'); };
    const walk = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    for (let n; (n = walk.nextNode());) if (n.parentElement && !n.parentElement.closest('script, style')) look(n.textContent, n.parentElement, '');
    for (const e of document.body.querySelectorAll('[title], [aria-label], [placeholder], [alt]')) for (const a of ['title', 'aria-label', 'placeholder', 'alt']) if (e.getAttribute(a)) look(e.getAttribute(a), e, '@' + a);
    look(document.title, document.documentElement, 'title');
    return [...out]; })()`);
  // tight is what no longer fits: a page pushed sideways, a label cut short.
  const tight = () => js(`(() => {
    const out = [], page = document.scrollingElement;
    if (page.scrollWidth > innerWidth + 1) out.push('sayfa ' + page.scrollWidth + '/' + innerWidth);
    const rolls = (e) => { for (let p = e.parentElement; p; p = p.parentElement) if (/auto|scroll|hidden/.test(getComputedStyle(p).overflowX) && p !== document.body && p !== page) return true; return false; };
    for (const e of document.querySelectorAll('button, a, .tab, th, td, label, h1, h2, h3, summary, option:checked, [class*=chip], [class*=kpi], [class*=pill]')) {
      const text = e.textContent.replace(/\\s+/g, ' ').trim(), at = (e.id || e.className || e.tagName) + ' «' + text.slice(0, 34) + '»';
      if (!e.getClientRects().length || !text || e.closest('.news-item, .hn-item, .home-main, .cp-label, .ptitle, .source-row, .hp, svg')) continue;
      const c = getComputedStyle(e), q = e.getBoundingClientRect(); if (c.visibility === 'hidden') continue;
      if (e.scrollWidth > e.clientWidth + 1 && c.overflowX === 'hidden' && e.clientWidth > 0) out.push('kesik ' + at + ' ' + e.scrollWidth + '/' + e.clientWidth);
      else if (q.width && q.right > innerWidth + 1 && !rolls(e)) out.push('dışarıda ' + at);
    }
    return [...new Set(out)]; })()`);
  // told is the Turkish in the answers of the server since the last look.
  const MINE = /^(note|lesson|title|summary|text|url|agent|name|email|firstName|lastName|username|says|quote|added|removed|gone|lines|source|sources)$/;
  const told = async () => {
    const said = JSON.parse(await js(`JSON.stringify((window.__said || []).splice(0))`) || "[]"), out = new Set();
    const read = (v, key, at) => {
      if (typeof v === "string") { if (/[çğıöşüÇĞİÖŞÜ]/.test(v) && !(MINE.test(key) && /news|admin/.test(at))) out.add(`${at} ${key}: ${v.slice(0, 70)}`); }
      else if (Array.isArray(v)) v.forEach((x) => read(x, key, at));
      else if (v && typeof v === "object") for (const k in v) read(v[k], k, at);
    };
    for (const [at, text] of said) { try { read(JSON.parse(text), "", at); } catch { /* not JSON */ } }
    return [...out];
  };

  const nav = async (path, ms = 2500) => { await send("Page.navigate", { url: BASE + path }); await sleep(ms); };
  const go = async (path, ms = 1200) => { await js(`history.pushState(null, '', '${path}'); dispatchEvent(new PopStateEvent('popstate'))`); await sleep(ms); };
  const click = (sel, ms = 500) => js(`(() => { const e = document.querySelector('${sel}'); if (!e) return false; e.click(); return true; })()`).then(async (r) => { await sleep(ms); return r; });
  const pane = (name) => js(`${b.MOD("sidebar.js")}.then((m) => m.setPane('${name}'))`).then(() => sleep(700));
  const escape = async () => { await js(`document.querySelectorAll('dialog[open]').forEach((d) => d.close()); document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })); document.body.click()`); await sleep(250); };
  const width = async (w, h) => { await send("Emulation.setDeviceMetricsOverride", { width: w, height: h, deviceScaleFactor: 1, mobile: w < 700 }); await sleep(500); };
  const post = (url, body) => js(`fetch('${url}', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: ${JSON.stringify(JSON.stringify(body))} }).then((r) => r.json().catch(() => ({ status: r.status })))`);
  const get = (url) => js(`fetch('${url}').then((r) => r.json())`);

  const look = async (name) => {
    for (const x of await left()) (seen[x] ||= name);
    for (const x of await tight()) (cut[x] ||= name);
    for (const x of await told()) answers.add(x);
  };
  const PAGES = [["/pano", 1600], ["/haberler", 900], ["/journal", 900], ["/journal/liste", 700], ["/journal/backtest", 700], ["/journal/istatistik", 800],
    ["/journal/bt-analiz", 600], ["/journal/ayarlar", 600], ["/journal/denemeler", 900], ["/profil", 700], ["/gorunum", 500], ["/kayitli", 600], ["/chartgo/BTCUSDT/15m", 2500]];
  const walk = async (who, widths) => {
    for (const [w, h] of widths) {
      await width(w, h);
      for (const [path, ms] of PAGES) { await go(path, ms); await js(`document.querySelectorAll('main details').forEach((d) => { d.open = true; })`); await look(`${who} ${path} ${w}`); }
      await go("/grafik/BTCUSDT/15m", 2500);
      await js(`if (document.getElementById('demo-quick').hidden) document.getElementById('btn-demo').click()`);
      for (const p of ["watch", ...(w > 720 ? ["demo"] : []), "alerts", "calendar", ""]) { await pane(p); await look(`${who} grafik ${p} ${w}`); }
      if (w > 720) continue;
      await click("#btn-more"); await look(`${who} grafik menüsü ${w}`); await escape();
      await go("/pozisyonlar", 1500); await look(`${who} pozisyonlar ${w}`);
      await click(".pz-card", 900); await look(`${who} pozisyon ${w}`);
      await pane("account"); await look(`${who} demo hesaplar ${w}`); await pane("");
      for (const n of [2, 3]) { await click(`.pz-tabs button:nth-child(${n})`); await look(`${who} pozisyonlar ${n} ${w}`); }
    }
    await width(1440, 900);
  };
  return { b, js, send, nav, go, click, pane, escape, width, post, get, look, walk };
  }
  /* ── an account: the choice of a language, every page and form ──────── */

async function account({ js, send, nav, go, click, pane, escape, width, post, get, look, walk }) {
  check("Türkçe hesap Türkçe açılıyor", (await js(`document.documentElement.lang`)) === "tr");
  await post("/api/demo/orders", { symbol: "binance:BTCUSDT", side: "long", type: "market", lots: 1 });
  await send("Page.navigate", { url: BASE + "/gorunum" }); await sleep(3000);
  await js(`[...document.querySelectorAll('.lk-seg button')].find((x) => x.dataset.value === 'en').click()`); await sleep(3500);
  check("Görünüm'den İngilizceye geçiliyor", (await js(`document.documentElement.lang + ' ' + document.querySelector('.lk-title').textContent`)) === "en Appearance");
  check("adresten dil sözcüğü çıkıyor", (await js(`location.pathname + location.search`)) === "/gorunum");
  await send("Page.navigate", { url: BASE + "/pano" }); await sleep(3500);
  check("seçim kalıcı", (await js(`document.documentElement.lang + ' ' + document.getElementById('m-title').textContent`)) === "en Dashboard");

  /* ── what is kept stays one thing ───────────────────────────────────── */

  const trade = { symbol: "binance:ETHUSDT", interval: "15m", side: "long", entryTime: new Date(Date.now() - 7200e3).toISOString(), entryPrice: 100, stopPrice: 95, targetPrice: 110,
    exitTime: new Date(Date.now() - 3600e3).toISOString(), exitPrice: 110, outcome: "target", rulesOk: "Yes", overnight: "No", emotion: "Calm", bias: "Neutral", sessionTag: "Outside KZ", account: "Personal", note: "Kendi notum: Evet" };
  await post("/api/journal", trade);
  const mine = (list) => list.find((t) => t.symbol === "binance:ETHUSDT" && t.note === trade.note) || {};
  const said = (t) => [t.rulesOk, t.overnight, t.emotion, t.bias, t.sessionTag, t.account].join(" ");
  const inEnglish = mine(await get("/api/journal?limit=500"));
  check("İngilizce girilen işlem İngilizce okunuyor", said(inEnglish) === "Yes No Calm Neutral Outside KZ Personal", said(inEnglish));
  check("kişinin kendi notuna dokunulmuyor", inEnglish.note === trade.note, inEnglish.note);
  // The list's columns are found by a key and not by their headings, which this
  // language has its own words for: a row kept only its R, and privacy hid nothing.
  await width(390, 844);
  await send("Page.navigate", { url: BASE + "/journal/liste" }); await sleep(3500);
  await click(".bk-acct");
  const row = await js(`(() => { const r = [...document.querySelectorAll('.bk-list tr.bk-row')].find((x) => x.textContent.includes('ETHUSDT')), seen = (t) => getComputedStyle(t).display !== 'none' && t.textContent.trim();
    document.documentElement.classList.add('privacy'); const hidden = [...r.children].filter((t) => /blur/.test(getComputedStyle(t).filter)).map((t) => t.dataset.c); document.documentElement.classList.remove('privacy');
    return { seen: [...r.children].filter(seen).map((t) => t.dataset.c).join(), hidden: hidden.join() }; })()`);
  check("telefonda işlem satırı İngilizcede de tam, gizli tutar gizli", row.seen === "date,symbol,side,r,pnl" && row.hidden === "pnl", JSON.stringify(row));
  await width(1440, 900);
  await send("Page.navigate", { url: BASE + "/pano?lang=tr" }); await sleep(3000);
  const inTurkish = mine(await get("/api/journal?limit=500"));
  check("aynı işlem Türkçede Türkçe", said(inTurkish) === "Evet Hayır Sakin Nötr Killzone dışı Kişisel", said(inTurkish));
  check("hata iletileri okuyanın dilinde", (await post("/api/demo/orders", { symbol: "", side: "long", type: "market", lots: 1 })).error === "sembol gerekli");
  await send("Page.navigate", { url: BASE + "/pano?lang=en" }); await sleep(3000);
  const refused = (await post("/api/demo/orders", { symbol: "", side: "long", type: "market", lots: 1 })).error || "";
  check("İngilizcede hata iletisi İngilizce", /symbol/i.test(refused) && !/gerekli/.test(refused), refused);

  // A firm's programme on both sides, chosen in English: a prop account to watch
  // and an evaluation in the demo, with the firm's notes and phases on them.
  const programme = (await get("/api/prop/presets")).find((x) => x.rules.note && x.phases.length > 2), size = programme.sizes[0].initialBalance;
  const profile = await post("/api/prop/profiles", { ...programme.rules, name: `${programme.firm} · ${programme.phases[0].phase}`, firm: programme.firm, program: programme.program, phase: programme.phases[0].phase, initialBalance: size });
  await post("/api/prop/account", { profileId: profile.id, balance: size });
  const started = await post("/api/demo/start", { firm: programme.firm, program: programme.program, phase: programme.phases[1].phase, size });
  check("İngilizce seçilen aşama başlıyor", programme.phases[1].phase === "Phase 2" && !started.error, started.error);
  await nav("/pano?lang=tr");
  const own = (await get("/api/prop/profiles")).find((x) => x.id === profile.id) || {}, demo = await get("/api/demo");
  check("firmanın kuralları iki dilde de tek kayıt", own.phase === "Faz 1" && / · Faz 1$/.test(own.name) && /[çğıöşü]/.test(own.note) && demo.demos.some((x) => / · Faz 2$/.test(x.name)), JSON.stringify([own.name, own.phase, own.note?.slice(0, 40), demo.demos.map((x) => x.name)]));
  await nav("/pano?lang=en");

  /* ── every page ─────────────────────────────────────────────────────── */

  await walk("hesap", [[1440, 900], [390, 844]]);
  await width(747, 900); await go("/pano", 1200); await look("hesap pano 747"); await go("/grafik/BTCUSDT/15m", 2500); await look("hesap grafik 747"); await width(1440, 900);

  // The guide, all of it, once: its pages are one long text.
  await go("/kilavuz", 1500); await look("kılavuz");

  /* ── what opens over them ───────────────────────────────────────────── */

  await go("/grafik/BTCUSDT/15m", 3500);
  await pane("demo"); await click("#dd-new", 1200); await look("yeni demo"); await escape();
  await click("#dd-fees", 800); await look("demo komisyonu"); await escape();
  await pane("alerts");
  for (const t of [1, 2, 0]) { await js(`document.querySelectorAll('.alert-tabs button')[${t}].click()`); await sleep(700); await js(`document.querySelectorAll('.alert-tabs ~ * details').forEach((d) => { d.open = true; })`); await look(`alarmlar ${t}`); }
  await click(".alert-add", 900); await look("alarm formu"); await escape();
  await pane("");
  for (const sel of ["#btn-indicators", "#btn-layers", "#btn-more", "#btn-layout", "#btn-chart-settings", "#chart-recent", "#btn-replay", "#btn-screenshot", "#guard-pill", "#cal-pill", "#account-btn",
    "#registrations-btn", "#returns-btn", "#system-btn"]) {
    if (await click(sel, 900)) { await look(sel); await escape(); }
  }
  if (await click("#firms-btn", 1200)) { await js(`document.querySelectorAll('.ff-firm').forEach((d) => { d.open = true; })`); await sleep(600); await look("firma bilgileri"); await escape(); }
  for (let i = 0, n = await js(`document.querySelectorAll('.ind-row [title=Settings]').length`); i < n; i++) { await js(`document.querySelectorAll('.ind-row [title=Settings]')[${i}]?.click()`); await sleep(400); await look("gösterge ayarı"); await escape(); }
  await js(`dispatchEvent(new KeyboardEvent('keydown', { key: 'k', metaKey: true, bubbles: true })); document.dispatchEvent(new KeyboardEvent('keydown', { key: 'k', metaKey: true, bubbles: true }))`); await sleep(700);
  await look("komut çubuğu"); await escape();
  for (const x of await js(`[...document.querySelectorAll('.rail-btn')].map((x, i) => i)`)) { await js(`document.querySelectorAll('.rail-btn')[${x}]?.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true }))`); await sleep(120); await look("çizim araçları"); }
  await escape();
  await go("/journal/liste", 1200); await js(`[...document.querySelectorAll('#view-book button')].find((x) => /^\\+/.test(x.textContent))?.click()`); await sleep(700); await look("yeni işlem"); await escape();
  await click("#bk-excel", 600); await look("Excel");
}

/* ── a visitor: the front page and the sample account ───────────────── */

async function visitor({ js, send, width, look, walk }) {
  await js(`fetch('/api/auth/logout', { method: 'POST' })`);
  await send("Page.navigate", { url: BASE + "/login?lang=en" }); await sleep(1200);
  for (const p of ["/login", "/register", "/forgot", "/reset?token=x", "/activate?token=x"]) for (const w of [1440, 390]) {
    await width(w, 844); await send("Page.navigate", { url: BASE + p }); await sleep(700); await look(`${p} ${w}`);
  }
  check("giriş sayfasında öbür dilin bağlantısı", (await js(`[...document.querySelectorAll('.lang-pick a')].filter((a) => a.offsetParent).map((a) => a.textContent).join()`)) === "Türkçe");
  await width(1440, 900);
  for (let i = 0; i < 20 && !(await js(`fetch('/api/auth/guest', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{"sample":true}' }).then((r) => r.ok)`)); i++) await sleep(1000);
  await send("Page.navigate", { url: BASE + "/pano" }); await sleep(3500);
  await walk("örnek", [[1440, 900], [390, 844]]);
}

const [one, two] = await Promise.all([walker(19306), walker(19307)]);
await Promise.all([account(one), visitor(two)]);

const lines = (o) => Object.entries(o).map(([k, v]) => `${v}: ${k}`);
const say = (list, n = 60) => list.slice(0, n).join("\n      ");
check("İngilizce sayfalarda Türkçe kalmadı", !Object.keys(seen).length, `${Object.keys(seen).length}\n      ${say(lines(seen))}`);
check("sunucunun cevaplarında Türkçe kalmadı", !answers.size, `${answers.size}\n      ${say([...answers])}`);
check("İngilizcede taşan ya da kesilen yazı yok", !Object.keys(cut).length, `${Object.keys(cut).length}\n      ${say(lines(cut))}`);

const issues = [one, two].flatMap((w) => w.b.issues.filter((x) => !/40[0-9]|429/.test(x)));
check("İngilizce sayfalar konsola hata yazmıyor", !issues.length, issues.slice(0, 4).join(" | "));
print();
one.b.close(); two.b.close();
process.exit(0);
