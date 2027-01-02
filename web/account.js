// Account menu in the top bar: who is signed in, sign out, sign out
// everywhere — and, for an admin, the sign-up requests waiting for review
// and the Sistem page: how each part of the service last fared.

import { $, el, api, post, guard, toast, ask, whoAmI, setGuest, pageLang, setLang, LANGS, facts, refill } from "./core.js";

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
  whoAmI().then((me) => {
    if (me.guest) {
      setGuest(me);
      const name = me.sample ? "Örnek hesap" : "Deneme hesabı";
      $("#account-email").textContent = me.sample ? `${name} · değişiklikler kaydedilmez` : `${name} · ${new Date(me.sessionExpires).toLocaleString("tr-TR", { weekday: "long", hour: "2-digit", minute: "2-digit" })} silinir`;
      const pill = $(".guest-pill");
      pill.firstChild.data = `${name} `;
      pill.title = me.sample ? "Örnek verili, salt okunur bir hesaptasın; hiçbir şey kaydedilmez"
        : "Geçici ve sana özel bir hesaptasın. Bir gün sonra, ya da üç saat açmazsan silinir; kalıcı olması için kayıt ol";
      btn.title = name;
      $("#logout-btn").textContent = me.sample ? "Örnek hesaptan çık" : "Çık ve denemeyi sil";
      return;
    }
    showWho(me);
    if (me.role === "admin") {
      initRegistrations(me.pendingRegistrations || 0, close);
      initReturns(close);
      initFirms(close);
      initSystem(close);
    }
  }).catch(() => { /* api() already sends a missing session to /login */ });
  // The profile page saves a new name; the menu shows it without a reload.
  document.addEventListener("profile-changed", (ev) => showWho(ev.detail));

  $("#profile-btn").addEventListener("click", () => {
    close();
    document.querySelector('.tab[data-view="profile"]')?.click();
  });

  // The other language, by its own name.
  const [code, name] = LANGS.find(([c]) => c !== pageLang);
  $("#lang-btn").textContent = name;
  $("#lang-btn").addEventListener("click", () => setLang(code));

  $("#logout-btn").addEventListener("click", guard(async () => {
    await post("/api/auth/logout", {});
    forgetPages();
    location.replace("/login");
  }));

  $("#logout-all-btn").addEventListener("click", guard(async () => {
    if (!(await ask({ title: "Bütün oturumlar kapatılsın mı?", text: "Bu cihaz dahil her yerden çıkış yapılır; yeniden giriş gerekir.", ok: "Hepsini kapat", danger: true }))) return;
    const res = await post("/api/auth/logout-all", {});
    toast(`${res.ended} oturum kapatıldı`);
    forgetPages();
    location.replace("/login");
  }));
}

