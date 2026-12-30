// replay: trading while the chart is played back — SAT and AL deal at the close
// of the bar under the cursor, a stop closes on a later bar, going back opens
// the trade again, the live demo knows nothing of it, and what was done goes to
// the replay book once it is asked about.
import { open, tally, sleep, closing, answer } from "./lib.mjs";

const { check, print } = tally();
const b = await open({ width: 1440, height: 900 });
const { js, send, shot, load, issues } = b;
const api = (path, opts = {}) => js(`fetch(${JSON.stringify(path)}, ${JSON.stringify({ headers: { "Content-Type": "application/json" }, ...opts })}).then(async (r) => ({ status: r.status, body: await r.json().catch(() => null) }))`);
const post = (path, body) => api(path, { method: "POST", body: JSON.stringify(body) });
const near = (x, y) => Math.abs(x - y) < 0.011;
const key = async (name, times = 1) => {
  await js(`document.activeElement?.blur?.()`);
  for (let i = 0; i < times; i++) {
    for (const type of ["keyDown", "keyUp"]) await send("Input.dispatchKeyEvent", { type, key: name, code: name });
    await sleep(60);
  }
  await sleep(300);
};
// What the panel, the buttons and the practice account say.
const says = () => js(`import('@/demo.js').then((d) => { const v = d.demoView(), num = (id) => parseFloat(document.getElementById(id).textContent.replace(/[^\\d.]/g, '')); return {
  title: document.getElementById('dd-practice').hidden ? 'demo' : document.getElementById('dd-practice').firstChild.textContent.trim(), past: !document.getElementById('dq-past').hidden,
  ask: num('dq-ask'), bid: num('dq-bid'), balance: v.account.balance, open: v.positions.map((p) => ({ side: p.side, entry: p.entry, stop: p.stop, practice: !!p.practice })),
  done: v.history.map((p) => ({ exit: p.exit, outcome: p.outcome, pnl: p.pnl })), end: document.getElementById('dd-reset').textContent }; })`);
const cursor = () => js(`import('@/chart.js').then((m) => { const S = m.chartState(); return S.replay === null ? null : { i: S.replay - 1, close: S.candles[S.replay - 1].close }; })`);
// inView says whether bar i is on the screen.
const inView = (i) => js(`import('@/chart.js').then((m) => { const r = m.chartState().chart.timeScale().getVisibleLogicalRange(); return ${i} >= r.from && ${i} <= r.to; })`);
const book = async () => (await api("/api/journal")).body.filter((t) => t.book === "backtest");
// begin plays the chart back from bar i.
const begin = async (i) => {
  await js(`import('@/chart.js').then((m) => { const S = m.chartState(); S.chart.timeScale().setVisibleLogicalRange({ from: ${i} - 90, to: ${i + 1} }); })`); await sleep(300);
  await js(`document.getElementById('btn-replay').click()`); await sleep(500);
};
const buy = async (stop = 0) => {
  await js(`document.getElementById('dq-buy').click()`); await sleep(300);
  await js(`(() => { const set = (id, v) => { const n = document.querySelector('#demo-ticket ' + id); n.value = v; n.dispatchEvent(new Event('input', { bubbles: true })); }; set('#dt-lots', '0.1'); set('#dt-stop', '${stop || ""}'); })()`);
  const head = await js(`document.querySelector('#demo-ticket .pop-head span').textContent`);
  await js(`document.getElementById('dt-go').click()`); await sleep(500);
  return head;
};

