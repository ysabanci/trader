// Drawing on the chart: a position put down with one press and sized by its lines,
// the way of arrows, the selected drawing's bar, and the chart as a picture.
import { writeFileSync } from "node:fs";
import { open, tally, sleep, OUT } from "./lib.mjs";

const b = await open({ port: 19306, width: 1440, height: 860, scale: 1 });
const { js, send, shot, MOD, issues } = b;
const { check, print } = tally();
const S = (body) => js(`${MOD("chart.js")}.then((m) => { const S = m.chartState(), L = S.layer; ${body} })`);
const tool = (key) => js(`${MOD("drawui.js")}.then((m) => m.setActiveTool(${JSON.stringify(key)}))`);
const mouse = (type, x, y, more = {}) => send("Input.dispatchMouseEvent", { type, x, y, button: "left", clickCount: 1, buttons: 0, ...more });
const press = async (x, y, clickCount = 1) => { await mouse("mouseMoved", x, y, { button: "none" }); await mouse("mousePressed", x, y, { buttons: 1, clickCount }); };
const drop = (x, y, clickCount = 1) => mouse("mouseReleased", x, y, { clickCount });
const click = async (x, y, n = 1) => { await press(x, y, n); await drop(x, y, n); await sleep(120); };
const drag = async (x0, y0, x1, y1) => {
  await press(x0, y0);
  for (let i = 1; i <= 8; i++) await mouse("mouseMoved", x0 + (x1 - x0) * i / 8, y0 + (y1 - y0) * i / 8, { buttons: 1 });
  await drop(x1, y1); await sleep(200);
};
const key = async (k, code, vk, modifiers = 0) => { for (const type of ["rawKeyDown", "keyUp"]) await send("Input.dispatchKeyEvent", { type, key: k, code, windowsVirtualKeyCode: vk, modifiers }); await sleep(200); };
// The newest object: its prices and where its points are on the page.
const last = () => S(`const i = L.items.at(-1); if (!i) return null; const r = document.getElementById('chart-stage').getBoundingClientRect();
  return { n: L.items.length, id: i.id, tool: i.tool, locked: i.locked, color: i.style.color, p: i.points.map((q) => q.price), t: i.points.map((q) => q.time), at: L.corners(i).map((q) => [q.x + r.left, q.y + r.top]), inHand: L.tool, selected: L.selected === i.id };`);
const bar = () => js(`(() => { const n = document.getElementById('draw-bar'); if (!n || n.hidden) return null; const r = n.getBoundingClientRect(); return { x: r.left, y: r.top, w: r.width, h: r.height, names: [...n.querySelectorAll('.db-btn')].map((x) => x.title) }; })()`);
const near = (a, c, by) => Math.abs(a - c) <= by;

