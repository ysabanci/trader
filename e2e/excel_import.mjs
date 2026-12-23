// excel_import: the Journal tab's "Excel'den al" — a workbook laid out as
// Trade_Journal_v2.xlsx is chosen, the preview says what it holds, the rows
// land on the Journal and Backtest pages with their grey columns computed, the
// same file again brings nothing new, and Ayarlar is taken only when asked.
import { crc32 } from "node:zlib";
import { open, tally, sleep } from "./lib.mjs";

/* ── a workbook, written by hand ─────────────────────────────────────── */

// zip stores the parts uncompressed: an xlsx reader has to take that too.
function zip(files) {
  const local = [], central = [];
  let offset = 0;
  for (const [name, text] of Object.entries(files)) {
    const data = Buffer.from(text, "utf8"), fname = Buffer.from(name, "utf8"), crc = crc32(data) >>> 0;
    const h = Buffer.alloc(30);
    h.writeUInt32LE(0x04034b50, 0); h.writeUInt16LE(20, 4); h.writeUInt16LE(0x0800, 6); h.writeUInt32LE(crc, 14);
    h.writeUInt32LE(data.length, 18); h.writeUInt32LE(data.length, 22); h.writeUInt16LE(fname.length, 26);
    const c = Buffer.alloc(46);
    c.writeUInt32LE(0x02014b50, 0); c.writeUInt16LE(20, 4); c.writeUInt16LE(20, 6); c.writeUInt16LE(0x0800, 8); c.writeUInt32LE(crc, 16);
    c.writeUInt32LE(data.length, 20); c.writeUInt32LE(data.length, 24); c.writeUInt16LE(fname.length, 28); c.writeUInt32LE(offset, 42);
    local.push(h, fname, data); central.push(c, fname);
    offset += h.length + fname.length + data.length;
  }
  const cd = Buffer.concat(central), end = Buffer.alloc(22);
  end.writeUInt32LE(0x06054b50, 0); end.writeUInt16LE(central.length / 2, 8); end.writeUInt16LE(central.length / 2, 10);
  end.writeUInt32LE(cd.length, 12); end.writeUInt32LE(offset, 16);
  return Buffer.concat([...local, cd, end]);
}

const esc = (s) => String(s).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
const colName = (i) => (i < 26 ? "" : String.fromCharCode(64 + Math.floor(i / 26))) + String.fromCharCode(65 + (i % 26));
// sheet takes rows as { rowNumber: { column: value } }.
function sheet(rows) {
  const out = Object.entries(rows).map(([r, cells]) => `<row r="${r}">` + Object.entries(cells).map(([c, v]) =>
    typeof v === "number" ? `<c r="${c}${r}"><v>${v}</v></c>` : `<c r="${c}${r}" t="inlineStr"><is><t>${esc(v)}</t></is></c>`).join("") + "</row>");
  return `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>${out.join("")}</sheetData></worksheet>`;
}
const heads = (names) => Object.fromEntries(names.map((h, i) => [colName(i), h]));

const J = heads(["No", "Tarih", "Gün", "Giriş saati (TR)", "Hesap", "Parite", "Seans / KZ", "Yön", "Setup", "HTF Bias", "Lot", "Risk ($)", "Giriş", "Stop", "TP", "Çıkış",
  "Gece taşındı?", "K/Z ($)", "Plan R:R", "Sonuç R", "Sonuç", "Risk %", "Bakiye", "Günlük K/Z", "Zirveden DD %", "Kurallara uydum?", "Duygu", "Hata / Ders", "Ekran görüntüsü (link)", "Not"]);
const BT = heads(["No", "Tarih", "Gün", "Saat (TR)", "Parite", "Seans / KZ", "Yön", "Setup", "HTF Bias", "Giriş TF", "Kural sürümü", "Örneklem", "Giriş", "Stop", "TP", "Çıkış",
  "Manuel R (fiyatsız)", "MFE (R)", "Plan R:R", "Brüt R", "Maliyet (R)", "Net R", "Sonuç"]);