try {
  for (const t of await book()) await api(`/api/journal/${t.id}`, { method: "DELETE" });
  await load("binance:BTCUSDT", "15m", 6000);
  for (const p of (await api("/api/demo")).body?.positions || []) await post(`/api/demo/positions/${p.id}/close`, {});
  await post("/api/demo/reset", { balance: 100000 });
  await js(`localStorage.setItem('demo.on', '0')`);
  await js(`document.getElementById('btn-demo').click()`); await sleep(1200);

  // A bar some way back whose close is given up within the thirty that follow:
  // a stop just above the lowest of them is met on the way, and not at once.
  const plan = await js(`import('@/chart.js').then((m) => { const c = m.chartState().candles;
    for (let i = c.length - 60; i > 120; i--) {
      const next = c.slice(i + 1, i + 31), low = Math.min(...next.map((b) => b.low)), stop = Math.round((low + (c[i].close - low) * 0.1) * 100) / 100, hit = next.findIndex((b) => b.low <= stop);
      if (c[i].close - low > c[i].close * 0.002 && hit > 1 && Math.abs(c[i].close - c.at(-1).close) > 50) return { i, close: c[i].close, stop, steps: hit + 1, last: c.at(-1).close };
    }
    return null; })`);
  await begin(plan.i);
  const at = await cursor(), ready = await says(), seen = await inView(plan.i);
  check("GO1 geri oynatmada panel ve düğmeler bunu söylüyor, fiyat ekrandaki son barın kapanışı; o bar ekranda", seen && at?.i === plan.i && ready.title === "Geri oynatma" && ready.past && ready.end === "Bitir"
    && near(ready.ask, plan.close) && near(ready.bid, plan.close) && ready.balance === 100000, JSON.stringify({ plan, at, seen, ready }));

  const head = await buy(plan.stop), taken = await says();
  const live = (await api("/api/demo")).body;
  check("GO2 AL barın kapanışından açıyor, canlı fiyattan değil; canlı demoda pozisyon yok", taken.open.length === 1 && near(taken.open[0].entry, plan.close) && taken.open[0].practice && !near(plan.close, plan.last)
    && near(taken.open[0].stop, plan.stop) && head.startsWith("Geri oynatma") && live.positions.length === 0 && live.account.balance === 100000, JSON.stringify({ taken, head, live: live.positions.length }));
  await shot("replay_open");

  await key("ArrowRight", plan.steps - 1);
  const before = await says();
  await key("ArrowRight");
  const stopped = await says(), toast = await js(`document.getElementById('toast').textContent`);
  check("GO3 SL sonraki bir barda kapatıyor", before.open.length === 1 && !stopped.open.length && stopped.done[0]?.outcome === "stop" && near(stopped.done[0].exit, plan.stop)
    && near(stopped.balance, 100000 + stopped.done[0].pnl) && /^SL: /.test(toast), JSON.stringify({ before, stopped, toast }));
  await key("ArrowLeft");
  const back = await says();
  check("GO4 geri gidince işlem yeniden açık, ileri gidince yine kapanıyor", back.open.length === 1 && !back.done.length && back.balance === 100000, JSON.stringify(back));
  await key("ArrowRight");
  await js(`document.querySelector('.dd-tab[data-tab="history"]').click()`); await sleep(300);
  await shot("replay_stopped");
  await js(`document.querySelector('.dd-tab[data-tab="positions"]').click()`);

  // Leaving asks, and writes to the replay book what İşlem kaydet would.
  await key("Escape");
  const asked = await closing(js);
  await shot("replay_ask");
  await answer(js); await sleep(1500);
  const kept = await book(), after = await says(), held = await inView(plan.i);
  check("GO5 çıkınca soruyor; onaylanınca işlem geri oynatma defterinde, panel yine canlı demo, görünüm yerinde", asked?.title === "1 işlem geri oynatma defterine yazılsın mı?" && kept.length === 1 && near(kept[0].entryPrice, plan.close)
    && near(kept[0].stopPrice, plan.stop) && kept[0].outcome === "stop" && kept[0].interval === "15m" && kept[0].lots === 0.1 && after.title === "demo" && !after.past && after.balance === 100000 && !after.done.some((x) => near(x.exit, plan.stop)) && held,
    JSON.stringify({ asked, kept, after, held }));

  // A bar gone back over takes with it what was done on it.
  await begin(plan.i);
  await key("ArrowRight");
  await buy();
  const one = await says();
  await key("ArrowLeft");
  const none = await says(), undone = await js(`document.getElementById('toast').textContent`);
  check("GO6 açıldığı bardan geri gidince emir de geri alınıyor", one.open.length === 1 && !none.open.length && !none.done.length && /geri alındı/.test(undone), JSON.stringify({ one, none, undone }));

  // Done from the panel, and not written.
  await buy();
  await js(`document.getElementById('dd-reset').click()`); await sleep(500);
  const drop = await closing(js);
  await answer(js, false); await sleep(800);
  check("GO7 Bitir açık işlemi kapatıp soruyor; Yazma deyince defter aynı", drop?.title === "1 işlem geri oynatma defterine yazılsın mı?" && (await book()).length === 1 && (await says()).title === "demo" && (await cursor()) === null, JSON.stringify(drop));

  // Another timeframe ends it too.
  await begin(plan.i);
  await buy();
  await load("binance:BTCUSDT", "1h", 3000);
  const moved = await closing(js);
  await answer(js, false); await sleep(600);
  check("GO8 periyot değişince deneme bitiyor ve soruyor", !!moved && (await says()).title === "demo" && (await js(`document.getElementById('draw-hint').hidden`)), JSON.stringify(moved));
  check("GO9 canlı demo hiç değişmedi", await (async () => { const v = (await api("/api/demo")).body; return v.positions.length === 0 && v.account.balance === 100000 && !v.history.length; })());
  check("GO10 konsol temiz", issues.length === 0, issues.join(" | "));
} catch (err) {
  check("betik", false, err.message);
}
print(issues);
b.close();