try {
  await b.load("binance:BTCUSDT", "15m");
  // The axis is held still: a new high of the moving price would shift what has just
  // been drawn from under the pointer.
  await S(`L.items = []; L.undoStack = []; S.main.priceScale().applyOptions({ autoScale: false }); L.redraw();`);
  const area = await S(`const r = document.getElementById('chart-stage').getBoundingClientRect(), p = L.plot(); return { x: r.left, y: r.top, w: p.w, h: L.paneH || p.h, at: S.main.priceToCoordinate(S.candles.at(-1).close) + r.top };`);
  const X = Math.round(area.x + area.w * 0.45), Y = Math.round(area.y + area.h * 0.5);

  /* a position */
  await S(`L.magnet = true;`);
  await tool("shortPosition");
  const hint = await js(`document.getElementById('draw-hint').textContent`);
  await click(X, Y);
  let s = await last();
  check("D1 short tek tıkla geliyor: stop üstte, hedef altta, 2R; mıknatıs açıkken de",
    s && s.tool === "shortPosition" && s.p[1] > s.p[0] && s.p[2] < s.p[0] && near((s.p[0] - s.p[2]) / (s.p[1] - s.p[0]), 2, 0.001) && s.t[1] === s.t[2] && s.t[1] > s.t[0] && !s.inHand && /giriş fiyatına tıkla/.test(hint), JSON.stringify({ hint, ...s }));
  await shot("drawing_short");

  await S(`L.magnet = false;`);
  const mid = (s.at[0][0] + s.at[1][0]) / 2, was = s;
  await drag(mid + 20, s.at[1][1], mid + 20, s.at[1][1] - 40);
  s = await last();
  const want = await S(`return S.main.coordinateToPrice(${was.at[1][1] - 40 - area.y});`), px = Math.abs(await S(`return S.main.coordinateToPrice(100) - S.main.coordinateToPrice(101);`));
  check("D2 stop çizgisi ortasından tutulup taşınıyor, yalnız stop değişiyor", near(s.p[1], want, px * 1.5) && s.p[0] === was.p[0] && s.p[2] === was.p[2] && s.t.join() === was.t.join(), JSON.stringify({ was: was.p, now: s.p, want }));
  await drag(mid + 20, s.at[1][1], mid + 20, s.at[2][1] + 30);
  s = await last();
  check("D3 stop girişin öbür yanına geçmiyor", s.p[1] > s.p[0] && s.p[2] < s.p[0], JSON.stringify(s.p));
  // Where nothing lies over the edge: the drawing's small bar finds its own place.
  const [edge, y0, y1] = [s.at[2][0], s.at[0][1], s.at[2][1]];
  const free = await js(`(() => { const all = []; for (let k = 1; k < 12; k++) { const y = ${y0} + (${y1} - ${y0}) * k / 12, n = document.elementFromPoint(${edge}, y); all.push(n?.id || n?.className || n?.tagName); if (n?.tagName === 'CANVAS') return { y, all }; } return { y: (${y0} + ${y1}) / 2, all }; })()`);
  await drag(edge, free.y, edge + 60, free.y);
  const wide = await last();
  check("D3b sağ kenar kutuyu uzatıyor, fiyatlar yerinde", wide.t[1] > s.t[1] && wide.t[1] === wide.t[2] && wide.p.join() === s.p.join(), JSON.stringify({ was: s.t, now: wide.t, edge, y0, y1, free }));

  await tool("longPosition");
  await drag(X - 260, Y - 20, X - 260, Y + 40);
  s = await last();
  const stopAt = await S(`return S.main.coordinateToPrice(${Y + 40 - area.y});`);
  check("D4 long: basılı tutup çekince stop bırakılan yerde, hedef 2R'de", s.tool === "longPosition" && near(s.p[1], stopAt, px * 1.5) && near((s.p[2] - s.p[0]) / (s.p[0] - s.p[1]), 2, 0.001), JSON.stringify({ p: s.p, stopAt }));
  const before = s.n;
  await key("z", "KeyZ", 90, 4);
  check("D4b tek geri al çizimi bütünüyle kaldırıyor", (await S(`return L.items.length;`)) === before - 1, String(before));

  /* a way of arrows */
  await S(`L.items = []; L.redraw();`);
  await tool("route");
  const way = [[X - 200, Y], [X - 120, Y + 80], [X - 40, Y - 30], [X + 60, Y + 60]];
  for (const [x, y] of way.slice(0, 3)) await click(x, y);
  await click(...way[3]); await click(...way[3], 2); await sleep(300);
  s = await last();
  check("D5 yol: her tıklama bir ok, çift tık bitiriyor", s && s.tool === "route" && s.p.length === 4 && s.n === 1 && !s.inHand, JSON.stringify(s));
  await shot("drawing_path");
  await tool("route");
  await click(X + 120, Y - 60); await click(X + 180, Y - 20);
  await key("Enter", "Enter", 13);
  s = await last();
  check("D6 Enter da bitiriyor", s.n === 2 && s.tool === "route" && s.p.length === 2 && !s.inHand, JSON.stringify(s));

  /* the bar */
  await click(area.x + 40, area.y + area.h - 40);
  const none = await bar();
  await click((way[0][0] + way[1][0]) / 2, (way[0][1] + way[1][1]) / 2);
  const shown = await bar();
  check("D7 çizime tıklayınca küçük çubuk açılıyor, boşa tıklayınca gidiyor", none === null && shown && ["Renk", "Kalınlık", "Kilitle", "Ayarlar", "Sil", "Diğer"].every((n) => shown.names.includes(n)) && shown.names.some((n) => n.startsWith("Çizgi")), JSON.stringify({ none, shown, way: way[0], now: (await S(`return L.corners(L.items[0]).map((q) => [q.x, q.y]);`))[0], area, over: await js(`(() => { const n = document.elementFromPoint(${(way[0][0] + way[1][0]) / 2}, ${(way[0][1] + way[1][1]) / 2}); return n?.id || n?.className || n?.tagName; })()`) }));
  await shot("drawing_bar");
  const held = () => S(`const i = L.selectedItem(); return i && { color: i.style.color, width: i.style.width, locked: i.locked };`);
  const push = (name) => js(`[...document.querySelectorAll('.db-btn')].find((n) => n.title.startsWith(${JSON.stringify(name)})).click()`);
  await push("Renk"); await sleep(150);
  const colours = await js(`document.querySelectorAll('.db-colours button').length`);
  await js(`document.querySelectorAll('.db-colours button')[3].click()`); await sleep(200);
  await push("Kalınlık"); await sleep(150); await js(`document.querySelectorAll('.db-pop button')[3].click()`); await sleep(200);
  await push("Kilitle"); await sleep(250);
  const set = await held(), locked = await bar();
  check("D8 çubuktan renk, kalınlık ve kilit", colours === 9 && set.color === "#ef5350" && set.width === 4 && set.locked && locked?.names.includes("Kilidi aç"), JSON.stringify({ colours, set, locked: locked?.names }));
  await push("Kilidi aç"); await sleep(250);
  const g = await js(`(() => { const r = document.querySelector('.db-grip').getBoundingClientRect(); return [r.left + r.width / 2, r.top + r.height / 2]; })()`);
  await drag(g[0], g[1], g[0] - 220, g[1] + 120);
  const moved = await bar(), kept = await js(`localStorage.getItem('draw-bar')`);
  check("D8b çubuk tutamacından taşınıyor ve yeri hatırlanıyor", near(moved.x, shown.x - 220, 3) && near(moved.y, shown.y + 120, 3) && !!kept, JSON.stringify({ from: shown, to: moved, kept }));
  await push("Sil"); await sleep(300);
  check("D8c çubuktan silmek", (await S(`return L.items.length;`)) === 1 && (await bar()) === null);

  /* the picture */
  await js(`(() => { window.__got = []; const real = HTMLAnchorElement.prototype.click; HTMLAnchorElement.prototype.click = function () { if (this.download) __got.push(this.download); else real.call(this); };
    navigator.clipboard.write = async (items) => { __got.push(items[0].types.join()); }; })()`);
  await key("ß", "KeyS", 83, 1);
  let pic = null;
  for (let i = 0; i < 20 && !pic; i++) { await sleep(250); pic = await js(`(() => { const d = document.getElementById('save-dialog'), i = document.getElementById('save-preview'); return d.open && i.naturalWidth ? { w: i.naturalWidth, h: i.naturalHeight, head: Number(i.dataset.head), src: i.src, more: document.getElementById('save-more').open } : null; })()`); }
  if (pic) writeFileSync(`${OUT}/drawing_picture.png`, Buffer.from(pic.src.split(",")[1], "base64"));
  await shot("drawing_picture_dialog");
  await js(`document.getElementById('pic-download').click()`); await js(`document.getElementById('pic-copy').click()`); await sleep(300);
  const got = await js(`__got`);
  check("D9 ⌥S grafiğin resmini açıyor; başlığı var, iniyor ve kopyalanıyor", pic && pic.head >= 30 && pic.h > pic.head + 300 && !pic.more && /^BTCUSDT-15m-.+\.png$/.test(got[0]) && got[1] === "image/png", JSON.stringify({ ...pic, src: undefined, got }));
  await js(`document.getElementById('save-cancel').click()`);

  /* a slow line: what is drawn before the chart's own objects have come */
  const BTC = "binance:BTCUSDT", own = (await js(`fetch('/api/drawings?space=&symbol=${BTC}').then((r) => r.json())`)).map((r) => r.id);
  await js(`(() => { const real = window.fetch; window.__held = [];
    window.fetch = async (path, o) => { const r = await real(path, o); if (!o?.method && String(path).startsWith('/api/drawings?')) await new Promise((go) => __held.push({ path, go })); return r; }; })()`);
  for (const [n, symbol] of [[1, "binance:ETHUSDT"], [2, BTC]]) {
    js(`${MOD("chart.js")}.then((m) => { m.loadSymbol('${symbol}', '15m'); })`);
    for (let i = 0; i < 60 && await js(`__held.length`) < n; i++) await sleep(150);
  }
  const answer = async (symbol) => { await js(`__held.find((x) => x.path.includes(encodeURIComponent('${symbol}'))).go()`); await sleep(250); };
  await S(`S.main.priceScale().applyOptions({ autoScale: false });`);
  await tool("horizontal"); await click(X, Y);
  const line = await last();
  await press(X, Y);
  await mouse("mouseMoved", X, Y - 30, { buttons: 1 });
  await answer(BTC);
  await mouse("mouseMoved", X, Y - 60, { buttons: 1 }); await drop(X, Y - 60); await sleep(200);
  await answer("binance:ETHUSDT");
  const both = await S(`return { ids: L.items.map((i) => i.id), price: L.items.find((i) => i.id === '${line.id}')?.points[0].price, want: S.main.coordinateToPrice(${Y - 60 - area.y}), one: S.main.coordinateToPrice(0) - S.main.coordinateToPrice(1), symbol: L.symbol };`);
  await S(`return L.undo().then(() => L.undo());`);
  const undone = await S(`return L.items.map((i) => i.id);`);
  check("D9b çizimler gelirken çizilen ve taşınan kalıyor, kayıtlılar da yerinde; başka sembolün geç kalan cevabı karışmıyor", line.n === 1 && own.length > 0 && both.symbol === BTC && both.ids.length === own.length + 1 && own.every((id) => both.ids.includes(id)) && near(both.price, both.want, both.one * 1.5) && undone.length === own.length && !undone.includes(line.id), JSON.stringify({ own, line, both, undone }));

  /* a finger */
  await send("Emulation.setDeviceMetricsOverride", { width: 390, height: 844, deviceScaleFactor: 2, mobile: true });
  await send("Emulation.setTouchEmulationEnabled", { enabled: true, maxTouchPoints: 5 });
  await js(`localStorage.removeItem('draw-bar')`);
  await send("Page.navigate", { url: (await js(`location.origin`)) + "/grafik" }); await sleep(5000);
  const spot = await S(`L.items = [{ id: 'e2e', tool: 'route', z: 1, style: { color: '#4c8dff', width: 2 }, visible: null, hidden: false, locked: false, points: [[80, 300], [160, 380], [240, 330]].map(([x, y]) => L.toPoint(x, y)) }]; L.redraw();
    const r = document.getElementById('chart-stage').getBoundingClientRect(); return [r.left + 120, r.top + 344];`);
  const tap = async (x, y) => { await send("Input.dispatchTouchEvent", { type: "touchStart", touchPoints: [{ x, y }] }); await sleep(60); await send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] }); await sleep(400); };
  await tap(...spot);
  const finger = await bar();
  await shot("drawing_phone");
  await tap(spot[0] + 150, spot[1] - 150);
  const off = await bar();
  check("D10 telefonda çizime dokununca çubuk ekrana sığarak açılıyor, boşa dokununca gidiyor", finger && finger.x >= 0 && finger.x + finger.w <= 390 && off === null, JSON.stringify({ finger, off }));
} catch (err) {
  check("betik", false, err.message);
}
check("D11 konsol temiz", issues.length === 0, issues.join(" | ").slice(0, 400));
print(issues);
b.close();