const workbook = zip({
  "[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
  "xl/workbook.xml": `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets>` +
    `<sheet name="Journal" sheetId="1" r:id="rId1"/><sheet name="Backtest" sheetId="2" r:id="rId2"/><sheet name="Ayarlar" sheetId="3" r:id="rId3"/></sheets></workbook>`,
  "xl/_rels/workbook.xml.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
    [1, 2, 3].map((i) => `<Relationship Id="rId${i}" Target="worksheets/sheet${i}.xml"/>`).join("") + `</Relationships>`,
  "xl/worksheets/sheet1.xml": sheet({
    1: { A: "Trade Journal" }, 4: J,
    5: { B: 46308, F: "XAUUSD", H: "Short", M: 3718.5, N: 3723.5, AD: "ÖRNEK SATIR — silebilirsin" },
    // 2026-08-03 10:30, closed at the target: 2R.
    6: { B: 46237, D: 0.4375, E: "Funded", F: "XAGUSD", G: "London KZ", H: "Long", M: 30, N: 29.5, O: 31, P: 31, Z: "Evet", AD: "e2e içe aktarma" },
    // Still open, typed the Turkish way.
    7: { B: "04.08.2026", D: "11:00", E: "Funded", F: "XAGUSD", H: "Short", M: "31,2", N: 31.6, AD: "e2e içe aktarma" },
    // A stop on the wrong side.
    9: { B: 46239, F: "XAGUSD", H: "Long", M: 30, N: 31 },
  }),
  "xl/worksheets/sheet2.xml": sheet({
    4: BT,
    6: { B: 46237, E: "XAGUSD", G: "Short", K: "v1", L: "Kör test", Q: -1, R: 0.2 },
  }),
  "xl/worksheets/sheet3.xml": sheet({
    4: { A: "Başlangıç bakiyesi ($)", B: 12345 }, 9: { A: "Breakeven eşiği (R)", B: 0.1 },
  }),
}).toString("base64");

/* ── the suite ───────────────────────────────────────────────────────── */

const { check, print } = tally();
const b = await open({ width: 1600, height: 900 });
const { js, shot, issues } = b;
const api = (path, opts = {}) => js(`fetch(${JSON.stringify(path)}, ${JSON.stringify({ headers: { "Content-Type": "application/json" }, ...opts })}).then(async (r) => ({ status: r.status, body: await r.json().catch(() => null) }))`);
const page = async (p) => { await js(`document.querySelector('.bk-tab[data-page="${p}"]').click()`); await sleep(600); };
const choose = async () => {
  await js(`(() => {
    const bytes = Uint8Array.from(atob(${JSON.stringify(workbook)}), (c) => c.charCodeAt(0));
    const dt = new DataTransfer();
    dt.items.add(new File([bytes], "Trade_Journal_e2e.xlsx"));
    const input = document.getElementById("bk-import-file");
    input.files = dt.files;
    input.dispatchEvent(new Event("change"));
  })()`);
  await sleep(1200);
};
const summary = () => js(`(() => ({
  open: document.getElementById('bk-import-dialog').open,
  rows: [...document.querySelectorAll('#bk-import-summary tbody tr')].map((r) => [...r.cells].map((c) => c.textContent).join('|')),
  issues: [...document.querySelectorAll('#bk-import-summary li')].map((l) => l.textContent),
  note: document.querySelector('#bk-import-summary .bk-im-note')?.textContent || '',
  go: document.getElementById('bk-import-go').textContent,
  goOff: document.getElementById('bk-import-go').disabled,
  settings: !document.getElementById('bk-import-settings-row').hidden,
}))()`);
const ours = async () => ((await api("/api/journal")).body || []).filter((t) => t.symbol === "XAGUSD");

