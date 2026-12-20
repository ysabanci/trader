// Profile page: username and name, password, sessions on other devices, and
// deleting the account.

import { $, el, api, post, guard, toast, ask } from "./core.js";

const dateFmt = new Intl.DateTimeFormat("tr-TR", { dateStyle: "medium", timeStyle: "short" });

// fieldPost sends a form and reports a field-level error the server names.
// api() throws on any failure with only the message; these forms need the
// field too, so they use fetch directly.
async function fieldPost(path, body) {
  const res = await fetch(path, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (res.status === 401) { location.replace("/login"); throw new Error("oturum sona erdi"); }
  const data = await res.json().catch(() => ({}));
  return { ok: res.ok, status: res.status, data };
}

function showError(box, form, text, field) {
  box.textContent = text || "";
  box.hidden = !text;
  form.querySelectorAll("[aria-invalid]").forEach((i) => i.removeAttribute("aria-invalid"));
  const input = field && form.elements[field];
  if (input) { input.setAttribute("aria-invalid", "true"); input.focus(); }
}

let wired = false;

export async function loadProfile() {
  if (!wired) { wire(); wired = true; }
  const me = await api("/api/auth/me");
  if (me.guest) { location.replace("/register"); return; } // the sample account has none
  $("#pf-email").value = me.email;
  $("#pf-role").textContent = me.role === "admin" ? "yönetici" : "";
  // The version in the About panel; the panel stands without it.
  fetch("/api/health").then((r) => r.json()).then((h) => { $("#pf-version").textContent = h.version ? `v${h.version}` : ""; }).catch(() => {});
  const f = $("#pf-form");
  f.elements.username.value = me.username || "";
  f.elements.firstName.value = me.firstName || "";
  f.elements.lastName.value = me.lastName || "";
  $("#pw-form").elements.username.value = me.email; // lets a password manager pair the new password with the account
  $("#del-form").elements.username.value = me.email;
  await loadSessions();
}

// forgetDevice leaves nothing of a deleted account in this browser: the
// settings and figures the pages keep here, and its notifications. The mark
// has the sign-in page say so, and clear once more what this page wrote on
// its way out (login.js).
async function forgetDevice() {
  try {
    localStorage.clear();
    sessionStorage.clear();
    sessionStorage.setItem("account-deleted", "1");
  } catch { /* storage off: nothing was kept */ }
  const unsubscribe = async () => {
    const reg = await navigator.serviceWorker?.getRegistration("/");
    await (await reg?.pushManager?.getSubscription())?.unsubscribe();
  };
  // The push service may be slow to answer, and the server has already
  // forgotten the subscription: two seconds, then on.
  await Promise.race([unsubscribe().catch(() => {}), new Promise((r) => setTimeout(r, 2000))]);
}

async function loadSessions() {
  const list = await api("/api/auth/sessions");
  const others = list.filter((s) => !s.current).length;
  $("#ss-others").disabled = others === 0;
  $("#ss-list").replaceChildren(...list.map((s) => el("div", { class: "ss-row" }, [
    el("div", {}, [
      el("div", { class: "dev", text: s.device }),
      el("div", { class: "when", text: `Son etkinlik ${dateFmt.format(new Date(s.lastSeen))} · IP ${s.ip || "?"}` }),
    ]),
    s.current ? el("span", { class: "here", text: "bu cihaz" }) : null,
  ])));
}

function wire() {
  const pf = $("#pf-form");
  const pfErr = $("#pf-error");
  pf.addEventListener("submit", guard(async (ev) => {
    ev.preventDefault();
    showError(pfErr, pf, "");
    const body = {
      username: pf.elements.username.value.trim(),
      firstName: pf.elements.firstName.value,
      lastName: pf.elements.lastName.value,
    };
    const btn = $("#pf-save");
    btn.disabled = true;
    try {
      const r = await fieldPost("/api/auth/profile", body);
      if (!r.ok) { showError(pfErr, pf, r.data.error || "Kaydedilemedi", r.data.field); return; }
      pf.elements.username.value = r.data.username;
      pf.elements.firstName.value = r.data.firstName;
      pf.elements.lastName.value = r.data.lastName;
      document.dispatchEvent(new CustomEvent("profile-changed", {
        detail: { ...r.data, email: $("#pf-email").value },
      }));
      toast("Profil kaydedildi");
    } finally {
      btn.disabled = false;
    }
  }));

  const pw = $("#pw-form");
  const pwErr = $("#pw-error");
  pw.addEventListener("submit", guard(async (ev) => {
    ev.preventDefault();
    showError(pwErr, pw, "");
    const cur = pw.elements.current.value;
    const next = pw.elements.password.value;
    if (!cur) return showError(pwErr, pw, "Mevcut şifre gerekli", "current");
    if (next.length < 12) return showError(pwErr, pw, "Yeni şifre en az 12 karakter olmalı", "password");
    if (next !== pw.elements.password2.value) return showError(pwErr, pw, "Şifreler eşleşmiyor", "password2");
    const btn = $("#pw-save");
    btn.disabled = true;
    try {
      const r = await fieldPost("/api/auth/password", { current: cur, password: next });
      if (!r.ok) { showError(pwErr, pw, r.data.error || "Şifre değiştirilemedi", r.data.field); return; }
      pw.reset();
      toast(r.data.ended ? `Şifre değişti, ${r.data.ended} cihazdaki oturum kapatıldı` : "Şifre değişti");
      await loadSessions();
    } finally {
      btn.disabled = false;
    }
  }));

  const del = $("#del-form");
  const delErr = $("#del-error");
  del.addEventListener("submit", guard(async (ev) => {
    ev.preventDefault();
    showError(delErr, del, "");
    const current = del.elements.current.value;
    if (!current) return showError(delErr, del, "Şifre gerekli", "current");
    if (!(await ask({ title: "Hesabın silinsin mi?", text: "Hesabın ve bütün verilerin şimdi silinir. Geri alınamaz.", ok: "Kalıcı olarak sil", danger: true }))) return;
    const btn = $("#del-go");
    btn.disabled = true;
    try {
      const r = await fieldPost("/api/auth/delete-account", { current });
      if (!r.ok) { showError(delErr, del, r.data.error || "Hesap silinemedi", r.data.field); return; }
      await forgetDevice();
      location.replace("/login");
    } finally {
      btn.disabled = false;
    }
  }));

  $("#ss-others").addEventListener("click", guard(async () => {
    if (!(await ask({ title: "Öteki oturumlar kapatılsın mı?", text: "Bu cihaz dışındaki her yerden çıkış yapılır.", ok: "Kapat", danger: true }))) return;
    const r = await post("/api/auth/logout-others", {});
    toast(`${r.ended} oturum kapatıldı`);
    await loadSessions();
  }));
}
