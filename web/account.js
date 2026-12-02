// Account menu in the top bar: who is signed in, sign out, sign out
// everywhere — and, for an admin, the sign-up requests waiting for review.

import { $, el, api, post, guard, toast, ask } from "./core.js";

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

  const showWho = (me) => {
    const name = [me.firstName, me.lastName].filter(Boolean).join(" ");
    $("#account-email").textContent = name ? `${name} · ${me.username ? "@" + me.username : me.email}` : me.email;
    btn.title = `Hesap: ${me.email}`;
  };
  api("/api/auth/me").then((me) => {
    showWho(me);
    if (me.role === "admin") initRegistrations(me.pendingRegistrations || 0, close);
  }).catch(() => { /* api() already sends a missing session to /login */ });
  // The profile page saves a new name; the menu shows it without a reload.
  document.addEventListener("profile-changed", (ev) => showWho(ev.detail));

  $("#profile-btn").addEventListener("click", () => {
    close();
    document.querySelector('.tab[data-view="profile"]')?.click();
  });

  $("#logout-btn").addEventListener("click", guard(async () => {
    await post("/api/auth/logout", {});
    location.replace("/login");
  }));

  $("#logout-all-btn").addEventListener("click", guard(async () => {
    if (!(await ask({ title: "Bütün oturumlar kapatılsın mı?", text: "Bu cihaz dahil her yerden çıkış yapılır; yeniden giriş gerekir.", ok: "Hepsini kapat", danger: true }))) return;
    const res = await post("/api/auth/logout-all", {});
    toast(`${res.ended} oturum kapatıldı`);
    location.replace("/login");
  }));
}

/* ── admin: sign-up requests ────────────────────────────────────────── */

function initRegistrations(pending, closeMenu) {
  const item = $("#registrations-btn");
  const dlg = $("#reg-dialog");
  item.hidden = false;
  setCount(pending);

  item.addEventListener("click", guard(async () => {
    closeMenu();
    await render();
    dlg.showModal();
  }));
  $("#reg-close").addEventListener("click", () => dlg.close());
}

function setCount(n) {
  const badge = $("#registrations-count");
  badge.textContent = String(n);
  badge.hidden = n === 0;
  const btn = $("#account-btn");
  btn.querySelector(".dot-badge")?.remove();
  if (n > 0) btn.append(el("span", { class: "dot-badge", title: `${n} kayıt isteği bekliyor` }));
}

const dateFmt = new Intl.DateTimeFormat("tr-TR", { dateStyle: "short", timeStyle: "short" });

// render lists the requests. Everything shown was typed by the applicant, so
// it goes in as text only — never as markup.
async function render() {
  const list = await api("/api/admin/registrations");
  setCount(list.length);
  $("#reg-summary").textContent = list.length ? `${list.length} bekleyen` : "";
  const host = $("#reg-list");
  if (!list.length) {
    host.replaceChildren(el("p", { class: "muted", text: "Bekleyen kayıt isteği yok." }));
    return;
  }
  host.replaceChildren(...list.map((r) => el("div", { class: "reg-row" }, [
    el("div", {}, [
      el("div", { class: "who", text: `${r.firstName} ${r.lastName}` }),
      el("div", { class: "meta", text: `@${r.username} · ${r.email}` }),
      el("div", { class: "meta", text: `${dateFmt.format(new Date(r.created))} · IP ${r.ip || "?"}` }),
      r.sameEmail > 0
        ? el("div", { class: "warn", text: `⚠ Bu adresle ${r.sameEmail} başvuru daha var — biri adres sahibi olmayabilir.` })
        : null,
    ]),
    el("div", { class: "acts" }, [
      el("button", {
        type: "button", class: "primary small", text: "Onayla",
        onclick: guard(async (ev) => {
          ev.target.disabled = true;
          await post(`/api/admin/registrations/${r.id}/approve`, {});
          toast(`Onaylandı — ${r.email} adresine etkinleştirme bağlantısı gönderildi`);
          await render();
        }),
      }),
      el("button", {
        type: "button", class: "ghost small", text: "Reddet",
        onclick: guard(async (ev) => {
          if (!(await ask({ title: "Başvuru reddedilsin mi?", text: `${r.firstName} ${r.lastName} (@${r.username}). Kişiye e-posta gitmez.`, ok: "Reddet", danger: true }))) return;
          ev.target.disabled = true;
          await post(`/api/admin/registrations/${r.id}/reject`, {});
          toast("Başvuru reddedildi");
          await render();
        }),
      }),
    ]),
  ])));
}