let before = null;
try {
  for (const t of await ours()) await api(`/api/journal/${t.id}`, { method: "DELETE" });
  before = (await api("/api/book/settings")).body;

  await js(`document.querySelector('.tab[data-view="book"]').click()`); await sleep(1500);
  await page("journal");
  const menu = await js(`(() => { document.getElementById('bk-excel').click(); const items = [...document.querySelectorAll('#bk-excel-menu button')].map((b) => b.firstChild.textContent); document.getElementById('bk-excel').click(); return items; })()`);
  check("E1 Journal'da Excel menüsü: al ve aktar", await js(`!document.getElementById('bk-excel').hidden`) && menu.join('|') === "Excel'den al…|Excel'e aktar", JSON.stringify(menu));

  await choose();
  let s = await summary();
  check("E2 önizleme: Journal 2 yeni / 1 okunamadı, Backtest 1 yeni, örnek atlandı",
    s.open && s.rows[0] === "Journal|2|0|1" && s.rows[1] === "Backtest|1|0|0" && /örnek satırı atlandı \(1\)/.test(s.note), JSON.stringify(s));
  check("E3 okunamayan satır sebebiyle, düğme 3 işlem, Ayarlar seçeneği",
    s.issues.some((x) => /Journal 9\. satır: long işlemde stop/.test(x)) && s.go === "3 işlemi aktar" && !s.goOff && s.settings, JSON.stringify(s.issues) + " " + s.go);
  check("E4 önizleme kaydetmedi", (await ours()).length === 0);
  await shot("excel_import_preview");

  await js(`document.getElementById('bk-import-go').click()`); await sleep(1500);
  const toast = await js(`document.getElementById('toast').textContent`);
  const saved = await ours();
  check("E5 kaydedildi: 3 işlem, pencere kapandı", saved.length === 3 && !(await js(`document.getElementById('bk-import-dialog').open`)) && /Journal'a 2, Backtest'e 1/.test(toast), `${saved.length} · ${toast}`);

  // The imported trade on the list, then its card.
  await js(`document.querySelector('#bk-mode [data-mode="list"]').click()`); await sleep(400);
  await js(`(() => { const f = document.getElementById('bk-filter'); f.value = ''; f.dispatchEvent(new Event('change')); })()`); await sleep(400);
  const row = await js(`(() => {
    const r = [...document.querySelectorAll('.bk-list tbody tr')].find((tr) => tr.textContent.includes('XAGUSD') && tr.textContent.includes('Long'));
    if (!r) return null;
    const cells = [...r.cells].map((c) => c.textContent);
    r.click();
    const v = (k) => document.querySelector('#bk-panel [data-k="' + k + '"] input, #bk-panel [data-k="' + k + '"] select')?.value;
    return { cells, date: v('date'), time: v('time'), account: v('account'), session: v('session'), top: document.querySelector('#bk-panel .dj-top')?.textContent };
  })()`);
  check("E6 Journal satırı: 03.08 10:30 TR, Funded, 2R Kazanç", row && row.date === "2026-08-03" && row.time === "10:30" && row.account === "Funded" && row.cells.includes("+2.00R") && /Kazanç/.test(row.top) && row.session === "London KZ", JSON.stringify(row));

  await page("backtest");
  const bt = await js(`(() => {
    const r = [...document.querySelectorAll('.bk-list tbody tr')].find((tr) => tr.textContent.includes('Kör test'));
    if (!r) return null;
    const cells = [...r.cells].map((c) => c.textContent);
    r.click();
    return { cells, sym: document.querySelector('#bk-panel [data-k="symbol"] input')?.value, top: document.querySelector('#bk-panel .dj-top')?.textContent };
  })()`);
  check("E7 Backtest: fiyatsız satır net −1.05R Zarar, Kör test", bt && bt.sym === "XAGUSD" && bt.cells.includes("−1.05R") && /Zarar/.test(bt.top), JSON.stringify(bt));

  // The same file again.
  await choose();
  s = await summary();
  check("E8 ikinci kez: yeni yok, hepsi zaten var, düğme kapalı", s.rows[0] === "Journal|0|2|1" && s.rows[1] === "Backtest|0|1|0" && s.goOff && s.go === "Aktarılacak yeni işlem yok", JSON.stringify(s));
  await js(`(() => { const c = document.getElementById('bk-import-settings'); c.checked = true; c.dispatchEvent(new Event('change')); })()`);
  s = await summary();
  check("E9 Ayarlar işaretlenince düğme açılıyor", !s.goOff && s.go === "Ayarları al", s.go);
  await js(`document.getElementById('bk-import-go').click()`); await sleep(1500);
  const after = (await api("/api/book/settings")).body;
  check("E10 ayarlar alındı, işlem eklenmedi", after.startBalance === 12345 && (await ours()).length === 3, `${after.startBalance}`);
  await page("stats");
  await js(`(() => { const f = document.getElementById('bk-filter'); f.value = 'Funded'; f.dispatchEvent(new Event('change')); })()`); await sleep(500);
  const bal = await js(`[...document.querySelectorAll('.bk-kv')].map((k) => k.textContent).find((t) => t.startsWith('Güncel bakiye'))`);
  check("E11 sayfa yeni bakiyeyle hesaplıyor", typeof bal === "string" && bal.startsWith("Güncel bakiye12,"), bal);
} catch (err) {
  check("betik", false, err.message);
} finally {
  for (const t of await ours().catch(() => [])) await api(`/api/journal/${t.id}`, { method: "DELETE" });
  if (before) await api("/api/book/settings", { method: "POST", body: JSON.stringify(before) });
}
print(issues);
b.close();