// forgetPages drops the figures Pano keeps on this device to open on
// (home.js, "home.cache:" and the account): signed out, they are no one's
// to see.
function forgetPages() {
  try {
    for (const k of Object.keys(localStorage)) if (k.startsWith("home.cache:")) localStorage.removeItem(k);
  } catch { /* storage off: nothing was kept */ }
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

const dateFmt = new Intl.DateTimeFormat("tr-TR", { dateStyle: "medium", timeStyle: "short" });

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

/* ── admin: Kullanıcılar ────────────────────────────────────────────── */

function initReturns(closeMenu) {
  const item = $("#returns-btn");
  const dlg = $("#ret-dialog");
  item.hidden = false;
  item.addEventListener("click", guard(async () => {
    closeMenu();
    await renderReturns();
    dlg.showModal();
  }));
  $("#ret-close").addEventListener("click", () => dlg.close());
}

const WEEK2 = { yes: "döndü", no: "dönmedi", wait: "sürüyor" };
const dayFmt = new Intl.DateTimeFormat("tr-TR", { day: "numeric", month: "short", timeZone: "UTC" });
const dayText = (iso) => dayFmt.format(new Date(`${iso}T00:00:00Z`));

// renderReturns lists the accounts: when each was last here, whether it came
// back in its second week, and what it has set up. The administrator's own
// account is in the list but not in the count: they are here to run the place.
async function renderReturns() {
  const res = await api("/api/admin/returns");
  const others = res.accounts.filter((a) => !a.admin);
  const past = others.filter((a) => a.week2 !== "wait");
  const back = others.filter((a) => a.week2 === "yes").length;
  $("#ret-summary").textContent = [
    `${others.length} hesap (yönetici hariç)`,
    past.length ? `ikinci haftasına gelen ${past.length} hesaptan ${back} tanesi döndü` : "ikinci haftasını gören hesap henüz yok",
    `örnek hesap son 7 günde ${res.guests.week}, son 28 günde ${res.guests.month} kez açıldı`,
  ].join(" · ");
  const head = ["Hesap", "Kayıt", "Son geliş", "2. hafta", "Son 28 gün", "Alarm", "İşlem", "Telegram"];
  const rows = res.accounts.map((a) => el("tr", { "data-week2": a.week2 }, [
    el("td", { class: "name", title: a.email, text: a.name || a.email }),
    el("td", { text: dayFmt.format(new Date(a.created)) }),
    el("td", { text: !a.last ? "hiç" : a.last === res.today ? "bugün" : dayText(a.last) }),
    el("td", { class: `week2 ${a.week2}`, text: a.admin ? "yönetici" : WEEK2[a.week2] }),
    el("td", {}, [el("span", { class: "ret-days", role: "img", "aria-label": `son 28 günün ${a.days.filter(Boolean).length} gününde geldi` },
      a.days.map((on, i) => el("i", { class: on ? "on" : "", title: dayText(new Date(Date.parse(res.today) - (a.days.length - 1 - i) * 86400e3).toISOString().slice(0, 10)) })))]),
    el("td", { class: "num", text: String(a.alerts) }),
    el("td", { class: "num", text: String(a.trades) }),
    el("td", { text: a.telegram ? "bağlı" : "—" }),
  ]));
  $("#ret-list").replaceChildren(el("table", { class: "ret-table" }, [
    el("thead", {}, [el("tr", {}, head.map((h) => el("th", { text: h })))]), el("tbody", {}, rows)]));
}

/* ── admin: Firma bilgileri ─────────────────────────────────────────── */

function initFirms(closeMenu) {
  const item = $("#firms-btn");
  item.hidden = false;
  item.addEventListener("click", guard(async () => {
    closeMenu();
    await (await import("./firmfacts.js")).openFirmFacts();
  }));
}

/* ── admin: Sistem ──────────────────────────────────────────────────── */

const STATE = { ok: "iyi", warn: "uyarı", fail: "hata", off: "kapalı", unknown: "henüz bilgi yok" };

function initSystem(closeMenu) {
  const item = $("#system-btn");
  const dlg = $("#sys-dialog");
  item.hidden = false;
  item.addEventListener("click", guard(async () => {
    closeMenu();
    await renderSystem();
    dlg.showModal();
  }));
  $("#sys-refresh").addEventListener("click", guard(renderSystem));
  $("#sys-close").addEventListener("click", () => dlg.close());
}

// ago says how long ago an instant was, the way the page does.
function ago(iso) {
  const s = Math.max(0, (Date.now() - new Date(iso).getTime()) / 1000);
  if (s < 60) return `${Math.floor(s)} sn önce`;
  if (s < 3600) return `${Math.floor(s / 60)} dk önce`;
  if (s < 48 * 3600) return `${Math.floor(s / 3600)} sa önce`;
  return `${Math.floor(s / 86400)} gün önce`;
}

// SYS_OPEN is the lines with something to do behind them.
const SYS_OPEN = {
  "prop-rules": () => import("./proprules.js").then((m) => m.openPropRules(guard(renderSystem))),
};

// renderSystem lists every check, one table, grouped. Messages come from
// outside services (an error body, a feed's answer), so they go in as text.
async function renderSystem() {
  const res = await api("/api/admin/health");
  const count = { ok: 0, warn: 0, fail: 0 };
  const rows = [];
  for (const g of res.groups) {
    rows.push(el("tr", { class: "sys-group" }, [el("th", { colspan: "4", text: g.name })]));
    for (const c of g.checks) {
      if (c.state in count) count[c.state]++;
      const when = [
        c.lastOk ? `son başarı ${ago(c.lastOk)}` : "",
        c.lastErr ? `son hata ${ago(c.lastErr)}` : "",
      ].filter(Boolean).join(" · ");
      const said = c.state === "warn" || c.state === "fail" ? c.err || c.detail : c.detail;
      rows.push(el("tr", { "data-key": c.key, "data-state": c.state }, [
        el("td", {}, [el("span", { class: `sys-dot ${c.state}`, title: STATE[c.state] || c.state })]),
        el("td", { class: "name", text: c.name }),
        el("td", {}, [
          el("div", { class: `said ${c.state}`, text: said || STATE[c.state] || "" }),
          when ? el("div", { class: "when", text: when }) : null,
        ]),
        el("td", { class: "tool" }, [SYS_OPEN[c.key] ? el("button", { type: "button", class: "small" + (c.state === "warn" ? " primary" : " ghost"), text: "Aç", "aria-label": `${c.name}: aç`, onclick: SYS_OPEN[c.key] }) : null]),
      ]));
    }
  }
  $("#sys-list").replaceChildren(el("table", { class: "sys-table" }, [el("tbody", {}, rows)]));
  const t = new Date(res.time).toLocaleTimeString("tr-TR", { hour: "2-digit", minute: "2-digit", second: "2-digit" });
  refill($("#sys-summary"), ...facts(`${count.ok} iyi · ${count.warn} uyarı · ${count.fail} hata · ${t}`));
}
