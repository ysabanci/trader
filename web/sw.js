// The service worker shows the notifications the server pushes to this
// browser (internal/server/push.go) — on a phone, with the app closed. It
// does nothing else: no caching, no fetch handler, so the panel loads
// exactly as it would without it.

self.addEventListener("install", () => self.skipWaiting());
self.addEventListener("activate", (ev) => ev.waitUntil(self.clients.claim()));

self.addEventListener("push", (ev) => {
  let m = {};
  try {
    m = ev.data ? ev.data.json() : {};
  } catch {
    m = { title: ev.data?.text() || "" };
  }
  // Every push shows something: Safari stops delivering to a site whose
  // pushes stay silent.
  const title = String(m.title || "").replace(/^🔔\s*/, "") || "trader";
  ev.waitUntil(self.registration.showNotification(title, {
    body: m.body || "",
    tag: m.tag || undefined,
    icon: "/icon-192.png",
    data: { url: "/grafik" }, // an alert is about the chart, not the home page
  }));
});

// A tap brings the panel forward, or opens it.
self.addEventListener("notificationclick", (ev) => {
  ev.notification.close();
  ev.waitUntil((async () => {
    const open = await self.clients.matchAll({ type: "window", includeUncontrolled: true });
    for (const c of open) {
      if ("focus" in c) return c.focus();
    }
    return self.clients.openWindow(ev.notification.data?.url || "/");
  })());
});

// The push service replaced this browser's address: tell the server the new
// one, with the session the browser still has, and drop the old.
self.addEventListener("pushsubscriptionchange", (ev) => {
  ev.waitUntil((async () => {
    const old = ev.oldSubscription;
    const key = old?.options?.applicationServerKey;
    const sub = ev.newSubscription
      || (key && await self.registration.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: key }));
    const send = (path, body) => fetch(path, {
      method: "POST", credentials: "same-origin",
      headers: { "Content-Type": "application/json" }, body: JSON.stringify(body),
    });
    if (sub) await send("/api/push/subscribe", sub.toJSON());
    if (old && old.endpoint !== sub?.endpoint) await send("/api/push/unsubscribe", { endpoint: old.endpoint });
  })().catch(() => { /* signed out: the page offers to turn them on again */ }));
});
