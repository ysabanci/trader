// Account menu in the top bar: who is signed in, sign out, sign out everywhere.

import { $, api, post, guard, toast } from "./core.js";

export function initAccount() {
  const btn = $("#account-btn");
  const menu = $("#account-menu");
  if (!btn || !menu) return;

  const close = () => { menu.hidden = true; btn.setAttribute("aria-expanded", "false"); };
  btn.addEventListener("click", (ev) => {
    ev.stopPropagation();
    menu.hidden = !menu.hidden;
    btn.setAttribute("aria-expanded", String(!menu.hidden));
  });
  document.addEventListener("click", (ev) => { if (!menu.contains(ev.target)) close(); });
  document.addEventListener("keydown", (ev) => { if (ev.key === "Escape") close(); });

  api("/api/auth/me").then((me) => {
    $("#account-email").textContent = me.email;
    btn.title = `Hesap: ${me.email}`;
  }).catch(() => { /* api() already sends a missing session to /login */ });

  $("#logout-btn").addEventListener("click", guard(async () => {
    await post("/api/auth/logout", {});
    location.replace("/login");
  }));

  $("#logout-all-btn").addEventListener("click", guard(async () => {
    if (!confirm("Bu cihaz dahil bütün cihazlardaki oturumlar kapatılsın mı?")) return;
    const res = await post("/api/auth/logout-all", {});
    toast(`${res.ended} oturum kapatıldı`);
    location.replace("/login");
  }));
}
