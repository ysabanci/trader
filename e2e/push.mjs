// End-to-end check of notifications on a device (Web Push) in a real Chrome:
// sw.js is served to anyone, the alerts pane turns notifications on, the
// server records the browser and its test message comes back through
// Google's push service (FCM) — our encryption and signature against the real
// thing — a pushed message shows through sw.js, and turning notifications off
// undoes all of it.
import { open, tally, sleep, BASE } from "./lib.mjs";

const { check, print } = tally();

// Without a session: the browser checks sw.js for updates on its own.
const sw = await fetch(BASE + "/sw.js");
check("sw.js oturumsuz sunuluyor", sw.status === 200 && /javascript/.test(sw.headers.get("content-type") || ""),
  `${sw.status} ${sw.headers.get("content-type")}`);
check("sw.js önbellekte bayatlamıyor", /no-cache/.test(sw.headers.get("cache-control") || ""), sw.headers.get("cache-control") || "");

const b = await open({ online: true, port: 19297 });
const { send, js, on, issues } = b;
const regs = new Map();
on((m) => {
  if (m.method === "ServiceWorker.workerRegistrationUpdated") {
    for (const r of m.params.registrations) if (!r.isDeleted) regs.set(r.scopeURL, r.registrationId);
  }
});
await send("ServiceWorker.enable");
const granted = await send("Browser.grantPermissions", { origin: BASE, permissions: ["notifications"] });
check("bildirim izni verildi (CDP)", !granted.error, JSON.stringify(granted.error || ""));

const status = () => js(`(async () => ({
  row: document.querySelector('.alert-device')?.textContent || '',
  toast: document.getElementById('toast')?.textContent || '',
  endpoint: await navigator.serviceWorker.getRegistration('/').then((r) => r && r.pushManager.getSubscription()).then((s) => s ? s.endpoint : ''),
  devices: (await fetch('/api/alerts').then((r) => r.json())).push?.devices,
}))()`);
const tap = async (selector) => {
  const at = await js(`(() => { const r = document.querySelector(${JSON.stringify(selector)}).getBoundingClientRect(); return [r.x + r.width / 2, r.y + r.height / 2]; })()`);
  for (const type of ["mouseMoved", "mousePressed", "mouseReleased"]) {
    await send("Input.dispatchMouseEvent", { type, x: at[0], y: at[1], button: type === "mouseMoved" ? "none" : "left",
      buttons: type === "mousePressed" ? 1 : 0, clickCount: 1 });
  }
};

await js(`document.getElementById('btn-alerts').click()`); await sleep(1200);
// With no Telegram and no device yet, the strip on top says an alert would
// reach only this page, and offers to turn notifications on.
const warn = await js(`document.querySelector('#sp-alerts .alert-warn')?.textContent || ''`);
check("izin şeridi en üstte: yalnız bu sayfa, İzin ver", /yalnız bu sayfa açıkken/.test(warn) && /İzin ver/.test(warn), warn);
await js(`document.querySelector('#sp-alerts [data-alert-tab="notify"]').click()`); await sleep(400);
let s = await status();
check("Alarmlar'da 'Bu cihaza bildirim aç'", s.row === "Bu cihaza bildirim aç" && s.devices === 0, JSON.stringify(s));

// A real tap: the permission prompt wants a gesture. Headless Chrome takes
// about half a minute to register with FCM the first time.
const turnOn = async () => {
  await tap(".alert-device button");
  for (let i = 0; i < 120; i++) {
    await sleep(500);
    s = await status();
    if (s.row.startsWith("Bu cihaza bildirim açık") || /hata|verilmedi|geçersiz|Registration|push service/i.test(s.toast)) break;
  }
};
await turnOn();
// Now and then FCM answers the first message to a subscription Chrome has
// just made with "gone" (410). The page then drops it, so that turning on
// again makes a new one — the same one would be refused again.
let gone = null;
if (/geçersiz/.test(s.toast)) {
  gone = { dropped: s.endpoint === "" && s.devices === 0 };
  await js(`document.getElementById('toast').textContent = ''`);
  await turnOn();
}
const turnedOn = s.row.startsWith("Bu cihaza bildirim açık") && s.endpoint.startsWith("https://") && s.devices === 1 && (!gone || gone.dropped);
check("açınca tarayıcı abone oldu ve sunucu kaydetti", turnedOn,
  JSON.stringify(s) + (gone ? ` · ilk abonelik FCM'de geçersizdi, ${gone.dropped ? "bırakıldı, yenisi alındı" : "tarayıcıda KALDI"}` : ""));
await b.shot("push-on");
if (turnedOn) check("bildirim açılınca izin şeridi kalkıyor", await js(`(() => { const p = document.querySelector('#sp-alerts .pop-head'), n = p?.nextSibling; return !document.querySelector('#sp-alerts .alert-warn') && n?.className === 'alert-tabs'; })()`));

const notes = () => js(`navigator.serviceWorker.getRegistration('/').then((r) => r ? r.getNotifications() : []).then((l) => l.map((n) => ({ title: n.title, body: n.body, tag: n.tag })))`);
if (turnedOn) {
  // The server's test message, sent to FCM and back to this browser.
  let shown = [];
  for (let i = 0; i < 60 && !shown.some((n) => n.tag === "test"); i++) {
    await sleep(500);
    shown = await notes();
  }
  const t = shown.find((n) => n.tag === "test");
  check("deneme bildirimi FCM üzerinden geldi", t?.title === "Bildirimler açık" && t?.body === "Alarmların bu cihaza da gelecek.",
    JSON.stringify({ shown, toast: (await status()).toast }));
}

// A message as the push service would deliver it, shown by sw.js.
const id = regs.get(BASE + "/");
check("service worker kayıtlı", !!id, JSON.stringify([...regs]));
if (id) {
  const r = await send("ServiceWorker.deliverPushMessage", { origin: BASE, registrationId: id,
    data: JSON.stringify({ title: "🔔 BTCUSDT 43.500 üstüne çıktı", body: "Fiyat: 43.512", kind: "alert" }) });
  check("push teslim edildi (CDP)", !r.error, JSON.stringify(r.error || ""));
  let shown = [];
  for (let i = 0; i < 20 && !shown.some((n) => n.title.includes("BTCUSDT")); i++) {
    await sleep(300);
    shown = await notes();
  }
  const n = shown.find((x) => x.title.includes("BTCUSDT"));
  check("bildirim gösterildi: başlık ve metin", n?.title === "BTCUSDT 43.500 üstüne çıktı" && n?.body === "Fiyat: 43.512", JSON.stringify(shown));
}

// Off again: the server forgets the browser and the browser its subscription.
if (turnedOn) {
  await tap(".alert-device button");
  for (let i = 0; i < 20; i++) {
    await sleep(300);
    s = await status();
    if (s.row === "Bu cihaza bildirim aç") break;
  }
  check("kapatınca sunucu ve tarayıcı unuttu", s.row === "Bu cihaza bildirim aç" && s.endpoint === "" && s.devices === 0, JSON.stringify(s));
}

b.close();
print(issues);
