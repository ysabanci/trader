// Sign-in page. Standalone on purpose: it is served before there is a session,
// and everything else the panel ships (core.js included) is not.

// Every password box gets an eye: what was typed can be checked before it is
// sent, which matters most for a 12-character new password typed twice.
const EYE = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12z"/><circle cx="12" cy="12" r="3"/></svg>';
const EYE_OFF = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M3 3l18 18M10.6 5.6A9.6 9.6 0 0112 5.5C18 5.5 21.5 12 21.5 12a17 17 0 01-3.1 3.9M6.6 6.6C4 8.3 2.5 12 2.5 12S6 18.5 12 18.5c1.6 0 3-.4 4.3-1.1M9.9 9.9a3 3 0 004.2 4.2"/></svg>';
for (const input of document.querySelectorAll('.login-field input[type="password"]')) {
  const wrap = document.createElement("span");
  wrap.className = "pw-wrap";
  input.replaceWith(wrap);
  const eye = document.createElement("button");
  eye.type = "button";
  eye.className = "pw-eye";
  eye.setAttribute("aria-label", "Şifreyi göster");
  eye.setAttribute("aria-pressed", "false");
  eye.innerHTML = EYE;
  eye.addEventListener("click", () => {
    const show = input.type === "password";
    input.type = show ? "text" : "password";
    eye.innerHTML = show ? EYE_OFF : EYE;
    eye.setAttribute("aria-label", show ? "Şifreyi gizle" : "Şifreyi göster");
    eye.setAttribute("aria-pressed", String(show));
    input.focus();
  });
  wrap.append(input, eye);
}

// nextPage is where signing in goes: the address that sent here, if it is
// one of this site's own ("/journal/istatistik"), never another site's
// ("//evil.example", "https://…", "/\\evil").
function nextPage() {
  const n = new URLSearchParams(location.search).get("next") || "";
  return /^\/(?![\/\\])/.test(n) ? n : "/";
}

const form = document.getElementById("login-form");
const email = document.getElementById("login-email");
const password = document.getElementById("login-password");
const error = document.getElementById("login-error");
const submit = document.getElementById("login-submit");

// Where deleting an account ends (profile.js, forgetDevice).
try {
  if (sessionStorage.getItem("account-deleted")) {
    localStorage.clear();
    sessionStorage.clear();
    const note = document.getElementById("login-note");
    note.textContent = "Hesabın ve bütün verilerin silindi.";
    note.hidden = false;
  }
} catch { /* storage off */ }

// Someone who has signed in here before finds the form first; who was sent here
// because the session ran out is told so.
const asked = new URLSearchParams(location.search);
try {
  if (localStorage.getItem("signed-in") || asked.has("next")) document.documentElement.dataset.known = "";
} catch { /* storage off */ }
if (asked.has("expired")) {
  const note = document.getElementById("login-note");
  note.textContent = "Oturumun doldu, yeniden giriş yap.";
  note.hidden = false;
}
if (matchMedia("(pointer: fine)").matches) email.focus();

let retryTimer = null;

function showError(text) {
  error.textContent = text;
  error.hidden = !text;
}

// A throttled attempt says how long to wait; the button counts it down rather
// than inviting clicks that would only be refused.
function holdFor(seconds) {
  clearInterval(retryTimer);
  let left = seconds;
  const tick = () => {
    if (left <= 0) {
      clearInterval(retryTimer);
      submit.disabled = false;
      submit.textContent = "Giriş yap";
      return;
    }
    submit.disabled = true;
    submit.textContent = `${left} sn bekle`;
    left--;
  };
  tick();
  retryTimer = setInterval(tick, 1000);
}

form.addEventListener("submit", async (ev) => {
  ev.preventDefault();
  showError("");
  if (!email.value.trim() || !password.value) {
    showError("E-posta/kullanıcı adı ve şifre gerekli");
    return;
  }
  submit.disabled = true;
  submit.textContent = "Giriş yapılıyor…";
  try {
    const res = await fetch("/api/auth/login", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ login: email.value.trim(), password: password.value }),
      credentials: "same-origin",
    });
    if (res.ok) {
      try {
        localStorage.setItem("signed-in", "1");
        // The account's look goes on before its first page here is drawn.
        const { look } = await res.json();
        if (look && !localStorage.getItem("look.unsent")) window.panelLook.keep(look);
      } catch { /* storage off */ }
      // Replace rather than push: Back should not return to the form. The
      // page that sent here (next, and an old #address) is where it lands.
      location.replace(nextPage() + location.hash);
      return;
    }
    const data = await res.json().catch(() => ({}));
    password.value = "";
    password.focus();
    if (res.status === 429) {
      showError(data.error || "Çok fazla deneme, biraz bekle");
      holdFor(Number(res.headers.get("Retry-After")) || 5);
      return;
    }
    showError(data.error || "Giriş yapılamadı");
  } catch {
    showError("Sunucuya ulaşılamadı, bağlantını kontrol et");
  }
  submit.disabled = false;
  submit.textContent = "Giriş yap";
});

/* ── without an account ──────────────────────────────────────────────── */

// "Hesap açmadan dene" opens an empty, passing account of the visitor's own
// (internal/server/guest.go), and "dolu hâlini gör" the sample one. /demo, the
// address to share, lands here with ?demo and does the first at once.
const guest = document.getElementById("login-guest"), sample = document.getElementById("login-sample");
async function openGuest(filled) {
  showError("");
  const pressed = filled ? sample : guest, said = pressed.textContent;
  guest.disabled = sample.disabled = true;
  pressed.textContent = "Açılıyor…";
  try {
    const res = await fetch("/api/auth/guest", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ sample: filled }),
      credentials: "same-origin",
    });
    if (res.ok) {
      location.replace(nextPage());
      return;
    }
    const data = await res.json().catch(() => ({}));
    showError(data.error || "Deneme hesabı açılamadı");
  } catch {
    showError("Sunucuya ulaşılamadı, bağlantını kontrol et");
  }
  guest.disabled = sample.disabled = false;
  pressed.textContent = said;
}
guest.addEventListener("click", () => openGuest(false));
sample.addEventListener("click", () => openGuest(true));
if (new URLSearchParams(location.search).has("demo")) openGuest(false);
